package gateway

import (
	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"

	"github.com/omnibuf/omnibuf-go/wire"
)

// start: omnibuf-splice
const (
	FieldUserMeta uint16 = 15
	userMetaTag          = (uint64(FieldUserMeta) << 4) | uint64(wire.WireSubMsg)
)

func RewriteOmniBuf(dst, raw []byte, meta *gatewayv1.UserMetadata) []byte {
	if dst == nil {
		dst = make([]byte, 0, len(raw)+meta.MinWireSizeOmniBuf(0)+16)
	}
	return wire.SpliceFields(dst, raw, 1<<FieldUserMeta, FieldUserMeta, func(b []byte, _ uint16) []byte {
		b = wire.AppendVarint(b, userMetaTag)
		lenPos := len(b)
		b = append(b, 0, 0)
		b = meta.MarshalOmniBufAppend(b)
		return wire.BackpatchContainerLen(b, lenPos)
	})
}
// end: omnibuf-splice
