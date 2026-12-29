package rpc_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc"
	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

const (
	replayKey   = "k3y-0123456789abcdefghij" // 24 characters
	updateProc  = refv1connect.ReportServiceUpdateReportProcedure
	replayedHdr = "x-replayed"
)

// sessionAuth is headerAuth whose users are signed in with a session when x-test-session is set.
type sessionAuth struct{}

func (sessionAuth) Authenticate(ctx context.Context, h http.Header) (principal.Principal, bool, error) {
	p, ok, err := headerAuth{}.Authenticate(ctx, h)
	p.Session = p.Kind == principal.User && h.Get("x-test-session") != ""
	return p, ok, err
}

type replayEnv struct {
	client refv1connect.ReportServiceClient
	svc    *refsvc.Server
	db     *store.DB
	logs   *syncBuffer
	mu     sync.Mutex
	now    time.Time
}

func (e *replayEnv) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *replayEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

type replayConfig struct {
	noReplay bool // the chain has no WithReplay
	memory   bool // the reference server keeps its reports in memory and never calls ReplayTx
	prune    func(ctx context.Context, db *store.DB, cutoff int64) error
	// handler replaces the reference server as the service; it is given the database.
	handler func(db *store.DB) refv1connect.ReportServiceHandler
	methods map[string]rpc.MethodAccess // replaces refv1.Methods
}

// eachDriver runs f on a new, migrated database of each driver.
func eachDriver(t *testing.T, f func(t *testing.T, driver string)) {
	for _, driver := range kittest.Drivers {
		t.Run(driver, func(t *testing.T) { f(t, driver) })
	}
}

func newReplayEnv(t *testing.T, driver string, cfg replayConfig) *replayEnv {
	t.Helper()
	db := storetest.Open(t, driver)
	kittest.Migrate(t, db)
	e := &replayEnv{db: db, logs: &syncBuffer{}, now: time.Unix(1_800_000_000, 0)}
	// idempotency_keys.user_id references users: the principals the tests sign in as exist.
	if _, err := db.Writer().ExecContext(context.Background(), `INSERT INTO users (id, username, created_at)
		VALUES ('u1', 'u1', 1), ('u2', 'u2', 1)`); err != nil {
		t.Fatal(err)
	}
	if cfg.memory {
		e.svc = refsvc.NewServer()
	} else {
		svc, err := refsvc.NewStoreServer(context.Background(), db)
		if err != nil {
			t.Fatal(err)
		}
		e.svc = svc
	}
	authz := &roleAuthz{roles: map[string][]string{
		"reader": {refv1.PermReportRead},
		"editor": {refv1.PermReportRead, refv1.PermReportWrite},
	}}
	opts := []rpc.Option{rpc.WithLogger(slog.New(slog.NewJSONHandler(e.logs, nil))), rpc.WithReplayClock(e.clock)}
	if !cfg.noReplay {
		opts = append(opts, rpc.WithReplay(db))
	}
	if cfg.prune != nil {
		opts = append(opts, rpc.WithReplayPrune(cfg.prune))
	}
	var svc refv1connect.ReportServiceHandler = e.svc
	if cfg.handler != nil {
		svc = cfg.handler(db)
	}
	mux := http.NewServeMux()
	methods := refv1.Methods
	if cfg.methods != nil {
		methods = cfg.methods
	}
	mux.Handle(refv1connect.NewReportServiceHandler(svc, rpc.NewHandler(methods, []rpc.Authenticator{sessionAuth{}}, authz, opts...)))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	e.client = refv1connect.NewReportServiceClient(ts.Client(), ts.URL)
	return e
}

// keyed is an UpdateReport by a session user holding editor, with key as its Idempotency-Key unless key is empty.
func keyed(user, key, reportID, title string) *connect.Request[refv1.UpdateReportRequest] {
	req := withHeaders(&refv1.UpdateReportRequest{ReportId: reportID, Title: title},
		"x-test-user", user, "x-test-roles", "editor", "x-test-session", "1")
	if key != "" {
		req.Header().Set("Idempotency-Key", key)
	}
	return req
}

