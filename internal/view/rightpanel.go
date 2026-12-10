package view

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/sound"
)

func (a *App) rightPanel(c *ui.Context) {
	ui.Column(c).Width(344).Shrink(0).FillHeight().Background(colPanel).Border(1, colLine).Children(func() {
		ui.Row(c).FillWidth().Height(46).Padding(12, 0).Gap(4).AlignItems(ui.Center).Children(func() {
			a.rightTab(c, "AGENT", 0)
			a.rightTab(c, "TRACK", 1)
			a.rightTab(c, "PLUGINS", 2)
			ui.Box(c).Grow(1)
			a.toolButton(c, "?", func() {
				a.S.Logf("system", "Commands: play, stop, bpm 128, demo <name>, add track <name>, fx <plugin>, render, save, plugins")
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(colLine)
		switch a.Right {
		case 1:
			a.trackPanel(c)
		case 2:
			a.pluginPanel(c)
		default:
			a.agentPanel(c)
		}
	})
}

func (a *App) rightTab(c *ui.Context, label string, idx int) {
	el := ui.Box(c).Height(28).Width(textWidth(label, 9.5) + 22).Shrink(0).Radius(7)
	active := a.Right == idx
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case active:
			p.Fill(r, withAlpha(colAccent, 0.14), 7)
		case hover:
			p.Fill(r, colPanel2, 7)
		}
		col := colFaint
		if active {
			col = colAccent
		}
		p.Text(r.X+10, r.Y+7, label, 9.5, col)
	}).Cursor(ui.CursorPointer)
	el.OnClick(func() { a.Right = idx })
}

func (a *App) agentPanel(c *ui.Context) {
	s := a.S
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		// Endpoint card.
		ui.Column(c).FillWidth().Padding(10).Radius(10).Background(colPanel2).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "HTTP BRIDGE").FontSize(9).TextColor(colFaint).Bold()
				ui.Box(c).Grow(1)
				ui.Box(c).Width(6).Height(6).Radius(3).Background(a.bridgeColor()).Draw(func(p *ui.Painter, r ui.Rect) {})
			})
			url := "off"
			if a.Bridge != nil {
				url = a.Bridge.URL()
			}
			ui.Text(c, url).FontSize(11).TextColor(colAccent)
			ui.Text(c, "POST /exec {\"cmd\":\"transport.play\"}").FontSize(9).TextColor(colFaint)
			ui.Row(c).Gap(6).Children(func() {
				a.toolButton(c, "COPY URL", func() {
					if a.Bridge != nil {
						c.WriteClipboard(fmt.Sprintf("curl -s -X POST %s/exec -H 'Authorization: Bearer %s' -H 'Content-Type: application/json' -d '{\"cmd\":\"state\"}'",
							a.Bridge.URL(), a.Bridge.Token()))
						s.SetNotice("curl example copied")
					}
				})
				a.toolButton(c, "STATE", func() {
					out, _ := s.ExecLocal("state", nil)
					s.Logf("agent", "%s", out)
				})
			})
		})

		// Console.
		ui.Text(c, "CONSOLE").FontSize(9).TextColor(colFaint).Bold()
		ui.Box(c).Grow(1).FillWidth().Background(colPanel2).Radius(10).Padding(8).Children(func() {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).Gap(5).Children(func() {
					logs := s.Log
					start := 0
					if len(logs) > 60 {
						start = len(logs) - 60
					}
					for _, l := range logs[start:] {
						col := colMuted
						switch l.Kind {
						case "user":
							col = colText
						case "agent":
							col = colAccent2
						case "error":
							col = colDanger
						}
						ui.Textf(c, "%s  %s", l.At.Format("15:04"), l.Text).FontSize(10).TextColor(col)
					}
				})
			})
		})

		// Input.
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c, &a.Cmd).Placeholder("bpm 128 · demo berlin-deep · add track Bass").FillWidth().
				FocusBind(&a.CmdFocus, true)
			if in.Submitted() {
				a.runCommand(a.Cmd)
				a.Cmd = ""
			}
		})
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			a.chipButton(c, "PLAY", func() { a.runCommand("play") })
			a.chipButton(c, "DEMO", func() { a.runCommand("demo cinematic-drift") })
			a.chipButton(c, "RENDER", func() { a.runCommand("render") })
		})
	})
}

