// Package antigravity implements the Agent Trace adapter for Google Antigravity IDE.
package antigravity

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	userRequestRe = regexp.MustCompile(`(?s)<USER_REQUEST>\s*(.*?)\s*</USER_REQUEST>`)
	modelChangeRe = regexp.MustCompile("(?s)<USER_SETTINGS_CHANGE>.*?`Model Selection` from .*? to ([^\\n]+?)\\. No need to comment")
	exitCodeRe    = regexp.MustCompile(`Command exited with code (\d+)\.`)
)

// Adapter extracts session state and transcripts from Antigravity's local brain directory.
type Adapter struct {
	DataDir string
}

// New creates a new Antigravity adapter pointing to ~/.gemini/antigravity (or AGY_DATA_DIR).
func New() *Adapter {
	if envDir := os.Getenv("AGY_DATA_DIR"); envDir != "" {
		return &Adapter{DataDir: envDir}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return &Adapter{DataDir: ".gemini/antigravity"}
	}
	return &Adapter{
		DataDir: filepath.Join(home, ".gemini", "antigravity"),
	}
}

// Name returns the provider identifier.
func (a *Adapter) Name() string {
	return "antigravity"
}

type summaryRow struct {
	ConversationID   string `json:"conversation_id"`
	Title            string `json:"title"`
	StepCount        int    `json:"step_count"`
	LastModifiedTime string `json:"last_modified_time"`
	WorkspaceURIs    string `json:"workspace_uris"`
	Status           string `json:"status"`
}

// DiscoverSessions finds Antigravity sessions for the given workspace path.
// If workspacePath is empty, it returns recent sessions across all workspaces.
func (a *Adapter) DiscoverSessions(workspacePath string) ([]model.SessionMeta, error) {
	var absPath string
	if workspacePath != "" {
		var err error
		absPath, err = filepath.Abs(workspacePath)
		if err != nil {
			return nil, fmt.Errorf("resolve workspace path: %w", err)
		}
	}

	sessions, err := a.discoverFromSQLite(absPath)
	if err == nil && len(sessions) > 0 {
		return sessions, nil
	}

	// Fallback: scan brain directories directly if sqlite query returned nothing or failed.
	return a.discoverFromBrainDirs(absPath)
}

func (a *Adapter) discoverFromSQLite(absWorkspace string) ([]model.SessionMeta, error) {
	dbPath := filepath.Join(a.DataDir, "conversation_summaries.db")
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}

	// Query recent conversations and filter by workspace URI in Go to avoid SQL injection.
	query := `SELECT conversation_id, title, step_count, last_modified_time, workspace_uris, status
FROM conversation_summaries
WHERE nesting_depth = 0
ORDER BY last_modified_time DESC
LIMIT 100;`

	cmd := exec.Command("sqlite3", "-json", dbPath, query)
	out, err := cmd.Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil, fmt.Errorf("sqlite3 query failed: %w", err)
	}

	var rows []summaryRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("parse sqlite json: %w", err)
	}

	var targetURI string
	if absWorkspace != "" {
		targetURI = (&url.URL{Scheme: "file", Path: absWorkspace}).String()
	}
	var matched []model.SessionMeta

	for _, r := range rows {
		if absWorkspace != "" && !matchesWorkspaceURI(r.WorkspaceURIs, absWorkspace, targetURI) {
			continue
		}
		wsPath := absWorkspace
		if wsPath == "" {
			wsPath = extractFirstWorkspacePath(r.WorkspaceURIs)
		}
		updatedAt := parseTimestamp(r.LastModifiedTime)
		brainDir := filepath.Join(a.DataDir, "brain", r.ConversationID)
		modelsUsed := scanModelsInBrain(brainDir)
		matched = append(matched, model.SessionMeta{
			ID:            r.ConversationID,
			Provider:      a.Name(),
			Title:         r.Title,
			WorkspacePath: wsPath,
			StepCount:     r.StepCount,
			Status:        r.Status,
			UpdatedAt:     updatedAt,
			TranscriptDir: brainDir,
			ModelsUsed:    modelsUsed,
		})
	}

	return matched, nil
}

func extractFirstWorkspacePath(rawURIs string) string {
	var uris []string
	if err := json.Unmarshal([]byte(rawURIs), &uris); err == nil && len(uris) > 0 {
		return strings.TrimPrefix(strings.TrimRight(uris[0], "/"), "file://")
	}
	return ""
}

