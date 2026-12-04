// Package jfemby implements a unified REST client for Jellyfin (10.8-12.x)
// and Emby (4.x) media servers.
package jfemby

import (
	"fmt"
	"time"
)

const TicksPerSecond int64 = 10_000_000

const (
	ServerJellyfin = "jellyfin"
	ServerEmby     = "emby"
)

// ServerConfig holds persisted connection and auth state for one Jellyfin/Emby server.
type ServerConfig struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // "jellyfin" | "emby"
	BaseURL     string `json:"baseUrl"`
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	AccessToken string `json:"accessToken"`
	ServerID    string `json:"serverId,omitempty"`
	Version     string `json:"version,omitempty"`
}

func (c ServerConfig) SourceID() string {
	return "mediaserver:" + c.ID
}

// PublicSystemInfo represents /System/Info/Public.
type PublicSystemInfo struct {
	ID                     string `json:"Id"`
	ServerName             string `json:"ServerName"`
	ProductName            string `json:"ProductName"`
	Version                string `json:"Version"`
	LocalAddress           string `json:"LocalAddress"`
	StartupWizardCompleted bool   `json:"StartupWizardCompleted"`
}

// AuthenticationResult represents /Users/AuthenticateByName and QuickConnect auth responses.
type AuthenticationResult struct {
	AccessToken string `json:"AccessToken"`
	ServerID    string `json:"ServerId"`
	User        struct {
		ID              string `json:"Id"`
		Name            string `json:"Name"`
		PrimaryImageTag string `json:"PrimaryImageTag"`
	} `json:"User"`
}

// QuickConnectResult represents Jellyfin QuickConnect status.
type QuickConnectResult struct {
	Authenticated bool   `json:"Authenticated"`
	Secret        string `json:"Secret"`
	Code          string `json:"Code"`
}

// QueryResult wraps paginated Jellyfin/Emby item responses.
type QueryResult[T any] struct {
	Items            []T   `json:"Items"`
	TotalRecordCount int32 `json:"TotalRecordCount"`
	StartIndex       int32 `json:"StartIndex"`
}

// UserItemDataDto represents playback resume/favorite state for an item.
type UserItemDataDto struct {
	PlaybackPositionTicks int64   `json:"PlaybackPositionTicks"`
	PlayedPercentage      float64 `json:"PlayedPercentage"`
	PlayCount             int32   `json:"PlayCount"`
	IsFavorite            bool    `json:"IsFavorite"`
	Played                bool    `json:"Played"`
	LastPlayedDate        string  `json:"LastPlayedDate"`
}

// MediaStream describes one video, audio, or subtitle stream in MediaSourceInfo.
type MediaStream struct {
	Index          int32   `json:"Index"`
	Type           string  `json:"Type"` // "Video" | "Audio" | "Subtitle"
	Codec          string  `json:"Codec"`
	Width          int32   `json:"Width"`
	Height         int32   `json:"Height"`
	Language       string  `json:"Language"`
	Title          string  `json:"Title"`
	DisplayTitle   string  `json:"DisplayTitle"`
	IsDefault      bool    `json:"IsDefault"`
	IsForced       bool    `json:"IsForced"`
	IsExternal     bool    `json:"IsExternal"`
	DeliveryMethod string  `json:"DeliveryMethod"`
	DeliveryURL    string  `json:"DeliveryUrl"`
	BitRate        int32   `json:"BitRate"`
	AverageFPS     float64 `json:"AverageFrameRate"`
	VideoRange     string  `json:"VideoRange"`
	ChannelLayout  string  `json:"ChannelLayout"`
	Channels       int32   `json:"Channels"`
	SampleRate     int32   `json:"SampleRate"`
}

// MediaSourceInfo describes one playable media version returned by PlaybackInfo.
type MediaSourceInfo struct {
	ID                         string        `json:"Id"`
	Name                       string        `json:"Name"`
	Container                  string        `json:"Container"`
	Path                       string        `json:"Path"`
	Protocol                   string        `json:"Protocol"`
	Size                       int64         `json:"Size"`
	Bitrate                    int32         `json:"Bitrate"`
	RunTimeTicks               int64         `json:"RunTimeTicks"`
	ETag                       string        `json:"ETag"`
	SupportsDirectPlay         bool          `json:"SupportsDirectPlay"`
	SupportsDirectStream       bool          `json:"SupportsDirectStream"`
	SupportsTranscoding        bool          `json:"SupportsTranscoding"`
	TranscodingURL             string        `json:"TranscodingUrl"`
	DefaultAudioStreamIndex    *int32        `json:"DefaultAudioStreamIndex"`
	DefaultSubtitleStreamIndex *int32        `json:"DefaultSubtitleStreamIndex"`
	MediaStreams               []MediaStream `json:"MediaStreams"`
}

