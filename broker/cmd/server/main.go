package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/example/teleclaw/broker/internal/api"
	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/identity"
	"github.com/example/teleclaw/broker/internal/identity/incluster"
	"github.com/example/teleclaw/broker/internal/manifests"
	"github.com/example/teleclaw/broker/internal/runner"
	"github.com/example/teleclaw/broker/internal/store"
)

var version = "dev"

func main() {
	cfgPath := os.Getenv("TELECLAW_BROKER_CONFIG")
	if cfgPath == "" {
		cfgPath = filepath.Join("configs", "broker.yaml")
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.Auth.Enabled && os.Getenv(cfg.Auth.TokenEnv) == "" {
		log.Fatalf("authentication is enabled but %s is empty", cfg.Auth.TokenEnv)
	}
	manifestIndex, err := manifests.LoadDir(cfg.Runbooks.Directory)
	if err != nil {
		log.Fatalf("load manifests: %v", err)
	}
	if len(manifestIndex.ByID) == 0 {
		log.Fatalf("load manifests: no valid runbooks found in %s", cfg.Runbooks.Directory)
	}
	jobStore, err := store.NewJSONStore(cfg.Store.Path)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	provider := incluster.New(cfg.RequestTimeout(), version, cfg.Kubernetes.QPS, cfg.Kubernetes.Burst)
	if cfg.Execution.DefaultProvider == "in_cluster" {
		if _, err := provider.ClientFor(context.Background(), identity.RequestContext{}); err != nil {
			log.Fatalf("initialize in-cluster Kubernetes provider: %v", err)
		}
	}
	runbookRunner := runner.NewDefaultRunner(cfg, provider)
	app := api.NewServer(cfg, manifestIndex, jobStore, runbookRunner)
	defer app.Close()

	httpServer := &http.Server{
		Addr: cfg.Server.ListenAddress, Handler: app.Routes(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 60 * time.Second,
	}
	shutdownSignal, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownSignal.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("teleclaw broker: graceful shutdown failed: %v", err)
		}
	}()
	log.Printf("teleclaw broker version=%s listening=%s runbooks=%d auth_enabled=%t",
		version, cfg.Server.ListenAddress, len(manifestIndex.ByID), cfg.Auth.Enabled)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}
