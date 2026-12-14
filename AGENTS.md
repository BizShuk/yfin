# yfin — 技術脈絡 (Technical Context)

## 🚀 Commands

### Build & Run

- **Task Runner**: `pnpm run run:setup` / `pnpm run start` / `pnpm run ci`（詳見 [package.json](package.json)）
- **Build CLI**: `pnpm run build`（或 `go build -o yfin .`）
- **Install CLI**: `pnpm run install`（`go install .`）
- **Run CLI**: `./yfin --help` or `pnpm run dev`（`go run .`）

### Test & Lint

- **Unit Tests**: `pnpm test`（`./scripts/run_tests.sh`）或 `go test ./...`
- **Integration Tests**: `go test -tags=integration ./...`
- **Coverage**: `go test -coverprofile=coverage.out ./...`
- **Lint**: `go vet ./...`（如已安裝亦可執行 `golangci-lint run`）
- **Format**: `go fmt ./...`

---

## 🗂️ Project Structure

Module path: `github.com/bizshuk/yfin`.

文件分流：進行中 implementation plans 位於 [plans/](plans/)；純過期 plan 直接刪除，完成且仍有 durable specification value 的內容移至 [docs/specs/](docs/specs/)；只有需長期遵守的 hard decisions 才寫入 [docs/memory/](docs/memory/)。領域名詞以 [docs/terminology.md](docs/terminology.md) 為準。

### 依賴圖 (Dependency Graph)

依賴方向嚴格由上往下，無環 (DAG)。`model/`、`utils/obsv` 與 `utils/cache` 是 internal leaf；`config/` 是只依賴 `utils/httpx` type/defaults 的 adapter。

```mermaid
flowchart TD
    M["main.go"] --> C["cmd + cmd/{admin,centralbank,dispatch,fundamentals,market,mops,scrape,twse}"]
    SOAK["cmd/soak<br/>(standalone binary)"] --> F
    SOAK --> CFG
    SOAK --> CFGE["config/example<br/>(embedded defaults)"]
    SOAK --> MD
    SOAK --> HX
    C --> FMT["cmd/format<br/>(共用 CLI formatter)"]
    C --> F["facade"]
    C --> CFG["config"]
    C --> CFGE
    C --> MD["model"]
    C --> HX
    C --> CACHE["utils/cache"]
    C --> OB["utils/obsv"]
    F --> S["svc/{yahoo,scrape,twse,tpex,mops,centralbank}"]
    F --> CFG
    F --> MD
    F --> HX
    F --> CACHE
    CFG --> HX
    S --> MD
    S --> HX["utils/httpx"]
    FMT --> MD
    HX --> OB["utils/obsv"]
```

| 層 (Layer)         | 套件 (Packages)                                        | 可依賴 (May import)                                                                     |
| ------------------ | ------------------------------------------------------ | --------------------------------------------------------------------------------------- |
| leaf               | `model`, `config/example`, `utils/obsv`, `utils/cache` | 無 (nothing internal)                                                                   |
| infra              | `utils/httpx`                                          | `utils/obsv`                                                                            |
| config adapter     | `config`                                               | `utils/httpx`                                                                           |
| service            | `svc/{yahoo,scrape,twse,tpex,mops,centralbank}`             | `model`, `utils/httpx`                                                                  |
| facade             | `facade`                                               | `svc/*`, `model`, `config`, `utils/httpx`, `utils/cache`                                |
| cmd                | `cmd`, `cmd/*`                                         | `facade`, `model`, `config`, `config/example`, `cmd/format`, `utils/{httpx,cache,obsv}` |
| cmd formatter leaf | `cmd/format`                                           | `model` only                                                                            |

> `cmd/*` 對 `svc/*` 的 import 邊數為 `0`；由 `TestInternalPackagesFollowDependencyContract` 驗證完整 internal import boundary。

### 模組對應 (Module Mapping)

將 [README.md](README.md) 的業務領域對應到套件與進入點：

