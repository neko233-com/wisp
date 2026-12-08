//go:build windows

package plugins

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

// dllAPI is the C ABI a Wisp shared-library plugin exports:
//
//	int32_t wisp_plugin_api(void);                       // returns 1
//	void*   wisp_plugin_create(void);
//	void    wisp_plugin_process(void*, float*, int32, int32);
//	void    wisp_plugin_set_param(void*, const char*, float);
//	void    wisp_plugin_reset(void*);
//	void    wisp_plugin_destroy(void*);
//
// The ABI is deliberately flat: no callbacks, no host structs, no C++.
type dllAPI struct {
	handle   windows.Handle
	create   func() uintptr
	process  func(inst uintptr, buf *float32, frames int32, channels int32)
	setParam func(inst uintptr, id *byte, value float32)
	reset    func(inst uintptr)
	destroy  func(inst uintptr)
}

var dllCache = struct {
	sync.Mutex
	m map[string]*dllAPI
}{m: map[string]*dllAPI{}}

func openDLL(path string) (*dllAPI, error) {
	dllCache.Lock()
	defer dllCache.Unlock()
	if api, ok := dllCache.m[path]; ok {
		return api, nil
	}
	h, err := windows.LoadLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	proc := func(name string) (uintptr, error) {
		p, err := windows.GetProcAddress(h, name)
		if err != nil {
			return 0, fmt.Errorf("%s: missing %s", path, name)
		}
		return p, nil
	}
	api := &dllAPI{handle: h}
	syms := []struct {
		name string
		dst  any
	}{
		{"wisp_plugin_create", &api.create},
		{"wisp_plugin_process", &api.process},
		{"wisp_plugin_set_param", &api.setParam},
		{"wisp_plugin_reset", &api.reset},
		{"wisp_plugin_destroy", &api.destroy},
	}
	for _, s := range syms {
		addr, err := proc(s.name)
		if err != nil {
			_ = windows.FreeLibrary(h)
			return nil, err
		}
		purego.RegisterFunc(s.dst, addr)
	}
	if addr, err := proc("wisp_plugin_api"); err == nil {
		var apiFn func() int32
		purego.RegisterFunc(&apiFn, addr)
		if v := apiFn(); v != APIVersion {
			_ = windows.FreeLibrary(h)
			return nil, fmt.Errorf("%s: plugin api %d, host speaks %d", path, v, APIVersion)
		}
	}
	dllCache.m[path] = api
	return api, nil
}

func dllFactory(path string, info Info) (func() (Processor, error), error) {
	api, err := openDLL(path)
	if err != nil {
		return nil, err
	}
	return func() (Processor, error) {
		inst := api.create()
		if inst == 0 {
			return nil, fmt.Errorf("%s: create returned nil", info.ID)
		}
		p := &dllPlugin{api: api, inst: inst, params: map[string]float64{}}
		for _, spec := range info.Params {
			p.params[spec.ID] = spec.Default
		}
		return p, nil
	}, nil
}

type dllPlugin struct {
	api    *dllAPI
	inst   uintptr
	params map[string]float64
}

func (d *dllPlugin) Prepare(sr int) {}

func (d *dllPlugin) Process(buf []float32, frames int, ctx Context) {
	if frames <= 0 || len(buf) < frames*2 {
		return
	}
	d.api.process(d.inst, unsafe.SliceData(buf), int32(frames), 2)
}

func (d *dllPlugin) SetParam(id string, v float64) {
	d.params[id] = v
	b := append([]byte(id), 0)
	d.api.setParam(d.inst, unsafe.SliceData(b), float32(v))
}

func (d *dllPlugin) Param(id string) float64 { return d.params[id] }

func (d *dllPlugin) Reset() {
	if d.api.reset != nil {
		d.api.reset(d.inst)
	}
}

func (d *dllPlugin) Close() error {
	if d.inst != 0 {
		d.api.destroy(d.inst)
		d.inst = 0
	}
	return nil
}
