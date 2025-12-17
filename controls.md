Keybinding baseline derived from ~/.config/tmux/tmux.conf

Leader
- Prefix: backtick (`). Double-tap `` to emit a literal backtick once PTY input is wired.

Session
- Prefix + S: new session.
- (Session switch/keybinds TBD; current behavior focuses the new session.)

Windows
- Prefix + c: new window (start in current pane path if applicable).
- Prefix + W: kill window.
- (Window rename left unbound; could map Prefix + , later.)

Panes
- Prefix + |: split pane horizontally (side-by-side), inherit cwd.
- Prefix + -: split pane vertically (stacked), inherit cwd.
- Prefix + x: kill pane.
- Focus: Prefix + h/j/k/l to move Left/Down/Up/Right.
- Resize: Prefix + H/J/K/L to resize Left/Down/Up/Right by step (tmux uses 5).
- Copy mode: Prefix + Enter (for future scrollback/copy features).
- Quit cliops: Prefix + q.
- Literal backtick: Prefix + ` (double tap leader).

Buffers (optional later)
- Prefix + b: list buffers.
- Prefix + B: delete last buffer.
- Prefix + p: paste top buffer.
- Prefix + P: choose buffer.
