package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	flagFilterClaude  bool
	flagInspectSessID string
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

		count := 0
		for _, s := range sessions {
			if flagFilterClaude && !usedClaude(s.ModelsUsed) && s.Provider != "claude" {
				continue
			}
			models := "default"
			if len(s.ModelsUsed) > 0 {
				models = strings.Join(s.ModelsUsed, ", ")
			}
			fmt.Printf("- [%s] %s | %s\n", s.UpdatedAt.Format("2006-01-02 15:04"), s.ID[:min(8, len(s.ID))], s.Title)
			fmt.Printf("  Workspace: %s | Steps: %d | Models: %s\n", s.WorkspacePath, s.StepCount, models)
			count++
			if count >= 15 {
				break
			}
		}
		if count == 0 {
			fmt.Println("No matching sessions found.")
		}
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

		events, artifacts, err := adp.CollectEvents(*target)
		if err != nil {
			return err
		}

		cp := engine.BuildCheckpoint(*target, events, artifacts)
		fmt.Print(engine.RenderMarkdown(cp))
		fmt.Println("\n" + strings.TrimSpace(engine.VerifyRepository(cp)))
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
	_ = time.RFC3339
	sessionsCmd.Flags().BoolVar(&flagFilterClaude, "claude", false, "Filter to sessions that used Claude models")
	inspectCmd.Flags().BoolVar(&flagFilterClaude, "claude", false, "Inspect the most recent session that used Claude")
	inspectCmd.Flags().StringVarP(&flagInspectSessID, "session", "s", "", "Session ID (or prefix) to inspect")
	rootCmd.AddCommand(sessionsCmd)
	rootCmd.AddCommand(inspectCmd)
}
