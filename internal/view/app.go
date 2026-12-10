package view

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/formats"
	"github.com/neko233-com/wisp/internal/library"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/session"
)

// Bridge is the agent HTTP server the UI shows and copies from.
type Bridge interface {
	URL() string
	Token() string
	Running() bool
}

// App is the view state: which panel is open plus transient drag state. All
// document state lives in the session.
type App struct {
	S      *session.Session
	Bridge Bridge

	Tab   int // 0 arrange, 1 mixer, 2 piano, 3 library
	Right int // 0 agent, 1 track, 2 plugins

	Cmd      string
	CmdFocus bool

	fxChoice   string
	demoChoice string

	// Sample library (external repo, installed under %AppData%\Wisp\library).
	libMu   sync.Mutex
	Lib     []library.Installed
	LibSel  string
	LibErr  string
	LibBusy bool
	LibAt   time.Time

	dragKind   string // "", "clip", "fader", "pan", "playhead", "note"
	dragID     string
	dragTrack  string // track the dragged clip started on
	dragTarget string // track the pointer is over while dragging a clip
	dragStart  float64
	dragValue  float64
	dragAxis   float32

	pianoClip string
	pianoNote int

	// Capture devices, refreshed on a timer: the UI draws a picker, and asking
	// winmm every frame for a list that changes when a USB cable moves is waste.
	inputs   []audio.InputDevice
	// outputs is the playback side of the same poll: WASAPI render endpoints.
	outputs  []audio.InputDevice
	inputsAt time.Time

	mixW float32 // channel width the mixer last laid out with
}

// New builds the view.
func New(s *session.Session, b Bridge) *App {
	return &App{S: s, Bridge: b, fxChoice: "wisp.reverb"}
}

func (a *App) view(c *ui.Context) {
	a.S.Drain()
	a.refreshDevices()
	a.shortcuts(c)
	ui.Themed(c, theme()).Fill().Children(func() {
		ui.Row(c).Fill().Children(func() {
			a.sidebar(c)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
				a.transport(c)
				ui.Box(c).Grow(1).FillWidth().Children(func() {
					switch a.Tab {
					case 1:
						a.mixerView(c)
					case 2:
						a.pianoView(c)
					case 3:
						a.libraryView(c)
					default:
						a.arrangeView(c)
					}
				})
				a.statusBar(c)
			})
			a.rightPanel(c)
		})
	})
}

// View is the entry point handed to the window.
func (a *App) View() func(*ui.Context) { return a.view }

// shortcuts registers the transport and file keys the whole window shares.
func (a *App) shortcuts(c *ui.Context) {
	s := a.S
	c.OnWindowShortcut(0, ui.KeySpace, func() {
		if a.CmdFocus {
			return
		}
		if s.Engine().Playing() {
			s.Pause()
		} else {
			s.Play()
		}
	})
	c.OnWindowShortcut(0, ui.KeyEnter, func() {
		if !a.CmdFocus {
			return
		}
		a.runCommand(a.Cmd)
		a.Cmd = ""
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() { a.saveProject("") })
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { a.saveProject("as") })
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, func() { a.renderProject() })
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, func() {
		a.CmdFocus = true
		a.S.SetNotice("Command: state | demo.load | track.add | clip.add | clip.split | fx.add | transport.play")
	})
	// Clip editing keys. They are plain keys, so they only fire on the arrange
	// tab and never while the command box has focus.
	c.OnWindowShortcut(0, ui.KeyS, func() {
		if a.CmdFocus || a.Tab != 0 {
			return
		}
		a.splitSelection()
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyD, func() {
		if a.CmdFocus || a.Tab != 0 {
			return
		}
		a.duplicateSelection()
	})
	c.OnWindowShortcut(0, ui.KeyDelete, func() {
		if a.CmdFocus {
			return
		}
		t, c := a.S.SelectedTrack(), a.S.SelectedClip()
		if t == nil || c == nil {
			return
		}
		if err := a.S.DeleteClip(t.ID, c.ID); err != nil {
			a.S.SetNotice(err.Error())
		}
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.CmdFocus = false })
	c.OnWindowShortcut(0, ui.KeyTab, func() { a.Tab = (a.Tab + 1) % 4 })
	// R records, M clicks. Both are transport-level, so they work on any tab.
	c.OnWindowShortcut(0, ui.KeyR, func() {
		if a.CmdFocus {
			return
		}
		a.toggleRecord()
	})
	c.OnWindowShortcut(0, ui.KeyM, func() {
		if a.CmdFocus {
			return
		}
		a.S.SetMetronome(!a.S.Project().Metronome.Enabled, 0)
	})
}

