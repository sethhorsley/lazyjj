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
	ops := parseOps("bbb\x1f1797794138.422\x1f2 minutes ago\x1fundo\naaa\x1f1797794124.741\x1f3 minutes ago\x1fedit commit x\n")
	if len(ops) != 2 || ops[0].ID != "aaa" || ops[1].Desc != "undo" || ops[0].At.UnixMilli() != 1797794124741 {
		t.Fatalf("parseOps: %+v", ops)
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
	for _, c := range []struct{ total, off, h, top, end int }{
		{5, 0, 10, 0, 0},       // fits: no thumb
		{20, 0, 10, 0, 5},      // top
		{20, 10, 10, 5, 10},    // bottom
		{1000, 990, 10, 9, 10}, // thumb never smaller than 1
	} {
		if top, end := scrollThumb(c.total, c.off, c.h); top != c.top || end != c.end {
			t.Fatalf("scrollThumb(%d,%d,%d) = %d,%d", c.total, c.off, c.h, top, end)
		}
	}
	if got := quote(`a"b`); got != `"a\"b"` {
		t.Fatalf("quote: %s", got)
	}
}
