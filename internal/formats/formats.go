// Package formats imports and exports the project files people already have:
// Wisp's own .wisp, Reaper .rpp, Standard MIDI Files and Ableton Live .als.
// Import always produces a normal model.Project, so every format lands in the
// same session, mixer and agent commands.
package formats

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/neko233-com/wisp/internal/model"
)

// Format names, as reported by Supported.
const (
	Wisp = "wisp"
	RPP  = "rpp"
	SMF  = "midi"
	ALS  = "als"
)

// Supported lists the extensions this package understands.
func Supported() []string {
	return []string{model.Ext, ".rpp", ".mid", ".midi", ".als"}
}

// Detect returns the format for a path by extension.
func Detect(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case model.Ext:
		return Wisp
	case ".rpp":
		return RPP
	case ".mid", ".midi":
		return SMF
	case ".als":
		return ALS
	}
	return ""
}

// Import reads any supported project or sequence file.
func Import(path string) (*model.Project, error) {
	switch Detect(path) {
	case Wisp:
		return model.Load(path)
	case RPP:
		return ImportRPP(path)
	case SMF:
		return ImportSMF(path)
	case ALS:
		return ImportALS(path)
	}
	return nil, fmt.Errorf("formats: unsupported input %q (want %s)", filepath.Base(path), strings.Join(Supported(), ", "))
}

// Export writes a project to the format implied by path. Ableton sets are
// import-only: reversing Live's device tree would produce a file that opens
// with missing devices, which is worse than refusing.
func Export(p *model.Project, path string) error {
	switch Detect(path) {
	case Wisp:
		return model.Save(path, p)
	case RPP:
		return ExportRPP(p, path)
	case SMF:
		return ExportSMF(p, path)
	case ALS:
		return fmt.Errorf("formats: Ableton .als is import-only")
	}
	return fmt.Errorf("formats: unsupported output %q", filepath.Base(path))
}
