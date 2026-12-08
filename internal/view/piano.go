package view

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/model"
)

const (
	pianoLowKey  = 36
	pianoHighKey = 84
	pianoKeys    = pianoHighKey - pianoLowKey + 1
)

func (a *App) pianoView(c *ui.Context) {
	s := a.S
	t := s.SelectedTrack()
	var clip *model.Clip
	if t != nil {
		for _, cc := range t.Clips {
			if cc.ID == s.SelClip {
				clip = cc
			}
		}
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(44).Background(colPanel).Border(1, colLine).Padding(12, 0).
			Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "PIANO ROLL").FontSize(10).TextColor(colFaint).Bold()
			name := "no clip"
			if clip != nil {
				name = clip.Name
			}
			ui.Text(c, name).FontSize(12).TextColor(colMuted)
			ui.Box(c).Grow(1)
			a.toolButton(c, "−", func() { a.zoomBy(0.8) })
			a.toolButton(c, "+", func() { a.zoomBy(1.25) })
			a.toolButton(c, "QUANTIZE", func() {
				if clip == nil {
					return
				}
				s.PushUndo()
				for i := range clip.Notes {
					clip.Notes[i].Start = math.Round(clip.Notes[i].Start*4) / 4
					if clip.Notes[i].Length < 0.25 {
						clip.Notes[i].Length = 0.25
					}
				}
				clip.SortNotes()
				s.Touch()
			})
			a.toolButton(c, "DELETE NOTE", func() {
				if clip == nil || a.pianoNote < 0 || a.pianoNote >= len(clip.Notes) {
					return
				}
				s.PushUndo()
				clip.Notes = append(clip.Notes[:a.pianoNote], clip.Notes[a.pianoNote+1:]...)
				a.pianoNote = -1
				s.Touch()
			})
		})
		if clip == nil || clip.Kind != model.ClipMIDI {
			ui.Box(c).Grow(1).FillWidth().Center().Children(func() {
				ui.Text(c, "Select a MIDI clip in the arrangement").FontSize(13).TextColor(colFaint)
				ui.Text(c, "Double-click a clip to edit its notes").FontSize(11).TextColor(colFaint)
			})
			return
		}
		el := ui.Box(c).Grow(1).FillWidth()
		bounds := el.Bounds()
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			a.drawPiano(p, r, clip)
		})
		a.pianoInput(el, bounds, clip)
	})
}

func (a *App) drawPiano(p *ui.Painter, r ui.Rect, clip *model.Clip) {
	s := a.S
	p.Fill(r, colBg, 0)
	if s.Engine().Playing() {
		p.AnimationFrameRate(30)
	}
	keysW := float32(66)
	rulerH := float32(24)
	areaX := r.X + keysW
	areaW := r.W - keysW
	rowH := (r.H - rulerH) / float32(pianoKeys)
	zoom := float32(s.Zoom) * 1.2
	scroll := s.Scroll
	beatToX := func(beat float64) float32 { return areaX + float32(beat-scroll)*zoom }

	// Keys and pitch rows.
	black := map[int]bool{1: true, 3: true, 6: true, 8: true, 10: true}
	for i := 0; i < pianoKeys; i++ {
		key := pianoHighKey - i
		y := r.Y + rulerH + float32(i)*rowH
		bg := colPanel
		if black[key%12] {
			bg = colBg
		}
		p.Fill(ui.Rect{X: r.X, Y: y, W: keysW, H: rowH}, bg, 0)
		p.Fill(ui.Rect{X: r.X, Y: y, W: keysW - 2, H: rowH - 1}, withAlpha(colText, 0.05), 2)
		if key%12 == 0 {
			drawText(p, r.X+7, y+1, model.NoteName(key), 8.5, colFaint)
			p.Fill(ui.Rect{X: areaX, Y: y + rowH - 1, W: areaW, H: 1}, colLine, 0)
		} else {
			p.Fill(ui.Rect{X: areaX, Y: y + rowH - 1, W: areaW, H: 1}, withAlpha(colLine, 0.35), 0)
		}
	}
	// Beat grid.
	viewBeats := float64(areaW) / float64(zoom)
	start := math.Floor(scroll)
	for beat := start; beat <= scroll+viewBeats; beat++ {
		x := beatToX(beat)
		if x < areaX {
			continue
		}
		isBar := math.Mod(beat, 4) == 0
		col := withAlpha(colLine, 0.55)
		if isBar {
			col = colLine2
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + rulerH, W: 1, H: r.H - rulerH}, col, 0)
		if isBar {
			drawText(p, x+4, r.Y+6, fmt.Sprintf("%d", int(beat/4)+1), 9, colFaint)
		}
	}

	// Clip bounds shading.
	cx0 := beatToX(clip.Start)
	cx1 := beatToX(clip.End())
	p.Fill(ui.Rect{X: cx0, Y: r.Y + rulerH, W: cx1 - cx0, H: r.H - rulerH}, withAlpha(trackColor(s.SelectedTrack()), 0.05), 0)
	p.Fill(ui.Rect{X: cx0, Y: r.Y + rulerH, W: cx1 - cx0, H: 2}, withAlpha(trackColor(s.SelectedTrack()), 0.5), 0)

	// Notes.
	col := trackColor(s.SelectedTrack())
	for i, n := range clip.Notes {
		x := beatToX(clip.Start + n.Start)
		w := float32(n.Length) * zoom
		if w < 3 {
			w = 3
		}
		row := pianoHighKey - n.Key
		if row < 0 || row >= pianoKeys {
			continue
		}
		y := r.Y + rulerH + float32(row)*rowH
		nr := ui.Rect{X: x, Y: y + 1, W: w, H: rowH - 2}
		fill := withAlpha(col, 0.85)
		if a.pianoNote == i {
			fill = colAccent
		}
		p.Fill(nr, fill, 3)
		p.Stroke(nr, withAlpha(ui.Hex("#04120f"), 0.5), 3, 1)
	}
	// Playhead.
	px := beatToX(s.Engine().Beat())
	if px >= areaX {
		p.Fill(ui.Rect{X: px - 0.5, Y: r.Y, W: 1.5, H: r.H}, withAlpha(colAccent, 0.8), 0)
	}
}

