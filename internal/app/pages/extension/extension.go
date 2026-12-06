// Package extension implements the compliant Extension Center placeholder page.
package extension

import (
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	ext "github.com/xiangkunzhang/Velan/internal/provider/extension"
)

// View renders the Extension Center placeholder. The selection behind it is
// written down in docs/EXTENSION_RESEARCH.md: declarative rule packs first,
// sandboxed WASM components second.
func View(c *ui.Context, pal theme.Palette, manifests []ext.Manifest) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Text(c, "扩展中心").FontSize(22).FontWeight(700).TextColor(pal.Text)
		ui.Box(c).FillWidth().Padding(20, 20).Radius(theme.CardRadius).
			Border(1, pal.Border).Gap(8).Children(func() {
			ui.Text(c, "合规本地扩展容器（已预留标准接口）").FontSize(15).FontWeight(600).TextColor(pal.Text)
			ui.Text(c, "主程序默认零内置商业平台接口；选型结论见 docs/EXTENSION_RESEARCH.md：先落地声明式规则包，再落地沙箱化的 WASM 计算组件。").
				FontSize(13).TextColor(pal.TextBody)
		})
		for _, m := range manifests {
			ui.Row(c.Key("ext-"+m.ID)).FillWidth().Padding(12, 14).Radius(theme.ControlRadius).
				Background(pal.WashChip).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, theme.IconPuzzle).Size(16, 16).TextColor(pal.Accent)
				ui.Text(c, m.Name).FontSize(13.5).FontWeight(500).TextColor(pal.Text)
				ui.Text(c, "v"+m.Version).FontSize(11.5).TextColor(pal.TextMuted)
			})
		}
	})
}
