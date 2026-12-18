package knowledge

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// How a note's file compares with the version the note was confirmed against.
const (
	FileSame    = "same"
	FileChanged = "changed"
	FileDeleted = "deleted"
)

// FileChange is what happened to one of a note's files since the note was confirmed.
type FileChange struct {
	Path  string `json:"path"`
	State string `json:"state"`
	// Since is the commit the diff starts from. It is empty when the file is the same, or when
	// there is nothing in git to compare with.
	Since string `json:"since,omitempty"`
	// Approximate means the confirmed version was never committed, which is common because notes are
	// written in the middle of work. Since is then the commit that last saved the note.
	Approximate bool   `json:"approximate,omitempty"`
	Diff        string `json:"diff,omitempty"`
}

// Doubt is a note whose files changed.
type Doubt struct {
	Entry *Entry
	// New is true when the branch being checked caused it, false when the note was already in doubt
	New   bool
	Files []FileChange
}

// maxVersions limits how far back to look for a confirmed version.
const maxVersions = 2000

// Changes compares each of the entry's files with the version it was confirmed against.
func (s *Store) Changes(e *Entry) ([]FileChange, error) {
	out := make([]FileChange, 0, len(e.Anchors))
	for _, a := range e.Anchors {
		c, err := s.change(e, a)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) change(e *Entry, a Anchor) (FileChange, error) {
	c := FileChange{Path: a.Path, State: s.state(a)}
	if c.State == FileSame {
		return c, nil
	}
	since, err := s.confirmedCommit(a)
	if err == nil && since == "" {
		since, err = s.savedCommit(e, a)
		c.Approximate = since != ""
	}
	if err != nil || since == "" {
		return c, err
	}
	c.Since = since
	c.Diff, err = s.git("diff", "--no-color", "--no-ext-diff", "--no-textconv", since, "--", a.Path)
	return c, err
}

func (s *Store) state(a Anchor) string {
	hash, err := s.hash(a.Path)
	switch {
	case err != nil:
		return FileDeleted
	case hash != a.Hash:
		return FileChanged
	}
	return FileSame
}

// confirmedCommit finds the newest commit in which the file had the content the note was confirmed
// against. A note keeps only the hash of that content, so this reads back through the file's history.
func (s *Store) confirmedCommit(a Anchor) (string, error) {
	// Frontmatter can be hand-edited, so check before handing the path to git
	rel, err := s.rel(a.Path)
	if err != nil {
		return "", err
	}
	if !s.hasCommits() {
		return "", nil
	}
	// HEAD's history first, then other branches: a note can be confirmed on a branch that was squashed
	for _, scope := range []string{"HEAD", "--all"} {
		out, err := s.git("log", "--format=%H", fmt.Sprintf("--max-count=%d", maxVersions), scope, "--", rel)
		if err != nil {
			return "", err
		}
		found, err := s.firstMatch(strings.Fields(out), rel, a.Hash)
		if err != nil || found != "" {
			return found, err
		}
	}
	return "", nil
}

// savedCommit is the commit that last changed the note, if it also holds the file.
func (s *Store) savedCommit(e *Entry, a Anchor) (string, error) {
	if !s.hasCommits() {
		return "", nil
	}
	out, err := s.git("log", "-1", "--format=%H", "--", DirName+"/"+e.ID+".md")
	commit := strings.TrimSpace(out)
	if err != nil || commit == "" {
		return "", err
	}
	hash, err := s.hashAt(commit, a.Path)
	if err != nil || hash == "" {
		return "", err
	}
	return commit, nil
}

// hasCommits is false outside git and in a repository with no commits yet.
func (s *Store) hasCommits() bool {
	_, err := s.git("rev-parse", "--verify", "--quiet", "HEAD")
	return err == nil
}

// firstMatch reads the file at each commit through one git process and returns the first with this hash.
func (s *Store) firstMatch(commits []string, rel, hash string) (found string, err error) {
	if len(commits) == 0 || strings.ContainsRune(rel, '\n') {
		return "", nil
	}
	cmd := s.command("cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		in.Close()
		_, _ = io.Copy(io.Discard, out)
		if werr := cmd.Wait(); err == nil {
			err = werr
		}
	}()
	r := bufio.NewReader(out)
	// One question at a time, so a match near the top stops early. "./" because .knowledge can sit in
	// a folder of a larger repository, and git otherwise reads paths from the top.
	for _, commit := range commits {
		if _, err := fmt.Fprintf(in, "%s:./%s\n", commit, rel); err != nil {
			return "", err
		}
		header, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if strings.HasSuffix(header, " missing\n") {
			continue // the commit that deleted the file
		}
		var oid, kind string
		var size int64
		if _, err := fmt.Sscanf(header, "%s %s %d", &oid, &kind, &size); err != nil {
			return "", fmt.Errorf("unexpected answer from git cat-file: %q", header)
		}
		data := make([]byte, size+1) // and the newline git adds
		if _, err := io.ReadFull(r, data); err != nil {
			return "", err
		}
		if kind == "blob" && contentHash(data[:size]) == hash {
			return commit, nil
		}
	}
	return "", nil
}

// DoubtsSince returns the notes in doubt because of what changed since the current branch left base:
// those it put in doubt, and those already in doubt whose files it changed again.
func (s *Store) DoubtsSince(entries []*Entry, base string) ([]Doubt, error) {
	if base == "" || strings.HasPrefix(base, "-") {
		return nil, fmt.Errorf("invalid base %q", base)
	}
	fork, err := s.git("merge-base", base, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("cannot find where this branch left %s. In CI, fetch the full history (fetch-depth: 0): %w", base, err)
	}
	fork = strings.TrimSpace(fork)

	var out []Doubt
	for _, e := range entries {
		d := Doubt{Entry: e}
		for _, a := range e.Anchors {
			state := s.state(a)
			if state == FileSame {
				continue
			}
			before, err := s.hashAt(fork, a.Path)
			if err != nil {
				return nil, err
			}
			now, _ := s.hash(a.Path) // empty when deleted
			if before == now {
				continue // this branch did not touch it
			}
			c, err := s.change(e, a)
			if err != nil {
				return nil, err
			}
			d.Files = append(d.Files, c)
			d.New = d.New || before == a.Hash
		}
		if len(d.Files) > 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

// hashAt is the hash of a file in a commit, or "" when it was not there.
func (s *Store) hashAt(commit, p string) (string, error) {
	rel, err := s.rel(p)
	if err != nil {
		return "", err
	}
	listed, err := s.git("ls-tree", "-z", commit, "--", rel)
	if err != nil || listed == "" {
		return "", err
	}
	out, err := s.git("cat-file", "blob", commit+":./"+rel)
	if err != nil {
		return "", err
	}
	return contentHash([]byte(out)), nil
}

func (s *Store) command(args ...string) *exec.Cmd {
	// Literal paths, or a note naming ":(glob)**" would match the whole repository
	cmd := exec.Command("git", append([]string{"--literal-pathspecs", "-c", "core.quotepath=off"}, args...)...)
	cmd.Dir = filepath.Clean(s.Root)
	return cmd
}

func (s *Store) git(args ...string) (string, error) {
	out, err := s.command(args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("git %s: %s", args[0], bytes.TrimSpace(exit.Stderr))
	}
	return string(out), err
}
