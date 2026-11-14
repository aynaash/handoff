package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/engine"
	"time"

	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show active/recent coding sessions and engineering state for this workspace",
	RunE: func(cmd *cobra.Command, args []string) error {
		ws, err := resolveWorkspace()
		if err != nil {
			return err
		}
		adp, err := resolveAdapter()
		if err != nil {
			return err
		}

		sessions, err := adp.DiscoverSessions(ws)
		if err != nil {
			return fmt.Errorf("discover %s sessions: %w", adp.Name(), err)
		}
		if len(sessions) == 0 {
			fmt.Printf("No %s sessions found for workspace: %s\n", adp.Name(), ws)
			return nil
		}

		latest := sessions[0]
		events, artifacts, err := adp.CollectEvents(latest)
		if err != nil {
			return fmt.Errorf("collect events for session %s: %w", latest.ID, err)
		}

		cp := engine.BuildCheckpoint(latest, events, artifacts)

		fmt.Printf("Agent Provider : %s\n", adp.Name())
		fmt.Printf("Workspace      : %s\n", ws)
		fmt.Printf("Latest Session : %s\n", latest.ID)
		fmt.Printf("Title          : %s\n", latest.Title)
		fmt.Printf("Status         : %s (%d steps, updated %s)\n", latest.Status, latest.StepCount, latest.UpdatedAt.Format(time.RFC3339))
		fmt.Printf("Prompts        : %d\n", len(cp.RecentPrompts))
		fmt.Printf("Files Touched  : %d\n", len(cp.AgentModifiedFiles))
		fmt.Printf("Commands Run   : %d (%d failed)\n", len(cp.Commands), len(cp.Failures))

		if len(sessions) > 1 {
			fmt.Printf("\nOther sessions in this workspace (%d):\n", len(sessions)-1)
			for _, s := range sessions[1:min(6, len(sessions))] {
				fmt.Printf("  - %s | %s (%d steps)\n", s.ID, s.Title, s.StepCount)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
