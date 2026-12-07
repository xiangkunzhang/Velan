package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	"github.com/xiangkunzhang/Velan/internal/app/pages/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

type msActiveSession struct {
	SourceID      string
	ItemID        string
	MediaSourceID string
	PlaySessionID string
}

type msModalState struct {
	Open     bool
	URL      string
	Name     string
	Type     string // "" | "jellyfin" | "emby"
	Username string
	Password string
	Busy     bool
	Err      string
	QCCode   string
	QCSecret string
}

func (a *App) mediaServerClient(sourceID string) *jfemby.Client {
	id := strings.TrimPrefix(sourceID, "mediaserver:")
	for _, s := range a.servers {
		if s.ID == id {
			return jfemby.NewClient(s)
		}
	}
	return nil
}

func (a *App) getMediaServerState(serverID string) *mediaserver.State {
	if a.msStates == nil {
		a.msStates = make(map[string]*mediaserver.State)
	}
	if st := a.msStates[serverID]; st != nil {
		return st
	}
	var cfg jfemby.ServerConfig
	for _, s := range a.servers {
		if s.ID == serverID {
			cfg = s
			break
		}
	}
	st := &mediaserver.State{
		Server:    cfg,
		ActiveTab: "resume",
	}
	a.msStates[serverID] = st
	a.loadMediaServerViewsAndTab(st, "resume")
	return st
}

func (a *App) loadMediaServerViewsAndTab(st *mediaserver.State, tabID string) {
	cl := jfemby.NewClient(st.Server)
	st.ActiveTab = tabID
	st.FolderStack = nil
	st.Loading = true
	st.Err = ""
	st.Notice = ""

	safego.Go("ms-load-tab", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		views := st.Views
		if len(views) == 0 {
			if v, err := cl.UserViews(ctx); err == nil {
				for _, item := range v {
					if strings.EqualFold(item.CollectionType, "livetv") {
						continue
					}
					views = append(views, item)
				}
			}
		}

		var items []core.Item
		var total int
		var genres, tags []string
		var err error
		switch tabID {
		case "resume":
			var dtos []jfemby.BaseItemDto
			dtos, err = cl.ResumeItems(ctx, 40)
			for _, d := range dtos {
				items = append(items, cl.ToCoreItem(d))
			}
			total = len(items)
		case "latest":
			var dtos []jfemby.BaseItemDto
			dtos, err = cl.LatestItems(ctx, "", 40)
			for _, d := range dtos {
				items = append(items, cl.ToCoreItem(d))
			}
			total = len(items)
		default:
			if len(st.Genres) == 0 || st.ActiveTab != tabID {
				if g, gerr := cl.ListGenres(ctx, tabID); gerr == nil {
					genres = g
				}
				if tg, terr := cl.ListTags(ctx, tabID); terr == nil {
					tags = tg
				}
			} else {
				genres = st.Genres
				tags = st.Tags
			}
			colType, sub, opts := buildMediaServerQuery(views, tabID, st, 0)

			switch {
			case sub == "artists":
				var dtos []jfemby.BaseItemDto
				dtos, err = cl.Artists(ctx, tabID, false, 100)
				for _, d := range dtos {
					items = append(items, cl.ToCoreItem(d))
				}
				total = len(items)
			case sub == "albumartists":
				var dtos []jfemby.BaseItemDto
				dtos, err = cl.Artists(ctx, tabID, true, 100)
				for _, d := range dtos {
					items = append(items, cl.ToCoreItem(d))
				}
				total = len(items)
			case sub == "recommend" && st.ActiveGenre == "" && st.ActiveTag == "" && st.FilterMode == "" && (colType == "tvshows" || colType == "movies" || colType == "music"):
				var dtos []jfemby.BaseItemDto
				if colType == "tvshows" {
					dtos, err = cl.NextUp(ctx, tabID, 40)
				} else {
					dtos, err = cl.LatestItems(ctx, tabID, 40)
				}
				for _, d := range dtos {
					items = append(items, cl.ToCoreItem(d))
				}
				total = len(items)
			default:
				res, qerr := cl.Items(ctx, opts)
				err = qerr
				for _, d := range res.Items {
					items = append(items, cl.ToCoreItem(d))
				}
				total = int(res.TotalRecordCount)
			}
		}

		a.update(func() {
			st.Loading = false
			st.LoadingMore = false
			if len(views) > 0 {
				st.Views = views
			}
			if tabID != "resume" && tabID != "latest" {
				st.Genres = genres
				st.Tags = tags
			}
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Items = items
			st.Total = total
		})
	})
}

