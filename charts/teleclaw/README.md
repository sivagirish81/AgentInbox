# TeleClaw Helm Chart

This chart installs the single-replica TeleClaw v0.1 broker with an in-cluster
ServiceAccount, namespace-scoped read-only RBAC, mounted runbooks, bearer
authentication, and optional persistent JSON job storage.

Production installations should provide `broker.auth.existingSecret`, pin an image
digest or immutable tag, set resource limits, and restrict NetworkPolicy ingress.
The v0.1 JSON store is not safe for active-active replicas.
