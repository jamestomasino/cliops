package main

import tea "github.com/charmbracelet/bubbletea"

type session struct {
	id      string
	name    string
	windows []*window
	active  int
}

type window struct {
	id            string
	title         string
	root          *node
	layout        map[string]rect
	focusedPaneID string
	paneCounter   int
	startupCmds   []tea.Cmd
}
