#!/usr/bin/env bash
set -euo pipefail

BROKER_URL="${TELECLAW_BROKER_URL:-http://127.0.0.1:18080}"
TOKEN="${TELECLAW_API_TOKEN:?TELECLAW_API_TOKEN is required}"
AUTH=(-H "Authorization: Bearer ${TOKEN}")

curl --fail --silent --show-error "${AUTH[@]}" "$BROKER_URL/v1/runbooks" | grep -q 'k8s.release_diagnose'

response="$(curl --fail --silent --show-error \
  "${AUTH[@]}" -H 'Content-Type: application/json' \
  -d '{"runbook_id":"k8s.release_diagnose","input":{"namespace":"payments","workload":"payments-api"}}' \
  "$BROKER_URL/v1/runbooks/execute")"
job_id="$(printf '%s' "$response" | sed -n 's/.*"job_id":"\([^"]*\)".*/\1/p')"
if [[ -z "$job_id" ]]; then
  echo "Could not extract job ID from: $response"
  exit 1
fi

for _ in $(seq 1 60); do
  job="$(curl --fail --silent --show-error "${AUTH[@]}" "$BROKER_URL/v1/jobs/$job_id")"
  if grep -q '"status":"succeeded"' <<<"$job"; then
    break
  fi
  if grep -q '"status":"failed"' <<<"$job"; then
    echo "$job"
    exit 1
  fi
  sleep 1
done

grep -q '"name":"payments-api"' <<<"$job"
grep -Eq 'CrashLoopBackOff|POD_CRASH_LOOP' <<<"$job"
grep -q 'payments-api deterministic startup failure' <<<"$job"
grep -q '"events":' <<<"$job"
printf '%s\n' "$job"

status="$(curl --silent --output /dev/null --write-out '%{http_code}' \
  "${AUTH[@]}" -H 'Content-Type: application/json' \
  -d '{"runbook_id":"k8s.release_diagnose","input":{"namespace":"default","workload":"payments-api"}}' \
  "$BROKER_URL/v1/runbooks/execute")"
[[ "$status" == "403" ]]

echo "Real Kubernetes diagnostic and namespace denial verified."
