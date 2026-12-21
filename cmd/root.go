// Package cmd implements the handoff CLI commands.
package cmd

import (
	"errors"
	"fmt"
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/adapter/antigravity"
	"github.com/aynaash/handoff/internal/adapter/claude"
	"github.com/aynaash/handoff/internal/model"
	"os"
	"path/filepath"
	"sort"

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

	rootCmd.PersistentFlags().StringVarP(&flagAgent, "agent", "a", "antigravity", "Agent to use: antigravity or claude. Commands that read sessions look at both unless you set it")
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

// agentChosen reports whether the user named an agent with --agent.
func agentChosen() bool {
	return rootCmd.PersistentFlags().Changed("agent")
}

// discoverSessions finds sessions newest first: from the agent named with --agent, or from every agent.
// Most computers have only one of the agents, so an agent that fails is an error only if none has sessions.
func discoverSessions(workspacePath string) ([]model.SessionMeta, error) {
	adapters := registry.All()
	if agentChosen() {
		adp, err := resolveAdapter()
		if err != nil {
			return nil, err
		}
		adapters = []adapter.Adapter{adp}
	}

	var sessions []model.SessionMeta
	var errs []error
	for _, adp := range adapters {
		found, err := adp.DiscoverSessions(workspacePath)
		if err != nil {
			errs = append(errs, fmt.Errorf("discover %s sessions: %w", adp.Name(), err))
			continue
		}
		sessions = append(sessions, found...)
	}
	if len(sessions) == 0 {
		return nil, errors.Join(errs...)
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
	return sessions, nil
}

// collectEvents reads a session with the agent it came from.
func collectEvents(s model.SessionMeta) ([]model.Event, []string, error) {
	adp, err := registry.Get(s.Provider)
	if err != nil {
		return nil, nil, err
	}
	return adp.CollectEvents(s)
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
