// mops.go — `yfin mops` downloads MOPS summary reports (t163sb04 損益,
// t163sb05 資產負債, t163sb20 現金流量 彙總) into the raw cache, one JSON
// file per (report, market, quarter). All transport and cache logic lives
// behind facade.CachedMopsClient.
package mops

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	sdkconfig "github.com/bizshuk/gosdk/config"
	"github.com/bizshuk/yfin/facade"
	"github.com/spf13/cobra"
)

type mopsConfig struct {
	reports string
	markets string
	from    string
	to      string
	rawDir  string
	refresh bool
	timeout time.Duration
}

var mopsCfg mopsConfig

var mopsCmd = &cobra.Command{
	Use:   "mops",
	Short: "下載 MOPS 財報彙總表到 raw cache (Download MOPS summary statements into the raw cache)",
	Long: `下載公開資訊觀測站 (MOPS) 的財報彙總表, 每個 (report, market, quarter) 寫成一個 raw JSON:
  <raw-dir>/mops/<report>/<market>_<YYYY>Q<n>.json
已存在的檔案直接略過, 除非加 --refresh. IFRS 彙總表從 2013Q1 起.

範例 (Examples):
  yfin mops --from 2021Q1 --to 2026Q3
  yfin mops --report t163sb20 --market sii --from 2026Q3 --refresh`,
	Args: cobra.NoArgs,
	RunE: runMops,
}

// Register attaches the mops command to rootCmd.
func Register(rootCmd *cobra.Command) {
	rootCmd.AddCommand(mopsCmd)
}

func init() {
	mopsCmd.Flags().StringVar(&mopsCfg.reports, "report", "t163sb04,t163sb05,t163sb20", "comma-separated report ids")
	mopsCmd.Flags().StringVar(&mopsCfg.markets, "market", "sii,otc", "comma-separated MOPS markets (sii=TWSE, otc=TPEx)")
	mopsCmd.Flags().StringVar(&mopsCfg.from, "from", "", "first quarter, YYYYQn")
	mopsCmd.Flags().StringVar(&mopsCfg.to, "to", "", "last quarter, YYYYQn (default: --from)")
	mopsCmd.Flags().StringVar(&mopsCfg.rawDir, "raw-dir", "", "raw cache root (default: <app data dir>/raw)")
	mopsCmd.Flags().BoolVar(&mopsCfg.refresh, "refresh", false, "re-download quarters already cached")
	mopsCmd.Flags().DurationVar(&mopsCfg.timeout, "timeout", 24*time.Hour, "overall timeout (MOPS serves ~1 page per minute)")
	_ = mopsCmd.MarkFlagRequired("from")
}

type quarter struct{ year, season int }

func parseQuarter(raw string) (quarter, error) {
	var q quarter
	if _, err := fmt.Sscanf(strings.ToUpper(strings.TrimSpace(raw)), "%4dQ%1d", &q.year, &q.season); err != nil ||
		q.season < 1 || q.season > 4 {
		return quarter{}, fmt.Errorf("quarter %q must be YYYYQn", raw)
	}
	return q, nil
}

func quarterRange(from, to quarter) []quarter {
	var out []quarter
	for q := from; q.year < to.year || (q.year == to.year && q.season <= to.season); {
		out = append(out, q)
		if q.season++; q.season > 4 {
			q = quarter{year: q.year + 1, season: 1}
		}
	}
	return out
}

func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

var cachedClientProvider = facade.NewCachedMopsClient

func runMops(cmd *cobra.Command, _ []string) error {
	from, err := parseQuarter(mopsCfg.from)
	if err != nil {
		return err
	}
	to := from
	if mopsCfg.to != "" {
		if to, err = parseQuarter(mopsCfg.to); err != nil {
			return err
		}
	}
	reports, markets := splitList(mopsCfg.reports), splitList(mopsCfg.markets)
	for _, report := range reports {
		for _, market := range markets {
			if err := facade.ValidateMopsRequest(report, market, from.year, from.season); err != nil {
				return err
			}
		}
	}
	rawDir := mopsCfg.rawDir
	if rawDir == "" {
		rawDir = filepath.Join(sdkconfig.GetAppDataDir(), "raw")
	}
	client, err := cachedClientProvider(rawDir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), mopsCfg.timeout)
	defer cancel()

	var failures []error
	written, empty := 0, 0
	for _, q := range quarterRange(from, to) {
		for _, market := range markets {
			for _, report := range reports {
				summary, err := client.FetchSummary(ctx, report, market, q.year, q.season, mopsCfg.refresh)
				path := filepath.Join(rawDir, facade.MopsCachePath(report, market, q.year, q.season))
				switch {
				case errors.Is(err, facade.MopsErrNoData):
					empty++
					fmt.Fprintf(cmd.OutOrStdout(), "no-data %s %s %dQ%d\n", report, market, q.year, q.season)
				case err != nil:
					failures = append(failures, err)
					fmt.Fprintf(cmd.ErrOrStderr(), "ERROR: %v\n", err)
				default:
					written++
					rows := 0
					for _, table := range summary.Tables {
						rows += len(table.Rows)
					}
					fmt.Fprintf(cmd.OutOrStdout(), "ok %s rows=%d\n", path, rows)
				}
			}
		}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "mops: ok=%d no_data=%d failed=%d\n", written, empty, len(failures))
	return errors.Join(failures...)
}
