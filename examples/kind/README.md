# Kind Demo Values

`values.yaml` installs the locally built `teleclaw-broker:dev` image, limits RBAC
to the `payments` namespace, uses an existing API token Secret, and uses ephemeral
job storage. Run the complete flow with `make kind-demo`.
