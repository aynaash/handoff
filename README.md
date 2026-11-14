# Handoff (Agent Trace)

> **Your coding agent should be replaceable. Your engineering context shouldn't be.**

**Handoff** is a provider-independent CLI and continuity layer for AI-assisted software engineering. It lets developers transfer an unfinished coding session from one AI coding agent (such as **Antigravity IDE**, **Claude Code**, or **Kiro**) to another without losing engineering state, reasoning, file diffs, or verification history.

---

## Why Handoff?

When you are mid-feature and an AI coding agent hits a usage limit, context window wall, or model bottleneck, you shouldn't have to reconstruct what happened from scratch.

Handoff captures **observable engineering activity** alongside **verifiable evidence**:
- **Objective & Intent**: Every developer prompt in sequence.
- **Thought Process & Decisions**: The step-by-step reasoning trail and model transitions (`Claude Sonnet`, `Claude Opus`, `Gemini`, etc.).
- **Repository & File Evidence**: Exact files modified by the agent and live `git diff` state.
- **Execution & Failure Evidence**: Terminal commands run, their exit codes, and error outputs.
- **Repository Verification**: Checks at resume time whether modified files and `HEAD` commits still match the checkpoint.

---

## How It Works

```text
┌──────────────────────┐     1. Capture      ┌─────────────────────────┐
│  Source Agent        │ ──────────────────► │  .handoff/              │
│  (Antigravity, etc.) │                     │  ├── latest.md          │
└──────────────────────┘                     │  ├── checkpoint.json    │
                                             │  └── events.json        │
┌──────────────────────┐     2. Verify &     └────────────┬────────────┘
│  Target Agent        │        Resume                    │
│  (Claude Code, etc.) │ ◄────────────────────────────────┘
└──────────────────────┘
```

1. **Capture (`handoff checkpoint`)**: Extracts normalized events from the active agent session and pairs them with live Git state.
2. **Transfer (`.handoff/latest.md` & `events.json`)**: Writes a portable, human- and LLM-readable engineering state bundle.
3. **Resume (`handoff resume --agent claude`)**: Verifies the live repository against the checkpoint and bootstraps the next coding agent with the full context injected.

---

## Quickstart

### Build from Source

```bash
git clone https://github.com/aynaash/handoff.git
cd handoff
go build -o handoff .
```

### CLI Usage

```bash
# List recent coding sessions across all projects on your machine
./handoff sessions
./handoff sessions --claude

# Inspect the thought process, modified files, and failures of your latest session
./handoff inspect
./handoff inspect --claude

# Check the active session status in the current workspace
./handoff status

# Save a portable checkpoint (.handoff/latest.md, checkpoint.json, events.json)
./handoff checkpoint

# Display the latest checkpoint markdown
./handoff show

# Verify the repository and resume the session in Claude Code
./handoff resume --agent claude
./handoff resume --agent claude --dry-run
```

---

## Architecture

```text
handoff/
├── cmd/                        # Cobra CLI commands (sessions, inspect, status, checkpoint, show, resume)
└── internal/
    ├── model/                  # Provider-independent domain types (Checkpoint, Event, ThoughtStep)
    ├── adapter/                # Agent-specific transcript parsers & resume launchers
    │   ├── antigravity/        # Google Antigravity IDE adapter
    │   └── claude/             # Anthropic Claude Code adapter
    ├── git/                    # Workspace & Git diff evidence collector
    └── engine/                 # Checkpoint synthesis, Markdown renderer & repo verifier
```

## License

MIT
