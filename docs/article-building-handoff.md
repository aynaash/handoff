---
title: "Your Coding Agent Should Be Replaceable. Your Engineering Context Shouldn't Be."
slug: "building-handoff-universal-ai-agent-continuity"
description: "Why I built Handoff (Agent Trace) in Go — a zero-sudo CLI, agent skill, and local :4044 web dashboard to transfer unfinished AI coding sessions between Antigravity, Claude Code, Kiro, and your own editor."
publishedDate: "2026-11-14"
tags: ["AI Agents", "Go", "Developer Tools", "Claude Code", "Antigravity"]
status: "Published"
---

# Your Coding Agent Should Be Replaceable. Your Engineering Context Shouldn't Be.

Every developer building with AI coding agents eventually hits the same wall.

You are 400 steps deep into a complex feature—wiring up database migrations, middleware, and payment splits—when your free usage limit runs out, a model starts looping on a hydration bug, or you simply decide: *"Enough, the scaffolding is done, I want to step in and write the core logic myself in Neovim."*

Suddenly, you are stuck. The agent's context lives inside an opaque conversation thread. If you switch from **Antigravity IDE** to **Claude Code** (or **Kiro**), or if you open the repository yourself in your terminal, you have to reconstruct everything from scratch:

- *What was the agent's mental model when it touched those 37 files?*
- *Which files are uncommitted versus already committed?*
- *Which terminal command failed last, and what was the exact exit code and stderr?*
- *Wait—which of the 5 agent sessions in this folder was the one working on the ambassador dashboard?*