func (a *App) pianoInput(el ui.Element, bounds ui.Rect, clip *model.Clip) {
	s := a.S
	x, y, over := el.PointerPosition()
	pressed := el.Pressed()
	if !over {
		if !pressed {
			a.dragKind = ""
		}
		return
	}
	keysW := float32(66)
	rulerH := float32(24)
	zoom := float32(s.Zoom) * 1.2
	rowH := (bounds.H - rulerH) / float32(pianoKeys)
	beat := s.Scroll + float64(x-keysW)/float64(zoom)
	row := int((y - rulerH) / rowH)
	if row < 0 || row >= pianoKeys {
		return
	}
	key := pianoHighKey - row

	if !pressed {
		a.dragKind = ""
		return
	}
	if a.dragKind == "" {
		// Hit an existing note?
		hit := -1
		for i, n := range clip.Notes {
			if n.Key != key {
				continue
			}
			x0 := keysW + float32((clip.Start+n.Start-s.Scroll))*zoom - bounds.X + bounds.X
			_ = x0
			startX := float32((clip.Start + n.Start - s.Scroll)) * zoom
			endX := startX + float32(n.Length)*zoom
			if x-keysW >= startX && x-keysW <= endX+2 {
				hit = i
			}
		}
		if hit >= 0 {
			a.pianoNote = hit
			a.dragKind = "note"
			a.dragID = clip.ID
			a.dragStart = beat - clip.Notes[hit].Start
			a.dragValue = float64(clip.Notes[hit].Key)
			return
		}
		// Empty space: add a sixteenth note.
		s.PushUndo()
		n := model.Note{Start: math.Max(0, math.Round((beat-clip.Start)*4)/4), Length: 0.25, Key: key, Vel: 0.8}
		clip.Notes = append(clip.Notes, n)
		clip.SortNotes()
		a.pianoNote = -1
		for i := range clip.Notes {
			if clip.Notes[i].Start == n.Start && clip.Notes[i].Key == key {
				a.pianoNote = i
			}
		}
		a.dragKind = "note"
		a.dragID = clip.ID
		a.dragStart = beat - n.Start
		a.dragValue = float64(key)
		s.Touch()
		return
	}
	if a.dragKind == "note" && a.pianoNote >= 0 && a.pianoNote < len(clip.Notes) {
		n := &clip.Notes[a.pianoNote]
		ns := math.Max(0, math.Round((beat-a.dragStart-clip.Start)*4)/4)
		if ns != n.Start {
			n.Start = ns
		}
		if key != n.Key {
			n.Key = key
		}
		s.Touch()
	}
}
