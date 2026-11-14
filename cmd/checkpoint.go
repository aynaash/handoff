package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"path/filepath"

	"github.com/spf13/cobra"
)

var flagSessionID string

var checkpointCmd = &cobra.Command{
	Use:   "checkpoint",
	Short: "Capture current agent session & repo state into a portable handoff (.handoff/)",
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
			return fmt.Errorf("no %s sessions found for workspace %s", adp.Name(), ws)
		}

		var target model.SessionMeta
		if flagSessionID != "" {
			found := false
			for _, s := range sessions {
				if s.ID == flagSessionID {
					target = s
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("session %q not found in workspace %s", flagSessionID, ws)
			}
		} else {
			target = sessions[0]
		}

		events, artifacts, err := adp.CollectEvents(target)
		if err != nil {
			return fmt.Errorf("collect session events: %w", err)
		}

		cp := engine.BuildCheckpoint(target, events, artifacts)
		handoffDir, err := engine.Save(ws, cp, events)
		if err != nil {
			return fmt.Errorf("save handoff: %w", err)
		}

		fmt.Printf("Checkpoint saved: %s\n", cp.ID)
		fmt.Printf("  Session      : %s (%s)\n", target.Title, target.ID)
		fmt.Printf("  Events       : %d normalized events (%d commands, %d failures)\n", len(events), len(cp.Commands), len(cp.Failures))
		fmt.Printf("  Files Edited : %d agent-modified files\n", len(cp.AgentModifiedFiles))
		fmt.Printf("  Markdown     : %s\n", filepath.Join(handoffDir, "latest.md"))
		fmt.Printf("  Events JSON  : %s\n", filepath.Join(handoffDir, "events.json"))
		return nil
	},
}

func init() {
	checkpointCmd.Flags().StringVarP(&flagSessionID, "session", "s", "", "Specific session/conversation ID to checkpoint (defaults to latest)")
	rootCmd.AddCommand(checkpointCmd)
}
