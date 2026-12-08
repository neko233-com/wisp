// Package audio reads and writes WAV, builds the render graph, plays it through
// the platform's audio device, and renders offline for export.
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

// Peak is one min/max pair of a waveform overview.
type Peak struct {
	Min, Max float32
}

// Source is decoded audio held as interleaved stereo float32.
type Source struct {
	Path       string
	SampleRate int
	Channels   int
	Frames     int64
	Data       []float32
	Peaks      []Peak
	PeaksPerK  int
}

// PeakAt returns the overview bucket covering a normalized position 0..1.
func (s *Source) PeakAt(t float64) Peak {
	if len(s.Peaks) == 0 {
		return Peak{}
	}
	i := int(t * float64(len(s.Peaks)))
	if i < 0 {
		i = 0
	}
	if i >= len(s.Peaks) {
		i = len(s.Peaks) - 1
	}
	return s.Peaks[i]
}

// Duration is the length in seconds.
func (s *Source) Duration() float64 {
	if s.SampleRate <= 0 {
		return 0
	}
	return float64(s.Frames) / float64(s.SampleRate)
}

// ReadWAV decodes a RIFF/WAVE file into stereo float32.
func ReadWAV(path string) (*Source, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return DecodeWAV(data, path)
}

// DecodeWAV decodes WAV bytes. PCM 8/16/24/32 and IEEE float 32 are supported.
func DecodeWAV(data []byte, path string) (*Source, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("audio: not a WAV file")
	}
	var (
		formatTag, channels, bits int
		sampleRate                int
		pcm                       []byte
	)
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := off + 8
		end := body + size
		if end > len(data) {
			end = len(data)
		}
		switch id {
		case "fmt ":
			if size >= 16 {
				formatTag = int(binary.LittleEndian.Uint16(data[body : body+2]))
				channels = int(binary.LittleEndian.Uint16(data[body+2 : body+4]))
				sampleRate = int(binary.LittleEndian.Uint32(data[body+4 : body+8]))
				bits = int(binary.LittleEndian.Uint16(data[body+14 : body+16]))
				if formatTag == 0xFFFE && size >= 40 {
					formatTag = int(binary.LittleEndian.Uint16(data[body+24 : body+26]))
				}
			}
		case "data":
			pcm = data[body:end]
		}
		off = end
		if size%2 == 1 {
			off++
		}
	}
	if channels <= 0 || sampleRate <= 0 {
		return nil, errors.New("audio: WAV has no fmt chunk")
	}
	if pcm == nil {
		return nil, errors.New("audio: WAV has no data chunk")
	}
	frames := 0
	switch formatTag {
	case 1: // PCM
		bytesPer := bits / 8
		if bytesPer <= 0 {
			return nil, fmt.Errorf("audio: unsupported PCM depth %d", bits)
		}
		frames = len(pcm) / (bytesPer * channels)
	case 3: // float
		if bits != 32 {
			return nil, fmt.Errorf("audio: unsupported float depth %d", bits)
		}
		frames = len(pcm) / (4 * channels)
	default:
		return nil, fmt.Errorf("audio: unsupported format tag %d", formatTag)
	}
	out := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		var l, r float64
		for ch := 0; ch < channels; ch++ {
			var v float64
			switch formatTag {
			case 1:
				switch bits {
				case 8:
					v = (float64(pcm[(i*channels+ch)]) - 128) / 128
				case 16:
					o := (i*channels + ch) * 2
					v = float64(int16(binary.LittleEndian.Uint16(pcm[o:o+2]))) / 32768
				case 24:
					o := (i*channels + ch) * 3
					x := int32(pcm[o]) | int32(pcm[o+1])<<8 | int32(pcm[o+2])<<16
					if x&0x800000 != 0 {
						x |= ^0xFFFFFF
					}
					v = float64(x) / 8388608
				case 32:
					o := (i*channels + ch) * 4
					v = float64(int32(binary.LittleEndian.Uint32(pcm[o:o+4]))) / 2147483648
				}
			case 3:
				o := (i*channels + ch) * 4
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[o : o+4])))
			}
			if ch == 0 {
				l = v
			}
			if ch == 1 {
				r = v
			}
		}
		if channels == 1 {
			r = l
		}
		out[i*2] = float32(l)
		out[i*2+1] = float32(r)
	}
	s := &Source{Path: path, SampleRate: sampleRate, Channels: 2, Frames: int64(frames), Data: out}
	s.BuildPeaks(1024)
	return s, nil
}

// BuildPeaks computes the waveform overview with one bucket per perK frames.
func (s *Source) BuildPeaks(perK int) {
	if perK <= 0 {
		perK = 1024
	}
	s.PeaksPerK = perK
	n := int(s.Frames) / perK
	if int(s.Frames)%perK != 0 {
		n++
	}
	s.Peaks = make([]Peak, n)
	for b := 0; b < n; b++ {
		lo, hi := float32(0), float32(0)
		start := b * perK
		end := start + perK
		if end > int(s.Frames) {
			end = int(s.Frames)
		}
		for i := start; i < end; i++ {
			v := (s.Data[i*2] + s.Data[i*2+1]) * 0.5
			if v < lo {
				lo = v
			}
			if v > hi {
				hi = v
			}
		}
		s.Peaks[b] = Peak{Min: lo, Max: hi}
	}
}

// WriteWAV writes interleaved stereo float32 as 24-bit PCM.
func WriteWAV(path string, samples []float32, sampleRate int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	frames := len(samples) / 2
	dataSize := frames * 2 * 3
	var buf bytes.Buffer
	buf.Grow(44 + dataSize)
	writeTag := func(s string) { buf.WriteString(s) }
	writeU16 := func(v uint16) { binary.Write(&buf, binary.LittleEndian, v) }
	writeU32 := func(v uint32) { binary.Write(&buf, binary.LittleEndian, v) }
	writeTag("RIFF")
	writeU32(uint32(36 + dataSize))
	writeTag("WAVE")
	writeTag("fmt ")
	writeU32(16)
	writeU16(1)
	writeU16(2)
	writeU32(uint32(sampleRate))
	writeU32(uint32(sampleRate * 2 * 3))
	writeU16(6)
	writeU16(24)
	writeTag("data")
	writeU32(uint32(dataSize))
	for i := 0; i < frames*2; i++ {
		v := samples[i]
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		x := int32(v * 8388607)
		buf.WriteByte(byte(x))
		buf.WriteByte(byte(x >> 8))
		buf.WriteByte(byte(x >> 16))
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
