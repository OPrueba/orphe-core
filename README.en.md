# Orphe-Core Binary SDK — Developer Manual (CLI / Sidecar / REST API / Go & Mobile SDK)

> **Language / 語言**: [繁體中文](README.md) | [English](README.en.md)

Orphe-Core is a libp2p / QUIC **Userspace Application Networking** engine providing manual P2P pairing, two-layer access control (Pairing + Service ACL), and local loopback TCP/UDP application forwarding—without TUN/TAP interfaces, OS routing table modifications, or a centralized controller.

> **Official Hosted Relay Node**: Register an account at **[https://orphecore.relay.oprueba.com/](https://orphecore.relay.oprueba.com/)** to obtain your Relay and CRAT Identification multiaddresses before getting started.

---

## Table of Contents

1. [Package Layout, Supported Platforms & Hardware Requirements](#1-package-layout-supported-platforms--hardware-requirements)
   - [1.1 Platform Binaries & SHA-256 Verification](#11-platform-binaries--sha-256-verification)
   - [1.2 Minimum Hardware Requirements (Verified)](#12-minimum-hardware-requirements-verified)
2. [Core Concepts & Two-Layer Authorization](#2-core-concepts--two-layer-authorization)
3. [CLI Reference](#3-cli-reference)
   - [3.1 `start` / `run` Startup Flags](#31-start--run-startup-flags)
   - [3.2 External Management CLI Commands](#32-external-management-cli-commands)
   - [3.3 Quick Start: Pair Two Nodes & Forward HTTP](#33-quick-start-pair-two-nodes--forward-http)
4. [Embedded Sidecar Protocol (Any Language)](#4-embedded-sidecar-protocol-any-language)
5. [Local HTTP REST API, SSE & OpenAPI](#5-local-http-rest-api-sse--openapi)
6. [Go Thin SDK (`sdk/go/orphe`) & Examples](#6-go-thin-sdksdkgoorphe--examples)
7. [Android & iOS Mobile SDK (`.aar` / `.xcframework`)](#7-android--ios-mobile-sdkaar--xcframework)
8. [Troubleshooting & Security Notes](#8-troubleshooting--security-notes)

---

## 1. Package Layout, Supported Platforms & Hardware Requirements

```text
orphe-core/
├── README.md                              # Traditional Chinese Developer Manual
├── README.en.md                           # This English Developer Manual
├── VERSION                                # Build metadata (UTC timestamp, source revision, platforms)
├── go.mod                                 # Zero-dependency Go module for sdk/go/orphe & examples
├── binaries/                              # Standalone cross-platform executables + SHA-256 checksums
│   ├── SHA256SUMS
│   ├── darwin-arm64/                      # macOS Apple Silicon (orphe-core)
│   ├── darwin-amd64/                      # macOS Intel         (orphe-core)
│   ├── linux-amd64/                       # Linux x86_64        (orphe-core)
│   ├── linux-arm64/                       # Linux ARM64         (orphe-core)
│   ├── linux-mipsle/                      # Linux MIPSLE slim   (orphe-core, orphe-core.upx)
│   ├── windows-amd64/                     # Windows x86_64      (orphe-core.exe)
│   └── windows-arm64/                     # Windows ARM64       (orphe-core.exe)
├── mobile/                                # Mobile SDK frameworks
│   ├── OrpheCore.xcframework/             # iOS XCFramework
│   ├── orphe-core.aar                     # Android AAR
│   └── orphe-core-sources.jar             # Android Java interface stubs
├── sdk/go/orphe/                          # Public Go Thin SDK (stdlib only)
├── examples/
│   ├── sdk-full-demo/                     # Full 3-node Go SDK demo
│   ├── sdk-connect/                       # Connect to existing node & subscribe to SSE events
│   ├── router-remote-admin/               # ASUSWRT Router Remote Admin (Web UI + SSH + Telemetry)
│   ├── mobile-ios-swift/                  # iOS Swift integration example
│   └── mobile-android-kotlin/             # Android Kotlin integration example
└── openapi/
    ├── swagger.yaml
    └── swagger.json
```

### 1.1 Platform Binaries & SHA-256 Verification

| OS / Architecture | Binary Path |
| --- | --- |
| macOS Apple Silicon (`arm64`) | `./binaries/darwin-arm64/orphe-core` |
| macOS Intel (`amd64`) | `./binaries/darwin-amd64/orphe-core` |
| Linux x86_64 (`amd64`) | `./binaries/linux-amd64/orphe-core` |
| Linux ARM64 (`arm64`) | `./binaries/linux-arm64/orphe-core` |
| Linux MIPSLE (`mipsle`, `softfloat` slim) | `./binaries/linux-mipsle/orphe-core` (Flash routers: `orphe-core.upx`) |
| Windows x86_64 (`amd64`) | `.\binaries\windows-amd64\orphe-core.exe` |
| Windows ARM64 (`arm64`) | `.\binaries\windows-arm64\orphe-core.exe` |
| iOS (`arm64` + Simulator) | `./mobile/OrpheCore.xcframework` |
| Android (`arm64-v8a` / `armeabi-v7a` / `x86` / `x86_64`) | `./mobile/orphe-core.aar` |

```bash
(cd binaries && shasum -a 256 -c SHA256SUMS)
(cd mobile && shasum -a 256 -c SHA256SUMS)
```

> **Embedded / Low-Memory Router Note (`linux-mipsle`)**:
> - Built with `GOMIPS=softfloat` and `-tags="nodht orphe_slim"` (omits DHT, unused transports, and embedded Swagger UI while keeping QUIC + TLS + Yamux for Direct & Relay).
> - `orphe-core.upx` (5.1 MB) is suitable for Linux 3.x+ routers with Flash (`/jffs`). On Linux 2.6.x or RAM-backed `/tmp` (tmpfs) routers (e.g. RT-AC53), use uncompressed `orphe-core` (22.8 MB).
> - On Linux systems with `MemTotal <= 128 MB`, low-memory tuning (`GOGC=20`, `GOMEMLIMIT`, reduced QUIC receive windows, periodic `FreeOSMemory`) is enabled automatically; you can also configure `--low-memory`, `--mem-limit-mb <MiB>`, and `--metrics-listen 127.0.0.1:19090`.

### 1.2 Minimum Hardware Requirements (Verified)

| Deployment Mode | CPU | RAM (Total / Measured RSS) | Storage |
| --- | --- | --- | --- |
| **Embedded Low-Memory Mode** (`linux-mipsle` slim + `--low-memory`, single process) | Single-core 32-bit MIPS 24Kc (verified on MT7620 / 386 BogoMIPS) | **Min 64 MB** (≥ 34 MB free at boot); measured `VmRSS ≈ 16 MB`; ≥ 128 MB recommended | **Uncompressed**: ≥ 24 MB (22.8 MB binary); **UPX**: ≥ 6 MB Flash (5.1 MB, Linux 3.x+ only, requires ~25 MB extra RAM at unpack) |
| **Standard Mode** (`linux-arm64` / `amd64` / `darwin` / `windows`) | 1 core (≥ 2 cores recommended for high throughput) | **Min 128 MB** (≥ 256 MB recommended); idle/light `VmRSS ≈ 24 MB` | ≥ 35 MB (29–32 MB binary + `state/`; ~14–16 MB on JFFS2 compressed flash) |

---

## 2. Core Concepts & Two-Layer Authorization

1. **Bidirectional Manual Pairing**: Peer A and Peer B must explicitly exchange and authorize each other's base64 Pairing Code before any connection or forwarding is allowed.
2. **Per-Service ACL (`allowed_peers`)**: Services bind strictly to local loopback targets (`127.0.0.1:<port>`) and must explicitly list 1–64 authorized remote Peer IDs.
3. **Automatic NAT Traversal**: Uses Relay reservation + CRAT public endpoint detection, automatically upgrading to **Direct QUIC** hole-punched connections when possible and falling back seamlessly to Relay.

---

## 3. CLI Reference

### 3.1 `start` / `run` Startup Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--state` | `./.orphe-core` | Persistent state directory (`identity.json`, `peers.json`, `application.json`) |
| `--listen` / `--port` | `0.0.0.0` / `0` | Local QUIC IPv4 listen address and UDP port (`0` = automatic) |
| `--relay` | *(required)* | Circuit-v2 Relay multiaddress |
| `--identification` | *(required)* | CRAT Identification multiaddress |
| `--api-listen` | `127.0.0.1:18700` | Loopback HTTP API listen address (`""` disables API) |
| `--api-token` | `""` | Bearer token for local API (or `ORPHE_CORE_API_TOKEN`) |
| `--embedded` | `false` | Sidecar mode (ephemeral loopback port, auto Bearer token, emits JSON ready line) |
| `--ready-file` | `""` | Write sidecar ready JSON payload to file |
| `--watch-stdin` / `--parent-pid` | `false` / `0` | Auto-exit when parent process closes stdin or exits |
| `--low-memory` | `false` (auto on ≤128 MB Linux) | Enable aggressive GC and low-memory QUIC/runtime tuning |
| `--mem-limit-mb` | `0` (auto) | Soft Go memory limit in MiB (`GOMEMLIMIT`) |
| `--metrics-listen` | `""` | Optional loopback HTTP address serving `/metrics` system telemetry (e.g. `127.0.0.1:19090`) |
| `--mdns` / `--dht` | `false` / `false` | Optional LAN mDNS / DHT discovery (off by default) |

### 3.2 External Management CLI Commands

Pass `--api-address 127.0.0.1:<port>` and `--api-token <token>` (plus optional `--json`) to manage a running node:
- Read: `health`, `node`, `config`, `status`, `relay`, `dht`, `code`, `peers`, `peer <id>`, `services`, `forwards`, `sessions`, `events`
- Mutate: `pair <pairing-code>`, `unpair <peer-id>`, `service add/remove`, `forward add/remove`, `ping <peer-id>`

### 3.3 Quick Start: Pair Two Nodes & Forward HTTP

```bash
# Start Node A (Service Provider)
./binaries/darwin-arm64/orphe-core start --state ./node-a --api-listen 127.0.0.1:18701 \
  --relay "<RELAY_MULTIADDR>" --identification "<ID_MULTIADDR>"

# Start Node B (Client)
./binaries/darwin-arm64/orphe-core start --state ./node-b --api-listen 127.0.0.1:18702 \
  --relay "<RELAY_MULTIADDR>" --identification "<ID_MULTIADDR>"
```

Exchange pairing codes via `code` and `pair`, register a service on Node A (`127.0.0.1:<port>` with Node B's Peer ID in `allowed_peers`), and add a local forward on Node B.

---

## 4. Embedded Sidecar Protocol (Any Language)

Launch `orphe-core start --embedded --watch-stdin --state <dir> --relay <addr> --identification <addr>`.
The process writes a single JSON ready line to stdout (and optionally `--ready-file`):

```json
{"event":"ready","pid":12345,"api_address":"127.0.0.1:54321","api_token":"<64-hex>","peer_id":"12D3KooW..."}
```

All subsequent control calls use `http://<api_address>/api/v1/*` with header `Authorization: Bearer <api_token>`.

---

## 5. Local HTTP REST API, SSE & OpenAPI

Full OpenAPI 3.0 specifications are included in `openapi/swagger.yaml` and `openapi/swagger.json`.
Core endpoints:
- `GET /api/v1/health`, `GET /api/v1/node`, `GET /api/v1/status`, `GET /api/v1/node/pairing-code`
- `GET/POST /api/v1/peers`, `DELETE /api/v1/peers/{peer_id}`, `POST /api/v1/peers/{peer_id}/ping`
- `GET/POST /api/v1/services`, `DELETE /api/v1/services/{id}`
- `GET/POST /api/v1/forwards`, `DELETE /api/v1/forwards/{id}`
- `GET /api/v1/sessions`, `GET /api/v1/events` (SSE stream)

---

## 6. Go Thin SDK (`sdk/go/orphe`) & Examples

```go
node, err := orphe.StartManaged(ctx, orphe.LaunchOptions{
    BinaryPath:     "./binaries/linux-arm64/orphe-core",
    StateDir:       "./state",
    Relay:          relayAddr,
    Identification: idAddr,
    LowMemory:      true,
    MemLimitMB:     12,
})
```

See `examples/sdk-full-demo`, `examples/sdk-connect`, and `examples/router-remote-admin` (`README.en.md`) for complete runnable applications.

---

## 7. Android & iOS Mobile SDK (`.aar` / `.xcframework`)

- **iOS**: Drag `mobile/OrpheCore.xcframework` into Xcode and refer to `examples/mobile-ios-swift/`.
- **Android**: Add `mobile/orphe-core.aar` to Gradle `libs/` and refer to `examples/mobile-android-kotlin/`.
- Both platforms expose in-process `Start(configJSON)` / `Request(method, path, bodyJSON)` / `Stop()` without opening an external network listener.

---

## 8. Troubleshooting & Security Notes

- **Loopback-only API & targets**: Local HTTP API and `AddService` targets strictly require `127.0.0.1` / `localhost`.
- **Never commit `state/`**: `identity.json` contains the node's private key.
- **Full Traditional Chinese reference**: See [`README.md`](README.md) for exhaustive JSON request/response schemas and language-specific code snippets.
