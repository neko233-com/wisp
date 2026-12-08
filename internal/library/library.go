// Package library implements the optional, out-of-tree sample library: an index
// hosted on GitHub, pack downloads verified by SHA-256, and a local folder the
// app reads. Nothing here is bundled with the binary — a user who never asks for
// samples gets an empty folder and no network traffic.
package library

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultRepo is the public sample library. Override with WISP_LIBRARY_REPO to
// point at a fork or a local mirror.
const DefaultRepo = "neko233-com/wisp-open-library"

// maxPackBytes caps a single download so a bad index cannot fill the disk.
const maxPackBytes = 256 << 20

// Entry is one pack in the remote index.
type Entry struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	BPM     float64  `json:"bpm,omitempty"`
	Key     string   `json:"key,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Files   int      `json:"files"`
	Bytes   int64    `json:"bytes"`
	URL     string   `json:"url"`
	SHA256  string   `json:"sha256"`
	License string   `json:"license,omitempty"`
	Author  string   `json:"author,omitempty"`
}

// Index is the library manifest.
type Index struct {
	Name    string  `json:"name"`
	Version string  `json:"version"`
	Updated string  `json:"updated"`
	License string  `json:"license,omitempty"`
	Packs   []Entry `json:"packs"`
}

// Installed is a pack already on disk.
type Installed struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Bytes   int64    `json:"bytes"`
	Files   int      `json:"files"`
	Samples []string `json:"samples,omitempty"`
}

// Root returns the local library folder, creating nothing.
func Root() string {
	if v := os.Getenv("WISP_LIBRARY_DIR"); v != "" {
		return v
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Wisp", "library")
}

func repo() string {
	if v := os.Getenv("WISP_LIBRARY_REPO"); v != "" {
		return v
	}
	return DefaultRepo
}

// IndexURL is where the manifest lives for a repo.
func IndexURL() string {
	return fmt.Sprintf("https://raw.githubusercontent.com/%s/main/index.json", repo())
}

// FetchIndex downloads and decodes the manifest.
func FetchIndex(ctx context.Context) (*Index, error) { return FetchIndexURL(ctx, IndexURL()) }

// FetchIndexURL downloads a manifest from an explicit URL (tests, mirrors).
func FetchIndexURL(ctx context.Context, url string) (*Index, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("library index: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("library index: %s", resp.Status)
	}
	var idx Index
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&idx); err != nil {
		return nil, fmt.Errorf("library index: %w", err)
	}
	return &idx, nil
}

// Find returns a pack by id.
func (i *Index) Find(id string) (Entry, bool) {
	for _, p := range i.Packs {
		if p.ID == id {
			return p, true
		}
	}
	return Entry{}, false
}

// Search matches id, name, kind and tags, case-insensitively.
func (i *Index) Search(q string) []Entry {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return i.Packs
	}
	var out []Entry
	for _, p := range i.Packs {
		hay := strings.ToLower(p.ID + " " + p.Name + " " + p.Kind + " " + strings.Join(p.Tags, " "))
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}

// Local scans the library folder for installed packs. A pack is any directory
// with a pack.json written at install time.
func Local() ([]Installed, error) {
	root := Root()
	ents, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []Installed
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		inst := Installed{ID: e.Name(), Name: e.Name(), Path: dir}
		if b, err := os.ReadFile(filepath.Join(dir, "pack.json")); err == nil {
			var meta Entry
			if json.Unmarshal(b, &meta) == nil {
				inst.Name = meta.Name
				if inst.Name == "" {
					inst.Name = meta.ID
				}
			}
		}
		samples, total := scanSamples(dir)
		inst.Samples = samples
		inst.Files = len(samples)
		inst.Bytes = total
		out = append(out, inst)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

var sampleExt = map[string]bool{".wav": true, ".aif": true, ".aiff": true, ".flac": true, ".ogg": true, ".mp3": true}

func scanSamples(dir string) ([]string, int64) {
	var files []string
	var total int64
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !sampleExt[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		files = append(files, p)
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	sort.Strings(files)
	return files, total
}

// InstalledPack returns one pack by id, or false.
func InstalledPack(id string) (Installed, bool) {
	all, err := Local()
	if err != nil {
		return Installed{}, false
	}
	for _, p := range all {
		if p.ID == id {
			return p, true
		}
	}
	return Installed{}, false
}

// Install downloads a pack zip, verifies its hash and extracts it under
// root/<id>. A failed download leaves no partial directory behind.
func Install(ctx context.Context, e Entry) (Installed, error) {
	if e.ID == "" || e.URL == "" {
		return Installed{}, errors.New("pack needs id and url")
	}
	root := Root()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Installed{}, err
	}
	tmp, err := os.CreateTemp("", "wisp-pack-*.zip")
	if err != nil {
		return Installed{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	hash := sha256.New()
	if err := download(ctx, e.URL, io.MultiWriter(tmp, hash)); err != nil {
		tmp.Close()
		return Installed{}, err
	}
	if err := tmp.Close(); err != nil {
		return Installed{}, err
	}
	if e.SHA256 != "" {
		got := hex.EncodeToString(hash.Sum(nil))
		if !strings.EqualFold(got, e.SHA256) {
			return Installed{}, fmt.Errorf("pack %s: sha256 mismatch (want %s, got %s)", e.ID, e.SHA256, got)
		}
	}

	final := filepath.Join(root, e.ID)
	if err := os.RemoveAll(final); err != nil {
		return Installed{}, err
	}
	if err := unzip(tmpPath, final); err != nil {
		os.RemoveAll(final)
		return Installed{}, err
	}
	meta, _ := json.MarshalIndent(e, "", "  ")
	if err := os.WriteFile(filepath.Join(final, "pack.json"), meta, 0o644); err != nil {
		return Installed{}, err
	}

	inst, ok := InstalledPack(e.ID)
	if !ok {
		inst = Installed{ID: e.ID, Name: e.Name, Path: final}
	}
	return inst, nil
}

func download(ctx context.Context, url string, w io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxPackBytes+1))
	if err != nil {
		return err
	}
	if n > maxPackBytes {
		return fmt.Errorf("download %s: larger than %d MB", url, maxPackBytes>>20)
	}
	return nil
}

// unzip extracts into dst, refusing entries that escape it.
func unzip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("pack zip: %w", err)
	}
	defer r.Close()
	clean := filepath.Clean(dst) + string(os.PathSeparator)
	for _, f := range r.File {
		target := filepath.Join(dst, f.Name)
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), clean) {
			return fmt.Errorf("pack zip: entry %q escapes the pack folder", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 64<<20))
		out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// Remove deletes an installed pack.
func Remove(id string) error {
	if id == "" || strings.ContainsAny(id, `/\`) || id == ".." {
		return fmt.Errorf("bad pack id %q", id)
	}
	return os.RemoveAll(filepath.Join(Root(), id))
}

// MB formats a byte count the way the rest of the app does: two decimals, and
// never 0.00 for something that exists.
func MB(n int64) string {
	m := float64(n) / (1024 * 1024)
	if n > 0 && m < 0.01 {
		return "0.01 MB"
	}
	return fmt.Sprintf("%.2f MB", m)
}
