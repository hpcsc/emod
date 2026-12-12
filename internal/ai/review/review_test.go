//go:build unit

package review_test

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const billingFile = "billing.emod"

const workedExampleAnswer = `{"findings": [
		{"rule_id": "ai/spec-history-gap", "message": "spec \"charges the plan price\" has an empty given, so it charges a subscription that never started", "element": {"kind": "spec", "name": "charges the plan price", "scope": ""}, "severity": "info", "confidence": 0.81, "direction": "add SubscriptionStarted to the given of the spec", "evidence": "the spec has no given, but only a started subscription is charged"},
		{"rule_id": "ai/missing-event", "message": "command \"ChargeSubscription\" has only the success event \"SubscriptionCharged\", but a payment provider can decline a charge", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "add an event such as SubscriptionChargeDeclined, and a slice that reacts to it for a retry or for dunning", "evidence": "a charge against a card can fail, but SubscriptionCharged is the only event of the command, and no slice reacts to a failed charge"},
		{"rule_id": "ai/unstated-invariant", "message": "slice \"Pause Subscription\" states two rules, \"up to three months\" and \"at most twice a year\", that no invariant declares", "element": {"kind": "slice", "name": "Pause Subscription", "scope": ""}, "severity": "warning", "confidence": 0.88, "direction": "declare invariants such as PauseAtMostThreeMonths and TwoPausesPerYear on the aggregate \"Subscription\", and add a rejection spec for each", "evidence": "the description of the slice states the two rules, and no invariant of the aggregate \"Subscription\" declares either"}
	]}`

func billing(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", billingFile))
	require.NoError(t, err)
	return string(source)
}

func answer(text string, input, output int) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: input, OutputTokens: output}}
}

