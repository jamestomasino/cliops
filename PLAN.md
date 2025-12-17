Retro-futuristic Charm CLI multiplexer roadmap

Foundation
- Prioritize session/pane lifecycle over perfect tmux parity; skip remote multiplexing initially.
- Target POSIX terminals with UTF-8, true-color/256-color, optional mouse.
- Define retro-futuristic palette, typography suggestions, animations, and UI motifs (scanlines/neon/glow).

Tech Stack
- Charm: bubbletea (TUI), lipgloss (styling), bubbles components; wish only if adding SSH later.
- Process: single bubbletea app managing panes; optional wish embedding later.
- Layout: grid via split tree with flex-like sizing.

Data Model
- Session (id/name/windows), Window (id/title/layout tree), Pane (id/command/PTY/size/focus).
- Layout tree nodes: orientation (H/V) with size ratio; leaves are panes.
- Global state: active session/window/pane, keybind map, theme, status-line data, widget registry.

Interactions
- Sessions: new/rename/switch/list/close.
- Windows: new/rename/switch/move between sessions/close.
- Panes: split H/V, focus cycle, resize ratios, move/swap neighbor, close, send commands.
- Keybindings: tmux-inspired leader defaults; user-configurable; help overlay.

Rendering & Layout
- bubbletea update loop; recompute layout on resize.
- lipgloss theme primitives: borders/glow/scanlines; theme struct.
- Status line: left(session/window/pane), center(mode/help), right(widget hooks).
- Panes render PTY output with scrollback (viewport) and focus highlight.

PTY Integration
- Spawn PTYs per pane; pump I/O between PTY and model.
- Propagate terminal resizes; manage lifecycle and bounded scrollback.

Widgets (Phase 2)
- Widget interface with Render/Tick; placement in status bar or overlay.
- Initial widgets: git status, environment, clock, battery/network stub; retro styling per widget.

Persistence & Config
- Config file (YAML/TOML): leader, keybindings, palette, default shell.
- Optional session persistence: serialize layout tree and pane commands.

Testing
- Unit: layout split/resize invariants, keybinding dispatch, serialization round-trip.
- Integration: fake PTYs for resize/I/O; rendering snapshots if stable.

Milestones
1) Scaffold: minimal Bubble Tea app with single pane and status bar using lipgloss theme.
2) Layout engine: split tree; H/V splits; focus navigation and resize.
3) PTY panes: real shell; propagate resizes; graceful close.
4) Windows/sessions: multi-window per session; session switcher; create/close flow.
5) Keybindings/help: leader commands; on-screen cheat sheet; config overrides.
6) Polish theme: retro styles, borders, scanlines, animations.
7) Widgets v1: git/env/clock in status bar; widget API.
8) Persistence: config file; optional session restore.
9) Extras: pane move/swap, mouse support, remote via wish/SSH.
