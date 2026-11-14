package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"github.com/aynaash/handoff/internal/webui"
	"github.com/spf13/cobra"
)

var (
	flagTakeoverOpen   bool
	flagTakeoverUI     bool
	flagTakeoverEditor string
	flagTakeoverClaude bool
	flagTakeoverSessID string
)

var takeoverCmd = &cobra.Command{
	Use:   "takeover",
	Short: "Human developer takeover: view a compact summary card, open modified files in your editor (-o), or launch the :4044 UI (-u)",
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

		// Find sibling sessions in the same workspace
		var siblings []model.SessionMeta
		for _, s := range sessions {
			if s.WorkspacePath == target.WorkspacePath {
				siblings = append(siblings, s)
			}
		}

		events, artifacts, err := adp.CollectEvents(*target)
		if err != nil {
			return err
		}

		cp := engine.BuildCheckpoint(*target, events, artifacts)
		fmt.Print(engine.RenderTakeoverBrief(cp, siblings))

		var filesToOpen []string
		for _, f := range cp.AgentModifiedFiles {
			abs := f
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(cp.Session.WorkspacePath, f)
			}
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

		fmt.Printf("Next Steps:\n")
		fmt.Printf("  • Browse UI (:4044) : handoff ui -d %s\n", cp.Session.WorkspacePath)
		if len(filesToOpen) > 0 {
			maxFiles := min(6, len(filesToOpen))
			fmt.Printf("  • Open in Editor    : cd %s && %s %s\n",
				cp.Session.WorkspacePath, editor, strings.Join(filesToOpen[:maxFiles], " "))
		}
		fmt.Printf("  • Resume in Claude  : handoff checkpoint -d %s && handoff resume -d %s --agent claude\n",
			cp.Session.WorkspacePath, cp.Session.WorkspacePath)

		if flagTakeoverUI {
			srv := &webui.Server{
				Registry:      registry,
				WorkspacePath: cp.Session.WorkspacePath,
				Port:          4044,
			}
			fmt.Printf("\nOpening http://localhost:4044/?session=%s ...\n", cp.Session.ID)
			return srv.Start(true)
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
	takeoverCmd.Flags().BoolVarP(&flagTakeoverUI, "ui", "u", false, "Launch the clean Web UI on http://localhost:4044 for this session")
	takeoverCmd.Flags().StringVarP(&flagTakeoverEditor, "editor", "e", "", "Editor binary to launch with --open (defaults to $EDITOR or nvim)")
	takeoverCmd.Flags().BoolVar(&flagTakeoverClaude, "claude", false, "Take over the most recent session that used Claude")
	takeoverCmd.Flags().StringVarP(&flagTakeoverSessID, "session", "s", "", "Session ID (or prefix) to take over")
	rootCmd.AddCommand(takeoverCmd)
}
