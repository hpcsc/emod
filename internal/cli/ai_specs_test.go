//go:build unit

package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/llm/schema"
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
  },
  {
    "gap": 3,
    "name": "collects a copy the member reserved",
    "given": [{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"events": [
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
      {"name": "ReservationCollected", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}
    ]}
  }
]}`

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

      spec "collects a copy the member reserved" {
        given = [CopyReserved({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then  = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" }), ReservationCollected({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
      }
`

const firstGapOnlyAnswer = `{"specs": [
  {
    "gap": 1,
    "name": "refuses a copy already on loan",
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"rejected": "OneLoanPerCopy"}
  }
]}`

const firstSpecsOfBorrowACopyAnswer = `{"specs": [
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
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006", "dueOn": "2026-12-04"}},
    "then": {"rejected": "FiveLoansPerMember"}
  },
  {
    "gap": 3,
    "name": "borrows a copy no one holds",
    "given": [],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"events": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}]}
  },
  {
    "gap": 4,
    "name": "collects a copy the member reserved",
    "given": [{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"events": [
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
      {"name": "ReservationCollected", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}
    ]}
  }
]}`

const firstSpecsOfReserveACopyAnswer = `{"specs": [
  {
    "gap": 1,
    "name": "refuses a reservation to a member who holds five copies",
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}],
    "when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006"}},
    "then": {"rejected": "FiveLoansPerMember"}
  },
  {
    "gap": 2,
    "name": "reserves a copy on loan to another member",
    "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
    "when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204"}},
    "then": {"events": [{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}]}
  }
]}`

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

const deskUse = `emod = 1

model "Reading Room" {
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk     = "A desk seats at most one reader at any moment"
    OneReleasePerSession = "A session ends once"
  }

  slice "Use a Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId)
      }
    }

    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskReleased]
        where  = tag(session, sessionId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk = deskId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
      }
    }

    event "DeskReleased" {
      tags {
        session = sessionId
      }

      fields {
        sessionId  = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> event:    ReleaseDesk -> DeskReleased
      command -> rejected: ClaimDesk -> OneReaderPerDesk
      command -> rejected: ReleaseDesk -> OneReleasePerSession
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk({ memberId = "M-1042", deskId = "D-7" })
      then = [DeskClaimed({ sessionId = "S-1", deskId = "D-7", memberId = "M-1042" })]
    }

    spec "ends a session" {
      when = ReleaseDesk({ sessionId = "S-1" })
      then = [DeskReleased({ sessionId = "S-1", releasedAt = "2026-12-04T10:00:00Z" })]
    }
  }
}
`

const outsideBoundaryAnswer = `{"specs": [{"gap": 1, "name": "refuses a desk that another reader holds",
  "given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-8", "memberId": "M-2207"}}],
  "when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
  "then": {"rejected": "OneReaderPerDesk"}}]}`

const deskUseAnswer = `{"specs": [
  {
    "gap": 1,
    "name": "refuses a desk that another reader holds",
    "given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-2207"}}],
    "when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
    "then": {"rejected": "OneReaderPerDesk"}
  },
  {
    "gap": 2,
    "name": "refuses a second release of a session",
    "given": [{"name": "DeskReleased", "payload": {"sessionId": "S-1", "releasedAt": null}}],
    "when": {"name": "ReleaseDesk", "payload": {"sessionId": "S-1"}},
    "then": {"rejected": "OneReleasePerSession"}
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

func replaced(t *testing.T, source, old, new string) string {
	t.Helper()

	require.Contains(t, source, old)
	return strings.Replace(source, old, new, 1)
}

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

const borrowsACopyNoOneHoldsSpec = `
      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
      }
`

const reservesACopyOnLoanSpec = `
      spec "reserves a copy on loan to another member" {
        given = [CopyBorrowed]
        when  = ReserveCopy
        then  = [CopyReserved]
      }
`

const reserveACopyBlock = `
      spec "refuses a reservation to a member who holds five copies" {
        given = [CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" }), CopyBorrowed({ memberId = "M-1042" })]
        when  = ReserveCopy({ memberId = "M-1042", copyId = "C-10006" })
        then  = rejected(FiveLoansPerMember)
      }
`

func withWorkedExampleSpecs(t *testing.T, source string) string {
	t.Helper()

	return replaced(t, source, borrowsACopyNoOneHoldsSpec, borrowsACopyNoOneHoldsSpec+workedExampleBlocks)
}

func validateFindings(t *testing.T, path string) []string {
	t.Helper()

	var lintErr *cli.LintError
	require.ErrorAs(t, cli.RunValidate(path, "text"), &lintErr)

	return strings.Split(lintErr.Message, "\n")
}

func lendingWithNoSpec(t *testing.T) string {
	t.Helper()

	source := replaced(t, withGapInReserveACopy(t), `
      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
      }
`, "")
	return replaced(t, source, `
      spec "reserves a copy on loan to another member" {
        given = [CopyBorrowed]
        when  = ReserveCopy
        then  = [CopyReserved]
      }
`, "")
}

func progressLines(output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "slice ") || strings.HasPrefix(line, "  attempt ") {
			lines = append(lines, line)
		}
	}

	return lines
}

func sentEfforts(t *testing.T, gateway *apiGateway) []any {
	t.Helper()

	var efforts []any
	for _, body := range gateway.bodies {
		outputConfig, ok := body["output_config"].(map[string]any)
		require.True(t, ok, "the request must carry output_config")
		efforts = append(efforts, outputConfig["effort"])
	}

	return efforts
}

const deskOccupancyAnswer = `{"specs": [{"gap": 1, "name": "shows the desk that a reader claims",
  "given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042", "claimedAt": null}}],
  "when": null,
  "then": {"view": "DeskOccupancyView"}}]}`

const deskOccupancyBlock = `
    spec "shows the desk that a reader claims" {
      given = [DeskClaimed({ sessionId = "S-1", deskId = "D-7", memberId = "M-1042" })]
      then  = view(DeskOccupancyView)
    }
