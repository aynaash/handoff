// Package model defines provider-independent domain types for Agent Trace (handoff).
package model

import "time"

// EventType categorizes normalized observable engineering activity.
type EventType string

const (
	EventPrompt      EventType = "prompt"
	EventResponse    EventType = "response"
	EventToolCall    EventType = "tool_call"
	EventCommandExec EventType = "command_exec"
	EventFileMod     EventType = "file_mod"
	EventError       EventType = "error"
)

// SessionMeta holds high-level metadata about an agent coding session.
type SessionMeta struct {
	ID            string    `json:"id"`
	Provider      string    `json:"provider"`
	Title         string    `json:"title"`
	WorkspacePath string    `json:"workspace_path"`
	StepCount     int       `json:"step_count"`
	Status        string    `json:"status"`
	UpdatedAt     time.Time `json:"updated_at"`
	TranscriptDir string    `json:"transcript_dir"`
	ModelsUsed    []string  `json:"models_used,omitempty"`
}

// ThoughtStep records an agent's reasoning/thinking at a specific step alongside the action it took.
type ThoughtStep struct {
	StepIndex int       `json:"step_index"`
	Timestamp time.Time `json:"timestamp"`
	Model     string    `json:"model,omitempty"`
	Thinking  string    `json:"thinking"`
	Actions   []string  `json:"actions,omitempty"`
}

// Event represents a single normalized engineering event from an agent session.
type Event struct {
	StepIndex int       `json:"step_index"`
	Timestamp time.Time `json:"timestamp"`
	Type      EventType `json:"type"`
	Model     string    `json:"model,omitempty"`
	Summary   string    `json:"summary"`
	Content   string    `json:"content,omitempty"`
	Thinking  string    `json:"thinking,omitempty"`
	ToolName  string    `json:"tool_name,omitempty"`
	FilePath  string    `json:"file_path,omitempty"`
	Command   string    `json:"command,omitempty"`
	ExitCode  *int      `json:"exit_code,omitempty"`
	Status    string    `json:"status,omitempty"`
}

// CommandEvidence pairs a terminal command run with its exit code and output snippet.
type CommandEvidence struct {
	StepIndex     int       `json:"step_index"`
	Timestamp     time.Time `json:"timestamp"`
	Command       string    `json:"command"`
	Summary       string    `json:"summary,omitempty"`
	ExitCode      int       `json:"exit_code"`
	OutputSnippet string    `json:"output_snippet,omitempty"`
	Failed        bool      `json:"failed"`
}

// FileChange represents a modified, added, or deleted file and its diff.
type FileChange struct {
	Path           string `json:"path"`
	Status         string `json:"status"` // M, A, D, ??
	Diff           string `json:"diff,omitempty"`
	TouchedByAgent bool   `json:"touched_by_agent"`
}

// RepositoryState captures the observable git/filesystem state of the workspace.
type RepositoryState struct {
	WorkspacePath string       `json:"workspace_path"`
	IsGitRepo     bool         `json:"is_git_repo"`
	Branch        string       `json:"branch,omitempty"`
	HeadSHA       string       `json:"head_sha,omitempty"`
	ChangedFiles  []FileChange `json:"changed_files,omitempty"`
}

// Checkpoint is the complete portable engineering state transferred between agents.
type Checkpoint struct {
	ID                 string            `json:"id"`
	CreatedAt          time.Time         `json:"created_at"`
	SourceAgent        string            `json:"source_agent"`
	Session            SessionMeta       `json:"session"`
	Objective          string            `json:"objective"`
	RecentPrompts      []string          `json:"recent_prompts"`
	ThoughtProcess     []ThoughtStep     `json:"thought_process,omitempty"`
	LastAgentResponse  string            `json:"last_agent_response,omitempty"`
	Decisions          []string          `json:"decisions,omitempty"`
	AgentModifiedFiles []string          `json:"agent_modified_files,omitempty"`
	Commands           []CommandEvidence `json:"commands,omitempty"`
	Failures           []CommandEvidence `json:"failures,omitempty"`
	Artifacts          []string          `json:"artifacts,omitempty"`
	RepoState          RepositoryState   `json:"repo_state"`
}
