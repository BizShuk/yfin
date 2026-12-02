# CLI 命令參考 (CLI Commands Reference)

`yfin` CLI 的扁平 (flat) 命令樹、旗標表與退出碼。本檔為 reference 索引；完整使用範例見 [usage.md](usage.md)。

## CLI 樹狀結構 (CLI Tree)

`yfin` 採 flat 命令設計，無 nested subcommand。每個 subcommand 直接掛在 root：

```tree
yfin
├── config              (cmd/admin)
├── version             (cmd/admin)
├── batch               (cmd/dispatch)
├── fundamentals        (cmd/fundamentals)
├── comprehensive-stats (cmd/fundamentals)
├── comprehensive-profile (cmd/fundamentals)
├── pull                (cmd/market)
├── quote               (cmd/market)
├── scrape              (cmd/scrape)
└── twse                (cmd/twse)
```

註：表格中的 `cmd/dispatch` 是 Go sub-package 名稱，並非對外 CLI 命令；`batch` 直接掛在 root。

## 持續旗標 (Persistent Flags)

以下 10 個旗標定義於 `cmd/global.go` 的 `RootCmd.PersistentFlags()`，每個 subcommand 都可使用：

| 旗標 | 型別 | 預設值 | 用途 |
| --- | --- | --- | --- |
| `--config` | string | `""` | 設定檔或目錄路徑；空白時依 `gosdk` 搜尋路徑與內建預設值載入 |
| `--log-level` | string | `"info"` | `slog` / observability 最低 level；明確傳入時覆寫 env / YAML |
| `--run-id` | string | `""` | Run ID（空白則自動產生） |
| `--concurrency` | int | `0` | `pull` universe / multi-ticker `quote` worker limit；`0` 採用 YAML，仍受 per-host limit |
| `--qps` | float64 | `0` | Per-host QPS（覆寫 YAML 預設；`0` 採用 YAML 值） |
| `--retry-max` | int | `0` | HTTP retry 嘗試次數 |
| `--sessions` | int | `0` | **Vestigial**：session rotation 已從 HTTP client 移除，旗標保留為向後相容，無實際效果 |
| `--timeout` | duration | `0` | HTTP timeout（如 `6s`） |
| `--observability-disable-tracing` | bool | `false` | Compatibility flag；目前 tracer 固定為 no-op |
| `--observability-disable-metrics` | bool | `false` | 關閉 Prometheus metrics |

## 命令參考 (Command Reference)

### `config`

由 `gosdk/cmd.ConfigCmd` 提供，顯示或修改分層合併後的組態（支援 `config default` 寫出預設 `settings.json` 與 `.env`）。

| 旗標 / 子命令 | 型別 | 說明 |
| --- | --- | --- |
| `--source` | bool | 同時列出被覆寫的來源層 |
| `--files` | bool | 列出實際搜尋與解析到的設定檔路徑 |
| `--update` / `--add` | stringArray | 設定欄位（`a.b.c=value`） |
| `--delete` | stringArray | 移除欄位（`a.b.c`） |
| `--file` / `--local` | string / bool | 指定目標設定檔或寫入工作目錄 |
| `default` | subcommand | 寫出內建預設設定檔 |

```bash
yfin config
yfin config --source
yfin config --files
yfin config default
```

### `version`

列印 CLI 版本與 build 細節（`Version` / `Commit` / `Date`，由 `-ldflags` 注入）。無旗標。

```bash
yfin version
```

### `batch`

對 universe 中所有 symbols 依固定 `commandOrder` 執行 30 個 commands，套用 tiered cache 與 worker pool。預設 universe embedded 自 `cmd/dispatch/ticker_list.csv`，不讀 current working directory。Go artifacts 固定寫入 `~/.config/yfin/data/raw/`；atomic write 成功後才標記 success，任一 failed command 令 CLI 回 non-zero。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 單一 ticker（省略時讀 `ticker_list.csv`） |
| `--max-workers` | int | `10` | Worker pool 大小上限 |
| `--force` | bool | `false` | 強制重抓（忽略快取） |

