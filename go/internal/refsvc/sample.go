package refsvc

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
)

// Sample implements SampleService as tools/mcp-golden/server.py does, over the same stored payload bytes.
type Sample struct{}

var _ refv1connect.SampleServiceHandler = Sample{}

const samplePageSize = 2

var sampleEvents = []*refv1.SampleEvent{
	{
		Seq: 1,
		Payload: "{\"b\": \"café   \U0001f600\", \"a\": [1.5, 1e-07, 1e16, 1e22, 0.1, -0.0, 100.0, 2.5e-05], " +
			`"n": 123456789012345678901234567890, "neg": -0, "e": "\u0000\u001f\u007f\"\\/", ` +
			`"d": {"x": 1, "x": 2}, "z": [], "o": {}, "t": true, "f": false, "nil": null}`,
		SourceIp: "203.0.113.7",
	},
	{Seq: 2, PayloadTruncated: true},
	{Seq: 9007199254740993, Payload: `[0.30000000000000004, 1e+21, 123456.789, 5e-324, 1.7976931348623157e308, "😀"]`},
}

// ListSampleEvents pages sample "s1"; "boom" fails unexpectedly and any other id is NOT_FOUND.
func (Sample) ListSampleEvents(_ context.Context, req *connect.Request[refv1.ListSampleEventsRequest]) (*connect.Response[refv1.ListSampleEventsResponse], error) {
	switch req.Msg.GetId() {
	case "s1":
	case "boom":
		return nil, connect.NewError(connect.CodeInternal, errors.New("sample: the store failed"))
	default:
		return nil, connect.NewError(connect.CodeNotFound, errors.New(req.Msg.GetId()))
	}
	res := &refv1.ListSampleEventsResponse{NextAfterSeq: req.Msg.GetAfterSeq()}
	for _, e := range sampleEvents {
		if e.GetSeq() <= req.Msg.GetAfterSeq() {
			continue
		}
		if len(res.Events) == samplePageSize {
			res.Truncated = true
			break
		}
		res.Events = append(res.Events, e)
		res.NextAfterSeq = e.GetSeq()
	}
	return connect.NewResponse(res), nil
}
