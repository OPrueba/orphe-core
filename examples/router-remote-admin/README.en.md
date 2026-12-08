# ASUS Router Remote Administration Example (Orphe-Core Go SDK)

> **Language / 語言**: [繁體中文](README.md) | [English](README.en.md)

This example demonstrates how to build a cross-network, zero-port-forwarding, VPN/TUN-free **ASUSWRT router remote administration application** using the `orphe-core` Go Thin SDK (`sdk/go/orphe`).

The system consists of two independently deployed components:
1. **Router Side (`router-agent` on ARM64/Linux 3.2+ routers, or single-process `orphe-core` lite mode on 60 MB MIPS routers like RT-AC53)**: Publishes the router's **ASUSWRT Web UI (`asus-web`)**, **Dropbear SSH shell (`asus-ssh`)**, and **system/process telemetry (`asus-metrics`)** over encrypted Orphe-Core P2P/Relay tunnels.
2. **Console Side (`console-ui` on Ubuntu/Linux, macOS, or Windows)**: Runs `orphe-core` as a sidecar and serves a bilingual (Traditional Chinese / English) browser dashboard (default `:8090`) providing:
   - **Live & historical router telemetry**: CPU, Load Average, RAM, `/tmp` & `/jffs` disk usage, and `orphe-core` / `router-agent` PID, CPU%, and RSS memory (with 2m / 1h / 6h / 24h / 7d charts and CSV export).
   - **One-click native ASUSWRT Web UI access** via a dedicated reverse proxy port (`:18080`) that preserves root-relative paths and cookies.
   - **Interactive browser SSH terminal** (`xterm.js` ↔ WebSocket ↔ Go SSH client ↔ Orphe-Core P2P tunnel ↔ Dropbear).

---

## Table of Contents

