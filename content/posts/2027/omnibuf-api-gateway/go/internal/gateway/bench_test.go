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

	"github.com/omnibuf/omnibuf-go/omnibufproto"
	"google.golang.org/protobuf/proto"
)

type benchFixture struct {
	name    string
	path    string
	pbRaw   []byte
	omniRaw []byte
}

func loadBenchFixtures(b *testing.B) []benchFixture {
	b.Helper()

	spoofedMed := gateway.MediumOrder()
	spoofedMed.UserMeta = &gatewayv1.UserMetadata{
		UserId:   "attacker",
		TenantId: "rival-corp",
		Email:    "attacker@evil.example",
		Roles:    []string{"superadmin"},
	}

	specs := []struct {
		name string
		path string
		msg  proto.Message
	}{
		{"SmallOrder_2items", "/v1/orders", gateway.SmallOrder()},
		{"MediumOrder_40items", "/v1/orders", gateway.MediumOrder()},
		{"MediumOrder_SpoofedMeta", "/v1/orders", spoofedMed},
		{"LargeOrder_400items", "/v1/orders", gateway.LargeOrder()},
		{"LargeEvents_400events", "/v1/events", gateway.LargeEvents()},
	}

	out := make([]benchFixture, 0, len(specs))
	for _, s := range specs {
		pbBytes, err := proto.Marshal(s.msg)
		if err != nil {
			b.Fatalf("proto marshal %s: %v", s.name, err)
		}
		omniBytes, err := omnibufproto.Marshal(s.msg)
		if err != nil {
			b.Fatalf("omnibuf marshal %s: %v", s.name, err)
		}
		out = append(out, benchFixture{
			name:    s.name,
			path:    s.path,
			pbRaw:   pbBytes,
			omniRaw: omniBytes,
		})
	}
	return out
}

func benchAuthContext(b *testing.B) (*auth.Signer, *gatewayv1.UserMetadata, string) {
	b.Helper()
	fixedNow := time.Unix(1_760_000_000, 0)
	signer := auth.NewSigner([]byte("bench-gateway-hs256-secret")).WithClock(func() time.Time {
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
	tok, err := signer.Sign(claims)
	if err != nil {
		b.Fatalf("sign jwt: %v", err)
	}
	return signer, claims.ToUserMetadata(), tok
}

var benchSink []byte

// BenchmarkRewritePooled measures pure gateway rewrite when reusing a per-worker scratch buffer.
func BenchmarkRewritePooled(b *testing.B) {
	_, meta, _ := benchAuthContext(b)
	fixtures := loadBenchFixtures(b)

	for _, f := range fixtures {
		b.Run(f.name, func(b *testing.B) {
			b.Run("ProtobufFull", func(b *testing.B) {
				dst := make([]byte, 0, len(f.pbRaw)+256)
				b.SetBytes(int64(len(f.pbRaw)))
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					var err error
					dst, err = gateway.RewriteProtobufFull(dst[:0], f.path, f.pbRaw, meta)
					if err != nil {
						b.Fatal(err)
					}
					benchSink = dst
				}
			})

			b.Run("ProtobufProtowire", func(b *testing.B) {
				dst := make([]byte, 0, len(f.pbRaw)+256)
				b.SetBytes(int64(len(f.pbRaw)))
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					var err error
					dst, err = gateway.RewriteProtobufProtowire(dst[:0], f.pbRaw, meta)
					if err != nil {
						b.Fatal(err)
					}
					benchSink = dst
				}
			})

			b.Run("OmniBufSplice", func(b *testing.B) {
				dst := make([]byte, 0, len(f.omniRaw)+256)
				b.SetBytes(int64(len(f.omniRaw)))
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					dst = gateway.RewriteOmniBuf(dst[:0], f.omniRaw, meta)
					benchSink = dst
				}
			})
		})
	}
}

