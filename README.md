# 🔍 Hysteria Checker

> 🏥 Health checker for [Hysteria](https://github.com/apernet/hysteria) proxy servers (v1 & v2)

Reads proxy configurations from subscription URLs or direct share links, checks connectivity through each server, and exposes results via Prometheus metrics, a REST API, and a web dashboard.

💡 Inspired by [xray-checker](https://github.com/kutovoys/xray-checker).

---

## ✨ Features

### 🌐 Protocol Support
- Hysteria v1 (`hysteria://`) and v2 (`hysteria2://`, `hy2://`)
- 🔀 Port hopping for Hysteria v2 (comma/range notation, e.g. `443,5000-6000`)

### 📡 Input Sources
- 📋 Subscription URL fetching with base64 decoding
- 🔗 Direct share link input alongside subscription URLs

### 🩺 Health Checking
- Two check methods: 🌍 IP verification and ✅ HTTP status check
- ⏱️ Periodic health checks with configurable intervals
- 🔄 Automatic subscription refresh

### 📊 Monitoring & Visualization
- 📈 Prometheus metrics with per-proxy status and latency gauges
- 🖥️ Web dashboard with auto-refresh, dark/light theme toggle, responsive design
- 🔌 REST API for programmatic access

### 🔒 Security & Operations
- 🔐 Optional Basic Auth protection for metrics and API
- 👁️ Public mode to hide sensitive server details on the dashboard, in the API and in metrics
- 🛑 Graceful shutdown on SIGTERM/SIGINT
- 🐳 Docker-first deployment

---

## 🚀 Quick Start

### 🐳 Docker Compose (recommended)

Create a `docker-compose.yml`:

```yaml
services:
  hysteria-checker:
    image: ghcr.io/belaytzev/hysteria-checker:latest
    # Or build locally:
    # build: .
    ports:
      - "2112:2112"
    environment:
      # ── Subscription ──────────────────────────────────────
      - SUBSCRIPTION_URL=https://example.com/subscription
      # ── Check Settings ────────────────────────────────────
      - CHECK_INTERVAL=300s
      - CHECK_METHOD=ip
      # - CHECK_URL=https://api.ipify.org           # default: https://api.ipify.org
      # - CHECK_TIMEOUT=30s                         # default: 30s
      # ── Metrics / Web Server ──────────────────────────────
      # - METRICS_HOST=0.0.0.0                      # default: 0.0.0.0
      # - METRICS_PORT=2112                          # default: 2112
      # - WEB_PUBLIC=false                           # default: false
      # - ID_SECRET=                                 # recommended if WEB_PUBLIC=true
      # ── Authentication ────────────────────────────────────
      # - METRICS_PROTECTED=false                    # default: false
      # - METRICS_USERNAME=                          # required if METRICS_PROTECTED=true
      # - METRICS_PASSWORD=                          # required if METRICS_PROTECTED=true
      # ── Logging ───────────────────────────────────────────
      - LOG_LEVEL=info
    restart: unless-stopped
```

> 📄 See [`config.example.env`](config.example.env) for a full reference of all options with descriptions.

```sh
docker compose up -d
```

### 🐳 Docker

```sh
docker build -t hysteria-checker .
docker run -d \
  -p 2112:2112 \
  -e SUBSCRIPTION_URL="https://example.com/sub" \
  hysteria-checker
```

### 🛠️ From Source

Requires Go 1.26+.

```sh
go build -o hysteria-checker .
./hysteria-checker --subscription-url "hysteria2://auth@host:443/?insecure=1&sni=example.com"
```

---

## ⚙️ Configuration

All options can be set via CLI flags or environment variables.

| Environment Variable | CLI Flag | Default | Description |
|---|---|---|---|
| `SUBSCRIPTION_URL` | `--subscription-url` | _(empty)_ | Subscription URLs or direct `hysteria://`/`hysteria2://`/`hy2://` links. Comma-separated or repeated. |
| `CHECK_INTERVAL` | `--check-interval` | `300s` | Interval between health checks |
| `CHECK_METHOD` | `--check-method` | `ip` | Check method: `ip` (verify proxy changes IP) or `status` (verify HTTP 2xx) |
| `CHECK_URL` | `--check-url` | `https://api.ipify.org` | URL used for the check request through each proxy |
| `CHECK_TIMEOUT` | `--check-timeout` | `30s` | Timeout for each individual proxy check |
| `METRICS_HOST` | `--metrics-host` | `0.0.0.0` | Host to bind the HTTP server |
| `METRICS_PORT` | `--metrics-port` | `2112` | Port for the HTTP server |
| `METRICS_PROTECTED` | `--metrics-protected` | `false` | Enable Basic Auth for metrics/API endpoints |
| `METRICS_USERNAME` | `--metrics-username` | _(empty)_ | Basic Auth username |
| `METRICS_PASSWORD` | `--metrics-password` | _(empty)_ | Basic Auth password |
| `WEB_PUBLIC` | `--web-public` | `false` | Hide sensitive server details on the dashboard, in the API and in metrics (the `address` label becomes `***`). Proxy names are not masked. Set `ID_SECRET` too. |
| `ID_SECRET` | `--id-secret` | _(empty)_ | Secret key for the proxy `id` (HMAC-SHA256). Without it, a brute force over addresses can find a server from its `id`. Use a long random value, e.g. from `openssl rand -hex 32`. A new secret changes every `id`: metrics start new series and API links by `id` stop working. |
| `LOG_LEVEL` | `--log-level` | `info` | Log level: `debug`, `info`, `warn`, `error` |

---

## 🔗 Endpoints

| Path | Description |
|---|---|
| `/` | 🖥️ Web dashboard |
| `/metrics` | 📈 Prometheus metrics |
| `/api/v1/proxies` | 📋 List all proxies with status and latency |
| `/api/v1/proxies/{id}` | 🔎 Single proxy by stable ID |
| `/api/v1/status` | 📊 Summary: total, up, and down counts |

---

## 📈 Prometheus Metrics

| Metric | Labels | Description |
|---|---|---|
| `hysteria_proxy_status` | `version`, `address`, `name`, `id` | Proxy status: 1 = up, 0 = down |
| `hysteria_proxy_latency_ms` | `version`, `address`, `name`, `id` | Latency in milliseconds (0 if down) |

### 📝 Example Grafana Query

```promql
# Show all proxies that are currently down
hysteria_proxy_status == 0
```

---

## 🔗 URI Formats

### Hysteria v1

```
hysteria://host:port?protocol=udp&auth=123456&peer=sni.domain&insecure=1&upmbps=100&downmbps=100&alpn=hysteria&obfs=xplus&obfsParam=123456#remarks
```

### Hysteria v2

```
hysteria2://[auth@]hostname[:port]/?insecure=1&obfs=salamander&obfs-password=gawrgura&pinSHA256=deadbeef&sni=real.example.com
```

The `hy2://` scheme is also supported.

#### 🔀 Port Hopping

Hysteria v2 supports port hopping as an anti-censorship measure. The port field accepts comma-separated ports and ranges:

```
hysteria2://auth@hostname:443,5000-6000/?insecure=1&obfs=salamander&obfs-password=pw
```

Servers with port hopping addresses in subscription URLs are handled automatically.

---

## 📚 Documentation

Full documentation is available at the [documentation site](https://hysteria-checker.pages.dev) built with MkDocs Material, covering configuration details, API reference, Prometheus metrics, URI formats, and architecture.

To serve locally:

```sh
cd site && .venv/bin/mkdocs serve
```

---

## 📄 License

MIT
