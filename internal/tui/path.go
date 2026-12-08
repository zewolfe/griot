package tui

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Step is one row of a path view. The view only compares keys.
type Step struct {
	Key      int
	Title    string
	Label    string // short tag after the title, such as the skill
	Minutes  int
	Detail   string // full text for the selected step
	Requires []int  // keys of the steps this one builds on
	Done     bool
}

// Refresh tells the view which step is next and what the footer says for a
// set of done keys, so the view needs no knowledge of planning.
type Refresh func(done []int) (next int, footer string)

type stepItem struct{ Step }

func (s stepItem) FilterValue() string { return s.Title }

const barWidth = 10

// stepDelegate draws one line per step: done mark, title, label, minutes, a
// bar for the step's size against the largest step, and how the step
// relates to the selected one.
type stepDelegate struct {
	next       int
	maxMinutes int
}

func (d stepDelegate) Height() int                         { return 1 }
func (d stepDelegate) Spacing() int                        { return 0 }
func (d stepDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d stepDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	s := item.(stepItem)
	selected, _ := m.SelectedItem().(stepItem)
	title, faint, _ := styles()

	mark := "[ ]"
	if s.Done {
		mark = "[x]"
	}
	cursor := "  "
	if index == m.Index() {
		cursor = "> "
	}
	// Text markers, not colour alone: ^ = the selected step builds on this
	// one, v = this one builds on the selected step.
	relation := " "
	switch {
	case slices.Contains(selected.Requires, s.Key):
		relation = "^"
	case slices.Contains(s.Requires, selected.Key):
		relation = "v"
	}
	next := ""
	if s.Key == d.next {
		next = "  next"
	}
	filled := max(1, (s.Minutes*barWidth+d.maxMinutes-1)/d.maxMinutes)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	tail := fmt.Sprintf("  %s  %s %s %s%s", s.Label, minutes(s.Minutes), bar, relation, next)
	head := fmt.Sprintf("%s%s %d. ", cursor, mark, s.Key)
	// Truncate the title, never the tail, so the numbers stay visible.
	room := max(m.Width()-lipgloss.Width(head)-lipgloss.Width(tail), 8)
	line := head + ansi.Truncate(s.Title, room, "…") + tail
	switch {
	case index == m.Index():
		line = title.Render(line)
	case s.Done:
		line = faint.Render(line)
	}
	fmt.Fprint(w, line)
}

func minutes(n int) string {
	if n < 60 {
		return fmt.Sprintf("%d min", n)
	}
	return fmt.Sprintf("%d h %02d", n/60, n%60)
}

var keyDone = key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "done/open"))

type pathModel struct {
	steps    list.Model
	delegate stepDelegate
	refresh  Refresh
	footer   string
	width    int
	saved    bool
	cancel   bool
}

func newPathModel(title string, steps []Step, refresh Refresh) pathModel {
	items := make([]list.Item, len(steps))
	d := stepDelegate{maxMinutes: 1}
	for i, s := range steps {
		items[i] = stepItem{s}
		d.maxMinutes = max(d.maxMinutes, s.Minutes)
	}
	l := list.New(items, d, 0, 0)
	l.Title = title
	l.SetFilteringEnabled(false)
	l.SetShowStatusBar(false)
	l.DisableQuitKeybindings()
	l.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{keyDone, keySave, keyLeave} }
	m := pathModel{steps: l, delegate: d, refresh: refresh}
	m.update()
	return m
}

// update asks the caller for the next step and footer after a change.
func (m *pathModel) update() {
	m.delegate.next, m.footer = m.refresh(m.done())
	m.steps.SetDelegate(m.delegate)
}

func (m pathModel) done() []int {
	var keys []int
	for _, it := range m.steps.Items() {
		if s := it.(stepItem); s.Done {
			keys = append(keys, s.Key)
		}
	}
	return keys
}

func (m pathModel) Init() tea.Cmd { return nil }

func (m pathModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.steps.SetSize(msg.Width, max(msg.Height-detailLines-1, 3))
		return m, nil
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
		case key.Matches(msg, keyDone):
			s, ok := m.steps.SelectedItem().(stepItem)
			if !ok {
				return m, nil
			}
			s.Done = !s.Done
			cmd := m.steps.SetItem(m.steps.Index(), s)
			m.update()
			return m, cmd
		}
	}
	var cmd tea.Cmd
	m.steps, cmd = m.steps.Update(msg)
	return m, cmd
}

func (m pathModel) View() tea.View {
	detail := ""
	if s, ok := m.steps.SelectedItem().(stepItem); ok {
		detail = s.Detail
	}
	t, faint, _ := styles()
	box := faint.Width(max(m.width-2, 20)).MaxHeight(detailLines).Padding(0, 1)
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, m.steps.View(), box.Render(detail), t.Render(" "+m.footer)))
	v.AltScreen = true
	return v
}

// ShowPath shows the steps with time bars and how they depend on each
// other, and lets the learner mark steps done or open. refresh keeps the
// next step and the footer current. It returns the done keys and whether
// the learner saved; esc or q returns false.
func (f Forms) ShowPath(ctx context.Context, title string, steps []Step, refresh Refresh) ([]int, bool, error) {
	final, err := tea.NewProgram(newPathModel(title, steps, refresh),
		tea.WithContext(ctx), tea.WithInput(f.In), tea.WithOutput(f.Out)).Run()
	if err != nil {
		return nil, false, fmt.Errorf("running path view: %w", err)
	}
	m := final.(pathModel)
	if m.cancel {
		return nil, false, ErrCancelled
	}
	return m.done(), m.saved, nil
}
