---
id: release-in-this-order
kind: convention
title: Release in this order
summary: Set the version in cmd/update.go, install.sh and plugin.json, push main, wait for CI to pass, and only then push the tag.
tags:
    - release
anchors:
    - path: cmd/update.go
      hash: dc8baaff4ab2
    - path: .github/workflows/ci.yml
      hash: bd0324aef401
sources:
    - agent: claude
      session: 6a17e007-0bbb-4f12-8ae9-2724fb907de4
      date: "2026-12-18"
---

The tag builds and publishes the release at once, and handoff update gives it to everyone. A tag on a commit that fails CI leaves a version number with no release.

go install has no build flags, so it reports the version written in cmd/update.go. A test checks that plugin.json has the same one.
