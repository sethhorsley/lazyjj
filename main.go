package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	pFiles = iota
	pBookmarks
	pChanges
	nPanels
)

var (
	titles  = [nPanels]string{"[1] Working copy", "[2] Bookmarks", "[3] Changes"}
	hints   = [nPanels]string{"c: commit  d: discard file", "space: new on bookmark  d: delete", "enter: files  space: edit  n: new  d: describe  a: abandon  s: squash  b: bookmark"}
	global  = "tab: panel  r: refresh  u: undo  f: fetch  P: push  ^d/^u: scroll diff  @: log  [/]: log tab  q: quit"
	logTabs = []string{"All", "Commands", "Op log"}
	// lazygit's default theme: green bold active border, terminal-default
	// inactive borders, blue options bar.
	active   = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true)
	inactive = lipgloss.NewStyle()
	optStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	opStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	selFocus = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("15"))
	selBlur  = lipgloss.NewStyle().Background(lipgloss.Color("236"))
	wcStyle  = lipgloss.NewStyle().Background(lipgloss.Color("22")).Foreground(lipgloss.Color("15"))
	errStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	bmStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	dimStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

type refreshMsg struct {
	files     []File
	bookmarks []Bookmark
	graph     []string
	changes   []Change
	ops       []Op
	// changeFiles holds the file lists of expanded changes.
	changeFiles map[string][]File
	err         error
}
type filesMsg struct {
	id    string
	files []File
	err   error
}
type previewMsg struct{ key, text string }
type doneMsg struct {
	at   time.Time // when the command started
	args []string
	err  error
}

const (
	tabAll = iota
	tabCmds
	tabOps
)

type logEntry struct {
	at    time.Time
	lines []string
}

// item is a selectable line in the Changes panel: a change (file == -1) or
// one of its files.
type item struct{ change, file, row int }

type model struct {
	w, h      int
	focus     int
	cursor    [nPanels]int
	files     []File
	bookmarks []Bookmark
	graph     []string
	changes   []Change
	wcID      string // change ID of @, to notice when it moves

	// The Changes panel is the graph plus the file lists of expanded
	// changes; items are its selectable lines, in order.
	expanded    map[string]bool
	changeFiles map[string][]File
	changeRows  []string
	items       []item

	preview, previewKey string
	scroll              int
	status              string

	// The log panel: commands run from actions, and jj's op log (which also
	// has operations from outside lazyjj), both oldest first.
	cmdLog  []logEntry
	ops     []Op
	logTab  int // index into logTabs
	hideLog bool

	// prompt: text input; confirm: y/n. Both run pending on accept.
	input      textinput.Model
	prompting  bool
	confirming string
	pending    func(string) tea.Cmd
}

