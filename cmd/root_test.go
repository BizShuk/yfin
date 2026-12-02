package cmd

import (
	"path/filepath"
	"testing"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/yfin/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestRootPersistentPreRunEUsesYfinAppNameByDefault(t *testing.T) {
	viper.Reset()
	sdkconfig.SetAppName("")
	prevConfigFile := Global.ConfigFile
	Global.ConfigFile = t.TempDir()
	t.Cleanup(func() {
		Global.ConfigFile = prevConfigFile
		sdkconfig.SetAppName("")
		viper.Reset()
	})

	require.NoError(t, RootCmd.PersistentPreRunE(RootCmd, nil))
	require.Equal(t, "yfin", sdkconfig.GetAppName())

	cfg, err := config.NewLoader("").Load()
	require.NoError(t, err)
	require.Equal(t, "dev", cfg.App.Env)
	require.Equal(t, []string{"1d"}, cfg.Markets.AllowedIntervals)
}

func TestRootPersistentPreRunEPreservesCallerAppName(t *testing.T) {
	viper.Reset()
	sdkconfig.SetAppName("stock")
	prevConfigFile := Global.ConfigFile
	tmpDir := t.TempDir()
	Global.ConfigFile = tmpDir
	t.Cleanup(func() {
		Global.ConfigFile = prevConfigFile
		sdkconfig.SetAppName("")
		viper.Reset()
	})

	require.NoError(t, RootCmd.PersistentPreRunE(RootCmd, nil))
	require.Equal(t, "stock", sdkconfig.GetAppName())
	require.Equal(t, filepath.Clean(tmpDir), filepath.Clean(sdkconfig.GetConfigDir()))
}
