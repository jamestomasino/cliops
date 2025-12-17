package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"github.com/hinshun/vt10x"
)

type orientation int

const (
	orientHorizontal orientation = iota // side-by-side (split -h / tmux |)
	orientVertical                      // stacked (split -v / tmux -)
)

type nodeKind int

const (
	kindPane nodeKind = iota
	kindSplit
)

type rect struct {
	x int
	y int
	w int
	h int
}

const (
	attrReverse = 1 << iota
	attrUnderline
	attrBold
	attrGfx
	attrItalic
	attrBlink
	attrWrap
)

type pane struct {
	id       string
	title    string
	viewport viewport.Model
	content  string
	cmd      *exec.Cmd
	ptmx     *os.File
	closed   bool
	width    int
	height   int
	term     vt10x.Terminal
}

type paneOutputMsg struct {
	id   string
	data string
}

type paneClosedMsg struct {
	id  string
	err error
}

type node struct {
	kind        nodeKind
	pane        *pane
	orientation orientation
	ratio       float64
	a           *node
	b           *node
}

type theme struct {
	frame       lipgloss.Style
	pane        lipgloss.Style
	paneFocus   lipgloss.Style
	status      lipgloss.Style
	statusKey   lipgloss.Style
	statusValue lipgloss.Style
	title       lipgloss.Style
}

func defaultTheme() theme {
	basePane := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#c6f3ff")).
		Background(lipgloss.Color("#050c14")).
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("#133043")).
		Padding(0, 1)

	return theme{
		frame: lipgloss.NewStyle(), // no outer frame to avoid clipping on small viewports
		pane:  basePane.Copy(),
		paneFocus: basePane.Copy().
			Border(lipgloss.ThickBorder()).
			BorderForeground(lipgloss.Color("#9cf277")),
		status: lipgloss.NewStyle().
			Background(lipgloss.Color("#040d18")).
			Foreground(lipgloss.Color("#a6e7ff")).
			Padding(0, 1).
			Height(1),
		statusKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7df7d0")),
		statusValue: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f0c674")),
		title: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7ad7ff")).
			Bold(true),
	}
}

type model struct {
	sessions       []*session
	activeSession  int
	waitingPrefix  bool
	width          int
	height         int
	theme          theme
	ready          bool
	paneCounter    int
	windowCounter  int
	sessionCounter int
	paneIndex      map[string]*window
	startupCmds    []tea.Cmd
	cfg            Config
	effects        effects
}

func newModel() *model {
	t := defaultTheme()
	cfg := defaultConfig()
	m := &model{
		theme:          t,
		paneCounter:    1,
		windowCounter:  1,
		sessionCounter: 1,
		paneIndex:      make(map[string]*window),
		cfg:            cfg,
		effects:        newEffects(cfg.Animations),
	}

	w, cmds := m.newWindow("main")
	sess := &session{
		id:      "session-1",
		name:    "session-alpha",
		windows: []*window{w},
		active:  0,
	}

	m.sessions = []*session{sess}
	m.activeSession = 0
	m.startupCmds = cmds
	m.sessionCounter++

	return m
}

func (m *model) currentSession() *session {
	if len(m.sessions) == 0 || m.activeSession < 0 || m.activeSession >= len(m.sessions) {
		return nil
	}
	return m.sessions[m.activeSession]
}

func (m *model) currentWindow() *window {
	s := m.currentSession()
	if s == nil || len(s.windows) == 0 || s.active < 0 || s.active >= len(s.windows) {
		return nil
	}
	return s.windows[s.active]
}

func (m *model) newWindow(title string) (*window, []tea.Cmd) {
	id := fmt.Sprintf("win-%d", m.windowCounter)
	m.windowCounter++

	paneID := m.nextPaneID()
	p, readCmd := newPane(paneID, title+"."+paneID)
	root := &node{kind: kindPane, pane: p}

	w := &window{
		id:            id,
		title:         title,
		root:          root,
		layout:        make(map[string]rect),
		focusedPaneID: p.id,
		paneCounter:   1,
	}

	m.registerPane(w, p)

	cmds := []tea.Cmd{}
	if readCmd != nil {
		cmds = append(cmds, readCmd)
	}
	return w, cmds
}

func (m *model) newSession() (*session, []tea.Cmd) {
	id := fmt.Sprintf("session-%d", m.sessionCounter)
	name := id
	m.sessionCounter++
	win, cmds := m.newWindow("main")
	s := &session{
		id:      id,
		name:    name,
		windows: []*window{win},
		active:  0,
	}
	return s, cmds
}

