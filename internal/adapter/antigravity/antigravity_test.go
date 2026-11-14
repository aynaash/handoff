package antigravity

import (
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityDiscoverCollectAndResume(t *testing.T) {
	tmpDir := t.TempDir()
	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a file that the simulated agent modified
	targetFile := filepath.Join(workspaceDir, "auth.go")
	if err := os.WriteFile(targetFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	agyDir := filepath.Join(tmpDir, "agy")
	convID := "11111111-2222-3333-4444-555555555555"
	logsDir := filepath.Join(agyDir, "brain", convID, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	transcript := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-11-14T13:00:00Z","content":"<USER_REQUEST>\nImplement auth middleware and run tests\n</USER_REQUEST>"}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-14T13:00:05Z","thinking":"Creating auth.go and running go test.","tool_calls":[{"name":"write_file","args":{"Path":"` + targetFile + `"}},{"name":"run_command","args":{"CommandLine":"go test ./...","toolSummary":"Run unit tests"}}]}`,
		`{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-11-14T13:00:08Z","content":"Created At: 2026-11-14T13:00:06Z\nCommand exited with code 1.\n\nCommand output:\n--- FAIL: TestAuthToken (0.01s)\n"}`,
	}, "\n")

	if err := os.WriteFile(filepath.Join(logsDir, "transcript_full.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	adp := &Adapter{DataDir: agyDir}
	sessions, err := adp.DiscoverSessions(workspaceDir)
	if err != nil {
		t.Fatalf("DiscoverSessions failed: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}

	events, _, err := adp.CollectEvents(sessions[0])
	if err != nil {
		t.Fatalf("CollectEvents failed: %v", err)
	}

	cp := engine.BuildCheckpoint(sessions[0], events, nil)
	if len(cp.RecentPrompts) != 1 || cp.RecentPrompts[0] != "Implement auth middleware and run tests" {
		t.Fatalf("unexpected prompts: %+v", cp.RecentPrompts)
	}
	if len(cp.AgentModifiedFiles) != 1 || cp.AgentModifiedFiles[0] != targetFile {
		t.Fatalf("unexpected modified files: %+v", cp.AgentModifiedFiles)
	}
	if len(cp.Commands) != 1 || len(cp.Failures) != 1 || cp.Failures[0].ExitCode != 1 {
		t.Fatalf("expected 1 failed command with exit code 1, got commands=%+v failures=%+v", cp.Commands, cp.Failures)
	}

	verification := engine.VerifyRepository(cp)
	if !strings.Contains(verification, "1/1 present on disk") {
		t.Fatalf("expected verification report to confirm 1/1 file present, got:\n%s", verification)
	}

	res, err := adp.Resume(cp, verification, adapter.ResumeOptions{
		WorkspacePath: workspaceDir,
		DryRun:        true,
	})
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	if _, err := os.Stat(res.ContextFile); err != nil {
		t.Fatalf("expected context file %s to exist: %v", res.ContextFile, err)
	}
}
