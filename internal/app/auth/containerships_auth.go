package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

var ErrUnauthorized = errors.New("требуется действующий JWT")
var ErrUnavailable = errors.New("Redis недоступен")

type Blacklist interface {
	Revoked(context.Context, string) (bool, error)
	Revoke(context.Context, string, string, time.Duration) error
}
type RedisBlacklist struct{ Client *redis.Client }

func (r RedisBlacklist) Revoked(ctx context.Context, id string) (bool, error) {
	count, err := r.Client.Exists(ctx, "containerships:blacklist:"+id).Result()
	return count > 0, err
}
func (r RedisBlacklist) Revoke(ctx context.Context, id, user string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	return r.Client.Set(ctx, "containerships:blacklist:"+id, user, ttl).Err()
}

type Claims struct{ jwt.RegisteredClaims }
type Service struct {
	key       []byte
	blacklist Blacklist
	ttl       time.Duration
}

func New(key []byte, blacklist Blacklist, ttl time.Duration) (*Service, error) {
	if len(key) < 32 || blacklist == nil || ttl <= 0 {
		return nil, errors.New("JWT_SECRET должен содержать не менее 32 байт; blacklist и TTL обязательны")
	}
	return &Service{key: key, blacklist: blacklist, ttl: ttl}, nil
}
func LocalSecret() ([]byte, error) {
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		return []byte(secret), nil
	}
	// Persist a random key across local restarts. Never commit this directory.
	path := filepath.Join(".local", "jwt-secret")
	if secret, err := os.ReadFile(path); err == nil {
		return secret, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	secret := []byte(hex.EncodeToString(random))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if _, err = file.Write(secret); err != nil {
		return nil, err
	}
	return secret, nil
}
func (s *Service) Issue(userID int64) (string, *Claims, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", nil, err
	}
	now := time.Now()
	claims := &Claims{jwt.RegisteredClaims{Issuer: "containership", Audience: jwt.ClaimStrings{"containership-spa"}, Subject: strconv.FormatInt(userID, 10), ID: hex.EncodeToString(random), IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	return token, claims, err
}
func (s *Service) Validate(ctx context.Context, raw string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) { return s.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("containership"), jwt.WithAudience("containership-spa"), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || !token.Valid || claims.ID == "" {
		return nil, ErrUnauthorized
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 32)
	if err != nil || id == 0 {
		return nil, ErrUnauthorized
	}
	revoked, err := s.blacklist.Revoked(ctx, claims.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if revoked {
		return nil, ErrUnauthorized
	}
	return claims, nil
}
func (s *Service) Logout(ctx context.Context, claims *Claims) error {
	return s.blacklist.Revoke(ctx, claims.ID, claims.Subject, time.Until(claims.ExpiresAt.Time))
}
func Bearer(header string) string {
	fields := strings.Fields(header)
	if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
		return fields[1]
	}
	return ""
}
