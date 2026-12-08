# ASUS Router 遠端管理範例應用（Orphe-Core Go SDK）

> **語言 / Language**：[繁體中文](README.md) | [English](README.en.md)


本範例示範如何基於 `orphe-core` 的 Go Thin SDK（`sdk/go/orphe`），實作一套跨網路、免開 WAN 連接埠、免設定 VPN/TUN 的 **ASUSWRT 路由器遠端管理應用**。

系統由兩個獨立部署的程式組成：
1. **`router-agent`（部署於 ASUS RT-AC86U / ASUSWRT）**：以 Sidecar 模式啟動 `orphe-core`，將路由器本機的 **ASUSWRT Web 管理介面（`asus-web`）**、**Dropbear SSH 底層終端（`asus-ssh`）** 與 **系統及應用資源遙測端點（`asus-metrics`）** 發布至 Orphe-Core P2P 加密通道。
2. **`console-ui`（部署於 Ubuntu / Linux、macOS 或 Windows）**：以 Sidecar 模式啟動 `orphe-core`，提供支援 **繁體中文 / English 多國語系切換** 的瀏覽器管理儀表板（預設 `:8090`），讓使用者可以：
   - **即時監控 ASUS Router 系統負載與本應用資源佔用**：每 2 秒透過 `asus-metrics` 通道採樣路由器 CPU、Load Average、RAM 使用率、`/jffs` 與 `/tmp` 空間，以及 `router-agent` + `orphe-core` 各自的 PID、CPU% 與 RSS 記憶體佔用。
   - **一鍵跳轉至 ASUS Router 原生 Web 管理介面**（透過專屬反向代理埠 `:18080`，完整保留根路徑與 Cookie 行為）。
   - **輸入路由器帳號密碼（`username` / `password`）直接開啟互動式底層 SSH 終端機**（瀏覽器 `xterm.js` ↔ WebSocket ↔ Go SSH Client ↔ Orphe-Core P2P 通道 ↔ Dropbear）。

---

## 目錄

