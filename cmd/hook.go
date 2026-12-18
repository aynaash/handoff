package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aynaash/handoff/internal/knowledge"
	"github.com/spf13/cobra"
)

// Claude Code keeps 10,000 characters of a hook's text. Stay under it, or the agent gets only a preview.
const hookTextLimit = 9000

var hookCmd = &cobra.Command{
	Use:    "hook",
	Short:  "Answer a Claude Code hook event from stdin (used by the Handoff plugin)",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var in hookInput
		if err := json.NewDecoder(cmd.InOrStdin()).Decode(&in); err != nil {
			return fmt.Errorf("read hook event: %w", err)
		}
		// The agent can change directory, so prefer the project it was started in
		dir := os.Getenv("CLAUDE_PROJECT_DIR")
		if dir == "" {
			dir = in.Cwd
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		// In `claude -p` the last message is the program's output, so do not add a turn after it
		in.headless = os.Getenv("CLAUDE_CODE_ENTRYPOINT") == "sdk-cli"
		out, err := answerHook(in, dir, filepath.Join(cache, "handoff", "sessions"))
		if err != nil || out == "" {
			return err
		}
		return writeHookContext(cmd.OutOrStdout(), in.Event, out)
	},
}

type hookInput struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	AgentID   string `json:"agent_id"`
	Cwd       string `json:"cwd"`
	Source    string `json:"source"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Command      string `json:"command"`
	} `json:"tool_input"`
	StopHookActive bool `json:"stop_hook_active"`

	headless bool
}

func writeHookContext(w io.Writer, event, text string) error {
	return json.NewEncoder(w).Encode(map[string]any{
		"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": text},
	})
}

// answerHook returns what to tell the agent, or "" to stay out of the way.
func answerHook(in hookInput, dir, stateDir string) (string, error) {
	if in.SessionID == "" || dir == "" {
		return "", nil
	}
	s, err := knowledge.Open(dir)
	if err != nil {
		return "", err
	}
	// Say nothing in repositories that do not keep notes
	if _, err := os.Stat(filepath.Join(s.Root, knowledge.DirName)); err != nil {
		return "", nil
	}
	entries, err := listNotes(s)
	if err != nil {
		return "", err
	}
	state := hookState{dir: filepath.Join(stateDir, shortHash(s.Root+"\x00"+in.SessionID))}

	switch in.Event {
	case "SessionStart":
		pruneHookState(stateDir, 14*24*time.Hour)
		// The conversation was emptied or summarized, so notes shown before may be gone from it
		state.forget("shown")
		return sessionStartText(s, entries), nil
	case "PostToolUse":
		return fileTouched(in, s, entries, state)
	case "Stop":
		if in.StopHookActive || in.headless {
			return "", nil
		}
		return beforeStopping(s, entries, state)
	}
	return "", nil
}

func sessionStartText(s *knowledge.Store, entries []*knowledge.Entry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("This repository keeps notes in .knowledge/. The notes on a file arrive when you read that file. " +
		"This is the overview, the same as the knowledge_overview tool returns.\n\n")
	printOverview(&b, s, entries)
	return fit(b.String(), "The rest is cut. Call knowledge_overview to see all of it.")
}

// fileTouched gives the notes on a file the first time it is read, before any edit to it,
// and remembers which files the session edited.
func fileTouched(in hookInput, s *knowledge.Store, entries []*knowledge.Entry, state hookState) (string, error) {
	var notes []*knowledge.Entry
	if in.ToolName == "Bash" {
		// Agents also read files with cat, sed or grep
		notes = namedIn(entries, in.ToolInput.Command)
	} else {
		p := in.ToolInput.FilePath
		if p == "" {
			p = in.ToolInput.NotebookPath
		}
		if p == "" {
			return "", nil
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(in.Cwd, p)
		}
		var err error
		if notes, err = s.For(entries, []string{p}); err != nil {
			return "", nil // outside the repository
		}
	}
	edited := in.ToolName != "Read" && in.ToolName != "Bash"

	var fresh []*knowledge.Entry
	for _, e := range notes {
		// Repo-wide notes are in the overview already
		if len(e.Anchors) == 0 {
			continue
		}
		if edited {
			if _, err := state.first("edited", e.ID); err != nil {
				return "", err
			}
		}
		// A subagent has its own conversation and has not seen what the main one was shown
		isNew, err := state.first("shown", in.AgentID+"\x00"+e.ID)
		if err != nil {
			return "", err
		}
		if isNew {
			fresh = append(fresh, e)
		}
		// Matching its files now and not later means they changed, whatever tool did it
		if len(s.Stale(e)) == 0 {
			if _, err := state.first("matched", e.ID); err != nil {
				return "", err
			}
		}
	}
	var b strings.Builder
	if edited && !in.headless {
		// Asked here rather than when the agent stops, so the answer is part of its normal reply
		isNew, err := state.first("asked", "")
		if err != nil {
			return "", err
		}
		if isNew {
			b.WriteString(keepWhatYouLearn)
		}
	}
	if len(fresh) == 0 {
		return strings.TrimSpace(b.String()), nil
	}
	if edited {
		b.WriteString("This repository has notes on the file you just changed. Check the change against them.\n\n")
	} else {
		b.WriteString("This repository has notes on this file.\n\n")
	}
	for _, e := range fresh {
		var one strings.Builder
		printEntry(&one, s, e)
		// Past the limit, name the rest rather than cutting a note in half
		if utf8.RuneCountInString(b.String())+utf8.RuneCountInString(one.String()) > hookTextLimit-1500 {
			fmt.Fprintf(&b, "- %s: %s (too long to show here, call get_note)\n", e.ID, e.Summary)
			continue
		}
		b.WriteString(one.String())
	}
	return fit(b.String(), "The rest is cut. Call notes_for with this path."), nil
}

// namedIn returns the notes whose files a shell command names. Names such as index.ts repeat
// across a repository, so the folder has to match too.
func namedIn(entries []*knowledge.Entry, command string) []*knowledge.Entry {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune(" \t\n\"'`;|&<>()=,:", r) }) {
		words[folderAndName(filepath.ToSlash(filepath.Clean(w)))] = true
	}
	var out []*knowledge.Entry
	for _, e := range entries {
		for _, a := range e.Anchors {
			if words[folderAndName(a.Path)] {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

func folderAndName(p string) string {
	parts := strings.Split(p, "/")
	return strings.Join(parts[max(0, len(parts)-2):], "/")
}

const keepWhatYouLearn = "This repository keeps notes for whoever works on it next. If this work shows something they could not " +
	"work out from the code, such as a reason, a rejected option or a trap, propose it as a note in a line or two at the end of your reply, " +
	"and save it with write_notes only if the user agrees. If there is nothing like that, do not mention it.\n\n"

// beforeStopping asks about notes this session's edits put in doubt, once per note.
func beforeStopping(s *knowledge.Store, entries []*knowledge.Entry, state hookState) (string, error) {
	var b strings.Builder
	for _, e := range entries {
		changed := s.Stale(e)
		if len(changed) == 0 || !(state.has("edited", e.ID) || state.has("matched", e.ID)) {
			continue
		}
		isNew, err := state.first("asked", e.ID)
		if err != nil {
			return "", err
		}
		if !isNew {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("Files changed in this session have notes that nobody has checked against the new code:\n\n")
		}
		fmt.Fprintf(&b, "- %s: %s (%s)\n", e.ID, e.Summary, strings.Join(changed, ", "))
	}
	if b.Len() == 0 {
		return "", nil
	}
	b.WriteString("\nSee what changed with note_changes and read each note against the code. If it is still true, call confirm_notes. " +
		"If it is not, tell the user what changed and offer to rewrite it with write_notes.")
	return fit(b.String(), "The rest is cut. Call doubtful_notes to see all of it."), nil
}

// hookState remembers what a session was told. Each fact is an empty file, created
// exclusively, so hooks running at the same time cannot overwrite each other.
type hookState struct{ dir string }

func (h hookState) path(group, key string) string {
	return filepath.Join(h.dir, group, shortHash(key))
}

// first records key and reports whether it was new.
func (h hookState) first(group, key string) (bool, error) {
	p := h.path(group, key)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if os.IsExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, f.Close()
}

func (h hookState) has(group, key string) bool {
	_, err := os.Stat(h.path(group, key))
	return err == nil
}

func (h hookState) forget(group string) { _ = os.RemoveAll(filepath.Join(h.dir, group)) }

// pruneHookState removes sessions untouched for longer than age. Failing to is harmless.
func pruneHookState(stateDir string, age time.Duration) {
	sessions, err := os.ReadDir(stateDir)
	if err != nil {
		return
	}
	for _, d := range sessions {
		if info, err := d.Info(); err == nil && time.Since(info.ModTime()) > age {
			_ = os.RemoveAll(filepath.Join(stateDir, d.Name()))
		}
	}
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:12])
}

// fit cuts text at a line end so that it and the notice stay within the limit.
func fit(s, notice string) string {
	s = strings.TrimRight(s, "\n")
	if utf8.RuneCountInString(s) <= hookTextLimit {
		return s
	}
	cut := string([]rune(s)[:hookTextLimit-utf8.RuneCountInString(notice)-2])
	if i := strings.LastIndexByte(cut, '\n'); i > 0 {
		cut = cut[:i]
	}
	return cut + "\n\n" + notice
}

func init() {
	rootCmd.AddCommand(hookCmd)
}
