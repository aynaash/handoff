// Package adapter defines the provider-independent interface for coding agent adapters.
package adapter

import (
	"fmt"
	"github.com/aynaash/handoff/internal/model"
)

// ResumeOptions configures how a target agent resumes from a checkpoint.
type ResumeOptions struct {
	WorkspacePath string
	DryRun        bool
	PrintOnly     bool   // Non-interactive single-turn execution (e.g., `claude -p`)
	ExtraPrompt   string // Optional extra instruction from the user when resuming
}

// ResumeResult describes the action taken (or planned in DryRun) to resume the session.
type ResumeResult struct {
	TargetAgent      string   `json:"target_agent"`
	Command          []string `json:"command"`
	ContextFile      string   `json:"context_file"`
	PromptPreview    string   `json:"prompt_preview"`
	Executed         bool     `json:"executed"`
	Output           string   `json:"output,omitempty"`
}

// Adapter extracts observable engineering state from a specific coding agent / IDE
// and can bootstrap/resume a session in that agent from a Checkpoint.
type Adapter interface {
	// Name returns the unique identifier for this agent provider (e.g., "antigravity", "claude").
	Name() string

	// DiscoverSessions finds sessions associated with the given workspace directory,
	// ordered from most recent to oldest.
	DiscoverSessions(workspacePath string) ([]model.SessionMeta, error)

	// CollectEvents extracts normalized events and artifact paths from the given session.
	CollectEvents(session model.SessionMeta) ([]model.Event, []string, error)

	// Resume launches or prepares the target agent using the given Checkpoint and verification report.
	Resume(cp *model.Checkpoint, verificationReport string, opts ResumeOptions) (*ResumeResult, error)
}

// Registry manages available agent adapters.
type Registry struct {
	adapters map[string]Adapter
	order    []string
}

// NewRegistry creates a new adapter registry with the provided adapters.
func NewRegistry(adapters ...Adapter) *Registry {
	r := &Registry{
		adapters: make(map[string]Adapter),
	}
	for _, a := range adapters {
		r.Register(a)
	}
	return r
}

// Register adds an adapter to the registry.
func (r *Registry) Register(a Adapter) {
	name := a.Name()
	if _, exists := r.adapters[name]; !exists {
		r.order = append(r.order, name)
	}
	r.adapters[name] = a
}

// Get returns a registered adapter by name.
func (r *Registry) Get(name string) (Adapter, error) {
	a, ok := r.adapters[name]
	if !ok {
		return nil, fmt.Errorf("unknown agent adapter %q (available: %v)", name, r.order)
	}
	return a, nil
}

// Names returns all registered adapter names in registration order.
func (r *Registry) Names() []string {
	out := make([]string, len(r.order))
	copy(out, r.order)
	return out
}

// All returns all registered adapters in registration order.
func (r *Registry) All() []Adapter {
	out := make([]Adapter, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.adapters[name])
	}
	return out
}
