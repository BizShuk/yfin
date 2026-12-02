# yfin — Yahoo Finance Client for Go

`yfin` 是 Yahoo Finance 與 TWSE 市場資料的 Go SDK 與 flat CLI, 將上游 HTTP 傳輸, 解碼, 驗證, 正規化與可選的原始快取收斂在單一 `Facade` 邊界內, 讓下游應用不必各自維護傳輸或持久化機制.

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

- `Yahoo 行情與基本面擷取`, `Yahoo 網頁顯式爬蟲` 與 `TWSE 臺灣證券交易所資料` 皆為對等的上游資料提供領域, 透過單一 `Facade` 邊界向下游暴露一致的模型資料型別, 彼此之間不自動代位備援 (僅獨立 `Soak Runner` 在顯式啟用 `auto` 策略時, 允許季報基本面退避至網頁財務摘要).
- `Foundation 批次與持久化快取` 協調 `Yahoo 行情與基本面擷取` 與 `Yahoo 網頁顯式爬蟲` 產出統一的 30 項資產檔案與讀取快取, 並同時包裝 `TWSE 臺灣證券交易所資料` 的請求快取.
- `彈性傳輸、組態與穩定性驗證` 橫切支撐上述四個領域的速率控制, 錯誤分類, 斷路隔離與組態檢驗.

## 能力邊界 (Capability Boundaries)

- `pull` 命令與預設組態只支援每日 (`"1d"`) 行情區間.
- 主程式 CLI 不會在 API 命令失敗時隱式切換到網頁爬蟲; 爬蟲必須明確呼叫.
- `--fx-target` 只驗證回傳幣別與目標幣別一致; 目前無匯率提供者, 不執行跨幣別換算.
- 本地匯出目前僅支援 JSON 格式.
- 標準 SDK 介面使用 `float64`; 若需保留 `ScaledDecimal` 精度, 需使用正規化查詢介面.
- `--sessions` 與 `--observability-disable-tracing` 為保留向後相容之無作用旗標; 本系統不執行 session rotation, tracer 為 no-op.
- `yfin` 不包含訊息匯流排 (message bus), 發佈器或 protobuf 輸出管線.

## 使用方式 (Usage)

首次建置與執行期目錄初始化 (Go 版本依 [go.mod](go.mod)):

```bash
./run.sh && go build -o yfin . && ./yfin config default
```

CLI 與 SDK 快速起手 (完整命令旗標, 爬蟲, TWSE, 批次與壓測見 [CLI 命令參考](docs/cli/commands.md), [CLI 使用指南](docs/cli/usage.md) 與 [API 參考](docs/api/reference.md)):

```bash
go run . quote --tickers AAPL,MSFT
go run . twse --endpoint MI_INDEX --date 20221230
```

```go
client := facade.NewClient()
quote, err := client.FetchQuote(ctx, "AAPL", "example-run")
```

## 驗證與執行期目錄 (Verification & Runtime Data)

`./run.sh` 會冪等建立 `~/.config/yfin/data/` (原始快取與批次產物) 與 `~/.config/yfin/logs/` (供外部程序導向 stderr 日誌). 執行離線與線上驗證:

```bash
./run_tests.sh
go vet ./...
./run_tests.sh --live-integration
```

`go test ./...` 會同時檢查內部套件依賴邊界契約與文件一致性.

## 文件導覽 (Documentation)

- [業務分析](README.business.md)
- [技術脈絡](AGENTS.md)
- [術語表](docs/terminology.md)
- [入門指南](docs/getting-started/onboarding.md)
- [CLI 命令參考](docs/cli/commands.md)
- [API 參考](docs/api/reference.md)
- [組態參考](docs/operations/configuration.md)
- [可觀測性指南](docs/operations/observability.md)
- [錯誤處理](docs/operations/error-handling.md)
- [待辦事項](README.todo)
- [變更紀錄](docs/CHANGELOG.md)

## 授權與安全性 (License and Security)

本專案採用 [MIT License](LICENSE), 安全回報請依 [Security Policy](SECURITY.md) 處理.