That frustration is why I built **[Handoff (Agent Trace)](https://github.com/aynaash/handoff)**: a provider-independent continuity layer for AI-assisted software engineering, written in Go.

![Handoff Web UI on port 4044](./assets/handoff-ui-poc.jpg)

---

## The Core Insight: Don't Transfer Chat Logs—Transfer Engineering State

When I first sketched out Handoff, the temptation was to just export a raw conversation transcript and feed it to the next model.

That fails in practice for two reasons:
1. **Transcripts are noisy and unverified**: A 2,000-line chat log burns the next agent's context window on dead ends and stale file contents.
2. **Summaries without evidence lie**: An agent summary might cheerfully claim *"Authentication middleware is implemented,"* while `tsc` is actually failing with exit code `2` on line 48.

Handoff doesn't try to recover an AI provider's private runtime state, credits, or browser tabs. Instead, it captures **observable engineering activity paired with hard evidence**:

| Engineering Signal | What Handoff Records | Why It Matters |
| :--- | :--- | :--- |
| **Developer Intent** | Chronological sequence of user prompts | Shows how the objective evolved over the session |
| **Thought Process** | Step-by-step `Thinking` blocks + model switches (`Claude Sonnet 4.6`, `Claude Opus`, `Gemini`) | Preserves *why* a specific architecture was chosen |
| **File & Git Evidence** | Exact files touched by the agent + live `git status` and unified `git diff` | Distinguishes agent edits from pre-existing repo changes |
| **Command & Failure Evidence** | Executed shell commands, exit codes, and stdout/stderr snippets | Pinpoints the exact failing build, test, or migration |
| **Resume Verification** | Live check at resume time (`37/37 files present`, branch & `HEAD` SHA match) | Warns if the repo drifted after the checkpoint was saved |

---

## How I Built It in Go

I wanted Handoff to be fast, dependency-light, and work **100% deterministically offline**—because when you run out of API credits on Agent A, your handoff tool cannot depend on making another LLM API call just to summarize your session.

### 1. Modular Adapter Architecture (`internal/adapter`)

Different coding agents store their local session traces differently, so Handoff defines a clean `Adapter` interface:

```go
type Adapter interface {
    Name() string
    DiscoverSessions(workspacePath string) ([]model.SessionMeta, error)
    CollectEvents(session model.SessionMeta) ([]model.Event, []string, error)
    Resume(cp *model.Checkpoint, verificationReport string, opts ResumeOptions) (*ResumeResult, error)
}
```

- **Antigravity IDE Adapter (`internal/adapter/antigravity`)**: Queries `~/.gemini/antigravity/conversation_summaries.db` (matching `workspace_uris`) and parses `.system_generated/logs/transcript_full.jsonl`. It pairs `run_command` tool calls with their subsequent output blocks to extract exact exit codes, tracks `<USER_SETTINGS_CHANGE>` model switches (so you can filter specifically for sessions where you used **Claude Sonnet** or **Claude Opus**), and extracts step-by-step `thinking` traces.
- **Claude Code Adapter (`internal/adapter/claude`)**: Discovers project transcripts under `~/.claude/projects/<workspace-slug>/*.jsonl`, parses `Bash`, `Write`, `Edit`, and `MultiEdit` tool uses alongside `tool_result` error flags, and bootstraps `claude --append-system-prompt` when resuming.

### 2. Two First-Class Handoff Destinations: Agent *or* Human

Half the time, you aren't handing off to another AI agent—**you are handing off to yourself**.

When I tested the first version of the CLI on a real 417-step session in my `masomolab` repository, dumping the full markdown report to stdout was overwhelming. Furthermore, I realized I had **5 different agent sessions** associated with that same working directory.

That led to two major upgrades:
1. **A Compact ~20-Line Terminal Card (`handoff takeover`)**: Shows only the essentials—sibling sessions in the current folder, your last prompt, the last 3 reasoning steps, the top modified files, the last failing command, and a one-line `nvim` command to open every touched file immediately.
2. **A Local Web Dashboard on Port `4044` (`handoff ui`)**: A zero-dependency dark-mode UI served from a single Go binary on `http://localhost:4044`. The left sidebar lets you filter between **All Sessions**, **This CWD** (when multiple sessions run in the same folder), and **Claude** sessions, while the main pane separates **Takeover Brief**, **Thought Process**, **Files & Diffs**, and **Commands & Errors** into clean tabs.

---

## How to Install & Use Handoff

Handoff installs strictly in **unprivileged user space (`~/.local/bin`)**—no `sudo`, no root execution, and no automatic `.zshrc` mutation.

### 1. Install the CLI + Agent Skill (Zero-Sudo)

```bash
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh
```

Or if you already have Go installed:

```bash
GOBIN="$HOME/.local/bin" go install github.com/aynaash/handoff@latest
handoff skill install
```

You can also install the agent skill directly via the Agent Skills CLI:

```bash
npx skills add aynaash/handoff
```

---

### 2. Workflow A: Visual Browser Dashboard (`:4044`)

When you have multiple sessions across projects (or several sessions inside the same repo) and want a clean visual overview:

```bash
handoff ui
```

Open **`http://localhost:4044`** to:
- Switch between concurrent sessions in the same working directory (`CWD`).
- Inspect the red **Attention: Unresolved Command Failure** banner (for example, catching a missing `CLOUDFLARE_API_TOKEN` in a `doppler run ... nextdeploy plan` step).
- Step through the agent's **Thought Process** timeline and expand unified `git diff` blocks per file.
- Click **Open in Editor (nvim)**, **Copy Claude Resume CLI**, or **Save `.handoff/` Checkpoint**.

---

### 3. Workflow B: Human Developer Takeover from Terminal

When an agent stops and you want to take over the code yourself in Neovim or VS Code:

```bash
# Compact 20-line takeover card for the current folder
handoff takeover

# Find and take over your most recent session that used Claude
handoff takeover --claude

# Open all agent-modified files directly in $EDITOR / nvim
handoff takeover --claude --open
```

---

### 4. Workflow C: Agent-to-Agent Handoff (`Antigravity <-> Claude Code`)

When your session hits a limit in one agent and you want another coding agent to verify the repo and continue:

```bash
# 1. Capture the portable checkpoint (.handoff/latest.md, checkpoint.json, events.json)
handoff checkpoint

# 2. Verify live git state & resume directly in Claude Code
handoff resume --agent claude
```

Under the hood, `handoff resume` verifies that every file modified by the previous agent is still present on disk, checks for `git` branch/`HEAD` drift, writes `.handoff/claude-resume.md`, and launches `claude --append-system-prompt` with the full verified engineering context.

---

## What's Next

The goal of **Handoff** is simple: make AI coding sessions portable, observable, and easy to take over—whether the next engineer in the seat is **Claude Code**, **Antigravity**, **Kiro**, or **you**.

- **GitHub Repository**: [github.com/aynaash/handoff](https://github.com/aynaash/handoff)
- **Latest Release (`v0.1.0`)**: [github.com/aynaash/handoff/releases/tag/v0.1.0](https://github.com/aynaash/handoff/releases/tag/v0.1.0)