| 業務領域 (Domain)                                                            | 套件/模組 (Package/Module)                                                       | 進入點 (Entry Point)                                                                                |
| ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| Yahoo 行情與基本面擷取 (Yahoo Market & Fundamentals Data)                    | `cmd/market`, `cmd/fundamentals`, `facade`, `svc/yahoo`, `model`                 | `yfin pull`, `yfin quote`, `yfin fundamentals`, `(*facade.Client).Fetch*`                           |
| Yahoo 網頁顯式爬蟲 (Yahoo Explicit Web Scraping)                             | `cmd/scrape`, `cmd/fundamentals`, `cmd/format`, `facade`, `svc/scrape`           | `yfin scrape`, `yfin comprehensive-stats`, `yfin comprehensive-profile`, `(*facade.Client).Scrape*` |
| TWSE 臺灣證券交易所資料 (TWSE Open Data)                                     | `cmd/twse`, `facade`, `svc/twse`, `model`                                        | `yfin twse`, `facade.NewTwseClient()`, `(*facade.TwseClient).Dispatch`                              |
| TPEx 證券櫃檯買賣中心資料 (TPEx Daily Sheets) | `facade`, `svc/tpex`, `model` | `facade.NewTpexClient()`, `facade.NewCachedTpexClient()`, `(*facade.TpexClient).Dispatch` |
| MOPS 公開資訊觀測站財報彙總 (MOPS Financial Summaries)                       | `cmd/mops`, `facade`, `svc/mops`, `model`                                        | `yfin mops`, `facade.NewMopsClient()`, `facade.NewCachedMopsClient()`                               |
| 央行政策利率 (Central Bank Policy Rates) | `cmd/centralbank`, `facade`, `svc/centralbank`, `model` | `yfin central-bank`, `facade.NewCachedCentralBankClient()` |
| Foundation 批次與持久化快取 (Foundation Batch & Read-Through Cache)          | `cmd/dispatch`, `facade`, `utils/cache`                                          | `yfin batch`, `(*facade.Client).FetchFoundation`, `facade.NewCached*Client`, `facade.NewRawCache`   |
| 彈性傳輸、組態與穩定性驗證 (Resilient Transport, Config & Soak Verification) | `config`, `config/example`, `cmd/admin`, `cmd/soak`, `utils/httpx`, `utils/obsv` | `cmd.Execute()`, `yfin config`, `yfin version`, `go run ./cmd/soak`, `config.NewLoader`             |

### 套件職責 (Package Responsibilities)

