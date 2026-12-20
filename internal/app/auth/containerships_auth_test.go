package auth

import (
	"context"
	"errors"
	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"strings"
	"testing"
	"time"
)

func TestJWTValidationAndRevocation(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	defer client.Close()
	key := []byte(strings.Repeat("k", 32))
	service, err := New(key, RedisBlacklist{client}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	raw, claims, err := service.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := service.Validate(ctx, raw); err != nil || parsed.Subject != "42" {
		t.Fatal("valid token rejected", err)
	}
	if err := service.Logout(ctx, claims); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Validate(ctx, raw); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked JWT accepted", err)
	}
	if ttl := server.TTL("containerships:blacklist:" + claims.ID); ttl <= 0 || ttl > time.Hour {
		t.Fatal("revocation TTL is not bounded by JWT expiry", ttl)
	}
	if value, _ := server.Get("containerships:blacklist:" + claims.ID); value != "42" {
		t.Fatal("blacklist user not stored")
	}
	for _, kind := range []string{"expired", "wrong-key", "wrong-issuer", "wrong-audience", "missing-expiry", "missing-jti", "invalid-user", "none"} {
		t.Run(kind, func(t *testing.T) {
			_, c, _ := service.Issue(42)
			signingKey := key
			method := jwt.SigningMethod(jwt.SigningMethodHS256)
			switch kind {
			case "expired":
				c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
			case "wrong-key":
				signingKey = []byte(strings.Repeat("x", 32))
			case "wrong-issuer":
				c.Issuer = "attacker"
			case "wrong-audience":
				c.Audience = jwt.ClaimStrings{"other"}
			case "missing-expiry":
				c.ExpiresAt = nil
			case "missing-jti":
				c.ID = ""
			case "invalid-user":
				c.Subject = "0"
			case "none":
				method = jwt.SigningMethodNone
			}
			var token string
			if kind == "none" {
				token, _ = jwt.NewWithClaims(method, c).SignedString(jwt.UnsafeAllowNoneSignatureType)
			} else {
				token, _ = jwt.NewWithClaims(method, c).SignedString(signingKey)
			}
			if _, err := service.Validate(ctx, token); !errors.Is(err, ErrUnauthorized) {
				t.Fatal("invalid JWT accepted", err)
			}
		})
	}
	server.Close()
	raw, _, _ = service.Issue(42)
	if _, err := service.Validate(ctx, raw); !errors.Is(err, ErrUnavailable) {
		t.Fatal("Redis failure did not fail closed", err)
	}
}
