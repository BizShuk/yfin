# yfin — 業務分析 (Business Analysis)

## 業務目的 (Purpose)

為下游量化研究, 投組監控與資料管線 (例如 `stock`, `data`) 提供單一且穩定的美股 (Yahoo Finance) 與台股 (TWSE) 市場資料擷取與正規化服務. 透過統一的客戶端邊界集中處理認證, 限流, 重試, 斷路隔離, 資料驗證與本地快取持久化, 消除下游各自維護網路傳輸與外部格式變動的高昂成本.

## 常見業務操作 (Common Operations)

- 查詢單一標的或整個標的清單 (`universe`) 的每日開高低收量歷史行情與除權息調整價格.
- 取得即時市場報價快照, 公司交易所基本屬性與 52 週區間狀態.
- 擷取公開年報財務三表, 付費季報基本面快照以及標的相關新聞報導.
- 明確發起網頁爬蟲任務, 取得 API 未涵蓋之關鍵統計, 分析師預估目標價與公司高管資料.
- 查詢臺灣證券交易所 23 項盤後, 個股與法人買賣統計開放資料.
- 執行 30 項標的資產的排程批次同步, 依各自新鮮度週期跳過未過期快取並隔離失敗項目.
- 針對高併發與外部異常情境執行長時間壓測, 驗證資料正確性與記憶體穩定度.

## 上下游服務 (Upstream / Downstream)

`上游 (Upstream):` Yahoo Finance JSON API 與 GraphQL 新聞端點, Yahoo Finance 網頁介面與 `robots.txt` 規則, 臺灣證券交易所開放資料端點, 以及外部呼叫端提供的 `Raw Root` 目錄與組態檔.
`本體 (Core):` `yfin` 統一門面執行參數驗證, 限流與斷路保護, 交易所時區交易日推導, 精度保留正規化與無資料判定, 並統一管理讀穿快取寫入.
`下游 (Downstream):` 整合 Go SDK 的應用程式 (`stock`, `data`), 本地 CLI 操作者與排程任務, 寫入 `~/.config/yfin/data/raw/` 或使用者指定目錄的 JSON 產物, 以及監控 Prometheus 指標與 stderr 日誌的維運系統.

```mermaid
flowchart LR
    subgraph upstream [上游 Upstream]
        YF_API["Yahoo JSON / GraphQL API"]
        YF_WEB["Yahoo Web / robots.txt"]
        TWSE_API["TWSE Open Data API"]
    end
    subgraph core [核心業務 Core]
        FACADE["yfin 統一門面與傳輸保護"]
        NORM["資料正規化與無資料語意"]
        CACHE["Read-Through Cache 原子寫入"]
        FACADE -->|"解碼與驗證"| NORM
        NORM -->|"寫入快取"| CACHE
    end
    subgraph downstream [下游 Downstream]
        SDK_APP["下游 Go 應用與 CLI"]
        RAW_DIR["本地 JSON 與 Raw Root 產物"]
        OBSV["Prometheus 指標與 stderr 日誌"]
    end
    YF_API -->|"行情/財報/新聞"| FACADE
    YF_WEB -->|"顯式網頁擷取"| FACADE
    TWSE_API -->|"台股 23 端點"| FACADE
    NORM -->|"DTO / 報表輸出"| SDK_APP
    CACHE -->|"持久化 JSON"| RAW_DIR
    FACADE -->|"請求結果與延遲"| OBSV
```

## 狀態與流程 (Status / Flow)

批次資產更新與保護上游的斷路器皆具備明確的狀態生命週期:

```mermaid
stateDiagram-v2
    [*] --> CacheCheck: 執行 Foundation Command
    CacheCheck --> skipped: 命中新鮮 Refresh Tier
    CacheCheck --> Fetching: 過期或 --force
    Fetching --> success: 取得資料且原子寫入完成
    Fetching --> not_found: 上游回傳 404 或 422
    Fetching --> failed: 傳輸或寫入錯誤 (記錄 _failed/*.err)
    skipped --> [*]
    success --> [*]
    not_found --> [*]
    failed --> [*]
```

