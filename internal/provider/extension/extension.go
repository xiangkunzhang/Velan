// Package extension defines the minimal compliant extension container contract
// reserved for Milestone 5+ after EXTENSION_RESEARCH.md evaluation.
package extension

import (
	"context"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// Manifest describes a user-installed local extension script or rule pack.
type Manifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// Provider is the minimal contract a future extension runtime implements.
type Provider interface {
	Manifest() Manifest
	Search(ctx context.Context, keyword string) ([]core.Item, error)
	ResolvePlay(ctx context.Context, itemID string) (*core.PlaySource, error)
}
