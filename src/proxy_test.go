package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
)

type staticResolver struct {
	ip  netip.Addr
	err error
}

func (r staticResolver) ResolvePodIP(context.Context, string) (netip.Addr, error) {
	return r.ip, r.err
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestServerRejectsMissingJWT(t *testing.T) {
	server := NewServer(testConfig(), staticResolver{}, testLogger())
	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/", nil)
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestServerRejectsPodIPMismatch(t *testing.T) {
	cfg := testConfig()
	resolverIP := netip.MustParseAddr("10.244.1.24")
	server := NewServer(cfg, staticResolver{ip: resolverIP}, testLogger())
	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23")})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestServerReturnsNotFoundForMissingPod(t *testing.T) {
	cfg := testConfig()
	server := NewServer(cfg, staticResolver{err: ErrPodNotFound}, testLogger())
	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23")})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestServerProxiesWhenPodIPMatches(t *testing.T) {
	cfg := testConfig()
	cfg.UpstreamPort = 7681
	ip := netip.MustParseAddr("10.244.1.23")
	server := NewServer(cfg, staticResolver{ip: ip}, testLogger())
	server.proxy.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Forwarded-Host") != "pod-a.example.com" {
			t.Fatalf("missing forwarded host")
		}
		if r.URL.Host != "10.244.1.23:7681" {
			t.Fatalf("got upstream host %q", r.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusAccepted,
			Status:     "202 Accepted",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("proxied")),
			Request:    r,
		}, nil
	})

	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/shell", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, ip.String())})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("got status %d body %q, want %d", rec.Code, string(body), http.StatusAccepted)
	}
	if string(body) != "proxied" {
		t.Fatalf("got body %q", string(body))
	}
}

func TestServerProxiesToJWTProvidedPort(t *testing.T) {
	cfg := testConfig()
	cfg.UpstreamPort = 7681
	ip := netip.MustParseAddr("10.244.1.23")
	server := NewServer(cfg, staticResolver{ip: ip}, testLogger())
	server.proxy.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "10.244.1.23:8080" {
			t.Fatalf("got upstream host %q", r.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusAccepted,
			Status:     "202 Accepted",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("proxied")),
			Request:    r,
		}, nil
	})

	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/shell", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, ip.String()+":8080")})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		body, _ := io.ReadAll(rec.Body)
		t.Fatalf("got status %d body %q, want %d", rec.Code, string(body), http.StatusAccepted)
	}
}

func TestServerProxiesWebSocketUpgradeHeaders(t *testing.T) {
	cfg := testConfig()
	ip := netip.MustParseAddr("10.244.1.23")
	server := NewServer(cfg, staticResolver{ip: ip}, testLogger())
	server.proxy.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !isWebSocketRequest(r) {
			t.Fatalf("upstream request is missing websocket upgrade headers: connection=%q upgrade=%q", r.Header.Get("Connection"), r.Header.Get("Upgrade"))
		}
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Status:     "204 No Content",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    r,
		}, nil
	})

	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, ip.String())})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestServerReturnsServiceUnavailableForResolverError(t *testing.T) {
	cfg := testConfig()
	server := NewServer(cfg, staticResolver{err: errors.New("api down")}, testLogger())
	req := httptest.NewRequest(http.MethodGet, "http://pod-a.example.com/", nil)
	req.AddCookie(&http.Cookie{Name: cfg.JWTCookieName, Value: signedToken(t, cfg.JWTSecret, cfg.JWTPodIPClaim, "10.244.1.23")})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func testConfig() Config {
	return Config{
		ListenAddr:    ":0",
		JWTCookieName: "terminal_token",
		JWTSecret:     "secret",
		JWTPodIPClaim: "pod",
		HostSuffix:    ".example.com",
		K8sNamespace:  "default",
		UpstreamPort:  7681,
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
}