```bash
yfin batch
yfin batch --ticker AAPL --max-workers 32 --force
./scripts/verify-yf-parity.sh AAPL
```

### `fundamentals`

擷取單一 symbol 的 fundamentals 季報。**需 Yahoo Finance 付費訂閱**，未授權時 exit code 為 `2` (`ExitPaidFeature`)。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 必填。股票代號（如 `AAPL`） |
| `--preview` | bool | `false` | 顯示 preview（前 5 行） |

```bash
yfin fundamentals --ticker AAPL --preview
```

### `comprehensive-stats`

擷取完整 key statistics（含當前值與 5 年歷史），使用 YAML regex 模式從 Yahoo Finance 萃取。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 必填。股票代號 |
| `--preview` | bool | `false` | 顯示 preview |

```bash
yfin comprehensive-stats --ticker AAPL
```

### `comprehensive-profile`

擷取公司基本資料 + key executives + 業務摘要。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 必填。股票代號 |
| `--preview` | bool | `false` | 顯示 preview |

```bash
yfin comprehensive-profile --ticker MSFT --preview
```

### `pull`

擷取單一 symbol 或 universe 的每日 bars（**僅支援 daily**），支援本地檔案匯出。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--ticker` | string | `""` | 單一 ticker（與 `--universe-file` 互斥） |
| `--universe-file` | string | `""` | newline-delimited ticker 列表（與 `--ticker` 互斥） |
| `--start` | string | `""` | 必填。起始日（`YYYY-MM-DD`，UTC） |
| `--end` | string | `""` | 必填。結束日（`YYYY-MM-DD`，UTC） |
| `--adjusted` | string | `"split_dividend"` | 調整策略（`raw` / `split_dividend`）；目前 Cobra default 不由 YAML 覆寫 |
| `--market` | string | `""` | MIC / Yahoo exchange-code hint；known code 先正規化，只在 provider inference 留空時補 metadata |
| `--fx-target` | string | `""` | 驗證 fetched currency 已等於 target；不提供跨幣別 conversion |
| `--out` | string | `""` | 輸出格式（僅支援 `json`；需搭配 `--out-dir`） |
| `--out-dir` | string | `""` | 輸出目錄（需搭配 `--out`） |

```bash
yfin pull --ticker AAPL --start 2024-01-01 --end 2024-12-31
yfin pull --universe-file nasdaq100.txt --start 2024-01-01 --end 2024-12-31 --out json --out-dir ./data
```

### `quote`

擷取即時 quote 快照（單一或多個 symbols）。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--tickers` | string | `""` | 必填。CSV ticker 列表（如 `AAPL,MSFT,TSLA`） |
| `--out` | string | `""` | 輸出格式（僅支援 `json`；需搭配 `--out-dir`） |
| `--out-dir` | string | `""` | 輸出目錄（需搭配 `--out`） |

```bash
yfin quote --tickers AAPL,MSFT,TSLA
yfin quote --tickers AAPL --out json --out-dir ./quotes
```

### `scrape`

Yahoo Finance 網頁爬蟲，提供 3 種互斥 mode（必填其一）。HTTP 連線由 `utils/httpx` 統一管理（限速、重試、circuit breaker）。

| Mode | 旗標 | 必要搭配 | 用途 |
| --- | --- | --- | --- |
| 連線測試 | `--check` | `--ticker` + `--endpoint` | 不解析、僅確認可達性 |
| extractor 乾跑 | `--preview-json` | `--ticker` + `--endpoints` | 解析 DTO 並輸出 JSON |
| news parser 乾跑 | `--preview-news` | `--ticker` | 解析 news 文章 |

