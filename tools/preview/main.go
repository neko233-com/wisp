// Command preview renders Wisp's UI to PNG files for layout checks.
package main

import (
	"fmt"
	"image/png"
	"os"

	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/session"
	"github.com/neko233-com/wisp/internal/view"
)

func main() {
	reg := plugins.NewRegistry()
	reg.Scan(plugins.PluginRoot())
	sess := session.New(reg)
	app := view.New(sess, nil)
	w, h := 1480, 940
	img := ui.Render(app.View(), w, h, 1)
	f, err := os.Create("preview.png")
	if err != nil {
		panic(err)
	}
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
	f.Close()
	fmt.Println("wrote preview.png", w, h)

	// A second shot with a demo loaded and the mixer open.
	if err := sess.LoadDemo("neon-drive"); err == nil {
		app2 := view.New(sess, nil)
		shot("preview-mixer.png", func(c *ui.Context) { app2.SetTab(1); app2.View()(c) })
	}

	// Library tab: whatever packs are installed locally (empty state is fine).
	app3 := view.New(sess, nil)
	shot("preview-library.png", func(c *ui.Context) { app3.SetTab(3); app3.View()(c) })

	// Track inspector: the input block belongs to an audio track, so open one
	// and select it rather than shooting a panel that shows nothing.
	if demoErr := sess.LoadDemo("neon-drive"); demoErr == nil {
		t := sess.AddTrack("Vox", model.TrackAudio, "")
		sess.SelectTrack(t.ID)
	}
	app4 := view.New(sess, nil)
	// Pinned so the shot shows the empty state on every machine instead of
	// whatever capture device the render box happens to have.
	app4.SetInputs(nil)
	shot("preview-input.png", func(c *ui.Context) { app4.SetTab(0); app4.SetRight(1); app4.View()(c) })
}

func shot(name string, viewFn func(*ui.Context)) {
	img := ui.Render(viewFn, 1480, 940, 1)
	f, err := os.Create(name)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
	fmt.Println("wrote", name)
}
