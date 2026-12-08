package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zewolfe/griot/internal/store"
)

const (
	testProfile = `"profile":{"background":"TypeScript backend","years_experience":8,"skills":[{"name":"JavaScript","level":4},{"name":"Node.js","level":4}]}`
	nextGoal    = `"goal":{"skill_id":113}`
	savedGaps   = `"gaps":{"gaps":[{"skill_id":113,"priority":1,"weight":5,"confidence":0,"reason":"Your goal."}],"offline":true}`
)

// runGriot runs one command against a fresh state file seeded with state,
// and returns the output and the state afterwards.
func runGriot(t *testing.T, state, input string, args ...string) (string, store.State, error) {
	t.Helper()
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("GRIOT_STATE_FILE", statePath)
	if state != "" {
		writeTestFile(t, statePath, state)
	}
	var out bytes.Buffer
	root := NewRoot(readSkills(t))
	root.SetIn(strings.NewReader(input))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()

	var after store.State
	if data, readErr := os.ReadFile(statePath); readErr == nil {
		if jsonErr := json.Unmarshal(data, &after); jsonErr != nil {
			t.Fatalf("state after run: %v", jsonErr)
		}
	}
	return out.String(), after, err
}

// fakeModel serves fixtures from the coach package; the first reply until
// the request carries the learner's answers, then the second.
func fakeModel(t *testing.T, first, second string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		name := first
		if strings.Contains(string(body), `\"answers\"`) {
			name = second
		}
		data, err := os.ReadFile("../internal/coach/testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
}

func TestGoalSetCmd(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantOut  string
		wantErr  string
		wantGoal int
	}{
		{name: "sets goal and clears gaps", args: []string{"stack", "next.js"}, wantOut: "Goal set: learn Next.js.", wantGoal: 113},
		{name: "multi-word skill", args: []string{"stack", "Microsoft", "Power", "BI"}, wantOut: "learn Microsoft Power BI"},
		{name: "unknown kind", args: []string{"role", "Golang"}, wantErr: "only stack goals"},
		{name: "unknown skill", args: []string{"stack", "Go"}, wantErr: `"Go" is not in the skill graph`},
		{name: "missing skill", args: []string{"stack"}, wantErr: "requires at least 2 arg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, state, err := runGriot(t, "{"+testProfile+","+savedGaps+"}", "", append([]string{"goal", "set"}, tt.args...)...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				if state.Goal != nil || state.Gaps == nil {
					t.Errorf("failed goal set changed state: %+v", state)
				}
				return
			}
			if err != nil || !strings.Contains(out, tt.wantOut) {
				t.Fatalf("output %q, error %v; want %q", out, err, tt.wantOut)
			}
			if state.Goal == nil || state.Gaps != nil || state.Profile == nil {
				t.Fatalf("state = %+v; want goal set, gaps cleared, profile kept", state)
			}
			if tt.wantGoal != 0 && state.Goal.SkillID != tt.wantGoal {
				t.Errorf("goal skill = %d, want %d", state.Goal.SkillID, tt.wantGoal)
			}
		})
	}
}

func TestGapCmd(t *testing.T) {
	tests := []struct {
		name      string
		state     string
		model     [2]string // fixtures for the fake model; empty means offline
		modelDown bool
		input     string
		wantOut   []string
		wantErr   string
		wantGaps  int
	}{
		{name: "no profile", state: "{" + nextGoal + "}", wantErr: "run griot profile first"},
		{name: "no goal", state: "{" + testProfile + "}", wantErr: "run griot goal set stack"},
		{name: "goal not in graph", state: "{" + testProfile + `,"goal":{"skill_id":4242}}`, wantErr: "skill id 4242 is not in the skill graph"},
		{
			name: "offline", state: "{" + testProfile + "," + nextGoal + "}",
			wantOut:  []string{"Offline:", "Gaps to Next.js, saved:", "1  Next.js  yes      5/5     offline"},
			wantGaps: 1,
		},
		{
			name: "low confidence asks, then reanalyses", state: "{" + testProfile + "," + nextGoal + "}",
			model: [2]string{"gaps.json", "gaps_confident.json"}, input: "Yes, three years of hooks.\n",
			wantOut:  []string{"unsure about some gaps", "Have you built React components with hooks?", "Next.js  yes      5/5     0.90"},
			wantGaps: 1,
		},
		{
			name: "still unsure is marked low", state: "{" + testProfile + "," + nextGoal + "}",
			model: [2]string{"gaps.json", "gaps.json"}, input: "Not sure.\n",
			wantOut:  []string{"React.js  yes      4/5     0.40 (low)"},
			wantGaps: 2,
		},
		{
			name: "learner input ends", state: "{" + testProfile + "," + nextGoal + "}",
			model: [2]string{"gaps.json", "gaps.json"}, wantErr: "input ended",
		},
		{
			name: "model down falls back", state: "{" + testProfile + "," + nextGoal + "}", modelDown: true,
			wantOut:  []string{"The model is unavailable: the API answered 401 Unauthorized.", "Continuing offline.", "offline"},
			wantGaps: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			switch {
			case tt.modelDown:
				t.Setenv("ANTHROPIC_API_KEY", "sk-test")
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, http.StatusUnauthorized)
				}))
				t.Cleanup(srv.Close)
				t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
			case tt.model[0] != "":
				fakeModel(t, tt.model[0], tt.model[1])
			}
			out, state, err := runGriot(t, tt.state, tt.input, "gap")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				if state.Gaps != nil {
					t.Errorf("failed analysis saved gaps: %+v", state.Gaps)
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
			if state.Gaps == nil || len(state.Gaps.Gaps) != tt.wantGaps {
				t.Errorf("saved gaps = %+v, want %d", state.Gaps, tt.wantGaps)
			}
			if strings.Contains(out, "sk-test") {
				t.Errorf("API key leaked:\n%s", out)
			}
		})
	}
}

func TestProfileClearsGaps(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	_, state, err := runGriot(t, "{"+testProfile+","+nextGoal+","+savedGaps+"}", offlineAnswers, "profile")
	if err != nil {
		t.Fatal(err)
	}
	if state.Gaps != nil || state.Goal == nil {
		t.Errorf("state = %+v; want gaps cleared and goal kept", state)
	}
}
