package main

import (
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

const (
	pending = "pending"
	active  = "active"
	done    = "done"
)

type Item struct {
	ID     int    `json:"id"`
	Text   string `json:"text"`
	Status string `json:"status"`
}

type List struct {
	Title  string `json:"title"`
	Dir    string `json:"dir,omitempty"`
	NextID int    `json:"next_id"`
	Items  []Item `json:"items"`
}

// Each list is a folder under home() holding todo.json.
func home() string {
	if h := os.Getenv("HOOPOE_HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".hoopoe")
}

func listDir(name string) string  { return filepath.Join(home(), name) }
func listFile(name string) string { return filepath.Join(listDir(name), "todo.json") }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func slug(s string) string {
	s = strings.Trim(unsafeName.ReplaceAllString(s, "-"), "-.")
	if s == "" {
		return "list"
	}
	return s
}

// projectDir is the git root of the working directory, or the directory itself.
func projectDir() string {
	if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" {
			return d
		}
	}
	d, _ := os.Getwd()
	return d
}

// resolveList picks the list: the name given, $HOOPOE_LIST, or one named
// after the project directory, with a hash of its path so two projects with
// the same folder name stay apart.
func resolveList(name string) (string, string) {
	if name == "" {
		name = os.Getenv("HOOPOE_LIST")
	}
	if name != "" {
		return slug(name), ""
	}
	dir := projectDir()
	sum := sha1.Sum([]byte(dir))
	return fmt.Sprintf("%s-%x", slug(filepath.Base(dir)), sum[:3]), dir
}

func load(name string) (List, error) {
	l := List{Title: name, NextID: 1}
	data, err := os.ReadFile(listFile(name))
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return l, fmt.Errorf("%s: %w", listFile(name), err)
	}
	for _, it := range l.Items {
		if it.ID >= l.NextID {
			l.NextID = it.ID + 1
		}
	}
	return l, nil
}

// update is the only way a list changes: it re-reads the file under a lock,
// applies fn, and replaces the file atomically, so the panel and the CLI can
// both edit without losing each other's changes.
func update(name, dir string, fn func(*List) error) error {
	if err := os.MkdirAll(listDir(name), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(listDir(name), ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	l, err := load(name)
	if err != nil {
		return err
	}
	if l.Dir == "" && dir != "" {
		l.Dir = dir
		if l.Title == name {
			l.Title = filepath.Base(dir)
		}
	}
	if err := fn(&l); err != nil {
		return err
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(listDir(name), ".todo-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), listFile(name))
}

func (l *List) index(id int) int {
	for i := range l.Items {
		if l.Items[i].ID == id {
			return i
		}
	}
	return -1
}

func (l *List) find(id int) (*Item, error) {
	if i := l.index(id); i >= 0 {
		return &l.Items[i], nil
	}
	return nil, fmt.Errorf("no item %d", id)
}

func (l *List) add(text, status string) int {
	id := l.NextID
	l.NextID++
	l.Items = append(l.Items, Item{ID: id, Text: text, Status: status})
	return id
}

func (l *List) activeItem() *Item {
	for i := range l.Items {
		if l.Items[i].Status == active {
			return &l.Items[i]
		}
	}
	return nil
}

// start makes one item active; any other active item drops back to pending.
func (l *List) start(id int) error {
	it, err := l.find(id)
	if err != nil {
		return err
	}
	for i := range l.Items {
		if l.Items[i].Status == active {
			l.Items[i].Status = pending
		}
	}
	it.Status = active
	return nil
}

// next finishes the active item and starts the first pending one.
func (l *List) next() *Item {
	if it := l.activeItem(); it != nil {
		it.Status = done
	}
	for i := range l.Items {
		if l.Items[i].Status == pending {
			l.Items[i].Status = active
			return &l.Items[i]
		}
	}
	return nil
}

func (l *List) remove(id int) error {
	i := l.index(id)
	if i < 0 {
		return fmt.Errorf("no item %d", id)
	}
	l.Items = append(l.Items[:i], l.Items[i+1:]...)
	return nil
}

// move swaps an item with the nearest one in its own section, open or done,
// since that is its neighbour on screen.
func (l *List) move(id, delta int) {
	i := l.index(id)
	if i < 0 {
		return
	}
	for j := i + delta; j >= 0 && j < len(l.Items); j += delta {
		if (l.Items[j].Status == done) == (l.Items[i].Status == done) {
			l.Items[i], l.Items[j] = l.Items[j], l.Items[i]
			return
		}
	}
}

func (l *List) counts() (doneCount, total int) {
	for _, it := range l.Items {
		if it.Status == done {
			doneCount++
		}
	}
	return doneCount, len(l.Items)
}

var marks = map[string]string{pending: " ", active: "~", done: "x"}

func (l *List) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", l.Title)
	for _, it := range l.Items {
		fmt.Fprintf(&b, "- [%s] %s {#%d}\n", marks[it.Status], it.Text, it.ID)
	}
	return b.String()
}

var (
	mdItem = regexp.MustCompile(`^\s*[-*]\s*\[(.)\]\s*(.*?)\s*$`)
	mdID   = regexp.MustCompile(`\s*\{#(\d+)\}$`)
)

// setMarkdown replaces the items from a Markdown checklist. An item keeps its
// ID when the line ends in {#ID}; the others get new ones.
func (l *List) setMarkdown(src string) error {
	var items []Item
	seen := map[int]bool{}
	for _, line := range strings.Split(src, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			l.Title = strings.TrimSpace(t)
			continue
		}
		m := mdItem.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		it := Item{Text: m[2], Status: pending}
		switch m[1] {
		case "x", "X":
			it.Status = done
		case "~", ">", "/":
			it.Status = active
		}
		if id := mdID.FindStringSubmatch(it.Text); id != nil {
			it.Text = strings.TrimSpace(mdID.ReplaceAllString(it.Text, ""))
			if n, _ := strconv.Atoi(id[1]); n > 0 && !seen[n] {
				it.ID = n
				seen[n] = true
			}
		}
		if it.Text == "" {
			continue
		}
		items = append(items, it)
	}
	for _, it := range items {
		if it.ID >= l.NextID {
			l.NextID = it.ID + 1
		}
	}
	for i := range items {
		if items[i].ID == 0 {
			items[i].ID = l.NextID
			l.NextID++
		}
	}
	l.Items = items
	return nil
}
