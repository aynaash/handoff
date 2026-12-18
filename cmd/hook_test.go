package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/aynaash/handoff/internal/knowledge"
)

type hookRepo struct {
	t           *testing.T
	root, state string
	store       *knowledge.Store
}

func newHookRepo(t *testing.T, notes ...knowledge.Draft) *hookRepo {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, ".git/HEAD", "")
	writeFile(t, root, "billing/charge.ts", "sameKey\n")
	writeFile(t, root, "other.ts", "x\n")
	s, err := knowledge.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) > 0 {
		if _, err := s.Add(notes, knowledge.Source{}); err != nil {
			t.Fatal(err)
		}
	}
	return &hookRepo{t, root, t.TempDir(), s}
}

func (r *hookRepo) send(in hookInput) string {
	r.t.Helper()
	if in.SessionID == "" {
		in.SessionID = "s1"
	}
	in.Cwd = r.root
	out, err := answerHook(in, r.root, r.state)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

func (r *hookRepo) tool(name, file string) string {
	r.t.Helper()
	in := hookInput{Event: "PostToolUse", ToolName: name}
	in.ToolInput.FilePath = filepath.Join(r.root, file)
	return r.send(in)
}

var (
	keyNote  = knowledge.Draft{ID: "same-key", Kind: "decision", Title: "Same key", Summary: "Retries reuse the key.", Body: "A new key charged twice.", Files: []string{"billing/charge.ts"}}
	wideNote = knowledge.Draft{ID: "plain-words", Kind: "convention", Title: "Plain words", Summary: "Write plainly."}
)

func TestHookGivesNotesOnFirstRead(t *testing.T) {
	r := newHookRepo(t, keyNote, wideNote)
	got := r.tool("Read", "billing/charge.ts")
	if !strings.Contains(got, "A new key charged twice.") || strings.Contains(got, "plain-words") {
		t.Fatalf("want the file's note and not the repo-wide one, got:\n%s", got)
	}
	if got := r.tool("Read", "billing/charge.ts"); got != "" {
		t.Errorf("the same note was shown twice:\n%s", got)
	}
	if got := r.tool("Read", "other.ts"); got != "" {
		t.Errorf("a file with no notes should be silent, got:\n%s", got)
	}

	// A subagent starts with an empty conversation
	in := hookInput{Event: "PostToolUse", ToolName: "Read", AgentID: "sub"}
	in.ToolInput.FilePath = filepath.Join(r.root, "billing/charge.ts")
	if r.send(in) == "" {
		t.Error("a subagent was not shown the note")
	}

	// After a summary the note may be gone from the conversation
	if got := r.send(hookInput{Event: "SessionStart", Source: "compact"}); !strings.Contains(got, "plain-words") {
		t.Errorf("overview is missing the repo-wide note:\n%s", got)
	}
	if r.tool("Read", "billing/charge.ts") == "" {
		t.Error("the note was not shown again after compaction")
	}
}

func TestHookSeesFilesNamedInShellCommands(t *testing.T) {
	r := newHookRepo(t, keyNote)
	run := func(command string) string {
		in := hookInput{Event: "PostToolUse", ToolName: "Bash"}
		in.ToolInput.Command = command
		return r.send(in)
	}
	if got := run("ls && cat other/charge.ts billing/charge.tsx"); got != "" {
		t.Errorf("another file matched:\n%s", got)
	}
	if got := run("cd " + r.root + ` && sed -n '1,20p' "billing/charge.ts" | head`); !strings.Contains(got, "A new key charged twice.") {
		t.Errorf("no note for a file read with sed, got: %q", got)
	}
	if got := r.send(hookInput{Event: "Stop"}); got != "" {
		t.Errorf("asked after only reading:\n%s", got)
	}
	// Changed by a shell command or a formatter, with no edit tool involved
	writeFile(t, r.root, "billing/charge.ts", "newKey\n")
	if got := r.send(hookInput{Event: "Stop"}); !strings.Contains(got, "same-key") {
		t.Errorf("missed a change made outside the edit tools, got: %q", got)
	}
}

func TestHookStaysSilent(t *testing.T) {
	r := newHookRepo(t)
	if got := r.send(hookInput{Event: "SessionStart"}) + r.tool("Edit", "other.ts") + r.send(hookInput{Event: "Stop"}); got != "" {
		t.Errorf("a repository without notes should be silent, got:\n%s", got)
	}

	r = newHookRepo(t, keyNote)
	if got := r.send(hookInput{Event: "Stop"}); got != "" {
		t.Errorf("a session that changed nothing was asked:\n%s", got)
	}
	in := hookInput{Event: "PostToolUse", ToolName: "Read"}
	in.ToolInput.FilePath = filepath.Join(t.TempDir(), "elsewhere.ts")
	if got := r.send(in); got != "" {
		t.Errorf("a file outside the repository gave:\n%s", got)
	}
}

func TestHookAsksOnceBeforeStopping(t *testing.T) {
	r := newHookRepo(t, keyNote)
	r.tool("Read", "billing/charge.ts")
	writeFile(t, r.root, "billing/charge.ts", "newKey\n")
	if got := r.tool("Edit", "billing/charge.ts"); !strings.Contains(got, "propose it as a note") {
		t.Errorf("the first edit should invite a note, got: %q", got)
	}
	if got := r.tool("Edit", "billing/charge.ts"); got != "" {
		t.Errorf("invited twice:\n%s", got)
	}

	if got := r.send(hookInput{Event: "Stop", headless: true}) + r.send(hookInput{Event: "Stop", StopHookActive: true}); got != "" {
		t.Fatalf("asked when it must not:\n%s", got)
	}
	got := r.send(hookInput{Event: "Stop"})
	if !strings.Contains(got, "same-key") {
		t.Fatalf("want the doubtful note, got:\n%s", got)
	}
	if got := r.send(hookInput{Event: "Stop"}); got != "" {
		t.Errorf("asked twice:\n%s", got)
	}
	if got := r.send(hookInput{Event: "Stop", SessionID: "s2"}); got != "" {
		t.Errorf("another session was asked about these edits:\n%s", got)
	}
}

func TestHookDoesNotAskAboutOthersDoubtfulNotes(t *testing.T) {
	r := newHookRepo(t, keyNote)
	writeFile(t, r.root, "billing/charge.ts", "changed before this session\n")
	r.tool("Write", "other.ts")
	if got := r.send(hookInput{Event: "Stop"}); got != "" {
		t.Errorf("asked about a note this session did not touch:\n%s", got)
	}
}

func TestHookTextStaysUnderTheLimit(t *testing.T) {
	var notes []knowledge.Draft
	for i := range 80 {
		notes = append(notes, knowledge.Draft{ID: fmt.Sprintf("n%d", i), Kind: "pitfall", Title: "Long", Summary: strings.Repeat("é", 120),
			Body: strings.Repeat("ü ", 1500), Files: []string{"billing/charge.ts"}})
	}
	r := newHookRepo(t, notes...)
	for _, got := range []string{r.send(hookInput{Event: "SessionStart"}), r.tool("Read", "billing/charge.ts")} {
		if n := utf8.RuneCountInString(got); n > hookTextLimit || !strings.Contains(got, "The rest is cut") {
			t.Errorf("%d characters, ends with: %q", n, got[len(got)-80:])
		}
	}
}

func TestPluginVersionMatches(t *testing.T) {
	data, err := os.ReadFile("../plugins/handoff/.claude-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if want := `"version": "` + strings.TrimPrefix(Version, "v") + `"`; !strings.Contains(string(data), want) {
		t.Errorf("plugin.json should have %s", want)
	}
}
