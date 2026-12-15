package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/dupadesk-dpwh-detailed-estimate-builder/internal/dupa"
)

// Store keeps the estimator's desk — their pay-item library, their ceiling
// table and the estimate they are working on — in memory and on disk in one
// plain JSON file.
//
// There is no database and no server. The file sits wherever -data points, so
// it can live in the folder that is already being backed up, or on a drive that
// goes home at night. Writes go to a temporary file in the same directory and
// are then renamed over the old one, so a crash, a full disk or a shut laptop
// leaves the previous good file intact rather than half of a new one.
//
// The file holds a contractor's own labour rates, plant rates and supplier
// prices. On a competitive bid those are the most commercially sensitive
// figures the business has, which is why it is written owner-readable only and
// why nothing in this tool sends it anywhere.
type Store struct {
	mu   sync.RWMutex
	path string
	desk *dupa.Desk
}

// OpenStore loads the data file, or starts an empty desk if there is not one
// yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, desk: dupa.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := dupa.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.desk = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the estimator always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the desk under a read lock. fn must not keep the pointer
// or change anything behind it.
func (s *Store) Read(fn func(d *dupa.Desk)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.desk)
}

// Write runs fn against the desk under a write lock and saves the file if fn
// succeeds. Nothing is saved if fn fails, and the domain validates every edit
// before it touches a row, so a rejected edit leaves memory untouched too.
func (s *Store) Write(fn func(d *dupa.Desk) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.desk); err != nil {
		return err
	}
	s.desk.Normalise()
	return s.save()
}

// ReplaceLibrary swaps the whole pay-item library for the one given, used by an
// import of a library file the estimator built elsewhere. The estimate and the
// ceiling table are kept: a library file says nothing about either.
func (s *Store) ReplaceLibrary(library dupa.Library) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.desk.Library = library
	s.desk.Normalise()
	return s.save()
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.desk, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the desk: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// Rates and supplier prices on a live bid. Readable by their owner and
	// nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