func buildMediaServerQuery(views []jfemby.BaseItemDto, tabID string, st *mediaserver.State, startIndex int) (colType, sub string, opts jfemby.ItemQueryOpts) {
	var subviews []string
	for _, v := range views {
		if v.ID == tabID {
			colType = v.CollectionType
			subviews = v.Subviews
			break
		}
	}
	subTabs := mediaserver.SubTabsForCollection(colType, subviews)
	sub = st.SubTab
	if sub == "" && len(subTabs) > 0 {
		sub = subTabs[0].ID
	}

	include := ""
	recursive := true
	filters := st.FilterMode
	sortBy := st.SortBy
	if sortBy == "" {
		sortBy = "SortName"
	}
	sortOrder := st.SortOrder
	if sortOrder == "" {
		sortOrder = "Ascending"
	}

	switch sub {
	case "videos":
		include = "Video,Movie"
	case "photos":
		include = "Photo"
	case "photoalbums":
		include = "PhotoAlbum"
	case "series":
		include = "Series"
	case "albums":
		include = "MusicAlbum"
	case "songs":
		include = "Audio"
	case "playlists":
		include = "Playlist"
	case "favorites":
		filters = "IsFavorite"
	case "recommend":
		sortBy = "DateCreated"
		sortOrder = "Descending"
	case "folders":
		recursive = false
	default:
		switch colType {
		case "movies":
			include = "Movie"
		case "tvshows":
			include = "Series"
		case "music":
			include = "MusicAlbum,Audio"
		}
	}

	opts = jfemby.ItemQueryOpts{
		ParentID:         tabID,
		Recursive:        recursive,
		IncludeItemTypes: include,
		Filters:          filters,
		Genres:           st.ActiveGenre,
		Tags:             st.ActiveTag,
		Years:            st.ActiveYear,
		NameStartsWith:   st.NameStartsWith,
		SortBy:           sortBy,
		SortOrder:        sortOrder,
		StartIndex:       startIndex,
		Limit:            80,
	}
	return colType, sub, opts
}

func (a *App) loadMoreMediaServerItems(st *mediaserver.State) {
	if st == nil || st.Loading || st.LoadingMore || len(st.Items) >= st.Total {
		return
	}
	if len(st.FolderStack) > 0 || st.ActiveTab == "resume" || st.ActiveTab == "latest" {
		return
	}
	cl := jfemby.NewClient(st.Server)
	startIdx := len(st.Items)
	tabID := st.ActiveTab
	st.LoadingMore = true

	safego.Go("ms-load-more", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, opts := buildMediaServerQuery(st.Views, tabID, st, startIdx)
		res, err := cl.Items(ctx, opts)
		var more []core.Item
		for _, d := range res.Items {
			more = append(more, cl.ToCoreItem(d))
		}
		a.update(func() {
			st.LoadingMore = false
			if err != nil {
				st.Notice = "加载更多失败: " + err.Error()
				return
			}
			if len(more) > 0 {
				st.Items = append(st.Items, more...)
			}
			if res.TotalRecordCount > 0 {
				st.Total = int(res.TotalRecordCount)
			}
		})
	})
}

func (a *App) searchMediaServer(st *mediaserver.State, query string) {
	q := strings.TrimSpace(query)
	if q == "" {
		a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		return
	}
	cl := jfemby.NewClient(st.Server)
	st.Loading = true
	st.Err = ""
	safego.Go("ms-search", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := cl.Items(ctx, jfemby.ItemQueryOpts{
			Recursive:        true,
			IncludeItemTypes: "Movie,Series,Episode,Audio,MusicAlbum",
			SearchTerm:       q,
			Limit:            60,
		})
		var items []core.Item
		for _, d := range res.Items {
			items = append(items, cl.ToCoreItem(d))
		}
		a.update(func() {
			st.Loading = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Items = items
			st.Total = int(res.TotalRecordCount)
		})
	})
}

func (a *App) enterMediaServerFolder(st *mediaserver.State, folder core.Item) {
	st.FolderStack = append(st.FolderStack, folder)
	a.loadMediaServerFolderItems(st, folder.Ref.ID)
}

func (a *App) popMediaServerFolder(st *mediaserver.State) {
	if len(st.FolderStack) == 0 {
		return
	}
	st.FolderStack = st.FolderStack[:len(st.FolderStack)-1]
	if len(st.FolderStack) == 0 {
		a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		return
	}
	parent := st.FolderStack[len(st.FolderStack)-1]
	a.loadMediaServerFolderItems(st, parent.Ref.ID)
}

func (a *App) loadMediaServerFolderItems(st *mediaserver.State, parentID string) {
	cl := jfemby.NewClient(st.Server)
	st.Loading = true
	st.Err = ""
	safego.Go("ms-folder", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := cl.Items(ctx, jfemby.ItemQueryOpts{
			ParentID:  parentID,
			SortBy:    "SortName",
			SortOrder: "Ascending",
			Limit:     100,
		})
		var items []core.Item
		for _, d := range res.Items {
			items = append(items, cl.ToCoreItem(d))
		}
		a.update(func() {
			st.Loading = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Items = items
			st.Total = int(res.TotalRecordCount)
		})
	})
}

func (a *App) openMediaServerItem(st *mediaserver.State, it core.Item) {
	switch it.Ref.Kind {
	case core.KindSeries, core.KindMovie:
		a.openDetail(it)
	case core.KindEpisode:
		if sid := it.Extra["seriesId"]; sid != "" {
			a.openDetail(core.Item{
				Ref:      core.ItemRef{Source: it.Ref.Source, Kind: core.KindSeries, ID: sid},
				Title:    it.Extra["seriesTitle"],
				Poster:   it.Poster,
				Playable: false,
			})
			return
		}
		a.startQueue(core.NewQueue([]core.Item{it}, 0))
	case core.KindAudio:
		var tracks []core.Item
		idx := 0
		for _, cand := range st.Items {
			if cand.Ref.Kind == core.KindAudio {
				if cand.Ref.ID == it.Ref.ID {
					idx = len(tracks)
				}
				tracks = append(tracks, cand)
			}
		}
		if len(tracks) > 0 {
			a.startQueue(core.NewQueue(tracks, idx))
			return
		}
		a.startQueue(core.NewQueue([]core.Item{it}, 0))
	case core.KindImage:
		var imgs []core.Item
		idx := 0
		for _, cand := range st.Items {
			if cand.Ref.Kind == core.KindImage {
				if cand.Ref.ID == it.Ref.ID {
					idx = len(imgs)
				}
				imgs = append(imgs, cand)
			}
		}
		if len(imgs) == 0 {
			imgs = []core.Item{it}
		}
		a.openMediaServerImages(imgs, idx)
	}
}