func (e *replayEnv) update(t *testing.T, req *connect.Request[refv1.UpdateReportRequest]) (*connect.Response[refv1.UpdateReportResponse], error) {
	t.Helper()
	return e.client.UpdateReport(context.Background(), req)
}

func (e *replayEnv) title(t *testing.T, id string) string {
	t.Helper()
	var title string
	if err := e.db.Reader().QueryRowContext(context.Background(), `SELECT title FROM ref_reports WHERE id = $1`, id).Scan(&title); err != nil {
		t.Fatal(err)
	}
	return title
}

func (e *replayEnv) keyRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.db.Reader().QueryRowContext(context.Background(), `SELECT count(*) FROM idempotency_keys`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *replayEnv) runs() int { return e.svc.Calls(updateProc) }

// onlyErrorLine asserts the log holds exactly one ERROR line, the call's, naming the procedure and cause.
func (e *replayEnv) onlyErrorLine(t *testing.T, cause string) {
	t.Helper()
	var errs []map[string]any
	for _, l := range logLines(t, e.logs) {
		if l["level"] == "ERROR" {
			errs = append(errs, l)
		}
	}
	if len(errs) != 1 || errs[0]["msg"] != "rpc" || errs[0]["procedure"] != updateProc || errs[0]["cause"] != cause {
		t.Fatalf("ERROR lines %v, want one call line with procedure %s and cause %s", errs, updateProc, cause)
	}
}

// lastLine is the last log line whose msg is msg.
func (e *replayEnv) lastLine(t *testing.T, msg string) map[string]any {
	t.Helper()
	lines := logLines(t, e.logs)
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i]["msg"] == msg {
			return lines[i]
		}
	}
	t.Fatalf("no %q log line:\n%s", msg, e.logs)
	return nil
}

func TestReplayFirstCallStoresAndReturns(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		res, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Msg.GetReport().GetTitle() != "first" || e.title(t, "r1") != "first" || e.runs() != 1 {
			t.Fatalf("response %v, stored title %q, runs %d", res.Msg, e.title(t, "r1"), e.runs())
		}
		var userID, method string
		var response []byte
		var createdAt int64
		if err := e.db.Reader().QueryRowContext(context.Background(), `SELECT user_id, method, response, created_at
			FROM idempotency_keys WHERE key = $1`, replayKey).Scan(&userID, &method, &response, &createdAt); err != nil {
			t.Fatal(err)
		}
		stored := &refv1.UpdateReportResponse{}
		if err := proto.Unmarshal(response, stored); err != nil {
			t.Fatal(err)
		}
		if userID != "u1" || method != updateProc || !proto.Equal(stored, res.Msg) || createdAt != e.clock().Unix() {
			t.Fatalf("row (%s, %s, %v, %d)", userID, method, stored, createdAt)
		}
		if line := e.lastLine(t, "rpc"); line["replayed"] != false || line["code"] != "ok" {
			t.Fatalf("log line %v, want replayed false", line)
		}
	})
}

func TestReplaySameKeyReturnsFirstAnswerWithoutRunning(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		first, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
		if err != nil {
			t.Fatal(err)
		}
		// An unkeyed write moves the title on: a replay returns the stored answer, not a new one.
		if _, err := e.update(t, keyed("u1", "", "r1", "moved")); err != nil {
			t.Fatal(err)
		}
		again, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(first.Msg, again.Msg) || again.Msg.GetReport().GetTitle() != "first" {
			t.Fatalf("replay answered %v, first answer %v", again.Msg, first.Msg)
		}
		if e.runs() != 2 || e.title(t, "r1") != "moved" {
			t.Fatalf("runs %d (want 2: the first call and the unkeyed one), title %q", e.runs(), e.title(t, "r1"))
		}
		if line := e.lastLine(t, "rpc"); line["replayed"] != true || line["code"] != "ok" {
			t.Fatalf("log line %v, want replayed true", line)
		}
	})
}

func TestReplayHitSetsXReplayedHeader(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		first, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := first.Header()[http.CanonicalHeaderKey(replayedHdr)]; ok {
			t.Fatalf("first call carries %s: %q", replayedHdr, v)
		}
		again, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
		if err != nil {
			t.Fatal(err)
		}
		if got := again.Header().Get(replayedHdr); got != "true" {
			t.Fatalf("replay's %s = %q, want true", replayedHdr, got)
		}
	})
}