func (a *App) chipButton(c *ui.Context, label string, fn func()) {
	el := ui.Box(c).Height(26).Grow(1).Radius(8).Background(colPanel2)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if hover {
			p.Fill(r, colPanel3, 8)
		}
		p.Text(r.X+10, r.Y+7, label, 9.5, colMuted)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

func (a *App) runCommand(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	a.S.Logf("user", "%s", line)
	args := strings.Fields(line)
	switch strings.ToLower(args[0]) {
	case "help":
		a.S.Logf("system", "play · stop · pause · bpm 128 · seek 8 · demo <name> · add track <name> [drums|audio|bus] · fx <plugin> · render [path] · save [path] · plugins · state")
		return
	case "play":
		a.S.Play()
		a.S.Logf("agent", "playing")
		return
	case "stop":
		a.S.Stop()
		a.S.Logf("agent", "stopped")
		return
	case "pause":
		a.S.Pause()
		a.S.Logf("agent", "paused")
		return
	case "bpm":
		if len(args) > 1 {
			if v, err := strconv.ParseFloat(args[1], 64); err == nil {
				a.S.SetBPM(v)
				a.S.Logf("agent", "tempo %.1f", v)
			}
		}
		a.S.Touch()
		return
	case "seek":
		if len(args) > 1 {
			if v, err := strconv.ParseFloat(args[1], 64); err == nil {
				a.S.Seek(v)
			}
		}
		return
	case "demo":
		if len(args) > 1 {
			id := strings.Join(args[1:], "-")
			a.loadDemo(resolveDemo(strings.Join(args[1:], " "), id))
			a.S.Logf("agent", "loaded demo %s", a.S.Project().Name)
		}
		return
	case "add":
		if len(args) >= 2 && args[1] == "track" {
			name := ""
			kind := model.TrackMIDI
			inst := "wisp.synth"
			if len(args) > 2 {
				name = args[2]
			}
			switch {
			case strings.Contains(line, "drums"):
				inst = "wisp.drums"
			case strings.Contains(line, "audio"):
				kind = model.TrackAudio
			case strings.Contains(line, "bus"):
				kind = model.TrackBus
			}
			t := a.S.AddTrack(name, kind, inst)
			a.S.Logf("agent", "added track %s", t.Name)
		}
		return
	case "fx":
		if len(args) > 1 {
			plugin := resolvePlugin(a.S.Registry().List(""), args[1])
			if plugin == "" {
				a.S.Logf("error", "no plugin matching %q", args[1])
				return
			}
			if err := a.S.AddFX(a.S.SelTrack, plugin); err != nil {
				a.S.Logf("error", "%v", err)
				return
			}
			a.S.Logf("agent", "added %s", plugin)
		}
		return
	case "render":
		path := ""
		if len(args) > 1 {
			path = args[1]
		}
		if path == "" {
			path = filepath.Join(exportDir(), strings.ReplaceAll(a.S.Project().Name, " ", "_")+".wav")
		}
		if sec, err := a.S.Export(path); err != nil {
			a.S.Logf("error", "render: %v", err)
		} else {
			a.S.Logf("agent", "rendered %.1fs → %s", sec, path)
		}
		return
	case "save":
		path := ""
		if len(args) > 1 {
			path = strings.Join(args[1:], " ")
		}
		var err error
		if path != "" {
			_, err = a.S.SaveAs(path)
		} else {
			_, err = a.S.Save()
		}
		if err != nil {
			a.S.Logf("error", "save: %v", err)
		}
		return
	case "plugins":
		a.Right = 2
		a.S.ExecLocal("plugin.scan", nil)
		return
	case "state":
		out, _ := a.S.ExecLocal("state", nil)
		a.S.Logf("agent", "%s", out)
		return
	}
	if _, err := a.S.ExecLocal(line, nil); err != nil {
		a.S.Logf("error", "%v", err)
	}
}

func resolveDemo(name, id string) string {
	low := strings.ToLower(name)
	for _, d := range demo.All() {
		if strings.EqualFold(d.ID, id) || strings.EqualFold(d.Name, name) || strings.Contains(strings.ToLower(d.Name), low) {
			return d.ID
		}
	}
	return id
}

func resolvePlugin(list []plugins.Descriptor, want string) string {
	low := strings.ToLower(want)
	for _, d := range list {
		if strings.EqualFold(d.ID, want) {
			return d.ID
		}
	}
	for _, d := range list {
		if strings.Contains(strings.ToLower(d.Name), low) || strings.Contains(strings.ToLower(d.ID), low) {
			return d.ID
		}
	}
	return ""
}

func (a *App) trackPanel(c *ui.Context) {
	s := a.S
	t := s.SelectedTrack()
	if t == nil {
		ui.Box(c).Fill().Center().Children(func() {
			ui.Text(c, "Select a track").FontSize(12).TextColor(colFaint)
		})
		return
	}
	ui.Column(c).Fill().Padding(12).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(4).Height(28).Radius(2).Background(trackColor(t)).Draw(func(p *ui.Painter, r ui.Rect) {})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, t.Name).FontSize(14).Bold()
				ui.Textf(c, "%s · %s", strings.ToUpper(string(t.Kind)), instrumentLabel(t)).FontSize(9).TextColor(colFaint)
			})
		})
		ui.Text(c, "MIX").FontSize(9).TextColor(colFaint).Bold()
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "VOL").FontSize(9).TextColor(colFaint).Width(28)
				vol := t.Volume
				if ui.Slider(c, &vol, 0, 1.5).Changed() {
					t.Volume = vol
					s.Touch()
				}
				ui.Textf(c, "%.2f", vol).FontSize(9).TextColor(colMuted).Width(34)
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "PAN").FontSize(9).TextColor(colFaint).Width(28)
				pan := t.Pan
				if ui.Slider(c, &pan, -1, 1).Changed() {
					t.Pan = pan
					s.Touch()
				}
				ui.Textf(c, "%.2f", pan).FontSize(9).TextColor(colMuted).Width(34)
			})
		})
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Switch(c, &t.Mute)
			ui.Text(c, "Mute").FontSize(9).TextColor(colMuted)
			ui.Switch(c, &t.Solo)
			ui.Text(c, "Solo").FontSize(9).TextColor(colMuted)
			if t.Kind != model.TrackBus {
				on := t.Arm
				if ui.Switch(c, &on).Changed() {
					t.Arm = on
					s.Touch()
				}
				ui.Text(c, "Arm").FontSize(9).TextColor(colMuted)
			}
		})

		if t.Kind == model.TrackAudio {
			ui.Text(c, "INPUT").FontSize(9).TextColor(colFaint).Bold()
			a.inputPanel(c)
		}

		if t.Kind == model.TrackMIDI {
			ui.Text(c, "INSTRUMENT").FontSize(9).TextColor(colFaint).Bold()
			choice := t.Instrument.Plugin
			if ui.Select(c, &choice, []string{"wisp.synth", "wisp.drums"}).Changed() {
				s.PushUndo()
				t.Instrument.Plugin = choice
				t.Instrument.Params = map[string]float64{}
				for _, spec := range sound.InstrumentSpecs(choice) {
					t.Instrument.Params[spec.ID] = spec.Default
				}
				s.Touch()
			}
			keys := make([]string, 0, len(t.Instrument.Params))
			for k := range t.Instrument.Params {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if len(keys) > 0 {
				ui.Box(c).FillWidth().Padding(8).Radius(8).Background(colPanel2).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						for _, k := range keys {
							v := t.Instrument.Params[k]
							key := k
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, key).FontSize(9).TextColor(colFaint).Width(70)
								if ui.Slider(c, &v, 0, 1).Changed() {
									t.Instrument.Params[key] = v
									s.Touch()
								}
								ui.Textf(c, "%.2f", v).FontSize(9).TextColor(colMuted).Width(36)
							})
						}
					})
				})
			}
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "FX CHAIN").FontSize(9).TextColor(colFaint).Bold()
			ui.Box(c).Grow(1)
			ui.Textf(c, "%d", len(t.FX)).FontSize(9).TextColor(colFaint)
		})
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for i := range t.FX {
				i := i
				fx := &t.FX[i]
				d, _ := s.Registry().Get(fx.Plugin)
				name := fx.Plugin
				if d != nil {
					name = d.Name
				}
				ui.Row(c).FillWidth().Padding(8, 6).Radius(8).Background(colPanel2).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Text(c, name).FontSize(11)
						ui.Text(c, fx.Plugin).FontSize(8.5).TextColor(colFaint)
					})
					on := !fx.Bypass
					if ui.Switch(c, &on).Changed() {
						fx.Bypass = !on
						s.Touch()
					}
					a.toolButton(c, "×", func() { s.RemoveFX(t.ID, i) })
				})
			}
		})
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			opts := pluginNames(s.Registry().List(""))
			if !containsStr(opts, a.fxChoice) && len(opts) > 0 {
				a.fxChoice = opts[0]
			}
			ui.Select(c, &a.fxChoice, opts)
			ui.Button(c, "ADD FX").OnClick(func() {
				if err := s.AddFX(t.ID, a.fxChoice); err != nil {
					s.Logf("error", "%v", err)
				}
			})
		})

		// Audio clip time and pitch. These are offline transforms, so dragging
		// previews live and the exact value stays a command away.
		if cl := s.SelectedClip(); cl != nil && cl.Kind == model.ClipAudio {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "CLIP").FontSize(9).TextColor(colFaint).Bold()
				ui.Box(c).Grow(1)
				ui.Textf(c, "%.2f× %.0f st", cl.Stretch, cl.Pitch).FontSize(9).TextColor(colFaint)
			})
			stretch := cl.Stretch
			if stretch <= 0 {
				stretch = 1
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "STRETCH").FontSize(9).TextColor(colFaint).Width(58)
				if ui.Slider(c, &stretch, 0.25, 4).Changed() {
					if err := s.SetClipStretch(t.ID, cl.ID, stretch); err != nil {
						s.SetNotice(err.Error())
					}
				}
				ui.Textf(c, "%.2f×", stretch).FontSize(9).TextColor(colMuted).Width(38)
			})
			pitch := cl.Pitch
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "PITCH").FontSize(9).TextColor(colFaint).Width(58)
				if ui.Slider(c, &pitch, -24, 24).Changed() {
					if err := s.SetClipPitch(t.ID, cl.ID, math.Round(pitch)); err != nil {
						s.SetNotice(err.Error())
					}
				}
				ui.Textf(c, "%+.0f st", pitch).FontSize(9).TextColor(colMuted).Width(38)
			})
		}
	})
}

