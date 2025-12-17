package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/creack/pty"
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

type pane struct {
	id       string
	title    string
	viewport viewport.Model
	content  string
	cmd      *exec.Cmd
	ptmx     *os.File
	closed   bool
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
	root          *node
	focusedPaneID string
	layout        map[string]rect
	waitingPrefix bool
	width         int
	height        int
	theme         theme
	ready         bool
	sessionName   string
	windowTitle   string
	paneCounter   int
	startupCmds   []tea.Cmd
}

func newModel() *model {
	t := defaultTheme()
	initialPane, readCmd := newPane("1", "cliops p1")
	root := &node{
		kind: kindPane,
		pane: initialPane,
	}

	cmds := []tea.Cmd{}
	if readCmd != nil {
		cmds = append(cmds, readCmd)
	}

	return &model{
		root:          root,
		focusedPaneID: initialPane.id,
		theme:         t,
		sessionName:   "session-alpha",
		windowTitle:   "main",
		paneCounter:   1,
		startupCmds:   cmds,
	}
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
		"  ` x     close pane",
		"  ` q     quit cliops",
		"  ``      literal ` (pass through)",
		"",
		"Shell is live; next: sessions/windows, widgets.",
	}
	return strings.Join(lines, "\n")
}

func (p *pane) setContent(text string) {
	p.content = text
	p.viewport.SetContent(text)
}

func (p *pane) append(text string) {
	p.content += text
	p.viewport.SetContent(p.content)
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
	return readPaneOutput(p)
}

func (p *pane) resizePTY(cols, rows int) {
	if p.ptmx == nil || cols < 1 || rows < 1 {
		return
	}
	_ = pty.Setsize(p.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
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

func readPaneOutput(p *pane) tea.Cmd {
	if p == nil || p.ptmx == nil {
		return nil
	}
	return func() tea.Msg {
		buf := make([]byte, 4096)
		n, err := p.ptmx.Read(buf)
		if n > 0 {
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
			return m, cmd
		}

		if key == "`" {
			m.waitingPrefix = true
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
			p.append(msg.data)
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
	if !m.ready {
		return "booting retro-future shell..."
	}

	bodyWidth, bodyHeight, _ := m.bodySize()
	if bodyWidth <= 0 || bodyHeight <= 0 {
		return "waiting for space..."
	}

	mainView := renderNode(m.root, m.layout, m.focusedPaneID, m.theme)
	status := m.statusView(bodyWidth)
	body := lipgloss.JoinVertical(lipgloss.Left, mainView, status)
	return m.theme.frame.Render(body)
}

func (m *model) statusView(width int) string {
	mode := "browse"
	if m.waitingPrefix {
		mode = "prefix"
	}

	segments := []string{
		m.theme.statusKey.Render("session") + ":" + m.theme.statusValue.Render(m.sessionName),
		m.theme.statusKey.Render("window") + ":" + m.theme.statusValue.Render(m.windowTitle),
		m.theme.statusKey.Render("pane") + ":" + m.theme.statusValue.Render(m.focusedPaneID),
		m.theme.statusKey.Render("mode") + ":" + m.theme.statusValue.Render(mode),
	}
	style := m.theme.status
	style = style.Width(width)
	return style.Render(strings.Join(segments, "  "))
}

func (m *model) handlePrefixKey(key string) tea.Cmd {
	switch key {
	case "|":
		return m.splitFocused(orientHorizontal)
	case "-":
		return m.splitFocused(orientVertical)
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
	return m.getPane(m.focusedPaneID)
}

func (m *model) getPane(id string) *pane {
	target := findNode(m.root, id)
	if target == nil || target.kind != kindPane {
		return nil
	}
	return target.pane
}

func (m *model) nextPaneID() string {
	m.paneCounter++
	return strconv.Itoa(m.paneCounter)
}

func (m *model) splitFocused(o orientation) tea.Cmd {
	target := findNode(m.root, m.focusedPaneID)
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

	m.focusedPaneID = newPane.id
	m.reflow()
	return readCmd
}

func (m *model) killFocused() {
	path, found := findPath(m.root, m.focusedPaneID, nil)
	if !found || len(path) == 1 {
		return // do not delete the last pane
	}

	target := path[len(path)-1]
	if target.kind == kindPane && target.pane != nil {
		target.pane.close()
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
		m.focusedPaneID = parent.pane.id
	} else {
		// find any pane to focus
		if panes := collectPanes(m.root); len(panes) > 0 {
			m.focusedPaneID = panes[0].id
		}
	}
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
	_, _ = p.ptmx.Write([]byte("`"))
}

func (m *model) moveFocus(dir string) {
	if m.layout == nil {
		return
	}
	currentRect, ok := m.layout[m.focusedPaneID]
	if !ok {
		return
	}

	var bestID string
	bestDistance := math.MaxFloat64

	for id, r := range m.layout {
		if id == m.focusedPaneID {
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
		m.focusedPaneID = bestID
	}
}

func (m *model) resizeFocused(dir string) {
	path, found := findPath(m.root, m.focusedPaneID, nil)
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
	bodyW, bodyH, _ := m.bodySize()
	if bodyW < 1 || bodyH < 1 {
		return
	}
	layout := make(map[string]rect)
	layoutNode(m.root, 0, 0, bodyW, bodyH, layout)
	m.layout = layout

	panes := collectPanes(m.root)
	for _, p := range panes {
		if dims, ok := layout[p.id]; ok {
			style := m.theme.pane
			if p.id == m.focusedPaneID {
				style = m.theme.paneFocus
			}
			frameW, frameH := style.GetFrameSize()
			contentW := maxZero(dims.w - frameW)
			contentH := maxZero(dims.h - frameH)
			p.viewport.Width = contentW
			p.viewport.Height = contentH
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

func renderNode(n *node, layout map[string]rect, focusID string, t theme) string {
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
		frameW, frameH := style.GetFrameSize()
		contentW := maxZero(dims.w - frameW)
		contentH := maxZero(dims.h - frameH)
		style = style.Width(contentW).Height(contentH)
		return style.Render(view)
	}

	if n.kind == kindSplit {
		left := renderNode(n.a, layout, focusID, t)
		right := renderNode(n.b, layout, focusID, t)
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
