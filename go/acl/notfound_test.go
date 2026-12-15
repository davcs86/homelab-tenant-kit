package acl_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// notFoundRoles makes report a type that answers NotFound for no grant (spec 2026-12-09 §6.9).
const notFoundRoles = `roles:
  reader: [report:read]
  editor: [report:read, report:write]
  member: [audit:read]
scopes:
  reports.read: [report:read]
resource_types:
  report: {deny_as_not_found: true}
`

// notFoundStack: r1 exists, granted to olga only; ana (member) reads r2 and edits r3 by grant; ben holds no role; eve
// edits every report by role; dan is disabled with a live session; gus's session was revoked.
func notFoundStack(t *testing.T) (*stack, map[string]string) {
	t.Helper()
	s := newStackWith(t, notFoundRoles)
	ctx := context.Background()
	olga := s.user(t, "olga", "member")
	ok(t, acl.Grant(ctx, s.db, olga, "report", "r1", "editor"))
	ana := s.user(t, "ana", "member")
	ok(t, acl.Grant(ctx, s.db, ana, "report", "r2", "reader"))
	ok(t, acl.Grant(ctx, s.db, ana, "report", "r3", "editor"))
	s.user(t, "ben")
	s.user(t, "eve", "editor")
	dan := s.user(t, "dan", "member")
	s.user(t, "gus", "member")
	toks := map[string]string{}
	for _, u := range []string{"ana", "ben", "eve", "dan", "gus"} {
		toks[u] = s.login(t, u)
	}
	if _, err := s.db.Writer().ExecContext(ctx, "UPDATE users SET disabled = TRUE WHERE id = $1", dan); err != nil {
		t.Fatal(err)
	}
	ok(t, s.mgr.Revoke(ctx, toks["gus"]))
	return s, toks
}

// TestDenyAsNotFound is the chain's table for a deny_as_not_found type, one row per case of spec §6.9. The exclusive
// partner's row (PermissionDenied, lists included) needs roles.yaml's exclusive, which a later task adds.
func TestDenyAsNotFound(t *testing.T) {
	s, toks := notFoundStack(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name, user, id string
		want           connect.Code // 0: allowed
	}{
		{"could hold grants, holds none on it", "ana", "r1", connect.CodeNotFound},
		{"could hold grants, names an unknown one", "ana", "r404", connect.CodeNotFound},
		{"grant holder lacking the permission", "ana", "r2", connect.CodePermissionDenied},
		{"grant holder with the permission", "ana", "r3", 0},
		{"a role holding the permission", "eve", "r1", 0},
		{"no role a grant could give", "ben", "r1", connect.CodePermissionDenied},
		{"no role a grant could give, unknown one", "ben", "r404", connect.CodePermissionDenied},
		{"disabled", "dan", "r1", connect.CodeUnauthenticated},
		{"signed out", "gus", "r1", connect.CodeUnauthenticated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := s.update(toks[tc.user], tc.id)
			if tc.want == 0 {
				ok(t, err)
				return
			}
			wantCode(t, err, tc.want)
			if tc.want == connect.CodeNotFound && connect.CodeOf(err) == connect.CodeNotFound {
				var ce *connect.Error
				if !errors.As(err, &ce) || ce.Message() != "not found" || len(ce.Details()) != 0 {
					t.Fatalf("NotFound carries %q and %d details; want exactly \"not found\" and none", ce.Message(), len(ce.Details()))
				}
			}
		})
	}

	// No credentials at all.
	_, err := s.client.UpdateReport(ctx, connect.NewRequest(&refv1.UpdateReportRequest{ReportId: "r1", Title: "t"}))
	wantCode(t, err, connect.CodeUnauthenticated)

	// The authorizer's answers outside the chain: a scope that does not cover the permission, a service and a disabled
	// user are never NotFound.
	nf, isNF := s.authz.(acl.NotFoundAuthorizer)
	if !isNF {
		t.Fatal("the kit's authorizer does not answer NotFound")
	}
	ana := principal.Principal{Kind: principal.User, UserID: userID(t, s, "ana"), Roles: []string{"member"}}
	for name, p := range map[string]principal.Principal{
		"scoped":   {Kind: ana.Kind, UserID: ana.UserID, Roles: ana.Roles, Scopes: []string{"reports.read"}},
		"service":  {Kind: principal.Service, Service: "billing"},
		"disabled": {Kind: principal.User, UserID: userID(t, s, "dan"), Roles: []string{"member"}},
	} {
		got, err := nf.NotFound(ctx, p, refv1.PermReportWrite, "report", "r1")
		if err != nil || got {
			t.Errorf("%s: NotFound = %v, %v; want false", name, got, err)
		}
	}
	if got, err := nf.NotFound(ctx, ana, refv1.PermReportWrite, "invoice", "r1"); err != nil || got {
		t.Errorf("a type without deny_as_not_found: NotFound = %v, %v", got, err)
	}
}

