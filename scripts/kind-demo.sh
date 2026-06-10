#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLUSTER_NAME="${TELECLAW_KIND_CLUSTER:-teleclaw}"
SYSTEM_NAMESPACE="teleclaw-system"
TOKEN="${TELECLAW_API_TOKEN:-teleclaw-kind-demo-token}"

if [[ "${1:-}" == "cleanup" ]]; then
  kind delete cluster --name "$CLUSTER_NAME"
  exit 0
fi

for tool in docker kind kubectl helm curl; do
  command -v "$tool" >/dev/null || { echo "Missing required tool: $tool"; exit 1; }
done

if ! kind get clusters | grep -qx "$CLUSTER_NAME"; then
  kind create cluster --name "$CLUSTER_NAME" --config "$ROOT_DIR/examples/kind/cluster.yaml"
fi

docker build -f "$ROOT_DIR/broker/Dockerfile" -t teleclaw-broker:dev "$ROOT_DIR"
kind load docker-image teleclaw-broker:dev --name "$CLUSTER_NAME"

kubectl apply -f "$ROOT_DIR/examples/failing-app/namespace.yaml"
kubectl apply -f "$ROOT_DIR/examples/failing-app/deployment.yaml"
kubectl apply -f "$ROOT_DIR/examples/failing-app/service.yaml"
kubectl create namespace "$SYSTEM_NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
kubectl -n "$SYSTEM_NAMESPACE" create secret generic teleclaw-api-token \
  --from-literal=token="$TOKEN" --dry-run=client -o yaml | kubectl apply -f -

helm upgrade --install teleclaw "$ROOT_DIR/charts/teleclaw" \
  --namespace "$SYSTEM_NAMESPACE" \
  -f "$ROOT_DIR/examples/kind/values.yaml"
kubectl -n "$SYSTEM_NAMESPACE" rollout restart deployment/teleclaw-teleclaw
kubectl -n "$SYSTEM_NAMESPACE" rollout status deployment/teleclaw-teleclaw --timeout=180s

for _ in $(seq 1 60); do
  if kubectl -n payments get pods -l app.kubernetes.io/name=payments-api \
    -o jsonpath='{range .items[*]}{.status.containerStatuses[0].state.waiting.reason}{"\n"}{end}' |
    grep -q CrashLoopBackOff; then
    break
  fi
  sleep 2
done

kubectl -n "$SYSTEM_NAMESPACE" port-forward service/teleclaw-teleclaw 18080:8080 >/tmp/teleclaw-port-forward.log 2>&1 &
port_forward_pid=$!
trap 'kill "$port_forward_pid" >/dev/null 2>&1 || true' EXIT
for _ in $(seq 1 30); do
  curl --silent --fail http://127.0.0.1:18080/readyz >/dev/null && break
  sleep 1
done

TELECLAW_BROKER_URL=http://127.0.0.1:18080 TELECLAW_API_TOKEN="$TOKEN" \
  "$ROOT_DIR/scripts/e2e-diagnose.sh"

service_account="system:serviceaccount:${SYSTEM_NAMESPACE}:teleclaw-teleclaw"
[[ "$(kubectl auth can-i delete pods -n payments --as="$service_account")" == "no" ]]
[[ "$(kubectl auth can-i patch deployments.apps -n payments --as="$service_account")" == "no" ]]
[[ "$(kubectl auth can-i get secrets -n payments --as="$service_account")" == "no" ]]

echo "TeleClaw Kind demo passed."
echo "Cleanup: $0 cleanup"
