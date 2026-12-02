//go:build unit && !windows

package config_test

import (
	"os"
	"testing"

	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/stretchr/testify/require"
)

func TestWriteSettingsOnUnix(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		t.Run("refuses a config file that it cannot read, and the file keeps its bytes", func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root reads a file whatever its mode")
			}
			original := "# settings\nOTHER_TOOL=keep me\n"
			path := writeFile(t, original)
			require.NoError(t, os.Chmod(path, 0o200))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "reading config file "+path)
			require.NoError(t, os.Chmod(path, 0o600))
			require.Equal(t, original, contentOf(t, path))
		})
	})
}
