package local

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNFOAndReadDirNFO(t *testing.T) {
	dir := t.TempDir()
	nfo := `<?xml version="1.0" encoding="utf-8"?>
<tvshow>
  <title>三体</title>
  <year>2023</year>
  <rating>8.7</rating>
  <genre>科幻</genre>
  <genre>悬疑</genre>
  <plot>纳米材料学家汪淼与刑警史强联手揭开三体文明的秘密。</plot>
  <actor><name>张鲁一</name></actor>
</tvshow>`
	if err := os.WriteFile(filepath.Join(dir, "tvshow.nfo"), []byte(nfo), 0o644); err != nil {
		t.Fatal(err)
	}
	posterPath := filepath.Join(dir, "poster.jpg")
	if err := os.WriteFile(posterPath, []byte("fakejpg"), 0o644); err != nil {
		t.Fatal(err)
	}

	info := ReadDirNFO(dir)
	if info == nil {
		t.Fatal("expected non-nil NFOInfo")
	}
	if info.Title != "三体" || info.Year != 2023 || len(info.Genres) != 2 || info.Poster != posterPath {
		t.Fatalf("unexpected NFOInfo: %+v", info)
	}
}

func TestParseEpisodeInfo(t *testing.T) {
	cases := []struct {
		file       string
		wantSeries string
		wantS      int
		wantE      int
		wantOK     bool
	}{
		{"Breaking.Bad.S02E09.1080p.mkv", "Breaking Bad", 2, 9, true},
		{"庆余年 第12集.mp4", "庆余年", 1, 12, true},
		{"Show_EP03.mp4", "Show", 1, 3, true},
		{"random_movie.mp4", "", 0, 0, false},
	}
	for _, tc := range cases {
		sName, s, e, ok := ParseEpisodeInfo(tc.file)
		if ok != tc.wantOK || s != tc.wantS || e != tc.wantE || sName != tc.wantSeries {
			t.Fatalf("ParseEpisodeInfo(%q) = (%q, %d, %d, %v), want (%q, %d, %d, %v)",
				tc.file, sName, s, e, ok, tc.wantSeries, tc.wantS, tc.wantE, tc.wantOK)
		}
	}
}