- `facade/`: Publicly exported, reflection-free plain Go structs (e.g. `facade.Bar`, `facade.Quote`) for external packages (e.g., `stock`, `data`) to avoid importing `svc/*` internals. Two constructors: `facade.NewClient()` / `facade.NewClientWithConfig(*httpx.Config)`. The `*Client` is the **single handler** for both external SDK consumers AND the in-repo `yfin` CLI — all data fetching routes through it. `facade.*` DTOs are **type aliases** for `model.*` — a back-compat shim only. `Client` 的方法依 surface 分檔，一檔一職責：
    - `client.go`: `Client` struct（shared HTTP client、MIC cache + `sync.RWMutex`）+ 2 constructors + 共用 helper (`inferMICForSymbol` / `isAuthenticationError`)；`ConfigureScrape` 由 `facade/scrape.go` 在同一 connection pool 套用 YAML scrape policy。
    - `client_profile.go`: facade composition 階段註冊 Yahoo 固定主機 profile；query、web scrape 與 cookie bootstrap 共用一個 connection pool，但各自選用 limiter、body cap、headers 與 endpoint tag。
    - `client_yahoo.go`: Yahoo API `Fetch*`（chart/quoteSummary surfaces：Daily/Intraday/Weekly/Monthly bars、Quote、FundamentalsQuarterly、CompanyInfo、MarketData；annual fundamentals-timeseries statements：Income/Balance/CashFlow；以及 news GraphQL）；回傳 plain SDK/model struct。
    - `client_norm.go`: `Fetch*Norm` 變體，回傳 `*model.Normalized*`（保留 ScaledDecimal 精度）。
    - `client_scrape.go` + `client_scrape_{financials,profile,statistics}.go`: scrape snapshot、完整 financials/profile/statistics DTO、analysis projection 與 model converter。
    - `foundation.go`: `FoundationCommands` ordered manifest 與 `FetchFoundation` generic dispatch；`cmd/dispatch` 與 downstream SDK consumer 共用同一套 command-to-provider mapping。
    - `cached_client.go` / `cached_exchange.go` (TWSE 與 TPEx 共用) / `cached_foundation.go` /
      `raw_cache.go`: downstream 傳入 raw root；yfin 擁有 read-through policy、
      request identity、atomic JSON persistence 與 legacy artifact reads。
      `CachedClient.LoadDailyBarsRange` 只讀請求檔名 `<start>_<end>_<adjusted>.json`
      與 `[from,to]` 重疊的 bars，讓每日 window 更新不必解壓已歸檔的歷史。
    - `twse.go` / `twse_dispatch.go`: `TwseClient` 不透明 handle（含建構、`Dispatch`、no-data 判定）/ endpoint registry 與 fetcher map。
    - `mops.go`: `MopsClient` 與 `CachedMopsClient`（含 0.5 QPS、300s timeout 與 gzip header 設定）、`ValidateMopsRequest`、`MopsCachePath` 與 `MopsSummary`/`MopsTable` alias；持久化至 `<rawRoot>/mops/<report>/<market>_<YYYY>Q<n>.json`。
    - `central_bank.go`: `CentralBankClient` 與 `CachedCentralBankClient`（1 QPS、60s timeout、32 MiB body cap）、`PolicyRate*` alias；每日一份 2010-01-01 起的完整快照持久化至 `<rawRoot>/central-bank/policy-rates/<YYYY-MM-DD>.json`，部分失敗不快取。
- `svc/`: SDK-first business services (HTTP fetch + decode + validation only):
    - `svc/yahoo/`: Yahoo Finance raw HTTP API client（Crumb auth、chart API、quoteSummary、annual fundamentals-timeseries、news GraphQL）。`timeseries.go` 將最新 annual point 映射為 `model.FundamentalsSnapshot`；`news.go` 將 GraphQL `FinanceTickerListNews` (`lightyearList`) 映射為 `[]model.NewsItem`。Endpoint envelope 留在 service 內，不穿越 facade boundary。
    - `svc/scrape/`: Web scraping engine (robots.txt compliant, fills API gaps). Owns HTTP/parse logic + scrape-config types (`Config`/`EndpointConfig`/`RobotsPolicy`/`RegexConfig`)；HTTP defaults 由 `utils/httpx.DefaultScrapeConfig()` 單一擁有。DTOs 以 `model.*` types 穿越 layer。News 抽取依職責拆為 orchestration、JSON strategy、normalization、regex config 與 metrics。
    - `svc/twse/`: Taiwan Stock Exchange open data client + parsers. Owns HTTP/fetch logic + `Registry`/`Dispatcher`/`Fetcher`/`Endpoint` meta; the endpoint `*Response` envelope structs and `*Row` typed rows are re-exported as `model.*` aliases for cross-layer reuse.
    - `svc/tpex/`: 證券櫃檯買賣中心 (`www.tpex.org.tw/www/zh-tw`) 每日盤後表: `QUOTES` / `INSTITUTIONAL` / `MARGIN` / `DAY_TRADE`. 回應日期與請求不符即報錯, 無資料列回 `ErrNoData`; row parser 對映到 TWSE 同義 row type. SDK only, 無 CLI.
    - `svc/mops/`: MOPS 公開資訊觀測站 (`mopsov.twse.com.tw/mops/web/ajax_<report>`) summary fetch + HTML `hasBorder` table parser (`t163sb04`/`t163sb05`/`t163sb20` for `sii`/`otc`), converts Gregorian year to ROC year, returns `*model.MopsSummary` or `ErrNoData`/`ErrTruncated`.
    - `svc/centralbank/`: 央行政策利率 — BIS `WS_CBPOL` (`detail=dataonly` CSV, NaN 略過) 與中央銀行 `EG28D01` 重貼現率 (BOM, `YYYYMMDD`, 每列即一次變動) parser、國家 registry (24 家, XM=ECB, 無 SG) 與變動推導 (`change_bp = (rate - previous) * 100`，與上一個已採用利率差距 < `MIN_CHANGE_BP` 1bp 視為雜訊)；單一來源失敗以 joined error 回報，不影響其他央行。
