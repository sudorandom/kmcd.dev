package gateway_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"
	"omnibuf-api-gateway/internal/auth"
	"omnibuf-api-gateway/internal/backend"
	"omnibuf-api-gateway/internal/gateway"

	"github.com/omnibuf/omnibuf-go"
	"github.com/omnibuf/omnibuf-go/omnibufproto"
	"github.com/omnibuf/omnibuf-go/wire"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

type testEnv struct {
	signer     *auth.Signer
	claims     auth.Claims
	token      string
	backendSrv *httptest.Server
	gateways   map[gateway.Mode]*httptest.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	fixedNow := time.Unix(1_760_000_000, 0)
	signer := auth.NewSigner([]byte("demo-gateway-hs256-secret")).WithClock(func() time.Time {
		return fixedNow
	})
	claims := auth.Claims{
		Sub:      "usr_alice_42",
		TenantID: "acme-corp",
		Email:    "alice@acme.example",
		Roles:    []string{"orders:write", "events:write"},
		JTI:      "tok_01j9xyz",
		Iat:      fixedNow.Unix(),
		Exp:      fixedNow.Add(time.Hour).Unix(),
	}
	token, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}

	var sawAuthHeader bool
	backendHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sawAuthHeader = true
		}
		backend.NewHandler().ServeHTTP(w, r)
	})
	backendSrv := httptest.NewServer(backendHandler)
	t.Cleanup(func() {
		backendSrv.Close()
		if sawAuthHeader {
			t.Errorf("gateway leaked raw Authorization header to backend")
		}
	})

	upstream, err := url.Parse(backendSrv.URL)
	if err != nil {
		t.Fatalf("parse backend url: %v", err)
	}

	modes := []gateway.Mode{
		gateway.ModeOmniBufSplice,
		gateway.ModeProtobufFull,
		gateway.ModeProtobufProtowire,
	}
	gws := make(map[gateway.Mode]*httptest.Server, len(modes))
	for _, m := range modes {
		srv := httptest.NewServer(gateway.NewHandler(gateway.Config{
			Upstream: upstream,
			Signer:   signer,
			Mode:     m,
		}))
		t.Cleanup(srv.Close)
		gws[m] = srv
	}

	return &testEnv{
		signer:     signer,
		claims:     claims,
		token:      token,
		backendSrv: backendSrv,
		gateways:   gws,
	}
}

func encodeForMode(t *testing.T, mode gateway.Mode, msg proto.Message) ([]byte, string) {
	t.Helper()
	if mode == gateway.ModeOmniBufSplice {
		b, err := omnibufproto.Marshal(msg)
		if err != nil {
			t.Fatalf("omnibuf marshal: %v", err)
		}
		return b, backend.ContentTypeOmniBuf
	}
	b, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("proto marshal: %v", err)
	}
	return b, backend.ContentTypeProtobuf
}

func decodeForMode(t *testing.T, mode gateway.Mode, raw []byte, msg proto.Message) {
	t.Helper()
	if mode == gateway.ModeOmniBufSplice {
		if err := omnibufproto.Unmarshal(raw, msg); err != nil {
			t.Fatalf("omnibuf unmarshal: %v", err)
		}
		return
	}
	if err := proto.Unmarshal(raw, msg); err != nil {
		t.Fatalf("proto unmarshal: %v", err)
	}
}

func postThroughGateway(t *testing.T, srv *httptest.Server, path, ct, authHeader string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", ct)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("http do: %v", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, respBody
}

func TestEndToEndOrdersAndEventsAllModes(t *testing.T) {
	env := newTestEnv(t)
	order := gateway.MediumOrder()
	events := gateway.MakeEventsRequest(25, 8)
	wantUser := env.claims.ToUserMetadata()

	for mode, gw := range env.gateways {
		t.Run(string(mode)+"/orders", func(t *testing.T) {
			raw, ct := encodeForMode(t, mode, order)
			resp, respBody := postThroughGateway(t, gw, "/v1/orders", ct, "Bearer "+env.token, raw)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, string(respBody))
			}
			var got gatewayv1.CreateOrderResponse
			decodeForMode(t, mode, respBody, &got)
			if got.GetOrderId() != order.GetOrderId() {
				t.Fatalf("order_id = %q, want %q", got.GetOrderId(), order.GetOrderId())
			}
			if !proto.Equal(got.GetVerifiedUser(), wantUser) {
				t.Fatalf("verified_user mismatch:\ngot:  %v\nwant: %v", got.GetVerifiedUser(), wantUser)
			}
		})

		t.Run(string(mode)+"/events", func(t *testing.T) {
			raw, ct := encodeForMode(t, mode, events)
			resp, respBody := postThroughGateway(t, gw, "/v1/events", ct, "Bearer "+env.token, raw)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, string(respBody))
			}
			var got gatewayv1.IngestEventsResponse
			decodeForMode(t, mode, respBody, &got)
			if got.GetBatchId() != events.GetBatchId() || got.GetAcceptedCount() != 25 {
				t.Fatalf("unexpected events response: %v", &got)
			}
			if !proto.Equal(got.GetVerifiedUser(), wantUser) {
				t.Fatalf("verified_user mismatch:\ngot:  %v\nwant: %v", got.GetVerifiedUser(), wantUser)
			}
		})
	}
}

