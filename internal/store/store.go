// Package store persists griot's state as one JSON file.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/profile"
)

// State is everything griot remembers between runs.
type State struct {
	Profile *profile.Profile `json:"profile,omitempty"`
	Goal    *profile.Goal    `json:"goal,omitempty"`
	// Gaps is the last analysis for Profile and Goal; changing either clears it.
	Gaps *gap.Analysis `json:"gaps,omitempty"`
	// Path is built from Gaps; a new analysis clears it.
	Path *plan.Path `json:"path,omitempty"`
	// Progress is keyed by step slug, so it is kept when the path is rebuilt.
	Progress *plan.Progress `json:"progress,omitempty"`
}

// File stores State at a path.
type File struct {
	path string
}

// NewFile returns a store backed by the JSON file at path.
func NewFile(path string) *File {
	return &File{path: path}
}

// Load returns the saved state, or an empty one if the file does not exist yet.
func (f *File) Load(_ context.Context) (State, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("reading state: %w", err)
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, fmt.Errorf("decoding state %s: %w", f.path, err)
	}
	if s.Profile != nil {
		if err := s.Profile.Validate(); err != nil {
			return State{}, fmt.Errorf("state %s: profile: %w", f.path, err)
		}
	}
	return s, nil
}

// Save writes the state atomically, so a crash never leaves a half-written file.
func (f *File) Save(ctx context.Context, s State) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding state: %w", err)
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating state dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return fmt.Errorf("creating temp state: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing state: %w", err)
	}
	if err := os.Rename(tmp.Name(), f.path); err != nil {
		return fmt.Errorf("replacing state: %w", err)
	}
	return nil
}
