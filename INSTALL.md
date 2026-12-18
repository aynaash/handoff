# Installation & Security Guide (Low-Permission / Rootless)

`handoff` is designed to run entirely in **unprivileged user space**. It **never** requires `sudo`, root permissions, background daemons, or system-wide directory writes.

---

## Security & Permission Model

1. **Zero `sudo` / No Root Execution**:
   - [install.sh](./install.sh) explicitly refuses to run if invoked as `root` (`id -u == 0`), preventing root-owned files inside your `$HOME` directory.
2. **Scoped User-Space Paths Only**:
   - **CLI Binary**: `~/.local/bin/handoff` (`0755`, owned by your user)
   - **Antigravity Skill**: `~/.gemini/config/skills/handoff/SKILL.md` (`0644`)
   - **Claude Code Command**: `~/.claude/commands/handoff.md` (`0644`)
   - **Project Checkpoints**: `<workspace>/.handoff/` (`latest.md`, `checkpoint.json`, `events.json`)
3. **No Dotfile Mutation**:
   - The installer never edits your `~/.zshrc`, `~/.bashrc`, or `~/.profile`. If `~/.local/bin` is not in your `$PATH`, it prints the `export` line so you stay in full control.
4. **Read-Only Session Discovery**:
   - Adapter discovery (`handoff sessions`, `handoff inspect`, `handoff takeover`, `handoff status`) only **reads** local agent transcripts (`~/.gemini/antigravity/brain/*` and `~/.claude/projects/*`) and `git status` / `git diff`. It never modifies your agent history or git index.

---

## Option 1: One-Line User-Space Installer (Recommended)

Installs the `handoff` binary into `~/.local/bin/handoff` and registers the agent skill for Antigravity IDE and Claude Code:

```bash
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh
```

### Customizing the Install

```bash
# Install binary only (skip installing agent skill files)
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh -s -- --no-skills

# Install to a custom user directory
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh -s -- --dir="$HOME/bin"
```

---

## Option 2: Install via `go install`

If you have Go installed (`>= 1.25`):

```bash
GOBIN="$HOME/.local/bin" go install github.com/aynaash/handoff@latest
handoff skill install
```

---

## Option 3: Install Agent Skill Only (`npx skills`)

If you only want the agent skill instructions without the global script:

```bash
npx skills add aynaash/handoff
```

---

## Option 4: Build from Local Clone

```bash
git clone https://github.com/aynaash/handoff.git
cd handoff
./install.sh
```

---

## Uninstalling

To remove the binary and all installed skill files cleanly (without `sudo`):

```bash
./scripts/uninstall.sh
```
