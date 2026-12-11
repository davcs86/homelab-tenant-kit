package app_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/app"
)

func TestServeStopsWhenContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	started := make(chan struct{})
	spec := app.Spec{
		Args:   []string{"serve"},
		Stdout: io.Discard,
		Serve: func(context.Context, *slog.Logger) ([]*http.Server, error) {
			close(started)
			return []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}}, nil
		},
	}
	go func() { done <- app.Run(ctx, spec) }()
	<-started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop within 10 s")
	}
}

func TestServeReturnsListenError(t *testing.T) {
	spec := app.Spec{
		Args:   []string{"serve"},
		Stdout: io.Discard,
		Serve: func(context.Context, *slog.Logger) ([]*http.Server, error) {
			return []*http.Server{{Addr: "256.0.0.1:bad", ReadHeaderTimeout: time.Second}}, nil
		},
	}
	if err := app.Run(context.Background(), spec); err == nil {
		t.Fatal("listen error not returned")
	}
}

func TestSubcommandsDispatch(t *testing.T) {
	var got []string
	spec := app.Spec{
		Args:    []string{"admin", "list"},
		Stdout:  io.Discard,
		Admin:   func(_ context.Context, args []string) error { got = args; return nil },
		Migrate: func(context.Context) error { return errors.New("migrate failed") },
	}
	if err := app.Run(context.Background(), spec); err != nil || len(got) != 1 || got[0] != "list" {
		t.Fatalf("admin: err %v, args %v", err, got)
	}
	spec.Args = []string{"migrate"}
	if err := app.Run(context.Background(), spec); err == nil {
		t.Fatal("migrate error not returned")
	}
	for _, args := range [][]string{nil, {"bogus"}, {"serve"}} {
		spec.Args = args
		if err := app.Run(context.Background(), spec); err == nil {
			t.Fatalf("args %v accepted", args)
		}
	}
}

func TestMigrateArgsPassed(t *testing.T) {
	var got []string
	plain := false
	spec := app.Spec{
		Stdout:      io.Discard,
		Migrate:     func(context.Context) error { plain = true; return nil },
		MigrateArgs: func(_ context.Context, args []string) error { got = args; return nil },
	}
	for _, flag := range app.MigrateFlags {
		got = nil
		spec.Args = []string{"migrate", flag}
		if err := app.Run(context.Background(), spec); err != nil || len(got) != 1 || got[0] != flag {
			t.Fatalf("migrate %s: err %v, MigrateArgs got %v", flag, err, got)
		}
	}
	if plain {
		t.Fatal("migrate with a flag also ran plain migrations")
	}
	got = nil
	spec.Args = []string{"migrate"}
	if err := app.Run(context.Background(), spec); err != nil || !plain || got != nil {
		t.Fatalf("plain migrate: err %v, Migrate called %t, MigrateArgs got %v", err, plain, got)
	}
	spec.Args = []string{"migrate", "--everything"}
	if err := app.Run(context.Background(), spec); err == nil || got != nil || !strings.Contains(err.Error(), "--everything") {
		t.Fatalf("an unknown flag: err %v, MigrateArgs got %v; want a refusal naming it", err, got)
	}
}

// The directory pre-flight's flag goes with --import-check only, as the pair --import-check --directory (spec
// 2026-12-09 §7.2, OQ-21); alone or with another flag it is refused before the handler runs.
func TestImportCheckDirectoryFlag(t *testing.T) {
	var got []string
	spec := app.Spec{
		Stdout:      io.Discard,
		MigrateArgs: func(_ context.Context, args []string) error { got = args; return nil },
	}
	spec.Args = []string{"migrate", "--import-check", app.MigrateDirectoryFlag}
	if err := app.Run(context.Background(), spec); err != nil || !slices.Equal(got, []string{"--import-check", "--directory"}) {
		t.Fatalf("migrate --import-check --directory: err %v, MigrateArgs got %v", err, got)
	}
	for _, args := range [][]string{
		{"--directory"},
		{"--import", "--directory"},
		{"--import-status", "--directory"},
		{"--directory", "--import-check"},
		{"--import-check", "--directory", "--directory"},
	} {
		got = nil
		spec.Args = append([]string{"migrate"}, args...)
		err := app.Run(context.Background(), spec)
		if err == nil || got != nil || !strings.Contains(err.Error(), "--directory") {
			t.Errorf("migrate %v: err %v, MigrateArgs got %v; want a refusal naming --directory", args, err, got)
		}
	}
	if slices.Contains(app.MigrateFlags, app.MigrateDirectoryFlag) {
		t.Error("--directory is in MigrateFlags: alone it would run as a flag of its own")
	}
}

