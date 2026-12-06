// Package list implements BrowseShell and separated list page templates
// (FileBrowser, PosterGrid, ChannelList).
package list

import (
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

// Shell renders the shared browse page inline toolbar and body slot.
// The global window titlebar is rendered once by the application shell.
func Shell(c *ui.Context, _ string, _ float32, right, controls, body func()) {
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Column(c).Fill().Children(func() {
		if right != nil || controls != nil {
			ui.Column(c).FillWidth().Padding(8, 24, 10, 24).Gap(8).
				Border(0, pal.Border).Children(func() {
				if right != nil {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spacer(c)
						right()
					})
				}
				if controls != nil {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(controls)
				}
			})
		}
		ui.Box(c).Grow(1).FillWidth().MinHeight(0).Children(body)
	})
}
