package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

var (
	ErrMissingToken = errors.New("missing jwt cookie")
	ErrInvalidToken = errors.New("invalid jwt")
	ErrMissingClaim = errors.New("missing pod ip claim")
	ErrInvalidPodIP = errors.New("invalid pod ip claim")
)

type Authenticator struct {
	CookieName string
	Secret     []byte
	PodIPClaim string
}

func NewAuthenticator(cfg Config) *Authenticator {
	return &Authenticator{
		CookieName: cfg.JWTCookieName,
		Secret:     []byte(cfg.JWTSecret),
		PodIPClaim: cfg.JWTPodIPClaim,
	}
}

func (a *Authenticator) Authenticate(r *http.Request) (netip.Addr, error) {
	cookie, err := r.Cookie(a.CookieName)
	if err != nil {
		return netip.Addr{}, ErrMissingToken
	}

	claims, err := parseHS256JWT(cookie.Value, a.Secret)
	if err != nil {
		return netip.Addr{}, ErrInvalidToken
	}

	raw, ok := claims[a.PodIPClaim]
	if !ok {
		return netip.Addr{}, ErrMissingClaim
	}
	podIP, ok := raw.(string)
	if !ok || podIP == "" {
		return netip.Addr{}, ErrInvalidPodIP
	}
	addr, err := netip.ParseAddr(podIP)
	if err != nil {
		return netip.Addr{}, ErrInvalidPodIP
	}
	return addr, nil
}

func parseHS256JWT(token string, secret []byte) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("jwt must have three parts")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, err
	}
	if header.Alg != "HS256" {
		return nil, fmt.Errorf("unexpected jwt alg %q", header.Alg)
	}

	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := mac.Sum(nil)
	actual, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	if !hmac.Equal(expected, actual) {
		return nil, fmt.Errorf("jwt signature mismatch")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, err
	}
	if exp, ok := numericClaim(claims["exp"]); ok && time.Now().Unix() >= exp {
		return nil, fmt.Errorf("jwt expired")
	}
	if nbf, ok := numericClaim(claims["nbf"]); ok && time.Now().Unix() < nbf {
		return nil, fmt.Errorf("jwt not yet valid")
	}
	return claims, nil
}

func numericClaim(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), true
	case int64:
		return typed, true
	case json.Number:
		number, err := typed.Int64()
		return number, err == nil
	default:
		return 0, false
	}
}
