// Package webui serves an interactive local handoff dashboard on port 4044.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/aynaash/handoff/internal/adapter"
	"github.com/aynaash/handoff/internal/engine"
	"github.com/aynaash/handoff/internal/model"
)

// Server hosts the Handoff UI and JSON API.
type Server struct {
	Registry      *adapter.Registry
	WorkspacePath string
	Port          int
}

type sessionListItem struct {
	model.SessionMeta
	IsCurrentWorkspace bool `json:"is_current_workspace"`
}

type sessionDetailResponse struct {
	Checkpoint   *model.Checkpoint `json:"checkpoint"`
	Verification string            `json:"verification"`
	Markdown     string            `json:"markdown"`
	EditorCmd    string            `json:"editor_cmd"`
}

// Start launches the HTTP server on 127.0.0.1:<Port> and optionally opens the browser.
func (s *Server) Start(openBrowser bool) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/session", s.handleSessionDetail)
	mux.HandleFunc("/api/checkpoint", s.handleSaveCheckpoint)

	addr := fmt.Sprintf("127.0.0.1:%d", s.Port)
	url := fmt.Sprintf("http://localhost:%d", s.Port)

	if openBrowser {
		go func() {
			time.Sleep(250 * time.Millisecond)
			openURL(url)
		}()
	}

	return http.ListenAndServe(addr, mux)
}

func (s *Server) discoverAllSessions() []sessionListItem {
	absWs, _ := filepath.Abs(s.WorkspacePath)
	var items []sessionListItem
	seen := make(map[string]bool)

	for _, adp := range s.Registry.All() {
		// 1. Discover sessions specifically in current workspace
		if absWs != "" {
			if wsSessions, err := adp.DiscoverSessions(absWs); err == nil {
				for _, sm := range wsSessions {
					key := sm.Provider + ":" + sm.ID
					if seen[key] {
						continue
					}
					seen[key] = true
					items = append(items, sessionListItem{
						SessionMeta:        sm,
						IsCurrentWorkspace: true,
					})
				}
			}
		}

		// 2. Discover sessions across all workspaces so the user can also inspect other projects
		if allSessions, err := adp.DiscoverSessions(""); err == nil {
			for _, sm := range allSessions {
				key := sm.Provider + ":" + sm.ID
				if seen[key] {
					continue
				}
				seen[key] = true
				isCur := absWs != "" && (sm.WorkspacePath == absWs || strings.HasPrefix(absWs, sm.WorkspacePath+"/"))
				items = append(items, sessionListItem{
					SessionMeta:        sm,
					IsCurrentWorkspace: isCur,
				})
			}
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})

	return items
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	items := s.discoverAllSessions()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"current_workspace": s.WorkspacePath,
		"sessions":          items,
	})
}

func (s *Server) handleSessionDetail(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("id")
	items := s.discoverAllSessions()
	if len(items) == 0 {
		http.Error(w, "no sessions found", http.StatusNotFound)
		return
	}

	var target *sessionListItem
	for i := range items {
		if sessionID == "" || items[i].ID == sessionID || strings.HasPrefix(items[i].ID, sessionID) {
			target = &items[i]
			break
		}
	}
	if target == nil {
		target = &items[0]
	}

	adp, err := s.Registry.Get(target.Provider)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	events, artifacts, err := adp.CollectEvents(target.SessionMeta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	cp := engine.BuildCheckpoint(target.SessionMeta, events, artifacts)
	verification := engine.VerifyRepository(cp)
	md := engine.RenderMarkdown(cp)

	var relFiles []string
	for _, f := range cp.AgentModifiedFiles {
		if strings.HasPrefix(f, cp.Session.WorkspacePath) {
			if rel, err := filepath.Rel(cp.Session.WorkspacePath, f); err == nil && !strings.HasPrefix(rel, "..") {
				relFiles = append(relFiles, rel)
			}
		}
	}
	editorCmd := fmt.Sprintf("cd %s && nvim", cp.Session.WorkspacePath)
	if len(relFiles) > 0 {
		maxF := min(8, len(relFiles))
		editorCmd = fmt.Sprintf("cd %s && nvim %s", cp.Session.WorkspacePath, strings.Join(relFiles[:maxF], " "))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sessionDetailResponse{
		Checkpoint:   cp,
		Verification: verification,
		Markdown:     md,
		EditorCmd:    editorCmd,
	})
}

func (s *Server) handleSaveCheckpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sessionID := r.URL.Query().Get("id")
	items := s.discoverAllSessions()
	var target *sessionListItem
	for i := range items {
		if sessionID == "" || items[i].ID == sessionID || strings.HasPrefix(items[i].ID, sessionID) {
			target = &items[i]
			break
		}
	}
	if target == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	adp, err := s.Registry.Get(target.Provider)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	events, artifacts, err := adp.CollectEvents(target.SessionMeta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	cp := engine.BuildCheckpoint(target.SessionMeta, events, artifacts)
	dir, err := engine.Save(target.WorkspacePath, cp, events)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":         "saved",
		"checkpoint_id":  cp.ID,
		"handoff_dir":    dir,
		"latest_md_path": filepath.Join(dir, "latest.md"),
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}

func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}
