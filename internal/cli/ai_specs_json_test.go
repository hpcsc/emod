//go:build unit

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

func requireOneDocument(t *testing.T, stdout string) map[string]any {
	t.Helper()

	require.True(t, strings.HasPrefix(stdout, "{") && strings.HasSuffix(stdout, "}\n"), "stdout must hold one JSON object and a line break, and nothing else:\n%s", stdout)
	require.True(t, json.Valid([]byte(stdout)), "stdout must hold one JSON value and nothing else:\n%s", stdout)
	var document map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &document))

	return document
}

func keysOf(t *testing.T, raw []byte) []string {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(raw))
	open, err := decoder.Token()
	require.NoError(t, err)
	require.Equal(t, json.Delim('{'), open)
	var keys []string
	for decoder.More() {
		key, err := decoder.Token()
		require.NoError(t, err)
		name, ok := key.(string)
		require.True(t, ok, "a key must be a string, got %v", key)
		keys = append(keys, name)
		var value json.RawMessage
		require.NoError(t, decoder.Decode(&value))
	}

	return keys
}

func sliceResultsOf(t *testing.T, stdout string) []json.RawMessage {
	t.Helper()

	var document struct {
		Slices []json.RawMessage `json:"slices"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &document))

	return document.Slices
}

func only(t *testing.T, value any, keys ...string) map[string]any {
	t.Helper()

	record, ok := value.(map[string]any)
	require.True(t, ok, "%v must be a JSON object", value)
	picked := make(map[string]any)
	for _, key := range keys {
		if kept, found := record[key]; found {
			picked[key] = kept
		}
	}

	return picked
}

func listOf(t *testing.T, value any) []any {
	t.Helper()

	list, ok := value.([]any)
	require.True(t, ok, "%v must be a JSON list", value)

	return list
}

func tokens(input, output float64) map[string]any {
	return map[string]any{"input_tokens": input, "output_tokens": output}
}

func billingWithNoGap(t *testing.T) string {
	t.Helper()

	return replaced(t, test.BillingPayments, "      FLOW\n    }\n", `      FLOW

      spec "takes a payment" {
        when = TakePayment
        then = [PaymentTaken]
      }
    }
`)
}

func jsonSubsection(t *testing.T) string {
	t.Helper()

	return docSection(t, readFile(t, "../../site/content/docs/ai.md"), "### Read the suggestions as JSON", "## Set up AI in the desktop app")
}

func testAISpecsJSON(t *testing.T) {
	configured := config.Config{Provider: "anthropic", Model: "claude-opus-4-8", CheapModel: "claude-haiku-4-5", Effort: llm.EffortMedium, APIKey: "test-api-key", APIKeySource: "EMOD_AI_API_KEY"}
	asJSON := cli.WithFormat("json")

	t.Run("format", func(t *testing.T) {
		t.Run("emod ai specs --format yaml exits 1 with the message of the other commands that take --format on stderr, prints nothing on stdout and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			var stdout string
			stderr := captureStderr(t, func() {
				stdout = captureStdout(t, func() {
					err = runCommandLine(t, "emod", "ai", "specs", path, "--format", "yaml")
				})
			})

			requireExitCode(t, 1, err)
			require.Equal(t, "unsupported format \"yaml\"; supported formats: text, json\n", stderr)
			require.Empty(t, stdout)
			require.Empty(t, gateway.bodies)
		})

		t.Run("emod ai specs --format yaml with no AI configured exits 1 and prints neither the setup steps nor a document", func(t *testing.T) {
			withoutAISettings(t)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			var stdout string
			stderr := captureStderr(t, func() {
				stdout = captureStdout(t, func() {
					err = runCommandLine(t, "emod", "ai", "specs", path, "--format", "yaml")
				})
			})

			requireExitCode(t, 1, err)
			require.Equal(t, "unsupported format \"yaml\"; supported formats: text, json\n", stderr)
			require.Empty(t, stdout)
		})

		t.Run("a format other than text or json returns ErrUnsupportedFormat, prints nothing and connects to no model", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			connected := false
			connect := func(context.Context, config.Config) (llm.Model, error) {
				connected = true
				return llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5)), nil
			}

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect, cli.WithFormat("yaml"))
			})

			require.ErrorIs(t, err, cli.ErrUnsupportedFormat)
			require.Empty(t, stdout)
			require.False(t, connected)
		})

		t.Run("--format text prints the lines that a run with no --format prints", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			answers := func() *llm.Fake {
				return llm.NewFake(usedAnswer(firstGapOnlyAnswer, 1000, 200), usedAnswer(workedExampleAnswer, 500, 100))
			}

			plain := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(answers())))
			})
			text := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(answers()), cli.WithFormat("text")))
			})

			require.Contains(t, plain, `slice "Borrow a Copy": 3 gaps`)
			require.Equal(t, plain, text)
		})
	})

	t.Run("not configured", func(t *testing.T) {
		t.Run("prints a document with configured false and the setup steps that emod ai prints, succeeds and connects to no model", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			notConfigured := configLoader(config.Config{}, config.ErrNotConfigured)
			connected := false
			connect := func(context.Context, config.Config) (llm.Model, error) {
				connected = true
				return llm.NewFake(), nil
			}
			setup := captureStdout(t, func() {
				require.NoError(t, cli.RunAI(context.Background(), notConfigured, connect))
			})

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, notConfigured, connect, asJSON))
			})

			require.Equal(t, map[string]any{"configured": false, "setup": strings.TrimSuffix(setup, "\n")}, requireOneDocument(t, stdout))
			require.Equal(t, []string{"configured", "setup"}, keysOf(t, []byte(stdout)))
			require.False(t, connected)
		})

		t.Run("emod ai specs --format json with no AI setting prints the setup document also for a file that does not parse", func(t *testing.T) {
			withoutAISettings(t)
			path := writeTemp(t, "broken.emod", test.Unparseable)

			stdout := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--format", "json"))
			})

			document := requireOneDocument(t, stdout)
			require.Equal(t, []string{"configured", "setup"}, keysOf(t, []byte(stdout)))
			require.Equal(t, false, document["configured"])
			require.Contains(t, document["setup"], "AI is not configured, so emod runs without it.\nTo turn it on, set EMOD_AI_API_KEY")
		})
	})

	t.Run("document", func(t *testing.T) {
		t.Run("the answer of the worked example prints one document with configured, the slice Borrow a Copy, the source with the three specs, their diff and the tokens, and succeeds", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON)
			})

			require.NoError(t, err)
			document := requireOneDocument(t, stdout)
			require.Equal(t, []string{"configured", "slices", "source", "diff", "usage"}, keysOf(t, []byte(stdout)))
			require.Equal(t, true, document["configured"])
			slices := listOf(t, document["slices"])
			require.Len(t, slices, 1)
			require.Equal(t, map[string]any{"name": "Borrow a Copy", "converged": true, "attempts": float64(1), "usage": tokens(500, 100)},
				only(t, slices[0], "name", "converged", "attempts", "usage"))
			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), document["source"])
			diff, ok := document["diff"].(string)
			require.True(t, ok)
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(diff, "+"))
			require.Empty(t, linesWithPrefix(diff, "-"))
			require.Equal(t, tokens(500, 100), document["usage"])
			require.Contains(t, stdout, `flow = <<-FLOW`, "stdout must hold the heredocs of source as the file writes them")
		})

		t.Run("a model with gaps in two slices prints a slice result for each, in the order of the text output, and the tokens of both calls", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100), usedAnswer(reserveACopyAnswer, 40, 9))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			document := requireOneDocument(t, stdout)
			slices := listOf(t, document["slices"])
			require.Len(t, slices, 2)
			require.Equal(t, []map[string]any{
				{"name": "Borrow a Copy", "converged": true, "attempts": float64(1), "usage": tokens(500, 100)},
				{"name": "Reserve a Copy", "converged": true, "attempts": float64(1), "usage": tokens(40, 9)},
			}, []map[string]any{
				only(t, slices[0], "name", "converged", "attempts", "usage"),
				only(t, slices[1], "name", "converged", "attempts", "usage"),
			})
			require.Equal(t, tokens(540, 109), document["usage"])
		})

		t.Run("a document that emod cannot write to stdout stops the run with the error of the write", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))
			readOnly, err := os.Open(writeTemp(t, "stdout", ""))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, readOnly.Close()) })
			stdout := os.Stdout
			os.Stdout = readOnly
			defer func() { os.Stdout = stdout }()

			err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON)

			var pathErr *fs.PathError
			require.ErrorAs(t, err, &pathErr)
			require.Equal(t, "write", pathErr.Op)
		})

		t.Run("a slice result holds its keys in the order of the fields of the result of a slice", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			slices := sliceResultsOf(t, stdout)
			require.Len(t, slices, 1)
			require.Equal(t, []string{"name", "converged", "attempts", "usage"}, keysOf(t, slices[0]))
		})

		t.Run("a model of the openai provider puts the notice of the tested tier that emod ai prints into notice, after configured", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			openAI := config.Config{Provider: "openai", Model: "gpt-test", CheapModel: "gpt-test", Effort: llm.EffortMedium}

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(openAI, nil), connectTo(llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))), asJSON))
			})

			document := requireOneDocument(t, stdout)
			require.Equal(t, []string{"configured", "notice", "slices", "source", "diff", "usage"}, keysOf(t, []byte(stdout)))
			notice, ok := document["notice"].(string)
			require.True(t, ok)
			require.True(t, strings.HasPrefix(notice, "Notice: emod tests its AI features on Claude through the anthropic provider."), notice)
		})

		t.Run("a model with no gap prints a document with no slice, no source, no diff and no token, succeeds and sends no request", func(t *testing.T) {
			path := writeTemp(t, "billing.emod", billingWithNoGap(t))
			model := llm.NewFake()

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			require.Equal(t, map[string]any{
				"configured": true,
				"slices":     []any{},
				"source":     "",
				"diff":       "",
				"usage":      tokens(0, 0),
			}, requireOneDocument(t, stdout))
			require.Empty(t, model.Requests())
		})
	})

	t.Run("help", func(t *testing.T) {
		t.Run("emod ai specs --help lists --format with its default text", func(t *testing.T) {
			var err error
			stdout := captureStdout(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", "--help")
			})

			require.NoError(t, err)
			require.Regexp(t, `(?m)^[ \t]+--format string[ \t]+Output format \(text\|json\) \(default: "text"\)$`, stdout)
		})
	})

	t.Run("docs", func(t *testing.T) {
		t.Run("the row of exit code 1 of the section of emod ai specs names a --format other than text or json", func(t *testing.T) {
			section := docSection(t, readFile(t, "../../site/content/docs/ai.md"), "## Suggest specs", "## Set up AI in the desktop app")

			require.Regexp(t, `(?m)^\| 1 \| .*`+"`--format` names a format other than `text` or `json`"+`.* \|$`, section)
		})

		t.Run("the subsection on JSON says that stdout holds the document and nothing else, and names each key of the document and of a slice result in a table of its own", func(t *testing.T) {
			subsection := jsonSubsection(t)
			documentKeys := docSection(t, subsection, "The document has these keys:", "Each slice result has these keys:")
			sliceResultKeys := docSection(t, subsection, "Each slice result has these keys:", "With no AI configured")

			require.Contains(t, words(subsection), "Stdout holds the document and nothing else.")
			for _, key := range []string{"configured", "notice", "slices", "source", "diff", "usage"} {
				require.Regexp(t, "(?m)^\\| `"+key+"` \\| ", documentKeys, "the table of the document must have a row for %s", key)
			}
			for _, key := range []string{"name", "converged", "attempts", "usage"} {
				require.Regexp(t, "(?m)^\\| `"+key+"` \\| ", sliceResultKeys, "the table of a slice result must have a row for %s", key)
			}
		})

		t.Run("the document of a model with no gap in the subsection is the document that emod ai specs prints for such a model", func(t *testing.T) {
			path := writeTemp(t, "billing.emod", billingWithNoGap(t))
			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(llm.NewFake()), asJSON))
			})
			example := regexp.MustCompile("(?s)A model with no gap gets no call.*?```json\n(.*?)\n```").FindStringSubmatch(jsonSubsection(t))
			require.Len(t, example, 2, "the subsection must show the document of a model with no gap in a json block")

			var shown map[string]any
			require.NoError(t, json.Unmarshal([]byte(example[1]), &shown))
			require.Equal(t, requireOneDocument(t, stdout), shown)
		})
	})
}
