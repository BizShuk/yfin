# yfin — Yahoo Finance Client for Go

`yfin` 是 Yahoo Finance, TWSE 與 MOPS 市場資料的 Go SDK 與 flat CLI, 將上游 HTTP 傳輸, 解碼, 驗證, 正規化與可選的原始快取收斂在單一 `Facade` 邊界內. 它為下游量化研究, 投組監控與資料管線提供單一且穩定的美股 (Yahoo Finance) 與台股 (TWSE / MOPS) 市場資料入口, 消除下游各自維護認證, 限流, 斷路與外部格式變動的高昂成本.

技術架構, 套件職責與依賴邊界由 [AGENTS.md](AGENTS.md) 單一擁有; 領域術語定義見 [術語表](docs/terminology.md).

## 業務領域 (Business Domains)

### Yahoo 行情與基本面擷取 (Yahoo Market & Fundamentals Data)

提供股票每日與盤中/週/月價格柱狀資料, 即時報價快照, 公司基本資訊, 市場狀態, 季報與年報財報, 以及標的最新新聞. 作為系統取得即時與歷史市場行情的主力資料來源, 由 CLI 子命令或 Go SDK 呼叫端觸發.

`領域流程 (Domain Flow):`

1. 呼叫端依需求發起每日行情, 即時報價, 財報或新聞擷取請求, 並可附帶 `Run ID` 與同幣別檢查條件.
2. 系統透過共享傳輸層向 Yahoo JSON API 或新聞 GraphQL 端點取得原始回應, 必要時自動維護 Crumb 驗證與交易所 `MIC` 推導.
3. 資料依交易所時區推導 `TradingDay` 並完成缺值檢查後, 回傳標準 `float64` 結構或保留 `ScaledDecimal` 精度的正規化結果, 或匯出為本地 JSON.

`核心實體 (Key Entities):` 每日行情批次, 即時報價, 市場狀態, 公司資訊, 基本面快照, 新聞項目, `MIC`, `TradingDay`, `ScaledDecimal`

---

### Yahoo 網頁顯式爬蟲 (Yahoo Explicit Web Scraping)

在呼叫端明確指定時, 從 Yahoo Finance 網頁萃取 API 未提供的深度財務報表, 公司簡介與高階主管, 關鍵統計指標, 分析師預估與目標價, 以及網頁新聞. 此領域嚴格採顯式觸發, 不會在一般 API 請求失敗時私自切換來源.

`領域流程 (Domain Flow):`

1. 呼叫端明確選擇連線檢查, 結構化摘要萃取或新聞解析模式並指定目標頁面端點.
2. 系統先依 `RobotsPolicy` 檢查路徑存取權限, 再透過 Yahoo 網頁專屬 `HostProfile` 送出頁面請求.
3. 解析器將頁面內嵌資料轉換為標準基本面快照或新聞項目輸出, 缺漏欄位維持空白而不補造預設值.

`核心實體 (Key Entities):` `Explicit Scrape`, `RobotsPolicy`, `HostProfile`, 網頁財務摘要, 關鍵統計, 分析師洞察, 網頁新聞

---

### TWSE 臺灣證券交易所資料 (TWSE Open Data)

整合臺灣證券交易所開放資料的 23 個統計與個股端點, 讓台股日成交, 盤後指數, 三大法人買賣超, 融資融券與配股息等資料共用統一的查詢介面與無資料判定.

`領域流程 (Domain Flow):`

1. 呼叫端透過 `TwseClient` 提出指定端點名稱, 日期與可選股號或月份的查詢請求.
2. 系統依據 `TwseRegistry` 驗證必要參數後向 TWSE 端點取得回應.
3. 解析器將表格列轉為具型別結構或輸出原始 JSON, 若遇休市或無資料回應則統一回報無資料狀態.

`核心實體 (Key Entities):` `TwseClient`, `TwseRegistry`, 盤後與個股統計回應, 無資料狀態

---

### MOPS 公開資訊觀測站財報彙總 (MOPS Financial Summaries)

下載公開資訊觀測站 (MOPS) 上市 (`"sii"`) 與上櫃 (`"otc"`) 公司的季度財務報表彙總頁, 涵蓋綜合損益表 (`"t163sb04"`), 資產負債表 (`"t163sb05"`) 與現金流量表 (`"t163sb20"`), 並逐季持久化至原始快取目錄.

