# Helm Installation

## Prerequisites

Use Kubernetes 1.27 or newer, Helm 3, an image registry reachable by the cluster, and
permission to create a ServiceAccount plus Roles and RoleBindings in target namespaces.

## Install

```bash
kubectl create namespace teleclaw-system
kubectl -n teleclaw-system create secret generic teleclaw-api-token \
  --from-literal=token='replace-with-a-long-random-token'

helm upgrade --install teleclaw ./charts/teleclaw \
  --namespace teleclaw-system \
  --set broker.auth.existingSecret=teleclaw-api-token \
  --set 'rbac.allowedNamespaces={payments}'
```

Verify:

```bash
kubectl -n teleclaw-system rollout status deployment/teleclaw-teleclaw
kubectl -n teleclaw-system port-forward service/teleclaw-teleclaw 8080:8080
curl http://127.0.0.1:8080/readyz
curl -H "Authorization: Bearer $TELECLAW_API_TOKEN" \
  http://127.0.0.1:8080/v1/runbooks
```

## Upgrade And Uninstall

```bash
helm upgrade teleclaw ./charts/teleclaw \
  --namespace teleclaw-system -f organization-values.yaml
helm uninstall teleclaw --namespace teleclaw-system
```

Generated development authentication Secrets use Helm `lookup` and a keep annotation
so upgrades do not rotate the token. Production installations should create and manage
an existing Secret instead. Review retained Secrets and PVCs during uninstall.

## Production Recommendations

Pin an immutable image tag or digest, use an existing authentication Secret, restrict
allowed namespaces, configure resource limits and ingress controls, enable durable
storage, back up job state as needed, and keep `replicaCount: 1` while using JSON
storage. Expose the ClusterIP through an authenticated private ingress or service mesh
rather than a public unauthenticated endpoint.
