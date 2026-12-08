package plugins

import (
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
		t.Fatalf("plugin did not process audio")
	}
}
