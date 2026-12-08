// Package view draws Wisp. It reads a session and renders it with MyGo's native
// UI; the heavy panels (timeline, mixer, piano roll) paint themselves.
package view

import (
	"github.com/egoist/mygo/ui"
)

// Wisp's palette: the neutral greys and system accents of a Logic-style studio,
// not a neon dashboard. Panels stay quiet so clips, meters and the LCD read
// first.
var (
	colBg      = ui.Hex("#1b1b1b")
	colPanel   = ui.Hex("#232323")
	colPanel2  = ui.Hex("#2b2b2b")
	colPanel3  = ui.Hex("#353535")
	colLine    = ui.Hex("#3d3d3d")
	colLine2   = ui.Hex("#4a4a4a")
	colText    = ui.Hex("#f2f2f2")
	colMuted   = ui.Hex("#a8a8a8")
	colFaint   = ui.Hex("#757575")
	colAccent  = ui.Hex("#0a84ff") // Logic's selection blue
	colAccent2 = ui.Hex("#5e5ce6")
	colWarn    = ui.Hex("#ffd60a")
	colDanger  = ui.Hex("#ff453a")
	colOK      = ui.Hex("#32d74b")
	colPlay    = ui.Hex("#0a84ff")
	colLCD     = ui.Hex("#111111")
	colLCDText = ui.Hex("#7fd1ff")
	colGrid    = ui.Hex("#2e2e2e")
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
	t.AccentHover = ui.Hex("#3d9bff")
	t.AccentPressed = ui.Hex("#0060df")
	t.AccentText = ui.Hex("#ffffff")
	t.Selection = withAlpha(colAccent, 0.28)
	t.Focus = colAccent
	t.Danger = colDanger
	t.Warning = colWarn
	t.Success = colOK
	t.Scrollbar = colLine2
	t.Radius = 6
	t.Spacing = 8
	t.FontSize = 12.5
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
