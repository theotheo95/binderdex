package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte(strings.Repeat("s", 32))

func TestNewCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := NewCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != CodeDigits || strings.Trim(code, "0123456789") != "" {
			t.Fatalf("code %q is not %d digits", code, CodeDigits)
		}
		seen[code] = true
	}
	if len(seen) < 190 {
		t.Errorf("only %d distinct codes in 200", len(seen))
	}
}

func TestCodes(t *testing.T) {
	codes := NewCodes(testSecret)
	hash := codes.Hash("ash@example.com", "012345")
	if !codes.Check("ash@example.com", "012345", hash) {
		t.Error("right code rejected")
	}
	if codes.Check("ash@example.com", "012346", hash) {
		t.Error("wrong code accepted")
	}
	if codes.Check("misty@example.com", "012345", hash) {
		t.Error("code accepted for another email")
	}
	if NewCodes([]byte(strings.Repeat("t", 32))).Check("ash@example.com", "012345", hash) {
		t.Error("code accepted under another secret")
	}
}

func TestTokens(t *testing.T) {
	tokens, err := NewTokens(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, exp, err := tokens.Issue("user-1")
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) < 59*time.Minute {
		t.Errorf("expiry %v is too soon", exp)
	}
	if sub, err := tokens.Verify(token); err != nil || sub != "user-1" {
		t.Errorf("Verify = %q, %v; want user-1, nil", sub, err)
	}

	t.Run("expired", func(t *testing.T) {
		tokens.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
		defer func() { tokens.now = time.Now }()
		if _, err := tokens.Verify(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want ErrInvalidToken", err)
		}
	})

	t.Run("wrong secret", func(t *testing.T) {
		other, _ := NewTokens([]byte(strings.Repeat("o", 32)), time.Hour)
		if _, err := other.Verify(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want ErrInvalidToken", err)
		}
	})

	t.Run("alg none rejected", func(t *testing.T) {
		unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
			Subject: "attacker", Issuer: issuer, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}).SignedString(jwt.UnsafeAllowNoneSignatureType)
		if _, err := tokens.Verify(unsigned); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want ErrInvalidToken", err)
		}
	})

	t.Run("garbage", func(t *testing.T) {
		if _, err := tokens.Verify("not.a.token"); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want ErrInvalidToken", err)
		}
	})
}

func TestNewTokensRejectsShortSecret(t *testing.T) {
	if _, err := NewTokens([]byte("short"), time.Hour); err == nil {
		t.Error("expected error for short secret")
	}
}