func requestFor(t *testing.T, source, filename string, opts ...review.Option) llm.GenerateRequest {
	t.Helper()
	model := llm.NewFake(answer(`{"findings": []}`, 1, 1), answer(`{"findings": []}`, 1, 1))
	_, err := review.Review(context.Background(), model, source, filename, opts...)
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
		t.Run("the three findings of the worked example are at the names of their elements, in the order of the source, with the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(workedExampleAnswer, 5200, 640))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)
			require.Empty(t, oracle.Check(billing(t), billingFile), "the checks report a diagnostic for the worked example")

			require.Equal(t, review.Report{
				Findings: []review.Finding{
					{
						Entry: diagnostic.Entry{
							Filename: "billing.emod",
							Line:     47,
							Column:   11,
							Message:  `slice "Pause Subscription" states two rules, "up to three months" and "at most twice a year", that no invariant declares`,
							Severity: diagnostic.Warning,
							RuleName: "ai/unstated-invariant",
						},
						Element:    review.Element{Kind: "slice", Name: "Pause Subscription"},
						Confidence: 0.88,
						Direction:  `declare invariants such as PauseAtMostThreeMonths and TwoPausesPerYear on the aggregate "Subscription", and add a rejection spec for each`,
						Evidence:   `the description of the slice states the two rules, and no invariant of the aggregate "Subscription" declares either`,
					},
					{
						Entry: diagnostic.Entry{
							Filename: "billing.emod",
							Line:     83,
							Column:   15,
							Message:  `command "ChargeSubscription" has only the success event "SubscriptionCharged", but a payment provider can decline a charge`,
							Severity: diagnostic.Warning,
							RuleName: "ai/missing-event",
						},
						Element:    review.Element{Kind: "command", Name: "ChargeSubscription"},
						Confidence: 0.86,
						Direction:  "add an event such as SubscriptionChargeDeclined, and a slice that reacts to it for a retry or for dunning",
						Evidence:   "a charge against a card can fail, but SubscriptionCharged is the only event of the command, and no slice reacts to a failed charge",
					},
					{
						Entry: diagnostic.Entry{
							Filename: "billing.emod",
							Line:     102,
							Column:   12,
							Message:  `spec "charges the plan price" has an empty given, so it charges a subscription that never started`,
							Severity: diagnostic.Info,
							RuleName: "ai/spec-history-gap",
						},
						Element:    review.Element{Kind: "spec", Name: "charges the plan price"},
						Confidence: 0.81,
						Direction:  "add SubscriptionStarted to the given of the spec",
						Evidence:   "the spec has no given, but only a started subscription is charged",
					},
				},
				Usage:          llm.Usage{InputTokens: 5200, OutputTokens: 640},
				Threshold:      0.7,
				BelowThreshold: 0,
			}, got)
		})

		t.Run("the finding on ChargeSubscription reads as a lint finding", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": [
				{"rule_id": "ai/missing-event", "message": "command \"ChargeSubscription\" has only the success event \"SubscriptionCharged\", but a payment provider can decline a charge", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "add an event such as SubscriptionChargeDeclined", "evidence": "SubscriptionCharged is the only event of the command"}
			]}`, 5200, 120))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)
			require.Len(t, got.Findings, 1)

			require.Equal(t, `billing.emod:83: [ai/missing-event] command "ChargeSubscription" has only the success event "SubscriptionCharged", but a payment provider can decline a charge`, got.Findings[0].String())
		})

		t.Run("a finding on an element that the model does not declare is dropped, and the other findings stay", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": [
				{"rule_id": "ai/missing-event", "message": "command \"ChargeCustomer\" has no failure event", "element": {"kind": "command", "name": "ChargeCustomer", "scope": ""}, "severity": "warning", "confidence": 0.9, "direction": "add a failure event", "evidence": "a charge can fail"},
				{"rule_id": "ai/missing-event", "message": "command \"ChargeSubscription\" has no failure event", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "add a failure event", "evidence": "a charge can fail"}
			]}`, 5200, 160))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{
				Findings: []review.Finding{{
					Entry:      diagnostic.Entry{Filename: "billing.emod", Line: 83, Column: 15, Message: `command "ChargeSubscription" has no failure event`, Severity: diagnostic.Warning, RuleName: "ai/missing-event"},
					Element:    review.Element{Kind: "command", Name: "ChargeSubscription"},
					Confidence: 0.86,
					Direction:  "add a failure event",
					Evidence:   "a charge can fail",
				}},
				Usage:          llm.Usage{InputTokens: 5200, OutputTokens: 160},
				Threshold:      0.7,
				BelowThreshold: 0,
			}, got)
		})

		t.Run("a finding on a spec whose name two slices share is dropped with no scope, and is at the spec of the slice that its scope names", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": [
				{"rule_id": "ai/spec-history-gap", "message": "the spec refuses a cart that nothing closed", "element": {"kind": "spec", "name": "is refused when the cart is closed", "scope": ""}, "severity": "info", "confidence": 0.7, "direction": "add the event that closes the cart to the given", "evidence": "the given is empty"},
				{"rule_id": "ai/spec-history-gap", "message": "the spec refuses a cart that nothing closed", "element": {"kind": "spec", "name": "is refused when the cart is closed", "scope": "Remove Item"}, "severity": "info", "confidence": 0.7, "direction": "add the event that closes the cart to the given", "evidence": "the given is empty"}
			]}`, 900, 90))

			got, err := review.Review(context.Background(), model, sharedSpecNames, "shop.emod")
			require.NoError(t, err)

			require.Equal(t, review.Report{
				Findings: []review.Finding{{
					Entry:      diagnostic.Entry{Filename: "shop.emod", Line: 22, Column: 12, Message: "the spec refuses a cart that nothing closed", Severity: diagnostic.Info, RuleName: "ai/spec-history-gap"},
					Element:    review.Element{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Remove Item"},
					Confidence: 0.7,
					Direction:  "add the event that closes the cart to the given",
					Evidence:   "the given is empty",
				}},
				Usage:          llm.Usage{InputTokens: 900, OutputTokens: 90},
				Threshold:      0.7,
				BelowThreshold: 0,
			}, got)
		})

		t.Run("sixteen findings on one element keep the order of the answer, after a finding that the source declares first", func(t *testing.T) {
			var findings, expected []string
			for hundredths := 51; hundredths <= 66; hundredths++ {
				confidence := strconv.FormatFloat(float64(hundredths)/100, 'f', -1, 64)
				findings = append(findings, `{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": `+confidence+`, "direction": "a direction", "evidence": "an evidence"}`)
				expected = append(expected, "83:15 "+confidence)
			}
			findings = append(findings, `{"rule_id": "ai/weak-naming", "message": "a message", "element": {"kind": "command", "name": "StartSubscription", "scope": ""}, "severity": "info", "confidence": 0.5, "direction": "a direction", "evidence": "an evidence"}`)
			model := llm.NewFake(answer(`{"findings": [`+strings.Join(findings, ", ")+`]}`, 5200, 900))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.0))
			require.NoError(t, err)

			positions := make([]string, len(got.Findings))
			for i, finding := range got.Findings {
				positions[i] = fmt.Sprintf("%d:%d %v", finding.Line, finding.Column, finding.Confidence)
			}
			require.Equal(t, append([]string{"15:15 0.5"}, expected...), positions)
		})

		t.Run("an answer with no finding gives an empty list of findings and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": []}`, 5200, 14))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 14}, Threshold: 0.7, BelowThreshold: 0}, got)
		})
	})

	t.Run("schema", func(t *testing.T) {
		t.Run("an answer with one finding whose values are outside the review passes the schema", func(t *testing.T) {
			err := schemaOf(t).Check(`{"findings": [{"rule_id": "ai/dcb-boundary-mismatch", "message": "a message", "element": {"kind": "screen", "name": "BillingPage", "scope": ""}, "severity": "critical", "confidence": 1.5, "direction": "a direction", "evidence": "an evidence"}]}`)

			require.NoError(t, err)
		})

		t.Run("an answer whose text key holds another JSON type fails the schema", func(t *testing.T) {
			for name, text := range map[string]string{
				"a message that is a number": `{"findings": [{"rule_id": "ai/missing-event", "message": 83, "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "a direction", "evidence": "an evidence"}]}`,
				"a kind that is a list":      `{"findings": [{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": ["command"], "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "a direction", "evidence": "an evidence"}]}`,
			} {
				require.Error(t, schemaOf(t).Check(text), name)
			}
		})

		t.Run("each object of the schema allows no other property and requires each property that it lists", func(t *testing.T) {
			var objects []map[string]any
			for _, node := range nodesOf(schemaOf(t).Document()) {
				if node["type"] == "object" {
					objects = append(objects, node)
				}
			}

			require.Len(t, objects, 3)
			for _, object := range objects {
				properties, ok := object["properties"].(map[string]any)
				require.True(t, ok, "the object %v lists no properties", object)
				names := make([]any, 0, len(properties))
				for name := range properties {
					names = append(names, name)
				}
				require.Equal(t, false, object["additionalProperties"])
				require.ElementsMatch(t, names, object["required"])
			}
		})

		t.Run("the schema holds no enum, no length keyword and no numeric bound", func(t *testing.T) {
			nodes := nodesOf(schemaOf(t).Document())

			require.True(t, slices.ContainsFunc(nodes, func(node map[string]any) bool { return node["type"] == "number" }), "the walk does not reach the confidence of a finding")
			for _, node := range nodes {
				for _, keyword := range []string{"enum", "const", "maxItems", "minItems", "maxLength", "minLength", "pattern", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"} {
					require.NotContains(t, node, keyword)
				}
			}
		})
	})

	t.Run("form", func(t *testing.T) {
		for name, text := range map[string]string{
			"an answer that is not JSON":            "The model has no problem of meaning.",
			"JSON followed by text":                 `{"findings": []} and no more`,
			"an answer with no list of findings":    `{}`,
			"a findings value that is not a list":   `{"findings": {"rule_id": "ai/missing-event"}}`,
			"a finding with no evidence":            `{"findings": [{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "a direction"}]}`,
			"a finding with a key outside the form": `{"findings": [{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "a direction", "evidence": "an evidence", "line": 83}]}`,
			"an element with no scope":              `{"findings": [{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": "command", "name": "ChargeSubscription"}, "severity": "warning", "confidence": 0.86, "direction": "a direction", "evidence": "an evidence"}]}`,
			"a message that is not a string":        `{"findings": [{"rule_id": "ai/missing-event", "message": 83, "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": 0.86, "direction": "a direction", "evidence": "an evidence"}]}`,
			"a confidence that is not a number":     `{"findings": [{"rule_id": "ai/missing-event", "message": "a message", "element": {"kind": "command", "name": "ChargeSubscription", "scope": ""}, "severity": "warning", "confidence": "high", "direction": "a direction", "evidence": "an evidence"}]}`,
		} {
			t.Run(name+" gives an error that says the answer is not a list of findings, the tokens of the call and no findings", func(t *testing.T) {
				model := llm.NewFake(answer(text, 5200, 30))

				got, err := review.Review(context.Background(), model, billing(t), billingFile)

				require.ErrorContains(t, err, "not a list of findings")
				require.Equal(t, review.Report{Usage: llm.Usage{InputTokens: 5200, OutputTokens: 30}}, got)
			})
		}
	})

	t.Run("values", func(t *testing.T) {
		t.Run("a finding with a rule ID outside the eleven review rules is dropped, and a finding of a review rule stays", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/dcb-boundary-mismatch", "command", "ChargeSubscription", "warning", "0.9"),
				findingText("ai/dcb-tag-without-concern", "event", "SubscriptionCharged", "warning", "0.9"),
				findingText("state-obsession", "event", "SubscriptionPaused", "warning", "0.9"),
				findingText("ai/unknown-rule", "command", "PauseSubscription", "warning", "0.9"),
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.8"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command StartSubscription warning 0.8"}, summaries(got.Findings))
		})

		t.Run("a finding on an element of each of the ten kinds stays", func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("testdata", "lending.emod"))
			require.NoError(t, err)
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-slice", "translation", "SupplierFeed", "info", "0.9"),
				findingText("ai/missing-slice", "automation", "OverdueRecaller", "info", "0.9"),
				findingText("ai/missing-slice", "view", "LoansView", "info", "0.9"),
				findingText("ai/missing-slice", "spec", "borrows a free copy", "info", "0.9"),
				findingText("ai/missing-slice", "invariant", "OneDeskPerReader", "info", "0.9"),
				findingText("ai/missing-slice", "event", "TitleAdded", "info", "0.9"),
				findingText("ai/missing-slice", "command", "AddTitle", "info", "0.9"),
				findingText("ai/missing-slice", "slice", "Add Title", "info", "0.9"),
				findingText("ai/missing-slice", "aggregate", "Title", "info", "0.9"),
				findingText("ai/missing-slice", "context", "Catalogue", "info", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, string(source), "lending.emod")
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-slice context Catalogue info 0.9",
				"ai/missing-slice aggregate Title info 0.9",
				"ai/missing-slice slice Add Title info 0.9",
				"ai/missing-slice command AddTitle info 0.9",
				"ai/missing-slice event TitleAdded info 0.9",
				"ai/missing-slice invariant OneDeskPerReader info 0.9",
				"ai/missing-slice spec borrows a free copy info 0.9",
				"ai/missing-slice view LoansView info 0.9",
				"ai/missing-slice automation OverdueRecaller info 0.9",
				"ai/missing-slice translation SupplierFeed info 0.9",
			}, summaries(got.Findings))
		})

		t.Run("a finding on a screen that the model declares, or on the model, is dropped, and the other findings stay", func(t *testing.T) {
			source := strings.Replace(billing(t), "context \"Billing\" {", "screen \"BillingPage\" {\n}\n\ncontext \"Billing\" {", 1)
			model := llm.NewFake(answer(answerOf(
				findingText("ai/weak-naming", "screen", "BillingPage", "info", "0.9"),
				findingText("ai/boundary-smell", "model", "Subscription Billing", "warning", "0.9"),
				findingText("ai/boundary-smell", "aggregate", "Subscription", "warning", "0.7"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, billingFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/boundary-smell aggregate Subscription warning 0.7"}, summaries(got.Findings))
		})

		t.Run("a finding with a confidence outside 0.0 to 1.0 is dropped, and the findings at 0.0 and 1.0 stay", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "1.01"),
				findingText("ai/missing-event", "command", "PauseSubscription", "warning", "-0.01"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.0"),
				findingText("ai/hollow-event", "event", "SubscriptionCharged", "warning", "1.0"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.0))
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-event command ChargeSubscription warning 0",
				"ai/hollow-event event SubscriptionCharged warning 1",
			}, summaries(got.Findings))
		})

		t.Run("a finding that the answer marks error has the severity warning, and warning and info keep theirs", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "error", "0.9"),
				findingText("ai/missing-event", "command", "PauseSubscription", "warning", "0.9"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "info", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-event command StartSubscription warning 0.9",
				"ai/missing-event command PauseSubscription warning 0.9",
				"ai/missing-event command ChargeSubscription info 0.9",
			}, summaries(got.Findings))
		})

		t.Run("a finding with a severity outside info, warning and error is dropped", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "critical", "0.9"),
				findingText("ai/missing-event", "command", "PauseSubscription", "", "0.9"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command ChargeSubscription warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an answer whose every finding is dropped gives an empty list of findings and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/unknown-rule", "command", "StartSubscription", "warning", "0.9"),
				findingText("ai/missing-event", "command", "ChargeCustomer", "warning", "0.9"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "critical", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 300}, Threshold: 0.7, BelowThreshold: 0}, got)
		})
	})

	t.Run("threshold", func(t *testing.T) {
		t.Run("with a threshold of 0.5, a finding at 0.5 stays and a finding at 0.49 is dropped", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.49"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.5"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.5))
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command ChargeSubscription warning 0.5"}, summaries(got.Findings))
		})

		t.Run("with a threshold of 0.0, each finding that passes the checks stays, one at 0.0 included", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.0"),
				findingText("ai/missing-event", "command", "PauseSubscription", "warning", "0.3"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.69"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.0))
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-event command StartSubscription warning 0",
				"ai/missing-event command PauseSubscription warning 0.3",
				"ai/missing-event command ChargeSubscription warning 0.69",
			}, summaries(got.Findings))
		})

		t.Run("with a threshold of 1.0, only a finding at 1.0 stays", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.99"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "1.0"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(1.0))
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command ChargeSubscription warning 1"}, summaries(got.Findings))
		})

		t.Run("with two thresholds, the last one applies", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.6"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.95), review.WithThreshold(0.5))
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-event command StartSubscription warning 0.6",
				"ai/missing-event command ChargeSubscription warning 0.9",
			}, summaries(got.Findings))
		})

		t.Run("the findings that stay keep the order of their position in the source, with the findings at one position in the order of the answer", func(t *testing.T) {
			var findings []string
			for _, confidence := range []string{"0.91", "0.62", "0.84", "0.69", "0.77", "0.70", "0.95", "0.55", "0.73", "0.88", "0.66", "0.79", "0.71", "0.99", "0.68", "0.82"} {
				findings = append(findings, findingText("ai/missing-event", "command", "ChargeSubscription", "warning", confidence))
			}
			findings = append(findings,
				findingText("ai/weak-naming", "command", "StartSubscription", "info", "0.6"),
				findingText("ai/weak-naming", "command", "StartSubscription", "info", "0.8"),
			)
			model := llm.NewFake(answer(answerOf(findings...), 5200, 900))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			positions := make([]string, len(got.Findings))
			for i, finding := range got.Findings {
				positions[i] = fmt.Sprintf("%d:%d %v", finding.Line, finding.Column, finding.Confidence)
			}
			require.Equal(t, []string{
				"15:15 0.8",
				"83:15 0.91",
				"83:15 0.84",
				"83:15 0.77",
				"83:15 0.7",
				"83:15 0.95",
				"83:15 0.73",
				"83:15 0.88",
				"83:15 0.79",
				"83:15 0.71",
				"83:15 0.99",
				"83:15 0.82",
			}, positions)
		})

		t.Run("the request with no option is the request with a threshold of 0.95", func(t *testing.T) {
			source := billing(t)

			require.Equal(t, requestFor(t, source, billingFile), requestFor(t, source, billingFile, review.WithThreshold(0.95)))
		})

		t.Run("the report gives the threshold that the caller sets", func(t *testing.T) {
			model := llm.NewFake(answer(`{"findings": []}`, 5200, 14))

			got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(0.85))
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 14}, Threshold: 0.85, BelowThreshold: 0}, got)
		})

		t.Run("with no option, the findings at 0.70 and 0.9 stay, the findings at 0.69 and 0.5 are dropped, and 2 are below the threshold", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.69"),
				findingText("ai/missing-event", "command", "PauseSubscription", "warning", "0.5"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.70"),
				findingText("ai/hollow-event", "event", "SubscriptionCharged", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, []string{
				"ai/missing-event command ChargeSubscription warning 0.7",
				"ai/hollow-event event SubscriptionCharged warning 0.9",
			}, summaries(got.Findings))
			require.Equal(t, 2, got.BelowThreshold)
		})

		t.Run("only a finding that passes the checks of its values and of its element counts below the threshold", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/unknown-rule", "command", "StartSubscription", "warning", "0.2"),
				findingText("ai/missing-event", "command", "ChargeCustomer", "warning", "0.3"),
				findingText("ai/missing-event", "command", "PauseSubscription", "critical", "0.4"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "-0.5"),
				findingText("ai/hollow-event", "event", "SubscriptionCharged", "warning", "0.6"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, 1, got.BelowThreshold)
		})

		t.Run("an answer whose every finding is below the threshold gives an empty list of findings, the count, the threshold and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "StartSubscription", "warning", "0.3"),
				findingText("ai/missing-event", "command", "ChargeSubscription", "warning", "0.6"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, billing(t), billingFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 300}, Threshold: 0.7, BelowThreshold: 2}, got)
		})

		for name, threshold := range map[string]float64{
			"1.01":              1.01,
			"-0.01":             -0.01,
			"NaN":               math.NaN(),
			"positive infinity": math.Inf(1),
			"negative infinity": math.Inf(-1),
		} {
			t.Run("a threshold of "+name+" gives an error that names it, an empty report and no request", func(t *testing.T) {
				model := llm.NewFake(answer(`{"findings": []}`, 1, 1))

				got, err := review.Review(context.Background(), model, billing(t), billingFile, review.WithThreshold(threshold))

				require.ErrorContains(t, err, strconv.FormatFloat(threshold, 'g', -1, 64))
				require.Equal(t, review.Report{}, got)
				require.Empty(t, model.Requests())
			})
		}

		t.Run("a threshold outside 0.0 to 1.0 with a source that does not parse gives the error of the threshold, which is not a parse error", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, `command "TakePayment" {`, `command {`, 1)
			_, parseDiagnostics := oracle.Parse(source, "payments.emod")
			require.NotEmpty(t, parseDiagnostics)

			_, err := review.Review(context.Background(), llm.NewFake(), source, "payments.emod", review.WithThreshold(1.5))

			var parseError *review.ParseError
			require.False(t, errors.As(err, &parseError))
			require.ErrorContains(t, err, "1.5")
		})
	})

	t.Run("refusals", func(t *testing.T) {
		t.Run("a source that does not parse gives a parse error with the diagnostics of the parse alone, no findings, no tokens and no request", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, `command "TakePayment" {`, `command {`, 1)
			_, parseDiagnostics := oracle.Parse(source, "payments.emod")
			require.NotEmpty(t, parseDiagnostics)
			require.Greater(t, len(oracle.Check(source, "payments.emod")), len(parseDiagnostics), "the recovered model has no finding of the checks")
			model := llm.NewFake(answer(`{"findings": []}`, 1, 1))

			got, err := review.Review(context.Background(), model, source, "payments.emod")

			var parseError *review.ParseError
			require.True(t, errors.As(err, &parseError))
			require.Equal(t, parseDiagnostics, parseError.Diagnostics)
			require.Equal(t, review.Report{}, got)
			require.Empty(t, model.Requests())
		})

		t.Run("the text of a parse error is each diagnostic of the parse on its own line", func(t *testing.T) {
			source := strings.Replace(strings.Replace(test.BillingPayments, `command "TakePayment" {`, `command {`, 1), `event "PaymentTaken" {`, `event {`, 1)

			_, err := review.Review(context.Background(), llm.NewFake(), source, "payments.emod")

			require.EqualError(t, err, "payments.emod:9: command takes 1 name(s), not 0\npayments.emod:15: event takes 1 name(s), not 0")
		})

		t.Run("a source that parses but whose JSON export fails gives the error of the export, which is not a parse error, no findings, no tokens and no request", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, "      flow = <<-FLOW", `      spec "takes a payment" {
        when = TakePayment({ amount = -007 })
        then = [PaymentTaken({ amount = -007 })]
      }

      flow = <<-FLOW`, 1)
			_, diagnostics := oracle.Parse(source, "payments.emod")
			require.Empty(t, diagnostics)
			model := llm.NewFake(answer(`{"findings": []}`, 1, 1))

			got, err := review.Review(context.Background(), model, source, "payments.emod")

			var parseError *review.ParseError
			require.False(t, errors.As(err, &parseError))
			require.ErrorContains(t, err, `"-007"`)
			require.Equal(t, review.Report{}, got)
			require.Empty(t, model.Requests())
		})
	})

	t.Run("failures", func(t *testing.T) {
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

	t.Run("lint repeats", func(t *testing.T) {
		const ordersFile = "orders.emod"
		orders, err := os.ReadFile(filepath.Join("testdata", ordersFile))
		require.NoError(t, err)
		source := string(orders)

		t.Run("the checks report each lint finding of orders.emod at the name of its element, and nothing at the name of OrderProcessed", func(t *testing.T) {
			diagnostics := oracle.Check(source, ordersFile)

			positions := make([]string, len(diagnostics))
			for i, entry := range diagnostics {
				positions[i] = fmt.Sprintf("%s %d:%d", entry.RuleName, entry.Line, entry.Column)
			}
			require.ElementsMatch(t, []string{
				"left-chair 9:15",
				"spec/command-without-spec 9:15",
				"state-obsession 23:13",
				"clickbait-event 37:13",
				"command-past-tense 52:15",
				"spec/no-rejection-path 52:15",
				"property-sourcing 59:13",
				"command-in-disguise 66:13",
				"view-naming 85:12",
			}, positions)
		})

		for _, related := range []struct{ lintRule, kind, name string }{
			{lintRule: "state-obsession", kind: "event", name: "OrderUpdated"},
			{lintRule: "property-sourcing", kind: "event", name: "OrderStatusChanged"},
			{lintRule: "command-in-disguise", kind: "event", name: "RefundInitiated"},
			{lintRule: "command-past-tense", kind: "command", name: "OrderCancelled"},
			{lintRule: "view-naming", kind: "view", name: "Orders"},
		} {
			t.Run("an ai/weak-naming and an ai/hollow-event finding on the "+related.kind+" "+related.name+", where lint reports "+related.lintRule+", are dropped, and an ai/language-drift finding there stays", func(t *testing.T) {
				model := llm.NewFake(answer(answerOf(
					findingText("ai/weak-naming", related.kind, related.name, "info", "0.9"),
					findingText("ai/hollow-event", related.kind, related.name, "warning", "0.9"),
					findingText("ai/language-drift", related.kind, related.name, "info", "0.9"),
				), 5200, 300))

				got, err := review.Review(context.Background(), model, source, ordersFile)
				require.NoError(t, err)

				require.Equal(t, []string{"ai/language-drift " + related.kind + " " + related.name + " info 0.9"}, summaries(got.Findings))
			})
		}

		t.Run("an ai/hollow-event finding on the event OrderProcessed stays, while lint reports state-obsession at the same column only on OrderUpdated", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/hollow-event", "event", "OrderProcessed", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/hollow-event event OrderProcessed warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an ai/hollow-event finding on the event OrderConfirmed stays, while lint reports clickbait-event on it", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/hollow-event", "event", "OrderConfirmed", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/hollow-event event OrderConfirmed warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an ai/missing-event finding on the command OrderCancelled stays, while lint reports command-past-tense and spec/no-rejection-path on it", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/missing-event", "command", "OrderCancelled", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command OrderCancelled warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an ai/command-overloaded finding on the command PlaceOrder, where lint reports left-chair, is dropped, and an ai/missing-event finding there stays", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/command-overloaded", "command", "PlaceOrder", "warning", "0.9"),
				findingText("ai/missing-event", "command", "PlaceOrder", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/missing-event command PlaceOrder warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an ai/command-overloaded finding on the command OrderCancelled stays, while lint reports command-past-tense and spec/no-rejection-path on it", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/command-overloaded", "command", "OrderCancelled", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/command-overloaded command OrderCancelled warning 0.9"}, summaries(got.Findings))
		})

		t.Run("an ai/weak-naming finding on the command PlaceOrder stays, while lint reports left-chair and spec/command-without-spec on it", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/weak-naming", "command", "PlaceOrder", "info", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, []string{"ai/weak-naming command PlaceOrder info 0.9"}, summaries(got.Findings))
		})

		t.Run("an answer whose every finding repeats a lint finding gives an empty list of findings, the threshold and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/hollow-event", "event", "OrderUpdated", "warning", "0.9"),
				findingText("ai/weak-naming", "view", "Orders", "info", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{Findings: []review.Finding{}, Usage: llm.Usage{InputTokens: 5200, OutputTokens: 300}, Threshold: 0.7, BelowThreshold: 0}, got)
		})

		t.Run("a finding below the threshold that repeats a lint finding counts below the threshold", func(t *testing.T) {
			model := llm.NewFake(answer(answerOf(
				findingText("ai/hollow-event", "event", "OrderUpdated", "warning", "0.5"),
				findingText("ai/missing-event", "command", "PlaceOrder", "warning", "0.9"),
			), 5200, 300))

			got, err := review.Review(context.Background(), model, source, ordersFile)
			require.NoError(t, err)

			require.Equal(t, review.Report{
				Findings: []review.Finding{{
					Entry:      diagnostic.Entry{Filename: "orders.emod", Line: 9, Column: 15, Message: "a message", Severity: diagnostic.Warning, RuleName: "ai/missing-event"},
					Element:    review.Element{Kind: "command", Name: "PlaceOrder"},
					Confidence: 0.9,
					Direction:  "a direction",
					Evidence:   "an evidence",
				}},
				Usage:          llm.Usage{InputTokens: 5200, OutputTokens: 300},
				Threshold:      0.7,
				BelowThreshold: 1,
			}, got)
		})
	})
}

