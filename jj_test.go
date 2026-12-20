package main

import "testing"

func TestParse(t *testing.T) {
	g, cs := parseLog("@  \x1f@\x1eabc\x1e\x1fabc (empty)\n│\n○  \x1f\x1exyz\x1efix: thing\x1fxyz main fix: thing\n~\n")
	if len(g) != 4 || len(cs) != 2 || g[0] != "@  abc (empty)" || !cs[0].WorkingCopy || cs[1].WorkingCopy ||
		cs[1].Row != 2 || cs[1].ID != "xyz" || cs[1].Desc != "fix: thing" || cs[0].Prefix != "│  " {
		t.Fatalf("parseLog: %q %+v", g, cs)
	}
	if got := continuation("@ │  "); got != "│ │  " {
		t.Fatalf("continuation: %q", got)
	}
	fs := parseSummary("M a b.go\nA c.go\n")
	if len(fs) != 2 || fs[0].Path != "a b.go" || fs[1].Status != "A" {
		t.Fatalf("parseSummary: %+v", fs)
	}
	bs := parseBookmarks("main\x1fuskzmzok\n")
	if len(bs) != 1 || bs[0].Target != "uskzmzok" {
		t.Fatalf("parseBookmarks: %+v", bs)
	}
	if got := shellJoin([]string{"describe", "-m", "it's done", `file:"a b"`}); got != `describe -m 'it'\''s done' 'file:"a b"'` {
		t.Fatalf("shellJoin: %s", got)
	}
	if got := quote(`a"b`); got != `"a\"b"` {
		t.Fatalf("quote: %s", got)
	}
}
