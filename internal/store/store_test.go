package store

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/profile"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content string // file is not created when empty
		wantErr string
	}{
		{name: "missing file is empty state"},
		{name: "corrupt json", content: "{", wantErr: "decoding state"},
		{name: "invalid profile", content: `{"profile":{"background":"Go","years_experience":3,"skills":[]}}`, wantErr: "no skills"},
		{name: "no profile yet", content: `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			if tt.content != "" {
				if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := NewFile(path).Load(t.Context())
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || s.Profile != nil {
				t.Fatalf("Load() = %+v, %v; want empty state", s, err)
			}
		})
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	f := NewFile(path)
	want := State{
		Profile: &profile.Profile{Background: "TypeScript", YearsExperience: 8, Skills: []profile.Skill{{Name: "Docker", Level: 3}}},
		Goal:    &profile.Goal{SkillID: 113},
		Gaps:    &gap.Analysis{Gaps: []gap.Gap{{SkillID: 113, Priority: 1, Weight: 5, Confidence: 0.4, Reason: "Your goal.", Question: "Used it?"}}},
	}
	for range 2 { // the second save replaces the first
		if err := f.Save(t.Context(), want); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}
	got, err := f.Load(t.Context())
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, %v; want %+v", got, err, want)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("state file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestSaveCancelledKeepsOldState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := NewFile(path).Save(ctx, State{Profile: &profile.Profile{}}); err == nil {
		t.Fatal("Save() with cancelled context succeeded")
	}
	if data, _ := os.ReadFile(path); string(data) != `{}` {
		t.Errorf("state changed to %s", data)
	}
}
