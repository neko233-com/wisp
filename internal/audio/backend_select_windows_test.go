//go:build windows

package audio

import "testing"

func TestConfigureOutputNormalises(t *testing.T) {
	defer ConfigureOutput("auto", -1)
	cases := []struct {
		in       string
		device   int
		want     string
		wantDev  int
	}{
		{"WASAPI", 2, "wasapi", 2},
		{" Asio ", -1, "asio", -1},
		{"waveout", -5, "waveout", -1},
		{"coreaudio", 3, "auto", 3},
		{"", -1, "auto", -1},
	}
	for _, c := range cases {
		ConfigureOutput(c.in, c.device)
		if got := OutputPreference(); got != c.want {
			t.Errorf("ConfigureOutput(%q) preference = %q, want %q", c.in, got, c.want)
		}
		if got := OutputDeviceIndex(); got != c.wantDev {
			t.Errorf("ConfigureOutput(%q, %d) device = %d, want %d", c.in, c.device, got, c.wantDev)
		}
	}
}

func TestBackendFromEnv(t *testing.T) {
	defer ConfigureOutput("auto", -1)
	t.Setenv("WISP_AUDIO", "wasapi")
	t.Setenv("WISP_AUDIO_DEVICE", "1")
	BackendFromEnv()
	if OutputPreference() != "wasapi" || OutputDeviceIndex() != 1 {
		t.Fatalf("env not applied: %q/%d", OutputPreference(), OutputDeviceIndex())
	}
}

func TestWaveFormatLayoutMatchesTheHeader(t *testing.T) {
	// WAVEFORMATEX is 18 bytes with 1-byte packing; every field after
	// wBitsPerSample would shift if this were a Go struct. These offsets are the
	// ones mmreg.h and ksmedia.h declare.
	f := formatFloat(48000)
	if got := f.tag(); got != waveFormatTagExt {
		t.Errorf("tag = 0x%04X", got)
	}
	if got := f.channels(); got != 2 {
		t.Errorf("channels = %d", got)
	}
	if got := f.rate(); got != 48000 {
		t.Errorf("rate = %d", got)
	}
	if got := f.bits(); got != 32 {
		t.Errorf("bits = %d", got)
	}
	if got := f.blockAlign(); got != 8 {
		t.Errorf("blockAlign = %d", got)
	}
	if got := getU16(f.b[offValidBits:]); got != 32 {
		t.Errorf("validBits = %d", got)
	}
	if got := getU32(f.b[offChannelMask:]); got != speakerFrontLeftRight {
		t.Errorf("channelMask = 0x%X", got)
	}
	if got := f.sub(); got != subFormatFloat {
		t.Errorf("subformat = %+v", got)
	}
	if len(f.b) != extensibleSize {
		t.Errorf("extensible size = %d, want %d", len(f.b), extensibleSize)
	}
}
