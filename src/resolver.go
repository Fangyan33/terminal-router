package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

var (
	ErrPodNotFound = errors.New("pod not found")
	ErrPodNoIP     = errors.New("pod has no ip")
)

type PodResolver interface {
	ResolvePodIP(ctx context.Context, podName string) (netip.Addr, error)
}

type KubernetesPodResolver struct {
	apiServer string
	namespace string
	token     string
	client    *http.Client
	ttl       time.Duration

	mu    sync.RWMutex
	cache map[string]podCacheEntry
}

type podCacheEntry struct {
	ip        netip.Addr
	expiresAt time.Time
}

func NewKubernetesPodResolver(cfg Config, client *http.Client, token string) *KubernetesPodResolver {
	return &KubernetesPodResolver{
		apiServer: cfg.K8sAPIServer,
		namespace: cfg.K8sNamespace,
		token:     token,
		client:    client,
		ttl:       cfg.PodCacheTTL,
		cache:     make(map[string]podCacheEntry),
	}
}

func (r *KubernetesPodResolver) ResolvePodIP(ctx context.Context, podName string) (netip.Addr, error) {
	if ip, ok := r.getCached(podName); ok {
		return ip, nil
	}

	podIP, err := r.fetchPodIP(ctx, podName)
	if err != nil {
		return netip.Addr{}, err
	}
	r.setCached(podName, podIP)
	return podIP, nil
}

func (r *KubernetesPodResolver) getCached(podName string) (netip.Addr, bool) {
	if r.ttl <= 0 {
		return netip.Addr{}, false
	}
	r.mu.RLock()
	entry, ok := r.cache[podName]
	r.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return netip.Addr{}, false
	}
	return entry.ip, true
}

func (r *KubernetesPodResolver) setCached(podName string, ip netip.Addr) {
	if r.ttl <= 0 {
		return
	}
	r.mu.Lock()
	r.cache[podName] = podCacheEntry{ip: ip, expiresAt: time.Now().Add(r.ttl)}
	r.mu.Unlock()
}

func (r *KubernetesPodResolver) fetchPodIP(ctx context.Context, podName string) (netip.Addr, error) {
	if r.apiServer == "" {
		return netip.Addr{}, fmt.Errorf("K8S_API_SERVER is required outside in-cluster environments")
	}
	apiURL, err := url.Parse(r.apiServer)
	if err != nil {
		return netip.Addr{}, err
	}
	apiURL.Path = path.Join("/api/v1/namespaces", r.namespace, "pods", podName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL.String(), nil)
	if err != nil {
		return netip.Addr{}, err
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return netip.Addr{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return netip.Addr{}, ErrPodNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return netip.Addr{}, fmt.Errorf("kubernetes api status %d: %s", resp.StatusCode, string(body))
	}

	var pod struct {
		Status struct {
			PodIP string `json:"podIP"`
		} `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&pod); err != nil {
		return netip.Addr{}, err
	}
	if pod.Status.PodIP == "" {
		return netip.Addr{}, ErrPodNoIP
	}
	ip, err := netip.ParseAddr(pod.Status.PodIP)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("parse pod ip: %w", err)
	}
	return ip, nil
}

func BuildKubernetesHTTPClient(cfg Config) (*http.Client, string, error) {
	token := cfg.K8sBearerToken
	if token == "" && cfg.K8sBearerTokenFile != "" {
		tokenBytes, err := os.ReadFile(cfg.K8sBearerTokenFile)
		if err == nil {
			token = strings.TrimSpace(string(tokenBytes))
		}
	}

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.K8sSkipTLSVerify {
		tlsConfig.InsecureSkipVerify = true
	} else if cfg.K8sCAFile != "" {
		caBytes, err := os.ReadFile(cfg.K8sCAFile)
		if err == nil {
			pool, err := x509.SystemCertPool()
			if err != nil {
				pool = x509.NewCertPool()
			}
			pool.AppendCertsFromPEM(caBytes)
			tlsConfig.RootCAs = pool
		}
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:       tlsConfig,
			MaxIdleConns:          128,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
	}
	return client, token, nil
}
