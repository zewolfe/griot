package tui

import (
	"context"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Item is one entry of an editable list. The list never interprets Key;
// it only hands it back.
type Item struct {
	Key    int
	Title  string
	Note   string // one line under the title
	Detail string // full text, shown below the list for the selected item
	Picked bool   // shown as [x]; space toggles it
}

// listItem adapts Item to the bubbles list.
type listItem struct{ Item }

func (i listItem) FilterValue() string { return i.Item.Title }
func (i listItem) Description() string { return i.Note }
func (i listItem) Title() string {
	if i.Picked {
		return "[x] " + i.Item.Title
	}
	return "[ ] " + i.Item.Title
}

// detailLines is the room kept under the list for the selected item.
const detailLines = 6

type listModel struct {
	items      list.Model
	adding     bool
	add        list.Model
	candidates []Item
	limit      int
	saved      bool
	cancelled  bool
	width      int
}

var (
	keyToggle = key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "in/out"))
	keyRemove = key.NewBinding(key.WithKeys("x", "delete"), key.WithHelp("x", "remove"))
	keyAdd    = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add"))
	keySave   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "save"))
	keyLeave  = key.NewBinding(key.WithKeys("esc", "q"), key.WithHelp("esc", "leave without saving"))
	keyPick   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "add"))
	keyBack   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back"))
)

func newListModel(title string, items, candidates []Item, limit int) listModel {
	main := list.New(toListItems(items), list.NewDefaultDelegate(), 0, 0)
	main.Title = title
	main.SetFilteringEnabled(false) // a short list; "/" would only surprise
	main.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{keyToggle, keyRemove, keyAdd, keySave, keyLeave} }
	main.DisableQuitKeybindings() // esc, q and ctrl+c are handled here, so leaving never saves by accident
	return listModel{items: main, candidates: candidates, limit: limit}
}

func toListItems(items []Item) []list.Item {
	out := make([]list.Item, len(items))
	for i, it := range items {
		out[i] = listItem{it}
	}
	return out
}

func (m listModel) Init() tea.Cmd { return nil }

func (m listModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.items.SetSize(msg.Width, max(msg.Height-detailLines, 3))
		if m.adding { // the add list exists only while adding; a zero list panics on resize
			m.add.SetSize(msg.Width, msg.Height)
		}
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.cancelled = true
			return m, tea.Quit
		}
		if m.adding {
			return m.updateAdding(msg)
		}
		return m.updateItems(msg)
	}
	return m.forward(msg)
}

func (m listModel) updateItems(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	selected, ok := m.items.SelectedItem().(listItem)
	switch {
	case key.Matches(msg, keySave):
		m.saved = true
		return m, tea.Quit
	case key.Matches(msg, keyLeave):
		return m, tea.Quit
	case key.Matches(msg, keyToggle) && ok:
		selected.Picked = !selected.Picked
		return m, m.items.SetItem(m.items.Index(), selected)
	case key.Matches(msg, keyRemove) && ok:
		m.items.RemoveItem(m.items.Index())
		return m, m.items.NewStatusMessage("Removed " + selected.Item.Title)
	case key.Matches(msg, keyAdd):
		if len(m.items.Items()) >= m.limit {
			return m, m.items.NewStatusMessage(fmt.Sprintf("At most %d; remove one first", m.limit))
		}
		m.adding = true
		m.add = m.newAddList()
		return m, nil
	}
	return m.forward(msg)
}

// newAddList lists the candidates not already in the list, filterable by "/".
func (m listModel) newAddList() list.Model {
	in := make(map[int]bool)
	for _, it := range m.items.Items() {
		in[it.(listItem).Key] = true
	}
	var open []Item
	for _, c := range m.candidates {
		if !in[c.Key] {
			open = append(open, c)
		}
	}
	add := list.New(toListItems(open), list.NewDefaultDelegate(), m.items.Width(), m.items.Height()+detailLines)
	add.Title = "Add (type / to search)"
	add.DisableQuitKeybindings()
	add.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{keyPick, keyBack} }
	return add
}

func (m listModel) updateAdding(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// While typing a filter, enter and esc belong to the filter.
	if m.add.SettingFilter() {
		var cmd tea.Cmd
		m.add, cmd = m.add.Update(msg)
		return m, cmd
	}
	switch {
	case key.Matches(msg, keyPick):
		picked, ok := m.add.SelectedItem().(listItem)
		m.adding = false
		if !ok {
			return m, nil
		}
		picked.Picked = true
		n := len(m.items.Items())
		cmd := m.items.InsertItem(n, picked)
		m.items.Select(n)
		return m, tea.Batch(cmd, m.items.NewStatusMessage("Added "+picked.Item.Title))
	case key.Matches(msg, keyBack) && m.add.FilterState() == list.Unfiltered:
		m.adding = false
		return m, nil
	}
	var cmd tea.Cmd
	m.add, cmd = m.add.Update(msg)
	return m, cmd
}

func (m listModel) forward(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.adding {
		m.add, cmd = m.add.Update(msg)
	} else {
		m.items, cmd = m.items.Update(msg)
	}
	return m, cmd
}

func (m listModel) View() tea.View {
	if m.adding {
		v := tea.NewView(m.add.View())
		v.AltScreen = true
		return v
	}
	detail := ""
	if selected, ok := m.items.SelectedItem().(listItem); ok {
		detail = selected.Detail
	}
	_, faint, _ := styles()
	box := faint.Width(max(m.width-2, 20)).MaxHeight(detailLines).Padding(0, 1)
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, m.items.View(), box.Render(detail)))
	v.AltScreen = true
	return v
}

// picked returns the final items in list order.
func (m listModel) picked() []Item {
	out := make([]Item, 0, len(m.items.Items()))
	for _, it := range m.items.Items() {
		out = append(out, it.(listItem).Item)
	}
	return out
}

// EditList shows items for the learner to toggle, remove, and add to from
// candidates, up to limit items. It returns the final items in order and
// whether the learner saved; leaving with esc or q returns false.
func (f Forms) EditList(ctx context.Context, title string, items, candidates []Item, limit int) ([]Item, bool, error) {
	final, err := tea.NewProgram(newListModel(title, slices.Clone(items), candidates, limit),
		tea.WithContext(ctx), tea.WithInput(f.In), tea.WithOutput(f.Out)).Run()
	if err != nil {
		return nil, false, fmt.Errorf("running list: %w", err)
	}
	m := final.(listModel)
	if m.cancelled {
		return nil, false, ErrCancelled
	}
	if !m.saved {
		return nil, false, nil
	}
	return m.picked(), true, nil
}
