package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecPluginScan(t *testing.T) {
	r := NewRegistry()
	r.Scan("../../examples/plugins")
	d, ok := r.Get("wisp.py-drive")
	if !ok {
		t.Fatalf("not registered; errors=%v", r.Errors())
	}
	proc, err := d.New()
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	defer proc.Close()
	proc.Prepare(48000)
	buf := make([]float32, 512*2)
	for i := range buf {
		buf[i] = 0.4
	}
	proc.Process(buf, 512, Context{SampleRate: 48000, BPM: 124, Frames: 512})
	t.Logf("first=%v last=%v", buf[0], buf[len(buf)-1])
	if buf[0] == 0.4 {
		t.Fatalf("plugin did not process audio; registry errors=%v", r.Errors())
	}
}

// TestSharedLibraryRejected guards the cgo-free rule: a manifest that points at
// a .dll must fail loudly at scan time instead of registering a dead plugin.
func TestSharedLibraryRejected(t *testing.T) {
	dir := t.TempDir()
	pd := filepath.Join(dir, "lofi")
	if err := os.MkdirAll(pd, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"acme.lofi","name":"Lofi","api":1,"kind":"fx","entry":"lofi.dll"}`
	if err := os.WriteFile(filepath.Join(pd, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	r := NewRegistry()
	r.Scan(dir)
	if _, ok := r.Get("acme.lofi"); ok {
		t.Fatal("shared-library plugin was registered")
	}
	errs := r.Errors()
	if len(errs) != 1 || !strings.Contains(errs[0].Err, "CGO_ENABLED=0") {
		t.Fatalf("want a cgo explanation, got %v", errs)
	}
}
