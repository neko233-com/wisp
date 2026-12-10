// Package cli implements the `wisp` command line: project inspection, command
// execution, offline render, import and DAW-format conversion, all headless.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/formats"
	"github.com/neko233-com/wisp/internal/library"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/session"
)

// Version is the CLI and app version. tools/package.ps1 stamps it from
// mygo.json with -ldflags -X, so this default only shows in a bare `go build`
// and the release version has exactly one source.
var Version = "0.0.0-dev"

const usage = `wisp — agent-native audio workstation CLI

usage:
  wisp version
  wisp new <name.wisp> [--bpm 120] [--tracks 2]
  wisp demo list
  wisp demo <id> [-o <name.wisp>]
  wisp state <project.wisp> [--json]
  wisp exec <project.wisp> <command> [--arg key=value ...] [--args '<json>'] [--save]
  wisp render <project.wisp> [-o out.wav] [--from beat] [--to beat]
  wisp import <audio.wav> <project.wisp> [--track <name>]
  wisp convert <input> <output.wisp|output.wav|output.mid|output.rpp>
  wisp plugins [--dir <folder>] [--json]
  wisp input list [--json]
  wisp record <out.wav> [--seconds 5] [--device 0]
  wisp library list|index|search <q>|get <id>|--all|rm <id>|path

formats: .wisp (native), .rpp (Reaper), .mid/.midi (SMF), .als (Ableton),
         .wav/.aiff (audio import)

commands accept the same names as the GUI console and the agent bridge, e.g.
  wisp exec song.wisp bpm.set --arg bpm=128 --save
  wisp exec song.wisp track.add --arg name=Bass --arg kind=midi --save
  wisp exec song.wisp clip.split --arg track=trk-1 --arg clip=clp-2 --arg at=8 --save
  wisp exec song.wisp send.add --arg track=trk-1 --arg target=trk-9 --arg level=0.4 --save
  wisp exec song.wisp state

editing (all take --save to write the project back):
  clip.split <track> <clip> <at beat>     clip.duplicate <track> <clip> <at>
  clip.move <track> <clip> <to track> <start>
  clip.resize <track> <clip> <length>     clip.set <track> <clip> [--gain --fadein ...]
  clip.bounce <track> <clip>              freeze to audio; undo restores the notes
  note.list <track> <clip>                note.set <track> <clip> <index> [--key --start ...]
  note.delete <track> <clip> <index>
  fx.param <target> <index> <name> <value>  fx.mix <target> <index> <value>
  fx.bypass <target> <index> <on|off>     instrument.set <track> <plugin>
  send.add <track> <target bus> <level>   send.set <track> <index> [--level --pre]
  send.remove <track> <index>
  automation.set <track> <param> <beat> <value>   automation.remove <track> <param> <beat>
  automation.clear <track> <param>
  timesig.set <num> <den>                 master.gain <value>
  track.duplicate <track>                 track.move <track> <index>
  track.flag <track> <mute|solo|arm> <on|off>   track.mix <track> [--volume --pan]
  clip.stretch <track> <clip> <ratio>     clip.pitch <track> <clip> <semitones>
  record.start [--arg countin=1] [--arg device=N] [--arg from=8 --arg to=16]
  record.stop
  metronome [--arg on=true] [--arg level=0.6]
  midi.feed <note|key> [--vel] [--off]    (records while record.start is open)
  input.list                              input.use [--arg audio=0 --arg midi=1 --arg latency=20]
  monitor [--arg on=true]                 input.level
  output.list                             output.use [--arg backend=wasapi --arg device=1]

audio output is picked per machine: asio → wasapi → waveout when backend=auto.
  wisp input list [--json]                # capture, MIDI, output endpoints, ASIO drivers
  the stack and the WASAPI endpoint live in %AppData%\Wisp\devices.json;
  WISP_AUDIO and WISP_AUDIO_DEVICE override them for one run. A device at another
  rate than the project is resampled at the edge, so the song keeps its rate.
  wisp record take.wav --seconds 5         # straight capture, no project needed
  the chosen endpoint, monitor, count-in and latency live in
  %AppData%\Wisp\devices.json, per machine — a project moved to another laptop
  keeps its notes, not its mic. Latency pulls a take earlier so it lands where it
  was played; --arg device=N overrides the endpoint for one take only.

the sample library is separate from the binary: it lives in a public GitHub
repo and is downloaded on demand, never bundled.
  wisp library index            # what is available
  wisp library get neon-kit     # into %AppData%\Wisp\library
`

// Run is the process entry point; it returns the exit code.
func Run(args []string) int {
	return RunIO(args, os.Stdout, os.Stderr)
}

