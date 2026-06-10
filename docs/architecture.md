# TeleClaw Architecture

TeleClaw separates agent intent from infrastructure authority.

1. OpenClaw selects an approved runbook and submits typed inputs.
2. The plugin calls the broker over authenticated HTTP.
3. The broker validates the manifest, input set, namespace, and read-only policy.
4. A bounded worker executes the selected adapter.
5. The Kubernetes adapter obtains a client from the identity-provider boundary.
6. The in-cluster provider uses the pod ServiceAccount and direct `client-go` calls.
7. Results are bounded, structured, redacted, persisted, and exposed through jobs.

The public paths remain `/v1/runbooks`, `/v1/runbooks/execute`, `/v1/jobs/{id}`, and
`/v1/jobs/{id}/logs`. Health and readiness are separate unauthenticated probes.

Mock providers remain for unit tests and local scaffolding. The Kubernetes client
provider can later be implemented with Teleport short-lived identity without changing
the diagnostic adapter or HTTP API. JSON persistence is deliberately single-replica
in v0.1 and can later be replaced behind the store interface.
