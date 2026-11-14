// Package engine reconstructs session engineering state and renders portable handoffs.
package engine

import (
	"encoding/json"
	"fmt"
	"github.com/aynaash/handoff/internal/git"
	"github.com/aynaash/handoff/internal/model"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BuildCheckpoint synthesizes normalized agent events and repository state into a Checkpoint.
func BuildCheckpoint(session model.SessionMeta, events []model.Event, artifacts []string) *model.Checkpoint {
	var (
		prompts           []string
		decisions         []string
		thoughts          []model.ThoughtStep
		modifiedFiles     []string
		modifiedFileSeen  = make(map[string]bool)
		commands          []model.CommandEvidence
		failures          []model.CommandEvidence
		lastAgentResponse string
	)

	// Map StepIndex -> index in thoughts slice so tool calls in the same step attach as actions
	stepToThought := make(map[int]int)

	for _, ev := range events {
		switch ev.Type {
		case model.EventPrompt:
			if ev.Content != "" {
				prompts = append(prompts, ev.Content)
			}

		case model.EventResponse:
			if ev.Thinking != "" {
				decisions = append(decisions, firstSentence(ev.Thinking, 180))
				tIdx := len(thoughts)
				thoughts = append(thoughts, model.ThoughtStep{
					StepIndex: ev.StepIndex,
					Timestamp: ev.Timestamp,
					Model:     ev.Model,
					Thinking:  ev.Thinking,
				})
				stepToThought[ev.StepIndex] = tIdx
			}
			if ev.Content != "" {
				lastAgentResponse = ev.Content
			}

		case model.EventFileMod:
			if ev.FilePath != "" && !modifiedFileSeen[ev.FilePath] {
				modifiedFileSeen[ev.FilePath] = true
				modifiedFiles = append(modifiedFiles, ev.FilePath)
			}
			if tIdx, ok := stepToThought[ev.StepIndex]; ok {
				thoughts[tIdx].Actions = append(thoughts[tIdx].Actions, ev.Summary)
			}

		case model.EventCommandExec:
			exitCode := 0
			if ev.ExitCode != nil {
				exitCode = *ev.ExitCode
			}
			ce := model.CommandEvidence{
				StepIndex:     ev.StepIndex,
				Timestamp:     ev.Timestamp,
				Command:       ev.Command,
				Summary:       ev.Summary,
				ExitCode:      exitCode,
				OutputSnippet: ev.Content,
				Failed:        exitCode != 0,
			}
			commands = append(commands, ce)
			if ce.Failed {
				failures = append(failures, ce)
			}
			if tIdx, ok := stepToThought[ev.StepIndex]; ok {
				thoughts[tIdx].Actions = append(thoughts[tIdx].Actions, fmt.Sprintf("run_command: %s (exit %d)", ev.Summary, exitCode))
			}

		case model.EventToolCall:
			if tIdx, ok := stepToThought[ev.StepIndex]; ok {
				thoughts[tIdx].Actions = append(thoughts[tIdx].Actions, ev.Summary)
			}
		}
	}

	objective := session.Title
	if len(prompts) > 0 {
		if objective == "" {
			objective = firstSentence(prompts[0], 200)
		} else {
			objective = fmt.Sprintf("%s — %s", session.Title, firstSentence(prompts[len(prompts)-1], 160))
		}
	}

	// Keep the most recent 15 thought steps and 8 decision summaries so handoffs stay focused
	if len(thoughts) > 15 {
		thoughts = thoughts[len(thoughts)-15:]
	}
	if len(decisions) > 8 {
		decisions = decisions[len(decisions)-8:]
	}

	repoState := git.Collect(session.WorkspacePath, modifiedFiles)

	return &model.Checkpoint{
		ID:                 fmt.Sprintf("cp-%s-%d", session.ID[:min(8, len(session.ID))], time.Now().Unix()),
		CreatedAt:          time.Now().UTC(),
		SourceAgent:        session.Provider,
		Session:            session,
		Objective:          objective,
		RecentPrompts:      prompts,
		ThoughtProcess:     thoughts,
		LastAgentResponse:  lastAgentResponse,
		Decisions:          decisions,
		AgentModifiedFiles: modifiedFiles,
		Commands:           commands,
		Failures:           failures,
		Artifacts:          artifacts,
		RepoState:          repoState,
	}
}

// Save writes the portable handoff files (.handoff/latest.md, .handoff/events.json, .handoff/checkpoint.json).
func Save(workspacePath string, cp *model.Checkpoint, events []model.Event) (string, error) {
	handoffDir := filepath.Join(workspacePath, ".handoff")
	if err := os.MkdirAll(handoffDir, 0o755); err != nil {
		return "", fmt.Errorf("create .handoff dir: %w", err)
	}

	eventsBytes, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal events.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(handoffDir, "events.json"), eventsBytes, 0o644); err != nil {
		return "", fmt.Errorf("write events.json: %w", err)
	}

	cpBytes, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal checkpoint.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(handoffDir, "checkpoint.json"), cpBytes, 0o644); err != nil {
		return "", fmt.Errorf("write checkpoint.json: %w", err)
	}

	md := RenderMarkdown(cp)
	mdPath := filepath.Join(handoffDir, "latest.md")
	if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
		return "", fmt.Errorf("write latest.md: %w", err)
	}

	return handoffDir, nil
}

