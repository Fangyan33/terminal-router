package main

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

type Metrics struct {
	activeConnections     atomic.Int64
	totalRequests         atomic.Uint64
	authFailures          atomic.Uint64
	hostFailures          atomic.Uint64
	podLookupFailures     atomic.Uint64
	podIPMismatchFailures atomic.Uint64
	upstreamFailures      atomic.Uint64
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "terminal_router_active_connections %d\n", m.activeConnections.Load())
	fmt.Fprintf(w, "terminal_router_total_requests %d\n", m.totalRequests.Load())
	fmt.Fprintf(w, "terminal_router_auth_failures_total %d\n", m.authFailures.Load())
	fmt.Fprintf(w, "terminal_router_host_failures_total %d\n", m.hostFailures.Load())
	fmt.Fprintf(w, "terminal_router_pod_lookup_failures_total %d\n", m.podLookupFailures.Load())
	fmt.Fprintf(w, "terminal_router_pod_ip_mismatch_failures_total %d\n", m.podIPMismatchFailures.Load())
	fmt.Fprintf(w, "terminal_router_upstream_failures_total %d\n", m.upstreamFailures.Load())
}
