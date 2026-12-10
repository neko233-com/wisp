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
	ui.Column(c).FillWidth().Height(152).Background(colPanel).Border(1, colLine).Children(func() {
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

	// Live level bar under the volume bar.
	l, rr := a.S.Engine().TrackLevel(t.ID)
	p.Fill(ui.Rect{X: r.X + 9, Y: r.Y + 52, W: r.W - 18, H: 4}, colPanel3, 2)
	flow := float32(math.Max(float64(l), float64(rr)))
	if flow > 0.002 {
		p.Fill(ui.Rect{X: r.X + 9, Y: r.Y + 52, W: (r.W - 18) * clamp01(flow*1.4), H: 4}, colOK, 2)
	}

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
	n := len(s.Project().Tracks)
	avail := r.W - 156
	w := float32(200)
	if n > 0 && avail/float32(n) < w {
		w = avail / float32(n)
	}
	if w < 112 {
		w = 112
	}
	a.mixW = w
	x := r.X + 10
	for _, t := range s.Project().Tracks {
		if x+w > r.X+r.W-146 {
			break
		}
		a.drawChannel(p, ui.Rect{X: x, Y: r.Y, W: w - 10, H: height}, t)
		x += w
	}
	a.drawMasterChannel(p, ui.Rect{X: r.X + r.W - 138, Y: r.Y, W: 128, H: height})
}

func (a *App) drawChannel(p *ui.Painter, r ui.Rect, t *model.Track) {
	col := trackColor(t)
	sel := a.S.SelTrack == t.ID
	p.Fill(r, colPanel2, 14)
	if sel {
		p.Stroke(r, withAlpha(colAccent, 0.5), 14, 1)
	}
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 3}, col, 2)

	lvl, lvlR := a.S.Engine().TrackLevel(t.ID)
	peak := float32(math.Max(float64(lvl), float64(lvlR)))
	db := "-inf"
	if peak > 0.0001 {
		db = fmt.Sprintf("%.1f", 20*math.Log10(float64(peak)))
	}

	drawText(p, r.X+10, r.Y+13, truncate(t.Name, 14), 12, colText)
	drawText(p, r.X+10, r.Y+31, instrumentLabel(t), 9, colFaint)
	drawText(p, r.X+r.W-10-textWidth(db, 9), r.Y+31, db, 9, colMuted)

	// Pan.
	panR := ui.Rect{X: r.X + 10, Y: r.Y + 54, W: r.W - 20, H: 4}
	p.Fill(panR, colPanel, 2)
	p.Fill(ui.Rect{X: panR.X + panR.W/2 - 1, Y: panR.Y - 2, W: 2, H: 8}, colLine2, 1)
	cx := panR.X + panR.W/2 + float32(t.Pan)*panR.W/2
	p.Fill(ui.Rect{X: cx - 2, Y: panR.Y - 3, W: 4, H: 10}, col, 2)

	// Fader down the middle, stereo meters on the right rail.
	top := r.Y + 76
	bottom := r.Y + r.H - 100
	if bottom-top < 90 {
		bottom = top + 90
	}
	faderH := bottom - top
	label := "C"
	if t.Pan < -0.05 {
		label = fmt.Sprintf("L%.0f", -t.Pan*100)
	} else if t.Pan > 0.05 {
		label = fmt.Sprintf("R%.0f", t.Pan*100)
	}
	drawText(p, r.X+r.W-10-textWidth(label, 8), r.Y+64, label, 8, colFaint)

	// Scale ticks and dB marks to the left of the fader.
	for _, tick := range []struct {
		frac float32
		text string
	}{{0.8, "0"}, {0.66, "-6"}, {0.5, "-12"}, {0.3, "-24"}} {
		y := top + (1-tick.frac)*faderH
		p.Fill(ui.Rect{X: r.X + 14, Y: y, W: 12, H: 1}, colLine, 0)
		drawText(p, r.X+28, y-4, tick.text, 8, colFaint)
	}

	slotX := r.X + r.W/2 - 38
	p.Fill(ui.Rect{X: slotX, Y: top, W: 6, H: faderH}, ui.Hex("#0d0d0d"), 3)
	p.Stroke(ui.Rect{X: slotX, Y: top, W: 6, H: faderH}, withAlpha(ui.Hex("#ffffff"), 0.06), 3, 1)
	frac := clamp01(float32(t.Volume / 1.5))
	knobY := top + (1-frac)*(faderH-18)
	knob := ui.Rect{X: slotX - 15, Y: knobY, W: 36, H: 18}
	p.Fill(knob, colLine2, 3)
	p.Stroke(knob, withAlpha(ui.Hex("#000000"), 0.55), 3, 1)
	p.Fill(ui.Rect{X: knob.X + 7, Y: knob.Y + 8, W: knob.W - 14, H: 2}, col, 1)

	for i, v := range []float32{lvl, lvlR} {
		mx := r.X + r.W - 26 + float32(i)*9
		p.Fill(ui.Rect{X: mx, Y: top, W: 7, H: faderH}, ui.Hex("#0d0d0d"), 2)
		h := faderH * clamp01(v*1.35)
		if h > 0 {
			lc := colOK
			if v > 0.92 {
				lc = colDanger
			} else if v > 0.7 {
				lc = colWarn
			}
			p.Fill(ui.Rect{X: mx, Y: top + faderH - h, W: 7, H: h}, lc, 2)
			p.Fill(ui.Rect{X: mx, Y: top + faderH - h, W: 7, H: 2}, colText, 1)
		}
	}

	drawText(p, r.X+10, bottom+8, fmt.Sprintf("%.1f dB", 20*math.Log10(math.Max(t.Volume, 0.0001))), 9.5, colMuted)

	// FX chain, two rows, then mute/solo.
	chain := ""
	for i, slot := range t.FX {
		if i > 0 {
			chain += " · "
		}
		chain += pluginLabel(slot.Plugin)
	}
	if chain == "" {
		chain = "no fx"
	}
	drawText(p, r.X+10, r.Y+r.H-74, truncate(chain, 18), 8.5, colFaint)

	// Sends: one line, because a strip that hides its routing is the thing you
	// only notice when the mix sounds wrong.
	if len(t.Sends) > 0 {
		line := ""
		for i, sn := range t.Sends {
			if i > 0 {
				line += " · "
			}
			name := sn.Target
			if dst := a.S.Project().Track(sn.Target); dst != nil {
				name = truncate(dst.Name, 9)
			}
			tag := ""
			if sn.Pre {
				tag = "pre "
			}
			line += fmt.Sprintf("%s%s %.0f%%", tag, name, sn.Level*100)
		}
		drawText(p, r.X+10, r.Y+r.H-86, truncate("→ "+line, 22), 8.5, colAccent)
	}

	by := r.Y + r.H - 30
	a.chip(p, ui.Rect{X: r.X + 10, Y: by, W: 26, H: 20}, "M", t.Mute, colWarn)
	a.chip(p, ui.Rect{X: r.X + 40, Y: by, W: 26, H: 20}, "S", t.Solo, colAccent)
	if t.ID == a.S.SelTrack {
		drawText(p, r.X+r.W-10-textWidth("live", 8.5), by+5, "live", 8.5, colAccent)
	}
}

