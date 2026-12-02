// admin.go — `config` + `version` cobra subcommands grouped under one
// sub-package because both are admin/maintenance commands (no network I/O).
package admin

import (
	"fmt"

	sdkcmd "github.com/bizshuk/gosdk/v2/cmd"
	"github.com/bizshuk/yfin/cmd"
	"github.com/spf13/cobra"
)

// Register attaches the `config` and `version` subcommands onto rootCmd.
func Register(rootCmd *cobra.Command) {
	rootCmd.AddCommand(sdkcmd.ConfigCmd)
	rootCmd.AddCommand(newVersionCmd())
}

// versionCmd builders + RunE ----------------------------------------------

// newVersionCmd returns the `version` cobra command. Reads cmd.Version /
// cmd.Commit / cmd.Date injected via `-ldflags`.
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "顯示版本資訊 (Print version information)",
		Run: func(c *cobra.Command, args []string) {
			fmt.Printf("yfin %s (commit %s, built %s)\n", cmd.Version, cmd.Commit, cmd.Date)
		},
	}
}
