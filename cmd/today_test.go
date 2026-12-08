package cmd

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseNow(t *testing.T) {
	real := time.Date(2026, 12, 8, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		in      string
		want    time.Time
		wantErr bool
	}{
		{in: "", want: real},
		{in: "+0d", want: real},
		{in: "+2d", want: real.AddDate(0, 0, 2)},
		{in: "2026-12-10", want: time.Date(2026, 12, 10, 14, 30, 0, 0, time.UTC)},
		{in: "+2", wantErr: true},
		{in: "2d", wantErr: true},
		{in: "+-1d", wantErr: true},
		{in: "+400d", wantErr: true},
		{in: "yesterday", wantErr: true},
		{in: "2026-13-01", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseNow(tt.in, real)
			if (err != nil) != tt.wantErr || !got.Equal(tt.want) {
				t.Errorf("parseNow(%q) = %v, %v; want %v, error %v", tt.in, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// doneSteps marks both twoSteps steps done, two days ago, so their first
// review was due yesterday.
func doneSteps() string {
	at := time.Now().AddDate(0, 0, -2).Format(time.RFC3339)
	return fmt.Sprintf(`"progress":{"done":{"react.basics":{"at":%q,"title":"React basics"},"nextjs.basics":{"at":%q,"title":"Next.js basics"}},"updated_at":%q}`, at, at, at)
}

func TestTodayCmd(t *testing.T) {
	reactDone := `"progress":{"done":{"react.basics":{"at":"` + time.Now().Format(time.RFC3339) + `","title":"React basics"}}}`
	tests := []struct {
		name    string
		state   string
		args    []string
		wantOut []string
		notOut  []string
		wantErr string
	}{
		{name: "no path", state: state(testProfile, nextGoal, modelGaps), wantErr: "run griot path first"},
		{name: "bad --now", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"--now", "soon"}, wantErr: "--now"},
		{name: "bad budget", state: state(testProfile, nextGoal, modelGaps, twoSteps), args: []string{"--minutes", "0"}, wantErr: "out of range"},
		{
			name: "first day: the next step only", state: state(testProfile, nextGoal, modelGaps, twoSteps),
			wantOut: []string{": 20 min.", "Next step, 20 min:", "1. React basics  (1 h in all)", "Try: a"},
			notOut:  []string{"Reviews"},
		},
		{
			name: "missed a day: reviews first, still 20 min", state: state(testProfile, nextGoal, modelGaps, twoSteps, reactDone), args: []string{"--now", "+2d"},
			wantOut: []string{"Reviews, 3 min", "1. React basics  3 min, 1 day overdue", "check this pitfall: b", "Next step, 17 min:", "2. Next.js basics"},
		},
		{
			name: "small budget moves a review", state: state(testProfile, nextGoal, modelGaps, twoSteps, doneSteps()), args: []string{"--minutes", "8"},
			wantOut: []string{"Reviews, 3 min", "Not today: 1 due review, moved to the next session.", "The path is complete, so today is reviews only."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, _, err := runGriot(t, tt.state, "", append([]string{"today"}, tt.args...)...)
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
		})
	}
}

func TestReviewedCmd(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantOut     string
		wantErr     string
		wantReviews int // reviews saved for react.basics
	}{
		{name: "records and says when next", args: []string{"1"}, wantOut: "Reviewed React basics; next review ", wantReviews: 1},
		{name: "one bad step saves nothing", args: []string{"1", "7"}, wantErr: `no step "7"`},
		{name: "needs a step", wantErr: "requires at least 1 arg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "")
			out, after, err := runGriot(t, state(testProfile, nextGoal, modelGaps, twoSteps, doneSteps()), "", append([]string{"reviewed"}, tt.args...)...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
			} else if err != nil || !strings.Contains(out, tt.wantOut) {
				t.Fatalf("output %q, error %v; want %q", out, err, tt.wantOut)
			}
			if got := len(after.Progress.Done["react.basics"].Reviews); got != tt.wantReviews {
				t.Errorf("saved %d reviews, want %d", got, tt.wantReviews)
			}
		})
	}
}