func (a *App) openMediaServerDetail(it core.Item) {
	cl := a.mediaServerClient(it.Ref.Source)
	if cl == nil {
		a.detailState.Loading = false
		a.detailState.Err = "未找到对应的私有片库连接"
		return
	}
	if a.detailCancel != nil {
		a.detailCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.detailCancel = cancel
	a.detailGen++
	gen := a.detailGen

	safego.Go("ms-detail", a.logger.Printf, func() {
		dto, err := cl.ItemDetail(ctx, it.Ref.ID)
		if err != nil {
			a.update(func() {
				if a.detailGen == gen {
					a.detailState.Loading = false
					a.detailState.Err = err.Error()
				}
			})
			return
		}
		detailItem := cl.ToCoreItem(dto)
		var actors []string
		for _, p := range dto.People {
			if p.Name != "" && (p.Type == "Actor" || p.Type == "Director" || p.Type == "") {
				actors = append(actors, p.Name)
			}
		}

		var seasons []core.Item
		var eps []core.Item
		simTargetID := it.Ref.ID
		switch {
		case dto.Type == "Series" || it.Ref.Kind == core.KindSeries:
			seasonsDTO, _ := cl.Seasons(ctx, it.Ref.ID)
			epsDTO, epErr := cl.Episodes(ctx, it.Ref.ID, "")
			if epErr != nil {
				err = epErr
			}
			for _, s := range seasonsDTO {
				si := cl.ToCoreItem(s)
				si.Playable = true
				seasons = append(seasons, si)
			}
			for _, e := range epsDTO {
				ei := cl.ToCoreItem(e)
				ei.Playable = true
				eps = append(eps, ei)
			}
		case dto.Type == "Season" || it.Ref.Kind == core.KindSeason:
			seriesID := dto.SeriesID
			if seriesID == "" {
				seriesID = it.Extra["seriesId"]
			}
			if seriesID != "" {
				simTargetID = seriesID
				seasonsDTO, _ := cl.Seasons(ctx, seriesID)
				epsDTO, epErr := cl.Episodes(ctx, seriesID, dto.ID)
				if epErr != nil {
					err = epErr
				}
				for _, s := range seasonsDTO {
					si := cl.ToCoreItem(s)
					si.Playable = true
					seasons = append(seasons, si)
				}
				for _, e := range epsDTO {
					ei := cl.ToCoreItem(e)
					ei.Playable = true
					eps = append(eps, ei)
				}
			}
		default:
			playMovie := detailItem
			playMovie.Playable = true
			playMovie.Index = 1
			eps = []core.Item{playMovie}
		}

		simDTO, _ := cl.SimilarItems(ctx, simTargetID, 12)
		var related []core.Item
		for _, s := range simDTO {
			related = append(related, cl.ToCoreItem(s))
		}

		people, versions, techLines, defVer, defAud, defSub := buildMediaDetailMeta(dto)

		a.update(func() {
			if a.detailGen != gen {
				return
			}
			a.detailState.Loading = false
			if err != nil {
				a.detailState.Err = err.Error()
				return
			}
			a.detailState.Item = detailItem
			a.detailState.IsPlayed = dto.UserData.Played
			a.detailState.People = people
			a.detailState.MediaVersions = versions
			a.detailState.SelectedVersionID = defVer
			a.detailState.SelectedAudioIdx = defAud
			a.detailState.SelectedSubIdx = defSub
			a.detailState.TechLines = techLines
			d := &core.Detail{
				Item:     detailItem,
				Seasons:  seasons,
				Episodes: eps,
				Actors:   actors,
			}
			a.detailState.Detail = d
			a.detailState.Related = related
			a.seriesProfile.SeriesItem = detailItem
			a.seriesProfile.SeriesDetail = d
			a.seriesProfile.Related = related
		})
	})
}

func buildMediaDetailMeta(dto jfemby.BaseItemDto) (
	people []detail.PersonChip,
	versions []detail.MediaVersionOption,
	techLines []string,
	defVer string,
	defAud int32,
	defSub int32,
) {
	defAud = -1
	defSub = -1
	for _, p := range dto.People {
		if p.Name != "" {
			people = append(people, detail.PersonChip{Name: p.Name, Role: p.Role, Type: p.Type})
		}
	}
	for i, ms := range dto.MediaSources {
		lbl := ms.Name
		if lbl == "" {
			lbl = strings.ToUpper(ms.Container)
		}
		if lbl == "" {
			lbl = fmt.Sprintf("版本 %d", i+1)
		}
		var auds, subs []detail.StreamOption
		var vidDesc, audDesc string
		for _, s := range ms.MediaStreams {
			slbl := s.DisplayTitle
			if slbl == "" {
				slbl = s.Title
			}
			if slbl == "" {
				slbl = strings.ToUpper(s.Codec)
				if s.Language != "" {
					slbl += " (" + s.Language + ")"
				}
			}
			switch s.Type {
			case "Video":
				if vidDesc == "" {
					vidDesc = fmt.Sprintf("%dx%d %s", s.Width, s.Height, strings.ToUpper(s.Codec))
					if s.VideoRange != "" && s.VideoRange != "SDR" {
						vidDesc += " " + s.VideoRange
					}
				}
			case "Audio":
				auds = append(auds, detail.StreamOption{Index: s.Index, Label: slbl})
				if audDesc == "" {
					audDesc = strings.ToUpper(s.Codec)
					if s.ChannelLayout != "" {
						audDesc += " " + s.ChannelLayout
					} else if s.Channels > 0 {
						audDesc += fmt.Sprintf(" %dch", s.Channels)
					}
				}
			case "Subtitle":
				subs = append(subs, detail.StreamOption{Index: s.Index, Label: slbl})
			}
		}
		versions = append(versions, detail.MediaVersionOption{
			ID:          ms.ID,
			Label:       lbl,
			AudioTracks: auds,
			SubTracks:   subs,
		})
		if i == 0 {
			defVer = ms.ID
			if ms.DefaultAudioStreamIndex != nil {
				defAud = *ms.DefaultAudioStreamIndex
			} else if len(auds) > 0 {
				defAud = auds[0].Index
			}
			if ms.DefaultSubtitleStreamIndex != nil {
				defSub = *ms.DefaultSubtitleStreamIndex
			}
			var parts []string
			if ms.Container != "" {
				parts = append(parts, "容器: "+strings.ToUpper(ms.Container))
			}
			if ms.Size > 0 {
				parts = append(parts, fmt.Sprintf("大小: %.2f GB", float64(ms.Size)/(1024*1024*1024)))
			}
			if ms.Bitrate > 0 {
				parts = append(parts, fmt.Sprintf("码率: %.1f Mbps", float64(ms.Bitrate)/1_000_000))
			}
			if vidDesc != "" {
				parts = append(parts, "视频: "+vidDesc)
			}
			if audDesc != "" {
				parts = append(parts, "音频: "+audDesc)
			}
			if len(parts) > 0 {
				techLines = append(techLines, strings.Join(parts, " · "))
			}
			if ms.Path != "" {
				techLines = append(techLines, "路径: "+ms.Path)
			}
		}
	}
	return people, versions, techLines, defVer, defAud, defSub
}

func (a *App) resolveMediaServerSource(ctx context.Context, item core.Item) (*core.PlaySource, error) {
	cl := a.mediaServerClient(item.Ref.Source)
	if cl == nil {
		return nil, fmt.Errorf("未找到私有片库服务器")
	}
	prefVer := ""
	prefAud := int32(-1)
	prefSub := int32(-1)
	if a.detailState.Item.Ref.ID == item.Ref.ID {
		prefVer = a.detailState.SelectedVersionID
		prefAud = a.detailState.SelectedAudioIdx
		prefSub = a.detailState.SelectedSubIdx
	}
	src, msID, psID, err := cl.ResolvePlaySourceWithOptions(ctx, item, prefVer, prefAud, prefSub)
	if err != nil {
		return nil, err
	}
	if dto, err := cl.ItemDetail(ctx, item.Ref.ID); err == nil && dto.UserData.PlaybackPositionTicks > 0 {
		pos := jfemby.TicksToDuration(dto.UserData.PlaybackPositionTicks)
		if pos > 3*time.Second && !dto.UserData.Played {
			src.StartAt = pos - 3*time.Second
		}
	}
	if item.Ref.Kind == core.KindAudio && cl.Config().Type == jfemby.ServerJellyfin {
		if lyr, err := cl.AudioLyrics(ctx, item.Ref.ID); err == nil && len(lyr.Lyrics) > 0 {
			var lines []player.LyricLine
			for _, l := range lyr.Lyrics {
				sec := 0.0
				if l.Start != nil {
					sec = jfemby.TicksToDuration(*l.Start).Seconds()
				}
				lines = append(lines, player.LyricLine{StartSec: sec, Text: l.Text})
			}
			a.update(func() {
				a.playerState.Lyrics = lines
			})
		}
	}
	a.update(func() {
		a.msSession = &msActiveSession{
			SourceID:      item.Ref.Source,
			ItemID:        item.Ref.ID,
			MediaSourceID: msID,
			PlaySessionID: psID,
		}
	})
	safego.Go("ms-report-playing", a.logger.Printf, func() {
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = cl.ReportPlaying(rctx, jfemby.PlaybackProgressPayload{
			ItemID:        item.Ref.ID,
			MediaSourceID: msID,
			PlaySessionID: psID,
			CanSeek:       true,
			PlayMethod:    "DirectPlay",
		})
	})
	return src, nil
}

func (a *App) reportMediaServerProgress(stopped bool) {
	ms := a.msSession
	if ms == nil {
		return
	}
	cl := a.mediaServerClient(ms.SourceID)
	if cl == nil {
		return
	}
	snap := a.playerState.Snap
	ticks := jfemby.DurationToTicks(time.Duration(snap.Position * float64(time.Second)))
	safego.Go("ms-report-progress", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopped {
			_ = cl.ReportStopped(ctx, jfemby.PlaybackStopPayload{
				ItemID:        ms.ItemID,
				MediaSourceID: ms.MediaSourceID,
				PlaySessionID: ms.PlaySessionID,
				PositionTicks: ticks,
			})
		} else {
			_ = cl.ReportProgress(ctx, jfemby.PlaybackProgressPayload{
				ItemID:        ms.ItemID,
				MediaSourceID: ms.MediaSourceID,
				PlaySessionID: ms.PlaySessionID,
				PositionTicks: ticks,
				CanSeek:       true,
				IsPaused:      snap.Paused,
				IsMuted:       snap.Muted,
				VolumeLevel:   int32(snap.Volume),
				PlayMethod:    "DirectPlay",
			})
		}
	})
}