`領域流程 (Domain Flow):`

1. 呼叫端指定報表代碼, 市場別與西元季度區間 (`YYYYQn`), 經由 `CachedMopsClient` 檢查該季是否已存在快取檔案.
2. 若未快取或指定 `--refresh`, 系統將西元年換算為民國年後以 gzip 請求 `MOPS` 彙總頁面並解析所有產業表格.
3. 解析結果寫為單一原始 JSON (`MopsSummary`), 尚未公佈之季度則回報無資料且不建立快取檔.

`核心實體 (Key Entities):` `MopsClient`, `CachedMopsClient`, `MopsSummary`, `"sii"`, `"otc"`, `"t163sb04"`, `"t163sb05"`, `"t163sb20"`

---

### 央行政策利率 (Central Bank Policy Rates)

每日抓取 24 家央行的政策利率, 計算每次升降息的幅度 (bp), 並以每日快照持久化至原始快取目錄. 來源為 BIS `WS_CBPOL` 日資料; 台灣改用中央銀行重貼現率開放資料 (`EG28D01`). 新加坡 MAS 以匯率政策取代政策利率, 不在清單內.

`領域流程 (Domain Flow):`

1. 呼叫端以 `CachedCentralBankClient` 查詢 (可指定國家代碼, 歐元區為 `"XM"`), 同一天已有快照就直接讀取.
2. 若無當日快照或指定 `--refresh`, 系統抓取 2010-01-01 起的完整序列, 推導目前利率, `as_of` 與每次變動 (`previous_rate`, `change_bp`). 與上一個已採用利率相差不足 1bp 的觀測值視為資料雜訊, 不算變動. 起點選 2010 年, 是因為部分序列在 2008 年前是市場利率而非政策利率 (例如 Banxico 的 bank funding rate).
3. 全部來源成功才寫入 `central-bank/policy-rates/<YYYY-MM-DD>.json`; 部分失敗時回傳已取得的央行並附錯誤, 不建立快取檔.

`核心實體 (Key Entities):` `CachedCentralBankClient`, `PolicyRateSnapshot`, `PolicyRate`, `PolicyRateChange`, `"bis"`, `"cbc"`

---

### Foundation 批次與持久化快取 (Foundation Batch & Read-Through Cache)

以固定順序的 30 個 `Foundation Command` 清單驅動多標的批次擷取, 並為下游 Go 應用提供具目錄隔離與新鮮度檢查的 `Read-Through Cache` 邊界, 確保所有持久化原始資料皆由 `yfin` 統一寫入與讀取.

`領域流程 (Domain Flow):`

1. 批次任務或下游應用指定 `Raw Root` 與目標標的, 依固定命令清單逐項執行或讀取快取.
2. 系統依各命令指派的 `Refresh Tier` 與 `Request Identity` 檢查既有檔案是否仍新鮮; 命中則直接略過上游請求並回傳快取.
3. 未命中時向對應提供者擷取資料, 並以原子寫入將 JSON 產物存於原始快取目錄; 失敗項目則記錄獨立錯誤檔供追蹤.

`核心實體 (Key Entities):` `Foundation Command`, `Raw Root`, `Read-Through Cache`, `Refresh Tier`, `Request Identity`, 失敗紀錄檔

---

### 彈性傳輸、組態與穩定性驗證 (Resilient Transport, Config & Soak Verification)

為所有上游資料領域提供分層組態管理, 共享 HTTP 連線池與限流重試, 依主機與端點家族隔離的斷路保護, 可觀測性訊號, 以及獨立的長時間穩定性壓測工具 `Soak Runner`.

`領域流程 (Domain Flow):`

1. 啟動時依優先順序合併內建預設值, 本機組態檔, 環境變數與 CLI 全域旗標, 並驗證區間與重試上限等不變式.
2. 所有上游請求經過共享傳輸管線套用每主機限流, 指數退避重試與 `{authority, group}` 斷路器狀態轉換, 同時輸出結構化日誌與 Prometheus 指標.
3. 在長時間驗證情境下, 獨立 `Soak Runner` 以受控併發, 故障注入與正確性探針持續檢驗 API 與顯式爬蟲表現.

