package admin

import (
	"testing"

	_ "github.com/bizshuk/yfin/config/example"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestRegisterMountsSDKConfigAndVersion(t *testing.T) {
	root := &cobra.Command{Use: "yfin"}
	Register(root)

	cfgCmd, _, err := root.Find([]string{"config"})
	require.NoError(t, err)
	require.Equal(t, "config", cfgCmd.Use)

	defaultCmd, _, err := root.Find([]string{"config", "default"})
	require.NoError(t, err)
	require.Equal(t, "default", defaultCmd.Use)

	verCmd, _, err := root.Find([]string{"version"})
	require.NoError(t, err)
	require.Equal(t, "version", verCmd.Use)
}
