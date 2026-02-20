package controlplane

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type TokenClaims struct {
	OrgID string `json:"org"`
	Type  string `json:"type"`
	jwt.RegisteredClaims
}

func issueToken(secret, tokenType, agentID, orgID string, ttl time.Duration, now time.Time) (string, error) {
	claims := TokenClaims{
		OrgID: orgID,
		Type:  tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   agentID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func parseBearerToken(authHeader string) (string, error) {
	parts := strings.Fields(authHeader)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", errors.New("invalid Authorization header format")
	}
	return parts[1], nil
}

func validateAccessToken(secret, rawToken string, now time.Time) (*TokenClaims, error) {
	return validateToken(secret, rawToken, "access", now)
}

func validateRefreshToken(secret, rawToken string, now time.Time) (*TokenClaims, error) {
	return validateToken(secret, rawToken, "refresh", now)
}

func validateToken(secret, rawToken, expectedType string, now time.Time) (*TokenClaims, error) {
	claims := &TokenClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.Type != expectedType {
		return nil, fmt.Errorf("token is not a %s token", expectedType)
	}
	if claims.ExpiresAt == nil || claims.ExpiresAt.Time.Before(now) {
		return nil, errors.New("token expired")
	}
	if claims.Subject == "" || claims.OrgID == "" {
		return nil, errors.New("token missing required claims")
	}
	return claims, nil
}
