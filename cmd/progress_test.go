package cmd

import (
	"strings"
	"testing"
)

// twoSteps is a saved path for modelGaps: React.js, then Next.js which requires it.
const twoSteps = `"path":{"steps":[` +
	`{"slug":"react.basics","title":"React basics","skill_id":9,"minutes":60,"why":"W","techniques":["a"],"pitfalls":["b"]},` +
	`{"slug":"nextjs.basics","title":"Next.js basics","skill_id":113,"minutes":90,"why":"W","techniques":["a"],"pitfalls":["b"],"requires":["react.basics"]}` +
	`],"model":"claude-test","created_at":"2026-12-01T09:00:00Z"}`

func TestProgressCmd(t *testing.T) {
	tests := []struct {
		name     string
		state    string
		args     []string
		wantOut  []string
		notOut   []string
		wantErr  string
		wantDone []string // slugs saved as done afterwards
	}{
		{name: "no path", state: state(testProfile, nextGoal, modelGaps), args: []string{"progress"}, wantErr: "run griot path first"},
		{name: "invalid saved path", state: state(testProfile, nextGoal, savedGaps, invalidPath), args: []string{"progress"}, wantErr: "saved path is invalid"},
		{name: "bad budget", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"progress", "--minutes", "0"}, wantErr: "out of range"},
		{
			name: "nothing done", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"progress"},
			wantOut: []string{
				"[ ] 1. React basics  (1 h)  <- next", "[ ] 2. Next.js basics  (1 h 30 min)\n",
				"0 of 2 steps done, 0 min of 2 h 30 min.", "Planned pace (10 of your 20 min a day): 15 days",
				"Your pace: not measured yet.",
			},
		},
		{
			name: "done saves and re-estimates", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"done", "1"},
			wantOut:  []string{"[x] 1. React basics  (1 h)  done ", "[ ] 2. Next.js basics  (1 h 30 min)  <- next", "Left: 1 h 30 min.", "Your pace (", "last update today"},
			wantDone: []string{"react.basics"},
		},
		{
			name: "done by slug, all steps", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"done", "nextjs.basics", "1"},
			wantOut:  []string{"2 of 2 steps done", "Path complete."},
			notOut:   []string{"Left:", "pace"},
			wantDone: []string{"nextjs.basics", "react.basics"},
		},
		{
			name: "unknown step saves nothing", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"done", "1", "3"},
			wantErr: `no step "3" in the path: use a step number from 1 to 2`,
		},
		{
			name: "already done keeps the saved date", args: []string{"done", "1"},
			state:    state(testProfile, nextGoal, modelGaps, twoSteps, `"progress":{"done":{"react.basics":"2026-12-02T10:00:00Z"},"updated_at":"2026-12-02T10:00:00Z"}`),
			wantOut:  []string{"done 2 Dec", "Your pace (30 min a day, last update"},
			wantDone: []string{"react.basics"},
		},
		{name: "done needs a step", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"done"}, wantErr: "requires at least 1 arg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, after, err := runGriot(t, tt.state, "", tt.args...)
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
			if tt.wantErr == "" && err != nil {
				t.Fatalf("error = %v\n%s", err, out)
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			for _, not := range tt.notOut {
				if strings.Contains(out, not) {
					t.Errorf("output has %q:\n%s", not, out)
				}
			}
			var gotDone []string
			if after.Progress != nil {
				for _, slug := range []string{"nextjs.basics", "react.basics"} {
					if _, ok := after.Progress.Done[slug]; ok {
						gotDone = append(gotDone, slug)
					}
				}
			}
			if strings.Join(gotDone, ",") != strings.Join(tt.wantDone, ",") {
				t.Errorf("saved done = %v, want %v", gotDone, tt.wantDone)
			}
		})
	}
}

// TestProgressSurvivesRebuild checks that rerunning gap clears the path but
// keeps progress, which Check then matches against the rebuilt path by slug.
func TestProgressSurvivesRebuild(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	done := `"progress":{"done":{"skill113":"2026-12-02T10:00:00Z"},"updated_at":"2026-12-02T10:00:00Z"}`
	_, after, err := runGriot(t, state(testProfile, nextGoal, savedGaps, savedPath, done), "", "gap")
	if err != nil {
		t.Fatal(err)
	}
	if after.Path != nil || after.Progress == nil || after.Progress.Done["skill113"].At.IsZero() {
		t.Fatalf("after gap: path %v, progress %v; want path cleared, progress kept", after.Path, after.Progress)
	}
}
