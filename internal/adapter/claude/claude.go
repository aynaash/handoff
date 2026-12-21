// Package claude implements the Agent Trace adapter for Anthropic's Claude Code CLI/IDE.
package claude

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Adapter extracts session state from Claude Code transcripts and resumes sessions via the `claude` CLI.
type Adapter struct {
	DataDir   string
	BinaryBin string
}

// New creates a new Claude Code adapter pointing to ~/.claude (or CLAUDE_CONFIG_DIR).
func New() *Adapter {
	dataDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dataDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dataDir = filepath.Join(home, ".claude")
		} else {
			dataDir = ".claude"
		}
	}

	bin := "claude"
	if p, err := exec.LookPath("claude"); err == nil {
		bin = p
	} else if home, err := os.UserHomeDir(); err == nil {
		bunClaude := filepath.Join(home, ".bun", "bin", "claude")
		if _, err := os.Stat(bunClaude); err == nil {
			bin = bunClaude
		}
	}

	return &Adapter{
		DataDir:   dataDir,
		BinaryBin: bin,
	}
}

// Name returns the provider identifier.
func (a *Adapter) Name() string {
	return "claude"
}

var nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)

// EncodeWorkspaceSlug converts an absolute path like /Users/hersi/Developer/my.app
// into Claude Code's project directory slug (-Users-hersi-Developer-my-app).
// Claude Code replaces every non-alphanumeric character, not only separators.
func EncodeWorkspaceSlug(absWorkspace string) string {
	return nonAlphanumeric.ReplaceAllString(filepath.Clean(absWorkspace), "-")
}

// maxRecentSessions limits how many transcripts are read when looking across all projects.
const maxRecentSessions = 100

// DiscoverSessions locates Claude Code JSONL transcripts for the workspace.
// If workspacePath is empty, it returns recent sessions across all projects.
func (a *Adapter) DiscoverSessions(workspacePath string) ([]model.SessionMeta, error) {
	if workspacePath == "" {
		return a.discoverAllProjects()
	}
	absPath, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace path: %w", err)
	}

	slug := EncodeWorkspaceSlug(absPath)
	projDir := filepath.Join(a.DataDir, "projects", slug)

	entries, err := os.ReadDir(projDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read claude project dir (%s): %w", projDir, err)
	}

	var sessions []model.SessionMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		sessionID := strings.TrimSuffix(entry.Name(), ".jsonl")
		fullPath := filepath.Join(projDir, entry.Name())
		info, err := entry.Info()
		var modTime time.Time
		if err == nil {
			modTime = info.ModTime()
		}

		title, stepCount := summarizeClaudeTranscript(fullPath, sessionID)
		sessions = append(sessions, model.SessionMeta{
			ID:            sessionID,
			Provider:      a.Name(),
			Title:         title,
			WorkspacePath: absPath,
			StepCount:     stepCount,
			Status:        "RECORDED",
			UpdatedAt:     modTime,
			TranscriptDir: projDir,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
	return sessions, nil
}

// discoverAllProjects returns the newest sessions of every project. It sorts by file time
// before opening anything, because transcripts can add up to gigabytes.
func (a *Adapter) discoverAllProjects() ([]model.SessionMeta, error) {
	root := filepath.Join(a.DataDir, "projects")
	projects, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read claude projects dir (%s): %w", root, err)
	}

	var found []model.SessionMeta
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		dir := filepath.Join(root, project.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue // one unreadable project shouldn't hide the others
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".jsonl") {
				continue
			}
			info, err := file.Info()
			if err != nil {
				continue
			}
			found = append(found, model.SessionMeta{
				ID:            strings.TrimSuffix(file.Name(), ".jsonl"),
				Provider:      a.Name(),
				Status:        "RECORDED",
				UpdatedAt:     info.ModTime(),
				TranscriptDir: dir,
			})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].UpdatedAt.After(found[j].UpdatedAt)
	})

	var sessions []model.SessionMeta
	for _, s := range found {
		if len(sessions) == maxRecentSessions {
			break
		}
		path := filepath.Join(s.TranscriptDir, s.ID+".jsonl")
		// The folder's name can't be turned back into a path, so the transcript has to say it
		if s.WorkspacePath = transcriptCwd(path); s.WorkspacePath == "" {
			continue
		}
		s.Title, s.StepCount = summarizeClaudeTranscript(path, s.ID)
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// transcriptCwd returns the folder a session started in, or "" if its transcript doesn't say.
func transcriptCwd(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		var line claudeLine
		if err := json.Unmarshal(scanner.Bytes(), &line); err == nil && line.Cwd != "" {
			return line.Cwd
		}
	}
	return ""
}