func schemaOf(t *testing.T) *schema.Output {
	t.Helper()
	output, err := schema.Parse(requestFor(t, billing(t), billingFile).Schema)
	require.NoError(t, err)
	return output
}

func nodesOf(node any) []map[string]any {
	var nodes []map[string]any
	switch value := node.(type) {
	case map[string]any:
		nodes = append(nodes, value)
		for _, child := range value {
			nodes = append(nodes, nodesOf(child)...)
		}
	case []any:
		for _, child := range value {
			nodes = append(nodes, nodesOf(child)...)
		}
	}
	return nodes
}

func findingText(ruleID, kind, name, severity, confidence string) string {
	return `{"rule_id": "` + ruleID + `", "message": "a message", "element": {"kind": "` + kind + `", "name": "` + name + `", "scope": ""}, "severity": "` + severity + `", "confidence": ` + confidence + `, "direction": "a direction", "evidence": "an evidence"}`
}

func answerOf(findings ...string) string {
	return `{"findings": [` + strings.Join(findings, ", ") + `]}`
}

func summaries(findings []review.Finding) []string {
	lines := make([]string, len(findings))
	for i, finding := range findings {
		lines[i] = fmt.Sprintf("%s %s %s %s %v", finding.RuleName, finding.Element.Kind, finding.Element.Name, finding.Severity, finding.Confidence)
	}
	return lines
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