func TestReplaySameKeyOtherBodyRefused(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		if _, err := e.update(t, keyed("u1", replayKey, "r1", "first")); err != nil {
			t.Fatal(err)
		}
		_, err := e.update(t, keyed("u1", replayKey, "r1", "second"))
		wantCode(t, err, connect.CodeFailedPrecondition)
		if !strings.Contains(err.Error(), "idempotency_key_reused") {
			t.Fatalf("err %v, want idempotency_key_reused", err)
		}
		// The same key recorded for another method is refused too.
		const other = "k3y-other-method-000000"
		if _, err := e.db.Writer().ExecContext(context.Background(), `INSERT INTO idempotency_keys
			(user_id, key, method, request_hash, response, created_at) VALUES ('u1', $1, '/ref.v1.Other/Write', $2, $3, $4)`,
			other, []byte{1}, []byte{}, e.clock().Unix()); err != nil {
			t.Fatal(err)
		}
		_, err = e.update(t, keyed("u1", other, "r1", "first"))
		wantCode(t, err, connect.CodeFailedPrecondition)
		if e.runs() != 1 || e.title(t, "r1") != "first" {
			t.Fatalf("runs %d, title %q after two refusals", e.runs(), e.title(t, "r1"))
		}
	})
}

func TestReplayKeyIsPerUser(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		if _, err := e.update(t, keyed("u1", replayKey, "r1", "from u1")); err != nil {
			t.Fatal(err)
		}
		res, err := e.update(t, keyed("u2", replayKey, "r2", "from u2"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Header().Get(replayedHdr) != "" || e.runs() != 2 || e.title(t, "r2") != "from u2" || e.keyRows(t) != 2 {
			t.Fatalf("u2's call: replayed %q, runs %d, title %q, rows %d", res.Header().Get(replayedHdr), e.runs(), e.title(t, "r2"), e.keyRows(t))
		}
	})
}

func TestReplayRefusedCallStoresNothing(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		_, err := e.update(t, keyed("u1", replayKey, "missing", "first"))
		wantCode(t, err, connect.CodeNotFound)
		if e.keyRows(t) != 0 {
			t.Fatalf("a refused call left %d key rows", e.keyRows(t))
		}
		if _, err := e.update(t, keyed("u1", replayKey, "r1", "first")); err != nil {
			t.Fatalf("the same key after a refusal: %v", err)
		}
		if e.runs() != 2 || e.title(t, "r1") != "first" || e.keyRows(t) != 1 {
			t.Fatalf("runs %d, title %q, rows %d", e.runs(), e.title(t, "r1"), e.keyRows(t))
		}
	})
}

// TestReplayRace: a second call with a new key, made while the first is inside its transaction, never applies twice.
// On PostgreSQL it waits on the first's key row and answers aborted; on SQLite it waits for the writer and replays.
func TestReplayRace(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		entered, release := e.svc.HoldNextUpdate()
		defer release()
		type result struct {
			res *connect.Response[refv1.UpdateReportResponse]
			err error
		}
		first, second := make(chan result, 1), make(chan result, 1)
		go func() {
			res, err := e.client.UpdateReport(context.Background(), keyed("u1", replayKey, "r1", "raced"))
			first <- result{res, err}
		}()
		<-entered
		go func() {
			res, err := e.client.UpdateReport(context.Background(), keyed("u1", replayKey, "r1", "raced"))
			second <- result{res, err}
		}()
		if driver == "postgres" {
			waitForLockWait(t, e.db)
		} else {
			time.Sleep(100 * time.Millisecond)
		}
		release()
		a, b := <-first, <-second
		if a.err != nil {
			t.Fatalf("first call: %v", a.err)
		}
		switch {
		case b.err == nil:
			if driver == "postgres" {
				t.Fatal("postgres: the second call succeeded while the first held the key; want aborted")
			}
			if b.res.Header().Get(replayedHdr) != "true" {
				t.Fatal("the second call succeeded without replaying")
			}
		case connect.CodeOf(b.err) == connect.CodeAborted:
			retry, err := e.update(t, keyed("u1", replayKey, "r1", "raced"))
			if err != nil || retry.Header().Get(replayedHdr) != "true" || !proto.Equal(retry.Msg, a.res.Msg) {
				t.Fatalf("retry after aborted: %v, replayed %q", err, retry.Header().Get(replayedHdr))
			}
		default:
			t.Fatalf("second call: %v, want success or aborted", b.err)
		}
		if e.runs() != 1 || e.keyRows(t) != 1 || e.title(t, "r1") != "raced" {
			t.Fatalf("runs %d, rows %d, title %q", e.runs(), e.keyRows(t), e.title(t, "r1"))
		}
	})
}

