//go:build unit && !windows

package config_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/stretchr/testify/require"
)

func TestWriteSettingsOnUnix(t *testing.T) {
	t.Run("mode", func(t *testing.T) {
		cases := []struct {
			name  string
			umask int
			mode  os.FileMode
		}{
			{name: "a file that it creates under the umask 077", umask: 0o077},
			{name: "a file that it creates under the umask 000", umask: 0o000},
			{name: "a file with mode 0644 under the umask 077", umask: 0o077, mode: 0o644},
			{name: "a file with mode 0644 under the umask 000", umask: 0o000, mode: 0o644},
			{name: "a file with mode 0666 under the umask 000", umask: 0o000, mode: 0o666},
		}

		for _, tc := range cases {
			t.Run("gives "+tc.name+" mode 0600", func(t *testing.T) {
				path := missingFile(t)
				if tc.mode != 0 {
					path = writeFile(t, "EMOD_AI_MODEL=old-model\n")
					require.NoError(t, os.Chmod(path, tc.mode))
				}
				withUmask(t, tc.umask)

				err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

				require.NoError(t, err)
				require.Equal(t, os.FileMode(0o600), modeOf(t, path))
				require.Equal(t, "EMOD_AI_MODEL=new-model\n", contentOf(t, path))
			})
		}

		t.Run("creates each missing folder of the path owner-only", func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".config", "emod", "config")
			withUmask(t, 0o000)

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, os.FileMode(0o700), modeOf(t, filepath.Join(home, ".config")))
			require.Equal(t, os.FileMode(0o700), modeOf(t, filepath.Join(home, ".config", "emod")))
			require.Equal(t, "EMOD_AI_MODEL=new-model\n", contentOf(t, path))
		})
	})

	t.Run("read", func(t *testing.T) {
		t.Run("refuses a config file that it cannot read, and the file keeps its bytes", func(t *testing.T) {
			skipAsRoot(t)
			original := "# settings\nOTHER_TOOL=keep me\n"
			path := writeFile(t, original)
			require.NoError(t, os.Chmod(path, 0o200))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "reading config file "+path)
			require.NoError(t, os.Chmod(path, 0o600))
			require.Equal(t, original, contentOf(t, path))
		})
	})

	t.Run("write", func(t *testing.T) {
		t.Run("refuses a config file that its owner cannot write, and the file keeps its bytes and its mode", func(t *testing.T) {
			skipAsRoot(t)
			original := "# settings\nEMOD_AI_MODEL=old-model\n"
			path := writeFile(t, original)
			require.NoError(t, os.Chmod(path, 0o400))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "writing config file "+path)
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, os.FileMode(0o400), modeOf(t, path))
		})

		t.Run("keeps the bytes of the file and leaves no working file beside it when the write of the working file fails part way", func(t *testing.T) {
			original := "# settings\nEMOD_AI_MODEL=old-model\n"
			path := writeFile(t, original)

			answer := startLimitedWrite(t, path)

			require.Contains(t, answer, "writing config file "+path)
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, []string{filepath.Base(path)}, namesIn(t, filepath.Dir(path)))
		})

		t.Run("refuses a path whose folder it cannot create, and creates no file", func(t *testing.T) {
			skipAsRoot(t)
			home := t.TempDir()
			require.NoError(t, os.Chmod(home, 0o500))
			t.Cleanup(func() { os.Chmod(home, 0o700) })
			path := filepath.Join(home, "emod", "config")

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "writing config file "+path)
			require.NoDirExists(t, filepath.Dir(path))
		})

		t.Run("refuses a folder that does not let it add the working file, and the file keeps its bytes", func(t *testing.T) {
			skipAsRoot(t)
			original := "# settings\nEMOD_AI_MODEL=old-model\n"
			path := writeFile(t, original)
			require.NoError(t, os.Chmod(filepath.Dir(path), 0o500))
			t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0o700) })

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "writing config file "+path)
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, []string{filepath.Base(path)}, namesIn(t, filepath.Dir(path)))
		})
	})
}

const limitedWriteVariable = "EMOD_TEST_LIMITED_WRITE"

// The file size limit applies to the whole process, and go test then cannot
// write its own test log, so the limited write runs in a second process.
func TestMain(m *testing.M) {
	if path := os.Getenv(limitedWriteVariable); path != "" {
		fmt.Print(limitedWrite(path))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A write past the limit fails with EFBIG part way through, because the Go
// runtime ignores the SIGXFSZ that the kernel sends.
func limitedWrite(path string) error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		return err
	}
	limit.Cur = 8
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		return err
	}
	return config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})
}

func startLimitedWrite(t *testing.T, path string) string {
	t.Helper()
	write := exec.Command(os.Args[0])
	write.Env = append(os.Environ(), limitedWriteVariable+"="+path)
	answer, err := write.Output()
	require.NoError(t, err)
	return string(answer)
}

func withUmask(t *testing.T, umask int) {
	t.Helper()
	previous := syscall.Umask(umask)
	t.Cleanup(func() { syscall.Umask(previous) })
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	return info.Mode().Perm()
}

func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads and writes a file whatever its mode")
	}
}