func (m *model) registerPane(w *window, p *pane) {
	if m.paneIndex == nil {
		m.paneIndex = make(map[string]*window)
	}
	m.paneIndex[p.id] = w
}

func (m *model) unregisterPane(id string) {
	delete(m.paneIndex, id)
}

func newPane(id, title string) (*pane, tea.Cmd) {
	vp := viewport.New(0, 0)
	p := &pane{
		id:       id,
		title:    title,
		viewport: vp,
	}
	p.setContent(defaultPaneContent(id))
	readCmd := p.launchShell()
	return p, readCmd
}

func defaultPaneContent(id string) string {
	lines := []string{
		"cliops proto console",
		"pane #" + id,
		"",
		"Controls (leader is `):",
		"  ` |     split side-by-side",
		"  ` -     split stacked",
		"  ` h/j/k/l   move focus",
		"  ` H/J/K/L   resize 5%",
		"  ` c     new window",
		"  ` W     close window",
		"  ` S     new session",
		"  ` x     close pane",
		"  ` q     quit cliops",
		"  ``      literal ` (pass through)",
		"",
		"Shell is live; next: window/session switching and widgets.",
	}
	return strings.Join(lines, "\n")
}

func (p *pane) setContent(text string) {
	p.content = text
	p.applyContent()
}

func (p *pane) append(text string) {
	p.content += text
	p.applyContent()
}

func (p *pane) applyContent() {
	if p.width > 0 {
		p.viewport.Width = p.width
	}
	if p.height > 0 {
		p.viewport.Height = p.height
	}

	if p.term != nil {
		p.viewport.SetContent(p.renderTerminal())
	} else if p.width > 0 {
		p.viewport.SetContent(ansi.Wrap(p.content, p.width, ""))
	} else {
		p.viewport.SetContent(p.content)
	}
	p.viewport.GotoBottom()
}

func (p *pane) launchShell() tea.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		p.setContent("failed to start shell: " + err.Error())
		return nil
	}
	p.cmd = cmd
	p.ptmx = ptmx
	p.term = vt10x.New(vt10x.WithWriter(ptmx))
	if p.width > 0 && p.height > 0 {
		p.term.Resize(p.width, p.height)
	}
	return readPaneOutput(p)
}