1. [System Architecture](#1-system-architecture)
2. [Project Structure](#2-project-structure)
3. [Hardware Requirements & Building](#3-hardware-requirements--building)
   - [Minimum Router Hardware Requirements (Verified)](#minimum-router-hardware-requirements-verified)
   - [Build Commands](#build-commands)
   - [Long-Term Metrics Persistence & CSV Export](#long-term-metrics-persistence--csv-export)
4. [Deployment](#4-deployment)
   - [4.1 ASUS Router — Standard ARM64 (RT-AC86U / `/jffs`)](#41-asus-router--standard-arm64-rt-ac86u--jffs)
   - [4.2 ASUS Router — Low-Memory MIPS Lite Mode (RT-AC53 / 60 MB RAM / Linux 2.6.36)](#42-asus-router--low-memory-mips-lite-mode-rt-ac53--60-mb-ram--linux-2636)
   - [4.3 Console UI — Ubuntu VM / Linux](#43-console-ui--ubuntu-vm--linux)
   - [4.4 Console UI — macOS & Windows](#44-console-ui--macos--windows)
5. [Bidirectional Pairing](#5-bidirectional-pairing)
6. [Usage](#6-usage)
7. [CLI Flags & Troubleshooting](#7-cli-flags--troubleshooting)

---

## 1. System Architecture

```mermaid
flowchart LR
    Browser["User Browser"]
    subgraph ConsoleHost["Console Host: Ubuntu / macOS / Windows (console-ui)"]
        Portal["Console Portal UI\n:8090\n(/ , /api/* , /api/ssh/ws)"]
        Proxy["ASUS Web Reverse Proxy\n:18080\n(rewrites Host/Referer/Location)"]
        SSHClient["Go SSH Client\n(x/crypto/ssh + PTY)"]
        FwdWeb["Orphe Forward\n127.0.0.1:18081"]
        FwdSSH["Orphe Forward\n127.0.0.1:18022"]
        FwdMetrics["Orphe Forward\n127.0.0.1:18090"]
        OrpheB["orphe-core Sidecar\n(Console Peer)"]
    end

    subgraph Relay["Orphe-Core Relay / CRAT"]
        RelayNode["Relay (UDP 4004)\nIdentification (UDP 4014)"]
    end

    subgraph Router["ASUS Router (RT-AC86U / RT-AC53)"]
        OrpheA["orphe-core\n(Router Peer)"]
        WebSvc["asus-web -> 127.0.0.1:80"]
        SSHSvc["asus-ssh -> 127.0.0.1:22 / 22022"]
        MetricsSvc["asus-metrics -> 127.0.0.1:19090"]
    end

    Browser -->|HTTP / WebSocket| Portal
    Browser -->|One-click HTTP| Proxy
    Portal --> SSHClient --> FwdSSH --> OrpheB
    Proxy --> FwdWeb --> OrpheB
    Portal --> FwdMetrics --> OrpheB
    OrpheB <==>|Direct QUIC Hole Punch / Relay| OrpheA
    OrpheB -.-> RelayNode
    OrpheA -.-> RelayNode
    OrpheA --> WebSvc
    OrpheA --> SSHSvc
    OrpheA --> MetricsSvc
```

### Key Design Highlights
- **Relay & CRAT Identification**: Both peers establish a circuit-v2 Relay reservation (`UDP 4004`) and CRAT public-endpoint detection (`UDP 4014`), automatically upgrading to **Direct QUIC** when possible and falling back seamlessly to Relay when behind strict NAT.
- **Two-Layer Access Control**: Every peer requires explicit **bidirectional pairing** plus per-service **ACL (`AllowedPeers`)**. SSH credentials are sent only in the initial WebSocket JSON frame and are never persisted to disk.
- **Dedicated Reverse Proxy Port (`:18080`)**: ASUSWRT redirects to `/Main_Login.asp` and serves assets from `/`; running the reverse proxy on a dedicated port with `Host`/`Origin`/`Referer`/`Location` rewriting ensures 100% compatibility.

---

## 2. Project Structure

```text
examples/router-remote-admin/
├── go.mod
├── go.sum
├── Makefile
├── README.md                     # Traditional Chinese guide
├── README.en.md                  # This English guide
├── cmd/
│   ├── router-agent/
│   │   ├── main.go               # Sidecar manager + loopback TCP bridge + local admin API
│   │   └── metrics.go            # Router system & process telemetry (/metrics)
│   └── console-ui/
│       ├── main.go               # Console Portal (:8090), forwards, REST API
│       ├── metrics_store.go      # JSONL long-term metrics history & CSV export
│       ├── proxy.go              # ASUSWRT Web UI reverse proxy (:18080)
│       ├── ssh_ws.go             # WebSocket <-> SSH PTY bridge
│       └── web/index.html        # Embedded bilingual web UI (xterm.js)
└── deploy/
    ├── deploy-router.sh          # Standard ARM64 router deployment (/jffs)
    ├── deploy-router-lite.sh     # Low-memory MIPS single-process deployment (/tmp)
    └── deploy-ubuntu.sh          # Ubuntu VM deployment
```

---

## 3. Hardware Requirements & Building

### Minimum Router Hardware Requirements (Verified)

| Deployment Mode | Example Router | CPU | RAM (Total / Measured RSS) | Storage |
| --- | --- | --- | --- | --- |
| **Single-Process Low-Memory Mode** (`deploy-router-lite.sh`, `orphe-core` only) | ASUS RT-AC53 (MT7620, Linux 2.6.36) | Single-core MIPS 24Kc (~580 MHz) | **Min 64 MB** (≥ 34 MB free at boot); measured `VmRSS ≈ 16 MB` | **Uncompressed**: ≥ 24 MB (22.8 MB binary, fits `/tmp` tmpfs); **UPX**: ≥ 6 MB Flash (5.1 MB, Linux 3.x+ only) |
| **Standard Dual-Process Mode** (`deploy-router.sh`, `router-agent` + `orphe-core`) | ASUS RT-AC86U (ARM64, Linux 4.x+) | Dual-core ARM64 / x86_64 | **Min 128 MB** (256 MB+ recommended); combined `VmRSS ≈ 33–40 MB` | ≥ 40 MB (or ~16 MB on JFFS2 compressed flash / ~7–8 MB with UPX) |

### Build Commands

```bash
cd examples/router-remote-admin
go mod tidy

# Linux ARM64 (RT-AC86U + ARM64 Ubuntu VM)
make build-linux-arm64

# Linux MIPSLE (MIPS routers) & UPX-compressed variants (.upx)
make build-linux-mipsle
make compress-upx

# Console UI for all desktop/server platforms (Linux/macOS/Windows amd64 & arm64)
make build-console-all
```

### Long-Term Metrics Persistence & CSV Export
- `console-ui` samples `asus-metrics` every **10s** by default and persists records to `<state>/metrics_history.jsonl` (7-day default retention, zero router Flash wear).
- Switch chart ranges (`2m` / `1h` / `6h` / `24h` / `7d`) or export CSV via `/api/metrics/export?range=24h`.

---

## 4. Deployment

### 4.1 ASUS Router — Standard ARM64 (RT-AC86U / `/jffs`)

```bash
./deploy/deploy-router.sh beachdog@192.168.50.1 2022 /jffs/orphe-remote
ssh -p 2022 beachdog@192.168.50.1 "/jffs/orphe-remote/start.sh"
ssh -p 2022 beachdog@192.168.50.1 "cat /tmp/router-agent.log"
```

### 4.2 ASUS Router — Low-Memory MIPS Lite Mode (RT-AC53 / 60 MB RAM / Linux 2.6.36)

For 32-bit `mipsle` (`softfloat`) routers with 60 MB RAM and no `/jffs` partition:
- Uses single-process slim `binaries/linux-mipsle/orphe-core` with `--low-memory --mem-limit-mb 6 --metrics-listen 127.0.0.1:19090`.
- **UPX note**: `binaries/linux-mipsle/orphe-core.upx` (5.1 MB) is intended for Linux 3.x+ routers with Flash `/jffs`. On Linux 2.6.36 / RAM-backed `/tmp` (tmpfs), use the uncompressed `orphe-core` (avoids UPX 5.x MIPS stub incompatibility on 2.6.36 and shares tmpfs page cache directly for lower total RAM usage).
- **OpenSSH 8.8+ / macOS with legacy Dropbear (`dropbear_2016.74`)**: Add `PubkeyAcceptedAlgorithms +ssh-rsa` for the router host in `~/.ssh/config` to enable passwordless SSH key login.

```bash
./deploy/deploy-router-lite.sh admin@192.168.50.76 22 /tmp/orphe-remote 6
ssh admin@192.168.50.76 "/tmp/orphe-remote/start.sh"
```

### 4.3 Console UI — Ubuntu VM / Linux

```bash
./deploy/deploy-ubuntu.sh parallels@10.100.0.9 ~/orphe-remote-console arm64
```

Customize target router display & proxy settings in `~/orphe-remote-console/start.sh`:

```bash
./console-ui \
  --binary ./orphe-core \
  --state ./state \
  --listen :8090 \
  --router-web-listen :18080 \
  --router-host 192.168.100.1 \
  --router-ssh-target 192.168.50.76:22 \
  --ssh-user admin
```

### 4.4 Console UI — macOS & Windows

```bash
# macOS (Apple Silicon)
./dist/darwin-arm64/console-ui --state ./state-mac --listen :8090 --router-web-listen :18080 --router-host 192.168.100.1

# Windows PowerShell (AMD64)
.\dist\windows-amd64\console-ui.exe --state .\state-win --listen :8090 --router-web-listen :18080 --router-host 192.168.100.1
```

---

## 5. Bidirectional Pairing

1. Retrieve the **Console UI Pairing Code** from `http://<CONSOLE_IP>:8090` (or `state/pairing_code.txt`) and the **Router Pairing Code** from `router-agent` (`state/pairing_code.txt`) or `GET /api/v1/node/pairing-code` on `orphe-core`.
2. **Router side**: Pair the Console UI's pairing code (`POST /pair` on `router-agent`, or `POST /api/v1/peers` + register `asus-web`, `asus-ssh`, `asus-metrics` via `POST /api/v1/services` in lite mode).
3. **Console UI side**: Paste the Router's pairing code into the Console UI pairing box (or `POST http://<CONSOLE_IP>:8090/api/pair`).

---

## 6. Usage

- **Dashboard**: Open `http://<CONSOLE_IP>:8090`. The page title and model header automatically update from live router telemetry (e.g. `RT-AC53 Console`, `RT-AC86U Console`).
- **ASUS Web UI**: Click **Open ASUS Web UI** (`http://<CONSOLE_IP>:18080`).
- **Router Shell (SSH)**: Enter the router username (default from `--ssh-user`) and password, then click **Connect**.

---

## 7. CLI Flags & Troubleshooting

### Key Flags
- `router-agent`: `--binary`, `--state`, `--web-target`, `--ssh-target`, `--admin-listen`, `--low-memory`, `--mem-limit-mb`
- `console-ui`: `--binary`, `--state`, `--listen` (`:8090`), `--router-web-listen` (`:18080`), `--router-host`, `--router-ssh-target`, `--ssh-user`, `--metrics-record-interval` (`10s`), `--metrics-retention` (`168h`)

### Troubleshooting
- **Metrics cards show `--`**: Ensure `asus-metrics` is registered on the router (`router-agent` on `:19090`, or `orphe-core --metrics-listen 127.0.0.1:19090` in lite mode) and authorized for the Console Peer ID.
- **Old router IP shown in SSH panel**: Pass `--router-ssh-target <IP>:<PORT>` and `--ssh-user <USER>` when starting `console-ui`.
- **502 Bad Gateway on `:18080`**: Verify bidirectional pairing is complete and both peers have active Relay/Direct QUIC status on `/api/status`.
