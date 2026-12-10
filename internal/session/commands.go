package session

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/library"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/sound"
)

// Exec runs a command from any goroutine. It runs on the caller's goroutine
// under the document lock instead of waiting for a UI frame, so an agent is
// never held hostage by a slow repaint.
func (s *Session) Exec(name string, args map[string]any) (string, error) {
	s.execMu.Lock()
	defer s.execMu.Unlock()
	return s.exec(name, args)
}

// ExecLocal runs a command on the calling (UI) thread.
func (s *Session) ExecLocal(name string, args map[string]any) (string, error) {
	s.execMu.Lock()
	defer s.execMu.Unlock()
	return s.exec(name, args)
}

func (s *Session) exec(name string, args map[string]any) (string, error) {
	if args == nil {
		args = map[string]any{}
	}
	// Edit commands (clip, note, fx, send, automation, track) live in edits.go.
	if out, err, handled := s.execEdits(name, args); handled {
		return out, err
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "state", "status":
		return s.stateJSON(), nil
	case "transport.play":
		s.Play()
		return "playing", nil
	case "transport.pause":
		s.Pause()
		return "paused", nil
	case "transport.stop":
		s.Stop()
		return "stopped", nil
	case "transport.toggle":
		s.TogglePlay()
		return fmt.Sprintf("playing=%v", s.engine.Playing()), nil
	case "transport.seek":
		s.Seek(toFloat(args["beat"]))
		return fmt.Sprintf("beat=%.2f", s.engine.Beat()), nil
	case "loop.set":
		s.proj.Loop.Enabled = toBool(args["enabled"])
		s.proj.Loop.Start = toFloat(args["start"])
		s.proj.Loop.End = toFloat(args["end"])
		if s.proj.Loop.End <= s.proj.Loop.Start {
			s.proj.Loop.End = s.proj.Loop.Start + 4
		}
		s.Touch()
		return "loop updated", nil
	case "bpm.set", "tempo":
		v := toFloat(args["value"])
		if v == 0 {
			v = toFloat(args["bpm"])
		}
		s.SetBPM(v)
		return fmt.Sprintf("bpm=%.1f", s.proj.BPM), nil
	case "track.add":
		kind := model.TrackMIDI
		switch str(args["kind"]) {
		case "audio":
			kind = model.TrackAudio
		case "bus":
			kind = model.TrackBus
		}
		t := s.AddTrack(str(args["name"]), kind, str(args["instrument"]))
		return fmt.Sprintf("added %s (%s)", t.Name, t.ID), nil
	case "track.remove":
		if s.RemoveTrack(resolveTrack(s, args)) {
			return "removed", nil
		}
		return "", fmt.Errorf("track not found")
	case "track.set":
		t := s.proj.Track(resolveTrack(s, args))
		if t == nil {
			return "", fmt.Errorf("track not found")
		}
		if v, ok := args["volume"]; ok {
			t.Volume = toFloat(v)
		}
		if v, ok := args["pan"]; ok {
			t.Pan = toFloat(v)
		}
		if v, ok := args["mute"]; ok {
			t.Mute = toBool(v)
		}
		if v, ok := args["solo"]; ok {
			t.Solo = toBool(v)
		}
		if v, ok := args["name"]; ok {
			t.Name = str(v)
		}
		s.Touch()
		return "track updated", nil
	case "clip.add":
		c, err := s.AddClip(resolveTrack(s, args), toFloat(args["start"]), toFloat(args["length"]))
		if err != nil {
			return "", err
		}
		return "added clip " + c.ID, nil
	case "clip.delete":
		t := s.proj.Track(resolveTrack(s, args))
		if t == nil {
			return "", fmt.Errorf("track not found")
		}
		id := str(args["clip"])
		out := t.Clips[:0]
		for _, c := range t.Clips {
			if c.ID != id {
				out = append(out, c)
			}
		}
		t.Clips = out
		s.Touch()
		return "deleted clip", nil
	case "note.add":
		err := s.AddNote(resolveTrack(s, args), str(args["clip"]),
			int(toFloat(args["key"])), toFloat(args["start"]), toFloat(args["length"]), toFloat(args["vel"]))
		if err != nil {
			return "", err
		}
		return "note added", nil
	case "fx.add":
		if err := s.AddFX(str(args["target"]), str(args["plugin"])); err != nil {
			return "", err
		}
		return "fx added", nil
	case "fx.remove":
		s.RemoveFX(str(args["target"]), int(toFloat(args["index"])))
		return "fx removed", nil
	case "demo.list":
		out := make([]map[string]any, 0, len(demo.All()))
		for _, d := range demo.All() {
			out = append(out, map[string]any{"id": d.ID, "name": d.Name, "bpm": d.BPM,
				"bars": d.Bars, "description": d.Description})
		}
		return jsonString(out), nil
	case "demo.load":
		if err := s.LoadDemo(str(args["id"])); err != nil {
			return "", err
		}
		return "loaded " + s.proj.Name, nil
	case "project.new":
		s.NewProject()
		return "new project", nil
	case "project.save":
		path := str(args["path"])
		if path == "" {
			return s.Save()
		}
		return s.SaveAs(path)
	case "project.open":
		if err := s.Open(str(args["path"])); err != nil {
			return "", err
		}
		return "opened " + s.proj.Name, nil
	case "project.render":
		path := str(args["path"])
		if path == "" {
			path = defaultRenderPath(s.proj.Name)
		}
		s.renderSnapshot(s.snapshotLocked(), path)
		return fmt.Sprintf("rendering %s", path), nil
	case "project.import":
		if err := s.ImportAudio(str(args["path"]), str(args["track"])); err != nil {
			return "", err
		}
		return "imported", nil
	case "plugin.list":
		return s.pluginsJSON(), nil
	case "plugin.scan":
		s.reg.Scan(plugins.PluginRoot())
		s.Logf("system", "Scanned plugins: %d loaded, %d failed", len(s.reg.List("")), len(s.reg.Errors()))
		return s.pluginsJSON(), nil
	case "library.list":
		packs, err := library.Local()
		if err != nil {
			return "", err
		}
		out := make([]map[string]any, 0, len(packs))
		for _, p := range packs {
			out = append(out, map[string]any{"id": p.ID, "name": p.Name, "files": p.Files,
				"bytes": p.Bytes, "path": p.Path})
		}
		return jsonString(out), nil
	case "library.import":
		if err := s.ImportAudio(str(args["path"]), str(args["track"])); err != nil {
			return "", err
		}
		return "imported", nil
	case "undo":
		if s.Undo() {
			return "undone", nil
		}
		return "", fmt.Errorf("nothing to undo")
	case "redo":
		if s.Redo() {
			return "redone", nil
		}
		return "", fmt.Errorf("nothing to redo")
	case "instrument.params":
		id := str(args["instrument"])
		if id == "" {
			id = "wisp.synth"
		}
		return jsonString(sound.InstrumentSpecs(id)), nil
	case "record.start":
		o := RecordOptions{CountIn: -1}
		if _, has := args["countin"]; has {
			o.CountIn = int(toFloat(args["countin"]))
		}
		if _, has := args["device"]; has {
			id := int(toFloat(args["device"]))
			o.Audio = &id
		}
		if _, has := args["midi"]; has {
			id := int(toFloat(args["midi"]))
			o.MIDI = &id
		}
		if _, has := args["from"]; has {
			v := toFloat(args["from"])
			o.From = &v
		}
		if _, has := args["to"]; has {
			v := toFloat(args["to"])
			o.To = &v
		}
		return s.RecordStartOpts(o)
	case "record.stop":
		return s.RecordStop()
	case "metronome":
		on := !s.proj.Metronome.Enabled
		if _, has := args["on"]; has {
			on = toBool(args["on"])
		}
		s.SetMetronome(on, toFloat(args["level"]))
		return fmt.Sprintf("metronome=%v level=%.2f", s.proj.Metronome.Enabled, s.proj.Metronome.Level), nil
	case "midi.feed":
		key := int(toFloat(args["key"]))
		if name := str(args["note"]); name != "" {
			if k := model.ParseNoteName(name); k >= 0 {
				key = k
			}
		}
		if key <= 0 || key > 127 {
			return "", fmt.Errorf("midi.feed needs --arg note=C4 or --arg key=60")
		}
		vel := toFloat(args["vel"])
		if vel <= 0 {
			vel = 0.8
		}
		ev := audio.MIDIEvent{Status: 0x90, Data1: byte(key), Data2: byte(math.Round(vel * 127))}
		if toBool(args["off"]) {
			ev.Status = 0x80
		}
		if err := s.FeedMIDI(ev); err != nil {
			return "", err
		}
		return fmt.Sprintf("midi %d vel %.2f", key, vel), nil
	case "input.list":
		dev := s.Devices()
		return jsonString(map[string]any{
			"audio":    audio.ListInputs(),
			"midi":     audio.ListMIDIInputs(),
			"selected": dev,
		}), nil
	case "input.use":
		dev := s.Devices()
		if _, has := args["audio"]; has {
			dev.Audio = int(toFloat(args["audio"]))
		}
		if _, has := args["midi"]; has {
			dev.MIDI = int(toFloat(args["midi"]))
		}
		if _, has := args["monitor"]; has {
			dev.Monitor = toBool(args["monitor"])
		}
		if _, has := args["countin"]; has {
			dev.CountIn = int(toFloat(args["countin"]))
		}
		if _, has := args["latency"]; has {
			dev.LatencyMs = int(toFloat(args["latency"]))
		}
		if dev.CountIn < 0 {
			dev.CountIn = 0
		}
		if dev.CountIn > 4 {
			dev.CountIn = 4
		}
		if dev.LatencyMs < 0 {
			dev.LatencyMs = 0
		}
		if dev.LatencyMs > 500 {
			dev.LatencyMs = 500
		}
		s.SetDevices(dev)
		s.engine.Monitor(dev.Monitor)
		d := s.Devices()
		return fmt.Sprintf("audio=%d midi=%d monitor=%v countin=%d latency=%dms", d.Audio, d.MIDI, d.Monitor, d.CountIn, d.LatencyMs), nil
	case "monitor":
		on := !s.Devices().Monitor
		if _, has := args["on"]; has {
			on = toBool(args["on"])
		}
		s.SetMonitor(on)
		return fmt.Sprintf("monitor=%v", on), nil
	case "input.level":
		return jsonString(map[string]any{"peak": s.engine.MonitorLevel(), "monitor": s.engine.Monitoring()}), nil
	case "output.list":
		d := s.Devices()
		return jsonString(map[string]any{
			"preference": d.Backend,
			"device":     d.Output,
			"active":     s.engine.BackendName(),
			"latencyMs":  int(s.OutputLatency().Milliseconds()),
			"backends":   []string{"auto", "asio", "wasapi", "waveout"},
			"endpoints":  audio.OutputEndpoints(),
			"asio":       audio.CurrentASIO(),
			"drivers":    audio.ASIODriverNames(),
		}), nil
	case "output.use":
		d := s.Devices()
		if v := strings.TrimSpace(str(args["backend"])); v != "" {
			switch strings.ToLower(v) {
			case "auto", "asio", "wasapi", "waveout":
				d.Backend = strings.ToLower(v)
			default:
				return "", fmt.Errorf("unknown backend %q (auto, asio, wasapi, waveout)", v)
			}
		}
		if _, has := args["device"]; has {
			d.Output = int(toFloat(args["device"]))
			if d.Output < -1 {
				d.Output = -1
			}
		}
		s.SetBackend(d.Backend, d.Output)
		note := ""
		if s.engine.Playing() {
			note = " (takes effect on the next start)"
		}
		return fmt.Sprintf("backend=%s device=%d%s", d.Backend, d.Output, note), nil
	}
	return "", fmt.Errorf("unknown command %q", name)
}

