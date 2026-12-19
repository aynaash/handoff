---
id: do-not-ask-for-notes-in-an-extra-turn
kind: pitfall
title: Do not ask for new notes in an extra turn
summary: Asking the agent at the end whether anything is worth noting made it answer only that, and buried its real summary.
tags:
    - plugin
    - hooks
anchors:
    - path: cmd/hook.go
      hash: 63922edf6924
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

The first version asked from the Stop hook. The last thing the user saw was "Nothing from this change needs a note". The request now comes with the first edit, so the answer is part of the normal reply.

The Stop hook is only for notes that this session's edits put in doubt and nobody has checked.
