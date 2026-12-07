package mediaserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/alist"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/fnos"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/webdav"
)

// OpenSource constructs a capability-probed core.MediaSource for fnOS, Alist, or WebDAV.
func OpenSource(entry ServerEntry, sec Secret) (core.MediaSource, error) {
	srcID := string(entry.Kind) + ":" + entry.ID
	base := strings.TrimRight(strings.TrimSpace(entry.BaseURL), "/")
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		name = strings.ToUpper(string(entry.Kind))
	}

	switch entry.Kind {
	case KindFnOS:
		cl, err := fnos.New(fnos.Config{
			SourceID: srcID,
			BaseURL:  base,
			Username: entry.Username,
			Password: sec.Password,
			Token:    sec.Token,
		})
		if err != nil {
			return nil, err
		}
		return &fnosSource{
			id:       srcID,
			name:     name,
			cl:       cl,
			needAuth: sec.Token == "" && (entry.Username != "" || sec.Password != ""),
		}, nil

	case KindAlist:
		cl, err := alist.New(alist.Config{
			SourceID: srcID,
			BaseURL:  base,
			Username: entry.Username,
			Password: sec.Password,
			Token:    sec.Token,
		})
		if err != nil {
			return nil, err
		}
		return &alistSource{
			id:       srcID,
			name:     name,
			cl:       cl,
			needAuth: sec.Token == "" && (entry.Username != "" || sec.Password != ""),
		}, nil

	case KindWebDAV:
		cl, err := webdav.New(webdav.Config{
			SourceID: srcID,
			BaseURL:  base,
			Username: entry.Username,
			Password: sec.Password,
			Token:    sec.Token,
		})
		if err != nil {
			return nil, err
		}
		return &webdavSource{id: srcID, name: name, cl: cl}, nil

	default:
		return nil, fmt.Errorf("mediaserver: unsupported online source kind %q", entry.Kind)
	}
}

// OpenJFEmbySource wraps a Jellyfin/Emby ServerConfig as a core.MediaSource.
func OpenJFEmbySource(cfg jfemby.ServerConfig) core.MediaSource {
	return &jfembySource{
		cfg: cfg,
		cl:  jfemby.NewClient(cfg),
	}
}

type fnosSource struct {
	id       string
	name     string
	cl       *fnos.Client
	needAuth bool
}

func (s *fnosSource) Info() core.ProviderInfo {
	return core.ProviderInfo{
		ID:        s.id,
		Name:      s.name,
		Type:      core.ProviderMedia,
		ListStyle: core.ListPosterGrid,
		Capabilities: core.Capabilities{
			MediaVideo: true,
			HasSearch:  true,
		},
	}
}

func (s *fnosSource) Can(capName string) bool {
	switch capName {
	case core.CapPing, core.CapList, core.CapSearch, core.CapResolve:
		return true
	default:
		return false
	}
}

func (s *fnosSource) Ping(ctx context.Context) (time.Duration, error) { return s.cl.Ping(ctx) }

func (s *fnosSource) Browse(ctx context.Context, _ string) ([]core.Item, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	return s.cl.ListItems(ctx, 1, 80)
}

func (s *fnosSource) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	return s.cl.Search(ctx, keyword)
}

func (s *fnosSource) ResolvePlay(ctx context.Context, item core.Item) (*core.PlaySource, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	return s.cl.ResolvePlay(ctx, item.Ref.ID, item.Title)
}

type alistSource struct {
	id       string
	name     string
	cl       *alist.Client
	needAuth bool
}

func (s *alistSource) Info() core.ProviderInfo {
	return core.ProviderInfo{
		ID:        s.id,
		Name:      s.name,
		Type:      core.ProviderMedia,
		ListStyle: core.ListFileBrowser,
		Capabilities: core.Capabilities{
			MediaVideo: true,
			MediaAudio: true,
			MediaImage: true,
			HasSearch:  true,
		},
	}
}

func (s *alistSource) Can(capName string) bool {
	switch capName {
	case core.CapPing, core.CapBrowse, core.CapSearch, core.CapResolve:
		return true
	default:
		return false
	}
}

