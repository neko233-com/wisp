package model

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Save writes the project as a .wisp document (JSON), creating directories.
func Save(path string, p *Project) error {
	p.Version = Version
	p.Modified = time.Now()
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a .wisp document and repairs missing defaults.
func Load(path string) (*Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("wisp: parse %s: %w", filepath.Base(path), err)
	}
	p.Repair()
	return &p, nil
}

// Repair fills zero values so older or hand-written files still open.
func (p *Project) Repair() {
	if p.Version == 0 {
		p.Version = Version
	}
	if p.ID == "" {
		p.ID = NewID("prj")
	}
	if p.BPM <= 0 {
		p.BPM = 120
	}
	if p.TimeSigNum <= 0 {
		p.TimeSigNum = 4
	}
	if p.TimeSigDen <= 0 {
		p.TimeSigDen = 4
	}
	if p.SampleRate <= 0 {
		p.SampleRate = 48000
	}
	if p.MasterGain <= 0 {
		p.MasterGain = 0.8
	}
	if p.Metronome.Level <= 0 {
		p.Metronome.Level = 0.6
	}
	if p.Created.IsZero() {
		p.Created = time.Now()
	}
	for _, t := range p.Tracks {
		if t.Kind == "" {
			t.Kind = TrackMIDI
		}
		if t.ID == "" {
			t.ID = NewID("trk")
		}
		if t.Volume <= 0 {
			t.Volume = 0.8
		}
		if t.Color == "" {
			t.Color = "#6ea8fe"
		}
		if t.Automation == nil {
			t.Automation = map[string]*Envelope{}
		}
		for _, c := range t.Clips {
			c.Repair()
		}
	}
}

// Repair fills clip defaults.
func (c *Clip) Repair() {
	if c.ID == "" {
		c.ID = NewID("clp")
	}
	if c.Kind == "" {
		if c.Audio != nil {
			c.Kind = ClipAudio
		} else {
			c.Kind = ClipMIDI
		}
	}
	if c.Length <= 0 {
		c.Length = 4
	}
	if c.Gain == 0 {
		c.Gain = 1
	}
	if c.Stretch <= 0 {
		c.Stretch = 1
	}
	if c.Stretch > 16 {
		c.Stretch = 16
	}
	if c.Stretch < 0.0625 {
		c.Stretch = 0.0625
	}
	if c.Pitch < -48 {
		c.Pitch = -48
	}
	if c.Pitch > 48 {
		c.Pitch = 48
	}
	if c.Name == "" {
		c.Name = "Clip"
	}
	c.SortNotes()
}

// Ext returns the canonical project extension.
const Ext = ".wisp"

// EnsureExt appends .wisp when missing.
func EnsureExt(path string) string {
	if strings.EqualFold(filepath.Ext(path), Ext) {
		return path
	}
	return path + Ext
}
