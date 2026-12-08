package tui

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func testSummary(status string) Summary {
	return Summary{
		Title: "Progress to Next.js", Done: 0.25, Plan: 0.5,
		DoneLabel: "1 h of 4 h", PlanLabel: "2 h by today, 1 h behind",
		Headers: []string{"", "Planned pace", "Your pace"},
		Rows:    [][]string{{"Left", "12 days", "6 days"}},
		Next:    []string{"2. Hooks", "React.js, 1 h 30 min", "Try: write a hook"},
		Notes:   []string{"No longer in the path: Vue basics"},
		Status:  status,
	}
}

func TestSummaryModel(t *testing.T) {
	var acts []Action
	act := func(a Action) Summary {
		acts = append(acts, a)
		return testSummary("acted")
	}
	start := func() tea.Model {
		acts = nil
		m, _ := newSummaryModel(testSummary(""), act).Update(tea.WindowSizeMsg{Width: 70, Height: 30})
		return m
	}

	t.Run("shows bars, table, next and notes", func(t *testing.T) {
		v := ansi.Strip(start().View().Content)
		for _, want := range []string{
			"Progress to Next.js", " 25%  1 h of 4 h", " 50%  2 h by today, 1 h behind",
			"│ Left │ 12 days      │ 6 days    │", "Next: 2. Hooks", "Try: write a hook", "No longer in the path: Vue basics",
			"space next step done • u undo • enter save",
		} {
			if !strings.Contains(v, want) {
				t.Errorf("view lacks %q:\n%s", want, v)
			}
		}
	})
	t.Run("bars shrink to the terminal", func(t *testing.T) {
		m, _ := start().Update(tea.WindowSizeMsg{Width: 45, Height: 30})
		for _, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
			// JoinVertical pads rows with spaces to the widest one; only the drawn part counts.
			if l = strings.TrimRight(l, " "); strings.HasPrefix(l, "You ") && len([]rune(l)) > 45 {
				t.Errorf("bar row too wide for 45 columns: %q", l)
			}
		}
	})
	t.Run("space and u act", func(t *testing.T) {
		m := press(start(), space, tea.KeyPressMsg{Code: 'u', Text: "u"})
		if !slices.Equal(acts, []Action{DoneNext, Undo}) || !strings.Contains(ansi.Strip(m.View().Content), "acted") {
			t.Errorf("acts = %v, want DoneNext then Undo and the new summary shown", acts)
		}
	})
	t.Run("leaving", func(t *testing.T) {
		for _, tt := range []struct {
			key           tea.KeyPressMsg
			saved, cancel bool
		}{{enter, true, false}, {esc, false, false}, {ctrlC, false, true}} {
			m := press(start(), tt.key).(summaryModel)
			if m.saved != tt.saved || m.cancel != tt.cancel || len(acts) != 0 {
				t.Errorf("%s: saved %v, cancel %v, acts %v", tt.key, m.saved, m.cancel, acts)
			}
		}
	})
}

func TestShowSummary(t *testing.T) {
	var acts []Action
	act := func(a Action) Summary { acts = append(acts, a); return testSummary("") }
	f := Forms{In: strings.NewReader(" \r"), Out: &bytes.Buffer{}}
	saved, err := f.ShowSummary(t.Context(), testSummary(""), act)
	if err != nil || !saved || !slices.Equal(acts, []Action{DoneNext}) {
		t.Fatalf("ShowSummary() = %v, %v, acts %v; want saved after one DoneNext", saved, err, acts)
	}
	f.In = strings.NewReader("\x03")
	if _, err := f.ShowSummary(t.Context(), testSummary(""), act); !errors.Is(err, ErrCancelled) {
		t.Errorf("ctrl+c: error = %v, want ErrCancelled", err)
	}
}
