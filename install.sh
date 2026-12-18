#!/usr/bin/env sh
# Handoff (Agent Trace) — Low-Privilege User-Space Installer
#
# Security & Permission Guarantees:
# - NEVER calls sudo or writes to system directories (/usr/local, /opt, /etc).
# - Refuses to run as root by default to prevent root-owned files in $HOME.
# - Installs exclusively into $HOME/.local/bin (or $HANDOFF_INSTALL_DIR).
# - Does NOT silently mutate ~/.zshrc or ~/.bashrc.

set -eu

REPO="aynaash/handoff"
INSTALL_DIR="${HANDOFF_INSTALL_DIR:-$HOME/.local/bin}"
INSTALL_SKILLS="${HANDOFF_INSTALL_SKILLS:-1}"

for arg in "$@"; do
  case "$arg" in
    --no-skills) INSTALL_SKILLS=0 ;;
    --dir=*) INSTALL_DIR="${arg#*=}" ;;
    -h|--help)
      echo "Usage: install.sh [--dir=\$HOME/.local/bin] [--no-skills]"
      exit 0
      ;;
  esac
done

# 1. Prevent accidental root execution
if [ "$(id -u)" -eq 0 ] && [ "${ALLOW_ROOT:-0}" != "1" ]; then
  echo "Error: Refusing to run as root (sudo is neither required nor recommended)." >&2
  echo "Run this script as your normal user so files in \$HOME stay owned by you." >&2
  exit 1
fi

# 2. Detect OS and Architecture
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH" >&2
    exit 1
    ;;
esac

mkdir -p "$INSTALL_DIR"
chmod 0755 "$INSTALL_DIR"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

INSTALLED=0

# 3. If running inside a local checkout of the repo with Go available, build from local source
if [ -f "./go.mod" ] && [ -f "./main.go" ] && command -v go >/dev/null 2>&1; then
  echo "==> Building handoff from local source (rootless)..."
  VERSION="$(git describe --tags --always 2>/dev/null || echo "v0.5.0")"
  go build -trimpath -ldflags="-s -w -X github.com/aynaash/handoff/cmd.Version=${VERSION}" -o "$TMP_DIR/handoff" .
  INSTALLED=1
fi

# 4. Otherwise try downloading prebuilt release binary from GitHub Releases
if [ "$INSTALLED" -eq 0 ] && command -v curl >/dev/null 2>&1; then
  TARBALL="handoff_${OS}_${ARCH}.tar.gz"
  URL="https://github.com/${REPO}/releases/latest/download/${TARBALL}"
  echo "==> Checking for prebuilt binary (${OS}/${ARCH}) at ${URL}..."
  if curl -fsSL "$URL" -o "$TMP_DIR/$TARBALL" 2>/dev/null; then
    tar -xzf "$TMP_DIR/$TARBALL" -C "$TMP_DIR" handoff
    INSTALLED=1
  fi
fi

# 5. Fallback: build via `go install`
if [ "$INSTALLED" -eq 0 ]; then
  if command -v go >/dev/null 2>&1; then
    echo "==> Building via go install github.com/${REPO}@latest..."
    GOBIN="$TMP_DIR" go install "github.com/${REPO}@latest"
    INSTALLED=1
  else
    echo "Error: Could not download prebuilt binary and 'go' toolchain is not installed." >&2
    exit 1
  fi
fi

# 6. Install binary with 0755 permissions into user-space INSTALL_DIR
mv "$TMP_DIR/handoff" "$INSTALL_DIR/handoff"
chmod 0755 "$INSTALL_DIR/handoff"
echo "✓ Installed CLI binary : $INSTALL_DIR/handoff"

# 7. Install agent skills in user-space (~/.gemini/config/skills & ~/.claude/commands)
if [ "$INSTALL_SKILLS" = "1" ]; then
  "$INSTALL_DIR/handoff" skill install
fi

# 8. Check PATH without mutating user dotfiles
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*)
    echo "✓ $INSTALL_DIR is already on your PATH."
    ;;
  *)
    echo ""
    echo "Note: $INSTALL_DIR is not on your PATH yet. Add this line to your ~/.zshrc or ~/.bashrc:"
    echo "  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac

echo ""
echo "Done! Try running:"
echo "  handoff sessions"
echo "  handoff takeover"
