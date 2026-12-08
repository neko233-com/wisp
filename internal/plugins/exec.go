package plugins

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os/exec"
	"sync"
	"time"
)

// execFactory builds out-of-process plugins. The child speaks newline-delimited
// JSON on stdin/stdout:
//
//	{"id":1,"method":"init","params":{"sampleRate":48000,"params":{...}}}
//	{"id":2,"method":"process","params":{"frames":256,"channels":2,"audio":"<f32le base64>"}}
//	{"id":2,"result":{"audio":"<f32le base64>"}}
//
// A plugin that dies or misses its deadline is bypassed, never the host.
func execFactory(dir string, m Manifest, info Info) func() (Processor, error) {
	return func() (Processor, error) {
		p := &execProc{info: info, params: map[string]float64{}, dir: dir, cmdline: m.Exec}
		for _, spec := range info.Params {
			p.params[spec.ID] = spec.Default
		}
		if err := p.start(); err != nil {
			return nil, err
		}
		return p, nil
	}
}

type execProc struct {
	mu      sync.Mutex
	info    Info
	params  map[string]float64
	dir     string
	cmdline []string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	nextID  int
	dead    bool
	err     error
}

type rpcRequest struct {
	ID     int            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params,omitempty"`
}

type rpcResponse struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func (p *execProc) start() error {
	if len(p.cmdline) == 0 {
		return fmt.Errorf("exec plugin %s: empty command", p.info.ID)
	}
	cmd := exec.Command(p.cmdline[0], p.cmdline[1:]...)
	cmd.Dir = p.dir
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	p.cmd = cmd
	p.stdin = in
	p.stdout = bufio.NewReaderSize(out, 1<<16)
	p.nextID = 0
	p.dead = false
	return nil
}

// call sends one request and waits for its reply.
func (p *execProc) call(method string, params map[string]any, timeout time.Duration) (json.RawMessage, error) {
	p.nextID++
	id := p.nextID
	req := rpcRequest{ID: id, Method: method, Params: params}
	line, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	line = append(line, '\n')
	if _, err := p.stdin.Write(line); err != nil {
		p.dead = true
		return nil, err
	}
	type reply struct {
		data []byte
		err  error
	}
	ch := make(chan reply, 1)
	go func() {
		b, err := p.stdout.ReadBytes('\n')
		ch <- reply{b, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			p.dead = true
			return nil, r.err
		}
		var resp rpcResponse
		if err := json.Unmarshal(r.data, &resp); err != nil {
			return nil, err
		}
		if resp.Error != "" {
			return nil, fmt.Errorf("%s", resp.Error)
		}
		return resp.Result, nil
	case <-time.After(timeout):
		p.dead = true
		_ = p.stdin.Close()
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		return nil, fmt.Errorf("exec plugin %s timed out", p.info.ID)
	}
}

func (p *execProc) Prepare(sr int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dead {
		if err := p.start(); err != nil {
			p.err = err
			return
		}
	}
	params := make(map[string]any, len(p.params)+1)
	params["sampleRate"] = sr
	params["params"] = p.params
	// init is off the audio thread: a cold python start on a loaded CI runner
	// takes seconds. A 3 s budget flaked on windows-latest; the real-time
	// budget lives in Process, not here.
	if _, err := p.call("init", params, 10*time.Second); err != nil {
		p.err = err
	}
}

func (p *execProc) Process(buf []float32, frames int, ctx Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dead {
		return
	}
	raw := make([]byte, len(buf)*4)
	for i, v := range buf {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
	}
	params := map[string]any{
		"frames":    frames,
		"channels":  2,
		"sampleRate": ctx.SampleRate,
		"bpm":        ctx.BPM,
		"audio":      base64.StdEncoding.EncodeToString(raw),
	}
	res, err := p.call("process", params, 400*time.Millisecond)
	if err != nil {
		p.err = err
		return
	}
	var out struct {
		Audio string `json:"audio"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		p.err = err
		return
	}
	decoded, err := base64.StdEncoding.DecodeString(out.Audio)
	if err != nil || len(decoded) != len(raw) {
		return
	}
	for i := range buf {
		buf[i] = math.Float32frombits(binary.LittleEndian.Uint32(decoded[i*4:]))
	}
}

func (p *execProc) SetParam(id string, v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.params[id] = v
}

func (p *execProc) Param(id string) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.params[id]
}

func (p *execProc) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dead {
		return
	}
	_, _ = p.call("reset", nil, 500*time.Millisecond)
}

func (p *execProc) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.stdin.Close()
		done := make(chan struct{})
		go func() { _, _ = p.cmd.Process.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
			_ = p.cmd.Process.Kill()
		}
	}
	return nil
}