// waitForLockWait returns once a session on db's database waits on a lock.
func waitForLockWait(t *testing.T, db *store.DB) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		if err := db.Reader().QueryRowContext(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the second call never waited on the first's key row")
}

func TestReplayHandlerWithoutReplayTxIsInternal(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{memory: true})
		_, err := e.update(t, keyed("u1", replayKey, "r1", "x"))
		wantCode(t, err, connect.CodeInternal)
		e.onlyErrorLine(t, "replay_tx_not_used")
		// Without a key the same handler is an ordinary call.
		if _, err := e.update(t, keyed("u1", "", "r1", "x")); err != nil {
			t.Fatal(err)
		}
	})
}

// twoTx answers UpdateReport from two ReplayTx calls: the first retitles the report, the second retitles r2.
type twoTx struct {
	refv1connect.UnimplementedReportServiceHandler
}

func (twoTx) UpdateReport(ctx context.Context, req *connect.Request[refv1.UpdateReportRequest]) (*connect.Response[refv1.UpdateReportResponse], error) {
	retitle := func(id string) func(tx *sql.Tx) (*refv1.UpdateReportResponse, error) {
		return func(tx *sql.Tx) (*refv1.UpdateReportResponse, error) {
			_, err := tx.ExecContext(ctx, `UPDATE ref_reports SET title = $1 WHERE id = $2`, req.Msg.GetTitle(), id)
			return &refv1.UpdateReportResponse{Report: &refv1.Report{Id: id, Title: req.Msg.GetTitle()}}, err
		}
	}
	if _, err := rpc.ReplayTx(ctx, retitle(req.Msg.GetReportId())); err != nil {
		return nil, err
	}
	res, err := rpc.ReplayTx(ctx, retitle("r2"))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func TestReplaySecondReplayTxInAKeyedCallIsInternal(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{handler: func(*store.DB) refv1connect.ReportServiceHandler { return twoTx{} }})
		_, err := e.update(t, keyed("u1", replayKey, "r1", "x"))
		wantCode(t, err, connect.CodeInternal)
		e.onlyErrorLine(t, "replay_tx_used_twice")
		// The repeat is as loud: it must not answer the first transaction's stored response as a success.
		_, err = e.update(t, keyed("u1", replayKey, "r1", "x"))
		wantCode(t, err, connect.CodeInternal)
		if got := e.title(t, "r2"); got != "Report r2" {
			t.Fatalf("r2 is titled %q: the second transaction ran under a key", got)
		}
		// Without a key both are plain transactions.
		if _, err := e.update(t, keyed("u1", "", "r1", "y")); err != nil {
			t.Fatal(err)
		}
		if e.title(t, "r1") != "y" || e.title(t, "r2") != "y" {
			t.Fatalf("unkeyed: r1 %q, r2 %q, want both y", e.title(t, "r1"), e.title(t, "r2"))
		}
	})
}

func TestReplayTxWithoutWithReplayIsInternal(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{noReplay: true})
		_, err := e.update(t, keyed("u1", "", "r1", "x"))
		wantCode(t, err, connect.CodeInternal)
		if !strings.Contains(err.Error(), "WithReplay") || e.title(t, "r1") != "Report r1" {
			t.Fatalf("err %v, title %q", err, e.title(t, "r1"))
		}
	})
}