- `model/`: Pure data types + normalization logic — the **lowest layer** of the dependency graph. Houses: facade-aligned SDK DTOs (`Bar`/`BarBatch`/`Quote`/`MarketData`/`CompanyInfo`/`FundamentalsSnapshot`/`FundamentalsLine`/`NewsItem`), `ScaledDecimal` precision type + helpers, `Security` + `InferMIC` + `CreateSecurity` + `ExchangeToMIC`, `Normalized*` / `Converted*` types + `ConvertTo` methods + `FXConverter`/`FXMeta`/`MockFXConverter`, raw Yahoo normalization functions (`NormalizeBars`/`Quote`/`Fundamentals`/`MarketData`/`CompanyInfo`), exchange-local `ToTradingDay` plus the deprecated UTC-only compatibility helper, scrape DTOs (`FetchMeta`/`ScrapeNewsItem`/`NewsStats`/value types/`Scaled` alias/`Currency` alias/`YahooNum`/`YahooInt`/`YahooString`/all comprehensive DTOs), TWSE `Response` envelope + endpoint `*Response` + `*Row` types, MOPS `MopsSummary`/`MopsTable`, and `scrape_convert.go` (DTO→model direct converters: `ScrapeFinancialsToSnapshot`/`BalanceSheet`/`CashFlow`/`KeyStatistics`/`Analysis`/`AnalystInsights` + `ScrapeNewsToItems`).
- `utils/`: Shared infrastructure (`utils/*` may NOT import `svc/*`):
    - `utils/httpx/`: Resilient HTTP client — 單一共享 `http.Client` 與 connection pool，依 hostname 選用 immutable `HostProfile` 的 limiter、response body cap、request defaults 與 endpoint tag；未註冊主機沿用 `Config`。Breakers 仍獨立依 authority 加 optional context-only logical group 分組，不與 profile identity 合併。每個含 retries 的 logical request 只記錄一次最終 outcome。
    - `utils/cache/`: Root-confined atomic JSON store 與 refresh-frequency cache
      (daily/monthly/quarterly/annually)，以最新有效 artifact 判 freshness。
      Store 以邏輯 `.json` 路徑定址：`.json` 不存在時讀同名 `.json.gz`，List 兩者只列一次
      (並存時 `.json` 為準)，Write 後刪除同名 `.gz`；`Archive` 把超過保存期的檔案壓成
      `.json.gz` (tmp + fsync + 逐 byte 驗證後 rename，原檔最後才刪)。
    - `utils/obsv/`: Structured logging (stdlib `slog`) + OpenTelemetry no-op tracer + active HTTP Prometheus metrics。不得定義或保留 publisher/session 相關 spans、metrics 或 dashboards（由 `TestObservabilityDoesNotDefineRemovedPublisherOrSessionTelemetry` 與 `TestCurrentMonitoringDoesNotReferenceRemovedPublisherOrSessionSurfaces` 驗證）。
