package agent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/session"
)

// TestBridgeRoundTrip drives the same HTTP surface an agent uses.
func TestBridgeRoundTrip(t *testing.T) {
	reg := plugins.NewRegistry()
	s := session.New(reg)
	// Stand in for the UI loop: run queued session calls on a timer.
	go func() {
		for range time.Tick(5 * time.Millisecond) {
			s.Drain()
		}
	}()
	srv, err := Start(s)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	get := func(path string) (int, string) {
		req, _ := http.NewRequest("GET", srv.URL()+path, nil)
		req.Header.Set("Authorization", "Bearer "+srv.Token())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return res.StatusCode, buf.String()
	}
	post := func(body string) string {
		req, _ := http.NewRequest("POST", srv.URL()+"/exec", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+srv.Token())
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return buf.String()
	}

	if code, _ := get("/health"); code != 200 {
		t.Fatalf("health = %d", code)
	}
	if code, _ := get("/state"); code != 200 {
		t.Fatalf("state = %d", code)
	}

	out := post(`{"cmd":"demo.load","args":{"id":"cinematic-drift"}}`)
	var reply struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		t.Fatalf("bad reply %q: %v", out, err)
	}
	if !reply.OK {
		t.Fatalf("exec failed: %s", reply.Error)
	}
	_, state := get("/state")
	if !strings.Contains(state, "Cinematic Drift") {
		t.Fatalf("state does not show the demo: %s", state)
	}

	// Unauthenticated calls are refused.
	req, _ := http.NewRequest("GET", srv.URL()+"/state", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("no-token status = %d", res.StatusCode)
	}
}
