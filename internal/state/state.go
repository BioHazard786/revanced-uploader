// Package state persists upload progress in a small JSON file.
package state

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// data is the file format. last_tag is compatible with the Python bot.
type data struct {
	LastTag    string   `json:"last_tag,omitempty"`
	PendingTag string   `json:"pending_tag,omitempty"`
	Uploaded   []string `json:"uploaded,omitempty"`
}

// Store is safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	d    data
}

// Open loads the state file; a missing file is an empty state.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return s, nil
}

// LastTag is the last fully uploaded release tag.
func (s *Store) LastTag() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.LastTag
}

// Uploaded lists the assets of tag already posted.
func (s *Store) Uploaded(tag string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.PendingTag != tag {
		return nil
	}
	return slices.Clone(s.d.Uploaded)
}

// MarkUploaded records one posted asset of tag.
func (s *Store) MarkUploaded(tag, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.PendingTag != tag {
		s.d.PendingTag, s.d.Uploaded = tag, nil
	}
	s.d.Uploaded = append(s.d.Uploaded, name)
	return s.save()
}

// Seed records tag as fully uploaded if the state is empty (no last or pending tag).
// It reports whether it did.
func (s *Store) Seed(tag string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.LastTag != "" || s.d.PendingTag != "" {
		return false, nil
	}
	s.d.LastTag = tag
	return true, s.save()
}

// Finish marks tag as fully uploaded.
func (s *Store) Finish(tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d = data{LastTag: tag}
	return s.save()
}

// save writes a temp file and renames it, so a crash never leaves a half-written state.
func (s *Store) save() error {
	b, err := json.Marshal(s.d, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after a successful rename
	_, err = f.Write(append(b, '\n'))
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	return os.Rename(f.Name(), s.path)
}
