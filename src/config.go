package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr         string
	JWTCookieName      string
	JWTSecret          string
	JWTPodIPClaim      string
	HostSuffix         string
	K8sNamespace       string
	K8sAPIServer       string
	K8sBearerToken     string
	K8sBearerTokenFile string
	K8sCAFile          string
	K8sSkipTLSVerify   bool
	UpstreamPort       int
	PodCacheTTL        time.Duration
}

func LoadConfig() (Config, error) {
	cfg := Config{
		ListenAddr:         getEnv("LISTEN_ADDR", ":8080"),
		JWTCookieName:      getEnv("JWT_COOKIE_NAME", "terminal_token"),
		JWTSecret:          os.Getenv("JWT_HS256_SECRET"),
		JWTPodIPClaim:      getEnv("JWT_POD_IP_CLAIM", "pod"),
		HostSuffix:         normalizeSuffix(os.Getenv("HOST_DOMAIN_SUFFIX")),
		K8sNamespace:       getEnv("K8S_NAMESPACE", "default"),
		K8sAPIServer:       getEnv("K8S_API_SERVER", defaultK8sAPIServer()),
		K8sBearerToken:     os.Getenv("K8S_BEARER_TOKEN"),
		K8sBearerTokenFile: getEnv("K8S_BEARER_TOKEN_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/token"),
		K8sCAFile:          getEnv("K8S_CA_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"),
		K8sSkipTLSVerify:   getEnvBool("K8S_INSECURE_SKIP_TLS_VERIFY", false),
		UpstreamPort:       getEnvInt("UPSTREAM_PORT", 7681),
		PodCacheTTL:        getEnvDuration("POD_CACHE_TTL", 5*time.Second),
	}

	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_HS256_SECRET is required")
	}
	if cfg.JWTCookieName == "" {
		return Config{}, fmt.Errorf("JWT_COOKIE_NAME is required")
	}
	if cfg.K8sNamespace == "" {
		return Config{}, fmt.Errorf("K8S_NAMESPACE is required")
	}
	if cfg.K8sAPIServer == "" {
		return Config{}, fmt.Errorf("K8S_API_SERVER is required outside in-cluster environments")
	}
	if cfg.UpstreamPort <= 0 || cfg.UpstreamPort > 65535 {
		return Config{}, fmt.Errorf("UPSTREAM_PORT must be between 1 and 65535")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return value
}

func getEnvBool(key string, fallback bool) bool {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func defaultK8sAPIServer() string {
	host := os.Getenv("KUBERNETES_SERVICE_HOST")
	if host == "" {
		return ""
	}
	port := getEnv("KUBERNETES_SERVICE_PORT_HTTPS", getEnv("KUBERNETES_SERVICE_PORT", "443"))
	return "https://" + host + ":" + port
}

func normalizeSuffix(suffix string) string {
	suffix = strings.TrimSpace(strings.ToLower(suffix))
	if suffix == "" {
		return ""
	}
	if !strings.HasPrefix(suffix, ".") {
		suffix = "." + suffix
	}
	return suffix
}
