// Package centralbank wires `yfin central-bank`: refresh the daily policy
// rate snapshot in the raw cache and print each bank's rate and last change.
package centralbank

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/yfin/facade"
	"github.com/spf13/cobra"
)

type centralBankConfig struct {
	countries string
	rawDir    string
	refresh   bool
	timeout   time.Duration
}

var cfg centralBankConfig

type policyRateStore interface {
	FetchPolicyRates(ctx context.Context, countries []string, refresh bool) (*facade.PolicyRateSnapshot, error)
}

var cachedClientProvider = func(rawDir string) (policyRateStore, error) {
	return facade.NewCachedCentralBankClient(rawDir)
}

var centralBankCmd = &cobra.Command{
	Use:   "central-bank",
	Short: "下載各國央行政策利率與升降息幅度到 raw cache (Cache central bank policy rates and changes)",
	Long: `下載各國央行政策利率 (BIS WS_CBPOL; 台灣為中央銀行重貼現率) 並計算每次變動的 bp,
每天一份快照寫入 <raw-dir>/central-bank/policy-rates/<YYYY-MM-DD>.json (2010-01-01 起).
同一天已存在的快照直接讀取, 除非加 --refresh.

範例 (Examples):
  yfin central-bank
  yfin central-bank --country US,TW,XM --refresh`,
	Args: cobra.NoArgs,
	RunE: run,
}

// Register attaches `central-bank` to rootCmd.
func Register(rootCmd *cobra.Command) {
	rootCmd.AddCommand(centralBankCmd)
}

func init() {
	centralBankCmd.Flags().StringVar(&cfg.countries, "country", "",
		"comma-separated country codes (default: all; "+strings.Join(facade.CentralBankCountries(), ",")+")")
	centralBankCmd.Flags().StringVar(&cfg.rawDir, "raw-dir", "", "raw cache root (default: <app data dir>/raw)")
	centralBankCmd.Flags().BoolVar(&cfg.refresh, "refresh", false, "re-download today's snapshot")
	centralBankCmd.Flags().DurationVar(&cfg.timeout, "timeout", 5*time.Minute, "overall timeout")
}

func run(cmd *cobra.Command, _ []string) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), cfg.timeout)
	defer cancel()
	rawDir := cfg.rawDir
	if rawDir == "" {
		rawDir = filepath.Join(sdkconfig.GetAppDataDir(), "raw")
	}
	client, err := cachedClientProvider(rawDir)
	if err != nil {
		return err
	}
	snapshot, err := client.FetchPolicyRates(ctx, splitCountries(cfg.countries), cfg.refresh)
	if snapshot != nil {
		printSnapshot(cmd.OutOrStdout(), snapshot)
	}
	return err
}

func splitCountries(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func printSnapshot(out io.Writer, snapshot *facade.PolicyRateSnapshot) {
	writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "COUNTRY\tBANK\tRATE\tAS_OF\tLAST_CHANGE\tCHANGE_BP")
	for _, rate := range snapshot.Rates {
		changed, bp := "-", "-"
		if rate.LastChange != nil {
			changed = rate.LastChange.Date
			bp = fmt.Sprintf("%+.1f", rate.LastChange.ChangeBP)
		}
		fmt.Fprintf(writer, "%s\t%s\t%.3f\t%s\t%s\t%s\n",
			rate.Country, rate.CentralBank, rate.Rate, rate.AsOf, changed, bp)
	}
	_ = writer.Flush()
}
