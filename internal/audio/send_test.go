package audio

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

func renderPeak(t *testing.T, p *model.Project) (peak, rms float64) {
	t.Helper()
	reg := plugins.NewRegistry()
	path := filepath.Join(t.TempDir(), "send.wav")
	if _, err := RenderOffline(p, reg, 0, 4, path); err != nil {
		t.Fatalf("render: %v", err)
	}
	src, err := ReadWAV(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	var sum float64
	for _, s := range src.Data {
		v := math.Abs(float64(s))
		if v > peak {
			peak = v
		}
		sum += v * v
	}
	return peak, math.Sqrt(sum / float64(len(src.Data)))
}

// A send is a second path, not a split: the direct signal is unchanged and the
// bus adds on top. This is the check that would fail if sends were parsed but
// never mixed, which is exactly the bug this test was written for.
func TestSendAddsASecondPath(t *testing.T) {
	p := demo.All()[0].Build()
	dryPeak, dryRMS := renderPeak(t, p)

	withSend := demo.All()[0].Build()
	bus := &model.Track{ID: "bus.verb", Name: "Verb", Kind: model.TrackBus, Volume: 1, Color: "#888888"}
	withSend.Tracks = append(withSend.Tracks, bus)
	withSend.Tracks[0].Sends = []model.Send{{Target: bus.ID, Level: 0.5}}
	wetPeak, wetRMS := renderPeak(t, withSend)

	if wetRMS <= dryRMS {
		t.Fatalf("send did not add signal: dry rms=%.4f wet rms=%.4f", dryRMS, wetRMS)
	}
	if wetPeak > 1.0001 {
		t.Fatalf("send pushed the mix into clipping: peak=%.4f", wetPeak)
	}
	t.Logf("dry peak=%.3f rms=%.4f · with send peak=%.3f rms=%.4f", dryPeak, dryRMS, wetPeak, wetRMS)
}

// A send at zero level must be silent: the atomics are updated without a graph
// rebuild, and a stale level would show up here.
func TestSendAtZeroLevelIsSilent(t *testing.T) {
	p := demo.All()[0].Build()
	_, dryRMS := renderPeak(t, p)

	p.Tracks = append(p.Tracks, &model.Track{ID: "bus.off", Name: "Off", Kind: model.TrackBus, Volume: 1})
	p.Tracks[0].Sends = []model.Send{{Target: "bus.off", Level: 0}}
	_, quietRMS := renderPeak(t, p)

	if math.Abs(quietRMS-dryRMS) > 1e-6 {
		t.Fatalf("a zero-level send changed the mix: %.6f vs %.6f", quietRMS, dryRMS)
	}
}

// Pre-fader taps the signal before the fader, so a muted-by-fader track still
// feeds the bus. Post-fader does not.
func TestPreSendIgnoresTheFader(t *testing.T) {
	// Every other track in the demo keeps playing, so the check is against the
	// same project with the fader down and no send: pre must rise above it,
	// post must stay level with it.
	base := func(pre bool, withSend bool) (peak float64) {
		p := demo.All()[0].Build()
		p.Tracks[0].Volume = 0
		// A demo track can carry a volume envelope, which would put the fader
		// straight back up at every beat and hide what this test is checking.
		delete(p.Tracks[0].Automation, "volume")
		if withSend {
			p.Tracks = append(p.Tracks, &model.Track{ID: "bus.x", Name: "X", Kind: model.TrackBus, Volume: 1})
			p.Tracks[0].Sends = []model.Send{{Target: "bus.x", Level: 1, Pre: pre}}
		}
		peak, _ = renderPeak(t, p)
		return peak
	}
	dry := base(false, false)
	pre := base(true, true)
	post := base(false, true)
	if pre < dry+0.01 {
		t.Fatalf("pre-fader send did not reach the bus: dry=%.4f pre=%.4f", dry, pre)
	}
	if math.Abs(post-dry) > 1e-3 {
		t.Fatalf("post-fader send survived a zero fader: dry=%.4f post=%.4f", dry, post)
	}
}
