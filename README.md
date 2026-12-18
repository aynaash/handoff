# Handoff

**When an AI agent changes your code, Handoff keeps the reason next to the code and tells you when that reason may no longer be true.**

In March an agent made payment retries reuse the same key, because customers were being charged twice. In July another agent opens the file, sees nothing about that, and changes it back. The first session is closed, and its reasons closed with it.

Handoff stores reasons like that as notes in your repository. Agents read the notes on a file before they edit it. When the file changes, the note is flagged until someone checks it.

It also lets you, or another agent, [take over an unfinished session](#take-over-an-unfinished-session).

It is a single command line program. It runs on your machine and needs no account.

## Install

On macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/aynaash/handoff/main/install.sh | sh
```

This installs to `~/.local/bin` without `sudo`, and adds the Handoff skill for Claude Code and Antigravity.

With Go 1.25 or later:

```bash
GOBIN="$HOME/.local/bin" go install github.com/aynaash/handoff@latest
handoff skill install
```

Run `handoff update` to get the latest release. [INSTALL.md](./INSTALL.md) lists every file the installer writes.

## Connect your agent

`handoff mcp` serves the notes over the [Model Context Protocol](https://modelcontextprotocol.io). For Claude Code, run this in your repository:

```bash
claude mcp add handoff -- handoff mcp
```

For any other agent that supports MCP, add a stdio server with the command `handoff` and the argument `mcp`.

| Tool | What the agent uses it for |
| --- | --- |
| `knowledge_overview` | Start a session: goals, then every note in one line |
| `notes_for` | Read the notes on a file before editing it |
| `get_note` | Read one note in full |
| `doubtful_notes` | After editing, find the notes whose files changed |
| `confirm_notes` | Mark notes that are still true |
| `write_notes` | Save what the next person could not work out from the code |

The server tells agents when to use each tool. Whether they do is up to the agent: nothing blocks an edit if the notes were not read.

## How a note works

A note is a markdown file in `.knowledge/`, committed with your code:

```markdown
---
id: retries-reuse-the-same-key
kind: decision
title: Retries reuse the same key
summary: Every retry of a charge sends the same idempotency key, so a customer is charged once.
anchors:
    - path: billing/charge.ts
      hash: 47cefe615565
sources:
    - date: "2026-12-18"
---

A new key per attempt charged customers twice when Stripe timed out.
```

The hash records what `billing/charge.ts` looked like when the note was last confirmed. After someone edits that file:

```console
$ handoff knowledge context billing/charge.ts
## Retries reuse the same key

decision · retries-reuse-the-same-key
Files: billing/charge.ts
Changed since this was confirmed, check before relying on it: billing/charge.ts

Every retry of a charge sends the same idempotency key, so a customer is charged once.

A new key per attempt charged customers twice when Stripe timed out.
```

Read the note against the new code. If it is still true, confirm it. If not, rewrite it.

A flag means the file changed. It does not mean the note is wrong, and any edit to the file sets it, even a harmless one.

### Commands

```bash
handoff knowledge context             # goals, then every note in one line
handoff knowledge context <path>      # the notes on a file or folder, in full
handoff knowledge list --stale        # notes whose files changed
handoff knowledge confirm <id>        # still true
handoff knowledge add < notes.json    # create or update notes
handoff knowledge move <id> next      # move a goal forward
```

A note is one of seven kinds: decision, convention, concept, business, pitfall, change or goal. `handoff knowledge add --help` explains each one and the JSON format.

Common kinds of secret, such as API keys, tokens and email addresses, are removed when Handoff writes a note. That is a safety net, so still read notes before you commit them.

## Take over an unfinished session

When an agent hits a usage limit, starts looping, or you want to write the rest yourself, Handoff reads the session from your machine and shows what was asked, what the agent did, which files changed and which commands failed. It reads Claude Code and Antigravity sessions.

![The Handoff web page: sessions on the left, and the last request, a failed command and the final output of one session on the right](./docs/assets/handoff-ui-poc.jpg)

```bash
# Continue it yourself
handoff takeover                  # a short brief for this project
handoff takeover --claude         # your latest Claude Code session in any project
handoff takeover --claude --open  # and open the changed files in $EDITOR

# Look closer
handoff sessions                  # recent sessions in every project
handoff inspect --claude          # prompts, steps, diffs and failures
handoff ui                        # the same in a browser, at localhost:4044

# Give it to another agent
handoff checkpoint                # save the state to .handoff/
handoff resume --agent claude     # check the repository, then continue in Claude Code
```

Add `--dry-run` to `resume` to see what would happen first.

## Project layout

```text
cmd/                    the commands
internal/knowledge/     the note store and its checks
internal/adapter/       reads Claude Code and Antigravity sessions
internal/engine/        builds checkpoints and takeover briefs
internal/git/           collects diffs and repository state
internal/webui/         the page at localhost:4044
```

Run the tests with `go test ./...`.

## License

Handoff is free to use, at work too. Its source is here to read, change and share under the [Functional Source License](LICENSE.md) (FSL-1.1-MIT). The one thing you can't do is offer it to others in a commercial product or service that competes with Handoff or with what we build on it.

Two years after each version comes out, that version becomes MIT.

Versions 0.1.0 to 0.5.0 were released under MIT and stay that way.