- `config/`: Top-level YAML/JSON loader（由 `gosdk/config` 合併後的 `viper` 設定或明確檔案路徑 `os.ReadFile` + `yaml.Unmarshal` 載入，再做 env-var interpolation + struct mapping + validation）— `config.Config` / `config.NewLoader` / `config.CreateEffectiveConfig` / `config.DefaultSettingsJSON`。一個 config section 一個檔案；`loader.go` 只管讀檔與插值，`adapters.go` 只管轉成 HTTP/scrape/FX 下游型別。只可 import `utils/httpx`，不得 import `svc/*`。預設設定由 `config/example`（`settings.example.json` + `.env.example`）嵌入並註冊至 `gosdk/cmd/config`。
- `config/example/`: 嵌入預設設定（`settings.example.json` 與 `.env.example`）並透過 `init()` 註冊至 `gosdk/cmd/config` 供 `yfin config default` 使用。屬於 leaf package，僅允許 `cmd` 與 `cmd/soak` import，避免影響外部 library consumer 的 app name 與預設值。
- `cmd/`: CLI composition root. `main.go` calls each sub-package's `Register(RootCmd)`:
    - `cmd/{root,client,global,logging,build,exitcodes}.go`: helpers + persistent flags + log precedence + `gosdk/config` 初始化 + shared client builders（皆回傳 `*facade.Client`）。
    - `cmd/admin/`: `config`（掛載 `gosdk/cmd.ConfigCmd`，支援 `config default` 與分層檢視/修改）、`version`。
    - `cmd/dispatch/`: `batch` (sub-package name is `dispatch` but no top-level
      `yfin dispatch` command exists)。命令順序取自
      `facade.FoundationCommands()`，全部呼叫 `FetchFoundation`；embedded
      universe 位於 `cmd/dispatch/ticker_list.csv`，atomic artifacts 寫入
      `~/.config/yfin/data/raw/`；任一 `failed` command 令 CLI 回 non-zero。
    - `cmd/format/`: **共用** 的 comprehensive-\* DTO → stdout formatter（`ComprehensiveStatistics` / `ComprehensiveProfile` / `ComprehensiveFinancials`），一個 DTO 一個檔案。`cmd/fundamentals` 與 `cmd/scrape` 都由此取用；此套件只 import `model/`，是 leaf。
    - `cmd/cache/`: `cache archive` (flags: `--raw-dir` / `--older-than` / `--dir` / `--dry-run`)，呼叫 `utils/cache` 的 `JSONStore.Archive`；liva 每週排程在 Stock `ecosystem.config.js`。
    - `cmd/fundamentals/`: `fundamentals`, `comprehensive-stats`, `comprehensive-profile`.
    - `cmd/market/`: `pull`, `quote`；多 symbol fetch 使用保留輸入順序的 bounded worker pool，worker 數為 CLI/YAML global limit、YAML per-host limit 與 item count 的最小值。
    - `cmd/mops/`: `mops` (flags: `--report` / `--market` / `--from` / `--to` / `--raw-dir` / `--refresh` / `--timeout`). 只 import `facade` 與 `gosdk/config`，透過 `facade.NewCachedMopsClient` 下載並快取季度財報彙總。
    - `cmd/scrape/`: `scrape` (3 mutually-exclusive modes: `--check` / `--preview-json` / `--preview-news`；`--preview` 是 check output flag)。
    - `cmd/twse/`: `twse` (flags: `--endpoint` / `--date` / `--stock` / `--month`). 只 import `facade`；TWSE client 是 `*facade.TwseClient` 不透明 handle，dispatch 走 `client.Dispatch(ctx, endpoint, date, opts)`。
    - `cmd/soak/`: Standalone binary `soak` (invoked via `go run ./cmd/soak`, NOT `yfin soak`)；loaded config 與 CLI overrides 建立單一 facade client，failure injection 包在 shared HTTP transport，`auto` 只允許 `fundamentals → financials` fallback。
    - `cmd/samples/`, `cmd/tools/`: scripts + golden fixtures.

