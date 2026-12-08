package view

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/model"
)

func (a *App) mixerView(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		a.mixerToolbar(c)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			el := ui.Box(c).Fill()
			bounds := el.Bounds()
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				a.drawMixer(p, r, false)
			})
			a.mixerInput(el, bounds)
		})
	})
}

func (a *App) mixerToolbar(c *ui.Context) {
	ui.Row(c).FillWidth().Height(44).Background(colPanel).Border(1, colLine).Padding(12, 0).
		Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "MIXER").FontSize(10).TextColor(colFaint).Bold()
		ui.Textf(c, "%d channels + master", len(a.S.Project().Tracks)).FontSize(11).TextColor(colMuted)
		ui.Box(c).Grow(1)
		a.toolButton(c, "ADD BUS", func() {
			t := a.S.AddTrack("Bus", model.TrackBus, "")
			_ = t
		})
	})
}

func (a *App) miniMixer(c *ui.Context) {
	ui.Column(c).FillWidth().Height(190).Background(colPanel).Border(1, colLine).Children(func() {
		ui.Row(c).FillWidth().Height(26).Padding(12, 0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "MIXER").FontSize(9.5).TextColor(colFaint).Bold()
			ui.Text(c, "drag faders · double-click a name to rename").FontSize(9.5).TextColor(colFaint)
			ui.Box(c).Grow(1)
			a.toolButton(c, "OPEN", func() { a.Tab = 1 })
		})
		el := ui.Box(c).FillWidth().Grow(1)
		bounds := el.Bounds()
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			a.drawMiniStripRow(p, r)
		})
		a.mixerInput(el, bounds)
	})
}

// drawMiniStripRow draws the compact strips under the arrangement.
func (a *App) drawMiniStripRow(p *ui.Painter, r ui.Rect) {
	s := a.S
	x := r.X + 12
	w := float32(128)
	for _, t := range s.Project().Tracks {
		if x+w > r.X+r.W-150 {
			break
		}
		a.drawMiniStrip(p, ui.Rect{X: x, Y: r.Y + 6, W: w - 10, H: r.H - 12}, t)
		x += w
	}
	a.drawMiniMaster(p, ui.Rect{X: r.X + r.W - 138, Y: r.Y + 6, W: 126, H: r.H - 12})
}

func (a *App) drawMiniStrip(p *ui.Painter, r ui.Rect, t *model.Track) {
	col := trackColor(t)
	p.Fill(r, colPanel2, 9)
	if a.S.SelTrack == t.ID {
		p.Stroke(r, withAlpha(colAccent, 0.4), 9, 1)
	}
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 3}, col, 2)
	drawText(p, r.X+9, r.Y+8, truncate(t.Name, 11), 10, colText)
	drawText(p, r.X+9, r.Y+22, fmt.Sprintf("%.0f%%", t.Volume*100), 9, colFaint)

	fader := ui.Rect{X: r.X + 9, Y: r.Y + 40, W: r.W - 18, H: 6}
	p.Fill(fader, colPanel3, 3)
	p.Fill(ui.Rect{X: fader.X, Y: fader.Y, W: fader.W * float32(t.Volume/1.5), H: 6}, withAlpha(col, 0.9), 3)

	by := r.Y + r.H - 22
	a.chip(p, ui.Rect{X: r.X + 9, Y: by, W: 20, H: 16}, "M", t.Mute, colWarn)
	a.chip(p, ui.Rect{X: r.X + 33, Y: by, W: 20, H: 16}, "S", t.Solo, colAccent)
	drawText(p, r.X+r.W-10-textWidth(fmt.Sprintf("%d fx", len(t.FX)), 8.5), by+2, fmt.Sprintf("%d fx", len(t.FX)), 8.5, colFaint)
}

func (a *App) drawMiniMaster(p *ui.Painter, r ui.Rect) {
	l, rr := a.S.Engine().Levels()
	p.Fill(r, colPanel3, 9)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 3}, colAccent2, 2)
	drawText(p, r.X+9, r.Y+8, "MASTER", 10, colText)
	for i, v := range []float32{l, rr} {
		y := r.Y + 26 + float32(i)*10
		p.Fill(ui.Rect{X: r.X + 9, Y: y, W: r.W - 18, H: 6}, colPanel, 3)
		w := (r.W - 18) * clamp01(v*1.5)
		p.Fill(ui.Rect{X: r.X + 9, Y: y, W: w, H: 6}, colAccent2, 3)
	}
	drawText(p, r.X+9, r.Y+r.H-16, "stereo out", 8.5, colFaint)
}

func stripWidth(n int) float32 {
	if n <= 0 {
		return 96
	}
	return 96
}

func (a *App) drawMixer(p *ui.Painter, r ui.Rect, mini bool) {
	p.Fill(r, colBg, 0)
	a.drawStripRow(p, r, r.H-20)
}

func (a *App) drawStripRow(p *ui.Painter, r ui.Rect, height float32) {
	s := a.S
	x := r.X + 8
	w := float32(124)
	for _, t := range s.Project().Tracks {
		if x+w > r.X+r.W-150 {
			break
		}
		a.drawChannel(p, ui.Rect{X: x, Y: r.Y + 6, W: w - 8, H: height - 12}, t)
		x += w
	}
	// Master strip pinned at the right.
	mw := float32(128)
	a.drawMasterChannel(p, ui.Rect{X: r.X + r.W - mw - 8, Y: r.Y + 6, W: mw, H: height - 12})
}

