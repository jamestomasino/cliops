package main

import (
	"fmt"

	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/lipgloss"
)

type effects struct {
	enabled      bool
	statusSpring harmonica.Spring
	statusPos    float64
	statusVel    float64
	focusSpring  harmonica.Spring
	focusPos     float64
	focusVel     float64
}

func newEffects(enabled bool) effects {
	return effects{
		enabled:      enabled,
		statusSpring: harmonica.NewSpring(harmonica.FPS(60), 6.0, 0.4),
		focusSpring:  harmonica.NewSpring(harmonica.FPS(60), 5.0, 0.35),
	}
}

func (e *effects) pulseStatus() {
	if !e.enabled {
		return
	}
	e.statusPos = 1
	e.statusVel = 0
}

func (e *effects) pulseFocus() {
	if !e.enabled {
		return
	}
	e.focusPos = 1
	e.focusVel = 0
}

func (e *effects) update() {
	if !e.enabled {
		return
	}
	e.statusPos, e.statusVel = e.statusSpring.Update(e.statusPos, e.statusVel, 0)
	e.focusPos, e.focusVel = e.focusSpring.Update(e.focusPos, e.focusVel, 0)
}

func (e *effects) statusStyle(base lipgloss.Style) lipgloss.Style {
	if !e.enabled {
		return base
	}
	// Subtle pulse via background tint shift.
	intensity := clamp01(e.statusPos)
	bg := blendHex("#040d18", "#0b1c30", intensity)
	fg := blendHex("#a6e7ff", "#c0f5ff", intensity)
	return base.Background(lipgloss.Color(bg)).Foreground(lipgloss.Color(fg))
}

func (e *effects) focusStyle(base lipgloss.Style) lipgloss.Style {
	if !e.enabled {
		return base
	}
	intensity := clamp01(e.focusPos)
	border := blendHex("#9cf277", "#befa9b", intensity)
	return base.BorderForeground(lipgloss.Color(border))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// blendHex does a simple linear blend between two hex colors (without alpha).
func blendHex(from, to string, t float64) string {
	f := clamp01(t)
	fr, fg, fb := hexToRGB(from)
	tr, tg, tb := hexToRGB(to)
	r := uint8(float64(fr) + (float64(tr)-float64(fr))*f)
	g := uint8(float64(fg) + (float64(tg)-float64(fg))*f)
	b := uint8(float64(fb) + (float64(tb)-float64(fb))*f)
	return rgbToHex(r, g, b)
}

func hexToRGB(hex string) (r, g, b uint8) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0
	}
	var rr, gg, bb int
	_, _ = fmt.Sscanf(hex, "#%02x%02x%02x", &rr, &gg, &bb)
	return uint8(rr), uint8(gg), uint8(bb)
}

func rgbToHex(r, g, b uint8) string {
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}
