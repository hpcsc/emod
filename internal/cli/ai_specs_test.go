//go:build unit

package cli_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const workedExampleAnswer = `{"specs": [
  {
    "gap": 1,
    "name": "refuses a copy already on loan",
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"rejected": "OneLoanPerCopy"}
  },
  {
    "gap": 2,
    "name": "refuses a sixth copy to one member",
    "given": [
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}
    ],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006", "dueOn": "2026-12-04"}},
    "then": {"rejected": "FiveLoansPerMember"}
  }
]}`

func withAnthropicGateway(t *testing.T, answers ...string) *apiGateway {
	t.Helper()

	withoutAISettings(t)
	gateway := newAPIGateway(t, answers...)
	t.Setenv("EMOD_AI_API_KEY", "test-api-key")
	t.Setenv("EMOD_AI_ENDPOINT", gateway.server.URL)

	return gateway
}

func renamed(t *testing.T, source, old, new string) string {
	t.Helper()

	require.Contains(t, source, old)
	return strings.Replace(source, old, new, 1)
}

func TestAISpecs(t *testing.T) {
	configured := config.Config{Provider: "anthropic", Model: "claude-opus-4-8", CheapModel: "claude-haiku-4-5", Effort: llm.EffortMedium, APIKey: "test-api-key", APIKeySource: "EMOD_AI_API_KEY"}

	t.Run("not configured", func(t *testing.T) {
		t.Run("prints the setup steps of emod ai, succeeds and connects to no model", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			connected := false
			connect := func(context.Context, config.Config) (llm.Model, error) {
				connected = true
				return llm.NewFake(), nil
			}

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(config.Config{}, config.ErrNotConfigured), connect))
			})

			require.Contains(t, output, "AI is not configured, so emod runs without it.\n")
			require.Contains(t, output, "To turn it on, set EMOD_AI_API_KEY")
			require.False(t, connected)
		})

		t.Run("emod ai specs with no AI setting prints the setup steps even for a file that does not parse", func(t *testing.T) {
			withoutAISettings(t)
			path := writeTemp(t, "broken.emod", test.Unparseable)

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			require.Contains(t, output, "AI is not configured, so emod runs without it.\n")
		})
	})

	t.Run("file", func(t *testing.T) {
		t.Run("a missing file argument exits 1, names the command and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t)

			var err error
			stderr := captureStderr(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs")
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, "ai specs requires exactly one file argument")
			require.Empty(t, gateway.bodies)
		})

		t.Run("a file that does not exist exits 1 with the read error and sends no request", func(t *testing.T) {
			model := llm.NewFake()
			missing := filepath.Join(t.TempDir(), "missing.emod")

			err := cli.RunAISpecs(context.Background(), missing, nil, 3, configLoader(configured, nil), connectTo(model))

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, lintErr.Message, "reading "+missing)
			require.Empty(t, model.Requests())
		})

		t.Run("a file that does not parse exits 1 with its parse diagnostics and sends no request", func(t *testing.T) {
			path := writeTemp(t, "broken.emod", test.Unparseable)
			model := llm.NewFake()

			err := cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model))

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			_, diagnostics := oracle.Parse(test.Unparseable, path)
			require.NotEmpty(t, diagnostics)
			var lines []string
			for _, diagnostic := range diagnostics {
				lines = append(lines, diagnostic.String())
			}
			require.Equal(t, strings.Join(lines, "\n"), lintErr.Message)
			require.Empty(t, model.Requests())
		})
	})

	t.Run("slices", func(t *testing.T) {
		t.Run("emod ai specs with an unknown --slice exits 1 and names the slice on stderr", func(t *testing.T) {
			gateway := withAnthropicGateway(t)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			stderr := captureStderr(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", path, "--slice", "Return a Copy")
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, `"Return a Copy"`)
			require.Empty(t, gateway.bodies)
		})

		t.Run("a model with no rejection gap prints one line that says so, succeeds and sends no request", func(t *testing.T) {
			path := writeTemp(t, "billing.emod", test.BillingPayments)
			model := llm.NewFake()

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, "No slice of "+path+" has a rejection gap, so emod makes no model call.\n", output)
			require.Empty(t, model.Requests())
		})

		t.Run("--slice with a slice that has no gap prints one line that says so, succeeds and sends no request", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake()

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, []string{"Reserve a Copy"}, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, "No slice that --slice names has a rejection gap, so emod makes no model call.\n", output)
			require.Empty(t, model.Requests())
		})

		t.Run("emod ai specs passes a --slice name that holds a comma as one name", func(t *testing.T) {
			gateway := withAnthropicGateway(t)
			path := writeTemp(t, "library.emod", renamed(t, test.SpecGapLibraryLending, `slice "Reserve a Copy"`, `slice "Reserve a Copy, Again"`))

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--slice", "Reserve a Copy, Again"))
			})

			require.Equal(t, "No slice that --slice names has a rejection gap, so emod makes no model call.\n", output)
			require.Empty(t, gateway.bodies)
		})
	})

	t.Run("attempts", func(t *testing.T) {
		t.Run("emod ai specs with --attempts 0 exits 1, names the flag and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			stderr := captureStderr(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", path, "--attempts", "0")
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, "--attempts must be at least 1, got 0")
			require.Empty(t, gateway.bodies)
		})

		t.Run("--attempts 1 asks the model for the slice with gaps", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(model)))
			})

			require.Len(t, model.Requests(), 1)
		})
	})

	t.Run("connection", func(t *testing.T) {
		t.Run("returns the error of a connection that fails", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			unreachable := errors.New("the provider is unreachable")
			connect := func(context.Context, config.Config) (llm.Model, error) { return nil, unreachable }

			err := cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect)

			require.ErrorIs(t, err, unreachable)
		})
	})

	t.Run("effort", func(t *testing.T) {
		t.Run("emod ai specs with an --effort that is not a level exits 1, names the effort and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			stderr := captureStderr(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", path, "--effort", "highest")
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, `EMOD_AI_EFFORT has an invalid value "highest"`)
			require.Empty(t, gateway.bodies)
		})
	})

	t.Run("help", func(t *testing.T) {
		t.Run("emod ai specs --help lists --slice, --attempts with its default and --effort", func(t *testing.T) {
			var err error
			stdout := captureStdout(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", "--help")
			})

			require.NoError(t, err)
			require.Regexp(t, `(?m)^[ \t]+emod ai specs \[options\] <file>$`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--slice string \[ --slice string \][ \t]+Suggest specs only for this slice`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--attempts int[ \t]+The most attempts for each slice \(default: 3\)$`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--effort string[ \t]+Effort level of the calls: .*wins over --ai-effort`, stdout)
		})

		t.Run("emod ai --help lists specs as a command of ai", func(t *testing.T) {
			var err error
			stdout := captureStdout(t, func() {
				err = runCommandLine(t, "emod", "ai", "--help")
			})

			require.NoError(t, err)
			require.Regexp(t, `(?m)^\s+specs\s+Suggest the rejection specs`, stdout)
		})
	})
}
