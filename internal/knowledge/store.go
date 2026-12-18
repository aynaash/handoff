package knowledge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// DirName is the store's directory at the repository root. It is meant to be committed.
const DirName = ".knowledge"

// Store reads and writes entries under <root>/.knowledge.
type Store struct{ Root string }

// Open finds the store for dir: the nearest parent holding .knowledge or .git, else dir itself.
func Open(dir string) (*Store, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// Resolve symlinks so anchors compare correctly (macOS /tmp, for example)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	for p := abs; ; p = filepath.Dir(p) {
		for _, marker := range []string{DirName, ".git"} {
			if _, err := os.Stat(filepath.Join(p, marker)); err == nil {
				return &Store{Root: p}, nil
			}
		}
		if filepath.Dir(p) == p {
			return &Store{Root: abs}, nil
		}
	}
}

func (s *Store) file(id string) string { return filepath.Join(s.Root, DirName, id+".md") }

// Get loads one entry.
func (s *Store) Get(id string) (*Entry, error) {
	if !validID.MatchString(id) {
		return nil, fmt.Errorf("invalid id %q", id)
	}
	data, err := os.ReadFile(s.file(id))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no entry %q: %w", id, fs.ErrNotExist)
		}
		return nil, err
	}
	e, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.file(id), err)
	}
	if e.ID != id {
		return nil, fmt.Errorf("%s: id %q does not match the file name", s.file(id), e.ID)
	}
	return e, nil
}

// List loads every entry, sorted by ID. Unreadable files are reported alongside the
// good ones, so one bad merge does not hide the rest of the store.
func (s *Store) List() ([]*Entry, error) {
	files, err := os.ReadDir(filepath.Join(s.Root, DirName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Entry
	var bad []error
	for _, f := range files {
		id, isEntry := strings.CutSuffix(f.Name(), ".md")
		if f.IsDir() || !isEntry || id == "README" {
			continue
		}
		e, err := s.Get(id)
		if err != nil {
			bad = append(bad, err)
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, errors.Join(bad...)
}

// AddResult describes what Add wrote.
type AddResult struct {
	Entry    *Entry
	Created  bool
	Redacted []string
}

// Add validates every draft before writing any, then creates or updates the entries.
// Updating keeps earlier sources; git keeps earlier text.
func (s *Store) Add(drafts []Draft, src Source) ([]AddResult, error) {
	if src.Date == "" {
		src.Date = today()
	}
	seen := map[string]bool{}
	results := make([]AddResult, 0, len(drafts))
	for i, d := range drafts {
		found := map[string]bool{}
		for _, f := range []*string{&d.Title, &d.Summary, &d.Body} {
			*f = redact(strings.TrimSpace(*f), found)
		}
		if err := d.validate(); err != nil {
			return nil, fmt.Errorf("entry %d: %w", i+1, err)
		}
		if seen[d.ID] {
			return nil, fmt.Errorf("entry %d: id %q appears twice", i+1, d.ID)
		}
		seen[d.ID] = true

		e := &Entry{ID: d.ID, Kind: d.Kind, Status: d.Status, Title: d.Title, Summary: d.Summary, Tags: d.Tags, Body: d.Body}
		for _, f := range d.Files {
			rel, err := s.rel(f)
			if err != nil {
				return nil, fmt.Errorf("entry %q: %w", d.ID, err)
			}
			hash, err := s.hash(rel)
			if err != nil {
				return nil, fmt.Errorf("entry %q: %w", d.ID, err)
			}
			e.Anchors = append(e.Anchors, Anchor{Path: rel, Hash: hash})
		}

		prev, err := s.Get(d.ID)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if prev != nil {
			e.Sources = prev.Sources
		}
		if e.Kind == "goal" {
			from := StatusIdea
			if prev != nil && prev.Kind == "goal" {
				from = prev.Status
			}
			if e.Status == "" {
				e.Status = from
			}
			if err := checkMove(from, e.Status); err != nil {
				return nil, fmt.Errorf("entry %q: %w", d.ID, err)
			}
		}
		if n := len(e.Sources); n == 0 || e.Sources[n-1] != src {
			e.Sources = append(e.Sources, src)
		}

		r := AddResult{Entry: e, Created: prev == nil}
		for label := range found {
			r.Redacted = append(r.Redacted, label)
		}
		sort.Strings(r.Redacted)
		results = append(results, r)
	}
	for _, r := range results {
		if err := s.write(r.Entry); err != nil {
			return nil, err
		}
	}
	return results, nil
}

// Move advances a goal to a later status.
func (s *Store) Move(id, status string) (*Entry, error) {
	e, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if e.Kind != "goal" {
		return nil, fmt.Errorf("%s is a %s, not a goal", id, e.Kind)
	}
	if err := checkMove(e.Status, status); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	e.Status = status
	return e, s.write(e)
}

// Confirm records that the entry is still true for its files as they are now.
func (s *Store) Confirm(id string) (*Entry, error) {
	e, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	for i := range e.Anchors {
		if e.Anchors[i].Hash, err = s.hash(e.Anchors[i].Path); err != nil {
			return nil, err
		}
	}
	return e, s.write(e)
}

func (s *Store) write(e *Entry) error {
	data, err := e.Marshal()
	if err != nil {
		return err
	}
	dir := filepath.Join(s.Root, DirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Rename into place so a crash or a concurrent reader never sees half a file
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.file(e.ID))
}

// Stale returns the anchored files that changed or disappeared since the entry was confirmed.
func (s *Store) Stale(e *Entry) []string {
	var out []string
	for _, a := range e.Anchors {
		if hash, err := s.hash(a.Path); err != nil || hash != a.Hash {
			out = append(out, a.Path)
		}
	}
	return out
}

// For returns the entries that matter when working on the given files or directories:
// those anchored to them, plus those with no anchors, which apply to the whole repo.
func (s *Store) For(entries []*Entry, paths []string) ([]*Entry, error) {
	var rels []string
	for _, p := range paths {
		rel, err := s.rel(p)
		if err != nil {
			return nil, err
		}
		rels = append(rels, rel)
	}
	var anchored, global []*Entry
	for _, e := range entries {
		switch {
		case e.Kind == "goal" && len(e.Anchors) == 0:
			// Goals are listed in the index, not repeated for every file
		case len(e.Anchors) == 0:
			global = append(global, e)
		case touches(e, rels):
			anchored = append(anchored, e)
		}
	}
	return append(anchored, global...), nil
}

func touches(e *Entry, rels []string) bool {
	for _, a := range e.Anchors {
		for _, r := range rels {
			if r == "." || a.Path == r || strings.HasPrefix(a.Path, r+"/") {
				return true
			}
		}
	}
	return false
}

// rel converts a path, relative to the root or absolute, to a slash path inside the repository.
func (s *Store) rel(p string) (string, error) {
	if filepath.IsAbs(p) {
		// The file itself may be gone, so resolve symlinks on its directory only
		if dir, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			p = filepath.Join(dir, filepath.Base(p))
		}
		r, err := filepath.Rel(s.Root, p)
		if err != nil {
			return "", err
		}
		p = r
	}
	clean := path.Clean(filepath.ToSlash(p))
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%s is outside the repository", p)
	}
	return clean, nil
}

func (s *Store) hash(rel string) (string, error) {
	// Frontmatter can be hand-edited, so check again before touching the disk
	if _, err := s.rel(rel); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	return contentHash(data), nil
}

func contentHash(data []byte) string {
	// Ignore line-ending differences between checkouts
	sum := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
	return hex.EncodeToString(sum[:6])
}