func TestReplayOversizedResponseIsInternalAndRolledBack(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		_, err := e.update(t, keyed("u1", replayKey, "r1", strings.Repeat("x", 64<<10)))
		wantCode(t, err, connect.CodeInternal)
		if e.title(t, "r1") != "Report r1" || e.keyRows(t) != 0 {
			t.Fatalf("title %.20q, rows %d after an oversized answer", e.title(t, "r1"), e.keyRows(t))
		}
		e.onlyErrorLine(t, "replay_response_too_large")
		// Unkeyed, the same answer is not stored and goes through.
		if _, err := e.update(t, keyed("u1", "", "r1", strings.Repeat("x", 64<<10))); err != nil {
			t.Fatal(err)
		}
	})
}

func TestReplayHeaderRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  replayConfig
		call func(e *replayEnv) error
	}{
		{"unmarked method", replayConfig{}, func(e *replayEnv) error {
			req := withHeaders(&refv1.GetCallerRequest{}, "x-test-user", "u1", "x-test-session", "1", "Idempotency-Key", replayKey)
			_, err := e.client.GetCaller(context.Background(), req)
			return err
		}},
		{"access-token principal", replayConfig{}, func(e *replayEnv) error {
			req := keyed("u1", replayKey, "r1", "x")
			req.Header().Del("x-test-session")
			_, err := e.client.UpdateReport(context.Background(), req)
			return err
		}},
		{"service principal", replayConfig{}, func(e *replayEnv) error {
			req := withHeaders(&refv1.UpdateReportRequest{ReportId: "r1", Title: "x"},
				"x-test-service", "billing", "x-test-roles", "editor", "Idempotency-Key", replayKey)
			_, err := e.client.UpdateReport(context.Background(), req)
			return err
		}},
		{"key of 21 characters", replayConfig{}, func(e *replayEnv) error {
			_, err := e.client.UpdateReport(context.Background(), keyed("u1", strings.Repeat("a", 21), "r1", "x"))
			return err
		}},
		{"key with +", replayConfig{}, func(e *replayEnv) error {
			_, err := e.client.UpdateReport(context.Background(), keyed("u1", "k3y+0123456789abcdefghij", "r1", "x"))
			return err
		}},
		{"chain without WithReplay", replayConfig{noReplay: true}, func(e *replayEnv) error {
			_, err := e.client.UpdateReport(context.Background(), keyed("u1", replayKey, "r1", "x"))
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachDriver(t, func(t *testing.T, driver string) {
				e := newReplayEnv(t, driver, tc.cfg)
				err := tc.call(e)
				wantCode(t, err, connect.CodeInvalidArgument)
				if !strings.Contains(err.Error(), "idempotency_key_not_supported") {
					t.Fatalf("err %v", err)
				}
				if e.runs() != 0 || e.svc.Calls(refv1connect.ReportServiceGetCallerProcedure) != 0 || e.keyRows(t) != 0 {
					t.Fatalf("a refused call reached the handler or stored a row")
				}
			})
		})
	}
}

// ownKeyServer is the reference server whose GetCaller records the Idempotency-Key values it was given and answers
// from inside rpc.ReplayTx.
type ownKeyServer struct {
	refv1connect.ReportServiceHandler
	mu   sync.Mutex
	seen [][]string
}

