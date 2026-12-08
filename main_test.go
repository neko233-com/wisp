package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/session"
)

// TestSessionDemoExport renders a demo end to end and checks the round trip
// through the .wisp project format.
func TestSessionDemoExport(t *testing.T) {
	reg := plugins.NewRegistry()
	s := session.New(reg)
	if err := s.LoadDemo("neon-drive"); err != nil {
		t.Fatalf("load demo: %v", err)
	}
	if n := len(s.Project().Tracks); n != 4 {
		t.Fatalf("demo tracks = %d, want 4", n)
	}
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "neon.wav")
	dur, err := s.Export(wavPath)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if dur < 5 {
		t.Fatalf("exported %.2fs, expected a full loop", dur)
	}
	info, err := os.Stat(wavPath)
	if err != nil || info.Size() < 100_000 {
		t.Fatalf("wav too small: %v %d", err, info.Size())
	}

	projPath := filepath.Join(dir, "neon.wisp")
	if _, err := s.SaveAs(projPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	s2 := session.New(reg)
	if err := s2.Open(projPath); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(s2.Project().Tracks) != 4 {
		t.Fatalf("tracks after reopen = %d", len(s2.Project().Tracks))
	}
	if got := s2.Project().BPM; got != 124 {
		t.Fatalf("bpm after reopen = %.1f", got)
	}
}

// TestSessionCommands covers the command surface the agent bridge exposes.
func TestSessionCommands(t *testing.T) {
	reg := plugins.NewRegistry()
	s := session.New(reg)
	out, err := s.ExecLocal("demo.load", map[string]any{"id": "berlin-deep"})
	if err != nil {
		t.Fatalf("demo.load: %v", err)
	}
	if out == "" {
		t.Fatal("demo.load returned empty output")
	}
	if _, err := s.ExecLocal("bpm.set", map[string]any{"bpm": 126}); err != nil {
		t.Fatalf("bpm.set: %v", err)
	}
	if s.Project().BPM != 126 {
		t.Fatalf("bpm = %.1f", s.Project().BPM)
	}
	if _, err := s.ExecLocal("track.add", map[string]any{"name": "Agent Bus", "kind": "bus"}); err != nil {
		t.Fatalf("track.add: %v", err)
	}
	if n := len(s.Project().Tracks); n != 4 {
		t.Fatalf("tracks = %d, want 4", n)
	}
	if _, err := s.ExecLocal("fx.add", map[string]any{"plugin": "wisp.reverb", "track": 0}); err != nil {
		t.Fatalf("fx.add: %v", err)
	}
	if _, err := s.ExecLocal("state", nil); err != nil {
		t.Fatalf("state: %v", err)
	}
}
