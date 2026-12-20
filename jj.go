package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Change is one row of `jj log`.
type Change struct {
	ID, Bookmarks, Desc string
	WorkingCopy, Empty  bool
}

// File is one row of `jj diff --summary`.
type File struct{ Status, Path string }

// Bookmark is a local bookmark and the change it points at.
type Bookmark struct{ Name, Target string }

const sep = "\x1f"

const logTemplate = `change_id.shortest(8) ++ "\x1f" ++ if(current_working_copy, "@", "") ++ "\x1f" ++ ` +
	`local_bookmarks.map(|b| b.name()).join(" ") ++ "\x1f" ++ description.first_line() ++ "\x1f" ++ if(empty, "e", "") ++ "\n"`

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

func parseLog(s string) []Change {
	var cs []Change
	for _, line := range lines(s) {
		f := strings.Split(line, sep)
		if len(f) < 5 {
			continue
		}
		cs = append(cs, Change{ID: f[0], WorkingCopy: f[1] == "@", Bookmarks: f[2], Desc: f[3], Empty: f[4] == "e"})
	}
	return cs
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
