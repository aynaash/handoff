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

var (
	flagKnowledgeSession string
	flagKnowledgeStale   bool
	flagKnowledgeJSON    bool
	flagKnowledgeBase    string
)

var knowledgeCmd = &cobra.Command{
	Use:     "knowledge",
	Aliases: []string{"k"},
	Short:   "Keep what agents and people learn about this codebase in .knowledge/",
}

var knowledgeContextCmd = &cobra.Command{
	Use:   "context [path...]",
	Short: "Print what to know before working: an index, or full entries for the given paths",
	RunE: func(cmd *cobra.Command, args []string) error {
		s, entries, err := loadKnowledge()
		if err != nil {
			return err
		}
		if len(args) == 0 {
			if flagKnowledgeJSON {
				return printJSON(os.Stdout, notesJSON(s, entries, false))
			}
			printOverview(os.Stdout, s, entries)
			return nil
		}
		for i, p := range args {
			if args[i], err = fromWorkspace(p); err != nil {
				return err
			}
		}
		if entries, err = s.For(entries, args); err != nil {
			return err
		}
		if flagKnowledgeJSON {
			return printJSON(os.Stdout, notesJSON(s, entries, true))
		}
		if len(entries) == 0 {
			fmt.Println("No knowledge recorded for these paths.")
		}
		for _, e := range entries {
			printEntry(os.Stdout, s, e)
		}
		return nil
	},
}

var knowledgeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List entries (--stale for those whose files have changed)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, entries, err := loadKnowledge()
		if err != nil {
			return err
		}
		if flagKnowledgeStale {
			kept := entries[:0]
			for _, e := range entries {
				if len(s.Stale(e)) > 0 {
					kept = append(kept, e)
				}
			}
			entries = kept
		}
		printIndex(os.Stdout, s, entries)
		return nil
	},
}

var knowledgeShowCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "Print one entry in full",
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
		printEntry(os.Stdout, s, e)
		return nil
	},
}

var knowledgeAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Create or update entries from a JSON array on stdin",
	Long:  knowledgeAddHelp(),
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openKnowledge()
		if err != nil {
			return err
		}
		var drafts []knowledge.Draft
		dec := json.NewDecoder(cmd.InOrStdin())
		dec.DisallowUnknownFields()
		if err := dec.Decode(&drafts); err != nil {
			return fmt.Errorf("read entries from stdin: %w", err)
		}
		src := knowledge.Source{Session: flagKnowledgeSession}
		// --agent has a default, so record it only when it was actually given
		if cmd.Flags().Changed("agent") {
			src.Agent = flagAgent
		}
		results, err := s.Add(drafts, src)
		if err != nil {
			return err
		}
		for _, r := range results {
			verb := "Updated"
			if r.Created {
				verb = "Created"
			}
			fmt.Printf("%s %s/%s.md\n", verb, knowledge.DirName, r.Entry.ID)
			if len(r.Redacted) > 0 {
				fmt.Printf("  Redacted: %s\n", strings.Join(r.Redacted, ", "))
			}
		}
		return nil
	},
}

var knowledgeMoveCmd = &cobra.Command{
	Use:   "move <goal-id> <next|done|dropped>",
	Short: "Move a goal forward: idea, next, then done or dropped",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openKnowledge()
		if err != nil {
			return err
		}
		e, err := s.Move(args[0], args[1])
		if err != nil {
			return err
		}
		fmt.Printf("%s is now %s\n", e.ID, e.Status)
		return nil
	},
}

var knowledgeConfirmCmd = &cobra.Command{
	Use:   "confirm <id>...",
	Short: "Mark entries as still true after their files changed",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openKnowledge()
		if err != nil {
			return err
		}
		for _, id := range args {
			if _, err := s.Confirm(id); err != nil {
				return err
			}
			fmt.Printf("Confirmed %s\n", id)
		}
		return nil
	},
}

func openKnowledge() (*knowledge.Store, error) {
	ws, err := resolveWorkspace()
	if err != nil {
		return nil, err
	}
	return knowledge.Open(ws)
}

func loadKnowledge() (*knowledge.Store, []*knowledge.Entry, error) {
	s, err := openKnowledge()
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.List()
	if err != nil {
		if len(entries) == 0 {
			return nil, nil, err
		}
		fmt.Fprintf(os.Stderr, "Skipped unreadable entries:\n%v\n", err)
	}
	return s, entries, nil
}

