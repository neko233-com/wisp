package view

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/model"
)

type arrangeLayout struct {
	area     ui.Rect
	rulerH   float32
	headerW  float32
	rowH     float32
	scrollH  float32
	trackTop float32
}

func arrangeMetrics(r ui.Rect) arrangeLayout {
	return arrangeLayout{
		area:     r,
		rulerH:   32,
		headerW:  176,
		rowH:     86,
		scrollH:  10,
		trackTop: r.Y + 32,
	}
}

func (a *App) arrangeView(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		a.arrangeToolbar(c)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			el := ui.Box(c).Fill()
			bounds := el.Bounds()
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				a.drawArrange(p, r)
			}).Cursor(ui.CursorDefault)
			a.arrangeInput(el, bounds)
		})
		a.miniMixer(c)
	})
}

func (a *App) arrangeToolbar(c *ui.Context) {
	s := a.S
	sel := s.SelectedTrack()
	name := "no track"
	if sel != nil {
		name = sel.Name
	}
	ui.Row(c).FillWidth().Height(44).Background(colPanel).Border(1, colLine).Padding(12, 0).
		Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "ARRANGE").FontSize(10).TextColor(colFaint).Bold()
		ui.Text(c, name).FontSize(12).TextColor(colMuted)
		ui.Box(c).Grow(1)
		a.toolButton(c, "−", func() { a.zoomBy(0.8) })
		a.toolButton(c, "+", func() { a.zoomBy(1.25) })
		a.toolButton(c, "FIT", func() {
			w := float32(1100)
			if len(s.Project().Tracks) >= 0 {
				s.Zoom = float64(w) / math.Max(s.Project().Length(), 4)
				if s.Zoom < 8 {
					s.Zoom = 8
				}
				s.Scroll = 0
			}
		})
		a.toolButton(c, "ADD TRACK", func() {
			s.AddTrack("", model.TrackMIDI, "wisp.synth")
		})
		a.toolButton(c, "ADD CLIP", func() {
			if sel == nil {
				return
			}
			s.AddClip(sel.ID, math.Floor(s.Engine().Beat()), 4)
		})
		a.toolButton(c, "BOUNCE", func() { a.bounceSelection() })
	})
}

// bounceSelection freezes the selected clip to audio. It runs on the UI thread
// because the freeze edits the document: a background write would race the
// frame that is drawing it.
func (a *App) bounceSelection() {
	t, c := a.S.SelectedTrack(), a.S.SelectedClip()
	if t == nil || c == nil {
		a.S.SetNotice("select a clip first")
		return
	}
	out, err := a.S.BounceClip(t.ID, c.ID)
	if err != nil {
		a.S.SetNotice("Bounce failed: " + err.Error())
		return
	}
	a.S.SelectClip(t.ID, out.ID)
	a.S.SetNotice("Bounced " + c.Name)
}

func (a *App) zoomBy(f float64) {
	a.S.Zoom *= f
	if a.S.Zoom < 6 {
		a.S.Zoom = 6
	}
	if a.S.Zoom > 400 {
		a.S.Zoom = 400
	}
}

