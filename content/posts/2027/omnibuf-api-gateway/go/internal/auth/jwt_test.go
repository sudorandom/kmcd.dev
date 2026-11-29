package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestJWTRoundTripAndValidation(t *testing.T) {
	fixedNow := time.Unix(1_760_000_000, 0)
	signer := NewSigner([]byte("super-secret-demo-signing-key")).WithClock(func() time.Time {
		return fixedNow
	})

	want := Claims{
		Sub:      "usr_alice_01",
		TenantID: "acme-corp",
		Email:    "alice@acme.example",
		Roles:    []string{"orders:write", "events:write"},
		JTI:      "tok_019abc",
		Iat:      fixedNow.Unix(),
		Exp:      fixedNow.Add(time.Hour).Unix(),
	}

	tok, err := signer.Sign(want)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	got, err := signer.Verify(tok)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if got.Sub != want.Sub || got.TenantID != want.TenantID || got.Email != want.Email || len(got.Roles) != 2 {
		t.Fatalf("claims mismatch: got %+v, want %+v", got, want)
	}

	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + ".aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := signer.Verify(tampered); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered token err = %v, want ErrInvalidToken", err)
	}

	other := NewSigner([]byte("different-secret")).WithClock(func() time.Time { return fixedNow })
	if _, err := other.Verify(tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong secret err = %v, want ErrInvalidToken", err)
	}

	expiredSigner := NewSigner([]byte("super-secret-demo-signing-key")).WithClock(func() time.Time {
		return fixedNow.Add(2 * time.Hour)
	})
	if _, err := expiredSigner.Verify(tok); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expired token err = %v, want ErrExpiredToken", err)
	}
}
