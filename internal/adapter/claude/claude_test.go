package claude

import (
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeDiscoverCollectAndResume(t *testing.T) {
	tmpDir := t.TempDir()
	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
		t.Fatal(err)
	}

	targetFile := filepath.Join(workspaceDir, "handler.go")
	if err := os.WriteFile(targetFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	claudeDir := filepath.Join(tmpDir, "claude")
	slug := EncodeWorkspaceSlug(workspaceDir)
	projDir := filepath.Join(claudeDir, "projects", slug)
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sessionID := "claude-session-abc12345"
	jsonl := strings.Join([]string{
		`{"type":"user","timestamp":"2026-11-14T14:00:00Z","cwd":"` + workspaceDir + `","message":{"role":"user","content":"Add rate limiting to handler.go and run tests"}}`,
		`{"type":"assistant","timestamp":"2026-11-14T14:00:05Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Will edit handler.go and run go test via Bash."},{"type":"text","text":"Updating handler.go with rate limiter."},{"type":"tool_use","id":"toolu_1","name":"Edit","input":{"file_path":"` + targetFile + `"}},{"type":"tool_use","id":"toolu_2","name":"Bash","input":{"command":"go test -v ./...","description":"Run test suite"}}]}}`,
		`{"type":"user","timestamp":"2026-11-14T14:00:09Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"File updated successfully","is_error":false},{"type":"tool_result","tool_use_id":"toolu_2","content":"FAIL: TestRateLimitExceeded","is_error":true}]}}`,
	}, "\n")

	if err := os.WriteFile(filepath.Join(projDir, sessionID+".jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatal(err)
	}

	adp := &Adapter{
		DataDir:   claudeDir,
		BinaryBin: "claude",
	}

	sessions, err := adp.DiscoverSessions(workspaceDir)
	if err != nil {
		t.Fatalf("DiscoverSessions failed: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 claude session, got %d", len(sessions))
	}
	if sessions[0].Title != "Add rate limiting to handler.go and run tests" {
		t.Fatalf("unexpected session title: %q", sessions[0].Title)
	}

	events, _, err := adp.CollectEvents(sessions[0])
	if err != nil {
		t.Fatalf("CollectEvents failed: %v", err)
	}

	cp := engine.BuildCheckpoint(sessions[0], events, nil)
	if len(cp.AgentModifiedFiles) != 1 || cp.AgentModifiedFiles[0] != targetFile {
		t.Fatalf("unexpected modified files: %+v", cp.AgentModifiedFiles)
	}
	if len(cp.Commands) != 1 || len(cp.Failures) != 1 {
		t.Fatalf("expected 1 command and 1 failure, got commands=%+v failures=%+v", cp.Commands, cp.Failures)
	}
	if !strings.Contains(cp.Failures[0].OutputSnippet, "FAIL: TestRateLimitExceeded") {
		t.Fatalf("expected failure snippet to contain test failure output, got: %q", cp.Failures[0].OutputSnippet)
	}

	verification := engine.VerifyRepository(cp)
	res, err := adp.Resume(cp, verification, adapter.ResumeOptions{
		WorkspacePath: workspaceDir,
		DryRun:        true,
		PrintOnly:     true,
	})
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}

	data, err := os.ReadFile(res.ContextFile)
	if err != nil {
		t.Fatalf("read claude-resume.md failed: %v", err)
	}
	if !strings.Contains(string(data), "FAIL: TestRateLimitExceeded") || !strings.Contains(string(data), "Repository Verification at Resume Time") {
		t.Fatalf("claude-resume.md missing expected evidence:\n%s", string(data))
	}
}

func TestEncodeWorkspaceSlugReplacesAllPunctuation(t *testing.T) {
	got := EncodeWorkspaceSlug("/Users/me/my_work/example.com")
	if want := "-Users-me-my-work-example-com"; got != want {
		t.Fatalf("slug = %q, want %q", got, want)
	}
}
