package keyring

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMemoryProviderRoundTrip(t *testing.T) {
	p := NewMemoryProvider()
	assertProviderRoundTrip(t, p)
}

func TestFileFallbackProviderRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "keyring.json")
	p := NewFileFallbackProvider(path)
	assertProviderRoundTrip(t, p)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat fallback file: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}
}

func TestPlatformProviderRoundTrip(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skipping OS keychain test in headless CI")
	}
	p := Default()
	const svc = "com.velan.app.test"
	const acct = "milestone1-test-account"
	const secret = "s3cr3t! \"quoted\" \\slash"

	if err := p.Set(svc, acct, secret); err != nil {
		t.Skipf("platform keyring unavailable in this environment: %v", err)
	}
	t.Cleanup(func() {
		_ = p.Delete(svc, acct)
	})

	got, err := p.Get(svc, acct)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != secret {
		t.Fatalf("Get = %q, want %q", got, secret)
	}

	if err := p.Delete(svc, acct); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := p.Get(svc, acct); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	// Idempotent delete
	if err := p.Delete(svc, acct); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
}

func assertProviderRoundTrip(t *testing.T, p Provider) {
	t.Helper()

	if err := p.Set("", "acct", "x"); err == nil {
		t.Fatal("expected error for empty service")
	}
	if err := p.Set("svc", "", "x"); err == nil {
		t.Fatal("expected error for empty account")
	}
	if _, err := p.Get("svc", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get missing = %v, want ErrNotFound", err)
	}

	if err := p.Set("svc", "acct", "secret-1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := p.Set("svc", "acct", "secret-2"); err != nil {
		t.Fatalf("Set overwrite: %v", err)
	}
	got, err := p.Get("svc", "acct")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "secret-2" {
		t.Fatalf("Get = %q, want %q", got, "secret-2")
	}

	if err := p.Delete("svc", "acct"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := p.Get("svc", "acct"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := p.Delete("svc", "acct"); err != nil {
		t.Fatalf("idempotent Delete: %v", err)
	}
}
