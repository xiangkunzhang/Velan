// Package shell implements Velan's main application window, desktop safe
// areas, sidebar navigation, global Cmd/Ctrl+K command bar, and in-process
// gateway lifecycle.
package shell

import (
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

// Route paths for all top-level and secondary pages.
//
// These must stay in sync with the router switch in app.go: a route that is
// declared here but never matched by the router renders an empty page.
const (
	RouteHome       = "/home"
	RouteHistory    = "/history"
	RouteFavorites  = "/favorites"
	RouteFolder     = "/local"
	RouteLocalLib   = "/local-lib"
	RouteOnlineLib  = "/online-lib"
	RouteIPTV       = "/iptv"
	RouteExtension  = "/extensions"
	RouteSearch     = "/search"
	RouteDetail     = "/detail"
	RoutePlayer     = "/play"
	RouteViewer     = "/image"
	RouteSettings   = "/settings"
	RouteMediaServer = "/ms"
)

// NavItem represents a single entry in the left navigation rail.
type NavItem struct {
	Route string
	Label string
	Icon  *ui.SVG
}

// NavGroup represents a labeled section in the left navigation rail.
type NavGroup struct {
	Title string
	Items []NavItem
}

// SidebarGroups returns the finalized Milestone 3 navigation groups.
func SidebarGroups() []NavGroup {
	return []NavGroup{
		{
			Title: "",
			Items: []NavItem{
				{Route: RouteHome, Label: "首页", Icon: theme.IconHome},
				{Route: RouteHistory, Label: "最近播放", Icon: theme.IconHistory},
				{Route: RouteFavorites, Label: "收藏", Icon: theme.IconStar},
			},
		},
		{
			Title: "本地内容",
			Items: []NavItem{
				{Route: RouteFolder, Label: "本地目录", Icon: theme.IconFolder},
				{Route: RouteLocalLib, Label: "本地媒体库", Icon: theme.IconFilm},
			},
		},
		{
			Title: "网络与流媒体",
			Items: []NavItem{
				{Route: RouteOnlineLib, Label: "在线媒体库", Icon: theme.IconGlobe},
				{Route: RouteIPTV, Label: "IPTV", Icon: theme.IconTV},
			},
		},
		{
			Title: "生态扩展",
			Items: []NavItem{
				{Route: RouteExtension, Label: "扩展", Icon: theme.IconPuzzle},
			},
		},
	}
}

// CommandKind classifies what the user typed or pasted into the global Cmd/Ctrl+K bar.
type CommandKind uint8

const (
	CommandEmpty CommandKind = iota
	CommandSearch
	CommandDirectURL
	CommandLocalPath
)

// CommandIntent describes the parsed intent of the global command bar input.
type CommandIntent struct {
	Kind  CommandKind
	Value string
}

// ClassifyCommandInput inspects the global Cmd/Ctrl+K input and distinguishes
// between a keyword search, a stream/network URL, or a local file/folder path.
func ClassifyCommandInput(raw string) CommandIntent {
	s := strings.TrimSpace(raw)
	if s == "" {
		return CommandIntent{Kind: CommandEmpty}
	}

	lower := strings.ToLower(s)
	for _, scheme := range []string{"http://", "https://", "rtmp://", "rtsp://", "udp://", "file://"} {
		if strings.HasPrefix(lower, scheme) {
			if _, err := url.Parse(s); err == nil {
				return CommandIntent{Kind: CommandDirectURL, Value: s}
			}
		}
	}

	// Detect local POSIX / Windows paths.
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `\\`) ||
		(len(s) >= 3 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && s[1] == ':' && (s[2] == '\\' || s[2] == '/')) {
		return CommandIntent{Kind: CommandLocalPath, Value: s}
	}

	return CommandIntent{Kind: CommandSearch, Value: s}
}
