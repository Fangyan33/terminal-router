package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type contextKey string

const upstreamURLKey contextKey = "upstreamURL"

type Server struct {
	cfg       Config
	auth      *Authenticator
	resolver  PodResolver
	proxy     *httputil.ReverseProxy
	metrics   *Metrics
	logger    *slog.Logger
	transport http.RoundTripper
}

func NewServer(cfg Config, resolver PodResolver, logger *slog.Logger) *Server {
	metrics := &Metrics{}
	server := &Server{
		cfg:      cfg,
		auth:     NewAuthenticator(cfg),
		resolver: resolver,
		metrics:  metrics,
		logger:   logger,
		transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConns:          1024,
			MaxIdleConnsPerHost:   256,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			ForceAttemptHTTP2:     false,
		},
	}
	server.proxy = server.buildProxy()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/healthz":
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		return
	case "/metrics":
		s.metrics.ServeHTTP(w, r)
		return
	}

	s.metrics.totalRequests.Add(1)
	started := time.Now()

	podName, err := ExtractPodNameFromHost(r.Host, s.cfg.HostSuffix)
	if err != nil {
		s.metrics.hostFailures.Add(1)
		http.Error(w, "invalid host", http.StatusBadRequest)
		return
	}

	jwtPodAddress, err := s.auth.Authenticate(r)
	if err != nil {
		s.metrics.authFailures.Add(1)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	k8sPodIP, err := s.resolver.ResolvePodIP(r.Context(), podName)
	if err != nil {
		s.metrics.podLookupFailures.Add(1)
		status := http.StatusServiceUnavailable
		if errors.Is(err, ErrPodNotFound) {
			status = http.StatusNotFound
		}
		http.Error(w, http.StatusText(status), status)
		return
	}

	if jwtPodAddress.Addr.Compare(k8sPodIP) != 0 {
		s.metrics.podIPMismatchFailures.Add(1)
		s.logger.Warn("pod ip mismatch", "pod", podName, "jwt_ip", jwtPodAddress.Addr.String(), "k8s_ip", k8sPodIP.String())
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	upstreamPort := uint16(s.cfg.UpstreamPort)
	if jwtPodAddress.HasPort {
		upstreamPort = jwtPodAddress.Port
	}
	target := &url.URL{
		Scheme: "http",
		Host:   netip.AddrPortFrom(k8sPodIP, upstreamPort).String(),
	}
	ctx := context.WithValue(r.Context(), upstreamURLKey, target)

	s.metrics.activeConnections.Add(1)
	defer func() {
		s.metrics.activeConnections.Add(-1)
		s.logger.Info("proxied request", "pod", podName, "upstream", target.Host, "method", r.Method, "path", r.URL.Path, "duration", time.Since(started).String())
	}()

	s.proxy.ServeHTTP(w, r.WithContext(ctx))
}

func (s *Server) buildProxy() *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			target, _ := pr.In.Context().Value(upstreamURLKey).(*url.URL)
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)
			pr.Out.Header.Set("X-Forwarded-Proto", forwardedProto(pr.In))
		},
		Transport:     s.transport,
		FlushInterval: -1,
		ModifyResponse: func(res *http.Response) error {
			if isWebSocketRequest(res.Request) || res.StatusCode == http.StatusSwitchingProtocols {
				s.logger.Info("upstream websocket response", "status", res.StatusCode, "upstream", res.Request.URL.Host, "path", res.Request.URL.Path)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			s.metrics.upstreamFailures.Add(1)
			upstream := ""
			if r.URL != nil {
				upstream = r.URL.Host
			}
			s.logger.Warn("upstream proxy error", "error", err, "method", r.Method, "path", r.URL.Path, "upstream", upstream, "websocket", isWebSocketRequest(r))
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		},
	}
}

func forwardedProto(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if r.URL.Scheme != "" {
		return r.URL.Scheme
	}
	return "http"
}

func isWebSocketRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return headerHasToken(r.Header, "Connection", "upgrade") && strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

func headerHasToken(header http.Header, key, token string) bool {
	for _, value := range header.Values(key) {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}
