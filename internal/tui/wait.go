package tui

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// waitModel spins while work runs. It reads no input and sends the terminal
// no queries: with no input reader, a terminal's reply to a query (such as
// huh's background-colour request) would be printed on screen as garbage.
type waitModel struct {
	ctx   context.Context
	spin  spinner.Model
	title string
	work  func(context.Context) error
	err   error
	done  bool
}

type workDone struct{ err error }

func (m waitModel) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, func() tea.Msg { return workDone{m.work(m.ctx)} })
}

func (m waitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case workDone:
		m.err, m.done = msg.err, true
		return m, tea.Quit
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m waitModel) View() tea.View {
	if m.done { // clear the line, so the next output starts clean
		return tea.NewView("")
	}
	return tea.NewView(m.spin.View() + " " + m.title)
}

// Wait shows a spinner with title while work runs and returns work's error.
// When the learner presses ctrl+c, work's context is cancelled.
func (f Forms) Wait(ctx context.Context, title string, work func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err // already cancelled: do not start the work
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if f.Accessible { // a static line, which screen readers announce once
		fmt.Fprintln(f.Out, title)
		return work(ctx)
	}
	t, _, _ := styles()
	m := waitModel{ctx: ctx, title: title, work: work, spin: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(t))}
	// No input: a spinner that quits at once can leave its reader behind,
	// stealing the next form's keystrokes. ctrl+c still arrives as SIGINT.
	final, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(f.Out)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return ErrCancelled
	}
	if err != nil {
		return fmt.Errorf("running spinner: %w", err)
	}
	return final.(waitModel).err
}