`

func linesWithPrefix(output, prefix string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, prefix) {
			lines = append(lines, line)
		}
	}

	return lines
}

func addedLines(blocks string) []string {
	var lines []string
	for _, line := range strings.Split(strings.TrimSuffix(blocks, "\n"), "\n") {
		lines = append(lines, "+"+line)
	}

	return lines
}

func requireEnding(t *testing.T, output, ending string) {
	t.Helper()

	require.True(t, strings.HasSuffix(output, ending), "the output must end with %q:\n%s", ending, output)
}

func requireInOrder(t *testing.T, output string, parts ...string) {
	t.Helper()

	rest := output
	for _, part := range parts {
		at := strings.Index(rest, part)
		require.GreaterOrEqual(t, at, 0, "the output must hold %q after the parts before it:\n%s", part, output)
		rest = rest[at+len(part):]
	}
}

func sentSchema(t *testing.T, document any) *schema.Output {
	t.Helper()

	raw, err := json.Marshal(document)
	require.NoError(t, err)
	output, err := schema.Parse(raw)
	require.NoError(t, err)

	return output
}

func docSection(t *testing.T, text, heading, nextHeading string) string {
	t.Helper()

	_, after, found := strings.Cut(text, heading)
	require.True(t, found, "the page must have %q", heading)
	section, _, found := strings.Cut(after, nextHeading)
	require.True(t, found, "the page must have %q after %q", nextHeading, heading)

	return section
}

func words(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func aiSpecsFlags(t *testing.T) []string {
	t.Helper()

	for _, command := range cli.NewApp().Commands {
		if command.Name != "ai" {
			continue
		}
		for _, subcommand := range command.Commands {
			if subcommand.Name == "specs" {
				var names []string
				for _, flag := range subcommand.Flags {
					names = append(names, flag.Names()[0])
				}
				return names
			}
		}
	}
	require.Fail(t, "emod has no command ai specs")

	return nil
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

		t.Run("a model with no gap prints one line that says so, succeeds and sends no request", func(t *testing.T) {
			path := writeTemp(t, "billing.emod", replaced(t, test.BillingPayments, "      FLOW\n    }\n", `      FLOW

      spec "takes a payment" {
        when = TakePayment
        then = [PaymentTaken]
      }
    }
