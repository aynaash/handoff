package cmd

import (
	"fmt"

	"github.com/aynaash/handoff/internal/webui"
	"github.com/spf13/cobra"
)

var (
	flagUIPort   int
	flagUINoOpen bool
)

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Launch the local Handoff Web UI on http://localhost:4044 to browse sessions, thought processes, and diffs",
	RunE: func(cmd *cobra.Command, args []string) error {
		ws, err := resolveWorkspace()
		if err != nil {
			return err
		}

		srv := &webui.Server{
			Registry:      registry,
			WorkspacePath: ws,
			Port:          flagUIPort,
		}

		fmt.Printf("Handoff Web UI running at http://localhost:%d\n", flagUIPort)
		fmt.Printf("Workspace : %s\n", ws)
		fmt.Printf("Press Ctrl+C to stop.\n")
		return srv.Start(!flagUINoOpen)
	},
}

func init() {
	uiCmd.Flags().IntVarP(&flagUIPort, "port", "p", 4044, "Port to serve the local Handoff UI on")
	uiCmd.Flags().BoolVar(&flagUINoOpen, "no-open", false, "Do not automatically open the browser")
	rootCmd.AddCommand(uiCmd)
}