func (a *App) toolButton(c *ui.Context, label string, fn func()) {
	el := ui.Box(c).Height(28).Width(textWidth(label, 10) + 20).Radius(8)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel2
		if hover {
			bg = colPanel3
		}
		p.Fill(r, bg, 8)
		p.Text(r.X+10, r.Y+7, label, 10, colMuted)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) drawArrange(p *ui.Painter, r ui.Rect) {
	s := a.S
	m := arrangeMetrics(r)
	p.Fill(r, colBg, 0)
	if s.Engine().Playing() {
		p.AnimationFrameRate(30)
	}

	areaX := r.X + m.headerW
	areaW := r.W - m.headerW
	trackArea := ui.Rect{X: areaX, Y: m.trackTop, W: areaW, H: r.H - m.rulerH - m.scrollH}
	zoom := float32(s.Zoom)
	scroll := s.Scroll
	beatToX := func(beat float64) float32 {
		return areaX + float32((beat-scroll))*zoom
	}
	beatOf := func(x float32) float64 { return scroll + float64(x-areaX)/float64(zoom) }

	// Backgrounds.
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: m.rulerH}, colPanel, 0)
	p.Fill(ui.Rect{X: r.X, Y: trackArea.Y, W: m.headerW, H: trackArea.H}, colPanel, 0)

	// Loop range.
	if s.Project().Loop.Enabled {
		lx0 := beatToX(s.Project().Loop.Start)
		lx1 := beatToX(s.Project().Loop.End)
		p.Fill(ui.Rect{X: lx0, Y: r.Y, W: lx1 - lx0, H: r.H - m.scrollH}, withAlpha(colAccent, 0.045), 0)
		p.Fill(ui.Rect{X: lx0, Y: r.Y, W: lx1 - lx0, H: 3}, withAlpha(colAccent, 0.5), 0)
	}

	// Grid.
	barLen := float64(s.Project().TimeSigNum)
	startBar := math.Floor(scroll/barLen) * barLen
	for beat := startBar; beat <= scroll+float64(areaW)/float64(zoom)+barLen; beat += 1 {
		x := beatToX(beat)
		if x < areaX-1 || x > areaX+areaW+1 {
			continue
		}
		isBar := math.Mod(beat, barLen) == 0
		col := withAlpha(colLine, 0.5)
		if isBar {
			col = colLine
		}
		p.Fill(ui.Rect{X: x, Y: trackArea.Y, W: 1, H: trackArea.H}, col, 0)
	}
	// Ruler labels.
	for beat := startBar; beat <= scroll+float64(areaW)/float64(zoom)+barLen; beat += barLen {
		x := beatToX(beat)
		if x < areaX-2 || x > areaX+areaW {
			continue
		}
		bar := int(beat/barLen) + 1
		p.Fill(ui.Rect{X: x, Y: r.Y + m.rulerH - 6, W: 1, H: 6}, colLine2, 0)
		drawText(p, x+5, r.Y+7, fmt.Sprintf("%d", bar), 10, colFaint)
	}

	// Tracks.
	for i, t := range s.Project().Tracks {
		y := trackArea.Y + float32(i)*m.rowH
		if y > r.Y+r.H {
			break
		}
		a.drawTrackHeader(p, m, t, i, y)
		a.drawTrackLane(p, m, t, i, y, beatToX, beatOf)
	}

	// Playhead.
	px := beatToX(s.Engine().Beat())
	if px >= areaX && px <= areaX+areaW {
		p.Fill(ui.Rect{X: px - 0.5, Y: r.Y, W: 1.5, H: r.H - m.scrollH}, withAlpha(colAccent, 0.85), 0)
		p.Fill(ui.Rect{X: px - 5, Y: r.Y, W: 10, H: 8}, colAccent, 2)
	}

	// Selection frame.
	if sel := s.SelectedTrack(); sel != nil {
		if idx := s.Project().TrackIndex(sel.ID); idx >= 0 {
			y := trackArea.Y + float32(idx)*m.rowH
			p.Fill(ui.Rect{X: r.X, Y: y, W: 3, H: m.rowH}, colAccent, 0)
		}
	}

	// Scrollbar.
	sbY := r.Y + r.H - m.scrollH
	p.Fill(ui.Rect{X: r.X, Y: sbY, W: r.W, H: m.scrollH}, colPanel, 0)
	total := s.Project().Length()
	view := float64(areaW) / float64(zoom)
	if total > view {
		fracStart := scroll / total
		fracW := view / total
		trackW := r.W - m.headerW - 8
		x := areaX + float32(fracStart)*trackW
		w := float32(fracW) * trackW
		p.Fill(ui.Rect{X: x, Y: sbY + 2, W: w, H: m.scrollH - 4}, colLine2, 4)
	}

	// Border between header and lanes.
	p.Fill(ui.Rect{X: areaX - 1, Y: r.Y, W: 1, H: r.H}, colLine, 0)
}