func (s *ownKeyServer) GetCaller(ctx context.Context, req *connect.Request[refv1.GetCallerRequest]) (*connect.Response[refv1.GetCallerResponse], error) {
	s.mu.Lock()
	s.seen = append(s.seen, req.Header().Values("Idempotency-Key"))
	s.mu.Unlock()
	res, err := rpc.ReplayTx(ctx, func(*sql.Tx) (*refv1.GetCallerResponse, error) {
		return &refv1.GetCallerResponse{Username: principal.FromContext(ctx).Username}, nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func TestOwnIdempotencyKeyPassesThrough(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		methods := maps.Clone(refv1.Methods)
		getCaller := methods[refv1connect.ReportServiceGetCallerProcedure]
		getCaller.OwnIdempotencyKey = true
		methods[refv1connect.ReportServiceGetCallerProcedure] = getCaller
		own := &ownKeyServer{}
		e := newReplayEnv(t, driver, replayConfig{methods: methods,
			handler: func(*store.DB) refv1connect.ReportServiceHandler { return own }})
		own.ReportServiceHandler = e.svc

		// Sent as is, whatever its form or the principal: the same key twice runs twice, and no row is kept.
		for _, tc := range []struct{ key, session string }{
			{replayKey, "1"}, {replayKey, "1"}, {"probe 1+2", "1"}, {replayKey, ""},
		} {
			req := withHeaders(&refv1.GetCallerRequest{}, "x-test-user", "u1", "x-test-session", tc.session, "Idempotency-Key", tc.key)
			res, err := e.client.GetCaller(context.Background(), req)
			if err != nil {
				t.Fatalf("key %q, session %q: %v", tc.key, tc.session, err)
			}
			if res.Msg.GetUsername() != "u1" || res.Header().Get(replayedHdr) != "" {
				t.Fatalf("key %q: response %v, x-replayed %q", tc.key, res.Msg, res.Header().Get(replayedHdr))
			}
			if _, ok := e.lastLine(t, "rpc")["replayed"]; ok {
				t.Fatal("a pass-through key's log line carries replayed")
			}
		}
		own.mu.Lock()
		seen := own.seen
		own.mu.Unlock()
		want := [][]string{{replayKey}, {replayKey}, {"probe 1+2"}, {replayKey}}
		if !slices.EqualFunc(seen, want, slices.Equal[[]string]) || e.keyRows(t) != 0 {
			t.Fatalf("the handler saw %q, want %q; rows %d", seen, want, e.keyRows(t))
		}

		// Elsewhere the header is refused as before.
		req := withHeaders(&refv1.ListReportsRequest{Limit: 10}, "x-test-user", "u1", "x-test-roles", "editor", "x-test-session", "1",
			"Idempotency-Key", replayKey)
		_, err := e.client.ListReports(context.Background(), req)
		wantCode(t, err, connect.CodeInvalidArgument)
		if !strings.Contains(err.Error(), "idempotency_key_not_supported") {
			t.Fatalf("an unmarked method: %v", err)
		}

		// And a replay method still replays.
		for i := range 2 {
			res, err := e.update(t, keyed("u1", replayKey, "r1", "first"))
			if err != nil {
				t.Fatal(err)
			}
			if replayed := res.Header().Get(replayedHdr) == "true"; replayed != (i == 1) {
				t.Fatalf("update %d: x-replayed %t", i, replayed)
			}
		}
		if e.runs() != 1 || e.keyRows(t) != 1 {
			t.Fatalf("replay method: runs %d, rows %d", e.runs(), e.keyRows(t))
		}
	})
}

func TestReplayNoHeaderIsPlainTransaction(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		for _, title := range []string{"one", "two"} {
			res, err := e.update(t, keyed("u1", "", "r1", title))
			if err != nil {
				t.Fatal(err)
			}
			if res.Header().Get(replayedHdr) != "" {
				t.Fatal("an unkeyed call says it replayed")
			}
		}
		if e.runs() != 2 || e.title(t, "r1") != "two" || e.keyRows(t) != 0 {
			t.Fatalf("runs %d, title %q, rows %d", e.runs(), e.title(t, "r1"), e.keyRows(t))
		}
		if _, ok := e.lastLine(t, "rpc")["replayed"]; ok {
			t.Fatal("an unkeyed call's log line carries replayed")
		}
		// A refused unkeyed call rolls back.
		_, err := e.update(t, keyed("u1", "", "missing", "three"))
		wantCode(t, err, connect.CodeNotFound)
	})
}

func TestReplayPrunesRowsOlderThan90Days(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		keys := []string{"k3y-old-0000000000000000", "k3y-mid-0000000000000000", "k3y-new-0000000000000000"}
		has := func(key string) bool {
			var n int
			if err := e.db.Reader().QueryRowContext(context.Background(), `SELECT count(*) FROM idempotency_keys WHERE key = $1`, key).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n == 1
		}
		if _, err := e.update(t, keyed("u1", keys[0], "r1", "a")); err != nil {
			t.Fatal(err)
		}
		e.advance(90 * 24 * time.Hour)
		if _, err := e.update(t, keyed("u1", keys[1], "r1", "b")); err != nil {
			t.Fatal(err)
		}
		if !has(keys[0]) {
			t.Fatal("a row exactly 90 days old was pruned")
		}
		e.advance(time.Second)
		if _, err := e.update(t, keyed("u1", keys[2], "r1", "c")); err != nil {
			t.Fatal(err)
		}
		if has(keys[0]) || !has(keys[1]) || !has(keys[2]) {
			t.Fatalf("after 90 days and a second: old %v, mid %v, new %v", has(keys[0]), has(keys[1]), has(keys[2]))
		}
		// A pruned key is new again.
		before := e.runs()
		if res, err := e.update(t, keyed("u1", keys[0], "r1", "a")); err != nil || res.Header().Get(replayedHdr) != "" || e.runs() != before+1 {
			t.Fatalf("a pruned key: %v, runs %d → %d", err, before, e.runs())
		}
	})
}

