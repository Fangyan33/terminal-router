package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := LoadConfig()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	kubeConfig, err := BuildKubernetesConfig()
	if err != nil {
		logger.Error("build kubernetes config", "error", err)
		os.Exit(1)
	}

	clientset, err := kubernetes.NewForConfig(kubeConfig)
	if err != nil {
		logger.Error("build kubernetes client", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	factory := informers.NewSharedInformerFactoryWithOptions(clientset, 0, informers.WithNamespace(cfg.K8sNamespace))
	podInformer := factory.Core().V1().Pods()
	podSharedInformer := podInformer.Informer()
	factory.Start(ctx.Done())

	logger.Info("waiting for kubernetes informer cache sync", "namespace", cfg.K8sNamespace)
	if !cache.WaitForCacheSync(ctx.Done(), podSharedInformer.HasSynced) {
		logger.Error("kubernetes informer cache sync failed")
		os.Exit(1)
	}
	logger.Info("kubernetes informer cache synced", "namespace", cfg.K8sNamespace)

	resolver := NewKubernetesPodResolver(podInformer.Lister(), cfg.K8sNamespace)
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