// PlaybackInfoResponse is returned by POST /Items/{itemId}/PlaybackInfo.
type PlaybackInfoResponse struct {
	PlaySessionID string            `json:"PlaySessionId"`
	ErrorCode     string            `json:"ErrorCode"`
	MediaSources  []MediaSourceInfo `json:"MediaSources"`
}

// BaseItemDto represents a movie, series, season, episode, audio track, or view folder.
type BaseItemDto struct {
	ID                string   `json:"Id"`
	Name              string   `json:"Name"`
	OriginalTitle     string   `json:"OriginalTitle"`
	SortName          string   `json:"SortName"`
	Type              string   `json:"Type"`
	CollectionType    string   `json:"CollectionType"`
	Subviews          []string `json:"Subviews"`
	Overview          string   `json:"Overview"`
	ProductionYear    int32    `json:"ProductionYear"`
	PremiereDate      string   `json:"PremiereDate"`
	CommunityRating   float32  `json:"CommunityRating"`
	OfficialRating    string   `json:"OfficialRating"`
	RunTimeTicks      int64    `json:"RunTimeTicks"`
	SeriesID          string   `json:"SeriesId"`
	SeriesName        string   `json:"SeriesName"`
	SeasonID          string   `json:"SeasonId"`
	ParentIndexNumber int32    `json:"ParentIndexNumber"`
	IndexNumber       int32    `json:"IndexNumber"`
	Genres            []string `json:"Genres"`
	Tags              []string `json:"Tags"`
	Studios           []struct {
		Name string `json:"Name"`
	} `json:"Studios"`
	People                  []BaseItemPerson  `json:"People"`
	Album                   string            `json:"Album"`
	AlbumArtist             string            `json:"AlbumArtist"`
	Artists                 []string          `json:"Artists"`
	ProviderIds             map[string]string `json:"ProviderIds"`
	LockData                bool              `json:"LockData"`
	LockedFields            []string          `json:"LockedFields"`
	ImageTags               map[string]string `json:"ImageTags"`
	BackdropImageTags       []string          `json:"BackdropImageTags"`
	PrimaryImageAspectRatio float64           `json:"PrimaryImageAspectRatio"`
	UserData                UserItemDataDto   `json:"UserData"`
	MediaSources            []MediaSourceInfo `json:"MediaSources"`
}

// BaseItemPerson represents an actor, director, or crew member on a media item.
type BaseItemPerson struct {
	Name string `json:"Name"`
	Role string `json:"Role"`
	Type string `json:"Type"`
}

// RemoteImageInfo represents one candidate cover/backdrop returned by /Items/{id}/RemoteImages.
type RemoteImageInfo struct {
	ProviderName string `json:"ProviderName"`
	URL          string `json:"Url"`
	ThumbnailURL string `json:"ThumbnailUrl"`
	Width        int    `json:"Width"`
	Height       int    `json:"Height"`
	Type         string `json:"Type"`
}

// RemoteImagesResult wraps /Items/{id}/RemoteImages response.
type RemoteImagesResult struct {
	Images           []RemoteImageInfo `json:"Images"`
	TotalRecordCount int               `json:"TotalRecordCount"`
}

// ItemUpdatePayload updates editable metadata fields on Jellyfin/Emby via read-merge-write.
type ItemUpdatePayload struct {
	ID                string            `json:"Id,omitempty"`
	Name              string            `json:"Name"`
	OriginalTitle     string            `json:"OriginalTitle,omitempty"`
	SortName          string            `json:"SortName,omitempty"`
	Overview          string            `json:"Overview,omitempty"`
	ProductionYear    int32             `json:"ProductionYear,omitempty"`
	PremiereDate      string            `json:"PremiereDate,omitempty"`
	OfficialRating    string            `json:"OfficialRating,omitempty"`
	CommunityRating   *float32          `json:"CommunityRating,omitempty"`
	Genres            []string          `json:"Genres,omitempty"`
	Tags              []string          `json:"Tags,omitempty"`
	Studios           []string          `json:"Studios,omitempty"`
	ProviderIds       map[string]string `json:"ProviderIds,omitempty"`
	People            []BaseItemPerson  `json:"People,omitempty"`
	LockData          *bool             `json:"LockData,omitempty"`
	LockedFields      []string          `json:"LockedFields,omitempty"`
	Album             string            `json:"Album,omitempty"`
	AlbumArtist       string            `json:"AlbumArtist,omitempty"`
	Artists           []string          `json:"Artists,omitempty"`
	ParentIndexNumber *int32            `json:"ParentIndexNumber,omitempty"`
	IndexNumber       *int32            `json:"IndexNumber,omitempty"`
}

