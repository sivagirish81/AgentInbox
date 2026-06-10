# TeleClaw OpenClaw Plugin

TypeScript plugin that exposes TeleClaw tools for OpenClaw over authenticated HTTP.

## Tools

- `teleclaw_list_runbooks`
- `teleclaw_run_runbook`
- `teleclaw_get_runbook_status`
- `teleclaw_ping` (debug canary)

## Installation

```bash
cd openclaw-plugin
npm install
npm run build
openclaw plugins install ~/TeleClaw/openclaw-plugin --force
```

## Plugin Config

```json
{
  "plugins": {
    "entries": {
      "@teleclaw/openclaw-plugin": {
        "enabled": true,
        "config": {
          "brokerUrl": "http://127.0.0.1:8080",
          "timeoutMs": 10000,
          "tokenEnv": "TELECLAW_API_TOKEN"
        }
      }
    }
  }
}
```

Set the token in the OpenClaw process environment:

```bash
export TELECLAW_API_TOKEN='replace-with-the-broker-token'
```

## Local Development

```bash
npm run dev
```

## Safety Notes

- Plugin chooses runbook IDs, not raw infrastructure commands.
- Broker remains the execution enforcement point.
- No Kubernetes credentials are stored in this package.
- Prefer `tokenEnv` over the direct `apiToken` configuration field.