func (p *pane) resizePTY(cols, rows int) {
	if p.ptmx == nil || cols < 1 || rows < 1 {
		return
	}
	p.width = cols
	p.height = rows
	_ = pty.Setsize(p.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if p.term != nil {
		p.term.Resize(cols, rows)
		p.viewport.SetContent(p.renderTerminal())
	}
}

func (p *pane) close() {
	if p.ptmx != nil {
		_ = p.ptmx.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_, _ = p.cmd.Process.Wait()
	}
	p.closed = true
}

func (p *pane) renderTerminal() string {
	if p.term == nil {
		return p.content
	}
	cols, rows := p.term.Size()
	maxRows := rows
	if p.height > 0 && p.height < maxRows {
		maxRows = p.height
	}

	var b strings.Builder
	reset := "\x1b[0m"
	prevFG, prevBG := vt10x.DefaultFG, vt10x.DefaultBG
	var prevMode int16

	startRow := 0
	if rows > maxRows {
		startRow = rows - maxRows
	}

	for y := startRow; y < rows && y-startRow < maxRows; y++ {
		prevFG, prevBG = vt10x.DefaultFG, vt10x.DefaultBG
		prevMode = 0
		for x := 0; x < cols; x++ {
			g := p.term.Cell(x, y)
			if g.FG != prevFG || g.BG != prevBG || g.Mode != prevMode {
				b.WriteString(sgrForGlyph(g, prevFG, prevBG, prevMode))
				prevFG, prevBG, prevMode = g.FG, g.BG, g.Mode
			}
			if g.Char == 0 {
				b.WriteRune(' ')
			} else {
				b.WriteRune(g.Char)
			}
		}
		b.WriteString(reset)
		if y != rows-1 {
			b.WriteRune('\n')
		}
	}

	return b.String()
}

func sgrForGlyph(g vt10x.Glyph, prevFG, prevBG vt10x.Color, prevMode int16) string {
	var codes []string

	// reset when style changes from previous defaults
	if g.Mode != prevMode && g.Mode == 0 && (prevMode != 0) {
		codes = append(codes, "0")
		prevFG, prevBG = vt10x.DefaultFG, vt10x.DefaultBG
	}

	if g.Mode != prevMode {
		if g.Mode&attrBold != 0 {
			codes = append(codes, "1")
		}
		if g.Mode&attrUnderline != 0 {
			codes = append(codes, "4")
		}
		if g.Mode&attrItalic != 0 {
			codes = append(codes, "3")
		}
		if g.Mode&attrReverse != 0 {
			codes = append(codes, "7")
		}
		if g.Mode&attrBlink != 0 {
			codes = append(codes, "5")
		}
	}

	if g.FG != prevFG {
		codes = append(codes, fgCode(g.FG))
	}
	if g.BG != prevBG {
		codes = append(codes, bgCode(g.BG))
	}

	if len(codes) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(codes, ";") + "m"
}

func fgCode(c vt10x.Color) string {
	if c == vt10x.DefaultFG {
		return "39"
	}
	if c.ANSI() {
		return fmt.Sprintf("3%d", c)
	}
	return fmt.Sprintf("38;5;%d", c)
}

func bgCode(c vt10x.Color) string {
	if c == vt10x.DefaultBG {
		return "49"
	}
	if c.ANSI() {
		return fmt.Sprintf("4%d", c)
	}
	return fmt.Sprintf("48;5;%d", c)
}

var csiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func readPaneOutput(p *pane) tea.Cmd {
	if p == nil || p.ptmx == nil {
		return nil
	}
	return func() tea.Msg {
		buf := make([]byte, 4096)
		n, err := p.ptmx.Read(buf)
		if n > 0 {
			if p.term != nil {
				_, _ = p.term.Write(buf[:n])
				return paneOutputMsg{id: p.id, data: ""}
			}
			return paneOutputMsg{id: p.id, data: string(buf[:n])}
		}
		return paneClosedMsg{id: p.id, err: err}
	}
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.EnterAltScreen}
	cmds = append(cmds, m.startupCmds...)
	return tea.Batch(cmds...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		key := msg.String()
		if m.waitingPrefix {
			m.waitingPrefix = false
			cmd := m.handlePrefixKey(key)
			m.effects.pulseStatus()
			return m, cmd
		}

		if key == m.cfg.Leader {
			m.waitingPrefix = true
			m.effects.pulseStatus()
			return m, nil
		}
		if m.sendKeyToPane(msg) {
			return m, nil
		}
	case tea.WindowSizeMsg:
		m.ready = true
		m.width = msg.Width
		m.height = msg.Height
		m.reflow()
	case paneOutputMsg:
		if p := m.getPane(msg.id); p != nil {
			p.applyContent()
			return m, readPaneOutput(p)
		}
	case paneClosedMsg:
		if p := m.getPane(msg.id); p != nil && !p.closed {
			p.closed = true
			p.append("\n[process exited]")
			if msg.err != nil && msg.err != os.ErrClosed {
				p.append("\n" + msg.err.Error())
			}
		}
	}

	return m, nil
}

func (m *model) View() string {
	m.effects.update()
	if !m.ready {
		return "booting retro-future shell..."
	}

	bodyWidth, bodyHeight, _ := m.bodySize()
	if bodyWidth <= 0 || bodyHeight <= 0 {
		return "waiting for space..."
	}

	w := m.currentWindow()
	if w == nil {
		return "no window"
	}

	mainView := renderNode(w.root, w.layout, w.focusedPaneID, m.theme, &m.effects)
	status := m.statusView(bodyWidth)
	body := lipgloss.JoinVertical(lipgloss.Left, mainView, status)
	return m.theme.frame.Render(body)
}

func (m *model) statusView(width int) string {
	mode := "browse"
	if m.waitingPrefix {
		mode = "prefix"
	}

	s := m.currentSession()
	w := m.currentWindow()
	sessionName := ""
	windowTitle := ""
	focusedPane := ""
	if s != nil {
		sessionName = s.name
	}
	if w != nil {
		windowTitle = w.title
		focusedPane = w.focusedPaneID
	}

	segments := []string{
		m.theme.statusKey.Render("session") + ":" + m.theme.statusValue.Render(sessionName),
		m.theme.statusKey.Render("window") + ":" + m.theme.statusValue.Render(windowTitle),
		m.theme.statusKey.Render("pane") + ":" + m.theme.statusValue.Render(focusedPane),
		m.theme.statusKey.Render("mode") + ":" + m.theme.statusValue.Render(mode),
	}
	style := m.effects.statusStyle(m.theme.status)
	style = style.Width(width)
	return style.Render(strings.Join(segments, "  "))
}

