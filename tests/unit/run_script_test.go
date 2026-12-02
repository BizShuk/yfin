package unit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunScriptInitializesYFinMetadataDirectories(t *testing.T) {
	configHome := t.TempDir()
	tmpDir := t.TempDir()
	scriptPath := filepath.Join(repositoryRoot(t), "scripts", "run.sh")

	runSetup := func() {
		command := exec.Command(scriptPath)
		command.Env = append(os.Environ(),
			"XDG_CONFIG_HOME="+configHome,
			"YFIN_TMP_DIR="+tmpDir,
		)
		output, err := command.CombinedOutput()
		require.NoErrorf(t, err, "scripts/run.sh failed: %s", output)
	}

	runSetup()

	yfinConfigDir := filepath.Join(configHome, "yfin")
	for _, name := range []string{"data", "logs"} {
		info, statErr := os.Stat(filepath.Join(yfinConfigDir, name))
		require.NoError(t, statErr)
		require.True(t, info.IsDir())
	}
	for _, name := range []string{"settings.json", ".env"} {
		info, statErr := os.Stat(filepath.Join(yfinConfigDir, name))
		require.NoError(t, statErr)
		require.False(t, info.IsDir())
	}

	linkTarget, err := os.Readlink(filepath.Join(tmpDir, "config"))
	require.NoError(t, err)
	require.Equal(t, yfinConfigDir, linkTarget)

	// Re-running must preserve existing user configuration.
	settingsPath := filepath.Join(yfinConfigDir, "settings.json")
	customSettings := []byte("{\"custom\":true}\n")
	require.NoError(t, os.WriteFile(settingsPath, customSettings, 0600))

	runSetup()

	gotSettings, err := os.ReadFile(settingsPath)
	require.NoError(t, err)
	require.Equal(t, customSettings, gotSettings)
}