func (a *App) removeMediaServer(serverID string) {
	kept := a.servers[:0]
	for _, s := range a.servers {
		if s.ID == serverID {
			continue
		}
		kept = append(kept, s)
	}
	a.servers = kept
	delete(a.msStates, serverID)
	a.serversStore.Put(append([]jfemby.ServerConfig(nil), a.servers...))
	a.router.Push(RouteHome)
}

func (a *App) mediaServerModalView(c *ui.Context) {
	if !a.msModal.Open {
		return
	}
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Box(c.Key("ms-add-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(460).Padding(20, 22).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Text(c, "添加 Jellyfin / Emby 私有片库").FontSize(16).FontWeight(600).TextColor(pal.Text)

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("ms-add-url"), &a.msModal.URL).Background(pal.WashChip).Border(1, pal.Border).Placeholder("服务器地址，如 http://192.168.1.10:8096").Grow(1)
				if theme.SecondaryButton(c, "ms-add-probe", pal, nil, "探测") && !a.msModal.Busy {
					a.probeMediaServerModal()
				}
			})

			if a.msModal.Type != "" {
				ui.Textf(c, "已识别：%s · %s", strings.ToUpper(a.msModal.Type), a.msModal.Name).
					FontSize(12).TextColor(pal.Accent)
			}

			ui.TextInput(c.Key("ms-add-user"), &a.msModal.Username).Background(pal.WashChip).Border(1, pal.Border).Placeholder("用户名（如 admin）").FillWidth()
			ui.TextInput(c.Key("ms-add-pass"), &a.msModal.Password).Background(pal.WashChip).Border(1, pal.Border).Placeholder("密码（可空）").FillWidth()

			if a.msModal.QCCode != "" {
				ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Textf(c, "QuickConnect 授权码：%s（请在网页端确认）", a.msModal.QCCode).
						FontSize(12.5).FontWeight(600).TextColor(pal.Accent).Grow(1)
					if theme.SecondaryButton(c, "ms-qc-poll", pal, nil, "完成授权") && !a.msModal.Busy {
						a.pollQuickConnectModal()
					}
				})
			}

			if a.msModal.Err != "" {
				ui.Text(c, a.msModal.Err).FontSize(12).TextColor(pal.DangerText)
			}

			ui.Row(c).FillWidth().Gap(8).Children(func() {
				if a.msModal.Type != jfemby.ServerEmby {
					if theme.SecondaryButton(c, "ms-add-qc", pal, nil, "QuickConnect 登录") && !a.msModal.Busy {
						a.startQuickConnectModal()
					}
				}
				ui.Spacer(c)
				if theme.SecondaryButton(c, "ms-add-cancel", pal, nil, "取消") {
					a.msModal.Open = false
				}
				loginBtn := ui.PrimaryButton(c.Key("ms-add-login"), "连接并登录")
				if a.msModal.Busy {
					loginBtn.Disabled(true)
				}
				if loginBtn.Clicked() {
					a.loginMediaServerModal()
				}
			})
		})
	})
}