```mermaid
stateDiagram-v2
    [*] --> StateClosed
    StateClosed --> StateOpen: 滾動視窗失敗率超過門檻
    StateOpen --> StateHalfOpen: resetTimeout 期滿
    StateHalfOpen --> StateClosed: 探測請求成功
    StateHalfOpen --> StateOpen: 探測請求失敗
```

## 業務約束 (Constraints)

- 每日區間限制: 行情組態強制 `allowed_intervals` 僅允許 `["1d"]`, `pull` 子命令僅接受每日區間 (`config/loader.go`, `cmd/market/pull.go`).
- 顯式爬蟲邊界: 主程式 CLI 不得因 API 失敗而隱式退避至網頁爬蟲; 僅獨立 `Soak Runner` 的 `"auto"` 策略允許 `fundamentals` 失敗時改走 `financials` 爬蟲 (`cmd/soak/orchestrator.go`).
- 禁止跨幣別轉換: 無實際匯率提供者, `--fx-target` 僅允許同幣別驗證通過, 跨幣別一律報錯 (`cmd/market/pull.go`).
- 誠實缺值語意: 空行情序列不視為錯誤且保留標的中繼資料; 缺失幣別維持空字串, 嚴禁以 `"USD"` 或假數值填補 (`model/normalize.go`, `AGENTS.md`).
- 快取所有權隔離: 呼叫端僅能提供 `Raw Root` 路徑, 目錄隔離, 快取鍵計算與原子檔寫入全權由 `yfin` 管控 (`facade/cached_*.go`, `docs/memory/2026-07-29-downstream-cache-ownership.md`).
- 合規與授權區隔: 爬蟲預設套用 `"enforce"` 遵守 `robots.txt` (`svc/scrape/types.go`); 付費季報未授權時固定以獨立結束碼 `2` 回報 (`cmd/exitcodes.go`).

## 風險偵測 (Risk Detection)

| 風險類別 | 檢查重點 |
| :--- | :--- |
| 身分/合規 (KYC/AML) | 不適用. 本系統僅擷取公開與授權市場統計資料, 不處理使用者身分認證, 開戶或金流交易. |
| 隱私 (Privacy) | 有 (低風險, 已控管). 組態可包含使用者自行填入的 `secrets`, 列印或收集除錯日誌前需依規範過濾與遮蔽 (`config/loader.go`), 系統本身不儲存個人資料. |
| 資料完整性 | 有 (已控管). 透過 `ScaledDecimal` 避免金額浮點誤差, 以交易所時區計算交易日避免跨日錯置, 並以原子寫入防止中斷造成半毀 JSON 快取 (`model/decimal.go`, `model/time.go`, `utils/cache/json_store.go`). |
| 依賴風險 | 有 (中高風險). 高度依賴 Yahoo Finance 與 TWSE 非保證公開介面, 存在限流 (`429`), 付費牆 (`401`) 與網頁結構變動 (`ErrSchemaDriftBase`) 風險; 已透過分群斷路器, 速率限制與顯式失敗紀錄降低連鎖停擺. |

## 核心業務 (Core Business)

- Yahoo Finance 行情, 報價, 財報與新聞擷取及正規化: 提供下游金融應用最直接的市場價格與基本面事實來源.
- TWSE 臺灣證券交易所 23 項統計資料擷取: 補齊台股在地市場盤後與法人籌碼資訊.
- Foundation 30-Command 批次同步與讀穿快取: 以低重複請求與一致的新鮮度策略穩定供給下游應用所需原始資料.

## 非核心業務 (Non-core Business)

- Yahoo 網頁顯式爬蟲: 作為補充核心 API 缺失指標與診斷頁面結構的輔助來源, 協助補全分析師預期與統計欄位.
- 獨立 `Soak Runner` 長時間壓測: 以故障注入與正確性比對驗證核心傳輸與爬蟲解析的長期可靠性, 支撐核心業務上線前驗收.
- 分層組態檢查與可觀測性指標輸出: 協助維運人員快速定位限流, 斷路與設定異常, 縮短核心資料管線中斷復原時間.
