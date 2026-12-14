package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Layout: a title line, a progress bar that the small bird walks along (two
// rows) and a blank line, the scrolling body
// (open items, then a Done section), then a line of hints or a message and a
// line of clickable buttons. Text is typed in the list itself: on the add row
// for a new item, in the item's own row for an edit. Everything sits behind a two-column margin.
const (
	headerRows = 4
	footerRows = 2
	addRow     = -2 // body line a new item is typed on, shown while adding
	noRow      = -1
)

type mode int

const (
	browsing mode = iota
	adding
	editing
	confirming
)

type button struct {
	x0, x1 int
	action string
}

type model struct {
	name, dir string
	list      List
	stamp     string
	selID     int
	// Where the selection goes when its item disappears, and the selection
	// the last frame scrolled to.
	selIndexHint, shownSel int
	off                    int
	w, h                   int
	mode                   mode
	input                  textinput.Model
	msg                    string
	rows                   []int // body line -> item index, addRow or noRow
	buttons                []button
}

type tick time.Time

var (
	selBg     = lipgloss.AdaptiveColor{Light: "255", Dark: "235"}
	chipBg    = lipgloss.AdaptiveColor{Light: "254", Dark: "237"}
	titleSt   = lipgloss.NewStyle().Bold(true)
	dimSt     = lipgloss.NewStyle().Faint(true)
	accentSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	activeSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	doneSt    = lipgloss.NewStyle().Foreground(inks['o']) // the bird's cinnamon
	dangerSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	buttonSt  = lipgloss.NewStyle().Background(chipBg)
	plainText = lipgloss.NewStyle()
)

func runView(name, dir string) error {
	in := textinput.New()
	in.CharLimit = 500
	m := &model{name: name, dir: dir, input: in}
	m.reload()
	if len(m.list.Items) > 0 {
		m.selID = m.list.Items[m.order()[0]].ID
	}
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

func fileStamp(name string) string {
	fi, err := os.Stat(listFile(name))
	if err != nil {
		return ""
	}
	return fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
}

func (m *model) reload() {
	m.stamp = fileStamp(m.name)
	l, err := load(m.name)
	if err != nil {
		m.msg = err.Error()
		return
	}
	m.list = l
	if m.list.index(m.selID) < 0 && len(l.Items) > 0 {
		order := m.order()
		m.selID = l.Items[order[min(m.selIndexHint, len(order)-1)]].ID
	}
}

func (m *model) change(fn func(*List) error) {
	m.msg = ""
	if err := update(m.name, m.dir, fn); err != nil {
		m.msg = err.Error()
	}
	m.reload()
}

// order is the order items are shown in: open ones, then the done ones.
func (m *model) order() []int {
	var open, finished []int
	for i, it := range m.list.Items {
		if it.Status == done {
			finished = append(finished, i)
		} else {
			open = append(open, i)
		}
	}
	return append(open, finished...)
}

// place is the selected item's position in order(), or -1.
func (m *model) place() int {
	for p, i := range m.order() {
		if m.list.Items[i].ID == m.selID {
			return p
		}
	}
	return -1
}

func (m *model) selected() *Item {
	if i := m.list.index(m.selID); i >= 0 {
		return &m.list.Items[i]
	}
	return nil
}

func poll() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg { return tick(t) })
}

func (m *model) Init() tea.Cmd { return poll() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.input.Width = max(m.w-12, 5)
	case tick:
		if fileStamp(m.name) != m.stamp {
			m.reload()
		}
		return m, poll()
	case tea.MouseMsg:
		m.mouse(msg)
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case adding, editing:
			switch msg.String() {
			case "enter":
				m.act("save")
			case "esc":
				m.act("cancel")
			default:
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
		case confirming:
			switch msg.String() {
			case "y", "enter":
				m.act("yes")
			default:
				m.act("cancel")
			}
		default:
			if msg.String() == "q" {
				return m, tea.Quit
			}
			if a, ok := keys[msg.String()]; ok {
				m.act(a)
			}
		}
	}
	return m, nil
}

var keys = map[string]string{
	"up": "up", "k": "up", "down": "down", "j": "down",
	"g": "top", "home": "top", "G": "bottom", "end": "bottom",
	" ": "toggle", "x": "toggle", "enter": "toggle",
	"a": "add", "e": "edit", "s": "start", "d": "delete", "backspace": "delete",
	"K": "moveup", "shift+up": "moveup", "J": "movedown", "shift+down": "movedown",
}

func (m *model) mouse(msg tea.MouseMsg) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.off = max(m.off-1, 0)
		return
	case tea.MouseButtonWheelDown:
		m.off++
		return
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return
	}
	if msg.Y == m.h-1 {
		for _, b := range m.buttons {
			if msg.X >= b.x0 && msg.X < b.x1 {
				m.act(b.action)
				return
			}
		}
		return
	}
	line := m.off + msg.Y - headerRows
	if (m.mode == adding || m.mode == editing) && msg.Y >= headerRows && msg.Y < m.h-footerRows {
		m.act("save")
		return
	}
	if m.mode != browsing || msg.Y < headerRows || msg.Y >= m.h-footerRows || line >= len(m.rows) {
		return
	}
	if i := m.rows[line]; i >= 0 {
		m.selID = m.list.Items[i].ID
		if msg.X < 4 { // the checkbox
			m.act("toggle")
		}
	}
}