// toggleRecord starts or closes a take on the armed track.
func (a *App) toggleRecord() {
	if a.S.Recording() {
		if _, err := a.S.RecordStop(); err != nil {
			a.S.SetNotice(err.Error())
		}
		if a.S.Engine().Playing() {
			a.S.Pause()
		}
		return
	}
	if _, err := a.S.RecordStartOpts(a.S.ArmedRecordOptions()); err != nil {
		a.S.SetNotice(err.Error())
	}
}

// splitSelection cuts the selected clip at the playhead. A cut at either end
// is a no-op with a message instead of a silent no-op.
func (a *App) splitSelection() {
	t, c := a.S.SelectedTrack(), a.S.SelectedClip()
	if t == nil || c == nil {
		a.S.SetNotice("select a clip first")
		return
	}
	beat := a.S.Engine().Beat()
	if beat <= c.Start || beat >= c.End() {
		a.S.SetNotice("playhead must sit inside the selected clip to split")
		return
	}
	right, err := a.S.SplitClip(t.ID, c.ID, beat)
	if err != nil {
		a.S.SetNotice(err.Error())
		return
	}
	a.S.SelectClip(t.ID, right.ID)
}

// duplicateSelection drops a copy of the clip right after it.
func (a *App) duplicateSelection() {
	t, c := a.S.SelectedTrack(), a.S.SelectedClip()
	if t == nil || c == nil {
		a.S.SetNotice("select a clip first")
		return
	}
	dup, err := a.S.DuplicateClip(t.ID, c.ID, c.End())
	if err != nil {
		a.S.SetNotice(err.Error())
		return
	}
	a.S.SelectClip(t.ID, dup.ID)
}

func (a *App) saveProject(mode string) {
	if mode == "as" {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "Save Wisp project",
			DefaultPath: filepath.Join(exportDir(), a.S.Project().Name+model.Ext),
			Filters:     []mygo.FileFilter{{Name: "Wisp project", Extensions: []string{"wisp"}}},
		})
		if err != nil || path == "" {
			return
		}
		if _, err := a.S.SaveAs(path); err != nil {
			a.S.SetNotice("Save failed: " + err.Error())
			return
		}
		a.S.SetNotice("Saved " + filepath.Base(path))
		return
	}
	path, err := a.S.Save()
	if err != nil {
		a.S.SetNotice("Save failed: " + err.Error())
		return
	}
	a.S.SetNotice("Saved " + filepath.Base(path))
}

func (a *App) renderProject() {
	path := filepath.Join(exportDir(), strings.ReplaceAll(a.S.Project().Name, " ", "_")+".wav")
	a.S.RenderAsync(path)
}

// renderMP3 renders through wav and transcodes with ffmpeg. The wav is removed
// so the export folder holds one delivered file, not a leftover master.
func (a *App) renderMP3() {
	if formats.FFmpeg() == "" {
		a.S.SetNotice(formats.ErrNoFFmpeg.Error())
		return
	}
	base := filepath.Join(exportDir(), strings.ReplaceAll(a.S.Project().Name, " ", "_"))
	wav, mp3 := base+".tmp.wav", base+".mp3"
	a.S.RenderThen(wav, func() error {
		defer os.Remove(wav)
		return formats.ToMP3(wav, mp3)
	}, mp3)
}

