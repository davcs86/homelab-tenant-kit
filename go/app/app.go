// Package app is a service's entry point: subcommands, signals, JSON logs and graceful shutdown.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/health"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// shutdownTimeout stays under the 10 s a container runtime waits before it kills the process.
const shutdownTimeout = 8 * time.Second

// readHeaderTimeout bounds a request's headers on a tenant listener's HTTP server, as on the kit's.
const readHeaderTimeout = 10 * time.Second

// Listener is a tenant's own listener on Port, on Host, all interfaces when empty. Exactly one of Handler and Serve is
// set: Handler is served over HTTP; Serve is given the socket and a context that ends at shutdown, when the socket is
// also closed. Serve returning before shutdown, nil included, stops the process.
type Listener struct {
	Name    string
	Port    int
	Handler http.Handler
	Serve   func(ctx context.Context, ln net.Listener) error
	// Host and Off are set by the kit's main.go from tenantkit.yaml's bind (BindHost), never by listeners.List: Host is
	// the address to bind, and an Off listener is not started, which serve logs once.
	Host string
	Off  bool
}

// Bind is a listener's entry in tenantkit.yaml's bind: Env names the variable holding its address, Port is its port,
// and with OffWhenUnset (a tenant listener's when_unset: off) it does not start while the variable is unset or empty.
type Bind struct {
	Env          string
	Port         int
	OffWhenUnset bool
}

// BindHost reads b's variable: unset or empty is all interfaces (""), or off with OffWhenUnset; an IP literal, or
// <IP literal>:<port> with b's port, is that address. Anything else, a host name included, is refused naming the
// variable, never its value.
func BindHost(getenv func(string) string, b Bind) (host string, off bool, err error) {
	v := getenv(b.Env)
	if v == "" {
		return "", b.OffWhenUnset, nil
	}
	if ip, err := netip.ParseAddr(v); err == nil {
		return ip.String(), false, nil
	}
	if h, p, err := net.SplitHostPort(v); err == nil && p == strconv.Itoa(b.Port) {
		if ip, err := netip.ParseAddr(h); err == nil {
			return ip.String(), false, nil
		}
	}
	return "", false, fmt.Errorf("config: %s must be an IP address, optionally with :%d", b.Env, b.Port)
}

