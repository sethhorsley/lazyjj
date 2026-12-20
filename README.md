# lazyjj

A lazygit-style terminal UI for [jj (Jujutsu)](https://github.com/jj-vcs/jj).

Like lazygit: stacked panels on the left, a preview of whatever is selected on the right, and every action is a plain `jj` command.

## Install

```sh
go install github.com/sethhorsley/lazyjj@latest
```

Run `lazyjj` inside a jj repo. Requires `jj` on your `PATH`.

## Keys

| Panel | Key | Action |
|---|---|---|
| any | `tab`/`h`/`l`, `1`-`3` | switch panel |
| any | `j`/`k` | move |
| any | `ctrl+d`/`ctrl+u`, mouse wheel | scroll preview |
| any | `r` / `u` / `f` / `P` / `q` | refresh / undo / fetch / push / quit |
| Working copy | `c` | `jj commit -m` |
| Working copy | `d` | discard file (`jj restore`) |
| Bookmarks | `space` | `jj new <bookmark>` |
| Bookmarks | `d` | delete bookmark |
| Changes | `space`/`e` | `jj edit` |
| Changes | `n` | `jj new` on top |
| Changes | `d` | describe |
| Changes | `a` | abandon |
| Changes | `s` | squash into parent |
| Changes | `b` | set bookmark here |

The Changes panel uses your default `jj log` revset.
