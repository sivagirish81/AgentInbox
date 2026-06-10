package incluster

import (
	"context"
	"fmt"
	"time"

	"github.com/example/teleclaw/broker/internal/identity"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type Provider struct {
	timeout   time.Duration
	userAgent string
	qps       float32
	burst     int
	configFn  func() (*rest.Config, error)
}

func New(timeout time.Duration, version string, qps float32, burst int) *Provider {
	return &Provider{
		timeout: timeout, userAgent: "teleclaw/" + version, qps: qps, burst: burst,
		configFn: rest.InClusterConfig,
	}
}

func (p *Provider) ClientFor(_ context.Context, _ identity.RequestContext) (kubernetes.Interface, error) {
	cfg, err := p.configFn()
	if err != nil {
		return nil, fmt.Errorf("load in-cluster Kubernetes identity: %w", err)
	}
	cfg.Timeout = p.timeout
	cfg.UserAgent = p.userAgent
	cfg.QPS = p.qps
	cfg.Burst = p.burst
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}
	return client, nil
}
