package formats

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/neko233-com/wisp/internal/model"
)

// Reaper .rpp import/export. RPP is a plain indented text tree: `<TRACK` opens
// a block, `>` closes it, every other line is `KEY value...`. Wisp maps tracks,
// items, MIDI notes and audio sources; devices and routing beyond volume, pan
// and mute/solo are not reconstructed, and the importer says so in the notes.

type rppNode struct {
	key      string
	args     []string
	children []*rppNode
}

func (n *rppNode) child(key string) *rppNode {
	for _, c := range n.children {
		if strings.EqualFold(c.key, key) {
			return c
		}
	}
	return nil
}

func (n *rppNode) all(key string) []*rppNode {
	var out []*rppNode
	for _, c := range n.children {
		if strings.EqualFold(c.key, key) {
			out = append(out, c)
		}
	}
	return out
}

func (n *rppNode) arg(i int) string {
	if i < len(n.args) {
		return n.args[i]
	}
	return ""
}

func (n *rppNode) num(i int) float64 {
	v, _ := strconv.ParseFloat(n.arg(i), 64)
	return v
}

// ImportRPP reads a Reaper project into a Wisp project.
func ImportRPP(path string) (*model.Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root, err := parseRPP(string(data))
	if err != nil {
		return nil, err
	}
	if root == nil || !strings.EqualFold(root.key, "REAPER_PROJECT") {
		return nil, fmt.Errorf("rpp: not a Reaper project")
	}
	p := model.NewProject(baseName(path))
	p.Notes = "Imported from Reaper: tracks, items, MIDI notes and audio references. Device chains are not converted."
	if t := root.child("TEMPO"); t != nil && t.num(0) > 0 {
		p.BPM = t.num(0)
	}
	if ts := root.child("TEMPO"); ts != nil && ts.num(1) > 0 {
		p.TimeSigNum = int(ts.num(1))
		if ts.num(2) > 0 {
			p.TimeSigDen = int(ts.num(2))
		}
	}

	for i, tr := range root.all("TRACK") {
		t := &model.Track{
			ID: model.NewID("trk"), Kind: model.TrackMIDI,
			Color: trackColor(i), Volume: 1, Height: 84,
			Instrument: model.Instrument{Plugin: "wisp.synth", Params: map[string]float64{"gain": 0.6}},
			Automation: map[string]*model.Envelope{},
		}
		if n := tr.child("NAME"); n != nil {
			t.Name = trimRPPName(strings.Join(n.args, " "))
		}
		if t.Name == "" {
			t.Name = fmt.Sprintf("Track %d", i+1)
		}
		if vp := tr.child("VOLPAN"); vp != nil {
			t.Volume = clampRange(vp.num(0), 0, 4)
			t.Pan = clampRange(vp.num(1), -1, 1)
		}
		if ms := tr.child("MUTESOLO"); ms != nil {
			t.Mute = ms.num(0) != 0
			t.Solo = ms.num(1) != 0
		}

		for _, it := range tr.all("ITEM") {
			start, length := 0.0, 4.0
			if n := it.child("POSITION"); n != nil {
				start = n.num(0)
			}
			if n := it.child("LENGTH"); n != nil && n.num(0) > 0 {
				length = n.num(0)
			}
			name := "Item"
			if n := it.child("NAME"); n != nil {
				name = trimRPPName(strings.Join(n.args, " "))
			}
			if n := it.child("POSITION"); n == nil {
				continue
			}
			if src := it.child("SOURCE"); src != nil && strings.EqualFold(src.arg(0), "MIDI") {
				notes := rppNotes(src)
				if len(notes) > 0 {
					t.Kind = model.TrackMIDI
					t.Clips = append(t.Clips, &model.Clip{
						ID: model.NewID("clp"), Name: name, Kind: model.ClipMIDI,
						Start: 0, Length: 0, Gain: 1, Notes: notes,
					})
					// RPP MIDI events are absolute in the project; Wisp clips are
					// relative, so shift the item to its own position and keep
					// the clip at the same place on the timeline.
					c := t.Clips[len(t.Clips)-1]
					c.Start = start
					c.Length = length
					for j := range c.Notes {
						c.Notes[j].Start -= start
						if c.Notes[j].Start < 0 {
							c.Notes[j].Start = 0
						}
					}
				}
			} else if src := it.child("SOURCE"); src != nil && strings.EqualFold(src.arg(0), "WAVE") {
				if file := src.child("FILE"); file != nil && len(file.args) > 0 {
					t.Kind = model.TrackAudio
					t.Instrument = model.Instrument{}
					audio := &model.AudioRef{Name: filepathBase(trimRPPName(strings.Join(file.args, " ")))}
					if abs, err := resolveRelative(path, audio.Name); err == nil {
						audio.Path = abs
					}
					t.Clips = append(t.Clips, &model.Clip{
						ID: model.NewID("clp"), Name: name, Kind: model.ClipAudio,
						Start: start, Length: length, Gain: 1, Audio: audio,
					})
				}
			}
		}
		if len(t.Clips) == 0 && len(tr.all("ITEM")) > 0 {
			continue
		}
		p.Tracks = append(p.Tracks, t)
	}
	if len(p.Tracks) == 0 {
		return nil, fmt.Errorf("rpp: no tracks found")
	}
	return p, nil
}