func resolveTrack(s *Session, args map[string]any) string {
	if v := str(args["track"]); v != "" {
		if s.proj.Track(v) != nil {
			return v
		}
		for _, t := range s.proj.Tracks {
			if strings.EqualFold(t.Name, v) {
				return t.ID
			}
		}
		return v
	}
	return s.SelTrack
}

func defaultRenderPath(name string) string {
	return strings.ReplaceAll(name, " ", "_") + ".wav"
}

func (s *Session) stateJSON() string {
	type track struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Kind  string  `json:"kind"`
		Vol   float64 `json:"volume"`
		Pan   float64 `json:"pan"`
		Mute  bool    `json:"mute"`
		Solo  bool    `json:"solo"`
		Clips int     `json:"clips"`
		FX    int     `json:"fx"`
	}
	out := struct {
		Project string   `json:"project"`
		Path    string   `json:"path"`
		BPM     float64  `json:"bpm"`
		Beat    float64  `json:"beat"`
		Playing bool     `json:"playing"`
		Dirty   bool     `json:"dirty"`
		Loop    model.Loop `json:"loop"`
		Metronome model.Metronome `json:"metronome"`
		Recording bool   `json:"recording"`
		Input     struct {
			Devices DeviceSettings `json:"devices"`
			Monitor bool           `json:"monitor"`
			Peak    float32        `json:"peak"`
			CountIn int            `json:"countInLeft"`
			CountInTotal int       `json:"countInTotal"`
			OutputLatencyMs int     `json:"outputLatencyMs"`
			PunchToLoop bool        `json:"punchToLoop"`
		} `json:"input"`
		Output struct {
			Backend   string          `json:"backend"`
			Device    int             `json:"device"`
			Active    string          `json:"active"`
			LatencyMs int             `json:"latencyMs"`
			ASIO      audio.ASIOStatus `json:"asio"`
		} `json:"output"`
		Tracks  []track  `json:"tracks"`
	}{Project: s.proj.Name, Path: s.path, BPM: s.proj.BPM, Beat: s.engine.Beat(),
		Playing: s.engine.Playing(), Dirty: s.dirty, Loop: s.proj.Loop,
		Metronome: s.proj.Metronome, Recording: s.Recording()}
	out.Input.Devices = s.Devices()
	out.Input.Monitor = s.engine.Monitoring()
	out.Input.Peak = s.engine.MonitorLevel()
	out.Input.CountIn, out.Input.CountInTotal = s.CountIn()
	out.Input.OutputLatencyMs = int(s.OutputLatency().Milliseconds())
	out.Input.PunchToLoop = s.PunchToLoop()
	dev := s.Devices()
	out.Output.Backend = dev.Backend
	out.Output.Device = dev.Output
	out.Output.Active = s.engine.BackendName()
	out.Output.LatencyMs = int(s.OutputLatency().Milliseconds())
	out.Output.ASIO = audio.CurrentASIO()
	for _, t := range s.proj.Tracks {
		out.Tracks = append(out.Tracks, track{ID: t.ID, Name: t.Name, Kind: string(t.Kind),
			Vol: t.Volume, Pan: t.Pan, Mute: t.Mute, Solo: t.Solo, Clips: len(t.Clips), FX: len(t.FX)})
	}
	return jsonString(out)
}

func (s *Session) pluginsJSON() string {
	type row struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Source string `json:"source"`
	}
	var rows []row
	for _, d := range s.reg.List("") {
		rows = append(rows, row{ID: d.ID, Name: d.Name, Kind: string(d.Kind), Source: d.Source})
	}
	return jsonString(map[string]any{"plugins": rows, "errors": s.reg.Errors(), "dir": s.reg.ScannedDir()})
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x == "true" || x == "1" || x == "on"
	}
	return false
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}
