package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// hasExactText reports whether the last frame shows a label whose text is
// exactly s. Tester.HasText matches substrings, which is too loose here:
// the sidebar brand line reads "Velan · 微澜" and would satisfy a substring
// search for "Velan".
func hasExactText(tt *ui.Tester, s string) bool {
	for _, text := range tt.Texts() {
		if text == s {
			return true
		}
	}
	return false
}

// TestSidebarRoutesResolveToRealPages is the regression gate for the route
// constant drift (D1): every route declared in SidebarGroups must be routed
// by the router switch in app.go and must resolve to a page title. A route
// that matches nothing renders an empty pane and falls back to the "Velan"
// placeholder title in routeTitle.
func TestSidebarRoutesResolveToRealPages(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, dir+"/cache", nil)
	t.Cleanup(func() { a.shutdown() })

	tt := ui.NewTester(a.view, 1180, 740)

	for _, group := range SidebarGroups() {
		for _, item := range group.Items {
			route := item.Route
			t.Run(route, func(t *testing.T) {
				a.router.Push(route)
				tt.Advance(1e9)

				if got := a.router.Path(); got != route {
					t.Fatalf("router.Path() = %q, want %q", got, route)
				}
				// A non-empty router title proves some r.Match branch matched
				// the path; the shell sets it in every branch.
				if title := strings.TrimSpace(a.router.Title()); title == "" {
					t.Fatalf("route %q matched no branch in the router switch (empty title)", route)
				}
				// routeTitle must resolve the route too; otherwise the title
				// bar shows the "Velan" placeholder.
				if title := a.routeTitle(route); title == "Velan" {
					t.Fatalf("route %q has no routeTitle entry (falls back to the Velan placeholder)", route)
				}
				if hasExactText(tt, "Velan") {
					t.Fatalf("route %q rendered the Velan placeholder title", route)
				}
				// The sidebar highlight is keyed by the same route string.
				if a.section != route {
					t.Fatalf("section = %q, want %q (sidebar highlight key drifted)", a.section, route)
				}
			})
		}
	}
}

// TestRouteConstantsMatchLiveRoutes pins the route strings themselves: the
// router switch, the sidebar and the route title table must agree on one
// spelling per page.
func TestRouteConstantsMatchLiveRoutes(t *testing.T) {
	want := map[string]string{
		RouteHome:       "首页",
		RouteHistory:    "最近播放",
		RouteFavorites:  "收藏",
		RouteFolder:     "本地目录",
		RouteLocalLib:   "本地媒体库",
		RouteOnlineLib:  "在线媒体库",
		RouteIPTV:       "IPTV",
		RouteExtension:  "扩展",
		RouteSearch:     "聚合搜索",
		RouteSettings:   "设置",
	}
	for route, title := range want {
		if got := (&App{}).routeTitle(route); got != title {
			t.Fatalf("routeTitle(%q) = %q, want %q", route, got, title)
		}
	}

	// The route literals must not drift back to the historical spellings.
	for _, stale := range []string{"/folder", "/locallib", "/onlinelib", "/extension", "/player", "/viewer"} {
		for route := range want {
			if route == stale {
				t.Fatalf("route %q still uses the stale spelling %q", route, stale)
			}
		}
	}
}
