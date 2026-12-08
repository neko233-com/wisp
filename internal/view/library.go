package view

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/neko233-com/wisp/internal/library"
)

// libraryView browses the sample library that lives outside the binary. Clicking
// a sample adds it as an audio clip on a new track — the same call the CLI and
// the agent bridge make.
func (a *App) libraryView(c *ui.Context) {
	s := a.S
	a.refreshLibrary(1200 * time.Millisecond)
	packs := a.libPacks()
	busy, libErr := a.libState()

	ui.Column(c).Fill().Padding(16, 14).Gap(10).Children(func() {
		// Header.
		ui.Row(c).FillWidth().Height(46).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "LIBRARY").FontSize(15).Bold()
					ui.Textf(c, "%d packs · %d samples", len(packs), a.libSampleCount()).FontSize(11).TextColor(colFaint)
				})
				ui.Text(c, library.Root()).FontSize(9.5).TextColor(colFaint)
			})
			if busy {
				ui.Text(c, "syncing…").FontSize(11).TextColor(colWarn)
			}
			if libErr != "" {
				ui.Text(c, "last error: "+libErr).FontSize(9.5).TextColor(colDanger)
			}
			a.pillButton(c, "SYNC", a.LibBusy, func() { a.syncLibrary() })
			a.pillButton(c, "FOLDER", false, func() { _ = mygo.Shell.OpenPath(library.Root()) })
			a.pillButton(c, "REFRESH", false, func() {
				a.libMu.Lock()
				a.LibAt = time.Time{}
				a.libMu.Unlock()
			})
		})

		ui.Box(c).Height(1).Background(colLine)

		if len(packs) == 0 {
			a.emptyLibrary(c)
			return
		}

		ui.Row(c).Grow(1).FillWidth().Gap(12).Children(func() {
			// Packs.
			ui.Column(c).Width(280).Shrink(0).FillHeight().Gap(3).Children(func() {
				for _, p := range packs {
					p := p
					sel := a.LibSel == p.ID
					el := ui.Row(c).FillWidth().Height(52).Radius(6).Padding(10, 0).AlignItems(ui.Center)
					hover := el.Hovered()
					el.Draw(func(pt *ui.Painter, r ui.Rect) {
						switch {
						case sel:
							pt.Fill(r, withAlpha(colAccent, 0.14), 6)
							pt.Fill(ui.Rect{X: r.X, Y: r.Y + 10, W: 3, H: r.H - 20}, colAccent, 2)
						case hover:
							pt.Fill(r, colPanel2, 6)
						}
						pt.Text(r.X+12, r.Y+9, p.Name, 12.5, colText)
						pt.Text(r.X+12, r.Y+28, fmt.Sprintf("%d samples", p.Files), 9.5, colFaint)
						pt.Text(r.X+r.W-12-textWidth(library.MB(p.Bytes), 9.5), r.Y+28, library.MB(p.Bytes), 9.5, colFaint)
					}).Cursor(ui.CursorPointer)
					el.OnClick(func() { a.LibSel = p.ID })
				}
			})

			ui.Box(c).Width(1).FillHeight().Background(colLine)

			// Samples of the selected pack.
			cur, ok := library.InstalledPack(a.LibSel)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Gap(2).Children(func() {
				if !ok {
					ui.Text(c, "Select a pack").FontSize(12).TextColor(colFaint)
					return
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, cur.Name).FontSize(13).Bold()
					ui.Text(c, "click a sample to add it as an audio track").FontSize(9.5).TextColor(colFaint)
				})
				ui.Box(c).Height(6)
				for _, f := range cur.Samples {
					f := f
					el := ui.Row(c).FillWidth().Height(38).Radius(6).Padding(10, 0).AlignItems(ui.Center)
					hover := el.Hovered()
					el.Draw(func(pt *ui.Painter, r ui.Rect) {
						if hover {
							pt.Fill(r, colPanel2, 6)
						}
						pt.Text(r.X+8, r.Y+11, filepath.Base(f), 12, colText)
						pt.Text(r.X+r.W-74, r.Y+12, "+ ADD", 9.5, withAlpha(colAccent, 0.85))
					}).Cursor(ui.CursorPointer)
					el.OnClick(func() {
						if err := s.ImportAudio(f, ""); err != nil {
							s.SetNotice("Library: " + err.Error())
							return
						}
						s.SetNotice("Library: added " + filepath.Base(f))
					})
				}
			})
		})
	})
}

// emptyLibrary explains the model instead of showing a blank panel.
func (a *App) emptyLibrary(c *ui.Context) {
	ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Box(c).Grow(1)
		ui.Text(c, "No samples installed").FontSize(18).Bold()
		ui.Text(c, "The library is a separate public repo, not bundled with Wisp:").FontSize(11).TextColor(colMuted)
		ui.Text(c, library.IndexURL()).FontSize(10).TextColor(colFaint)
		ui.Box(c).Height(8)
		ui.Text(c, "press SYNC to install every pack, or:").FontSize(11).TextColor(colMuted)
		ui.Text(c, "wisp library index   ·   wisp library get neon-kit").FontSize(11).TextColor(colAccent)
		ui.Box(c).Grow(1)
	})
}

func (a *App) libPacks() []library.Installed {
	a.libMu.Lock()
	defer a.libMu.Unlock()
	out := make([]library.Installed, len(a.Lib))
	copy(out, a.Lib)
	return out
}

func (a *App) libSampleCount() int {
	a.libMu.Lock()
	defer a.libMu.Unlock()
	n := 0
	for _, p := range a.Lib {
		n += p.Files
	}
	return n
}

func (a *App) libState() (bool, string) {
	a.libMu.Lock()
	defer a.libMu.Unlock()
	return a.LibBusy, a.LibErr
}

// refreshLibrary rescans the folder at most once per interval; the view rebuilds
// every frame, so an unthrottled Walk would run 60 times a second.
func (a *App) refreshLibrary(interval time.Duration) {
	a.libMu.Lock()
	due := time.Since(a.LibAt) > interval
	a.libMu.Unlock()
	if !due {
		return
	}
	packs, err := library.Local()
	a.libMu.Lock()
	a.LibAt = time.Now()
	a.Lib = packs
	if err != nil {
		a.LibErr = err.Error()
	}
	if a.LibSel == "" && len(packs) > 0 {
		a.LibSel = packs[0].ID
	}
	a.libMu.Unlock()
}

// syncLibrary installs every pack the index lists and we do not have yet. It runs
// off the UI thread; the view only reads the flags.
func (a *App) syncLibrary() {
	a.libMu.Lock()
	if a.LibBusy {
		a.libMu.Unlock()
		return
	}
	a.LibBusy = true
	a.LibErr = ""
	a.libMu.Unlock()
	a.S.SetNotice("Library: fetching index…")

	go func() {
		done := func(err error) {
			a.libMu.Lock()
			a.LibBusy = false
			a.LibAt = time.Time{}
			if err != nil {
				a.LibErr = err.Error()
			}
			a.libMu.Unlock()
			if err != nil {
				a.S.SetNotice("Library: " + err.Error())
			} else {
				a.S.SetNotice("Library: up to date")
			}
		}
		ctx := context.Background()
		idx, err := library.FetchIndex(ctx)
		if err != nil {
			done(err)
			return
		}
		for _, e := range idx.Packs {
			if _, ok := library.InstalledPack(e.ID); ok {
				continue
			}
			if _, err := library.Install(ctx, e); err != nil {
				done(err)
				return
			}
		}
		done(nil)
	}()
}
