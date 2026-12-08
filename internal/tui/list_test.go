package tui

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func gapItems() []Item {
	return []Item{
		{Key: 113, Title: "Next.js", Note: "weight 5/5", Detail: "Your goal.", Picked: true},
		{Key: 9, Title: "React.js", Note: "weight 4/5", Detail: "Built on React.\nOpen question: Used React?", Picked: true},
		{Key: 7, Title: "JavaScript", Note: "weight 3/5", Detail: "Under it all."},
	}
}

func candidates() []Item {
	return []Item{{Key: 113, Title: "Next.js"}, {Key: 9, Title: "React.js"}, {Key: 7, Title: "JavaScript"}, {Key: 33, Title: "Node.js"}, {Key: 13, Title: "Docker"}}
}

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

// startList opens the list at a terminal size, as Bubble Tea does first;
// resizing once crashed before the add list existed.
func startList(t *testing.T, limit int) tea.Model {
	t.Helper()
	m, _ := newListModel("Gaps", gapItems(), candidates(), limit).Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	return m
}

func keys(items []Item) []int {
	var out []int
	for _, it := range items {
		out = append(out, it.Key)
	}
	return out
}

func view(m tea.Model) string { return ansi.Strip(m.View().Content) }

func TestListModel(t *testing.T) {
	t.Run("shows marks and the selected detail", func(t *testing.T) {
		v := view(startList(t, 15))
		for _, want := range []string{"[x] Next.js", "[ ] JavaScript", "weight 5/5", "Your goal.", "space in/out"} {
			if !strings.Contains(v, want) {
				t.Errorf("view lacks %q:\n%s", want, v)
			}
		}
		if v := view(press(startList(t, 15), down)); !strings.Contains(v, "Open question: Used React?") {
			t.Errorf("detail did not follow the selection:\n%s", v)
		}
	})
	t.Run("space toggles in and out of the path", func(t *testing.T) {
		m := press(startList(t, 15), space).(listModel)
		if got := m.picked(); got[0].Picked || !got[1].Picked {
			t.Errorf("after space: %+v, want Next.js out, the rest unchanged", got)
		}
		if m = press(m, space).(listModel); !m.picked()[0].Picked {
			t.Error("second space did not put Next.js back")
		}
	})
	t.Run("x removes the selected gap", func(t *testing.T) {
		m := press(startList(t, 15), down, letter('x'))
		if got := keys(m.(listModel).picked()); !slices.Equal(got, []int{113, 7}) {
			t.Errorf("after x: %v, want [113 7]", got)
		}
		if !strings.Contains(view(m), "Removed React.js") {
			t.Errorf("no status message:\n%s", view(m))
		}
	})
	t.Run("a lists only skills not already there, enter adds at the end", func(t *testing.T) {
		m := press(startList(t, 15), letter('a')).(listModel)
		if !m.adding || !slices.Equal(keys(toItems(m.add.Items())), []int{33, 13}) {
			t.Fatalf("add list = %v, adding %v; want [33 13]", keys(toItems(m.add.Items())), m.adding)
		}
		resized, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 20}) // must not panic while adding
		m = press(resized, enter).(listModel)
		got := m.picked()
		if m.adding || !slices.Equal(keys(got), []int{113, 9, 7, 33}) || !got[3].Picked || m.items.Index() != 3 {
			t.Errorf("after adding: %v (last picked %v, selected %d), want Node.js at the end, in the path and selected", keys(got), got[3].Picked, m.items.Index())
		}
		if !strings.Contains(view(m), "Added Node.js") {
			t.Errorf("no status message:\n%s", view(m))
		}
	})
	t.Run("esc clears a search before it leaves the add list", func(t *testing.T) {
		m := press(startList(t, 15), letter('a'), letter('/')).(listModel)
		if !m.add.SettingFilter() {
			t.Fatal("/ did not start a search")
		}
		if m = press(m, esc).(listModel); !m.adding || m.add.SettingFilter() {
			t.Fatalf("first esc: adding %v, searching %v; want still adding, search closed", m.adding, m.add.SettingFilter())
		}
		if m = press(m, esc).(listModel); m.adding || len(m.picked()) != 3 {
			t.Errorf("second esc: adding %v, %d items; want back to the list, nothing added", m.adding, len(m.picked()))
		}
	})
	t.Run("the limit blocks adding", func(t *testing.T) {
		m := press(startList(t, 3), letter('a'))
		if m.(listModel).adding || !strings.Contains(view(m), "At most 3; remove one first") {
			t.Errorf("at the limit: adding %v\n%s", m.(listModel).adding, view(m))
		}
	})
	t.Run("leaving", func(t *testing.T) {
		for _, tt := range []struct {
			key              tea.KeyPressMsg
			saved, cancelled bool
		}{{enter, true, false}, {esc, false, false}, {letter('q'), false, false}, {ctrlC, false, true}} {
			m := press(startList(t, 15), tt.key).(listModel)
			if m.saved != tt.saved || m.cancelled != tt.cancelled {
				t.Errorf("%s: saved %v, cancelled %v; want %v, %v", tt.key, m.saved, m.cancelled, tt.saved, tt.cancelled)
			}
		}
	})
}

// toItems unwraps the bubbles list items back into Items.
func toItems(items []list.Item) []Item {
	out := make([]Item, 0, len(items))
	for _, it := range items {
		out = append(out, it.(listItem).Item)
	}
	return out
}

// TestEditList runs the full program on typed input.
func TestEditList(t *testing.T) {
	tests := []struct {
		name      string
		keys      string
		wantSaved bool
		wantFirst bool // Next.js still in the path
		wantErr   error
	}{
		{name: "space then enter saves", keys: " \r", wantSaved: true, wantFirst: false},
		{name: "esc leaves", keys: " \x1b"},
		{name: "ctrl+c cancels", keys: "\x03", wantErr: ErrCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Forms{In: strings.NewReader(tt.keys), Out: &bytes.Buffer{}}
			got, saved, err := f.EditList(t.Context(), "Gaps", gapItems(), candidates(), 15)
			if !errors.Is(err, tt.wantErr) || saved != tt.wantSaved {
				t.Fatalf("EditList() saved %v, error %v; want %v, %v", saved, err, tt.wantSaved, tt.wantErr)
			}
			if saved && (len(got) != 3 || got[0].Picked != tt.wantFirst) {
				t.Errorf("EditList() = %+v, want 3 items with Next.js picked %v", got, tt.wantFirst)
			}
			if !saved && got != nil {
				t.Errorf("EditList() returned items without saving: %+v", got)
			}
		})
	}
}
