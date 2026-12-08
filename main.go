// Command wisp is an agent-native audio workstation: a native Go UI over a
// Go audio engine, with every action reachable from the UI, a plugin folder and
// a loopback agent bridge.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/agent"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/session"
	"github.com/neko233-com/wisp/internal/view"
)

func main() {
	reg := plugins.NewRegistry()
	reg.Scan(plugins.PluginRoot())

	sess := session.New(reg)
	bridge, err := agent.Start(sess)
	if err != nil {
		sess.Logf("error", "agent bridge: %v", err)
	}
	if bridge != nil {
		sess.Logf("system", "Agent bridge on %s", bridge.URL())
	}
	for _, e := range reg.Errors() {
		sess.Logf("error", "plugin %s: %s", filepath.Base(e.Path), e.Err)
	}
	if p := initialProject(); p != "" {
		if err := sess.Open(p); err != nil {
			sess.Logf("error", "open %s: %v", p, err)
		}
	}

	app := view.New(sess, bridge)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Wisp",
			Width:     1480,
			Height:    940,
			MinWidth:  1180,
			MinHeight: 720,
			StateKey:  "wisp.main",
			Content:   ui.View(app.View()),
		})
		sess.Notify = func() { win.Invalidate() }
		mygo.App.OnQuit(func() { sess.Engine().Pause() })
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// initialProject opens a project passed on the command line.
func initialProject() string {
	for _, a := range os.Args[1:] {
		if filepath.Ext(a) == ".wisp" {
			if abs, err := filepath.Abs(a); err == nil {
				return abs
			}
			return a
		}
	}
	return ""
}
