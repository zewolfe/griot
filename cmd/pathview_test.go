package cmd

import (
	"bytes"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

func TestWithDone(t *testing.T) {
	earlier := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	now := earlier.AddDate(0, 0, 5)
	path := plan.Path{Steps: []plan.Step{{Slug: "react.basics", Title: "React"}, {Slug: "nextjs.basics", Title: "Next"}}}
	reactDone := plan.Progress{Done: map[string]plan.Done{"react.basics": {At: earlier}, "vue.lost": {At: earlier}}, UpdatedAt: earlier}
	tests := []struct {
		name        string
		progress    plan.Progress
		done        []int
		wantDone    []string
		wantChanged bool
	}{
		{name: "mark one", done: []int{2}, wantDone: []string{"nextjs.basics"}, wantChanged: true},
		{name: "no change keeps the date", progress: reactDone, done: []int{1}, wantDone: []string{"react.basics", "vue.lost"}},
		{name: "reopen one, lost step kept", progress: reactDone, wantDone: []string{"vue.lost"}, wantChanged: true},
		{name: "swap", progress: reactDone, done: []int{2}, wantDone: []string{"nextjs.basics", "vue.lost"}, wantChanged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pr, changed, err := withDone(plan.Check(path, tt.progress), tt.progress, tt.done, now)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.Sorted(maps.Keys(pr.Done))
			if !slices.Equal(got, tt.wantDone) || changed != tt.wantChanged {
				t.Errorf("withDone() = %v, changed %v; want %v, %v", got, changed, tt.wantDone, tt.wantChanged)
			}
			if d, ok := pr.Done["react.basics"]; ok && tt.progress.Done != nil && !d.At.Equal(earlier) {
				t.Errorf("react.basics date = %v, want kept at %v", d.At, earlier)
			}
		})
	}
}

func TestFooter(t *testing.T) {
	tests := []struct {
		v    pathView
		want string
	}{
		{pathView{Complete: true}, "Path complete."},
		{pathView{LeftMinutes: 90, Planned: &paceView{Days: 9, Finish: "2026-12-16"}}, "Left: 1 h 30 min · planned: 9 days, by Wed 16 Dec 2026"},
		{
			pathView{LeftMinutes: 90, Planned: &paceView{Days: 9, Finish: "2026-12-16"}, Actual: &paceView{Days: 1, Finish: "2026-12-08"}},
			"Left: 1 h 30 min · planned: 9 days, by Wed 16 Dec 2026 · your pace: 1 day, by Tue 8 Dec 2026",
		},
	}
	for _, tt := range tests {
		if got := footer(tt.v); got != tt.want {
			t.Errorf("footer() = %q, want %q", got, tt.want)
		}
	}
	if got := stepDetail(plan.Step{Why: "w", Techniques: []string{"a", "b"}, Pitfalls: []string{"p"}}, []int{1, 2}); got != "Why: w\nTechniques: a / b\nPitfalls: p\nBuilds on: step 1, 2" {
		t.Errorf("stepDetail() = %q", got)
	}
}

// TestShowPathSaves drives the view with typed keys and checks what is saved.
func TestShowPathSaves(t *testing.T) {
	tests := []struct {
		name     string
		keys     string
		wantOut  string
		wantDone []string
	}{
		{name: "space then enter saves", keys: " \r", wantOut: "[x] 1. React basics", wantDone: []string{"react.basics"}},
		{name: "esc leaves", keys: " \x1b", wantOut: "Left without saving; your progress is unchanged."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := skillgraph.Parse([]byte(readSkills(t)))
			if err != nil {
				t.Fatal(err)
			}
			var saved0 store.State
			if err := json.Unmarshal([]byte(state(testProfile, nextGoal, modelGaps, twoSteps)), &saved0); err != nil {
				t.Fatal(err)
			}
			st := store.NewFile(filepath.Join(t.TempDir(), "state.json"))
			goal, _ := g.Get(113)
			var out bytes.Buffer
			forms := tui.Forms{In: strings.NewReader(tt.keys), Out: &bytes.Buffer{}}
			if err := showPath(t.Context(), forms, &out, g, goal, &saved0, st, 20, time.Now()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("output lacks %q:\n%s", tt.wantOut, out.String())
			}
			saved, err := st.Load(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var gotDone []string
			if saved.Progress != nil {
				gotDone = slices.Sorted(maps.Keys(saved.Progress.Done))
			}
			if !slices.Equal(gotDone, tt.wantDone) {
				t.Errorf("saved done = %v, want %v", gotDone, tt.wantDone)
			}
		})
	}
}
