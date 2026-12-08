package tui

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// threeSteps: 1, then 2 needs 1, then 3 needs 1 and 2.
func threeSteps() []Step {
	return []Step{
		{Key: 1, Title: "Components", Label: "React.js", Minutes: 60, Detail: "Why one"},
		{Key: 2, Title: "Hooks", Label: "React.js", Minutes: 90, Requires: []int{1}, Detail: "Why two"},
		{Key: 3, Title: "App Router", Label: "Next.js", Minutes: 120, Requires: []int{1, 2}, Detail: "Why three"},
	}
}

// fakeRefresh makes the first open step next and records each call.
func fakeRefresh(calls *[][]int) Refresh {
	return func(done []int) (int, string) {
		*calls = append(*calls, done)
		for k := 1; k <= 3; k++ {
			if !slices.Contains(done, k) {
				return k, fmt.Sprintf("%d done", len(done))
			}
		}
		return 0, "Path complete."
	}
}

func press(m tea.Model, keys ...tea.KeyPressMsg) tea.Model {
	for _, k := range keys {
		m, _ = m.Update(k)
	}
	return m
}

var (
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

// row returns the plain view line for step n.
func row(t *testing.T, m tea.Model, n int) string {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if strings.Contains(l, fmt.Sprintf("] %d. ", n)) {
			return l
		}
	}
	t.Fatalf("no row for step %d", n)
	return ""
}

func TestPathModel(t *testing.T) {
	var calls [][]int
	start := func(width int) tea.Model {
		calls = nil
		m, _ := newPathModel("Path", threeSteps(), fakeRefresh(&calls)).Update(tea.WindowSizeMsg{Width: width, Height: 24})
		return m
	}

	t.Run("rows, bars and next", func(t *testing.T) {
		m := start(100)
		if r := row(t, m, 1); !strings.HasPrefix(r, "> [ ] 1. Components") || !strings.Contains(r, "1 h 00 █████░░░░░") || !strings.HasSuffix(strings.TrimSpace(r), "next") {
			t.Errorf("row 1 = %q", r)
		}
		if r := row(t, m, 3); !strings.Contains(r, "2 h 00 ██████████ v") {
			t.Errorf("row 3 = %q, want a full bar and v (builds on the selected step)", r)
		}
		if v := ansi.Strip(m.View().Content); !strings.Contains(v, "Why one") || !strings.Contains(v, "0 done") {
			t.Errorf("view lacks detail or footer:\n%s", v)
		}
	})
	t.Run("selecting step 3 marks what it builds on", func(t *testing.T) {
		m := press(start(100), down, down)
		for _, n := range []int{1, 2} {
			if r := row(t, m, n); !strings.Contains(r, " ^") {
				t.Errorf("row %d = %q, want ^", n, r)
			}
		}
	})
	t.Run("narrow terminal truncates the title, not the numbers", func(t *testing.T) {
		r := row(t, press(start(48), down, down), 3)
		if !strings.Contains(r, "…") || !strings.Contains(r, "2 h 00 ██████████") {
			t.Errorf("row 3 = %q", r)
		}
	})
	t.Run("space toggles and refreshes", func(t *testing.T) {
		m := press(start(100), space)
		if r := row(t, m, 1); !strings.Contains(r, "[x] 1.") {
			t.Errorf("row 1 = %q, want done", r)
		}
		if r := row(t, m, 2); !strings.HasSuffix(strings.TrimSpace(r), "next") {
			t.Errorf("row 2 = %q, want next", r)
		}
		if !slices.Equal(calls[len(calls)-1], []int{1}) || !strings.Contains(ansi.Strip(m.View().Content), "1 done") {
			t.Errorf("refresh calls %v, want last [1] and a new footer", calls)
		}
		if m = press(m, space); row(t, m, 1)[2:5] != "[ ]" {
			t.Errorf("second space did not reopen step 1")
		}
	})
	t.Run("leaving", func(t *testing.T) {
		for _, tt := range []struct {
			key           tea.KeyPressMsg
			saved, cancel bool
		}{{enter, true, false}, {esc, false, false}, {ctrlC, false, true}} {
			m := press(start(100), space, tt.key).(pathModel)
			if m.saved != tt.saved || m.cancel != tt.cancel || !slices.Equal(m.done(), []int{1}) {
				t.Errorf("%s: saved %v, cancel %v, done %v", tt.key, m.saved, m.cancel, m.done())
			}
		}
	})
}

// TestShowPath runs the full program on typed input: space, then enter.
func TestShowPath(t *testing.T) {
	var calls [][]int
	f := Forms{In: strings.NewReader(" \r"), Out: &bytes.Buffer{}}
	done, saved, err := f.ShowPath(t.Context(), "Path", threeSteps(), fakeRefresh(&calls))
	if err != nil || !saved || !slices.Equal(done, []int{1}) {
		t.Fatalf("ShowPath() = %v, %v, %v; want [1], saved", done, saved, err)
	}
	f.In = strings.NewReader("\x03")
	if _, _, err := f.ShowPath(t.Context(), "Path", threeSteps(), fakeRefresh(&calls)); !errors.Is(err, ErrCancelled) {
		t.Errorf("ctrl+c: error = %v, want ErrCancelled", err)
	}
}
