package rpc

import "time"

// WithReplayClock replaces the clock replay rows are stamped and pruned by.
func WithReplayClock(now func() time.Time) Option { return func(c *chain) { c.now = now } }
