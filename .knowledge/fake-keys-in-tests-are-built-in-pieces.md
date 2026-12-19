---
id: fake-keys-in-tests-are-built-in-pieces
kind: convention
title: Fake keys in tests are built in pieces
summary: Join fake secrets from parts in test code, so secret scanners do not take them for real keys in this public repository.
tags:
    - secrets
    - tests
anchors:
    - path: internal/knowledge/redact.go
      hash: 4d7c87e2344d
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

For example "sk_" + "live_" + strings.Repeat("a1", 12). A whole Stripe-shaped string in a test was caught before it was pushed.

Add a test for every new pattern in redact.go. Stripe keys were written to notes unredacted until a test showed it.
