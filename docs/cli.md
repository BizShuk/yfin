# CLI 指南與命令參考 (CLI Guide & Reference)

`yfin` 採扁平 (flat) 命令樹, 無 nested subcommand, 所有資料擷取皆經由 `facade.Client` 執行. 精確旗標與預設值以 `yfin --help` / `yfin <command> --help` 為準; 獨立長時間壓測工具為 `cmd/soak` (`go run ./cmd/soak`), 不屬於 `yfin` subcommand.

## 命令樹與探索 (CLI Tree & Discovery)

```tree
yfin
├── config                (cmd/admin)
├── version               (cmd/admin)
├── batch                 (cmd/dispatch)
├── cache archive         (cmd/cache)
├── central-bank          (cmd/centralbank)
├── fundamentals          (cmd/fundamentals)
├── comprehensive-stats   (cmd/fundamentals)
├── comprehensive-profile (cmd/fundamentals)
├── pull                  (cmd/market)
├── quote                 (cmd/market)
├── mops                  (cmd/mops)
├── scrape                (cmd/scrape)
└── twse                  (cmd/twse)
```

> `cmd/dispatch` 與 `cmd/market` 等僅為 Go sub-package 目錄名稱, 並非對外 CLI subcommand; `completion` 與 `help` 為 Cobra 內建輔助命令.

快速探索指令與範例 (global flags 置於 subcommand 前後皆可, 本文統一置於前):

```bash
yfin version
yfin --help
yfin pull --help
yfin quote --help
yfin fundamentals --help
yfin scrape --help
yfin twse --help
yfin mops --help
yfin central-bank --help
yfin batch --help
yfin config --help

yfin \
  --config ./config/example/settings.example.json \
  --log-level debug \
  --run-id manual-check \
  quote \
  --tickers AAPL
```

## 持續旗標與執行控制 (Persistent Flags & Runtime Controls)

以下 10 個 persistent flags 定義於 `cmd/global.go` 的 `RootCmd.PersistentFlags()`, 每個 subcommand 皆可繼承使用:

| 旗標 | 型別 | 預設值 | 用途 |
| --- | --- | --- | --- |
| `--config` | string | `""` | 設定檔或目錄路徑; 空白時依 `gosdk` 搜尋路徑與內建預設值載入 |
| `--log-level` | string | `"info"` | `slog` / observability 最低 level (`info`/`debug`/`warn`/`error`); 明確傳入時覆寫 env / YAML |
| `--run-id` | string | `""` | Run ID (空白則自動產生) |
| `--concurrency` | int | `0` | `pull` universe / multi-ticker `quote` worker limit; `0` 採用 YAML, 仍受 per-host limit 限制 |
| `--qps` | float64 | `0` | Per-host QPS (覆寫 YAML 預設; `0` 採用 YAML 值) |
| `--retry-max` | int | `0` | HTTP retry 嘗試次數 |
| `--sessions` | int | `0` | `Vestigial`: session rotation 已從 HTTP client 移除, 旗標保留為相容用途, 無實際效果 |
| `--timeout` | duration | `0` | HTTP timeout (如 `6s`); `twse` 與 `mops` 另有各自預設之 local `--timeout` |
| `--observability-disable-tracing` | bool | `false` | 相容性旗標; 目前 tracer 固定為 no-op |
| `--observability-disable-metrics` | bool | `false` | 關閉 Prometheus metrics |

HTTP 與可觀測性覆寫範例:

```bash
yfin \
  --qps 1 \
  --retry-max 3 \
  --timeout 20s \
  --log-level debug \
  pull \
  --ticker AAPL \
  --start 2026-01-01 \
  --end 2026-01-31
```

- `--concurrency` 僅由 multi-symbol `pull` / `quote` 消費 (`scrape` 無 multi-symbol worker pool, 不消費此旗標).
- `--sessions` 與 `--observability-disable-tracing` 均無 runtime 副作用.

## 命令參考與工作流程 (Command Reference & Workflows)

### `pull`

