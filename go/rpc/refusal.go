package rpc

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"buf.build/go/protovalidate"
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

// invalid refuses a request that err, the validator's, finds invalid: the name invalid_argument, and a BadRequest
// violation for each broken rule with the field's path and the validator's text. It adds no value that was sent.
func invalid(err error) *connect.Error {
	detail := &errdetails.BadRequest{}
	add := func(field, text string) {
		detail.FieldViolations = append(detail.FieldViolations, &errdetails.BadRequest_FieldViolation{Field: field, Description: text})
	}
	if broken := new(protovalidate.ValidationError); errors.As(err, &broken) {
		for _, v := range broken.Violations {
			add(fieldPath(v.Proto.GetField()), cmp.Or(v.Proto.GetMessage(), "["+v.Proto.GetRuleId()+"]"))
		}
	} else {
		add("", err.Error())
	}
	return Refuse(connect.CodeInvalidArgument, "invalid_argument", func(e *connect.Error) { addDetail(e, detail) })
}

// fieldPath is path as "trip.stops[2].name". A map's key is left out: it is a value that was sent.
func fieldPath(path *validate.FieldPath) string {
	var b strings.Builder
	for i, e := range path.GetElements() {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(e.GetFieldName())
		if e.HasIndex() {
			fmt.Fprintf(&b, "[%d]", e.GetIndex())
		}
	}
	return b.String()
}

func addDetail(err *connect.Error, msg proto.Message) {
	if d, derr := connect.NewErrorDetail(msg); derr == nil {
		err.AddDetail(d)
	}
}
