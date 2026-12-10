// Package agent exposes the open project to agents over a loopback HTTP API.
// Every command the UI can run is one POST away, so an agent edits the same
// document a person sees, with undo and the same validation.
package agent

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/neko233-com/wisp/internal/session"
)

// Server is the loopback bridge.
type Server struct {
	sess  *session.Session
	ln    net.Listener
	token string
	http  *http.Server
}

// Start listens on a random loopback port and writes a connection file agents
// can read.
func Start(s *session.Session) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var b [18]byte
	_, _ = rand.Read(b[:])
	srv := &Server{sess: s, ln: ln, token: hex.EncodeToString(b[:])}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", srv.health)
	mux.HandleFunc("/state", srv.auth(srv.state))
	mux.HandleFunc("/exec", srv.auth(srv.exec))
	mux.HandleFunc("/openapi.json", srv.auth(srv.openapi))
	srv.http = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.http.Serve(ln) }()
	srv.writeConnectionFile()
	return srv, nil
}

// URL is the bridge's base URL.
func (s *Server) URL() string { return "http://" + s.ln.Addr().String() }

// Token is the bearer token required by /exec.
func (s *Server) Token() string { return s.token }

// Running reports whether the listener is up.
func (s *Server) Running() bool { return s != nil && s.ln != nil }

// Close stops the bridge.
func (s *Server) Close() {
	if s.http != nil {
		_ = s.http.Close()
	}
}

func (s *Server) writeConnectionFile() {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "Wisp", "agent.json")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	payload := map[string]any{
		"url": s.URL(), "token": s.token, "pid": os.Getpid(),
		"docs": s.URL() + "/openapi.json",
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	_ = os.WriteFile(path, data, 0o600)
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		if len(got) > 7 && got[:7] == "Bearer " {
			got = got[7:]
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeJSON(w, 401, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "app": "wisp"})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	out, err := s.sess.Exec("state", nil)
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true,"result":`+out+`}`)
}

type execRequest struct {
	Cmd  string         `json:"cmd"`
	Args map[string]any `json:"args"`
}

func (s *Server) exec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]any{"ok": false, "error": "POST only"})
		return
	}
	var req execRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": "bad json: " + err.Error()})
		return
	}
	out, err := s.sess.Exec(req.Cmd, req.Args)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "result": out})
}

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"openapi": "3.0.0",
		"info": map[string]any{
			"title":       "Wisp agent bridge",
			"version":     "1",
			"description": "Control the open Wisp project. POST /exec with {\"cmd\":..., \"args\":{...}}. GET /state returns the project summary.",
		},
		"servers": []any{map[string]any{"url": s.URL()}},
		"paths": map[string]any{
			"/state": map[string]any{"get": map[string]any{"summary": "Project summary"}},
			"/exec": map[string]any{"post": map[string]any{
				"summary": "Run a command",
				"requestBody": map[string]any{"content": map[string]any{"application/json": map[string]any{
					"schema": map[string]any{"type": "object", "properties": map[string]any{
						"cmd":  map[string]any{"type": "string"},
						"args": map[string]any{"type": "object"},
					}, "required": []string{"cmd"}},
				}}},
			}},
		},
		"x-commands": []string{
			"state", "transport.play", "transport.pause", "transport.stop", "transport.seek",
			"bpm.set", "loop.set", "track.add", "track.remove", "track.set",
			"track.duplicate", "track.move", "track.flag", "track.mix",
			"clip.add", "clip.delete", "clip.split", "clip.duplicate", "clip.move",
			"clip.resize", "clip.set", "clip.bounce", "clip.stretch", "clip.pitch",
			"note.add", "note.list", "note.set", "note.delete",
			"fx.add", "fx.remove", "fx.param", "fx.mix", "fx.bypass",
			"send.add", "send.set", "send.remove", "instrument.set",
			"automation.set", "automation.remove", "automation.clear",
			"timesig.set", "master.gain",
			"record.start", "record.stop", "metronome", "midi.feed", "input.list",
			"input.use", "monitor", "input.level", "output.list", "output.use",
			"demo.list", "demo.load", "project.new", "project.save", "project.open",
			"project.render", "project.import", "plugin.list", "plugin.scan",
			"library.list", "library.import", "undo", "redo",
		},
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Summary is a short human line for logs.
func (s *Server) Summary() string {
	return fmt.Sprintf("agent bridge %s", s.URL())
}
