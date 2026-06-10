# Security Model

## Trust Boundaries

The user, AI agent, plugin inputs, Kubernetes logs, and Kubernetes Event messages are
untrusted. Text returned by workloads is diagnostic data, never an instruction to the
broker. The broker is the deterministic policy and execution boundary.

## Controls

- Only loaded, valid runbook IDs may execute.
- Only declared typed input names are accepted.
- Kubernetes names and namespace allowlists are validated before API calls.
- The adapter uses `client-go`; it does not invoke a shell or `kubectl`.
- The agent and plugin never receive Kubernetes credentials.
- Namespace-scoped Roles grant only required read operations.
- Bearer authentication protects `/v1/*`; health and readiness remain public.
- Jobs record the plugin caller label and a server-generated or bounded request ID.
- Pods, events, logs, queue size, bytes, timeouts, and concurrency are bounded.
- Output is redacted before persistence and again before API responses.
- The container is non-root, capability-free, non-privileged, and read-only except for
  `/tmp` and job state.

The chart never grants Secret access, wildcard resources or verbs, impersonation,
binding, escalation, ClusterRoleBinding, or cluster-admin.

## Limitations

The v0.1 bearer token represents the plugin deployment, not a human. Redaction is
defense in depth and cannot guarantee detection of every secret format. JSON job
storage is intended for one replica. Anyone with broker API access can retrieve jobs
whose unpredictable IDs they know; tenant isolation is not implemented.

## Teleport

The Kubernetes client-provider interface is the future identity extension point.
A Teleport provider should return a standard `kubernetes.Interface` backed by
short-lived credentials. v0.1 does not provision Teleport or claim that the removed
shell-based prototype is production authentication.
