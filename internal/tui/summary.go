package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// Summary is what the progress screen shows. All text is the caller's.
type Summary struct {
	Title string
	// Done and Plan are fractions from 0 to 1 for the You and Plan bars.
	Done, Plan           float64
	DoneLabel, PlanLabel string
	Headers              []string
	Rows                 [][]string
	Next                 []string // the next step, title first; empty when none
	Notes                []string // shown faint, such as lost steps
	Status               string   // the result of the last action
}

// Action is what the learner asked for on the progress screen.
type Action int

const (
	// DoneNext marks the next step done.
	DoneNext Action = iota
	// Undo reverts the last action of this session.
	Undo
)

// Act applies an action and returns the summary to show next.
type Act func(Action) Summary

var (
	keyDoneNext = key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "next step done"))
	keyUndo     = key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo"))
)

const barMaxWidth = 40

type summaryModel struct {
	s         Summary
	act       Act
	you, plan progress.Model
	saved     bool
	cancel    bool
}

func newSummaryModel(s Summary, act Act) summaryModel {
	accent, grey := lipgloss.Color("212"), lipgloss.Color("244")
	return summaryModel{
		s: s, act: act,
		you:  progress.New(progress.WithColors(accent), progress.WithWidth(barMaxWidth)),
		plan: progress.New(progress.WithColors(grey), progress.WithWidth(barMaxWidth)),
	}
}

func (m summaryModel) Init() tea.Cmd { return nil }

func (m summaryModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// Leave room for the "You  " label and the text after the bar.
		w := min(max(msg.Width-40, 10), barMaxWidth)
		m.you.SetWidth(w)
		m.plan.SetWidth(w)
	case tea.KeyPressMsg:
		switch {
		case msg.String() == "ctrl+c":
			m.cancel = true
			return m, tea.Quit
		case key.Matches(msg, keySave):
			m.saved = true
			return m, tea.Quit
		case key.Matches(msg, keyLeave):
			return m, tea.Quit
		case key.Matches(msg, keyDoneNext):
			m.s = m.act(DoneNext)
		case key.Matches(msg, keyUndo):
			m.s = m.act(Undo)
		}
	}
	return m, nil
}

func (m summaryModel) View() tea.View {
	title, faint, box := styles()
	parts := []string{
		title.Render(m.s.Title), "",
		"You   " + m.you.ViewAs(m.s.Done) + "  " + m.s.DoneLabel,
		"Plan  " + m.plan.ViewAs(m.s.Plan) + "  " + faint.Render(m.s.PlanLabel),
	}
	if len(m.s.Rows) > 0 {
		cell := lipgloss.NewStyle().Padding(0, 1)
		t := table.New().Border(lipgloss.RoundedBorder()).Headers(m.s.Headers...).
			StyleFunc(func(int, int) lipgloss.Style { return cell })
		for _, r := range m.s.Rows {
			t.Row(r...)
		}
		parts = append(parts, "", t.String())
	}
	if len(m.s.Next) > 0 {
		next := title.Render("Next: "+m.s.Next[0]) + "\n" + strings.Join(m.s.Next[1:], "\n")
		parts = append(parts, "", box.Render(strings.TrimRight(next, "\n")))
	}
	for _, n := range m.s.Notes {
		parts = append(parts, faint.Render(n))
	}
	if m.s.Status != "" {
		parts = append(parts, "", m.s.Status)
	}
	help := []string{}
	for _, b := range []key.Binding{keyDoneNext, keyUndo, keySave, keyLeave} {
		help = append(help, b.Help().Key+" "+b.Help().Desc)
	}
	parts = append(parts, "", faint.Render(strings.Join(help, " • ")))
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, parts...))
	v.AltScreen = true
	return v
}

// ShowSummary shows s on the progress screen. Space and u call act for the
// next summary. It returns whether the learner saved; esc or q returns false.
func (f Forms) ShowSummary(ctx context.Context, s Summary, act Act) (bool, error) {
	final, err := tea.NewProgram(newSummaryModel(s, act),
		tea.WithContext(ctx), tea.WithInput(f.In), tea.WithOutput(f.Out)).Run()
	if err != nil {
		return false, fmt.Errorf("running progress screen: %w", err)
	}
	m := final.(summaryModel)
	if m.cancel {
		return false, ErrCancelled
	}
	return m.saved, nil
}
