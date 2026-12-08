package gap

import (
	"context"
	"errors"
	"fmt"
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

// edited is an analysis for Next.js with a reason, a question and a gap out
// of the path, so tests can see what an edit keeps.
func edited() Analysis {
	return Analysis{Gaps: []Gap{
		{SkillID: 113, Priority: 1, Weight: 5, Confidence: 0.9, Reason: "Your goal."},
		{SkillID: 9, Priority: 2, Weight: 4, Confidence: 0.4, Reason: "Next.js is built on React.", Question: "Used React?"},
		{SkillID: 7, Priority: 3, Weight: 3, Confidence: 0.8, Reason: "Under it all.", NotInPath: true},
	}}
}

func TestEdit(t *testing.T) {
	learnerNode := Gap{SkillID: 33, Weight: learnerWeight, Confidence: 1, Reason: "Added by you.", ByLearner: true}
	tests := []struct {
		name    string
		start   Analysis
		picks   []Pick
		want    []Gap // full gaps, priorities included
		wantErr string
	}{
		{
			name:  "same picks keep every field",
			start: edited(),
			picks: []Pick{{113, true}, {9, true}, {7, false}},
			want:  edited().Gaps,
		},
		{
			name:  "priorities follow the order of picks",
			start: edited(),
			picks: []Pick{{9, true}, {113, true}, {7, false}},
			want:  []Gap{withPriority(edited().Gaps[1], 1), withPriority(edited().Gaps[0], 2), edited().Gaps[2]},
		},
		{
			name:  "in and out of the path",
			start: edited(),
			picks: []Pick{{113, false}, {9, true}, {7, true}},
			want:  []Gap{withOut(edited().Gaps[0], true), edited().Gaps[1], withOut(edited().Gaps[2], false)},
		},
		{
			name:  "a removed gap goes and the rest renumber",
			start: edited(),
			picks: []Pick{{113, true}, {7, false}},
			want:  []Gap{edited().Gaps[0], withPriority(edited().Gaps[2], 2)},
		},
		{
			name:  "an added skill becomes a learner gap",
			start: edited(),
			picks: []Pick{{113, true}, {33, true}},
			want:  []Gap{edited().Gaps[0], withPriority(learnerNode, 2)},
		},
		{
			name:  "an added skill can start out of the path",
			start: edited(),
			picks: []Pick{{33, false}},
			want:  []Gap{withOut(withPriority(learnerNode, 1), true)},
		},
		{
			name:  "a learner gap stays a learner gap in a later edit",
			start: Analysis{Gaps: []Gap{withPriority(learnerNode, 1)}},
			picks: []Pick{{113, true}, {33, true}},
			want:  []Gap{{SkillID: 113, Priority: 1, Weight: learnerWeight, Confidence: 1, Reason: "Added by you.", ByLearner: true}, withPriority(learnerNode, 2)},
		},
		{name: "no picks leaves no gaps", start: edited(), picks: nil, want: []Gap{}},
		{name: "a skill picked twice", start: edited(), picks: []Pick{{9, true}, {9, false}}, wantErr: "listed twice"},
		{name: "a skill not in the graph", start: edited(), picks: []Pick{{4242, true}}, wantErr: "not in the skill graph"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.start.Gaps
			snapshot := slices.Clone(before)
			got, err := tt.start.Edit(testGraph(t), tt.picks)
			if !slices.Equal(before, snapshot) {
				t.Errorf("Edit changed the caller's gaps: %+v", before)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Edit() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Edit() error = %v", err)
			}
			if !slices.Equal(got.Gaps, tt.want) {
				t.Errorf("Edit() =\n  %+v\nwant\n  %+v", got.Gaps, tt.want)
			}
		})
	}
}

func withPriority(g Gap, p int) Gap { g.Priority = p; return g }
func withOut(g Gap, out bool) Gap   { g.NotInPath = out; return g }

// TestEditLimits checks the 15-gap cap and that an offline analysis stays offline.
func TestEditLimits(t *testing.T) {
	var skills []string
	for id := 1; id <= MaxGaps+1; id++ {
		skills = append(skills, fmt.Sprintf(`{"id":%d,"name":"S%d"}`, id, id))
	}
	g, err := skillgraph.Parse([]byte("[" + strings.Join(skills, ",") + "]"))
	if err != nil {
		t.Fatal(err)
	}
	var picks []Pick
	for id := 1; id <= MaxGaps; id++ {
		picks = append(picks, Pick{id, true})
	}
	offline := Analysis{Offline: true}
	a, err := offline.Edit(g, picks)
	if err != nil || len(a.Gaps) != MaxGaps || !a.Offline {
		t.Fatalf("Edit() with %d picks = %d gaps, offline %v, %v; want all kept, offline", MaxGaps, len(a.Gaps), a.Offline, err)
	}
	if _, err := offline.Edit(g, append(picks, Pick{MaxGaps + 1, true})); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("Edit() with %d picks error = %v, want the cap", MaxGaps+1, err)
	}
}

func TestInPath(t *testing.T) {
	a := edited()
	a.Offline = true
	got := a.InPath()
	var ids []int
	for _, g := range got.Gaps {
		ids = append(ids, g.SkillID)
	}
	if !slices.Equal(ids, []int{113, 9}) || !got.Offline {
		t.Errorf("InPath() = %v, offline %v; want [113 9] in order, offline", ids, got.Offline)
	}
	allOut := Analysis{Gaps: []Gap{withOut(gp(9, 1, 1), true)}}
	if got := allOut.InPath(); len(got.Gaps) != 0 {
		t.Errorf("InPath() with every gap out = %+v, want none", got.Gaps)
	}
}
