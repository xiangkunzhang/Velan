package theme

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
)

// HoverAnimDuration 是微交互（悬停 / 焦点）换色的过渡时长：设计文档 §3.4
// 规定 150ms。页面统一取这个值，不要各自硬编码。
const HoverAnimDuration = 150 * time.Millisecond

// The kit is the thin adapter between the pages and the acrylic material
// system: a page asks the kit for a control, the kit asks acrylic for it.
// The signatures are unchanged, so the call sites do not move.
//
// Two rules the kit keeps for the pages:
//   - a control's resting fill is a wash, never a layer color;
//   - a panel does not paint a ground of its own, it keeps a hairline.

// AmbientBackdrop creates a full-bleed container that lets the window
// material through: the backdrop is the ground itself, veiled with the brand
// color, never an opaque canvas painted over the material.
//
// The main window paints its ground with acrylic.Ground; this is here for
// other surfaces that need the same backdrop.
func AmbientBackdrop(c *ui.Context, pal Palette) ui.Element {
	el := ui.Column(c).Grow(1).MinWidth(0)
	el.Background(acrylic.GroundColor(pal.Acrylic, c.Vibrancy()))
	return el
}

// FilledSurface 返回实底控件这一帧的洗色，走 acrylic.Wash 的 Filled 状态机：
// 静息 WashChip，悬停 / 按下 WashSelected。Ghost 控件（静息透明）才用
// WashHover —— 把 WashHover 用到实底卡片上，悬停会比静息还轻。
func FilledSurface(pal Palette, hovered bool) ui.Color {
	return pal.Acrylic.Wash(acrylic.Filled, hovered, false)
}

// RaisedCard 把交互卡片从窗口底上抬起来。
//
// 浅色：Raised 本身就画一条 1px 硬边（CardBorder）+ 两层软影。悬停时
// 沿用同一个 CardBorder，不换色、也不追加第二道 Shadow —— 两道 1px 叠
// 起来会合成约 0.27 的实边，看起来像「被选中」而不是「悬停」。反馈只由
// 填充 WashChip → WashSelected 承担；同一档的边在变深的底色上会自然暗
// 约 5 级（#D3D8DC → #CED2D6），与静息边仍是同一视觉层级。
//
// 深色：Raised 走 litEdge，上沿亮边来自 Ink 12%，无法参数化，补一道 1px
// 外阴影提亮。实测只 +10 级（#3D414A → #474B52），温和，保持 HairlineStrong。
//
// 边一律用 Shadow 画、不用 Border：状态切换只换颜色，边始终占 1px，不会
// 像内边距一样把内容往里挤、不会抖布局。
func RaisedCard(e ui.Element, pal Palette, hovered bool) ui.Element {
	p := pal.Acrylic
	e = acrylic.Raised(e, p)
	if hovered && p.Dark {
		e = e.Shadow(0, 0, 0, 1, p.HairlineStrong)
	}
	return e
}

// PrimaryButton renders the solid accent action button and reports clicks.
func PrimaryButton(c *ui.Context, key string, pal Palette, icon *ui.SVG, label string) bool {
	return PrimaryButtonState(c, key, pal, icon, label, false)
}

// PrimaryButtonState renders the solid accent action button, which may be
// disabled, and reports clicks.
func PrimaryButtonState(c *ui.Context, key string, pal Palette, icon *ui.SVG, label string, disabled bool) bool {
	return acrylic.PrimaryButton(c, pal.Acrylic, key, label, icon, disabled).Clicked()
}

// SecondaryButton renders a washed surface button and reports clicks.
func SecondaryButton(c *ui.Context, key string, pal Palette, icon *ui.SVG, label string) bool {
	return SecondaryButtonState(c, key, pal, icon, label, false)
}

// SecondaryButtonState renders a washed surface button, which may be
// disabled, and reports clicks.
func SecondaryButtonState(c *ui.Context, key string, pal Palette, icon *ui.SVG, label string, disabled bool) bool {
	return acrylic.Button(c, pal.Acrylic, key, label, icon, disabled).Clicked()
}

// AccentButton renders a washed button whose label wears the accent color:
// the action is called out without taking a solid fill. It returns the
// element, so a caller that needs its own sizing can ask Clicked itself.
func AccentButton(c *ui.Context, key string, pal Palette, icon *ui.SVG, label string) ui.Element {
	return acrylic.AccentButton(c, pal.Acrylic, key, label, icon, false)
}

