package gap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zewolfe/griot/internal/skillgraph"
)

func testGraph(t *testing.T) *skillgraph.Graph {
	t.Helper()
	g, err := skillgraph.Parse([]byte(`[{"id":113,"name":"Next.js","parent_id":33},{"id":33,"name":"Node.js","parent_id":7},
		{"id":7,"name":"JavaScript"},{"id":9,"name":"React.js","parent_id":7}]`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func gp(id, priority int, confidence float64) Gap {
	return Gap{SkillID: id, Priority: priority, Weight: 3, Confidence: confidence, Reason: "why"}
}

func TestValidate(t *testing.T) {
	g := testGraph(t)
	tests := []struct {
		name    string
		gaps    []Gap
		wantErr string
	}{
		{name: "valid", gaps: []Gap{gp(113, 2, 0.9), gp(9, 1, 0.5)}},
		{name: "no gaps", gaps: nil},
		{name: "too many", gaps: make([]Gap, MaxGaps+1), wantErr: "more than"},
		{name: "skill not in graph", gaps: []Gap{gp(999, 1, 1)}, wantErr: "not in the skill graph"},
		{name: "duplicate skill", gaps: []Gap{gp(9, 1, 1), gp(9, 2, 1)}, wantErr: "listed twice"},
		{name: "duplicate priority", gaps: []Gap{gp(9, 1, 1), gp(7, 1, 1)}, wantErr: "unique rank"},
		{name: "priority zero", gaps: []Gap{gp(9, 0, 1)}, wantErr: "unique rank"},
		{name: "priority past count", gaps: []Gap{gp(9, 2, 1)}, wantErr: "unique rank"},
		{name: "weight too low", gaps: []Gap{{SkillID: 9, Priority: 1, Weight: 0, Reason: "x"}}, wantErr: "weight"},
		{name: "weight too high", gaps: []Gap{{SkillID: 9, Priority: 1, Weight: 6, Reason: "x"}}, wantErr: "weight"},
		{name: "confidence below 0", gaps: []Gap{gp(9, 1, -0.1)}, wantErr: "confidence"},
		{name: "confidence above 1", gaps: []Gap{gp(9, 1, 1.1)}, wantErr: "confidence"},
		{name: "empty reason", gaps: []Gap{{SkillID: 9, Priority: 1, Weight: 3}}, wantErr: "reason: empty"},
		{name: "long reason", gaps: []Gap{{SkillID: 9, Priority: 1, Weight: 3, Reason: strings.Repeat("a", maxTextLen+1)}}, wantErr: "reason"},
		{name: "escape in question", gaps: []Gap{{SkillID: 9, Priority: 1, Weight: 3, Reason: "x", Question: "\x1b]0;hi\x07?"}}, wantErr: "question"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Analysis{Gaps: tt.gaps}.Validate(g)
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Validate() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

// replay returns its analyses in order and records the inputs it saw.
type replay struct {
	analyses []Analysis
	err      error
	seen     []Input
}

func (r *replay) Analyze(_ context.Context, in Input) (Analysis, error) {
	r.seen = append(r.seen, in)
	if r.err != nil {
		return Analysis{}, r.err
	}
	a := r.analyses[0]
	r.analyses = r.analyses[1:]
	return a, nil
}

func TestAnalyze(t *testing.T) {
	sure := Analysis{Gaps: []Gap{gp(113, 2, 0.9), gp(33, 1, 0.8)}}
	unsure := Analysis{Gaps: []Gap{gp(113, 1, 0.9), {SkillID: 9, Priority: 2, Weight: 4, Confidence: 0.4, Reason: "x", Question: "Used React?"}}}
	unsureNoQuestion := Analysis{Gaps: []Gap{gp(9, 1, 0.59)}}
	atThreshold := Analysis{Gaps: []Gap{gp(9, 1, ConfidenceThreshold)}}
	offline := Analysis{Gaps: []Gap{gp(113, 1, 0)}, Offline: true}
	var manyUnsure Analysis
	for i, id := range []int{113, 33, 7, 9} {
		manyUnsure.Gaps = append(manyUnsure.Gaps, gp(id, i+1, 0.1))
	}
	invalid := Analysis{Gaps: []Gap{gp(999, 1, 1)}}
	errBoom := errors.New("boom")

	tests := []struct {
		name      string
		an        *replay
		askErr    error
		wantAsked []string
		wantIDs   []int // gap skill IDs in priority order
		wantCalls int
		wantErr   string
	}{
		{name: "confident, no questions", an: &replay{analyses: []Analysis{sure}}, wantIDs: []int{33, 113}, wantCalls: 1},
		{name: "at threshold, no questions", an: &replay{analyses: []Analysis{atThreshold}}, wantIDs: []int{9}, wantCalls: 1},
		{
			name: "low confidence asks then reruns", an: &replay{analyses: []Analysis{unsure, sure}},
			wantAsked: []string{"Used React?"}, wantIDs: []int{33, 113}, wantCalls: 2,
		},
		{
			name: "missing question gets a standard one", an: &replay{analyses: []Analysis{unsureNoQuestion, sure}},
			wantAsked: []string{"How well do you know React.js, and where have you used it?"}, wantIDs: []int{33, 113}, wantCalls: 2,
		},
		{name: "offline never asks", an: &replay{analyses: []Analysis{offline}}, wantIDs: []int{113}, wantCalls: 1},
		{name: "analyser fails", an: &replay{err: errBoom}, wantErr: "boom", wantCalls: 1},
		{name: "invalid analysis", an: &replay{analyses: []Analysis{invalid}}, wantErr: "invalid analysis", wantCalls: 1},
		{name: "learner input fails", an: &replay{analyses: []Analysis{unsure}}, askErr: errBoom, wantAsked: []string{"Used React?"}, wantErr: "boom", wantCalls: 1},
		{name: "second run invalid", an: &replay{analyses: []Analysis{unsure, invalid}}, wantAsked: []string{"Used React?"}, wantErr: "invalid analysis", wantCalls: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			ask := func(_ context.Context, q string) (string, error) {
				asked = append(asked, q)
				return "answer to " + q, tt.askErr
			}
			a, err := Analyze(t.Context(), tt.an, ask, Input{Graph: testGraph(t)})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Analyze() error = %v, want containing %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Analyze() error = %v", err)
			}
			if !slices.Equal(asked, tt.wantAsked) {
				t.Errorf("asked %q, want %q", asked, tt.wantAsked)
			}
			var ids []int
			for _, g := range a.Gaps {
				ids = append(ids, g.SkillID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("gap IDs = %v, want %v", ids, tt.wantIDs)
			}
			if len(tt.an.seen) != tt.wantCalls {
				t.Fatalf("analyser called %d times, want %d", len(tt.an.seen), tt.wantCalls)
			}
			if tt.wantCalls == 2 {
				got := tt.an.seen[1].Answers
				if len(got) != len(tt.wantAsked) || got[0].Answer != "answer to "+got[0].Question {
					t.Errorf("second run got answers %+v", got)
				}
			}
		})
	}
	t.Run("questions capped", func(t *testing.T) {
		if got := Questions(manyUnsure, testGraph(t)); len(got) != len(manyUnsure.Gaps) {
			t.Fatalf("Questions() = %d, want %d under the cap", len(got), len(manyUnsure.Gaps))
		}
		// Questions does not validate, so repeating a gap is enough to pass the cap.
		for len(manyUnsure.Gaps) <= maxQuestions {
			manyUnsure.Gaps = append(manyUnsure.Gaps, manyUnsure.Gaps[0])
		}
		if got := Questions(manyUnsure, testGraph(t)); len(got) != maxQuestions {
			t.Errorf("Questions() = %d, want cap %d", len(got), maxQuestions)
		}
	})
}
