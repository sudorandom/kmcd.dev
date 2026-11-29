package gateway

import (
	"fmt"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// RewriteProtobufFull resolves the route's concrete message type, unmarshals
// the full request body, overwrites user_meta, and re-marshals.
func RewriteProtobufFull(dst []byte, path string, raw []byte, meta *gatewayv1.UserMetadata) ([]byte, error) {
	switch path {
	case "/v1/orders":
		var req gatewayv1.CreateOrderRequest
		if err := proto.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrMalformedBody, err)
		}
		req.UserMeta = meta
		return proto.MarshalOptions{}.MarshalAppend(dst, &req)

	case "/v1/events":
		var req gatewayv1.IngestEventsRequest
		if err := proto.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrMalformedBody, err)
		}
		req.UserMeta = meta
		return proto.MarshalOptions{}.MarshalAppend(dst, &req)

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnknownRoute, path)
	}
}

// RewriteProtobufProtowire scans top-level Protobuf fields without decoding
// nested messages, strips client field #15 occurrences, and appends UserMetadata.
func RewriteProtobufProtowire(dst, raw []byte, meta *gatewayv1.UserMetadata) ([]byte, error) {
	if dst == nil {
		dst = make([]byte, 0, len(raw)+128)
	}

	pos := 0
	cleanStart := 0
	n := len(raw)

	for pos < n {
		fieldStart := pos
		num, typ, tagLen := protowire.ConsumeTag(raw[pos:])
		if tagLen < 0 {
			return nil, fmt.Errorf("%w: %v", ErrMalformedBody, protowire.ParseError(tagLen))
		}
		valStart := pos + tagLen
		valLen := protowire.ConsumeFieldValue(num, typ, raw[valStart:])
		if valLen < 0 {
			return nil, fmt.Errorf("%w: %v", ErrMalformedBody, protowire.ParseError(valLen))
		}
		fieldEnd := valStart + valLen

		if num == protowire.Number(FieldUserMeta) {
			if cleanStart < fieldStart {
				dst = append(dst, raw[cleanStart:fieldStart]...)
			}
			cleanStart = fieldEnd
		}

		pos = fieldEnd
	}

	if cleanStart < n {
		dst = append(dst, raw[cleanStart:n]...)
	}

	metaBytes, err := proto.Marshal(meta)
	if err != nil {
		return nil, fmt.Errorf("marshal user_meta: %w", err)
	}
	dst = protowire.AppendTag(dst, protowire.Number(FieldUserMeta), protowire.BytesType)
	dst = protowire.AppendBytes(dst, metaBytes)
	return dst, nil
}