func (a *App) sidebar(c *ui.Context) {
	s := a.S
	ui.Column(c).Width(212).Shrink(0).FillHeight().Background(colPanel).Padding(12, 12, 10, 12).Gap(4).
		Border(1, colLine).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Width(26).Height(26).Radius(8).Background(colAccent).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Text(r.X+5, r.Y+3, "W", 16, ui.Hex("#04120f"))
			})
			ui.Text(c, "WISP").FontSize(18).Bold()
			ui.Text(c, "studio").FontSize(11).TextColor(colFaint)
		})
		ui.Text(c, "agent-native audio workstation").FontSize(10).TextColor(colFaint)
		ui.Box(c).Height(10)
		a.navItem(c, "◧  Arrange", a.Tab == 0, func() { a.Tab = 0 })
		a.navItem(c, "⛭  Mixer", a.Tab == 1, func() { a.Tab = 1 })
		a.navItem(c, "♬  Piano Roll", a.Tab == 2, func() { a.Tab = 2 })
		a.navItem(c, "▤  Library", a.Tab == 3, func() { a.Tab = 3 })
		ui.Box(c).Height(8)
		ui.Box(c).Height(1).Background(colLine)
		ui.Box(c).Height(6)

		ui.Text(c, "PROJECT").FontSize(10).TextColor(colFaint).Bold()
		p := s.Project()
		ui.Text(c, p.Name).FontSize(14).Bold()
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%.1f BPM", p.BPM).FontSize(11).TextColor(colMuted)
			ui.Text(c, "·").FontSize(11).TextColor(colFaint)
			ui.Textf(c, "%d bars", int(p.Length()/float64(p.TimeSigNum))).FontSize(11).TextColor(colFaint)
		})
		ui.Textf(c, "%d tracks · %d plugins", len(p.Tracks), len(s.Registry().List(""))).FontSize(10).TextColor(colFaint)

		ui.Box(c).Height(10)
		ui.Box(c).Height(1).Background(colLine)
		ui.Box(c).Height(8)
		ui.Text(c, "DEMOS").FontSize(10).TextColor(colFaint).Bold()
		for _, d := range demo.All() {
			d := d
			el := ui.Row(c).FillWidth().Height(46).Padding(8, 6).Radius(8).Gap(6).AlignItems(ui.Center)
			hover := el.Hovered()
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				if hover {
					p.Fill(r, colPanel2, 8)
				}
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 8, W: 3, H: r.H - 16}, colAccent2, 2)
				p.Text(r.X+12, r.Y+6, d.Name, 12, colText)
				p.Text(r.X+12, r.Y+24, fmt.Sprintf("%.0f BPM · %d bars", d.BPM, d.Bars), 10, colFaint)
			}).Cursor(ui.CursorPointer)
			el.OnClick(func() { a.loadDemo(d.ID) })
		}

		ui.Box(c).Grow(1)
		ui.Box(c).Height(1).Background(colLine)
		ui.Box(c).Height(6)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(7).Height(7).Radius(4).Background(a.bridgeColor()).Draw(func(p *ui.Painter, r ui.Rect) {})
			ui.Text(c, a.bridgeLabel()).FontSize(10).TextColor(colMuted)
		})
	})
}

func (a *App) bridgeColor() ui.Color {
	if a.Bridge != nil && a.Bridge.Running() {
		return colOK
	}
	return colFaint
}

func (a *App) bridgeLabel() string {
	if a.Bridge != nil && a.Bridge.Running() {
		return "agent bridge live"
	}
	return "agent bridge off"
}

func (a *App) navItem(c *ui.Context, label string, active bool, fn func()) {
	el := ui.Row(c).FillWidth().Height(34).Radius(8).Padding(10, 0).AlignItems(ui.Center)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case active:
			p.Fill(r, withAlpha(colAccent, 0.12), 8)
			p.Fill(ui.Rect{X: r.X, Y: r.Y + 9, W: 3, H: r.H - 18}, colAccent, 2)
		case hover:
			p.Fill(r, colPanel2, 8)
		}
		col := colMuted
		if active {
			col = colText
		}
		p.Text(r.X+6, r.Y+9, label, 12.5, col)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) loadDemo(id string) {
	if err := a.S.LoadDemo(id); err != nil {
		a.S.Logf("error", "%v", err)
		return
	}
	a.Tab = 0
	a.pianoClip = ""
}