func (a *App) drawTrackHeader(p *ui.Painter, m arrangeLayout, t *model.Track, index int, y float32) {
	s := a.S
	sel := s.SelTrack == t.ID
	r := ui.Rect{X: m.area.X, Y: y, W: m.headerW, H: m.rowH}

	// Alternating rows keep long track lists readable, the way a studio console
	// stripes its strips.
	bg := colPanel
	if index%2 == 1 {
		bg = ui.Hex("#1f1f1f")
	}
	if sel {
		bg = colPanel3
	}
	p.Fill(r, bg, 0)
	p.Fill(ui.Rect{X: r.X, Y: r.Y + m.rowH - 1, W: m.headerW, H: 1}, colLine, 0)

	col := trackColor(t)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 3, H: m.rowH - 1}, col, 0)
	if sel {
		p.Fill(ui.Rect{X: r.X + 3, Y: r.Y, W: 1, H: m.rowH - 1}, withAlpha(colAccent, 0.8), 0)
	}
	drawText(p, r.X+14, r.Y+10, t.Name, 12.5, colText)
	kind := "MIDI"
	switch t.Kind {
	case model.TrackAudio:
		kind = "AUDIO"
	case model.TrackBus:
		kind = "BUS"
	}
	drawText(p, r.X+14, r.Y+29, kind+"  ·  "+instrumentLabel(t), 9.5, colFaint)

	// Mute / solo chips, Logic-sized.
	mx := r.X + 14
	my := r.Y + 50
	a.chip(p, ui.Rect{X: mx, Y: my, W: 30, H: 20}, "M", t.Mute, colWarn)
	a.chip(p, ui.Rect{X: mx + 34, Y: my, W: 30, H: 20}, "S", t.Solo, colAccent)

	// Fader position read-out.
	tr := r.X + 78
	p.Fill(ui.Rect{X: tr, Y: my + 8, W: r.X + m.headerW - tr - 12, H: 4}, colPanel3, 2)
	p.Fill(ui.Rect{X: tr, Y: my + 8, W: (r.X + m.headerW - tr - 12) * clamp01(float32(t.Volume/1.5)), H: 4}, col, 2)
}

func (a *App) chip(p *ui.Painter, r ui.Rect, label string, on bool, col ui.Color) {
	bg := colPanel2
	fg := colFaint
	if on {
		bg = withAlpha(col, 0.2)
		fg = col
	}
	p.Fill(r, bg, 4)
	drawText(p, r.X+11, r.Y+4, label, 10, fg)
}

func (a *App) drawTrackLane(p *ui.Painter, m arrangeLayout, t *model.Track, index int, y float32, beatToX func(float64) float32, beatOf func(float32) float64) {
	areaX := m.area.X + m.headerW
	sel := a.S.SelTrack == t.ID
	lane := ui.Rect{X: areaX, Y: y + 1, W: m.area.W - m.headerW, H: m.rowH - 2}
	if index%2 == 1 {
		p.Fill(lane, ui.Hex("#1e1e1e"), 0)
	}
	if sel {
		p.Fill(lane, withAlpha(colAccent, 0.035), 0)
	}
	p.Fill(ui.Rect{X: m.area.X, Y: y + m.rowH - 1, W: m.area.W, H: 1}, withAlpha(colLine, 0.6), 0)
	for _, c := range t.Clips {
		x0 := beatToX(c.Start)
		x1 := beatToX(c.End())
		if x1 < areaX || x0 > m.area.X+m.area.W {
			continue
		}
		cr := ui.Rect{X: x0, Y: y + 7, W: x1 - x0, H: m.rowH - 16}
		col := trackColor(t)
		if c.Color != "" {
			col = ui.Hex(c.Color)
		}
		selected := a.S.SelClip == c.ID
		p.Fill(cr, withAlpha(col, 0.16), 6)
		p.Clip(cr, 6, func() {
			p.Fill(ui.Rect{X: cr.X, Y: cr.Y, W: cr.W, H: 17}, withAlpha(col, 0.3), 0)
		})
		p.Stroke(cr, withAlpha(col, 0.55), 6, 1)
		if selected {
			p.Stroke(cr, colAccent, 6, 1.5)
		}
		label := c.Name
		if w := textWidth(label, 9.5); w > cr.W-16 {
			for len(label) > 3 && textWidth(label+"…", 9.5) > cr.W-16 {
				label = label[:len(label)-1]
			}
			label += "…"
		}
		drawText(p, cr.X+8, cr.Y+4, label, 9.5, withAlpha(colText, 0.9))

		if c.Kind == model.ClipMIDI && len(c.Notes) > 0 {
			a.drawClipNotes(p, cr, c, col)
		} else if c.Kind == model.ClipAudio && c.Audio != nil {
			a.drawClipWave(p, cr, c, col)
		}
	}
}

