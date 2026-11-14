package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/aynaash/handoff/internal/model"
)

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiDim     = "\033[2m"
	ansiCyan    = "\033[36m"
	ansiGreen   = "\033[32m"
	ansiYellow  = "\033[33m"
	ansiRed     = "\033[31m"
	ansiMagenta = "\033[35m"
	ansiBlue    = "\033[34m"
	ansiWhite   = "\033[97m"
)

// InspectOptions controls the level of detail in RenderInspectTUI.
type InspectOptions struct {
	ShowFullDiffs bool
	MaxThoughts   int
	MaxFiles      int
	MaxCommands   int
}

// RenderInspectTUI renders a structured, colorized, box-framed terminal UI for `handoff inspect`.
func RenderInspectTUI(cp *model.Checkpoint, siblings []model.SessionMeta, opts InspectOptions) string {
	if opts.MaxThoughts <= 0 {
		opts.MaxThoughts = 6
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 12
	}
	if opts.MaxCommands <= 0 {
		opts.MaxCommands = 8
	}

	var b strings.Builder
	width := 84

	// ── HEADER BOX ──────────────────────────────────────────────────────────
	b.WriteString(ansiCyan + "╭" + strings.Repeat("─", width-2) + "╮" + ansiReset + "\n")

	statusBadge := ansiDim + "○ " + cp.Session.Status + ansiReset
	if strings.Contains(cp.Session.Status, "RUNNING") {
		statusBadge = ansiGreen + "● RUNNING" + ansiReset
	}

	title := truncateStr(cp.Session.Title, 52)
	if title == "" {
		title = "Session " + cp.Session.ID[:min(8, len(cp.Session.ID))]
	}
	b.WriteString(fmt.Sprintf("%s│%s %s%s%-52s%s  %s\n",
		ansiCyan, ansiReset, ansiBold, ansiWhite, title, ansiReset, statusBadge))

	b.WriteString(ansiCyan + "├" + strings.Repeat("─", width-2) + "┤" + ansiReset + "\n")

	shortID := cp.Session.ID[:min(8, len(cp.Session.ID))]
	updated := "unknown"
	if !cp.Session.UpdatedAt.IsZero() {
		updated = cp.Session.UpdatedAt.Local().Format("2006-01-02 15:04")
	}
	b.WriteString(fmt.Sprintf("%s│%s %sSession:%s %-12s %sAgent:%s %-14s %sSteps:%s %-6d %sUpdated:%s %s\n",
		ansiCyan, ansiReset,
		ansiDim, ansiReset, shortID,
		ansiDim, ansiReset, cp.SourceAgent,
		ansiDim, ansiReset, cp.Session.StepCount,
		ansiDim, ansiReset, updated))

	gitSummary := "non-git directory"
	if cp.RepoState.IsGitRepo {
		gitSummary = fmt.Sprintf("%s @ %s (%d dirty)", cp.RepoState.Branch, cp.RepoState.HeadSHA, len(cp.RepoState.ChangedFiles))
	}
	b.WriteString(fmt.Sprintf("%s│%s %sProject:%s %-42s %sGit:%s %s\n",
		ansiCyan, ansiReset,
		ansiDim, ansiReset, truncateStr(cp.Session.WorkspacePath, 42),
		ansiDim, ansiReset, gitSummary))

	if len(cp.Session.ModelsUsed) > 0 {
		var modelBadges []string
		for _, m := range cp.Session.ModelsUsed {
			if strings.Contains(strings.ToLower(m), "claude") {
				modelBadges = append(modelBadges, ansiYellow+ansiBold+"["+m+"]"+ansiReset)
			} else {
				modelBadges = append(modelBadges, ansiCyan+"["+m+"]"+ansiReset)
			}
		}
		b.WriteString(fmt.Sprintf("%s│%s %sModels :%s %s\n",
			ansiCyan, ansiReset, ansiDim, ansiReset, strings.Join(modelBadges, " ")))
	}

	if len(siblings) > 1 {
		b.WriteString(ansiCyan + "├" + strings.Repeat("─", width-2) + "┤" + ansiReset + "\n")
		b.WriteString(fmt.Sprintf("%s│%s %sConcurrent / Recent Sessions in this Workspace (%d):%s\n",
			ansiCyan, ansiReset, ansiDim, len(siblings), ansiReset))
		maxS := min(4, len(siblings))
		for _, s := range siblings[:maxS] {
			sID := s.ID[:min(8, len(s.ID))]
			if s.ID == cp.Session.ID {
				b.WriteString(fmt.Sprintf("%s│%s   %s▸ [%s] %-46s (%d steps)%s\n",
					ansiCyan, ansiReset, ansiGreen+ansiBold, sID, truncateStr(s.Title, 46), s.StepCount, ansiReset))
			} else {
				b.WriteString(fmt.Sprintf("%s│%s     %s[%s]%s %-46s %s(%d steps)%s\n",
					ansiCyan, ansiReset, ansiDim, sID, ansiReset, truncateStr(s.Title, 46), ansiDim, s.StepCount, ansiReset))
			}
		}
	}

	b.WriteString(ansiCyan + "╰" + strings.Repeat("─", width-2) + "╯" + ansiReset + "\n\n")

	// ── 1. DEVELOPER INTENT (PROMPTS) ───────────────────────────────────────
	b.WriteString(sectionHeader("1. DEVELOPER INTENT (WHAT YOU ASKED FOR)", fmt.Sprintf("%d prompts", len(cp.RecentPrompts))))
	if len(cp.RecentPrompts) == 0 {
		b.WriteString("  " + ansiDim + "No prompts recorded." + ansiReset + "\n\n")
	} else {
		startP := 0
		if len(cp.RecentPrompts) > 5 {
			startP = len(cp.RecentPrompts) - 5
			b.WriteString(fmt.Sprintf("  %s... %d earlier prompts omitted ...%s\n", ansiDim, startP, ansiReset))
		}
		for i := startP; i < len(cp.RecentPrompts); i++ {
			isLatest := i == len(cp.RecentPrompts)-1
			pText := firstSentence(cp.RecentPrompts[i], 110)
			if isLatest {
				b.WriteString(fmt.Sprintf("  %s#%d (Latest)%s %s%s%s\n",
					ansiYellow+ansiBold, i+1, ansiReset, ansiBold+ansiWhite, pText, ansiReset))
			} else {
				b.WriteString(fmt.Sprintf("  %s#%-2d%s %s\n", ansiDim, i+1, ansiReset, pText))
			}
		}
		b.WriteString("\n")
	}

	// ── 2. AGENT THOUGHT PROCESS TIMELINE ───────────────────────────────────
	b.WriteString(sectionHeader("2. AGENT THOUGHT PROCESS & REASONING TRAIL", fmt.Sprintf("%d steps", len(cp.ThoughtProcess))))
	if len(cp.ThoughtProcess) == 0 {
		b.WriteString("  " + ansiDim + "No internal thinking blocks recorded." + ansiReset + "\n\n")
	} else {
		thoughts := cp.ThoughtProcess
		if len(thoughts) > opts.MaxThoughts {
			omitted := len(thoughts) - opts.MaxThoughts
			thoughts = thoughts[len(thoughts)-opts.MaxThoughts:]
			b.WriteString(fmt.Sprintf("  %s│ (%d earlier reasoning steps omitted — use --thoughts 20 to expand)%s\n", ansiDim, omitted, ansiReset))
		}

		for idx, ts := range thoughts {
			connector := "├─●"
			pipe := "│"
			if idx == len(thoughts)-1 {
				connector = "╰─●"
				pipe = " "
			}

			modelTag := ""
			if ts.Model != "" {
				color := ansiCyan
				if strings.Contains(strings.ToLower(ts.Model), "claude") {
					color = ansiYellow
				}
				modelTag = fmt.Sprintf(" %s[%s]%s", color, ts.Model, ansiReset)
			}

			b.WriteString(fmt.Sprintf("  %s%s%s %sStep %d%s%s\n",
				ansiCyan, connector, ansiReset, ansiBold, ts.StepIndex, ansiReset, modelTag))

			wrapped := wrapLines(ts.Thinking, 74, 3)
			for _, line := range wrapped {
				b.WriteString(fmt.Sprintf("  %s%s%s   %s\n", ansiCyan, pipe, ansiReset, line))
			}

			if len(ts.Actions) > 0 {
				maxAct := min(3, len(ts.Actions))
				actStr := strings.Join(ts.Actions[:maxAct], " · ")
				if len(ts.Actions) > maxAct {
					actStr += fmt.Sprintf(" (+%d more)", len(ts.Actions)-maxAct)
				}
				b.WriteString(fmt.Sprintf("  %s%s%s   %s↳ %s%s\n",
					ansiCyan, pipe, ansiReset, ansiGreen, actStr, ansiReset))
			}
		}
		b.WriteString("\n")
	}

	// ── 3. FILES MODIFIED & REPOSITORY EVIDENCE ─────────────────────────────
	b.WriteString(sectionHeader("3. FILES MODIFIED & GIT STATE", fmt.Sprintf("%d agent-edited, %d dirty in git", len(cp.AgentModifiedFiles), len(cp.RepoState.ChangedFiles))))
	dirtyMap := make(map[string]model.FileChange)
	for _, fc := range cp.RepoState.ChangedFiles {
		dirtyMap[fc.Path] = fc
	}

	if len(cp.AgentModifiedFiles) == 0 && len(cp.RepoState.ChangedFiles) == 0 {
		b.WriteString("  " + ansiDim + "No file modifications recorded." + ansiReset + "\n\n")
	} else {
		shown := 0
		for _, f := range cp.AgentModifiedFiles {
			if shown >= opts.MaxFiles {
				break
			}
			rel, err := filepath.Rel(cp.Session.WorkspacePath, f)
			if err != nil {
				rel = f
			}
			statusTag := ansiGreen + "[committed/clean]" + ansiReset
			diffHint := ""
			if fc, ok := dirtyMap[rel]; ok && fc.Status != "committed/clean" {
				statusTag = ansiYellow + fmt.Sprintf("[%-2s uncommitted]", fc.Status) + ansiReset
				if fc.Diff != "" {
					add, del := countDiffLines(fc.Diff)
					diffHint = fmt.Sprintf(" %s+%d%s / %s-%d%s", ansiGreen, add, ansiReset, ansiRed, del, ansiReset)
				}
			}
			b.WriteString(fmt.Sprintf("  %s  %s%s\n", statusTag, rel, diffHint))
			if opts.ShowFullDiffs {
				if fc, ok := dirtyMap[rel]; ok && fc.Diff != "" {
					for _, dl := range strings.Split(fc.Diff, "\n") {
						b.WriteString("      " + ansiDim + dl + ansiReset + "\n")
					}
				}
			}
			shown++
		}
		if len(cp.AgentModifiedFiles) > shown {
			b.WriteString(fmt.Sprintf("  %s... and %d more agent-modified files (run with --files 50 or open `handoff ui`)%s\n",
				ansiDim, len(cp.AgentModifiedFiles)-shown, ansiReset))
		}
		b.WriteString("\n")
	}

	// ── 4. COMMANDS & FAILURES ──────────────────────────────────────────────
	passedCount := len(cp.Commands) - len(cp.Failures)
	cmdSubtitle := fmt.Sprintf("%d passed, %d failed", passedCount, len(cp.Failures))
	b.WriteString(sectionHeader("4. TERMINAL COMMANDS & VERIFICATION", cmdSubtitle))

	if len(cp.Commands) == 0 {
		b.WriteString("  " + ansiDim + "No commands executed." + ansiReset + "\n\n")
	} else {
		cmds := cp.Commands
		if len(cmds) > opts.MaxCommands {
			cmds = cmds[len(cmds)-opts.MaxCommands:]
		}
		for _, c := range cmds {
			badge := ansiGreen + "✓ EXIT 0" + ansiReset
			if c.Failed {
				badge = ansiRed + ansiBold + fmt.Sprintf("✗ EXIT %d", c.ExitCode) + ansiReset
			}
			summary := c.Summary
			if summary == "" {
				summary = c.Command
			}
			b.WriteString(fmt.Sprintf("  %sStep %-4d%s %s  %-34s %s$ %s%s\n",
				ansiDim, c.StepIndex, ansiReset,
				badge,
				truncateStr(summary, 34),
				ansiDim, truncateStr(c.Command, 38), ansiReset))
		}
		b.WriteString("\n")
	}

	// Highlight latest failure in a dedicated red alert card
	if len(cp.Failures) > 0 {
		lastFail := cp.Failures[len(cp.Failures)-1]
		b.WriteString(ansiRed + "  ╭─ ATTENTION: LATEST UNRESOLVED COMMAND FAILURE " + strings.Repeat("─", 33) + "╮" + ansiReset + "\n")
		b.WriteString(fmt.Sprintf("  %s│%s %sStep %d (Exit %d):%s $ %s\n",
			ansiRed, ansiReset, ansiBold, lastFail.StepIndex, lastFail.ExitCode, ansiReset, truncateStr(lastFail.Command, 60)))
		if lastFail.OutputSnippet != "" {
			lines := strings.Split(strings.TrimSpace(lastFail.OutputSnippet), "\n")
			if len(lines) > 4 {
				lines = lines[len(lines)-4:]
			}
			for _, l := range lines {
				b.WriteString(fmt.Sprintf("  %s│%s   %s%s%s\n", ansiRed, ansiReset, ansiDim, truncateStr(l, 74), ansiReset))
			}
		}
		b.WriteString(ansiRed + "  ╰" + strings.Repeat("─", 80) + "╯" + ansiReset + "\n\n")
	}

	// ── 5. WHERE THE AGENT STOPPED ──────────────────────────────────────────
	if cp.LastAgentResponse != "" {
		b.WriteString(sectionHeader("5. WHERE THE AGENT STOPPED (FINAL STATE)", ""))
		lines := wrapLines(cp.LastAgentResponse, 78, 6)
		for _, l := range lines {
			b.WriteString("  " + l + "\n")
		}
		b.WriteString("\n")
	}

	// ── 6. QUICK ACTIONS FOOTER ─────────────────────────────────────────────
	b.WriteString(ansiCyan + "╭─ QUICK TAKEOVER & CONTINUITY ACTIONS " + strings.Repeat("─", 44) + "╮" + ansiReset + "\n")
	b.WriteString(fmt.Sprintf("%s│%s  %s🌐 Web UI (:4044)%s : handoff ui -d %s\n",
		ansiCyan, ansiReset, ansiBold, ansiReset, cp.Session.WorkspacePath))
	b.WriteString(fmt.Sprintf("%s│%s  %s⚡ Open in Editor%s : handoff takeover -s %s --open\n",
		ansiCyan, ansiReset, ansiBold, ansiReset, shortID))
	b.WriteString(fmt.Sprintf("%s│%s  %s🤖 Resume Claude %s : handoff checkpoint -d %s -s %s && handoff resume -d %s --agent claude\n",
		ansiCyan, ansiReset, ansiBold, ansiReset, cp.Session.WorkspacePath, shortID, cp.Session.WorkspacePath))
	b.WriteString(ansiCyan + "╰" + strings.Repeat("─", width-2) + "╯" + ansiReset + "\n")

	return b.String()
}