func (m *model) handlePrefixKey(key string) tea.Cmd {
	switch key {
	case "|":
		return m.splitFocused(orientHorizontal)
	case "-":
		return m.splitFocused(orientVertical)
	case "c":
		return m.createWindow()
	case "W":
		m.killWindow()
	case "S":
		return m.createSession()
	case "h", "j", "k", "l":
		m.moveFocus(key)
	case "H", "J", "K", "L":
		m.resizeFocused(key)
	case "x":
		m.killFocused()
	case "q":
		return tea.Quit
	case "`":
		m.sendLiteralLeader()
	}
	return nil
}

func (m *model) focusedPane() *pane {
	w := m.currentWindow()
	if w == nil {
		return nil
	}
	return m.getPane(w.focusedPaneID)
}

func (m *model) getPane(id string) *pane {
	w := m.paneIndex[id]
	if w == nil {
		return nil
	}
	target := findNode(w.root, id)
	if target == nil || target.kind != kindPane {
		return nil
	}
	return target.pane
}

func (m *model) nextPaneID() string {
	m.paneCounter++
	return strconv.Itoa(m.paneCounter)
}

func (m *model) createWindow() tea.Cmd {
	s := m.currentSession()
	if s == nil {
		return nil
	}
	title := fmt.Sprintf("win-%d", m.windowCounter)
	w, cmds := m.newWindow(title)
	s.windows = append(s.windows, w)
	s.active = len(s.windows) - 1
	m.effects.pulseFocus()
	m.reflow()
	return tea.Batch(cmds...)
}

func (m *model) killWindow() {
	s := m.currentSession()
	if s == nil || len(s.windows) <= 1 {
		return
	}
	w := m.currentWindow()
	if w == nil {
		return
	}
	for _, p := range collectPanes(w.root) {
		p.close()
		m.unregisterPane(p.id)
	}
	// remove window
	idx := s.active
	s.windows = append(s.windows[:idx], s.windows[idx+1:]...)
	if idx >= len(s.windows) {
		idx = len(s.windows) - 1
	}
	s.active = idx
	m.effects.pulseFocus()
	m.reflow()
}

func (m *model) createSession() tea.Cmd {
	s, cmds := m.newSession()
	m.sessions = append(m.sessions, s)
	m.activeSession = len(m.sessions) - 1
	m.effects.pulseFocus()
	m.reflow()
	return tea.Batch(cmds...)
}

func (m *model) splitFocused(o orientation) tea.Cmd {
	w := m.currentWindow()
	if w == nil {
		return nil
	}
	target := findNode(w.root, w.focusedPaneID)
	if target == nil || target.kind != kindPane {
		return nil
	}

	existingPane := target.pane
	newPane, readCmd := newPane(m.nextPaneID(), "cliops p"+target.pane.id)

	target.kind = kindSplit
	target.pane = nil
	target.orientation = o
	target.ratio = 0.5
	target.a = &node{kind: kindPane, pane: existingPane}
	target.b = &node{kind: kindPane, pane: newPane}

	w.focusedPaneID = newPane.id
	m.effects.pulseFocus()
	m.registerPane(w, newPane)
	m.reflow()
	return readCmd
}

func (m *model) killFocused() {
	w := m.currentWindow()
	if w == nil {
		return
	}
	path, found := findPath(w.root, w.focusedPaneID, nil)
	if !found || len(path) == 1 {
		return // do not delete the last pane
	}

	target := path[len(path)-1]
	if target.kind == kindPane && target.pane != nil {
		target.pane.close()
		m.unregisterPane(target.pane.id)
	}
	parent := path[len(path)-2]

	var sibling *node
	if parent.a == target {
		sibling = parent.b
	} else {
		sibling = parent.a
	}

	*parent = *sibling

	if parent.kind == kindPane && parent.pane != nil {
		w.focusedPaneID = parent.pane.id
	} else {
		// find any pane to focus
		if panes := collectPanes(w.root); len(panes) > 0 {
			w.focusedPaneID = panes[0].id
		}
	}
	m.effects.pulseFocus()
	m.reflow()
}

func (m *model) sendKeyToPane(msg tea.KeyMsg) bool {
	p := m.focusedPane()
	if p == nil || p.ptmx == nil {
		return false
	}
	data := keyToBytes(msg)
	if len(data) == 0 {
		return false
	}
	_, _ = p.ptmx.Write(data)
	return true
}