`核心實體 (Key Entities):` `HostProfile`, `Circuit Group`, `Soak Runner`, 斷路器狀態, 分層組態設定

---

## 領域關聯 (Domain Relationships)

- `Yahoo 行情與基本面擷取`, `Yahoo 網頁顯式爬蟲`, `TWSE 臺灣證券交易所資料` 與 `MOPS 公開資訊觀測站財報彙總` 皆為對等的上游資料提供領域, 透過單一 `Facade` 邊界向下游暴露一致的模型資料型別, 彼此之間不自動代位備援 (僅獨立 `Soak Runner` 在顯式啟用 `auto` 策略時, 允許季報基本面退避至網頁財務摘要).
- `Foundation 批次與持久化快取` 協調 `Yahoo 行情與基本面擷取` 與 `Yahoo 網頁顯式爬蟲` 產出統一的 30 項資產檔案與讀取快取, 並同時包裝 `TWSE 臺灣證券交易所資料` 與 `MOPS 公開資訊觀測站財報彙總` 的讀穿快取寫入.
- `彈性傳輸、組態與穩定性驗證` 橫切支撐上述四個領域的速率控制, 錯誤分類, 斷路隔離與組態檢驗.

## 核心與非核心業務 (Core & Non-core Business)

`核心業務 (Core Business):`

- Yahoo Finance 行情, 報價, 財報與新聞擷取及正規化: 提供下游金融應用最直接的市場價格與基本面事實來源.
- TWSE 臺灣證券交易所開放資料擷取: 補齊台股在地市場盤後與法人籌碼資訊.
- MOPS 公開資訊觀測站季度財報彙總下載: 提供上市櫃全市場季度損益, 資產負債與現金流量彙總原始表.
- Foundation 批次同步與讀穿快取: 以低重複請求與一致的新鮮度策略穩定供給下游應用所需原始資料.

`非核心業務 (Non-core Business):`

- Yahoo 網頁顯式爬蟲: 作為補充核心 API 缺失指標與診斷頁面結構的輔助來源, 協助補全分析師預期與統計欄位.
- 獨立 `Soak Runner` 長時間壓測: 以故障注入與正確性比對驗證核心傳輸與爬蟲解析的長期可靠性, 支撐核心業務上線前驗收.
- 分層組態檢查與可觀測性指標輸出: 協助維運人員快速定位限流, 斷路與設定異常, 縮短核心資料管線中斷復原時間.

## 上下游服務 (Upstream / Downstream)

`上游 (Upstream):` Yahoo Finance JSON API 與 GraphQL 新聞端點, Yahoo Finance 網頁介面與 `robots.txt` 規則, 臺灣證券交易所開放資料端點, 公開資訊觀測站 (`MOPS`) 財報彙總端點, 以及外部呼叫端提供的 `Raw Root` 目錄與組態檔.
`本體 (Core):` `yfin` 統一門面執行參數驗證, 限流與斷路保護, 交易所時區交易日推導, 精度保留正規化與無資料判定, 並統一管理讀穿快取寫入.
`下游 (Downstream):` 整合 Go SDK 的應用程式 (`stock`, `data`), 本地 CLI 操作者與排程任務, 寫入 `~/.config/yfin/data/raw/` 或使用者指定目錄的 JSON 產物, 以及監控 Prometheus 指標與 stderr 日誌的維運系統.

