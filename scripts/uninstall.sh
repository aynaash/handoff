#!/usr/bin/env sh
# Handoff (Agent Trace) — User-Space Uninstaller (No sudo required)

set -eu

INSTALL_DIR="${HANDOFF_INSTALL_DIR:-$HOME/.local/bin}"

if [ -f "$INSTALL_DIR/handoff" ]; then
  rm -f "$INSTALL_DIR/handoff"
  echo "✓ Removed binary: $INSTALL_DIR/handoff"
fi

if [ -d "$HOME/.gemini/config/skills/handoff" ]; then
  rm -rf "$HOME/.gemini/config/skills/handoff"
  echo "✓ Removed Antigravity skill: $HOME/.gemini/config/skills/handoff"
fi

if [ -f "$HOME/.claude/commands/handoff.md" ]; then
  rm -f "$HOME/.claude/commands/handoff.md"
  echo "✓ Removed Claude command: $HOME/.claude/commands/handoff.md"
fi

if [ -f "$HOME/.config/nvim/.claude/commands/handoff.md" ]; then
  rm -f "$HOME/.config/nvim/.claude/commands/handoff.md"
  echo "✓ Removed Neovim Claude command: $HOME/.config/nvim/.claude/commands/handoff.md"
fi

echo "Handoff uninstalled cleanly."
