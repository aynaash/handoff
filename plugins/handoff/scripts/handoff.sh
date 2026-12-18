#!/bin/sh
# Find handoff even when the installer's folder is not on PATH
PATH="$PATH:$HOME/.local/bin"
exec handoff "$@"
