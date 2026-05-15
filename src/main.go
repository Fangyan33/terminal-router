package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := LoadConfig()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	k8sHTTPClient, token, err := BuildKubernetesHTTPClient(cfg)
	if err != nil {
		logger.Error("build kubernetes http client", "error", err)
		os.Exit(1)
	}

	resolver := NewKubernetesPodResolver(cfg, k8sHTTPClient, token)
	server := NewServer(cfg, resolver, logger)

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           server,
		ReadHeaderTimeout: 10 * time.Second,
	}

	logger.Info("terminal-router listening", "addr", cfg.ListenAddr, "namespace", cfg.K8sNamespace, "upstream_port", cfg.UpstreamPort)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("http server stopped", "error", err)
		os.Exit(1)
	}
}
