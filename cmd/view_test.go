package cmd

import (
	"bytes"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// reactDone has step 1 of twoSteps done, plus a step a rebuilt path dropped.
const reactDone = `"progress":{"done":{` +
	`"react.basics":{"at":"2026-12-02T10:00:00Z","title":"React basics"},` +
	`"vue.basics":{"at":"2026-12-01T10:00:00Z","title":"Vue basics"}},"updated_at":"2026-12-02T10:00:00Z"}`

func decodeView(t *testing.T, out string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("output is not one JSON document: %v\n%s", err, out)
	}
	return v
}

func TestJSONOutput(t *testing.T) {
	tests := []struct {
		name  string
		state string
		args  []string
		check func(t *testing.T, v map[string]any)
	}{
		{
			name: "progress, nothing done", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"progress", "--json"},
			check: func(t *testing.T, v map[string]any) {
				keys := slices.Sorted(maps.Keys(v))
				want := []string{"actual", "built_at", "complete", "daily_minutes", "done_minutes", "expected_minutes", "goal", "left_minutes", "lost", "model", "offline", "planned", "steps"}
				if !slices.Equal(keys, want) {
					t.Errorf("keys = %v, want %v", keys, want)
				}
				step := v["steps"].([]any)[1].(map[string]any)
				if step["number"] != 2.0 || step["slug"] != "nextjs.basics" || step["skill"] != "Next.js" || step["done"] != false ||
					step["next"] != false || step["requires"].([]any)[0] != "react.basics" || step["done_at"] != nil {
					t.Errorf("step 2 = %v", step)
				}
				if v["actual"] != nil || v["lost"] == nil || len(v["lost"].([]any)) != 0 || v["planned"].(map[string]any)["days"] != 15.0 {
					t.Errorf("actual %v, lost %v, planned %v; want null, [], 15 days", v["actual"], v["lost"], v["planned"])
				}
			},
		},
		{
			name: "done, with a lost step", state: state(testProfile, nextGoal, modelGaps, twoSteps, reactDone), args: []string{"done", "2", "--json"},
			check: func(t *testing.T, v map[string]any) {
				lost := v["lost"].([]any)
				if len(lost) != 1 || lost[0].(map[string]any)["title"] != "Vue basics" {
					t.Errorf("lost = %v, want Vue basics", lost)
				}
				if v["complete"] != true || v["planned"] != nil || v["actual"] != nil {
					t.Errorf("complete %v, planned %v, actual %v; want true, null, null", v["complete"], v["planned"], v["actual"])
				}
			},
		},
		{
			name: "undone", state: state(testProfile, nextGoal, modelGaps, twoSteps, reactDone), args: []string{"undone", "react.basics", "--json"},
			check: func(t *testing.T, v map[string]any) {
				if step := v["steps"].([]any)[0].(map[string]any); step["done"] != false || step["next"] != true {
					t.Errorf("step 1 = %v, want open and next", step)
				}
			},
		},
		{
			name: "path without gaps is empty and complete", state: state(testProfile, nextGoal, `"gaps":{"gaps":[]}`), args: []string{"path", "--json"},
			check: func(t *testing.T, v map[string]any) {
				if v["complete"] != true || len(v["steps"].([]any)) != 0 {
					t.Errorf("complete %v, steps %v; want true, []", v["complete"], v["steps"])
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, _, err := runGriot(t, tt.state, "", tt.args...)
			if err != nil {
				t.Fatalf("error = %v\n%s", err, out)
			}
			tt.check(t, decodeView(t, out))
		})
	}
}

// TestPathJSONNotices builds a path offline and checks the offline notice
// goes to stderr, leaving stdout one JSON document.
func TestPathJSONNotices(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("GRIOT_STATE_FILE", statePath)
	t.Setenv("ANTHROPIC_API_KEY", "")
	writeTestFile(t, statePath, state(testProfile, nextGoal, savedGaps))

	var stdout, stderr bytes.Buffer
	root := NewRoot(readSkills(t))
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"path", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	v := decodeView(t, stdout.String())
	if v["offline"] != true || len(v["steps"].([]any)) != 1 {
		t.Errorf("view = %v, want one offline step", v)
	}
	if !strings.Contains(stderr.String(), "Offline:") {
		t.Errorf("stderr = %q, want the offline notice", stderr.String())
	}
}

func TestLostAndUndoneText(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantOut  []string
		notOut   []string
		wantDone []string
		wantErr  string
	}{
		{
			name: "progress lists lost steps", args: []string{"progress"},
			wantOut:  []string{"Not in this path any more", "  vue.basics  Vue basics, done 1 Dec"},
			wantDone: []string{"react.basics", "vue.basics"},
		},
		{
			name: "path lists lost steps", args: []string{"path"},
			wantOut:  []string{"Path to Next.js", "  vue.basics  Vue basics, done 1 Dec"},
			wantDone: []string{"react.basics", "vue.basics"},
		},
		{
			name: "undone saves", args: []string{"undone", "1"},
			wantOut:  []string{"[ ] 1. React basics  (1 h)  <- next"},
			wantDone: []string{"vue.basics"},
		},
		{
			name: "undone clears a lost step", args: []string{"undone", "vue.basics"},
			notOut:   []string{"Not in this path any more"},
			wantDone: []string{"react.basics"},
		},
		{name: "done rejects a lost step", args: []string{"done", "vue.basics"}, wantErr: `no step "vue.basics"`},
		{name: "undone needs a step", args: []string{"undone"}, wantErr: "requires at least 1 arg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, after, err := runGriot(t, state(testProfile, nextGoal, modelGaps, twoSteps, reactDone), "", tt.args...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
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
			for _, slug := range []string{"nextjs.basics", "react.basics", "vue.basics"} {
				if _, ok := after.Progress.Done[slug]; ok {
					gotDone = append(gotDone, slug)
				}
			}
			if !slices.Equal(gotDone, tt.wantDone) {
				t.Errorf("saved done = %v, want %v", gotDone, tt.wantDone)
			}
		})
	}
}
