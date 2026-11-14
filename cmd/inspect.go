package cmd

import (
	"fmt"
	"strings"

	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"github.com/spf13/cobra"
)

var (
	flagFilterClaude    bool
	flagInspectSessID   string
	flagInspectMarkdown bool
	flagInspectDiff     bool
	flagInspectThoughts int
	flagInspectFiles    int
	flagSessionsLimit   int
)

var sessionsCmd = &cobra.Command{
	Use:   "sessions",
	Short: "List recent coding sessions across all projects on this machine",
	RunE: func(cmd *cobra.Command, args []string) error {
		adp, err := resolveAdapter()
		if err != nil {
			return err
		}
		// Pass empty workspacePath to discover across all projects
		sessions, err := adp.DiscoverSessions("")
		if err != nil {
			return err
		}

		var filtered []model.SessionMeta
		for _, s := range sessions {
			if flagFilterClaude && !usedClaude(s.ModelsUsed) && s.Provider != "claude" {
				continue
			}
			filtered = append(filtered, s)
		}

		if len(filtered) == 0 {
			fmt.Println("No matching sessions found.")
			return nil
		}

		fmt.Print(engine.RenderSessionsTUI(filtered, flagSessionsLimit))
		return nil
	},
}

var inspectCmd = &cobra.Command{
	Use:   "inspect",
	Short: "Inspect the thought process, changed files, and unfinished state of the latest session",
	RunE: func(cmd *cobra.Command, args []string) error {
		adp, err := resolveAdapter()
		if err != nil {
			return err
		}

		ws := ""
		if cmd.Flags().Changed("dir") {
			ws, err = resolveWorkspace()
			if err != nil {
				return err
			}
		}

		sessions, err := adp.DiscoverSessions(ws)
		if err != nil {
			return err
		}

		var target *model.SessionMeta
		for i := range sessions {
			s := &sessions[i]
			if flagInspectSessID != "" {
				if strings.HasPrefix(s.ID, flagInspectSessID) {
					target = s
					break
				}
				continue
			}
			if flagFilterClaude && !usedClaude(s.ModelsUsed) && s.Provider != "claude" {
				continue
			}
			target = s
			break
		}

		if target == nil {
			return fmt.Errorf("no matching session found")
		}

		var siblings []model.SessionMeta
		for _, s := range sessions {
			if s.WorkspacePath != "" && s.WorkspacePath == target.WorkspacePath {
				siblings = append(siblings, s)
			}
		}

		events, artifacts, err := adp.CollectEvents(*target)
		if err != nil {
			return err
		}

		cp := engine.BuildCheckpoint(*target, events, artifacts)
		if flagInspectMarkdown {
			fmt.Print(engine.RenderMarkdown(cp))
			fmt.Println("\n" + strings.TrimSpace(engine.VerifyRepository(cp)))
			return nil
		}

		opts := engine.InspectOptions{
			ShowFullDiffs: flagInspectDiff,
			MaxThoughts:   flagInspectThoughts,
			MaxFiles:      flagInspectFiles,
			MaxCommands:   8,
		}
		fmt.Print(engine.RenderInspectTUI(cp, siblings, opts))
		return nil
	},
}

func usedClaude(models []string) bool {
	for _, m := range models {
		if strings.Contains(strings.ToLower(m), "claude") {
			return true
		}
	}
	return false
}

func init() {
	sessionsCmd.Flags().BoolVar(&flagFilterClaude, "claude", false, "Filter to sessions that used Claude models")
	sessionsCmd.Flags().IntVarP(&flagSessionsLimit, "limit", "n", 15, "Maximum number of sessions to display")

	inspectCmd.Flags().BoolVar(&flagFilterClaude, "claude", false, "Inspect the most recent session that used Claude")
	inspectCmd.Flags().StringVarP(&flagInspectSessID, "session", "s", "", "Session ID (or prefix) to inspect")
	inspectCmd.Flags().BoolVarP(&flagInspectMarkdown, "markdown", "m", false, "Output raw Markdown instead of structured TUI")
	inspectCmd.Flags().BoolVar(&flagInspectDiff, "diff", false, "Show full unified git diffs inline")
	inspectCmd.Flags().IntVar(&flagInspectThoughts, "thoughts", 8, "Number of recent thought steps to show")
	inspectCmd.Flags().IntVar(&flagInspectFiles, "files", 12, "Number of agent-modified files to show")

	rootCmd.AddCommand(sessionsCmd)
	rootCmd.AddCommand(inspectCmd)
}
