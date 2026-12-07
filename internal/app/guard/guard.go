// Package guard holds the material rules of the Velan app layer.
//
// The pages and the shell sit on one acrylic working card. Two things break
// that:
//
//   - an opaque layer color (Surface, BgCanvas, Ground, Card, …) painted as a
//     control's resting fill is a solid board punched through the material;
//   - a framework widget that carries its own skin (ui.Button, ui.SearchField,
//     ui.Segmented, and a ui.TextInput without an explicit background) paints
//     an opaque face of its own.
//
// The check walks the app tree and reports both. The rules live here rather
// than in internal/acrylic so that the material package never has to know
// about the app.
package guard

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// PaletteVar is the name the app gives its palette variable. The static scan
// only recognises layer colors reached through it.
const PaletteVar = "pal"

// OpaqueFields are the palette fields that hold an opaque layer color. They
// are legal as the ground of exactly one layer and illegal as a fill.
var OpaqueFields = map[string]string{
	"Surface":       "面板 / 条带不铺底；Ghost 静息透明、悬停 WashHover；Filled 静息 WashChip、悬停 WashSelected；按下 / 选中 WashSelected",
	"SurfaceHover":  "Ghost 悬停用 WashHover；Filled 悬停跳 WashSelected（别退回更轻的一级）",
	"SurfaceActive": "按下 / 选中用 WashSelected",
	"BgCanvas":      "窗口底是 acrylic.Ground，不是实铺的画布",
	"BgSidebar":     "侧栏直接坐在窗口底上，不铺底",
	"BgOverlay":     "遮罩用半透明黑，不铺层色",
	"FloatPanel":    "浮层用 acrylic.PopoverSurface：实色，但那是浮层自己的面",
	"Modal":         "模态用 acrylic.Modal",
	"NoticeBg":      "提示条用 WashChip + 强调色字",
}

// AcrylicOpaqueFields are the acrylic layer colors, reached as
// pal.Acrylic.<Field>.
var AcrylicOpaqueFields = map[string]string{
	"Ground":  "窗口底这一层",
	"Card":    "工作卡这一层",
	"Popover": "浮层面用 acrylic.PopoverSurface",
	"Modal":   "模态面用 acrylic.Modal",
	"Code":    "代码画布",
}

// SkinnedWidgets are the framework widgets that carry their own opaque face.
// The value says what to use instead.
var SkinnedWidgets = map[string]string{
	"ui.Button":        "用 theme.SecondaryButton / theme.PrimaryButton",
	"ui.SearchField":   "用 theme.SearchField",
	"ui.Segmented":     "用 theme.SegmentedText",
	"ui.Checkbox":      "用 theme.Checkbox（框架那颗未勾选时铺 t.Background，不透明）",
	"ui.Radio":         "用 theme.Checkbox / theme.ChoiceButton",
	"ui.Split":         "用 theme.Splitter",
	"ui.SplitVertical": "用 theme.Splitter",
}

// TextInputWidget is the framework input: it paints t.Surface of its own, so
// it has to name its own background.
const TextInputWidget = "ui.TextInput"

// Violation is one place that breaks a material rule.
type Violation struct {
	File string
	Line int
	Fn   string
	What string
	Fix  string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s:%d (%s): %s —— %s", v.File, v.Line, v.Fn, v.What, v.Fix)
}

// Owners lists the places that are allowed to paint an opaque layer, keyed by
// "file" or "file:function". Every entry has to say why, and every entry has
// to be hit: an entry that no longer matches anything is an error, so the
// whitelist cannot rot.
var Owners = map[string]string{}