// RenderSessionsTUI formats the list of discovered sessions as a clean, aligned terminal table.
func RenderSessionsTUI(sessions []model.SessionMeta, limit int) string {
	if limit <= 0 {
		limit = 15
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s%s%-16s  %-8s  %-18s  %-34s  %-6s  %s%s\n",
		ansiBold, ansiCyan, "UPDATED", "ID", "PROJECT", "SESSION TITLE", "STEPS", "MODELS USED", ansiReset))
	b.WriteString(ansiDim + strings.Repeat("─", 110) + ansiReset + "\n")

	count := 0
	for _, s := range sessions {
		if count >= limit {
			break
		}
		updated := "—"
		if !s.UpdatedAt.IsZero() {
			updated = s.UpdatedAt.Local().Format("2006-01-02 15:04")
		}
		shortID := s.ID[:min(8, len(s.ID))]
		proj := filepath.Base(s.WorkspacePath)
		title := truncateStr(s.Title, 34)

		var modelTags []string
		for _, m := range s.ModelsUsed {
			if strings.Contains(strings.ToLower(m), "claude") {
				modelTags = append(modelTags, ansiYellow+m+ansiReset)
			} else {
				modelTags = append(modelTags, ansiDim+m+ansiReset)
			}
		}
		modelsStr := strings.Join(modelTags, ", ")
		if modelsStr == "" {
			modelsStr = ansiDim + s.Provider + ansiReset
		}

		b.WriteString(fmt.Sprintf("%-16s  %s%-8s%s  %-18s  %s%-34s%s  %-6d  %s\n",
			updated, ansiCyan, shortID, ansiReset, truncateStr(proj, 18), ansiBold, title, ansiReset, s.StepCount, modelsStr))
		count++
	}
	return b.String()
}

