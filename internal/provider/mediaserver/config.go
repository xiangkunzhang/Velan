// Package mediaserver provides unified configuration and OS-keyring
// credential management for online media servers (Emby, Jellyfin, fnOS,
// Alist, and WebDAV).
package mediaserver

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/xiangkunzhang/Velan/internal/infra/keyring"
)

const keyringService = "com.velan.app.mediaserver"

// ServerKind identifies the protocol of an online media server.
type ServerKind string

const (
	KindEmby     ServerKind = "emby"
	KindJellyfin ServerKind = "jellyfin"
	KindFnOS     ServerKind = "fnos"
	KindAlist    ServerKind = "alist"
	KindWebDAV   ServerKind = "webdav"
)

// ServerEntry holds non-secret metadata for a configured online media server.
// Passwords and tokens are stored exclusively in the OS keyring.
type ServerEntry struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Kind      ServerKind `json:"kind"`
	BaseURL   string     `json:"baseUrl"`
	Username  string     `json:"username,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Secret holds credentials persisted in the native OS keyring.
type Secret struct {
	Password string `json:"password,omitempty"`
	Token    string `json:"token,omitempty"`
}

// SaveSecret stores server credentials in the provided keyring (or keyring.Default()).
func SaveSecret(kr keyring.Provider, serverID string, sec Secret) error {
	if kr == nil {
		kr = keyring.Default()
	}
	if serverID == "" {
		return errors.New("mediaserver: empty server id")
	}
	raw, err := json.Marshal(sec)
	if err != nil {
		return err
	}
	return kr.Set(keyringService, serverID, string(raw))
}

// LoadSecret retrieves server credentials from the keyring.
func LoadSecret(kr keyring.Provider, serverID string) (Secret, error) {
	if kr == nil {
		kr = keyring.Default()
	}
	raw, err := kr.Get(keyringService, serverID)
	if err != nil {
		return Secret{}, err
	}
	var sec Secret
	if err := json.Unmarshal([]byte(raw), &sec); err != nil {
		return Secret{}, err
	}
	return sec, nil
}

// DeleteSecret removes server credentials from the keyring.
func DeleteSecret(kr keyring.Provider, serverID string) error {
	if kr == nil {
		kr = keyring.Default()
	}
	return kr.Delete(keyringService, serverID)
}