func (a *App) drawMasterChannel(p *ui.Painter, r ui.Rect) {
	e := a.S.Engine()
	col := colAccent2
	p.Fill(r, colPanel3, 14)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 3}, col, 2)
	l, rr := e.Levels()
	peak := float32(math.Max(float64(l), float64(rr)))
	db := "-inf"
	if peak > 0.0001 {
		db = fmt.Sprintf("%.1f", 20*math.Log10(float64(peak)))
	}
	drawText(p, r.X+10, r.Y+13, "MASTER", 12, colText)
	drawText(p, r.X+10, r.Y+31, "stereo out", 9, colFaint)
	drawText(p, r.X+r.W-10-textWidth(db, 9), r.Y+31, db, 9, colMuted)

	top := r.Y + 76
	bottom := r.Y + r.H - 100
	h := bottom - top
	if h < 60 {
		h = 60
	}
	for i, v := range []float32{l, rr} {
		bx := r.X + 30 + float32(i)*14
		p.Fill(ui.Rect{X: bx, Y: top, W: 10, H: h}, ui.Hex("#0d0d0d"), 2)
		hh := h * clamp01(v*1.35)
		if hh > 0 {
			p.Fill(ui.Rect{X: bx, Y: top + h - hh, W: 10, H: hh}, col, 2)
			p.Fill(ui.Rect{X: bx, Y: top + h - hh, W: 10, H: 2}, colText, 1)
		}
	}
	drawText(p, r.X+10, bottom+8, "0.0 dB", 9.5, colMuted)
	chain := ""
	for i, slot := range a.S.Project().MasterFX {
		if i > 0 {
			chain += " · "
		}
		chain += pluginLabel(slot.Plugin)
	}
	if chain == "" {
		chain = "no fx"
	}
	drawText(p, r.X+10, r.Y+r.H-74, "MASTER FX", 8.5, colFaint)
	drawText(p, r.X+10, r.Y+r.H-60, truncate(chain, 16), 8.5, colMuted)
	drawText(p, r.X+10, r.Y+r.H-30, "live out", 8.5, colFaint)
}

func pluginLabel(id string) string {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '.' {
			return id[i+1:]
		}
	}
	return id
}
func (a *App) mixerInput(el ui.Element, bounds ui.Rect) {
	s := a.S
	x, y, over := el.PointerPosition()
	pressed := el.Pressed()
	w := a.mixW
	if w < 100 {
		w = 112
	}
	idx := int((x - 10) / w)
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
				switch {
				case relY > 46 && relY < 62:
					// The pan bar: a click sets pan, a drag keeps following.
					a.dragKind = "pan"
					a.dragID = t.ID
				case relY > 62 && relY < bounds.H-20:
					a.dragKind = "fader"
					a.dragID = t.ID
				}
			}
		}
	}
	if a.dragKind == "pan" {
		t := s.Project().Track(a.dragID)
		if t == nil {
			a.dragKind = ""
			return
		}
		stripX := bounds.X + 10 + float32(idx)*w
		panW := w - 10 - 20
		p := ((x - (stripX + 10)) / panW) * 2
		t.Pan = float64(math.Max(-1, math.Min(1, float64(p))))
		s.Touch()
	}
	if a.dragKind == "fader" {
		t := s.Project().Track(a.dragID)
		if t == nil {
			a.dragKind = ""
			return
		}
		faderTop := float32(82)
		faderH := bounds.H - 96 - 76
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