// Check walks the Go files under root and returns every violation it finds.
func Check(root string) ([]Violation, error) {
	var violations []Violation
	used := map[string]bool{}

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			if name := d.Name(); name == "testdata" || (strings.HasPrefix(name, ".") && name != ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)

		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, src, 0)
		if perr != nil {
			return fmt.Errorf("parse %s: %w", rel, perr)
		}
		lines := strings.Split(string(src), "\n")

		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			owner := ownerOf(rel, fn.Name.Name)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					what, fix, ok := layerColor(n)
					if !ok {
						what, fix, ok = acrylicLayer(n)
					}
					if !ok {
						return true
					}
					if owner != "" {
						used[owner] = true
						return true
					}
					violations = append(violations, Violation{
						File: rel, Line: fset.Position(n.Pos()).Line, Fn: fn.Name.Name,
						What: what, Fix: fix,
					})
				case *ast.CallExpr:
					what, fix, ok := skinnedWidget(n, fset)
					if !ok {
						return true
					}
					if textInputHasBackground(n, fset, lines) {
						return true
					}
					if owner != "" {
						used[owner] = true
						return true
					}
					violations = append(violations, Violation{
						File: rel, Line: fset.Position(n.Pos()).Line, Fn: fn.Name.Name,
						What: what, Fix: fix,
					})
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// A whitelist entry that matches nothing is dead weight: it hides the
	// next violation without a reason.
	for key := range Owners {
		if !used[key] {
			violations = append(violations, Violation{
				File: key, Line: 0, Fn: "",
				What: fmt.Sprintf("白名单条目 %q 没有命中任何地方", key),
				Fix:  "删掉这一条，或者它对应的代码已经改了",
			})
		}
	}
	return violations, nil
}

// ownerOf returns the whitelist key that covers a function, the file, or "".
func ownerOf(rel, fn string) string {
	if key := rel + ":" + fn; Owners[key] != "" {
		return key
	}
	if Owners[rel] != "" {
		return rel
	}
	return ""
}

// layerColor reports whether a selector reaches an opaque layer color.
func layerColor(n *ast.SelectorExpr) (string, string, bool) {
	x, ok := n.X.(*ast.Ident)
	if !ok || x.Name != PaletteVar {
		return "", "", false
	}
	if fix, ok := OpaqueFields[n.Sel.Name]; ok {
		return PaletteVar + "." + n.Sel.Name, fix, true
	}
	return "", "", false
}

// acrylicLayer reports whether a selector reaches an opaque acrylic layer
// through pal.Acrylic.
func acrylicLayer(n *ast.SelectorExpr) (string, string, bool) {
	outer, ok := n.X.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	x, ok := outer.X.(*ast.Ident)
	if !ok || x.Name != PaletteVar || outer.Sel.Name != "Acrylic" {
		return "", "", false
	}
	if fix, ok := AcrylicOpaqueFields[n.Sel.Name]; ok {
		return PaletteVar + ".Acrylic." + n.Sel.Name, fix, true
	}
	return "", "", false
}

// skinnedWidget reports whether a call is a framework widget with its own
// opaque skin.
func skinnedWidget(n *ast.CallExpr, fset *token.FileSet) (string, string, bool) {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n.Fun); err != nil {
		return "", "", false
	}
	name := b.String()
	if fix, ok := SkinnedWidgets[name]; ok {
		return name, fix, true
	}
	if name == TextInputWidget {
		return name, "给输入框自己的底：.Background(pal.WashChip).Border(1, pal.Border)", true
	}
	return "", "", false
}

// textInputHasBackground reports whether a ui.TextInput call names its own
// background. The chain of a call continues on the lines that start with a
// dot, so the check reads those too.
func textInputHasBackground(n *ast.CallExpr, fset *token.FileSet, lines []string) bool {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n.Fun); err != nil {
		return false
	}
	if b.String() != TextInputWidget {
		return false
	}
	start := fset.Position(n.Pos()).Line
	if start < 1 || start > len(lines) {
		return false
	}
	chunk := lines[start-1]
	for i := start; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, ".") {
			break
		}
		chunk += "\n" + lines[i]
	}
	return strings.Contains(chunk, ".Background(")
}
