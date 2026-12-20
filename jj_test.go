package main

import "testing"

func TestParse(t *testing.T) {
	cs := parseLog("abc\x1f@\x1f\x1f\x1fe\nxyz\x1f\x1fmain dev\x1ffix: thing\x1f\n")
	if len(cs) != 2 || !cs[0].WorkingCopy || !cs[0].Empty || cs[1].Bookmarks != "main dev" || cs[1].Desc != "fix: thing" {
		t.Fatalf("parseLog: %+v", cs)
	}
	fs := parseSummary("M a b.go\nA c.go\n")
	if len(fs) != 2 || fs[0].Path != "a b.go" || fs[1].Status != "A" {
		t.Fatalf("parseSummary: %+v", fs)
	}
	bs := parseBookmarks("main\x1fuskzmzok\n")
	if len(bs) != 1 || bs[0].Target != "uskzmzok" {
		t.Fatalf("parseBookmarks: %+v", bs)
	}
	if got := quote(`a"b`); got != `"a\"b"` {
		t.Fatalf("quote: %s", got)
	}
}