func (a *App) drawClipNotes(p *ui.Painter, cr ui.Rect, c *model.Clip, col ui.Color) {
	lo, hi := 127, 0
	for _, n := range c.Notes {
		if n.Key < lo {
			lo = n.Key
		}
		if n.Key > hi {
			hi = n.Key
		}
	}
	if hi <= lo {
		hi = lo + 1
	}
	top := cr.Y + 20
	h := cr.H - 26
	for _, n := range c.Notes {
		x := cr.X + float32(n.Start/c.Length)*cr.W
		w := float32(n.Length/c.Length) * cr.W
		if w < 2 {
			w = 2
		}
		y := top + (1-float32(n.Key-lo)/float32(hi-lo))*(h-3)
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: 3}, withAlpha(col, 0.85), 1.5)
	}
}

func (a *App) drawClipWave(p *ui.Painter, cr ui.Rect, c *model.Clip, col ui.Color) {
	peaks := a.S.Engine().Peaks(c.Audio, a.S.Project().SampleRate)
	if len(peaks) == 0 {
		return
	}
	mid := cr.Y + 20 + (cr.H-26)/2
	amp := (cr.H - 28) / 2
	n := int(cr.W / 2)
	if n <= 0 {
		return
	}
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n)
		pk := peaks[int(t*float64(len(peaks)-1))]
		y0 := mid - float32(pk.Max)*amp
		y1 := mid - float32(pk.Min)*amp
		if y1-y0 < 1 {
			y1 = y0 + 1
		}
		p.Fill(ui.Rect{X: cr.X + float32(i)*2, Y: y0, W: 1, H: y1 - y0}, withAlpha(col, 0.55), 0)
	}
}

