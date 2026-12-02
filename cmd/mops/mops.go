// mops.go — `yfin mops` downloads MOPS summary reports (t163sb04 損益,
// t163sb05 資產負債, t163sb20 現金流量 彙總) and per-company statement JSON
// (t164sb05 現金流量表) into the raw cache. All transport and cache logic
// lives behind facade.CachedMopsClient.
package mops

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/yfin/facade"
	"github.com/spf13/cobra"
)

const cashFlowReportID = "t164sb05"

type mopsConfig struct {
	reports string
	markets string
	company string
	ticker  string
	from    string
	to      string
	start   string
	end     string
	days    int
	rawDir  string
	refresh bool
	timeout time.Duration
}

var mopsCfg mopsConfig

var mopsCmd = &cobra.Command{
	Use:   "mops",
	Short: "下載 MOPS 財報彙總表與現金流量表到 raw cache (Download MOPS summary & cash flow statements into raw cache)",
	Long: `下載公開資訊觀測站 (MOPS) 財報到 raw cache:
  彙總表 (t163sb04, t163sb05, t163sb20): <raw-dir>/mops/<report>/<market>_<YYYY>Q<n>.json
  現金流量表 (t164sb05):                 <raw-dir>/mops/t164sb05/<companyId>_<YYYY>Q<n>.json

t164sb05 預設從同 market+quarter 的 t163sb20 取得公司清單 (若未快取則先下載),
或以 --company / --ticker 指定公司代號. 時間段支援 --from/--to, --start/--end 或 --days.
已存在的檔案預設略過, 除非加 --refresh.

範例 (Examples):
  yfin mops --from 2021Q1 --to 2026Q3
  yfin mops --report t164sb05 --market sii --from 2021Q1 --company 2330,2801
  yfin mops --report t164sb05 --ticker 2330.TW --start 2024-01-01 --end 2024-12-31
  yfin mops --report t164sb05 --ticker 2330 --days 365`,
	Args: cobra.NoArgs,
	RunE: runMops,
}

// Register attaches the mops command to rootCmd.
func Register(rootCmd *cobra.Command) {
	rootCmd.AddCommand(mopsCmd)
}

func init() {
	mopsCmd.Flags().StringVar(&mopsCfg.reports, "report", "t163sb04,t163sb05,t163sb20", "comma-separated report ids (summary: t163sb04,t163sb05,t163sb20; statement: t164sb05)")
	mopsCmd.Flags().StringVar(&mopsCfg.markets, "market", "sii,otc", "comma-separated MOPS markets (sii=TWSE, otc=TPEx)")
	mopsCmd.Flags().StringVar(&mopsCfg.company, "company", "", "comma-separated company ids for t164sb05 (overrides t163sb20 list)")
	mopsCmd.Flags().StringVar(&mopsCfg.ticker, "ticker", "", "comma-separated ticker(s) for t164sb05 (e.g. 2330 or 2330.TW)")
	mopsCmd.Flags().StringVar(&mopsCfg.from, "from", "", "first quarter, YYYYQn")
	mopsCmd.Flags().StringVar(&mopsCfg.to, "to", "", "last quarter, YYYYQn (default: --from)")
	mopsCmd.Flags().StringVar(&mopsCfg.start, "start", "", "start date (YYYY-MM-DD) or quarter (YYYYQn)")
	mopsCmd.Flags().StringVar(&mopsCfg.end, "end", "", "end date (YYYY-MM-DD) or quarter (YYYYQn) (default: today)")
	mopsCmd.Flags().IntVar(&mopsCfg.days, "days", 0, "lookback days from today (mapped to overlapping quarters)")
	mopsCmd.Flags().StringVar(&mopsCfg.rawDir, "raw-dir", "", "raw cache root (default: <app data dir>/raw)")
	mopsCmd.Flags().BoolVar(&mopsCfg.refresh, "refresh", false, "re-download quarters already cached")
	mopsCmd.Flags().DurationVar(&mopsCfg.timeout, "timeout", 24*time.Hour, "overall timeout")
}

type quarter struct{ year, season int }

func (q quarter) beforeOrEqual(other quarter) bool {
	return q.year < other.year || (q.year == other.year && q.season <= other.season)
}

func (q quarter) String() string {
	return fmt.Sprintf("%04dQ%d", q.year, q.season)
}

func parseQuarter(raw string) (quarter, error) {
	var q quarter
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	if _, err := fmt.Sscanf(trimmed, "%4dQ%1d", &q.year, &q.season); err != nil ||
		len(trimmed) != 6 || q.season < 1 || q.season > 4 {
		return quarter{}, fmt.Errorf("quarter %q must be YYYYQn", raw)
	}
	return q, nil
}

func dateToQuarter(t time.Time) quarter {
	return quarter{year: t.Year(), season: (int(t.Month())-1)/3 + 1}
}

