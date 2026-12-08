// Package view draws Wisp. It reads a session and renders it with MyGo's native
// UI; the heavy panels (timeline, mixer, piano roll) paint themselves.
package view

import (
	"github.com/egoist/mygo/ui"
)

// Wisp's palette: near-black, cool panels, cyan and violet accents.
var (
	colBg      = ui.Hex("#080a0f")
	colPanel   = ui.Hex("#0f131b")
	colPanel2  = ui.Hex("#141a24")
	colPanel3  = ui.Hex("#1a2130")
	colLine    = ui.Hex("#232b3b")
	colLine2   = ui.Hex("#2f3a4f")
	colText    = ui.Hex("#e8ecf6")
	colMuted   = ui.Hex("#8c95ab")
	colFaint   = ui.Hex("#5b6479")
	colAccent  = ui.Hex("#5eead4")
	colAccent2 = ui.Hex("#a78bfa")
	colWarn    = ui.Hex("#fbbf24")
	colDanger  = ui.Hex("#fb7185")
	colOK      = ui.Hex("#34d399")
	colPlay    = ui.Hex("#5eead4")
)

func withAlpha(c ui.Color, a float32) ui.Color { return c.Alpha(a) }

func theme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = colBg
	t.Surface = colPanel
	t.SurfaceHover = colPanel2
	t.SurfacePressed = colPanel3
	t.Border = colLine
	t.Text = colText
	t.TextMuted = colMuted
	t.Accent = colAccent
	t.AccentHover = ui.Hex("#7ff3e0")
	t.AccentPressed = ui.Hex("#3fd4bd")
	t.AccentText = ui.Hex("#04120f")
	t.Selection = withAlpha(colAccent, 0.22)
	t.Focus = colAccent
	t.Danger = colDanger
	t.Warning = colWarn
	t.Success = colOK
	t.Scrollbar = colLine2
	t.Radius = 9
	t.Spacing = 8
	t.FontSize = 13
	t.Dark = true
	return t
}

// drawText is a thin wrapper for self-painted text at element-local coordinates.
func drawText(p *ui.Painter, x, y float32, s string, size float32, c ui.Color) {
	p.Text(x, y, s, size, c)
}

// textWidth estimates the rendered width; MeasureText needs spans, which is
// heavier than a label needs.
func textWidth(s string, size float32) float32 {
	w := float32(0)
	for _, r := range s {
		switch {
		case r < 128:
			w += size * 0.56
		default:
			w += size
		}
	}
	return w
}
