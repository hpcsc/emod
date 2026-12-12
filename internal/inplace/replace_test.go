//go:build unit

package inplace_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hpcsc/emod/internal/inplace"
	"github.com/stretchr/testify/require"
)

func TestReplace(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		t.Run("writes the new text over a file that holds the old text", func(t *testing.T) {
			path := writeFile(t, "emod = 1\n")
			file := openForWrite(t, path)

			err := inplace.Replace(file, "emod = 1\n", "emod = 1\n\nmodel \"Library\" {\n}\n")

			require.NoError(t, err)
			require.Equal(t, "emod = 1\n\nmodel \"Library\" {\n}\n", contentOf(t, path))
		})

		t.Run("cuts the file to a new text that is shorter than the old one", func(t *testing.T) {
			path := writeFile(t, "emod = 1\n\nmodel \"Library\" {\n}\n")
			file := openForWrite(t, path)

			err := inplace.Replace(file, "emod = 1\n\nmodel \"Library\" {\n}\n", "emod = 1\n")

			require.NoError(t, err)
			require.Equal(t, "emod = 1\n", contentOf(t, path))
		})

		cases := []struct {
			name string
			held string
		}{
			{name: "a text of the same length", held: "emod = 2\n"},
			{name: "only the start of the old text", held: "emod"},
			{name: "the old text with a line added at its end", held: "emod = 1\n# an edit\n"},
		}
		for _, tc := range cases {
			t.Run("a file that holds "+tc.name+" returns ErrChanged and keeps its text", func(t *testing.T) {
				path := writeFile(t, tc.held)
				file := openForWrite(t, path)

				err := inplace.Replace(file, "emod = 1\n", "emod = 1\n\nmodel \"Library\" {\n}\n")

				require.ErrorIs(t, err, inplace.ErrChanged)
				require.Equal(t, tc.held, contentOf(t, path))
			})
		}

		t.Run("a file that is open only for reading returns the error of the write and keeps its text", func(t *testing.T) {
			path := writeFile(t, "emod = 1\n")
			file, err := os.Open(path)
			require.NoError(t, err)
			t.Cleanup(func() { file.Close() })

			err = inplace.Replace(file, "emod = 1\n", "emod = 1\n\nmodel \"Library\" {\n}\n")

			require.Error(t, err)
			require.NotErrorIs(t, err, inplace.ErrChanged)
			require.Equal(t, "emod = 1\n", contentOf(t, path))
		})
	})
}

func writeFile(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "model.emod")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))

	return path
}

func openForWrite(t *testing.T, path string) *os.File {
	t.Helper()

	file, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { file.Close() })

	return file
}

func contentOf(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}