// printOverview is what an agent reads first: where the project stands, then what is known.
func printOverview(w io.Writer, s *knowledge.Store, entries []*knowledge.Entry) {
	groups := map[string][]*knowledge.Entry{}
	for _, e := range entries {
		key := "known"
		if e.Kind == "goal" {
			key = e.Status
		}
		groups[key] = append(groups[key], e)
	}
	printed := false
	for _, g := range []struct{ key, title string }{
		{knowledge.StatusDone, "Done so far"},
		{knowledge.StatusNext, "Next, unless the user says otherwise"},
		{knowledge.StatusIdea, "Ideas for later, do not start these unasked"},
		{"known", "What to know"},
	} {
		if len(groups[g.key]) == 0 {
			continue
		}
		if printed {
			fmt.Fprintln(w)
		}
		printed = true
		fmt.Fprintf(w, "# %s\n\n", g.title)
		printIndex(w, s, groups[g.key])
	}
	if !printed {
		fmt.Fprintln(w, "No entries.")
	}
}

func printIndex(w io.Writer, s *knowledge.Store, entries []*knowledge.Entry) {
	if len(entries) == 0 {
		fmt.Fprintln(w, "No entries.")
		return
	}
	for _, e := range entries {
		mark := ""
		if len(s.Stale(e)) > 0 {
			mark = " (files changed, check before relying on it)"
		}
		fmt.Fprintf(w, "- %s [%s] %s%s\n", e.ID, e.Kind, e.Summary, mark)
	}
}

func printEntry(w io.Writer, s *knowledge.Store, e *knowledge.Entry) {
	kind := e.Kind
	if e.Status != "" {
		kind += " (" + e.Status + ")"
	}
	fmt.Fprintf(w, "## %s\n\n%s · %s\n", e.Title, kind, e.ID)
	if len(e.Anchors) > 0 {
		paths := make([]string, len(e.Anchors))
		for i, a := range e.Anchors {
			paths[i] = a.Path
		}
		fmt.Fprintf(w, "Files: %s\n", strings.Join(paths, ", "))
	}
	if stale := s.Stale(e); len(stale) > 0 {
		fmt.Fprintf(w, "Changed since this was confirmed, check before relying on it: %s\n", strings.Join(stale, ", "))
	}
	fmt.Fprintf(w, "\n%s\n", e.Summary)
	if e.Body != "" {
		fmt.Fprintf(w, "\n%s\n", e.Body)
	}
	fmt.Fprintln(w)
}

func knowledgeAddHelp() string {
	var b strings.Builder
	b.WriteString("Create or update entries from a JSON array on stdin. Reusing an id updates that entry.\n\n")
	b.WriteString("Each item: kind, title, summary (required); id, body, files, tags, and status for goals (optional).\n")
	b.WriteString("File paths are relative to the repository root. Omit files for repo-wide knowledge.\n\nKinds:\n")
	for _, k := range knowledge.Kinds {
		fmt.Fprintf(&b, "  %-11s %s\n", k.Name, k.Use)
	}
	return b.String()
}

func init() {
	knowledgeAddCmd.Flags().StringVarP(&flagKnowledgeSession, "session", "s", "", "Session ID the knowledge came from")
	knowledgeListCmd.Flags().BoolVar(&flagKnowledgeStale, "stale", false, "Only entries whose files changed since they were confirmed")
	for _, c := range []*cobra.Command{knowledgeContextCmd, knowledgeDiffCmd, knowledgeCheckCmd} {
		c.Flags().BoolVar(&flagKnowledgeJSON, "json", false, "Print JSON for other programs to read")
	}
	knowledgeCheckCmd.Flags().StringVar(&flagKnowledgeBase, "base", "main", "The branch or commit this work started from")
	knowledgeCmd.AddCommand(knowledgeDiffCmd, knowledgeCheckCmd, knowledgeContextCmd, knowledgeListCmd, knowledgeShowCmd, knowledgeAddCmd, knowledgeMoveCmd, knowledgeConfirmCmd)
	rootCmd.AddCommand(knowledgeCmd)
}
