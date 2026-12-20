package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Change is one node of `jj log`; Row is its line in the graph.
type Change struct {
	ID, Desc    string
	Row         int
	WorkingCopy bool
	// Prefix is the graph to draw before lines under this node (its file
	// list), e.g. "│ │  " for a node drawn as "@ │  ".
	Prefix string
}

// File is one row of `jj diff --summary`.
type File struct{ Status, Path string }

// Bookmark is a local bookmark and the change it points at.
type Bookmark struct{ Name, Target string }

const sep = "\x1f"

// logTemplate prefixes each node with a hidden "\x1f<@?>\x1e<id>\x1e<desc>\x1f" marker,
// so node lines can be told apart from graph-only lines and mapped to changes.
const logTemplate = `"\x1f" ++ if(current_working_copy, "@") ++ "\x1e" ++ change_id.shortest(8) ++ "\x1e" ++ description.first_line() ++ "\x1f" ++ ` +
	`separate(" ", change_id.shortest(8), local_bookmarks, if(conflict, label("conflict", "conflict")), ` +
	`if(empty, label("empty", "(empty)")), if(description, description.first_line(), label("description placeholder", "(no description)")))`

// Op is one entry of `jj op log`.
type Op struct {
	At            time.Time
	ID, Ago, Desc string
}

const opTemplate = `self.id().short(8) ++ "\x1f" ++ self.time().end().format("%s%.3f") ++ "\x1f" ++ ` +
	`self.time().end().ago() ++ "\x1f" ++ self.description().first_line() ++ "\n"`

// parseOps parses opTemplate output (newest first) into ops, oldest first.
func parseOps(s string) []Op {
	var ops []Op
	for _, line := range lines(s) {
		f := strings.Split(line, sep)
		if len(f) < 4 {
			continue
		}
		secs, _ := strconv.ParseFloat(f[1], 64)
		ops = append(ops, Op{At: time.UnixMilli(int64(secs * 1000)), ID: f[0], Ago: f[2], Desc: f[3]})
	}
	slices.Reverse(ops)
	return ops
}

const bookmarkTemplate = `if(remote, "", name ++ "\x1f" ++ if(normal_target, normal_target.change_id().shortest(8), "conflict") ++ "\n")`

// jj runs a jj command and returns stdout, or stderr as the error.
func jj(args ...string) (string, error) {
	cmd := exec.Command("jj", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), fmt.Errorf("%s", msg)
	}
	return out.String(), nil
}

var marker = regexp.MustCompile("\x1f(@?)\x1e([^\x1e]*)\x1e([^\x1f]*)\x1f")

// parseLog splits `jj log` graph output into display lines (markers removed)
// and the changes on them.
func parseLog(s string) (graph []string, cs []Change) {
	for _, line := range lines(s) {
		if m := marker.FindStringSubmatchIndex(line); m != nil {
			cs = append(cs, Change{WorkingCopy: m[3] > m[2], ID: ansi.Strip(line[m[4]:m[5]]), Desc: line[m[6]:m[7]],
				Row: len(graph), Prefix: continuation(ansi.Strip(line[:m[0]]))})
			line = line[:m[0]] + line[m[1]:]
		}
		graph = append(graph, line)
	}
	return graph, cs
}

// continuation turns a node line's graph prefix into the prefix for lines
// hanging under it: the node symbol becomes an edge, other edges carry on.
func continuation(prefix string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '│' {
			return r
		}
		return '│'
	}, prefix)
}

func parseSummary(s string) []File {
	var fs []File
	for _, line := range lines(s) {
		if st, path, ok := strings.Cut(line, " "); ok {
			fs = append(fs, File{Status: st, Path: path})
		}
	}
	return fs
}

func parseBookmarks(s string) []Bookmark {
	var bs []Bookmark
	for _, line := range lines(s) {
		if name, target, ok := strings.Cut(line, sep); ok {
			bs = append(bs, Bookmark{Name: name, Target: target})
		}
	}
	return bs
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// quote makes a jj string literal, for filesets and revsets.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