type claudeLine struct {
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Cwd       string          `json:"cwd"`
	Message   json.RawMessage `json:"message"`
}

type claudeMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type claudeContentBlock struct {
	Type      string                 `json:"type"`
	Text      string                 `json:"text,omitempty"`
	Thinking  string                 `json:"thinking,omitempty"`
	ID        string                 `json:"id,omitempty"`
	Name      string                 `json:"name,omitempty"`
	Input     map[string]interface{} `json:"input,omitempty"`
	ToolUseID string                 `json:"tool_use_id,omitempty"`
	Content   interface{}            `json:"content,omitempty"`
	IsError   bool                   `json:"is_error,omitempty"`
}

// CollectEvents parses a Claude Code JSONL session transcript into normalized model.Event records.
func (a *Adapter) CollectEvents(session model.SessionMeta) ([]model.Event, []string, error) {
	transcriptPath := filepath.Join(session.TranscriptDir, session.ID+".jsonl")
	if _, err := os.Stat(transcriptPath); err != nil {
		slug := EncodeWorkspaceSlug(session.WorkspacePath)
		transcriptPath = filepath.Join(a.DataDir, "projects", slug, session.ID+".jsonl")
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open claude transcript (%s): %w", transcriptPath, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)

	var events []model.Event
	// Map tool_use_id -> index in events slice so tool_result can attach output/exit status
	pendingToolUses := make(map[string]int)
	stepIdx := 0

	for scanner.Scan() {
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		var line claudeLine
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			continue
		}

		ts, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
		var msg claudeMessage
		if len(line.Message) > 0 {
			_ = json.Unmarshal(line.Message, &msg)
		}

		switch line.Type {
		case "user":
			// Content can be a plain string or an array of content blocks (including tool_result)
			var plainText string
			if err := json.Unmarshal(msg.Content, &plainText); err == nil {
				plainText = strings.TrimSpace(plainText)
				if plainText != "" {
					stepIdx++
					events = append(events, model.Event{
						StepIndex: stepIdx,
						Timestamp: ts,
						Type:      model.EventPrompt,
						Summary:   firstLine(plainText, 100),
						Content:   plainText,
						Status:    "DONE",
					})
				}
				continue
			}

			var blocks []claudeContentBlock
			if err := json.Unmarshal(msg.Content, &blocks); err == nil {
				for _, blk := range blocks {
					switch blk.Type {
					case "text":
						txt := strings.TrimSpace(blk.Text)
						if txt != "" {
							stepIdx++
							events = append(events, model.Event{
								StepIndex: stepIdx,
								Timestamp: ts,
								Type:      model.EventPrompt,
								Summary:   firstLine(txt, 100),
								Content:   txt,
								Status:    "DONE",
							})
						}
					case "tool_result":
						if evIdx, ok := pendingToolUses[blk.ToolUseID]; ok {
							outStr := formatToolResultContent(blk.Content)
							if len(outStr) > 600 {
								outStr = outStr[:600] + "\n... (truncated)"
							}
							exitCode := 0
							if blk.IsError {
								exitCode = 1
							}
							events[evIdx].ExitCode = &exitCode
							events[evIdx].Content = outStr
							if blk.IsError && events[evIdx].Type == model.EventCommandExec {
								stepIdx++
								events = append(events, model.Event{
									StepIndex: stepIdx,
									Timestamp: ts,
									Type:      model.EventError,
									ToolName:  events[evIdx].ToolName,
									Command:   events[evIdx].Command,
									ExitCode:  &exitCode,
									Summary:   fmt.Sprintf("Command failed: %s", events[evIdx].Summary),
									Content:   outStr,
									Status:    "ERROR",
								})
							}
						}
					}
				}
			}

		case "assistant":
			var blocks []claudeContentBlock
			if err := json.Unmarshal(msg.Content, &blocks); err != nil {
				continue
			}

			var textParts, thinkingParts []string
			for _, blk := range blocks {
				switch blk.Type {
				case "text":
					if strings.TrimSpace(blk.Text) != "" {
						textParts = append(textParts, strings.TrimSpace(blk.Text))
					}
				case "thinking":
					if strings.TrimSpace(blk.Thinking) != "" {
						thinkingParts = append(thinkingParts, strings.TrimSpace(blk.Thinking))
					}
				}
			}

			if len(textParts) > 0 || len(thinkingParts) > 0 {
				stepIdx++
				combinedText := strings.Join(textParts, "\n")
				combinedThinking := strings.Join(thinkingParts, "\n")
				summary := firstLine(combinedText, 100)
				if summary == "" {
					summary = firstLine(combinedThinking, 100)
				}
				events = append(events, model.Event{
					StepIndex: stepIdx,
					Timestamp: ts,
					Type:      model.EventResponse,
					Summary:   summary,
					Content:   combinedText,
					Thinking:  combinedThinking,
					Status:    "DONE",
				})
			}

			for _, blk := range blocks {
				if blk.Type != "tool_use" {
					continue
				}
				stepIdx++
				switch blk.Name {
				case "Bash":
					cmdStr := strVal(blk.Input["command"])
					desc := strVal(blk.Input["description"])
					if desc == "" {
						desc = firstLine(cmdStr, 80)
					}
					evIdx := len(events)
					exitZero := 0
					events = append(events, model.Event{
						StepIndex: stepIdx,
						Timestamp: ts,
						Type:      model.EventCommandExec,
						ToolName:  "Bash",
						Summary:   desc,
						Command:   cmdStr,
						ExitCode:  &exitZero,
						Status:    "DONE",
					})
					if blk.ID != "" {
						pendingToolUses[blk.ID] = evIdx
					}

				case "Write", "Edit", "MultiEdit":
					filePath := strVal(blk.Input["file_path"])
					evIdx := len(events)
					events = append(events, model.Event{
						StepIndex: stepIdx,
						Timestamp: ts,
						Type:      model.EventFileMod,
						ToolName:  blk.Name,
						FilePath:  filePath,
						Summary:   fmt.Sprintf("%s: %s", blk.Name, filepath.Base(filePath)),
						Status:    "DONE",
					})
					if blk.ID != "" {
						pendingToolUses[blk.ID] = evIdx
					}

				default:
					filePath := strVal(blk.Input["file_path"])
					summary := blk.Name
					if filePath != "" {
						summary = fmt.Sprintf("%s: %s", blk.Name, filepath.Base(filePath))
					}
					evIdx := len(events)
					events = append(events, model.Event{
						StepIndex: stepIdx,
						Timestamp: ts,
						Type:      model.EventToolCall,
						ToolName:  blk.Name,
						FilePath:  filePath,
						Summary:   summary,
						Status:    "DONE",
					})
					if blk.ID != "" {
						pendingToolUses[blk.ID] = evIdx
					}
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("scan claude transcript: %w", err)
	}

	return events, nil, nil
}

// Resume prepares the handoff markdown and invokes (or dry-runs) the `claude` CLI.
func (a *Adapter) Resume(cp *model.Checkpoint, verificationReport string, opts adapter.ResumeOptions) (*adapter.ResumeResult, error) {
	ws := opts.WorkspacePath
	if ws == "" {
		ws = cp.Session.WorkspacePath
	}

	handoffDir := filepath.Join(ws, ".handoff")
	if err := os.MkdirAll(handoffDir, 0o755); err != nil {
		return nil, fmt.Errorf("create .handoff dir: %w", err)
	}

	var sysPrompt strings.Builder
	sysPrompt.WriteString("You are resuming an unfinished software engineering session handed off from another coding agent via Agent Trace (handoff).\n\n")
	sysPrompt.WriteString(engine.RenderMarkdown(cp))
	sysPrompt.WriteString("\n" + verificationReport + "\n")

	contextFile := filepath.Join(handoffDir, "claude-resume.md")
	if err := os.WriteFile(contextFile, []byte(sysPrompt.String()), 0o644); err != nil {
		return nil, fmt.Errorf("write claude resume context: %w", err)
	}

	initialPrompt := fmt.Sprintf(
		"I have handed off session %s from %s (checkpoint %s). Review the injected handoff state (also saved at .handoff/claude-resume.md), verify the repository state, and summarize what was completed and what our immediate next engineering step is.",
		cp.Session.ID, cp.SourceAgent, cp.ID,
	)
	if opts.ExtraPrompt != "" {
		initialPrompt = opts.ExtraPrompt
	}

	var cmdArgs []string
	if opts.PrintOnly {
		cmdArgs = []string{a.BinaryBin, "-p", "--append-system-prompt", sysPrompt.String(), initialPrompt}
	} else {
		cmdArgs = []string{a.BinaryBin, "--append-system-prompt", sysPrompt.String(), initialPrompt}
	}

	// Keep display command concise for terminal logging
	displayCmd := []string{a.BinaryBin}
	if opts.PrintOnly {
		displayCmd = append(displayCmd, "-p")
	}
	displayCmd = append(displayCmd, "--append-system-prompt", fmt.Sprintf("$(cat %s)", contextFile), fmt.Sprintf("%q", initialPrompt))

	res := &adapter.ResumeResult{
		TargetAgent:   a.Name(),
		Command:       displayCmd,
		ContextFile:   contextFile,
		PromptPreview: initialPrompt,
	}

	if opts.DryRun {
		return res, nil
	}

	cmd := exec.Command(cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = ws

	if opts.PrintOnly {
		out, err := cmd.CombinedOutput()
		res.Executed = true
		res.Output = strings.TrimSpace(string(out))
		if err != nil {
			return res, fmt.Errorf("claude CLI failed: %w\n%s", err, res.Output)
		}
		return res, nil
	}

	// Interactive terminal session
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	res.Executed = true
	if err := cmd.Run(); err != nil {
		return res, fmt.Errorf("claude interactive session exited with error: %w", err)
	}
	return res, nil
}

func summarizeClaudeTranscript(path, fallbackID string) (string, int) {
	f, err := os.Open(path)
	if err != nil {
		return "Claude Session " + fallbackID, 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 2*1024*1024)

	var firstPrompt string
	steps := 0
	for scanner.Scan() {
		steps++
		if firstPrompt != "" {
			continue
		}
		var line claudeLine
		if err := json.Unmarshal(scanner.Bytes(), &line); err == nil && line.Type == "user" {
			var msg claudeMessage
			if err := json.Unmarshal(line.Message, &msg); err == nil {
				var s string
				if err := json.Unmarshal(msg.Content, &s); err == nil && strings.TrimSpace(s) != "" {
					firstPrompt = firstLine(s, 80)
				}
			}
		}
	}
	if firstPrompt == "" {
		firstPrompt = "Claude Session " + fallbackID[:min(8, len(fallbackID))]
	}
	return firstPrompt, steps
}

func formatToolResultContent(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func strVal(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func firstLine(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx != -1 {
		s = s[:idx]
	}
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}
