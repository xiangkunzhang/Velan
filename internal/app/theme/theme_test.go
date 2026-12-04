package theme

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestDeepSeaPaletteTokens(t *testing.T) {
	dark := BrandTheme(true)
	if !dark.Dark {
		t.Fatal("BrandTheme(true) should be dark")
	}
	dp := ResolvePalette(dark)
	if dp.BgCanvas != DarkBgCanvas {
		t.Fatalf("unexpected dark canvas: %+v", dp.BgCanvas)
	}
	if dp.Accent != AccentPrimary {
		t.Fatalf("unexpected dark accent: %+v", dp.Accent)
	}

	light := BrandTheme(false)
	if light.Dark {
		t.Fatal("BrandTheme(false) should be light")
	}
	lp := ResolvePalette(light)
	if lp.BgCanvas != LightBgCanvas {
		t.Fatalf("unexpected light canvas: %+v", lp.BgCanvas)
	}
	if lp.Name != "deep-sea-light" {
		t.Fatalf("unexpected light palette name: %s", lp.Name)
	}
}

func TestMygoSourceMapping(t *testing.T) {
	if MygoSource(ModeLight) != mygo.ThemeLight {
		t.Fatal("ModeLight mismatch")
	}
	if MygoSource(ModeDark) != mygo.ThemeDark {
		t.Fatal("ModeDark mismatch")
	}
	if MygoSource(ModeSystem) != mygo.ThemeSystem {
		t.Fatal("ModeSystem mismatch")
	}
}
