package main

import (
	"fmt"
	"os"
	"strings"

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
	titles   = [nPanels]string{"[1] Working copy", "[2] Bookmarks", "[3] Changes"}
	hints    = [nPanels]string{"c: commit  d: discard file", "space: new on bookmark  d: delete", "space: edit  n: new  d: describe  a: abandon  s: squash  b: bookmark"}
	global   = "tab: panel  r: refresh  u: undo  f: fetch  P: push  ^d/^u: scroll diff  q: quit"
	active   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	inactive = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selFocus = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("15"))
	selBlur  = lipgloss.NewStyle().Background(lipgloss.Color("236"))
	errStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	idStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	bmStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	dimStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

type refreshMsg struct {
	files     []File
	bookmarks []Bookmark
	changes   []Change
	err       error
}
type previewMsg struct{ key, text string }
type doneMsg struct{ err error }

type model struct {
	w, h      int
	focus     int
	cursor    [nPanels]int
	files     []File
	bookmarks []Bookmark
	changes   []Change

	preview, previewKey string
	scroll              int
	status              string

	// prompt: text input; confirm: y/n. Both run pending on accept.
	input      textinput.Model
	prompting  bool
	confirming string
	pending    func(string) tea.Cmd
}

func main() {
	if _, err := jj("root"); err != nil {
		fmt.Fprintln(os.Stderr, "lazyjj:", err)
		os.Exit(1)
	}
	ti := textinput.New()
	m := model{focus: pChanges, input: ti}
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (m model) Init() tea.Cmd { return refresh }

func refresh() tea.Msg {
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
	out, err = jj("log", "--no-graph", "-T", logTemplate)
	r.changes = parseLog(out)
	r.err = err
	return r
}

// run executes a mutating jj command, then the model refreshes.
func run(args ...string) tea.Cmd {
	return func() tea.Msg {
		_, err := jj(args...)
		return doneMsg{err}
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
		if i < len(m.changes) {
			return []string{"show", "--color=always", "-r", m.changes[i].ID}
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
	return [nPanels]int{len(m.files), len(m.bookmarks), len(m.changes)}[p]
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
		m.files, m.bookmarks, m.changes = msg.files, msg.bookmarks, msg.changes
		for p := range m.cursor {
			m.cursor[p] = max(0, min(m.cursor[p], m.listLen(p)-1))
		}
		m.previewKey = "" // contents may have changed under the same key
		return m, m.loadPreview()
	case previewMsg:
		if msg.key == m.previewKey {
			m.preview = msg.text
		}
	case doneMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		return m, refresh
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
		return m, refresh
	case "u":
		return m, run("undo")
	case "f":
		m.status = "fetching…"
		return m, run("git", "fetch")
	case "P":
		m.status = "pushing…"
		return m, run("git", "push")
	default:
		return m, m.panelKey(k)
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
		c := m.changes[i]
		switch k {
		case " ", "e", "enter":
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
		left = append(left, box(titles[p], m.rows(p, leftW-2, hs[p]-2), leftW, hs[p], p == m.focus)...)
	}
	main := lines(m.preview)
	main = main[min(m.scroll, max(0, len(main)-1)):]
	right := box("Preview", main, m.w-leftW, body, false)

	var b strings.Builder
	for i := range body {
		b.WriteString(left[i] + right[i] + "\n")
	}
	b.WriteString(m.footer())
	return b.String()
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
	return dimStyle.Render(ansi.Truncate(hints[m.focus]+"  │  "+global, m.w, "…"))
}

// rows renders panel p's list, scrolled so the cursor stays visible.
func (m model) rows(p, w, h int) []string {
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
		for _, c := range m.changes {
			mark := " "
			if c.WorkingCopy {
				mark = "@"
			}
			desc := c.Desc
			if desc == "" {
				desc = dimStyle.Render("(no description)")
			}
			if c.Empty {
				desc = dimStyle.Render("(empty) ") + desc
			}
			bm := ""
			if c.Bookmarks != "" {
				bm = bmStyle.Render(c.Bookmarks) + " "
			}
			rs = append(rs, mark+" "+idStyle.Render(c.ID)+" "+bm+desc)
		}
	}
	cur := m.cursor[p]
	off := max(0, cur-h+1)
	rs = rs[min(off, len(rs)):]
	for i := range rs {
		line := ansi.Truncate(rs[i], w, "…")
		if i+off == cur {
			style := selBlur
			if p == m.focus {
				style = selFocus
			}
			// strip inner colors so the highlight reads as one bar
			line = style.Render(padRight(ansi.Strip(line), w))
		}
		rs[i] = line
	}
	return rs
}

// box draws a bordered panel of exactly h lines, each w cells wide.
func box(title string, content []string, w, h int, focused bool) []string {
	st := inactive
	if focused {
		st = active
	}
	iw := w - 2
	top := "─ " + title + " "
	top = ansi.Truncate(top, iw, "") + strings.Repeat("─", max(0, iw-ansi.StringWidth(top)))
	out := []string{st.Render("╭" + top + "╮")}
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(content) {
			line = ansi.Truncate(strings.ReplaceAll(content[i], "\t", "    "), iw, "")
		}
		out = append(out, st.Render("│")+padRight(line, iw)+st.Render("│"))
	}
	return append(out, st.Render("╰"+strings.Repeat("─", iw)+"╯"))
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