func (a *App) probeMediaServerModal() {
	rawURL := strings.TrimSpace(a.msModal.URL)
	a.msModal.Busy = true
	a.msModal.Err = ""
	safego.Go("ms-probe", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		typ, info, err := jfemby.ProbePublicInfo(ctx, rawURL)
		a.update(func() {
			a.msModal.Busy = false
			if err != nil {
				a.msModal.Err = err.Error()
				return
			}
			a.msModal.Type = typ
			a.msModal.Name = info.ServerName
		})
	})
}

func (a *App) loginMediaServerModal() {
	rawURL := strings.TrimRight(strings.TrimSpace(a.msModal.URL), "/")
	user := strings.TrimSpace(a.msModal.Username)
	pass := a.msModal.Password
	if rawURL == "" || user == "" {
		a.msModal.Err = "请填写服务器地址与用户名"
		return
	}
	a.msModal.Busy = true
	a.msModal.Err = ""
	safego.Go("ms-login", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		typ := a.msModal.Type
		name := a.msModal.Name
		var ver string
		if typ == "" {
			t, info, err := jfemby.ProbePublicInfo(ctx, rawURL)
			if err != nil {
				a.update(func() {
					a.msModal.Busy = false
					a.msModal.Err = err.Error()
				})
				return
			}
			typ = t
			if name == "" {
				name = info.ServerName
			}
			ver = info.Version
		}
		if name == "" {
			name = strings.ToUpper(typ)
		}
		cl := jfemby.NewClient(jfemby.ServerConfig{
			ID:      fmt.Sprintf("%d", time.Now().UnixNano()),
			Name:    name,
			Type:    typ,
			BaseURL: rawURL,
			Version: ver,
		})
		if _, err := cl.AuthenticateByName(ctx, user, pass); err != nil {
			a.update(func() {
				a.msModal.Busy = false
				a.msModal.Err = "登录失败: " + err.Error()
			})
			return
		}
		cfg := cl.Config()
		a.update(func() {
			a.msModal.Busy = false
			a.msModal.Open = false
			a.servers = append(a.servers, cfg)
			a.serversStore.Put(append([]jfemby.ServerConfig(nil), a.servers...))
			a.router.Push(RouteMediaServer + "/" + cfg.ID)
		})
	})
}

