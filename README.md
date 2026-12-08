# Orphe-Core Binary SDK — 開發者完整手冊（CLI / Sidecar / REST API / Go & Mobile SDK）

> **語言 / Language**：[繁體中文](README.md) | [English](README.en.md)

Orphe-Core 是基於 libp2p / QUIC 的 **Userspace Application Networking** 引擎，提供手動 P2P 配對、雙層存取控制（Pairing + Service ACL）與本機 Loopback TCP/UDP 應用程式轉發，不依賴 TUN/TAP、OS 路由表或集中式 Controller。

> **給整合開發者**：本發佈分支僅包含可直接交付與整合的跨平台執行檔、公開 Go Thin SDK、OpenAPI 規格與完整範例程式，無需存取核心原始碼。**閱讀本文件即可完成從快速測試到產品整合的所有步驟。**
>
> **Orphe-Core Relay Node 服務**：官方已部署託管 Relay Node 平台 **[https://orphecore.relay.oprueba.com/](https://orphecore.relay.oprueba.com/)**。開始使用或整合前，請先前往該網站**註冊帳號**以啟用並取得您的 Orphe-Core Relay Node 連線資訊（詳見 [第 3.6 節](#36-tcpudp-傳輸語義relaycrat自訂-relay-與-mdnsdht)）。

---

## 目錄

1. [套件目錄結構與執行檔校驗](#1-套件目錄結構與執行檔校驗)
2. [核心概念、雙層授權與系統限制](#2-核心概念雙層授權與系統限制)
3. [CLI 完整操作手冊](#3-cli-完整操作手冊)
   - [3.1 三種操作介面](#31-三種操作介面)
   - [3.2 `start` / `run` 全部啟動參數](#32-start--run-全部啟動參數)
   - [3.3 外部管理 CLI 完整指令與輸出格式](#33-外部管理-cli-完整指令與輸出格式)
   - [3.4 互動 Console 指令對照](#34-互動-console-指令對照)
   - [3.5 快速上手：同機 A / B 配對與 HTTP / ACL 分享](#35-快速上手同機-a--b-配對與-http--acl-分享)
   - [3.6 TCP/UDP 傳輸語義、Relay/CRAT、自訂 Relay 與 mDNS/DHT](#36-tcpudp-傳輸語義relaycrat自訂-relay-與-mdnsdht)
4. [Sidecar 嵌入式協定規格（適用任意程式語言）](#4-sidecar-嵌入式協定規格適用任意程式語言)
   - [4.1 啟動參數、Ready JSON 與生命周期綁定](#41-啟動參數ready-json-與生命周期綁定)
   - [4.2 Node.js / TypeScript 與 Python 整合範例](#42-nodejs--typescript-與-python-整合範例)
5. [REST API / SSE / Swagger 完整規格](#5-rest-api--sse--swagger-完整規格)
   - [5.1 安全機制、認證、狀態碼與限制](#51-安全機制認證狀態碼與限制)
   - [5.2 全部端點與完整 Request / Response JSON Schema](#52-全部端點與完整-request--response-json-schema)
   - [5.3 即時事件串流（SSE `GET /api/v1/events`）](#53-即時事件串流sse-get-apiv1events)
6. [Go Thin SDK（`sdk/go/orphe`）完整參考與 `examples/` 實作](#6-go-thin-sdksdkgoorphe完整參考與-examples-實作)
   - [6.1 Struct 型別與完整方法簽章](#61-struct-型別與完整方法簽章)
   - [6.2 照著做：`examples/sdk-full-demo`（涵蓋全部功能）](#62-照著做examplessdk-full-demo涵蓋全部功能)
   - [6.3 照著做：`examples/sdk-connect`（連線既有節點與即時事件）](#63-照著做examplessdk-connect連線既有節點與即時事件)
7. [Android / iOS Mobile SDK（`.aar` / `.xcframework`）完整參考](#7-android--ios-mobile-sdkaar--xcframework完整參考)
   - [7.1 匯出介面與 `Config` JSON Schema](#71-匯出介面與-config-json-schema)
   - [7.2 `Request()` 記憶體內呼叫與錯誤格式](#72-request-記憶體內呼叫與錯誤格式)
   - [7.3 iOS（Xcode / Swift）整合步驟與範例](#73-iosxcode--swift整合步驟與範例)
   - [7.4 Android（Gradle / Kotlin）整合步驟與範例](#74-androidgradle--kotlin整合步驟與範例)
8. [常見錯誤排查與安全性須知](#8-常見錯誤排查與安全性須知)

---

## 1. 套件目錄結構與執行檔校驗

### 快速導覽：拿到本專案後從哪裡開始？

| 您的整合情境 | 直接取用的檔案 | 閱讀章節 |
| --- | --- | --- |
| **命令列快速體驗 / 伺服器部署** | `binaries/<os>-<arch>/orphe-core`（Windows 為 `.exe`） | [第 3 節 CLI 操作手冊](#3-cli-完整操作手冊) |
| **Node.js / Electron / Tauri / Python / Rust / C# Sidecar 整合** | `binaries/<os>-<arch>/orphe-core` + `openapi/swagger.yaml` | [第 4 節 Sidecar 協定](#4-sidecar-嵌入式協定規格適用任意程式語言) & [第 5 節 REST API](#5-rest-api--sse--swagger-完整規格) |
| **Go 應用程式整合** | `sdk/go/orphe/` + `examples/sdk-full-demo` | [第 6 節 Go Thin SDK](#6-go-thin-sdksdkgoorphe完整參考與-examples-實作) |
| **iOS App（Xcode / Swift）** | `mobile/OrpheCore.xcframework` + `examples/mobile-ios-swift/OrpheClient.swift` | [第 7.3 節 iOS 整合步驟](#73-iosxcode--swift整合步驟與範例) |
| **Android App（Gradle / Kotlin）** | `mobile/orphe-core.aar` + `examples/mobile-android-kotlin/OrpheClient.kt` | [第 7.4 節 Android 整合步驟](#74-androidgradle--kotlin整合步驟與範例) |

### 完整目錄結構

```text
.
├── README.md                              # 本開發者完整手冊
├── VERSION                                # 發佈版本、建置時間與包含平台清單
├── go.mod                                 # 零外部依賴 Go module（可直接執行 examples/ 與 sdk/go/orphe 測試）
├── binaries/                              # 桌面 / 伺服器端獨立閉源執行檔
│   ├── SHA256SUMS                         # 全部桌面/伺服器執行檔 SHA-256 校驗清單
│   ├── darwin-arm64/                      # macOS Apple Silicon (orphe-core, orphe-core.sha256)
│   ├── darwin-amd64/                      # macOS Intel         (orphe-core, orphe-core.sha256)
│   ├── linux-amd64/                       # Linux x86_64        (orphe-core, orphe-core.sha256[, .asc])
│   ├── linux-arm64/                       # Linux ARM64         (orphe-core, orphe-core.sha256[, .asc])
│   ├── linux-mipsle/                      # Linux MIPSLE 精簡版 (orphe-core, orphe-core.upx, *.sha256)
│   ├── windows-amd64/                     # Windows x86_64      (orphe-core.exe, orphe-core.exe.sha256)
│   └── windows-arm64/                     # Windows ARM64       (orphe-core.exe, orphe-core.exe.sha256)
├── mobile/                                # 行動端閉源 SDK Framework
│   ├── SHA256SUMS                         # 行動端 SDK SHA-256 校驗清單
│   ├── OrpheCore.xcframework/             # iOS XCFramework（實機 ios-arm64 + 模擬器 arm64/x86_64）
│   ├── orphe-core.aar                     # Android AAR（arm64-v8a / armeabi-v7a / x86 / x86_64）
│   ├── orphe-core.aar.sha256              # Android AAR 個別雜湊值
│   └── orphe-core-sources.jar             # Android Java 介面註解（供 IDE 自動補全用，不含核心原始碼）
├── sdk/
│   └── go/orphe/                          # 僅依賴 Go 標準庫的公開 Go Thin SDK
├── examples/
│   ├── sdk-full-demo/                     # 完整 3 節點端到端 Go SDK 範例
│   ├── sdk-connect/                       # 連線既有節點與 SSE 訂閱 Go SDK 範例
│   ├── mobile-ios-swift/                  # iOS Swift 整合封裝範例
│   └── mobile-android-kotlin/             # Android Kotlin 整合封裝範例
└── openapi/
    ├── swagger.yaml                       # OpenAPI 規格（可用於 openapi-generator 產生各語言 Client）
    └── swagger.json
```

### 選擇對應平台執行檔與驗證 SHA-256

依開發或部署環境選擇對應的執行檔路徑（下文範例中以 `ORPHE_BIN` 表示）：

| 作業系統 / 架構 | 檔案路徑 |
| --- | --- |
| macOS Apple Silicon (`arm64`) | `./binaries/darwin-arm64/orphe-core` |
| macOS Intel (`amd64`) | `./binaries/darwin-amd64/orphe-core` |
| Linux x86_64 (`amd64`) | `./binaries/linux-amd64/orphe-core` |
| Linux ARM64 (`arm64`) | `./binaries/linux-arm64/orphe-core` |
| Linux MIPSLE (`mipsle`, `softfloat` 精簡版) | `./binaries/linux-mipsle/orphe-core`（Flash 路由器可選 `orphe-core.upx`） |
| Windows x86_64 (`amd64`) | `.\binaries\windows-amd64\orphe-core.exe` |
| Windows ARM64 (`arm64`) | `.\binaries\windows-arm64\orphe-core.exe` |
| iOS (`arm64` + Simulator) | `./mobile/OrpheCore.xcframework` |
| Android (`arm64-v8a` / `armeabi-v7a` / `x86` / `x86_64`) | `./mobile/orphe-core.aar` |

> **嵌入式 / 低記憶體路由器提示（`linux-mipsle`）**：
> - `linux-mipsle` 採用精簡建置（`-tags="nodht orphe_slim"`，`GOMIPS=softfloat`），並隨附 UPX 壓縮版 `orphe-core.upx`（5.1 MB，適用於具 `/jffs` Flash 且核心為 Linux 3.x+ 的路由器；Linux 2.6.x 或純 `/tmp` tmpfs 環境建議使用未壓縮版 `orphe-core`）。
> - Linux 總記憶體 `<= 128 MB` 時會自動啟用低記憶體調優（`GOGC=20`、`GOMEMLIMIT`、縮減 QUIC 視窗），亦可手動傳入 `--low-memory`、`--mem-limit-mb <MiB>` 與 `--metrics-listen 127.0.0.1:19090`（Go Thin SDK 對應 `LaunchOptions.LowMemory` / `MemLimitMB`）。

### 最低硬體需求（實測基準）

| 部署模式 | CPU | RAM（總量 / 執行時 RSS） | Storage（儲存空間） |
| --- | --- | --- | --- |
| **嵌入式低記憶體模式**<br>（`linux-mipsle` 精簡版 + `--low-memory`，單程序） | 單核心 32-bit MIPS 24Kc<br>（實測 MT7620 / 386 BogoMIPS） | **最低 64 MB**（可用需 ≥ 34 MB）<br>實測 `VmRSS ≈ 16 MB`；建議 ≥ 128 MB | **未壓縮**：≥ 24 MB（執行檔 22.8 MB，適用 `/tmp` tmpfs 或 Linux 2.6.x）<br>**UPX 壓縮**：≥ 6 MB Flash（5.1 MB，需 Linux 3.x+ 且解壓時需額外 ~25 MB RAM） |
| **標準模式**<br>（`linux-arm64` / `amd64` / `darwin` / `windows`） | 1 核心（高吞吐建議 ≥ 2 核心） | **最低 128 MB**（建議 ≥ 256 MB）<br>實測待機/輕載 `VmRSS ≈ 24 MB` | ≥ 35 MB（執行檔 29–32 MB + `state/`；JFFS2 壓縮檔案系統實際約佔 14–16 MB） |

> 註：以上數據為實機驗證結果（ASUS RT-AC53 / Linux 2.6.36 60 MB RAM 單程序 `orphe-core`，以及 Ubuntu 24.04 ARM64 `orphe-core`）。若在路由器上同時執行第二支 Go Sidecar（如 `router-agent`），建議總 RAM 至少 **128 MB**、可寫儲存至少 **32 MB**（或搭配 JFFS2 / UPX）。

```bash
# macOS / Linux 驗證全部桌面與行動端產物雜湊值
(cd binaries && shasum -a 256 -c SHA256SUMS)
(cd mobile && shasum -a 256 -c SHA256SUMS)

# 或僅驗證單一平台（以 macOS arm64 為例）
(cd binaries/darwin-arm64 && shasum -a 256 -c orphe-core.sha256)

# 確認執行權限並查看版本
chmod +x ./binaries/darwin-arm64/orphe-core
./binaries/darwin-arm64/orphe-core version
```

Windows PowerShell 驗證範例：
```powershell
Get-FileHash .\binaries\windows-amd64\orphe-core.exe -Algorithm SHA256
Get-Content .\binaries\windows-amd64\orphe-core.exe.sha256
.\binaries\windows-amd64\orphe-core.exe version
```

---

## 2. 核心概念、雙層授權與系統限制

```mermaid
flowchart LR
  AApp["提供端本機服務\n127.0.0.1:18870"] <-->|Loopback TCP/UDP| AC["Node A: Orphe-Core\nService web + allowed_peers"]
  AC <-->|libp2p QUIC / Relay / CRAT| BC["Node B: Orphe-Core\nForward to-a"]
  AC <-->|libp2p QUIC / Relay / CRAT| CC["Node C: Orphe-Core\nForward to-a"]
  BC <-->|127.0.0.1:18880| BW["Node B 應用程式"]
  CC <-->|127.0.0.1:18881| CW["Node C 應用程式"]
```

### 核心名詞
| 名詞 | 說明 | 範例 |
| --- | --- | --- |
| **Node** | 一個獨立的 Orphe-Core 執行個體與狀態目錄（含 Ed25519 私鑰） | `--state ./node-a` |
| **Peer ID** | 由 Ed25519 身分導出的公開節點識別碼 | `12D3KooW...` |
| **Pairing Code** | 含 Peer ID 與 multiaddresses 的公開 Base64 字串（**不含私鑰**） | `eyJ2ZXJzaW9u...` |
| **Service** | **服務提供端**宣告的本機 Loopback TCP/UDP 目標與存取白名單 | `web -> 127.0.0.1:18870` |
| **Forward** | **服務使用端**建立的本機 Loopback 監聽埠，導向遠端 Peer 的指定 Service | `127.0.0.1:18880 -> A/web` |
| **Local API** | 本機 HTTP REST / SSE 管理端點（僅監聽 Loopback） | `127.0.0.1:18700` 或動態埠 `127.0.0.1:0` |

### 開發前必知的硬性規格與系統限制
| 項目 | 規則 / 上限 | 說明 |
| --- | --- | --- |
| **兩層授權（缺一不可）** | Pairing + `Service.allowed_peers` | 雙方須各自 `pair` 對方；單純配對**無法**存取服務，必須加入目標 Service 的 `allowed_peers` |
| **Service / Forward ID** | 長度 `1–96`、僅限 `[a-zA-Z0-9._-]` | 不合法會回傳 `409 Conflict` |
| **Protocol** | 僅接受小寫 `"tcp"` 或 `"udp"` | 提供端 Service 與使用端 Forward 的協定必須一致 |
| **Target / Listen 位址** | **僅允許數字 Loopback IP** + 埠號 `1–65535` | 必須為 `127.0.0.1:PORT` 或 `[::1]:PORT`；**不接受** `localhost`、`0.0.0.0`、LAN/公網 IP 或 `:0` |
| **Service `allowed_peers`** | 最少 `1` 個、最多 `64` 個已配對 Peer ID | 移除最後一個允許的 Peer 時，該 Service 會一併被刪除 |
| **應用層訊息長度** | `1–4096` bytes | `POST /api/v1/peers/{peer_id}/message` 超過或為空回傳 `400` |
| **同時轉發 Session 上限** | 單一 Node 最多 `128` 個作用中 Session | 超過上限新連線會被拒絕 |
| **HTTP API 請求上限** | 最大 `64 KiB`、嚴格單一 JSON 物件 | 禁止未知欄位（`400`），帶 Body 時 `Content-Type` 必須為 `application/json`（否則 `415`） |
| **Relay 與 CRAT** | **永遠啟用，無法關閉（必填）** | 不內建預設位址，啟動時必須同時提供 `--relay` 與 `--identification` 並成功取得 Relay Reservation，無法停用 |
| **mDNS 與 DHT** | **預設關閉（opt-in）** | 僅為已手動配對的 Peer 建議候選位址，絕不自動配對或修改 ACL |

---

## 3. CLI 完整操作手冊

### 3.1 三種操作介面

| 介面 | 執行位置 | 語法範例 | 說明 |
| --- | --- | --- | --- |
| **Node 啟動** | OS Shell | `$ORPHE_BIN start --state ./a --relay <RELAY> --identification <ID>` | 啟動 QUIC、Relay/CRAT、本機 API 與 Console（或加 `--embedded` 作為 SDK sidecar） |
| **外部管理 CLI** | 另一個 OS Shell | `$ORPHE_BIN peers --api-address 127.0.0.1:18700` | 呼叫本機已啟動 Node 的 REST API；預設輸出人類可讀表格，加 `--json` 輸出原始 API JSON |
| **互動 Console** | `orphe-core>` 提示符 | `service add web tcp 127.0.0.1:18870 --allow-peer <ID>` | 直接操作當前 Node（未加 `--no-stdin` / `--embedded` 時啟用） |

### 3.2 `start` / `run` 全部啟動參數

語法：`$ORPHE_BIN start [OPTIONS]`（`run` 為別名）。

| 參數 | 預設值 | 說明 |
| --- | --- | --- |
| `--state DIR` | `./.orphe-core` | 持久化目錄（儲存 `identity.json`、`peers.json`、`application.json`） |
| `--listen IPV4` | `0.0.0.0` | QUIC UDP 監聽 IPv4 位址（同機開發可設 `127.0.0.1`） |
| `--port UDP_PORT` | `0` | QUIC UDP 監聽埠（`0` 由作業系統自動分配） |
| `--advertise MULTIADDR` | 空 | 額外公告公網 QUIC multiaddr（不會自動做路由器 Port Forward） |
| `--relay MULTIADDR` | **必填**（無預設） | circuit-v2 Relay 位址；**必填且無法停用 Relay/CRAT** |
| `--identification MULTIADDR` | **必填**（無預設） | CRAT Identification Host 位址；**啟動時必須與 `--relay` 一併提供** |
| `--udp-mode MODE` | `auto` | `auto`（Direct 優先 Native Datagram，否則可靠 Stream）或 `stream`（強制 Stream） |
| `--mdns` | `false` | 啟用 `_orphe-core._udp` LAN 探索（僅服務已配對 Peer） |
| `--dht` | `false` | 啟用 DHT 探索（未指定 `--bootstrap` 時自動使用內建 Bootstrap） |
| `--bootstrap ADDR1,ADDR2` | 空 | 覆寫 DHT Bootstrap 位址，**必須搭配 `--dht`** |
| `--pair PAIRING_CODE` | 空 | 啟動時預先授權一個公開配對碼 |
| `--api-listen IP:PORT` | `127.0.0.1:18700` | 本機管理 API 位址（僅允許數字 Loopback；支援 `127.0.0.1:0` 動態埠；空字串 `''` 停用） |
| `--no-stdin` | `false` | 不開啟互動 Console（背景執行用） |
| `--embedded` | `false` | **SDK Sidecar 模式**：隱藏 Console 訊息、未覆寫 `--api-listen` 時改用 `127.0.0.1:0` 動態埠、未指定 Token 時自動產生 32-byte 隨機 hex Token、就緒後向 stdout 輸出單行 Ready JSON |
| `--api-token TOKEN` | 空（或讀取 `ORPHE_CORE_API_TOKEN`） | 啟用本機 HTTP API Bearer Token 驗證 |
| `--ready-file PATH` | 空 | 就緒後以 `0600` 權限原子寫入 Ready JSON，正常退出時自動刪除 |
| `--watch-stdin` | `false` | 標準輸入關閉（EOF）時自動優雅退出（防父程序異常結束留下孤兒行程） |
| `--parent-pid PID` | `0` | 每秒檢查父程序 PID 存活狀態，父程序消失時自動優雅退出 |

### 3.3 外部管理 CLI 完整指令與輸出格式

全域旗標：`[--api-address 127.0.0.1:18700] [--api-token TOKEN] [--json]`（亦讀取環境變數 `ORPHE_CORE_API_TOKEN`）。失敗時於 stderr 輸出 `error: ...` 並以非零結束碼結束。

| 指令 | 位置參數 | 預設文字輸出說明 |
| --- | --- | --- |
| `health` | 無 | `State: running`（本機 API 存活檢查） |
| `node` | 無 | `Peer ID` 與 `Local multiaddresses` |
| `config` | 無 | 有效啟動設定（唯讀，不含 `api_token`） |
| `status` | 無 | Relay、CRAT、DHT、mDNS 即時狀態 |
| `relay` | 無 | Relay Reservation 有效狀態、過期時間、CRAT 觀測端點 |
| `dht` | 無 | DHT 執行狀態與 Bootstrap 連線數 |
| `code` | 無 | 公開 Base64 Pairing Code |
| `peers` | 無 | `PEER ID / STATUS / TRANSPORT / REMOTE` 表格 |
| `peer <PEER_ID>` | 已配對 Peer ID | 顯示單一 Peer 詳細資訊（狀態、路徑、遠端位址、所有位址） |
| `events` | 無 | 即時串流 `/api/v1/events` SSE 事件（`--json` 輸出原始 JSON，`Ctrl+C` 結束） |
| `pair <CODE>` | 對端完整公開配對碼 | `Paired: <PEER_ID>` |
| `ping <PEER_ID>` | 已配對 Peer ID | `pong from <PEER_ID>` |
| `send <PEER_ID> <TEXT...>` | Peer ID 與訊息文字 | `ack received` |
| `refresh <PEER_ID>` | 已配對 Peer ID | `Peer addresses refreshed: <PEER_ID>` |
| `unpair <PEER_ID>` | 已配對 Peer ID | `Unpaired: <PEER_ID>`（同步撤銷相關 ACL 與 Forward） |
| `services` | 無 | `SERVICE / PROTOCOL / TARGET / ALLOWED PEERS` 表格 |
| `service-add <ID> <tcp\|udp> <TARGET> <PEER_IDS>` | Service ID、協定、Loopback 目標、逗號分隔 Peer IDs | `Service added: <ID> (<proto> -> <target>)` |
| `service-allow <SERVICE_ID> <PEER_ID>` | Service ID、已配對 Peer ID | `Allowed peer <PEER_ID> for service <ID>` |
| `service-deny <SERVICE_ID> <PEER_ID>` | Service ID、Peer ID | `Denied peer <PEER_ID> for service <ID>` |
| `service-rm <SERVICE_ID>` | Service ID | `Service removed: <ID>` |
| `forwards` | 無 | `FORWARD / PROTOCOL / LISTEN / PEER ID / SERVICE` 表格 |
| `forward-add <ID> <tcp\|udp> <LISTEN> <PEER_ID> <SERVICE_ID>` | Forward ID、協定、Loopback 監聽、遠端 Peer ID、遠端 Service ID | `Forward added: <ID> (...)` |
| `forward-rm <FORWARD_ID>` | Forward ID | `Forward removed: <ID>` |
| `sessions` | 無 | `ID / PROTO / FORWARD / SERVICE / PEER ID / PATH / TX / RX / DROPPED` 表格 |
| `help [CMD]` / `version` | 選填子指令名稱 | 不需執行中 Node，直接顯示說明或版本 |

### 3.4 互動 Console 指令對照

在 `orphe-core>` 提示符下直接輸入（支援不歧義 Peer ID 前綴）：

| Console 指令 | 說明 |
| --- | --- |
| `help` / `code` / `peers` / `sessions` / `quit` | 說明、配對碼、Peer 列表、Session 列表、結束節點 |
| `pair <CODE>` / `unpair <PEER>` / `refresh <PEER>` | 配對、解除配對、更新位址 |
| `ping <PEER>` / `send <PEER> <TEXT>` | 應用層 Ping 與訊息 |
| `service add <ID> <tcp\|udp> <TARGET> --allow-peer <ID1,ID2>` | 新增 Service |
| `service list` / `service allow <ID> <PEER>` / `service deny <ID> <PEER>` / `service rm <ID>` | 管理 Service 與 ACL |
| `forward add <ID> <tcp\|udp> <LISTEN> --peer <PEER> [--service <SVC>]` | 新增 Forward（省略 `--service` 時預設等於 Forward ID） |
| `forward list` / `forward rm <ID>` | 列出或移除 Forward |
| `debug-drop-direct <PEER>` | 故障演練：關閉 Direct QUIC 以測試 Relay Fallback 與自動恢復 |

### 3.5 快速上手：同機 A / B 配對與 HTTP / ACL 分享

```mermaid
flowchart LR
  ACmd["Node A 指令（API 18700）\nstart / pair B / ping / send\nservice-add web"] -.-> AC
  AApp["Node A 本機 HTTP\n127.0.0.1:18870"] <-->|Loopback TCP| AC["Node A: Orphe-Core\nQUIC :41001 / API :18700\nService web + ACL (B_ID)"]
  AC <-->|libp2p QUIC / Relay / CRAT| BC["Node B: Orphe-Core\nQUIC :41002 / API :18701\nForward to-a"]
  BCmd["Node B 指令（API 18701）\nstart / pair A / forward-add to-a"] -.-> BC
  BC <-->|127.0.0.1:18880| BApp["Node B: curl\nhttp://127.0.0.1:18880/demo.txt"]
```

```bash
# 先依目前平台設定執行檔路徑（以下以 macOS Apple Silicon 為例；Linux 請改為 ./binaries/linux-amd64/orphe-core）
export ORPHE_BIN=./binaries/darwin-arm64/orphe-core
# 設定從官方平台（https://orphecore.relay.oprueba.com/）或自建伺服器取得的 Relay 與 Identification 位址
export ORPHE_RELAY='/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID'
export ORPHE_ID='/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID'

# Terminal 1：[Node A] 啟動服務提供端（API 預設 127.0.0.1:18700）
"$ORPHE_BIN" start --state ./demo-a --listen 127.0.0.1 --port 41001 --api-listen 127.0.0.1:18700 \
  --relay "$ORPHE_RELAY" --identification "$ORPHE_ID"

# Terminal 2：[Node B] 啟動使用端（API 127.0.0.1:18701）
"$ORPHE_BIN" start --state ./demo-b --listen 127.0.0.1 --port 41002 --api-listen 127.0.0.1:18701 \
  --relay "$ORPHE_RELAY" --identification "$ORPHE_ID"

# Terminal 3：透過外部管理 CLI 分別操作 Node A（預設 18700）與 Node B（--api-address 127.0.0.1:18701）
export ORPHE_BIN=./binaries/darwin-arm64/orphe-core

# 1) 取得雙方 Peer ID 與 Pairing Code
A_ID=$("$ORPHE_BIN" node --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["peer_id"])')                                 # [Node A]
B_ID=$("$ORPHE_BIN" node --api-address 127.0.0.1:18701 --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["peer_id"])') # [Node B]
A_CODE=$("$ORPHE_BIN" code --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["pairing_code"])')                                 # [Node A]
B_CODE=$("$ORPHE_BIN" code --api-address 127.0.0.1:18701 --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["pairing_code"])') # [Node B]

# 2) 雙向配對與連線測試
"$ORPHE_BIN" pair "$B_CODE"                                      # [Node A] 配對 B
"$ORPHE_BIN" pair "$A_CODE" --api-address 127.0.0.1:18701        # [Node B] 配對 A
"$ORPHE_BIN" peers                                               # [Node A] 查詢已配對節點
"$ORPHE_BIN" ping "$B_ID"                                        # [Node A] Ping B
"$ORPHE_BIN" send "$B_ID" hello from A                           # [Node A] 傳送訊息給 B

# 3) [Node A] 啟動本機 HTTP 服務並建立 Service（只授權 B）
mkdir -p ./http && printf 'hello from A\n' > ./http/demo.txt
python3 -m http.server 18870 --bind 127.0.0.1 --directory ./http &
"$ORPHE_BIN" service-add web tcp 127.0.0.1:18870 "$B_ID"

# 4) [Node B] 建立本機 Forward 並透過隧道存取 Node A 的 HTTP 服務
"$ORPHE_BIN" forward-add to-a tcp 127.0.0.1:18880 "$A_ID" web --api-address 127.0.0.1:18701
curl -sS http://127.0.0.1:18880/demo.txt
```

### 3.6 TCP/UDP 傳輸語義、Relay/CRAT、自訂 Relay 與 mDNS/DHT

- **官方 Orphe-Core Relay Node（註冊帳號使用）**：
  - 請先前往 **[https://orphecore.relay.oprueba.com/](https://orphecore.relay.oprueba.com/)** 註冊帳號並登入，即可使用已部署好的 Orphe-Core Relay Node 服務並取得對應的 Relay / Identification 連線位址。
  - 取得位址後，可透過 CLI 參數 `--relay` / `--identification`、Go SDK 的 `LaunchOptions.Relay` / `LaunchOptions.Identification`，或行動端 SDK `Config` JSON 的 `relay` / `identification` 欄位套用。
- **UDP 傳輸模式**：`--udp-mode auto` 於 Direct QUIC 優先使用不可靠、受 MTU 限制的 Native QUIC Datagram（Session `transport` 顯示 `direct-quic (udp-datagram)`，超過 MTU 的封包不會自動降級而是計入 `dropped`）；走 Relay 或 `--udp-mode stream` 時改用可靠 Stream Framing（`udp-framed`，最大單包 `65507` bytes）。測 `iperf3 -u` 須同時建立 TCP 與 UDP 兩條 Forward。
- **自訂 Relay 與 Identification（啟動必填）**：Orphe-Core **不內建預設的 Relay 與 Identification 位址**，每次啟動都必須同時指定 `--relay` 與 `--identification`（可使用上方官方平台取得之位址或自建伺服器）：
  ```bash
  "$ORPHE_BIN" start --state ./node \
    --relay '/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID' \
    --identification '/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID'
  ```
- **mDNS / DHT**：皆預設關閉，僅針對已配對 Peer 提供候選位址（啟動時仍須帶 `--relay` 與 `--identification`）：
  ```bash
  "$ORPHE_BIN" start --relay "$ORPHE_RELAY" --identification "$ORPHE_ID" --mdns
  "$ORPHE_BIN" start --relay "$ORPHE_RELAY" --identification "$ORPHE_ID" --dht
  "$ORPHE_BIN" start --relay "$ORPHE_RELAY" --identification "$ORPHE_ID" --dht --bootstrap '/ip4/X/udp/4001/quic-v1/p2p/ID1,/ip4/Y/udp/4001/quic-v1/p2p/ID2'
  ```

---

## 4. Sidecar 嵌入式協定規格（適用任意程式語言）

如果你開發的是 **Electron / Tauri / Node.js / Python / Rust / C# / C++** 桌面或伺服器應用，只需隨包附帶對應平台的 `orphe-core` 執行檔，照以下協定啟動與通訊即可。

### 4.1 啟動參數、Ready JSON 與生命周期綁定

1. **建議啟動指令**：
   ```bash
   ./binaries/darwin-arm64/orphe-core start --embedded --watch-stdin --state /path/to/app/state \
     --relay '/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID' \
     --identification '/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID'
   ```
   - 若想由父程序自訂 Token，請透過環境變數 `ORPHE_CORE_API_TOKEN=<random-secret>` 傳入（避免 Token 出現在 `ps aux` 命令列中）；若未傳入，`--embedded` 會自動產生 32-byte 隨機 hex Token。
   - 若未顯式指定 `--api-listen`，`--embedded` 自動綁定 `127.0.0.1:0`（系統配置空閒埠），多個使用 Orphe-Core 的 App 同機運行互不衝突。
   - 若啟動器無法保持 stdin pipe，可改用 `--parent-pid <PID>`，或同時指定 `--ready-file /path/to/ready.json`（權限 `0600`）。

2. **Stdout Ready 握手訊號（單行 JSON）**：
   當 Relay Reservation 建立完成且本機 HTTP API 開始監聽後，`orphe-core` 會向 stdout 輸出唯一一行 JSON：
   ```json
   {
     "event": "ready",
     "pid": 12345,
     "api_address": "127.0.0.1:54321",
     "api_token": "9a8b7c6d...",
     "peer_id": "12D3KooW..."
   }
   ```
   父程序讀取到此行後，即可持續丟棄/記錄後續輸出（避免 stdout buffer 滿阻塞），並以 `http://<api_address>` 與 `Authorization: Bearer <api_token>` 呼叫第 5 節所有 REST / SSE 端點。

3. **優雅關閉**：
   關閉傳給子程序的 `stdin` pipe（搭配 `--watch-stdin`），或送出 `SIGINT` / `SIGTERM`，`orphe-core` 會關閉所有轉發監聽埠、P2P 連線與刪除 `--ready-file` 後退出（即使父程序遭 `kill -9`，OS 也會自動關閉 stdin pipe 讓 sidecar 自行退出）。

### 4.2 Node.js / TypeScript 與 Python 整合範例

#### Node.js / TypeScript
```ts
import { spawn } from "node:child_process";
import readline from "node:readline";

async function startOrpheSidecar(binPath: string, stateDir: string, relay: string, identification: string) {
  const proc = spawn(
    binPath,
    ["start", "--embedded", "--watch-stdin", "--state", stateDir, "--relay", relay, "--identification", identification],
    {
      stdio: ["pipe", "pipe", "pipe"],
    },
  );

  const ready = await new Promise<{ api_address: string; api_token: string; peer_id: string }>((resolve, reject) => {
    const rl = readline.createInterface({ input: proc.stdout });
    rl.on("line", (line) => {
      try {
        const msg = JSON.parse(line);
        if (msg.event === "ready") {
          rl.close();
          resolve(msg);
        }
      } catch {}
    });
    proc.once("exit", (code) => reject(new Error(`orphe-core exited early (${code})`)));
  });

  const api = async (method: string, path: string, body?: unknown) => {
    const res = await fetch(`http://${ready.api_address}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${ready.api_token}`,
        ...(body ? { "Content-Type": "application/json" } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    const json = await res.json();
    if (!res.ok || !json.status) throw new Error(`HTTP ${res.status}: ${json.error}`);
    return json.data;
  };

  return {
    ready,
    api,
    close: () => proc.stdin.end(), // 關閉 stdin 觸發 --watch-stdin 優雅退出
  };
}
```

#### Python
```python
import json, subprocess, urllib.request

class OrpheSidecar:
    def __init__(self, bin_path: str, state_dir: str, relay: str, identification: str):
        self.proc = subprocess.Popen(
            [
                bin_path, "start", "--embedded", "--watch-stdin",
                "--state", state_dir, "--relay", relay, "--identification", identification,
            ],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
        )
        for line in self.proc.stdout:
            if line.startswith("{"):
                msg = json.loads(line)
                if msg.get("event") == "ready":
                    self.ready = msg
                    break
        else:
            raise RuntimeError(f"sidecar failed: {self.proc.stderr.read()}")

    def api(self, method: str, path: str, body: dict | None = None):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Authorization": f"Bearer {self.ready['api_token']}"}
        if data is not None:
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(
            f"http://{self.ready['api_address']}{path}", data=data, headers=headers, method=method
        )
        with urllib.request.urlopen(req, timeout=15) as resp:
            env = json.loads(resp.read())
            if not env.get("status"):
                raise RuntimeError(env.get("error"))
            return env.get("data")

    def close(self):
        if self.proc.stdin:
            self.proc.stdin.close()
        self.proc.wait(timeout=5)
```

---

## 5. REST API / SSE / Swagger 完整規格

Node 啟動後可於本機瀏覽 Swagger UI 與下載 OpenAPI 規格（本套件 `openapi/swagger.yaml` 與 `openapi/swagger.json` 亦隨附完整規格，可用於 `openapi-generator` 自動產生各語言 Client）：
- Swagger UI：`http://<api_address>/swagger/index.html`
- OpenAPI JSON / YAML：`http://<api_address>/openapi.json`、`http://<api_address>/swagger/swagger.yaml`

### 5.1 安全機制、認證、狀態碼與限制
- **Host / Origin 保護**：`Host` 必須為 `localhost` 或 Loopback IP；若帶 `Origin` Header 必須為同源 `http://`（防止瀏覽器跨站與 DNS Rebinding，違規回傳 `403`）。
- **Bearer Token 認證**：設定 `--api-token`、`ORPHE_CORE_API_TOKEN` 或 `--embedded` 時，所有 `/api/*` 請求必須帶 `Authorization: Bearer <token>`（未帶或錯誤回傳 `401`）。
- **回應包裝格式**：
  - 成功：`{"status": true, "data": <object>}`
  - 失敗：`{"status": false, "error": "<message>"}`
- **HTTP 狀態碼對照**：
  - `200 OK` / `201 Created`：成功
  - `400 Bad Request`：JSON 語法錯誤、含未知欄位、多餘 JSON 物件、無效配對碼、不能與自己配對、訊息長度非 `1–4096`
  - `401 Unauthorized`：缺少或無效的 Bearer Token
  - `403 Forbidden`：非法的 `Host` 或跨來源 `Origin`
  - `404 Not Found`：查詢/操作的 `peer_id` 尚未配對
  - `409 Conflict`：Service/Forward ID 格式或重複、非 Loopback 位址、重複新增、Service/Forward 不存在、ACL 規則違規
  - `415 Unsupported Media Type`：帶 Body 請求的 `Content-Type` 非 `application/json`
  - `502 Bad Gateway`：對端離線或 libp2p Ping / Message / Refresh 通訊失敗（逾時：Refresh `10s`、Ping/Message `12s`）
  - `503 Service Unavailable`：節點尚無可用撥接位址或配對碼

### 5.2 全部端點與完整 Request / Response JSON Schema

#### 1. 健康檢查與節點身分
- **`GET /api/v1/health`** → `200`
  ```json
  {"status": true, "data": {"state": "running"}}
  ```
- **`GET /api/v1/node`** → `200`
  ```json
  {
    "status": true,
    "data": {
      "version": 1,
      "peer_id": "12D3KooW...",
      "addrs": [
        "/ip4/192.168.1.10/udp/41001/quic-v1/p2p/12D3KooW...",
        "/dns4/.../p2p/<RELAY_ID>/p2p-circuit/p2p/12D3KooW..."
      ]
    }
  }
  ```
- **`GET /api/v1/node/pairing-code`** → `200`
  ```json
  {"status": true, "data": {"pairing_code": "eyJ2ZXJzaW9uIjoxLCJwZWVyX2lkIjoi..."}}
  ```

#### 2. 唯讀 Runtime 設定與診斷（無法經 API 修改）
- **`GET /api/v1/config`** → `200`（`*_source` 值為 `"default"` / `"custom"` / `"none"`；絕不包含 `api_token`）
  ```json
  {
    "status": true,
    "data": {
      "state_dir": "/abs/path/to/state",
      "listen_ip": "0.0.0.0",
      "listen_port": 0,
      "advertise": "",
      "api_listen": "127.0.0.1:0",
      "udp_mode": "auto",
      "relay_address": "/dns4/.../p2p/12D3KooW...",
      "relay_source": "custom",
      "identification_address": "/dns4/.../p2p/12D3KooW...",
      "identification_source": "custom",
      "bootstrap_addresses": [],
      "bootstrap_source": "none",
      "mdns_enabled": false,
      "dht_enabled": false,
      "relay_enabled": true,
      "crat_enabled": true
    }
  }
  ```
- **`GET /api/v1/status`** → `200`
  ```json
  {
    "status": true,
    "data": {
      "relay": {
        "address": "/dns4/.../p2p/12D3KooW...",
        "connected": true,
        "reservation_active": true,
        "reservation_expires": "2026-11-19T04:00:00Z",
        "last_reserved_at": "2026-11-19T03:00:00Z",
        "last_error": ""
      },
      "crat": {
        "running": true,
        "observed_public_endpoint": "/ip4/203.0.113.10/udp/51234/quic-v1"
      },
      "dht": {
        "running": false,
        "bootstrap_connected": 0,
        "bootstrap_total": 0,
        "connected_peers": []
      },
      "mdns": {
        "enabled": false,
        "running": false
      }
    }
  }
  ```
- **`GET /api/v1/relay`** → `200`（回傳 `address`, `source`, `connected`, `reservation_active`, `reservation_expires`, `last_reserved_at`, `last_error`, `identification_address`, `identification_source`, `crat`）
- **`GET /api/v1/dht`** → `200`（回傳 `enabled`, `running`, `bootstrap_addresses`, `bootstrap_source`, `bootstrap_total`, `bootstrap_connected`, `connected_peers`）

#### 3. Peer 配對、查詢與訊息
- **`GET /api/v1/peers`** → `200`（`transport` 值為 `"offline"` / `"relay"` / `"direct QUIC"`）
  ```json
  {
    "status": true,
    "data": {
      "peers": [
        {
          "peer_id": "12D3KooW...",
          "addresses": ["/ip4/.../quic-v1/p2p/12D3KooW..."],
          "connected": true,
          "transport": "direct QUIC",
          "remote": "/ip4/203.0.113.20/udp/63304/quic-v1"
        }
      ]
    }
  }
  ```
- **`GET /api/v1/peers/{peer_id}`** → `200`（單一 Peer 物件，未配對回 `404`）
- **`POST /api/v1/peers`**
  - Request：`{"pairing_code": "<REMOTE_PUBLIC_PAIRING_CODE>"}`
  - Response `201`：`{"status": true, "data": {"peer_id": "12D3KooW..."}}`
- **`DELETE /api/v1/peers/{peer_id}`** → `200`：`{"status": true, "data": {"peer_id": "12D3KooW..."}}`（同步撤銷該 Peer 的 Service ACL 與 Forward）
- **`POST /api/v1/peers/{peer_id}/refresh`** → `200`：`{"status": true, "data": {"peer_id": "12D3KooW..."}}`
- **`POST /api/v1/peers/{peer_id}/ping`** → `200`：`{"status": true, "data": {"peer_id": "12D3KooW...", "reply": "pong from 12D3KooW..."}}`
- **`POST /api/v1/peers/{peer_id}/message`**
  - Request：`{"message": "hello"}`（1–4096 bytes）
  - Response `200`：`{"status": true, "data": {"peer_id": "12D3KooW...", "reply": "ack received"}}`

#### 4. Service 與 ACL 管理
- **`GET /api/v1/services`** → `200`：`{"status": true, "data": {"services": [Service...]}}`
- **`POST /api/v1/services`**
  - Request：
    ```json
    {
      "id": "demo-http",
      "protocol": "tcp",
      "target": "127.0.0.1:18870",
      "allowed_peers": ["12D3KooW..."]
    }
    ```
  - Response `201`：`{"status": true, "data": { ...同上 Service... }}`
- **`DELETE /api/v1/services/{service_id}`** → `200`：`{"status": true, "data": {"id": "demo-http"}}`
- **`POST /api/v1/services/{service_id}/allowed-peers`**
  - Request：`{"peer_id": "12D3KooW..."}`
  - Response `200`：`{"status": true, "data": {"service_id": "demo-http", "peer_id": "12D3KooW..."}}`
- **`DELETE /api/v1/services/{service_id}/allowed-peers/{peer_id}`** → `200`：`{"status": true, "data": {"service_id": "demo-http", "peer_id": "12D3KooW..."}}`

#### 5. Forward 與 Session 管理
- **`GET /api/v1/forwards`** → `200`：`{"status": true, "data": {"forwards": [Forward...]}}`
- **`POST /api/v1/forwards`**
  - Request：
    ```json
    {
      "id": "to-http",
      "protocol": "tcp",
      "listen": "127.0.0.1:18880",
      "peer_id": "12D3KooW...",
      "service_id": "demo-http"
    }
    ```
  - Response `201`：`{"status": true, "data": { ...同上 Forward... }}`
- **`DELETE /api/v1/forwards/{forward_id}`** → `200`：`{"status": true, "data": {"id": "to-http"}}`
- **`GET /api/v1/sessions`** → `200`
  ```json
  {
    "status": true,
    "data": {
      "sessions": [
        {
          "id": 1,
          "rule_id": "to-http",
          "service_id": "demo-http",
          "protocol": "tcp",
          "peer_id": "12D3KooW...",
          "since": "2026-11-19T03:06:23.64Z",
          "to_remote": 202,
          "from_remote": 294,
          "dropped": 0,
          "transport": "direct-stream"
        }
      ]
    }
  }
  ```

### 5.3 即時事件串流（SSE `GET /api/v1/events`）

連線後不受一般 REST 30 秒 WriteTimeout 限制，每 20 秒送出 `: keepalive`：

```bash
curl -N -sS -H "Accept: text/event-stream" -H "Authorization: Bearer $API_TOKEN" \
  "http://127.0.0.1:18700/api/v1/events"
```

輸出格式：
```text
event: ready
data: {"state":"connected"}

data: {"event":"message from 12D3KooW...: hello","timestamp":"2026-11-19T03:06:23.639809Z"}

data: {"event":"holepunch DIRECT QUIC lost peer=12D3KooW...; waiting for relay reconnect","timestamp":"..."}

: keepalive
```

---

## 6. Go Thin SDK（`sdk/go/orphe`）完整參考與 `examples/` 實作

`sdk/go/orphe` **僅相依 Go 標準庫**，本發佈分支已附帶獨立 `go.mod`，可直接於根目錄執行測試與範例，或複製 `sdk/go/orphe` 整合至您的 Go 專案。

```bash
# 執行 Go Thin SDK 單元測試（無需任何第三方依賴）
go test -v ./sdk/go/orphe/...
```

### 6.1 Struct 型別與完整方法簽章

```go
// 啟動受管 Sidecar（自動加 --embedded --watch-stdin，關閉時自動清理程序）
func StartManaged(ctx context.Context, opts LaunchOptions) (*ManagedNode, error)
func (m *ManagedNode) Close() error

// 連線至已啟動的本機 Node（僅允許 Loopback 位址）
func Connect(apiAddress, apiToken string) (*Client, error)
```

`LaunchOptions` 欄位：
| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `BinaryPath` | `string` | `orphe-core` 執行檔路徑（空字串時從 `PATH` 尋找） |
| `StateDir` | `string` | 狀態目錄（建議每個實例獨立） |
| `ListenIP` / `ListenPort` | `string` / `int` | QUIC UDP 監聽 IP 與埠（`0` 自動分配） |
| `Advertise` | `string` | 選填公告公網 QUIC multiaddr |
| `Relay` / `Identification` | `string` | **必填**，自訂 circuit-v2 Relay 與 CRAT Identification multiaddr |
| `UDPMode` | `string` | `"auto"`（預設）或 `"stream"` |
| `MDNS` / `DHT` / `Bootstrap` | `bool` / `bool` / `string` | 選用探索設定（`Bootstrap` 需搭配 `DHT: true`） |
| `Pair` | `string` | 選填啟動時自動配對碼 |
| `APIListen` / `APIToken` | `string` | 選填固定 API 位址與 Token（預設自動動態埠 + 32-byte 隨機 Token） |
| `StartTimeout` | `time.Duration` | 啟動就緒等待逾時（預設 `30s`） |

`*Client`（亦內嵌於 `*ManagedNode`）全部方法（與全部 24 個 REST API 端點 100% 對應）：
- 節點與狀態：`Health(ctx) (string, error)`、`Node(ctx) (PeerRecord, error)`、`Config(ctx) (RuntimeConfig, error)`、`Status(ctx) (RuntimeStatus, error)`、`Relay(ctx) (RelayDiagnostics, error)`、`DHT(ctx) (DHTDiagnostics, error)`、`PairingCode(ctx) (string, error)`
- 配對與訊息：`Peers(ctx) ([]Peer, error)`、`Peer(ctx, peerID) (Peer, error)`、`Pair(ctx, code) (string, error)`、`Unpair(ctx, peerID) error`、`RefreshPeer(ctx, peerID) error`、`Ping(ctx, peerID) (string, error)`、`SendMessage(ctx, peerID, msg) (string, error)`
- Service 與 ACL：`Services(ctx) ([]Service, error)`、`AddService(ctx, Service) (Service, error)`、`RemoveService(ctx, serviceID) error`、`AllowServicePeer(ctx, serviceID, peerID) error`、`DenyServicePeer(ctx, serviceID, peerID) error`
- Forward 與 Session：`Forwards(ctx) ([]Forward, error)`、`AddForward(ctx, Forward) (Forward, error)`、`RemoveForward(ctx, forwardID) error`、`Sessions(ctx) ([]Session, error)`
- 即時事件：`SubscribeEvents(ctx) (<-chan Event, <-chan error, error)`

### 6.2 照著做：`examples/sdk-full-demo`（涵蓋全部功能）

[examples/sdk-full-demo/main.go](examples/sdk-full-demo/main.go) 會自動啟動 3 個受管 Sidecar（A 服務提供者、B 授權用戶端、C 動態 ACL 驗證用戶端），完整走過：**受管啟動 → SSE 訂閱 → 狀態查詢 → 雙向配對 → Ping/Message → TCP HTTP 轉發 → 動態 ACL（拒絕/放行/撤銷）→ UDP Echo（`udp-datagram`）→ Sessions 觀測 → 全數清理**。

```bash
# 直接執行（必填自訂 Relay 與 Identification；會自動依本機 OS/架構偵測 ./binaries/<os>-<arch>/orphe-core）
go run ./examples/sdk-full-demo \
  --relay '/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID' \
  --identification '/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID'

# 亦可手動指定執行檔路徑：
# go run ./examples/sdk-full-demo --binary ./binaries/linux-amd64/orphe-core \
#   --relay '/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID' \
#   --identification '/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID'
```

預期輸出摘要：
```text
[node-a] Ready: pid=... api=127.0.0.1:... peer_id=12D3KooW...
[node-b] Ready: pid=... api=127.0.0.1:... peer_id=12D3KooW...
[node-c] Ready: pid=... api=127.0.0.1:... peer_id=12D3KooW...
[node-a][event] message from ...: hello from Orphe-Core Go SDK (...)
[messaging] ping="pong from ..." message_reply="ack received"
[tcp-forward] HTTP response through P2P tunnel: "hello from Node A HTTP backend"
[acl] Verified paired-but-unauthorized Node C cannot access demo-http
[acl] Verified Node C access after AllowServicePeer: "hello from Node A HTTP backend"
[acl] Verified Node C revoked while Node B still receives: "hello from Node A HTTP backend"
[udp-forward] UDP echo reply through P2P tunnel: "ping-over-udp-sdk"
[demo] Full SDK lifecycle completed and cleaned up successfully.
```

### 6.3 照著做：`examples/sdk-connect`（連線既有節點與即時事件）

[examples/sdk-connect/main.go](examples/sdk-connect/main.go) 示範以 `orphe.Connect` 連線到已啟動的 Node，並支援 `--pair`、`--ping`、`--send-peer`、`--message` 與 `--watch-events`：

```bash
# Terminal 1：以嵌入式模式啟動 Node
export ORPHE_CORE_API_TOKEN="my-local-secret-token"
./binaries/darwin-arm64/orphe-core start --embedded --state ./demo-sdk \
  --relay '/ip4/RELAY_IP/udp/4004/quic-v1/p2p/RELAY_PEER_ID' \
  --identification '/ip4/ID_IP/udp/4014/quic-v1/p2p/ID_PEER_ID' \
  --api-listen 127.0.0.1:18750 --ready-file ./ready.json

# Terminal 2：透過 SDK 查詢節點資訊並持續接收 SSE 事件
go run ./examples/sdk-connect \
  --api-address 127.0.0.1:18750 \
  --api-token "$ORPHE_CORE_API_TOKEN" \
  --watch-events
```

---

## 7. Android / iOS Mobile SDK（`.aar` / `.xcframework`）完整參考

行動端不開啟外部子程序也不開本機 HTTP 管理埠，而是將核心封裝進 `OrpheCore.xcframework`（iOS）與 `orphe-core.aar`（Android）於 App 同行程內執行，並**共用第 5 節完全相同的 `/api/v1/*` JSON 合約**。

### 7.1 匯出介面與 `Config` JSON Schema

行動端推薦使用 `StartJSON(configJSON, handler)` 啟動節點，`configJSON` 支援的所有欄位如下（不允許未知欄位）：

| JSON 欄位 | 型別 | 必填 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `state_dir` | `string` | **是** | 無 | App 沙盒內可寫目錄絕對路徑（Android：`context.filesDir`；iOS：`Application Support`） |
| `listen_ip` | `string` | 否 | `"0.0.0.0"` | QUIC UDP 監聽 IPv4 |
| `listen_port` | `int` | 否 | `0` | QUIC UDP 埠（`0` 自動分配） |
| `advertise` | `string` | 否 | `""` | 額外公告的公網 QUIC multiaddr |
| `relay` | `string` | **是** | 無 | circuit-v2 Relay 位址（必填，無內建預設） |
| `identification` | `string` | **是** | 無 | CRAT Identification 位址（必填，無內建預設） |
| `udp_mode` | `string` | 否 | `"auto"` | `"auto"` 或 `"stream"` |
| `mdns` | `bool` | 否 | `false` | 是否啟用 LAN mDNS（iOS 開啟需 Multicast Entitlement） |
| `dht` | `bool` | 否 | `false` | 是否啟用 DHT 探索 |
| `bootstrap` | `string` | 否 | `""` | 逗號分隔 DHT Bootstrap（需搭配 `"dht": true`） |
| `pair` | `string` | 否 | `""` | 啟動時預先配對的公開配對碼 |

匯出方法對照：
| 功能 | iOS (Swift) | Android (Kotlin) | 說明 |
| --- | --- | --- | --- |
| 啟動節點 | `MobileStartJSON(configJSON, handler, &err)` | `Mobile.startJSON(configJSON, handler)` | 亦提供 `MobileStart` / `Mobile.start` 結構體版本 |
| 取得本機 Peer ID | `node.peerID()` | `node.peerID()` | 回傳本機 Peer ID 字串 |
| 取得配對碼 | `try node.pairingCode()` | `node.pairingCode()` | 回傳公開 Base64 配對碼 |
| 呼叫 `/api/v1/*` | `try node.request(method, path: path, bodyJSON: body)` | `node.request(method, path, bodyJSON)` | 記憶體內直呼 API，回傳 JSON 字串 |
| 網路/前景恢復 | `try node.refreshNetwork()` | `node.refreshNetwork()` | Wi-Fi ↔ 5G 切換或回前景時呼叫 |
| 停止節點 | `try node.stop()` | `node.stop()` | 關閉所有 P2P / Forward 連線並釋放資源 |
| 非同步事件回呼 | `MobileEventHandlerProtocol.onEvent(_ eventJSON: String?)` | `EventHandler { eventJson -> ... }` | 收到 `{"event":"...","timestamp":"..."}`（於背景執行緒觸發，更新 UI 請切回主執行緒） |

### 7.2 `Request()` 記憶體內呼叫與錯誤格式
- `method` 僅接受 `GET`、`POST`、`PUT`、`DELETE`、`PATCH`。
- `path` 必須以 `/api/` 開頭；**不可**呼叫 `/api/v1/events`（行動端請改用 `EventHandler`）。
- HTTP 狀態碼 `< 400` 時回傳完整 JSON 回應字串（如 `{"status":true,"data":{...}}`）；HTTP 狀態碼 `>= 400` 時拋出錯誤（Swift `NSError` / Kotlin `Exception`），訊息格式為：`api error (<HTTP_STATUS>): <error_message>`。

### 7.3 iOS（Xcode / Swift）整合步驟與範例
1. 將 `mobile/OrpheCore.xcframework` 拖入 Xcode 專案的 **Frameworks, Libraries, and Embedded Content**（設為 **Embed & Sign**），或於 Swift Package Manager 加入 `.binaryTarget`。
2. 直接參考完整封裝範例：[examples/mobile-ios-swift/OrpheClient.swift](examples/mobile-ios-swift/OrpheClient.swift)。
3. 在 App 進入前景（`sceneDidBecomeActive`）與 `NWPathMonitor` 偵測網路切換時呼叫 `client.handleAppForeground()`（內部呼叫 `node.refreshNetwork()`）。
4. 預設不啟用 mDNS，無需額外權限；若要啟用 `mdns: true`，須於 `Info.plist` 加入 `NSLocalNetworkUsageDescription` 並申請 Apple Multicast Networking Entitlement。

### 7.4 Android（Gradle / Kotlin）整合步驟與範例
1. 將 `mobile/orphe-core.aar` 放入 `app/libs/`（選填：亦可將 `mobile/orphe-core-sources.jar` 附加至 IDE 以顯示 API 註解與自動補全），於 `app/build.gradle.kts` 加入：
   ```kotlin
   dependencies {
       implementation(files("libs/orphe-core.aar"))
   }
   ```
2. 於 `AndroidManifest.xml` 宣告必要權限：
   ```xml
   <uses-permission android:name="android.permission.INTERNET" />
   <uses-permission android:name="android.permission.ACCESS_NETWORK_STATE" />
   ```
3. 直接參考完整封裝範例：[examples/mobile-android-kotlin/OrpheClient.kt](examples/mobile-android-kotlin/OrpheClient.kt)（使用 `context.filesDir` 作為 `state_dir`，並搭配 `ConnectivityManager.NetworkCallback` 自動恢復連線）。

---

## 8. 常見錯誤排查與安全性須知

### 常見錯誤排查
| 現象 / 錯誤 | 原因 | 處理方式 |
| --- | --- | --- |
| `HTTP 401: unauthorized` | 節點啟用了 `--embedded` 或 `--api-token`，但請求未帶正確 Token | 傳入 `--api-token`、`ORPHE_CORE_API_TOKEN` 或 `Authorization: Bearer <token>` |
| `relay address is required (--relay)` / `identification address is required (--identification)` | 啟動時未提供自訂 Relay 或 Identification 位址 | Orphe-Core 不內建預設位址，請同時傳入 `--relay` 與 `--identification`（或於 SDK 填入 `Relay`/`Identification`） |
| `relay reservation: connect relay: ... context deadline exceeded` | 本機無法連通目標 Relay UDP 埠或 DNS 無法解析 | 檢查外網路由/防火牆/UDP 放行，並確認 `--relay` 與 `--identification` 位址正確 |
| `local Orphe-Core API unavailable` | Node 尚未啟動完成、已提早結束，或 `--api-listen` 埠不符 | 檢視 Node 錯誤輸出；程式整合請改用 `--embedded` 等待 Ready JSON |
| `only numeric loopback IP is allowed` | `Service.target`、`Forward.listen` 或 `--api-listen` 填了 `localhost`、`0.0.0.0` 或遠端 IP | 改為數字 Loopback IP（例如 `127.0.0.1:18880`） |
| Forward 連線上但應用程式連線失敗 | 遠端尚未將本機 Peer ID 加入該 Service 的 `allowed_peers`，或目標應用未啟動 | 確認提供端 `services` ACL 與目標 Loopback 服務存活 |
| `service <id> not found`（在 `service-deny` 後發生） | 已移除該 Service 最後一個 `allowed_peers` 成員 | Service 規定至少需 1 個允許 Peer，移除最後一個時會自動刪除 Service，請改用 `service-add` 重新建立 |
| `--bootstrap requires --dht` | 未啟用 `--dht` 卻指定了 `--bootstrap` | 補上 `--dht` |

### 安全性與狀態檔須知
- `identity.json` 含 Ed25519 私鑰，**切勿分享或提交至版本庫**；多個 Node 不可共用同一個 `--state` 目錄。
- Pairing Code 僅含公開身分與位址，交換時仍建議透過可信管道比對 Peer ID。
- 桌面 App 嵌入 Sidecar 時，務必使用 `--embedded --watch-stdin`（動態埠 + 隨機 Bearer Token），避免本機其他程序未授權呼叫管理 API 或留下孤兒行程。
