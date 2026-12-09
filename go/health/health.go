// Package health serves /healthz.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Check is one named readiness probe.
type Check struct {
	Name string
	Func func(context.Context) error
}

const checkTimeout = 5 * time.Second

// Result is one check's outcome. A failed check's error is not kept: it may carry a connection string.
type Result struct {
	Name string
	OK   bool
}

// Evaluate runs the checks in order, sharing one checkTimeout, and reports each.
func Evaluate(ctx context.Context, checks ...Check) []Result {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	results := make([]Result, 0, len(checks))
	for _, c := range checks {
		results = append(results, Result{Name: c.Name, OK: c.Func(ctx) == nil})
	}
	return results
}

// Handler serves GET /healthz: 200 when every check passes, otherwise 503 naming the failed checks.
// A check's error is never sent: it may carry a connection string.
func Handler(checks ...Check) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		failed := []string{}
		for _, res := range Evaluate(r.Context(), checks...) {
			if !res.OK {
				failed = append(failed, res.Name)
			}
		}
		body := map[string]any{"status": "ok"}
		status := http.StatusOK
		if len(failed) > 0 {
			body = map[string]any{"status": "failing", "failed": failed}
			status = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
	return mux
}