func scanModelsInBrain(brainDir string) []string {
	tPath := resolveTranscriptFile(brainDir)
	if tPath == "" {
		return nil
	}
	f, err := os.Open(tPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	seen := make(map[string]bool)
	var models []string
	scanner := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, `"type":"USER_INPUT"`) {
			continue
		}
		var step transcriptStep
		if err := json.Unmarshal([]byte(line), &step); err != nil {
			continue
		}
		if m := modelChangeRe.FindStringSubmatch(step.Content); len(m) > 1 {
			name := strings.TrimSpace(m[1])
			if name != "" && !seen[name] {
				seen[name] = true
				models = append(models, name)
			}
		}
	}
	return models
}

func matchesWorkspaceURI(rawURIs, absWorkspace, targetURI string) bool {
	var uris []string
	if err := json.Unmarshal([]byte(rawURIs), &uris); err == nil {
		for _, u := range uris {
			cleaned := strings.TrimRight(u, "/")
			if cleaned == targetURI || strings.TrimPrefix(cleaned, "file://") == absWorkspace {
				return true
			}
			// Check if current dir is a subdirectory of the workspace or vice versa
			uPath := strings.TrimPrefix(cleaned, "file://")
			if strings.HasPrefix(absWorkspace, uPath+"/") {
				return true
			}
		}
	}
	return strings.Contains(rawURIs, absWorkspace)
}

