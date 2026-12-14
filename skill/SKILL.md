---
name: hoopoe
description: A todo list the user and you share, shown in a Rex side panel next to your pane. Use it at the start of any multi-step task in a Rex terminal (three or more steps), when the user says "todo", "todo list", "show your plan", "add that to the list" or "what's left", and keep it updated as you work. Drive it with the `hoopoe` CLI.
---

# hoopoe: a shared todo list in a Rex side panel

`hoopoe` keeps one todo list per project (the git root of the working
directory) and shows it in a panel beside your pane. The user edits the same
list in the panel with the mouse and keyboard: they add, edit, check off,
reorder and delete items. So the list is shared state, not yours alone.

The panel shows each item's ID beside it as `#7`. When the user says "do #7"
or "drop number 12", that number is the ID the commands take (`7` and `#7`
both work). IDs never
change or get reused, so there can be gaps.

## Rules for a shared list

- **Read before you write.** Run `hoopoe get` before changing anything. The
  user may have added, reworded, reordered or removed items since you last
  looked.
- **Change single items by ID** with `add`, `start`, `done`, `edit` and `rm`.
  Use `set` only for a new list, or when the user asks you to rewrite it: it
  replaces everything.
- **Never delete or reword an item the user wrote** unless they ask. If one
  looks wrong, ask.
- An item the user added mid-task is a request. Pick it up or say why not.

## Start of a task

```bash
hoopoe get                          # what's already there?
hoopoe add "Reproduce the crash"    # prints the new item's ID
hoopoe add "Guard the nil session in SidebarView"
hoopoe add "Add a regression test"
hoopoe start 1
hoopoe show                         # open the panel; does nothing if it's open
```

For an empty list you can write the plan in one call instead:

```bash
hoopoe set <<'EOF'
# Fix the sidebar crash
- [~] Reproduce the crash
- [ ] Guard the nil session in SidebarView
- [ ] Add a regression test
EOF
```

`- [ ]` is pending, `- [~]` active, `- [x]` done. `get` prints the same format
with each item's ID as `{#ID}`; keep those suffixes when you `set` an edited
list so the IDs stay the same.

## While you work

Keep exactly one item active, and update the list the moment the state
changes, not in a batch at the end.

```bash
hoopoe next               # finish the active item, start the next pending one
hoopoe start 4            # make item 4 the active one
hoopoe done 3 5           # check items off (no ID: the active item)
hoopoe undo 3             # back to pending
hoopoe edit 4 "Guard the nil session and window"
hoopoe move 4 up
hoopoe rm 6
```

## Writing good items

Short, specific and imperative, in the user's own names for things: "Add a
regression test for restore-on-launch", not "Testing".

## Other details

- `--list NAME` (or `$HOOPOE_LIST`) uses a named list instead of the
  project's. Pass it to every command, including `show`.
- `hoopoe show --below` splits downward; `--ratio PCT` sets the panel's
  share (default 30).
- `hoopoe hide` closes the panel. Leave it open at the end of a task unless
  the user asks.
- `hoopoe get --json` and `hoopoe path` give the raw JSON and its file.
  Don't edit the file by hand: the CLI locks it and writes it atomically.
- Outside Rex, `show` fails with a message. The list commands still work.
