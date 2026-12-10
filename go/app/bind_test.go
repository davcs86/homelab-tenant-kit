package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/app"
)

// TestBindAddr: a bind variable (spec 2026-12-09 §6.1, v1.3; OQ-7) unset or empty means all interfaces, as before
// v1.3; an IP literal, or <IP literal>:<port> with the listener's own port, binds that address; anything else is
// refused naming the variable, never its value.
func TestBindAddr(t *testing.T) {
	const port = 9201
	for value, want := range map[string]string{
		"":                 ":9201",
		"10.0.0.1":         "10.0.0.1:9201",
		"10.0.0.1:9201":    "10.0.0.1:9201",
		"0.0.0.0:9201":     "0.0.0.0:9201",
		"::1":              "[::1]:9201",
		"[::1]:9201":       "[::1]:9201",
		"[fd00::20]:9201":  "[fd00::20]:9201",
		"172.16.200.7":     "172.16.200.7:9201",
		"[::]:9201":        "[::]:9201",
		"::ffff:10.0.0.1":  "[::ffff:10.0.0.1]:9201",
		"192.168.1.1:9201": "192.168.1.1:9201",
	} {
		got, err := app.BindAddr(func(k string) string { return map[string]string{"API_ADDR": value}[k] }, "API_ADDR", port)
		if err != nil || got != want {
			t.Errorf("API_ADDR=%q: %q, %v; want %q", value, got, err, want)
		}
	}
	for _, value := range []string{
		"10.0.0.1:9202", "[::1]:9202", "10.0.0.1:09201", "10.0.0.1:", ":9201", "9201",
		"localhost", "localhost:9201", "api.example.test", "api.example.test:9201",
		"garbage", "10.0.0.256", " 10.0.0.1", "10.0.0.1 ", "10.0.0.1:9201:9201", "[10.0.0.1", "http://10.0.0.1:9201",
	} {
		// The refusal is one fixed sentence, so it holds no value.
		_, err := app.BindAddr(func(k string) string { return map[string]string{"API_ADDR": value}[k] }, "API_ADDR", port)
		if err == nil || err.Error() != "config: API_ADDR must be an IP address, optionally with :9201" {
			t.Errorf("API_ADDR=%q: err %v; want the refusal naming API_ADDR", value, err)
		}
	}
	// A tenant listener's entry may leave it off while its variable is unset or empty (OQ-3).
	for value, want := range map[string]struct {
		host string
		off  bool
	}{"": {"", true}, "127.0.0.1": {"127.0.0.1", false}, "[::1]:9203": {"::1", false}} {
		host, off, err := app.BindHost(func(k string) string { return map[string]string{"RELAY_ADDR": value}[k] },
			app.Bind{Env: "RELAY_ADDR", Port: 9203, OffWhenUnset: true})
		if err != nil || host != want.host || off != want.off {
			t.Errorf("RELAY_ADDR=%q: host %q, off %t, %v; want %q, %t", value, host, off, err, want.host, want.off)
		}
	}
	if host, off, err := app.BindHost(func(string) string { return "" }, app.Bind{Env: "PROBE_ADDR", Port: 9200}); err != nil || host != "" || off {
		t.Errorf("PROBE_ADDR unset: host %q, off %t, %v; want all interfaces", host, off, err)
	}
	if _, _, err := app.BindHost(func(string) string { return "relay.example.test" }, app.Bind{Env: "RELAY_ADDR", Port: 9203, OffWhenUnset: true}); err == nil ||
		err.Error() != "config: RELAY_ADDR must be an IP address, optionally with :9203" {
		t.Errorf("RELAY_ADDR a hostname: err %v; want the refusal naming RELAY_ADDR", err)
	}
}

// TestListenerHostAndOff: a tenant listener with Host binds that address only, and one with Off never listens and is
// logged once.
func TestListenerHostAndOff(t *testing.T) {
	var buf bytes.Buffer
	onPort, offPort := freePort(t), freePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{}, 1)
	spec := app.Spec{Args: []string{"serve"}, Stdout: &buf, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{
			Servers: []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}},
			Listeners: []app.Listener{
				{Name: "probe", Port: onPort, Host: "127.0.0.1", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					_, _ = io.WriteString(w, "probed")
				})},
				{Name: "relay", Port: offPort, Off: true, Serve: func(context.Context, net.Listener) error {
					served <- struct{}{}
					return nil
				}},
			},
		}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, spec) }()

	hc := &http.Client{Timeout: 5 * time.Second}
	defer hc.CloseIdleConnections()
	var res *http.Response
	var err error
	for range 50 {
		if res, err = hc.Get(fmt.Sprintf("http://127.0.0.1:%d/", onPort)); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "probed" {
		t.Fatalf("probe answered %q", body)
	}
	if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", offPort), time.Second); err == nil {
		c.Close()
		t.Error("relay is off but its port accepts")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop within 10 s")
	}
	select {
	case <-served:
		t.Error("relay is off but its serve func ran")
	default:
	}

	var probeAddrs []string
	off := 0
	for line := range strings.Lines(buf.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		switch {
		case m["msg"] == "listening" && m["listener"] == "probe":
			probeAddrs = append(probeAddrs, fmt.Sprint(m["addr"]))
		case m["msg"] == "listening" && m["listener"] == "relay":
			t.Errorf("relay is off but logged %q", line)
		case m["msg"] == "listener off: relay" && m["listener"] == "relay":
			off++
		}
	}
	if want := fmt.Sprintf("127.0.0.1:%d", onPort); len(probeAddrs) != 1 || probeAddrs[0] != want {
		t.Errorf("probe listening on %v; want %s only", probeAddrs, want)
	}
	if off != 1 {
		t.Errorf("%d lines say relay is off; want 1:\n%s", off, buf.String())
	}
}
