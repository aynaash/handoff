---
id: a-flag-means-changed-not-wrong
kind: concept
title: A flag means the file changed, not that the note is wrong
summary: A note stores a hash of each file it explains and is flagged on any change to them, even a harmless one, so attach notes to files that change rarely.
tags:
    - knowledge
anchors:
    - path: internal/knowledge/store.go
      hash: 791d046c5a2e
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

This is simple and never misses a change, but it gives false alarms. If flags are often wrong, people will learn to ignore them. That is the main risk to the product, so count false alarms before making the check stricter or looser.

Always say "changed since it was confirmed". Never say the note is wrong.
