package player

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// LyricLine represents one timestamped lyric line.
type LyricLine struct {
	StartSec float64
	Text     string
}

// ParseLRC parses standard LRC lyric text into sorted LyricLine entries.
func ParseLRC(raw string) []LyricLine {
	var out []LyricLine
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var times []float64
		rest := line
		for strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end <= 1 {
				break
			}
			tag := rest[1:end]
			sec, ok := parseLRCTime(tag)
			if !ok {
				// Metadata tag like [ar:...], [ti:...] -> skip whole line
				times = nil
				break
			}
			times = append(times, sec)
			rest = rest[end+1:]
		}
		text := strings.TrimSpace(rest)
		if len(times) == 0 || text == "" {
			continue
		}
		for _, ts := range times {
			out = append(out, LyricLine{StartSec: ts, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].StartSec < out[j].StartSec
	})
	return out
}

func parseLRCTime(tag string) (float64, bool) {
	colon := strings.IndexByte(tag, ':')
	if colon <= 0 {
		return 0, false
	}
	minVal, err := strconv.Atoi(tag[:colon])
	if err != nil || minVal < 0 {
		return 0, false
	}
	secVal, err := strconv.ParseFloat(tag[colon+1:], 64)
	if err != nil || secVal < 0 {
		return 0, false
	}
	return float64(minVal)*60 + secVal, true
}

// ActiveLyricIndex returns the index of the active lyric line at posSec, or -1.
func ActiveLyricIndex(lines []LyricLine, posSec float64) int {
	if len(lines) == 0 {
		return -1
	}
	active := -1
	for i, l := range lines {
		if l.StartSec <= posSec+0.05 {
			active = i
		} else {
			break
		}
	}
	return active
}

// DiscoverLocalLRC loads a sibling .lrc file matching audioPath if present.
func DiscoverLocalLRC(audioPath string) []LyricLine {
	ext := filepath.Ext(audioPath)
	if ext == "" {
		return nil
	}
	lrcPath := strings.TrimSuffix(audioPath, ext) + ".lrc"
	data, err := os.ReadFile(lrcPath)
	if err != nil {
		return nil
	}
	return ParseLRC(string(data))
}
