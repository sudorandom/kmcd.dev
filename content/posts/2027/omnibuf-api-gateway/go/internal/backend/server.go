package backend

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"

	"github.com/omnibuf/omnibuf-go/omnibufproto"
	"google.golang.org/protobuf/proto"
)

const (
	ContentTypeOmniBuf               = "application/omnibuf"
	ContentTypeOmniBufSelfDescribing = "application/x-omnibuf"
	ContentTypeProtobuf              = "application/x-protobuf"

	maxBodyBytes = 4 << 20 // 4 MiB
)

// NewHandler returns a plain net/http REST backend that accepts both OmniBuf
// (application/omnibuf, application/x-omnibuf) and Protobuf (application/x-protobuf)
// on POST /v1/orders and POST /v1/events.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/orders", handleCreateOrder)
	mux.HandleFunc("POST /v1/events", handleIngestEvents)
	return mux
}

func handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req gatewayv1.CreateOrderRequest
	codec, err := decodeRequest(r, &req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.GetUserMeta() == nil || req.GetUserMeta().GetUserId() == "" || req.GetUserMeta().GetTenantId() == "" {
		http.Error(w, "backend: missing gateway-injected user_meta", http.StatusUnauthorized)
		return
	}
	if req.GetOrderId() == "" {
		http.Error(w, "backend: missing order_id", http.StatusBadRequest)
		return
	}

	var totalCents int64
	var itemCount uint32
	for _, item := range req.GetItems() {
		itemCount += item.GetQuantity()
		totalCents += int64(item.GetQuantity()) * item.GetUnitPriceCents()
	}
	for _, fee := range req.GetFeeBreakdownCents() {
		totalCents += int64(fee)
	}

	resp := &gatewayv1.CreateOrderResponse{
		OrderId:      req.GetOrderId(),
		Status:       "accepted",
		ItemCount:    itemCount,
		TotalCents:   totalCents,
		VerifiedUser: req.GetUserMeta(),
	}
	writeResponse(w, codec, resp)
}

func handleIngestEvents(w http.ResponseWriter, r *http.Request) {
	var req gatewayv1.IngestEventsRequest
	codec, err := decodeRequest(r, &req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.GetUserMeta() == nil || req.GetUserMeta().GetUserId() == "" || req.GetUserMeta().GetTenantId() == "" {
		http.Error(w, "backend: missing gateway-injected user_meta", http.StatusUnauthorized)
		return
	}
	if req.GetBatchId() == "" {
		http.Error(w, "backend: missing batch_id", http.StatusBadRequest)
		return
	}

	resp := &gatewayv1.IngestEventsResponse{
		BatchId:       req.GetBatchId(),
		AcceptedCount: uint32(len(req.GetEvents())),
		VerifiedUser:  req.GetUserMeta(),
	}
	writeResponse(w, codec, resp)
}

func normalizeContentType(ct string) string {
	if semi := strings.IndexByte(ct, ';'); semi >= 0 {
		ct = ct[:semi]
	}
	return strings.TrimSpace(strings.ToLower(ct))
}

func decodeRequest(r *http.Request, msg proto.Message) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if len(body) > maxBodyBytes {
		return "", fmt.Errorf("request body exceeds limit")
	}

	ct := normalizeContentType(r.Header.Get("Content-Type"))
	switch ct {
	case ContentTypeOmniBuf, ContentTypeOmniBufSelfDescribing:
		if err := omnibufproto.Unmarshal(body, msg); err != nil {
			return "", fmt.Errorf("omnibuf unmarshal: %w", err)
		}
		return ct, nil
	case ContentTypeProtobuf:
		if err := proto.Unmarshal(body, msg); err != nil {
			return "", fmt.Errorf("protobuf unmarshal: %w", err)
		}
		return ct, nil
	default:
		return "", fmt.Errorf("unsupported Content-Type %q", ct)
	}
}

func writeResponse(w http.ResponseWriter, contentType string, msg proto.Message) {
	var out []byte
	var err error
	switch contentType {
	case ContentTypeOmniBufSelfDescribing:
		out, err = omnibufproto.MarshalOptions{SelfDescribing: true}.Marshal(msg)
	case ContentTypeOmniBuf:
		out, err = omnibufproto.Marshal(msg)
	default:
		out, err = proto.Marshal(msg)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("marshal response: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}
