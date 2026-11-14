package engine

import (
	"encoding/json"
	"fmt"
	"github.com/aynaash/handoff/internal/git"
	"github.com/aynaash/handoff/internal/model"
	"os"
	"path/filepath"
	"strings"
)

// LoadCheckpoint reads .handoff/checkpoint.json from the given workspace.
func LoadCheckpoint(workspacePath string) (*model.Checkpoint, error) {
	cpPath := filepath.Join(workspacePath, ".handoff", "checkpoint.json")
	data, err := os.ReadFile(cpPath)
	if err != nil {
		return nil, fmt.Errorf("read checkpoint (%s): %w (run `handoff checkpoint` first)", cpPath, err)
	}
	var cp model.Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, fmt.Errorf("parse checkpoint.json: %w", err)
	}
	return &cp, nil
}

// VerifyRepository compares the live workspace against the saved Checkpoint state
// and returns a human- and agent-readable verification report.
func VerifyRepository(cp *model.Checkpoint) string {
	var b strings.Builder
	b.WriteString("## Repository Verification at Resume Time\n\n")

	liveRepo := git.Collect(cp.Session.WorkspacePath, cp.AgentModifiedFiles)

	if cp.RepoState.IsGitRepo && liveRepo.IsGitRepo {
		if cp.RepoState.Branch == liveRepo.Branch && cp.RepoState.HeadSHA == liveRepo.HeadSHA {
			b.WriteString(fmt.Sprintf("- **Git HEAD Match**: Verified on branch `%s` (`%s`)\n", liveRepo.Branch, liveRepo.HeadSHA))
		} else {
			b.WriteString(fmt.Sprintf("- **Git HEAD Drift Detected**: Checkpoint was at `%s` (`%s`), live repo is now at `%s` (`%s`)\n",
				cp.RepoState.Branch, cp.RepoState.HeadSHA, liveRepo.Branch, liveRepo.HeadSHA))
		}
	} else if liveRepo.IsGitRepo && !cp.RepoState.IsGitRepo {
		b.WriteString(fmt.Sprintf("- **Git Initialized Since Checkpoint**: Now on branch `%s` (`%s`)\n", liveRepo.Branch, liveRepo.HeadSHA))
	} else {
		b.WriteString("- **Git Status**: Non-git workspace\n")
	}

	var present, missing int
	var missingPaths []string
	for _, f := range cp.AgentModifiedFiles {
		target := f
		if !filepath.IsAbs(target) {
			target = filepath.Join(cp.Session.WorkspacePath, target)
		}
		if _, err := os.Stat(target); err == nil {
			present++
		} else {
			missing++
			missingPaths = append(missingPaths, f)
		}
	}

	b.WriteString(fmt.Sprintf("- **Agent-Modified Files Verified**: %d/%d present on disk\n", present, len(cp.AgentModifiedFiles)))
	for _, mp := range missingPaths {
		b.WriteString(fmt.Sprintf("  - MISSING: `%s`\n", mp))
	}

	if len(cp.Failures) > 0 {
		lastFail := cp.Failures[len(cp.Failures)-1]
		b.WriteString(fmt.Sprintf("- **Unresolved Command Failure in Session**: Step %d (`%s`) exited with code `%d`\n",
			lastFail.StepIndex, lastFail.Command, lastFail.ExitCode))
	} else if len(cp.Commands) > 0 {
		lastCmd := cp.Commands[len(cp.Commands)-1]
		b.WriteString(fmt.Sprintf("- **Last Executed Command**: Step %d (`%s`) exited with code `%d` (OK)\n",
			lastCmd.StepIndex, lastCmd.Command, lastCmd.ExitCode))
	}

	return b.String()
}