func pluginNames(list []plugins.Descriptor) []string {
	var out []string
	for _, d := range list {
		if d.Kind == plugins.KindFX || d.Kind == "" {
			out = append(out, d.ID)
		}
	}
	if len(out) == 0 {
		out = []string{"wisp.reverb"}
	}
	return out
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func (a *App) pluginPanel(c *ui.Context) {
	s := a.S
	list := s.Registry().List("")
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "PLUGIN HOST").FontSize(9).TextColor(colFaint).Bold()
			ui.Box(c).Grow(1)
			a.toolButton(c, "RESCAN", func() {
				s.Registry().Scan(plugins.PluginRoot())
				s.Logf("system", "Rescanned %s", plugins.PluginRoot())
			})
		})
		ui.Text(c, plugins.PluginRoot()).FontSize(9).TextColor(colFaint)
		ui.Box(c).Grow(1).FillWidth().Background(colPanel2).Radius(10).Padding(8).Children(func() {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					for _, d := range list {
						ui.Row(c).FillWidth().Padding(6, 4).Radius(6).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, d.Name).FontSize(10.5).Grow(1)
							ui.Text(c, string(d.Kind)).FontSize(8.5).TextColor(colFaint)
							ui.Box(c).Height(16).Padding(6, 0).Radius(8).Background(withAlpha(badgeColor(d.Source), 0.16)).Draw(func(p *ui.Painter, r ui.Rect) {
								p.Text(r.X+6, r.Y+3, d.Source, 8, badgeColor(d.Source))
							})
						})
					}
				})
			})
		})
		errs := s.Registry().Errors()
		if len(errs) > 0 {
			ui.Text(c, "LOAD ERRORS").FontSize(9).TextColor(colDanger).Bold()
			for _, e := range errs {
				ui.Textf(c, "%s: %s", filepath.Base(e.Path), e.Err).FontSize(9).TextColor(colDanger)
			}
		}
		ui.Text(c, "Drop a folder with plugin.json into ./plugins next to wisp.exe. C ABI shared libraries run in-process; exec plugins speak JSON lines on stdin/stdout.").FontSize(9).TextColor(colFaint)
	})
}

