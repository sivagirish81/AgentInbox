# Integrating Teleport

Teleport-backed Kubernetes identity is planned after v0.1. The production v0.1
adapter uses `rest.InClusterConfig` and the broker ServiceAccount.

The broker's `identity.ClientProvider` interface is the extension point. A future
Teleport implementation should obtain short-lived credentials and return a standard
`kubernetes.Interface` so the diagnostic adapter, runbook policy, bounds, redaction,
and structured result behavior remain unchanged.

Do not place static kubeconfigs, Teleport identity files, SSH keys, or Kubernetes
credentials in the OpenClaw plugin. Do not reintroduce the prototype behavior that
called `tsh` and `kubectl` from the Kubernetes adapter.

The files under `teleport/` remain examples for future role and workload-identity
design. They do not provision or enable a live Teleport integration in v0.1.
