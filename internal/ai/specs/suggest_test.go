//go:build unit

package specs_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/ai/specs"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const filename = "library.emod"

const workedExample = `{"specs": [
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

const firstGapOnly = `{"specs": [
  {
    "gap": 1,
    "name": "refuses a copy already on loan",
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"rejected": "OneLoanPerCopy"}
  }
]}`

const lastSpecOfBorrowACopy = `        then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
      }
`

const workedExampleBlocks = `
      spec "refuses a copy already on loan" {
        given = [CopyBorrowed({ memberId = "M-2207", copyId = "C-93204" })]
        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then  = rejected(OneLoanPerCopy)
      }

      spec "refuses a sixth copy to one member" {
        given = [CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" })]
        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-10006", dueOn = "2026-12-04" })
        then  = rejected(FiveLoansPerMember)
      }
`

const membershipAggregate = `
  aggregate "Membership" {
    invariants {
      OneCardPerMember = "A member holds one library card"
    }

    slice "Issue a Card" {
      command "IssueCard" {
        fields {
          memberId = required(string)
        }
      }

      event "CardIssued" {
        fields {
          memberId = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    IssueCard -> CardIssued
        command -> rejected: IssueCard -> OneCardPerMember
      FLOW

      spec "issues a first card" {
        when = IssueCard({ memberId = "M-1042" })
        then = [CardIssued({ memberId = "M-1042" })]
      }

      spec "refuses a second card" {
        given = [CardIssued({ memberId = "M-1042" })]
        when  = IssueCard({ memberId = "M-1042" })
        then  = rejected(OneCardPerMember)
      }
    }
  }
`

func answer(text string) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}
}

func request(source string, attempts int) specs.Request {
	return specs.Request{Source: source, Filename: filename, MaxAttempts: attempts}
}

func replaced(t *testing.T, text, old, new string) string {
	t.Helper()
	require.Contains(t, text, old)
	return strings.Replace(text, old, new, 1)
}

func withMembership(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SpecGapLibraryLending, "  }\n}\n", "  }\n"+membershipAggregate+"}\n")
}

func withBorrowCopyField(t *testing.T, field string) string {
	t.Helper()
	return replaced(t, test.SpecGapLibraryLending, "          dueOn    = required(date)\n        }\n      }\n\n      event \"CopyBorrowed\"",
		"          dueOn    = required(date)\n"+field+"\n        }\n      }\n\n      event \"CopyBorrowed\"")
}

const reserveACopyAnswer = `{"specs": [{"gap": 1, "name": "refuses a reservation to a member who holds five copies",
  "given": [
    {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
    {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
    {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
    {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}},
    {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}
  ],
  "when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006"}},
  "then": {"rejected": "FiveLoansPerMember"}}]}`

func withGapInReserveACopy(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SpecGapLibraryLending, `
      spec "refuses a reservation to a member who holds five copies" {
        given = [CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed]
        when  = ReserveCopy
        then  = rejected(FiveLoansPerMember)
      }
`, "")
}

func withoutRejectionEntries(t *testing.T) string {
	t.Helper()
	source := replaced(t, test.SpecGapLibraryLending,
		"        command -> rejected: BorrowCopy -> OneLoanPerCopy\n        command -> rejected: BorrowCopy -> FiveLoansPerMember\n", "")
	source = replaced(t, source, "        command -> rejected: ReserveCopy -> FiveLoansPerMember\n",
		"        command -> rejected: ReserveCopy -> OneLoanPerCopy\n        command -> rejected: ReserveCopy -> FiveLoansPerMember\n")
	return replaced(t, source, `      spec "refuses a reservation to a member who holds five copies" {`,
		`      spec "refuses a reservation of a copy that the member holds" {
        given = [CopyBorrowed]
        when  = ReserveCopy
        then  = rejected(OneLoanPerCopy)
      }

      spec "refuses a reservation to a member who holds five copies" {`)
}

func schemaSent(t *testing.T, source string) *schema.Output {
	t.Helper()
	model := llm.NewFake(answer(workedExample))

	_, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(source, 1))
	require.NoError(t, err)

	require.Len(t, model.Requests(), 1)
	output, err := schema.Parse(model.Requests()[0].Schema)
	require.NoError(t, err)
	return output
}

func reportedLines(entries []*diagnostic.Entry) []string {
	var lines []string
	for _, entry := range entries {
		lines = append(lines, entry.String())
	}
	return lines
}

func lines(text, prefix string) []string {
	var matching []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			matching = append(matching, line)
		}
	}
	return matching
}

func stringField(name, value string) *ast.PayloadField {
	return &ast.PayloadField{Name: name, Value: value, Kind: ast.StringLiteral}
}

func TestSuggest(t *testing.T) {
	t.Run("result", func(t *testing.T) {
		t.Run("the answer of the worked example converges at attempt 1 with one request, and its slice holds the two specs", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 1)
			require.Len(t, result.Slices, 1)
			slice := result.Slices[0]
			require.Equal(t, "Borrow a Copy", slice.Name)
			require.True(t, slice.Converged)
			require.Equal(t, 1, slice.Attempts)
			require.Empty(t, slice.Diagnostics)
			sixthCopyHistory := &ast.SpecElement{Name: "CopyBorrowed", Payload: []*ast.PayloadField{stringField("memberId", "M-1042")}}
			require.Equal(t, []*ast.Spec{
				{
					Name:  "refuses a copy already on loan",
					Given: []*ast.SpecElement{{Name: "CopyBorrowed", Payload: []*ast.PayloadField{stringField("memberId", "M-2207"), stringField("copyId", "C-93204")}}},
					When:  &ast.SpecElement{Name: "BorrowCopy", Payload: []*ast.PayloadField{stringField("memberId", "M-1042"), stringField("copyId", "C-93204"), stringField("dueOn", "2026-12-04")}},
					Then:  &ast.ThenRejected{InvariantName: "OneLoanPerCopy"},
				},
				{
					Name:  "refuses a sixth copy to one member",
					Given: []*ast.SpecElement{sixthCopyHistory, sixthCopyHistory, sixthCopyHistory, sixthCopyHistory, sixthCopyHistory},
					When:  &ast.SpecElement{Name: "BorrowCopy", Payload: []*ast.PayloadField{stringField("memberId", "M-1042"), stringField("copyId", "C-10006"), stringField("dueOn", "2026-12-04")}},
					Then:  &ast.ThenRejected{InvariantName: "FiveLoansPerMember"},
				},
			}, slice.Specs)
			require.Equal(t, llm.Usage{InputTokens: 10, OutputTokens: 5}, result.Usage)
		})

		t.Run("the source holds the two spec blocks at the end of the slice, and the diff only adds their lines", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Equal(t, replaced(t, test.SpecGapLibraryLending, lastSpecOfBorrowACopy, lastSpecOfBorrowACopy+workedExampleBlocks), result.Source)
			require.Empty(t, lines(result.Diff, "-"))
			var added []string
			for _, line := range strings.Split(strings.TrimSuffix(workedExampleBlocks, "\n"), "\n") {
				added = append(added, "+"+line)
			}
			require.Equal(t, added, lines(result.Diff, "+"))
		})

		t.Run("a payload states its fields in the declared order, keeps the digits of a number and the kind of each literal, and leaves out a null", func(t *testing.T) {
			source := withBorrowCopyField(t, "          renewals = optional(int)\n          fee      = optional(decimal)\n          returned = optional(bool)")
			shuffled := replaced(t, workedExample,
				`"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				`"given": [
      {"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}},
      {"name": "ReservationCollected", "payload": {"copyId": "C-93204", "memberId": "M-1042", "reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40"}}
    ],
    "when": {"name": "BorrowCopy", "payload": {"returned": true, "fee": 12.50, "dueOn": "2026-12-04", "copyId": null, "renewals": 2, "memberId": "M-1042"}}`)
			shuffled = replaced(t, shuffled,
				`"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006", "dueOn": "2026-12-04"}}`,
				`"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "returned": false}}`)
			model := llm.NewFake(answer(shuffled))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(source, 1))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			suggested := result.Slices[0].Specs
			require.Equal(t, []*ast.PayloadField{
				stringField("memberId", "M-1042"),
				stringField("dueOn", "2026-12-04"),
				{Name: "renewals", Value: "2", Kind: ast.IntegerLiteral},
				{Name: "fee", Value: "12.50", Kind: ast.DecimalLiteral},
				{Name: "returned", Value: "true", Kind: ast.BooleanLiteral},
			}, suggested[0].When.Payload)
			require.Equal(t, []*ast.PayloadField{
				stringField("reservationId", "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40"),
				stringField("memberId", "M-1042"),
				stringField("copyId", "C-93204"),
			}, suggested[0].Given[1].Payload)
			require.Equal(t, []*ast.PayloadField{
				stringField("memberId", "M-1042"),
				{Name: "returned", Value: "false", Kind: ast.BooleanLiteral},
			}, suggested[1].When.Payload)
			require.Contains(t, result.Source, `when  = BorrowCopy({ memberId = "M-1042", dueOn = "2026-12-04", renewals = 2, fee = 12.50, returned = true })`)
		})

		t.Run("a payload field that the element does not declare goes to the check, after the declared fields in the order of its name", func(t *testing.T) {
			undeclared := replaced(t, workedExample,
				`"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				`"when": {"name": "BorrowCopy", "payload": {"zone": "Z", "memberId": "M-1042", "loanId": "L-1", "branch": "B", "desk": "D"}}`)
			model := llm.NewFake(answer(undeclared))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
			require.NoError(t, err)

			require.False(t, result.Slices[0].Converged)
			require.Equal(t, []string{
				`library.emod:53: payload field "branch" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "desk" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "loanId" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "zone" is not declared on command "BorrowCopy"`,
			}, reportedLines(result.Slices[0].Diagnostics))
		})

		t.Run("a gap of a command with no rejection spec takes a spec that names any invariant of its scope", func(t *testing.T) {
			oneSpec := `{"specs": [{"gap": 1, "name": "refuses a sixth copy to one member",
				"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}],
				"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006", "dueOn": "2026-12-04"}},
				"then": {"rejected": "FiveLoansPerMember"}}]}`
			model := llm.NewFake(answer(oneSpec))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(withoutRejectionEntries(t), 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Len(t, result.Slices[0].Gaps, 1)
			output, err := schema.Parse(model.Requests()[0].Schema)
			require.NoError(t, err)
			require.NoError(t, output.Check(oneSpec))
			require.NoError(t, output.Check(replaced(t, oneSpec, `"FiveLoansPerMember"`, `"OneLoanPerCopy"`)))
			require.Regexp(t, `(?m)^Gap 1\b.*\bOneLoanPerCopy\b.*\bFiveLoansPerMember\b`, model.Requests()[0].Messages[0].Content)
		})

		t.Run("an answer that closes one gap of the two does not converge, keeps no spec and reports the finding of the open gap", func(t *testing.T) {
			model := llm.NewFake(answer(firstGapOnly), answer(firstGapOnly))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 2))
			require.NoError(t, err)

			slice := result.Slices[0]
			require.False(t, slice.Converged)
			require.Equal(t, 2, slice.Attempts)
			require.Empty(t, slice.Specs)
			require.Equal(t, []string{
				`library.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
			}, reportedLines(slice.Diagnostics))
			require.Empty(t, result.Source)
			require.Empty(t, result.Diff)
		})

		t.Run("an answer that closes both gaps converges at attempt 1 in a source with a finding outside the gaps", func(t *testing.T) {
			source := withMembership(t)
			require.Contains(t, reportedLines(oracle.Check(source, filename)),
				`library.emod:99: [clickbait-event] event "CardIssued" has a single ID field "memberId"; consider adding domain-relevant fields or inlining the identifier`)
			model := llm.NewFake(answer(workedExample))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(source, 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 1, result.Slices[0].Attempts)
			require.Contains(t, result.Source, `spec "refuses a sixth copy to one member"`)
		})

		t.Run("an answer that is not JSON fails its attempt with the reason", func(t *testing.T) {
			model := llm.NewFake(answer("I cannot write these specs."), answer(workedExample))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 2, result.Slices[0].Attempts)
			require.Contains(t, model.Requests()[1].Messages[2].Content, "not JSON")
		})

		t.Run("returns the error of a failed model call with the usage of the call", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, llm.Usage{InputTokens: 40, OutputTokens: 9}, result.Usage)
		})

		t.Run("each slice with a gap gets its own request, and the source holds the specs of each slice", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample), answer(reserveACopyAnswer))

			result, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(withGapInReserveACopy(t), 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			require.NotContains(t, model.Requests()[1].Messages[0].Content, "OneLoanPerCopy")
			var names []string
			for _, slice := range result.Slices {
				require.True(t, slice.Converged, slice.Name)
				names = append(names, slice.Name)
			}
			require.Equal(t, []string{"Borrow a Copy", "Reserve a Copy"}, names)
			require.Contains(t, result.Source, `spec "refuses a sixth copy to one member"`)
			require.Contains(t, result.Source, `spec "refuses a reservation to a member who holds five copies"`)
			require.Equal(t, llm.Usage{InputTokens: 20, OutputTokens: 10}, result.Usage)
		})
	})

	t.Run("request", func(t *testing.T) {
		t.Run("each request holds the effort given and the schema of the slice", func(t *testing.T) {
			model := llm.NewFake(answer(firstGapOnly), answer(workedExample))

			_, err := specs.Suggest(context.Background(), model, llm.EffortHigh, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			for _, sent := range model.Requests() {
				require.Equal(t, llm.EffortHigh, sent.Effort)
				output, err := schema.Parse(sent.Schema)
				require.NoError(t, err)
				require.NoError(t, output.Check(workedExample))
				require.Error(t, output.Check(`{"specs": [{"gap": 3}]}`))
			}
		})

		t.Run("the user turn names the slice, and numbers each gap from 1 with its command and its invariant", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			_, err := specs.Suggest(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Len(t, model.Requests()[0].Messages, 1)
			require.Equal(t, "user", model.Requests()[0].Messages[0].Role)
			turn := model.Requests()[0].Messages[0].Content
			require.Contains(t, turn, "Borrow a Copy")
			require.Regexp(t, `(?m)^Gap 1\b.*\bBorrowCopy\b.*\bOneLoanPerCopy\b`, turn)
			require.Regexp(t, `(?m)^Gap 2\b.*\bBorrowCopy\b.*\bFiveLoansPerMember\b`, turn)
		})
	})

	t.Run("schema", func(t *testing.T) {
		t.Run("passes the answer of the worked example", func(t *testing.T) {
			require.NoError(t, schemaSent(t, withMembership(t)).Check(workedExample))
		})

		for _, tc := range []struct {
			name     string
			old, new string
		}{
			{
				name: "fails a when that names a command of no gap",
				old:  `"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				new:  `"when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
			},
			{
				name: "fails a rejected that names an invariant of no gap",
				old:  `"rejected": "OneLoanPerCopy"`,
				new:  `"rejected": "OneCardPerMember"`,
			},
			{
				name: "fails a given that names an event of no boundary",
				old:  `"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]`,
				new:  `"given": [{"name": "CardIssued", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]`,
			},
			{
				name: "fails a payload that names a field that the element does not declare",
				old:  `"dueOn": "2026-12-04"}}`,
				new:  `"dueOn": "2026-12-04", "loanId": "L-1"}}`,
			},
			{
				name: "fails a key that the form does not have",
				old:  `"then": {"rejected": "OneLoanPerCopy"}`,
				new:  `"then": {"rejected": "OneLoanPerCopy"}, "notes": "a guess"`,
			},
			{
				name: "fails a gap number that the slice does not have",
				old:  `"gap": 2`,
				new:  `"gap": 3`,
			},
			{
				name: "fails a name that is not a string",
				old:  `"name": "refuses a copy already on loan"`,
				new:  `"name": 7`,
			},
			{
				name: "fails a given that is not a list",
				old:  `"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]`,
				new:  `"given": {"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}`,
			},
			{
				name: "fails a then that is not an object",
				old:  `"then": {"rejected": "OneLoanPerCopy"}`,
				new:  `"then": "OneLoanPerCopy"`,
			},
			{
				name: "fails specs that are not a list",
				old:  workedExample,
				new:  `{"specs": {}}`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				require.Error(t, schemaSent(t, withMembership(t)).Check(replaced(t, workedExample, tc.old, tc.new)))
			})
		}

		t.Run("each object forbids other properties and requires each of its properties, and nothing bounds a length or a number", func(t *testing.T) {
			var objects int
			var walk func(node any)
			walk = func(node any) {
				switch value := node.(type) {
				case map[string]any:
					for _, bound := range []string{"maxItems", "minItems", "maxLength", "minLength", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"} {
						require.NotContains(t, value, bound)
					}
					if properties, ok := value["properties"].(map[string]any); ok {
						objects++
						require.Equal(t, false, value["additionalProperties"])
						var required []string
						for _, name := range value["required"].([]any) {
							required = append(required, name.(string))
						}
						var names []string
						for name := range properties {
							names = append(names, name)
						}
						require.ElementsMatch(t, names, required)
					}
					for _, child := range value {
						walk(child)
					}
				case []any:
					for _, child := range value {
						walk(child)
					}
				}
			}

			walk(schemaSent(t, test.SpecGapLibraryLending).Document())

			require.Equal(t, 11, objects)
		})

		t.Run("each field takes a literal of its declared type or null", func(t *testing.T) {
			output := schemaSent(t, withBorrowCopyField(t, "          renewals = optional(int)\n          fee      = optional(decimal)\n          returned = optional(bool)\n          shelf    = optional(ShelfCode)"))
			answerWith := func(field, value string) string {
				values := map[string]string{"memberId": "null", "copyId": "null", "dueOn": "null", "renewals": "null", "fee": "null", "returned": "null", "shelf": "null", "reservationId": "null"}
				values[field] = value
				var when []string
				for _, name := range []string{"memberId", "copyId", "dueOn", "renewals", "fee", "returned", "shelf"} {
					when = append(when, strconv.Quote(name)+": "+values[name])
				}
				return `{"specs": [{"gap": 1, "name": "refuses a copy already on loan",
					"given": [{"name": "ReservationCollected", "payload": {"reservationId": ` + values["reservationId"] + `, "memberId": null, "copyId": null}}],
					"when": {"name": "BorrowCopy", "payload": {` + strings.Join(when, ", ") + `}},
					"then": {"rejected": "OneLoanPerCopy"}}]}`
			}

			for _, passing := range []struct{ field, value string }{
				{"dueOn", `"2026-12-04"`},
				{"dueOn", `null`},
				{"reservationId", `"6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40"`},
				{"renewals", `2`},
				{"fee", `12.5`},
				{"fee", `3`},
				{"returned", `true`},
				{"shelf", `"A-1"`},
				{"shelf", `7`},
				{"shelf", `false`},
			} {
				require.NoError(t, output.Check(answerWith(passing.field, passing.value)), "%s = %s", passing.field, passing.value)
			}
			for _, failing := range []struct{ field, value string }{
				{"dueOn", `20261204`},
				{"reservationId", `7`},
				{"renewals", `1.5`},
				{"renewals", `"2"`},
				{"fee", `"12.50"`},
				{"returned", `"yes"`},
				{"shelf", `{}`},
			} {
				require.Error(t, output.Check(answerWith(failing.field, failing.value)), "%s = %s", failing.field, failing.value)
			}
		})
	})
}
