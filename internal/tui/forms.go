// Package tui shows griot's prompts as huh forms on a terminal. It imports
// nothing from griot: callers pass text in and get text back, so the forms
// stay independent of profiles, coaches and storage.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/huh/v2/spinner"
	"charm.land/lipgloss/v2"
)

// ErrCancelled means the learner left a form with ctrl+c or esc.
var ErrCancelled = errors.New("cancelled")

// Forms runs one small form per prompt, so a caller can do slow work, such
// as a model call, between prompts.
type Forms struct {
	In  io.Reader
	Out io.Writer
	// Accessible swaps the forms for plain line prompts, for screen readers.
	Accessible bool
	// AnswerLimit caps an answer in bytes; zero means no cap.
	AnswerLimit int
}

func styles() (title, faint, box lipgloss.Style) {
	accent := lipgloss.Color("212")
	return lipgloss.NewStyle().Bold(true).Foreground(accent),
		lipgloss.NewStyle().Faint(true),
		lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1)
}

// Note prints a boxed title and body, such as a welcome.
func (f Forms) Note(title, body string) {
	t, _, box := styles()
	lipgloss.Fprintln(f.Out, box.Render(t.Render(title)+"\n"+body))
}

// Ask shows question in a text form and returns the trimmed answer. The
// question and answer stay on screen after the form closes, as a transcript.
func (f Forms) Ask(ctx context.Context, question string) (string, error) {
	var answer string
	field := huh.NewText().Title(question).Lines(3).Value(&answer).Validate(func(s string) error {
		if f.AnswerLimit > 0 && len(s) > f.AnswerLimit {
			return fmt.Errorf("keep it under %d bytes", f.AnswerLimit)
		}
		return nil
	})
	if err := f.run(ctx, field); err != nil {
		return "", err
	}
	answer = strings.TrimSpace(answer)
	t, faint, _ := styles()
	lipgloss.Fprintf(f.Out, "%s\n%s\n\n", t.Render(question), faint.Render("> "+answer))
	return answer, nil
}

// PickFile asks question as yes or no and, on yes, lets the learner pick a
// file with one of exts. validate runs on the chosen path, so a bad file is
// reported inside the picker. It returns "" when the learner says no.
func (f Forms) PickFile(ctx context.Context, question, title string, exts []string, validate func(path string) error) (string, error) {
	var add bool
	// Two forms, not one form with a hidden group: accessible mode asks hidden groups too.
	if err := f.run(ctx, huh.NewConfirm().Title(question).Value(&add)); err != nil || !add {
		return "", err
	}
	var path string
	picker := huh.NewFilePicker().Title(title).AllowedTypes(exts).Picking(true).Height(12).Value(&path)
	if validate != nil {
		picker.Validate(validate)
	}
	if err := f.run(ctx, picker); err != nil {
		return "", err
	}
	_, faint, _ := styles()
	lipgloss.Fprintln(f.Out, faint.Render("Picked "+path))
	return path, nil
}

// Wait shows a spinner with title while work runs and returns work's error.
// When the learner presses ctrl+c, work's context is cancelled.
func (f Forms) Wait(ctx context.Context, title string, work func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// No input: a spinner that quits at once can leave its reader behind,
	// stealing the next form's keystrokes. ctrl+c still arrives as SIGINT.
	err := spinner.New().Title(" " + title).Context(ctx).ActionWithErr(work).
		WithInput(nil).WithOutput(f.Out).WithAccessible(f.Accessible).
		Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return ErrCancelled
	}
	return err
}

func (f Forms) run(ctx context.Context, fields ...huh.Field) error {
	err := huh.NewForm(huh.NewGroup(fields...)).
		WithInput(f.In).WithOutput(f.Out).WithAccessible(f.Accessible).
		RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrCancelled
	}
	if err != nil {
		return fmt.Errorf("running form: %w", err)
	}
	return nil
}