// BindAddr is the address a kit listener on port listens on: host:port from env's variable as BindHost reads it, the
// host empty (all interfaces) while the variable is unset or empty.
func BindAddr(getenv func(string) string, env string, port int) (string, error) {
	host, _, err := BindHost(getenv, Bind{Env: env, Port: port})
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// Task is a tenant's background work, started before any listener; Run's context ends at shutdown.
// Run returning before shutdown, nil included, or panicking stops the process.
type Task struct {
	Name string
	Run  func(ctx context.Context) error
}

// Runtime is what Start builds: the kit's servers, the tenant's listeners and tasks, started and stopped together.
type Runtime struct {
	Servers   []*http.Server
	Listeners []Listener
	Tasks     []Task
}

// Deps are what the kit hands a tenant's tasks and listeners.
type Deps struct {
	DB     *store.DB
	Log    *slog.Logger
	Getenv func(string) string
	// Checks are the store check and the tenant's checks, for a listener's own health answer.
	Checks []health.Check
	// ServiceKeys authenticate the tenant's keyed services from SERVICE_KEYS, nil when roles.yaml declares no
	// service_classes. A tenant listener calls ServiceKeys.Authenticate and then Authorizer.Allow with the principal;
	// no Connect listener accepts a service key.
	ServiceKeys *rpc.ServiceKeys
	// Authorizer is the kit's: a keyed service holds its class's permissions.
	Authorizer acl.Authorizer
}

// Spec is what a service plugs into Run.
type Spec struct {
	// Args are the command-line arguments without the program name, for example os.Args[1:].
	Args []string
	// Stdout receives the JSON logs; nil means os.Stdout.
	Stdout io.Writer
	// Serve builds the servers to run; Run starts them, over TLS when TLSConfig is set, and shuts them down.
	Serve func(ctx context.Context, log *slog.Logger) ([]*http.Server, error)
	// Start is Serve with the tenant's listeners too; set at most one of Serve and Start.
	Start   func(ctx context.Context, log *slog.Logger) (Runtime, error)
	Admin   func(ctx context.Context, args []string) error
	Migrate func(ctx context.Context) error
	// MigrateArgs runs migrate given flags from MigrateFlags; while nil, migrate with any argument is refused.
	MigrateArgs func(ctx context.Context, args []string) error
}

// MigrateFlags are the flags migrate accepts; any other argument is refused before MigrateArgs runs.
var MigrateFlags = []string{"--import-status", "--import-check", "--import"}

// MigrateDirectoryFlag adds the directory pre-flight to --import-check, and goes with it only, as the pair
// --import-check --directory (spec 2026-12-09 §7.2, OQ-21): alone, it is refused, never run as a flag of its own.
const MigrateDirectoryFlag = "--directory"

// Run dispatches the subcommand in spec.Args (serve, admin or migrate) and returns when it is
// done, or for serve, once ctx ends or SIGINT or SIGTERM arrives and the servers have stopped.
func Run(ctx context.Context, spec Spec) error {
	out := spec.Stdout
	if out == nil {
		out = os.Stdout
	}
	log := slog.New(slog.NewJSONHandler(out, nil))
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if spec.Serve != nil && spec.Start != nil {
		return errors.New("app: Spec sets both Serve and Start; set one")
	}
	if len(spec.Args) == 0 {
		return errors.New("usage: serve | admin <verb> | migrate")
	}
	var err error
	switch cmd := spec.Args[0]; {
	case cmd == "serve" && spec.Start != nil:
		err = serve(ctx, log, spec.Start)
	case cmd == "serve" && spec.Serve != nil:
		err = serve(ctx, log, func(ctx context.Context, log *slog.Logger) (Runtime, error) {
			servers, err := spec.Serve(ctx, log)
			return Runtime{Servers: servers}, err
		})
	case cmd == "admin" && spec.Admin != nil:
		err = spec.Admin(ctx, spec.Args[1:])
	case cmd == "migrate" && len(spec.Args) > 1:
		err = migrateArgs(ctx, spec.MigrateArgs, spec.Args[1:])
	case cmd == "migrate" && spec.Migrate != nil:
		err = spec.Migrate(ctx)
	default:
		return fmt.Errorf("unknown or unavailable subcommand %q; usage: serve | admin <verb> | migrate", cmd)
	}
	if err != nil {
		// The error is returned, never logged: it may embed a DSN or token.
		log.Error("exit: command failed", slog.String("command", spec.Args[0]))
		return err
	}
	log.Info("exit", slog.String("command", spec.Args[0]))
	return nil
}

// migrateArgs refuses arguments outside MigrateFlags and the pair --import-check --directory, or any argument without a
// handler, before running anything.
func migrateArgs(ctx context.Context, handler func(context.Context, []string) error, args []string) error {
	pair := slices.Equal(args, []string{"--import-check", MigrateDirectoryFlag})
	for _, a := range args {
		if a == MigrateDirectoryFlag && !pair {
			return fmt.Errorf("migrate: %s goes only with --import-check, as migrate --import-check %s", a, a)
		}
		if !slices.Contains(MigrateFlags, a) && a != MigrateDirectoryFlag {
			return fmt.Errorf("migrate: unknown argument %q; the flags are %v", a, MigrateFlags)
		}
	}
	if handler == nil {
		return fmt.Errorf("migrate: this service takes no flags, so %v is refused rather than ignored", args)
	}
	return handler(ctx, args)
}

func serve(ctx context.Context, log *slog.Logger, start func(context.Context, *slog.Logger) (Runtime, error)) error {
	rt, err := start(ctx, log)
	if err != nil {
		return err
	}
	if err := errors.Join(checkListeners(rt.Listeners), checkTasks(rt.Tasks)); err != nil {
		return err
	}
	servers := slices.Clone(rt.Servers)
	var funcs []Listener
	names := map[*http.Server]string{}
	for _, l := range rt.Listeners {
		switch {
		case l.Off:
			log.Info("listener off: "+l.Name, slog.String("listener", l.Name))
			continue
		case l.Handler == nil:
			funcs = append(funcs, l)
			continue
		}
		s := &http.Server{Addr: net.JoinHostPort(l.Host, strconv.Itoa(l.Port)), Handler: l.Handler, ReadHeaderTimeout: readHeaderTimeout}
		servers = append(servers, s)
		names[s] = l.Name
	}
	listening := func(ln net.Listener, name string) {
		if name == "" {
			log.Info("listening", slog.String("addr", ln.Addr().String()))
			return
		}
		log.Info("listening", slog.String("addr", ln.Addr().String()), slog.String("listener", name))
	}

	// Tasks and serve funcs run under fctx, which shutdown cancels; until then any return stops serve, nil included.
	fctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sh := &shutdownState{servers: servers, cancel: cancel, running: map[string]net.Listener{}}
	failed := make(chan error, len(servers)+len(funcs)+len(rt.Tasks))
	for _, t := range rt.Tasks {
		sh.start("task "+t.Name, nil)
		go func() {
			err := runTask(fctx, t)
			switch {
			case fctx.Err() == nil && err != nil:
				failed <- fmt.Errorf("task %s: %w", t.Name, err)
			case fctx.Err() == nil:
				failed <- fmt.Errorf("task %s returned before shutdown", t.Name)
			case err != nil && !errors.Is(err, context.Canceled):
				sh.fail(fmt.Errorf("task %s: %w", t.Name, err))
			}
			sh.stop("task " + t.Name)
		}()
	}
	for _, s := range servers {
		ln, err := net.Listen("tcp", s.Addr)
		if err != nil {
			return errors.Join(fmt.Errorf("listen on %s: %w", s.Addr, err), sh.shutdown())
		}
		listening(ln, names[s])
		go func() {
			serve := s.Serve
			if s.TLSConfig != nil {
				serve = func(ln net.Listener) error { return s.ServeTLS(ln, "", "") }
			}
			if err := serve(ln); !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
		}()
	}
	for _, l := range funcs {
		addr := net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return errors.Join(fmt.Errorf("listen on %s for listener %s: %w", addr, l.Name, err), sh.shutdown())
		}
		listening(ln, l.Name)
		sh.start("listener "+l.Name, ln)
		go func() {
			err := l.Serve(fctx, ln)
			_ = ln.Close()
			switch {
			case fctx.Err() == nil && err != nil:
				failed <- fmt.Errorf("listener %s: %w", l.Name, err)
			case fctx.Err() == nil:
				failed <- fmt.Errorf("listener %s returned before shutdown", l.Name)
			case err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, net.ErrClosed):
				sh.fail(fmt.Errorf("listener %s: %w", l.Name, err))
			}
			sh.stop("listener " + l.Name)
		}()
	}
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	return errors.Join(err, sh.shutdown())
}

