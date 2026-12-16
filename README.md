# 1Panel MCP Server

[English](README.md) | [简体中文](docs/README.zh-Hans.md)

1Panel MCP Server lets AI clients check server status and manage websites,
certificates, applications and MySQL databases through MCP.

## Choose a mode

The 1Panel App Store can open either an application form or MCP Management.
Use the row that matches where you completed the installation.

| How you installed | Client endpoint | Client credential |
| --- | --- | --- |
| Independent service via the App Store form or the Docker Compose example below | `http://SERVER_IP:HOST_PORT/`, default port `16082` | **MCP Client Token** (`MCP_AUTH_TOKEN`) set during installation |
| Managed service via MCP Management | Full **Connection URL** from the credential's **Connection details**, e.g. `https://panel.example.com/mcp` | That credential's **Token** |
| Local binary launched by the client | [stdio](#stdio), no URL | 1Panel API Key in the local process environment |

An independent HTTP service uses `PANEL_HOST` and `PANEL_ACCESS_TOKEN` to call
the 1Panel API. **The client only needs the MCP URL and the MCP Client Token.**
Keep the panel API Key on the server and generate a separate client token.

## Connect a client

### Streamable HTTP

Add a server in your MCP client and select **Streamable HTTP**. Choose the
URL and token for your installation.

- **Independent service** — The App Store template and Compose example use
  the root path `/`. Use the **MCP HTTP Port** you published on the host.
  Port `8000` is internal to the container. If you changed `--addr` or use a
  reverse proxy, use the full URL exposed to the client.
- **Managed service** — Open **AI → MCP Management → 1Panel MCP Access**.
  Select **Connection details** on the credential's row and copy its URL
  and token. Preserve the full path, including `/mcp` when present.
  Replace any `<MCP_TOKEN>` placeholder with the actual token.

Set the `Authorization` header to `Bearer YOUR_MCP_TOKEN`. Replace
`YOUR_MCP_TOKEN` with the actual token and keep one space after `Bearer`.
Use HTTPS for public access.

This [WorkBuddy](https://www.codebuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Connector)
custom connector example connects to an independent service on a trusted
network. Replace the URL and token. Other clients may use a different
configuration format.

```json
{
  "mcpServers": {
    "1panel-mcp": {
      "type": "streamableHttp",
      "url": "http://192.168.1.100:16082/",
      "headers": {
        "Authorization": "Bearer YOUR_MCP_TOKEN"
      }
    }
  }
}
```

If you have other servers, add only the `1panel-mcp` entry to your existing
`mcpServers` object.

### Verify the connection

Try this read-only request in a new conversation. For managed mode, grant
the credential access to the primary node and `get_system_info` first.

> Call `get_system_info` from 1Panel MCP to report the primary node's operating system, kernel version and architecture. Make no changes.

Check that the tool call succeeds and returns system information. For CPU and
memory usage, call `get_dashboard_info`.

| Symptom | What to check |
| --- | --- |
| Connection timed out or refused | Verify that the client can reach the server IP and published port. `0.0.0.0` is a listen address and `127.0.0.1` refers to the client's machine. |
| HTTP `404` while connecting | Check the exact path and trailing slash. The independent template uses `/`. Do not append `/mcp`. |
| HTTP `401` while connecting | Check the `Authorization` header, the space after `Bearer` and whether the token belongs to this service. |
| Tools appear but calls fail | For independent mode, check container access to the panel, API availability and API Key permissions. For managed mode, check credential status, node access and tool grants. |

### stdio

Use this option only when the client launches the [Linux binary](#download-from-releases) locally.
Skip it if you already connected to a remote service.
Replace the executable path, panel URL and API Key in this example.

```json
{
  "mcpServers": {
    "mcp-1panel": {
      "command": "/absolute/path/to/mcp-1panel-linux-amd64",
      "args": ["--mode=legacy", "--transport=stdio", "--access-level=readonly"],
      "env": {
        "PANEL_HOST": "https://panel.example.com",
        "PANEL_ACCESS_TOKEN": "YOUR_PANEL_API_KEY",
        "MCP_LANGUAGE": "en"
      }
    }
  }
}
```

The process uses standard input and output. It needs no listening port or `MCP_AUTH_TOKEN`.

## Install

### Independent installation from the App Store

Find **1Panel MCP** in the App Store and select **Install**. If MCP Management
opens, follow the [managed installation](#managed-installation) steps.

For independent mode, enable the panel API and make sure
the panel supports the `/api/v2` endpoints for your tools.

| Field | What to enter |
| --- | --- |
| MCP HTTP Port | An available host port, default `16082`. Clients use this port. |
| 1Panel Service URL | The panel URL reachable from the container, e.g. `https://panel.example.com:9999`. Include the scheme and omit the login and API paths. |
| 1Panel API Key | A panel API Key with only the permissions you need. Clients of this instance share its identity. |
| MCP Client Token | A separate strong random token. We recommend at least 32 characters. Save this value for client authentication. |

Once installed, [connect your client](#connect-a-client) using the host address,
MCP HTTP Port and MCP Client Token.

### Managed installation

Open **AI → MCP Management → 1Panel MCP Access** to install the managed
service.

1. Select an application version, confirm the local listening port and install.
   The primary node manages the service. Clients use the panel's connection URL.
2. Once the service is running, select **Create credential**. Choose the allowed
   nodes and tools and save the token. Each client can have its own credential.
3. [Connect and verify the client](#connect-a-client).

Managed mode requires compatible versions of Core, the primary and child Agents,
and the frontend. Core checks the owner's current permissions and the credential's
grants and records calls for auditing.

### Docker

Use Docker Compose to run an independent Streamable HTTP service. Enable the
panel API and place both files below in the same directory.

**1. Configure `.env`**

```dotenv
MCP_IMAGE=1panel/mcp-server:v2.0.1
PANEL_HOST=https://panel.example.com
PANEL_ACCESS_TOKEN=
MCP_AUTH_TOKEN=
```

- `MCP_IMAGE` selects a fixed [official image](https://hub.docker.com/r/1panel/mcp-server) tag compatible with your panel and host architecture. This example uses `v2.0.1`.
- `PANEL_HOST` is the panel URL reachable from the container. Include the scheme and port, and omit the login and API paths. Use HTTPS with certificate verification in production.
- `PANEL_ACCESS_TOKEN` is the 1Panel API Key the MCP service uses to call the panel.
- `MCP_AUTH_TOKEN` is a strong random token you generate for MCP clients. Keep it separate from the panel API Key.

Restrict access to `.env` and keep it out of version control. To change the host
port, add a line such as `MCP_PORT=16083` to `.env`.

**2. Save `docker-compose.yml`**

```yaml
services:
  mcp-1panel:
    image: "${MCP_IMAGE:?}"
    restart: unless-stopped
    ports:
      - "${MCP_PORT:-16082}:8000"
    environment:
      PANEL_HOST: "${PANEL_HOST:?}"
      PANEL_ACCESS_TOKEN: "${PANEL_ACCESS_TOKEN:?}"
      MCP_AUTH_TOKEN: "${MCP_AUTH_TOKEN:?}"
      PANEL_KEY_ID: "${PANEL_KEY_ID:-}"
      MCP_ACCESS_LEVEL: "${MCP_ACCESS_LEVEL:-readonly}"
      MCP_LANGUAGE: "${MCP_LANGUAGE:-zh-CN}"
    command:
      - --mode=legacy
      - --transport=streamable-http
      - --addr=http://0.0.0.0:8000
      - --allow-remote-http
      - "--allowed-origins=${MCP_ALLOWED_ORIGINS:-}"
```

**3. Check the configuration and start the service**

All four variables are required. Compose reports the name of a missing or empty variable.
The service enables only [read-only tools](#access-levels-and-tools) by default.

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
```

Follow the [Streamable HTTP instructions](#streamable-http) to connect your
client. On a trusted network, the default URL is `http://SERVER_IP:16082/`.

The default `16082:8000` mapping publishes HTTP on all host interfaces.
HTTP sends tokens and tool data in clear text. For public access, use an HTTPS
reverse proxy with a valid certificate and restrict direct access to the upstream HTTP port.

### Download from Releases

Select a release from
[GitHub Releases](https://github.com/1Panel-dev/mcp-1panel/releases) that is
compatible with the installed panel's public APIs. Download the Linux binary for
the target architecture and `SHA256SUMS` from the same release. Running a release
binary does not require Go.

Release assets are standalone executables and do not need extraction. For example,
on Linux amd64, place `mcp-1panel-linux-amd64` and `SHA256SUMS` in the same directory and run the following commands.

```sh
sha256sum --ignore-missing -c SHA256SUMS
chmod +x ./mcp-1panel-linux-amd64
./mcp-1panel-linux-amd64 --version
```

For Linux arm64, download `mcp-1panel-linux-arm64` and use that filename instead.
Use the binary's absolute path in the client configuration. For macOS or Windows,
use the [Docker deployment](#docker).

## Access levels and tools

In independent mode, `--access-level` or `MCP_ACCESS_LEVEL` controls tool
visibility and execution. The binary and the Compose example above default
to `readonly`. The independent App Store template sets `full`. The panel API
Key still limits which operations can succeed. In managed mode, Core enforces
the grants on each credential.

| Level | Tools in this version |
| --- | --- |
| `readonly` | 15 query, list and status tools |
| `readwrite` | 19 tools, adding website and database creation, certificate issuance and binding |
| `full` | All 21, adding MySQL and OpenResty installation |

| Tool | Minimum level | Purpose |
| --- | --- | --- |
| `list_nodes` | `readonly` | Discover permitted node IDs |
| `get_system_info` | `readonly` | System information |
| `get_dashboard_info` | `readonly` | Dashboard status |
| `list_websites` | `readonly` | Website list |
| `get_website` | `readonly` | Website metadata |
| `list_website_domains` | `readonly` | Domains and ports |
| `get_website_https` | `readonly` | HTTPS and certificate metadata |
| `list_ssls` | `readonly` | Certificate list |
| `get_ssl_metadata` | `readonly` | Certificate metadata |
| `list_installed_apps` | `readonly` | Installed application list |
| `get_installed_app` | `readonly` | Installation state, version and ports |
| `list_app_versions` | `readonly` | Available application versions |
| `list_databases` | `readonly` | Databases in a selected local MySQL instance |
| `list_mysql_instances` | `readonly` | Recorded local MySQL instances |
| `get_mysql_status` | `readonly` | Fixed MySQL status counters |
| `create_website` | `readwrite` | Create a static or proxy website |
| `create_ssl` | `readwrite` | Submit certificate issuance |
| `bind_ssl` | `readwrite` | Enable HTTPS on a static website with an existing certificate |
| `create_database` | `readwrite` | Create a local MySQL database |
| `install_mysql` | `full` | Submit MySQL installation |
| `install_openresty` | `full` | Submit OpenResty installation |

In independent mode, `get_installed_app` may refresh the panel's status cache.
Its query classification therefore does not imply an operation without server-side
writes. Managed mode reads the recorded state.

### Bind a certificate to a static website

Call `bind_ssl` with the `website_id` and `ssl_id` from the same node.
In managed mode, grant the credential explicit access to `bind_ssl`.

- The website must be a running, top-level static site with concrete ASCII or
  Punycode DNS names. The certificate must be ready, within its validity period
  and cover every site domain. Additional IP addresses on the certificate are ignored.
- If the site already uses this certificate, the tool returns `already_bound`
  without writing. It refuses to replace a different certificate found during preflight.
- Before enabling HTTPS, the tool checks that the panel can report the HSTS and HTTP/3 settings.
  1Panel v2.0.0 through v2.0.9 omit `hstsIncludeSubDomains`. On these versions, the tool
  stops before making changes.

First-time setup saves the full HTTPS configuration with HTTP-to-HTTPS redirection,
TLS 1.2 and 1.3, the panel's default ciphers, and HSTS and HTTP/3 disabled.
`applied` means the saved settings matched on readback. The tool does not verify
the certificate served over TLS or prevent concurrent edits in the panel or API.

## Nodes and write outcomes

All tools except `list_nodes` accept an optional `nodeId`, which defaults to `"local"`.
Use `list_nodes` with `{}` to obtain permitted child-node IDs, such as `"7"`, and
pass the selected ID to subsequent tool calls. Node names and IP addresses are not
valid selectors. Independent mode resolves the ID against the current node list
for each call. Local calls do not require node discovery. Managed mode routes by
stable ID and rechecks authorization at each API step. Neither mode falls back to
the primary node when the selected node is unavailable or unauthorized.

After a managed tool policy update, refresh the tool catalog and review any
grants that require confirmation.

Certificate issuance and application installation return `requestStatus:accepted`
when the request has been submitted. This does not confirm completion. A submitted
write followed by a network or read failure, an HTTP or business 5xx error, or an
invalid success response has an **unknown outcome**. Verify the resource or task
state in 1Panel before any manual retry. Never automatically repeat a write with
an unknown outcome. Disconnecting or revoking credentials does not roll back
accepted work.

## Configuration reference

Command-line values take precedence over their environment counterparts.

| Option | Environment / default |
| --- | --- |
| `--mode` | `legacy` or `panel`, default `legacy` |
| `--host`, `--token` | `PANEL_HOST`, `PANEL_ACCESS_TOKEN` |
| `--key-id` | Optional `PANEL_KEY_ID` for panels with multiple API Keys |
| `--transport` | `stdio` (default) or `streamable-http` |
| `--addr` | Default `http://127.0.0.1:8000`. The request path must match the configured path exactly. |
| `--mcp-token` | `MCP_AUTH_TOKEN`, required for independent HTTP authentication |
| `--access-level` | `MCP_ACCESS_LEVEL`, default `readonly` |
| `--tls-dir`, `--tls-hosts` | For HTTPS served directly by MCP. Omit when a reverse proxy terminates TLS. |
| `--allowed-origins` | Comma-separated exact Origin allowlist |
| `--allow-remote-http` | Permit authenticated HTTP or HTTPS on non-loopback addresses |
| `--allow-insecure-http` | Unauthenticated loopback transport for local development only |
| Error language | `MCP_LANGUAGE=zh-CN` or `en`. HTTP `Accept-Language` takes priority. Tool identifiers and result fields remain unchanged |

`--version` and `--catalog` print metadata offline. The panel manages `--listen`
and `--panel-socket`. Adapters advertising `panelBridge` also accept
`--mode=panel --panel-bridge --listen=0.0.0.0:8000` on the Docker bridge.
The Agent publishes the configured port on host loopback. Older Agents keep
their loopback listener on the host network. For an in-container readiness
check on the bridge, use `--healthcheck --listen=127.0.0.1:8000`.
Metadata and tool listing alone do not validate API connectivity or business operations.
