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

### Claude Code

Install the plugin from inside Claude Code. It needs Handoff 0.6.0 or later:

```
/plugin install handoff --marketplace aynaash/handoff
```

In a repository that has a `.knowledge/` folder, the plugin does three things:

- **When a session starts,** Claude gets the goals and one line per note.
- **When Claude reads a file,** it gets that file's notes in full, before it edits anything.
- **When Claude finishes,** if its changes put a note in doubt, it is asked to check that note against the new code. It confirms the note or offers you a rewrite.

Claude is also asked to propose new notes when it learns something the code does not show. It is told to save them only if you agree.

In other repositories the plugin does nothing. To start, ask Claude to write the first note.

We gave Claude Haiku a task that would have brought back the double charge in the example above. Without the plugin it made the change in all three runs and mentioned the risk afterwards. With the plugin it stopped in all three, cited the note and asked first. That is one small test on one example, not a benchmark.

### Other agents

`handoff mcp` serves the notes over the [Model Context Protocol](https://modelcontextprotocol.io). Add a stdio server with the command `handoff` and the argument `mcp`. To use it in Claude Code without the plugin:

```bash
claude mcp add handoff -- handoff mcp
```

| Tool | What the agent uses it for |
| --- | --- |
| `knowledge_overview` | Start a session: goals, then every note in one line |
| `notes_for` | Read the notes on a file before editing it |
| `get_note` | Read one note in full |
| `doubtful_notes` | After editing, find the notes whose files changed |
| `note_changes` | See how a note's files changed since it was confirmed |
| `confirm_notes` | Mark notes that are still true |
| `write_notes` | Save what the next person could not work out from the code |

The server tells agents when to use each tool, but whether they do is up to the agent. The plugin hands over the notes without being asked. Neither one blocks an edit, and the plugin can miss a file that is read in an unusual way, such as through a script.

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
handoff knowledge diff <id>           # how a note's files changed since it was confirmed
handoff knowledge check --base main   # the notes this branch puts in doubt
handoff knowledge confirm <id>        # still true
handoff knowledge add < notes.json    # create or update notes
handoff knowledge move <id> next      # move a goal forward
```

`context`, `diff` and `check` take `--json` for other programs.

A note keeps a hash of each file, not a copy, so `diff` looks through git for the version that matches. If that version was never committed, it compares with the commit that saved the note and says so.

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
plugins/handoff/        the Claude Code plugin
```

Run the tests with `go test ./...`.

## License

Handoff is free to use, at work too. Its source is here to read, change and share under the [Functional Source License](LICENSE.md) (FSL-1.1-MIT). The one thing you can't do is offer it to others in a commercial product or service that competes with Handoff or with what we build on it.

Two years after each version comes out, that version becomes MIT.

Versions 0.1.0 to 0.5.0 were released under MIT and stay that way.
