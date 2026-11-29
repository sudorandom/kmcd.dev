# OmniBuf Auth API Gateway Prototype

Companion Go code for [kmcd.dev/posts/omnibuf-api-gateway](https://kmcd.dev/posts/omnibuf-api-gateway/).

Compares three auth gateway body-rewriting strategies sitting in front of a plain `net/http` REST backend:

1. `omnibuf-splice` (`internal/gateway/rewrite_omnibuf.go`): schema-less `wire.SpliceFields` + single-pass `MarshalOmniBufAppend` with container-length backpatching.
2. `protobuf-full` (`internal/gateway/rewrite_protobuf.go`): standard `proto.Unmarshal` -> overwrite `UserMeta` -> `proto.Marshal`.
3. `protobuf-protowire` (`internal/gateway/rewrite_protobuf.go`): schema-less `protowire` tag scanner + strip field `#15` + append `UserMeta`.

Also includes a custom Buf lint plugin (`cmd/buf-plugin-gateway-meta`) wired into `buf.yaml` via `go run` enforcing `REQUEST_USER_METADATA_FIELD_15` across all `*Request` messages.

## Run

```bash
go test -race -v ./...
buf lint
go run ./cmd/demo
go test -run='^$' -bench=. -benchmem -benchtime=500ms -count=3 ./internal/gateway
```
