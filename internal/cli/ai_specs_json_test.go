//go:build unit

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/hpcsc/emod/internal/formatter"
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

func keyTable(t *testing.T, subsection, introduction string) string {
	t.Helper()

	table := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(introduction) + `\n\n((?:\|[^\n]*\n)+)`).FindStringSubmatch(subsection)
	require.Len(t, table, 2, "the subsection must have a table after %q", introduction)

	return table[1]
}

func requireKeyRows(t *testing.T, table string, keys ...string) {
	t.Helper()

	for _, key := range keys {
		require.Regexp(t, "(?m)^\\| `"+regexp.QuoteMeta(key)+"` \\| ", table, "the table must have a row for %s", key)
	}
}

func blocksAtColumnZero(t *testing.T, blocks, indent string) []string {
	t.Helper()

	var sources []string
	for _, block := range strings.Split(strings.Trim(blocks, "\n"), "\n\n") {
		var source strings.Builder
		for _, line := range strings.Split(block, "\n") {
			unindented, found := strings.CutPrefix(line, indent)
			require.True(t, found, "the line %q must start with the indent of the slice", line)
			source.WriteString(unindented + "\n")
		}
		sources = append(sources, source.String())
	}

	return sources
}

func specRecordsOf(t *testing.T, sliceResult any) []map[string]any {
	t.Helper()

	var records []map[string]any
	for _, record := range listOf(t, only(t, sliceResult, "specs")["specs"]) {
		records = append(records, only(t, record, "spec", "source"))
	}

	return records
}

