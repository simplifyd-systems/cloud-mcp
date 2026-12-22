# Simplifyd Cloud MCP Server

An [MCP (Model Context Protocol)](https://modelcontextprotocol.io) server for the Simplifyd Cloud platform.

It exposes tools for managing Simplifyd Cloud resources from MCP-enabled clients,
over either **stdio** (a local client launches the binary as a subprocess) or
**streamable HTTP** (a hosted, multi-user deployment). One binary serves both;
`MCP_TRANSPORT` selects.

## Tools

| Category | Tools |
|---|---|
| **Auth** | `login` (stdio only), `get-me` |
| **Workspaces** | `list-workspaces`, `get-workspace`, `create-workspace`, `update-workspace`, `get-workspace-usage`, `get-workspace-transactions`, `get-my-role`, `list-workspace-members`, `add-workspace-member`, `update-member-role`, `remove-workspace-member`, `fund-workspace`, `get-workspace-balance`, `get-registry`, `list-registry-repos`, `list-registry-artifacts`, `delete-registry-tag` |
| **Registry credentials** | `list-registry-credentials`, `add-registry-credential`, `update-registry-credential`, `remove-registry-credential` — a workspace's pull credentials for private registries (ghcr.io, Docker Hub, ...), inherited by its Docker image services by registry. A service's own credentials are set with `update-service` and its `registry_credentials` / `clear_registry_credentials` actions |
| **Projects** | `list-projects`, `get-project`, `create-project`, `update-project` |
| **Environments** | `list-environments`, `get-environment`, `create-environment`, `update-environment`, `list-env-variables`, `create-env-variable`, `update-env-variable`, `delete-env-variable` |
| **Services** | `list-services`, `get-service`, `create-service`, `update-service`, `delete-service`, `list-private-service-access`, `grant-private-service-access`, `revoke-private-service-access`, `list-service-variables`, `add-service-variable`, `set-service-variables`, `delete-service-variable`, `add-service-ingress`, `delete-service-ingress`, `add-tcp-proxy`, `delete-tcp-proxy`, `set-ingress-source-ranges`, `add-service-config`, `update-service-config`, `delete-service-config`, `approve-service-changeset`, `discard-service-changeset`, `add-shared-variable` |
| **Firewall** | `get-service-firewall`, `update-service-firewall`, `add-firewall-rule`, `update-firewall-rule`, `delete-firewall-rule`, `list-firewall-events` — for Docker services, HTTP gateways and static sites; changes apply within seconds, without a deploy |
| **Visitor sign-in** | `get-service-sign-in`, `set-service-sign-in`, `disable-service-sign-in`, `sign-out-service-visitors`, `test-sign-in-provider`, `list-sign-in-events` — for a Docker service's public HTTP port or a static site; changing it needs a signed-in owner or developer, not a project token |
| **Realtime Communication** | `get-calls-usage`, `rotate-calls-key` — create the service itself with `create-service` and type `calls`. No tool returns its secret |
| **GitHub** | `connect-github`, `list-github-repositories`, `detect-github-repository`, `deploy-laravel-app`, `connect-static-site-repository`, `get-static-site-repository`, `disconnect-static-site-repository`, `list-github-builds`, `get-github-build-logs`, `retry-github-build`, `get-github-build-price` — builds are charged by the second; project tokens are refused |
| **HTTP gateways** | `list-gateway-routes`, `add-gateway-route`, `update-gateway-route`, `delete-gateway-route` — a route goes to a service in the environment or to a server outside the platform (`external_url`); deploy the gateway with `deploy-service` for route changes to take effect |
| **#Zerodata** | `get-service-zerodata`, `set-service-zerodata`, `set-gateway-zerodata-headers` — the last makes a gateway tell its servers which requests arrived zero-rated, with `X-Zerodata-Traffic` and `X-Zerodata-Carrier` |
| **#Zerodata tokens** | `list-gateway-zerodata-keys`, `create-gateway-zerodata-key`, `revoke-gateway-zerodata-key`, `list-gateway-zerodata-users`, `get-gateway-zerodata-user-usage` — a gateway's signing keys (the private key is shown once, at creation) and its signed-in users' data; a route's `zerodata_token` (`off`, `optional`, `required`) is set with `add-gateway-route` or `update-gateway-route` |
| **Custom domains** | `add-static-site-domain`, `remove-static-site-domain`, `set-video-playback-domain`, `add-bucket-domain`, `remove-bucket-domain`, `set-bucket-public-access`, `set-static-site-domain-redirect`, `set-service-delivery` (HTTP/2 and compression), `verify-domain`, `move-domain` (moves a live domain without downtime) — with `add-service-ingress` for a service's own hostname. A custom domain is not served until it is verified with a TXT record (or its zone is hosted here); each tool that attaches one returns the record in `verification` and a `next_step` to pass on, and `verify-domain` checks it on request |
| **Deployments** | `list-deployments`, `get-deployment`, `deploy-service`, `redeploy-service`, `undeploy-service`, `get-deployment-logs` |
| **Metrics** | `get-service-metrics`, `get-environment-metrics` — CPU, memory and disk over the last 1h, 6h or 1d as a percentage of allocation, with scaling signals |
| **Tokens** | `list-tokens`, `create-token`, `delete-token` for a project; `list-workspace-tokens`, `create-workspace-token`, `delete-workspace-token` for a workspace's domains and DNS |
| **Notifications** | `get-notification-settings`, `update-notification-settings`, `set-service-notifications`, `connect-townsquare` |
| **Templates** | `list-templates`, `get-template`, `deploy-template`, `get-publishable-variables` |
| **Email** | `list-email-domains`, `add-email-domain`, `verify-email-domain`, `remove-email-domain` — create the service itself with `create-service` and type `email` |
| **Domains** | `search-domains`, `quote-domain`, `list-domains`, `get-domain`, `register-domain` (stdio only), `renew-domain` (stdio only), `update-domain`. Buying and renewing charge the wallet only on a second, confirming call; the hosted server leaves them out, since the Claude and ChatGPT directories refuse tools that spend money, and people buy and renew in the console instead. |
| **DNS** | `list-dns-zones`, `add-dns-zone`, `check-dns-zone`, `delete-dns-zone`, `list-dns-records`, `add-dns-record`, `update-dns-record`, `delete-dns-record`, `import-dns-zone-file`, `list-dns-policies`, `set-dns-policy`, `delete-dns-policy`, `list-dns-networks` — a policy answers a name by who asks |

Every tool carries a title and explicit `readOnlyHint`, `destructiveHint` and
`openWorldHint` annotations, which clients use to decide when to ask before
calling it. The classification lives in `tools/annotations.go`, and a test
fails if a tool is added without one.

## Directory listings

The public OpenAI listing connects to `https://mcp.simplifyd.com/` using
OAuth. It provides inventory and diagnostics for existing resources and a
confirmed DNS delegation check. See `openai-plugin/README.md` for the catalog
and submission steps. General hosted clients use `https://mcp.simplifyd.com/mcp`.
If an OAuth client was connected to the root URL, update its URL and sign in again.

`server.json` describes the hosted server for the
[MCP Registry](https://registry.modelcontextprotocol.io), which registry-aware
clients such as Lovable browse. Bump its `version` with each release and publish
with `mcp-publisher publish`.

## Build

```bash
go build -o cloud-mcp .
```

## Transports

| Variable | Default | Meaning |
|---|---|---|
| `MCP_TRANSPORT` | `stdio` | `stdio` or `http` |
| `MCP_ADDR` | `:8080` | Listen address (http only) |
| `MCP_ALLOWED_ORIGINS` | *(none)* | Comma-separated browser origin allowlist (http only) |
| `SIMPLIFYD_API_URL` | `https://api.cloud.simplifyd.com` | API base URL |
| `OPENAI_APPS_CHALLENGE` | *(none)* | Domain verification token from OpenAI's plugin portal, served at `/.well-known/openai-apps-challenge` (http only) |

The hosted server exposes `/healthz` for probes.
Sessions are stateless, so replicas need no sticky routing.

## Authentication

Authentication is per-transport, and the two never mix:

- **stdio** — a single local user. The token comes from `SIMPLIFYD_API_TOKEN` or
  `~/.simplifyd/config.json`, and the `login` tool can set it interactively.
- **http** — many callers. Each request must carry its own
  `Authorization: Bearer <token>`, which is used for that call and nothing else.
  Nothing is persisted, no credential is shared between callers, and `login` is
  not registered, since it would write one caller's credentials to the server's
  disk and apply them to everyone else.

### stdio

**Option 1 — Environment variable (recommended for CI):**
```bash
export SIMPLIFYD_API_TOKEN="your-jwt-token"
```

**Option 2 — Interactive login:**
Use the `login` tool to authenticate with your email and password. The token is saved to `~/.simplifyd/config.json` and reused automatically on subsequent runs.

## Claude Code Configuration

Add to your MCP settings (`.claude/settings.json` or `~/.claude/settings.json`):

```json
{
  "mcpServers": {
    "simplifyd-cloud": {
      "command": "/path/to/cloud/mcp/cloud-mcp",
      "env": {
        "SIMPLIFYD_API_TOKEN": "your-jwt-token"
      }
    }
  }
}
```

Or if you prefer to authenticate interactively (omit `SIMPLIFYD_API_TOKEN` and run `login` first):

```json
{
  "mcpServers": {
    "simplifyd-cloud": {
      "command": "/path/to/cloud/mcp/cloud-mcp"
    }
  }
}
```

### http

Run the server:

```bash
MCP_TRANSPORT=http MCP_ADDR=:8080 ./cloud-mcp
```

Point a client at it, passing your API token as a header:

```json
{
  "mcpServers": {
    "simplifyd-cloud": {
      "type": "http",
      "url": "https://mcp.simplifyd.com/mcp",
      "headers": {
        "Authorization": "Bearer your-jwt-token"
      }
    }
  }
}
```

Create a token with the `create-token` tool, or in the dashboard.

## Security

Requests carrying an `Origin` header are refused unless the origin is listed in
`MCP_ALLOWED_ORIGINS`. This blocks DNS-rebinding attacks, where a page in a
user's browser would otherwise be able to drive a hosted server. Non-browser
clients send no `Origin` and are unaffected.

Normal resource responses omit variable values, passwords, connection URLs, credential blobs, and config-file contents. Tools whose descriptions say they explicitly reveal credentials return sensitive data by design; use them only when needed and avoid copying their output into logs or tickets.

Deployment logs are filtered for common credential patterns, but applications can emit secrets in unexpected formats. Review log output before sharing it.