> CLI tree is **flat** (`yfin pull`, `yfin quote`, ...) — there are no nested groups. `cmd/market/` is the Go sub-package directory name, not a user-facing group.
>
> **Architecture contract: `cmd → facade → svc → model`** (model is the lowest layer; svc depends on model; facade depends on svc + model; cmd depends on facade + model). The yfin CLI's runtime code never calls `svc/*` directly — every fetch goes through `cmd.CreateClient()` or `cmd.CreateClientFromConfig()`（皆回傳 `*facade.Client`），再包裝 `facade.NewClientWithConfig()`。已載入 typed YAML 的 command 使用 `CreateClientFromConfig()`，讓 client 與 command policy 共用同一 snapshot。HTTP CLI overrides (`--qps` / `--retry-max` / `--timeout`) 由 shared builder 套在 YAML HTTP settings 上；`--log-level` 由 root/observability composition consume，`--concurrency` 只由 `cmd/market` 的 multi-item orchestration consume。Cmd sub-packages (`market` / `fundamentals` / `scrape` / `dispatch` / `twse`) only interact with `svc/yahoo` / `svc/scrape` / `svc/twse` through facade's plain-SDK methods or facade-level wrappers (`(*facade.Client).ScrapeFetch` / `(*facade.TwseClient).Dispatch` / `facade.YahooDispatch` etc.). `model/*` imports in cmd ARE allowed (DTOs as formatter parameters). Scrape DTOs convert to model directly via `model.Scrape*ToSnapshot` / `model.ScrapeNewsToItems` (in `model/scrape_convert.go`). External packages (stock, data) call `facade.NewClient()` directly or import `model/` for raw types.
>
> **facade 不得在簽名上洩漏 `svc/*` 的具體型別。** 若 facade 回傳裸的 `*svc/twse.Client`，cmd 光是為了宣告變數就被迫 import `svc/twse`，契約當場破功（此事發生過）。跨越 facade 邊界的 handle 一律包成 facade 自有的不透明型別（如 `facade.TwseClient`），並把操作掛成它的 method。純資料的 re-export（`type TwseEndpoint = twse.Endpoint`、`var TwseRegistry`）可以，因為 alias 讓 cmd 不必 import svc 就能指名該型別。
>
> **Downstream cache ownership contract:** Stock 等 consumer 可提供自己的
> app raw root，但不得自行實作 Yahoo/TWSE transport 或 raw persistence。
> `NewCachedClient`、`NewCachedTwseClient`、`NewCachedTpexClient`、`NewCachedFoundationClient`、`NewCachedMopsClient` 與
> `NewRawCache` 是唯一支援的 cache boundary。決策記錄見
> [downstream cache ownership](docs/memory/2026-07-29-downstream-cache-ownership.md)。

> **Why yahoo raw shapes are now in `model/`** — yahoo raw-shape structs (`ChartBar`/`RawQuote`/`ChartMeta`/`Fundamentals`/`IncomeStatement`/etc.) live in `model/yahoo_raw.go`. svc/yahoo imports `model/` (one-way only), decoders return `*model.ChartResponse`/`*model.QuoteResponse`/`*model.FundamentalsResponse` directly, and `yahoo.X` aliases in `svc/yahoo/*.go` keep callers compiling unchanged. There is no cycle because `model/` does not import `svc/yahoo`.

---

## 🔧 Code Conventions & Decisions

