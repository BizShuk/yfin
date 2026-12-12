# yfin — 術語表 (Terminology)

本檔為 `yfin` 領域名詞、狀態字面值與專案縮寫的單一定義來源 (single source of truth)。

## Yahoo 行情與基本面擷取 (Yahoo Market & Fundamentals Data)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| 邊界門面 | Facade | 對 CLI 與外部 Go consumer 暴露的統一操作邊界, 隱藏 `svc/*` 具體型別 | `facade/` |
| 提供者服務 | Service | 封裝單一資料來源 HTTP、decode 與 validation 的內部套件 | `svc/` |
| 核心模型 | Model | 無內部套件依賴的最底層純資料型別與 normalization 邏輯 | `model/` |
| 縮放十進位 | ScaledDecimal | 以整數 `Scaled` 與小數位數 `Scale` (`10^Scale`) 保留精度的金額表示型別 | `model/decimal.go` |
| 市場識別碼 | MIC | 證券交易所識別碼 (Market Identifier Code), 由交易所代碼推導 | `model/security.go` (`InferMIC`) |
| 交易日 | TradingDay | 依 Yahoo exchange timezone 推導的每日 bar 日曆日期 (`YYYY-MM-DD`) | `model/time.go` (`ToTradingDay`) |
| 調整策略 | AdjustmentPolicy | Daily bars 的股價調整方式 (`raw` 原始價或 `split_dividend` 除權息調整) | `config/markets.go`, `cmd/market/pull.go` |
| 執行識別碼 | Run ID | 呼叫端傳入或自動產生的追蹤識別碼, 貫穿單次操作與輸出 metadata | `facade/client.go`, `cmd/global.go` |

## Yahoo 網頁顯式爬蟲 (Yahoo Explicit Web Scraping)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| 顯式爬蟲 | Explicit Scrape | 僅在明確指定 scrape surface 時執行的網頁擷取流程, 不由 API 命令隱式切換 | `svc/scrape/`, `cmd/scrape/` |
| Robots 策略 | RobotsPolicy | 控制 `robots.txt` 檢查行為的組態策略 (`enforce` / `warn` / `ignore`) | `svc/scrape/types.go` |

## TWSE 臺灣證券交易所資料 (TWSE Open Data)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| TWSE 不透明句柄 | TwseClient | `facade` 擁有的不透明 TWSE 操作 handle, 防止呼叫端依賴 `svc/twse` | `facade/twse.go` |
| TWSE 端點註冊表 | TwseRegistry | 記錄 23 個 TWSE endpoint metadata 與參數需求的分派對照表 | `svc/twse/registry.go`, `facade/twse_dispatch.go` |

## MOPS 公開資訊觀測站財報彙總 (MOPS Financial Summaries)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| MOPS 彙總報表 | MopsSummary | 單一市場單季的財報彙總表頁面結構, 含依產業分表的原始欄位與字串列 (單位為仟元) | `model/mops.go` |
| MOPS 用戶端 | MopsClient | 透過 `facade` 抓取與解析 MOPS 彙總頁面的公開句柄 | `facade/mops.go` |
| MOPS 讀穿快取 | CachedMopsClient | 依 `<rawRoot>/mops/<report>/<market>_<YYYY>Q<n>.json` 路徑原子持久化 MOPS 頁面的快取門面 | `facade/mops.go` (`MopsCachePath`) |

## Foundation 批次與持久化快取 (Foundation Batch & Read-Through Cache)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| Foundation 命令 | Foundation Command | `FoundationCommands` 與 `FetchFoundation` 支援的 30 個固定順序 Yahoo 資料表面 | `facade/foundation.go` |
| 原始快取根目錄 | Raw Root | 呼叫端指定並交由 `yfin` 獨家管理持久化快取檔案的根目錄 | `utils/cache/json_store.go`, `facade/raw_cache.go` |
| 讀穿快取 | Read-Through Cache | 命中新鮮快取時直接回傳, 否則呼叫上游並原子寫入的快取門面 | `facade/cached_client.go`, `facade/cached_exchange.go`, `facade/cached_foundation.go`, `facade/mops.go` |
| 刷新層級 | Refresh Tier | 指派給 foundation command 的新鮮度檢查週期 | `utils/cache/refresh.go` (`RefreshMap`) |
| 請求識別 | Request Identity | 由所有可改變回應內容的輸入參數雜湊或組合而成的穩定快取鍵 | `facade/cached_client.go`, `facade/cached_exchange.go` |

## 彈性傳輸、組態與穩定性驗證 (Resilient Transport, Config & Soak Verification)

| 術語 (Term) | 英文 (English) | 定義 (Definition) | 出處 (Source) |
| ----------- | -------------- | ----------------- | ------------- |
| 主機設定檔 | HostProfile | 依 hostname 套用於共享 `http.Client` 的速率限制、body 上限與預設標頭 | `utils/httpx/profile.go`, `facade/client_profile.go` |
| 斷路群組 | Circuit Group | 附加於 context 的邏輯群組名稱, 與 authority 共同隔離同一主機下不同 API 家族的斷路器 | `utils/httpx/circuit_group.go`, `svc/yahoo/circuit_groups.go` |
| 獨立壓測執行器 | Soak Runner | 獨立於 `yfin` CLI 之外的長時間穩定性測試 binary (`cmd/soak`) | `cmd/soak/main.go` |

## 狀態值 (Status Values)