// LyricDto represents Jellyfin's /Audio/{itemId}/Lyrics response.
type LyricDto struct {
	Metadata struct {
		Title    string `json:"Title"`
		Artist   string `json:"Artist"`
		Album    string `json:"Album"`
		Length   int64  `json:"Length"`
		IsSynced bool   `json:"IsSynced"`
	} `json:"Metadata"`
	Lyrics []struct {
		Text  string `json:"Text"`
		Start *int64 `json:"Start"`
	} `json:"Lyrics"`
}

// PluginInfo represents an installed server plugin.
type PluginInfo struct {
	ID           string `json:"Id"`
	Name         string `json:"Name"`
	Version      string `json:"Version"`
	Description  string `json:"Description"`
	CanUninstall bool   `json:"CanUninstall"`
	HasImage     bool   `json:"HasImage"`
	Status       string `json:"Status"`
}

// RemoteSearchResult represents one candidate returned by /Items/RemoteSearch/*.
type RemoteSearchResult struct {
	Name               string            `json:"Name"`
	ProductionYear     int32             `json:"ProductionYear,omitempty"`
	PremiereDate       string            `json:"PremiereDate,omitempty"`
	ImageURL           string            `json:"ImageUrl,omitempty"`
	SearchProviderName string            `json:"SearchProviderName,omitempty"`
	Overview           string            `json:"Overview,omitempty"`
	ProviderIds        map[string]string `json:"ProviderIds,omitempty"`
}

// PlaybackProgressPayload is sent to /Sessions/Playing and /Sessions/Playing/Progress.
type PlaybackProgressPayload struct {
	ItemID              string `json:"ItemId"`
	MediaSourceID       string `json:"MediaSourceId,omitempty"`
	PlaySessionID       string `json:"PlaySessionId,omitempty"`
	PositionTicks       int64  `json:"PositionTicks"`
	CanSeek             bool   `json:"CanSeek"`
	IsPaused            bool   `json:"IsPaused"`
	IsMuted             bool   `json:"IsMuted"`
	VolumeLevel         int32  `json:"VolumeLevel"`
	AudioStreamIndex    *int32 `json:"AudioStreamIndex,omitempty"`
	SubtitleStreamIndex *int32 `json:"SubtitleStreamIndex,omitempty"`
	PlayMethod          string `json:"PlayMethod"`
}

// PlaybackStopPayload is sent to /Sessions/Playing/Stopped.
type PlaybackStopPayload struct {
	ItemID        string `json:"ItemId"`
	MediaSourceID string `json:"MediaSourceId,omitempty"`
	PlaySessionID string `json:"PlaySessionId,omitempty"`
	PositionTicks int64  `json:"PositionTicks"`
	Failed        bool   `json:"Failed"`
}

// TicksToDuration converts Jellyfin/Emby ticks (100ns) to time.Duration.
func TicksToDuration(ticks int64) time.Duration {
	if ticks <= 0 {
		return 0
	}
	return time.Duration(ticks) * 100 * time.Nanosecond
}

// DurationToTicks converts time.Duration to Jellyfin/Emby ticks (100ns).
func DurationToTicks(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return int64(d / (100 * time.Nanosecond))
}

func formatTicksSubtitle(dto BaseItemDto) string {
	switch {
	case dto.ProductionYear > 0 && dto.CommunityRating > 0:
		return fmt.Sprintf("%d · ★ %.1f", dto.ProductionYear, dto.CommunityRating)
	case dto.ProductionYear > 0:
		return fmt.Sprintf("%d", dto.ProductionYear)
	case dto.CommunityRating > 0:
		return fmt.Sprintf("★ %.1f", dto.CommunityRating)
	case dto.SeriesName != "" && dto.IndexNumber > 0:
		return fmt.Sprintf("%s · 第%d集", dto.SeriesName, dto.IndexNumber)
	case dto.AlbumArtist != "":
		return dto.AlbumArtist
	default:
		return ""
	}
}
