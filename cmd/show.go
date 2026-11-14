package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var showCmd = &cobra.Command{
	Use:   "show",
	Short: "Display the latest portable handoff markdown (.handoff/latest.md)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ws, err := resolveWorkspace()
		if err != nil {
			return err
		}
		mdPath := filepath.Join(ws, ".handoff", "latest.md")
		data, err := os.ReadFile(mdPath)
		if err != nil {
			return fmt.Errorf("no handoff checkpoint found at %s (run `handoff checkpoint` first)", mdPath)
		}
		fmt.Print(string(data))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(showCmd)
}
