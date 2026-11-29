package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	gatewayv1 "omnibuf-api-gateway/gen/gateway/v1"
)

var (
	ErrMissingToken   = errors.New("auth: missing bearer token")
	ErrInvalidToken   = errors.New("auth: invalid jwt")
	ErrExpiredToken   = errors.New("auth: jwt expired")
	ErrInvalidSubject = errors.New("auth: jwt missing sub or tenant_id")
)

const hs256HeaderB64 = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" // {"alg":"HS256","typ":"JWT"}

// Claims represents the verified JWT payload carried by incoming client requests.
type Claims struct {
	Sub      string   `json:"sub"`
	TenantID string   `json:"tenant_id"`
	Email    string   `json:"email"`
	Roles    []string `json:"roles"`
	JTI      string   `json:"jti"`
	Iat      int64    `json:"iat"`
	Exp      int64    `json:"exp"`
}

// ToUserMetadata converts verified JWT claims into the gateway-injected UserMetadata message.
func (c Claims) ToUserMetadata() *gatewayv1.UserMetadata {
	roles := make([]string, len(c.Roles))
	copy(roles, c.Roles)
	return &gatewayv1.UserMetadata{
		UserId:              c.Sub,
		TenantId:            c.TenantID,
		Email:               c.Email,
		Roles:               roles,
		AuthenticatedAtUnix: c.Iat,
		TokenId:             c.JTI,
	}
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// Signer signs and verifies HS256 JWTs using pure Go standard library crypto.
type Signer struct {
	secret []byte
	now    func() time.Time
}

// NewSigner creates an HS256 JWT signer/verifier with the provided HMAC secret.
func NewSigner(secret []byte) *Signer {
	cp := make([]byte, len(secret))
	copy(cp, secret)
	return &Signer{
		secret: cp,
		now:    time.Now,
	}
}

// WithClock overrides the clock used for expiration checks (useful in tests).
func (s *Signer) WithClock(now func() time.Time) *Signer {
	s.now = now
	return s
}

// Sign encodes and signs claims as an HS256 compact JWT string.
func (s *Signer) Sign(claims Claims) (string, error) {
	if claims.Sub == "" || claims.TenantID == "" {
		return "", ErrInvalidSubject
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("auth: marshal claims: %w", err)
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := hs256HeaderB64 + "." + payloadB64

	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signingInput))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sigB64, nil
}

// Verify checks the HS256 signature, header algorithm, and expiration of token.
func (s *Signer) Verify(token string) (Claims, error) {
	dot1 := strings.IndexByte(token, '.')
	if dot1 <= 0 {
		return Claims{}, ErrInvalidToken
	}
	rest := token[dot1+1:]
	dot2Rel := strings.IndexByte(rest, '.')
	if dot2Rel <= 0 || strings.IndexByte(rest[dot2Rel+1:], '.') >= 0 {
		return Claims{}, ErrInvalidToken
	}
	headerB64 := token[:dot1]
	payloadB64 := rest[:dot2Rel]
	sigB64 := rest[dot2Rel+1:]
	if len(sigB64) == 0 {
		return Claims{}, ErrInvalidToken
	}

	if headerB64 != hs256HeaderB64 {
		headerJSON, err := base64.RawURLEncoding.DecodeString(headerB64)
		if err != nil {
			return Claims{}, ErrInvalidToken
		}
		var hdr jwtHeader
		if err := json.Unmarshal(headerJSON, &hdr); err != nil || hdr.Alg != "HS256" {
			return Claims{}, ErrInvalidToken
		}
	}

	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}

	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(token[:dot1+1+dot2Rel]))
	var expectedBuf [sha256.Size]byte
	expectedSig := mac.Sum(expectedBuf[:0])
	if !hmac.Equal(gotSig, expectedSig) {
		return Claims{}, ErrInvalidToken
	}

	payloadJSON, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if claims.Sub == "" || claims.TenantID == "" {
		return Claims{}, ErrInvalidSubject
	}
	if claims.Exp <= 0 || s.now().Unix() >= claims.Exp {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}

// ParseBearerHeader extracts the raw token from an Authorization: Bearer <token> header.
func ParseBearerHeader(header string) (string, error) {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", ErrMissingToken
	}
	tok := strings.TrimSpace(header[len(prefix):])
	if tok == "" {
		return "", ErrMissingToken
	}
	return tok, nil
}
