package coach

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/profile"
)

func TestStaticNext(t *testing.T) {
	qs := staticQuestions()
	background, years, skills := qs[0].text, qs[1].text, qs[2].text
	tests := []struct {
		name   string
		turns  []profile.Turn
		wantQ  string // question asked, matched by suffix; empty means finished
		wantSk int
	}{
		{name: "first question", wantQ: background},
		{name: "next unanswered", turns: answers(background, "Go"), wantQ: years},
		{name: "bad years re-asked with reason", turns: answers(background, "Go", years, "lots"), wantQ: "invalid syntax). " + years},
		{name: "years out of range", turns: answers(background, "Go", years, "61"), wantQ: "out of range 0-60). " + years},
		{name: "skill without level", turns: answers(background, "Go", years, "3", skills, "Rust"), wantQ: "want name:level). " + skills},
		{name: "skill level out of range", turns: answers(background, "Go", years, "3", skills, "Rust:7"), wantQ: "level 7 out of range"},
		{name: "duplicate skills", turns: answers(background, "Go", years, "3", skills, "Rust:1, rust:2"), wantQ: "listed twice"},
		{
			name:   "re-asked answer replaces the bad one",
			turns:  answers(background, "Go", years, "x", "Could not use that answer (x). "+years, "3", skills, "Rust:1, Docker : 4"),
			wantSk: 2,
		},
		{
			name:   "model turns before a fallback are ignored",
			turns:  answers("Model question?", "anything", background, "Go", years, "3", skills, "Rust:1"),
			wantSk: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			step, err := Static{}.Next(t.Context(), "", tt.turns)
			if err != nil {
				t.Fatalf("Next() error = %v", err)
			}
			if tt.wantQ != "" {
				if !strings.Contains(step.Question, tt.wantQ) || step.Profile != nil {
					t.Fatalf("Next() = %+v, want question containing %q", step, tt.wantQ)
				}
				return
			}
			if step.Profile == nil || step.Profile.Validate() != nil || len(step.Profile.Skills) != tt.wantSk {
				t.Fatalf("Next() = %+v, want valid profile with %d skills", step, tt.wantSk)
			}
		})
	}
}

// answers pairs questions with answers: q1, a1, q2, a2, ...
func answers(qa ...string) []profile.Turn {
	var turns []profile.Turn
	for i := 0; i+1 < len(qa); i += 2 {
		turns = append(turns, profile.Turn{Question: qa[i], Answer: qa[i+1]})
	}
	return turns
}

type fakeInterviewer struct {
	step  profile.Step
	err   error
	calls int
}

func (f *fakeInterviewer) Next(context.Context, string, []profile.Turn) (profile.Step, error) {
	f.calls++
	return f.step, f.err
}

func (f *fakeInterviewer) Analyze(context.Context, gap.Input) (gap.Analysis, error) {
	f.calls++
	return gap.Analysis{}, f.err
}

func (f *fakeInterviewer) Generate(context.Context, plan.Input) (plan.Path, error) {
	f.calls++
	return plan.Path{}, f.err
}

func TestFallback(t *testing.T) {
	errDown := errors.New("model down")
	tests := []struct {
		name         string
		primaryErr   error
		cancel       bool
		wantQ        string
		wantErr      bool
		wantPrimary  int // primary calls over two Next calls
		wantFellBack int
	}{
		{name: "primary works", wantQ: "model?", wantPrimary: 2},
		{name: "primary fails, static sticks", primaryErr: errDown, wantQ: "static?", wantPrimary: 1, wantFellBack: 1},
		{name: "cancelled, no fallback", primaryErr: context.Canceled, cancel: true, wantErr: true, wantPrimary: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			primary := &fakeInterviewer{step: profile.Step{Question: "model?"}, err: tt.primaryErr}
			var fellBack []error
			f := &Fallback{
				Primary:    primary,
				Static:     &fakeInterviewer{step: profile.Step{Question: "static?"}},
				OnFallback: func(err error) { fellBack = append(fellBack, err) },
			}
			ctx, cancel := context.WithCancel(t.Context())
			if tt.cancel {
				cancel()
			}
			defer cancel()
			for range 2 {
				step, err := f.Next(ctx, "", nil)
				if (err != nil) != tt.wantErr || step.Question != tt.wantQ {
					t.Fatalf("Next() = %+v, %v; want question %q, error %v", step, err, tt.wantQ, tt.wantErr)
				}
			}
			if primary.calls != tt.wantPrimary || len(fellBack) != tt.wantFellBack {
				t.Errorf("primary calls = %d, fallbacks = %d; want %d, %d", primary.calls, len(fellBack), tt.wantPrimary, tt.wantFellBack)
			}
			if tt.wantFellBack > 0 && !errors.Is(fellBack[0], errDown) {
				t.Errorf("OnFallback got %v, want %v", fellBack[0], errDown)
			}
		})
	}
}

// TestFallbackSticksAcrossFeatures checks a gap analysis failure keeps the
// rest of the session offline, so the learner sees one switch, not several.
func TestFallbackSticksAcrossFeatures(t *testing.T) {
	primary := &fakeInterviewer{err: errors.New("model down")}
	static := &fakeInterviewer{step: profile.Step{Question: "static?"}}
	fallbacks := 0
	f := &Fallback{Primary: primary, Static: static, OnFallback: func(error) { fallbacks++ }}

	if _, err := f.Analyze(t.Context(), gap.Input{}); err != nil {
		t.Fatalf("Analyze() error = %v, want static result", err)
	}
	if step, err := f.Next(t.Context(), "", nil); err != nil || step.Question != "static?" {
		t.Fatalf("Next() = %+v, %v; want static question", step, err)
	}
	if _, err := f.Generate(t.Context(), plan.Input{}); err != nil {
		t.Fatalf("Generate() error = %v, want static result", err)
	}
	if primary.calls != 1 || static.calls != 3 || fallbacks != 1 {
		t.Errorf("primary %d, static %d, fallbacks %d; want 1, 3, 1", primary.calls, static.calls, fallbacks)
	}
}
