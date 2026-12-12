package rpc

import (
	"errors"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

// RefusalOption adds one google.rpc detail to a refusal.
type RefusalOption func(*connect.Error)

// Refuse is a refusal whose Connect message is exactly name (a stable, lower_snake error name the client
// matches on), with the given details. A detail that cannot be encoded is left out; the code and name remain.
func Refuse(code connect.Code, name string, opts ...RefusalOption) *connect.Error {
	err := connect.NewError(code, errors.New(name))
	for _, opt := range opts {
		opt(err)
	}
	return err
}

// WithField adds google.rpc.BadRequest{field_violations: [{field: field, description: <the refusal's name>}]}.
func WithField(field string) RefusalOption {
	return func(err *connect.Error) {
		addDetail(err, &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{
			{Field: field, Description: err.Message()},
		}})
	}
}

// WithRetryAfter adds google.rpc.RetryInfo{retry_delay: d}.
func WithRetryAfter(d time.Duration) RefusalOption {
	return func(err *connect.Error) {
		addDetail(err, &errdetails.RetryInfo{RetryDelay: durationpb.New(d)})
	}
}

// WithQuota adds google.rpc.QuotaFailure{violations: [{subject: subject}]}.
func WithQuota(subject string) RefusalOption {
	return func(err *connect.Error) {
		addDetail(err, &errdetails.QuotaFailure{Violations: []*errdetails.QuotaFailure_Violation{{Subject: subject}}})
	}
}

func addDetail(err *connect.Error, msg proto.Message) {
	if d, derr := connect.NewErrorDetail(msg); derr == nil {
		err.AddDetail(d)
	}
}
