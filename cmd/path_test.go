package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	// modelGaps are React.js (9) and Next.js (113), matching the coach's path.json fixture.
	modelGaps = `"gaps":{"gaps":[{"skill_id":9,"priority":1,"weight":4,"confidence":0.8,"reason":"Next.js is built on React."},` +
		`{"skill_id":113,"priority":2,"weight":5,"confidence":0.9,"reason":"Your goal."}]}`
	// savedPath covers savedGaps (Next.js only).
	savedPath = `"path":{"steps":[{"slug":"nextjs.saved","title":"Saved step","skill_id":113,"minutes":40,"why":"W",` +
		`"techniques":["a"],"pitfalls":["b"]}],"model":"claude-old","prompt_version":1,"created_at":"2026-12-01T09:00:00Z"}`
	invalidPath = `"path":{"steps":[{"slug":"Bad Slug","title":"T","skill_id":113,"minutes":40,"why":"W",` +
		`"techniques":["a"],"pitfalls":["b"]}],"created_at":"2026-12-01T09:00:00Z"}`
)

func state(parts ...string) string {
	return "{" + strings.Join(parts, ",") + "}"
}

// modelDown points the coach at a server that rejects every call.
func modelDown(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
}

func TestPathCmd(t *testing.T) {
	tests := []struct {
		name      string
		state     string
		args      []string
		setup     func(t *testing.T)
		wantOut   []string
		notOut    []string
		wantErr   string
		wantSlug  string // first saved step; empty means no path saved
		wantModel string
	}{
		{name: "no gap analysis", state: state(testProfile, nextGoal), wantErr: "run griot profile, griot goal set and griot gap first"},
		{name: "no gaps", state: state(testProfile, nextGoal, `"gaps":{"gaps":[]}`), wantOut: []string{"No gaps, so no path: you already cover Next.js."}},
		{name: "budget too small", state: state(testProfile, nextGoal, savedGaps), args: []string{"--minutes", "1"}, wantErr: "out of range"},
		{
			name: "offline build is saved", state: state(testProfile, nextGoal, savedGaps),
			wantOut:  []string{"Offline:", "Path to Next.js, 1 step (built offline", "1. Learn Next.js  [Next.js, 2 h 30 min]", "Recall:", "15 days"},
			wantSlug: "skill113",
		},
		{
			name: "model build is saved", state: state(testProfile, nextGoal, modelGaps),
			setup: func(t *testing.T) { fakeModel(t, "path.json", "path.json") },
			wantOut: []string{
				"3 steps (built by claude-sonnet-4-5", "1. Components, props and JSX  [React.js, 1 h]",
				"Pitfalls: Using hooks in a server component / Treating it like a single-page app",
				"Builds on: step 1, 2", "Total: 4 h 30 min. At 20 min a day (10 for new steps, the rest for reviews): 27 days",
			},
			wantSlug: "react.components", wantModel: "claude-sonnet-4-5",
		},
		{
			name: "budget changes the projection", state: state(testProfile, nextGoal, savedGaps, savedPath), args: []string{"--minutes", "60"},
			wantOut: []string{"At 60 min a day (30 for new steps, the rest for reviews): 2 days"}, wantSlug: "nextjs.saved", wantModel: "claude-old",
		},
		{
			name: "saved path is read without the model", state: state(testProfile, nextGoal, savedGaps, savedPath), setup: modelDown,
			wantOut:  []string{"1. Saved step", "built by claude-old, 1 Dec 2026"},
			notOut:   []string{"unavailable", "Offline:"},
			wantSlug: "nextjs.saved", wantModel: "claude-old",
		},
		{name: "saved path invalid", state: state(testProfile, nextGoal, savedGaps, invalidPath), wantErr: "saved path is invalid", wantSlug: "Bad Slug"},
		{
			name: "model down falls back", state: state(testProfile, nextGoal, modelGaps), setup: modelDown,
			wantOut: []string{"The model is unavailable: the API answered 401 Unauthorized.", "Continuing offline.", "1. Learn React.js"},
			// React.js is not a parent of Next.js in the graph, so nothing builds on it.
			notOut:   []string{"sk-test", "Builds on"},
			wantSlug: "skill9",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			if tt.setup != nil {
				tt.setup(t)
			}
			out, after, err := runGriot(t, tt.state, "", append([]string{"path"}, tt.args...)...)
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
			gotSlug, gotModel := "", ""
			if after.Path != nil {
				gotSlug, gotModel = after.Path.Steps[0].Slug, after.Path.Model
			}
			if gotSlug != tt.wantSlug || gotModel != tt.wantModel {
				t.Errorf("saved path starts %q by %q, want %q by %q", gotSlug, gotModel, tt.wantSlug, tt.wantModel)
			}
		})
	}
}

func TestGapClearsPath(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	_, after, err := runGriot(t, state(testProfile, nextGoal, savedGaps, savedPath), "", "gap")
	if err != nil {
		t.Fatal(err)
	}
	if after.Path != nil || after.Gaps == nil {
		t.Errorf("after gap: path %v, gaps %v; want path cleared, new gaps saved", after.Path, after.Gaps)
	}
}