// TestMigrateWithArgsAndNoHandlerRefused: a v1.0.0 binary ran plain migrations whatever followed migrate.
func TestMigrateWithArgsAndNoHandlerRefused(t *testing.T) {
	plain := false
	spec := app.Spec{
		Args:    []string{"migrate", "--import-status"},
		Stdout:  io.Discard,
		Migrate: func(context.Context) error { plain = true; return nil },
	}
	err := app.Run(context.Background(), spec)
	if err == nil || plain || !strings.Contains(err.Error(), "--import-status") {
		t.Fatalf("err %v, Migrate called %t; want a refusal naming the flag and no migrations", err, plain)
	}
}

func TestLogsAreJSON(t *testing.T) {
	var buf bytes.Buffer
	spec := app.Spec{
		Args:    []string{"migrate"},
		Stdout:  &buf,
		Migrate: func(context.Context) error { return nil },
	}
	if err := app.Run(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if buf.Len() == 0 || buf.Bytes()[0] != '{' {
		t.Fatalf("log output %q", buf.String())
	}
}

func TestCommandErrorIsReturnedNotLogged(t *testing.T) {
	var buf bytes.Buffer
	spec := app.Spec{
		Args:    []string{"migrate"},
		Stdout:  &buf,
		Migrate: func(context.Context) error { return errors.New("dial postgres://app:s3cret@db") },
	}
	err := app.Run(context.Background(), spec)
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("s3cret")) {
		t.Fatalf("error not returned: %v", err)
	}
	if bytes.Contains(buf.Bytes(), []byte("s3cret")) || !bytes.Contains(buf.Bytes(), []byte(`"command":"migrate"`)) {
		t.Fatalf("log %q", buf.String())
	}
}

// selfSigned returns a server certificate for 127.0.0.1 and a pool that trusts it.
func selfSigned(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func TestServerWithTLSConfigServesTLSOnly(t *testing.T) {
	cert, pool := selfSigned(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	srv := &http.Server{
		Addr: addr, ReadHeaderTimeout: time.Second, ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13},
		Handler:   http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "reached") }),
	}
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Serve: func(context.Context, *slog.Logger) ([]*http.Server, error) {
		return []*http.Server{srv}, nil
	}}
	go func() { done <- app.Run(ctx, spec) }()
	defer func() { cancel(); <-done }()

	hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	defer hc.CloseIdleConnections()
	var res *http.Response
	for range 50 {
		if res, err = hc.Get("https://" + addr); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("TLS request: %v", err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "reached" || res.TLS == nil {
		t.Fatalf("TLS request got %q", body)
	}

	plain := &http.Client{Timeout: 5 * time.Second}
	if res, err := plain.Get("http://" + addr); err == nil {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(body) == "reached" {
			t.Fatal("plain HTTP reached the handler of a server with a TLSConfig")
		}
	}
}

// freePort returns a port nothing listens on, for a listener the test reaches.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// banner is a non-HTTP serve func: it greets each connection until ctx ends.
func banner(ctx context.Context, ln net.Listener) error {
	go func() { <-ctx.Done(); ln.Close() }()
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		_, _ = io.WriteString(c, "220 ready\r\n")
		c.Close()
	}
}

