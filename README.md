# TeleClaw

TeleClaw is a Kubernetes-native execution gateway for AI agents. Install it into an
existing Kubernetes cluster with Helm and expose only organization-approved operational
runbooks. TeleClaw validates every request, executes it using scoped Kubernetes
identity, redacts sensitive output, and returns structured, auditable results.

## Why TeleClaw

Giving an AI agent a kubeconfig or a raw Kubernetes command tool makes the model part
of the infrastructure security boundary. TeleClaw keeps that boundary in deterministic
software:

- OpenClaw interprets user intent.
- TeleClaw enforces and executes approved operations.
- Kubernetes RBAC limits actual infrastructure access.
- Teleport integration is planned as the short-lived identity provider.

Unlike a raw Kubernetes MCP server, TeleClaw does not expose arbitrary API calls,
`kubectl`, shell commands, mutation verbs, or credentials to the agent. Agents choose
an allowlisted runbook and submit typed inputs. The broker validates, authorizes,
executes, redacts, stores, and returns the result.

## Architecture

```mermaid
flowchart LR
    OpenClaw["OpenClaw + TeleClaw plugin"] -->|"Authenticated HTTP"| Service["TeleClaw Service"]
    Service --> Broker["TeleClaw Broker"]
    Broker --> Runbooks["Mounted runbook allowlist"]
    Broker --> Policy["Input + namespace policy"]
    Broker --> Adapter["Kubernetes adapter"]
    Adapter -->|"client-go + ServiceAccount"| API["Kubernetes API"]
    API --> Resources["Deployments, ReplicaSets, Pods, Logs, Events"]
    Adapter --> Redaction["Structured result + redaction"]
    Redaction --> Store["Auditable JSON job store"]
```

## v0.1 Scope

The production workflow is `k8s.release_diagnose`. It reads one Deployment, discovers
its controlled ReplicaSets and Pods, collects relevant Events and bounded unhealthy
container log tails, and generates stable findings without invoking an LLM.

TeleClaw v0.1 is read-only. It does not support exec, delete, patch, restart, rollback,
scale, Secret retrieval, arbitrary selectors, arbitrary shell, CRDs, or remediation.

## Helm Quickstart

```bash
kubectl create namespace teleclaw-system
kubectl -n teleclaw-system create secret generic teleclaw-api-token \
  --from-literal=token='replace-with-a-long-random-token'

helm upgrade --install teleclaw ./charts/teleclaw \
  --namespace teleclaw-system \
  --set broker.auth.existingSecret=teleclaw-api-token \
  --set 'rbac.allowedNamespaces={payments}'
```

See [Helm installation](docs/helm-installation.md) and
[organization configuration](docs/organization-configuration.md).

## Kind Demo

The demo creates a real Kind cluster and diagnoses an intentionally crashing
`payments/payments-api` Deployment through the Kubernetes API:

```bash
make kind-demo
make clean-kind
```

The script also proves that the broker ServiceAccount cannot delete Pods, patch
Deployments, or read Secrets. See [demo instructions](docs/demo.md).

## Local Development

```bash
make setup
make copy-examples
make test
make broker
```

Local example runbooks may use the mock provider. The Helm chart mounts its production
`in_cluster` runbook. Configuration is selected with `TELECLAW_BROKER_CONFIG`; bearer
authentication is explicitly disabled in the local example and enabled by default in
Helm.

## OpenClaw

The plugin preserves these tools:

- `teleclaw_list_runbooks`
- `teleclaw_run_runbook`
- `teleclaw_get_runbook_status`
- `teleclaw_ping`

Set `TELECLAW_BROKER_URL` and `TELECLAW_API_TOKEN` in the OpenClaw runtime. The plugin
never receives Kubernetes credentials. See [OpenClaw integration](docs/integrating-openclaw.md).

## Runbooks

Runbooks are YAML manifests under `runbooks/`. They declare an ID, typed input names,
read-only access, adapter, provider, checks, output, and redaction policy. Unknown IDs
and inputs are rejected. See [adding runbooks](docs/adding-runbooks.md).

## Security

The Helm chart creates one namespaced Role and RoleBinding per allowed namespace. It
grants only `get` and `list` for Deployments, ReplicaSets, Pods, Pod logs, and Events.
The pod runs as non-root with a read-only root filesystem, no privilege escalation,
all Linux capabilities dropped, and RuntimeDefault seccomp.

Redaction and bounded output are defense in depth, not a perfect secret-detection
guarantee. Full trust boundaries and residual risks are in
[the security model](docs/security-model.md).

## Limitations

- JSON persistence supports one broker replica only.
- Authentication is one organization-level bearer token, not per-human identity.
- Kubernetes access is in-cluster ServiceAccount identity.
- Event availability depends on cluster retention.
- NetworkPolicy API-server egress varies by cluster and is not restricted by default.
- Prometheus metrics and live Teleport-backed Kubernetes identity are deferred.

## Roadmap

v0.2 priorities are short-lived Teleport Kubernetes identity, a durable multi-replica
store, richer authentication and caller identity, Prometheus metrics, signed runbook
bundles, and broader read-only diagnostic runbooks.

## License

MIT. See [LICENSE](LICENSE).
