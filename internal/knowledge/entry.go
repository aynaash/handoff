// Package knowledge stores what agents and people learn about a codebase as
// markdown files inside the repository. Git provides history, review and
// distribution; external systems such as Notion are copies of this store.
package knowledge

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Kinds lists the accepted entry kinds and what each is for.
var Kinds = []struct{ Name, Use string }{
	{"decision", "a choice that was made, and the options rejected"},
	{"convention", "syntax, naming or structure this codebase follows"},
	{"concept", "an idea or technique the code relies on"},
	{"business", "a domain rule or business idea the code encodes"},
	{"pitfall", "something that broke or surprises people, and its cause"},
	{"change", "what a session changed, and how"},
	{"goal", "something to build, from first idea to done"},
}

// Statuses a goal moves through. A goal only moves forward: finished work that breaks
// shows up as changed files, and more work on it is a new goal.
const (
	StatusIdea    = "idea"
	StatusNext    = "next"
	StatusDone    = "done"
	StatusDropped = "dropped"
)

var statusRank = map[string]int{StatusIdea: 1, StatusNext: 2, StatusDone: 3, StatusDropped: 3}

func checkMove(from, to string) error {
	if statusRank[to] == 0 {
		return fmt.Errorf("unknown status %q: use idea, next, done or dropped", to)
	}
	if from != to && statusRank[to] <= statusRank[from] {
		return fmt.Errorf("goals only move forward: cannot go from %s to %s", from, to)
	}
	return nil
}

// Anchor ties an entry to a file and the content it had when the entry was confirmed.
type Anchor struct {
	Path string `yaml:"path" json:"path"`
	Hash string `yaml:"hash" json:"hash,omitempty"`
}

var looksLikeNumber = regexp.MustCompile(`^[0-9]+(e[0-9]+)?$`)

// MarshalYAML quotes a hash such as 01082e914453, which other YAML readers take for a number.
func (a Anchor) MarshalYAML() (any, error) {
	hash := yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: a.Hash}
	if looksLikeNumber.MatchString(a.Hash) {
		hash.Style = yaml.DoubleQuotedStyle
	}
	return struct {
		Path string    `yaml:"path"`
		Hash yaml.Node `yaml:"hash"`
	}{a.Path, hash}, nil
}

// Source records one session that created or updated the entry.
type Source struct {
	Agent   string `yaml:"agent,omitempty"`
	Session string `yaml:"session,omitempty"`
	Date    string `yaml:"date"`
}

// Entry is one piece of knowledge. Body is markdown.
type Entry struct {
	ID      string   `yaml:"id"`
	Kind    string   `yaml:"kind"`
	Status  string   `yaml:"status,omitempty"`
	Title   string   `yaml:"title"`
	Summary string   `yaml:"summary"`
	Tags    []string `yaml:"tags,omitempty"`
	Anchors []Anchor `yaml:"anchors,omitempty"`
	Sources []Source `yaml:"sources,omitempty"`
	Body    string   `yaml:"-"`
}

// Draft is what an agent or person submits. IDs, hashes and dates are the engine's job.
type Draft struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Status  string   `json:"status"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Body    string   `json:"body"`
	Files   []string `json:"files"`
	Tags    []string `json:"tags"`
}

var (
	slugChars = regexp.MustCompile(`[^a-z0-9]+`)
	validID   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

func slugify(s string) string {
	s = strings.Trim(slugChars.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	return s
}

func (d *Draft) validate() error {
	if strings.TrimSpace(d.Title) == "" || strings.TrimSpace(d.Summary) == "" {
		return fmt.Errorf("title and summary are required")
	}
	if d.ID == "" {
		d.ID = slugify(d.Title)
	}
	// IDs become file names, so this also prevents path traversal
	if !validID.MatchString(d.ID) {
		return fmt.Errorf("invalid id %q: use lowercase letters, digits and hyphens", d.ID)
	}
	for _, k := range Kinds {
		if d.Kind != k.Name {
			continue
		}
		if d.Kind != "goal" && d.Status != "" {
			return fmt.Errorf("only goals have a status")
		}
		return nil
	}
	return fmt.Errorf("unknown kind %q", d.Kind)
}

const fence = "---\n"

// Marshal renders the entry as markdown with YAML frontmatter.
func (e *Entry) Marshal() ([]byte, error) {
	meta, err := yaml.Marshal(e)
	if err != nil {
		return nil, err
	}
	return []byte(fence + string(meta) + fence + "\n" + strings.TrimSpace(e.Body) + "\n"), nil
}

// Parse reads an entry written by Marshal or edited by hand.
func Parse(data []byte) (*Entry, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	rest, ok := strings.CutPrefix(string(data), fence)
	if !ok {
		return nil, fmt.Errorf("missing frontmatter")
	}
	meta, body, ok := strings.Cut(rest, "\n"+fence)
	if !ok {
		return nil, fmt.Errorf("unterminated frontmatter")
	}
	var e Entry
	if err := yaml.Unmarshal([]byte(meta), &e); err != nil {
		return nil, err
	}
	if !validID.MatchString(e.ID) {
		return nil, fmt.Errorf("invalid id %q", e.ID)
	}
	e.Body = strings.TrimSpace(body)
	return &e, nil
}

func today() string { return time.Now().UTC().Format("2006-01-02") }
