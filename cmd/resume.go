package cmd

import (
	"fmt"
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"strings"

	"github.com/spf13/cobra"
)

var (
	flagResumeDryRun bool
	flagResumePrint  bool
	flagResumePrompt string
)

var resumeCmd = &cobra.Command{
	Use:   "resume",
	Short: "Verify repository state and resume from the latest checkpoint in the target agent (--agent claude|antigravity)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ws, err := resolveWorkspace()
		if err != nil {
			return err
		}

		targetAdapter, err := resolveAdapter()
		if err != nil {
			return err
		}

		cp, err := engine.LoadCheckpoint(ws)
		if err != nil {
			return err
		}

		verification := engine.VerifyRepository(cp)

		fmt.Printf("Resuming Checkpoint : %s (captured from %s)\n", cp.ID, cp.SourceAgent)
		fmt.Printf("Target Agent        : %s\n\n", targetAdapter.Name())
		fmt.Println(strings.TrimSpace(verification))
		fmt.Println()

		res, err := targetAdapter.Resume(cp, verification, adapter.ResumeOptions{
			WorkspacePath: ws,
			DryRun:        flagResumeDryRun,
			PrintOnly:     flagResumePrint,
			ExtraPrompt:   flagResumePrompt,
		})
		if err != nil {
			return err
		}

		fmt.Printf("Context File : %s\n", res.ContextFile)
		fmt.Printf("Command      : %s\n", strings.Join(res.Command, " "))
		if res.Output != "" {
			fmt.Printf("\n--- %s Output ---\n%s\n", targetAdapter.Name(), res.Output)
		}
		return nil
	},
}

func init() {
	resumeCmd.Flags().BoolVar(&flagResumeDryRun, "dry-run", false, "Prepare resume context and print the target agent command without executing it")
	resumeCmd.Flags().BoolVarP(&flagResumePrint, "print", "p", false, "Run target agent in non-interactive print mode (e.g. `claude -p`)")
	resumeCmd.Flags().StringVar(&flagResumePrompt, "prompt", "", "Custom instruction to pass to the resuming agent")
	rootCmd.AddCommand(resumeCmd)
}