func (a *App) drawChannel(p *ui.Painter, r ui.Rect, t *model.Track) {
	col := trackColor(t)
	sel := a.S.SelTrack == t.ID
	p.Fill(r, colPanel2, 12)
	if sel {
		p.Stroke(r, withAlpha(colAccent, 0.45), 12, 1)
	}
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 4}, withAlpha(col, 0.9), 3)
	drawText(p, r.X+10, r.Y+12, truncate(t.Name, 12), 11, colText)
	drawText(p, r.X+10, r.Y+29, instrumentLabel(t), 8.5, colFaint)

	// Pan bar.
	panR := ui.Rect{X: r.X + 10, Y: r.Y + 48, W: r.W - 20, H: 5}
	p.Fill(panR, colPanel3, 3)
	cx := panR.X + panR.W/2 + float32(t.Pan)*panR.W/2
	p.Fill(ui.Rect{X: cx - 2, Y: panR.Y - 2, W: 4, H: 9}, col, 2)
	drawText(p, r.X+10, r.Y+58, "PAN", 8, colFaint)

	// Meter and fader.
	top := r.Y + 88
	bottom := r.Y + r.H - 78
	faderH := bottom - top
	if faderH < 40 {
		faderH = 40
	}
	slot := ui.Rect{X: r.X + r.W/2 - 4, Y: top, W: 8, H: faderH}
	p.Fill(slot, colPanel, 4)
	frac := float32(t.Volume / 1.5)
	if frac > 1 {
		frac = 1
	}
	knobY := top + (1-frac)*(faderH-18)
	p.Fill(ui.Rect{X: r.X + 16, Y: knobY, W: r.W - 32, H: 18}, colLine2, 4)
	p.Fill(ui.Rect{X: r.X + 16, Y: knobY + 8, W: r.W - 32, H: 2}, withAlpha(col, 0.95), 1)
	// Level meters, one per channel side.
	l, rr := a.S.Engine().TrackLevel(t.ID)
	for i, v := range []float32{l, rr} {
		mx := r.X + 7 + float32(i)*(r.W-13)
		p.Fill(ui.Rect{X: mx, Y: top, W: 3, H: faderH}, colPanel, 2)
		h := faderH * clamp01(v*1.4)
		if h > 0 {
			lc := colOK
			if v > 0.9 {
				lc = colDanger
			} else if v > 0.65 {
				lc = colWarn
			}
			p.Fill(ui.Rect{X: mx, Y: top + faderH - h, W: 3, H: h}, lc, 2)
		}
	}
	drawText(p, r.X+10, bottom+6, fmt.Sprintf("%.0f", t.Volume*100), 9, colMuted)

	// Mute / solo / fx badges.
	by := r.Y + r.H - 34
	a.chip(p, ui.Rect{X: r.X + 10, Y: by, W: 24, H: 18}, "M", t.Mute, colWarn)
	a.chip(p, ui.Rect{X: r.X + 38, Y: by, W: 24, H: 18}, "S", t.Solo, colAccent)
	drawText(p, r.X+70, by+3, fmt.Sprintf("%d fx", len(t.FX)), 8.5, colFaint)
}

func (a *App) drawMasterChannel(p *ui.Painter, r ui.Rect) {
	e := a.S.Engine()
	col := colAccent2
	p.Fill(r, colPanel3, 12)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 4}, col, 3)
	drawText(p, r.X+10, r.Y+12, "MASTER", 11, colText)
	drawText(p, r.X+10, r.Y+29, "stereo out", 8.5, colFaint)
	l, rr := e.Levels()
	top := r.Y + 88
	bottom := r.Y + r.H - 78
	h := bottom - top
	if h < 40 {
		h = 40
	}
	for i, v := range []float32{l, rr} {
		bx := r.X + 16 + float32(i)*30
		p.Fill(ui.Rect{X: bx, Y: top, W: 24, H: h}, colPanel, 5)
		hh := h * clamp01(v*1.4)
		p.Fill(ui.Rect{X: bx, Y: top + h - hh, W: 24, H: hh}, col, 5)
	}
	drawText(p, r.X+10, bottom+6, "0.0 dB", 9, colMuted)
	drawText(p, r.X+10, r.Y+r.H-26, "MASTER FX", 8.5, colFaint)
	drawText(p, r.X+10, r.Y+r.H-14, fmt.Sprintf("%d slots", len(a.S.Project().MasterFX)), 8.5, colMuted)
}

func (a *App) mixerInput(el ui.Element, bounds ui.Rect) {
	s := a.S
	x, y, over := el.PointerPosition()
	pressed := el.Pressed()
	w := float32(104)
	idx := int((x - 8) / w)
	if !over || !pressed {
		if !pressed {
			a.dragKind = ""
		}
		return
	}
	if a.dragKind == "" {
		if idx >= 0 && idx < len(s.Project().Tracks) {
			t := s.Project().Tracks[idx]
			if !a.isDragging() {
				s.SelectTrack(t.ID)
				relY := y - 6
				if relY > 60 && relY < bounds.H-20 {
					a.dragKind = "fader"
					a.dragID = t.ID
				}
			}
		}
	}
	if a.dragKind == "fader" {
		t := s.Project().Track(a.dragID)
		if t == nil {
			a.dragKind = ""
			return
		}
		faderTop := float32(94)
		faderH := bounds.H - 78 - 88
		frac := 1 - (y-faderTop)/faderH
		t.Volume = float64(clamp01(frac)) * 1.5
		s.Touch()
	}
	_ = math.Abs
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
