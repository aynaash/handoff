package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aynaash/handoff/internal/knowledge"
	"github.com/spf13/cobra"
)

var knowledgeDiffCmd = &cobra.Command{
	Use:   "diff <id>",
	Short: "Show how an entry's files changed since it was last confirmed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openKnowledge()
		if err != nil {
			return err
		}
		e, err := s.Get(args[0])
		if err != nil {
			return err
		}
		changes, err := s.Changes(e)
		if err != nil {
			return err
		}
		if flagKnowledgeJSON {
			return printJSON(os.Stdout, noteChangesJSON{noteJSON: toNoteJSON(s, e, true), Files: changes})
		}
		printChanges(os.Stdout, e, changes)
		return nil
	},
}

var knowledgeCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "List the entries this branch puts in doubt, compared with --base",
	Long: `List the entries whose files changed on this branch and that nobody has confirmed since.

Meant for pull requests. It compares the files as they are now with the commit where the branch
left --base, and exits 0 whether or not it finds any.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, entries, err := loadKnowledge()
		if err != nil {
			return err
		}
		doubts, err := s.DoubtsSince(entries, flagKnowledgeBase)
		if err != nil {
			return err
		}
		if flagKnowledgeJSON {
			out := make([]doubtJSON, len(doubts))
			for i, d := range doubts {
				out[i] = doubtJSON{noteChangesJSON{toNoteJSON(s, d.Entry, true), d.Files}, d.New}
			}
			return printJSON(os.Stdout, map[string]any{"base": flagKnowledgeBase, "notes": out})
		}
		printDoubts(os.Stdout, doubts)
		return nil
	},
}

// noteJSON is an entry as other programs read it. Adding fields is fine; renaming or removing one breaks them.
type noteJSON struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Status  string   `json:"status,omitempty"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Body    string   `json:"body,omitempty"`
	Tags    []string `json:"tags"`
	Paths   []string `json:"paths"`
	// Changed lists the paths that differ from when the entry was confirmed
	Changed []string `json:"changed"`
}

type noteChangesJSON struct {
	noteJSON
	Files []knowledge.FileChange `json:"files"`
}

type doubtJSON struct {
	noteChangesJSON
	// New is false when the entry was in doubt before this branch
	New bool `json:"new"`
}

func toNoteJSON(s *knowledge.Store, e *knowledge.Entry, withBody bool) noteJSON {
	// Empty lists rather than null, so readers need no special case
	n := noteJSON{ID: e.ID, Kind: e.Kind, Status: e.Status, Title: e.Title, Summary: e.Summary,
		Tags: append([]string{}, e.Tags...), Paths: []string{}, Changed: append([]string{}, s.Stale(e)...)}
	for _, a := range e.Anchors {
		n.Paths = append(n.Paths, a.Path)
	}
	if withBody {
		n.Body = e.Body
	}
	return n
}

func notesJSON(s *knowledge.Store, entries []*knowledge.Entry, withBody bool) map[string]any {
	out := make([]noteJSON, len(entries))
	for i, e := range entries {
		out[i] = toNoteJSON(s, e, withBody)
	}
	return map[string]any{"notes": out}
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printChanges(w io.Writer, e *knowledge.Entry, changes []knowledge.FileChange) {
	fmt.Fprintf(w, "%s\n%s\n", e.Title, e.Summary)
	if len(changes) == 0 {
		fmt.Fprintln(w, "\nThis entry is not tied to any file.")
	}
	for _, c := range changes {
		switch {
		case c.State == knowledge.FileSame:
			fmt.Fprintf(w, "\n%s: not changed since this was confirmed\n", c.Path)
		case c.Since == "":
			fmt.Fprintf(w, "\n%s: %s, but the confirmed version is not in git, so there is nothing to compare\n", c.Path, c.State)
		case c.Approximate && c.Diff == "":
			fmt.Fprintf(w, "\n%s: changed between confirming the entry and committing it in %.8s, and not since\n", c.Path, c.Since)
		case c.Approximate:
			fmt.Fprintf(w, "\n%s: %s. The confirmed version was never committed, so this compares with %.8s, the commit that saved the entry\n\n%s", c.Path, c.State, c.Since, c.Diff)
		default:
			fmt.Fprintf(w, "\n%s: %s since %.8s\n\n%s", c.Path, c.State, c.Since, c.Diff)
		}
	}
}

func printDoubts(w io.Writer, doubts []knowledge.Doubt) {
	if len(doubts) == 0 {
		fmt.Fprintln(w, "This branch puts no entries in doubt.")
		return
	}
	for _, d := range doubts {
		paths := make([]string, len(d.Files))
		for i, f := range d.Files {
			paths[i] = f.Path
		}
		already := ""
		if !d.New {
			already = " (already in doubt before this branch)"
		}
		fmt.Fprintf(w, "- %s [%s] %s%s\n  Changed: %s\n", d.Entry.ID, d.Entry.Kind, d.Entry.Summary, already, strings.Join(paths, ", "))
	}
	fmt.Fprintln(w, "\nSee what changed with: handoff knowledge diff <id>\nIf it is still true: handoff knowledge confirm <id>")
}