// ChoiceButton renders a chip that shows it is the current choice: the
// selection band when selected, a wash otherwise.
func ChoiceButton(c *ui.Context, key string, pal Palette, label string, selected bool) bool {
	btn := ui.ButtonBase(c.Key(key)).Shrink(0).Height(26).Radius(6).Padding(0, 10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	fg, bg := pal.TextBody, pal.WashChip
	switch {
	case selected:
		fg, bg = pal.Accent, pal.Acrylic.Selection
	case btn.Hovered():
		fg, bg = pal.Text, pal.WashSelected
	}
	btn.Background(bg).Border(1, pal.Border)
	btn.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
	return btn.Clicked()
}

// SearchField renders a washed search input and returns the input element
// (ask it Focused / Changed).
func SearchField(c *ui.Context, key string, pal Palette, value *string, placeholder string) ui.Element {
	return acrylic.SearchField(c, pal.Acrylic, key, value, placeholder)
}

// Chip renders a small washed badge with an optional status dot.
func Chip(c *ui.Context, key string, pal Palette, label string, dot ui.Color) ui.Element {
	return acrylic.Chip(c, pal.Acrylic, key, label, dot)
}

// IconButton renders a ghost icon button.
func IconButton(c *ui.Context, key string, pal Palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	return acrylic.IconButton(c, pal.Acrylic, key, label, icon, disabled)
}

// ToolButton renders a ghost button with an icon and a label.
func ToolButton(c *ui.Context, key string, pal Palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	return acrylic.ToolButton(c, pal.Acrylic, key, label, icon, disabled)
}

// SegmentedText renders a washed text segmented control.
func SegmentedText(c *ui.Context, key string, pal Palette, selected *int, labels ...string) ui.Element {
	return acrylic.SegmentedText(c, pal.Acrylic, key, selected, labels...)
}

// Checkbox renders a washed check box.
func Checkbox(c *ui.Context, key string, pal Palette, checked *bool, label string) ui.Element {
	return acrylic.Checkbox(c, pal.Acrylic, key, checked, label)
}

// HeaderStrip renders a raised card header with a hairline under it.
func HeaderStrip(c *ui.Context, key string, pal Palette) ui.Element {
	return acrylic.HeaderStrip(c, pal.Acrylic, key)
}

// FooterStrip renders a raised card footer with a hairline over it.
func FooterStrip(c *ui.Context, key string, pal Palette) ui.Element {
	return acrylic.FooterStrip(c, pal.Acrylic, key)
}

// Splitter renders a draggable hairline between two panes.
func Splitter(c *ui.Context, key string, pal Palette, size *float32, lo, hi, reset float32, vertical bool) ui.Element {
	return acrylic.Splitter(c, pal.Acrylic, key, size, lo, hi, reset, vertical)
}

// EmptyState renders a centered empty-state card with an icon well, title,
// description, and an optional primary call-to-action button. The card keeps
// a hairline instead of painting a ground: it sits on the acrylic card, and a
// filled panel inside it would be a solid board on frosted material.
func EmptyState(c *ui.Context, pal Palette, icon *ui.SVG, title, desc, ctaLabel string, onCTA func()) {
	ui.Box(c).Fill().Center().Padding(24).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(480).Padding(36, 28).Radius(14).
			Border(1, pal.Border).Center().Gap(14).Children(func() {
			if icon != nil {
				ui.Box(c).Size(52, 52).Radius(14).Background(pal.Accent.Alpha(0.10)).Center().Children(func() {
					ui.Icon(c, icon).Size(24, 24).TextColor(pal.Accent)
				})
			}
			ui.Column(c).FillWidth().Center().Gap(6).Children(func() {
				ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(pal.Text).TextAlign(ui.Center)
				if desc != "" {
					ui.Text(c, desc).FontSize(13).TextColor(pal.TextMuted).TextAlign(ui.Center)
				}
			})
			if ctaLabel != "" && onCTA != nil {
				if PrimaryButton(c, "empty-cta-"+title, pal, nil, ctaLabel) {
					onCTA()
				}
			}
		})
	})
}
