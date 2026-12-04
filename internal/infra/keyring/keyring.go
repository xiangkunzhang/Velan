// Package keyring provides cross-platform credential storage backed by the
// native OS secret store (macOS Keychain, Windows Credential Manager, or
// Linux Secret Service with a 0600 file fallback).
package keyring

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound is returned when the requested credential does not exist.
var ErrNotFound = errors.New("keyring: secret not found")

// Provider stores and retrieves secrets scoped by service and account.
type Provider interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

var defaultProvider = newPlatformProvider()

// Default returns the platform's default keyring provider.
func Default() Provider {
	return defaultProvider
}

// Set stores or updates a secret in the default keyring.
func Set(service, account, secret string) error {
	return defaultProvider.Set(service, account, secret)
}

// Get retrieves a secret from the default keyring.
func Get(service, account string) (string, error) {
	return defaultProvider.Get(service, account)
}

// Delete removes a secret from the default keyring. It is idempotent and
// returns nil if the secret does not exist.
func Delete(service, account string) error {
	return defaultProvider.Delete(service, account)
}

func validateArgs(service, account string) error {
	if service == "" || account == "" {
		return errors.New("keyring: service and account must be non-empty")
	}
	return nil
}

// MemoryProvider is an in-memory Provider useful for tests.
type MemoryProvider struct {
	mu    sync.RWMutex
	items map[string]string
}

// NewMemoryProvider creates an empty in-memory keyring.
func NewMemoryProvider() *MemoryProvider {
	return &MemoryProvider{items: make(map[string]string)}
}

func memKey(service, account string) string {
	return service + "\x00" + account
}

// Set stores a secret in memory.
func (m *MemoryProvider) Set(service, account, secret string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = make(map[string]string)
	}
	m.items[memKey(service, account)] = secret
	return nil
}

// Get retrieves a secret from memory.
func (m *MemoryProvider) Get(service, account string) (string, error) {
	if err := validateArgs(service, account); err != nil {
		return "", err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.items[memKey(service, account)]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Delete removes a secret from memory.
func (m *MemoryProvider) Delete(service, account string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, memKey(service, account))
	return nil
}

// FileFallbackProvider persists secrets in a 0600 JSON file when no OS
// secret service daemon is available (e.g. headless Linux).
type FileFallbackProvider struct {
	mu   sync.Mutex
	path string
}

// NewFileFallbackProvider creates a file-backed keyring at path.
func NewFileFallbackProvider(path string) *FileFallbackProvider {
	return &FileFallbackProvider{path: path}
}

func (f *FileFallbackProvider) load() (map[string]map[string]string, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]map[string]string), nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return make(map[string]map[string]string), nil
	}
	var out map[string]map[string]string
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = make(map[string]map[string]string)
	}
	return out, nil
}

func (f *FileFallbackProvider) save(data map[string]map[string]string) error {
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".keyring-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, f.path)
}

// Set writes a secret to the fallback file.
func (f *FileFallbackProvider) Set(service, account, secret string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.load()
	if err != nil {
		return err
	}
	if m[service] == nil {
		m[service] = make(map[string]string)
	}
	m[service][account] = secret
	return f.save(m)
}

// Get reads a secret from the fallback file.
func (f *FileFallbackProvider) Get(service, account string) (string, error) {
	if err := validateArgs(service, account); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.load()
	if err != nil {
		return "", err
	}
	svc := m[service]
	if svc == nil {
		return "", ErrNotFound
	}
	v, ok := svc[account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Delete removes a secret from the fallback file.
func (f *FileFallbackProvider) Delete(service, account string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.load()
	if err != nil {
		return err
	}
	svc := m[service]
	if svc == nil {
		return nil
	}
	if _, ok := svc[account]; !ok {
		return nil
	}
	delete(svc, account)
	if len(svc) == 0 {
		delete(m, service)
	}
	return f.save(m)
}