// waitBehindHeld starts an UpdateReport that holds its transaction open, then a second call with the same key, built by
// second, and returns once that one waits behind the first (PostgreSQL: on the key row; SQLite: for the writer).
func waitBehindHeld(t *testing.T, e *replayEnv, driver string, second func() (context.Context, *connect.Request[refv1.UpdateReportRequest])) (waited, first chan error, release func()) {
	t.Helper()
	entered, release := e.svc.HoldNextUpdate()
	t.Cleanup(release)
	first, waited = make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := e.client.UpdateReport(context.Background(), keyed("u1", replayKey, "r1", "held"))
		first <- err
	}()
	<-entered
	ctx, req := second()
	waits := e.db.Writer().Stats().WaitCount
	go func() {
		_, err := e.client.UpdateReport(ctx, req)
		waited <- err
	}()
	if driver == "postgres" {
		waitForLockWait(t, e.db)
		return waited, first, release
	}
	for deadline := time.Now().Add(10 * time.Second); e.db.Writer().Stats().WaitCount == waits; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the second call never waited for the writer")
		}
	}
	return waited, first, release
}

// endedWaiting asserts the waiting call is the only one logged so far, on one line that is no ERROR and carries code,
// then that the key is still usable: once the first call ends, a retry replays its answer and nothing ran twice.
func endedWaiting(t *testing.T, e *replayEnv, code string, first chan error, release func()) {
	t.Helper()
	var lines []map[string]any
	for deadline := time.Now().Add(5 * time.Second); len(lines) == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		lines = logLines(t, e.logs)
	}
	if len(lines) != 1 || lines[0]["code"] != code || lines[0]["level"] != "INFO" {
		t.Fatalf("the waiting call's log, want one INFO line with code %s:\n%s", code, e.logs)
	}
	release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	res, err := e.update(t, keyed("u1", replayKey, "r1", "held"))
	if err != nil || res.Header().Get(replayedHdr) != "true" || e.runs() != 1 {
		t.Fatalf("retry: %v, replayed %q, runs %d", err, res.Header().Get(replayedHdr), e.runs())
	}
}

// TestReplayDeadlineWhileWaitingIsDeadlineExceeded: a call whose deadline passes while it waits for another call's
// transaction answers deadline_exceeded, not internal. Only the server holds the deadline: the client sends the
// protocol's timeout header and has none of its own, so it cannot cancel the request at the same moment.
func TestReplayDeadlineWhileWaitingIsDeadlineExceeded(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		waited, first, release := waitBehindHeld(t, e, driver, func() (context.Context, *connect.Request[refv1.UpdateReportRequest]) {
			req := keyed("u1", replayKey, "r1", "held")
			req.Header().Set("Connect-Timeout-Ms", "500")
			return context.Background(), req
		})
		wantCode(t, <-waited, connect.CodeDeadlineExceeded)
		endedWaiting(t, e, "deadline_exceeded", first, release)
	})
}

// TestReplayCanceledWhileWaitingIsCanceled: a call its client abandons while it waits answers canceled, not internal.
func TestReplayCanceledWhileWaitingIsCanceled(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		waited, first, release := waitBehindHeld(t, e, driver, func() (context.Context, *connect.Request[refv1.UpdateReportRequest]) {
			return ctx, keyed("u1", replayKey, "r1", "held")
		})
		cancel()
		wantCode(t, <-waited, connect.CodeCanceled)
		endedWaiting(t, e, "canceled", first, release)
	})
}