// BenchmarkJWTAndRewrite measures total gateway middleware CPU work:
// real HS256 JWT verification + claims JSON parse + unpooled body rewrite.
func BenchmarkJWTAndRewrite(b *testing.B) {
	signer, _, tok := benchAuthContext(b)
	fixtures := loadBenchFixtures(b)

	for _, f := range fixtures {
		if f.name == "MediumOrder_SpoofedMeta" {
			continue
		}
		b.Run(f.name, func(b *testing.B) {
			b.Run("ProtobufFull", func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					c, err := signer.Verify(tok)
					if err != nil {
						b.Fatal(err)
					}
					out, err := gateway.RewriteProtobufFull(nil, f.path, f.pbRaw, c.ToUserMetadata())
					if err != nil {
						b.Fatal(err)
					}
					benchSink = out
				}
			})

			b.Run("ProtobufProtowire", func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					c, err := signer.Verify(tok)
					if err != nil {
						b.Fatal(err)
					}
					out, err := gateway.RewriteProtobufProtowire(nil, f.pbRaw, c.ToUserMetadata())
					if err != nil {
						b.Fatal(err)
					}
					benchSink = out
				}
			})

			b.Run("OmniBufSplice", func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					c, err := signer.Verify(tok)
					if err != nil {
						b.Fatal(err)
					}
					benchSink = gateway.RewriteOmniBuf(nil, f.omniRaw, c.ToUserMetadata())
				}
			})
		})
	}
}

// BenchmarkHTTPRoundTrip measures full loopback HTTP requests:
// client -> Auth API Gateway (httputil.ReverseProxy) -> REST backend -> client.
func BenchmarkHTTPRoundTrip(b *testing.B) {
	signer, _, tok := benchAuthContext(b)
	fixtures := loadBenchFixtures(b)
	authHeader := "Bearer " + tok

	backendSrv := httptest.NewServer(backend.NewHandler())
	defer backendSrv.Close()
	upstream, err := url.Parse(backendSrv.URL)
	if err != nil {
		b.Fatal(err)
	}

	modes := []struct {
		label string
		mode  gateway.Mode
		ct    string
	}{
		{"ProtobufFull", gateway.ModeProtobufFull, backend.ContentTypeProtobuf},
		{"ProtobufProtowire", gateway.ModeProtobufProtowire, backend.ContentTypeProtobuf},
		{"OmniBufSplice", gateway.ModeOmniBufSplice, backend.ContentTypeOmniBuf},
	}

	for _, f := range fixtures {
		if f.name == "MediumOrder_SpoofedMeta" || f.name == "LargeEvents_400events" {
			continue
		}
		b.Run(f.name, func(b *testing.B) {
			for _, m := range modes {
				b.Run(m.label, func(b *testing.B) {
					gwSrv := httptest.NewServer(gateway.NewHandler(gateway.Config{
						Upstream:  upstream,
						Signer:    signer,
						Mode:      m.mode,
						Transport: backendSrv.Client().Transport,
					}))
					defer gwSrv.Close()

					client := gwSrv.Client()
					bodyBytes := f.pbRaw
					if m.mode == gateway.ModeOmniBufSplice {
						bodyBytes = f.omniRaw
					}

					b.ReportAllocs()
					b.ResetTimer()
					for b.Loop() {
						req, err := http.NewRequest(http.MethodPost, gwSrv.URL+f.path, bytes.NewReader(bodyBytes))
						if err != nil {
							b.Fatal(err)
						}
						req.Header.Set("Content-Type", m.ct)
						req.Header.Set("Authorization", authHeader)

						resp, err := client.Do(req)
						if err != nil {
							b.Fatal(err)
						}
						_, _ = io.Copy(io.Discard, resp.Body)
						_ = resp.Body.Close()
						if resp.StatusCode != http.StatusOK {
							b.Fatalf("unexpected status %d", resp.StatusCode)
						}
					}
				})
			}
		})
	}
}
