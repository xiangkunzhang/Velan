package danmaku

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// ParseFile parses a local Bilibili .xml or .ass danmaku file.
func ParseFile(path string) ([]core.Comment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xml":
		return ParseBilibiliXML(data)
	case ".ass", ".ssa":
		return ParseASS(data), nil
	default:
		if strings.Contains(string(data[:min(len(data), 256)]), "<i") {
			return ParseBilibiliXML(data)
		}
		return ParseASS(data), nil
	}
}

var epPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)s\d{1,2}e(\d{1,4})`),
	regexp.MustCompile(`(?i)\bep?(\d{1,4})\b`),
	regexp.MustCompile(`第\s*(\d{1,4})\s*[集话話]`),
	regexp.MustCompile(`[\[\(【](\d{1,4})[\]\)】]`),
	regexp.MustCompile(`(?:^|[\s._-])(\d{1,4})(?:$|[\s._-])`),
}

func extractEpisodeNumber(name string) (int, bool) {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	for _, re := range epPatterns {
		if m := re.FindStringSubmatch(base); len(m) >= 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n < 2000 {
				return n, true
			}
		}
	}
	return 0, false
}

func normalizeTokens(name string) map[string]bool {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var cur strings.Builder
	tokens := map[string]bool{}
	flush := func() {
		if cur.Len() > 0 {
			s := strings.ToLower(cur.String())
			if len([]rune(s)) >= 2 {
				tokens[s] = true
			}
			cur.Reset()
		}
	}
	for _, r := range base {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func isDanmakuExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".xml", ".ass", ".ssa":
		return true
	default:
		return false
	}
}

func isVideoExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".mkv", ".mov", ".avi", ".flv", ".webm", ".ts", ".m4v":
		return true
	default:
		return false
	}
}

// DiscoverSidecar looks for an exact-match or fuzzy-matched (.xml/.ass/.ssa) danmaku
// file beside a local video or inside ./danmaku, ./sub, ./subs subdirectories.
func DiscoverSidecar(videoPath string) string {
	ext := filepath.Ext(videoPath)
	stem := strings.TrimSuffix(videoPath, ext)
	for _, cand := range []string{stem + ".xml", stem + ".danmaku.ass", stem + ".ass"} {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}

	dir := filepath.Dir(videoPath)
	searchDirs := []string{
		dir,
		filepath.Join(dir, "danmaku"),
		filepath.Join(dir, "sub"),
		filepath.Join(dir, "subs"),
	}

	var candidates []string
	for _, d := range searchDirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if isDanmakuExt(filepath.Ext(e.Name())) {
				candidates = append(candidates, filepath.Join(d, e.Name()))
			}
		}
	}
	if len(candidates) == 0 {
		return ""
	}

	vidEp, hasVidEp := extractEpisodeNumber(videoPath)
	vidTokens := normalizeTokens(videoPath)

	bestPath := ""
	bestScore := 0
	for _, cand := range candidates {
		score := 0
		candEp, hasCandEp := extractEpisodeNumber(cand)
		if hasVidEp && hasCandEp {
			if vidEp != candEp {
				continue
			}
			score += 100
		}
		candTokens := normalizeTokens(cand)
		overlap := 0
		for tok := range vidTokens {
			if candTokens[tok] {
				overlap++
			}
		}
		score += overlap * 20
		if strings.ToLower(filepath.Ext(cand)) == ".xml" {
			score += 2
		}
		if score > bestScore && (overlap > 0 || (hasVidEp && hasCandEp && vidEp == candEp)) {
			bestScore = score
			bestPath = cand
		}
	}
	if bestPath != "" {
		return bestPath
	}

	// Single-video + single-danmaku directory fallback.
	if len(candidates) == 1 {
		if entries, err := os.ReadDir(dir); err == nil {
			vidCount := 0
			for _, e := range entries {
				if !e.IsDir() && isVideoExt(filepath.Ext(e.Name())) {
					vidCount++
				}
			}
			if vidCount <= 1 {
				return candidates[0]
			}
		}
	}
	return ""
}

type bilibiliXML struct {
	Items []struct {
		P    string `xml:"p,attr"`
		Text string `xml:",chardata"`
	} `xml:"d"`
}

// ParseBilibiliXML decodes Bilibili comment XML (<d p="time,mode,size,color,...">text</d>).
func ParseBilibiliXML(data []byte) ([]core.Comment, error) {
	var doc bilibiliXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	out := make([]core.Comment, 0, len(doc.Items))
	for _, it := range doc.Items {
		parts := strings.Split(it.P, ",")
		if len(parts) == 0 {
			continue
		}
		sec, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || sec < 0 {
			continue
		}
		var mode uint8
		if len(parts) >= 2 {
			switch strings.TrimSpace(parts[1]) {
			case "4":
				mode = 2 // bottom fixed
			case "5":
				mode = 1 // top fixed
			}
		}
		var col uint32 = 0xffffff
		if len(parts) >= 4 {
			if c, err := strconv.ParseUint(strings.TrimSpace(parts[3]), 10, 32); err == nil && c > 0 {
				col = uint32(c)
			}
		}
		out = append(out, core.Comment{
			TimeSec: sec,
			Text:    it.Text,
			Color:   col,
			Mode:    mode,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TimeSec < out[j].TimeSec })
	return out, nil
}

var (
	assColorRE = regexp.MustCompile(`\\(?:1?c)&H([0-9A-Fa-f]{1,8})&?`)
	assAlignRE = regexp.MustCompile(`\\an([1-9])`)
	assPosRE   = regexp.MustCompile(`\\pos\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*\)`)
)

// parseASSBGRColor converts ASS &HAABBGGRR / &HBBGGRR into 0xRRGGBB.
func parseASSBGRColor(hexStr string) (uint32, bool) {
	s := strings.TrimSpace(hexStr)
	s = strings.TrimPrefix(s, "&H")
	s = strings.TrimPrefix(s, "&h")
	s = strings.TrimSuffix(s, "&")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, false
	}
	b := uint32((v >> 16) & 0xff)
	g := uint32((v >> 8) & 0xff)
	r := uint32(v & 0xff)
	return (r << 16) | (g << 8) | b, true
}

// ParseASS extracts Dialogue lines from an ASS/SSA script, honoring [V4+ Styles]
// PrimaryColour, inline color tags, and \an / \pos fixed positioning.
func ParseASS(data []byte) []core.Comment {
	lines := strings.Split(string(data), "\n")
	styleColors := map[string]uint32{}
	styleFormat := map[string]int{"Name": 0, "PrimaryColour": 3}
	section := ""
	var out []core.Comment

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(line)
			continue
		}
		if section == "[v4+ styles]" || section == "[v4 styles]" {
			if strings.HasPrefix(line, "Format:") {
				cols := strings.Split(strings.TrimPrefix(line, "Format:"), ",")
				styleFormat = map[string]int{}
				for idx, col := range cols {
					styleFormat[strings.TrimSpace(col)] = idx
				}
				continue
			}
			if strings.HasPrefix(line, "Style:") {
				fields := strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "Style:")), ",")
				nameIdx, ok1 := styleFormat["Name"]
				colIdx, ok2 := styleFormat["PrimaryColour"]
				if ok1 && ok2 && nameIdx < len(fields) && colIdx < len(fields) {
					if rgb, ok := parseASSBGRColor(fields[colIdx]); ok {
						styleColors[strings.TrimSpace(fields[nameIdx])] = rgb
					}
				}
				continue
			}
		}

		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "Dialogue:"))
		// Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
		fields := strings.SplitN(rest, ",", 10)
		if len(fields) < 10 {
			continue
		}
		sec, ok := parseASSTime(fields[1])
		if !ok {
			continue
		}
		rawText := fields[9]
		txt := stripASSOverrides(rawText)
		if txt == "" {
			continue
		}

		var col uint32 = 0xffffff
		if sc, ok := styleColors[strings.TrimSpace(fields[3])]; ok {
			col = sc
		}
		if m := assColorRE.FindStringSubmatch(rawText); len(m) >= 2 {
			if rgb, ok := parseASSBGRColor(m[1]); ok {
				col = rgb
			}
		}

		var mode uint8
		if m := assAlignRE.FindStringSubmatch(rawText); len(m) >= 2 {
			switch m[1] {
			case "7", "8", "9":
				mode = 1
			case "1", "2", "3":
				mode = 2
			}
		} else if m := assPosRE.FindStringSubmatch(rawText); len(m) >= 3 && !strings.Contains(rawText, `\move(`) {
			if y, err := strconv.ParseFloat(m[2], 64); err == nil {
				if y < 240 {
					mode = 1
				} else if y > 800 {
					mode = 2
				}
			}
		}

		out = append(out, core.Comment{TimeSec: sec, Text: txt, Color: col, Mode: mode})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TimeSec < out[j].TimeSec })
	return out
}

func parseASSTime(s string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	sec, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return float64(h*3600+m*60) + sec, true
}

func stripASSOverrides(s string) string {
	var b strings.Builder
	inBrace := false
	for _, r := range s {
		if r == '{' {
			inBrace = true
			continue
		}
		if r == '}' {
			inBrace = false
			continue
		}
		if !inBrace {
			b.WriteRune(r)
		}
	}
	out := strings.ReplaceAll(b.String(), `\N`, " ")
	out = strings.ReplaceAll(out, `\n`, " ")
	return strings.TrimSpace(out)
}
