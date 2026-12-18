package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/aynaash/handoff/internal/knowledge"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Serve this repository's .knowledge notes to coding agents over MCP (stdio)",
	Long: `Serve this repository's .knowledge notes to coding agents over the Model Context Protocol.

The server speaks MCP over stdin and stdout, so an agent starts it itself. For Claude Code:

  claude mcp add handoff -- handoff mcp

Agents can then read the notes on a file before they edit it, see which notes
their edits made doubtful, confirm notes that are still true, and save what they learned.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openKnowledge()
		if err != nil {
			return err
		}
		// stdout carries the protocol, so anything for people goes to stderr
		fmt.Fprintf(os.Stderr, "handoff mcp: serving %s\n", s.Root)
		return newMCPServer(s).Run(cmd.Context(), &mcp.StdioTransport{})
	},
}

const mcpInstructions = `This server holds the notes this repository keeps in .knowledge/: decisions, conventions, pitfalls and goals, each tied to the files it explains.

- At the start of a session, call knowledge_overview to see what is done, what is next and what to know.
- Before you edit a file, call notes_for with its path and follow what the notes say.
- After editing, call doubtful_notes. For each note listed, see what changed with note_changes and read the note against the code: confirm_notes if it is still true, or rewrite it with write_notes.
- Before the session ends, save what the next person could not work out from the code with write_notes. Ask the user before saving anything they have not seen.

