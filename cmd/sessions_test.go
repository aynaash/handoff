package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/adapter/antigravity"
	"github.com/aynaash/handoff/internal/adapter/claude"
)

// useAgents points the commands at a made-up home folder, and puts everything back afterwards.
func useAgents(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	flag := rootCmd.PersistentFlags().Lookup("agent")
	oldRegistry, oldAgent, oldChanged := registry, flagAgent, flag.Changed
	t.Cleanup(func() { registry, flagAgent, flag.Changed = oldRegistry, oldAgent, oldChanged })
	flag.Changed = false
	registry = adapter.NewRegistry(
		&antigravity.Adapter{DataDir: filepath.Join(home, "antigravity")},
		&claude.Adapter{DataDir: filepath.Join(home, "claude")},
	)
	return home
}

func writeTranscript(t *testing.T, path, text string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func claudeSession(t *testing.T, home, workspace, id string, at time.Time) {
	t.Helper()
	writeTranscript(t, filepath.Join(home, "claude", "projects", claude.EncodeWorkspaceSlug(workspace), id+".jsonl"),
		`{"type":"user","cwd":"`+workspace+`","message":{"role":"user","content":"Fix the retry"}}`+"\n", at)
}

func antigravitySession(t *testing.T, home, workspace, id string, at time.Time) {
	t.Helper()
	writeTranscript(t, filepath.Join(home, "antigravity", "brain", id, ".system_generated", "logs", "transcript.jsonl"),
		`{"step_index":0,"type":"USER_INPUT","content":"Work in `+workspace+`"}`+"\n", at)
}

func TestNoAgentInstalledIsNotAnError(t *testing.T) {
	useAgents(t)
	for _, workspace := range []string{"", "/work/shop"} {
		sessions, err := discoverSessions(workspace)
		if err != nil || len(sessions) != 0 {
			t.Errorf("discoverSessions(%q) = %v, %v; want nothing and no error", workspace, sessions, err)
		}
	}
}

func TestClaudeSessionsAreFoundWithoutAntigravity(t *testing.T) {
	home := useAgents(t)
	now := time.Now()
	claudeSession(t, home, "/work/shop", "older", now.Add(-time.Hour))
	claudeSession(t, home, "/work/my.site", "newer", now)

	all, err := discoverSessions("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != "newer" || all[0].WorkspacePath != "/work/my.site" || all[1].WorkspacePath != "/work/shop" {
		t.Fatalf("want both projects, newest first, got %+v", all)
	}
	if events, _, err := collectEvents(all[0]); err != nil || len(events) == 0 {
		t.Errorf("collectEvents = %d events, %v", len(events), err)
	}

	here, err := discoverSessions("/work/shop")
	if err != nil || len(here) != 1 || here[0].ID != "older" {
		t.Errorf("want only the session in /work/shop, got %+v, %v", here, err)
	}
}

func TestSessionsOfBothAgentsAreSortedTogether(t *testing.T) {
	home := useAgents(t)
	now := time.Now()
	claudeSession(t, home, "/work/shop", "claude-old", now.Add(-2*time.Hour))
	antigravitySession(t, home, "/work/shop", "antigravity-mid", now.Add(-time.Hour))
	claudeSession(t, home, "/work/shop", "claude-new", now)

	sessions, err := discoverSessions("/work/shop")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range sessions {
		ids = append(ids, s.ID)
	}
	if len(ids) != 3 || ids[0] != "claude-new" || ids[1] != "antigravity-mid" || ids[2] != "claude-old" {
		t.Errorf("got %v", ids)
	}

	// --agent still narrows it to one
	if err := rootCmd.PersistentFlags().Set("agent", "antigravity"); err != nil {
		t.Fatal(err)
	}
	only, err := discoverSessions("/work/shop")
	if err != nil || len(only) != 1 || only[0].ID != "antigravity-mid" {
		t.Errorf("with --agent antigravity got %+v, %v", only, err)
	}
}

func TestAnAgentThatFailsDoesNotHideTheOther(t *testing.T) {
	home := useAgents(t)
	// A file where a folder should be makes reading it fail
	writeTranscript(t, filepath.Join(home, "antigravity", "brain"), "not a folder", time.Now())
	if _, err := discoverSessions(""); err == nil {
		t.Error("want the error when no agent has sessions")
	}
	claudeSession(t, home, "/work/shop", "one", time.Now())
	if sessions, err := discoverSessions(""); err != nil || len(sessions) != 1 {
		t.Errorf("got %+v, %v", sessions, err)
	}
}