擷取單一 symbol 或 universe 檔的每日 bars (`僅支援 daily`), 支援本地 JSON 匯出.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 單一 ticker (與 `--universe-file` 互斥) |
| `--universe-file` | string | `""` | Newline-delimited ticker 列表 (與 `--ticker` 互斥) |
| `--start` | string | `""` | `必填`. 起始日 (`YYYY-MM-DD`, UTC) |
| `--end` | string | `""` | `必填`. 結束日 (`YYYY-MM-DD`, UTC) |
| `--adjusted` | string | `"split_dividend"` | 調整策略 (`raw` / `split_dividend`); 目前 Cobra default 不由 YAML 覆寫 |
| `--market` | string | `""` | MIC 或 known Yahoo exchange code (如 `NMS -> XNAS`); 僅在 provider inference 留空時補 metadata |
| `--fx-target` | string | `""` | 驗證回傳幣別已等於目標幣別; 不提供跨幣別 conversion |
| `--out` | string | `""` | 輸出格式 (`僅支援 json`; 需搭配 `--out-dir`) |
| `--out-dir` | string | `""` | 輸出目錄 (需搭配 `--out`) |

```bash
# 單一標的與調整策略
yfin pull --ticker AAPL --start 2026-01-01 --end 2026-01-31
yfin pull --ticker AAPL --start 2026-01-01 --end 2026-01-31 --adjusted raw

# Universe 檔案並行擷取 (輸出仍保留輸入順序)
printf 'AAPL\nMSFT\nGOOGL\n' > symbols.txt
yfin --concurrency 8 --qps 2 pull \
  --universe-file symbols.txt \
  --start 2026-01-01 \
  --end 2026-01-31

# MIC hint / 同幣別斷言 / JSON 匯出
yfin pull --ticker SAP --start 2026-01-01 --end 2026-01-31 --market XETR
yfin pull --ticker AAPL --start 2026-01-01 --end 2026-01-31 --fx-target USD
yfin pull --ticker AAPL --start 2026-01-01 --end 2026-01-31 --out json --out-dir ./data
```

- `--market` 不覆寫已知 MIC, 不選擇 endpoint, 也不改寫 symbol.
- `--fx-target` 為 assertion 而非 conversion: 同幣別通過, 跨幣別回錯.
- `--out` 僅支援 `json`, 且 `--out` 與 `--out-dir` 必須成對出現.

### `quote`

擷取單一或多個 symbols 的即時 quote 快照.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--tickers` | string | `""` | `必填`. 逗號分隔 ticker 列表 (如 `AAPL,MSFT,TSLA`) |
| `--out` | string | `""` | 輸出格式 (`僅支援 json`; 需搭配 `--out-dir`) |
| `--out-dir` | string | `""` | 輸出目錄 (需搭配 `--out`) |

```bash
yfin quote --tickers AAPL
yfin --concurrency 4 quote --tickers AAPL,MSFT,GOOGL
yfin quote --tickers AAPL,MSFT --out json --out-dir ./quotes
```

### `fundamentals`

擷取單一 symbol 的 fundamentals 季報. `需 Yahoo Finance 付費訂閱`, 未授權時 exit code 為 `2` (`ExitPaidFeature`). Annual statements 與 news 請透過 `facade` Go API 呼叫, 未設為獨立 CLI subcommand.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | `必填`. 股票代號 (如 `AAPL`) |
| `--preview` | bool | `false` | 顯示 preview |

```bash
yfin fundamentals --ticker AAPL --preview
```

### `comprehensive-stats`

使用 YAML regex 模式從 Yahoo Finance 網頁萃取完整 key statistics (含當前值與 5 年歷史).

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | `必填`. 股票代號 |
| `--preview` | bool | `false` | 顯示 preview |

```bash
yfin comprehensive-stats --ticker AAPL
yfin comprehensive-stats --ticker MSFT --preview
```

### `comprehensive-profile`

從 Yahoo Finance 網頁擷取公司基本資料, key executives 與業務摘要.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | `必填`. 股票代號 |
| `--preview` | bool | `false` | 顯示 preview |

```bash
yfin comprehensive-profile --ticker AAPL
yfin comprehensive-profile --ticker MSFT --preview
```

### `scrape`

Yahoo Finance 網頁顯式爬蟲 (`Explicit Scrape`), 提供 3 種互斥 mode (每次執行必須且只能選一個), 不會在 `pull` / `quote` 等 API 命令失敗時自動切換. HTTP 連線由 `utils/httpx` 共享連線池與 Yahoo web `HostProfile` 管理, defaults 由 `utils/httpx.DefaultScrapeConfig()` 單一擁有.

| Mode | 旗標 | 必要搭配 | 用途 |
| --- | --- | --- | --- |
| 連線測試 | `--check` | `--ticker` + `--endpoint` | Fetch response 與 metadata; 不解析 DTO |
| Extractor 乾跑 | `--preview-json` | `--ticker` + `--endpoints` | 解析指定 DTO 並輸出 JSON 至 stdout |
| News parser 乾跑 | `--preview-news` | `--ticker` | 解析與正規化 news 文章至 stdout |

支援 endpoints (共 8 項): `profile`, `key-statistics`, `financials`, `balance-sheet`, `cash-flow`, `analysis`, `analyst-insights`, `news`.

完整旗標表:

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--check` | bool | `false` | 連線測試 (與其他 mode 互斥) |
| `--preview-json` | bool | `false` | Extractor 乾跑 (與其他 mode 互斥) |
| `--preview-news` | bool | `false` | News parser 乾跑 (與其他 mode 互斥) |
| `--ticker` | string | `""` | `必填`. 股票代號 |
| `--endpoint` | string | `""` | 單一 endpoint (搭配 `--check`) |
| `--endpoints` | string | `""` | 逗號分隔多 endpoint (搭配 `--preview-json`) |
| `--preview` | bool | `false` | 顯示 `--check` preview 輸出 |
| `--force` | bool | `false` | Deprecated compatibility flag; 無額外效果, 亦不會關閉 `robots.txt` 檢查 |

