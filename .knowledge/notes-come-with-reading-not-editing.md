---
id: notes-come-with-reading-not-editing
kind: decision
title: Notes come with reading a file, not editing it
summary: The plugin shows a file's notes after the first read of it, because a hook that runs before an edit reaches the model only together with the edit's result.
tags:
    - plugin
    - hooks
anchors:
    - path: plugins/handoff/hooks/hooks.json
      hash: ba3c036fadf2
    - path: cmd/hook.go
      hash: 63922edf6924
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

Claude Code's hook docs say text from a PreToolUse hook appears next to the tool result. Notes sent before an edit would arrive after the edit was made. Claude normally reads a file before editing it, so PostToolUse on Read is early enough.

Agents also read files with cat, sed or grep, so Bash commands that name a file count as reading it. In our first test run the agent used cat, and a hook on Read alone would have missed it.
