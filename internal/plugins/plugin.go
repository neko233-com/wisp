// Package plugins loads Wisp's processors. A plugin is either built into the
// binary, a shared library implementing the C ABI, or a child process speaking
// newline-delimited JSON. Drop a folder with plugin.json into ./plugins next to
// the executable and it is picked up on launch.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Kind is what a plugin does.
type Kind string

const (
	KindFX         Kind = "fx"
	KindInstrument Kind = "instrument"
	KindAnalyzer   Kind = "analyzer"
	KindTool       Kind = "tool"
)

// APIVersion is the plugin contract version.
const APIVersion = 1

// ParamSpec describes one exposed knob.
type ParamSpec struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	Unit    string  `json:"unit,omitempty"`
	Step    float64 `json:"step,omitempty"`
}

// Info is the metadata a plugin exposes.
type Info struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Vendor      string      `json:"vendor,omitempty"`
	Version     string      `json:"version,omitempty"`
	Description string      `json:"description,omitempty"`
	Kind        Kind        `json:"kind"`
	Params      []ParamSpec `json:"params,omitempty"`
	Realtime    bool        `json:"realtime"`
}

// Context is what a processor knows about the transport for this block.
type Context struct {
	SampleRate float64
	BPM        float64
	Frames     int
}

// Processor is a stereo in-place effect or generator.
type Processor interface {
	Prepare(sr int)
	Process(buf []float32, frames int, ctx Context)
	SetParam(id string, v float64)
	Param(id string) float64
	Reset()
	Close() error
}

// Descriptor is a loadable plugin.
type Descriptor struct {
	Info
	Source string // "builtin" or "exec" only
	Path   string // file or folder the plugin came from
	// New creates an instance. It may fail when a library or process is gone.
	New func() (Processor, error)
}

// LoadError records a plugin that failed to load, for the UI to show.
type LoadError struct {
	Path string `json:"path"`
	Err  string `json:"err"`
}

// Registry holds every known plugin.
type Registry struct {
	mu      sync.RWMutex
	descs   map[string]*Descriptor
	order   []string
	errs    []LoadError
	scanned string
}

// NewRegistry returns a registry with Wisp's built-in effects registered.
func NewRegistry() *Registry {
	r := &Registry{descs: map[string]*Descriptor{}}
	for _, d := range builtinFX() {
		r.Register(d)
	}
	return r
}

// Register adds or replaces a descriptor.
func (r *Registry) Register(d Descriptor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.Kind == "" {
		d.Kind = KindFX
	}
	if _, ok := r.descs[d.ID]; !ok {
		r.order = append(r.order, d.ID)
	}
	cp := d
	r.descs[d.ID] = &cp
}

// Get returns a descriptor.
func (r *Registry) Get(id string) (*Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.descs[id]
	return d, ok
}

// List returns descriptors, optionally filtered by kind.
func (r *Registry) List(kind Kind) []Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Descriptor, 0, len(r.order))
	for _, id := range r.order {
		d := r.descs[id]
		if kind != "" && d.Kind != kind {
			continue
		}
		out = append(out, *d)
	}
	return out
}

// Errors returns load failures from the last Scan.
func (r *Registry) Errors() []LoadError {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]LoadError(nil), r.errs...)
}

// ScannedDir is where the last Scan looked.
func (r *Registry) ScannedDir() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.scanned
}

// Manifest is plugin.json on disk.
type Manifest struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Vendor      string      `json:"vendor,omitempty"`
	Version     string      `json:"version,omitempty"`
	Description string      `json:"description,omitempty"`
	API         int         `json:"api"`
	Kind        Kind        `json:"kind"`
	Entry       string      `json:"entry,omitempty"` // shared library, relative
	Exec        []string    `json:"exec,omitempty"`  // child process command
	Realtime    *bool       `json:"realtime,omitempty"`
	Params      []ParamSpec `json:"params,omitempty"`
}

// PluginRoot returns the plugins directory the host scans. WISP_PLUGIN_DIR
// overrides it; otherwise the folder next to the executable wins, and during
// `go run` / tests the working directory's ./plugins is used when it exists.
func PluginRoot() string {
	if v := os.Getenv("WISP_PLUGIN_DIR"); v != "" {
		return v
	}
	exe, err := os.Executable()
	var beside string
	if err == nil {
		beside = filepath.Join(filepath.Dir(exe), "plugins")
		if st, err := os.Stat(beside); err == nil && st.IsDir() {
			return beside
		}
	}
	if wd, err := os.Getwd(); err == nil {
		dir := filepath.Join(wd, "plugins")
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	if beside != "" {
		return beside
	}
	return "plugins"
}

// Scan discovers plugin folders under root and registers them. Built-in
// plugins stay registered. A plugin folder must contain plugin.json.
func (r *Registry) Scan(root string) {
	r.mu.Lock()
	r.scanned = root
	r.errs = nil
	for _, id := range r.order {
		if d := r.descs[id]; d != nil && d.Source != "builtin" {
			delete(r.descs, id)
		}
	}
	kept := r.order[:0]
	for _, id := range r.order {
		if _, ok := r.descs[id]; ok {
			kept = append(kept, id)
		}
	}
	r.order = kept
	r.mu.Unlock()

	entries, err := os.ReadDir(root)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			r.addErr(root, err)
		}
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
		if err != nil {
			r.addErr(dir, err)
			continue
		}
		var m Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			r.addErr(dir, fmt.Errorf("plugin.json: %w", err))
			continue
		}
		if m.ID == "" || m.Name == "" {
			r.addErr(dir, errors.New("plugin.json needs id and name"))
			continue
		}
		if m.API != 0 && m.API != APIVersion {
			r.addErr(dir, fmt.Errorf("plugin api %d, host speaks %d", m.API, APIVersion))
			continue
		}
		if m.Kind == "" {
			m.Kind = KindFX
		}
		realtime := true
		if m.Realtime != nil {
			realtime = *m.Realtime
		}
		info := Info{
			ID: m.ID, Name: m.Name, Vendor: m.Vendor, Version: m.Version,
			Description: m.Description, Kind: m.Kind, Params: m.Params, Realtime: realtime,
		}
		switch {
		case m.Exec != nil && len(m.Exec) > 0:
			r.Register(Descriptor{Info: info, Source: "exec", Path: dir, New: execFactory(dir, m, info)})
		case m.Entry != "":
			// Wisp is pure Go with cgo disabled: a shared library would need a C
			// ABI and a foreign call per block. Say so instead of half-loading.
			r.addErr(dir, errors.New("shared-library plugins are unsupported (Wisp builds with CGO_ENABLED=0); use \"exec\""))
		default:
			r.addErr(dir, errors.New("plugin.json needs exec"))
		}
	}
}

func (r *Registry) addErr(path string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, LoadError{Path: path, Err: err.Error()})
}

// Defaults returns default parameter values for an id.
func (r *Registry) Defaults(id string) map[string]float64 {
	d, ok := r.Get(id)
	if !ok {
		return nil
	}
	out := make(map[string]float64, len(d.Params))
	for _, p := range d.Params {
		out[p.ID] = p.Default
	}
	return out
}

// Describe renders a short summary line for logs.
func (d Descriptor) String() string {
	return strings.Join([]string{string(d.Kind), d.ID, d.Name, d.Source}, " · ")
}