`))
			model := llm.NewFake()

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, "No slice of "+path+" has a gap, so emod makes no model call.\n", output)
			require.Empty(t, model.Requests())
		})

		t.Run("--slice with a slice that has no gap prints one line that says so, succeeds and sends no request", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake()

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, []string{"Reserve a Copy"}, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, "No slice that --slice names has a gap, so emod makes no model call.\n", output)
			require.Empty(t, model.Requests())
		})

		t.Run("emod ai specs passes a --slice name that holds a comma as one name", func(t *testing.T) {
			gateway := withAnthropicGateway(t)
			path := writeTemp(t, "library.emod", replaced(t, test.SpecGapLibraryLending, `slice "Reserve a Copy"`, `slice "Reserve a Copy, Again"`))

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--slice", "Reserve a Copy, Again"))
			})

			require.Equal(t, "No slice that --slice names has a gap, so emod makes no model call.\n", output)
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

		t.Run("--attempts 2 sends at most two requests for a slice whose answers never converge", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(firstGapOnlyAnswer, 10, 5))

			var err error
			captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 2, configLoader(configured, nil), connectTo(model))
			})

			require.Len(t, model.Requests(), 2)
			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
		})

		t.Run("emod ai specs with no --attempts sends three requests for a slice whose answers never converge", func(t *testing.T) {
			gateway := withAnthropicGateway(t, firstGapOnlyAnswer, firstGapOnlyAnswer, firstGapOnlyAnswer, firstGapOnlyAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			var err error
			stderr := captureStderr(t, func() {
				captureStdout(t, func() {
					err = runCommandLine(t, "emod", "ai", "specs", path)
				})
			})

			require.Len(t, gateway.bodies, 3)
			requireExitCode(t, 1, err)
			require.Contains(t, stderr, "AI did not converge for 1 slice")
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

		t.Run("emod ai specs with --effort high sends the effort high in each request, over --ai-effort", func(t *testing.T) {
			gateway := withAnthropicGateway(t, firstGapOnlyAnswer, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--ai-effort", "low", "--effort", "high"))
			})

			require.Equal(t, []any{"high", "high"}, sentEfforts(t, gateway))
		})

		t.Run("emod ai specs with no --effort sends the effort of EMOD_AI_EFFORT", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			t.Setenv("EMOD_AI_EFFORT", "low")
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			require.Equal(t, []any{"low"}, sentEfforts(t, gateway))
		})

		t.Run("emod ai specs with no --effort and no EMOD_AI_EFFORT sends the effort medium", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			require.Equal(t, []any{"medium"}, sentEfforts(t, gateway))
		})
	})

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

	t.Run("progress", func(t *testing.T) {
		t.Run("prints the line of the slice and then the line of its attempt for the answer of the worked example", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, []string{
				`slice "Borrow a Copy": 3 gaps`,
				`  attempt 1: closes 3 gaps, adds no diagnostic`,
			}, progressLines(output))
		})

		t.Run("an answer that closes one gap and adds a warning prints both counts in the singular", func(t *testing.T) {
			path := writeTemp(t, "desks.emod", deskUse)
			model := llm.NewFake(usedAnswer(outsideBoundaryAnswer, 10, 5), usedAnswer(deskUseAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, []string{
				`slice "Use a Desk": 2 gaps`,
				`  attempt 1: closes 1 gap, adds 1 diagnostic`,
				`  attempt 2: closes 2 gaps, adds no diagnostic`,
			}, progressLines(output))
		})

		t.Run("an answer that adds two diagnostics prints their number", func(t *testing.T) {
			path := writeTemp(t, "desks.emod", deskUse)
			twoOutside := replaced(t, outsideBoundaryAnswer, `"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-8", "memberId": "M-2207"}}]`,
				`"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-8", "memberId": "M-2207"}}, {"name": "DeskClaimed", "payload": {"sessionId": "S-2", "deskId": "D-9", "memberId": "M-3301"}}]`)
			model := llm.NewFake(usedAnswer(twoOutside, 10, 5), usedAnswer(deskUseAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Contains(t, progressLines(output), `  attempt 1: closes 1 gap, adds 2 diagnostics`)
		})

		t.Run("an unusable answer prints its reason in the line of its attempt", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer("I cannot write these specs.", 10, 5), usedAnswer(workedExampleAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			lines := progressLines(output)
			require.Len(t, lines, 3)
			require.Equal(t, `slice "Borrow a Copy": 3 gaps`, lines[0])
			require.Regexp(t, `^  attempt 1: the answer is not JSON in the form of the request: \S`, lines[1])
			require.Equal(t, `  attempt 2: closes 3 gaps, adds no diagnostic`, lines[2])
		})

		t.Run("a model with gaps in two slices prints the line of each slice before the lines of its attempts", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(workedExampleAnswer, 10, 5), usedAnswer(reserveACopyAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, []string{
				`slice "Borrow a Copy": 3 gaps`,
				`  attempt 1: closes 1 gap, adds no diagnostic`,
				`  attempt 2: closes 3 gaps, adds no diagnostic`,
				`slice "Reserve a Copy": 1 gap`,
				`  attempt 1: closes 1 gap, adds no diagnostic`,
			}, progressLines(output))
		})

		t.Run("--slice with one of two slices with gaps prints only that slice and sends only its requests", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(reserveACopyAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, []string{"Reserve a Copy"}, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Equal(t, []string{
				`slice "Reserve a Copy": 1 gap`,
				`  attempt 1: closes 1 gap, adds no diagnostic`,
			}, progressLines(output))
			require.Len(t, model.Requests(), 1)
		})
	})

	t.Run("result", func(t *testing.T) {
		t.Run("the answer of the worked example prints the diff of the three specs, the tokens of each call, 3 suggestions and the next step, and succeeds", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 1000, 200), usedAnswer(workedExampleAnswer, 500, 100))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model))
			})

			require.NoError(t, err)
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
			require.Empty(t, linesWithPrefix(output, "-"))
			requireInOrder(t, output,
				"  attempt 2: closes 3 gaps, adds no diagnostic\n",
				"\n@@ ",
				`+      spec "refuses a sixth copy to one member" {`,
				`+      spec "collects a copy the member reserved" {`)
			requireEnding(t, output, "\n\nTokens: 1500 input, 300 output\n3 suggestions.\nRun again with --apply to write them.\n")
		})

		t.Run("the answer for the view gap of a view slice prints the slice with its gap, the attempt that closes it, the diff of its spec block, the tokens, 1 suggestion and the next step, succeeds and leaves the file as it was", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SlicePatternLibraryLending)
			model := llm.NewFake(usedAnswer(deskOccupancyAnswer, 400, 80))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model))
			})

			require.NoError(t, err)
			require.Equal(t, addedLines(deskOccupancyBlock), linesWithPrefix(output, "+"))
			require.Empty(t, linesWithPrefix(output, "-"))
			requireInOrder(t, output,
				"slice \"Desk Occupancy\": 1 gap\n",
				"  attempt 1: closes 1 gap, adds no diagnostic\n",
				"\n@@ ",
				"+      then  = view(DeskOccupancyView)\n")
			requireEnding(t, output, "\nTokens: 400 input, 80 output\n1 suggestion.\nRun again with --apply to write them.\n")
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, test.SlicePatternLibraryLending, string(after))
		})

		t.Run("on a model with no spec, emod ai specs through the Anthropic Messages API prints a line for each slice with its gaps, the diff of the first specs of each command and 6 suggestions, succeeds and leaves the file as it was", func(t *testing.T) {
			withAnthropicGateway(t, firstSpecsOfBorrowACopyAnswer, firstSpecsOfReserveACopyAnswer)
			source := lendingWithNoSpec(t)
			path := writeTemp(t, "library.emod", source)

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			requireInOrder(t, output,
				"slice \"Borrow a Copy\": 4 gaps\n",
				"  attempt 1: closes 4 gaps, adds no diagnostic\n",
				"slice \"Reserve a Copy\": 2 gaps\n",
				"  attempt 1: closes 2 gaps, adds no diagnostic\n",
				"\n@@ ",
				`+      spec "borrows a copy no one holds" {`,
				`+      spec "collects a copy the member reserved" {`,
				`+      spec "reserves a copy on loan to another member" {`,
				"\n6 suggestions.\n")
			require.Len(t, linesWithPrefix(output, `+      spec "`), 6)
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, source, string(after))
		})

		t.Run("on a model with no spec, --slice with one slice prints only that slice and the first specs of its command, and succeeds", func(t *testing.T) {
			gateway := withAnthropicGateway(t, firstSpecsOfBorrowACopyAnswer)
			path := writeTemp(t, "library.emod", lendingWithNoSpec(t))

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--slice", "Borrow a Copy"))
			})

			require.Len(t, gateway.bodies, 1)
			require.Equal(t, []string{"slice \"Borrow a Copy\": 4 gaps", "  attempt 1: closes 4 gaps, adds no diagnostic"}, progressLines(output))
			require.Len(t, linesWithPrefix(output, `+      spec "`), 4)
			require.Contains(t, output, "\n4 suggestions.\n")
		})

		t.Run("the file holds the same bytes after the command, also when every slice converges", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, test.SpecGapLibraryLending, string(after))
		})

		t.Run("one of two slices that does not converge prints the diagnostics of its last attempt, the diff of the other and the next step, and exits 1", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(reserveACopyAnswer, 10, 5))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 2, configLoader(configured, nil), connectTo(model))
			})

			requireInOrder(t, output,
				`slice "Borrow a Copy" has no suggestion after 2 attempts. The last attempt has these diagnostics:`+"\n",
				"  "+path+`:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`+"\n",
				"  "+path+`:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`+"\n",
				"\n@@ ",
				`+      spec "refuses a reservation to a member who holds five copies" {`)
			requireEnding(t, output, "\nTokens: 30 input, 15 output\n1 suggestion.\nRun again with --apply to write them.\n")
			require.NotContains(t, output, `+      spec "refuses a copy already on loan" {`)
			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, "AI did not converge for 1 slice, so emod suggests no spec for it", lintErr.Message)
		})

		t.Run("a slice that does not converge prints each diagnostic of its last attempt on a line of its own", func(t *testing.T) {
			path := writeTemp(t, "desks.emod", deskUse)
			model := llm.NewFake(usedAnswer(outsideBoundaryAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.Error(t, cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(model)))
			})

			block := regexp.MustCompile(`slice "Use a Desk" has no suggestion after 1 attempt\. The last attempt has these diagnostics:\n((?:  .*\n)+)`).FindStringSubmatch(output)
			require.Len(t, block, 2, output)
			diagnosticLines := strings.Split(strings.TrimSuffix(block[1], "\n"), "\n")
			require.Len(t, diagnosticLines, 3)
			require.Regexp(t, `(?m)^  `+regexp.QuoteMeta(path)+`:\d+: \[spec/no-rejection-path\] command "ReleaseDesk" is exercised by specs but none states a rejection$`, block[1])
			require.Regexp(t, `(?m)^  `+regexp.QuoteMeta(path)+`:\d+: \[spec/given-outside-boundary\] given event "DeskClaimed" states deskId "D-8"`, block[1])
			require.Regexp(t, `(?m)^  `+regexp.QuoteMeta(path)+`:\d+: \[flow/rejection-without-spec\] command "ReleaseDesk" can be rejected by invariant "OneReleasePerSession"`, block[1])
		})

		t.Run("two slices that do not converge print no diff, end with 0 suggestions, and the error names both", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer("I cannot write these specs.", 10, 5))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(model))
			})

			require.NotContains(t, output, "@@ ")
			require.Empty(t, linesWithPrefix(output, "+"))
			requireInOrder(t, output,
				`slice "Borrow a Copy" has no suggestion after 1 attempt. The last attempt has these diagnostics:`+"\n",
				`slice "Reserve a Copy" has no suggestion after 1 attempt. The last attempt has these diagnostics:`+"\n")
			requireEnding(t, output, "\n\nTokens: 20 input, 10 output\n0 suggestions.\n")
			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, "AI did not converge for 2 slices, so emod suggests no spec for them", lintErr.Message)
		})

		t.Run("a model call that fails on the second slice prints the diff of the first slice, the tokens, its number of suggestions and the next step, returns the error and leaves the file as it was", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			path := writeTemp(t, "library.emod", source)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 1000, 200))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model))
			})

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			require.ErrorContains(t, err, `"Reserve a Copy"`)
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
			requireInOrder(t, output,
				"  attempt 1: closes 3 gaps, adds no diagnostic\n",
				"\n@@ ")
			requireEnding(t, output, "\nTokens: 1000 input, 200 output\n3 suggestions.\nRun again with --apply to write them.\n")
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			require.Equal(t, source, string(after))
		})

		t.Run("a model call that fails after a slice that does not converge prints the diagnostics of that slice and the tokens, and returns the error of the call, not the error of the slice", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(model))
			})

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			var lintErr *cli.LintError
			require.False(t, errors.As(err, &lintErr), "the error of the failed call must not give way to the error of the slice that does not converge")
			requireInOrder(t, output,
				`slice "Borrow a Copy" has no suggestion after 1 attempt. The last attempt has these diagnostics:`+"\n")
			requireEnding(t, output, "\nTokens: 10 input, 5 output\n0 suggestions.\n")
		})

		t.Run("a model call that fails on the first slice prints no diff and the tokens of the call, and returns the error", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			model := llm.NewBroken().WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model))
			})

			require.ErrorContains(t, err, "the provider is unavailable")
			require.NotContains(t, output, "@@ ")
			require.Contains(t, output, "Tokens: 40 input, 9 output\n")
		})

		t.Run("an unknown --slice prints no token line", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := captureStdout(t, func() {
				require.Error(t, cli.RunAISpecs(context.Background(), path, []string{"Return a Copy"}, 3, configLoader(configured, nil), connectTo(llm.NewFake())))
			})

			require.Empty(t, output)
		})
	})

	t.Run("apply", func(t *testing.T) {
		unformatted := func(t *testing.T) string {
			t.Helper()

			source, found := strings.CutPrefix(test.SpecGapLibraryLending, "emod = 1\n\n")
			require.True(t, found, "the worked example must start with its emod = 1 header")
			return source
		}

		t.Run("--apply on a file that emod fmt would change exits 1, says to run emod fmt first, sends no request and leaves the file as it was", func(t *testing.T) {
			source := unformatted(t)
			path := writeTemp(t, "library.emod", source)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true))
			})

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+" is not formatted, so --apply writes nothing. Run emod fmt "+path+" first.", lintErr.Message)
			require.Empty(t, model.Requests())
			require.Empty(t, output)
			require.Equal(t, source, readFile(t, path))
		})

		t.Run("a file that emod fmt would change gets its request with no --apply", func(t *testing.T) {
			path := writeTemp(t, "library.emod", unformatted(t))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model)))
			})

			require.Len(t, model.Requests(), 1)
		})

		t.Run("with no AI configured, --apply on a file that emod fmt would change prints the setup steps of emod ai, succeeds and connects to no model", func(t *testing.T) {
			path := writeTemp(t, "library.emod", unformatted(t))
			connected := false
			connect := func(context.Context, config.Config) (llm.Model, error) {
				connected = true
				return llm.NewFake(), nil
			}

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(config.Config{}, config.ErrNotConfigured), connect, cli.WithApply(true)))
			})

			require.Contains(t, output, "AI is not configured, so emod runs without it.\n")
			require.False(t, connected)
		})

		t.Run("--apply on the formatted worked example asks the model for the slice Borrow a Copy", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Len(t, model.Requests(), 1)
			require.Contains(t, model.Requests()[0].Messages[0].Content, `slice "Borrow a Copy" {`)
			require.Equal(t, []string{`slice "Borrow a Copy": 3 gaps`, `  attempt 1: closes 3 gaps, adds no diagnostic`}, progressLines(output))
		})

		t.Run("--apply with the answer of the worked example writes its three specs after the spec borrows a copy no one holds, ends its output with the line of the write, and succeeds", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, path))
			requireEnding(t, output, "\nTokens: 10 input, 5 output\n3 suggestions.\nWrote the suggestions into "+path+".\n")
		})

		t.Run("--apply prints the progress lines, the diff and the count that a run with no --apply prints", func(t *testing.T) {
			answers := func() *llm.Fake {
				return llm.NewFake(usedAnswer(firstGapOnlyAnswer, 1000, 200), usedAnswer(workedExampleAnswer, 500, 100))
			}
			untilCount := func(t *testing.T, output string) string {
				t.Helper()

				at := strings.Index(output, "\n3 suggestions.\n")
				require.GreaterOrEqual(t, at, 0, "the output must hold the count:\n%s", output)
				return output[:at+len("\n3 suggestions.\n")]
			}
			plainPath := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			appliedPath := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			plain := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), plainPath, nil, 3, configLoader(configured, nil), connectTo(answers())))
			})
			applied := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), appliedPath, nil, 3, configLoader(configured, nil), connectTo(answers()), cli.WithApply(true)))
			})

			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(applied, "+"))
			require.Equal(t, untilCount(t, plain), untilCount(t, applied))
		})

		t.Run("after --apply with the answer of the worked example, emod validate reports nothing", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))
			require.Error(t, cli.RunValidate(path, "text"), "the worked example must have findings before the run")

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			var validateErr error
			output := captureStdout(t, func() {
				validateErr = cli.RunValidate(path, "text")
			})
			require.NoError(t, validateErr)
			require.Empty(t, output)
		})

		t.Run("--apply with one of two slices that does not converge writes only the spec of the other, exits 1, and emod validate then reports only the findings of the first that the file had before", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			path := writeTemp(t, "library.emod", source)
			before := validateFindings(t, path)
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer(reserveACopyAnswer, 10, 5))

			var err error
			captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 2, configLoader(configured, nil), connectTo(model), cli.WithApply(true))
			})

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, "AI did not converge for 1 slice, so emod suggests no spec for it", lintErr.Message)
			require.Equal(t, replaced(t, source, reservesACopyOnLoanSpec, reservesACopyOnLoanSpec+reserveACopyBlock), readFile(t, path))
			var borrowACopy, reserveACopy []string
			for _, finding := range before {
				if strings.Contains(finding, `"ReserveCopy"`) {
					reserveACopy = append(reserveACopy, finding)
				} else {
					borrowACopy = append(borrowACopy, finding)
				}
			}
			require.Len(t, borrowACopy, 4)
			require.Len(t, reserveACopy, 2)
			require.Equal(t, borrowACopy, validateFindings(t, path))
		})

		t.Run("--apply with two slices that do not converge leaves the file with its bytes, and its output ends with 0 suggestions", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			path := writeTemp(t, "library.emod", source)
			model := llm.NewFake(usedAnswer(firstGapOnlyAnswer, 10, 5), usedAnswer("I cannot write these specs.", 10, 5))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 1, configLoader(configured, nil), connectTo(model), cli.WithApply(true))
			})

			var lintErr *cli.LintError
			require.ErrorAs(t, err, &lintErr)
			require.Equal(t, "AI did not converge for 2 slices, so emod suggests no spec for them", lintErr.Message)
			require.Equal(t, source, readFile(t, path))
			requireEnding(t, output, "\n\nTokens: 20 input, 10 output\n0 suggestions.\n")
		})

		t.Run("--apply on a model with no gap leaves the file with its bytes and sends no request", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			source = replaced(t, source, reservesACopyOnLoanSpec, reservesACopyOnLoanSpec+reserveACopyBlock)
			source = withWorkedExampleSpecs(t, source)
			path := writeTemp(t, "library.emod", source)
			model := llm.NewFake()

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Equal(t, "No slice of "+path+" has a gap, so emod makes no model call.\n", output)
			require.Empty(t, model.Requests())
			require.Equal(t, source, readFile(t, path))
		})

		t.Run("--apply with a model call that fails on the second slice writes the three specs of the first slice, prints their diff and returns the error of the call", func(t *testing.T) {
			source := withGapInReserveACopy(t)
			path := writeTemp(t, "library.emod", source)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 1000, 200))

			var err error
			output := captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true))
			})

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			require.ErrorContains(t, err, `"Reserve a Copy"`)
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
			require.Equal(t, withWorkedExampleSpecs(t, source), readFile(t, path))
		})

		edits := []struct {
			name string
			text func(t *testing.T) string
		}{
			{name: "another model", text: func(*testing.T) string { return test.BillingPayments }},
			{name: "a text of the same length", text: func(t *testing.T) string {
				edited := replaced(t, test.SpecGapLibraryLending, `model "Library Lending"`, `model "Library Loaning"`)
				require.Len(t, edited, len(test.SpecGapLibraryLending))
				return edited
			}},
			{name: "only the start of the text that emod read", text: func(*testing.T) string {
				return test.SpecGapLibraryLending[:len(test.SpecGapLibraryLending)/2]
			}},
			{name: "the text that emod read with one line added at its end", text: func(*testing.T) string {
				return test.SpecGapLibraryLending + "# an edit after the read\n"
			}},
		}
		for _, edit := range edits {
			t.Run("a file that holds "+edit.name+" after emod read it keeps that text, and --apply exits 1 and says that the file changed after it prints the diff and the count", func(t *testing.T) {
				path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
				edited := edit.text(t)
				model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))
				connect := func(context.Context, config.Config) (llm.Model, error) {
					require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
					return model, nil
				}

				var err error
				output := captureStdout(t, func() {
					err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect, cli.WithApply(true))
				})

				var lintErr *cli.LintError
				require.ErrorAs(t, err, &lintErr)
				require.Equal(t, 1, lintErr.ExitCode)
				require.Equal(t, path+" changed after emod read it, so --apply writes nothing. Run the command again.", lintErr.Message)
				require.Equal(t, edited, readFile(t, path))
				require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
				requireEnding(t, output, "\n3 suggestions.\n")
				require.Empty(t, linesWithPrefix(output, "Wrote"))
			})
		}

		t.Run("a file that is written again with the bytes that emod read is not a change, and --apply writes the three specs of the worked example", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))
			connect := func(context.Context, config.Config) (llm.Model, error) {
				require.NoError(t, os.WriteFile(path, []byte(test.SpecGapLibraryLending), 0o644))
				return model, nil
			}

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect, cli.WithApply(true)))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, path))
		})

		t.Run("a model call that fails after a slice converged, on a file that changed after emod read it, returns the error of the call and the message of the changed file, and the file keeps its text", func(t *testing.T) {
			path := writeTemp(t, "library.emod", withGapInReserveACopy(t))
			edited := withGapInReserveACopy(t) + "# an edit after the read\n"
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))
			connect := func(context.Context, config.Config) (llm.Model, error) {
				require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
				return model, nil
			}

			var err error
			captureStdout(t, func() {
				err = cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connect, cli.WithApply(true))
			})

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			require.ErrorContains(t, err, `"Reserve a Copy"`)
			require.ErrorContains(t, err, path+" changed after emod read it, so --apply writes nothing. Run the command again.")
			require.Equal(t, edited, readFile(t, path))
		})

		t.Run("--apply keeps the mode 0640 of the file", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			require.NoError(t, os.Chmod(path, 0o640))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, path))
			info, err := os.Stat(path)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0o640), info.Mode().Perm())
		})

		t.Run("--apply through a symbolic link writes the specs into the file that the link names, and the link stays a link", func(t *testing.T) {
			target := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			link := filepath.Join(t.TempDir(), "link.emod")
			require.NoError(t, os.Symlink(target, link))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), link, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, target))
			info, err := os.Lstat(link)
			require.NoError(t, err)
			require.Equal(t, os.ModeSymlink, info.Mode().Type())
		})

		t.Run("--apply writes the specs into each hard link of the file", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			other := filepath.Join(t.TempDir(), "other.emod")
			require.NoError(t, os.Link(path, other))
			model := llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5))

			captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(model), cli.WithApply(true)))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, other))
		})

		t.Run("emod ai specs --apply on a file that its owner cannot write exits 1 with an error that names the path, and leaves the file with its bytes and its mode", func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root writes a file whatever its mode")
			}
			withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			require.NoError(t, os.Chmod(path, 0o400))

			var err error
			stderr := captureStderr(t, func() {
				captureStdout(t, func() {
					err = runCommandLine(t, "emod", "ai", "specs", path, "--apply")
				})
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, "writing "+path+": permission denied\n")
			require.Equal(t, test.SpecGapLibraryLending, readFile(t, path))
			info, statErr := os.Stat(path)
			require.NoError(t, statErr)
			require.Equal(t, os.FileMode(0o400), info.Mode().Perm())
		})

		t.Run("emod ai specs --apply through the Anthropic Messages API writes the three specs of the worked example into the file", func(t *testing.T) {
			withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--apply"))
			})

			require.Equal(t, withWorkedExampleSpecs(t, test.SpecGapLibraryLending), readFile(t, path))
		})

		t.Run("emod ai specs --apply on a file that emod fmt would change exits 1 with the message on stderr and sends no request", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", unformatted(t))

			var err error
			stderr := captureStderr(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", path, "--apply")
			})

			requireExitCode(t, 1, err)
			require.Contains(t, stderr, path+" is not formatted, so --apply writes nothing. Run emod fmt "+path+" first.")
			require.Empty(t, gateway.bodies)
		})
	})

	t.Run("request", func(t *testing.T) {
		t.Run("emod ai specs through the Anthropic Messages API sends one request with the schema of the slice and the effort, and prints the diff of the three specs", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path, "--effort", "high"))
			})

			require.Len(t, gateway.bodies, 1)
			outputConfig, ok := gateway.bodies[0]["output_config"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, "high", outputConfig["effort"])
			format, ok := outputConfig["format"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, "json_schema", format["type"])
			sent := sentSchema(t, format["schema"])
			require.NoError(t, sent.Check(workedExampleAnswer))
			require.Error(t, sent.Check(reserveACopyAnswer))
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
			requireEnding(t, output, "\nTokens: 1000 input, 200 output\n3 suggestions.\nRun again with --apply to write them.\n")
		})

		t.Run("emod ai specs through the OpenAI chat API sends the schema as response_format and prints the notice of the tested tier", func(t *testing.T) {
			withoutAISettings(t)
			gateway := newChatGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path,
					"--ai-provider", "openai",
					"--ai-model", "llama3.1",
					"--ai-endpoint", gateway.server.URL+"/v1",
				))
			})

			require.Equal(t, []string{"/v1/chat/completions"}, gateway.paths)
			responseFormat, ok := gateway.bodies[0]["response_format"].(map[string]any)
			require.True(t, ok, "the request must carry response_format")
			require.Equal(t, "json_schema", responseFormat["type"])
			jsonSchema, ok := responseFormat["json_schema"].(map[string]any)
			require.True(t, ok)
			sent := sentSchema(t, jsonSchema["schema"])
			require.NoError(t, sent.Check(workedExampleAnswer))
			require.Error(t, sent.Check(reserveACopyAnswer))
			require.Contains(t, output, "Notice: emod tests its AI features on Claude through the anthropic provider.")
			require.Equal(t, addedLines(workedExampleBlocks), linesWithPrefix(output, "+"))
		})

		t.Run("an answer that does not conform to the schema fails attempt 1, and the second request holds the reason", func(t *testing.T) {
			gateway := withAnthropicGateway(t, `{"specs": [{"gap": 3}]}`, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			lines := progressLines(output)
			require.Len(t, lines, 3)
			reason, found := strings.CutPrefix(lines[1], "  attempt 1: ")
			require.True(t, found, lines[1])
			require.Contains(t, reason, "the structured output does not conform to the request schema")
			require.Equal(t, "  attempt 2: closes 3 gaps, adds no diagnostic", lines[2])
			require.Len(t, gateway.bodies, 2)
			retry := wireMessages(t, gateway.bodies[1])
			require.Equal(t, "user", retry[len(retry)-1].Role)
			require.Contains(t, retry[len(retry)-1].Content, reason)
		})

		t.Run("the user turn holds each line of the slice with gaps and no spec of the other slice", func(t *testing.T) {
			gateway := withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})

			require.Len(t, gateway.bodies, 1)
			turn := wireMessages(t, gateway.bodies[0])[0].Content
			start := strings.Index(test.SpecGapLibraryLending, `    slice "Borrow a Copy" {`)
			end := strings.Index(test.SpecGapLibraryLending, "\n\n    slice \"Reserve a Copy\" {")
			require.Positive(t, start)
			require.Greater(t, end, start)
			for _, line := range strings.Split(test.SpecGapLibraryLending[start:end], "\n") {
				require.Contains(t, turn, line)
			}
			require.NotContains(t, turn, `spec "reserves a copy on loan to another member"`)
			require.NotContains(t, turn, `spec "refuses a reservation to a member who holds five copies"`)
			require.NotContains(t, turn, "when  = ReserveCopy")
		})
	})

	t.Run("docs", func(t *testing.T) {
		const readme = "../../README.md"
		const aiPage = "../../site/content/docs/ai.md"

		t.Run("the README lists emod ai specs in its table of commands with --apply, and says neither that it never changes the file nor a word that limits it to rejection specs", func(t *testing.T) {
			row := regexp.MustCompile("(?m)^\\| `emod ai specs` \\| (\\S.*) \\|$").FindStringSubmatch(readFile(t, readme))

			require.Len(t, row, 2)
			require.Contains(t, row[1], "`--apply`")
			require.NotContains(t, row[1], "never changes")
			require.NotContains(t, strings.ToLower(row[1]), "rejection")
		})

		t.Run("the AI page lists emod ai specs with --apply among the commands that use AI, does not say that it never changes the file, and its introduction counts no two commands", func(t *testing.T) {
			introduction := docSection(t, readFile(t, aiPage), "emod can call a language model.", "## Choose a provider")

			row := regexp.MustCompile("(?m)^\\| `emod ai specs` \\| (\\S.*) \\|$").FindStringSubmatch(introduction)
			require.Len(t, row, 2)
			require.Contains(t, row[1], "`--apply`")
			require.NotContains(t, row[1], "never changes")
			require.NotContains(t, strings.ToLower(row[1]), "rejection")
			require.NotContains(t, words(introduction), "Two commands")
		})

		t.Run("the flag table of the section of emod ai specs has a row for each flag that the command declares, and the section gives its exit codes with --apply on a file that is not formatted or that changed, and with a --format other than text or json", func(t *testing.T) {
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")

			flags := aiSpecsFlags(t)
			require.ElementsMatch(t, []string{"slice", "attempts", "effort", "apply", "format"}, flags)
			for _, flag := range flags {
				require.Regexp(t, "(?m)^\\| `--"+regexp.QuoteMeta(flag)+"(?: [^`]*)?` \\| ", section, "the flag table of the section must have a row for --%s", flag)
			}
			require.Regexp(t, `(?m)^\| 0 \| Each slice with a gap converges, the model has no gap, or AI is not configured \|$`, section)
			require.Regexp(t, `(?m)^\| 1 \| .*does not converge.*does not parse.*`+"`--slice`"+`.* \|$`, section)
			require.Regexp(t, `(?m)^\| 1 \| .*`+"`--apply`"+` gets a file that is not formatted, that changed after emod read it.* \|$`, section)
			require.Regexp(t, `(?m)^\| 1 \| .*`+"`--format` names a format other than `text` or `json`"+`.* \|$`, section)
		})

		t.Run("the paragraph of --apply in the section of emod ai specs says once each that it needs a formatted file, makes its own calls, adds only spec blocks, writes nothing on a changed file, and which findings the first specs of a model cause", func(t *testing.T) {
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")
			paragraph := regexp.MustCompile("(?s)\n\n(With `--apply`, the command writes .*?)\n\n").FindStringSubmatch(section)
			require.Len(t, paragraph, 2, "the section must have a paragraph that starts with: With `--apply`, the command writes")
			text := words(paragraph[1])

			for _, token := range []string{"emod fmt", "changed after emod read it", "its own calls", "spec/command-without-spec", "spec/no-rejection-path"} {
				require.Equal(t, 1, strings.Count(text, token), "the paragraph of --apply must name %s once", token)
			}
			for _, sentence := range []string{
				"When it is not, the command makes no call and asks you to run `emod fmt` first.",
				"The command makes its own calls, so the specs that it writes can differ from the diff of an earlier run with no `--apply`.",
				"The write adds only the new `spec` blocks.",
				"The command writes nothing when the file changed after emod read it",
				"`emod validate` reports no diagnostic that the file did not have before, and no finding of a gap that a suggestion closed.",
				"The lint can then report `spec/command-without-spec` for each command of the other slices.",
				"It can also report `spec/no-rejection-path` for a command whose first specs state no rejection.",
			} {
				require.Contains(t, text, sentence)
			}
			require.NotContains(t, words(section), "never changes the file")
		})

		t.Run("the section of emod ai specs names each rule whose finding makes a gap once, at the start of an item of its list", func(t *testing.T) {
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")

			for _, rule := range []string{"flow/rejection-without-spec", "spec/invariant-never-exercised", "spec/no-rejection-path", "spec/outcome-without-spec", "spec/command-without-spec"} {
				items := regexp.MustCompile("(?m)^- `"+regexp.QuoteMeta(rule)+"`: ").FindAllString(section, -1)
				require.Len(t, items, 1, "the list of findings must name %s once", rule)
			}
		})

		t.Run("the section of emod ai specs says once each that a view gap takes a view outcome and an automation gap a command outcome or none on an every schedule, and that no lint rule reports them", func(t *testing.T) {
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")
			paragraph := words(docSection(t, section, "A slice that holds no spec also has a gap", "emod sends one call for each slice with a gap."))

			for _, token := range []string{"`view(<view>)`", "`command(<command>)`", "`every` schedule", "No lint rule reports these gaps", "is a failed attempt"} {
				require.Equal(t, 1, strings.Count(paragraph, token), "the paragraph on the gaps of views and automations must say %s once", token)
			}
		})

		t.Run("the section of emod ai specs says once that each command of a model with no specs gets the gaps of its first specs, and in one sentence each which three findings of first specs do not stop a slice", func(t *testing.T) {
			section := words(docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app"))

			for _, token := range []string{
				"In a model with no specs, the lint reports no `spec/command-without-spec` finding",
				"An answer that gives such an outcome gap no spec is also a failed attempt",
				"Three findings that the first specs of a command cause do not stop a slice",
				"also gets these outcome gaps when a spec of another slice exercises it",
				"The first specs of the command then make the lint report `spec/outcome-without-spec` for that entry",
				"make the lint report `spec/command-without-spec` for each command of the other slices",
				"When none of the first specs of a command states a rejection, the lint reports `spec/no-rejection-path`",
			} {
				require.Equal(t, 1, strings.Count(section, token), "the section of emod ai specs must say once: %s", token)
			}
		})

		t.Run("the section of emod ai specs says once that a model call that fails keeps the suggestions of the slices before it, and its row of exit code 1 names a model call that fails", func(t *testing.T) {
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")

			require.Equal(t, 1, strings.Count(words(section), "When a model call fails, the command still prints the suggestions of the slices that end before that call"))
			require.Regexp(t, `(?m)^\| 1 \| .*a model call fails.* \|$`, section)
		})

		t.Run("the example of the section of emod ai specs shows each line that the worked example prints through the Anthropic Messages API, in order with the token line, and ends with the next step", func(t *testing.T) {
			withAnthropicGateway(t, workedExampleAnswer)
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			output := captureStdout(t, func() {
				require.NoError(t, runCommandLine(t, "emod", "ai", "specs", path))
			})
			section := docSection(t, readFile(t, aiPage), "## Suggest specs", "## Set up AI in the desktop app")
			example := regexp.MustCompile("(?s)```text\n(.*?)\n```").FindStringSubmatch(section)
			require.Len(t, example, 2, "the section must show an example in a text block")
			exampleLines := strings.Split(example[1], "\n")

			tokenLine := regexp.MustCompile(`^Tokens: \d+ input, \d+ output$`)
			next := 0
			for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
				matches := func(shown string) bool {
					return strings.TrimRight(shown, " ") == strings.TrimRight(line, " ")
				}
				if strings.HasPrefix(line, "Tokens: ") {
					matches = tokenLine.MatchString
				}
				found := slices.IndexFunc(exampleLines[next:], matches)
				require.GreaterOrEqual(t, found, 0, "the example must show the line %q after the lines before it", line)
				next += found + 1
			}
			require.Contains(t, exampleLines, `slice "Borrow a Copy": 3 gaps`)
			require.Equal(t, []string{"3 suggestions.", "Run again with --apply to write them."}, exampleLines[len(exampleLines)-2:])
		})

		t.Run("the paragraph of emod ai specs on the data that leaves the machine names each item that a call sends", func(t *testing.T) {
			leaves := docSection(t, readFile(t, aiPage), "## Data that leaves your machine", "## Tested and compatible models")
			paragraph := regexp.MustCompile("(?s)(?:^|\\n)(`emod ai specs` sends .*?)(?:\\n\\n|$)").FindStringSubmatch(leaves)
			require.Len(t, paragraph, 2, "the section on the data that leaves your machine must have a paragraph that starts with `emod ai specs` sends")
			sent := words(paragraph[1])

			for _, item := range []string{
				"the names of the context and the aggregate of the slice",
				"the source of the slice",
				"its description, its comments",
				"the specs that the slice already has",
				"its gaps",
				"the path of the file",
				"each invariant in scope with its statement",
				"the boundary",
				"the event and the outcome events of each outcome gap",
				"the view of each view gap",
				"the automation of each automation gap with its on event or its schedule",
				"the views of the view gaps",
				"the commands that the automations issue",
				"the whole declaration of each event and command that the slice can name",
				"its description, the comments inside it",
				"its declared fields",
				"the tags of each event in a DCB context",
				"each earlier answer and its diagnostics",
			} {
				require.Equal(t, 1, strings.Count(sent, item), "the paragraph of emod ai specs must say once that a call sends %s", item)
			}
			require.Equal(t, 1, strings.Count(sent, "From the other slices, it holds no declaration of the view that an automation reads"),
				"the paragraph of emod ai specs must say once that a call sends no declaration of the view that an automation reads from another slice")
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
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(llm.NewFake(usedAnswer(workedExampleAnswer, 500, 100))), cli.WithFormat("json")))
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
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(llm.NewFake()), cli.WithFormat("json")))
			})
			example := regexp.MustCompile("(?s)A model with no gap gets no call.*?```json\n(.*?)\n```").FindStringSubmatch(jsonSubsection(t))
			require.Len(t, example, 2, "the subsection must show the document of a model with no gap in a json block")

			var shown map[string]any
			require.NoError(t, json.Unmarshal([]byte(example[1]), &shown))
			require.Equal(t, requireOneDocument(t, stdout), shown)
		})
	})

	t.Run("notice", func(t *testing.T) {
		t.Run("a model of the openai provider prints the notice of the tested tier that emod ai prints", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)
			openAI := config.Config{Provider: "openai", Model: "gpt-test", CheapModel: "gpt-test", Effort: llm.EffortMedium}

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(openAI, nil), connectTo(llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5)))))
			})

			require.Contains(t, output, "Notice: emod tests its AI features on Claude through the anthropic provider.")
		})

		t.Run("a model of the anthropic provider prints no notice", func(t *testing.T) {
			path := writeTemp(t, "library.emod", test.SpecGapLibraryLending)

			output := captureStdout(t, func() {
				require.NoError(t, cli.RunAISpecs(context.Background(), path, nil, 3, configLoader(configured, nil), connectTo(llm.NewFake(usedAnswer(workedExampleAnswer, 10, 5)))))
			})

			require.Contains(t, output, `slice "Borrow a Copy": 3 gaps`)
			require.NotContains(t, output, "Notice:")
		})
	})

	t.Run("help", func(t *testing.T) {
		t.Run("emod ai specs --help lists --slice, --attempts with its default, --effort, --apply and --format with its default", func(t *testing.T) {
			var err error
			stdout := captureStdout(t, func() {
				err = runCommandLine(t, "emod", "ai", "specs", "--help")
			})

			require.NoError(t, err)
			require.Regexp(t, `(?m)^[ \t]+emod ai specs \[options\] <file>$`, stdout)
			require.Contains(t, stdout, "Suggest the specs that each slice lacks and print them as a diff; --apply writes them into the file")
			require.Regexp(t, `(?m)^[ \t]+--slice string \[ --slice string \][ \t]+Suggest specs only for this slice`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--attempts int[ \t]+The most attempts for each slice \(default: 3\)$`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--effort string[ \t]+Effort level of the calls: .*wins over --ai-effort`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--apply[ \t]+Write the suggestions of each slice that converges into the file; the file must be formatted`, stdout)
			require.Regexp(t, `(?m)^[ \t]+--format string[ \t]+Output format \(text\|json\) \(default: "text"\)$`, stdout)
		})

		t.Run("emod ai --help lists specs as a command of ai", func(t *testing.T) {
			var err error
			stdout := captureStdout(t, func() {
				err = runCommandLine(t, "emod", "ai", "--help")
			})

			require.NoError(t, err)
			require.Regexp(t, `(?m)^\s+specs\s+Suggest the specs that each slice lacks`, stdout)
		})
	})

	t.Run("json", testAISpecsJSON)
}
