# 1Panel MCP Server

[English](../README.md) | [简体中文](README.zh-Hans.md)

1Panel MCP Server 让 AI 客户端通过 MCP 查询服务器状态，管理网站、证书、应用和 MySQL 数据库。

## 选择接入模式

从应用商店安装时，填写普通应用表单的是独立模式，跳转到「MCP 管理」完成安装的是托管模式。

| 安装方式 | 客户端连接地址 | 客户端使用的凭据 |
| --- | --- | --- |
| 独立模式（应用商店或 Docker Compose） | `http://服务器IP:宿主机端口/`，默认端口 `16082` | 安装时设置的 **MCP 客户端令牌**（`MCP_AUTH_TOKEN`） |
| 托管模式（在「MCP 管理」安装） | 凭据「连接详情」中的**接入地址**，例如 `https://panel.example.com/mcp` | 该访问凭据的 **Token** |
| 本地进程（客户端启动可执行文件） | [stdio](#stdio)，无需 URL | 在本地进程环境中配置 1Panel API 密钥 |

**独立模式有两组连接信息。** MCP 服务使用 1Panel 服务地址（`PANEL_HOST`）和 API 密钥（`PANEL_ACCESS_TOKEN`）访问面板。AI 客户端只需填写 MCP 地址和 MCP 客户端令牌。

## 连接客户端

### Streamable HTTP

在 MCP 客户端中新建连接，选择 **Streamable HTTP**，按安装方式填写服务地址和令牌。

- **独立模式**默认连接根路径 `/`。请使用安装时填写的「MCP HTTP 端口」。`8000` 是容器内部端口。如果自定义了 `--addr` 或反向代理路径，请使用客户端实际可访问的完整 URL。
- **托管模式**请在「AI → MCP 管理 → 1Panel MCP 接入」找到对应的凭据，点击该行的「连接详情」，复制接入地址和 Token。请使用完整地址，保留 `/mcp` 等路径。若看到 `<MCP_TOKEN>`，请替换为实际令牌。

将请求头 `Authorization` 的值设为 `Bearer YOUR_MCP_TOKEN`，用实际令牌替换 `YOUR_MCP_TOKEN`，保留 `Bearer` 后的空格。公网接入请使用 HTTPS。

以下是 [WorkBuddy](https://www.codebuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Connector) 自定义连接器的 JSON 示例，连接的是可信内网中的独立服务。请替换 `url` 和令牌，其他客户端的配置格式以各自的文档为准。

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

若已配置其他服务，只需将 `1panel-mcp` 这一项添加到现有的 `mcpServers` 中。

### 验证连接

在新对话里发送下面的只读请求。托管模式需先为该凭据授权主节点和 `get_system_info`。

> 请调用 1Panel MCP 的 `get_system_info`，查询主节点的操作系统、内核版本和架构。只查询信息，不修改配置。

确认工具调用成功并返回系统信息。查询 CPU 和内存使用率时，使用 `get_dashboard_info`。

| 现象 | 先检查 |
| --- | --- |
| 连接超时或被拒绝 | 确认客户端能访问服务器的 IP 和发布端口。`0.0.0.0` 是监听地址，`127.0.0.1` 指向客户端所在机器。 |
| 连接时返回 `404` | 核对路径和末尾的斜杠。独立模板使用 `/`，不要额外拼接 `/mcp`。 |
| 连接时返回 `401` | 检查 `Authorization` 请求头、`Bearer` 后的空格以及令牌是否属于当前实例。 |
| 能看到工具，调用却失败 | 独立模式检查容器到面板的网络、API 是否启用及密钥权限。托管模式检查凭据状态、节点授权和工具授权。 |

### stdio

仅当客户端需要在本机启动 [Linux 二进制文件](#从-releases-下载)时使用此方式。已连接远程服务的客户端可跳过本节。请将示例中的绝对路径、面板地址和 API 密钥替换为实际值。

```json
{
  "mcpServers": {
    "mcp-1panel": {
      "command": "/absolute/path/to/mcp-1panel-linux-amd64",
      "args": ["--mode=legacy", "--transport=stdio", "--access-level=readonly"],
      "env": {
        "PANEL_HOST": "https://panel.example.com",
        "PANEL_ACCESS_TOKEN": "YOUR_PANEL_API_KEY",
        "MCP_LANGUAGE": "zh-CN"
      }
    }
  }
}
```

stdio 通过标准输入和输出通信，无需监听端口或设置 `MCP_AUTH_TOKEN`。

## 安装

### 应用商店独立安装

在应用商店找到「1Panel MCP」，点击「安装」。若跳转到「MCP 管理」，请按[托管安装](#面板托管安装)操作。

独立模式需要启用面板 API，且目标面板须支持所选工具使用的 `/api/v2` 接口。

| 表单字段 | 填写说明 |
| --- | --- |
| MCP HTTP 端口 | 默认 `16082`。选择宿主机上未占用的端口，客户端连接时使用此端口。 |
| 1Panel 服务地址 | 容器可访问的面板地址，例如 `https://panel.example.com:9999`。包含协议，省略安全入口和 API 路径。 |
| 1Panel API 密钥 | 面板签发的 API 密钥。只授予所需的权限，连接同一实例的客户端共用此身份。 |
| MCP 客户端令牌 | 单独生成的强随机令牌，建议至少 32 个字符。将此值保存到客户端的认证配置中。 |

安装完成后，使用宿主机地址、MCP HTTP 端口和 MCP 客户端令牌[连接客户端](#连接客户端)。

### 面板托管安装

在「AI → MCP 管理 → 1Panel MCP 接入」安装托管服务。

1. 选择应用版本，确认本地监听端口并安装。主节点负责管理服务。
2. 服务运行后点击「创建凭据」，选择允许访问的节点和工具，保存 Token。每个客户端可使用独立凭据。
3. 按[连接客户端](#连接客户端)配置并验证。

托管模式需要配套的 Core、主节点和子节点 Agent 及前端。Core 会校验凭据所有者的当前权限和凭据的授权范围，并记录调用。

### Docker

使用 Docker Compose 部署独立的 Streamable HTTP 服务。先启用面板 API，再将以下两个文件放在同一目录。

**1. 配置 `.env`**

```dotenv
MCP_IMAGE=1panel/mcp-server:v2.0.1
PANEL_HOST=https://panel.example.com
PANEL_ACCESS_TOKEN=
MCP_AUTH_TOKEN=
```

- `MCP_IMAGE` 指定[官方镜像](https://hub.docker.com/r/1panel/mcp-server)的版本。示例使用 `v2.0.1`，请根据面板版本和主机架构选择兼容的标签。
- `PANEL_HOST` 填写容器可访问的面板地址，包含协议和实际端口，省略安全入口和 API 路径。建议使用 HTTPS 并保持证书校验开启。
- `PANEL_ACCESS_TOKEN` 填写 1Panel API 密钥，供 MCP 服务访问面板。
- `MCP_AUTH_TOKEN` 填写单独生成的强随机令牌，供客户端连接 MCP 服务。请勿复用面板 API 密钥。

请限制 `.env` 的读取权限，避免将它提交到版本库。如需更换宿主机端口，可在 `.env` 中添加 `MCP_PORT=16083`。

**2. 保存 `docker-compose.yml`**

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

**3. 检查配置并启动**

上面四个变量均为必填项。缺少变量或值为空时，Compose 会提示变量名。服务默认使用[只读模式](#访问级别与工具)。

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
```

启动后，按 [Streamable HTTP](#streamable-http) 的说明连接客户端。可信内网默认使用 `http://服务器IP:16082/`。

默认映射 `16082:8000` 会在宿主机所有网络接口发布 HTTP 端口。HTTP 会明文传输令牌和工具数据。
公网接入请使用带有效证书的 HTTPS 反向代理，并限制对上游 HTTP 端口的直接访问。

### 从 Releases 下载

打开 [GitHub Releases](https://github.com/1Panel-dev/mcp-1panel/releases)，
选择已发布且与目标面板公开 API 兼容的固定版本，下载与运行主机架构匹配的 Linux 二进制
及同一版本的 `SHA256SUMS`。运行二进制无需安装 Go。

发布文件是独立可执行文件，无需解压。以 Linux amd64 为例，将
`mcp-1panel-linux-amd64` 和 `SHA256SUMS` 放在同一目录后执行以下命令。

```sh
sha256sum --ignore-missing -c SHA256SUMS
chmod +x ./mcp-1panel-linux-amd64
./mcp-1panel-linux-amd64 --version
```

Linux arm64 主机下载 `mcp-1panel-linux-arm64`，并将命令中的文件名相应替换。
客户端配置须使用可执行文件的实际绝对路径。macOS 和 Windows 用户可使用 [Docker](#docker) 部署。

## 访问级别与工具

独立模式通过 `--access-level` 或 `MCP_ACCESS_LEVEL` 控制工具的可见性和执行权限。
二进制文件和上方 Compose 示例默认使用 `readonly`。应用商店的独立安装模板设置为 `full`。
实际可执行的操作仍受面板 API 密钥权限限制。托管模式由 Core 按凭据授权。

| 级别 | 当前版本的工具 |
| --- | --- |
| `readonly` | 15 个查询、列表和状态工具 |
| `readwrite` | 19 个工具，增加网站和数据库创建、证书签发与绑定 |
| `full` | 全部 21 个工具，再增加 MySQL 和 OpenResty 安装 |

| 工具 | 最低级别 | 用途 |
| --- | --- | --- |
| `list_nodes` | `readonly` | 发现有权查看的节点 ID |
| `get_system_info` | `readonly` | 系统信息 |
| `get_dashboard_info` | `readonly` | 概览状态 |
| `list_websites` | `readonly` | 网站列表 |
| `get_website` | `readonly` | 网站元数据 |
| `list_website_domains` | `readonly` | 域名和端口 |
| `get_website_https` | `readonly` | HTTPS 和证书元数据 |
| `list_ssls` | `readonly` | 证书列表 |
| `get_ssl_metadata` | `readonly` | 证书元数据 |
| `list_installed_apps` | `readonly` | 已安装应用列表 |
| `get_installed_app` | `readonly` | 安装状态、版本和端口 |
| `list_app_versions` | `readonly` | 可用应用版本 |
| `list_databases` | `readonly` | 指定本地 MySQL 实例的数据库 |
| `list_mysql_instances` | `readonly` | 已记录的本地 MySQL 实例 |
| `get_mysql_status` | `readonly` | 固定 MySQL 状态计数器 |
| `create_website` | `readwrite` | 创建静态或反向代理网站 |
| `create_ssl` | `readwrite` | 提交证书申请 |
| `bind_ssl` | `readwrite` | 使用已有证书为静态网站启用 HTTPS |
| `create_database` | `readwrite` | 创建本地 MySQL 数据库 |
| `install_mysql` | `full` | 提交 MySQL 安装 |
| `install_openresty` | `full` | 提交 OpenResty 安装 |

独立模式的 `get_installed_app` 可能触发面板内部状态缓存刷新。`readonly` 限制业务工具权限，
不保证查询过程完全不更新内部缓存。托管模式读取已记录的应用状态。

### 为静态网站绑定证书

调用 `bind_ssl` 时，传入同一节点上的网站 ID（`website_id`）和证书 ID（`ssl_id`）。
托管模式下，须单独为访问凭据授权 `bind_ssl`。

- 网站须为运行中的顶级静态网站，域名须为具体的 ASCII 或 Punycode 域名。证书须已就绪、在有效期内并覆盖网站的所有域名。校验时会忽略证书中额外的 IP 地址。
- 网站已绑定同一证书时返回 `already_bound`，不会重复写入。预检查发现已绑定其他证书时，会拒绝替换。
- 首次启用 HTTPS 前，工具会检查面板能否返回 HSTS 和 HTTP/3 配置。1Panel v2.0.0 至 v2.0.9 缺少 `hstsIncludeSubDomains` 字段，工具会在写入前停止。

首次启用时会保存整组 HTTPS 配置，开启 HTTP 跳转 HTTPS，使用 TLS 1.2 和 1.3 及面板默认密码套件，关闭 HSTS 和 HTTP/3。
返回 `applied` 表示回读的配置与预期一致。工具不会验证网站实际提供的 TLS 证书，也无法阻止通过面板或 API 并发修改配置。

## 节点选择与写入结果

除 `list_nodes` 外，其余工具均接受可选参数 `nodeId`，默认值为 `"local"`。
以 `{}` 调用 `list_nodes` 获取子节点 ID，再传入业务工具，例如 `"nodeId":"7"`。不接受节点名称或 IP。
独立模式在每次调用中将 ID 解析为当前节点名称，通过面板 `CurrentNode` 路由。本地调用不依赖节点发现。
托管模式使用稳定节点 ID，并在每个 API 步骤重新校验授权。目标节点不可用或无权限时均返回错误，不回退至主节点。

托管模式下，工具策略更新后请刷新工具目录，按提示重新确认授权。

证书签发和应用安装返回 `requestStatus:accepted` 时，仅表示请求已受理，应继续查询资源或任务的最终状态。
写入提交后发生网络中断、响应读取失败、HTTP 或业务码 5xx，或成功响应格式无效时，执行结果可能无法确认。
此时须先在 1Panel 核对实际资源和任务，再决定是否重试，避免重复创建或安装。
断开客户端连接或撤销凭据不会回滚已受理的操作。

## 配置参考

命令行配置优先于对应环境变量。

| 选项 | 环境变量 / 默认值 |
| --- | --- |
| `--mode` | `legacy` 或 `panel`，默认 `legacy` |
| `--host`、`--token` | `PANEL_HOST`、`PANEL_ACCESS_TOKEN` |
| `--key-id` | 可选 `PANEL_KEY_ID`，用于支持多个 API Key 的面板 |
| `--transport` | `stdio`（默认）或 `streamable-http` |
| `--addr` | 默认 `http://127.0.0.1:8000`。客户端请求路径须与配置的路径完全一致 |
| `--mcp-token` | `MCP_AUTH_TOKEN`，用于独立 HTTP 认证 |
| `--access-level` | `MCP_ACCESS_LEVEL`，默认 `readonly` |
| `--tls-dir`、`--tls-hosts` | 仅 MCP 自身提供 HTTPS 时使用，网站 HTTPS 反代无需配置 |
| `--allowed-origins` | 逗号分隔的准确 Origin 允许列表 |
| `--allow-remote-http` | 允许已认证 HTTP 或 HTTPS 监听非回环地址 |
| `--allow-insecure-http` | 仅供本地开发的未认证回环传输 |
| 错误提示语言 | `MCP_LANGUAGE=zh-CN` 或 `en`，HTTP `Accept-Language` 优先，不改变工具标识、字段和结果结构 |

`--version` 和 `--catalog` 可在离线环境输出版本及工具目录。
面板统一管理 `--listen` 和 `--panel-socket`。支持 `panelBridge` 的适配器可使用
`--mode=panel --panel-bridge --listen=0.0.0.0:8000` 在 Docker 桥接网络中监听。
Agent 将配置的端口发布到宿主机回环地址。旧版 Agent 使用主机网络并监听回环地址。
在桥接容器内可用 `--healthcheck --listen=127.0.0.1:8000` 检查托管服务与 Core 的就绪状态。
版本检查或工具发现成功不代表面板 API 及业务操作已验证，部署后仍须完成实际调用验收。