func main() {
	root, err := jj("root")
	if err == nil {
		// run every jj command from the root, so all paths are repo-relative
		err = os.Chdir(strings.TrimSpace(root))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lazyjj:", err)
		os.Exit(1)
	}
	ti := textinput.New()
	m := model{focus: pChanges, input: ti, expanded: map[string]bool{}, changeFiles: map[string][]File{}}
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (m model) Init() tea.Cmd { return m.refresh() }

// refresh reloads every panel, including the files of expanded changes.
func (m model) refresh() tea.Cmd {
	var ids []string
	for id := range m.expanded {
		ids = append(ids, id)
	}
	return func() tea.Msg {
		r := load()
		r.changeFiles = map[string][]File{}
		for _, id := range ids {
			out, _ := jj("diff", "--summary", "-r", id) // gone after abandon: shows empty
			r.changeFiles[id] = parseSummary(out)
		}
		return r
	}
}

func loadFiles(id string) tea.Cmd {
	return func() tea.Msg {
		out, err := jj("diff", "--summary", "-r", id)
		return filesMsg{id, parseSummary(out), err}
	}
}

func load() refreshMsg {
	var r refreshMsg
	out, err := jj("diff", "--summary", "-r", "@")
	r.files = parseSummary(out)
	if err != nil {
		return refreshMsg{err: err}
	}
	out, err = jj("bookmark", "list", "-T", bookmarkTemplate)
	r.bookmarks = parseBookmarks(out)
	if err != nil {
		return refreshMsg{err: err}
	}
	out, err = jj("log", "--color=always", "-T", logTemplate)
	r.graph, r.changes = parseLog(out)
	if err != nil {
		r.err = err
		return r
	}
	out, err = jj("op", "log", "--no-graph", "-n", "100", "-T", opTemplate)
	r.ops = parseOps(out)
	r.err = err
	return r
}

// run executes a mutating jj command, then the model refreshes.
func run(args ...string) tea.Cmd {
	return func() tea.Msg {
		at := time.Now()
		_, err := jj(args...)
		return doneMsg{at, args, err}
	}
}

// previewArgs is the jj command whose output fills the main view.
func (m model) previewArgs() []string {
	i := m.cursor[m.focus]
	switch m.focus {
	case pFiles:
		if i < len(m.files) {
			return []string{"diff", "--color=always", "-r", "@", "file:" + quote(m.files[i].Path)}
		}
	case pBookmarks:
		if i < len(m.bookmarks) {
			return []string{"log", "--color=always", "-n", "50", "-r", "::" + quote(m.bookmarks[i].Name)}
		}
	case pChanges:
		if i < len(m.items) {
			it := m.items[i]
			c := m.changes[it.change]
			if it.file >= 0 {
				return []string{"diff", "--color=always", "-r", c.ID, "file:" + quote(m.changeFiles[c.ID][it.file].Path)}
			}
			return []string{"show", "--color=always", "-r", c.ID}
		}
	}
	return nil
}

func (m *model) loadPreview() tea.Cmd {
	args := m.previewArgs()
	key := strings.Join(args, " ")
	if key == m.previewKey {
		return nil
	}
	m.previewKey, m.scroll = key, 0
	if args == nil {
		m.preview = dimStyle.Render("nothing here")
		return nil
	}
	return func() tea.Msg {
		out, err := jj(args...)
		if err != nil {
			out = errStyle.Render(err.Error())
		}
		return previewMsg{key, out}
	}
}

func (m model) listLen(p int) int {
	return [nPanels]int{len(m.files), len(m.bookmarks), len(m.items)}[p]
}

func (m *model) ask(prompt, initial string, f func(string) tea.Cmd) {
	m.prompting, m.pending = true, f
	m.input.Prompt = prompt + ": "
	m.input.SetValue(initial)
	m.input.CursorEnd()
	m.input.Focus()
}

func (m *model) confirm(q string, cmd tea.Cmd) {
	m.confirming = q + " (y/n)"
	m.pending = func(string) tea.Cmd { return cmd }
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case refreshMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		m.files, m.bookmarks, m.graph, m.changes, m.changeFiles = msg.files, msg.bookmarks, msg.graph, msg.changes, msg.changeFiles
		m.ops = msg.ops
		m.rebuild()
		for p := range m.cursor {
			m.cursor[p] = max(0, min(m.cursor[p], m.listLen(p)-1))
		}
		// follow @ when it moves (startup, edit, new, commit)
		for i, it := range m.items {
			if c := m.changes[it.change]; it.file < 0 && c.WorkingCopy && c.ID != m.wcID {
				m.wcID, m.cursor[pChanges] = c.ID, i
			}
		}
		m.previewKey = "" // contents may have changed under the same key
		return m, m.loadPreview()
	case filesMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		m.changeFiles[msg.id] = msg.files
		m.rebuild()
		return m, m.loadPreview()
	case previewMsg:
		if msg.key == m.previewKey {
			m.preview = msg.text
		}
	case doneMsg:
		e := logEntry{msg.at, []string{"jj " + shellJoin(msg.args)}}
		if msg.err != nil {
			m.status = msg.err.Error()
			for _, l := range lines(msg.err.Error()) {
				e.lines = append(e.lines, errStyle.Render("  "+l))
			}
		}
		m.cmdLog = append(m.cmdLog, e)
		m.cmdLog = m.cmdLog[max(0, len(m.cmdLog)-200):]
		return m, m.refresh()
	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelDown:
			m.scroll++
		case tea.MouseButtonWheelUp:
			m.scroll = max(0, m.scroll-1)
		}
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.prompting {
		switch k {
		case "enter":
			m.prompting = false
			return m, m.pending(m.input.Value())
		case "esc", "ctrl+c":
			m.prompting = false
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if m.confirming != "" {
		m.confirming = ""
		if k == "y" || k == "enter" {
			return m, m.pending("")
		}
		return m, nil
	}

	m.status = ""
	cur := m.cursor[m.focus]
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "@":
		m.hideLog = !m.hideLog
	case "]":
		m.logTab = (m.logTab + 1) % len(logTabs)
	case "[":
		m.logTab = (m.logTab + len(logTabs) - 1) % len(logTabs)
	case "tab", "l", "right":
		m.focus = (m.focus + 1) % nPanels
	case "shift+tab", "h", "left":
		m.focus = (m.focus + nPanels - 1) % nPanels
	case "1", "2", "3":
		m.focus = int(k[0] - '1')
	case "j", "down":
		m.cursor[m.focus] = min(cur+1, max(0, m.listLen(m.focus)-1))
	case "k", "up":
		m.cursor[m.focus] = max(cur-1, 0)
	case "ctrl+d":
		m.scroll += m.h / 2
	case "ctrl+u":
		m.scroll = max(0, m.scroll-m.h/2)
	case "r":
		return m, m.refresh()
	case "u":
		return m, run("undo")
	case "f":
		m.status = "fetching…"
		return m, run("git", "fetch")
	case "P":
		m.status = "pushing…"
		return m, run("git", "push")
	default:
		cmd := m.panelKey(k)
		return m, tea.Batch(cmd, m.loadPreview())
	}
	return m, m.loadPreview()
}

// panelKey handles keys that act on the focused panel's selection.
func (m *model) panelKey(k string) tea.Cmd {
	i := m.cursor[m.focus]
	if i >= m.listLen(m.focus) {
		if m.focus == pFiles && k == "c" {
			// committing an empty working copy is still valid
		} else {
			return nil
		}
	}
	switch m.focus {
	case pFiles:
		switch k {
		case "c":
			m.ask("Commit message", "", func(s string) tea.Cmd { return run("commit", "-m", s) })
		case "d":
			f := m.files[i]
			m.confirm("Discard changes to "+f.Path+"?", run("restore", "file:"+quote(f.Path)))
		}
	case pBookmarks:
		b := m.bookmarks[i]
		switch k {
		case " ", "enter":
			return run("new", quote(b.Name))
		case "d":
			m.confirm("Delete bookmark "+b.Name+"?", run("bookmark", "delete", b.Name))
		}
	case pChanges:
		it := m.items[i]
		c := m.changes[it.change]
		switch k {
		case "enter":
			if !m.expanded[c.ID] {
				m.expanded[c.ID] = true
				return loadFiles(c.ID)
			}
			delete(m.expanded, c.ID)
			m.rebuild()
			for j, other := range m.items {
				if other.change == it.change {
					m.cursor[pChanges] = j // back to the change's own line
					break
				}
			}
		case " ", "e":
			return run("edit", c.ID)
		case "n":
			return run("new", c.ID)
		case "d":
			m.ask("Describe "+c.ID, c.Desc, func(s string) tea.Cmd { return run("describe", "-r", c.ID, "-m", s) })
		case "a":
			m.confirm("Abandon "+c.ID+"?", run("abandon", c.ID))
		case "s":
			return run("squash", "-r", c.ID, "--use-destination-message")
		case "b":
			m.ask("Set bookmark on "+c.ID, "", func(s string) tea.Cmd { return run("bookmark", "set", s, "-r", c.ID, "--allow-backwards") })
		}
	}
	return nil
}

// rebuild lays out the Changes panel: graph lines, with the files of each
// expanded change inserted under its node.
func (m *model) rebuild() {
	m.changeRows, m.items = nil, nil
	next := 0
	for r, line := range m.graph {
		m.changeRows = append(m.changeRows, line)
		if next >= len(m.changes) || m.changes[next].Row != r {
			continue
		}
		c := m.changes[next]
		m.items = append(m.items, item{next, -1, len(m.changeRows) - 1})
		if m.expanded[c.ID] {
			for fi, f := range m.changeFiles[c.ID] {
				m.changeRows = append(m.changeRows, dimStyle.Render(c.Prefix)+"  "+bmStyle.Render(f.Status)+" "+f.Path)
				m.items = append(m.items, item{next, fi, len(m.changeRows) - 1})
			}
		}
		next++
	}
}

// ---- view ----

func (m model) View() string {
	if m.w == 0 {
		return ""
	}
	body := m.h - 1
	leftW := max(30, m.w*2/5)
	hs := [nPanels]int{body * 3 / 10, body * 2 / 10, 0}
	hs[pChanges] = body - hs[0] - hs[1]

	var left []string
	for p := 0; p < nPanels; p++ {
		rows, off := m.rows(p, leftW-2, hs[p]-2)
		left = append(left, box(titles[p], rows, off, leftW, hs[p], p == m.focus)...)
	}
	main := lines(m.preview)
	logH := 0
	if !m.hideLog {
		logH = min(8, body/3)
	}
	right := box("Preview", main, min(m.scroll, max(0, len(main)-1)), m.w-leftW, body-logH, false)
	if logH > 0 {
		// newest at the bottom, so start where the last lines fit
		log := m.logLines()
		right = append(right, box(m.logTitle(), log, max(0, len(log)-(logH-2)), m.w-leftW, logH, false)...)
	}

	var b strings.Builder
	for i := range body {
		b.WriteString(left[i] + right[i] + "\n")
	}
	b.WriteString(m.footer())
	return b.String()
}

// logTitle is the log panel's tab bar, the current tab highlighted like a
// focused lazygit tab.
func (m model) logTitle() string {
	tabs := make([]string, len(logTabs))
	for i, t := range logTabs {
		tabs[i] = t
		if i == m.logTab {
			tabs[i] = active.Render(t)
		}
	}
	return strings.Join(tabs, " - ")
}

// logLines renders the current log tab, oldest first. The All tab merges
// commands and ops by time and tags each with where it came from.
func (m model) logLines() []string {
	type entry struct {
		at    time.Time
		tag   string
		lines []string
	}
	var es []entry
	if m.logTab != tabOps {
		for _, c := range m.cmdLog {
			es = append(es, entry{c.at, active.Render("cmd"), c.lines})
		}
	}
	if m.logTab != tabCmds {
		for _, o := range m.ops {
			es = append(es, entry{o.At, opStyle.Render("op "), []string{opStyle.Render(o.ID) + " " + o.Desc + " " + dimStyle.Render(o.Ago)}})
		}
	}
	// stable: a command and the op it made can share a timestamp; command first
	sort.SliceStable(es, func(i, j int) bool { return es[i].at.Before(es[j].at) })
	var out []string
	for _, e := range es {
		for i, l := range e.lines {
			if m.logTab == tabAll {
				if i == 0 {
					l = e.tag + " " + l
				} else {
					l = "    " + l
				}
			}
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		out = []string{dimStyle.Render("commands lazyjj runs show here")}
	}
	return out
}

func (m model) footer() string {
	switch {
	case m.prompting:
		return m.input.View()
	case m.confirming != "":
		return bmStyle.Render(m.confirming)
	case m.status != "":
		return errStyle.Render(ansi.Truncate(strings.ReplaceAll(m.status, "\n", " "), m.w, "…"))
	}
	return optStyle.Render(ansi.Truncate(hints[m.focus]+"  │  "+global, m.w, "…"))
}

// rows renders panel p's list, scrolled so the cursor stays visible.
// rows renders panel p's whole list and the offset that keeps the cursor
// visible in h lines.
func (m model) rows(p, w, h int) ([]string, int) {
	var rs []string
	switch p {
	case pFiles:
		for _, f := range m.files {
			rs = append(rs, bmStyle.Render(f.Status)+" "+f.Path)
		}
	case pBookmarks:
		for _, b := range m.bookmarks {
			rs = append(rs, bmStyle.Render(b.Name)+" "+dimStyle.Render(b.Target))
		}
	case pChanges:
		rs = m.changeRows
	}
	// cur is the highlighted line; for the graph that is the change's row
	cur := m.cursor[p]
	wcRow := -1 // the working copy's line, shaded so you can see where @ is
	if p == pChanges {
		if cur < len(m.items) {
			cur = m.items[cur].row
		}
		for _, it := range m.items {
			if it.file < 0 && m.changes[it.change].WorkingCopy {
				wcRow = it.row
			}
		}
	}
	off := max(0, cur-h+1)
	var out []string
	for i, line := range rs {
		line = ansi.Truncate(line, w, "…")
		var style *lipgloss.Style
		switch {
		case i == cur && p == m.focus:
			style = &selFocus
		case i == wcRow:
			style = &wcStyle
		case i == cur:
			style = &selBlur
		}
		if style != nil {
			// strip inner colors so the highlight reads as one bar
			line = style.Render(padRight(ansi.Strip(line), w))
		}
		out = append(out, line)
	}
	return out, off
}

// box draws a bordered panel of exactly h lines, each w cells wide, showing
// content from line off. When content overflows, the right border shows a
// scroll thumb, like lazygit.
func box(title string, content []string, off, w, h int, focused bool) []string {
	st := inactive
	if focused {
		st = active
	}
	iw := w - 2
	top := "─ " + title + " "
	top = ansi.Truncate(top, iw, "") + strings.Repeat("─", max(0, iw-ansi.StringWidth(top)))
	out := []string{st.Render("╭" + top + "╮")}
	ih := h - 2
	thumbTop, thumbEnd := scrollThumb(len(content), off, ih)
	for i := 0; i < ih; i++ {
		line := ""
		if off+i < len(content) {
			line = ansi.Truncate(strings.ReplaceAll(content[off+i], "\t", "    "), iw, "")
		}
		right := "│"
		if i >= thumbTop && i < thumbEnd {
			right = "▐"
		}
		out = append(out, st.Render("│")+padRight(line, iw)+st.Render(right))
	}
	return append(out, st.Render("╰"+strings.Repeat("─", iw)+"╯"))
}

// shellJoin formats args as you would type them, quoting where needed.
func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a
		if a == "" || strings.ContainsAny(a, " \t\"'$|&;<>()*?`\\") {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(out, " ")
}

// scrollThumb gives the rows [top, end) of a scrollbar thumb for total lines
// viewed h at a time from off; empty when everything fits.
func scrollThumb(total, off, h int) (top, end int) {
	if total <= h || h <= 0 {
		return 0, 0
	}
	size := max(1, h*h/total)
	top = min(h-size, off*(h-size)/max(1, total-h))
	return top, top + size
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
