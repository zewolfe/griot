package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/tui"
)

// noisyCoach writes a notice during each call, as the fallback does.
type noisyCoach struct {
	notices io.Writer
	err     error
}

func (c noisyCoach) call(name string) error {
	fmt.Fprintf(c.notices, "notice from %s\n", name)
	return c.err
}

func (c noisyCoach) Next(context.Context, string, []profile.Turn) (profile.Step, error) {
	return profile.Step{Question: "q?"}, c.call("Next")
}

func (c noisyCoach) Analyze(context.Context, gap.Input) (gap.Analysis, error) {
	return gap.Analysis{Offline: true}, c.call("Analyze")
}

func (c noisyCoach) Generate(context.Context, plan.Input) (plan.Path, error) {
	return plan.Path{Model: "m"}, c.call("Generate")
}

func TestSpinningCoach(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantTitles []string
		wantHeld   bool
	}{
		{name: "results pass through, notices after the spinner", wantTitles: []string{"Preparing your first question", "Analysing your gaps", "Building your learning path"}, wantHeld: true},
		{name: "errors pass through", err: errors.New("model down"), wantHeld: true},
		// The call may still be running after ctrl+c, so its notices are not printed.
		{name: "cancelled", err: tui.ErrCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			held := &bytes.Buffer{}
			s := &spinningCoach{
				coach: noisyCoach{notices: held, err: tt.err},
				forms: tui.Forms{In: iotest.OneByteReader(strings.NewReader("")), Out: &out, Accessible: true},
				held:  held,
				out:   &out,
			}
			// Each call's notice must be on screen as soon as that call returns.
			noticed := func(name string) bool { return strings.Contains(out.String(), "notice from "+name) }
			step, err := s.Next(t.Context(), "", nil)
			heldNext := noticed("Next")
			a, aErr := s.Analyze(t.Context(), gap.Input{})
			heldAnalyze := noticed("Analyze")
			p, pErr := s.Generate(t.Context(), plan.Input{})
			heldGenerate := noticed("Generate")
			for _, e := range []error{err, aErr, pErr} {
				if !errors.Is(e, tt.err) {
					t.Errorf("error = %v, want %v", e, tt.err)
				}
			}
			if tt.err == nil && (step.Question != "q?" || !a.Offline || p.Model != "m") {
				t.Errorf("results = %+v, %+v, %+v; want the coach's", step, a, p)
			}
			if errors.Is(tt.err, tui.ErrCancelled) && (step.Question != "" || p.Model != "") {
				t.Errorf("cancelled call returned results %+v, %+v", step, p)
			}
			for _, title := range tt.wantTitles {
				if !strings.Contains(out.String(), title) {
					t.Errorf("output lacks %q:\n%s", title, out.String())
				}
			}
			if heldNext != tt.wantHeld || heldAnalyze != tt.wantHeld || heldGenerate != tt.wantHeld {
				t.Fatalf("notices printed after Next, Analyze, Generate = %v, %v, %v; want %v:\n%s",
					heldNext, heldAnalyze, heldGenerate, tt.wantHeld, out.String())
			}
			if tt.wantTitles != nil && strings.Index(out.String(), "notice from Next") < strings.Index(out.String(), tt.wantTitles[0]) {
				t.Errorf("notice printed before the spinner:\n%s", out.String())
			}
		})
	}
}

func TestCoachForSkipsSpinner(t *testing.T) {
	tests := []struct {
		name   string
		apiKey config.Secret
	}{
		{"offline", ""},
		{"not a terminal", "sk-test"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.SetIn(strings.NewReader(""))
			cmd.SetOut(&bytes.Buffer{})
			cfg := config.Config{Model: "m", Timeout: 1, APIKey: tt.apiKey}
			if _, spins := coachFor(cmd, cfg, io.Discard).(*spinningCoach); spins {
				t.Error("coachFor() added a spinner")
			}
		})
	}
}
