package rpc

import (
	"context"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// WithReplayClock replaces the clock replay rows are stamped and pruned by.
func WithReplayClock(now func() time.Time) Option { return func(c *chain) { c.now = now } }

// WithReplayPrune replaces the prune that runs after a key's row commits.
func WithReplayPrune(prune func(ctx context.Context, db *store.DB, cutoff int64) error) Option {
	return func(c *chain) { c.prune = prune }
}
