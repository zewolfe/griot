package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/coach"
	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/tui"
)

// coachFor returns the coach, with a spinner around each model call when
// the model is in use and griot runs on a terminal.
func coachFor(cmd *cobra.Command, cfg config.Config, out io.Writer) coach.Coach {
	forms, onTerminal := terminalForms(cmd)
	if !onTerminal || cfg.APIKey == "" {
		return newCoach(cfg, out)
	}
	held := &bytes.Buffer{}
	return &spinningCoach{coach: newCoach(cfg, held), forms: forms, held: held, out: out}
}

// spinningCoach shows a spinner while the model works. Notices the coach
// writes meanwhile, such as a switch to offline, are held and printed once
// the spinner has cleared, so the two never draw over each other.
type spinningCoach struct {
	coach coach.Coach
	forms tui.Forms
	held  *bytes.Buffer
	out   io.Writer
}

func (s *spinningCoach) Next(ctx context.Context, resume string, turns []profile.Turn) (profile.Step, error) {
	title := "Reading your answer..."
	if len(turns) == 0 {
		title = "Preparing your first question..."
	}
	return spin(ctx, s, title, func(ctx context.Context) (profile.Step, error) { return s.coach.Next(ctx, resume, turns) })
}

func (s *spinningCoach) Analyze(ctx context.Context, in gap.Input) (gap.Analysis, error) {
	return spin(ctx, s, "Analysing your gaps...", func(ctx context.Context) (gap.Analysis, error) { return s.coach.Analyze(ctx, in) })
}

func (s *spinningCoach) Generate(ctx context.Context, in plan.Input) (plan.Path, error) {
	return spin(ctx, s, "Building your learning path...", func(ctx context.Context) (plan.Path, error) { return s.coach.Generate(ctx, in) })
}

func spin[T any](ctx context.Context, s *spinningCoach, title string, call func(context.Context) (T, error)) (T, error) {
	var v T
	err := s.forms.Wait(ctx, title, func(ctx context.Context) error {
		var err error
		v, err = call(ctx)
		return err
	})
	// On ctrl+c the call may still be finishing, so leave its results alone.
	if errors.Is(err, tui.ErrCancelled) {
		var zero T
		return zero, err
	}
	_, _ = io.Copy(s.out, s.held)
	return v, err
}
