---
id: hooks-never-get-in-the-way
kind: convention
title: A hook never gets in the agent's way
summary: The hook script always exits 0, says nothing in repositories without notes, and reports a missing or old Handoff once, at the start of a session.
tags:
    - plugin
    - hooks
anchors:
    - path: plugins/handoff/scripts/hook.sh
      hash: c2be69800e22
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

The hooks run on every read, edit and shell command. A non-zero exit would show an error each time for anyone whose Handoff is missing or older than 0.6.0, which has no hook command.

In `claude -p` the last message is the program's output, so the hook does not ask for another turn there. It tells by CLAUDE_CODE_ENTRYPOINT being sdk-cli, which we saw in practice and did not find in the docs.