func parseDateOrQuarter(raw string) (quarter, error) {
	trimmed := strings.TrimSpace(raw)
	if q, err := parseQuarter(trimmed); err == nil {
		return q, nil
	}
	d, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return quarter{}, fmt.Errorf("date/quarter %q must be YYYY-MM-DD or YYYYQn", raw)
	}
	return dateToQuarter(d), nil
}

func resolveQuarterRange(cfg mopsConfig, now time.Time) (quarter, quarter, error) {
	hasFrom := strings.TrimSpace(cfg.from) != "" || strings.TrimSpace(cfg.to) != ""
	hasStart := strings.TrimSpace(cfg.start) != "" || strings.TrimSpace(cfg.end) != ""
	hasDays := cfg.days != 0

	modes := 0
	for _, active := range []bool{hasFrom, hasStart, hasDays} {
		if active {
			modes++
		}
	}
	if modes == 0 {
		return quarter{}, quarter{}, errors.New("specify --from, --start, or --days")
	}
	if modes > 1 {
		return quarter{}, quarter{}, errors.New("use only one of --from/--to, --start/--end, or --days")
	}

	var from, to quarter
	var err error
	switch {
	case hasFrom:
		if strings.TrimSpace(cfg.from) == "" {
			return quarter{}, quarter{}, errors.New("--from is required when --to is set")
		}
		if from, err = parseQuarter(cfg.from); err != nil {
			return quarter{}, quarter{}, err
		}
		to = from
		if strings.TrimSpace(cfg.to) != "" {
			if to, err = parseQuarter(cfg.to); err != nil {
				return quarter{}, quarter{}, err
			}
		}
	case hasStart:
		if strings.TrimSpace(cfg.start) == "" {
			return quarter{}, quarter{}, errors.New("--start is required when --end is set")
		}
		if from, err = parseDateOrQuarter(cfg.start); err != nil {
			return quarter{}, quarter{}, err
		}
		to = dateToQuarter(now)
		if strings.TrimSpace(cfg.end) != "" {
			if to, err = parseDateOrQuarter(cfg.end); err != nil {
				return quarter{}, quarter{}, err
			}
		}
	case hasDays:
		if cfg.days < 0 {
			return quarter{}, quarter{}, errors.New("--days must be greater than zero")
		}
		from = dateToQuarter(now.AddDate(0, 0, -cfg.days))
		to = dateToQuarter(now)
	}

	if !from.beforeOrEqual(to) {
		return quarter{}, quarter{}, fmt.Errorf("start quarter %s is after end quarter %s", from, to)
	}
	return from, to, nil
}

