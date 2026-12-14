package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func seed(t *testing.T, md string) string {
	t.Helper()
	t.Setenv("HOOPOE_HOME", t.TempDir())
	if err := update("t", "", func(l *List) error { return l.setMarkdown(md) }); err != nil {
		t.Fatal(err)
	}
	return "t"
}

func mustLoad(t *testing.T, name string) List {
	t.Helper()
	l, err := load(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMarkdownRoundTripKeepsIDs(t *testing.T) {
	name := seed(t, "# Plan\n- [x] one\n- [~] two\n- [ ] three\n")
	l := mustLoad(t, name)
	if l.Title != "Plan" || len(l.Items) != 3 || l.Items[1].Status != active {
		t.Fatalf("unexpected list: %+v", l)
	}
	// Reordered and with a new item: old IDs stay, the new one gets the next.
	edited := "- [ ] three {#3}\n- [ ] new\n- [x] one {#1}\n"
	if err := update(name, "", func(l *List) error { return l.setMarkdown(edited) }); err != nil {
		t.Fatal(err)
	}
	l = mustLoad(t, name)
	got := []int{l.Items[0].ID, l.Items[1].ID, l.Items[2].ID}
	if got[0] != 3 || got[1] != 4 || got[2] != 1 {
		t.Fatalf("IDs = %v, want [3 4 1]", got)
	}
}

func TestNextAndStartKeepOneActive(t *testing.T) {
	name := seed(t, "- [~] a\n- [ ] b\n- [ ] c\n")
	update(name, "", func(l *List) error { l.next(); return nil })
	update(name, "", func(l *List) error { return l.start(3) })
	l := mustLoad(t, name)
	if l.Items[0].Status != done || l.Items[1].Status != pending || l.Items[2].Status != active {
		t.Fatalf("statuses: %+v", l.Items)
	}
}

func TestConcurrentAddsAllLand(t *testing.T) {
	name := seed(t, "")
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			update(name, "", func(l *List) error { l.add("x", pending); return nil })
		}()
	}
	wg.Wait()
	l := mustLoad(t, name)
	seen := map[int]bool{}
	for _, it := range l.Items {
		seen[it.ID] = true
	}
	if len(l.Items) != 40 || len(seen) != 40 {
		t.Fatalf("%d items, %d distinct IDs, want 40", len(l.Items), len(seen))
	}
}

func newModel(t *testing.T, name string) *model {
	t.Helper()
	m := &model{name: name, input: textinput.New()}
	m.reload()
	m.selID = m.list.Items[0].ID
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	m.View()
	return m
}

func click(m *model, x, y int) {
	m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m.View()
}

func clickButton(t *testing.T, m *model, action string) {
	t.Helper()
	for _, b := range m.buttons {
		if b.action == action {
			click(m, b.x0+1, m.h-1)
			return
		}
	}
	t.Fatalf("no %q button in %+v", action, m.buttons)
}

func typeText(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestClicksSelectToggleAndDelete(t *testing.T) {
	name := seed(t, "- [ ] a\n- [ ] b\n- [ ] c\n")
	m := newModel(t, name)

	click(m, 10, headerRows+2) // the text of item b
	if m.selID != 2 || mustLoad(t, name).Items[1].Status != pending {
		t.Fatalf("a click on the text should only select; sel=%d", m.selID)
	}
	click(m, 1, headerRows+3) // the checkbox of item c
	if mustLoad(t, name).Items[2].Status != done {
		t.Fatal("a click on the checkbox should check the item off")
	}

	click(m, 10, headerRows+2)
	clickButton(t, m, "delete")
	if len(mustLoad(t, name).Items) != 3 {
		t.Fatal("delete should ask first")
	}
	clickButton(t, m, "yes")
	l := mustLoad(t, name)
	if len(l.Items) != 2 || l.index(2) >= 0 {
		t.Fatalf("item b should be gone: %+v", l.Items)
	}
	if m.selID != 3 {
		t.Fatalf("selection should move to the next item, got %d", m.selID)
	}
}

func TestAddAndEditFromThePanel(t *testing.T) {
	name := seed(t, "- [ ] a\n")
	m := newModel(t, name)

	clickButton(t, m, "add")
	typeText(m, "write tests")
	if out := m.View(); !strings.Contains(out, "write tests") {
		t.Fatalf("the text should be typed on the add row:\n%s", out)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != browsing || m.selID != 2 {
		t.Fatalf("Enter should save, close the input and select the new item; mode=%d sel=%d", m.mode, m.selID)
	}
	l := mustLoad(t, name)
	if len(l.Items) != 2 || l.Items[1].Text != "write tests" {
		t.Fatalf("items: %+v", l.Items)
	}

	m.View()
	clickButton(t, m, "edit")
	typeText(m, " now")
	clickButton(t, m, "save")
	if got := mustLoad(t, name).Items[1].Text; got != "write tests now" {
		t.Fatalf("edited text = %q", got)
	}
}

func TestPanelPicksUpOutsideChanges(t *testing.T) {
	name := seed(t, "- [ ] a\n")
	m := newModel(t, name)
	update(name, "", func(l *List) error { l.add("from the agent", active); return nil })
	m.Update(tick{})
	if out := m.View(); !strings.Contains(out, "from the agent") {
		t.Fatalf("panel did not reload:\n%s", out)
	}
}

func TestDoneItemsSinkToTheirOwnSection(t *testing.T) {
	name := seed(t, "- [x] a\n- [ ] b\n- [x] c\n- [ ] d\n")
	m := newModel(t, name)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	out := m.View()
	pos := func(sub string) int { return strings.Index(out, sub) }
	if !(pos("Todo · 2") < pos("#2 b") && pos("#2 b") < pos("#4 d") && pos("#4 d") < pos("Done · 2") &&
		pos("Done · 2") < pos("#1 a") && pos("#1 a") < pos("#3 c")) {
		t.Fatalf("unexpected order:\n%s", out)
	}

	// Down from the last open item lands on the first done one.
	m.selID = 4
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.selID != 1 {
		t.Fatalf("down from d selected %d, want 1", m.selID)
	}

	// Moving d up swaps it with b, the open item above it on screen, not c.
	m.selID = 4
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'K'}})
	l := mustLoad(t, name)
	if got := []int{l.Items[0].ID, l.Items[1].ID, l.Items[2].ID, l.Items[3].ID}; got[1] != 4 || got[3] != 2 {
		t.Fatalf("stored order = %v, want [1 4 3 2]", got)
	}
}

func TestClickingAwayWhileTypingSaves(t *testing.T) {
	name := seed(t, "- [ ] a\n")
	m := newModel(t, name)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	typeText(m, "second")
	click(m, 10, headerRows+1) // item a
	l := mustLoad(t, name)
	if m.mode != browsing || len(l.Items) != 2 || l.Items[1].Text != "second" {
		t.Fatalf("mode=%d items=%+v", m.mode, l.Items)
	}
}

func TestTickingOffKeepsTheSelectionInPlace(t *testing.T) {
	name := seed(t, "- [ ] a\n- [ ] b\n- [ ] c\n")
	m := newModel(t, name)
	space := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}
	m.Update(space) // a done, b takes its place
	if m.selID != 2 {
		t.Fatalf("after ticking a, selected %d, want 2", m.selID)
	}
	m.Update(space)
	m.Update(space) // the last open item: the selection follows it
	l := mustLoad(t, name)
	if d, _ := l.counts(); d != 3 || m.selID != 3 {
		t.Fatalf("done=%d sel=%d, want 3 and 3", d, m.selID)
	}
}