// act runs one action, from a key or a click, on the selected item.
func (m *model) act(action string) {
	sel := m.selected()
	order := m.order()
	i, n := m.place(), len(order)
	jump := func(j int) {
		if n > 0 {
			m.selID = m.list.Items[order[max(0, min(j, n-1))]].ID
		}
	}
	switch action {
	case "up":
		jump(i - 1)
	case "down":
		jump(i + 1)
	case "top":
		jump(0)
	case "bottom":
		jump(n - 1)
	case "add":
		m.mode = adding
		m.input.Prompt = ""
		m.input.SetValue("")
		m.input.Focus()
	case "cancel":
		m.mode = browsing
		m.input.Blur()
	case "save":
		text := strings.TrimSpace(m.input.Value())
		was := m.mode
		m.act("cancel")
		if text == "" {
			return
		}
		if was == adding {
			var id int
			m.change(func(l *List) error { id = l.add(text, pending); return nil })
			m.selID = id
			return
		}
		id := m.selID
		m.change(func(l *List) error {
			it, err := l.find(id)
			if err == nil {
				it.Text = text
			}
			return err
		})
	}
	if sel == nil {
		return
	}
	id := sel.ID
	switch action {
	case "edit":
		m.mode = editing
		m.input.Prompt = ""
		m.input.SetValue(sel.Text)
		m.input.CursorEnd()
		m.input.Focus()
	case "toggle":
		// The item leaves its section, so the selection stays where it was
		// and lands on the item that moves up into its place.
		wasDone := sel.Status == done
		section := func() []int {
			var ids []int
			for _, j := range m.order() {
				if (m.list.Items[j].Status == done) == wasDone {
					ids = append(ids, m.list.Items[j].ID)
				}
			}
			return ids
		}
		at := 0
		for k, other := range section() {
			if other == id {
				at = k
			}
		}
		m.change(func(l *List) error {
			it, err := l.find(id)
			if err == nil {
				it.Status = map[bool]string{true: pending, false: done}[it.Status == done]
			}
			return err
		})
		if rest := section(); len(rest) > 0 {
			m.selID = rest[min(at, len(rest)-1)]
		}
	case "start":
		m.change(func(l *List) error {
			it, err := l.find(id)
			if err != nil {
				return err
			}
			if it.Status == active {
				it.Status = pending
				return nil
			}
			return l.start(id)
		})
	case "delete":
		m.mode = confirming
	case "yes":
		m.mode = browsing
		m.selIndexHint = i
		m.change(func(l *List) error { return l.remove(id) })
	case "moveup":
		m.change(func(l *List) error { l.move(id, -1); return nil })
	case "movedown":
		m.change(func(l *List) error { l.move(id, 1); return nil })
	}
}

