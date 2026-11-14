package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var (
	flagTakeoverOpen   bool
	flagTakeoverEditor string
	flagTakeoverClaude bool
	flagTakeoverSessID string
)

var takeoverCmd = &cobra.Command{
	Use:   "takeover",
	Short: "Human developer takeover: view a concise engineering brief and optionally open modified files in your editor",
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
		} else if flagTakeoverSessID == "" && !flagTakeoverClaude {
			ws, _ = resolveWorkspace()
		}

		sessions, err := adp.DiscoverSessions(ws)
		if err != nil || len(sessions) == 0 {
			// Fall back to global discovery if current dir has no sessions
			sessions, err = adp.DiscoverSessions("")
			if err != nil {
				return err
			}
		}

		var target *model.SessionMeta
		for i := range sessions {
			s := &sessions[i]
			if flagTakeoverSessID != "" {
				if strings.HasPrefix(s.ID, flagTakeoverSessID) {
					target = s
					break
				}
				continue
			}
			if flagTakeoverClaude && !usedClaude(s.ModelsUsed) && s.Provider != "claude" {
				continue
			}
			target = s
			break
		}

		if target == nil {
			return fmt.Errorf("no matching session found for takeover")
		}

		events, artifacts, err := adp.CollectEvents(*target)
		if err != nil {
			return err
		}

		cp := engine.BuildCheckpoint(*target, events, artifacts)
		fmt.Print(engine.RenderTakeoverBrief(cp))

		// Collect existing workspace files modified by the agent
		var filesToOpen []string
		for _, f := range cp.AgentModifiedFiles {
			abs := f
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(cp.Session.WorkspacePath, f)
			}
			// Only open files inside the workspace that exist on disk
			if strings.HasPrefix(abs, cp.Session.WorkspacePath) {
				if _, err := os.Stat(abs); err == nil {
					rel, err := filepath.Rel(cp.Session.WorkspacePath, abs)
					if err == nil {
						filesToOpen = append(filesToOpen, rel)
					}
				}
			}
		}

		editor := flagTakeoverEditor
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		if editor == "" {
			editor = "nvim"
		}

		if len(filesToOpen) > 0 {
			maxFiles := min(8, len(filesToOpen))
			fmt.Printf("Quick Editor Takeover Command:\n  cd %s && %s %s\n",
				cp.Session.WorkspacePath, editor, strings.Join(filesToOpen[:maxFiles], " "))
		}

		if flagTakeoverOpen && len(filesToOpen) > 0 {
			maxFiles := min(8, len(filesToOpen))
			c := exec.Command(editor, filesToOpen[:maxFiles]...)
			c.Dir = cp.Session.WorkspacePath
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			return c.Run()
		}

		return nil
	},
}

func init() {
	takeoverCmd.Flags().BoolVarP(&flagTakeoverOpen, "open", "o", false, "Open the agent-modified files directly in your editor ($EDITOR / nvim)")
	takeoverCmd.Flags().StringVarP(&flagTakeoverEditor, "editor", "e", "", "Editor binary to launch with --open (defaults to $EDITOR or nvim)")
	takeoverCmd.Flags().BoolVar(&flagTakeoverClaude, "claude", false, "Take over the most recent session that used Claude")
	takeoverCmd.Flags().StringVarP(&flagTakeoverSessID, "session", "s", "", "Session ID (or prefix) to take over")
	rootCmd.AddCommand(takeoverCmd)
}
