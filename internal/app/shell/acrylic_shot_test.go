package shell

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/logx"
)

// The acrylic stress shot. It runs only with SHOT=1, because it writes a
// dozen PNGs to /tmp.
//
// The window ground turns magenta and the working card drops to 30%: every
// place that should let the material through has to turn pink. A panel that
// stays grey is a panel that punched a solid board through the frosted
// material. The second pass puts the card back to its normal opacity and the
// ground back to the brand color, so the normal layering can be eyeballed
// next to the stress shots.
func TestAcrylicStressShots(t *testing.T) {
	if os.Getenv("SHOT") != "1" {
		t.Skip("SHOT=1 才跑压力截图")
	}
	outDir := os.Getenv("SHOT_DIR")
	if outDir == "" {
		outDir = filepath.Join(os.TempDir(), "velan-acrylic")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	routes := []string{
		RouteHome, RouteHistory, RouteFavorites, RouteFolder, RouteLocalLib,
		RouteOnlineLib, RouteIPTV, RouteExtension, RouteSearch, RouteDetail,
		RouteSettings,
	}

	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		for _, route := range routes {
			t.Run(fmt.Sprintf("%s-%s", name, route), func(t *testing.T) {
				a := newShotApp(t)
				defer a.shutdown()
				seedShotState(a)

				magenta := ui.Hex("#ff00ff")
				a.settings.AcrylicOpacity = 0.30
				tt := ui.NewTester(func(c *ui.Context) {
					a.view(c)
					c.Root().Background(magenta)
				}, 1180, 740)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.SetDark(dark)

				a.router.Push(route)
				tt.Advance(1e9)
				tt.Advance(1e9)

				img := tt.Image()
				pink := countPink(img)
				if pink == 0 {
					t.Errorf("%s %s: 画面里没有品红 —— 卡片把材质整个挡住了", name, route)
				}
				writeShot(t, img, filepath.Join(outDir, fmt.Sprintf("velan-acrylic-%s-%s.png", name, shotName(route))))
			})
		}
	}

	// The normal look, for comparison: the ground is the brand color and the
	// card is opaque enough to read text on.
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		for _, route := range routes {
			t.Run(fmt.Sprintf("normal-%s-%s", name, route), func(t *testing.T) {
				a := newShotApp(t)
				defer a.shutdown()
				seedShotState(a)

				tt := ui.NewTester(a.view, 1180, 740)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.SetDark(dark)
				a.router.Push(route)
				tt.Advance(1e9)
				tt.Advance(1e9)

				img := tt.Image()
				if countPink(img) > 0 {
					t.Errorf("%s %s: 正常外观里出现了品红 —— 窗口底没换回来", name, route)
				}
				writeShot(t, img, filepath.Join(outDir, fmt.Sprintf("velan-normal-%s-%s.png", name, shotName(route))))
			})
		}
	}
}

// shotName turns a route into a file name.
func shotName(route string) string {
	return strings.ReplaceAll(strings.TrimPrefix(route, "/"), "/", "-")
}

// newShotApp builds a shell with its own data directory.
func newShotApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	return NewApp("0.1.0-shot", dir, filepath.Join(dir, "cache"), logx.Open("-"))
}

// seedShotState fills the pages with something to look at, so the shots show
// the layout rather than empty states.
func seedShotState(a *App) {
	a.history.Record(core.WatchRecord{
		Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: "/movies/demo.mp4"},
		Title:    "demo.mp4",
		Position: 42,
		Duration: 300,
	})
	a.fileBrowser.CurrentDir = "/movies"
	a.fileBrowser.PathInput = "/movies"
	a.fileBrowser.Items = []core.Item{{
		Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: "/movies/demo.mp4"},
		Title:    "demo.mp4",
		Playable: true,
	}}
	a.iptvList.Channels = []core.Item{{
		Ref:      core.ItemRef{Source: "iptv", Kind: core.KindChannel, ID: "cctv1"},
		Title:    "CCTV-1 综合",
		Subtitle: "央视",
		Playable: true,
	}}
	a.iptvList.Groups = []string{"央视"}
	a.favGrid.Items = []core.Item{{
		Ref:   core.ItemRef{Source: "local", Kind: core.KindSeries, ID: "s1"},
		Title: "短剧一",
	}}
	a.detailState = detail.State{
		Item: core.Item{
			Ref:   core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s1"},
			Title: "测试短剧",
		},
		Detail: &core.Detail{
			Item:     core.Item{Title: "测试短剧", Subtitle: "共 1 集"},
			Episodes: []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v1"}, Title: "第 1 集", Index: 1, Playable: true}},
		},
	}
}

// countPink counts the pixels that read as the magenta ground showing
// through.
func countPink(img image.Image) int {
	bounds := img.Bounds()
	n := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			r, g, b = r>>8, g>>8, b>>8
			if int(r)-int(g) > 40 && int(b)-int(g) > 40 {
				n++
			}
		}
	}
	return n
}

// writeShot writes a PNG next to the other stress shots.
func writeShot(t *testing.T, img image.Image, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
