package health_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/health"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthyWhenAllChecksPass(t *testing.T) {
	h := health.Handler(health.Check{Name: "db", Func: func(context.Context) error { return nil }})
	if rec := get(h, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestFailingCheckNamedWithoutItsError(t *testing.T) {
	h := health.Handler(
		health.Check{Name: "db", Func: func(context.Context) error { return errors.New("dial postgres://user:pw@db") }},
		health.Check{Name: "cache", Func: func(context.Context) error { return nil }},
	)
	rec := get(h, "/healthz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"db"`) || strings.Contains(body, "pw@") || strings.Contains(body, `"cache"`) {
		t.Fatalf("body %s", body)
	}
}

func TestOnlyHealthzIsServed(t *testing.T) {
	if rec := get(health.Handler(), "/other"); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestEvaluateReportsEachCheck(t *testing.T) {
	var deadline time.Time
	got := health.Evaluate(context.Background(),
		health.Check{Name: "store", Func: func(ctx context.Context) error { deadline, _ = ctx.Deadline(); return nil }},
		health.Check{Name: "backlog", Func: func(context.Context) error { return errors.New("dial postgres://user:pw@db") }},
		health.Check{Name: "relay", Func: func(context.Context) error { return nil }},
	)
	want := []health.Result{{Name: "store", OK: true}, {Name: "backlog", OK: false}, {Name: "relay", OK: true}}
	if !slices.Equal(got, want) {
		t.Fatalf("Evaluate = %v, want %v", got, want)
	}
	if left := time.Until(deadline); left <= 0 || left > 5*time.Second {
		t.Fatalf("a check had %s left, want the 5 s check timeout", left)
	}
	if got := health.Evaluate(context.Background()); len(got) != 0 {
		t.Fatalf("Evaluate with no checks = %v", got)
	}
}

// TestHandlerBodyUnchanged pins v1.0.0's bytes and headers in both states.
func TestHandlerBodyUnchanged(t *testing.T) {
	pass := health.Check{Name: "store", Func: func(context.Context) error { return nil }}
	fail := func(name string) health.Check {
		return health.Check{Name: name, Func: func(context.Context) error { return errors.New("down") }}
	}
	for _, c := range []struct {
		checks []health.Check
		code   int
		body   string
	}{
		{nil, http.StatusOK, "{\"status\":\"ok\"}\n"},
		{[]health.Check{pass}, http.StatusOK, "{\"status\":\"ok\"}\n"},
		{[]health.Check{fail("store"), pass, fail("backlog")}, http.StatusServiceUnavailable, "{\"failed\":[\"store\",\"backlog\"],\"status\":\"failing\"}\n"},
	} {
		rec := get(health.Handler(c.checks...), "/healthz")
		if rec.Code != c.code || rec.Body.String() != c.body {
			t.Errorf("status %d body %q, want %d %q", rec.Code, rec.Body.String(), c.code, c.body)
		}
		if rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("headers %v", rec.Header())
		}
	}
}