// transport is the Logic-style control bar: a round transport cluster on the
// left, a dark LCD showing bar|beat|tick, tempo, then the master meter.
func (a *App) transport(c *ui.Context) {
	s := a.S
	e := s.Engine()
	playing := e.Playing()
	beat := e.Beat()
	num := s.Project().TimeSigNum
	bar := int(beat/float64(num)) + 1
	beatInBar := int(beat)%num + 1
	tick := int((beat - math.Floor(beat)) * 480)
	secs := model.BeatToSeconds(beat, s.Project().BPM)

	ui.Row(c).FillWidth().Height(76).Background(colPanel).Border(1, colLine).Padding(14, 0).
		Gap(14).AlignItems(ui.Center).Children(func() {
		// Transport cluster.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.circleButton(c, "⟲", 28, false, func() { s.Seek(0) })
			a.circleButton(c, "■", 30, false, func() { s.Stop() })
			if playing {
				a.circleButton(c, "❚❚", 42, true, func() { s.Pause() })
			} else {
				a.circleButton(c, "▶", 42, false, func() { s.Play() })
			}
			a.recordButton(c)
			a.circleButton(c, "●", 26, s.Project().Loop.Enabled, func() {
				s.Project().Loop.Enabled = !s.Project().Loop.Enabled
				s.Touch()
			})
		})

		// LCD.
		lcd := ui.Box(c).Width(220).Height(50).Radius(6).Shrink(0)
		lcd.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, colLCD, 6)
			p.Stroke(r, colLine2, 6, 1)
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: 1}, withAlpha(ui.Hex("#ffffff"), 0.05), 0)
			p.Text(r.X+14, r.Y+4, fmt.Sprintf("%03d   %d   %03d", bar, beatInBar, tick), 23, colLCDText)
			p.Text(r.X+14, r.Y+32, fmt.Sprintf("%02d:%05.2f", int(secs)/60, math.Mod(secs, 60)), 11, colFaint)
			p.Text(r.X+r.W-70, r.Y+32, fmt.Sprintf("%d/%d", num, s.Project().TimeSigDen), 11, colFaint)
			p.Text(r.X+r.W-70, r.Y+6, "BAR BEAT TICK", 7, withAlpha(colLCDText, 0.45))
			if s.Recording() {
				p.AnimationFrameRate(2)
				p.Fill(ui.Rect{X: r.X + r.W - 46, Y: r.Y + 30, W: 6, H: 6}, colDanger, 3)
				if left, total := s.CountIn(); left > 0 {
					// The countdown is the point of a count-in: without it the
					// rollback looks like the transport simply started early.
					p.Text(r.X+r.W-36, r.Y+27, fmt.Sprintf("%d/%d", left, total), 10, colWarn)
				} else {
					p.Text(r.X+r.W-36, r.Y+27, "REC", 10, colDanger)
				}
			}
		})

		// Tempo.
		ui.Column(c).Gap(3).Width(112).Shrink(0).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				a.roundButton(c, "−", func() { s.SetBPM(s.Project().BPM - 1) })
				ui.Textf(c, "%.1f", s.Project().BPM).FontSize(18).Bold()
				a.roundButton(c, "+", func() { s.SetBPM(s.Project().BPM + 1) })
			})
			ui.Text(c, "TEMPO").FontSize(9).TextColor(colFaint)
		})

		ui.Box(c).Grow(1).MinWidth(0)

		a.masterMeter(c)

		ui.Box(c).Height(30).Width(1).Background(colLine)
		a.pillButton(c, "METRO", s.Project().Metronome.Enabled, func() {
			s.SetMetronome(!s.Project().Metronome.Enabled, 0)
		})
		a.pillButton(c, "RENDER", false, func() {
			path := filepath.Join(exportDir(), strings.ReplaceAll(s.Project().Name, " ", "_")+".wav")
			s.RenderAsync(path)
		})
		a.pillButton(c, "MP3", false, func() { a.renderMP3() })
	})
}

// circleButton is the Logic transport puck: a flat disc that lights blue when
// active.
func (a *App) circleButton(c *ui.Context, glyph string, size float32, active bool, fn func()) {
	el := ui.Box(c).Width(size).Height(size).Radius(size / 2)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel3
		fg := colText
		switch {
		case active:
			bg = colAccent
			fg = ui.Hex("#ffffff")
		case hover:
			bg = colLine2
		}
		p.Fill(r, bg, size/2)
		p.Stroke(r, withAlpha(ui.Hex("#000000"), 0.35), size/2, 1)
		fs := size * 0.38
		w := textWidth(glyph, fs)
		p.Text(r.X+(r.W-w)/2, r.Y+(size-fs)/2-1, glyph, fs, fg)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}
// recordButton is the arm-and-go control. It is red whether it is idle or
// armed, because "where is record" should never be a question.
func (a *App) recordButton(c *ui.Context) {
	rec := a.S.Recording()
	el := ui.Box(c).Width(30).Height(30).Radius(15)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel3
		fg := colDanger
		switch {
		case rec:
			bg = colDanger
			fg = ui.Hex("#ffffff")
		case hover:
			bg = colLine2
		}
		p.Fill(r, bg, 15)
		p.Stroke(r, withAlpha(ui.Hex("#000000"), 0.35), 15, 1)
		fs := float32(13)
		w := textWidth("●", fs)
		p.Text(r.X+(r.W-w)/2, r.Y+(r.H-fs)/2-1, "●", fs, fg)
	}).Cursor(ui.CursorPointer)
	el.OnClick(func() { a.toggleRecord() })
}

