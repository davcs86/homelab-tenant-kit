package rpc

import (
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/proto"
)

// TestAFieldPathHoldsNoMapKey: a key is what the caller sent, and an app shows the path to people.
func TestAFieldPathHoldsNoMapKey(t *testing.T) {
	path := validate.FieldPath_builder{Elements: []*validate.FieldPathElement{
		validate.FieldPathElement_builder{FieldName: proto.String("trip")}.Build(),
		validate.FieldPathElement_builder{FieldName: proto.String("stops"), Index: proto.Uint64(2)}.Build(),
		validate.FieldPathElement_builder{FieldName: proto.String("notes"), StringKey: proto.String("S3CRET")}.Build(),
	}}.Build()
	if got, want := fieldPath(path), "trip.stops[2].notes"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
