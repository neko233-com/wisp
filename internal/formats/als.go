package formats

import (
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/neko233-com/wisp/internal/model"
)

// Ableton Live .als import. A set is a gzipped XML document; Wisp reads tempo,
// track names, MIDI clips (notes, position, length) and audio clip references,
// and ignores Live's device tree. Export is refused on purpose: a rewritten set
// would open with missing devices, which is worse than not writing it.

type xmlNode struct {
	name     string
	attrs    map[string]string
	children []*xmlNode
	text     string
}

func (n *xmlNode) attr(key string) string {
	if n == nil {
		return ""
	}
	return n.attrs[key]
}

func (n *xmlNode) attrNum(key string) float64 {
	v, _ := strconv.ParseFloat(n.attr(key), 64)
	return v
}

// walk visits n and every descendant in document order.
func (n *xmlNode) walk(fn func(*xmlNode)) {
	fn(n)
	for _, c := range n.children {
		c.walk(fn)
	}
}

func (n *xmlNode) findAll(name string) []*xmlNode {
	var out []*xmlNode
	n.walk(func(c *xmlNode) {
		if c.name == name {
			out = append(out, c)
		}
	})
	return out
}

func (n *xmlNode) first(name string) *xmlNode {
	var found *xmlNode
	n.walk(func(c *xmlNode) {
		if found == nil && c.name == name {
			found = c
		}
	})
	return found
}

// ImportALS reads an Ableton Live set (.als is gzip-compressed XML).
func ImportALS(path string) (*model.Project, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, fmt.Errorf("als: empty file")
	}
	if head[0] == 0x1f && head[1] == 0x8b {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		zr, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("als: gzip: %w", err)
		}
		defer zr.Close()
		r = zr
	} else if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	root, err := parseXMLTree(r)
	if err != nil {
		return nil, fmt.Errorf("als: %w", err)
	}

	p := model.NewProject(baseName(path))
	p.Notes = "Imported from Ableton Live: tempo, tracks, MIDI notes and audio references. Devices and automation are not converted."
	p.BPM = 120
	for _, t := range root.findAll("Tempo") {
		if v := t.attrNum("Value"); v > 0 {
			p.BPM = v
			break
		}
		if m := t.first("Manual"); m != nil && m.attrNum("Value") > 0 {
			p.BPM = m.attrNum("Value")
			break
		}
	}

	liveSet := root.first("LiveSet")
	if liveSet == nil {
		return nil, fmt.Errorf("als: no LiveSet node")
	}
	tracks := liveSet.first("Tracks")
	if tracks == nil {
		return nil, fmt.Errorf("als: no Tracks node")
	}

	index := 0
	for _, node := range tracks.children {
		if node.name != "MidiTrack" && node.name != "AudioTrack" {
			continue
		}
		t := &model.Track{
			ID: model.NewID("trk"), Kind: model.TrackMIDI,
			Color: trackColor(index), Volume: 0.8, Height: 84,
			Instrument: model.Instrument{Plugin: "wisp.synth", Params: map[string]float64{"gain": 0.6}},
			Automation: map[string]*model.Envelope{},
		}
		index++
		t.Name = liveTrackName(node)
		if t.Name == "" {
			t.Name = fmt.Sprintf("Track %d", index)
		}
		if node.name == "AudioTrack" {
			t.Kind = model.TrackAudio
			t.Instrument = model.Instrument{}
		}
		if v := node.first("Volume"); v != nil {
			if manual := v.first("Manual"); manual != nil {
				// Live's fader is a dB-ish curve; map 0..1 to a sane Wisp level.
				t.Volume = clampRange(manual.attrNum("Value"), 0, 1.5)
			}
		}
		if pan := node.first("Pan"); pan != nil {
			if manual := pan.first("Manual"); manual != nil {
				t.Pan = clampRange(manual.attrNum("Value"), -1, 1)
			}
		}

		for _, clip := range node.findAll("MidiClip") {
			notes := alsNotes(clip)
			if len(notes) == 0 {
				continue
			}
			start := clip.attrNum("Time")
			length := clip.attrNum("CurrentEnd")
			if length <= 0 {
				length = 4
			}
			name := "Clip"
			if n := clip.first("Name"); n != nil && n.attr("Value") != "" {
				name = n.attr("Value")
			}
			t.Clips = append(t.Clips, &model.Clip{
				ID: model.NewID("clp"), Name: name, Kind: model.ClipMIDI,
				Start: start, Length: length, Gain: 1, Notes: notes,
			})
		}
		for _, clip := range node.findAll("AudioClip") {
			ref := clip.first("FileRef")
			if ref == nil {
				continue
			}
			filePath := ""
			ref.walk(func(c *xmlNode) {
				if filePath == "" && c.name == "Path" && c.attr("Value") != "" {
					filePath = c.attr("Value")
				}
			})
			if filePath == "" {
				continue
			}
			start := clip.attrNum("Time")
			length := clip.attrNum("CurrentEnd")
			if length <= 0 {
				length = 4
			}
			name := filepathBase(strings.ReplaceAll(filePath, `\`, `/`))
			t.Clips = append(t.Clips, &model.Clip{
				ID: model.NewID("clp"), Name: name, Kind: model.ClipAudio,
				Start: start, Length: length, Gain: 1,
				Audio: &model.AudioRef{Name: name, Path: strings.ReplaceAll(filePath, "/", string(os.PathSeparator))},
			})
			t.Kind = model.TrackAudio
		}
		if len(t.Clips) == 0 {
			continue
		}
		p.Tracks = append(p.Tracks, t)
	}
	if len(p.Tracks) == 0 {
		return nil, fmt.Errorf("als: no clips found")
	}
	return p, nil
}

// alsNotes reads KeyTracks/MidiKey + Notes/MidiNoteEvent for one MidiClip.
func alsNotes(clip *xmlNode) []model.Note {
	var notes []model.Note
	for _, kt := range clip.findAll("KeyTrack") {
		keyNode := kt.first("MidiKey")
		if keyNode == nil {
			continue
		}
		key := int(keyNode.attrNum("Value"))
		for _, ev := range kt.findAll("MidiNoteEvent") {
			start := ev.attrNum("Time")
			length := ev.attrNum("Duration")
			vel := ev.attrNum("Velocity")
			if vel > 1 {
				vel /= 127
			}
			if vel <= 0 {
				vel = 0.7
			}
			if length <= 0 {
				length = 0.1
			}
			notes = append(notes, model.Note{Start: start, Length: length, Key: key, Vel: vel})
		}
	}
	return notes
}

func liveTrackName(node *xmlNode) string {
	if n := node.first("EffectiveName"); n != nil && n.attr("Value") != "" {
		return n.attr("Value")
	}
	if n := node.first("Name"); n != nil {
		if v := n.attr("Value"); v != "" {
			return v
		}
		if e := n.first("EffectiveName"); e != nil {
			return e.attr("Value")
		}
	}
	return ""
}

func parseXMLTree(r io.Reader) (*xmlNode, error) {
	dec := xml.NewDecoder(r)
	// Live sets are not valid UTF-8 all the way through once devices are
	// involved; keep the decoder permissive instead of failing the import.
	dec.Strict = false
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }

	var root *xmlNode
	var stack []*xmlNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) == 0 {
				if root == nil {
					root = n
				}
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("empty xml")
	}
	return root, nil
}