func TestListenersStartAndStopWithServe(t *testing.T) {
	httpPort, rawPort := freePort(t), freePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{
			Servers: []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}},
			Listeners: []app.Listener{
				{Name: "probe", Port: httpPort, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "probed") })},
				{Name: "mail", Port: rawPort, Serve: banner},
			},
		}, nil
	}}
	go func() { done <- app.Run(ctx, spec) }()

	hc := &http.Client{Timeout: 5 * time.Second}
	defer hc.CloseIdleConnections()
	var res *http.Response
	var err error
	for range 50 {
		if res, err = hc.Get(fmt.Sprintf("http://127.0.0.1:%d/", httpPort)); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("handler listener: %v", err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "probed" {
		t.Fatalf("handler listener answered %q", body)
	}
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", rawPort), 5*time.Second)
	if err != nil {
		t.Fatalf("serve listener: %v", err)
	}
	greeting, _ := io.ReadAll(c)
	c.Close()
	if string(greeting) != "220 ready\r\n" {
		t.Fatalf("serve listener answered %q", greeting)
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
	for _, port := range []int{httpPort, rawPort} {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
			c.Close()
			t.Errorf("port %d still accepts after serve returned", port)
		}
	}
}

func TestServeStyleListenerGetsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started, stopped := make(chan struct{}), make(chan struct{})
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{Listeners: []app.Listener{{Name: "worker", Port: freePort(t), Serve: func(ctx context.Context, _ net.Listener) error {
			close(started)
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}}}}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, spec) }()
	<-started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a serve func returning its cancelled context's error made serve fail: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop within 10 s")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("serve returned before the serve func saw its context end")
	}
}

func TestListenerErrorStopsServe(t *testing.T) {
	var kit *http.Server
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		kit = &http.Server{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}
		return app.Runtime{Servers: []*http.Server{kit}, Listeners: []app.Listener{{Name: "ingest", Port: freePort(t),
			Serve: func(context.Context, net.Listener) error { return errors.New("relay lost") }}}}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background(), spec) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "relay lost") || !strings.Contains(err.Error(), "ingest") {
			t.Fatalf("err %v, want the serve func's error naming its listener", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a failed serve func did not stop serve")
	}
	if err := kit.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("the kit's server was not shut down: %v", err)
	}
}

func TestListenerReturningNilEarlyStopsServe(t *testing.T) {
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{Servers: []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}},
			Listeners: []app.Listener{{Name: "smtp", Port: freePort(t),
				Serve: func(context.Context, net.Listener) error { return nil }}}}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background(), spec) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "smtp") || !strings.Contains(err.Error(), "before shutdown") {
			t.Fatalf("err %v, want an error naming the listener that stopped before shutdown", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a serve func that returned nil early left serve running with its port dead")
	}
}

func TestListenerLogLineNamesIt(t *testing.T) {
	var buf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spec := app.Spec{Args: []string{"serve"}, Stdout: &buf, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{
			Servers:   []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}},
			Listeners: []app.Listener{{Name: "probe", Port: freePort(t), Handler: http.NotFoundHandler()}},
		}, nil
	}}
	if err := app.Run(ctx, spec); err != nil {
		t.Fatal(err)
	}
	var kit, tenant int
	for line := range strings.Lines(buf.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if m["msg"] != "listening" {
			continue
		}
		switch m["listener"] {
		case nil:
			kit++
		case "probe":
			tenant++
			if addr, _ := m["addr"].(string); addr == "" {
				t.Errorf("listener line %q has no addr", line)
			}
		default:
			t.Errorf("unexpected listener in %q", line)
		}
	}
	if kit != 1 || tenant != 1 {
		t.Fatalf("listening lines: %d for the kit's server, %d for probe; want 1 each:\n%s", kit, tenant, buf.String())
	}
}

func TestSpecRefusesServeAndStart(t *testing.T) {
	called := false
	spec := app.Spec{
		Args:   []string{"serve"},
		Stdout: io.Discard,
		Serve:  func(context.Context, *slog.Logger) ([]*http.Server, error) { called = true; return nil, nil },
		Start:  func(context.Context, *slog.Logger) (app.Runtime, error) { called = true; return app.Runtime{}, nil },
	}
	if err := app.Run(context.Background(), spec); err == nil || called {
		t.Fatalf("err %v, called %t: want a refusal before either runs", err, called)
	}
}

func TestListenerNeedsANameAndOneOfHandlerAndServe(t *testing.T) {
	serveFn := func(context.Context, net.Listener) error { return nil }
	for name, l := range map[string]app.Listener{
		"no name":     {Port: 9101, Handler: http.NotFoundHandler()},
		"neither":     {Name: "probe", Port: 9101},
		"both":        {Name: "probe", Port: 9101, Handler: http.NotFoundHandler(), Serve: serveFn},
		"twice named": {Name: "kit", Port: 9101, Handler: http.NotFoundHandler()},
	} {
		t.Run(name, func(t *testing.T) {
			ls := []app.Listener{l}
			if name == "twice named" {
				ls = append(ls, app.Listener{Name: "kit", Port: 9102, Serve: serveFn})
			}
			spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
				return app.Runtime{Listeners: ls}, nil
			}}
			if err := app.Run(context.Background(), spec); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// runTasks runs serve with one kit server and tasks, and returns its error, failing the test after 10 s.
func runTasks(t *testing.T, ctx context.Context, tasks ...app.Task) error {
	t.Helper()
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{Servers: []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}}, Tasks: tasks}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, spec) }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return within 10 s")
		return nil
	}
}