```mermaid
flowchart LR
    subgraph upstream [上游 Upstream]
        YF_API["Yahoo JSON / GraphQL API"]
        YF_WEB["Yahoo Web / robots.txt"]
        TWSE_API["TWSE Open Data API"]
        MOPS_WEB["MOPS 彙總報表端點"]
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
    TWSE_API -->|"台股端點"| FACADE
    MOPS_WEB -->|"季度財報彙總"| FACADE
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

## 能力邊界與業務約束 (Capability Boundaries & Constraints)

- 每日區間限制: `pull` 命令與預設組態只支援每日 (`"1d"`) 行情區間.
- 顯式爬蟲邊界: 主程式 CLI 不在 API 失敗時隱式切換至網頁爬蟲; 僅獨立 `Soak Runner` 的 `"auto"` 策略允許 `fundamentals` 失敗時退避至 `financials` 爬蟲.
- 禁止跨幣別轉換: 無實際匯率提供者, `--fx-target` 僅驗證回傳幣別與目標幣別一致, 跨幣別一律報錯.
- 誠實缺值語意: 空行情序列不視為錯誤且保留標的中繼資料; 缺失幣別維持空字串, 嚴禁以 `"USD"` 或假數值填補.
- 快取所有權隔離: 呼叫端僅能提供 `Raw Root` 路徑, 目錄隔離, 快取鍵計算與原子檔寫入全權由 `yfin` 管控 (見 [downstream cache ownership](docs/memory/2026-07-29-downstream-cache-ownership.md)).
- 合規與授權區隔: 爬蟲預設套用 `"enforce"` 遵守 `robots.txt`; 付費季報未授權時固定以獨立結束碼 `2` 回報.
- MOPS 彙總邊界: IFRS 彙總表自 `2013Q1` 起算, 單元格保留網站原始字串 (金額單位為仟元) 交由下游解析; 無資料季度不寫入快取, 且預設略過已快取季度 (`--refresh=false`).
- 匯出與介面邊界: 本地匯出僅支援 JSON; 標準 SDK 使用 `float64`, 需 `ScaledDecimal` 精度時使用正規化介面; `--sessions` 與 `--observability-disable-tracing` 為無作用相容旗標, 不包含訊息匯流排或 protobuf 管線.

## 風險偵測 (Risk Detection)

| 風險類別 | 檢查重點 |
| :--- | :--- |
| 身分/合規 (KYC/AML) | 不適用. 本系統僅擷取公開與授權市場統計資料, 不處理使用者身分認證, 開戶或金流交易. |
| 隱私 (Privacy) | 有 (低風險, 已控管). 組態可包含使用者自行填入的 `secrets`, 列印或收集除錯日誌前需依規範過濾與遮蔽, 系統本身不儲存個人資料. |
| 資料完整性 | 有 (已控管). 透過 `ScaledDecimal` 避免金額浮點誤差, 以交易所時區計算交易日避免跨日錯置, 並以原子寫入防止中斷造成半毀 JSON 快取. |
| 依賴風險 | 有 (中高風險). 高度依賴 Yahoo Finance, TWSE 與 MOPS 非保證公開介面, 存在限流 (`429`), 付費牆 (`401`) 與網頁結構變動風險; 已透過分群斷路器, 速率限制, 慢速串流逾時保護與顯式失敗紀錄降低連鎖停擺. |

## 使用方式 (Usage)

首次建置與執行期目錄初始化 (Go 版本依 [go.mod](go.mod), 任務定義見 [package.json](package.json)):

```bash
pnpm run run:setup && pnpm run build && ./bin/yfin config default
```

CLI 與 SDK 快速起手 (完整命令旗標, 爬蟲, TWSE, MOPS, 批次與壓測見 [CLI 指南與命令參考](docs/cli.md) 與 [API 參考](docs/api/reference.md)):

```bash
go run . quote --tickers AAPL,MSFT
go run . twse --endpoint MI_INDEX --date 20221230
```

```go
client := facade.NewClient()
quote, err := client.FetchQuote(ctx, "AAPL", "example-run")
```

## 驗證與執行期目錄 (Verification & Runtime Data)

`pnpm run run:setup` (`./scripts/run.sh`) 會冪等建立 `~/.config/yfin/data/` 與 `logs/`, 補齊預設設定檔並建立 `tmp/config` 連結. 執行離線與線上驗證:

```bash
pnpm test
pnpm run lint
./scripts/run_tests.sh --live-integration
```

`go test ./...` 會同時檢查內部套件依賴邊界契約與文件一致性.

## 文件導覽 (Documentation)

- [技術脈絡](AGENTS.md)
- [術語表](docs/terminology.md)
- [入門指南](docs/getting-started/onboarding.md)
- [CLI 指南與命令參考](docs/cli.md)
- [API 參考](docs/api/reference.md)
- [組態參考](docs/operations/configuration.md)
- [可觀測性指南](docs/operations/observability.md)
- [錯誤處理](docs/operations/error-handling.md)
- [待辦事項](README.todo)
- [變更紀錄](docs/CHANGELOG.md)

## 授權與安全性 (License and Security)

本專案採用 [MIT License](LICENSE), 安全回報請依 [Security Policy](SECURITY.md) 處理.
