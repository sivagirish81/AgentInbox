# Threat Model

Primary risks include prompt-driven scope expansion, arbitrary command execution,
credential leakage, over-permissioned Kubernetes access, malicious workload output,
unbounded diagnostics, and unaudited requests.

TeleClaw controls these risks with a manifest allowlist, exact input validation,
namespace policy before API access, direct typed Kubernetes clients, namespaced
read-only RBAC, bearer authentication, bounded workers and output, recursive redaction,
request/audit metadata, and a hardened non-root container.

The AI agent, plugin input, log text, and Event messages are untrusted. TeleClaw never
treats diagnostic text as instructions and never returns ServiceAccount tokens or
retrieves Secrets.

Residual risks include incomplete redaction, organization token sharing, compromised
broker pods, overly broad namespace choices, and single-node JSON storage. See
`docs/security-model.md` for the detailed v0.1 boundary and limitations.
