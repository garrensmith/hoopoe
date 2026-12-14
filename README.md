# Hoopoe

A todo list that you and your coding agent share, in a side panel of the
[Rex](https://www.superlogical.com) terminal.

```
  Ship the importer                                              2/5
        ▄▄▄
  ━━━━━━ ▀▀▀▀▀ ─────────────────────────────────────────────────────

  Todo · 3
▎ ◉ #3 Guard the nil session in SidebarView
  ○ #4 Add a regression test
  ○ #5 Update the changelog

  Done · 2
  ✓ #1 Reproduce the crash
  ✓ #2 Capture the stack trace
```

- **One list, two editors.** The agent drives it with the `hoopoe` CLI. You
  use the panel: click or press a key to add, edit, tick off, reorder and
  delete.
- **Live.** The panel redraws within a moment of any change, whoever made it.
- **One list per project.** The list belongs to the git root of the
  directory you're in, so it's still there next session.
- **Numbers you can say.** Every item shows its ID, so "do #4" means the same
  thing to you and the agent.
- **A bird.** A small hoopoe walks the progress bar and raises its crest
  while something is being worked on.

The hoopoe is a crested bird found across Africa, Europe and Asia. Birds are
living dinosaurs, which makes it a fitting companion for Rex.

## Install

Needs Go 1.27 or later, and Rex for the side panel.

```sh
go install github.com/garrensmith/hoopoe@latest
hoopoe skill install
```

`hoopoe skill install` writes `~/.claude/skills/hoopoe/SKILL.md`, which teaches
Claude Code when and how to use the list. `hoopoe skill show` prints it, for
other agents.

## Try it

In a Rex terminal:

```sh
hoopoe add "Install it"
hoopoe add "Open the panel"
hoopoe add "Tick something off"
hoopoe done 1
hoopoe start 2
hoopoe show
```

A panel opens on the right, at 30% of the width, without taking focus.

### Open it with every Claude Code session

Add a `SessionStart` hook to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "startup|resume",
        "hooks": [
          {
            "type": "command",
            "command": "[ -n \"$REX_BLOCK\" ] && hoopoe show >/dev/null 2>&1; exit 0"
          }
        ]
      }
    ]
  }
}
```

Use the full path to `hoopoe` if it isn't on the `PATH` your hooks run with.

## The panel

| Key | Mouse | What it does |
| --- | --- | --- |
| `j` `k`, arrows | click an item | Select |
| `space`, `x`, `enter` | click the checkbox | Tick off, or untick |
| `a` | **+ Add** | Add an item; `enter` saves, `esc` cancels |
| `e` | **Edit** | Edit the selected item in place |
| `s` | **Start** | Mark it as being worked on (one at a time) |
| `d` | **Delete** | Delete, after a confirmation |
| `shift+↑` `shift+↓` | | Reorder |
| `q` | | Close the panel |

Done items move to their own section below the open ones.

## The CLI

```
hoopoe [--list NAME] COMMAND

Panel
  show [--below] [--ratio PCT]  open the panel beside your pane (default 30%)
  hide                          close it
  view                          run the panel in this terminal

Items
  add TEXT           add an item, prints its ID
  start ID           mark it as being worked on
  done [ID...]       tick off (no ID: the active item)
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
```

`hoopoe view` works in any terminal; only `show` and `hide` need Rex.

## Where lists live

Each list is a folder holding one JSON file: `~/.hoopoe/NAME/todo.json`.

| Setting | Default | |
| --- | --- | --- |
| `--list NAME`, `$HOOPOE_LIST` | the project's git root | Which list to use |
| `$HOOPOE_HOME` | `~/.hoopoe` | The folder that holds the lists |

Every change re-reads the file under a lock and replaces it atomically, so
the panel and the CLI can edit at the same time without losing each other's
changes.

## Development

```sh
make build     # ./hoopoe
make test
make install   # ~/go/bin/hoopoe, plus the skill
```

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## License

[MIT](LICENSE)