func (s *alistSource) Ping(ctx context.Context) (time.Duration, error) { return s.cl.Ping(ctx) }

func (s *alistSource) Browse(ctx context.Context, remotePath string) ([]core.Item, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	if remotePath == "" {
		remotePath = "/"
	}
	return s.cl.Browse(ctx, remotePath)
}

func (s *alistSource) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	return s.cl.Search(ctx, keyword)
}

func (s *alistSource) ResolvePlay(ctx context.Context, item core.Item) (*core.PlaySource, error) {
	if s.needAuth {
		_ = s.cl.Login(ctx)
	}
	return s.cl.ResolvePlay(ctx, item.Ref.ID)
}

type webdavSource struct {
	id   string
	name string
	cl   *webdav.Client
}

func (s *webdavSource) Info() core.ProviderInfo {
	return core.ProviderInfo{
		ID:        s.id,
		Name:      s.name,
		Type:      core.ProviderMedia,
		ListStyle: core.ListFileBrowser,
		Capabilities: core.Capabilities{
			MediaVideo: true,
			MediaAudio: true,
			MediaImage: true,
			HasSearch:  true,
		},
	}
}

func (s *webdavSource) Can(capName string) bool {
	switch capName {
	case core.CapPing, core.CapBrowse, core.CapSearch, core.CapResolve:
		return true
	default:
		return false
	}
}

func (s *webdavSource) Ping(ctx context.Context) (time.Duration, error) { return s.cl.Ping(ctx) }

func (s *webdavSource) Browse(ctx context.Context, remotePath string) ([]core.Item, error) {
	if remotePath == "" {
		remotePath = "/"
	}
	return s.cl.Browse(ctx, remotePath)
}

func (s *webdavSource) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	items, err := s.Browse(ctx, "/")
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(strings.TrimSpace(keyword))
	var out []core.Item
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Title), low) {
			out = append(out, it)
		}
	}
	return out, nil
}

func (s *webdavSource) ResolvePlay(_ context.Context, item core.Item) (*core.PlaySource, error) {
	return s.cl.ResolvePlay(item.Ref.ID, item.Title), nil
}

type jfembySource struct {
	cfg jfemby.ServerConfig
	cl  *jfemby.Client
}

func (s *jfembySource) Info() core.ProviderInfo {
	return core.ProviderInfo{
		ID:        s.cfg.SourceID(),
		Name:      s.cfg.Name,
		Type:      core.ProviderMedia,
		ListStyle: core.ListPosterGrid,
		Capabilities: core.Capabilities{
			MediaVideo:      true,
			MediaAudio:      true,
			HasSearch:       true,
			HasLibraryViews: true,
		},
	}
}

func (s *jfembySource) Can(capName string) bool {
	switch capName {
	case core.CapPing, core.CapList, core.CapSearch, core.CapResolve:
		return true
	default:
		return false
	}
}

func (s *jfembySource) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	_, _, err := jfemby.ProbePublicInfo(ctx, s.cfg.BaseURL)
	if err != nil {
		return 0, err
	}
	return time.Since(start), nil
}

func (s *jfembySource) Browse(ctx context.Context, _ string) ([]core.Item, error) {
	dtos, err := s.cl.LatestItems(ctx, "", 40)
	if err != nil {
		return nil, err
	}
	out := make([]core.Item, 0, len(dtos))
	for _, d := range dtos {
		out = append(out, s.cl.ToCoreItem(d))
	}
	return out, nil
}

func (s *jfembySource) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	res, err := s.cl.Items(ctx, jfemby.ItemQueryOpts{
		Recursive:        true,
		IncludeItemTypes: "Movie,Series,Episode,Audio,MusicAlbum",
		SearchTerm:       keyword,
		Limit:            25,
	})
	if err != nil {
		return nil, err
	}
	out := make([]core.Item, 0, len(res.Items))
	for _, d := range res.Items {
		out = append(out, s.cl.ToCoreItem(d))
	}
	return out, nil
}

func (s *jfembySource) ResolvePlay(ctx context.Context, item core.Item) (*core.PlaySource, error) {
	src, _, _, err := s.cl.ResolvePlaySource(ctx, item)
	return src, err
}