func badgeColor(source string) ui.Color {
	switch source {
	case "builtin":
		return colAccent
	case "dll":
		return colAccent2
	default:
		return colWarn
	}
}

// choicePill is a 24 px square of text that lights on the current value: five
// count-in bars and four latency offsets fit the panel where a select would not.
func (a *App) choicePill(c *ui.Context, label string, active bool, fn func()) {
	el := ui.Box(c).Width(24).Height(22).Radius(6)
	hover := el.Hovered()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := colPanel2
		fg := colMuted
		switch {
		case active:
			bg = withAlpha(colAccent, 0.20)
			fg = colAccent
		case hover:
			bg = colPanel3
			fg = colText
		}
		p.Fill(r, bg, 6)
		p.Text(r.X+6, r.Y+4, label, 10, fg)
	}).Cursor(ui.CursorPointer)
	el.OnClick(fn)
}

// SetInputs pins the device list, so a preview shot does not depend on the
// machine that rendered it.
func (a *App) SetInputs(list []audio.InputDevice) {
	a.inputs = list
	a.outputs = audio.OutputEndpoints()
	a.inputsAt = time.Now().Add(time.Hour)
}

// refreshDevices polls capture hardware on a timer. A USB interface plugged in
// mid-session shows up on the next tick without a restart. Playback endpoints
// ride the same timer: they change as often as the interface does.
func (a *App) refreshDevices() {
	if time.Since(a.inputsAt) < 3*time.Second {
		return
	}
	a.inputsAt = time.Now()
	a.inputs = audio.ListInputs()
	a.outputs = audio.OutputEndpoints()
}

