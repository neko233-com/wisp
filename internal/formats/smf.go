package formats

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/neko233-com/wisp/internal/model"
)

// SMF import/export. Wisp has one tempo, so a file with tempo changes imports
// at its first tempo; every other tempo event is dropped instead of pretending
// to follow it.

type smfHeader struct {
	format  uint16
	tracks  uint16
	divison uint16 // ticks per quarter note
}

type smfEvent struct {
	tick   uint32
	status byte
	data1  byte
	data2  byte
	meta   []byte
}

// ImportSMF reads a type 0 or 1 Standard MIDI File into a project.
func ImportSMF(path string) (*model.Project, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	head := make([]byte, 14)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, fmt.Errorf("smf: short header: %w", err)
	}
	if string(head[:4]) != "MThd" {
		return nil, fmt.Errorf("smf: not a MIDI file")
	}
	h := smfHeader{
		format:  binary.BigEndian.Uint16(head[8:]),
		tracks:  binary.BigEndian.Uint16(head[10:]),
		divison: binary.BigEndian.Uint16(head[12:]),
	}
	if h.divison == 0 {
		return nil, fmt.Errorf("smf: invalid division")
	}

	bpm := 120.0
	var tracks []*model.Track
	for i := 0; i < int(h.tracks); i++ {
		chunk := make([]byte, 8)
		if _, err := io.ReadFull(f, chunk); err != nil {
			break
		}
		if string(chunk[:4]) != "MTrk" {
			return nil, fmt.Errorf("smf: expected MTrk chunk %d", i)
		}
		size := int(binary.BigEndian.Uint32(chunk[4:]))
		body := make([]byte, size)
		if _, err := io.ReadFull(f, body); err != nil {
			return nil, fmt.Errorf("smf: truncated track %d", i)
		}
		events, name, fileBPM := parseSMFTrack(body)
		if fileBPM > 0 {
			bpm = fileBPM
		}
		if len(events) == 0 && name == "" {
			continue
		}
		if len(name) == 0 {
			name = fmt.Sprintf("Track %d", i+1)
		}
		t := &model.Track{
			ID: model.NewID("trk"), Name: name, Kind: model.TrackMIDI,
			Color: trackColor(len(tracks)), Volume: 0.8, Height: 84,
			Instrument: model.Instrument{Plugin: "wisp.synth", Params: map[string]float64{"gain": 0.6}},
			Automation: map[string]*model.Envelope{},
		}
		notes := eventsToNotes(events, h.divison)
		if len(notes) == 0 {
			continue
		}
		end := 0.0
		for _, n := range notes {
			if n.Start+n.Length > end {
				end = n.Start + n.Length
			}
		}
		t.Clips = []*model.Clip{{
			ID: model.NewID("clp"), Name: name, Kind: model.ClipMIDI,
			Start: 0, Length: roundBeats(end + 1), Gain: 1, Notes: notes,
		}}
		tracks = append(tracks, t)
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("smf: no notes found")
	}
	p := model.NewProject(baseName(path))
	p.BPM = bpm
	p.Tracks = tracks
	return p, nil
}

func parseSMFTrack(body []byte) (events []smfEvent, name string, bpm float64) {
	var tick uint32
	var running byte
	i := 0
	for i < len(body) {
		delta, n := readVarint(body[i:])
		if n == 0 {
			break
		}
		i += n
		tick += delta
		if i >= len(body) {
			break
		}
		status := body[i]
		if status < 0x80 {
			status = running // running status: reuse the last status byte
		} else {
			i++
			if status < 0xF0 {
				running = status
			}
		}
		switch {
		case status == 0xFF:
			if i >= len(body) {
				return
			}
			metaType := body[i]
			i++
			length, n := readVarint(body[i:])
			if n == 0 {
				return
			}
			i += n
			if i+int(length) > len(body) {
				return
			}
			data := body[i : i+int(length)]
			i += int(length)
			switch metaType {
			case 0x03:
				name = string(data)
			case 0x51:
				if len(data) == 3 {
					us := uint32(data[0])<<16 | uint32(data[1])<<8 | uint32(data[2])
					if us > 0 {
						bpm = 60e6 / float64(us)
					}
				}
			}
		case status == 0xF0 || status == 0xF7:
			length, n := readVarint(body[i:])
			if n == 0 {
				return
			}
			i += n + int(length)
		default:
			kind := status & 0xF0
			d1 := byte(0)
			d2 := byte(0)
			if i < len(body) {
				d1 = body[i]
				i++
			}
			if kind != 0xC0 && kind != 0xD0 {
				if i < len(body) {
					d2 = body[i]
					i++
				}
			}
			events = append(events, smfEvent{tick: tick, status: status, data1: d1, data2: d2})
		}
	}
	return
}

