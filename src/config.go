package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ListenAddr    string
	JWTCookieName string
	JWTSecret     string
	JWTPodIPClaim string
	HostSuffix    string
	K8sNamespace  string
	UpstreamPort  int
}

func LoadConfig() (Config, error) {
	cfg := Config{
		ListenAddr:    getEnv("LISTEN_ADDR", ":8080"),
		JWTCookieName: getEnv("JWT_COOKIE_NAME", "terminal_token"),
		JWTSecret:     os.Getenv("JWT_HS256_SECRET"),
		JWTPodIPClaim: getEnv("JWT_POD_IP_CLAIM", "pod"),
		HostSuffix:    normalizeSuffix(os.Getenv("HOST_DOMAIN_SUFFIX")),
		K8sNamespace:  getEnv("K8S_NAMESPACE", "default"),
		UpstreamPort:  getEnvInt("UPSTREAM_PORT", 7681),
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