```bash
yfin scrape --check --ticker AAPL --endpoint profile --preview
yfin scrape --preview-json --ticker AAPL --endpoints key-statistics,financials,analysis,profile
yfin scrape --preview-news --ticker TSLA

# HTTP overrides (global flags)
yfin --qps 0.7 --retry-max 4 --timeout 20s --log-level debug \
  scrape --check --ticker AAPL --endpoint key-statistics
```

`Robots Policy & 驗證:`

- `scrape.robots_policy` (`enforce` / `warn` / `ignore`, 預設 `enforce`) 決定是否放行被 `robots.txt` 禁止的路徑; 不合法值會使組態驗證失敗.
- 不要把 `--check` 成功視為 parser 通過; 需執行 `--preview-json` 或 `--preview-news` 驗證 extractor.
- 常見 `ScrapeError` 分類: robots denied, timeout / network failure, rate limit / circuit open, response body too large, missing quote-summary payload, JSON unescape / decode failure, missing field / schema drift, news no-articles / parse failure.
- `scrape` 不接受 `--universe-file`, 亦不消費 `--concurrency`; 多標的測試可用 shell loop 或改用 `cmd/soak`.

`Schema Drift 排查流程:`

```bash
for ticker in AAPL MSFT BRK-B; do
  yfin --log-level debug scrape \
    --preview-json \
    --ticker "$ticker" \
    --endpoints key-statistics
done
```

1. 以單一 ticker / endpoint 重現並保存 debug log 與 UTC timestamp.
2. 在合法範圍內保留最小 fixture, 先補上會失敗的 parser test.
3. 修正對應 `svc/scrape` extractor, 並執行 deterministic 測試與多標的 live verification:

```bash
go test ./svc/scrape ./facade ./cmd/scrape
go test -tags=integration ./... -run '^$'
```

### `twse`

