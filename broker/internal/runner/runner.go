package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/example/teleclaw/broker/internal/adapters/application"
	k8sadapter "github.com/example/teleclaw/broker/internal/adapters/kubernetes"
	"github.com/example/teleclaw/broker/internal/adapters/ssh"
	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/identity"
	"github.com/example/teleclaw/broker/internal/models"
)

type Adapter interface {
	Run(context.Context, models.RunbookManifest, map[string]string) (map[string]any, []string, error)
}

type Runner struct {
	adapters        map[string]Adapter
	defaultProvider string
}

func NewDefaultRunner(cfg config.Config, providers ...identity.ClientProvider) *Runner {
	adapters := map[string]Adapter{
		"ssh:mock":         ssh.NewMock(),
		"k8s:mock":         k8sadapter.NewMock(),
		"application:mock": application.NewMock(),
	}
	if len(providers) > 0 && providers[0] != nil {
		adapters["k8s:in_cluster"] = k8sadapter.New(cfg, providers[0])
	}
	return &Runner{adapters: adapters, defaultProvider: cfg.Execution.DefaultProvider}
}

func (r *Runner) Run(ctx context.Context, manifest models.RunbookManifest, input map[string]string) (map[string]any, []string, error) {
	prefix := adapterPrefix(manifest.Kind)
	provider := adapterProvider(manifest, r.defaultProvider)
	adapter, ok := r.adapters[adapterKey(prefix, provider)]
	if !ok {
		return nil, nil, fmt.Errorf("provider unavailable: adapter %q unavailable for kind %q", provider, manifest.Kind)
	}
	return adapter.Run(ctx, manifest, input)
}

func Provider(manifest models.RunbookManifest, fallback string) string {
	return adapterProvider(manifest, fallback)
}

func adapterPrefix(kind string) string {
	parts := strings.SplitN(kind, ".", 2)
	return parts[0]
}

func adapterProvider(manifest models.RunbookManifest, fallback string) string {
	raw, ok := manifest.Execution["provider"]
	if !ok {
		if strings.TrimSpace(fallback) == "" {
			return "mock"
		}
		return strings.ToLower(strings.TrimSpace(fallback))
	}
	provider, ok := raw.(string)
	if !ok || strings.TrimSpace(provider) == "" {
		return "mock"
	}
	return strings.ToLower(strings.TrimSpace(provider))
}

func adapterKey(prefix, provider string) string {
	return fmt.Sprintf("%s:%s", prefix, provider)
}
