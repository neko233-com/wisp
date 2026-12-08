package formats

import (
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/neko233-com/wisp/internal/model"
)

// trackColor is the import palette: Logic-ish blues, greens, purples and amber.
var importPalette = []string{
	"#5aa9e6", "#7ed321", "#f5a623", "#bd86e6",
	"#4dd0c4", "#ff6b81", "#ffd166", "#8f9bb3",
}

func trackColor(i int) string {
	if i < 0 {
		i = 0
	}
	return importPalette[i%len(importPalette)]
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// roundBeats rounds up to a whole bar so imported clips do not stop mid-beat.
func roundBeats(beats float64) float64 {
	if beats <= 0 {
		return 4
	}
	return math.Ceil(beats/4) * 4
}

// baseName is the project name a format importer gives a file.
func baseName(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	if name == "" {
		return "Imported"
	}
	return name
}

// resolveRelative turns a path found inside a project file into an absolute
// path when the audio sits next to the project (or is already absolute).
func resolveRelative(projectPath, audioPath string) (string, error) {
	if audioPath == "" {
		return "", os.ErrNotExist
	}
	if filepath.IsAbs(audioPath) {
		if _, err := os.Stat(audioPath); err == nil {
			return audioPath, nil
		}
		return audioPath, nil
	}
	dir := filepath.Dir(projectPath)
	joined := filepath.Join(dir, audioPath)
	if _, err := os.Stat(joined); err == nil {
		return joined, nil
	}
	return audioPath, nil
}

// ProjectSummary is what `wisp state` prints for scripts.
type ProjectSummary struct {
	Name   string   `json:"name"`
	BPM    float64  `json:"bpm"`
	Tracks []string `json:"tracks"`
	Length float64  `json:"lengthBeats"`
}

// Summarize is a small helper so CLI and tests agree on one shape.
func Summarize(p *model.Project) ProjectSummary {
	s := ProjectSummary{Name: p.Name, BPM: p.BPM, Length: p.Length()}
	for _, t := range p.Tracks {
		s.Tracks = append(s.Tracks, t.Name)
	}
	return s
}