// RunIO runs with explicit streams so tests can capture output.
func RunIO(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(out, "wisp %s\n", Version)
		return 0
	case "new":
		return cmdNew(rest, out, errw)
	case "demo", "demos":
		return cmdDemo(rest, out, errw)
	case "state":
		return cmdState(rest, out, errw)
	case "exec":
		return cmdExec(rest, out, errw)
	case "render":
		return cmdRender(rest, out, errw)
	case "import":
		return cmdImport(rest, out, errw)
	case "convert":
		return cmdConvert(rest, out, errw)
	case "plugins":
		return cmdPlugins(rest, out, errw)
	case "input", "devices":
		return cmdInput(rest, out, errw)
	case "record", "take":
		return cmdRecord(rest, out, errw)
	case "library", "lib":
		return cmdLibrary(rest, out, errw)
	default:
		fmt.Fprintf(errw, "wisp: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

// cmdLibrary drives the optional sample library: local packs, the remote index,
// and installs into %AppData%\Wisp\library.
func cmdLibrary(args []string, out, errw io.Writer) int {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}
	switch sub {
	case "", "list", "ls":
		packs, err := library.Local()
		if err != nil {
			fmt.Fprintf(errw, "wisp: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "%s\n", library.Root())
		if len(packs) == 0 {
			fmt.Fprintln(out, "  no packs installed — try: wisp library index")
			return 0
		}
		for _, p := range packs {
			fmt.Fprintf(out, "  %-18s %-22s %d files  %s\n", p.ID, p.Name, p.Files, library.MB(p.Bytes))
		}
		return 0
	case "path":
		fmt.Fprintln(out, library.Root())
		return 0
	case "index":
		asJSON := hasFlag(args, "--json")
		idx, err := library.FetchIndex(context.Background())
		if err != nil {
			fmt.Fprintf(errw, "wisp: %v\n", err)
			return 1
		}
		if asJSON {
			blob, _ := json.MarshalIndent(idx, "", "  ")
			fmt.Fprintln(out, string(blob))
			return 0
		}
		fmt.Fprintf(out, "%s  v%s  %s\n%s\n", idx.Name, idx.Version, idx.Updated, library.IndexURL())
		for _, p := range idx.Packs {
			have := ""
			if _, ok := library.InstalledPack(p.ID); ok {
				have = "  [installed]"
			}
			fmt.Fprintf(out, "  %-18s %-22s %-8s %d files  %s%s\n", p.ID, p.Name, p.Kind, p.Files, library.MB(p.Bytes), have)
		}
		return 0
	case "search":
		if len(args) == 0 {
			fmt.Fprintln(errw, "usage: wisp library search <query>")
			return 2
		}
		idx, err := library.FetchIndex(context.Background())
		if err != nil {
			fmt.Fprintf(errw, "wisp: %v\n", err)
			return 1
		}
		for _, p := range idx.Search(strings.Join(args, " ")) {
			fmt.Fprintf(out, "  %-18s %-22s %-8s %s\n", p.ID, p.Name, p.Kind, library.MB(p.Bytes))
		}
		return 0
	case "get", "install":
		if len(args) == 0 {
			fmt.Fprintln(errw, "usage: wisp library get <id>|--all")
			return 2
		}
		idx, err := library.FetchIndex(context.Background())
		if err != nil {
			fmt.Fprintf(errw, "wisp: %v\n", err)
			return 1
		}
		wanted := args
		if args[0] == "--all" {
			wanted = nil
			for _, p := range idx.Packs {
				wanted = append(wanted, p.ID)
			}
		}
		failed := 0
		for _, id := range wanted {
			e, ok := idx.Find(id)
			if !ok {
				fmt.Fprintf(errw, "  ! %s: not in the index\n", id)
				failed++
				continue
			}
			inst, err := library.Install(context.Background(), e)
			if err != nil {
				fmt.Fprintf(errw, "  ! %s: %v\n", id, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "  %s  %d files  %s  →  %s\n", inst.ID, inst.Files, library.MB(inst.Bytes), inst.Path)
		}
		if failed > 0 {
			return 1
		}
		return 0
	case "rm", "remove":
		if len(args) == 0 {
			fmt.Fprintln(errw, "usage: wisp library rm <id>")
			return 2
		}
		if err := library.Remove(args[0]); err != nil {
			fmt.Fprintf(errw, "wisp: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "removed %s\n", args[0])
		return 0
	default:
		fmt.Fprintf(errw, "wisp: unknown library command %q\n\n%s", sub, usage)
		return 2
	}
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func cmdNew(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "wisp new: project path required")
		return 2
	}
	path := args[0]
	bpm := 120.0
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--bpm":
			if i+1 < len(args) {
				i++
				if v, err := strconv.ParseFloat(args[i], 64); err == nil {
					bpm = v
				}
			}
		}
	}
	p := model.NewProject(strings.TrimSuffix(filepath.Base(path), model.Ext))
	p.BPM = bpm
	path = model.EnsureExt(path)
	if err := model.Save(path, p); err != nil {
		fmt.Fprintf(errw, "wisp new: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "created %s (%.0f BPM)\n", path, bpm)
	return 0
}

func cmdDemo(args []string, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "list" {
		for _, d := range demo.All() {
			fmt.Fprintf(out, "%-16s %3.0f BPM  %d bars  %s\n", d.ID, d.BPM, d.Bars, d.Description)
		}
		return 0
	}
	id := args[0]
	p, ok := demo.ByID(id)
	if !ok {
		fmt.Fprintf(errw, "wisp demo: no demo %q\n", id)
		return 1
	}
	target := id + model.Ext
	for i := 1; i < len(args); i++ {
		if (args[i] == "-o" || args[i] == "--out") && i+1 < len(args) {
			target = args[i+1]
			i++
		}
	}
	target = model.EnsureExt(target)
	if err := model.Save(target, p); err != nil {
		fmt.Fprintf(errw, "wisp demo: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "wrote %s\n", target)
	return 0
}

func openSession(path string) (*session.Session, error) {
	reg := plugins.NewRegistry()
	reg.Scan(plugins.PluginRoot())
	s := session.New(reg)
	if err := s.Open(path); err != nil {
		return nil, err
	}
	return s, nil
}

func cmdState(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "wisp state: project path required")
		return 2
	}
	s, err := openSession(args[0])
	if err != nil {
		fmt.Fprintf(errw, "wisp state: %v\n", err)
		return 1
	}
	text, err := s.ExecLocal("state", nil)
	if err != nil {
		fmt.Fprintf(errw, "wisp state: %v\n", err)
		return 1
	}
	fmt.Fprintln(out, text)
	return 0
}

func cmdExec(args []string, out, errw io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(errw, "wisp exec: need <project.wisp> <command>")
		return 2
	}
	path, name := args[0], args[1]
	kv := map[string]any{}
	save := false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--arg", "-a":
			if i+1 < len(args) {
				i++
				k, v, ok := strings.Cut(args[i], "=")
				if !ok {
					fmt.Fprintf(errw, "wisp exec: --arg wants key=value, got %q\n", args[i])
					return 2
				}
				kv[k] = coerce(v)
			}
		case "--args":
			if i+1 < len(args) {
				i++
				var m map[string]any
				if err := json.Unmarshal([]byte(args[i]), &m); err != nil {
					fmt.Fprintf(errw, "wisp exec: bad --args json: %v\n", err)
					return 2
				}
				for k, v := range m {
					kv[k] = v
				}
			}
		case "--save":
			save = true
		}
	}
	s, err := openSession(path)
	if err != nil {
		fmt.Fprintf(errw, "wisp exec: %v\n", err)
		return 1
	}
	result, err := s.ExecLocal(name, kv)
	if err != nil {
		fmt.Fprintf(errw, "wisp exec: %v\n", err)
		return 1
	}
	if result != "" {
		fmt.Fprintln(out, result)
	}
	if save {
		if _, err := s.SaveAs(path); err != nil {
			fmt.Fprintf(errw, "wisp exec: save: %v\n", err)
			return 1
		}
	}
	return 0
}

// coerce turns "128", "0.8", "true" into typed JSON values, else keeps text.
func coerce(v string) any {
	if v == "true" {
		return true
	}
	if v == "false" {
		return false
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return n
	}
	return v
}

func cmdRender(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "wisp render: project path required")
		return 2
	}
	path := args[0]
	target := strings.TrimSuffix(filepath.Base(path), model.Ext) + ".wav"
	for i := 1; i < len(args); i++ {
		if (args[i] == "-o" || args[i] == "--out") && i+1 < len(args) {
			target = args[i+1]
			i++
		}
	}
	s, err := openSession(path)
	if err != nil {
		fmt.Fprintf(errw, "wisp render: %v\n", err)
		return 1
	}
	// mp3 is a delivery format, not an engine feature: render the wav, then
	// transcode it. A missing ffmpeg is a clear error, never a silent wav.
	mp3 := strings.EqualFold(filepath.Ext(target), ".mp3")
	wavTarget := target
	if mp3 {
		wavTarget = strings.TrimSuffix(target, filepath.Ext(target)) + ".tmp.wav"
		defer os.Remove(wavTarget)
	}
	sec, err := s.Export(wavTarget)
	if err != nil {
		fmt.Fprintf(errw, "wisp render: %v\n", err)
		return 1
	}
	if mp3 {
		if err := formats.ToMP3(wavTarget, target); err != nil {
			fmt.Fprintf(errw, "wisp render: %v\n", err)
			return 1
		}
	}
	info, _ := os.Stat(target)
	mb := 0.01
	if info != nil {
		mb = float64(info.Size()) / (1024 * 1024)
	}
	fmt.Fprintf(out, "rendered %s  %.1fs  %.2f MB\n", target, sec, mb)
	return 0
}