func (a *App) arrangeInput(el ui.Element, bounds ui.Rect) {
	s := a.S
	x, y, over := el.PointerPosition()
	if !over && !el.Pressed() {
		a.endClipDrag()
		a.dragKind = ""
		return
	}
	m := arrangeMetrics(ui.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: bounds.H})
	zoom := float32(s.Zoom)
	areaX := bounds.X + m.headerW
	inTracks := y > m.rulerH && y < bounds.H-m.scrollH
	trackIdx := int((y - m.rulerH) / m.rowH)
	beat := s.Scroll + float64(x-m.headerW)/float64(zoom)
	pressed := el.Pressed()

	// Ruler or empty lane: scrub the playhead.
	if pressed && !a.isDragging() && y <= m.rulerH {
		a.dragKind = "playhead"
		a.dragStart = float64(x)
	}
	if a.dragKind == "playhead" && pressed {
		s.Seek(math.Max(0, beat))
		return
	}
	if a.dragKind == "playhead" && !pressed {
		a.dragKind = ""
	}
	if a.dragKind == "clip" && !pressed {
		// A dropped clip crosses to the track under the pointer; the horizontal
		// position was already applied while dragging, so the move only has to
		// re-parent it.
		a.endClipDrag()
		a.dragKind = ""
		return
	}

	if !pressed {
		return
	}
	if !a.isDragging() {
		// New press: hit test once.
		if inTracks && x < m.headerW {
			if trackIdx >= 0 && trackIdx < len(s.Project().Tracks) {
				t := s.Project().Tracks[trackIdx]
				s.SelectTrack(t.ID)
				// M / S hot zones.
				relX := x - (bounds.X + 22)
				relY := y - (m.trackTop + float32(trackIdx)*m.rowH)
				if relY >= 50 && relY <= 70 {
					if relX >= 0 && relX <= 30 {
						t.Mute = !t.Mute
						s.Touch()
						a.dragKind = "none"
						return
					}
					if relX >= 34 && relX <= 64 {
						t.Solo = !t.Solo
						s.Touch()
						a.dragKind = "none"
						return
					}
				}
			}
			a.dragKind = "none"
			return
		}
		if !inTracks {
			a.dragKind = "playhead"
			a.dragStart = float64(x)
			s.Seek(math.Max(0, beat))
			return
		}
		// Lane: pick a clip.
		if trackIdx >= 0 && trackIdx < len(s.Project().Tracks) {
			t := s.Project().Tracks[trackIdx]
			for _, c := range t.Clips {
				x0 := areaX + float32((c.Start-s.Scroll))*zoom
				x1 := areaX + float32((c.End()-s.Scroll))*zoom
				if x >= x0 && x <= x1 {
					s.SelectClip(t.ID, c.ID)
					a.dragKind = "clip"
					a.dragID = c.ID
					a.dragTrack = t.ID
					a.dragTarget = t.ID
					a.dragStart = beat
					a.dragValue = c.Start
					a.dragAxis = float32(x - x0)
					return
				}
			}
			s.SelectTrack(t.ID)
			s.Seek(math.Max(0, beat))
			a.dragKind = "playhead"
			a.dragStart = float64(x)
			return
		}
		a.dragKind = "none"
	}

	// Drag a clip horizontally, snapped to a sixteenth. The track under the
	// pointer is remembered so the drop can re-parent it.
	if a.dragKind == "clip" {
		t := s.Project().Track(a.dragTrack)
		if t == nil {
			return
		}
		if trackIdx >= 0 && trackIdx < len(s.Project().Tracks) {
			if over := s.Project().Tracks[trackIdx]; over.Kind != model.TrackBus {
				a.dragTarget = over.ID
			}
		}
		for _, c := range t.Clips {
			if c.ID != a.dragID {
				continue
			}
			delta := beat - a.dragStart
			ns := a.dragValue + delta
			ns = math.Round(ns*4) / 4
			if ns < 0 {
				ns = 0
			}
			if ns != c.Start {
				c.Start = ns
				s.Touch()
			}
		}
	}
}

// endClipDrag re-parents a clip that was dropped on another track. A drop on
// the source track, or an invalid target, leaves the clip where it is.
func (a *App) endClipDrag() {
	s := a.S
	src, target := a.dragTrack, a.dragTarget
	a.dragTrack, a.dragTarget = "", ""
	if a.dragKind != "clip" || src == "" || target == "" || src == target {
		return
	}
	t := s.Project().Track(src)
	if t == nil {
		return
	}
	for _, c := range t.Clips {
		if c.ID != a.dragID {
			continue
		}
		start := c.Start
		if err := s.MoveClip(src, c.ID, target, start); err != nil {
			s.SetNotice(err.Error())
			return
		}
		s.SelectClip(target, c.ID)
		return
	}
}

func (a *App) isDragging() bool { return a.dragKind != "" && a.dragKind != "none" }

func trackColor(t *model.Track) ui.Color {
	if t == nil || t.Color == "" {
		return colAccent
	}
	return ui.Hex(t.Color)
}

func instrumentLabel(t *model.Track) string {
	if t.Kind == model.TrackBus {
		return "bus"
	}
	if t.Kind == model.TrackAudio {
		return "wav"
	}
	switch t.Instrument.Plugin {
	case "wisp.drums", "drums":
		return "drum kit"
	default:
		return "poly synth"
	}
}
