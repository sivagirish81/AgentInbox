package identity

import (
	"context"

	"k8s.io/client-go/kubernetes"
)

type RequestContext struct {
	Namespace string
	RunbookID string
	RequestID string
}

// ClientProvider is the identity boundary for Kubernetes API access. A future
// Teleport implementation can supply a short-lived client without changing adapters.
type ClientProvider interface {
	ClientFor(context.Context, RequestContext) (kubernetes.Interface, error)
}