func cmdImport(args []string, out, errw io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(errw, "wisp import: need <audio> <project.wisp>")
		return 2
	}
	audio, proj := args[0], args[1]
	track := ""
	for i := 2; i < len(args); i++ {
		if args[i] == "--track" && i+1 < len(args) {
			track = args[i+1]
			i++
		}
	}
	s, err := openSession(proj)
	if err != nil {
		fmt.Fprintf(errw, "wisp import: %v\n", err)
		return 1
	}
	if err := s.ImportAudio(audio, track); err != nil {
		fmt.Fprintf(errw, "wisp import: %v\n", err)
		return 1
	}
	if _, err := s.SaveAs(proj); err != nil {
		fmt.Fprintf(errw, "wisp import: save: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "imported %s into %s\n", filepath.Base(audio), proj)
	return 0
}

func cmdConvert(args []string, out, errw io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(errw, "wisp convert: need <input> <output>")
		return 2
	}
	src, dst := args[0], args[1]
	p, err := formats.Import(src)
	if err != nil {
		fmt.Fprintf(errw, "wisp convert: %v\n", err)
		return 1
	}
	if strings.EqualFold(filepath.Ext(dst), ".wav") {
		reg := plugins.NewRegistry()
		reg.Scan(plugins.PluginRoot())
		sec, err := renderProject(p, reg, dst)
		if err != nil {
			fmt.Fprintf(errw, "wisp convert: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "converted %s → %s (%.1fs)\n", filepath.Base(src), dst, sec)
		return 0
	}
	if err := formats.Export(p, dst); err != nil {
		fmt.Fprintf(errw, "wisp convert: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "converted %s → %s (%d tracks)\n", filepath.Base(src), dst, len(p.Tracks))
	return 0
}

// cmdInput lists what a machine can capture from. An empty list is a valid
// answer, not an error: it is how an agent learns the machine is headless.
func cmdInput(args []string, out, errw io.Writer) int {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}
	switch sub {
	case "list", "ls":
		caps := audio.ListInputs()
		midi := audio.ListMIDIInputs()
		sel := session.LoadDeviceSettings()
		if hasFlag(args, "--json") {
			blob, _ := json.MarshalIndent(map[string]any{
				"capture": caps, "midi": midi, "selected": sel,
				"outputs": audio.OutputEndpoints(), "asio": audio.ASIODriverNames(),
			}, "", "  ")
			fmt.Fprintln(out, string(blob))
			return 0
		}
		fmt.Fprintln(out, "capture:")
		if len(caps) == 0 {
			fmt.Fprintln(out, "  (none — record.start will fail with ErrNoInputDevice)")
		}
		for _, d := range caps {
			def := ""
			if d.Default {
				def = "  [default]"
			}
			if d.ID == sel.Audio {
				def += "  [selected]"
			}
			fmt.Fprintf(out, "  %-3d %-40s %d ch%s\n", d.ID, d.Name, d.Channels, def)
		}
		fmt.Fprintln(out, "midi in:")
		if len(midi) == 0 {
			fmt.Fprintln(out, "  (none — use midi.feed, or connect a controller)")
		}
		for _, d := range midi {
			def := ""
			if d.Default {
				def = "  [default]"
			}
			if d.ID == sel.MIDI {
				def += "  [selected]"
			}
			fmt.Fprintf(out, "  %-3d %-40s%s\n", d.ID, d.Name, def)
		}
		if sel.CountIn > 0 || sel.Monitor || sel.LatencyMs > 0 {
			fmt.Fprintf(out, "count-in: %d bar(s)   monitor: %v   latency: %d ms\n", sel.CountIn, sel.Monitor, sel.LatencyMs)
		}
		// Playback lives on the same page: which stack would carry the mix is the
		// first thing to check when a take is quiet or late.
		fmt.Fprintf(out, "output: %s", sel.Backend)
		if sel.Backend == "auto" {
			fmt.Fprint(out, "  (asio → wasapi → waveout)")
		}
		if sel.Output >= 0 {
			fmt.Fprintf(out, "  endpoint %d", sel.Output)
		}
		fmt.Fprintln(out)
		for _, d := range audio.OutputEndpoints() {
			def := ""
			if d.Default {
				def += "  [default]"
			}
			if d.ID == sel.Output {
				def += "  [selected]"
			}
			fmt.Fprintf(out, "  %-3d %-40s%s\n", d.ID, d.Name, def)
		}
		asio := audio.ASIODriverNames()
		fmt.Fprintln(out, "asio drivers:")
		if len(asio) == 0 {
			fmt.Fprintln(out, "  (none installed — ASIO is skipped, WASAPI carries the mix)")
		}
		for _, name := range asio {
			fmt.Fprintf(out, "  %s\n", name)
		}
		return 0
	default:
		fmt.Fprintf(errw, "wisp input: unknown command %q\n", sub)
		return 2
	}
}

// cmdRecord captures straight to a wav without a project. It is the shortest
// path from a microphone to a file an agent can import: no transport, no
// document, no window.
func cmdRecord(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "wisp record: output path required")
		return 2
	}
	target := args[0]
	seconds := 5.0
	device := -1
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--seconds", "-s":
			if i+1 < len(args) {
				i++
				if v, err := strconv.ParseFloat(args[i], 64); err == nil && v > 0 {
					seconds = v
				}
			}
		case "--device", "-d":
			if i+1 < len(args) {
				i++
				if v, err := strconv.Atoi(args[i]); err == nil {
					device = v
				}
			}
		}
	}
	if device < 0 {
		// No --device on the line: use the machine's remembered endpoint, the
		// same one the window and `wisp exec record.start` would open.
		device = session.LoadDeviceSettings().Audio
	}
	in, err := audio.OpenInput(device, 48000)
	if err != nil {
		fmt.Fprintf(errw, "wisp record: %v\n", err)
		return 1
	}
	defer in.Stop()
	sr := in.SampleRate()
	want := int(seconds * float64(sr))
	data := make([]float32, 0, want*2)
	for len(data) < want*2 {
		block, err := in.Read()
		if err != nil {
			break
		}
		data = append(data, block...)
	}
	if len(data) > want*2 {
		data = data[:want*2]
	}
	if len(data) == 0 {
		fmt.Fprintln(errw, "wisp record: the device returned no samples")
		return 1
	}
	if err := audio.WriteWAV(target, data, sr); err != nil {
		fmt.Fprintf(errw, "wisp record: %v\n", err)
		return 1
	}
	frames := len(data) / 2
	got := float64(frames) / float64(sr)
	if got+0.5 < seconds {
		fmt.Fprintf(errw, "wisp record: device stopped early at %.2fs of %.2fs\n", got, seconds)
	}
	mb := 0.01
	if info, err := os.Stat(target); err == nil {
		mb = float64(info.Size()) / (1024 * 1024)
	}
	fmt.Fprintf(out, "recorded %s  %.2fs  %.2f MB\n", target, got, mb)
	return 0
}

