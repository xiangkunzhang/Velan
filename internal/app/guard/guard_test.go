package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAppLayerUsesWashes is the material gate of the app layer: the pages and
// the shell must not paint an opaque layer color, and must not use a
// framework widget that carries its own opaque skin.
func TestAppLayerUsesWashes(t *testing.T) {
	violations, err := Check("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Errorf("%s", v)
	}
}

// TestGuardCatchesInjectedViolation is the reverse test: a file that paints
// an opaque layer color must be reported. Without it, a guard that silently
// stops matching would still be green.
func TestGuardCatchesInjectedViolation(t *testing.T) {
	root := t.TempDir()
	write(t, root, "page.go", `package page

func Panel(pal palette) {
	row := ui.Row(c)
	row.Background(pal.Surface)
}
`)

	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) == 0 {
		t.Fatal("a pal.Surface fill must be reported")
	}
	if !strings.Contains(violations[0].What, "pal.Surface") {
		t.Fatalf("violation = %q, want it to name pal.Surface", violations[0].What)
	}
}

// TestGuardCatchesAcrylicLayerColor checks the two-level selector: the
// acrylic layer colors are reached as pal.Acrylic.<Field> and must be
// reported too.
func TestGuardCatchesAcrylicLayerColor(t *testing.T) {
	root := t.TempDir()
	write(t, root, "page.go", `package page

func Panel(pal palette) {
	row := ui.Row(c)
	row.Background(pal.Acrylic.Ground)
}
`)

	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) == 0 {
		t.Fatal("a pal.Acrylic.Ground fill must be reported")
	}
	if !strings.Contains(violations[0].What, "pal.Acrylic.Ground") {
		t.Fatalf("violation = %q, want it to name pal.Acrylic.Ground", violations[0].What)
	}
}

// TestGuardCatchesSkinnedWidgets checks that the framework widgets with their
// own opaque face are reported, and that a text input which names its own
// background is not.
func TestGuardCatchesSkinnedWidgets(t *testing.T) {
	root := t.TempDir()
	write(t, root, "page.go", `package page

func Panel(c *ui.Context, v *string) {
	ui.Button(c, "确定")
	ui.SearchField(c, v)
	ui.Segmented(c, new(int), "a", "b")
	ui.TextInput(c, v)
}
`)

	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, v := range violations {
		seen[v.What] = true
	}
	for _, want := range []string{"ui.Button", "ui.SearchField", "ui.Segmented", "ui.TextInput"} {
		if !seen[want] {
			t.Errorf("%s must be reported, got %v", want, seen)
		}
	}

	root2 := t.TempDir()
	write(t, root2, "page.go", `package page

func Panel(c *ui.Context, v *string, pal palette) {
	ui.TextInput(c, v).Background(pal.WashChip).Border(1, pal.Border)
}
`)
	violations, err = Check(root2)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		if v.What == "ui.TextInput" {
			t.Error("a text input with its own background must not be reported")
		}
	}
}

// TestGuardWhitelistNeedsAReason checks that a whitelist entry which matches
// nothing is an error: a stale entry hides the next violation without a
// reason.
func TestGuardWhitelistNeedsAReason(t *testing.T) {
	old := Owners["guard_test.go:nowhere"]
	defer func() { Owners["guard_test.go:nowhere"] = old }()
	Owners["guard_test.go:nowhere"] = "假的理由"

	root := t.TempDir()
	write(t, root, "page.go", "package page\n")

	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range violations {
		if strings.Contains(v.What, "guard_test.go:nowhere") {
			found = true
		}
	}
	if !found {
		t.Fatal("a whitelist entry that matches nothing must be reported")
	}
}

// TestGuardWhitelistCoversOneFile checks that a whitelist entry covers the
// file it names.
func TestGuardWhitelistCoversOneFile(t *testing.T) {
	old := Owners["owner.go"]
	defer func() { Owners["owner.go"] = old }()
	Owners["owner.go"] = "测试用"

	root := t.TempDir()
	write(t, root, "owner.go", `package owner

func Panel(pal palette) {
	row := ui.Row(c)
	row.Background(pal.Surface)
}
`)

	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		if strings.Contains(v.What, "pal.Surface") {
			t.Fatal("a whitelisted file must not be reported")
		}
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
