# Organization Configuration

Organizations configure TeleClaw through Helm values.

```yaml
broker:
  auth:
    enabled: true
    existingSecret: teleclaw-api-token
    secretKey: token

rbac:
  allowedNamespaces:
    - payments
    - observability

persistence:
  enabled: true
  size: 1Gi
```

`rbac.allowedNamespaces` drives both broker policy and namespaced RBAC. An empty list is
rejected. The broker validates the namespace before making a Kubernetes request.

Use `runbooks.source: bundled` with `runbooks.bundled` for chart-managed manifests, or
`runbooks.source: existingConfigMap` and `runbooks.existingConfigMap` for an
organization-managed bundle. Runbooks contain policy, never credentials.

Set `image.repository` and `image.tag` for the organization registry. Configure
`resources`, scheduling values, storage class, and Service annotations through normal
Helm values. NetworkPolicy restricts ingress only by default because API-server
addresses differ across managed Kubernetes distributions; apply organization-specific
egress policy after identifying DNS and API-server destinations.

Keep the Service private. External ingress, TLS, identity-aware proxies, and service
mesh policy are deployment responsibilities in v0.1.
