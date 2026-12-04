package shell

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/gateway"
)

func TestClassifyCommandInput(t *testing.T) {
	cases := []struct {
		in   string
		want CommandKind
	}{
		{"", CommandEmpty},
		{"   ", CommandEmpty},
		{"沙丘", CommandSearch},
		{"https://example.com/stream.m3u8", CommandDirectURL},
		{"http://192.168.1.10:8096/video.mp4", CommandDirectURL},
		{"rtmp://live.example.com/app/stream", CommandDirectURL},
		{"/Users/ekko/Movies/test.mkv", CommandLocalPath},
		{"~/Downloads/movie.mp4", CommandLocalPath},
		{`C:\Videos\demo.mp4`, CommandLocalPath},
	}
	for _, tc := range cases {
		got := ClassifyCommandInput(tc.in)
		if got.Kind != tc.want {
			t.Fatalf("ClassifyCommandInput(%q) = %v, want %v", tc.in, got.Kind, tc.want)
		}
	}
}

func TestResolveSafeAreaPlatforms(t *testing.T) {
	mac := ResolveSafeArea("darwin", ui.TitleBar{Height: 28, Left: 68})
	if mac.TopHeight != theme.TitleBarHeight || mac.LeftReserved != theme.MacTrafficLightWidth {
		t.Fatalf("unexpected mac safe area: %+v", mac)
	}
	if TitleBarStyleForOS("darwin") != mygo.TitleBarHiddenInset {
		t.Fatal("darwin should use TitleBarHiddenInset")
	}

	win := ResolveSafeArea("windows", ui.TitleBar{Height: 32, Right: 120})
	if win.TopHeight != theme.TitleBarHeight || win.RightReserved != theme.WinCaptionButtonsWidth {
		t.Fatalf("unexpected windows safe area: %+v", win)
	}
	if TitleBarStyleForOS("windows") != mygo.TitleBarHidden {
		t.Fatal("windows should use TitleBarHidden")
	}

	linux := ResolveSafeArea("linux", ui.TitleBar{Height: 40, Right: 84})
	if linux.TopHeight != 40 || linux.RightReserved != 84 {
		t.Fatalf("unexpected linux safe area: %+v", linux)
	}
}

func TestSidebarGroupsStructure(t *testing.T) {
	groups := SidebarGroups()
	if len(groups) != 4 {
		t.Fatalf("expected 4 sidebar groups, got %d", len(groups))
	}
	var count int
	for _, g := range groups {
		count += len(g.Items)
	}
	if count != 8 {
		t.Fatalf("expected 8 main nav items (excluding fixed settings footer), got %d", count)
	}
}

func TestShellViewHeadlessRenderAllMilestone4Routes(t *testing.T) {
	gw := gateway.New(gateway.Options{})
	ctx, cancel := context.WithCancel(context.Background())
	if err := gw.Start(ctx); err != nil {
		cancel()
		t.Fatalf("Start gateway: %v", err)
	}
	defer func() {
		cancel()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), time.Second)
		defer shutCancel()
		_ = gw.Shutdown(shutCtx)
	}()

	app := NewApp("0.1.0-test", gw, t.TempDir())
	if app.localDB != nil {
		t.Cleanup(func() { _ = app.localDB.Close() })
	}

	for _, route := range []string{
		RouteHome,
		RouteHistory,
		RouteFavorites,
		RouteFolder,
		RouteLocalLib,
		RouteOnlineLib,
		RouteIPTV,
		RouteExtension,
		RouteSearch,
		RouteDetail,
		RoutePlayer,
		RouteSettings,
	} {
		app.router.Push(route)
		img := ui.Render(app.View, 1240, 800, 1)
		if img == nil || img.Bounds().Dx() != 1240 || img.Bounds().Dy() != 800 {
			t.Fatalf("route %s rendered unexpected bounds: %v", route, img)
		}
	}

	app.sidebarCollapsed = true
	app.commandQuery = "https://example.com/live.m3u8"
	app.router.Push(RouteHome)
	app.homeState.ShowURLPanel = true
	img2 := ui.Render(app.View, 1024, 680, 1)
	if img2 == nil || img2.Bounds().Dx() != 1024 || img2.Bounds().Dy() != 680 {
		t.Fatalf("unexpected collapsed rendered image bounds: %v", img2)
	}
}
