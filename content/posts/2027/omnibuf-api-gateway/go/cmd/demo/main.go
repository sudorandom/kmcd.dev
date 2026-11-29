package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"
	"omnibuf-api-gateway/internal/auth"
	"omnibuf-api-gateway/internal/backend"
	"omnibuf-api-gateway/internal/gateway"

	"github.com/omnibuf/omnibuf-go"
	"github.com/omnibuf/omnibuf-go/omnibufproto"
	"google.golang.org/protobuf/proto"
)

func main() {
	signer := auth.NewSigner([]byte("local-demo-hmac-secret-change-me"))
	now := time.Now()
	claims := auth.Claims{
		Sub:      "usr_alice_42",
		TenantID: "acme-corp",
		Email:    "alice@acme.example",
		Roles:    []string{"orders:write", "events:write"},
		JTI:      "tok_01j9demo",
		Iat:      now.Unix(),
		Exp:      now.Add(time.Hour).Unix(),
	}
	jwtToken, err := signer.Sign(claims)
	if err != nil {
		log.Fatalf("sign jwt: %v", err)
	}

	backendSrv := httptest.NewServer(backend.NewHandler())
	defer backendSrv.Close()
	upstream, _ := url.Parse(backendSrv.URL)

	gwSrv := httptest.NewServer(gateway.NewHandler(gateway.Config{
		Upstream: upstream,
		Signer:   signer,
		Mode:     gateway.ModeOmniBufSplice,
	}))
	defer gwSrv.Close()

	fmt.Printf("Backend REST API: %s\n", backendSrv.URL)
	fmt.Printf("Auth Gateway:     %s (mode=%s)\n\n", gwSrv.URL, gateway.ModeOmniBufSplice)

	// 1. Valid OmniBuf order request
	order := gateway.MediumOrder()
	omniBytes, err := omnibufproto.Marshal(order)
	if err != nil {
		log.Fatal(err)
	}
	pbBytes, err := proto.Marshal(order)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("1) Normal POST /v1/orders (40 items: OmniBuf=%d B, Protobuf=%d B)\n", len(omniBytes), len(pbBytes))
	status, respBody := send(gwSrv.Client(), gwSrv.URL+"/v1/orders", backend.ContentTypeOmniBuf, jwtToken, omniBytes)
	var orderResp gatewayv1.CreateOrderResponse
	if err := omnibufproto.Unmarshal(respBody, &orderResp); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("   HTTP %d -> order=%s items=%d total=$%.2f verified_user=%s tenant=%s roles=%v\n\n",
		status, orderResp.GetOrderId(), orderResp.GetItemCount(),
		float64(orderResp.GetTotalCents())/100.0,
		orderResp.GetVerifiedUser().GetUserId(), orderResp.GetVerifiedUser().GetTenantId(),
		orderResp.GetVerifiedUser().GetRoles())

	// 2. Spoofed user_meta attack (client tries to inject superadmin role in field #15)
	spoofed := gateway.SmallOrder()
	spoofed.UserMeta = &gatewayv1.UserMetadata{
		UserId:   "root_attacker",
		TenantId: "rival-corp",
		Email:    "root@evil.example",
		Roles:    []string{"superadmin"},
	}
	spoofBytes, _ := omnibufproto.Marshal(spoofed)
	fmt.Println("2) Spoofed field #15 attack (client claims user_id=root_attacker, roles=[superadmin])")
	status, respBody = send(gwSrv.Client(), gwSrv.URL+"/v1/orders", backend.ContentTypeOmniBuf, jwtToken, spoofBytes)
	orderResp.Reset()
	_ = omnibufproto.Unmarshal(respBody, &orderResp)
	fmt.Printf("   HTTP %d -> backend actually saw verified_user=%s tenant=%s roles=%v (spoof stripped!)\n\n",
		status, orderResp.GetVerifiedUser().GetUserId(), orderResp.GetVerifiedUser().GetTenantId(),
		orderResp.GetVerifiedUser().GetRoles())

	// 3. Schema-less wire inspection of the gateway-tagged packet
	small := gateway.SmallOrder()
	sdWire, _ := omnibufproto.MarshalOptions{SelfDescribing: true}.Marshal(small)
	tagged := gateway.RewriteOmniBuf(nil, sdWire, claims.ToUserMetadata())
	blind, err := omnibuf.DecodeBlind(tagged)
	if err != nil {
		log.Fatal(err)
	}
	pretty, _ := json.MarshalIndent(blind["user_meta"], "   ", "  ")
	fmt.Printf("3) Blind decode of injected user_meta straight off the wire (no .proto needed):\n   %s\n", string(pretty))
}

func send(client *http.Client, endpoint, contentType, jwtToken string, body []byte) (int, []byte) {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}
	return resp.StatusCode, out
}
