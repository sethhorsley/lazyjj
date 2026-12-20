# lazyjj

A simple terminal UI for [jj (Jujutsu)](https://github.com/jj-vcs/jj), in the style of [lazygit](https://github.com/jesseduffield/lazygit).

Panels on the left, a preview of whatever is selected on the right, and one key per action. Every action runs a plain `jj` command, so `jj op log` shows what happened and `u` undoes it.

```
╭─ [1] Working copy ──────╮╭─ Preview ──────────────────────────╮
│M main.go                ││Commit ID: fe9ebc539db3...          │
│A README.md              ││Change ID: ynmzulmlxlrp...          │
╰─────────────────────────╯│                                    │
╭─ [2] Bookmarks ─────────╮│    Add graph to Changes panel      │
│main ynmzulml            ││                                    │
╰─────────────────────────╯│Modified regular file main.go:      │
╭─ [3] Changes ───────────╮│  ...                               │
│@ zlupsqwn Add graph     ││                                    │
│  ynmzulml main MVP      ││                                    │
╰─────────────────────────╯╰────────────────────────────────────╯
space: edit  n: new  d: describe  a: abandon  s: squash  b: bookmark
```

## Install

Requires Go 1.27+ and `jj` on your `PATH`.

```sh
go install github.com/sethhorsley/lazyjj@latest
```

The binary goes to `$GOBIN` (or `$GOPATH/bin`, usually `~/go/bin`); make sure that's on your `PATH`.

## Usage

Run `lazyjj` anywhere inside a jj repo.

| Panel | What it shows | Preview |
|---|---|---|
| Working copy | Files changed in `@` (`jj diff --summary`) | Diff of the selected file |
| Bookmarks | Local bookmarks and their targets | `jj log` of the bookmark's ancestors |
| Changes | Your `jj log`, using your default revset | `jj show` of the selected change |

## Keys

Everywhere:

| Key | Action |
|---|---|
| `tab` / `shift+tab`, `h` / `l`, `1`-`3` | Switch panel |
| `j` / `k`, arrows | Move |
| `ctrl+d` / `ctrl+u`, mouse wheel | Scroll the preview |
| `r` | Refresh |
| `u` | `jj undo` |
| `f` | `jj git fetch` |
| `P` | `jj git push` |
| `q` | Quit |

Working copy:

| Key | Action |
|---|---|
| `c` | Commit with a message (`jj commit -m`) |
| `d` | Discard changes to the file (`jj restore`), with confirm |

Bookmarks:

| Key | Action |
|---|---|
| `space` / `enter` | Start a new change on the bookmark (`jj new`) |
| `d` | Delete the bookmark, with confirm |

Changes:

| Key | Action |
|---|---|
| `space` / `enter` / `e` | Edit the change (`jj edit`) |
| `n` | New change on top (`jj new`) |
| `d` | Describe (one-line prompt, prefilled) |
| `a` | Abandon, with confirm |
| `s` | Squash into its parent, keeping the parent's message |
| `b` | Set a bookmark on the change |

In prompts, `enter` accepts and `esc` cancels. Errors from `jj` show in the bottom line.

## How it works

Like lazygit, lazyjj doesn't touch the repo itself; it shells out to the CLI.

- `jj.go` runs `jj` and parses its output, using `-T` templates with separator characters so parsing doesn't depend on jj's display format.
- `main.go` is the UI, built on [Bubble Tea](https://github.com/charmbracelet/bubbletea). After every action it reloads the panels.

## Development

```sh
go test ./...
go build -o lazyjj . && ./lazyjj
```

## Not yet

- Rebase, split, and conflict resolution
- Opening `$EDITOR` for multi-line descriptions
- Configurable keybindings
