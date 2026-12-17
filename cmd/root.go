// Package cmd implements the handoff CLI commands.
package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/adapter/antigravity"
	"github.com/aynaash/handoff/internal/adapter/claude"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	flagAgent   string
	flagWorkDir string
	registry    *adapter.Registry
)

var rootCmd = &cobra.Command{
	Use:   "handoff",
	Short: "Universal continuity layer for AI-assisted software engineering",
	Long: `Handoff (Agent Trace) captures observable engineering activity from an AI coding session
(prompts, tool calls, file modifications, git diffs, terminal commands, and errors)
so another coding agent can verify and resume the work seamlessly.`,
}

func init() {
	registry = adapter.NewRegistry(
		antigravity.New(),
		claude.New(),
	)

	rootCmd.PersistentFlags().StringVarP(&flagAgent, "agent", "a", "antigravity", "Agent adapter (antigravity, claude)")
	rootCmd.PersistentFlags().StringVarP(&flagWorkDir, "dir", "d", ".", "Target workspace directory")
}

func resolveWorkspace() (string, error) {
	if flagWorkDir == "" || flagWorkDir == "." {
		return os.Getwd()
	}
	return filepath.Abs(flagWorkDir)
}

func resolveAdapter() (adapter.Adapter, error) {
	return registry.Get(flagAgent)
}

// Execute runs the root Cobra command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// fromWorkspace makes a path typed by the user absolute, relative to --dir.
func fromWorkspace(p string) (string, error) {
	if filepath.IsAbs(p) {
		return p, nil
	}
	ws, err := resolveWorkspace()
	if err != nil {
		return "", err
	}
	return filepath.Join(ws, p), nil
}