1. **Single Shared HTTP Client**: The HTTP client uses one shared `http.Client` without session rotation; host profiles independently select rate limits, body caps, headers, and endpoint tags. Circuit breakers remain keyed by authority + optional logical group, and `--sessions` has no runtime effect.
2. **Facade boundary (legacy)**: External projects (stock, data, ...) may import from `facade/` for the legacy back-compat surface OR from `model/` directly for raw types. The recommended path is `model/` since `facade/` types are now just aliases. **Avoid `ScaledDecimal` in external surfaces** — use float64 via `model.Bar`/`model.Quote`/etc.
3. **Decimals**: Prices/amounts are internally stored as `ScaledDecimal` for precision in `model.Normalized*` types. External-facing `model.Bar`/`model.Quote`/etc. expose float64. Conversion between the two is `model.FromScaledDecimal(sd)`.
4. **Timezones**: Store boundaries and event times in UTC, but derive a daily bar's calendar date from the Yahoo exchange timezone via `model.ToTradingDay()`. `model.ToUTCDayBoundaries()` remains only as a deprecated UTC compatibility helper.
5. **`cmd → facade → svc → model` strict path**: The yfin CLI's runtime code (`cmd/**/*.go`) MUST NOT call any `svc/*` package directly. All data fetching goes through `cmd.CreateClient()` / `cmd.CreateClientFromConfig() → *facade.Client`; all dispatch (YahooDispatch / ScrapeFetch / `(*TwseClient).Dispatch` / Parse*) goes through `facade/`. `model/*`imports in cmd ARE allowed (DTOs as formatter parameters; scrape DTO→model conversion lives in`model/scrape*convert.go`). New code in `cmd/`that needs a`svc/*`capability should expose a facade wrapper first rather than importing`svc/\_`. Internal dependency direction 由 `TestInternalPackagesFollowDependencyContract` 驗證。
6. **model/ lowest-layer rule**: `model/` does NOT import `svc/*`, `facade/`, or `cmd/`. All raw-shape structs consumed by `Normalize*` (ChartBar, RawQuote, ChartMeta, Fundamentals, IncomeStatement, etc.) live in `model/yahoo_raw.go`. svc/yahoo decoders return `*model.ChartResponse`/`*model.QuoteResponse`/`*model.FundamentalsResponse` directly, so the cycle is broken.
7. **External SDK objects decode at upper layer**: When integrating a third-party SDK whose data shapes don't naturally fit `model/`, the decode/translate step happens in `facade/` (or a dedicated handler), NOT in `model/`. `model/` only owns shapes that result from such decode. The rationale: `model/` should stay import-cycle-free at the bottom of the stack; pushing decode upstream keeps the layer rule simple.
8. **一檔一職責 (one file, one responsibility)**: 一個檔案只回答一個問題。判準不是行數，是「這檔在做幾件事」——純型別目錄（如 `model/twse.go`）合格；設定載入、觀測性接線、解析策略、值正規化屬於**不同**職責，不得混在同一檔。大型 `Client` 的方法依 surface 分檔（見 `facade/client_*.go`）。
9. **禁止跨套件複製貼上 (no copy-paste across packages)**: 兩個 `cmd/*` 子套件需要同一段邏輯時，把它下沉成共用 leaf 套件（如 `cmd/format/`），不要為了「避免 cross-package dependency」而複製。
10. **Chart absence semantics**: A structurally valid Yahoo chart response may omit currency metadata or contain zero observations. Daily-bar validation still requires symbol/OHLCV integrity when rows exist, but it does not invent currency and does not turn an empty series into a transport error. `NormalizeBars` preserves symbol/MIC/provider-first-trade metadata in an empty `BarBatch`; downstream applications with official market context own any currency fallback and no-data evidence.
11. **Normalized metadata identity**: `model.Meta.Source="yfin"` and `Producer="local"` identify the runtime producer consistently across normalized surfaces. Legacy `ampy.*` values in `SchemaVersion` / golden `schema_fqdn` are serialized-shape compatibility identifiers only；它們不代表 protobuf dependency 或 publisher pipeline。
12. **Fundamentals absence semantics**: Quarterly quoteSummary normalization derives `AsOf` from the latest accepted `PeriodEnd`。Missing period dates invalidate the statement；provider payload 未提供 currency 時保留 empty string，不得猜測 `USD`。Snapshot `Source` 使用 `yahoo-finance` 表示 provider lineage。
13. **Scrape absence semantics**: Financials、key statistics 與 analysis parsers 只保留 source HTML 明確提供的 currency；缺值維持 empty string，不以 `USD` 補造。所有 scrape DTO 的 `AsOf` 使用 UTC。

### CLI Reference & Exit Codes

Persistent flags (`cmd/global.go`) 與 exit codes (`cmd/exitcodes.go`) 的完整列表見 [docs/cli.md](docs/cli.md) 與 [docs/operations/error-handling.md](docs/operations/error-handling.md)。

### Dependencies

Dependency versions 由 `go.mod` / `go.sum` 單一擁有；文件不得複製可由 `go list -m all` 量測的版本快照。