// eventsToNotes pairs note-on with the matching note-off per channel and key.
func eventsToNotes(events []smfEvent, division uint16) []model.Note {
	type open struct {
		tick uint32
		vel  byte
	}
	pending := map[[2]byte]open{}
	var notes []model.Note
	for _, ev := range events {
		kind := ev.status & 0xF0
		ch := ev.status & 0x0F
		switch kind {
		case 0x90:
			if ev.data2 == 0 {
				if o, ok := pending[[2]byte{ch, ev.data1}]; ok {
					notes = append(notes, makeNote(o.tick, ev.tick, ev.data1, o.vel, division))
					delete(pending, [2]byte{ch, ev.data1})
				}
				continue
			}
			pending[[2]byte{ch, ev.data1}] = open{tick: ev.tick, vel: ev.data2}
		case 0x80:
			if o, ok := pending[[2]byte{ch, ev.data1}]; ok {
				notes = append(notes, makeNote(o.tick, ev.tick, ev.data1, o.vel, division))
				delete(pending, [2]byte{ch, ev.data1})
			}
		}
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].Start < notes[j].Start })
	return notes
}

func makeNote(on, off uint32, key, vel byte, division uint16) model.Note {
	length := float64(off-on) / float64(division)
	if length <= 0 {
		length = 0.1
	}
	return model.Note{
		Start: float64(on) / float64(division), Length: length,
		Key: int(key), Vel: float64(vel) / 127,
	}
}

func readVarint(b []byte) (uint32, int) {
	var v uint32
	for i := 0; i < len(b) && i < 4; i++ {
		v = v<<7 | uint32(b[i]&0x7F)
		if b[i]&0x80 == 0 {
			return v, i + 1
		}
	}
	return 0, 0
}

// ExportSMF writes a type 1 file with a tempo track and one track per MIDI track.
func ExportSMF(p *model.Project, path string) error {
	const division = 480
	var tracks [][]byte
	tempo := tempoTrack(p.BPM, division)
	tracks = append(tracks, tempo)

	for _, t := range p.Tracks {
		if t.Kind != model.TrackMIDI {
			continue
		}
		body := trackChunk(t, division)
		if body != nil {
			tracks = append(tracks, body)
		}
	}
	if len(tracks) == 1 {
		return fmt.Errorf("smf: project has no MIDI tracks to export")
	}

	out := make([]byte, 0, 1024)
	header := make([]byte, 14)
	copy(header, "MThd")
	binary.BigEndian.PutUint32(header[4:], 6)
	binary.BigEndian.PutUint16(header[8:], 1)
	binary.BigEndian.PutUint16(header[10:], uint16(len(tracks)))
	binary.BigEndian.PutUint16(header[12:], division)
	out = append(out, header...)
	for _, body := range tracks {
		chunk := make([]byte, 8)
		copy(chunk, "MTrk")
		binary.BigEndian.PutUint32(chunk[4:], uint32(len(body)))
		out = append(out, chunk...)
		out = append(out, body...)
	}
	return os.WriteFile(path, out, 0o644)
}

func tempoTrack(bpm float64, division int) []byte {
	us := uint32(60e6 / bpm)
	body := []byte{}
	body = append(body, 0x00, 0xFF, 0x51, 0x03, byte(us>>16), byte(us>>8), byte(us))
	body = append(body, 0x00, 0xFF, 0x2F, 0x00)
	return body
}

func trackChunk(t *model.Track, division int) []byte {
	type ev struct {
		tick   int
		status byte
		d1, d2 byte
	}
	var evs []ev
	for _, c := range t.Clips {
		if c.Kind != model.ClipMIDI {
			continue
		}
		for _, n := range c.Notes {
			on := int((c.Start + n.Start) * float64(division))
			off := int((c.Start + n.Start + n.Length) * float64(division))
			vel := byte(n.Vel * 127)
			if vel == 0 {
				vel = 64
			}
			key := byte(n.Key)
			evs = append(evs, ev{on, 0x90, key, vel}, ev{off, 0x80, key, 0})
		}
	}
	if len(evs) == 0 {
		return nil
	}
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].tick == evs[j].tick {
			return evs[i].status < evs[j].status
		}
		return evs[i].tick < evs[j].tick
	})
	body := []byte{}
	name := t.Name
	body = append(body, 0x00, 0xFF, 0x03, byte(len(name)))
	body = append(body, []byte(name)...)
	last := 0
	for _, e := range evs {
		body = append(body, writeVarint(uint32(e.tick-last))...)
		last = e.tick
		body = append(body, e.status, e.d1, e.d2)
	}
	body = append(body, 0x00, 0xFF, 0x2F, 0x00)
	return body
}

func writeVarint(v uint32) []byte {
	var buf [5]byte
	i := len(buf) - 1
	buf[i] = byte(v & 0x7F)
	for v >>= 7; v != 0; v >>= 7 {
		i--
		buf[i] = byte(v&0x7F) | 0x80
	}
	return buf[i:]
}