1. [系統架構](#1-系統架構)
2. [專案目錄結構](#2-專案目錄結構)
3. [環境需求與編譯方式](#3-環境需求與編譯方式)
   - [路由器端最低硬體需求（實測基準）](#路由器端最低硬體需求實測基準)
   - [編譯步驟](#編譯步驟)
   - [長時間系統資源紀錄與匯出](#長時間系統資源紀錄與匯出)
4. [部署步驟](#4-部署步驟)
   - [4.1 部署至 ASUS Router（RT-AC86U / RT-AC53 / ASUSWRT）](#41-部署至-asus-routerrt-ac86u--asuswrt)
   - [4.2 部署至 Ubuntu VM](#42-部署至-ubuntu-vm)
   - [4.3 部署至 macOS（Apple Silicon / Intel）](#43-部署至-macosapple-silicon--intel)
   - [4.4 部署至 Windows（AMD64 / ARM64）](#44-部署至-windowsamd64--arm64)
5. [雙向配對步驟](#5-雙向配對步驟每台管理端初次部署執行一次即可)
6. [操作方式](#6-操作方式)
7. [常用參數與疑難排解](#7-常用參數與疑難排解)

---

## 1. 系統架構

```mermaid
flowchart LR
    Browser["使用者瀏覽器"]
    subgraph ConsoleHost["管理端主機：Ubuntu / macOS / Windows (console-ui)"]
        Portal["Console Portal UI\n:8090\n(/ , /api/* , /api/ssh/ws)"]
        Proxy["ASUS Web Reverse Proxy\n:18080\n(改寫 Host/Referer/Location)"]
        SSHClient["Go SSH Client\n(x/crypto/ssh + PTY)"]
        FwdWeb["Orphe Forward\n127.0.0.1:18081"]
        FwdSSH["Orphe Forward\n127.0.0.1:18022"]
        OrpheB["orphe-core Sidecar\n(Console Peer)"]
    end

    subgraph Relay["Orphe-Core Relay / CRAT"]
        RelayNode["Relay (UDP 4004)\nIdentification (UDP 4014)"]
    end

    subgraph Router["ASUS RT-AC86U (router-agent)"]
        OrpheA["orphe-core Sidecar\n(Router Peer)"]
        WebSvc["asus-web\n127.0.0.1:80"]
        SSHBridge["Loopback TCP Bridge\n127.0.0.1:22022"]
        Httpd["ASUSWRT httpd\n127.0.0.1:80"]
        Dropbear["Dropbear SSH\n192.168.50.1:2022"]
    end

    Browser -->|HTTP / WebSocket| Portal
    Browser -->|一鍵跳轉 HTTP| Proxy
    Portal --> SSHClient
    SSHClient --> FwdSSH
    Proxy --> FwdWeb
    FwdWeb --> OrpheB
    FwdSSH --> OrpheB
    OrpheB <==>|Direct QUIC 打洞 / Relay 中繼| OrpheA
    OrpheB -.->|NAT 偵測與中繼| RelayNode
    OrpheA -.->|NAT 偵測與中繼| RelayNode
    OrpheA --> WebSvc --> Httpd
    OrpheA --> SSHBridge --> Dropbear
```

### 關鍵設計重點

1. **Orphe-Core Relay 與公網偵測（CRAT Identification）位址**：
   - Relay 位址：`/dns4/orphecore.relay.oprueba.com/udp/4004/quic-v1/p2p/12D3KooWCZym6tA5nibhmLBJMTK5v8oigsXLoV8qoo5U7LE264qS`
   - 公網偵測中繼位址：`/dns4/orphecore.relay.oprueba.com/udp/4014/quic-v1/p2p/12D3KooWNh2B9kW1P2eyKAGpMaGVvduATDGQAMeK8jkgqpE63Hgy`
   - 兩端啟動時會先建立 Relay Reservation 並透過 CRAT 偵測公網端點；完成雙向配對後會自動嘗試 **Direct QUIC 打洞**，若無法直連則無縫回退至 Relay 中繼。

2. **為何 `router-agent` 需要內建 Loopback TCP Bridge？**
   - Orphe-Core 基於安全原則，強制要求 `AddService` 的 `Target` 必須是本機 Loopback（`127.0.0.1:<port>`）。
   - 在 ASUSWRT（RT-AC86U）上，`httpd` 同時監聽 `127.0.0.1:80` 與 `192.168.50.1:80`，但 `dropbear` 預設僅監聽 LAN 介面（`192.168.50.1:2022`）。
   - 因此 `router-agent` 會自動偵測目標是否為非 Loopback 位址，並在路由器本機建立輕量級 Loopback TCP Bridge（預設 `127.0.0.1:22022 -> 192.168.50.1:2022`），再將 `127.0.0.1:22022` 註冊為 `asus-ssh` 服務。

3. **為何 ASUS Web UI 使用獨立反向代理埠（`:18080`）？**
   - ASUSWRT 首頁會執行 `window.top.location.href='/Main_Login.asp'`，且內部所有資源與表單（`/login.cgi`、`/js/*`、`/images/*`）皆為根路徑。
   - 若掛載在子路徑（如 `/router/`）會導致跳轉與登入失效。改由獨立埠 `:18080` 提供反向代理，並自動改寫 `Host`、`Origin`、`Referer` 與 `Location` 標頭，即可 100% 相容原生 ASUSWRT 管理介面。

4. **雙層存取控制與帳密安全**：
   - Orphe-Core 強制執行 **雙向手動配對（Pairing）** 與 **服務白名單（Service ACL：`AllowedPeers`）**；未配對或未授權的節點無法存取任何服務（且 Orphe-Core 要求服務至少包含 1 個授權 Peer，`router-agent` 會在首次配對後自動發布 `asus-web` 與 `asus-ssh`）。
   - SSH 登入帳密透過 WebSocket 首個 JSON 訊框傳送（不會出現在 URL Query String 或伺服器紀錄中），僅用於當次 SSH Session 建立，不寫入磁碟。

---

## 2. 專案目錄結構

```text
examples/router-remote-admin/
├── go.mod                        # 獨立 Go Module（replace 指向 ../../）
├── go.sum
├── Makefile                      # 跨平台編譯指令（linux / darwin / windows）
├── README.md                     # 本文件
├── cmd/
│   ├── router-agent/
│   │   ├── main.go               # ASUS Router 端程式（Sidecar + Loopback Bridge + Service 發布）
│   │   └── metrics.go            # 路由器系統與行程資源採樣端點（asus-metrics）
│   └── console-ui/
│       ├── main.go               # 管理端程式（Ubuntu / macOS / Windows：Sidecar + Forward + REST API + Portal Server）
│       ├── metrics_store.go      # 歷史監控紀錄 JSONL 持久化與 CSV 匯出
│       ├── proxy.go              # ASUSWRT Web UI 專屬反向代理（:18080）
│       ├── ssh_ws.go             # WebSocket <-> SSH PTY 橋接（golang.org/x/crypto/ssh）
│       └── web/
│           └── index.html        # 內嵌前端 UI（//go:embed web/* + xterm.js）
└── deploy/
    ├── deploy-router.sh          # 一鍵部署至 ASUSWRT ARM64 路由器（router-agent + orphe-core）
    ├── deploy-router-lite.sh     # 一鍵部署至低記憶體 MIPSLE 路由器（單程序 orphe-core，如 RT-AC53）
    └── deploy-ubuntu.sh          # 一鍵部署至 Ubuntu VM（scp 傳輸）
```

### Go Thin SDK 呼叫流程對照

開發者可依下列順序重現核心整合邏輯：
1. **啟動嵌入式 Sidecar**：`orphe.StartManaged(ctx, orphe.LaunchOptions{BinaryPath, StateDir, Relay, Identification})`
2. **檢查 Relay / CRAT 狀態**：`client.Status(ctx)`
3. **取得本機配對碼**：`client.PairingCode(ctx)`
4. **雙向配對**：兩端分別呼叫 `client.Pair(ctx, remotePairingCode)`
5. **發布服務與 ACL（Router 端）**：`client.AddService(ctx, orphe.Service{ID: "asus-web", Protocol: "tcp", Target: "127.0.0.1:80", AllowedPeers: []string{consolePeerID}})`（`asus-ssh`、`asus-metrics` 同理）
6. **建立本機轉發（管理端）**：`client.AddForward(ctx, orphe.Forward{ID: "fwd-asus-web", Protocol: "tcp", Listen: "127.0.0.1:18081", PeerID: routerPeerID, ServiceID: "asus-web"})`（`fwd-asus-ssh`、`fwd-asus-metrics` 同理）
7. **即時診斷與事件**：`client.Ping(ctx, peerID)`、`client.Peers(ctx)`、`client.SubscribeEvents(ctx)`

---

## 3. 環境需求與編譯方式

### 開發機需求（以 MacBook Air M3 為例）
- Go `1.24+`
- 已取得 `orphe-core` 套件目錄（包含 `binaries/linux-arm64/orphe-core`）

### 路由器端最低硬體需求（實測基準）

| 部署模式 | 適用機型範例 | CPU | RAM（總量 / 實測 RSS） | Storage（儲存空間） |
| --- | --- | --- | --- | --- |
| **單程序低記憶體模式**<br>（`deploy-router-lite.sh`，僅 `orphe-core`） | ASUS RT-AC53（MT7620、Linux 2.6.36） | 單核心 MIPS 24Kc（~580 MHz） | **最低 64 MB**（可用需 ≥ 34 MB）<br>實測 `orphe-core` `VmRSS ≈ 16 MB` | **未壓縮**：≥ 24 MB（執行檔 22.8 MB，可放 `/tmp` tmpfs）<br>**UPX 壓縮**：≥ 6 MB Flash（5.1 MB，需 Linux 3.x+） |
| **標準雙程序模式**<br>（`deploy-router.sh`，`router-agent` + `orphe-core`） | ASUS RT-AC86U（ARM64、Linux 4.x+） | 雙核心 ARM64 / x86_64 | **最低 128 MB**（建議 ≥ 256 MB）<br>兩程序合計 `VmRSS ≈ 33–40 MB` | ≥ 40 MB（未壓縮 29 + 6 MB；JFFS2 壓縮約佔 16 MB，UPX 壓縮約佔 7–8 MB） |

### 編譯步驟

進入範例目錄並下載相依套件、編譯目標平台執行檔：

```bash
cd ~/Documents/code/orphe-core/examples/router-remote-admin
go mod tidy

# 1. 編譯 Linux ARM64（ASUS RT-AC86U + ARM64 Ubuntu VM）
make build-linux-arm64

# 1b. 編譯 Linux MIPSLE（MIPS 路由器）並產生 UPX 壓縮版（.upx）
make build-linux-mipsle
make compress-upx

# 2. 編譯所有平台的 console-ui（Linux ARM64/AMD64、macOS ARM64/AMD64、Windows AMD64/ARM64）
make build-console-all

# 或單獨編譯 macOS / Windows 桌面端 console-ui：
make build-console-darwin-arm64    # dist/darwin-arm64/console-ui (Apple Silicon)
make build-console-darwin-amd64    # dist/darwin-amd64/console-ui (Intel Mac)
make build-console-windows-amd64   # dist/windows-amd64/console-ui.exe (Windows x64)
make build-console-windows-arm64   # dist/windows-arm64/console-ui.exe (Windows ARM64)
```

> **macOS / Windows 本機執行方式**：`console-ui` 會自動偵測同目錄或 `../../binaries/<os>-<arch>/` 下的 `orphe-core`（Windows 自動偵測 `orphe-core.exe`），直接執行即可於本機開啟 `http://127.0.0.1:8090` 並透過 Orphe-Core 連入 ASUS Router：
> - macOS：`./dist/darwin-arm64/console-ui --state ./state-mac`
> - Windows PowerShell：`.\dist\windows-amd64\console-ui.exe --state .\state-win`

### 長時間系統資源紀錄與匯出

- `console-ui` 內建背景紀錄器，預設每 **10 秒**透過 `asus-metrics` 通道採樣並以 JSONL 格式持久化寫入 `<state>/metrics_history.jsonl`（預設保留 **7 天**，不寫入路由器 Flash）。
- 儀表板圖表右上角提供 **`即時 (2m)` / `1h` / `6h` / `24h` / `7d`** 時間範圍切換、區間平均/峰值統計，以及一鍵 **CSV 匯出**（`/api/metrics/export?range=24h`）。
- 可透過 `--metrics-record-interval`（預設 `10s`）與 `--metrics-retention`（預設 `168h`）自訂採樣週期與保留天數。

---

## 4. 部署步驟

### 4.1 部署至 ASUS Router（RT-AC86U / ASUSWRT）

> **ASUSWRT 實務注意事項**：
> - RT-AC86U 內建 Dropbear 未提供 `scp` 與 `sftp-server`，因此檔案傳輸請使用 `gzip -c <file> | ssh -p 2022 ... "gunzip > <dest>"`，同時可縮短傳輸時間。
> - `/jffs` 採用 JFFS2 壓縮檔案系統，`orphe-core`（29 MB）+ `router-agent`（5.9 MB）實際僅佔用約 16 MB 空間，可持久保存於 `/jffs/orphe-remote/`。
> - 執行紀錄建議導向 `/tmp/router-agent.log`（RAM tmpfs），避免過度寫入 Flash。

#### 方式 A：使用部署腳本（推薦）

```bash
cd ~/Documents/code/orphe-core/examples/router-remote-admin
./deploy/deploy-router.sh beachdog@192.168.50.1 2022 /jffs/orphe-remote
```

#### 方式 B：手動部署

```bash
ssh -p 2022 beachdog@192.168.50.1 "mkdir -p /jffs/orphe-remote/state"

gzip -c ../../binaries/linux-arm64/orphe-core | \
  ssh -p 2022 beachdog@192.168.50.1 "gunzip > /jffs/orphe-remote/orphe-core && chmod +x /jffs/orphe-remote/orphe-core"

gzip -c dist/linux-arm64/router-agent | \
  ssh -p 2022 beachdog@192.168.50.1 "gunzip > /jffs/orphe-remote/router-agent && chmod +x /jffs/orphe-remote/router-agent"
```

啟動 `router-agent`：

```bash
ssh -p 2022 beachdog@192.168.50.1 "/jffs/orphe-remote/start.sh"
# 查看啟動紀錄與路由器端 Pairing Code
ssh -p 2022 beachdog@192.168.50.1 "cat /tmp/router-agent.log"
```

#### 方式 C：低記憶體 MIPS 路由器單程序部署（以 ASUS RT-AC53 / MT7620 / 60 MB RAM / Linux 2.6.36 為例）

若路由器為 **32-bit MIPS (`mipsle` softfloat)**、無 `/jffs` 分割區且總記憶體僅 **60 MB**（如 RT-AC53）：
- 改用單程序模式執行精簡版 `binaries/linux-mipsle/orphe-core`（內建 `--low-memory --mem-limit-mb 6 --metrics-listen 127.0.0.1:19090`），省去獨立 `router-agent` 程序所佔用的 `/tmp` 與 Heap 記憶體，實測執行時 `VmRSS` 約 16 MB。
- **UPX 注意事項**：`binaries/linux-mipsle/orphe-core.upx`（5.1 MB）適用於配備 `/jffs` Flash 且核心為 Linux 3.x+ 的 MIPS 路由器；若為 Linux 2.6.36 且僅有 `/tmp`（tmpfs），請使用未壓縮版 `orphe-core`（避免 UPX 5.x MIPS stub 系統呼叫不相容，且未壓縮檔可直接共用 tmpfs page cache、總記憶體佔用更低）。
- **macOS / OpenSSH 8.8+ 連線舊版 Dropbear**：若路由器執行 `dropbear_2016.74` 導致公鑰登入退回密碼，請於 `~/.ssh/config` 針對該主機加入 `PubkeyAcceptedAlgorithms +ssh-rsa`。

```bash
cd ~/Documents/code/orphe-core/examples/router-remote-admin
./deploy/deploy-router-lite.sh admin@192.168.50.76 22 /tmp/orphe-remote 6
ssh admin@192.168.50.76 '/tmp/orphe-remote/start.sh'
```

在 `console-ui` 端可透過 `--router-host`、`--router-ssh-target` 與 `--ssh-user` 動態指定目標路由器資訊（網頁標題與機型會依遙測自動更新）：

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

---

### 4.2 部署至 Ubuntu VM

#### 方式 A：使用部署腳本（推薦）

將 `<UBUNTU_IP>` 替換為您目前可連線的 Ubuntu VM IP（例如 `192.168.55.135` 或 `192.168.2.135`）：

```bash
cd ~/Documents/code/orphe-core/examples/router-remote-admin
./deploy/deploy-ubuntu.sh parallels@<UBUNTU_IP> ~/orphe-remote-console arm64
```

#### 方式 B：手動部署

```bash
ssh parallels@<UBUNTU_IP> "mkdir -p ~/orphe-remote-console/state"
scp -C ../../binaries/linux-arm64/orphe-core dist/linux-arm64/console-ui \
  parallels@<UBUNTU_IP>:~/orphe-remote-console/
ssh parallels@<UBUNTU_IP> "chmod +x ~/orphe-remote-console/orphe-core ~/orphe-remote-console/console-ui"
```

啟動 `console-ui`：

```bash
ssh parallels@<UBUNTU_IP> "~/orphe-remote-console/start.sh"
# 查看啟動紀錄與 Ubuntu 端 Pairing Code
ssh parallels@<UBUNTU_IP> "cat ~/orphe-remote-console/console-ui.log"
```

---

### 4.3 部署至 macOS（Apple Silicon / Intel）

> 依您的 Mac 晶片選擇對應架構：Apple Silicon（M1/M2/M3/M4）為 `darwin-arm64`，Intel Mac 為 `darwin-amd64`。

#### 方式 A：在原始碼目錄直接執行（本機開發 / 測試最快速）

`console-ui` 會自動偵測 `../../binaries/darwin-<arch>/orphe-core`，不需手動複製檔案：

```bash
cd ~/Documents/code/orphe-core/examples/router-remote-admin

# 編譯對應架構（Apple Silicon 用 darwin-arm64，Intel 用 darwin-amd64）
make build-console-darwin-arm64

# 前景啟動（按 Ctrl+C 停止）
./dist/darwin-arm64/console-ui \
  --state ./state-mac \
  --listen :8090 \
  --router-web-listen :18080 \
  --router-host 192.168.50.1
```

#### 方式 B：獨立資料夾部署（可複製至其他 Mac 執行）

將同架構的 `orphe-core` 與 `console-ui` 放入同一個目錄即可獨立運行：

```bash
# 1. 建立部署目錄並複製執行檔（Intel Mac 請將 darwin-arm64 改為 darwin-amd64）
mkdir -p ~/orphe-remote-console/state
cp ../../binaries/darwin-arm64/orphe-core ~/orphe-remote-console/
cp dist/darwin-arm64/console-ui ~/orphe-remote-console/
chmod +x ~/orphe-remote-console/orphe-core ~/orphe-remote-console/console-ui

# （選用）若執行檔是透過瀏覽器或 AirDrop 傳輸至另一台 Mac，先移除隔離屬性避免 Gatekeeper 阻擋
xattr -dr com.apple.quarantine ~/orphe-remote-console/

# 2. 前景啟動（測試用，按 Ctrl+C 停止）
cd ~/orphe-remote-console
./console-ui --binary ./orphe-core --state ./state

# 或背景啟動並輸出日誌
nohup ~/orphe-remote-console/console-ui \
  --binary ~/orphe-remote-console/orphe-core \
  --state ~/orphe-remote-console/state \
  --listen :8090 \
  --router-web-listen :18080 \
  --router-host 192.168.50.1 \
  > ~/orphe-remote-console/console-ui.log 2>&1 &

# 查看啟動紀錄與 macOS 端 Pairing Code
tail -f ~/orphe-remote-console/console-ui.log

# 停止背景服務
pkill -f "orphe-remote-console/console-ui"
```

啟動後於本機瀏覽器開啟 `http://localhost:8090` 即可存取管理介面。

---

### 4.4 部署至 Windows（AMD64 / ARM64）

> 依目標電腦架構選擇對應版本：一般 x64 PC 為 `windows-amd64`，Windows on ARM（含 Parallels ARM64 VM）為 `windows-arm64`。

#### 前置準備：取得兩個必要檔案

在開發機完成編譯（`make build-console-windows-amd64` 或 `make build-console-windows-arm64`）後，準備以下兩個檔案：
- `dist\windows-<arch>\console-ui.exe`
- `..\..\binaries\windows-<arch>\orphe-core.exe`

#### 方式 A：在原始碼目錄直接執行（PowerShell）

若 Windows 機器本身已有完整專案目錄，`console-ui.exe` 會自動偵測 `..\..\binaries\windows-<arch>\orphe-core.exe`：

```powershell
cd <專案路徑>\orphe-core\examples\router-remote-admin

# 一般 x64 PC 使用 windows-amd64（ARM64 請改為 windows-arm64）
.\dist\windows-amd64\console-ui.exe `
  --state .\state-win `
  --listen :8090 `
  --router-web-listen :18080 `
  --router-host 192.168.50.1
```

#### 方式 B：獨立資料夾部署（可複製至其他 Windows 電腦執行）

1. 在 Windows 建立資料夾（例如 `C:\orphe-remote-console\`），將 `console-ui.exe` 與 `orphe-core.exe` 複製到該資料夾內。
2. 開啟 **PowerShell** 並切換至該目錄啟動：

```powershell
cd C:\orphe-remote-console

# 前景啟動（測試用，按 Ctrl+C 停止）
.\console-ui.exe `
  --binary .\orphe-core.exe `
  --state .\state `
  --listen :8090 `
  --router-web-listen :18080 `
  --router-host 192.168.50.1
```

若需要**背景執行**並將輸出導向日誌檔：

```powershell
# 背景啟動
Start-Process -FilePath "C:\orphe-remote-console\console-ui.exe" `
  -ArgumentList "--binary", "C:\orphe-remote-console\orphe-core.exe", "--state", "C:\orphe-remote-console\state", "--listen", ":8090", "--router-web-listen", ":18080", "--router-host", "192.168.50.1" `
  -WorkingDirectory "C:\orphe-remote-console" `
  -RedirectStandardOutput "C:\orphe-remote-console\console-ui.out.log" `
  -RedirectStandardError "C:\orphe-remote-console\console-ui.err.log" `
  -WindowStyle Hidden

# 查看即時日誌（Go log 預設輸出至 stderr）
Get-Content C:\orphe-remote-console\console-ui.err.log -Wait

# 停止背景服務
Stop-Process -Name console-ui, orphe-core -ErrorAction SilentlyContinue
```

> **Windows 防火牆注意事項**：首次執行時，若 Windows Defender 防火牆彈出安全警訊，請勾選「私人網路」並點擊「允許存取」，以確保 Orphe-Core QUIC UDP 打洞與瀏覽器連線正常。啟動後開啟 `http://localhost:8090` 即可存取管理介面。

---

## 5. 雙向配對步驟（每台管理端初次部署執行一次即可）

Orphe-Core 的配對狀態與 PeerID 會持久化於各自的 `state/` 目錄，完成一次雙向配對後，未來重新啟動程式皆會自動恢復連線與通道。若您需要同時從多台裝置（例如 Ubuntu VM + macOS + Windows）管理同一台路由器，只需針對每台管理端重複以下配對步驟即可（`router-agent` 會自動保留並累加已授權的 Peer 清單）。

### 步驟 1：取得兩端的 Pairing Code
- **管理端（Ubuntu / macOS / Windows）**：
  - 打開瀏覽器連入管理介面（本機 macOS / Windows 為 `http://localhost:8090`，Ubuntu VM 為 `http://<UBUNTU_IP>:8090`），展開底部的「**Orphe-Core 節點資訊與雙向配對設定**」複製「本機 Console UI Pairing Code」。
  - 或直接讀取狀態檔：
    - Ubuntu / macOS：`cat ~/orphe-remote-console/state/pairing_code.txt`
    - Windows PowerShell：`Get-Content C:\orphe-remote-console\state\pairing_code.txt`
- **Router 端**：於路由器執行 `cat /jffs/orphe-remote/state/pairing_code.txt`（或查看 `/tmp/router-agent.log`）。

### 步驟 2：在 ASUS Router 端配對管理端（Ubuntu / macOS / Windows）

透過 SSH 帶入 `--pair-code` 啟動 `router-agent`（會自動完成配對並授權 `asus-web`、`asus-ssh` 與 `asus-metrics` 服務）：

```bash
ssh -p 2022 beachdog@192.168.50.1 'killall router-agent 2>/dev/null || true; sleep 1; \
nohup /jffs/orphe-remote/router-agent \
  --binary /jffs/orphe-remote/orphe-core \
  --state /jffs/orphe-remote/state \
  --web-target 127.0.0.1:80 \
  --ssh-target 192.168.50.1:2022 \
  --pair-code "<貼上管理端（Ubuntu / macOS / Windows）的 Pairing Code>" \
  > /tmp/router-agent.log 2>&1 &'
```

> 配對完成並寫入 `/jffs/orphe-remote/state` 後，之後重啟只需直接執行 `/jffs/orphe-remote/start.sh`，不需再次帶 `--pair-code`。

### 步驟 3：在管理端 Console UI 配對 ASUS Router

- **透過瀏覽器**：在 `http://localhost:8090`（或 Ubuntu VM 的 `http://<UBUNTU_IP>:8090`）的「配對 ASUS Router」欄位貼上 Router 的 Pairing Code，點擊 **「配對並建立通道」**。
- **或透過 API**：
  - Linux / macOS：
    ```bash
    curl -sS -X POST http://localhost:8090/api/pair \
      -H "Content-Type: application/json" \
      -d '{"pairing_code":"<貼上 Router 端的 Pairing Code>"}'
    ```
  - Windows PowerShell：
    ```powershell
    Invoke-RestMethod -Method Post -Uri "http://localhost:8090/api/pair" `
      -ContentType "application/json" `
      -Body '{"pairing_code":"<貼上 Router 端的 Pairing Code>"}'
    ```

配對完成後，頁面右上角狀態會顯示：
- `Relay: 已連線`
- `Router: 已連線`
- `Transport: direct QUIC`（或 `relay`）

---

### 5.4 新增第二台以上 `console-ui`（多機同時管理）

同一台 ASUS Router 的 `router-agent` 最多可同時配對並授權 **64 台** `console-ui`（例如 Ubuntu VM、macOS、Windows 同時連線管理同一台路由器）。新增第二台時**不會影響或覆蓋既有已配對的設備**。

#### 步驟 1：在第二台設備啟動 `console-ui`（使用獨立的 `--state` 目錄）

- **macOS（Apple Silicon）**：
  ```bash
  cd ~/Documents/code/orphe-core/examples/router-remote-admin
  ./dist/darwin-arm64/console-ui --state ./state-mac --listen :8090 --router-web-listen :18080
  ```
- **Windows（PowerShell，x64）**：
  ```powershell
  cd C:\path\to\orphe-core\examples\router-remote-admin
  .\dist\windows-amd64\console-ui.exe --state .\state-win --listen :8090 --router-web-listen :18080
  ```
- **另一台 Linux 主機**：
  ```bash
  ./console-ui --binary ./orphe-core --state ./state-linux2 --listen :8090 --router-web-listen :18080
  ```

啟動後，打開第二台設備的瀏覽器連入 `http://127.0.0.1:8090`，展開 **「Orphe-Core 節點與雙向配對」** 並複製 **「本機 Pairing Code」**（或查看該設備 `<state>/pairing_code.txt`）。

#### 步驟 2：在 ASUS Router 端加入第二台 `console-ui` 的配對

執行以下指令將第二台設備的 Pairing Code 傳給 `router-agent`。`router-agent` 會自動保留 `/jffs/orphe-remote/state` 中先前已配對的設備（例如第一台 Ubuntu VM），並同時將 `asus-web`、`asus-ssh`、`asus-metrics` 授權給新加入的設備：

```bash
ssh -p 2022 beachdog@192.168.50.1 'killall router-agent 2>/dev/null || true; sleep 1; \
nohup /jffs/orphe-remote/router-agent \
  --binary /jffs/orphe-remote/orphe-core \
  --state /jffs/orphe-remote/state \
  --web-target 127.0.0.1:80 \
  --ssh-target 192.168.50.1:2022 \
  --pair-code "<貼上第二台 console-ui 的 Pairing Code>" \
  > /tmp/router-agent.log 2>&1 &'
```

#### 步驟 3：在第二台 `console-ui` 完成路由器配對

1. 取得 ASUS Router 的 Pairing Code：
   ```bash
   ssh -p 2022 beachdog@192.168.50.1 "cat /jffs/orphe-remote/state/pairing_code.txt"
   ```
2. 回到第二台設備的瀏覽器（`http://127.0.0.1:8090`），於 **「配對 ASUS Router」** 欄位貼上 Router 的 Pairing Code，點擊 **「配對並建立通道」**。
3. 待右上角顯示 **`已連線 · direct QUIC`**（或 `relay`），且儀表板開始顯示路由器 CPU／記憶體即時曲線後，即完成多機連線設定。

> **多台同時使用注意事項**：
> - **系統資源監控與 SSH 終端**：多台 `console-ui` 可同時並發查看即時與歷史監控曲線、下載 CSV，並各自開啟獨立的 SSH 終端視窗，互不干擾。
> - **ASUSWRT Web 管理介面**：通道本身支援多台同時存取，但 ASUSWRT 原生 `httpd` 韌體同一時間僅允許一個管理員 Web 登入 Session，後登入的裝置會使先前的 Web 管理介面登出。

---

## 6. 操作方式

在瀏覽器開啟管理介面：
- **Portal URL**：
  - macOS / Windows 本機：`http://localhost:8090`
  - Ubuntu VM：`http://<UBUNTU_IP>:8090`

您會看到兩個主要功能卡片：

1. **ASUS Router 管理介面（Web UI）**
   - 點擊 **「開啟 ASUS 管理介面 ↗」**（新分頁）或 **「於目前分頁跳轉」**。
   - 瀏覽器會跳轉至 `http://localhost:18080/`（或 Ubuntu VM 的 `http://<UBUNTU_IP>:18080/`），直接呈現 RT-AC86U 原生 ASUSWRT 登入與管理頁面（`/Main_Login.asp`）。
   - 亦可點擊 **「Ping 測試」** 驗證 Orphe-Core P2P 通道延遲（RTT）。

2. **ASUS 底層終端機（SSH Shell）**
   - 輸入 ASUS Router 的 SSH 帳號（例如 `beachdog`）與密碼。
   - 點擊 **「連線至底層 Shell」**。
   - 畫面下方會展開完整的互動式 `xterm.js` 終端機，支援色彩、Tab 補全、方向鍵、視窗縮放以及常用快速診斷按鈕（`uname -a`、`df -h`、`free`、韌體資訊、檢查 Orphe 行程）。

---

## 7. 常用參數與疑難排解

### 常用啟動參數

| 程式 | 參數 | 預設值 | 說明 |
| :--- | :--- | :--- | :--- |
| `router-agent` | `--web-target` | `127.0.0.1:80` | 路由器 Web UI 目標位址 |
| `router-agent` | `--ssh-target` | `192.168.50.1:2022` | 路由器 SSH 目標位址（非 loopback 會自動橋接） |
| `router-agent` | `--ssh-bridge-listen` | `127.0.0.1:22022` | SSH Loopback Bridge 本機監聽位址 |
| `router-agent` | `--pair-code` | （空） | 啟動時自動配對並授權的遠端 Pairing Code |
| `console-ui` | `--listen` | `:8090` | Console Portal UI 監聽位址 |
| `console-ui` | `--router-web-listen` | `:18080` | ASUSWRT Web UI 反向代理監聽位址 |
| `console-ui` | `--router-host` | `192.168.50.1` | 代理請求改寫的 `Host` 標頭 |
| `console-ui` | `--web-fwd-listen` | `127.0.0.1:18081` | Orphe-Core `asus-web` 本機轉發位址 |
| `console-ui` | `--ssh-fwd-listen` | `127.0.0.1:18022` | Orphe-Core `asus-ssh` 本機轉發位址 |

### 疑難排解

- **Ping 回傳 `stream reset by remote`**：代表單向配對尚未完成（通常是 Router 端尚未配對該管理端，或 ACL 尚未授權），請確認步驟 5.2 與 5.3 皆已執行。
- **SSH 無法使用密碼登入**：請於路由器確認 `nvram get sshd_pass` 回傳 `1`（在 ASUSWRT 管理介面「系統管理 → 系統設定 → 允許密碼登入」中啟用）。
- **macOS 提示「無法打開，因為無法驗證開發者」**：請執行 `xattr -dr com.apple.quarantine ~/orphe-remote-console/` 移除隔離屬性後再啟動。
- **Windows 無法開啟介面或無法建立 Direct QUIC**：請確認 Windows Defender 防火牆已允許 `console-ui.exe` 與 `orphe-core.exe` 存取網路，並確認 `orphe-core.exe` 與 `console-ui.exe` 位於同一資料夾（或已透過 `--binary` 指定完整路徑）。
- **查看各端即時日誌**：
  - Router：`ssh -p 2022 beachdog@192.168.50.1 "tail -f /tmp/router-agent.log"`
  - Ubuntu / macOS：`tail -f ~/orphe-remote-console/console-ui.log`
  - Windows PowerShell：`Get-Content C:\orphe-remote-console\console-ui.err.log -Wait`