**完整旗標表：**

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--check` | bool | `false` | 連線測試（與其他 mode 互斥） |
| `--preview-json` | bool | `false` | extractor 乾跑（互斥） |
| `--preview-news` | bool | `false` | news parser 乾跑（互斥） |
| `--ticker` | string | `""` | 必填。股票代號 |
| `--endpoint` | string | `""` | 單一 endpoint，搭配 `--check`；可選值：`profile` / `key-statistics` / `financials` / `balance-sheet` / `cash-flow` / `analysis` / `analyst-insights` / `news` |
| `--endpoints` | string | `""` | CSV 多 endpoint，搭配 `--preview-json` |
| `--preview` | bool | `false` | 顯示 preview |
| `--force` | bool | `false` | Deprecated compatibility flag；目前無額外效果 |

```bash
yfin scrape --check --ticker AAPL --endpoint profile --preview
yfin scrape --preview-json --ticker AAPL --endpoints key-statistics,financials,analysis,profile
yfin scrape --preview-news --ticker TSLA
```

### `twse`

查詢任一 TWSE（臺灣證券交易所）endpoint，輸出原始 JSON envelope。

| 旗標 | 型別 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `--endpoint` | string | `""` | **必填**。TWSE endpoint 名稱 |
| `--date` | string | `""` | 日期（`YYYYMMDD`；`FMSRFK` / `STOCK_DAY_AVG` 用年份） |
| `--stock` | string | `""` | 個股代號（`STOCK_DAY` / `STOCK_DAY_AVG` / `BFIAUU_STOCK` / `FMSRFK` 必填） |
| `--month` | string | `""` | 月份（`YYYYMM`，`BFIMUU` / `FMTQIK` 必填） |
| `--timeout` | duration | `30s` | HTTP timeout |
| `--pretty` | bool | `false` | 將輸出 JSON 縮排美化 |

支援的 23 個 endpoint：`MI_INDEX` / `STOCK_DAY` / `BWIBBU_d` / `MI_INDEX_PLUS` / `MI_INDEX_ODD` / `MI_5MINS` / `TWTB4U` / `MI_MARGN` / `T86` / `MI_QFIIS` / `BFI82U` / `TWT38U` / `TWT43U` / `TWT44U` / `BFIAUU` / `BFIAUU_STOCK` / `BFIMUU` / `BFIAUU_YEAR` / `FMTQIK` / `STOCK_DAY_AVG` / `FMSRFK` / `BFIAMU` / `MI_WEEK`。

```bash
yfin twse --endpoint MI_INDEX --date 20221230
yfin twse --endpoint STOCK_DAY --date 20221230 --stock 2330
yfin twse --endpoint FMTQIK --month 202212
yfin twse --endpoint MI_WEEK --date 20221230 --pretty
```

## 退出碼 (Exit Codes)

定義於 `cmd/exitcodes.go`：

| Code | 常數 | 說明 |
| --- | --- | --- |
| `0` | `ExitSuccess` | 成功 |
| `1` | `ExitGeneral` | 一般錯誤（網路、執行失敗等） |
| `2` | `ExitPaidFeature` | 付費功能未授權（fundamentals） |
| `3` | `ExitConfigError` | 組態錯誤（CLI flag 驗證失敗、YAML 載入失敗） |

## 獨立 binary (Standalone Binary)

`cmd/soak/` 是獨立 binary，**不**是 `yfin` subcommand；以 `go run` 啟動：

```bash
go run ./cmd/soak
```

詳細使用見 [soak-testing.md](soak-testing.md)。

## 參見 (See Also)

- [usage.md](usage.md) — 完整使用範例與整合腳本
- [operations/configuration.md](../operations/configuration.md) — YAML config 結構
- [operations/error-handling.md](../operations/error-handling.md) — 退出碼語義與錯誤處理
- [scrape/cli.md](../scrape/cli.md) — `scrape` 子命令深度指南
- [soak-testing.md](soak-testing.md) — `cmd/soak` 獨立 binary
