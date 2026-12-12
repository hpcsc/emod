//go:build unit && !windows

package cli_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

func TestAISpecsOnUnix(t *testing.T) {
	t.Run("apply", func(t *testing.T) {
		t.Run("--apply under a file size limit that stops the write at its first byte returns an error that names the path, and the file keeps its bytes", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := startLimitedApply(t, path)

			require.Contains(t, output, "\nerror: writing "+path+": file too large")
			require.Equal(t, test.SpecGapLibraryLending, readFile(t, path))
		})
	})
}

const limitedApplyVariable = "EMOD_TEST_LIMITED_APPLY"

// The file size limit applies to the whole process, and go test then cannot
// write its own test log, so the limited write runs in a second process.
func TestMain(m *testing.M) {
	if path := os.Getenv(limitedApplyVariable); path != "" {
		fmt.Printf("\nerror: %v", limitedApply(path))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A write past the limit fails with EFBIG, because the Go runtime ignores the
// SIGXFSZ that the kernel sends.
func limitedApply(path string) error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		return err
	}
	limit.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		return err
	}

	configured := config.Config{Provider: "anthropic", Model: "claude-opus-4-8", CheapModel: "claude-haiku-4-5", Effort: llm.EffortMedium, APIKey: "test-api-key", APIKeySource: "EMOD_AI_API_KEY"}
	model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))
	return cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true))
}

func startLimitedApply(t *testing.T, path string) string {
	t.Helper()

	apply := exec.Command(os.Args[0])
	apply.Env = append(os.Environ(), limitedApplyVariable+"="+path)
	output, err := apply.Output()
	require.NoError(t, err)

	return string(output)
}