func TestReplayKeysGoWithTheirUser(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		for _, user := range []string{"u1", "u2"} {
			if _, err := e.update(t, keyed(user, replayKey, "r1", "x")); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.db.Writer().ExecContext(context.Background(), `DELETE FROM users WHERE id = 'u1'`); err != nil {
			t.Fatal(err)
		}
		var users []string
		rows, err := e.db.Reader().QueryContext(context.Background(), `SELECT user_id FROM idempotency_keys`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var u string
			if err := rows.Scan(&u); err != nil {
				t.Fatal(err)
			}
			users = append(users, u)
		}
		if len(users) != 1 || users[0] != "u2" {
			t.Fatalf("key rows after deleting u1: %v, want [u2]", users)
		}
	})
}

// TestReplayPanicInCallbackRollsBack: a panic inside fn rolls back and leaves the writer (SQLite's one connection)
// free for the next call.
func TestReplayPanicInCallbackRollsBack(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		e.svc.PanicOn(updateProc)
		_, err := e.update(t, keyed("u1", replayKey, "r1", "panicked"))
		wantCode(t, err, connect.CodeInternal)
		e.svc.PanicOn("")
		if e.keyRows(t) != 0 || e.title(t, "r1") != "Report r1" {
			t.Fatalf("after a panic: rows %d, title %q", e.keyRows(t), e.title(t, "r1"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := e.client.UpdateReport(ctx, keyed("u1", replayKey, "r1", "after")); err != nil {
			t.Fatalf("the call after a panic: %v", err)
		}
		if e.title(t, "r1") != "after" || e.keyRows(t) != 1 {
			t.Fatalf("title %q, rows %d", e.title(t, "r1"), e.keyRows(t))
		}
	})
}

// TestReplayPruneFailureDoesNotFailTheCall: the prune runs after the commit; its failure is one WARN line, never the
// call's answer.
func TestReplayPruneFailureDoesNotFailTheCall(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		failing := func(context.Context, *store.DB, int64) error { return errors.New("simulated deadlock on kept") }
		e := newReplayEnv(t, driver, replayConfig{prune: failing})
		res, err := e.update(t, keyed("u1", replayKey, "r1", "kept"))
		if err != nil {
			t.Fatalf("a failed prune failed the call: %v", err)
		}
		if res.Msg.GetReport().GetTitle() != "kept" || e.title(t, "r1") != "kept" || e.keyRows(t) != 1 {
			t.Fatalf("title %q, rows %d", e.title(t, "r1"), e.keyRows(t))
		}
		var warns []map[string]any
		for _, l := range logLines(t, e.logs) {
			switch l["level"] {
			case "WARN":
				warns = append(warns, l)
			case "ERROR":
				t.Fatalf("an ERROR line: %v", l)
			}
		}
		if len(warns) != 1 || warns[0]["procedure"] != updateProc || warns[0]["cause_error"] != "*errors.errorString" {
			t.Fatalf("WARN lines %v, want one naming the procedure and the kind of failure", warns)
		}
		if line := e.lastLine(t, "rpc"); line["code"] != "ok" || line["cause"] != nil {
			t.Fatalf("the call's line %v", line)
		}
		// The stored answer replays.
		if again, err := e.update(t, keyed("u1", replayKey, "r1", "kept")); err != nil || again.Header().Get(replayedHdr) != "true" {
			t.Fatalf("replay after a failed prune: %v", err)
		}
	})
}

// TestReplayStoreFailureIsLoggedByItsClass: the call's line names the kind of failure, never the error's text.
func TestReplayStoreFailureIsLoggedByItsClass(t *testing.T) {
	eachDriver(t, func(t *testing.T, driver string) {
		e := newReplayEnv(t, driver, replayConfig{})
		if _, err := e.db.Writer().ExecContext(context.Background(), `DROP TABLE idempotency_keys`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.update(t, keyed("u1", replayKey, "r1", "lost")); connect.CodeOf(err) != connect.CodeInternal {
			t.Fatalf("err %v, want internal", err)
		}
		e.onlyErrorLine(t, "replay_store_failed")
		if got, want := e.lastLine(t, "rpc")["cause_error"], kittest.NoTableClass(e.db); got != want {
			t.Fatalf("cause_error %v, want %s", got, want)
		}
	})
}