func TestAuthAndValidationAllModes(t *testing.T) {
	env := newTestEnv(t)
	goodOrder := gateway.SmallOrder()

	for mode, gw := range env.gateways {
		t.Run(string(mode), func(t *testing.T) {
			rawGood, ct := encodeForMode(t, mode, goodOrder)

			resp, _ := postThroughGateway(t, gw, "/v1/orders", ct, "", rawGood)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("missing token status = %d, want 401", resp.StatusCode)
			}

			resp, _ = postThroughGateway(t, gw, "/v1/orders", ct, "Bearer not.a.jwt", rawGood)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("bad token status = %d, want 401", resp.StatusCode)
			}

			resp, _ = postThroughGateway(t, gw, "/v1/orders", ct, "Bearer "+env.token, []byte{0xff, 0xff, 0xff, 0x00})
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("corrupt body status = %d, want 400", resp.StatusCode)
			}
		})
	}
}

func TestSpoofedAndDuplicateUserMetaStrippedAllModes(t *testing.T) {
	env := newTestEnv(t)
	wantUser := env.claims.ToUserMetadata()

	spoofed := gateway.SmallOrder()
	spoofed.UserMeta = &gatewayv1.UserMetadata{
		UserId:   "root_attacker",
		TenantId: "rival-corp",
		Email:    "root@evil.example",
		Roles:    []string{"superadmin", "billing:admin"},
		TokenId:  "forged_tok",
	}

	extraSpoof := &gatewayv1.UserMetadata{
		Roles: []string{"cluster:root"},
	}

	for mode, gw := range env.gateways {
		t.Run(string(mode), func(t *testing.T) {
			raw, ct := encodeForMode(t, mode, spoofed)
			if mode == gateway.ModeOmniBufSplice {
				// Append a raw duplicate field #15 segment to test sub-message merge defense.
				tag := (uint64(gateway.FieldUserMeta) << 4) | uint64(wire.WireSubMsg)
				raw = wire.AppendVarint(raw, tag)
				lenPos := len(raw)
				raw = append(raw, 0, 0)
				raw = extraSpoof.MarshalOmniBufAppend(raw)
				raw = wire.BackpatchContainerLen(raw, lenPos)
			} else {
				extraMeta, err := proto.Marshal(extraSpoof)
				if err != nil {
					t.Fatalf("marshal extra pb spoof: %v", err)
				}
				raw = protowire.AppendTag(raw, protowire.Number(gateway.FieldUserMeta), protowire.BytesType)
				raw = protowire.AppendBytes(raw, extraMeta)
			}

			resp, respBody := postThroughGateway(t, gw, "/v1/orders", ct, "Bearer "+env.token, raw)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, string(respBody))
			}
			var got gatewayv1.CreateOrderResponse
			decodeForMode(t, mode, respBody, &got)
			if !proto.Equal(got.GetVerifiedUser(), wantUser) {
				t.Fatalf("spoofed user_meta leaked through!\ngot:  %v\nwant: %v", got.GetVerifiedUser(), wantUser)
			}
		})
	}
}

func TestOmniBufSelfDescribingPassthroughAndBlindDecode(t *testing.T) {
	env := newTestEnv(t)
	order := gateway.SmallOrder()

	selfDescribingWire, err := omnibufproto.MarshalOptions{SelfDescribing: true}.Marshal(order)
	if err != nil {
		t.Fatalf("self-describing marshal: %v", err)
	}

	rewritten := gateway.RewriteOmniBuf(nil, selfDescribingWire, env.claims.ToUserMetadata())
	blind, err := omnibuf.DecodeBlind(rewritten)
	if err != nil {
		t.Fatalf("DecodeBlind failed on rewritten packet: %v", err)
	}
	if blind["order_id"] != order.GetOrderId() {
		t.Fatalf("DecodeBlind lost Field #0 order_id name: %#v", blind)
	}
	um, ok := blind["user_meta"].(map[string]any)
	if !ok || um["user_id"] != env.claims.Sub {
		t.Fatalf("DecodeBlind missing named user_meta from Field #0 + splice: %#v", blind["user_meta"])
	}

	resp, respBody := postThroughGateway(
		t,
		env.gateways[gateway.ModeOmniBufSplice],
		"/v1/orders",
		backend.ContentTypeOmniBufSelfDescribing,
		"Bearer "+env.token,
		selfDescribingWire,
	)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(respBody))
	}
	var got gatewayv1.CreateOrderResponse
	if err := omnibufproto.Unmarshal(respBody, &got); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if !proto.Equal(got.GetVerifiedUser(), env.claims.ToUserMetadata()) {
		t.Fatalf("verified_user mismatch: got %v", got.GetVerifiedUser())
	}
}