func TestTaskErrorStopsServe(t *testing.T) {
	err := runTasks(t, context.Background(), app.Task{Name: "sweep", Run: func(context.Context) error { return errors.New("queue lost") }})
	if err == nil || !strings.Contains(err.Error(), "queue lost") || !strings.Contains(err.Error(), "task sweep") {
		t.Fatalf("err %v, want the task's error naming the task", err)
	}
}

func TestTaskPanicStopsServe(t *testing.T) {
	err := runTasks(t, context.Background(), app.Task{Name: "sweep", Run: func(context.Context) error { panic("nil map") }})
	if err == nil || !strings.Contains(err.Error(), "task sweep") || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("err %v, want the recovered panic naming the task", err)
	}
}

func TestTaskReturningNilEarlyStopsServe(t *testing.T) {
	err := runTasks(t, context.Background(), app.Task{Name: "sweep", Run: func(context.Context) error { return nil }})
	if err == nil || !strings.Contains(err.Error(), "task sweep") || !strings.Contains(err.Error(), "before shutdown") {
		t.Fatalf("err %v, want an error naming the task that stopped before shutdown", err)
	}
}

func TestTaskNeedsANameAndRun(t *testing.T) {
	run := func(context.Context) error { return nil }
	for name, ts := range map[string][]app.Task{
		"no name":     {{Run: run}},
		"no run":      {{Name: "sweep"}},
		"twice named": {{Name: "sweep", Run: run}, {Name: "sweep", Run: run}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := runTasks(t, context.Background(), ts...); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// TestTasksCancelledOnSignalWithinBudget: SIGTERM cancels every task; serve waits for those that stop and, at the
// 8 s budget, names the one that did not.
func TestTasksCancelledOnSignalWithinBudget(t *testing.T) {
	started, flushed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(release)
	flush := app.Task{Name: "flush", Run: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		time.Sleep(100 * time.Millisecond)
		close(flushed)
		return ctx.Err()
	}}
	stuck := app.Task{Name: "stuck", Run: func(context.Context) error { <-release; return nil }}
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{Servers: []*http.Server{{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}}, Tasks: []app.Task{flush, stuck}}, nil
	}}
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background(), spec) }()
	<-started // Run has registered for SIGTERM before it starts any task.
	begin := time.Now()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "task stuck did not stop") || strings.Contains(err.Error(), "flush") {
			t.Fatalf("err %v, want one naming only the task still running at the deadline", err)
		}
		if d := time.Since(begin); d < 7*time.Second || d > 9*time.Second {
			t.Fatalf("serve returned %s after SIGTERM, want about the 8 s budget", d)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("serve did not stop within 12 s of SIGTERM")
	}
	select {
	case <-flushed:
	default:
		t.Fatal("serve returned before the cancelled task stopped")
	}
}

// TestTasksStartBeforeListening: a listen failure still finds the task started, then cancelled and awaited.
func TestTasksStartBeforeListening(t *testing.T) {
	var called, cancelled bool
	spec := app.Spec{Args: []string{"serve"}, Stdout: io.Discard, Start: func(context.Context, *slog.Logger) (app.Runtime, error) {
		return app.Runtime{
			Servers: []*http.Server{{Addr: "256.0.0.1:bad", ReadHeaderTimeout: time.Second}},
			Tasks: []app.Task{{Name: "sweep", Run: func(ctx context.Context) error {
				called = true
				<-ctx.Done()
				cancelled = true
				return ctx.Err()
			}}},
		}, nil
	}}
	err := app.Run(context.Background(), spec)
	if err == nil || !strings.Contains(err.Error(), "listen") {
		t.Fatalf("err %v, want the listen error", err)
	}
	if !called || !cancelled {
		t.Fatalf("task called %t, cancelled %t: want it started before listening and awaited after", called, cancelled)
	}
}