查詢任一 TWSE (臺灣證券交易所) endpoint, 輸出原始 JSON envelope 至 stdout. 參數驗證由 `TwseRegistry` 與 dispatcher 擁有.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--endpoint` | string | `""` | `必填`. TWSE endpoint 名稱 |
| `--date` | string | `""` | `必填`. 查詢日期 (`YYYYMMDD`; `FMSRFK` / `STOCK_DAY_AVG` 用年份 `YYYY`) |
| `--stock` | string | `""` | 個股代號 (`STOCK_DAY` / `STOCK_DAY_AVG` / `BFIAUU_STOCK` / `FMSRFK` 必填) |
| `--month` | string | `""` | 月份 (`YYYYMM`, `BFIMUU` / `FMTQIK` 必填) |
| `--timeout` | duration | `30s` | HTTP timeout |
| `--pretty` | bool | `false` | 將輸出 JSON 縮排美化 |

支援的 23 個 endpoint: `MI_INDEX`, `STOCK_DAY`, `BWIBBU_d`, `MI_INDEX_PLUS`, `MI_INDEX_ODD`, `MI_5MINS`, `TWTB4U`, `MI_MARGN`, `T86`, `MI_QFIIS`, `BFI82U`, `TWT38U`, `TWT43U`, `TWT44U`, `BFIAUU`, `BFIAUU_STOCK`, `BFIMUU`, `BFIAUU_YEAR`, `FMTQIK`, `STOCK_DAY_AVG`, `FMSRFK`, `BFIAMU`, `MI_WEEK`.

```bash
yfin twse --endpoint MI_INDEX --date 20221230
yfin twse --endpoint STOCK_DAY --date 20221230 --stock 2330
yfin twse --endpoint FMSRFK --stock 2330 --date 2022
yfin twse --endpoint FMTQIK --month 202212
yfin twse --endpoint MI_WEEK --date 20221230 --pretty
```

### `mops`

下載公開資訊觀測站 (`MOPS`) 上市櫃季度財報彙總表到 raw cache (`<raw-dir>/mops/<report>/<market>_<YYYY>Q<n>.json`), 已存在檔案預設略過 (除非加 `--refresh`). IFRS 彙總表自 `2013Q1` 起算, 尚未公佈或無資料之季度不建立快取檔.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--from` | string | `""` | `必填`. 起始季度 (`YYYYQn`) |
| `--to` | string | `""` | 結束季度 (`YYYYQn`, 預設同 `--from`) |
| `--report` | string | `"t163sb04,t163sb05,t163sb20"` | 逗號分隔報表代碼 |
| `--market` | string | `"sii,otc"` | 逗號分隔市場別 (`sii`=上市, `otc`=上櫃) |
| `--raw-dir` | string | `""` | Raw cache 根目錄 (預設 `<app data dir>/raw`) |
| `--refresh` | bool | `false` | 重新下載已快取的季度 |
| `--timeout` | duration | `24h0m0s` | 整體命令超時時間 |

```bash
yfin mops --from 2021Q1 --to 2026Q3
yfin mops --report t163sb20 --market sii --from 2026Q3 --refresh
```

### `central-bank`

下載 24 家央行政策利率 (BIS `WS_CBPOL`; 台灣為中央銀行重貼現率 `EG28D01`), 計算每次變動的 bp, 每天一份 2010-01-01 起的快照寫入 `<raw-dir>/central-bank/policy-rates/<YYYY-MM-DD>.json`. 同日快照已存在就直接讀取. 任一來源失敗時仍印出已取得的央行, 但不寫快照並回 non-zero.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--country` | string | `""` | 逗號分隔國家代碼 (預設全部; 歐元區為 `XM`) |
| `--raw-dir` | string | `""` | Raw cache 根目錄 (預設 `<app data dir>/raw`) |
| `--refresh` | bool | `false` | 重新下載今日快照 |
| `--timeout` | duration | `5m0s` | 整體命令超時時間 |

```bash
yfin central-bank
yfin central-bank --country US,TW,XM --refresh
```

### `cache archive`

把檔案日期早於 `--older-than` 的 raw `<name>.json` 換成 `<name>.json.gz`. 檔案日期取檔名的 `YYYY-MM-DD` (如 `AAPL.2026-12-11.json`) 或開頭的 `YYYYMMDD` (如 `20261211_<hash>.json`), 都沒有時用 mtime. 每檔先寫 `.gz.tmp`, fsync, 解壓後與原檔逐 byte 比對並確認是合法 JSON, 再 rename 成 `.gz`, 最後才刪 `.json`; 任一檔失敗即停止並回 non-zero, 原檔保留.

讀取端透明: yfin 找不到 `<name>.json` 時讀 `<name>.json.gz`, 列目錄時兩者都以 `.json` 名稱出現 (並存時以 `.json` 為準), 重新寫入 `.json` 會刪掉同名 `.gz`. 所以已歸檔的請求仍是 cache hit, 不會重抓.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--raw-dir` | string | `""` | Raw cache 根目錄 (預設 `<app data dir>/raw`) |
| `--older-than` | string | `365d` | 保存期, `<N>d` 或 Go duration (`720h`) |
| `--dir` | string (可重複) | 整個 raw root | 只歸檔這些 raw-root 相對目錄 (遞迴) |
| `--dry-run` | bool | `false` | 只計算會歸檔的檔數與大小 |

```bash
yfin cache archive --raw-dir ~/.config/stock/data/raw --older-than 365d --dir twse --dir tpex --dry-run
yfin cache archive --raw-dir ~/.config/stock/data/raw --older-than 365d --dir twse --dir tpex
```