func (m *model) sendLiteralLeader() {
	p := m.focusedPane()
	if p == nil || p.ptmx == nil {
		return
	}
	_, _ = p.ptmx.Write([]byte(m.cfg.Leader))
}

func (m *model) moveFocus(dir string) {
	w := m.currentWindow()
	if w == nil || w.layout == nil {
		return
	}
	currentRect, ok := w.layout[w.focusedPaneID]
	if !ok {
		return
	}

	var bestID string
	bestDistance := math.MaxFloat64

	for id, r := range w.layout {
		if id == w.focusedPaneID {
			continue
		}
		if !isCandidate(dir, currentRect, r) {
			continue
		}
		cx, cy := center(currentRect)
		rx, ry := center(r)
		d := distanceSquared(cx, cy, rx, ry)
		if d < bestDistance {
			bestDistance = d
			bestID = id
		}
	}

	if bestID != "" {
		if w.focusedPaneID != bestID {
			w.focusedPaneID = bestID
			m.effects.pulseFocus()
		}
	}
}

func (m *model) resizeFocused(dir string) {
	w := m.currentWindow()
	if w == nil {
		return
	}
	path, found := findPath(w.root, w.focusedPaneID, nil)
	if !found {
		return
	}

	for i := len(path) - 2; i >= 0; i-- {
		n := path[i]
		if n.kind != kindSplit {
			continue
		}
		if (dir == "H" || dir == "L") && n.orientation != orientHorizontal {
			continue
		}
		if (dir == "J" || dir == "K") && n.orientation != orientVertical {
			continue
		}

		step := 0.05
		if dir == "H" || dir == "K" {
			n.ratio -= step
		} else {
			n.ratio += step
		}
		if n.ratio < 0.2 {
			n.ratio = 0.2
		}
		if n.ratio > 0.8 {
			n.ratio = 0.8
		}
		m.reflow()
		return
	}
}

func (m *model) reflow() {
	if !m.ready {
		return
	}
	w := m.currentWindow()
	if w == nil {
		return
	}
	bodyW, bodyH, _ := m.bodySize()
	if bodyW < 1 || bodyH < 1 {
		return
	}
	layout := make(map[string]rect)
	layoutNode(w.root, 0, 0, bodyW, bodyH, layout)
	w.layout = layout

	panes := collectPanes(w.root)
	for _, p := range panes {
		if dims, ok := layout[p.id]; ok {
			style := m.theme.pane
			if p.id == w.focusedPaneID {
				style = m.theme.paneFocus
			}
			frameW, frameH := style.GetFrameSize()
			contentW := maxZero(dims.w - frameW)
			contentH := maxZero(dims.h - frameH)
			p.width = contentW
			p.height = contentH
			p.applyContent()
			p.resizePTY(contentW, contentH)
		}
	}
}

func (m *model) bodySize() (int, int, int) {
	frameW, frameH := m.theme.frame.GetFrameSize()
	bodyWidth := m.width - frameW
	statusHeight := 1 // status bar fixed to 1 line
	w := bodyWidth
	h := m.height - frameH - statusHeight
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return w, h, statusHeight
}

func findNode(n *node, paneID string) *node {
	if n == nil {
		return nil
	}
	if n.kind == kindPane && n.pane != nil && n.pane.id == paneID {
		return n
	}
	if n.kind == kindSplit {
		if found := findNode(n.a, paneID); found != nil {
			return found
		}
		if found := findNode(n.b, paneID); found != nil {
			return found
		}
	}
	return nil
}

func findPath(n *node, paneID string, path []*node) ([]*node, bool) {
	if n == nil {
		return nil, false
	}
	path = append(path, n)
	if n.kind == kindPane && n.pane != nil && n.pane.id == paneID {
		return path, true
	}
	if n.kind == kindSplit {
		if p, ok := findPath(n.a, paneID, path); ok {
			return p, true
		}
		if p, ok := findPath(n.b, paneID, path); ok {
			return p, true
		}
	}
	return nil, false
}

func collectPanes(n *node) []*pane {
	if n == nil {
		return nil
	}
	if n.kind == kindPane && n.pane != nil {
		return []*pane{n.pane}
	}
	var panes []*pane
	panes = append(panes, collectPanes(n.a)...)
	panes = append(panes, collectPanes(n.b)...)
	return panes
}

