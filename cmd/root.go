// root.go — cobra 根命令 + `Execute()` 入口點 + 共享 CLI 狀態。
// Subcommand 註冊由 `main.go`（composition root）依序呼叫每個 sub-package
// 的 `Register(RootCmd)` 完成，避免 cmd ↔ sub-package 之間的 import cycle。
//
// 各 sub-package 與職責對應：
// - cmd/admin       → config + version
// - cmd/dispatch    → batch (shared foundation manifest dispatch)
// - cmd/fundamentals → fundamentals + comprehensive-stats + comprehensive-profile
// - cmd/market      → pull + quote + 本地 JSON 匯出
// - cmd/scrape      → scrape + scrape DTO formatters
// - cmd/twse        → twse
package cmd

import (
	"fmt"
	"os"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/gosdk/v2/metric"
	"github.com/bizshuk/yfin/config/example"
	"github.com/spf13/cobra"
)

// RootCmd is the exported cobra root command. Sub-packages register onto it
// from main.go's composition path. Exporting it (rather than keeping a
// package-private rootCmd) lets `cmd/market` and friends register subcommands
// without `cmd/` itself needing to import those packages — avoiding an
// import cycle.
var RootCmd = &cobra.Command{
	Use:   "yfin",
	Short: "擷取 Yahoo Finance 資料 (Yahoo Finance data fetcher)",
	Long: `yfin 是擷取 Yahoo Finance 資料的命令列工具 (yfin is a command-line tool for fetching Yahoo Finance data)：
- 每日 bars（調整後 / 原始）— 僅限 daily 區間 (Daily bars, adjusted/raw — daily-only scope)
- 即時 quote 快照 (Snapshot quotes)
- fundamentals（需付費訂閱）(Fundamentals — requires paid subscription)

支援同幣別驗證與本地匯出（JSON）；不執行跨幣別 FX 轉換。
(The tool validates matching currencies and exports local JSON; cross-currency FX conversion is not available.)`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// gosdk bootstrap: preserve caller service's app name if already set
		// (so library consumers keep ~/.config/<caller>), and default to
		// "yfin" when running the standalone yfin CLI.
		appName := sdkconfig.GetAppName()
		if appName == "" {
			appName = "yfin"
		}
		opts := []sdkconfig.ConfigOption{
			sdkconfig.WithAppName(appName),
			sdkconfig.WithDefaultValue(string(example.Settings)),
		}
		if Global.ConfigFile != "" {
			if info, err := os.Stat(Global.ConfigFile); err == nil && info.IsDir() {
				opts = append(opts, sdkconfig.WithConfigDir(Global.ConfigFile))
			}
		}
		sdkconfig.Default(opts...)
		if Global.Concurrency < 0 {
			return fmt.Errorf("--concurrency must be >= 0")
		}
		if flag := cmd.Flag("log-level"); flag != nil && flag.Changed {
			if err := configureDefaultLogger(ResolveLogLevel(cmd, "")); err != nil {
				return err
			}
		}
		return nil
	},
}

// Execute runs the root cobra command. gosdk/metric's hook emits a
// command_line_trigger metric for every subcommand execution, then chains
// RootCmd's PersistentPreRunE.
func Execute() error {
	metric.CobraCMDHook(RootCmd)
	return RootCmd.Execute()
}