// outputRow is the playback half of the machine block: which stack carries the
// mix and, when WASAPI does, which endpoint. It sits above the input because a
// quiet take is more often a wrong output device than a wrong microphone.
func (a *App) outputRow(c *ui.Context) {
	s := a.S
	dev := s.Devices()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "OUTPUT").FontSize(9).TextColor(colFaint).Width(58)
		opts := []string{"auto", "asio", "wasapi", "waveout"}
		pick := dev.Backend
		if pick == "" {
			pick = "auto"
		}
		if ui.Select(c, &pick, opts).Changed() {
			s.SetBackend(pick, dev.Output)
		}
	})
	if dev.Backend == "wasapi" || dev.Backend == "" || dev.Backend == "auto" {
		names := []string{"System default"}
		for _, d := range a.outputs {
			names = append(names, fmt.Sprintf("%d · %s", d.ID, d.Name))
		}
		choice := 0
		if dev.Output >= 0 && dev.Output+1 < len(names) {
			choice = dev.Output + 1
		}
		sel := names[choice]
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "ENDPOINT").FontSize(9).TextColor(colFaint).Width(58)
			ui.Box(c).Grow(1).Children(func() {
				if ui.Select(c, &sel, names).Changed() {
					id := -1
					for i, n := range names {
						if n == sel {
							id = i - 1
							break
						}
					}
					s.SetBackend(dev.Backend, id)
				}
			})
		})
	}
	if active := s.Engine().BackendName(); active != "" {
		ui.Textf(c, "%s", active).FontSize(9).TextColor(colFaint)
	}
}