func quarterRange(from, to quarter) []quarter {
	var out []quarter
	for q := from; q.beforeOrEqual(to); {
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

func normalizeTickerToCompanyID(raw string) string {
	s := strings.TrimSpace(raw)
	upper := strings.ToUpper(s)
	switch {
	case strings.HasSuffix(upper, ".TWO"):
		return s[:len(s)-4]
	case strings.HasSuffix(upper, ".TW"):
		return s[:len(s)-3]
	default:
		return s
	}
}

func resolveCompanyOverride(companyFlag, tickerFlag string) ([]string, bool, error) {
	hasCompany := strings.TrimSpace(companyFlag) != ""
	hasTicker := strings.TrimSpace(tickerFlag) != ""
	if hasCompany && hasTicker {
		return nil, false, errors.New("--company and --ticker cannot be used together")
	}
	if !hasCompany && !hasTicker {
		return nil, false, nil
	}

	raw := companyFlag
	normalize := func(v string) string { return strings.TrimSpace(v) }
	if hasTicker {
		raw = tickerFlag
		normalize = normalizeTickerToCompanyID
	}

	seen := make(map[string]struct{})
	var ids []string
	for _, item := range splitList(raw) {
		id := normalize(item)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, false, errors.New("no valid company id or ticker provided")
	}
	return ids, true, nil
}

type mopsStoreClient interface {
	FetchSummary(ctx context.Context, report, market string, year, season int, refresh bool) (*facade.MopsSummary, error)
	FetchCashFlow(ctx context.Context, companyID string, year, season int, refresh bool) (*facade.MopsCashFlow, error)
}

var cachedClientProvider = func(rawDir string) (mopsStoreClient, error) {
	return facade.NewCachedMopsClient(rawDir)
}

var nowProvider = func() time.Time {
	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		return time.Now().UTC().Add(8 * time.Hour)
	}
	return time.Now().In(loc)
}

func extractCompanies(summary *facade.MopsSummary) []string {
	if summary == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, table := range summary.Tables {
		for _, row := range table.Rows {
			if len(row) == 0 {
				continue
			}
			id := strings.TrimSpace(row[0])
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func classifyReports(reports []string) (summaryReports []string, hasCashFlow bool, err error) {
	for _, report := range reports {
		if report == cashFlowReportID {
			hasCashFlow = true
			continue
		}
		if _, ok := facade.MopsReports[report]; ok {
			summaryReports = append(summaryReports, report)
			continue
		}
		return nil, false, fmt.Errorf("mops: unknown report %q", report)
	}
	if len(summaryReports) == 0 && !hasCashFlow {
		return nil, false, errors.New("mops: at least one report is required")
	}
	return summaryReports, hasCashFlow, nil
}

func runMops(cmd *cobra.Command, _ []string) error {
	from, to, err := resolveQuarterRange(mopsCfg, nowProvider())
	if err != nil {
		return err
	}
	overrideCompanies, hasOverride, err := resolveCompanyOverride(mopsCfg.company, mopsCfg.ticker)
	if err != nil {
		return err
	}

	reports := splitList(mopsCfg.reports)
	if !cmd.Flags().Changed("report") && hasOverride {
		reports = []string{cashFlowReportID}
	}
	summaryReports, hasCashFlow, err := classifyReports(reports)
	if err != nil {
		return err
	}
	if hasOverride && !hasCashFlow {
		return errors.New("--company/--ticker only applies to t164sb05")
	}

	markets := splitList(mopsCfg.markets)
	if len(markets) == 0 {
		return errors.New("mops: at least one market is required")
	}
	for _, market := range markets {
		if _, ok := facade.MopsMarkets[market]; !ok {
			return fmt.Errorf("mops: unknown market %q (sii or otc)", market)
		}
	}
	for _, q := range []quarter{from, to} {
		if err := facade.ValidateMopsQuarter(q.year, q.season); err != nil {
			return err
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
			for _, report := range summaryReports {
				summary, err := client.FetchSummary(ctx, report, market, q.year, q.season, mopsCfg.refresh)
				path := filepath.Join(rawDir, facade.MopsCachePath(report, market, q.year, q.season))
				switch {
				case errors.Is(err, facade.MopsErrNoData):
					empty++
					fmt.Fprintf(cmd.OutOrStdout(), "no-data %s %s %s\n", report, market, q)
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

		if !hasCashFlow {
			continue
		}
		companies := overrideCompanies
		if !hasOverride {
			companies = companiesForQuarter(ctx, cmd, client, markets, q, &failures)
		}
		fetchCashFlowCompanies(ctx, cmd, client, rawDir, q, companies, mopsCfg.refresh, &written, &empty, &failures)
		if ctx.Err() != nil {
			break
		}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "mops: ok=%d no_data=%d failed=%d\n", written, empty, len(failures))
	return errors.Join(failures...)
}

func companiesForQuarter(
	ctx context.Context,
	cmd *cobra.Command,
	client mopsStoreClient,
	markets []string,
	q quarter,
	failures *[]error,
) []string {
	seen := make(map[string]struct{})
	var companies []string
	for _, market := range markets {
		if ctx.Err() != nil {
			break
		}
		summary, err := client.FetchSummary(ctx, "t163sb20", market, q.year, q.season, false)
		switch {
		case errors.Is(err, facade.MopsErrNoData):
			fmt.Fprintf(cmd.OutOrStdout(), "no-data t163sb20 %s %s\n", market, q)
		case err != nil:
			*failures = append(*failures, err)
			fmt.Fprintf(cmd.ErrOrStderr(), "ERROR: %v\n", err)
		default:
			for _, id := range extractCompanies(summary) {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				companies = append(companies, id)
			}
		}
	}
	return companies
}

func fetchCashFlowCompanies(
	ctx context.Context,
	cmd *cobra.Command,
	client mopsStoreClient,
	rawDir string,
	q quarter,
	companies []string,
	refresh bool,
	written, empty *int,
	failures *[]error,
) {
	for _, companyID := range companies {
		if ctx.Err() != nil {
			*failures = append(*failures, ctx.Err())
			fmt.Fprintf(cmd.ErrOrStderr(), "ERROR: %v\n", ctx.Err())
			return
		}
		cf, err := client.FetchCashFlow(ctx, companyID, q.year, q.season, refresh)
		path := filepath.Join(rawDir, facade.MopsCashFlowCachePath(companyID, q.year, q.season))
		switch {
		case errors.Is(err, facade.MopsErrNoData):
			*empty++
			fmt.Fprintf(cmd.OutOrStdout(), "no-data %s %s %s\n", cashFlowReportID, companyID, q)
		case err != nil:
			*failures = append(*failures, err)
			fmt.Fprintf(cmd.ErrOrStderr(), "ERROR: %v\n", err)
		default:
			*written++
			fmt.Fprintf(cmd.OutOrStdout(), "ok %s rows=%d\n", path, len(cf.ReportList))
		}
	}
}
