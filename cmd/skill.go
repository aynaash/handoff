package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var embeddedSkillLines = []string{
	"---",
	"name: handoff",
	"description: >-",
	"  Capture, inspect, and resume unfinished AI coding sessions across agents",
	"  (Antigravity IDE, Claude Code, Kiro) or prepare a human developer takeover brief.",
	"  Use when the user asks to checkpoint a coding session, hand off context to",
	"  another agent or to themselves, inspect what a previous agent or Claude session",
	"  was doing, verify repository changes against a checkpoint, or resume unfinished work.",
	"---",
	"",
	"# Handoff (Agent Trace) Skill",
	"",
	"`handoff` is a universal continuity CLI that captures observable engineering state",
	"(developer prompts, agent thought process, modified files, `git diff` evidence,",
	"and terminal command exit codes) so either **another AI agent** or **the human",
	"developer** can take over seamlessly without losing context.",
	"",
	"## Core Commands",
	"",
	"1. **Human Developer Takeover Brief**:",
	"   - `handoff takeover` (current project)",
	"   - `handoff takeover --claude` (most recent Claude session across all projects)",
	"   - `handoff takeover -s <session-id>` (specific session)",
	"   - `handoff takeover --open` (opens modified files in `$EDITOR` / `nvim`)",
	"",
	"2. **Discover & Inspect Sessions Across Projects**:",
	"   - `handoff sessions` / `handoff sessions --claude`",
	"   - `handoff inspect --claude` / `handoff inspect -s <session-id>`",
	"",
	"3. **Save Portable Checkpoint (`.handoff/latest.md`, `checkpoint.json`, `events.json`)**:",
	"   - `handoff checkpoint -d <workspace>`",
	"",
	"4. **Resume in Another Agent**:",
	"   - `handoff resume -d <workspace> --agent claude --dry-run`",
	"   - `handoff resume -d <workspace> --agent claude`",
	"   - `handoff resume -d <workspace> --agent antigravity`",
	"",
	"## Codebase Knowledge (`.knowledge/`)",
	"",
	"Knowledge outlives a session. It is committed with the code and shared by every agent and person.",
	"",
	"- **Before changing code**: run `handoff knowledge context` for the index, then",
	"  `handoff knowledge context <path>` for the files you will touch. If an entry says its",
	"  files changed, check it against the code before relying on it.",
	"- **At the end of a session**: pick the few things the next maintainer could not work out",
	"  from the code alone. Show the user the list, and save only what they approve:",
	"  `handoff knowledge add --agent <agent> --session <id>` with a JSON array on stdin.",
	"  Run `handoff knowledge add --help` for the fields and kinds.",
	"- **Goals only move forward**: the index opens with what is done, what is next and ideas for",
	"  later. Start from next, together with what the user asks for. When the user mentions an",
	"  idea that is too big for now, save it as a goal with status `idea`. When one is finished",
	"  and verified, run `handoff knowledge move <id> done`, then agree with the user on what is next.",
	"- **Update, don't duplicate**: reuse the id of an existing entry to replace it.",
	"- **After checking an entry that is still true**: `handoff knowledge confirm <id>`.",
	"- Never put secrets, customer data or raw transcripts in an entry.",
	"",
}

var skillCmd = &cobra.Command{
	Use:   "skill",
	Short: "Manage the handoff agent skill for Antigravity IDE and Claude Code",
}

var skillInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install the handoff skill globally for Antigravity IDE (~/.gemini/config/skills) and Claude Code (~/.claude/commands)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return installSkills(true)
	},
}

func installSkills(verbose bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	content := strings.Join(embeddedSkillLines, "\n")

	// 1. Install Antigravity Global Skill (~/.gemini/config/skills/handoff/SKILL.md)
	agySkillDir := filepath.Join(home, ".gemini", "config", "skills", "handoff")
	if err := os.MkdirAll(agySkillDir, 0o755); err != nil {
		return fmt.Errorf("create antigravity skill dir: %w", err)
	}
	agySkillFile := filepath.Join(agySkillDir, "SKILL.md")
	if err := os.WriteFile(agySkillFile, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", agySkillFile, err)
	}
	if verbose {
		fmt.Printf("Installed Antigravity global skill : %s\n", agySkillFile)
	}

	// 2. Install Claude Code slash command (~/.claude/commands/handoff.md)
	claudeCmdDirs := []string{
		filepath.Join(home, ".claude", "commands"),
	}
	nvimClaudeDir := filepath.Join(home, ".config", "nvim", ".claude", "commands")
	if _, err := os.Stat(filepath.Dir(nvimClaudeDir)); err == nil {
		claudeCmdDirs = append(claudeCmdDirs, nvimClaudeDir)
	}

	for _, dir := range claudeCmdDirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		cmdFile := filepath.Join(dir, "handoff.md")
		if err := os.WriteFile(cmdFile, []byte(content), 0o644); err == nil && verbose {
			fmt.Printf("Installed Claude Code command      : %s\n", cmdFile)
		}
	}

	if !verbose {
		fmt.Println("✓ Refreshed global agent skills (Antigravity & Claude Code)")
	}
	return nil
}

func init() {
	skillCmd.AddCommand(skillInstallCmd)
	rootCmd.AddCommand(skillCmd)
}
