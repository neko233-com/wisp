package audio

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/plugins"
)

// TestRenderDemos renders every built-in demo offline and checks that it
// produces audio at a sane level instead of silence or clipping.
func TestRenderDemos(t *testing.T) {
	reg := plugins.NewRegistry()
	for _, d := range demo.All() {
		p := d.Build()
		path := filepath.Join(t.TempDir(), d.ID+".wav")
		dur, err := RenderOffline(p, reg, 0, 8, path)
		if err != nil {
			t.Fatalf("%s: render: %v", d.ID, err)
		}
		src, err := ReadWAV(path)
		if err != nil {
			t.Fatalf("%s: read back: %v", d.ID, err)
		}
		var peak float64
		var sum float64
		for _, s := range src.Data {
			v := math.Abs(float64(s))
			if v > peak {
				peak = v
			}
			sum += v * v
		}
		rms := math.Sqrt(sum / float64(len(src.Data)))
		if peak < 0.05 {
			t.Errorf("%s: too quiet, peak=%.4f rms=%.4f dur=%.2fs", d.ID, peak, rms, dur)
		}
		if peak > 1.0001 {
			t.Errorf("%s: clipped, peak=%.4f", d.ID, peak)
		}
		t.Logf("%s: dur=%.2fs peak=%.3f rms=%.4f", d.ID, dur, peak, rms)
	}
}