// checkListeners refuses a tenant listener without a name, with a name used twice, or without exactly one of
// Handler and Serve.
func checkListeners(ls []Listener) error {
	var errs []error
	seen := map[string]bool{}
	for _, l := range ls {
		switch {
		case l.Name == "":
			errs = append(errs, fmt.Errorf("a listener on port %d has no name", l.Port))
		case seen[l.Name]:
			errs = append(errs, fmt.Errorf("listener %s is returned twice", l.Name))
		case (l.Handler == nil) == (l.Serve == nil):
			errs = append(errs, fmt.Errorf("listener %s must set exactly one of Handler and Serve", l.Name))
		}
		seen[l.Name] = true
	}
	return errors.Join(errs...)
}

// runTask runs t, recovering a panic into an error.
func runTask(ctx context.Context, t Task) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
		}
	}()
	return t.Run(ctx)
}

// checkTasks refuses a task without a name or Run, or with a name used twice.
func checkTasks(ts []Task) error {
	var errs []error
	seen := map[string]bool{}
	for _, t := range ts {
		switch {
		case t.Name == "":
			errs = append(errs, errors.New("a task has no name"))
		case seen[t.Name]:
			errs = append(errs, fmt.Errorf("task %s is returned twice", t.Name))
		case t.Run == nil:
			errs = append(errs, fmt.Errorf("task %s has no Run", t.Name))
		}
		seen[t.Name] = true
	}
	return errors.Join(errs...)
}

// shutdownState stops the servers, tasks and serve funcs that serve started, within one shutdownTimeout.
type shutdownState struct {
	servers []*http.Server
	cancel  context.CancelFunc

	mu      sync.Mutex
	running map[string]net.Listener // "task <name>" (nil) or "listener <name>" not yet returned
	errs    []error                 // their errors once shutdown began
	stopped chan struct{}           // closed when running empties during shutdown
}

func (s *shutdownState) start(name string, ln net.Listener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running[name] = ln
}

func (s *shutdownState) stop(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, name)
	if len(s.running) == 0 && s.stopped != nil {
		close(s.stopped)
		s.stopped = nil
	}
}

func (s *shutdownState) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errs = append(s.errs, err)
}

func (s *shutdownState) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	s.cancel()
	s.mu.Lock()
	stopped := make(chan struct{})
	if len(s.running) == 0 {
		close(stopped)
	} else {
		s.stopped = stopped
	}
	for _, ln := range s.running {
		if ln != nil {
			_ = ln.Close()
		}
	}
	s.mu.Unlock()

	var errs []error
	for _, srv := range s.servers {
		if err := srv.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		s.mu.Lock()
		for _, name := range slices.Sorted(maps.Keys(s.running)) {
			errs = append(errs, fmt.Errorf("%s did not stop within %s", name, shutdownTimeout))
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(append(errs, s.errs...)...)
}