func parseRPP(text string) (*rppNode, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var stack []*rppNode
	var root *rppNode
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		if line == ">" {
			if len(stack) == 0 {
				return nil, fmt.Errorf("rpp: unmatched >")
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if strings.HasPrefix(line, "<") {
			tokens := rppTokens(line[1:])
			if len(tokens) == 0 {
				continue
			}
			n := &rppNode{key: tokens[0], args: tokens[1:]}
			if len(stack) == 0 {
				if root == nil {
					root = n
				}
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
			continue
		}
		tokens := rppTokens(line)
		if len(tokens) == 0 || len(stack) == 0 {
			continue
		}
		n := &rppNode{key: tokens[0], args: tokens[1:]}
		parent := stack[len(stack)-1]
		parent.children = append(parent.children, n)
	}
	if root == nil {
		return nil, fmt.Errorf("rpp: empty project")
	}
	return root, nil
}

// rppTokens splits a line, honouring quoted strings and backslash escapes.
func rppTokens(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	escaped := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && inQuote:
			escaped = true
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

// rppNotes reads E events from a <SOURCE MIDI block into project-beat notes.
func rppNotes(src *rppNode) []model.Note {
	ppq := 960.0
	var evs []smfEvent
	for _, c := range src.children {
		switch strings.ToUpper(c.key) {
		case "HASDATA":
			if c.num(1) > 0 {
				ppq = c.num(1)
			}
		case "E":
			if len(c.args) < 3 {
				continue
			}
			tick, _ := strconv.ParseUint(c.arg(0), 10, 32)
			status, _ := strconv.ParseUint(c.arg(1), 16, 8)
			d1, _ := strconv.ParseUint(c.arg(2), 16, 8)
			d2 := uint64(0)
			if len(c.args) > 3 {
				d2, _ = strconv.ParseUint(c.arg(3), 16, 8)
			}
			evs = append(evs, smfEvent{tick: uint32(tick), status: byte(status), data1: byte(d1), data2: byte(d2)})
		}
	}
	if len(evs) == 0 {
		return nil
	}
	return eventsToNotes(evs, uint16(ppq))
}

// ExportRPP writes a Reaper project that opens with the same tempo, tracks,
// items and MIDI notes.
func ExportRPP(p *model.Project, path string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "<REAPER_PROJECT 0.1 \"7.0\" 0\n")
	fmt.Fprintf(&b, "  TEMPO %.6f %d %d\n", p.BPM, p.TimeSigNum, p.TimeSigDen)
	for _, t := range p.Tracks {
		if t.Kind == model.TrackBus {
			continue
		}
		fmt.Fprintf(&b, "  <TRACK\n")
		fmt.Fprintf(&b, "    NAME %s\n", quoteRPP(t.Name))
		fmt.Fprintf(&b, "    VOLPAN %.6f %.6f 1 -1 1\n", t.Volume, t.Pan)
		mute, solo := 0.0, 0.0
		if t.Mute {
			mute = 1
		}
		if t.Solo {
			solo = 1
		}
		fmt.Fprintf(&b, "    MUTESOLO %.0f %.0f 0\n", mute, solo)
		for _, c := range t.Clips {
			if c.Kind == model.ClipAudio && (c.Audio == nil || c.Audio.Path == "") {
				continue
			}
			fmt.Fprintf(&b, "    <ITEM\n")
			fmt.Fprintf(&b, "      POSITION %.6f\n", c.Start)
			fmt.Fprintf(&b, "      LENGTH %.6f\n", c.Length)
			fmt.Fprintf(&b, "      NAME %s\n", quoteRPP(c.Name))
			if c.Kind == model.ClipMIDI {
				fmt.Fprintf(&b, "      <SOURCE MIDI\n")
				fmt.Fprintf(&b, "        HASDATA 1 960 QN\n")
				for _, n := range c.Notes {
					on := int((c.Start + n.Start) * 960)
					off := int((c.Start + n.Start + n.Length) * 960)
					vel := int(n.Vel * 127)
					if vel <= 0 {
						vel = 64
					}
					fmt.Fprintf(&b, "        E %d 90 %02x %02x\n", on, n.Key&0xFF, vel)
					fmt.Fprintf(&b, "        E %d 80 %02x 00\n", off, n.Key&0xFF)
				}
				fmt.Fprintf(&b, "        E 0 b0 7b 00\n")
				fmt.Fprintf(&b, "      >\n")
			} else {
				fmt.Fprintf(&b, "      <SOURCE WAVE\n")
				fmt.Fprintf(&b, "        FILE %s\n", quoteRPP(c.Audio.Path))
				fmt.Fprintf(&b, "      >\n")
			}
			fmt.Fprintf(&b, "    >\n")
		}
		fmt.Fprintf(&b, "  >\n")
	}
	fmt.Fprintf(&b, ">\n")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func quoteRPP(s string) string {
	s = strings.ReplaceAll(s, `"`, `'`)
	return `"` + s + `"`
}

func trimRPPName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, `"`)
	s = strings.TrimSuffix(s, `"`)
	return s
}

func filepathBase(s string) string {
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		return s[i+1:]
	}
	return s
}