func (a *App) transportButtons(c *ui.Context) {
	s := a.S
	e := s.Engine()
	playing := e.Playing()
	a.iconButton(c, "⏮", func() { s.Seek(0) })
	if playing {
		a.iconButtonAccent(c, "❚❚", func() { s.Pause() })
	} else {
		a.iconButtonAccent(c, "▶", func() { s.Play() })
	}
	a.iconButton(c, "■", func() { s.Stop() })
	a.iconButton(c, "↺", func() {
		s.Project().Loop.Enabled = !s.Project().Loop.Enabled
		s.Touch()
	})
}

func (a *App) iconButton(c *ui.Context, glyph string, fn func()) {
	el := ui.Box(c).Width(38).Height(38).Radius(10)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel2
		if hover {
			bg = colPanel3
		}
		p.Fill(r, bg, 10)
		p.Text(r.X+12, r.Y+10, glyph, 14, colText)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) iconButtonAccent(c *ui.Context, glyph string, fn func()) {
	el := ui.Box(c).Width(46).Height(38).Radius(10)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colAccent
		if hover {
			bg = ui.Hex("#7ff3e0")
		}
		p.Fill(r, bg, 10)
		p.Text(r.X+17, r.Y+10, glyph, 15, ui.Hex("#04120f"))
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) roundButton(c *ui.Context, label string, fn func()) {
	el := ui.Box(c).Width(24).Height(24).Radius(12)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel2
		if hover {
			bg = colPanel3
		}
		p.Fill(r, bg, 12)
		p.Text(r.X+8, r.Y+4, label, 13, colMuted)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) pillButton(c *ui.Context, label string, active bool, fn func()) {
	el := ui.Box(c).Height(30).Width(textWidth(label, 11) + 24).Radius(15)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel2
		fg := colMuted
		if active {
			bg = withAlpha(colAccent, 0.16)
			fg = colAccent
		} else if hover {
			bg = colPanel3
			fg = colText
		}
		p.Fill(r, bg, 15)
		p.Text(r.X+12, r.Y+8, label, 11, fg)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) masterMeter(c *ui.Context) {
	e := a.S.Engine()
	el := ui.Box(c).Width(120).Height(30)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.AnimationFrameRate(24)
		l, rr := e.Levels()
		drawText(p, r.X, r.Y+2, "MASTER", 9, colFaint)
		barY := r.Y + 16
		for i, v := range []float32{l, rr} {
			y := barY + float32(i)*6
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W - 8, H: 4}, colPanel3, 2)
			w := (r.W - 8) * clamp01(v*1.6)
			col := colOK
			if v > 0.85 {
				col = colDanger
			} else if v > 0.6 {
				col = colWarn
			}
			if w > 1 {
				p.Fill(ui.Rect{X: r.X, Y: y, W: w, H: 4}, col, 2)
			}
		}
	})
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *App) statusBar(c *ui.Context) {
	s := a.S
	e := s.Engine()
	notice := s.Notice()
	ui.Row(c).FillWidth().Height(26).Background(colPanel).Border(1, colLine).Padding(12, 0).
		Gap(14).AlignItems(ui.Center).Children(func() {
		dot := colOK
		if s.Dirty() {
			dot = colWarn
		}
		ui.Box(c).Width(6).Height(6).Radius(3).Background(dot).Draw(func(p *ui.Painter, r ui.Rect) {})
		name := s.Project().Name
		if s.Dirty() {
			name += " •"
		}
		ui.Text(c, name).FontSize(10).TextColor(colMuted)
		ui.Textf(c, "%d Hz · %s", e.SampleRate(), e.BackendName()).FontSize(10).TextColor(colFaint)
		ui.Textf(c, "%s", map[bool]string{true: "playing", false: "idle"}[s.Engine().Playing()]).FontSize(10).TextColor(colFaint)
		ui.Box(c).Grow(1)
		if notice != "" {
			ui.Text(c, notice).FontSize(10).TextColor(colAccent)
		}
		for _, err := range e.LoadErrors() {
			ui.Text(c, "⚠ "+err).FontSize(10).TextColor(colDanger)
		}
		ui.Text(c, "Space play · ⌘K commands · ⌘S save").FontSize(10).TextColor(colFaint)
	})
}

func exportDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Music", "Wisp")
}

// SetTab switches the main panel.
func (a *App) SetTab(i int) { a.Tab = i }

// SetRight switches the side panel.
func (a *App) SetRight(i int) { a.Right = i }
