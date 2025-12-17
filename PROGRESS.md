Current state
- Roadmap in PLAN.md; tmux-derived controls in controls.md; aesthetic references in UI_NOTES.md.
- Bubble Tea app with split-tree panes, windows, and sessions. Leader is backtick: splits (| / -), focus (h/j/k/l), resize (H/J/K/L), kill pane (x), new window (c), kill window (W), new session (S), quit (q), literal backtick (``). Status bar shows session/window/pane/mode.
- Panes are real PTYs with vt10x terminal emulation; colors/styles preserved; ESC forwarded. PTYs resize with layout.
- Theme: restrained retro palette, focus border tint, subtle Harmonica pulses on leader/focus (configurable via Config.Animations).
- Build green: `go build ./...`.

Outstanding issues
- Tall panes can push siblings offscreen; need per-pane scroll handling/clamping so layout height stays bounded.
- Scrollback vs PTY input: PageUp/Down handling to decide between viewport scroll and PTY passthrough.
- Config not persisted; leader static in code.
- No session/window switching bindings yet (only creation/kill).

Planned next steps
1) Fix layout/scroll containment so panes don’t expand parent; consider pane-local scrollback on top of vt10x and clamp rendered height.
2) Add window/session switching bindings and status indicators.
3) Load config (leader, animations, theme) from file; keep defaults.
4) Widget groundwork: status bar hooks for clock/git/env; optional Harmonica reveals.

Notes
- Key files: main.go, config.go, session_window.go, effects.go, controls.md, PLAN.md, UI_NOTES.md.
- New deps: github.com/creack/pty, github.com/hinshun/vt10x, github.com/charmbracelet/harmonica.
