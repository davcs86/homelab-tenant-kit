package rpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

const refuseProcedure = "/test.v1.RefusalService/Refuse"

// refusingServer serves one procedure that fails with err.
func refusingServer(t *testing.T, err *connect.Error) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(refuseProcedure, connect.NewUnaryHandler(refuseProcedure,
		func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			return nil, err
		}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// call makes one call to ts with the given client options and returns its error as the client sees it.
func call(t *testing.T, ts *httptest.Server, opts ...connect.ClientOption) *connect.Error {
	t.Helper()
	client := connect.NewClient[emptypb.Empty, emptypb.Empty](ts.Client(), ts.URL+refuseProcedure, opts...)
	_, err := client.CallUnary(context.Background(), connect.NewRequest(&emptypb.Empty{}))
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("the call returned %v, not a Connect error", err)
	}
	return cerr
}

// wireBody is the Connect protocol's JSON error body, read without a Connect client.
func wireBody(t *testing.T, ts *httptest.Server) map[string]any {
	t.Helper()
	resp, err := ts.Client().Post(ts.URL+refuseProcedure, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func detailsOf(t *testing.T, err *connect.Error) []proto.Message {
	t.Helper()
	var out []proto.Message
	for _, d := range err.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatalf("detail %s: %v", d.Type(), derr)
		}
		out = append(out, v)
	}
	return out
}

func TestRefuseRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		code    connect.Code
		errName string
		opts    []rpc.RefusalOption
		want    []proto.Message
	}{
		{"name only", connect.CodeFailedPrecondition, "report_locked", nil, nil},
		{
			"field", connect.CodeInvalidArgument, "title_taken",
			[]rpc.RefusalOption{rpc.WithField("title")},
			[]proto.Message{&errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{
				{Field: "title", Description: "title_taken"},
			}}},
		},
		{
			"retry after", connect.CodeUnavailable, "busy",
			[]rpc.RefusalOption{rpc.WithRetryAfter(1500 * time.Millisecond)},
			[]proto.Message{&errdetails.RetryInfo{RetryDelay: durationpb.New(1500 * time.Millisecond)}},
		},
		{
			"quota", connect.CodeResourceExhausted, "too_many_reports",
			[]rpc.RefusalOption{rpc.WithQuota("user:u1")},
			[]proto.Message{&errdetails.QuotaFailure{Violations: []*errdetails.QuotaFailure_Violation{{Subject: "user:u1"}}}},
		},
		{
			"all, in order", connect.CodeResourceExhausted, "upload_limit",
			[]rpc.RefusalOption{rpc.WithQuota("user:u1"), rpc.WithRetryAfter(time.Minute), rpc.WithField("file")},
			[]proto.Message{
				&errdetails.QuotaFailure{Violations: []*errdetails.QuotaFailure_Violation{{Subject: "user:u1"}}},
				&errdetails.RetryInfo{RetryDelay: durationpb.New(time.Minute)},
				&errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{
					{Field: "file", Description: "upload_limit"},
				}},
			},
		},
	}
	protocols := []struct {
		name string
		opts []connect.ClientOption
	}{
		{"connect", nil},
		{"grpc-web", []connect.ClientOption{connect.WithGRPCWeb()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := refusingServer(t, rpc.Refuse(tc.code, tc.errName, tc.opts...))
			if got := wireBody(t, ts)["message"]; got != tc.errName {
				t.Errorf("the wire message is %q, want exactly %q", got, tc.errName)
			}
			for _, p := range protocols {
				err := call(t, ts, p.opts...)
				if err.Code() != tc.code || err.Message() != tc.errName {
					t.Errorf("%s: got %v %q, want %v %q", p.name, err.Code(), err.Message(), tc.code, tc.errName)
				}
				got := detailsOf(t, err)
				if len(got) != len(tc.want) {
					t.Fatalf("%s: %d details, want %d: %v", p.name, len(got), len(tc.want), got)
				}
				for i := range got {
					if !proto.Equal(got[i], tc.want[i]) {
						t.Errorf("%s: detail %d is %v, want %v", p.name, i, got[i], tc.want[i])
					}
				}
			}
		})
	}
}

// TestRefusalWireFixture holds testdata/refusal-wire.json to the body a refusal with every detail has on the
// wire; tenant-kit-server's refusalOf test reads the same file.
func TestRefusalWireFixture(t *testing.T) {
	ts := refusingServer(t, rpc.Refuse(connect.CodeResourceExhausted, "upload_limit",
		rpc.WithField("file"), rpc.WithRetryAfter(1500*time.Millisecond), rpc.WithQuota("user:u1")))
	b, err := os.ReadFile("../../testdata/refusal-wire.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if got := wireBody(t, ts); !reflect.DeepEqual(got, want) {
		got, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("the wire body differs from testdata/refusal-wire.json:\n%s", got)
	}
}
