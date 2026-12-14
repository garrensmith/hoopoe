package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const usage = `hoopoe: a todo list in a Rex side panel, shared by you and your agent

Usage: hoopoe [--list NAME] COMMAND

The list is the one for the current project (its git root), unless --list or
$HOOPOE_LIST names another. Lists live in ~/.hoopoe/NAME/todo.json
($HOOPOE_HOME changes the folder).

Panel
  show [--below] [--ratio PCT]  open the panel beside your pane (default 30%)
  hide                          close it
  view                          run the panel in this terminal

Items
  add TEXT           add an item, prints its ID
  start ID           mark it as being worked on (only one at a time)
  done [ID...]       check off (no ID: the active item)
  next               finish the active item and start the next pending one
  undo ID...         back to pending
  edit ID TEXT       change the text
  rm ID...           delete
  move ID up|down    reorder

Whole list
  get [--json]       print the list with IDs
  set                replace the list from a Markdown checklist on stdin
  title TEXT         rename the list
  clear              remove every item
  lists              name every list
  path               print the list's JSON file

Skill
  skill install      write the agent skill to ~/.claude/skills/hoopoe
  skill show         print it
`

//go:embed skill/SKILL.md
var skillMD []byte

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hoopoe:", err)
		os.Exit(1)
	}
}

func ids(args []string) ([]int, error) {
	var out []int
	for _, a := range args {
		n, err := strconv.Atoi(strings.TrimPrefix(a, "#"))
		if err != nil {
			return nil, fmt.Errorf("%q is not an item ID", a)
		}
		out = append(out, n)
	}
	return out, nil
}

func run(args []string) error {
	var listFlag string
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch {
		case args[0] == "--list" && len(args) > 1:
			listFlag, args = args[1], args[2:]
		case strings.HasPrefix(args[0], "--list="):
			listFlag, args = strings.TrimPrefix(args[0], "--list="), args[1:]
		case args[0] == "-h" || args[0] == "--help":
			fmt.Print(usage)
			return nil
		default:
			return fmt.Errorf("unknown option %s", args[0])
		}
	}
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	name, dir := resolveList(listFlag)
	change := func(fn func(*List) error) error { return update(name, dir, fn) }

	switch cmd {
	case "help":
		fmt.Print(usage)
		return nil
	case "logo":
		fmt.Println(strings.Join(pixels(birdArt), "\n"))
		return nil
	case "path":
		fmt.Println(listFile(name))
		return nil
	case "lists":
		entries, _ := os.ReadDir(home())
		for _, e := range entries {
			if l, err := load(e.Name()); err == nil && e.IsDir() {
				d, t := l.counts()
				fmt.Printf("%s\t%d/%d\t%s\n", e.Name(), d, t, l.Title)
			}
		}
		return nil
	case "view":
		return runView(name, dir)
	case "show":
		opt := showOptions{split: "right", ratio: 30}
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--below":
				opt.split = "below"
			case rest[i] == "--ratio" && i+1 < len(rest):
				n, err := strconv.Atoi(rest[i+1])
				if err != nil || n < 1 || n > 99 {
					return errors.New("--ratio takes a percentage from 1 to 99")
				}
				opt.ratio = n
				i++
			default:
				return fmt.Errorf("unknown option %s", rest[i])
			}
		}
		// Create the list first so the panel has a title to show.
		if err := change(func(*List) error { return nil }); err != nil {
			return err
		}
		return showPane(name, opt)
	case "hide":
		return hidePane(name)
	case "get":
		l, err := load(name)
		if err != nil {
			return err
		}
		if len(rest) > 0 && rest[0] == "--json" {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(l)
		}
		fmt.Print(l.markdown())
		return nil
	case "add":
		text := strings.TrimSpace(strings.Join(rest, " "))
		if text == "" {
			return errors.New("usage: hoopoe add TEXT")
		}
		var id int
		if err := change(func(l *List) error { id = l.add(text, pending); return nil }); err != nil {
			return err
		}
		fmt.Println(id)
		return nil
	case "edit":
		if len(rest) < 2 {
			return errors.New("usage: hoopoe edit ID TEXT")
		}
		n, err := ids(rest[:1])
		if err != nil {
			return err
		}
		text := strings.TrimSpace(strings.Join(rest[1:], " "))
		return change(func(l *List) error {
			it, err := l.find(n[0])
			if err != nil {
				return err
			}
			it.Text = text
			return nil
		})
	case "start":
		n, err := ids(rest)
		if err != nil || len(n) != 1 {
			return errors.New("usage: hoopoe start ID")
		}
		return change(func(l *List) error { return l.start(n[0]) })
	case "done", "undo":
		n, err := ids(rest)
		if err != nil {
			return err
		}
		status := map[string]string{"done": done, "undo": pending}[cmd]
		return change(func(l *List) error {
			if len(n) == 0 {
				it := l.activeItem()
				if cmd != "done" || it == nil {
					return fmt.Errorf("usage: hoopoe %s ID...", cmd)
				}
				it.Status = done
				return nil
			}
			for _, id := range n {
				it, err := l.find(id)
				if err != nil {
					return err
				}
				it.Status = status
			}
			return nil
		})
	case "next":
		var started *Item
		if err := change(func(l *List) error { started = l.next(); return nil }); err != nil {
			return err
		}
		if started == nil {
			fmt.Println("nothing left")
		} else {
			fmt.Printf("%s {#%d}\n", started.Text, started.ID)
		}
		return nil
	case "rm":
		n, err := ids(rest)
		if err != nil || len(n) == 0 {
			return errors.New("usage: hoopoe rm ID...")
		}
		return change(func(l *List) error {
			for _, id := range n {
				if err := l.remove(id); err != nil {
					return err
				}
			}
			return nil
		})
	case "move":
		if len(rest) != 2 || (rest[1] != "up" && rest[1] != "down") {
			return errors.New("usage: hoopoe move ID up|down")
		}
		n, err := ids(rest[:1])
		if err != nil {
			return err
		}
		delta := map[string]int{"up": -1, "down": 1}[rest[1]]
		return change(func(l *List) error {
			if _, err := l.find(n[0]); err != nil {
				return err
			}
			l.move(n[0], delta)
			return nil
		})
	case "title":
		text := strings.TrimSpace(strings.Join(rest, " "))
		if text == "" {
			return errors.New("usage: hoopoe title TEXT")
		}
		return change(func(l *List) error { l.Title = text; return nil })
	case "clear":
		return change(func(l *List) error { l.Items = nil; return nil })
	case "set":
		src, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		var out string
		if err := change(func(l *List) error {
			if err := l.setMarkdown(string(src)); err != nil {
				return err
			}
			out = l.markdown()
			return nil
		}); err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	case "skill":
		home, _ := os.UserHomeDir()
		target := filepath.Join(home, ".claude", "skills", "hoopoe", "SKILL.md")
		switch {
		case len(rest) == 1 && rest[0] == "show":
			_, err := os.Stdout.Write(skillMD)
			return err
		case len(rest) == 1 && rest[0] == "install":
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(target, skillMD, 0o644); err != nil {
				return err
			}
			fmt.Println("installed the skill at", target)
			return nil
		}
		return errors.New("usage: hoopoe skill show | install")
	}
	return fmt.Errorf("unknown command %q; run hoopoe help", cmd)
}
