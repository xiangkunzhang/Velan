//go:build !darwin && !windows

package keyring

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type unixProvider struct {
	secretTool string
	fallback   *FileFallbackProvider
}

func newPlatformProvider() Provider {
	var tool string
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		if p, err := exec.LookPath("secret-tool"); err == nil {
			tool = p
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		cfgDir = os.TempDir()
	}
	return &unixProvider{
		secretTool: tool,
		fallback:   NewFileFallbackProvider(filepath.Join(cfgDir, "velan", "keyring.json")),
	}
}

func (u *unixProvider) Set(service, account, secret string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	if u.secretTool == "" {
		return u.fallback.Set(service, account, secret)
	}
	cmd := exec.Command(u.secretTool, "store", "--label="+service+" ("+account+")", "service", service, "account", account)
	cmd.Stdin = strings.NewReader(secret)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("keyring secret-tool store: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (u *unixProvider) Get(service, account string) (string, error) {
	if err := validateArgs(service, account); err != nil {
		return "", err
	}
	if u.secretTool == "" {
		return u.fallback.Get(service, account)
	}
	cmd := exec.Command(u.secretTool, "lookup", "service", service, "account", account)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stdout.Len() == 0 && stderr.Len() == 0 {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("keyring secret-tool lookup: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

func (u *unixProvider) Delete(service, account string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	if u.secretTool == "" {
		return u.fallback.Delete(service, account)
	}
	cmd := exec.Command(u.secretTool, "clear", "service", service, "account", account)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("keyring secret-tool clear: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
