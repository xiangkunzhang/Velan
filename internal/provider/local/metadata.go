package local

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// NFOInfo holds offline metadata parsed from Kodi/Emby/Jellyfin .nfo files and local images.
type NFOInfo struct {
	Title         string
	OriginalTitle string
	Plot          string
	Year          int
	Rating        float32
	Genres        []string
	Actors        []string
	Poster        string
	Backdrop      string
}

type xmlNFO struct {
	Title         string   `xml:"title"`
	OriginalTitle string   `xml:"originaltitle"`
	Plot          string   `xml:"plot"`
	Outline       string   `xml:"outline"`
	Year          int      `xml:"year"`
	Rating        float32  `xml:"rating"`
	Genres        []string `xml:"genre"`
	Actors        []struct {
		Name string `xml:"name"`
	} `xml:"actor"`
}

// ParseNFO parses <movie>, <tvshow>, or <episodedetails> XML data.
func ParseNFO(data []byte) (*NFOInfo, error) {
	var raw xmlNFO
	if err := xml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	plot := strings.TrimSpace(raw.Plot)
	if plot == "" {
		plot = strings.TrimSpace(raw.Outline)
	}
	var actors []string
	for _, a := range raw.Actors {
		if n := strings.TrimSpace(a.Name); n != "" {
			actors = append(actors, n)
		}
	}
	return &NFOInfo{
		Title:         strings.TrimSpace(raw.Title),
		OriginalTitle: strings.TrimSpace(raw.OriginalTitle),
		Plot:          plot,
		Year:          raw.Year,
		Rating:        raw.Rating,
		Genres:        raw.Genres,
		Actors:        actors,
	}, nil
}

// ReadDirNFO reads tvshow.nfo / movie.nfo (and local poster/backdrop) in dir if present.
func ReadDirNFO(dir string) *NFOInfo {
	var info *NFOInfo
	for _, name := range []string{"tvshow.nfo", "movie.nfo"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			if parsed, err := ParseNFO(data); err == nil {
				info = parsed
				break
			}
		}
	}
	if info == nil {
		// Fallback: single .nfo file in movie folder
		if entries, err := os.ReadDir(dir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ".nfo") {
					if data, err := os.ReadFile(filepath.Join(dir, ent.Name())); err == nil {
						if parsed, err := ParseNFO(data); err == nil {
							info = parsed
							break
						}
					}
				}
			}
		}
	}
	poster := DiscoverLocalPoster(dir)
	backdrop := DiscoverLocalBackdrop(dir)
	if info == nil && poster == "" && backdrop == "" {
		return nil
	}
	if info == nil {
		info = &NFOInfo{Title: filepath.Base(dir)}
	}
	info.Poster = poster
	info.Backdrop = backdrop
	return info
}

// DiscoverLocalPoster locates a standard local poster image in dir.
func DiscoverLocalPoster(dir string) string {
	for _, name := range []string{
		"poster.jpg", "poster.png", "poster.webp",
		"folder.jpg", "folder.png",
		"cover.jpg", "cover.png",
		"season01-poster.jpg", "season-all-poster.jpg",
	} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// DiscoverLocalBackdrop locates a standard local backdrop/fanart image in dir.
func DiscoverLocalBackdrop(dir string) string {
	for _, name := range []string{
		"fanart.jpg", "fanart.png",
		"backdrop.jpg", "backdrop.png",
	} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

var (
	reSxxExx = regexp.MustCompile(`(?i)[._\s-]*S(\d{1,2})E(\d{1,4})`)
	reEP     = regexp.MustCompile(`(?i)[._\s-]*EP?(\d{1,4})\b`)
	reCN     = regexp.MustCompile(`第\s*(\d{1,4})\s*[集话期]`)
)

// ParseEpisodeInfo extracts series title, season, and episode number from a filename.
func ParseEpisodeInfo(filename string) (seriesName string, season, episode int, ok bool) {
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if m := reSxxExx.FindStringSubmatchIndex(base); m != nil {
		s, _ := strconv.Atoi(base[m[2]:m[3]])
		e, _ := strconv.Atoi(base[m[4]:m[5]])
		return cleanTitle(base[:m[0]]), s, e, true
	}
	if m := reCN.FindStringSubmatchIndex(base); m != nil {
		e, _ := strconv.Atoi(base[m[2]:m[3]])
		return cleanTitle(base[:m[0]]), 1, e, true
	}
	if m := reEP.FindStringSubmatchIndex(base); m != nil {
		e, _ := strconv.Atoi(base[m[2]:m[3]])
		return cleanTitle(base[:m[0]]), 1, e, true
	}
	return "", 0, 0, false
}

func cleanTitle(raw string) string {
	s := strings.NewReplacer(".", " ", "_", " ").Replace(raw)
	return strings.TrimSpace(s)
}
