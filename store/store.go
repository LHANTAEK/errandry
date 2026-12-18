// Package store keeps the enforcer state of core section 8 in one file,
// under one lock, with crash-consistent commits (local binding section 7).
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/LHANTAEK/errandry/core"
)

// ErrUnavailable means the state could not be read or written. Callers must
// deny (state_unavailable). A missing state file is never treated as empty.
var ErrUnavailable = errors.New("state unavailable")

// Store is a state directory.
type Store struct{ dir string }

// Open returns the store at dir. It does not create anything.
func Open(dir string) *Store { return &Store{dir: dir} }

func (s *Store) statePath() string { return filepath.Join(s.dir, "state.json") }
func (s *Store) lockPath() string  { return filepath.Join(s.dir, "lock") }

// Init creates the directory and an empty state. It fails if state exists.
func (s *Store) Init() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(s.statePath()); err == nil {
		return fmt.Errorf("state already exists in %s", s.dir)
	}
	lf, err := os.OpenFile(s.lockPath(), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
	// Checked again under the lock, so two initializations cannot both win.
	if _, err := os.Stat(s.statePath()); err == nil {
		return fmt.Errorf("state already exists in %s", s.dir)
	}
	return s.write(core.NewState())
}

// Update runs fn with the state under the exclusive lock and commits the
// result if fn returns nil. Every reader and writer goes through here.
func (s *Store) Update(fn func(st *core.State) error) error {
	// The lock file is never replaced, so every process locks the same inode.
	lf, err := os.OpenFile(s.lockPath(), os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

	b, err := os.ReadFile(s.statePath())
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	st := core.NewState()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(st); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	// A snapshot with a missing section is damaged, not empty.
	if st.Enroll == nil || st.Grants == nil || st.RevokedJti == nil || st.Marks == nil ||
		st.Allowances == nil || st.Ops == nil || st.Used == nil || st.Heads == nil || st.Receipts == nil {
		return fmt.Errorf("%w: incomplete snapshot", ErrUnavailable)
	}
	if err := fn(st); err != nil {
		return err
	}
	if err := s.write(st); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

// write commits a snapshot: write a temporary file, sync it, rename it over
// the old one, sync the directory.
func (s *Store) write(st *core.State) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.statePath()); err != nil {
		return err
	}
	d, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
