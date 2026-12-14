// Package cache wires `yfin cache`: maintenance of the raw cache on disk.
package cache

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	cacheutil "github.com/bizshuk/yfin/utils/cache"
	"github.com/spf13/cobra"
)

type archiveConfig struct {
	rawDir    string
	olderThan string
	dirs      []string
	dryRun    bool
}

var cfg archiveConfig

// now is replaced in tests.
var now = time.Now

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "維護 raw cache (Maintain the raw cache)",
}

var archiveCmd = &cobra.Command{
	Use:   "archive",
	Short: "把超過保存期的 raw JSON 壓成 .json.gz (Gzip raw JSON older than the hot window)",
	Long: `把檔案日期早於 --older-than 的 <name>.json 換成 <name>.json.gz.
檔案日期取檔名的 YYYY-MM-DD 或開頭的 YYYYMMDD, 都沒有時用 mtime.
每檔先寫 .gz.tmp, fsync, 解壓比對內容一致後 rename 成 .gz, 最後才刪 .json.
yfin 讀取時找不到 .json 會讀同名 .json.gz, 所以歸檔對讀取端透明.

範例 (Examples):
  yfin cache archive --raw-dir ~/.config/stock/data/raw --older-than 365d --dir twse --dir tpex
  yfin cache archive --older-than 365d --dir twse/T86 --dry-run`,
	Args: cobra.NoArgs,
	RunE: runArchive,
}

// Register attaches `cache` to rootCmd.
func Register(rootCmd *cobra.Command) {
	rootCmd.AddCommand(cacheCmd)
}

func init() {
	archiveCmd.Flags().StringVar(&cfg.rawDir, "raw-dir", "", "raw cache root (default: <app data dir>/raw)")
	archiveCmd.Flags().StringVar(&cfg.olderThan, "older-than", "365d", "archive files dated before now minus this age (e.g. 365d, 720h)")
	archiveCmd.Flags().StringArrayVar(&cfg.dirs, "dir", nil, "raw-root-relative directory to archive, repeatable (default: whole raw root)")
	archiveCmd.Flags().BoolVar(&cfg.dryRun, "dry-run", false, "only count the files that would be archived")
	cacheCmd.AddCommand(archiveCmd)
}

func runArchive(cmd *cobra.Command, _ []string) error {
	age, err := parseAge(cfg.olderThan)
	if err != nil {
		return err
	}
	rawDir := cfg.rawDir
	if rawDir == "" {
		rawDir = filepath.Join(sdkconfig.GetAppDataDir(), "raw")
	}
	store, err := cacheutil.NewJSONStore(rawDir)
	if err != nil {
		return err
	}
	cutoff := now().Add(-age)
	stats, err := store.Archive(cfg.dirs, cutoff, cfg.dryRun)
	verb := "archived"
	if cfg.dryRun {
		verb = "would archive"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s %d files before %s under %s: %s -> %s\n",
		verb, stats.Files, cutoff.Format("2006-01-02"), store.Root(),
		humanBytes(stats.BytesIn), humanBytes(stats.BytesOut))
	return err
}

// parseAge accepts a day count such as `365d` or any time.ParseDuration value.
func parseAge(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if days, ok := strings.CutSuffix(value, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("cache archive: invalid --older-than %q", value)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	age, err := time.ParseDuration(value)
	if err != nil || age <= 0 {
		return 0, fmt.Errorf("cache archive: invalid --older-than %q", value)
	}
	return age, nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	value, suffix := float64(n), "B"
	for _, next := range []string{"KB", "MB", "GB", "TB"} {
		if value < unit {
			break
		}
		value /= unit
		suffix = next
	}
	return fmt.Sprintf("%.1f%s", value, suffix)
}