// RenderMarkdown formats the Checkpoint into a portable, evidence-rich Markdown document for the next agent.
func RenderMarkdown(cp *model.Checkpoint) string {
	var b strings.Builder

	b.WriteString("# Agent Trace Handoff (`latest.md`)\n\n")
	b.WriteString(fmt.Sprintf("- **Checkpoint ID**: `%s`\n", cp.ID))
	b.WriteString(fmt.Sprintf("- **Source Agent**: `%s` (Session `%s`)\n", cp.SourceAgent, cp.Session.ID))
	if len(cp.Session.ModelsUsed) > 0 {
		b.WriteString(fmt.Sprintf("- **Models Used**: `%s`\n", strings.Join(cp.Session.ModelsUsed, "`, `")))
	}
	b.WriteString(fmt.Sprintf("- **Workspace**: `%s`\n", cp.Session.WorkspacePath))
	b.WriteString(fmt.Sprintf("- **Captured At**: `%s`\n", cp.CreatedAt.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("- **Session Status**: `%s` (%d steps)\n\n", cp.Session.Status, cp.Session.StepCount))

	b.WriteString("## 1. Objective\n\n")
	b.WriteString(fmt.Sprintf("%s\n\n", cp.Objective))

	if len(cp.RecentPrompts) > 0 {
		b.WriteString("## 2. Developer Prompts (What You Asked For)\n\n")
		for i, p := range cp.RecentPrompts {
			b.WriteString(fmt.Sprintf("%d. %s\n", i+1, indentMultiline(p)))
		}
		b.WriteString("\n")
	}

	if len(cp.ThoughtProcess) > 0 {
		b.WriteString("## 3. Agent Thought Process & Reasoning Trail\n\n")
		for _, ts := range cp.ThoughtProcess {
			modelBadge := ""
			if ts.Model != "" {
				modelBadge = fmt.Sprintf(" [%s]", ts.Model)
			}
			b.WriteString(fmt.Sprintf("### Step %d%s\n", ts.StepIndex, modelBadge))
			b.WriteString("> " + strings.ReplaceAll(strings.TrimSpace(ts.Thinking), "\n", "\n> ") + "\n")
			if len(ts.Actions) > 0 {
				b.WriteString(fmt.Sprintf("- **Actions Taken**: `%s`\n", strings.Join(ts.Actions, "`, `")))
			}
			b.WriteString("\n")
		}
	} else if len(cp.Decisions) > 0 {
		b.WriteString("## 3. Key Agent Decisions & Progress\n\n")
		for _, d := range cp.Decisions {
			b.WriteString(fmt.Sprintf("- %s\n", d))
		}
		b.WriteString("\n")
	}

	b.WriteString("## 4. File Modifications & Repository Evidence\n\n")
	if cp.RepoState.IsGitRepo {
		b.WriteString(fmt.Sprintf("- **Git Branch**: `%s` (`%s`)\n\n", cp.RepoState.Branch, cp.RepoState.HeadSHA))
	} else {
		b.WriteString("- **Git Status**: Not a git repository (tracking agent file writes directly)\n\n")
	}

	if len(cp.AgentModifiedFiles) > 0 {
		b.WriteString("### Files Modified by Agent\n")
		for _, f := range cp.AgentModifiedFiles {
			rel, err := filepath.Rel(cp.Session.WorkspacePath, f)
			if err != nil {
				rel = f
			}
			b.WriteString(fmt.Sprintf("- `%s`\n", rel))
		}
		b.WriteString("\n")
	}

	if len(cp.RepoState.ChangedFiles) > 0 {
		b.WriteString("### Working Tree Changes\n")
		for _, fc := range cp.RepoState.ChangedFiles {
			agentTag := ""
			if fc.TouchedByAgent {
				agentTag = " *(modified by agent)*"
			}
			b.WriteString(fmt.Sprintf("- `[%s]` `%s`%s\n", fc.Status, fc.Path, agentTag))
			if fc.Diff != "" {
				b.WriteString("\n```diff\n" + fc.Diff + "\n```\n\n")
			}
		}
		b.WriteString("\n")
	}

	if len(cp.Commands) > 0 {
		b.WriteString("## 5. Executed Commands & Verification Evidence\n\n")
		b.WriteString("| Step | Exit Code | Summary | Command |\n")
		b.WriteString("| :--- | :--- | :--- | :--- |\n")
		for _, cmd := range cp.Commands {
			statusBadge := fmt.Sprintf("`%d` (OK)", cmd.ExitCode)
			if cmd.Failed {
				statusBadge = fmt.Sprintf("`%d` (FAIL)", cmd.ExitCode)
			}
			safeCmd := strings.ReplaceAll(cmd.Command, "|", "\\|")
			b.WriteString(fmt.Sprintf("| %d | %s | %s | `%s` |\n", cmd.StepIndex, statusBadge, cmd.Summary, safeCmd))
		}
		b.WriteString("\n")
	}

	if len(cp.Failures) > 0 {
		b.WriteString("## 6. Failures & Errors Recorded\n\n")
		for _, fail := range cp.Failures {
			b.WriteString(fmt.Sprintf("### Step %d: `%s` (Exit Code %d)\n", fail.StepIndex, fail.Command, fail.ExitCode))
			if fail.OutputSnippet != "" {
				b.WriteString("```text\n" + fail.OutputSnippet + "\n```\n\n")
			}
		}
	}

	if cp.LastAgentResponse != "" {
		b.WriteString("## 7. Last Agent State / Where It Stopped\n\n")
		snippet := cp.LastAgentResponse
		if len(snippet) > 1500 {
			snippet = snippet[:1500] + "\n... (truncated)"
		}
		b.WriteString(snippet + "\n\n")
	}

	b.WriteString("## 8. Next Agent Instructions\n\n")
	b.WriteString("1. Review the modified files and working tree state above.\n")
	b.WriteString("2. Verify the build/test status by running the project's test or build command.\n")
	b.WriteString("3. Continue from the latest developer prompt and unfinished work.\n")

	return b.String()
}

// RenderTakeoverBrief formats a concise, scannable brief designed for a human developer
// taking over an unfinished AI coding session themselves.
func RenderTakeoverBrief(cp *model.Checkpoint) string {
	var b strings.Builder

	b.WriteString("================================================================================\n")
	b.WriteString(fmt.Sprintf(" DEVELOPER TAKEOVER BRIEF — %s\n", cp.Session.Title))
	b.WriteString("================================================================================\n")
	b.WriteString(fmt.Sprintf("Workspace    : %s\n", cp.Session.WorkspacePath))
	b.WriteString(fmt.Sprintf("Session      : %s (%s, %d steps)\n", cp.Session.ID, cp.SourceAgent, cp.Session.StepCount))
	if len(cp.Session.ModelsUsed) > 0 {
		b.WriteString(fmt.Sprintf("Models Used  : %s\n", strings.Join(cp.Session.ModelsUsed, " -> ")))
	}
	if cp.RepoState.IsGitRepo {
		b.WriteString(fmt.Sprintf("Git Branch   : %s (%s)\n", cp.RepoState.Branch, cp.RepoState.HeadSHA))
	}
	b.WriteString("--------------------------------------------------------------------------------\n\n")

	// 1. Last prompt & intent
	if len(cp.RecentPrompts) > 0 {
		lastPrompt := cp.RecentPrompts[len(cp.RecentPrompts)-1]
		b.WriteString("1. WHAT YOU LAST ASKED FOR:\n")
		b.WriteString(fmt.Sprintf("   %q\n\n", firstSentence(lastPrompt, 240)))
	}

	// 2. Agent's Mental Model (last 5 thought steps)
	if len(cp.ThoughtProcess) > 0 {
		b.WriteString("2. AGENT THOUGHT PROCESS (WHY IT DID WHAT IT DID):\n")
		start := 0
		if len(cp.ThoughtProcess) > 5 {
			start = len(cp.ThoughtProcess) - 5
		}
		for _, ts := range cp.ThoughtProcess[start:] {
			modelTag := ""
			if ts.Model != "" {
				modelTag = fmt.Sprintf(" [%s]", ts.Model)
			}
			b.WriteString(fmt.Sprintf("   * [Step %d%s] %s\n", ts.StepIndex, modelTag, firstSentence(ts.Thinking, 220)))
			if len(ts.Actions) > 0 {
				b.WriteString(fmt.Sprintf("     -> Actions: %s\n", strings.Join(ts.Actions, ", ")))
			}
		}
		b.WriteString("\n")
	}

	// 3. Files you need to look at
	b.WriteString(fmt.Sprintf("3. FILES MODIFIED BY AGENT (%d):\n", len(cp.AgentModifiedFiles)))
	for _, f := range cp.AgentModifiedFiles {
		rel, err := filepath.Rel(cp.Session.WorkspacePath, f)
		if err != nil {
			rel = f
		}
		b.WriteString(fmt.Sprintf("   - %s\n", rel))
	}
	if len(cp.AgentModifiedFiles) == 0 {
		b.WriteString("   (No files written directly via agent file tools)\n")
	}
	b.WriteString("\n")

	// 4. Uncommitted / Dirty working tree files
	if len(cp.RepoState.ChangedFiles) > 0 {
		b.WriteString("4. UNCOMMITTED GIT CHANGES RIGHT NOW:\n")
		for _, fc := range cp.RepoState.ChangedFiles {
			b.WriteString(fmt.Sprintf("   [%s] %s\n", fc.Status, fc.Path))
		}
		b.WriteString("\n")
	}

	// 5. Broken commands / errors to fix first
	if len(cp.Failures) > 0 {
		lastFail := cp.Failures[len(cp.Failures)-1]
		b.WriteString("5. ATTENTION — LAST COMMAND FAILURE TO FIX:\n")
		b.WriteString(fmt.Sprintf("   Command (Step %d, Exit %d): %s\n", lastFail.StepIndex, lastFail.ExitCode, lastFail.Command))
		if lastFail.OutputSnippet != "" {
			b.WriteString("   Output:\n")
			for _, line := range strings.Split(strings.TrimSpace(lastFail.OutputSnippet), "\n") {
				b.WriteString("     | " + line + "\n")
			}
		}
		b.WriteString("\n")
	} else {
		b.WriteString("5. BUILD / COMMAND STATUS:\n")
		b.WriteString("   All recorded commands exited with 0.\n\n")
	}

	// 6. Where the agent stopped
	if cp.LastAgentResponse != "" {
		b.WriteString("6. WHERE THE AGENT STOPPED (FINAL SUMMARY):\n")
		snippet := cp.LastAgentResponse
		if len(snippet) > 600 {
			snippet = snippet[:600] + "..."
		}
		for _, line := range strings.Split(strings.TrimSpace(snippet), "\n") {
			b.WriteString("   " + line + "\n")
		}
		b.WriteString("\n")
	}

	return b.String()
}

func firstSentence(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx != -1 {
		s = s[:idx]
	}
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}

func indentMultiline(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= 1 {
		return s
	}
	return strings.Join(lines, "\n   ")
}