### `batch`

對 universe 中所有 symbols 依固定 `FoundationCommands` 順序執行 30 個 commands, 套用 `Refresh Tier` 與 bounded worker pool. 預設 universe 內嵌於 `cmd/dispatch/ticker_list.csv`, 不讀 current working directory; Go artifacts 寫入 `~/.config/yfin/data/raw/`, atomic write 成功後才標記 `success`, 任一 `failed` command 令 CLI 回 non-zero.

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 單一 ticker (省略時讀 `ticker_list.csv`) |
| `--max-workers` | int | `10` | Worker pool 大小上限 |
| `--force` | bool | `false` | 強制重抓 (忽略快取) |

```bash
yfin batch
yfin batch --ticker AAPL --max-workers 32 --force

# Live semantic parity gate (依賴外部 provider / oracle, 需與 deterministic tests 分開記錄)
./scripts/verify-yf-parity.sh AAPL
```

### `config`

由 `gosdk/cmd.ConfigCmd` 提供, 顯示或修改分層合併後的組態 (`default < config.yaml < config.local.yaml < settings.json < settings.local.json < .env.vault < .env.local.vault < .env < .env.local`), 支援 `config default` 寫出預設設定檔.

| 旗標 / 子命令 | 型別 | 說明 |
| --- | --- | --- |
| `--source` | bool | 同時列出被覆寫的來源層 |
| `--files` | bool | 列出實際搜尋與解析到的設定檔路徑 |
| `--update` / `--add` | stringArray | 設定欄位 (`a.b.c=value`, 可重複) |
| `--append` | stringArray | 附加字串元素至陣列欄位 (`a.b.c=value`, `.env` 不支援) |
| `--remove-from` | stringArray | 自陣列欄位移除首個符合元素 (`a.b.c=value`, `.env` 不支援) |
| `--delete` | stringArray | 移除欄位 (`a.b.c`, 可重複) |
| `--file` | string | 寫入目標設定檔 (預設 `"settings.local.json"`) |
| `--local` | bool | 寫入工作目錄而非 app config directory |
| `default` | subcommand | 寫出內建預設設定檔 |

```bash
yfin config
yfin config --source
yfin config --files
yfin config default

# 初始化 runtime directories (~/.config/yfin/data/, logs/)
pnpm run run:setup
```

### `version`

列印 CLI 版本與 build 細節 (`Version` / `Commit` / `Date`, 由 `-ldflags` 注入). 無命令專屬旗標.

```bash
yfin version
```

## 退出碼 (Exit Codes)

定義於 `cmd/exitcodes.go`:

| Code | 常數 | 說明 |
| --- | --- | --- |
| `0` | `ExitSuccess` | 成功 |
| `1` | `ExitGeneral` | 一般錯誤 (網路, provider, 解析或執行失敗) |
| `2` | `ExitPaidFeature` | 付費功能未授權 (`fundamentals`) |
| `3` | `ExitConfigError` | 組態錯誤 (CLI flag 驗證失敗, YAML/JSON 載入失敗, observability 初始化錯誤) |

## 獨立壓測 (Standalone Soak)

`cmd/soak` 是獨立的 live-test binary, `不`是 `yfin` subcommand. 它在共享 `facade.Client` 上長時間執行 API / scrape requests, 驗證 retry, rate limit, circuit breaker, `robots.txt` 合規, 正確性探針與 memory / goroutine 狀態. Deterministic `go test ./...` 不會執行 live soak.

### 快速開始 (Quick Start)

```bash
go run ./cmd/soak \
  --universe-file tests/testdata/universe/soak.txt \
  --endpoints key-statistics,financials,analysis,profile,news \
  --fallback auto \
  --duration 10m \
  --concurrency 4 \
  --qps 1 \
  --failure-rate 0
```

先以低 QPS, 短 duration 與 `--failure-rate 0` 建立 upstream baseline, 再逐步增加負載或故障注入.

### 執行期旗標 (Runtime Flags)

