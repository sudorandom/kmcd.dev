package gateway

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"omnibuf-api-gateway/internal/auth"
	"omnibuf-api-gateway/internal/backend"
)

var (
	ErrMalformedBody = errors.New("gateway: malformed request wire body")
	ErrUnknownRoute  = errors.New("gateway: route not registered in gateway schema table")
)

// Mode selects which body-rewriting strategy the auth gateway uses.
type Mode string

const (
	ModeOmniBufSplice     Mode = "omnibuf-splice"
	ModeProtobufFull      Mode = "protobuf-full"
	ModeProtobufProtowire Mode = "protobuf-protowire"
)

const maxGatewayBodyBytes = 4 << 20 // 4 MiB

// Config configures the Auth API Gateway reverse proxy.
type Config struct {
	Upstream  *url.URL
	Signer    *auth.Signer
	Mode      Mode
	Transport http.RoundTripper
}

// NewHandler builds an HTTP reverse-proxy Auth API Gateway.
func NewHandler(cfg Config) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(cfg.Upstream)
			pr.Out.Host = cfg.Upstream.Host
			// Strip the raw JWT; downstream services read UserMetadata from field #15.
			pr.Out.Header.Del("Authorization")
		},
		Transport: cfg.Transport,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.ParseBearerHeader(r.Header.Get("Authorization"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		claims, err := cfg.Signer.Verify(token)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}

		raw, err := io.ReadAll(io.LimitReader(r.Body, maxGatewayBodyBytes+1))
		if err != nil {
			http.Error(w, fmt.Sprintf("read body: %v", err), http.StatusBadRequest)
			return
		}
		if len(raw) > maxGatewayBodyBytes {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}

		ct := normalizeContentType(r.Header.Get("Content-Type"))
		meta := claims.ToUserMetadata()
		var rewritten []byte

		switch cfg.Mode {
		case ModeOmniBufSplice:
			if ct != backend.ContentTypeOmniBuf && ct != backend.ContentTypeOmniBufSelfDescribing {
				http.Error(w, fmt.Sprintf("expected OmniBuf Content-Type, got %q", ct), http.StatusUnsupportedMediaType)
				return
			}
			rewritten = RewriteOmniBuf(nil, raw, meta)

		case ModeProtobufFull:
			if ct != backend.ContentTypeProtobuf {
				http.Error(w, fmt.Sprintf("expected %s Content-Type, got %q", backend.ContentTypeProtobuf, ct), http.StatusUnsupportedMediaType)
				return
			}
			rewritten, err = RewriteProtobufFull(nil, r.URL.Path, raw, meta)

		case ModeProtobufProtowire:
			if ct != backend.ContentTypeProtobuf {
				http.Error(w, fmt.Sprintf("expected %s Content-Type, got %q", backend.ContentTypeProtobuf, ct), http.StatusUnsupportedMediaType)
				return
			}
			rewritten, err = RewriteProtobufProtowire(nil, raw, meta)

		default:
			http.Error(w, fmt.Sprintf("unknown gateway mode %q", cfg.Mode), http.StatusInternalServerError)
			return
		}

		if err != nil {
			if errors.Is(err, ErrUnknownRoute) {
				http.Error(w, err.Error(), http.StatusNotFound)
			} else {
				http.Error(w, err.Error(), http.StatusBadRequest)
			}
			return
		}

		reqCopy := r.Clone(r.Context())
		reqCopy.Body = io.NopCloser(bytes.NewReader(rewritten))
		reqCopy.ContentLength = int64(len(rewritten))
		reqCopy.Header = r.Header.Clone()
		reqCopy.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
		proxy.ServeHTTP(w, reqCopy)
	})
}

func normalizeContentType(ct string) string {
	if semi := strings.IndexByte(ct, ';'); semi >= 0 {
		ct = ct[:semi]
	}
	return strings.TrimSpace(strings.ToLower(ct))
}
