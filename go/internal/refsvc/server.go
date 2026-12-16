// Package refsvc is the reference service the kit's own tests call, in memory unless NewStoreServer gives it a store.
package refsvc

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// Server implements ReportService over a fixed set of reports and counts calls per procedure.
type Server struct {
	mu      sync.Mutex
	reports map[string]*refv1.Report
	calls   map[string]int
	panicOn string
	// db, set by NewStoreServer, holds the reports UpdateReport writes, in ref_reports.
	db      *store.DB
	hold    chan struct{}
	entered chan struct{}
}

var _ refv1connect.ReportServiceHandler = (*Server)(nil)

// NewServer returns a server holding reports r1, r2 and r3.
func NewServer() *Server {
	s := &Server{reports: map[string]*refv1.Report{}, calls: map[string]int{}}
	for _, id := range []string{"r1", "r2", "r3"} {
		s.reports[id] = &refv1.Report{Id: id, Title: "Report " + id}
	}
	return s
}

// NewStoreServer is NewServer whose UpdateReport writes reports r1, r2 and r3 in db's table ref_reports, which it
// creates, inside rpc.ReplayTx; its calls count the runs of the transaction's callback.
func NewStoreServer(ctx context.Context, db *store.DB) (*Server, error) {
	s := NewServer()
	s.db = db
	if _, err := db.Writer().ExecContext(ctx, `CREATE TABLE ref_reports (id TEXT PRIMARY KEY, title TEXT NOT NULL)`); err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(s.reports)) {
		if _, err := db.Writer().ExecContext(ctx, `INSERT INTO ref_reports (id, title) VALUES ($1, $2)`, id, s.reports[id].GetTitle()); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// HoldNextUpdate makes the next stored UpdateReport wait inside its transaction, after its write: entered is closed
// once it waits, and release, which may be called more than once, lets it go on.
func (s *Server) HoldNextUpdate() (entered <-chan struct{}, release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hold, s.entered = make(chan struct{}), make(chan struct{})
	hold := s.hold
	var once sync.Once
	return s.entered, func() { once.Do(func() { close(hold) }) }
}

// Calls returns how many times the method behind procedure ran.
func (s *Server) Calls(procedure string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[procedure]
}

// PanicOn makes the method behind procedure panic.
func (s *Server) PanicOn(procedure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicOn = procedure
}

func (s *Server) enter(procedure string) func() {
	s.mu.Lock()
	s.calls[procedure]++
	if s.panicOn == procedure {
		s.mu.Unlock()
		panic("refsvc: panic requested")
	}
	return s.mu.Unlock
}

func (s *Server) ListReports(ctx context.Context, req *connect.Request[refv1.ListReportsRequest]) (*connect.Response[refv1.ListReportsResponse], error) {
	defer s.enter(refv1connect.ReportServiceListReportsProcedure)()
	all, ids := rpc.VisibleFromContext(ctx)
	res := &refv1.ListReportsResponse{}
	for _, id := range slices.Sorted(maps.Keys(s.reports)) {
		r := s.reports[id]
		if (all || slices.Contains(ids, id)) && strings.Contains(r.GetTitle(), req.Msg.GetTitleContains()) {
			res.Reports = append(res.Reports, proto.CloneOf(r))
		}
		if len(res.Reports) == int(req.Msg.GetLimit()) {
			break
		}
	}
	return connect.NewResponse(res), nil
}

func (s *Server) UpdateReport(ctx context.Context, req *connect.Request[refv1.UpdateReportRequest]) (*connect.Response[refv1.UpdateReportResponse], error) {
	if s.db != nil {
		return s.updateStored(ctx, req.Msg)
	}
	defer s.enter(refv1connect.ReportServiceUpdateReportProcedure)()
	r, ok := s.reports[req.Msg.GetReportId()]
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, nil)
	}
	r.Title = req.Msg.GetTitle()
	return connect.NewResponse(&refv1.UpdateReportResponse{Report: proto.CloneOf(r)}), nil
}

func (s *Server) updateStored(ctx context.Context, msg *refv1.UpdateReportRequest) (*connect.Response[refv1.UpdateReportResponse], error) {
	res, err := rpc.ReplayTx(ctx, func(tx *sql.Tx) (*refv1.UpdateReportResponse, error) {
		s.enter(refv1connect.ReportServiceUpdateReportProcedure)()
		r, err := tx.ExecContext(ctx, `UPDATE ref_reports SET title = $1 WHERE id = $2`, msg.GetTitle(), msg.GetReportId())
		if err != nil {
			return nil, err
		}
		if n, err := r.RowsAffected(); err != nil || n == 0 {
			return nil, connect.NewError(connect.CodeNotFound, nil)
		}
		s.mu.Lock()
		hold, entered := s.hold, s.entered
		s.hold = nil
		s.mu.Unlock()
		if hold != nil {
			close(entered)
			<-hold
		}
		return &refv1.UpdateReportResponse{Report: &refv1.Report{Id: msg.GetReportId(), Title: msg.GetTitle()}}, nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (s *Server) GetStatus(context.Context, *connect.Request[refv1.GetStatusRequest]) (*connect.Response[refv1.GetStatusResponse], error) {
	defer s.enter(refv1connect.ReportServiceGetStatusProcedure)()
	return connect.NewResponse(&refv1.GetStatusResponse{Ok: true}), nil
}

func (s *Server) PurgeReports(context.Context, *connect.Request[refv1.PurgeReportsRequest]) (*connect.Response[refv1.PurgeReportsResponse], error) {
	defer s.enter(refv1connect.ReportServicePurgeReportsProcedure)()
	return connect.NewResponse(&refv1.PurgeReportsResponse{}), nil
}

// GetCaller returns the username of the principal the chain admitted.
func (s *Server) GetCaller(ctx context.Context, _ *connect.Request[refv1.GetCallerRequest]) (*connect.Response[refv1.GetCallerResponse], error) {
	defer s.enter(refv1connect.ReportServiceGetCallerProcedure)()
	return connect.NewResponse(&refv1.GetCallerResponse{Username: principal.FromContext(ctx).Username}), nil
}