func layoutNode(n *node, x, y, w, h int, layout map[string]rect) {
	if n == nil {
		return
	}
	if n.kind == kindPane && n.pane != nil {
		layout[n.pane.id] = rect{x: x, y: y, w: w, h: h}
		return
	}

	if n.kind == kindSplit {
		switch n.orientation {
		case orientHorizontal:
			leftW := int(math.Round(float64(w) * n.ratio))
			if leftW < 1 {
				leftW = 1
			}
			rightW := w - leftW
			if rightW < 0 {
				rightW = 0
			}
			layoutNode(n.a, x, y, leftW, h, layout)
			layoutNode(n.b, x+leftW, y, rightW, h, layout)
		case orientVertical:
			topH := int(math.Round(float64(h) * n.ratio))
			if topH < 1 {
				topH = 1
			}
			botH := h - topH
			if botH < 0 {
				botH = 0
			}
			layoutNode(n.a, x, y, w, topH, layout)
			layoutNode(n.b, x, y+topH, w, botH, layout)
		}
	}
}

func keyToBytes(msg tea.KeyMsg) []byte {
	if len(msg.Runes) > 0 {
		return []byte(string(msg.Runes))
	}
	switch msg.Type {
	case tea.KeySpace:
		return []byte(" ")
	case tea.KeyEnter:
		return []byte("\r")
	case tea.KeyTab:
		return []byte("\t")
	case tea.KeyBackspace:
		return []byte{0x7f}
	case tea.KeyCtrlC:
		return []byte{0x03}
	case tea.KeyCtrlD:
		return []byte{0x04}
	case tea.KeyCtrlZ:
		return []byte{0x1a}
	case tea.KeyUp:
		return []byte("\x1b[A")
	case tea.KeyDown:
		return []byte("\x1b[B")
	case tea.KeyRight:
		return []byte("\x1b[C")
	case tea.KeyLeft:
		return []byte("\x1b[D")
	case tea.KeyEsc:
		return []byte{0x1b}
	case tea.KeyPgUp:
		return []byte("\x1b[5~")
	case tea.KeyPgDown:
		return []byte("\x1b[6~")
	case tea.KeyHome:
		return []byte("\x1b[H")
	case tea.KeyEnd:
		return []byte("\x1b[F")
	default:
		return nil
	}
}

func maxZero(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

func renderNode(n *node, layout map[string]rect, focusID string, t theme, fx *effects) string {
	if n == nil {
		return ""
	}

	if n.kind == kindPane && n.pane != nil {
		dims := layout[n.pane.id]
		view := n.pane.viewport.View()
		style := t.pane
		if n.pane.id == focusID {
			style = t.paneFocus
		}
		// Apply subtle focus pulse.
		if fx != nil && n.pane.id == focusID {
			style = fx.focusStyle(style)
		}
		frameW, frameH := style.GetFrameSize()
		contentW := maxZero(dims.w - frameW)
		contentH := maxZero(dims.h - frameH)
		style = style.Width(contentW).Height(contentH)
		// viewport.View already trims to width/height; style wraps borders.
		return style.Render(view)
	}

	if n.kind == kindSplit {
		left := renderNode(n.a, layout, focusID, t, fx)
		right := renderNode(n.b, layout, focusID, t, fx)
		if n.orientation == orientHorizontal {
			return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
		}
		return lipgloss.JoinVertical(lipgloss.Left, left, right)
	}

	return ""
}

func center(r rect) (float64, float64) {
	return float64(r.x) + float64(r.w)/2, float64(r.y) + float64(r.h)/2
}

func distanceSquared(aX, aY float64, bX, bY float64) float64 {
	dx := aX - bX
	dy := aY - bY
	return dx*dx + dy*dy
}

func isCandidate(dir string, current rect, candidate rect) bool {
	switch dir {
	case "h":
		return candidate.x+candidate.w <= current.x && overlapsVert(current, candidate)
	case "l":
		return current.x+current.w <= candidate.x && overlapsVert(current, candidate)
	case "k":
		return candidate.y+candidate.h <= current.y && overlapsHoriz(current, candidate)
	case "j":
		return current.y+current.h <= candidate.y && overlapsHoriz(current, candidate)
	default:
		return false
	}
}

func overlapsVert(a, b rect) bool {
	return b.y < a.y+a.h && a.y < b.y+b.h
}

func overlapsHoriz(a, b rect) bool {
	return b.x < a.x+a.w && a.x < b.x+b.w
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("error:", err)
	}
}
