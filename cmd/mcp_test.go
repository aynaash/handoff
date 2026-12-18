package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aynaash/handoff/internal/knowledge"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect starts the server on a fresh repository and returns a client talking to it.
func connect(t *testing.T) (string, *mcp.ClientSession) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "billing/charge.ts", "export const retry = sameKey\n")
	s, err := knowledge.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := newMCPServer(s).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return s.Root, cs
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// call runs a tool and returns its text, failing the test on a protocol error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func TestMCPToolsAreListedWithInstructions(t *testing.T) {
	_, cs := connect(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	want := "confirm_notes doubtful_notes get_note knowledge_overview note_changes notes_for write_notes"
	if got := strings.Join(sortedCopy(names), " "); got != want {
		t.Fatalf("tools = %s, want %s", got, want)
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "Before you edit a file") {
		t.Fatal("server instructions missing")
	}
}

func TestMCPNoteLifecycle(t *testing.T) {
	root, cs := connect(t)

	out, isErr := call(t, cs, "write_notes", map[string]any{
		"session": "s1",
		"notes": []map[string]any{{
			"kind": "decision", "title": "Retries reuse the same key",
			"summary": "Every retry of a charge sends the same idempotency key, so a customer is charged once.",
			"files":   []string{"billing/charge.ts"},
		}},
	})
	if isErr || !strings.Contains(out, "Created .knowledge/retries-reuse-the-same-key.md") {
		t.Fatalf("write_notes: %q", out)
	}
	e, err := (&knowledge.Store{Root: root}).Get("retries-reuse-the-same-key")
	if err != nil {
		t.Fatal(err)
	}
	if e.Sources[0].Agent != "test-agent" || e.Sources[0].Session != "s1" {
		t.Fatalf("source = %+v, want the connecting client and session", e.Sources[0])
	}

	if out, _ = call(t, cs, "notes_for", map[string]any{"paths": []string{"billing"}}); !strings.Contains(out, "same idempotency key") {
		t.Fatalf("notes_for a directory should include notes on files inside it: %q", out)
	}
	if out, _ = call(t, cs, "notes_for", map[string]any{"paths": []string{"README.md"}}); out != "No notes for these paths." {
		t.Fatalf("notes_for an unrelated file: %q", out)
	}
	if out, _ = call(t, cs, "doubtful_notes", nil); !strings.HasPrefix(out, "No doubtful notes") {
		t.Fatalf("doubtful_notes before any edit: %q", out)
	}

	// An agent edits the file: the note becomes doubtful until someone confirms it
	writeFile(t, root, "billing/charge.ts", "export const retry = newKeyEachTime\n")
	if out, _ = call(t, cs, "doubtful_notes", nil); !strings.Contains(out, "retries-reuse-the-same-key") || !strings.Contains(out, "billing/charge.ts") {
		t.Fatalf("doubtful_notes after an edit: %q", out)
	}
	if out, _ = call(t, cs, "notes_for", map[string]any{"paths": []string{"billing/charge.ts"}}); !strings.Contains(out, "check before relying on it") {
		t.Fatalf("notes_for should warn about a changed file: %q", out)
	}
	if out, isErr = call(t, cs, "confirm_notes", map[string]any{"ids": []string{"retries-reuse-the-same-key"}}); isErr {
		t.Fatalf("confirm_notes: %q", out)
	}
	if out, _ = call(t, cs, "doubtful_notes", nil); !strings.HasPrefix(out, "No doubtful notes") {
		t.Fatalf("doubtful_notes after confirming: %q", out)
	}
	if out, _ = call(t, cs, "knowledge_overview", nil); !strings.Contains(out, "retries-reuse-the-same-key [decision]") {
		t.Fatalf("knowledge_overview: %q", out)
	}
}

func TestMCPRejectsBadInputAsToolErrors(t *testing.T) {
	root, cs := connect(t)
	cases := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"notes_for", map[string]any{"paths": []string{"../../etc/passwd"}}, "outside the repository"},
		{"get_note", map[string]any{"id": "../secrets"}, "invalid id"},
		{"write_notes", map[string]any{"notes": []map[string]any{{"kind": "rumour", "title": "t", "summary": "s"}}}, "unknown kind"},
		{"confirm_notes", map[string]any{"ids": []string{"no-such-note"}}, "no entry"},
	}
	for _, c := range cases {
		out, isErr := call(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s(%v) = %q (error %v), want an error containing %q", c.tool, c.args, out, isErr, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, knowledge.DirName)); !os.IsNotExist(err) {
		t.Fatal("rejected input must not write anything")
	}
}

func TestMCPRedactsSecrets(t *testing.T) {
	// Built in pieces so secret scanners do not take it for a real key
	key := "sk_" + "live_" + strings.Repeat("a1", 12)
	_, cs := connect(t)
	out, _ := call(t, cs, "write_notes", map[string]any{"notes": []map[string]any{{
		"kind": "pitfall", "title": "Stripe key", "summary": "The test key " + key + " was committed once.",
	}}})
	if !strings.Contains(out, "Redacted") {
		t.Fatalf("expected a redaction report: %q", out)
	}
	if out, _ = call(t, cs, "get_note", map[string]any{"id": "stripe-key"}); strings.Contains(out, key) {
		t.Fatalf("secret reached the note: %q", out)
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
