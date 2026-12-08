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

func TestToSummary(t *testing.T) {
	next := stepView{Number: 2, Next: true, Skill: "Next.js", Step: stepWith("Next.js basics", 90, "Port one route")}
	done := stepView{Number: 1, Done: true, Step: stepWith("React basics", 60, "Rebuild a UI")}
	planned := &paceView{MinutesPerDay: 10, Days: 9, Finish: "2026-12-16"}
	tests := []struct {
		name     string
		v        pathView
		wantText []string
		wantRows int
	}{
		{
			name:     "behind, pace not measured",
			v:        pathView{Goal: "Next.js", DailyMinutes: 20, Steps: []stepView{next}, LeftMinutes: 90, ExpectedMinutes: 30, Planned: planned},
			wantText: []string{"0 min of 1 h 30 min, 0 of 1 step", "30 min by today at the planned pace, 30 min behind", "not measured yet", "2. Next.js basics", "Next.js, 1 h 30 min", "Try: Port one route", "10 of 20 min"},
			wantRows: 3,
		},
		{
			name: "ahead, with pace and a lost step",
			v: pathView{Goal: "Next.js", DailyMinutes: 20, Steps: []stepView{done, next}, DoneMinutes: 60, LeftMinutes: 90, ExpectedMinutes: 20, Planned: planned,
				Actual: &paceView{MinutesPerDay: 30, Days: 3, Finish: "2026-12-10"}, Lost: lostVue()},
			wantText: []string{"1 h of 2 h 30 min, 1 of 2 steps", "40 min ahead", "30 min", "Thu 10 Dec 2026", "today", "No longer in the path: Vue basics, done 1 Dec (griot undone vue.basics clears it)"},
			wantRows: 4,
		},
		{
			name:     "complete",
			v:        pathView{Goal: "Next.js", Complete: true, Steps: []stepView{done}, DoneMinutes: 60, ExpectedMinutes: 60},
			wantText: []string{"1 h of 1 h, 1 of 1 step", "on plan", "Path complete."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := toSummary(tt.v, "")
			flat := strings.Join(append(append(append([]string{s.DoneLabel, s.PlanLabel}, s.Next...), s.Notes...), slices.Concat(s.Rows...)...), "|")
			for _, want := range tt.wantText {
				if !strings.Contains(flat, want) {
					t.Errorf("summary lacks %q: %s", want, flat)
				}
			}
			if len(s.Rows) != tt.wantRows || (tt.v.Complete && s.Next != nil) {
				t.Errorf("%d rows, next %v; want %d rows", len(s.Rows), s.Next, tt.wantRows)
			}
			if s.Done != fraction(tt.v.DoneMinutes, tt.v.DoneMinutes+tt.v.LeftMinutes) || s.Plan != fraction(tt.v.ExpectedMinutes, tt.v.DoneMinutes+tt.v.LeftMinutes) {
				t.Errorf("bars = %v, %v", s.Done, s.Plan)
			}
		})
	}
	if fraction(5, 0) != 0 {
		t.Error("fraction with no total should be 0")
	}
}

// TestShowProgressSaves drives the screen with typed keys against a real state file.
func TestShowProgressSaves(t *testing.T) {
	tests := []struct {
		name     string
		keys     string
		wantOut  string
		wantDone []string
	}{
		{name: "space then enter saves", keys: " \r", wantOut: "[x] 1. React basics", wantDone: []string{"react.basics"}},
		{name: "two steps, undo one", keys: "  u\r", wantOut: "1 of 2 steps done", wantDone: []string{"react.basics"}},
		{name: "undo with nothing to undo", keys: "u\r", wantOut: "0 of 2 steps done"},
		{name: "esc leaves", keys: " \x1b", wantOut: "Left without saving; your progress is unchanged."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := skillgraph.Parse([]byte(readSkills(t)))
			if err != nil {
				t.Fatal(err)
			}
			var loaded store.State
			if err := json.Unmarshal([]byte(state(testProfile, nextGoal, modelGaps, twoSteps)), &loaded); err != nil {
				t.Fatal(err)
			}
			st := store.NewFile(filepath.Join(t.TempDir(), "state.json"))
			goal, _ := g.Get(113)
			var out bytes.Buffer
			forms := tui.Forms{In: strings.NewReader(tt.keys), Out: &bytes.Buffer{}}
			if err := showProgress(t.Context(), forms, &out, g, goal, &loaded, st, 20, time.Now()); err != nil {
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

func stepWith(title string, minutes int, technique string) plan.Step {
	return plan.Step{Title: title, Minutes: minutes, Techniques: []string{technique}}
}

func lostVue() []plan.LostStep {
	return []plan.LostStep{{Slug: "vue.basics", Title: "Vue basics", DoneAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}}
}