func cmdPlugins(args []string, out, errw io.Writer) int {	dir := ""
	asJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			if i+1 < len(args) {
				dir = args[i+1]
				i++
			}
		case "--json":
			asJSON = true
		}
	}
	if dir == "" {
		dir = plugins.PluginRoot()
	}
	reg := plugins.NewRegistry()
	reg.Scan(dir)
	if asJSON {
		type row struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Source string `json:"source"`
		}
		rows := []row{}
		for _, d := range reg.List("") {
			rows = append(rows, row{d.Info.ID, d.Info.Name, string(d.Info.Kind), d.Source})
		}
		blob, _ := json.MarshalIndent(map[string]any{"dir": dir, "plugins": rows, "errors": reg.Errors()}, "", "  ")
		fmt.Fprintln(out, string(blob))
		return 0
	}
	fmt.Fprintf(out, "%s\n", dir)
	for _, d := range reg.List("") {
		fmt.Fprintf(out, "  %-18s %-10s %s (%s)\n", d.Info.ID, d.Info.Name, d.Source, d.Info.Version)
	}
	for _, e := range reg.Errors() {
		fmt.Fprintf(errw, "  ! %s: %s\n", e.Path, e.Err)
	}
	return 0
}

// renderProject renders a project with a fresh engine, without a session.
func renderProject(p *model.Project, reg *plugins.Registry, dst string) (float64, error) {
	s := session.New(reg)
	// Replacing the session project keeps engine setup and loop handling in one
	// place instead of duplicating it in the CLI.
	if err := s.OpenProject(p); err != nil {
		return 0, err
	}
	return s.Export(dst)
}
