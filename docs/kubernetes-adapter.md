# Kubernetes Adapter

`k8s.release_diagnose` accepts `namespace`, `workload`, and optional `container`.
The adapter retrieves the exact Deployment, converts its trusted LabelSelector, lists
matching ReplicaSets and filters them by controller UID, then lists Pods and filters
them by ReplicaSet owner UID. Caller-provided selectors are not accepted.

The structured result contains deployment rollout fields, controlled ReplicaSets,
deterministically sorted Pods, stable findings, relevant Events, bounded logs,
truncation flags, partial failures, a deterministic summary, and collection time.

Events are filtered by involved-object UID and sorted newest first. Unhealthy pod logs
use `TailLines`, timestamps, request timeouts, a maximum byte count per pod, and no
follow/streaming behavior. The adapter prefers a failing container and requests
previous logs when restart state indicates they are available. Log failures are
recorded as partial failures instead of failing the complete diagnostic.

Required RBAC:

```yaml
apiGroups: ["apps"]
resources: ["deployments", "replicasets"]
verbs: ["get", "list"]
---
apiGroups: [""]
resources: ["pods", "pods/log", "events"]
verbs: ["get", "list"]
```

The adapter never reads Secrets, environment variable values, or ServiceAccount token
contents. It does not execute `kubectl` or a shell.