const refusesACopyAlreadyOnLoanSpec = `{
  "name": "refuses a copy already on loan",
  "given": [{"name": "CopyBorrowed", "payload": [{"name": "memberId", "value": "M-2207"}, {"name": "copyId", "value": "C-93204"}]}],
  "when": {"name": "BorrowCopy", "payload": [{"name": "memberId", "value": "M-1042"}, {"name": "copyId", "value": "C-93204"}, {"name": "dueOn", "value": "2026-12-04"}]},
  "then": {"rejected": "OneLoanPerCopy"}
}`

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
			require.Equal(t, []string{"name", "gaps", "specs", "converged", "attempts", "diagnostics", "usage"}, keysOf(t, slices[0]))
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

	t.Run("gaps", func(t *testing.T) {
		unusable := func(calls int) *llm.Fake {
			var answers []llm.Response
			for range calls {
				answers = append(answers, usedAnswer("I cannot write these specs.", 10, 5))
			}
			return llm.NewFake(answers...)
		}
		gapsOfRun := func(t *testing.T, source string, slices []string, model *llm.Fake) []any {
			t.Helper()

			path := writeTemp(t, "library.emod", source)
			stdout := captureStdout(t, func() {
				require.Error(t, cli.RunAISpecs(context.Background(), path, slices, 1, configLoader(configured, nil), connectTo(model), asJSON))
			})
			var gaps []any
			for _, slice := range listOf(t, requireOneDocument(t, stdout)["slices"]) {
				gaps = append(gaps, listOf(t, only(t, slice, "gaps")["gaps"])...)
			}

			return gaps
		}
		ofKind := func(t *testing.T, gaps []any, kind string) []any {
			t.Helper()

			var kept []any
			for _, gap := range gaps {
				if only(t, gap, "kind")["kind"] == kind {
					kept = append(kept, gap)
				}
			}

			return kept
		}

		t.Run("the slice result of the worked example holds the gaps that the text output counts, each with its slice, its context, its aggregate, its elements, its boundary and its findings", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			slices := listOf(t, requireOneDocument(t, stdout)["slices"])
			require.Len(t, slices, 1)
			boundary := []any{"CopyBorrowed", "ReservationCollected", "CopyReserved"}
			noRejectionPath := map[string]any{"file": path, "line": float64(15), "rule": "spec/no-rejection-path", "severity": "info",
				"message": `command "BorrowCopy" is exercised by specs but none states a rejection`}
			require.Equal(t, []any{
				map[string]any{
					"kind": "rejection-without-spec", "slice": "Borrow a Copy", "context": "Lending", "aggregate": "Loan",
					"command": "BorrowCopy", "invariants": []any{"OneLoanPerCopy"}, "boundary": boundary,
					"findings": []any{
						map[string]any{"file": path, "line": float64(42), "rule": "flow/rejection-without-spec", "severity": "info",
							"message": `command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`},
						noRejectionPath,
					},
				},
				map[string]any{
					"kind": "rejection-without-spec", "slice": "Borrow a Copy", "context": "Lending", "aggregate": "Loan",
					"command": "BorrowCopy", "invariants": []any{"FiveLoansPerMember"}, "boundary": boundary,
					"findings": []any{
						map[string]any{"file": path, "line": float64(43), "rule": "flow/rejection-without-spec", "severity": "info",
							"message": `command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`},
						noRejectionPath,
					},
				},
				map[string]any{
					"kind": "outcome-without-spec", "slice": "Borrow a Copy", "context": "Lending", "aggregate": "Loan",
					"command": "BorrowCopy", "event": "ReservationCollected", "outcome_events": []any{"CopyBorrowed", "ReservationCollected"}, "boundary": boundary,
					"findings": []any{
						map[string]any{"file": path, "line": float64(41), "rule": "spec/outcome-without-spec", "severity": "info",
							"message": `command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`},
					},
				},
			}, only(t, slices[0], "gaps")["gaps"])
		})

		t.Run("a gap holds its keys in the order of the fields of a gap, with only the elements that its kind names", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			var sliceResult struct {
				Gaps []json.RawMessage `json:"gaps"`
			}
			require.NoError(t, json.Unmarshal(sliceResultsOf(t, stdout)[0], &sliceResult))
			require.Len(t, sliceResult.Gaps, 3)
			require.Equal(t, []string{"kind", "slice", "context", "aggregate", "command", "invariants", "boundary", "findings"}, keysOf(t, sliceResult.Gaps[0]))
			require.Equal(t, []string{"kind", "slice", "context", "aggregate", "command", "event", "outcome_events", "boundary", "findings"}, keysOf(t, sliceResult.Gaps[2]))
		})

		t.Run("the view gap of a view slice with no spec in a DCB context holds its view, an empty aggregate and an empty list of findings, and no command", func(t *testing.T) {
			gaps := gapsOfRun(t, test.SlicePatternLibraryLending, []string{"Desk Occupancy"}, unusable(1))

			require.Equal(t, []any{map[string]any{
				"kind": "view-without-spec", "slice": "Desk Occupancy", "context": "Reading Room", "aggregate": "",
				"view": "DeskOccupancyView", "boundary": []any{"DeskClaimed"}, "findings": []any{},
			}}, gaps)
		})

		t.Run("an automation gap holds its automation and its on event, and an automation on an every schedule has no on event", func(t *testing.T) {
			model := test.SlicePatternLibraryLendingModel(t)
			loan := model.Contexts[0].Aggregates[0]
			chaseOverdueCopy, sweepOverdueLoans := loan.Slices[2], loan.Slices[3]
			require.Equal(t, []string{"Chase Overdue Copy", "Sweep Overdue Loans"}, []string{chaseOverdueCopy.Name, sweepOverdueLoans.Name})
			chaseOverdueCopy.Specs = nil
			sweepOverdueLoans.Specs = nil

			gaps := gapsOfRun(t, formatter.Format(model), []string{"Chase Overdue Copy", "Sweep Overdue Loans"}, unusable(2))

			require.Equal(t, []any{
				map[string]any{
					"kind": "automation-without-spec", "slice": "Chase Overdue Copy", "context": "Lending", "aggregate": "Loan",
					"automation": "RemindOnDueDate", "on_event": "CopyBorrowed", "boundary": []any{"CopyBorrowed", "CopyReturned"}, "findings": []any{},
				},
				map[string]any{
					"kind": "automation-without-spec", "slice": "Sweep Overdue Loans", "context": "Lending", "aggregate": "Loan",
					"automation": "RecallOverdueCopy", "boundary": []any{"CopyBorrowed", "CopyReturned"}, "findings": []any{},
				},
			}, ofKind(t, gaps, "automation-without-spec"))
		})

		t.Run("an automation gap of an automation that reads no view has an empty list as its boundary", func(t *testing.T) {
			model := test.SlicePatternLibraryLendingModel(t)
			chaseOverdueCopy := model.Contexts[0].Aggregates[0].Slices[2]
			require.Equal(t, "RemindOnDueDate", chaseOverdueCopy.Automations[0].Name)
			chaseOverdueCopy.Specs = nil
			chaseOverdueCopy.Automations[0].Reads = ""

			gaps := gapsOfRun(t, formatter.Format(model), []string{"Chase Overdue Copy"}, unusable(1))

			require.Equal(t, []any{map[string]any{
				"kind": "automation-without-spec", "slice": "Chase Overdue Copy", "context": "Lending", "aggregate": "Loan",
				"automation": "RemindOnDueDate", "on_event": "CopyBorrowed", "boundary": []any{}, "findings": []any{},
			}}, ofKind(t, gaps, "automation-without-spec"))
		})

		t.Run("a gap of kind invariant-never-exercised and a gap of kind no-rejection-path hold their command and the invariants of their scope", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			for _, entry := range []string{"BorrowCopy -> OneLoanPerCopy", "BorrowCopy -> FiveLoansPerMember", "ReserveCopy -> FiveLoansPerMember"} {
				source = replaced(t, source, "        command -> rejected: "+entry+"\n", "")
			}

			gaps := gapsOfRun(t, source, nil, unusable(2))

			var picked []map[string]any
			for _, gap := range gaps {
				picked = append(picked, only(t, gap, "kind", "slice", "command", "invariants"))
			}
			require.Equal(t, []map[string]any{
				{"kind": "invariant-never-exercised", "slice": "Borrow a Copy", "command": "BorrowCopy", "invariants": []any{"OneLoanPerCopy"}},
				{"kind": "invariant-never-exercised", "slice": "Borrow a Copy", "command": "BorrowCopy", "invariants": []any{"FiveLoansPerMember"}},
				{"kind": "outcome-without-spec", "slice": "Borrow a Copy", "command": "BorrowCopy"},
				{"kind": "no-rejection-path", "slice": "Reserve a Copy", "command": "ReserveCopy", "invariants": []any{"OneLoanPerCopy", "FiveLoansPerMember"}},
			}, picked)
		})
	})

	t.Run("specs", func(t *testing.T) {
		t.Run("the slice result of the worked example holds a record for each spec of the answer, in its order, with the spec as data and its block as source", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			slices := listOf(t, requireOneDocument(t, stdout)["slices"])
			require.Len(t, slices, 1)
			records := specRecordsOf(t, slices[0])
			var names, sources []any
			for _, record := range records {
				names = append(names, only(t, record["spec"], "name")["name"])
				sources = append(sources, record["source"])
			}
			require.Equal(t, []any{"refuses a copy already on loan", "refuses a sixth copy to one member", "collects a copy the member reserved"}, names)
			var want []any
			for _, source := range blocksAtColumnZero(t, workedExampleBlocks, "      ") {
				want = append(want, source)
			}
			require.Equal(t, want, sources)
			var spec map[string]any
			require.NoError(t, json.Unmarshal([]byte(refusesACopyAlreadyOnLoanSpec), &spec))
			require.Equal(t, spec, records[0]["spec"])
			var sliceResult struct {
				Specs []json.RawMessage `json:"specs"`
			}
			require.NoError(t, json.Unmarshal(sliceResultsOf(t, stdout)[0], &sliceResult))
			require.Equal(t, []string{"spec", "source"}, keysOf(t, sliceResult.Specs[0]))
		})

		t.Run("for the same answers on two slices, the JSON and the text output hold the same slices, the same number of gaps, the same specs and the same diff", func(t *testing.T) {
			answers := func() *llm.Fake {
				return llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100), usedAnswer(reserveACopyAnswer, 40, 9))
			}
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))

			text := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(answers())))
			})
			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(answers()), asJSON))
			})

			document := requireOneDocument(t, stdout)
			var sliceLines, sliceCounts, addedSourceLines []string
			records := 0
			for _, slice := range listOf(t, document["slices"]) {
				sliceCounts = append(sliceCounts, fmt.Sprintf("%v %d", only(t, slice, "name")["name"], len(listOf(t, only(t, slice, "gaps")["gaps"]))))
				for _, record := range specRecordsOf(t, slice) {
					records++
					source, ok := record["source"].(string)
					require.True(t, ok)
					for _, line := range strings.Split(strings.TrimSuffix(source, "\n"), "\n") {
						addedSourceLines = append(addedSourceLines, "+      "+line)
					}
				}
			}
			for _, match := range regexp.MustCompile(`(?m)^slice "(.*)": (\d+) gaps?$`).FindAllStringSubmatch(text, -1) {
				sliceLines = append(sliceLines, match[1]+" "+match[2])
			}
			var addedTextLines []string
			for _, line := range linesWithPrefix(text, "+") {
				if line != "+" {
					addedTextLines = append(addedTextLines, line)
				}
			}
			require.Equal(t, []string{"Borrow a Copy 3", "Reserve a Copy 1"}, sliceLines)
			require.Equal(t, sliceLines, sliceCounts)
			require.ElementsMatch(t, addedTextLines, addedSourceLines, "the diff can show the closing brace of an earlier block as the added one")
			require.Contains(t, text, fmt.Sprintf("\n%d suggestions.\n", records))
			diff, ok := document["diff"].(string)
			require.True(t, ok)
			require.NotEmpty(t, diff)
			require.Contains(t, text, diff)
		})

		t.Run("a suggestion with the payload number 0e5 holds the number as the answer writes it, in its spec and in its source", func(t *testing.T) {
			path := writeTemp(t, "billing.emod", test.BillingPayments)
			answer := `{"specs": [{"gap": 1, "name": "takes a payment", "given": [],
  "when": {"name": "TakePayment", "payload": {"amount": 0e5}},
  "then": {"events": [{"name": "PaymentTaken", "payload": {"amount": 0e5}}]}}]}`

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(llm.NewFake(usedAnswer(answer, 10, 5))), asJSON))
			})

			records := specRecordsOf(t, listOf(t, requireOneDocument(t, stdout)["slices"])[0])
			require.Len(t, records, 1)
			require.Equal(t, "spec \"takes a payment\" {\n  when = TakePayment({ amount = 0e5 })\n  then = [PaymentTaken({ amount = 0e5 })]\n}\n", records[0]["source"])
			require.Contains(t, stdout, `"when":{"name":"TakePayment","payload":[{"name":"amount","value":0e5}]}`)
		})
	})

	t.Run("check result", func(t *testing.T) {
		t.Run("a slice that does not converge holds no spec and the diagnostics of its last attempt that the text output prints, a slice that converges holds no diagnostic, and the run returns the error of the text output", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(reserveACopyAnswer, 10, 5))

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 2, configLoader(configured, nil), connectTo(model), asJSON)
			})

			slices := listOf(t, requireOneDocument(t, stdout)["slices"])
			require.Len(t, slices, 2)
			require.Equal(t, map[string]any{
				"name": "Borrow a Copy", "converged": false, "attempts": float64(2), "specs": []any{},
				"diagnostics": []any{
					map[string]any{"file": path, "line": float64(41), "rule": "spec/outcome-without-spec", "severity": "info",
						"message": `command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`},
					map[string]any{"file": path, "line": float64(43), "rule": "flow/rejection-without-spec", "severity": "info",
						"message": `command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`},
				},
			}, only(t, slices[0], "name", "converged", "attempts", "specs", "diagnostics"))
			require.Equal(t, map[string]any{"name": "Reserve a Copy", "converged": true, "diagnostics": []any{}},
				only(t, slices[1], "name", "converged", "diagnostics"))
			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, "AI did not converge for 1 slice, so emod suggests no spec for it", lintErr.Message)
		})

		t.Run("a model call that fails on the second slice prints the result of the first slice, its source and diff, the tokens of both calls and the error that names the second slice, and returns the error of the call", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 1000, 200))

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON)
			})

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			document := requireOneDocument(t, stdout)
			require.Equal(t, []string{"configured", "slices", "source", "diff", "usage", "error"}, keysOf(t, []byte(stdout)))
			slices := listOf(t, document["slices"])
			require.Len(t, slices, 1)
			require.Equal(t, "Borrow a Copy", only(t, slices[0], "name")["name"])
			require.Len(t, specRecordsOf(t, slices[0]), 3)
			require.Equal(t, withWorkedExampleSpecs(t, withGapInReserveACopy(t)), document["source"])
			diff, ok := document["diff"].(string)
			require.True(t, ok)
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(diff, "+"))
			require.Equal(t, tokens(1000, 200), document["usage"])
			require.Equal(t, err.Error(), document["error"])
			require.Contains(t, document["error"], `slice "Reserve a Copy"`)
		})

		t.Run("a model call that fails on the first slice prints no slice result and the tokens of the call, and returns the error of the call", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewBroken().WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON)
			})

			require.ErrorContains(t, err, "the provider is unavailable")
			require.Equal(t, map[string]any{
				"configured": true,
				"slices":     []any{},
				"source":     "",
				"diff":       "",
				"usage":      tokens(40, 9),
				"error":      err.Error(),
			}, requireOneDocument(t, stdout))
		})
	})

	t.Run("apply", func(t *testing.T) {
		unformatted := func(t *testing.T) string {
			t.Helper()

			source, found := strings.CutPrefix(test.SpecGapLibraryLending, "emod = 1\n\n")
			require.True(t, found, "the worked example must start with its emod = 1 header")
			return source
		}

		t.Run("--apply writes the three specs of the worked example into the file, then prints the document with written true, and succeeds", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON, cli.WithApply(true))
			})

			require.NoError(t, err)
			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, path))
			document := requireOneDocument(t, stdout)
			require.Equal(t, []string{"configured", "slices", "source", "diff", "usage", "written"}, keysOf(t, []byte(stdout)))
			require.Equal(t, true, document["written"])
			require.Equal(t, readFile(t, path), document["source"])
		})

		t.Run("with no --apply the document has no key written, the file keeps its bytes and stdout holds no next step", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON))
			})

			require.NotContains(t, requireOneDocument(t, stdout), "written")
			require.NotContains(t, stdout, "Run again with --apply to write them.")
			require.Equal(t, test.SpecGapLibraryLending, readFile(t, path))
		})

		t.Run("emod ai specs --apply --format json on a file that emod fmt would change exits 1 with the message on stderr, prints nothing on stdout and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", unformatted(t))

			var err error
			var stdout string
			stderr := captureStderr(t, func() {
				stdout = captureStdout(t, func() {
					err = runCommandLine(t, "emod", "ai", "specs", path, "--apply", "--format", "json")
				})
			})

			requireExitCode(t, 1, err)
			require.Equal(t, path+" is not formatted, so --apply writes nothing. Run emod fmt "+path+" first.\n", stderr)
			require.Empty(t, stdout)
			require.Empty(t, gateway.bodies)
		})

		t.Run("--apply on a file that changed after emod read it keeps the change, and the document has no key written and the message of the changed file in error", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			edited := test.SpecGapLibraryLending + "# an edit after the read\n"
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))
			connect := func(context.Context, config.Config) (llm.Model, error) {
				require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
				return model, nil
			}

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect, asJSON, cli.WithApply(true))
			})

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			document := requireOneDocument(t, stdout)
			require.NotContains(t, document, "written")
			require.Equal(t, path+" changed after emod read it, so --apply writes nothing. Run the command again.", document["error"])
			require.Equal(t, edited, readFile(t, path))
		})

		t.Run("--apply on a file that its owner cannot write puts the error of the write into error, and the document has no key written", func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root writes a file whatever its mode")
			}
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			require.NoError(t, os.Chmod(path, 0o400))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))

			var err error
			stdout := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), asJSON, cli.WithApply(true))
			})

			require.ErrorContains(t, err, "writing "+path+": permission denied")
			document := requireOneDocument(t, stdout)
			require.NotContains(t, document, "written")
			require.Equal(t, err.Error(), document["error"])
			require.Equal(t, test.SpecGapLibraryLending, readFile(t, path))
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

			require.Contains(t, words(subsection), "Stdout holds the document and nothing else.")
			requireKeyRows(t, keyTable(t, subsection, "The document has these keys:"), "configured", "notice", "slices", "source", "diff", "usage", "written", "error")
			requireKeyRows(t, keyTable(t, subsection, "Each slice result has these keys:"), "name", "gaps", "specs", "converged", "attempts", "diagnostics", "usage")
			requireKeyRows(t, keyTable(t, subsection, "Each spec record has these keys:"), "spec", "source")
		})

		t.Run("the subsection on JSON names each key of a gap in a table of its own, and the kinds of gap that hold each element", func(t *testing.T) {
			gapKeys := keyTable(t, jsonSubsection(t), "Each gap has these keys:")

			requireKeyRows(t, gapKeys, "kind", "slice", "context", "aggregate", "command", "invariants", "event", "outcome_events", "view", "automation", "on_event", "boundary", "findings")
			for _, kind := range []string{"rejection-without-spec", "invariant-never-exercised", "no-rejection-path", "outcome-without-spec", "view-without-spec", "automation-without-spec"} {
				require.Contains(t, gapKeys, "`"+kind+"`")
			}
		})

		t.Run("the subsection says once what the lines of the diagnostics count and how a script matches them, what a failed model call gives, and that the exit codes are those of the text output", func(t *testing.T) {
			subsection := words(jsonSubsection(t))

			for _, token := range []string{
				"with the specs of the last attempt added",
				"matches a diagnostic by its `rule` and its `message`",
				"`error` holds the message of the error",
				"`written` as `true`",
				"The exit codes are the exit codes of the text output",
			} {
				require.Equal(t, 1, strings.Count(subsection, token), "the subsection must say once: %s", token)
			}
		})

		t.Run("the spec record in the subsection is the first spec record of the document of the worked example", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			stdout := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))), asJSON))
			})
			example := regexp.MustCompile("(?s)has this spec record:\n\n```json\n(.*?)\n```").FindStringSubmatch(jsonSubsection(t))
			require.Len(t, example, 2, "the subsection must show a spec record in a json block")

			var shown map[string]any
			require.NoError(t, json.Unmarshal([]byte(example[1]), &shown))
			require.Equal(t, specRecordsOf(t, listOf(t, requireOneDocument(t, stdout)["slices"])[0])[0], shown)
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