func (a *App) startQuickConnectModal() {
	rawURL := strings.TrimRight(strings.TrimSpace(a.msModal.URL), "/")
	if rawURL == "" {
		a.msModal.Err = "请先填写 Jellyfin 服务器地址"
		return
	}
	a.msModal.Busy = true
	a.msModal.Err = ""
	safego.Go("ms-qc-init", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cl := jfemby.NewClient(jfemby.ServerConfig{BaseURL: rawURL, Type: jfemby.ServerJellyfin})
		qc, err := cl.QuickConnectInitiate(ctx)
		a.update(func() {
			a.msModal.Busy = false
			if err != nil {
				a.msModal.Err = "QuickConnect 发起失败: " + err.Error()
				return
			}
			a.msModal.Type = jfemby.ServerJellyfin
			a.msModal.QCCode = qc.Code
			a.msModal.QCSecret = qc.Secret
		})
	})
}

func (a *App) pollQuickConnectModal() {
	rawURL := strings.TrimRight(strings.TrimSpace(a.msModal.URL), "/")
	secret := a.msModal.QCSecret
	if rawURL == "" || secret == "" {
		return
	}
	a.msModal.Busy = true
	a.msModal.Err = ""
	safego.Go("ms-qc-poll", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cl := jfemby.NewClient(jfemby.ServerConfig{
			ID:      fmt.Sprintf("%d", time.Now().UnixNano()),
			Name:    a.msModal.Name,
			Type:    jfemby.ServerJellyfin,
			BaseURL: rawURL,
		})
		res, err := cl.QuickConnectPoll(ctx, secret)
		if err != nil || !res.Authenticated {
			a.update(func() {
				a.msModal.Busy = false
				if err != nil {
					a.msModal.Err = err.Error()
				} else {
					a.msModal.Err = "尚未在网页端确认授权，请确认后再点"
				}
			})
			return
		}
		if _, err := cl.AuthenticateWithQuickConnect(ctx, secret); err != nil {
			a.update(func() {
				a.msModal.Busy = false
				a.msModal.Err = err.Error()
			})
			return
		}
		cfg := cl.Config()
		if cfg.Name == "" {
			cfg.Name = "Jellyfin"
		}
		a.update(func() {
			a.msModal.Busy = false
			a.msModal.Open = false
			a.servers = append(a.servers, cfg)
			a.serversStore.Put(append([]jfemby.ServerConfig(nil), a.servers...))
			a.router.Push(RouteMediaServer + "/" + cfg.ID)
		})
	})
}

func (a *App) renderMediaServerRoute(c *ui.Context, serverID string) {
	st := a.getMediaServerState(serverID)
	mediaserver.Page(c, st, a.img, a.mediaServerActions(st))
}

func (a *App) renderMediaServerModals(c *ui.Context) {
	for _, st := range a.msStates {
		if st != nil && (st.PluginsOpen || st.RematchOpen || st.MetaEditOpen || st.CoverOpen || st.RefreshOpen || st.ListModalOpen) {
			mediaserver.RenderModals(c, a.img, st, a.mediaServerActions(st))
		}
	}
}