| Flag | Default | Contract |
| --- | --- | --- |
| `--config` | `""` | 空白時依 `gosdk` 搜尋路徑與內建預設值載入 |
| `--log-level` | `info` | `debug` / `info` / `warn` / `error` |
| `--run-id` | generated | 整個 run 共用同一 ID |
| `--universe-file` | `必填` | Newline-delimited ticker list |
| `--endpoints` | `"key-statistics,financials,analysis,profile,news"` | Comma-separated endpoints |
| `--fallback` | `auto` | `auto` / `api-only` / `scrape-only` |
| `--duration` | `2h0m0s` | 必須大於 0 |
| `--concurrency` | `12` | Worker count, 必須大於 0 |
| `--qps` | `5` | Outer worker limiter 與 Yahoo host profiles 的 QPS |
| `--probe-interval` | `1h0m0s` | Correctness probe interval |
| `--failure-rate` | `0.1` | Shared HTTP transport 的 injected `503` 比例, 範圍 `0..1` |
| `--memory-check` | `true` | 啟用 memory / goroutine samples |
| `--retry-max` | loaded config | 非零時覆寫 shared HTTP max attempts |
| `--timeout` | loaded config | 非零時覆寫 shared HTTP timeout |

CLI overrides 套用於已載入的 typed config clone, 不修改 loader 回傳之 config snapshot.

### 端點與策略矩陣 (Endpoint and Strategy Matrix)

- API endpoints: `quote`, `daily-bars`, `fundamentals`
- Scrape endpoints: `key-statistics`, `financials`, `balance-sheet`, `cash-flow`, `analysis`, `analyst-insights`, `profile`, `news`

| Strategy | Behavior |
| --- | --- |
| `api-only` | 只接受 API endpoints; API error 直接保留 |
| `scrape-only` | 只接受 scrape endpoints |
| `auto` | API endpoints 先走 API; scrape-only endpoints 直接走 scrape |

`auto` 不代表任意 endpoint 皆可互換, 唯一允許的 equivalent fallback 為:

```text
fundamentals API --retryable failure--> financials scrape
```

`quote` 與 `daily-bars` 無 scrape equivalent, 失敗時不會切換至不存在的 scrape surface.

### 故障注入與正確性探針 (Failure Injection & Probes)

- `--failure-rate` 包裝共享 `http.RoundTripper`, 被抽中之請求在真實路徑回傳 synthetic `503 Service Unavailable`, 以實測 retry / backoff / circuit breaker (`0` 直接透過, `1` 每次嘗試注入 `503`). 不另開 port 或假 payload.
- Correctness probes 抽樣比較 Yahoo API `info` 與 scrape comprehensive key statistics / financials (currency) / profile:
  - Market cap (`5%`), Trailing P/E 或缺值時改比 forward P/E (`10%`), Full-time employees (`15%`), Sector (normalized exact match), Currency (case-insensitive exact match).
  - 缺值即記錄為 probe failure, 不以固定常數填補.
- `--memory-check` 取樣 allocated/system memory, heap objects, GC cycles 與 goroutine count. Run 結束於 stdout 印出總結, `slog` logs 寫至 stderr; 不啟動獨立 Prometheus exporter.

### 驗收邊界與排錯 (Acceptance Boundary & Troubleshooting)

Soak 結果受 Yahoo/TWSE 可達性, 網路, robots policy 與標的資料影響, 不應將單次 local pass 當成永久 SLA. 建議分開記錄: deterministic build/test 證據, soak 指令與確切組態, `run-id` 與起訖時間, upstream 與 injected failures, 以及維運門檻.

- `429` / 反覆 5xx: 降低 `--qps` 與 `--concurrency`, 檢查 retry logs.
- Robots denied: 確認 `scrape.robots_policy`; production 不應以 `ignore` 繞過.
- Invalid endpoint strategy: 依上方策略矩陣調整 `--fallback` 或 `--endpoints`.
- Probe mismatch: 先核對兩個來源的 reporting date 與缺值, 不補常數.
- Memory growth: 拉長觀測視窗區分 warmup, GC cycle 與持續增長.

## 參見 (See Also)

- [operations/configuration.md](operations/configuration.md) — YAML/JSON 組態結構與優先順序
- [operations/error-handling.md](operations/error-handling.md) — 退出碼語義與錯誤排查
- [operations/observability.md](operations/observability.md) — `slog` 與 Prometheus metrics
- [scrape/overview.md](scrape/overview.md) — `scrape` 架構與 SDK 介面
- [getting-started/install.md](getting-started/install.md) — 建置與安裝指南
- [getting-started/onboarding.md](getting-started/onboarding.md) — 開發入門與測試流程
- [api/reference.md](api/reference.md) — Go SDK (`facade` / `model`) 參考