func TestSchemaLessGatewayForwardsUnknownEndpointWithoutCodeChanges(t *testing.T) {
	type CustomTicketRequest struct {
		Title    string                  `omnibuf:"1,name=title"`
		Priority uint32                  `omnibuf:"2,name=priority"`
		UserMeta *gatewayv1.UserMetadata `omnibuf:"15,name=user_meta"`
	}

	fixedNow := time.Unix(1_760_000_000, 0)
	signer := auth.NewSigner([]byte("demo-secret")).WithClock(func() time.Time { return fixedNow })
	claims := auth.Claims{
		Sub:      "usr_bob",
		TenantID: "acme-corp",
		Email:    "bob@acme.example",
		Roles:    []string{"tickets:create"},
		JTI:      "tok_bob",
		Iat:      fixedNow.Unix(),
		Exp:      fixedNow.Add(time.Hour).Unix(),
	}
	token, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	var received CustomTicketRequest
	customBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := omnibuf.Unmarshal(body, &received); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer customBackend.Close()

	upstream, _ := url.Parse(customBackend.URL)
	omniGW := httptest.NewServer(gateway.NewHandler(gateway.Config{
		Upstream: upstream,
		Signer:   signer,
		Mode:     gateway.ModeOmniBufSplice,
	}))
	defer omniGW.Close()

	pbFullGW := httptest.NewServer(gateway.NewHandler(gateway.Config{
		Upstream: upstream,
		Signer:   signer,
		Mode:     gateway.ModeProtobufFull,
	}))
	defer pbFullGW.Close()

	wireReq, err := omnibuf.Marshal(&CustomTicketRequest{
		Title:    "Switch port flapping on fra-04",
		Priority: 1,
	})
	if err != nil {
		t.Fatalf("marshal custom struct: %v", err)
	}

	resp, body := postThroughGateway(t, omniGW, "/v1/tickets", backend.ContentTypeOmniBuf, "Bearer "+token, wireReq)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("omnibuf gateway status = %d, body = %s", resp.StatusCode, string(body))
	}
	if received.Title != "Switch port flapping on fra-04" || received.UserMeta == nil || received.UserMeta.GetUserId() != "usr_bob" {
		t.Fatalf("unexpected custom backend struct: %+v", received)
	}

	pbResp, _ := postThroughGateway(t, pbFullGW, "/v1/tickets", backend.ContentTypeProtobuf, "Bearer "+token, []byte{})
	if pbResp.StatusCode != http.StatusNotFound {
		t.Fatalf("protobuf-full unknown route status = %d, want 404", pbResp.StatusCode)
	}
}

func TestRewriteSemanticEquivalence(t *testing.T) {
	meta := (&auth.Claims{
		Sub:      "usr_alice_42",
		TenantID: "acme-corp",
		Email:    "alice@acme.example",
		Roles:    []string{"orders:write"},
		JTI:      "tok_1",
		Iat:      1_760_000_000,
		Exp:      1_760_003_600,
	}).ToUserMetadata()
	orig := gateway.LargeOrder()

	pbRaw, err := proto.Marshal(orig)
	if err != nil {
		t.Fatalf("proto marshal: %v", err)
	}
	omniRaw, err := omnibufproto.Marshal(orig)
	if err != nil {
		t.Fatalf("omnibuf marshal: %v", err)
	}

	pbFullOut, err := gateway.RewriteProtobufFull(nil, "/v1/orders", pbRaw, meta)
	if err != nil {
		t.Fatalf("RewriteProtobufFull: %v", err)
	}
	pbWireOut, err := gateway.RewriteProtobufProtowire(nil, pbRaw, meta)
	if err != nil {
		t.Fatalf("RewriteProtobufProtowire: %v", err)
	}
	omniOut := gateway.RewriteOmniBuf(nil, omniRaw, meta)

	var decFull, decWire, decOmni gatewayv1.CreateOrderRequest
	if err := proto.Unmarshal(pbFullOut, &decFull); err != nil {
		t.Fatalf("unmarshal full: %v", err)
	}
	if err := proto.Unmarshal(pbWireOut, &decWire); err != nil {
		t.Fatalf("unmarshal protowire: %v", err)
	}
	if err := omnibufproto.Unmarshal(omniOut, &decOmni); err != nil {
		t.Fatalf("unmarshal omnibuf: %v", err)
	}

	if !proto.Equal(&decFull, &decWire) {
		t.Fatalf("protobuf-full and protobuf-protowire outputs differ")
	}
	if !proto.Equal(&decFull, &decOmni) {
		t.Fatalf("protobuf-full and omnibuf-splice outputs differ")
	}
}
