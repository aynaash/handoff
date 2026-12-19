---
id: mcp-stdout-is-the-protocol
kind: pitfall
title: Nothing may print to stdout in handoff mcp
summary: In handoff mcp, stdout carries the protocol, so messages for people go to stderr and shared print functions take a writer.
tags:
    - mcp
anchors:
    - path: cmd/mcp.go
      hash: 1f1c9019fc26
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

One stray line on stdout breaks the connection for the agent. This is why printOverview, printIndex and printEntry take an io.Writer instead of calling fmt.Println.