func sectionHeader(title, rightBadge string) string {
	if rightBadge != "" {
		return fmt.Sprintf("%s%s▸ %s%s %s(%s)%s\n", ansiBold, ansiCyan, title, ansiReset, ansiDim, rightBadge, ansiReset)
	}
	return fmt.Sprintf("%s%s▸ %s%s\n", ansiBold, ansiCyan, title, ansiReset)
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx != -1 {
		s = s[:idx]
	}
	if len(s) > maxLen {
		if maxLen <= 3 {
			return s[:maxLen]
		}
		return s[:maxLen-1] + "…"
	}
	return s
}

func wrapLines(s string, width, maxLines int) []string {
	s = strings.TrimSpace(s)
	rawLines := strings.Split(s, "\n")
	var out []string
	for _, rl := range rawLines {
		rl = strings.TrimSpace(rl)
		if rl == "" {
			continue
		}
		words := strings.Fields(rl)
		var cur string
		for _, w := range words {
			if cur == "" {
				cur = w
			} else if len(cur)+1+len(w) <= width {
				cur += " " + w
			} else {
				out = append(out, cur)
				cur = w
				if len(out) >= maxLines {
					out[len(out)-1] += " …"
					return out
				}
			}
		}
		if cur != "" {
			out = append(out, cur)
			if len(out) >= maxLines {
				if len(rawLines) > 1 {
					out[len(out)-1] += " …"
				}
				return out
			}
		}
	}
	return out
}

func countDiffLines(diff string) (added int, deleted int) {
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			added++
		} else if strings.HasPrefix(line, "-") {
			deleted++
		}
	}
	return added, deleted
}

var _ = time.RFC3339
