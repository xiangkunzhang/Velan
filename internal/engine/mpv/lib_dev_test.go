//go:build darwin

package mpv

import (
	"os"
	"testing"
)

func TestFindLibraryAndOpenDev(t *testing.T) {
	p := FindLibrary()
	if p == "" {
		t.Fatalf("FindLibrary() returned empty string in dev workspace")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("FindLibrary() path %q does not exist: %v", p, err)
	}
	sym, err := openLibrary(p)
	if err != nil {
		t.Fatalf("openLibrary(%q) failed: %v", p, err)
	}
	if _, err := sym("mpv_create"); err != nil {
		t.Fatalf("sym(mpv_create) failed: %v", err)
	}
}
