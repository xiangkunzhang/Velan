//go:build darwin

package mpv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ebitengine/purego"
)

func FindLibrary() string {
	if p := os.Getenv("VELAN_LIBMPV"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	candidates := []string{
		filepath.Join(exeDir, "..", "Resources", "player", "libmpv.dylib"),
		filepath.Join(exeDir, "..", "Resources", "player", "libmpv.2.dylib"),
		filepath.Join(exeDir, "libmpv.dylib"),
		filepath.Join(exeDir, "libmpv.2.dylib"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if p := ensureDevLibrary(); p != "" {
		return p
	}
	for _, c := range []string{
		"/Applications/IINA.app/Contents/Frameworks/libmpv.2.dylib",
		"/opt/homebrew/opt/mpv/lib/libmpv.dylib",
		"/usr/local/opt/mpv/lib/libmpv.dylib",
		"/opt/homebrew/lib/libmpv.dylib",
		"/usr/local/lib/libmpv.dylib",
	} {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

// ensureDevLibrary locates or extracts the bundled universal libmpv into
// <repo>/.mygo/player so `go run .` / `mygo dev` works without a system mpv install.
func ensureDevLibrary() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		devDir := filepath.Join(dir, ".mygo", "player")
		for _, name := range []string{"libmpv.2.dylib", "libmpv.dylib"} {
			p := filepath.Join(devDir, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		tarPath := filepath.Join(dir, "assets", "darwin", "libmpv-universal.tar.gz")
		if _, err := os.Stat(tarPath); err == nil {
			if err := os.MkdirAll(devDir, 0o755); err == nil {
				if err := exec.Command("tar", "-xzf", tarPath, "-C", devDir).Run(); err == nil {
					patchDevRpaths(devDir)
					for _, name := range []string{"libmpv.2.dylib", "libmpv.dylib"} {
						p := filepath.Join(devDir, name)
						if _, err := os.Stat(p); err == nil {
							return p
						}
					}
				}
			}
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return ""
}

func patchDevRpaths(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".dylib") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		_ = exec.Command("install_name_tool", "-add_rpath", "@loader_path", p).Run()
		_ = exec.Command("codesign", "--force", "--sign", "-", p).Run()
	}
}

func openLibrary(path string) (func(string) (uintptr, error), error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	return func(name string) (uintptr, error) {
		return purego.Dlsym(h, name)
	}, nil
}

func platformOptions() [][2]string {
	return [][2]string{
		{"vo", "libmpv"},
		{"ao", "coreaudio"},
		{"video-timing-offset", "0"},
	}
}