// TestDenyAsNotFoundListsSucceedEmpty: a list on such a type succeeds empty for a caller who could hold grants.
func TestDenyAsNotFoundListsSucceedEmpty(t *testing.T) {
	s, toks := notFoundStack(t)
	s.user(t, "fay", "member")
	fay := s.login(t, "fay")

	got, err := s.list(t, fay)
	ok(t, err)
	if len(got) != 0 {
		t.Fatalf("a member with no grant lists %v", got)
	}
	got, err = s.list(t, toks["ana"])
	ok(t, err)
	if !slices.Equal(got, []string{"r2", "r3"}) {
		t.Fatalf("ana lists %v, want [r2 r3]", got)
	}
	_, err = s.list(t, toks["ben"])
	wantCode(t, err, connect.CodePermissionDenied)
	_, err = s.list(t, toks["dan"])
	wantCode(t, err, connect.CodeUnauthenticated)

	// Without resource_types, today's refusal stands.
	d := newStackWith(t, strings.Replace(notFoundRoles, "resource_types:\n  report: {deny_as_not_found: true}\n", "", 1))
	d.user(t, "fay", "member")
	_, err = d.list(t, d.login(t, "fay"))
	wantCode(t, err, connect.CodePermissionDenied)
}

// TestNotFoundIsTheSameBytesForUnknownAndUngranted: on the Connect and the gRPC protocol, a resource that exists but is
// not granted and one that does not exist answer byte for byte the same.
func TestNotFoundIsTheSameBytesForUnknownAndUngranted(t *testing.T) {
	s, toks := notFoundStack(t)
	for protocol, want := range map[string]string{
		"connect": `"{\"code\":\"not_found\",\"message\":\"not found\"}"`,
		"grpc":    "map[Grpc-Message:[not found] Grpc-Status:[5]]",
	} {
		ungranted := s.wire(t, protocol, toks["ana"], "r1")
		unknown := s.wire(t, protocol, toks["ana"], "r404")
		if ungranted != unknown {
			t.Errorf("%s: ungranted and unknown differ:\n%s\n---\n%s", protocol, ungranted, unknown)
		}
		if !strings.Contains(ungranted, want) {
			t.Errorf("%s: the answer is not the fixed NotFound %s:\n%s", protocol, want, ungranted)
		}
	}
}

// wire calls UpdateReport on report id with protocol and returns the response's status, headers (but Date), body and
// trailers as text.
func (s *stack) wire(t *testing.T, protocol, tok, id string) string {
	t.Helper()
	msg := &refv1.UpdateReportRequest{ReportId: id, Title: "t"}
	var body []byte
	var contentType string
	switch protocol {
	case "connect":
		b, err := protojson.Marshal(msg)
		ok(t, err)
		body, contentType = b, "application/json"
	case "grpc":
		b, err := proto.Marshal(msg)
		ok(t, err)
		body = binary.BigEndian.AppendUint32([]byte{0}, uint32(len(b)))
		body, contentType = append(body, b...), "application/grpc"
	}
	r, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.ts.URL+refv1connect.ReportServiceUpdateReportProcedure, bytes.NewReader(body))
	ok(t, err)
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Te", "trailers")
	r.Header.Set("Authorization", "Bearer "+internalToken)
	r.Header.Set("X-Session-Token", tok)
	res, err := s.ts.Client().Do(r)
	ok(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	ok(t, err)
	res.Header.Del("Date")
	return fmt.Sprintf("%d %s\n%v\n%q\n%v", res.StatusCode, res.Proto, res.Header, b, res.Trailer)
}

func userID(t *testing.T, s *stack, username string) string {
	t.Helper()
	var id string
	if err := s.db.Reader().QueryRowContext(context.Background(), "SELECT id FROM users WHERE username = $1", username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
