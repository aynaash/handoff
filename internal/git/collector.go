// Package git collects observable repository state and file diffs from the workspace.
package git

import (
	"github.com/aynaash/handoff/internal/model"
	"os/exec"
	"path/filepath"
	"strings"
)

// Collect inspects the workspace directory and returns its Git state and diffs.
func Collect(workspacePath string, agentModifiedFiles []string) model.RepositoryState {
	absPath, err := filepath.Abs(workspacePath)
	if err != nil {
		absPath = workspacePath
	}

	state := model.RepositoryState{
		WorkspacePath: absPath,
	}

	agentTouched := make(map[string]bool)
	for _, f := range agentModifiedFiles {
		rel, err := filepath.Rel(absPath, f)
		if err == nil && !strings.HasPrefix(rel, "..") {
			agentTouched[rel] = true
		} else {
			agentTouched[f] = true
		}
	}

	// Check if directory is inside a git worktree
	if out, err := runGit(absPath, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		state.IsGitRepo = false
		for path := range agentTouched {
			state.ChangedFiles = append(state.ChangedFiles, model.FileChange{
				Path:           path,
				Status:         "modified (non-git)",
				TouchedByAgent: true,
			})
		}
		return state
	}

	state.IsGitRepo = true
	if branch, err := runGit(absPath, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		state.Branch = strings.TrimSpace(branch)
	}
	if sha, err := runGit(absPath, "rev-parse", "--short", "HEAD"); err == nil {
		state.HeadSHA = strings.TrimSpace(sha)
	}

	statusOut, err := runGit(absPath, "status", "--porcelain")
	if err != nil {
		return state
	}

	seen := make(map[string]bool)
	for _, line := range strings.Split(statusOut, "\n") {
		if len(line) < 4 {
			continue
		}
		statusCode := strings.TrimSpace(line[:2])
		relPath := strings.TrimSpace(line[3:])
		// Skip internal .handoff artifacts directory from cluttering repo diff
		if strings.HasPrefix(relPath, ".handoff") {
			continue
		}

		diff, _ := runGit(absPath, "diff", "HEAD", "--", relPath)
		if len(diff) > 2000 {
			diff = diff[:2000] + "\n... (diff truncated)"
		}

		seen[relPath] = true
		state.ChangedFiles = append(state.ChangedFiles, model.FileChange{
			Path:           relPath,
			Status:         statusCode,
			Diff:           strings.TrimSpace(diff),
			TouchedByAgent: agentTouched[relPath],
		})
	}

	// Include any files touched by the agent that were already committed
	for path := range agentTouched {
		if !seen[path] && !strings.HasPrefix(path, ".handoff") {
			state.ChangedFiles = append(state.ChangedFiles, model.FileChange{
				Path:           path,
				Status:         "committed/clean",
				TouchedByAgent: true,
			})
		}
	}

	return state
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}
