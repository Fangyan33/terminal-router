package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAuthenticateCookieJWT(t *testing.T) {
	cfg := testConfig()
	auth := NewAuthenticator(cfg)
	token := signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: token})

	got, err := auth.Authenticate(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Addr.String() != "10.244.1.23" {
		t.Fatalf("got addr %q", got.Addr.String())
	}
	if got.HasPort {
		t.Fatalf("got HasPort=true, want false")
	}
}

func TestAuthenticateCookieJWTWithPort(t *testing.T) {
	cfg := testConfig()
	auth := NewAuthenticator(cfg)
	token := signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23:8080")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: token})

	got, err := auth.Authenticate(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Addr.String() != "10.244.1.23" {
		t.Fatalf("got addr %q", got.Addr.String())
	}
	if !got.HasPort {
		t.Fatalf("got HasPort=false, want true")
	}
	if got.Port != 8080 {
		t.Fatalf("got port %d, want 8080", got.Port)
	}
}

func TestAuthenticateRejectsMissingCookie(t *testing.T) {
	auth := NewAuthenticator(testConfig())
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	if _, err := auth.Authenticate(req); err != ErrMissingToken {
		t.Fatalf("got %v, want %v", err, ErrMissingToken)
	}
}

func TestAuthenticateRejectsInvalidPodAddress(t *testing.T) {
	cfg := testConfig()
	auth := NewAuthenticator(cfg)
	token := signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23:not-a-port")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: token})

	if _, err := auth.Authenticate(req); err != ErrInvalidPodIP {
		t.Fatalf("got %v, want %v", err, ErrInvalidPodIP)
	}
}

func signedToken(t *testing.T, secret, claim, podIP string) string {
	t.Helper()
	header := map[string]any{"alg": "HS256", "typ": "JWT"}
	payload := map[string]any{
		claim: podIP,
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	segments := []string{base64JSON(t, header), base64JSON(t, payload)}
	signingInput := strings.Join(segments, ".")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signingInput))
	segments = append(segments, base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
	return strings.Join(segments, ".")
}

func base64JSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal jwt segment: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}
