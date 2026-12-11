//go:build unit

package review_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsolation(t *testing.T) {
	t.Run("imports", func(t *testing.T) {
		t.Run("no file of the package outside its tests imports os, io/fs or path/filepath", func(t *testing.T) {
			paths, err := filepath.Glob("*.go")
			require.NoError(t, err)
			files := token.NewFileSet()
			imported := map[string][]string{}
			for _, path := range paths {
				if strings.HasSuffix(path, "_test.go") {
					continue
				}
				file, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
				require.NoError(t, err)
				for _, spec := range file.Imports {
					name, err := strconv.Unquote(spec.Path.Value)
					require.NoError(t, err)
					imported[name] = append(imported[name], path)
				}
			}
			require.Contains(t, imported, "github.com/hpcsc/emod/internal/oracle", "the guard reads no import of the package")

			for _, forbidden := range []string{"os", "io/fs", "path/filepath"} {
				require.NotContains(t, imported, forbidden)
			}
		})
	})
}