func (a *App) mediaServerActions(st *mediaserver.State) mediaserver.Actions {
	cl := jfemby.NewClient(st.Server)
	return mediaserver.Actions{
		OnSelectTab: func(tabID string) {
			st.SubTab = ""
			st.ActiveGenre = ""
			st.ActiveTag = ""
			st.ActiveYear = ""
			st.NameStartsWith = ""
			a.loadMediaServerViewsAndTab(st, tabID)
		},
		OnSelectSubTab: func(subID string) {
			st.SubTab = subID
			if subID != "genres" {
				st.ActiveGenre = ""
			}
			if subID != "tags" {
				st.ActiveTag = ""
			}
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnSelectGenre: func(genre string) {
			st.ActiveGenre = genre
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnSelectTag: func(tag string) {
			st.ActiveTag = tag
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnSelectSort: func(sortBy string) {
			st.SortBy = sortBy
			if st.SortOrder == "" {
				if sortBy == "DateCreated" || sortBy == "CommunityRating" || sortBy == "PremiereDate" {
					st.SortOrder = "Descending"
				} else {
					st.SortOrder = "Ascending"
				}
			}
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnToggleOrder: func() {
			if st.SortOrder == "Descending" {
				st.SortOrder = "Ascending"
			} else {
				st.SortOrder = "Descending"
			}
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnCycleFilter: func() {
			switch st.FilterMode {
			case "":
				st.FilterMode = "IsUnplayed"
			case "IsUnplayed":
				st.FilterMode = "IsPlayed"
			case "IsPlayed":
				st.FilterMode = "IsFavorite"
			case "IsFavorite":
				st.FilterMode = "IsResumable"
			default:
				st.FilterMode = ""
			}
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnCycleYear: func() {
			years := []string{"", "2025", "2024", "2023", "2022", "2021", "2020"}
			next := ""
			for i, y := range years {
				if y == st.ActiveYear && i+1 < len(years) {
					next = years[i+1]
					break
				}
			}
			st.ActiveYear = next
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnSelectLetter: func(letter string) {
			st.NameStartsWith = letter
			a.loadMediaServerViewsAndTab(st, st.ActiveTab)
		},
		OnLoadMore:    func() { a.loadMoreMediaServerItems(st) },
		OnSearch:      func(q string) { a.searchMediaServer(st, q) },
		OnOpenItem:    func(it core.Item) { a.openMediaServerItem(st, it) },
		OnEnterFolder: func(it core.Item) { a.enterMediaServerFolder(st, it) },
		OnPopFolder:   func() { a.popMediaServerFolder(st) },
		OnRefreshLibrary: func() {
			st.Notice = "已触发全库刷新…"
			safego.Go("ms-refresh-lib", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := cl.RefreshLibrary(ctx)
				a.update(func() {
					if err != nil {
						st.Notice = "刷新失败: " + err.Error()
					} else {
						st.Notice = "全库刷新任务已提交"
					}
				})
			})
		},
		OnOpenPlugins: func() {
			st.PluginsOpen = true
			st.PluginsLoading = true
			st.PluginsErr = ""
			safego.Go("ms-plugins", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				list, err := cl.Plugins(ctx)
				a.update(func() {
					st.PluginsLoading = false
					if err != nil {
						st.PluginsErr = err.Error()
						return
					}
					st.Plugins = list
				})
			})
		},
		OnTogglePlugin: func(p jfemby.PluginInfo) {
			enable := p.Status != "Active"
			safego.Go("ms-toggle-plugin", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := cl.SetPluginEnabled(ctx, p.ID, p.Version, enable); err == nil {
					list, _ := cl.Plugins(ctx)
					a.update(func() { st.Plugins = list })
				}
			})
		},
		OnRemoveServer: func() { a.removeMediaServer(st.Server.ID) },
		OnRemoteSearch: func(item core.Item, query string) {
			st.RematchLoading = true
			st.RematchErr = ""
			safego.Go("ms-rematch-search", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				kind := item.Extra["dtoType"]
				res, err := cl.RemoteSearch(ctx, kind, item.Ref.ID, query, 0)
				a.update(func() {
					st.RematchLoading = false
					if err != nil {
						st.RematchErr = err.Error()
						return
					}
					st.RematchResults = res
				})
			})
		},
		OnRemoteSearchWithOpts: func(item core.Item, query, yearStr, tmdbID, imdbID string) {
			st.RematchLoading = true
			st.RematchErr = ""
			yr, _ := strconv.Atoi(strings.TrimSpace(yearStr))
			pids := map[string]string{}
			if v := strings.TrimSpace(tmdbID); v != "" {
				pids["Tmdb"] = v
			}
			if v := strings.TrimSpace(imdbID); v != "" {
				pids["Imdb"] = v
			}
			safego.Go("ms-rematch-search-opts", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				kind := item.Extra["dtoType"]
				res, err := cl.RemoteSearchWithProviders(ctx, kind, item.Ref.ID, strings.TrimSpace(query), int32(yr), pids)
				a.update(func() {
					st.RematchLoading = false
					if err != nil {
						st.RematchErr = err.Error()
						return
					}
					st.RematchResults = res
				})
			})
		},
		OnApplyRematch: func(item core.Item, res jfemby.RemoteSearchResult) {
			st.RematchLoading = true
			safego.Go("ms-rematch-apply", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := cl.ApplyRemoteSearch(ctx, item.Ref.ID, res)
				a.update(func() {
					st.RematchLoading = false
					if err != nil {
						st.RematchErr = err.Error()
						return
					}
					st.RematchOpen = false
					st.Notice = "已应用新元数据，正在刷新…"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnApplyRematchWithOpts: func(item core.Item, res jfemby.RemoteSearchResult, replaceImages bool) {
			st.RematchLoading = true
			safego.Go("ms-rematch-apply-opts", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := cl.ApplyRemoteSearchWithOptions(ctx, item.Ref.ID, res, replaceImages)
				a.update(func() {
					st.RematchLoading = false
					if err != nil {
						st.RematchErr = err.Error()
						return
					}
					st.RematchOpen = false
					st.Notice = "已应用新元数据，正在刷新…"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnSaveMetadata: func(item core.Item, payload jfemby.ItemUpdatePayload) {
			st.MetaSaving = true
			st.MetaErr = ""
			safego.Go("ms-save-meta", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := cl.UpdateItem(ctx, item.Ref.ID, payload)
				a.update(func() {
					st.MetaSaving = false
					if err != nil {
						st.MetaErr = err.Error()
						return
					}
					st.MetaEditOpen = false
					st.Notice = "媒体信息已保存"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnLoadCovers: func(item core.Item, imgType string) {
			a.loadMediaServerCovers(st, item, imgType)
		},
		OnApplyCover: func(item core.Item, imgType string, im jfemby.RemoteImageInfo) {
			st.CoverLoading = true
			st.CoverErr = ""
			safego.Go("ms-apply-cover", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				err := cl.DownloadRemoteImage(ctx, item.Ref.ID, imgType, im.URL, im.ProviderName)
				a.update(func() {
					st.CoverLoading = false
					if err != nil {
						st.CoverErr = err.Error()
						return
					}
					st.CoverOpen = false
					st.Notice = "封面已更新，正在刷新…"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnUploadCover: func(item core.Item, imgType string) {
			safego.Go("ms-upload-cover", a.logger.Printf, func() {
				files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent: a.win,
					Title:  "选择本地封面图片",
					Filters: []mygo.FileFilter{
						{Name: "图片文件", Extensions: []string{"jpg", "jpeg", "png", "webp", "bmp"}},
					},
				})
				if err != nil || len(files) == 0 {
					return
				}
				data, err := os.ReadFile(files[0])
				if err != nil {
					a.update(func() { st.CoverErr = "读取图片失败: " + err.Error() })
					return
				}
				ct := "image/jpeg"
				switch strings.ToLower(filepath.Ext(files[0])) {
				case ".png":
					ct = "image/png"
				case ".webp":
					ct = "image/webp"
				case ".bmp":
					ct = "image/bmp"
				}
				a.update(func() { st.CoverLoading = true; st.CoverErr = "" })
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				err = cl.UploadItemImage(ctx, item.Ref.ID, imgType, data, ct)
				a.update(func() {
					st.CoverLoading = false
					if err != nil {
						st.CoverErr = "上传失败: " + err.Error()
						return
					}
					st.CoverOpen = false
					st.Notice = "已上传本地图片"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnDeleteCover: func(item core.Item, imgType string) {
			st.CoverLoading = true
			st.CoverErr = ""
			safego.Go("ms-del-cover", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				idx := -1
				if imgType == "Backdrop" {
					idx = 0
				}
				err := cl.DeleteItemImage(ctx, item.Ref.ID, imgType, idx)
				a.update(func() {
					st.CoverLoading = false
					if err != nil {
						st.CoverErr = "删除失败: " + err.Error()
						return
					}
					st.Notice = "已删除当前图片"
					a.loadMediaServerCovers(st, item, imgType)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnRefreshItemMode: func(item core.Item, mode string, replaceImages bool) {
			st.Notice = "已提交元数据刷新任务…"
			safego.Go("ms-refresh-mode", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := cl.RefreshItemMode(ctx, item.Ref.ID, mode, replaceImages)
				a.update(func() {
					if err != nil {
						st.Notice = "刷新失败: " + err.Error()
						return
					}
					st.Notice = "刷新任务已提交"
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.openDetail(item)
					}
				})
			})
		},
		OnDeleteItem: func(item core.Item) {
			st.MetaSaving = true
			st.MetaErr = ""
			safego.Go("ms-delete-item", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := cl.DeleteItem(ctx, item.Ref.ID)
				a.update(func() {
					st.MetaSaving = false
					if err != nil {
						st.MetaErr = "删除失败: " + err.Error()
						return
					}
					st.MetaEditOpen = false
					st.Notice = "已从服务端删除条目"
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					if a.router.Path() == RouteDetail && a.detailState.Item.Ref.ID == item.Ref.ID {
						a.router.Back()
					}
				})
			})
		},
		OnAddToList: func(kind, listID, itemID string) {
			st.ListModalBusy = true
			st.ListModalErr = ""
			safego.Go("ms-add-to-list", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				var err error
				if kind == "playlist" {
					err = cl.AddToPlaylist(ctx, listID, itemID)
				} else {
					err = cl.AddToCollection(ctx, listID, itemID)
				}
				a.update(func() {
					st.ListModalBusy = false
					if err != nil {
						st.ListModalErr = err.Error()
						return
					}
					st.ListModalOpen = false
					st.Notice = "已加入列表"
				})
			})
		},
		OnCreateList: func(kind, name, itemID string) {
			st.ListModalBusy = true
			st.ListModalErr = ""
			safego.Go("ms-create-list", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				var err error
				if kind == "playlist" {
					err = cl.CreatePlaylist(ctx, name, itemID)
				} else {
					err = cl.CreateCollection(ctx, name, itemID)
				}
				a.update(func() {
					st.ListModalBusy = false
					if err != nil {
						st.ListModalErr = err.Error()
						return
					}
					st.ListModalOpen = false
					st.ListModalNewName = ""
					st.Notice = "已新建并加入"
				})
			})
		},
	}
}

func (a *App) openMediaServerListModal(st *mediaserver.State, item core.Item, kind string) {
	st.ListModalOpen = true
	st.ListModalItem = item
	st.ListModalKind = kind
	st.ListModalItems = nil
	st.ListModalNewName = ""
	st.ListModalBusy = true
	st.ListModalErr = ""
	cl := jfemby.NewClient(st.Server)
	include := "BoxSet"
	if kind == "playlist" {
		include = "Playlist"
	}
	safego.Go("ms-load-lists", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := cl.Items(ctx, jfemby.ItemQueryOpts{
			Recursive:        true,
			IncludeItemTypes: include,
			SortBy:           "SortName",
			SortOrder:        "Ascending",
			Limit:            100,
		})
		var items []core.Item
		for _, d := range res.Items {
			items = append(items, cl.ToCoreItem(d))
		}
		a.update(func() {
			st.ListModalBusy = false
			if err != nil {
				st.ListModalErr = err.Error()
				return
			}
			st.ListModalItems = items
		})
	})
}

func (a *App) loadMediaServerCovers(st *mediaserver.State, item core.Item, imgType string) {
	if imgType == "" {
		imgType = "Primary"
	}
	st.CoverOpen = true
	st.CoverItem = item
	st.CoverType = imgType
	st.CoverLoading = true
	st.CoverErr = ""
	st.CoverImages = nil
	cl := jfemby.NewClient(st.Server)
	safego.Go("ms-load-covers", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		imgs, err := cl.RemoteImages(ctx, item.Ref.ID, imgType)
		a.update(func() {
			st.CoverLoading = false
			if err != nil {
				st.CoverErr = err.Error()
				return
			}
			st.CoverImages = imgs
		})
	})
}
