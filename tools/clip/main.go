// clip turns a Wisp render into something a browser will play without
// downloading 8 MB: mono, 16-bit, first N seconds, short fade at the end.
//
// The render itself is untouched — this is only the demo excerpt the site
// embeds, so no engine code depends on it.
//
//	wisp render song.wisp -o song.wav
//	go run ./tools/clip -in song.wav -out site/demo.wav -sec 14
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"math"
	"os"
)

type wav struct {
	format   uint16
	channels int
	rate     int
	bits     int
	pcm      []byte
}

func readWav(path string) (*wav, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s: not a RIFF/WAVE file", path)
	}
	w := &wav{}
	off := 12
	for off+8 <= len(raw) {
		id := string(raw[off : off+4])
		size := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
		body := off + 8
		if body+size > len(raw) {
			size = len(raw) - body
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, fmt.Errorf("%s: short fmt chunk", path)
			}
			w.format = binary.LittleEndian.Uint16(raw[body : body+2])
			w.channels = int(binary.LittleEndian.Uint16(raw[body+2 : body+4]))
			w.rate = int(binary.LittleEndian.Uint32(raw[body+4 : body+8]))
			w.bits = int(binary.LittleEndian.Uint16(raw[body+14 : body+16]))
		case "data":
			w.pcm = raw[body : body+size]
		}
		off = body + size + size%2
	}
	if w.channels <= 0 || w.rate <= 0 || len(w.pcm) == 0 {
		return nil, fmt.Errorf("%s: missing fmt or data chunk", path)
	}
	return w, nil
}

// sample decodes frame i, channel c into -1..1.
func (w *wav) sample(frame, ch int) float64 {
	switch w.bits {
	case 16:
		i := (frame*w.channels + ch) * 2
		return float64(int16(binary.LittleEndian.Uint16(w.pcm[i:i+2]))) / 32768
	case 24:
		i := (frame*w.channels + ch) * 3
		u := uint32(w.pcm[i]) | uint32(w.pcm[i+1])<<8 | uint32(w.pcm[i+2])<<16
		// Sign-extend the 24-bit word before scaling.
		v := int32(u<<8) >> 8
		return float64(v) / 8388608
	case 32:
		i := (frame*w.channels + ch) * 4
		u := binary.LittleEndian.Uint32(w.pcm[i : i+4])
		if w.format == 3 {
			return float64(math.Float32frombits(u))
		}
		return float64(int32(u)) / 2147483648
	}
	return 0
}

func writeMono16(path string, rate int, data []int16) error {
	out := make([]byte, 44+len(data)*2)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1)
	binary.LittleEndian.PutUint16(out[22:24], 1)
	binary.LittleEndian.PutUint32(out[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(out[28:32], uint32(rate*2))
	binary.LittleEndian.PutUint16(out[32:34], 2)
	binary.LittleEndian.PutUint16(out[34:36], 16)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(len(data)*2))
	for i, s := range data {
		binary.LittleEndian.PutUint16(out[44+i*2:46+i*2], uint16(s))
	}
	return os.WriteFile(path, out, 0o644)
}

func main() {
	in := flag.String("in", "", "rendered wav")
	out := flag.String("out", "", "excerpt wav to write")
	sec := flag.Float64("sec", 14, "seconds to keep")
	fade := flag.Float64("fade", 0.35, "fade-out seconds")
	flag.Parse()
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: clip -in render.wav -out demo.wav [-sec 14]")
		os.Exit(2)
	}

	w, err := readWav(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "clip:", err)
		os.Exit(1)
	}

	frames := len(w.pcm) / (w.bits / 8) / w.channels
	keep := int(*sec * float64(w.rate))
	if keep > frames {
		keep = frames
	}
	data := make([]int16, keep)
	fadeN := int(*fade * float64(w.rate))
	for i := 0; i < keep; i++ {
		sum := 0.0
		for c := 0; c < w.channels; c++ {
			sum += w.sample(i, c)
		}
		v := sum / float64(w.channels)
		if fadeN > 0 && i >= keep-fadeN {
			v *= float64(keep-i) / float64(fadeN)
		}
		v = math.Max(-1, math.Min(1, v))
		data[i] = int16(math.Round(v * 32767))
	}

	if err := writeMono16(*out, w.rate, data); err != nil {
		fmt.Fprintln(os.Stderr, "clip:", err)
		os.Exit(1)
	}
	mb := float64(44+len(data)*2) / (1 << 20)
	if mb < 0.01 {
		mb = 0.01
	}
	fmt.Printf("wrote %s  %.1fs  mono 16-bit %d Hz  %.2f MB\n", *out, float64(keep)/float64(w.rate), w.rate, mb)
}
