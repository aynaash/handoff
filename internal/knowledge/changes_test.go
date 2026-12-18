package knowledge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRepo(t *testing.T) *Store {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{Root: root}
	run(t, s, "init", "-q", "-b", "main")
	return s
}

func run(t *testing.T, s *Store, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = s.Root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, s *Store, rel, content string) {
	t.Helper()
	put(t, s.Root, rel, content)
	run(t, s, "add", "-A")
	run(t, s, "commit", "-qm", "change "+rel)
}

func one(t *testing.T, s *Store, id string) FileChange {
	t.Helper()
	e, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Changes(e)
	if err != nil || len(c) != 1 {
		t.Fatalf("changes: %v, %v", c, err)
	}
	return c[0]
}

func TestChangesFindsTheConfirmedVersion(t *testing.T) {
	s := gitRepo(t)
	commit(t, s, "src/a b.go", "one\n")
	commit(t, s, "src/a b.go", "two\n")
	add(t, s, Draft{ID: "n", Kind: "decision", Title: "N", Summary: "S", Files: []string{"src/a b.go"}}, "")
	if c := one(t, s, "n"); c.State != FileSame || c.Diff != "" {
		t.Fatalf("nothing changed yet: %+v", c)
	}
	commit(t, s, "src/a b.go", "three\n")
	put(t, s.Root, "src/a b.go", "four, not committed\n")
	c := one(t, s, "n")
	if c.State != FileChanged || !strings.Contains(c.Diff, "-two") || !strings.Contains(c.Diff, "+four") || strings.Contains(c.Diff, "three") {
		t.Fatalf("want two -> four: %+v", c)
	}
	if err := os.Remove(filepath.Join(s.Root, "src/a b.go")); err != nil {
		t.Fatal(err)
	}
	if c := one(t, s, "n"); c.State != FileDeleted || !strings.Contains(c.Diff, "-two") {
		t.Fatalf("want a deletion: %+v", c)
	}
}

func TestChangesSaysWhenTheVersionWasNeverCommitted(t *testing.T) {
	s := gitRepo(t)
	put(t, s.Root, "a.go", "draft\n")
	add(t, s, Draft{ID: "n", Kind: "decision", Title: "N", Summary: "S", Files: []string{"a.go"}}, "")
	put(t, s.Root, "a.go", "final\n")
	if c := one(t, s, "n"); c.State != FileChanged || c.Since != "" {
		t.Fatalf("before any commit: %+v", c)
	}
	commit(t, s, "a.go", "final\n")
	if c := one(t, s, "n"); c.State != FileChanged || !c.Approximate || c.Diff != "" {
		t.Fatalf("committed with the note, not changed since: %+v", c)
	}
	put(t, s.Root, "a.go", "later\n")
	if c := one(t, s, "n"); !c.Approximate || !strings.Contains(c.Diff, "-final") {
		t.Fatalf("want a diff from the commit that saved the note: %+v", c)
	}
}

func TestDoubtsSinceTellsNewFromOld(t *testing.T) {
	s := gitRepo(t)
	for _, f := range []string{"new.go", "old.go", "untouched.go", "confirmed.go"} {
		put(t, s.Root, f, "1\n")
		add(t, s, Draft{ID: strings.TrimSuffix(f, ".go"), Kind: "decision", Title: f, Summary: "S", Files: []string{f}}, "")
	}
	commit(t, s, "README", "x\n")
	put(t, s.Root, "untouched.go", "2\n")
	commit(t, s, "old.go", "2\n")
	run(t, s, "switch", "-qc", "work")
	put(t, s.Root, "new.go", "2\n")
	put(t, s.Root, "confirmed.go", "2\n")
	commit(t, s, "old.go", "3\n")
	if _, err := s.Confirm("confirmed"); err != nil {
		t.Fatal(err)
	}

	entries, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	doubts, err := s.DoubtsSince(entries, "main")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range doubts {
		got[d.Entry.ID] = d.New
		if !strings.Contains(d.Files[0].Diff, "-1") {
			t.Errorf("%s: want the diff from the confirmed version, got %q", d.Entry.ID, d.Files[0].Diff)
		}
	}
	if len(got) != 2 || !got["new"] || got["old"] {
		t.Errorf("want new (caused here) and old (already in doubt), got %v", got)
	}
	for _, bad := range []string{"", "--output=x", "no-such-branch"} {
		if _, err := s.DoubtsSince(entries, bad); err == nil {
			t.Errorf("base %q was accepted", bad)
		}
	}
}

func TestHashThatLooksLikeANumberIsQuoted(t *testing.T) {
	for hash, want := range map[string]string{"01082e914453": `hash: "01082e914453"`, "123456789012": `hash: "123456789012"`, "16a7276d4729": "hash: 16a7276d4729"} {
		e := &Entry{ID: "n", Kind: "decision", Title: "N", Summary: "S", Anchors: []Anchor{{Path: "a.go", Hash: hash}}}
		data, err := e.Marshal()
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("want %s, got %v\n%s", want, err, data)
		}
		if back, err := Parse(data); err != nil || back.Anchors[0].Hash != hash {
			t.Errorf("%s did not survive a round trip: %v", hash, err)
		}
	}
}

func TestNotesInAFolderOfALargerRepository(t *testing.T) {
	top := gitRepo(t)
	s := &Store{Root: filepath.Join(top.Root, "app")}
	put(t, top.Root, "a.go", "the wrong file\n")
	commit(t, s, "a.go", "1\n")
	add(t, s, Draft{ID: "n", Kind: "decision", Title: "N", Summary: "S", Files: []string{"a.go"}}, "")
	run(t, s, "switch", "-qc", "work")
	commit(t, s, "a.go", "2\n")
	if c := one(t, s, "n"); !strings.Contains(c.Diff, "-1") {
		t.Errorf("no diff: %+v", c)
	}
	entries, _ := s.List()
	if d, err := s.DoubtsSince(entries, "main"); err != nil || len(d) != 1 || !d[0].New {
		t.Errorf("check: %+v, %v", d, err)
	}
}
