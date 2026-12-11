//go:build unit

package review_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/hpcsc/emod/internal/ai/review"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/export"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const billingFile = "billing.emod"

func billing(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", billingFile))
	require.NoError(t, err)
	return string(source)
}

func answer(text string, input, output int) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: input, OutputTokens: output}}
}

func requestFor(t *testing.T, source, filename string) llm.GenerateRequest {
	t.Helper()
	model := llm.NewFake(answer(`{"findings": []}`, 1, 1), answer(`{"findings": []}`, 1, 1))
	_, err := review.Review(context.Background(), model, source, filename)
	require.NoError(t, err)
	require.Len(t, model.Requests(), 1)
	return model.Requests()[0]
}

func userTurnFor(t *testing.T, source, filename string) string {
	t.Helper()
	request := requestFor(t, source, filename)
	require.Len(t, request.Messages, 1)
	return request.Messages[0].Content
}

func TestReview(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		t.Run("one call sends one request at effort high, with a user turn as its one message", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			require.Equal(t, llm.EffortHigh, request.Effort)
			require.Len(t, request.Messages, 1)
			require.Equal(t, "user", request.Messages[0].Role)
		})

		t.Run("the user turn holds each line of the source after its number", func(t *testing.T) {
			source := billing(t)

			content := userTurnFor(t, source, billingFile)

			require.Regexp(t, `(?m)^83\t      command "ChargeSubscription" \{$`, content)
			lines := strings.Split(strings.TrimSuffix(source, "\n"), "\n")
			require.Len(t, lines, 114)
			for i, line := range lines {
				require.Regexp(t, `(?m)^`+strconv.Itoa(i+1)+`\t`+regexp.QuoteMeta(line)+`$`, content, "line %d", i+1)
			}
			require.NotRegexp(t, `(?m)^115\t`, content)
		})

		t.Run("the user turn holds the JSON export of the source", func(t *testing.T) {
			source := billing(t)
			model, diagnostics := oracle.Parse(source, billingFile)
			require.Empty(t, diagnostics)
			exported, err := export.ExportJSON(model)
			require.NoError(t, err)

			content := userTurnFor(t, source, billingFile)

			require.Contains(t, content, string(exported))
		})

		t.Run("the user turn holds each diagnostic of the checks on its own line", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, `event "PaymentTaken"`, `event "PaymentUpdated"`, 1)
			diagnostics := oracle.Check(source, "payments.emod")
			rules := make([]string, len(diagnostics))
			for i, entry := range diagnostics {
				rules[i] = entry.RuleName
			}
			require.Contains(t, rules, "", "the source has no validator error")
			require.Contains(t, rules, "state-obsession", "the source has no lint finding")

			content := userTurnFor(t, source, "payments.emod")

			for _, entry := range diagnostics {
				require.Regexp(t, `(?m)^`+regexp.QuoteMeta(entry.String())+`$`, content)
			}
		})

		t.Run("the user turn names no finding of the rule that reads the disk", func(t *testing.T) {
			source := "emod = 1\n\nmodel \"Shop\" {\n}\n\nscreen \"CheckoutPage\" {\n  image = \"./wireframes/checkout.png\"\n}\n\n" +
				"context \"Shop\" {\n  aggregate \"Cart\" {\n    slice \"Check Out\" {\n      shows {\n        screen = CheckoutPage\n      }\n    }\n  }\n}\n"
			fromDisk := oracle.CheckFile(source, filepath.Join(t.TempDir(), "shop.emod"))
			require.True(t, containsRule(fromDisk, "screen/missing-image-asset"), "the image of the screen leads to a file")

			content := userTurnFor(t, source, "shop.emod")

			require.NotContains(t, content, "screen/missing-image-asset")
		})

		t.Run("the system prompt lists each lint rule at the start of a line, with its description", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			for _, rule := range linter.Rules() {
				require.Regexp(t, `(?m)^\W*`+regexp.QuoteMeta(rule.Name)+`\W+`+regexp.QuoteMeta(rule.Description), request.System, rule.Name)
			}
		})

		t.Run("the system prompt lists each of the eleven review rules at the start of a line, and no rule of the DCB review", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			for _, id := range []string{
				"ai/hollow-event",
				"ai/boundary-smell",
				"ai/missing-event",
				"ai/missing-slice",
				"ai/command-overloaded",
				"ai/weak-naming",
				"ai/language-drift",
				"ai/unstated-invariant",
				"ai/spec-history-gap",
				"ai/spec-contradicts-intent",
				"ai/other",
			} {
				requireListedWithMeaning(t, request.System, id)
			}
			require.NotContains(t, request.System, "ai/dcb-boundary-mismatch")
			require.NotContains(t, request.System, "ai/dcb-tag-without-concern")
		})

		t.Run("the system prompt names the ten kinds together on one line", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			require.True(t, slices.ContainsFunc(strings.Split(request.System, "\n"), func(line string) bool {
				for _, kind := range []string{"context", "aggregate", "slice", "command", "event", "view", "automation", "translation", "invariant", "spec"} {
					if !regexp.MustCompile(`\b` + kind + `\b`).MatchString(line) {
						return false
					}
				}
				return true
			}), "no line of the system prompt names the ten kinds")
		})

		t.Run("the system prompt lists the severities info and warning at the start of a line, each with when to give it", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			requireListedWithMeaning(t, request.System, "info")
			requireListedWithMeaning(t, request.System, "warning")
		})

		t.Run("the system prompt lists each concept of emod at the start of a line", func(t *testing.T) {
			request := requestFor(t, billing(t), billingFile)

			for _, concept := range []string{"model", "context", "mode", "aggregate", "invariants", "slice", "description", "screen", "shows", "command", "event", "view", "automation", "translation", "flow", "spec", "tags", "decides_on"} {
				requireListedWithMeaning(t, request.System, concept)
			}
		})

		t.Run("the system prompt is the same for two sources and holds neither of them", func(t *testing.T) {
			first := billing(t)
			second := test.BillingPayments

			firstSystem := requestFor(t, first, billingFile).System
			secondSystem := requestFor(t, second, "payments.emod").System

			require.Equal(t, firstSystem, secondSystem)
			require.NotContains(t, firstSystem, first)
			require.NotContains(t, firstSystem, second)
		})
	})

	t.Run("findings", func(t *testing.T) {
		t.Run("an answer with no finding gives an empty list of findings and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": []}`, 5200, 14))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 14}}, got)
		})
	})

	t.Run("failures", func(t *testing.T) {
		t.Run("a source whose JSON export fails gives the error of the export, no tokens and no request", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, "      flow = <<-FLOW", `      spec "takes a payment" {
        when = TakePayment({ amount = -007 })
        then = [PaymentTaken({ amount = -007 })]
      }

      flow = <<-FLOW`, 1)
			_, diagnostics := oracle.Parse(source, "payments.emod")
			require.Empty(t, diagnostics)
			model := llm.NewFake(answer(`{"findings": []}`, 1, 1))

			got, err := review.Review(context.Background(), model, source, "payments.emod")

			require.ErrorContains(t, err, `"-007"`)
			require.Equal(t, review.Report{}, got)
			require.Empty(t, model.Requests())
		})

		t.Run("an answer that is not JSON gives an error, the tokens of the call and no findings", func(t *testing.T) {
			model := llm.NewFake(answer("The model has no problem of meaning.", 5200, 30))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)

			require.ErrorContains(t, err, "not a list of findings")
			require.Equal(t, review.Report{Usage: llm.Usage{InputTokens: 5200, OutputTokens: 30}}, got)
		})

		t.Run("a model that fails gives its error, the tokens of the call and no findings", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})

			got, err := review.Review(context.Background(), model, billing(t), billingFile)

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, review.Report{Usage: llm.Usage{InputTokens: 300, OutputTokens: 5}}, got)
		})

		t.Run("a call that the caller cancels before the model answers gives the cancel and no findings", func(t *testing.T) {
			source := billing(t)
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				type reviewed struct {
					report review.Report
					err    error
				}
				answered := make(chan reviewed, 1)
				go func() {
					report, err := review.Review(ctx, llm.NewUnresponsive(), source, billingFile)
					answered <- reviewed{report, err}
				}()
				synctest.Wait()

				cancel()
				got := <-answered

				require.ErrorIs(t, got.err, context.Canceled)
				require.Equal(t, review.Report{}, got.report)
			})
		})
	})
}

func requireListedWithMeaning(t *testing.T, prompt, term string) {
	t.Helper()
	require.Regexp(t, `(?m)^[^\w\n]*`+regexp.QuoteMeta(term)+`[^\w\n/-]+\w`, prompt, "%s is not at the start of a line with its meaning", term)
}

func containsRule(diagnostics []*diagnostic.Entry, rule string) bool {
	for _, entry := range diagnostics {
		if entry.RuleName == rule {
			return true
		}
	}
	return false
}
