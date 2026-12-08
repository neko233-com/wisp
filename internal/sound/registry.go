package sound

// NewInstrument builds an instrument by plugin id, defaulting to the synth.
func NewInstrument(id string) Instrument {
	switch id {
	case "wisp.drums", "drums":
		return NewDrumKit()
	default:
		return NewSynth()
	}
}

// InstrumentSpecs lists the knobs an instrument exposes.
func InstrumentSpecs(id string) []ParamSpec {
	switch id {
	case "wisp.drums", "drums":
		return NewDrumKit().ParamSpecs()
	default:
		return NewSynth().ParamSpecs()
	}
}

// InstrumentName is the display name for an instrument id.
func InstrumentName(id string) string {
	switch id {
	case "wisp.drums", "drums":
		return "Drum Kit"
	default:
		return "Poly Synth"
	}
}