func (a *Adapter) discoverFromBrainDirs(absWorkspace string) ([]model.SessionMeta, error) {
	brainRoot := filepath.Join(a.DataDir, "brain")
	entries, err := os.ReadDir(brainRoot)
	if os.IsNotExist(err) {
		// Antigravity isn't installed here, or has no sessions yet
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read antigravity brain directory (%s): %w", brainRoot, err)
	}

	var sessions []model.SessionMeta
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		convID := entry.Name()
		brainDir := filepath.Join(brainRoot, convID)
		transcriptPath := resolveTranscriptFile(brainDir)
		if transcriptPath == "" {
			continue
		}

		data, err := os.ReadFile(transcriptPath)
		if err != nil {
			continue
		}
		if !strings.Contains(string(data), absWorkspace) {
			continue
		}

		info, err := os.Stat(transcriptPath)
		var modTime time.Time
		if err == nil {
			modTime = info.ModTime()
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		sessions = append(sessions, model.SessionMeta{
			ID:            convID,
			Provider:      a.Name(),
			Title:         "Antigravity Session " + convID[:min(8, len(convID))],
			WorkspacePath: absWorkspace,
			StepCount:     len(lines),
			Status:        "DISCOVERED",
			UpdatedAt:     modTime,
			TranscriptDir: brainDir,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
	return sessions, nil
}

// transcriptStep represents one JSONL line in Antigravity's transcript.jsonl.
type transcriptStep struct {
	StepIndex int            `json:"step_index"`
	Source    string         `json:"source"`
	Type      string         `json:"type"`
	Status    string         `json:"status"`
	CreatedAt string         `json:"created_at"`
	Content   string         `json:"content"`
	Thinking  string         `json:"thinking"`
	ToolCalls []rawToolCall  `json:"tool_calls"`
}

type rawToolCall struct {
	Name string                 `json:"name"`
	Args map[string]interface{} `json:"args"`
}

// CollectEvents parses the Antigravity transcript JSONL and discovers artifacts.
func (a *Adapter) CollectEvents(session model.SessionMeta) ([]model.Event, []string, error) {
	brainDir := session.TranscriptDir
	if brainDir == "" {
		brainDir = filepath.Join(a.DataDir, "brain", session.ID)
	}

	transcriptPath := resolveTranscriptFile(brainDir)
	if transcriptPath == "" {
		return nil, nil, fmt.Errorf("no transcript found for session %s in %s", session.ID, brainDir)
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open transcript: %w", err)
	}
	defer f.Close()

	var steps []transcriptStep
	scanner := bufio.NewScanner(f)
	// Allow up to 10MB per line for large tool outputs in transcript_full.jsonl
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var step transcriptStep
		if err := json.Unmarshal([]byte(line), &step); err != nil {
			continue
		}
		steps = append(steps, step)
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("scan transcript: %w", err)
	}

	var events []model.Event
	// Track pending run_command tool calls so the next GENERIC step can attach exit code & output.
	type pendingCmd struct {
		eventIdx int
	}
	var pendingCmds []pendingCmd
	var currentModel string

	for _, step := range steps {
		ts := parseTimestamp(step.CreatedAt)

		switch step.Type {
		case "USER_INPUT":
			if m := modelChangeRe.FindStringSubmatch(step.Content); len(m) > 1 {
				currentModel = strings.TrimSpace(m[1])
			}
			prompt := extractUserRequest(step.Content)
			if prompt != "" {
				events = append(events, model.Event{
					StepIndex: step.StepIndex,
					Timestamp: ts,
					Type:      model.EventPrompt,
					Model:     currentModel,
					Summary:   firstLine(prompt, 100),
					Content:   prompt,
					Status:    step.Status,
				})
			}

		case "PLANNER_RESPONSE":
			pendingCmds = nil // Reset any unmatched pending commands from earlier turns
			if strings.TrimSpace(step.Content) != "" || strings.TrimSpace(step.Thinking) != "" {
				summary := firstLine(step.Content, 100)
				if summary == "" {
					summary = firstLine(step.Thinking, 100)
				}
				events = append(events, model.Event{
					StepIndex: step.StepIndex,
					Timestamp: ts,
					Type:      model.EventResponse,
					Model:     currentModel,
					Summary:   summary,
					Content:   strings.TrimSpace(step.Content),
					Thinking:  strings.TrimSpace(step.Thinking),
					Status:    step.Status,
				})
			}

			for _, tc := range step.ToolCalls {
				switch tc.Name {
				case "run_command":
					cmdStr := cleanArgString(tc.Args["CommandLine"])
					toolSummary := cleanArgString(tc.Args["toolSummary"])
					if toolSummary == "" {
						toolSummary = firstLine(cmdStr, 80)
					}
					idx := len(events)
					events = append(events, model.Event{
						StepIndex: step.StepIndex,
						Timestamp: ts,
						Type:      model.EventCommandExec,
						ToolName:  tc.Name,
						Summary:   toolSummary,
						Command:   cmdStr,
						Status:    step.Status,
					})
					pendingCmds = append(pendingCmds, pendingCmd{eventIdx: idx})

				case "write_file", "edit_file":
					filePath := cleanArgString(tc.Args["Path"])
					events = append(events, model.Event{
						StepIndex: step.StepIndex,
						Timestamp: ts,
						Type:      model.EventFileMod,
						ToolName:  tc.Name,
						FilePath:  filePath,
						Summary:   fmt.Sprintf("%s: %s", tc.Name, filepath.Base(filePath)),
						Status:    step.Status,
					})

				default:
					filePath := cleanArgString(tc.Args["Path"])
					summary := tc.Name
					if filePath != "" {
						summary = fmt.Sprintf("%s: %s", tc.Name, filepath.Base(filePath))
					}
					events = append(events, model.Event{
						StepIndex: step.StepIndex,
						Timestamp: ts,
						Type:      model.EventToolCall,
						ToolName:  tc.Name,
						FilePath:  filePath,
						Summary:   summary,
						Status:    step.Status,
					})
				}
			}

		case "GENERIC":
			// Attach command output and exit code to the earliest unmatched run_command in this turn
			if len(pendingCmds) > 0 && strings.Contains(step.Content, "Command exited with code") {
				target := pendingCmds[0]
				pendingCmds = pendingCmds[1:]

				exitCode, snippet := parseCommandOutput(step.Content)
				events[target.eventIdx].ExitCode = &exitCode
				events[target.eventIdx].Content = snippet
				if exitCode != 0 {
					events = append(events, model.Event{
						StepIndex: step.StepIndex,
						Timestamp: ts,
						Type:      model.EventError,
						ToolName:  "run_command",
						Command:   events[target.eventIdx].Command,
						ExitCode:  &exitCode,
						Summary:   fmt.Sprintf("Command failed (exit %d): %s", exitCode, events[target.eventIdx].Summary),
						Content:   snippet,
						Status:    "ERROR",
					})
				}
			}
		}
	}

	artifacts := discoverArtifacts(brainDir)
	return events, artifacts, nil
}

func resolveTranscriptFile(brainDir string) string {
	fullPath := filepath.Join(brainDir, ".system_generated", "logs", "transcript_full.jsonl")
	if _, err := os.Stat(fullPath); err == nil {
		return fullPath
	}
	compactPath := filepath.Join(brainDir, ".system_generated", "logs", "transcript.jsonl")
	if _, err := os.Stat(compactPath); err == nil {
		return compactPath
	}
	return ""
}

func discoverArtifacts(brainDir string) []string {
	entries, err := os.ReadDir(brainDir)
	if err != nil {
		return nil
	}
	var artifacts []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if strings.HasSuffix(e.Name(), ".md") {
			artifacts = append(artifacts, filepath.Join(brainDir, e.Name()))
		}
	}
	return artifacts
}

func extractUserRequest(raw string) string {
	if matches := userRequestRe.FindStringSubmatch(raw); len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return strings.TrimSpace(raw)
}

func cleanArgString(v interface{}) string {
	if v == nil {
		return ""
	}
	s := fmt.Sprintf("%v", v)
	// Antigravity transcript JSON often double-encodes string args (e.g. "\"/path/to/file\"")
	var unquoted string
	if err := json.Unmarshal([]byte(s), &unquoted); err == nil {
		return unquoted
	}
	return strings.Trim(s, `"`)
}

func parseCommandOutput(content string) (int, string) {
	exitCode := 0
	if m := exitCodeRe.FindStringSubmatch(content); len(m) > 1 {
		if code, err := strconv.Atoi(m[1]); err == nil {
			exitCode = code
		}
	}

	snippet := content
	if idx := strings.Index(content, "Command output:"); idx != -1 {
		snippet = strings.TrimSpace(content[idx+len("Command output:"):])
	}
	snippet = strings.ReplaceAll(snippet, "\r\n", "\n")
	if len(snippet) > 600 {
		snippet = snippet[:600] + "\n... (truncated)"
	}
	return exitCode, snippet
}

func parseTimestamp(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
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

// Resume prepares a handoff context file for Antigravity IDE and optionally invokes agy CLI.
func (a *Adapter) Resume(cp *model.Checkpoint, verificationReport string, opts adapter.ResumeOptions) (*adapter.ResumeResult, error) {
	ws := opts.WorkspacePath
	if ws == "" {
		ws = cp.Session.WorkspacePath
	}

	handoffDir := filepath.Join(ws, ".handoff")
	if err := os.MkdirAll(handoffDir, 0o755); err != nil {
		return nil, fmt.Errorf("create .handoff dir: %w", err)
	}

	var payload strings.Builder
	payload.WriteString(engine.RenderMarkdown(cp))
	payload.WriteString("\n" + verificationReport + "\n")
	if opts.ExtraPrompt != "" {
		payload.WriteString("\n## Additional Resume Instructions\n\n" + opts.ExtraPrompt + "\n")
	}

	contextFile := filepath.Join(handoffDir, "antigravity-resume.md")
	if err := os.WriteFile(contextFile, []byte(payload.String()), 0o644); err != nil {
		return nil, fmt.Errorf("write antigravity resume context: %w", err)
	}

	initialPrompt := fmt.Sprintf("Read .handoff/antigravity-resume.md (checkpoint %s from %s), verify the repository state, and continue the unfinished engineering work.", cp.ID, cp.SourceAgent)
	if opts.ExtraPrompt != "" {
		initialPrompt += " " + opts.ExtraPrompt
	}

	agyBin := "agy"
	if p, err := exec.LookPath("agy"); err == nil {
		agyBin = p
	}
	cmdArgs := []string{agyBin, "chat", "--mode", "agent", "--add-file", contextFile, initialPrompt}

	res := &adapter.ResumeResult{
		TargetAgent:   a.Name(),
		Command:       cmdArgs,
		ContextFile:   contextFile,
		PromptPreview: initialPrompt,
	}

	if opts.DryRun {
		return res, nil
	}

	if _, err := exec.LookPath("agy"); err != nil {
		// agy CLI not on PATH; return the prepared context file and command so the user can paste or run it
		res.Output = fmt.Sprintf("Prepared Antigravity resume context at %s.\nIn Antigravity IDE chat, run:\n  @%s\n  %s", contextFile, ".handoff/antigravity-resume.md", initialPrompt)
		return res, nil
	}

	cmd := exec.Command(cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = ws
	out, err := cmd.CombinedOutput()
	res.Executed = true
	res.Output = strings.TrimSpace(string(out))
	if err != nil {
		return res, fmt.Errorf("agy chat failed: %w\n%s", err, res.Output)
	}
	return res, nil
}
