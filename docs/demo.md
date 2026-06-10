# Kind Demo

Prerequisites: Docker, Kind, kubectl, Helm, and curl.

```bash
make kind-demo
```

The script creates the `teleclaw` Kind cluster, builds and loads
`teleclaw-broker:dev`, deploys the crashing `payments-api`, creates the broker token
Secret, installs the Helm chart, runs `k8s.release_diagnose`, and verifies real pod
state, logs, events, namespace denial, and read-only RBAC.

Cleanup:

```bash
make clean-kind
```

Manual HTTP execution after port-forwarding:

```bash
export TELECLAW_API_TOKEN=teleclaw-kind-demo-token
curl -H "Authorization: Bearer $TELECLAW_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"runbook_id":"k8s.release_diagnose","input":{"namespace":"payments","workload":"payments-api"}}' \
  http://127.0.0.1:18080/v1/runbooks/execute
```

For OpenClaw, set:

```bash
export TELECLAW_BROKER_URL=http://127.0.0.1:18080
export TELECLAW_API_TOKEN=teleclaw-kind-demo-token
```

Then ask: `Diagnose the payments-api deployment in the payments namespace.`
