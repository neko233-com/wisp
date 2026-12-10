package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cliRPP = `<REAPER_PROJECT 0.1 "7.0" 0
  TEMPO 132 4 4
  <TRACK
    NAME "Agent Bass"
    VOLPAN 0.75 0 1 -1 1
    <ITEM
      POSITION 0
      LENGTH 4
      NAME "Loop"
      <SOURCE MIDI
        HASDATA 1 960 QN
        E 0 90 28 70
        E 480 80 28 00
        E 960 90 28 60
        E 1440 80 28 00
      >
    >
  >
>
`

func writeRPP(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "in.rpp")
	if err := os.WriteFile(path, []byte(cliRPP), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunIO(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionAndHelp(t *testing.T) {
	code, out, _ := run(t, "version")
	if code != 0 || !strings.Contains(out, Version) {
		t.Fatalf("version = %d %q", code, out)
	}
	code, out, _ = run(t, "help")
	if code != 0 || !strings.Contains(out, "wisp exec") {
		t.Fatalf("help = %d %q", code, out)
	}
	if code, _, _ := run(t, "nope"); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
}

func TestDemoListAndWrite(t *testing.T) {
	code, out, _ := run(t, "demo", "list")
	if code != 0 || !strings.Contains(out, "neon-drive") {
		t.Fatalf("demo list = %d %q", code, out)
	}
	target := filepath.Join(t.TempDir(), "d.wisp")
	if code, _, errs := run(t, "demo", "cinematic-drift", "-o", target); code != 0 {
		t.Fatalf("demo write failed: %s", errs)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
}

// TestConvertStateExecRender is the agent workflow: convert a Reaper project,
// inspect it, change the tempo, save, then bounce audio.
func TestConvertStateExecRender(t *testing.T) {
	in := writeRPP(t)
	dir := t.TempDir()
	proj := filepath.Join(dir, "song.wisp")
	wav := filepath.Join(dir, "song.wav")

	if code, _, errs := run(t, "convert", in, proj); code != 0 {
		t.Fatalf("convert failed: %s", errs)
	}
	code, out, errs := run(t, "state", proj)
	if code != 0 {
		t.Fatalf("state failed: %s", errs)
	}
	if !strings.Contains(out, "Agent Bass") || !strings.Contains(out, "132") {
		t.Fatalf("state = %q", out)
	}

	if code, _, errs := run(t, "exec", proj, "bpm.set", "--arg", "bpm=140", "--save"); code != 0 {
		t.Fatalf("exec bpm.set failed: %s", errs)
	}
	_, out, _ = run(t, "state", proj)
	if !strings.Contains(out, "140") {
		t.Fatalf("bpm not saved: %q", out)
	}

	code, out, errs = run(t, "render", proj, "-o", wav)
	if code != 0 {
		t.Fatalf("render failed: %s", errs)
	}
	info, err := os.Stat(wav)
	if err != nil {
		t.Fatalf("wav missing: %v", err)
	}
	if info.Size() < 100_000 {
		t.Fatalf("wav too small: %d bytes (%s)", info.Size(), out)
	}
	if !strings.Contains(out, "rendered") {
		t.Fatalf("render output = %q", out)
	}
}

func TestExecNoteAndClip(t *testing.T) {
	in := writeRPP(t)
	proj := filepath.Join(t.TempDir(), "edit.wisp")
	if code, _, errs := run(t, "convert", in, proj); code != 0 {
		t.Fatalf("convert: %s", errs)
	}
	code, _, errs := run(t, "exec", proj, "track.add", "--arg", "name=Pad", "--arg", "kind=midi", "--save")
	if code != 0 {
		t.Fatalf("track.add: %s", errs)
	}
	_, out, _ := run(t, "state", proj)
	if !strings.Contains(out, "Pad") {
		t.Fatalf("new track missing: %q", out)
	}
}

func TestPlugins(t *testing.T) {
	code, out, _ := run(t, "plugins", "--json")
	if code != 0 {
		t.Fatalf("plugins exit = %d", code)
	}
	if !strings.Contains(out, "wisp.eq") || !strings.Contains(out, "wisp.reverb") {
		t.Fatalf("plugins json = %q", out)
	}
}

func TestInputListIsReadable(t *testing.T) {
	// The machine may have no device at all; the command must still answer and
	// the JSON must parse, because that is how an agent checks for input.
	code, out, errs := run(t, "input", "list", "--json")
	if code != 0 {
		t.Fatalf("input list exit = %d: %s", code, errs)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("input list json: %v\n%s", err, out)
	}
	if _, ok := v["capture"]; !ok {
		t.Fatalf("missing capture key: %s", out)
	}
	if _, ok := v["midi"]; !ok {
		t.Fatalf("missing midi key: %s", out)
	}
}

func TestRenderMissingFile(t *testing.T) {
	if code, _, _ := run(t, "render", "does-not-exist.wisp"); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if code, _, _ := run(t, "exec", "x.wisp"); code != 2 {
		t.Fatalf("usage exit = %d, want 2", code)
	}
}