| 狀態 | 字面值 (Literal) | 語意 | 出處 |
| ---- | ---------------- | ---- | ---- |
| 批次成功 | `"success"` | 取得資料並原子寫入 raw cache 成功 | `cmd/dispatch/batch.go` |
| 批次略過 | `"skipped"` | 符合 refresh tier 新鮮度規則, 略過上游請求 | `cmd/dispatch/batch.go` |
| 批次查無資料 | `"not_found"` | 上游回傳 HTTP `404` 或 `422` | `cmd/dispatch/batch.go` |
| 批次失敗 | `"failed"` | 擷取或寫入失敗並記錄 `_failed/*.err` | `cmd/dispatch/batch.go` |
| 斷路器關閉 | `StateClosed` | 允許請求通過並累計滾動視窗失敗率 | `utils/httpx/circuit_breaker.go` |
| 斷路器開啟 | `StateOpen` | 阻斷請求直到 `resetTimeout` 期滿 | `utils/httpx/circuit_breaker.go` |
| 斷路器半開 | `StateHalfOpen` | 僅允許單一探測請求驗證上游恢復 | `utils/httpx/circuit_breaker.go` |
| 嚴格遵守 Robots | `"enforce"` | 被 `robots.txt` 禁止之路徑回傳錯誤不發請求 | `svc/scrape/types.go` (`RobotsEnforce`) |
| 警告放行 Robots | `"warn"` | 被 `robots.txt` 禁止時記錄警告但仍發請求 | `svc/scrape/types.go` (`RobotsWarn`) |
| 忽略 Robots | `"ignore"` | 跳過 `robots.txt` 檢查 (僅測試用途) | `svc/scrape/types.go` (`RobotsIgnore`) |
| 除權息調整 | `"split_dividend"` | 使用分割與股息調整後之歷史價格 | `config/loader.go`, `cmd/market/pull.go` |
| 原始價格 | `"raw"` | 使用未經調整之原始 OHLC 價格 | `config/loader.go`, `cmd/market/pull.go` |
| 壓測自動退避 | `"auto"` | 僅允許 `fundamentals` 失敗時退避至 `financials` scrape | `cmd/soak/main.go`, `cmd/soak/orchestrator.go` |
| 壓測僅 API | `"api-only"` | 壓測只執行 Yahoo JSON API endpoints | `cmd/soak/main.go` |
| 壓測僅爬蟲 | `"scrape-only"` | 壓測只執行 Yahoo web scrape endpoints | `cmd/soak/main.go` |
| 每日刷新 | `"daily"` | 同 UTC 年與年日內快取有效 | `utils/cache/refresh.go` |
| 每週刷新 | `"weekly"` | 7 天內快取有效 | `utils/cache/refresh.go` |
| 每月刷新 | `"monthly"` | 同年同月內快取有效 | `utils/cache/refresh.go` |
| 每季刷新 | `"quarterly"` | 同年同季內快取有效 | `utils/cache/refresh.go` |
| 每年刷新 | `"annually"` | 同年份內快取有效 | `utils/cache/refresh.go` |
| TWSE 成功 | `"OK"` | TWSE JSON envelope 回應成功有資料 | `svc/twse/fetch.go` (`StatOK`) |
| TWSE 無資料 | `"沒有符合條件的資料"` | TWSE 回應無該日/條件資料, 轉為 `ErrNoData` | `svc/twse/fetch.go` (`ErrNoData`) |
| MOPS 無資料 | `"查詢無資料"` | MOPS 尚未公佈該季彙總資料, 轉為 `MopsErrNoData` (`ErrNoData`), 不寫入快取 | `svc/mops/summary.go`, `facade/mops.go` |
| MOPS 上市市場 | `"sii"` | MOPS 市場別代碼 (`TYPEK`), 代表臺灣證券交易所上市公司 | `svc/mops/summary.go` (`Markets`) |
| MOPS 上櫃市場 | `"otc"` | MOPS 市場別代碼 (`TYPEK`), 代表證券櫃檯買賣中心上櫃公司 | `svc/mops/summary.go` (`Markets`) |
| MOPS 損益彙總表 | `"t163sb04"` | 綜合損益表彙總報表代碼 | `svc/mops/summary.go` (`Reports`) |
| MOPS 資產負債彙總表 | `"t163sb05"` | 資產負債表彙總報表代碼 | `svc/mops/summary.go` (`Reports`) |
| MOPS 現金流量彙總表 | `"t163sb20"` | 現金流量表彙總報表代碼 | `svc/mops/summary.go` (`Reports`) |

## 縮寫 (Abbreviations)

| 縮寫 | 全稱 | 說明 |
| ---- | ---- | ---- |
| TWSE | Taiwan Stock Exchange | 臺灣證券交易所開放資料來源 (`svc/twse`) |
| TPEx | Taipei Exchange | 證券櫃檯買賣中心每日盤後資料來源 (`svc/tpex`) |
| MOPS | Market Observation Post System | 臺灣公開資訊觀測站財報彙總來源 (`svc/mops`) |
| MIC | Market Identifier Code | ISO 10383 交易所識別代碼 (`model.InferMIC`) |
| OHLCV | Open, High, Low, Close, Volume | 每日行情柱狀資料欄位集合 (`model.Bar`) |
| FX | Foreign Exchange | 幣別驗證介面, 目前 CLI 不執行跨幣別轉換 (`model.FXConverter`) |
| QPS | Queries Per Second | 單一主機每秒請求數上限 (`utils/httpx`) |
| DTO | Data Transfer Object | 跨層傳輸之純資料結構 (`model/`) |
