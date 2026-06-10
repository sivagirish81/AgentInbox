#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHART="$ROOT_DIR/charts/teleclaw"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

helm lint "$CHART"
helm template teleclaw "$CHART" >"$TMP_DIR/default.yaml"
helm template teleclaw "$CHART" \
  --set broker.auth.existingSecret=existing-auth >"$TMP_DIR/existing-secret.yaml"
helm template teleclaw "$CHART" \
  --set runbooks.source=existingConfigMap \
  --set runbooks.existingConfigMap=organization-runbooks >"$TMP_DIR/existing-runbooks.yaml"
helm template teleclaw "$CHART" \
  --set 'rbac.allowedNamespaces={payments,observability}' >"$TMP_DIR/multiple-namespaces.yaml"
helm template teleclaw "$CHART" \
  --set persistence.enabled=false >"$TMP_DIR/no-pvc.yaml"

grep -q 'runAsNonRoot: true' "$TMP_DIR/default.yaml"
grep -q 'readOnlyRootFilesystem: true' "$TMP_DIR/default.yaml"
grep -q 'namespace: payments' "$TMP_DIR/multiple-namespaces.yaml"
grep -q 'namespace: observability' "$TMP_DIR/multiple-namespaces.yaml"
! grep -q '^kind: ClusterRoleBinding$' "$TMP_DIR/default.yaml"
! grep -Eq 'verbs:.*"\*"|resources:.*"\*"' "$TMP_DIR/default.yaml"
! grep -q '^kind: PersistentVolumeClaim$' "$TMP_DIR/no-pvc.yaml"

if helm template teleclaw "$CHART" --set replicaCount=2 >/dev/null 2>&1; then
  echo "ERROR: values schema accepted replicaCount=2"
  exit 1
fi

echo "Helm smoke tests passed."
