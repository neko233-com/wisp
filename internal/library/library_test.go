package library

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// packFixture builds an in-memory zip with two wav entries.
func packFixture(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("RIFF....WAVEfmt ")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testServer serves index.json and one pack zip, and reports the index.
func testServer(t *testing.T, entry Entry) *httptest.Server {
	t.Helper()
	zipData := packFixture(t, "kick.wav", "snare.wav")
	mux := http.NewServeMux()
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		e := entry
		e.URL = ""
		idx := Index{Name: "Test Library", Version: "1.0.0", Packs: []Entry{e}}
		json.NewEncoder(w).Encode(idx)
	})
	mux.HandleFunc("/packs/test-pack.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipData)
	})
	return httptest.NewServer(mux)
}

func TestInstallDownloadsVerifiesAndExtracts(t *testing.T) {
	t.Setenv("WISP_LIBRARY_DIR", t.TempDir())
	zipData := packFixture(t, "kick.wav", "snare.wav")
	sum := sha256Hex(zipData)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipData)
	}))
	defer srv.Close()

	inst, err := Install(context.Background(), Entry{
		ID: "test-pack", Name: "Test Pack", URL: srv.URL, SHA256: sum,
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if inst.Files != 2 {
		t.Fatalf("files = %d, want 2", inst.Files)
	}
	for _, n := range []string{"kick.wav", "snare.wav", "pack.json"} {
		if _, err := os.Stat(filepath.Join(inst.Path, n)); err != nil {
			t.Fatalf("%s missing: %v", n, err)
		}
	}
	packs, err := Local()
	if err != nil || len(packs) != 1 || packs[0].ID != "test-pack" {
		t.Fatalf("local = %v, %v", packs, err)
	}
	if packs[0].Name != "Test Pack" {
		t.Fatalf("name from pack.json = %q", packs[0].Name)
	}
}

func TestInstallRefusesBadHash(t *testing.T) {
	t.Setenv("WISP_LIBRARY_DIR", t.TempDir())
	zipData := packFixture(t, "kick.wav")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipData)
	}))
	defer srv.Close()

	_, err := Install(context.Background(), Entry{
		ID: "bad", URL: srv.URL, SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	})
	if err == nil {
		t.Fatal("expected a hash mismatch")
	}
	if _, err := os.Stat(filepath.Join(Root(), "bad")); !os.IsNotExist(err) {
		t.Fatal("a failed install left a folder behind")
	}
}

func TestUnzipRefusesEscape(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../outside.wav")
	w.Write([]byte("x"))
	zw.Close()
	f.Close()

	if err := unzip(zipPath, filepath.Join(dir, "dest")); err == nil {
		t.Fatal("zip slip was allowed")
	}
}

func TestFetchIndexAndSearch(t *testing.T) {
	srv := testServer(t, Entry{ID: "deep-bass", Name: "Deep Bass", Kind: "bass", Tags: []string{"sub"}})
	defer srv.Close()

	idx, err := FetchIndexURL(context.Background(), srv.URL+"/index.json")
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	if len(idx.Packs) != 1 || idx.Packs[0].ID != "deep-bass" {
		t.Fatalf("packs = %+v", idx.Packs)
	}
	if got := idx.Search("sub"); len(got) != 1 {
		t.Fatalf("tag search = %v", got)
	}
	if got := idx.Search("nothing"); len(got) != 0 {
		t.Fatalf("empty search = %v", got)
	}
	if _, ok := idx.Find("deep-bass"); !ok {
		t.Fatal("find failed")
	}
}

func TestRemoveRejectsTraversal(t *testing.T) {
	t.Setenv("WISP_LIBRARY_DIR", t.TempDir())
	if err := Remove("../etc"); err == nil {
		t.Fatal("traversal id was accepted")
	}
	if err := Remove("fine"); err != nil {
		t.Fatalf("plain remove: %v", err)
	}
}

func TestMB(t *testing.T) {
	cases := map[int64]string{
		0:          "0.00 MB",
		1:          "0.01 MB",
		1024:       "0.01 MB",
		1048576:    "1.00 MB",
		2304502:    "2.20 MB",
		1073741824: "1024.00 MB",
	}
	for in, want := range cases {
		if got := MB(in); got != want {
			t.Errorf("MB(%d) = %q, want %q", in, got, want)
		}
	}
}