// inputPanel is the per-machine input block: which endpoint, whether the player
// hears it, and how many bars of click precede a take. None of it is project
// data — the room and the interface are not part of the song.
func (a *App) inputPanel(c *ui.Context) {
	s := a.S
	dev := s.Devices()
	names := []string{"System default"}
	for _, d := range a.inputs {
		names = append(names, fmt.Sprintf("%d · %s", d.ID, d.Name))
	}
	choice := 0
	if dev.Audio >= 0 && dev.Audio+1 < len(names) {
		choice = dev.Audio + 1
	}
	sel := names[choice]
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "DEVICE").FontSize(9).TextColor(colFaint).Width(58)
		ui.Box(c).Grow(1).Children(func() {
			if ui.Select(c, &sel, names).Changed() {
				id := -1
				for i, n := range names {
					if n == sel {
						id = i - 1
						break
					}
				}
				s.UseDevice(id, dev.MIDI)
			}
		})
	})
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "COUNT-IN").FontSize(9).TextColor(colFaint).Width(58)
		for n := 0; n <= 4; n++ {
			n := n
			a.choicePill(c, strconv.Itoa(n), dev.CountIn == n, func() { s.SetCountIn(n) })
		}
	})
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "LATENCY").FontSize(9).TextColor(colFaint).Width(58)
		for _, ms := range []int{0, 10, 20, 50} {
			ms := ms
			a.choicePill(c, strconv.Itoa(ms), dev.LatencyMs == ms, func() { s.SetLatency(ms) })
		}
		ui.Text(c, "ms").FontSize(9).TextColor(colFaint)
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		on := dev.Monitor
		if ui.Switch(c, &on).Changed() {
			s.SetMonitor(on)
		}
		ui.Text(c, "Monitor").FontSize(10).TextColor(colMuted)
		ui.Box(c).Grow(1)
		if ms := int(s.OutputLatency().Milliseconds()); ms > 0 {
			// Measured, not typed: this is what the device still owes the speaker.
			ui.Textf(c, "out %d ms", ms).FontSize(9).TextColor(colFaint)
		}
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		on := s.PunchToLoop()
		if ui.Switch(c, &on).Changed() {
			s.SetPunchToLoop(on)
		}
		ui.Text(c, "Punch to loop").FontSize(10).TextColor(colMuted)
		ui.Box(c).Grow(1)
		if s.PunchToLoop() {
			ui.Textf(c, "%.0f–%.0f", s.Project().Loop.Start, s.Project().Loop.End).FontSize(9).TextColor(colFaint)
		}
	})
	a.outputRow(c)
	// The meter is only meaningful while monitoring: pushing blocks without
	// hearing them is not a level, it is a queue.
	if dev.Monitor {
		peak := s.MonitorPeak()
		ui.Box(c).FillWidth().Height(4).Radius(2).Background(colPanel2).Draw(func(p *ui.Painter, r ui.Rect) {
			w := float32(math.Min(1, float64(peak)*1.2))
			if w <= 0 {
				return
			}
			col := colAccent
			if peak > 0.95 {
				col = colDanger
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * w, H: r.H}, col, r.H/2)
		})
	}
}

