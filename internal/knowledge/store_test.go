package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "api/pay.go", "package api\n")
	s, err := Open(filepath.Join(dir, "api"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func draft() Draft {
	return Draft{Kind: "decision", Title: "Retry payments: 3 times", Summary: "Charges retry with a key.",
		Body: "Why\n\n---\n\nA rule in the body.", Files: []string{"api/pay.go"}}
}

func add(t *testing.T, s *Store, d Draft, session string) AddResult {
	t.Helper()
	r, err := s.Add([]Draft{d}, Source{Agent: "claude", Session: session})
	if err != nil {
		t.Fatal(err)
	}
	return r[0]
}

func TestAddRoundTripAndUpdateKeepsSources(t *testing.T) {
	s := newStore(t)
	if r := add(t, s, draft(), "s1"); !r.Created || r.Entry.ID != "retry-payments-3-times" {
		t.Fatalf("unexpected result: %+v", r)
	}
	d := draft()
	d.Summary = "Now four times."
	if r := add(t, s, d, "s2"); r.Created {
		t.Fatal("second add should update")
	}
	e, err := s.Get("retry-payments-3-times")
	if err != nil {
		t.Fatal(err)
	}
	if e.Body != d.Body || e.Summary != d.Summary || e.Title != d.Title {
		t.Fatalf("content not preserved: %+v", e)
	}
	if len(e.Sources) != 2 || e.Sources[0].Session != "s1" {
		t.Fatalf("sources = %+v", e.Sources)
	}
}

func TestStaleUntilConfirmed(t *testing.T) {
	s := newStore(t)
	e := add(t, s, draft(), "s1").Entry
	put(t, s.Root, "api/pay.go", "package api\r\n")
	if got := s.Stale(e); len(got) != 0 {
		t.Fatalf("line endings alone should not make an entry stale: %v", got)
	}
	put(t, s.Root, "api/pay.go", "package api // changed\n")
	if got := s.Stale(e); len(got) != 1 {
		t.Fatalf("stale = %v", got)
	}
	e, err := s.Confirm(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Stale(e); len(got) != 0 {
		t.Fatalf("still stale after confirm: %v", got)
	}
	os.Remove(filepath.Join(s.Root, "api/pay.go"))
	if got := s.Stale(e); len(got) != 1 {
		t.Fatal("a deleted file should make the entry stale")
	}
}

func TestForSelectsByPathAndIncludesRepoWide(t *testing.T) {
	s := newStore(t)
	add(t, s, draft(), "s1")
	add(t, s, Draft{Kind: "business", Title: "Refund window", Summary: "30 days."}, "s1")
	entries, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	for paths, want := range map[string]int{
		"api": 2, "api/pay.go": 2, filepath.Join(s.Root, "api", "pay.go"): 2, ".": 2, "ap": 1, "web": 1,
	} {
		got, err := s.For(entries, []string{paths})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("For(%q) = %d entries, want %d", paths, len(got), want)
		}
	}
}

func TestAddRejectsBadInputWithoutWriting(t *testing.T) {
	s := newStore(t)
	for name, edit := range map[string]func(*Draft){
		"traversal id": func(d *Draft) { d.ID = "../evil" },
		"outside file": func(d *Draft) { d.Files = []string{"../secret"} },
		"missing file": func(d *Draft) { d.Files = []string{"api/nope.go"} },
		"unknown kind": func(d *Draft) { d.Kind = "note" },
		"no summary":   func(d *Draft) { d.Summary = " " },
	} {
		bad := draft()
		bad.Title = "Second"
		edit(&bad)
		if _, err := s.Add([]Draft{draft(), bad}, Source{}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if entries, _ := s.List(); len(entries) != 0 {
		t.Fatalf("a rejected batch wrote %d entries", len(entries))
	}
}

func TestSecretsNeverReachDisk(t *testing.T) {
	for _, token := range []string{
		"ntn_" + strings.Repeat("a1", 20),
		"sk_live_" + strings.Repeat("a1", 12),
		"rk_test_" + strings.Repeat("a1", 12),
		"whsec_" + strings.Repeat("a1", 16),
	} {
		s := newStore(t)
		d := draft()
		d.Title = "Token " + token
		d.Body = "uses " + token
		r := add(t, s, d, "s1")
		data, err := os.ReadFile(s.file(r.Entry.ID))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), token) || strings.Contains(r.Entry.ID, "a1a1") || len(r.Redacted) != 1 {
			t.Fatalf("%s leaked (redacted %v):\n%s", token[:6], r.Redacted, data)
		}
	}
}

func TestListReportsBadFileButKeepsTheRest(t *testing.T) {
	s := newStore(t)
	add(t, s, draft(), "s1")
	put(t, s.Root, DirName+"/broken.md", "<<<<<<< HEAD\n")
	entries, err := s.List()
	if len(entries) != 1 || err == nil || !strings.Contains(err.Error(), "broken.md") {
		t.Fatalf("entries = %d, err = %v", len(entries), err)
	}
}

func TestGoalsOnlyMoveForward(t *testing.T) {
	s := newStore(t)
	goal := Draft{Kind: "goal", Title: "Sync to Notion", Summary: "Copy entries to Notion."}
	if e := add(t, s, goal, "s1").Entry; e.Status != StatusIdea {
		t.Fatalf("a new goal should start as an idea, got %q", e.Status)
	}
	if _, err := s.Move("sync-to-notion", StatusDone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Move("sync-to-notion", StatusNext); err == nil {
		t.Fatal("a done goal moved back")
	}
	if _, err := s.Move("sync-to-notion", StatusDropped); err == nil {
		t.Fatal("a done goal was dropped")
	}
	goal.Summary = "Reworded."
	if e := add(t, s, goal, "s2").Entry; e.Status != StatusDone {
		t.Fatalf("rewording a goal changed its status to %q", e.Status)
	}
	goal.Status = StatusIdea
	if _, err := s.Add([]Draft{goal}, Source{}); err == nil {
		t.Fatal("add moved a done goal back")
	}
	d := draft()
	d.Status = StatusNext
	if _, err := s.Add([]Draft{d}, Source{}); err == nil {
		t.Fatal("a decision accepted a status")
	}
}