Never put secrets or customer data in a note. Goals are ideas or plans: do not start an idea goal unless the user asks.`

// Inputs. Field descriptions become the tool's JSON schema, so they are written for the agent.

type notesForInput struct {
	Paths []string `json:"paths" jsonschema:"Files or directories, relative to the repository root. A directory returns the notes for everything inside it."`
}

type getNoteInput struct {
	ID string `json:"id" jsonschema:"The note's id, as listed by knowledge_overview or notes_for."`
}

type noteInput struct {
	ID      string   `json:"id,omitempty" jsonschema:"Lowercase letters, digits and hyphens. Reuse an existing id to update that note. Leave empty to derive one from the title."`
	Kind    string   `json:"kind" jsonschema:"One of: decision, convention, concept, business, pitfall, change, goal."`
	Title   string   `json:"title" jsonschema:"A short plain title."`
	Summary string   `json:"summary" jsonschema:"One sentence a reader can act on without reading the body."`
	Body    string   `json:"body,omitempty" jsonschema:"Markdown: the why, the evidence, the options rejected."`
	Files   []string `json:"files,omitempty" jsonschema:"Files this note explains, relative to the repository root. When they change the note is flagged until confirmed. Omit for repo-wide notes."`
	Tags    []string `json:"tags,omitempty"`
	Status  string   `json:"status,omitempty" jsonschema:"Goals only: idea, next, done or dropped. Goals only move forward."`
}

type writeNotesInput struct {
	Notes   []noteInput `json:"notes" jsonschema:"The notes to create or update. All are checked before any is written."`
	Session string      `json:"session,omitempty" jsonschema:"The id of the session these notes came from, if known."`
}

type confirmNotesInput struct {
	IDs []string `json:"ids" jsonschema:"Notes you read against the current code and found still true."`
}

func newMCPServer(s *knowledge.Store) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "handoff", Title: "Knowledge Handoff", Version: Version},
		&mcp.ServerOptions{Instructions: mcpInstructions})
	closed := false
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}

	mcp.AddTool(server, &mcp.Tool{
		Name:        "knowledge_overview",
		Title:       "Knowledge overview",
		Description: "Where the project stands and what to know: goals done, next and for later, then every note in one line. Call at the start of a session.",
		Annotations: readOnly,
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		entries, err := listNotes(s)
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		printOverview(&b, s, entries)
		return text(b.String()), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "notes_for",
		Title:       "Notes for files",
		Description: "The notes that explain the given files, in full, plus the repo-wide notes. Call before editing a file. Notes whose files changed since they were confirmed say so.",
		Annotations: readOnly,
	}, func(ctx context.Context, req *mcp.CallToolRequest, in notesForInput) (*mcp.CallToolResult, any, error) {
		if len(in.Paths) == 0 {
			return nil, nil, fmt.Errorf("give at least one path")
		}
		entries, err := listNotes(s)
		if err != nil {
			return nil, nil, err
		}
		if entries, err = s.For(entries, in.Paths); err != nil {
			return nil, nil, err
		}
		if len(entries) == 0 {
			return text("No notes for these paths."), nil, nil
		}
		var b strings.Builder
		for _, e := range entries {
			printEntry(&b, s, e)
		}
		return text(b.String()), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_note",
		Title:       "Get a note",
		Description: "One note in full, by id.",
		Annotations: readOnly,
	}, func(ctx context.Context, req *mcp.CallToolRequest, in getNoteInput) (*mcp.CallToolResult, any, error) {
		e, err := s.Get(in.ID)
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		printEntry(&b, s, e)
		return text(b.String()), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "doubtful_notes",
		Title:       "Doubtful notes",
		Description: "Notes whose files changed or disappeared since someone last confirmed them. Call after editing. Read each against the code, then confirm_notes or rewrite it with write_notes.",
		Annotations: readOnly,
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		entries, err := listNotes(s)
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		for _, e := range entries {
			if changed := s.Stale(e); len(changed) > 0 {
				fmt.Fprintf(&b, "- %s [%s] %s\n  Changed: %s\n", e.ID, e.Kind, e.Summary, strings.Join(changed, ", "))
			}
		}
		if b.Len() == 0 {
			return text("No doubtful notes. Every note matches its files."), nil, nil
		}
		return text(b.String()), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "note_changes",
		Title:       "What changed under a note",
		Description: "How a note's files changed since it was last confirmed, as a diff. Use it to decide whether a doubtful note is still true.",
		Annotations: readOnly,
	}, func(ctx context.Context, req *mcp.CallToolRequest, in getNoteInput) (*mcp.CallToolResult, any, error) {
		e, err := s.Get(in.ID)
		if err != nil {
			return nil, nil, err
		}
		changes, err := s.Changes(e)
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		printChanges(&b, e, changes)
		return text(cutLongText(b.String())), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "confirm_notes",
		Title:       "Confirm notes",
		Description: "Record that notes are still true for their files as they are now, which clears the doubt. Only call after reading each note against the current code.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in confirmNotesInput) (*mcp.CallToolResult, any, error) {
		if len(in.IDs) == 0 {
			return nil, nil, fmt.Errorf("give at least one id")
		}
		for _, id := range in.IDs {
			if _, err := s.Confirm(id); err != nil {
				return nil, nil, err
			}
		}
		return text("Confirmed " + strings.Join(in.IDs, ", ")), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "write_notes",
		Title:       "Write notes",
		Description: "Create or update notes in .knowledge/. Reusing an id updates that note and keeps its history of sources. Secrets in the text are redacted before anything is written.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in writeNotesInput) (*mcp.CallToolResult, any, error) {
		if len(in.Notes) == 0 {
			return nil, nil, fmt.Errorf("give at least one note")
		}
		drafts := make([]knowledge.Draft, len(in.Notes))
		for i, n := range in.Notes {
			drafts[i] = knowledge.Draft{ID: n.ID, Kind: n.Kind, Status: n.Status, Title: n.Title, Summary: n.Summary, Body: n.Body, Files: n.Files, Tags: n.Tags}
		}
		results, err := s.Add(drafts, knowledge.Source{Agent: clientName(req), Session: in.Session})
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		for _, r := range results {
			verb := "Updated"
			if r.Created {
				verb = "Created"
			}
			fmt.Fprintf(&b, "%s %s/%s.md\n", verb, knowledge.DirName, r.Entry.ID)
			if len(r.Redacted) > 0 {
				fmt.Fprintf(&b, "  Redacted: %s\n", strings.Join(r.Redacted, ", "))
			}
		}
		return text(b.String()), nil, nil
	})

	return server
}

// listNotes loads every note. A broken file is reported to people on stderr and skipped,
// so one bad merge does not take the server down.
func listNotes(s *knowledge.Store) ([]*knowledge.Entry, error) {
	entries, err := s.List()
	if err != nil {
		if len(entries) == 0 {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "handoff mcp: skipped unreadable notes: %v\n", err)
	}
	return entries, nil
}

// clientName records which agent wrote a note, from what the client said when it connected.
func clientName(req *mcp.CallToolRequest) string {
	if req == nil || req.Session == nil {
		return ""
	}
	if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
		return p.ClientInfo.Name
	}
	return ""
}

// cutLongText keeps a huge diff from filling the agent's conversation.
func cutLongText(s string) string {
	const limit = 30_000
	if len(s) <= limit {
		return s
	}
	cut := s[:limit]
	return cut[:strings.LastIndexByte(cut, '\n')+1] + "\nThe rest is cut. Read the files to see all of it."
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.TrimRight(s, "\n")}}}
}

func init() {
	rootCmd.AddCommand(mcpCmd)
}