func pad(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func cut(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// body draws the open items, the add row and the Done section, wrapped to the
// width, and records which item each line belongs to so a click can find it.
func (m *model) body() []string {
	// Each item shows its ID as #N, the number the CLI and the agent know it by.
	numW := len(fmt.Sprint(m.list.NextID-1)) + 1
	indent := 4 + numW + 1
	textW := max(m.w-indent-2, 8)
	var lines []string
	m.rows = m.rows[:0]
	plain := func(line string, row int) {
		lines = append(lines, line)
		m.rows = append(m.rows, row)
	}
	item := func(i int) {
		it := m.list.Items[i]
		icon, iconSt, textSt := "○", dimSt, plainText
		switch it.Status {
		case active:
			icon, iconSt, textSt = "◉", activeSt, titleSt
		case done:
			icon, iconSt, textSt = "✓", doneSt, dimSt
		}
		sel := it.ID == m.selID && m.mode != adding
		bg := func(s lipgloss.Style) lipgloss.Style {
			if sel {
				return s.Background(selBg)
			}
			return s
		}
		edge := map[bool]string{true: "▎", false: " "}[sel]
		num := fmt.Sprintf("%-*s ", numW, fmt.Sprint("#", it.ID))
		if sel && m.mode == editing {
			plain(accentSt.Render(edge)+" "+iconSt.Render(icon)+" "+dimSt.Render(num)+m.input.View(), i)
			return
		}
		for n, part := range strings.Split(lipgloss.NewStyle().Width(textW).Render(it.Text), "\n") {
			part = strings.TrimRight(part, " ")
			lead := bg(accentSt).Render(edge) + bg(plainText).Render(strings.Repeat(" ", indent-1))
			if n == 0 {
				lead = bg(accentSt).Render(edge) + bg(plainText).Render(" ") + bg(iconSt).Render(icon) + bg(plainText).Render(" ") + bg(dimSt).Render(num)
			}
			fill := bg(plainText).Render(strings.Repeat(" ", max(m.w-indent-lipgloss.Width(part), 0)))
			plain(lead+bg(textSt).Render(part)+fill, i)
		}
	}

	d, total := m.list.counts()
	order := m.order()
	if total > 0 {
		plain(dimSt.Render(fmt.Sprintf("  Todo · %d", total-d)), noRow)
	}
	for _, i := range order[:total-d] {
		item(i)
	}
	switch {
	case total == 0:
		plain(dimSt.Render("  Nothing here yet. Press a to add an item."), noRow)
	case total == d:
		plain(doneSt.Render("  All done."), noRow)
	}
	if m.mode == adding {
		plain(accentSt.Render("▎ + ")+strings.Repeat(" ", numW+1)+m.input.View(), addRow)
	}
	if d > 0 {
		plain("", noRow)
		plain(dimSt.Render(fmt.Sprintf("  Done · %d", d)), noRow)
		for _, i := range order[total-d:] {
			item(i)
		}
	}
	return lines
}

func (m *model) footer() (string, string) {
	m.buttons = m.buttons[:0]
	var bar strings.Builder
	x := 2
	bar.WriteString("  ")
	add := func(label, action string, st lipgloss.Style) {
		text := " " + label + " "
		m.buttons = append(m.buttons, button{x, x + lipgloss.Width(text), action})
		bar.WriteString(st.Render(text) + " ")
		x += lipgloss.Width(text) + 1
	}
	sel := m.selected()
	switch m.mode {
	case adding, editing:
		add("Save", "save", buttonSt)
		add("Cancel", "cancel", buttonSt)
		return dimSt.Render("  enter save · esc cancel"), bar.String()
	case confirming:
		add("Delete", "yes", dangerSt.Background(chipBg))
		add("Keep", "cancel", buttonSt)
		return dangerSt.Render(cut("  Delete \""+sel.Text+"\"?", m.w)), bar.String()
	}
	add("+ Add", "add", buttonSt)
	if sel != nil {
		add("Edit", "edit", buttonSt)
		add(map[bool]string{true: "Pause", false: "Start"}[sel.Status == active], "start", buttonSt)
		add(map[bool]string{true: "Undo", false: "Done"}[sel.Status == done], "toggle", buttonSt)
		add("Delete", "delete", buttonSt)
	}
	hint := "  a add · e edit · s start · space done · d delete"
	if m.msg != "" {
		return dangerSt.Render(cut("  "+m.msg, m.w)), bar.String()
	}
	return dimSt.Render(cut(hint, m.w)), bar.String()
}

func (m *model) View() string {
	if m.w == 0 || m.h < headerRows+footerRows+1 {
		return ""
	}
	d, total := m.list.counts()
	count := fmt.Sprintf("%d/%d  ", d, total)
	title := cut("  "+m.list.Title, m.w-len(count)-1)
	head := titleSt.Render(pad(title, m.w-len(count))) + dimSt.Render(count)
	// The small bird stands on the progress bar where the done part ends.
	art := miniCalm
	if m.list.activeItem() != nil {
		art = miniAlert
	}
	mini := pixels(art)
	barW := max(m.w-4, 0)
	track := barW - len(art[0])
	if track < 2 {
		mini, track = []string{"", ""}, barW
	}
	filled := 0
	if total > 0 {
		filled = track * d / total
	}
	crest := "  " + strings.Repeat(" ", filled) + mini[0]
	rule := "  " + doneSt.Render(strings.Repeat("━", filled)) + mini[1] + dimSt.Render(strings.Repeat("─", track-filled))

	body := m.body()
	bodyH := m.h - headerRows - footerRows
	// Keep the selected item in view, unless the wheel moved away from it.
	first, last := -1, -1
	for line, i := range m.rows {
		if (m.mode == adding && i == addRow) || (m.mode != adding && i >= 0 && m.list.Items[i].ID == m.selID) {
			if first < 0 {
				first = line
			}
			last = line
		}
	}
	if first >= 0 && (m.selID != m.shownSel || m.mode == adding) {
		if first < m.off {
			m.off = first
		} else if last >= m.off+bodyH {
			m.off = last - bodyH + 1
		}
	}
	m.shownSel = m.selID
	m.off = max(0, min(m.off, len(body)-bodyH))
	out := []string{head, crest, rule, ""}
	// The whole bird perches in the bottom corner while the list leaves room.
	bird := pixels(birdArt)
	perch := bodyH - len(bird)
	if len(body) >= perch || m.w < len(birdArt[0])+4 {
		perch = bodyH
	}
	for i := 0; i < bodyH; i++ {
		switch {
		case m.off+i < len(body):
			out = append(out, body[m.off+i])
		case i >= perch:
			out = append(out, strings.Repeat(" ", m.w-2-len(birdArt[0]))+bird[i-perch])
		default:
			out = append(out, "")
		}
	}
	status, bar := m.footer()
	return strings.Join(append(out, status, bar), "\n")
}
