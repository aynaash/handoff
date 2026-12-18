# Handoff (Agent Trace)

> **Your coding agent should be replaceable. Your engineering context shouldn't be.**

**Handoff** is a provider-independent CLI, local web dashboard (`:4044`), and continuity layer for AI-assisted software engineering. It lets you transfer an unfinished coding session from an AI coding agent (**Antigravity IDE**, **Claude Code**, **Kiro**) to **another coding agent** OR **directly to yourself (human developer takeover)** without losing the thought process, file diffs, or verification history.

![Handoff UI (:4044) — Proof of Concept](./docs/assets/handoff-ui-poc.jpg)

---

## Why Handoff?

When you are mid-feature and an AI coding agent hits a usage limit, starts looping, or finishes the boilerplate so you want to step in and write the core logic yourself, you shouldn't have to reverse-engineer what happened.

Handoff captures **observable engineering activity** alongside **verifiable evidence**:
- **Objective & Intent**: Every developer prompt in sequence.
- **Thought Process & Mental Model**: The step-by-step reasoning trail and model transitions (`Claude Sonnet`, `Claude Opus`, `Gemini`, etc.).
- **Repository & File Evidence**: Exact files modified by the agent and live `git diff` state.
- **Execution & Failure Evidence**: Terminal commands run, their exit codes, and error outputs.
- **Human Takeover or Agent Resume**: Either print a scannable Developer Takeover Brief (and open the touched files straight in `nvim` / `$EDITOR`), or inject the verified checkpoint into another coding agent.

---

## How It Works

```text
┌──────────────────────┐     1. Capture      ┌─────────────────────────┐
│  Source Agent        │ ──────────────────► │  .handoff/              │
│  (Antigravity, etc.) │                     │  ├── latest.md          │
└──────────────────────┘                     │  ├── checkpoint.json    │
                                             │  └── events.json        │
                                             └────────────┬────────────┘
                                                          │
                       ┌──────────────────────────────────┴──────────────────────────────────┐
                       ▼ 2a. Human Takeover (`handoff takeover -o`)                          ▼ 2b. Agent Resume (`handoff resume`)
        ┌──────────────────────────────┐                                      ┌──────────────────────────────┐
        │  Human Developer ($EDITOR)   │                                      │  Next Coding Agent           │
        │  - Concise mental model      │                                      │  (Claude Code, Kiro, etc.)   │
        │  - Failing command highlighted│                                     │  - Verifies repo & diffs     │
        │  - Opens touched files in IDE│                                      │  - Continues unfinished work │
        └──────────────────────────────┘                                      └──────────────────────────────┘
```

---

## Quickstart (Zero-Sudo / User-Space Install)

`handoff` installs strictly in **user space (`~/.local/bin`)** with low permissions—no `sudo`, no root access, and no dotfile mutation. See [INSTALL.md](./INSTALL.md) for the full security and permission model.

### Option A: One-Line Installer (CLI + Agent Skill)

```bash
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh
```

### Option B: Install via `go install`

```bash
GOBIN="$HOME/.local/bin" go install github.com/aynaash/handoff@latest
handoff skill install
```

### Option C: Install Agent Skill via `npx skills`

```bash
npx skills add aynaash/handoff
```

### Option D: Clone & Local Install

```bash
git clone https://github.com/aynaash/handoff.git
cd handoff
./install.sh
```

### Self-Update & Versioning

Once installed, users never need to re-download manually or re-run curl scripts:

```bash
# Check and upgrade binary to the latest GitHub release + refresh agent skills
handoff update

# Check if a new version is available without installing
handoff update --check

# Check installed version
handoff version
```

---

### 2. Local Web Dashboard on Port `4044` (`handoff ui`)

Browse multiple concurrent sessions in the same working directory (or across all your projects), inspect the agent's thought process, expand file diffs, and copy takeover commands with one click:

```bash
# Launch the interactive web UI at http://localhost:4044
handoff ui

# Or jump directly to the UI for your latest Claude session
handoff takeover --claude --ui
```

---

### 3. Human Developer Takeover (`handoff takeover`)

When you want to step in and take over an unfinished AI session yourself from the terminal:

```bash
# View a concise takeover brief (~20 lines) for the current project
handoff takeover

# View the takeover brief for your most recent Claude session across any project
handoff takeover --claude

# Open all files modified by the agent directly in $EDITOR / Neovim
handoff takeover --claude --open
```

---

### 4. Agent-to-Agent Handoff (`checkpoint` & `resume`)

```bash
# List recent coding sessions across all projects on your machine
handoff sessions
handoff sessions --claude

# Deep-dive inspection of prompts, thought process, diffs, and failures
handoff inspect --claude

# Save a portable checkpoint (.handoff/latest.md, checkpoint.json, events.json)
handoff checkpoint

# Verify the repository and resume the session in Claude Code
handoff resume --agent claude
handoff resume --agent claude --dry-run
```

---

### 5. Notes next to the code (`knowledge` & `mcp`)

Handoff can keep what agents and people learn about a codebase as markdown files in `.knowledge/`, committed with the code. A note can name the files it explains. When one of them changes, the note is flagged until someone confirms it is still true.

```bash
# What to know before working: goals, then every note in one line
handoff knowledge context

# The notes on a file, in full
handoff knowledge context billing/charge.ts

# Notes whose files changed since they were confirmed
handoff knowledge list --stale
handoff knowledge confirm <id>

# Let coding agents read and write the notes over MCP (Claude Code shown)
claude mcp add handoff -- handoff mcp
```

A flag means the file changed, so check the note. It does not mean the note is wrong. Known secret formats are removed when a note is written, but read notes before you commit them.

---

## Project Structure

```text
handoff/
├── cmd/                        # CLI commands (ui, takeover, sessions, inspect, status, checkpoint, show, resume, skill, knowledge, mcp)
├── docs/assets/                # Proof-of-concept UI screenshots
├── skills/
│   └── handoff/
│       └── SKILL.md            # Publishable agent skill for Antigravity, Claude Code, and skills.sh
└── internal/
    ├── model/                  # Provider-independent domain types (Checkpoint, Event, ThoughtStep)
    ├── adapter/                # Agent-specific transcript parsers & resume launchers
    │   ├── antigravity/        # Google Antigravity IDE adapter
    │   └── claude/             # Anthropic Claude Code adapter
    ├── knowledge/              # The .knowledge/ note store and its staleness checks
    ├── git/                    # Workspace & Git diff evidence collector
    ├── engine/                 # Checkpoint synthesis, Takeover Brief renderer & repo verifier
    └── webui/                  # Port 4044 local web dashboard & JSON API
```

## License

[MIT](LICENSE)
