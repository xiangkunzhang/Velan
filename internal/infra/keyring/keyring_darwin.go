//go:build darwin

package keyring

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const errSecItemNotFoundExit = 44

type darwinKeychain struct{}

func newPlatformProvider() Provider {
	return &darwinKeychain{}
}

// quoteSecurityArg quotes an argument for `security -i` interactive mode so
// secrets containing spaces or quotes are passed without exposing them in argv.
func quoteSecurityArg(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.String()
}

func (k *darwinKeychain) Set(service, account, secret string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	// Pass the command over stdin to `security -i` so the secret is never visible in process arguments.
	line := fmt.Sprintf("add-generic-password -U -a %s -s %s -w %s\n",
		quoteSecurityArg(account),
		quoteSecurityArg(service),
		quoteSecurityArg(secret),
	)
	cmd := exec.Command("/usr/bin/security", "-i")
	cmd.Stdin = strings.NewReader(line)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("keyring darwin set: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (k *darwinKeychain) Get(service, account string) (string, error) {
	if err := validateArgs(service, account); err != nil {
		return "", err
	}
	cmd := exec.Command("/usr/bin/security", "find-generic-password", "-a", account, "-s", service, "-w")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == errSecItemNotFoundExit {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("keyring darwin get: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

func (k *darwinKeychain) Delete(service, account string) error {
	if err := validateArgs(service, account); err != nil {
		return err
	}
	cmd := exec.Command("/usr/bin/security", "delete-generic-password", "-a", account, "-s", service)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == errSecItemNotFoundExit {
			return nil
		}
		return fmt.Errorf("keyring darwin delete: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
