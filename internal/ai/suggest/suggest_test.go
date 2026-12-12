//go:build unit

package suggest_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/ai/suggest"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const filename = "library.emod"

const collectedReservation = `{"name": "ReservationCollected", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}`

const collectsThen = `"then": {"events": [
      {"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
      ` + collectedReservation + `
    ]}`

const collectsAReservedCopy = `{
    "gap": 3,
    "name": "collects a copy the member reserved",
    "given": [{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    ` + collectsThen + `
  }`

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
  },
  ` + collectsAReservedCopy + `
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

const refusalBlocks = `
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

const workedExampleBlocks = refusalBlocks + `
      spec "collects a copy the member reserved" {
        given = [CopyReserved({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
        when  = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then  = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" }), ReservationCollected({ reservationId = "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", memberId = "M-1042", copyId = "C-93204" })]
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

const readingRoom = `emod = 1

model "Reading Room" {
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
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

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk({ memberId = "M-1042", deskId = "D-7" })
      then = [DeskClaimed({ sessionId = "S-1", deskId = "D-7", memberId = "M-1042" })]
    }
  }
}
`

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

const fieldlessRoom = `emod = 1

model "Rooms" {
}

context "Rooms" {
  mode = dcb

  invariants {
    OneClosePerRoom = "A room closes once"
  }

  slice "Close a Room" {
    command "CloseRoom" {
      decides_on {
        events = [RoomOpened]
      }
    }

    event "RoomClosed" {
    }

    flow = <<-FLOW
      command -> event:    CloseRoom -> RoomClosed
      command -> rejected: CloseRoom -> OneClosePerRoom
    FLOW
  }
}
`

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

const reviewMemberLoansAnswer = `{"specs": [{"gap": 1, "name": "lists the copies that a member holds",
  "given": [
    {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    {"name": "CopyReturned", "payload": {"loanId": "L-1", "copyId": "C-93204", "returnedAt": "2026-12-01T10:00:00Z"}}
  ],
  "when": null,
  "then": {"view": "MemberLoansView"}}]}`

const releaseDesk = `
  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        deskId = required(string)
      }
    }

    view "ReleasedDesksView" {
      subscribes = [DeskClaimed]

      fields {
        deskId = required(string)
      }
    }

    flow = <<-FLOW
      command -> rejected: ReleaseDesk -> OneReaderPerDesk
    FLOW
  }
`

const releaseDeskRejection = `{"gap": 1, "name": "refuses to release a desk that a reader holds",
    "given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042", "claimedAt": null}}],
    "when": {"name": "ReleaseDesk", "payload": {"deskId": "D-7"}},
    "then": {"rejected": "OneReaderPerDesk"}}`

const releaseDeskView = `{"gap": 2, "name": "lists a desk that a reader claims",
    "given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042", "claimedAt": null}}],
    "when": null,
    "then": {"view": "ReleasedDesksView"}}`

const remindBorrower = `
    slice "Remind Borrower" {
      automation "RemindOnBorrow" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }
    }
`

const remindBorrowerAnswer = `{"specs": [{"gap": 1, "name": "reminds a member who borrows a copy",
  "given": [{"name": "CopyReturned", "payload": {"loanId": "L-0", "copyId": "C-1", "returnedAt": null}}],
  "when": {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
  "then": {"command": "RemindMember"}}]}`

const remindBorrowerBlock = `
      spec "reminds a member who borrows a copy" {
        given = [CopyReturned({ loanId = "L-0", copyId = "C-1" })]
        when  = CopyBorrowed({ loanId = "L-1", memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then  = command(RemindMember)
      }
`

const recallHourly = `
    slice "Recall Hourly" {
      automation "RecallEachHour" {
        every   = "1h"
        command = RecallCopy
      }
    }
`

const recallHourlyAnswer = `{"specs": [{"gap": 1, "name": "recalls the overdue copies each hour",
  "given": [],
  "when": null,
  "then": {"command": "RecallCopy"}}]}`

const remindSeatedReader = `
  slice "Remind Seated Reader" {
    automation "RemindOnClaim" {
      on      = DeskClaimed
      reads   = MemberLoansView
      command = RemindMember
    }
  }
`

const chaseBorrowedCopy = `
    slice "Chase Borrowed Copy" {
      view "BorrowedCopiesView" {
        subscribes = [CopyBorrowed]
      }

      automation "RemindOnBorrow" {
        on      = CopyBorrowed
        reads   = BorrowedCopiesView
        command = RemindMember
      }
    }
`

const chaseBorrowedCopyAnswer = `{"specs": [
  {"gap": 1, "name": "lists the borrowed copies",
    "given": [{"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}],
    "when": null,
    "then": {"view": "BorrowedCopiesView"}},
  {"gap": 2, "name": "reminds a member who borrows a copy",
    "given": [],
    "when": {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"command": "RemindMember"}}
]}`

const borrowsACopyNoOneHolds = `{
    "gap": 3,
    "name": "borrows a copy no one holds",
    "given": [],
    "when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}},
    "then": {"events": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}]}
  }`

const reservesACopyOnLoan = `{"gap": 2, "name": "reserves a copy on loan to another member",
  "given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}],
  "when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204"}},
  "then": {"events": [{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}]}}`

const theSpecOfBorrowACopy = `
      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
      }
`

func firstSpecsOfBorrowACopy(t *testing.T) string {
	t.Helper()
	return replaced(t, workedExample, collectsAReservedCopy, borrowsACopyNoOneHolds+",\n  "+replaced(t, collectsAReservedCopy, `"gap": 3`, `"gap": 4`))
}

func firstSpecsOfReserveACopy(t *testing.T) string {
	t.Helper()
	return replaced(t, reserveACopyAnswer, `"then": {"rejected": "FiveLoansPerMember"}}]}`, `"then": {"rejected": "FiveLoansPerMember"}}, `+reservesACopyOnLoan+`]}`)
}

func withoutTheSpecOfBorrowACopy(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SpecGapLibraryLending, theSpecOfBorrowACopy, "")
}

func lendingWithNoSpec(t *testing.T) string {
	t.Helper()
	source := replaced(t, withoutTheSpecOfBorrowACopy(t), `
      spec "reserves a copy on loan to another member" {
        given = [CopyBorrowed]
        when  = ReserveCopy
        then  = [CopyReserved]
      }
`, "")
	return replaced(t, source, `
      spec "refuses a reservation to a member who holds five copies" {
        given = [CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed]
        when  = ReserveCopy
        then  = rejected(FiveLoansPerMember)
      }
`, "")
}

func billingWithItsSpec(t *testing.T) string {
	t.Helper()
	return replaced(t, test.BillingPayments, "      FLOW\n    }\n", `      FLOW

      spec "takes a payment" {
        when = TakePayment
        then = [PaymentTaken]
      }
    }
`)
}

func addedLinesOf(blocks string) []string {
	var added []string
	for _, line := range strings.Split(strings.TrimSuffix(blocks, "\n"), "\n") {
		added = append(added, "+"+line)
	}

	return added
}

func messagesOfRule(entries []*diagnostic.Entry, rule string) []string {
	var messages []string
	for _, entry := range entries {
		if entry.RuleName == rule {
			messages = append(messages, entry.Message)
		}
	}

	return messages
}

func exampleSource(t *testing.T, name string) string {
	t.Helper()
	source, err := os.ReadFile("../../../examples/" + name)
	require.NoError(t, err)

	return string(source)
}

func answer(text string) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}
}

func request(source string, maxAttempts int) suggest.Request {
	return suggest.Request{Source: source, Filename: filename, MaxAttemptsPerSlice: maxAttempts}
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

func withOnlyTheOutcomeGap(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SpecGapLibraryLending, lastSpecOfBorrowACopy, lastSpecOfBorrowACopy+refusalBlocks)
}

func withReservationCollectedInAnotherAggregate(t *testing.T) string {
	t.Helper()
	source := replaced(t, test.SpecGapLibraryLending, `      event "ReservationCollected" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }

`, "")
	return replaced(t, source, "  }\n}\n", `  }

  aggregate "Reservation" {
    slice "Collect a Reservation" {
      event "ReservationCollected" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }
    }
  }
}
`)
}

func withReservationCollectedInReserveACopy(t *testing.T) string {
	t.Helper()
	declaration := `      event "ReservationCollected" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }

`
	source := replaced(t, test.SpecGapLibraryLending, declaration, "")
	return replaced(t, source, "      flow = <<-FLOW\n        command -> event:    ReserveCopy -> CopyReserved\n",
		declaration+"      flow = <<-FLOW\n        command -> event:    ReserveCopy -> CopyReserved\n")
}

func systemPromptOf(t *testing.T, source string) string {
	t.Helper()
	model := llm.NewFake(answer(workedExample))

	_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 1))
	require.NoError(t, err)

	require.Len(t, model.Requests(), 1)
	return model.Requests()[0].System
}

func withoutRuleDescriptions(system string) string {
	var kept []string
	for _, line := range strings.Split(system, "\n") {
		if !slices.ContainsFunc(linter.Rules(), func(rule linter.Rule) bool { return strings.HasPrefix(line, "- "+rule.Name+": ") }) {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "\n")
}

func gapBlock(t *testing.T, turn string, number int) []string {
	t.Helper()
	start := strings.Index(turn, "\nGap "+strconv.Itoa(number)+" ")
	require.GreaterOrEqual(t, start, 0, "the user turn has no gap %d", number)
	block := turn[start+1:]
	if end := strings.Index(block, "\n\n"); end >= 0 {
		block = block[:end]
	}

	return strings.Split(strings.TrimSuffix(block, "\n"), "\n")
}

func withoutTheOutcomeSpec(t *testing.T) string {
	t.Helper()
	return replaced(t, workedExample, ",\n  "+collectsAReservedCopy, "")
}

func userTurnOf(t *testing.T, source string) string {
	t.Helper()
	model := llm.NewFake(answer(workedExample))

	_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 1))
	require.NoError(t, err)

	require.NotEmpty(t, model.Requests())
	return model.Requests()[0].Messages[0].Content
}

func readingRoomWithRelease(t *testing.T) string {
	t.Helper()
	source := replaced(t, readingRoom, "        events = [DeskClaimed]\n", "        events = [DeskClaimed, DeskReleased]\n")
	source = replaced(t, source, "    OneReaderPerDesk = \"A desk seats at most one reader at any moment\"\n",
		"    OneReaderPerDesk = \"A desk seats at most one reader at any moment\"\n    SessionEndsOnce  = \"A session ends once\"\n")
	return replaced(t, source, "  }\n}\n", `  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
      command -> rejected: ReleaseDesk -> SessionEndsOnce
    FLOW

    spec "ends a session" {
      when = ReleaseDesk
      then = [DeskReleased]
    }

    spec "refuses a second release of a session" {
      given = [DeskReleased]
      when  = ReleaseDesk
      then  = rejected(SessionEndsOnce)
    }
  }
}
`)
}

func withBorrowRejectionInReserveACopy(t *testing.T, source string) string {
	t.Helper()
	return replaced(t, source, "        command -> rejected: ReserveCopy -> FiveLoansPerMember\n",
		"        command -> rejected: ReserveCopy -> FiveLoansPerMember\n        command -> rejected: BorrowCopy -> OneLoanPerCopy\n")
}

func userTurns(t *testing.T, source string, slices int) []string {
	t.Helper()
	var responses []llm.Response
	for range slices {
		responses = append(responses, answer(workedExample))
	}
	model := llm.NewFake(responses...)

	_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 1))
	require.NoError(t, err)

	var turns []string
	for _, sent := range model.Requests() {
		turns = append(turns, sent.Messages[0].Content)
	}
	require.Len(t, turns, slices)
	return turns
}

func schemaSent(t *testing.T, source string, sliceNames ...string) *schema.Output {
	t.Helper()
	model := llm.NewFake(answer(workedExample))
	sent := request(source, 1)
	sent.Slices = sliceNames

	_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, sent)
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

func thenSchemaOf(output *schema.Output) map[string]any {
	specs := output.Document()["properties"].(map[string]any)["specs"].(map[string]any)
	spec := specs["items"].(map[string]any)

	return spec["properties"].(map[string]any)["then"].(map[string]any)
}

func shapesOf(then map[string]any) (anyOf bool, shapes []string) {
	arms := []any{then}
	if listed, found := then["anyOf"].([]any); found {
		anyOf, arms = true, listed
	}
	for _, arm := range arms {
		for name := range arm.(map[string]any)["properties"].(map[string]any) {
			shapes = append(shapes, name)
		}
	}

	return anyOf, shapes
}

func propertyOf(then map[string]any, shape string) map[string]any {
	for _, arm := range then["anyOf"].([]any) {
		if property, found := arm.(map[string]any)["properties"].(map[string]any)[shape]; found {
			return property.(map[string]any)
		}
	}

	return nil
}

func elementsOf(items map[string]any) []string {
	var elements []string
	for _, element := range items["anyOf"].([]any) {
		properties := element.(map[string]any)["properties"].(map[string]any)
		name := properties["name"].(map[string]any)["enum"].([]any)[0].(string)
		var fields []string
		for field := range properties["payload"].(map[string]any)["properties"].(map[string]any) {
			fields = append(fields, field)
		}
		slices.Sort(fields)
		elements = append(elements, name+"("+strings.Join(fields, ", ")+")")
	}

	return elements
}

func stringField(name, value string) *ast.PayloadField {
	return &ast.PayloadField{Name: name, Value: value, Kind: ast.StringLiteral}
}

func withoutTheSpecOfReviewMemberLoans(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SlicePatternLibraryLending, `

      spec "lists the loans a member holds" {
        then = view(MemberLoansView)
      }`, "")
}

func withSpecOfDeskOccupancy(t *testing.T) string {
	t.Helper()
	return replaced(t, test.SlicePatternLibraryLending, "      }\n    }\n  }\n\n  slice \"Claim Desk\" {",
		"      }\n    }\n"+deskOccupancyBlock+"  }\n\n  slice \"Claim Desk\" {")
}

func withSliceInLoan(t *testing.T, slice string) string {
	t.Helper()
	return replaced(t, withSpecOfDeskOccupancy(t), "    }\n  }\n}\n\ncontext \"Reading Room\" {", "    }\n"+slice+"  }\n}\n\ncontext \"Reading Room\" {")
}

func declarationLines(t *testing.T, source, opening string) []string {
	t.Helper()
	lines := strings.Split(source, "\n")
	start := slices.Index(lines, opening)
	require.GreaterOrEqual(t, start, 0, "the source has no line %q", opening)
	closing := opening[:len(opening)-len(strings.TrimLeft(opening, " "))] + "}"
	length := slices.Index(lines[start:], closing)
	require.Positive(t, length, "the source has no line %q after %q", closing, opening)

	return lines[start : start+length+1]
}

func withReleaseDesk() string {
	return strings.TrimSuffix(test.SlicePatternLibraryLending, "}\n") + releaseDesk + "}\n"
}

func whenSchemaOf(output *schema.Output) map[string]any {
	specs := output.Document()["properties"].(map[string]any)["specs"].(map[string]any)
	spec := specs["items"].(map[string]any)

	return spec["properties"].(map[string]any)["when"].(map[string]any)
}

func whenArms(when map[string]any) []string {
	var arms []string
	for _, arm := range when["anyOf"].([]any) {
		if arm.(map[string]any)["type"] == "null" {
			arms = append(arms, "null")
			continue
		}
		arms = append(arms, elementsOf(map[string]any{"anyOf": []any{arm}})...)
	}

	return arms
}

func schemaObjects(node any) []map[string]any {
	var objects []map[string]any
	switch value := node.(type) {
	case map[string]any:
		objects = append(objects, value)
		for _, child := range value {
			objects = append(objects, schemaObjects(child)...)
		}
	case []any:
		for _, child := range value {
			objects = append(objects, schemaObjects(child)...)
		}
	}

	return objects
}

func TestSpecs(t *testing.T) {
	t.Run("result", func(t *testing.T) {
		t.Run("the answer of the worked example converges at attempt 1 with one request, and its slice holds the three gaps and the three specs", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 1)
			require.Len(t, result.Slices, 1)
			slice := result.Slices[0]
			require.Equal(t, "Borrow a Copy", slice.Name)
			require.True(t, slice.Converged)
			require.Equal(t, 1, slice.Attempts)
			require.Empty(t, slice.Diagnostics)
			var gapKinds []specs.Kind
			for _, gap := range slice.Gaps {
				gapKinds = append(gapKinds, gap.Kind)
			}
			require.Equal(t, []specs.Kind{specs.RejectionWithoutSpec, specs.RejectionWithoutSpec, specs.OutcomeWithoutSpec}, gapKinds)
			reservation := []*ast.PayloadField{
				stringField("reservationId", "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40"),
				stringField("memberId", "M-1042"),
				stringField("copyId", "C-93204"),
			}
			loan := []*ast.PayloadField{stringField("memberId", "M-1042"), stringField("copyId", "C-93204"), stringField("dueOn", "2026-12-04")}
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
				{
					Name:  "collects a copy the member reserved",
					Given: []*ast.SpecElement{{Name: "CopyReserved", Payload: reservation}},
					When:  &ast.SpecElement{Name: "BorrowCopy", Payload: loan},
					Then: &ast.ThenEvents{Events: []*ast.SpecElement{
						{Name: "CopyBorrowed", Payload: loan},
						{Name: "ReservationCollected", Payload: reservation},
					}},
				},
			}, slice.Specs)
			require.Equal(t, llm.Usage{InputTokens: 10, OutputTokens: 5}, result.Usage)
		})

		t.Run("the source holds the three spec blocks at the end of the slice in the order of the answer, and the diff only adds their lines", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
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

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 1))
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

		t.Run("a gap of a command with no rejection spec takes a spec that names any invariant of its scope", func(t *testing.T) {
			answered := `{"specs": [{"gap": 1, "name": "refuses a sixth copy to one member",
				"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-1042", "copyId": null, "dueOn": null}}],
				"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-10006", "dueOn": "2026-12-04"}},
				"then": {"rejected": "FiveLoansPerMember"}}, ` + replaced(t, collectsAReservedCopy, `"gap": 3`, `"gap": 2`) + `]}`
			model := llm.NewFake(answer(answered))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withoutRejectionEntries(t), 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Len(t, result.Slices[0].Gaps, 2)
			output, err := schema.Parse(model.Requests()[0].Schema)
			require.NoError(t, err)
			require.NoError(t, output.Check(answered))
			require.NoError(t, output.Check(replaced(t, answered, `"FiveLoansPerMember"`, `"OneLoanPerCopy"`)))
			require.Regexp(t, `(?m)^Gap 1\b.*\bOneLoanPerCopy\b.*\bFiveLoansPerMember\b`, model.Requests()[0].Messages[0].Content)
		})

		t.Run("an answer that closes one gap of the three does not converge, keeps no spec and reports the findings of the open gaps", func(t *testing.T) {
			model := llm.NewFake(answer(firstGapOnly), answer(firstGapOnly))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 2))
			require.NoError(t, err)

			slice := result.Slices[0]
			require.False(t, slice.Converged)
			require.Equal(t, 2, slice.Attempts)
			require.Empty(t, slice.Specs)
			require.Equal(t, []string{
				`library.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
				`library.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
			}, reportedLines(slice.Diagnostics))
			require.Empty(t, result.Source)
			require.Empty(t, result.Diff)
		})

		t.Run("an answer that gives the outcome gap no spec does not converge, and its last attempt reports the finding of the event of the gap", func(t *testing.T) {
			model := llm.NewFake(answer(withoutTheOutcomeSpec(t)), answer(withoutTheOutcomeSpec(t)))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 2))
			require.NoError(t, err)

			slice := result.Slices[0]
			require.False(t, slice.Converged)
			require.Equal(t, 2, slice.Attempts)
			require.Equal(t, []string{
				`library.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
			}, reportedLines(slice.Diagnostics))
		})

		t.Run("an answer that closes both gaps converges at attempt 1 in a source with a finding outside the gaps", func(t *testing.T) {
			source := withMembership(t)
			require.Contains(t, reportedLines(oracle.Check(source, filename)),
				`library.emod:99: [clickbait-event] event "CardIssued" has a single ID field "memberId"; consider adding domain-relevant fields or inlining the identifier`)
			model := llm.NewFake(answer(workedExample))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 1, result.Slices[0].Attempts)
			require.Contains(t, result.Source, `spec "refuses a sixth copy to one member"`)
		})

		t.Run("a spec name with a double quote and a string with a line break or a template sequence converge, and the specs keep them", func(t *testing.T) {
			quoted := replaced(t, workedExample, `"name": "refuses a copy already on loan"`, `"name": "refuses a \"borrowed\" copy"`)
			quoted = replaced(t, quoted, `"memberId": "M-2207"`, `"memberId": "M-22\n07 ${x} %{y}"`)
			model := llm.NewFake(answer(quoted))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, `refuses a "borrowed" copy`, result.Slices[0].Specs[0].Name)
			require.Equal(t, "M-22\n07 ${x} %{y}", result.Slices[0].Specs[0].Given[0].Payload[0].Value)
		})

		t.Run("a slice with gaps of two commands takes each command and each event of either boundary, and converges with a spec for each", func(t *testing.T) {
			model := llm.NewFake(answer(deskUseAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(deskUse, 1))
			require.NoError(t, err)

			output, err := schema.Parse(model.Requests()[0].Schema)
			require.NoError(t, err)
			require.NoError(t, output.Check(deskUseAnswer))
			require.True(t, result.Slices[0].Converged)
			require.Contains(t, result.Source, `spec "refuses a desk that another reader holds"`)
			require.Contains(t, result.Source, `spec "refuses a second release of a session"`)
		})

		t.Run("an answer that is not JSON fails its attempt with the reason", func(t *testing.T) {
			model := llm.NewFake(answer("I cannot write these suggest."), answer(workedExample))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 2, result.Slices[0].Attempts)
			require.Contains(t, model.Requests()[1].Messages[2].Content, "not JSON")
		})

		t.Run("each slice with a gap gets its own request, and the source holds the specs of each slice", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample), answer(reserveACopyAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withGapInReserveACopy(t), 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			require.Regexp(t, `(?m)^Gap 1\b.*\bBorrowCopy\b`, model.Requests()[0].Messages[0].Content)
			require.NotRegexp(t, `(?m)^Gap \d+\b.*\bReserveCopy\b`, model.Requests()[0].Messages[0].Content)
			require.Regexp(t, `(?m)^Gap 1\b.*\bReserveCopy\b`, model.Requests()[1].Messages[0].Content)
			require.NotRegexp(t, `(?m)^Gap \d+\b.*\bBorrowCopy\b`, model.Requests()[1].Messages[0].Content)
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
		t.Run("in the worked example with no spec, the first specs of each command converge at attempt 1, close each gap, and name each outcome event of their command", func(t *testing.T) {
			model := llm.NewFake(answer(firstSpecsOfBorrowACopy(t)), answer(firstSpecsOfReserveACopy(t)))
			var attempts []suggest.Attempt

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(lendingWithNoSpec(t), 1),
				suggest.WithProgress(func(attempt suggest.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.Equal(t, []suggest.Attempt{
				{Slice: "Borrow a Copy", GapCount: 4, Number: 1, MaxAttempts: 1, Closed: 4},
				{Slice: "Reserve a Copy", GapCount: 2, Number: 1, MaxAttempts: 1, Closed: 2},
			}, attempts)
			var suggested []int
			for _, slice := range result.Slices {
				require.True(t, slice.Converged, slice.Name)
				suggested = append(suggested, len(slice.Specs))
			}
			require.Equal(t, []int{4, 2}, suggested)
			require.Equal(t, 6, strings.Count(result.Source, "\n      spec \""))
			checked := oracle.Check(result.Source, filename)
			require.Empty(t, messagesOfRule(checked, "spec/outcome-without-spec"))
			require.Empty(t, messagesOfRule(checked, "spec/command-without-spec"))
		})

		t.Run("the first spec of a command in a context with no invariant converges at attempt 1, though the source then reports spec/no-rejection-path for the command", func(t *testing.T) {
			placesAnOrder := `{"specs": [{"gap": 1, "name": "places an order",
				"given": [],
				"when": {"name": "PlaceOrder", "payload": {"customerId": "C-1", "orderType": "standard", "total": 120}},
				"then": {"events": [{"name": "OrderPlaced", "payload": {"orderId": "O-1", "customerId": "C-1", "orderType": "standard", "total": 120, "placedAt": "2026-12-01T10:00:00Z"}}]}}]}`
			model := llm.NewFake(answer(placesAnOrder))
			placeOrder := request(exampleSource(t, "dcb_model.emod"), 1)
			placeOrder.Slices = []string{"Place Order"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, placeOrder)
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 1, result.Slices[0].Attempts)
			require.Equal(t, []string{`command "PlaceOrder" is exercised by specs but none states a rejection`},
				messagesOfRule(oracle.Check(result.Source, filename), "spec/no-rejection-path"))
		})

		t.Run("the first spec of a command with no rejection entry in an aggregate with an invariant converges at attempt 1, and the source then has the no-rejection-path gap of the command", func(t *testing.T) {
			hotel, _ := oracle.Parse(exampleSource(t, "specs_hotel.emod"), filename)
			holdsARoom := `{"specs": [{"gap": 1, "name": "holds a room nobody has booked",
				"given": [],
				"when": {"name": "HoldRoom", "payload": {"roomId": "204", "guestName": "Ada Lovelace"}},
				"then": {"events": [{"name": "RoomHeld", "payload": {"holdId": "H-3391", "roomId": "204", "heldAt": "2026-07-30T11:20:00Z"}}]}}]}`
			model := llm.NewFake(answer(holdsARoom))
			holdARoom := request(formatter.Format(test.WithoutSpecs(hotel)), 1)
			holdARoom.Slices = []string{"Hold a Room"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, holdARoom)
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 1, result.Slices[0].Attempts)
			suggested, _ := oracle.Parse(result.Source, filename)
			var kinds []specs.Kind
			for _, gap := range specs.Gaps(suggested) {
				if gap.Slice.Name == "Hold a Room" {
					kinds = append(kinds, gap.Kind)
					require.Equal(t, "HoldRoom", gap.Command.Name)
				}
			}
			require.Equal(t, []specs.Kind{specs.NoRejectionPath}, kinds)
		})

		t.Run("an answer that gives a no-rejection-path gap no spec does not converge, because the finding of a gap is never in the baseline", func(t *testing.T) {
			onlyTheOutcome := `{"specs": [` + replaced(t, collectsAReservedCopy, `"gap": 3`, `"gap": 2`) + `]}`
			model := llm.NewFake(answer(onlyTheOutcome))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withoutRejectionEntries(t), 1))
			require.NoError(t, err)

			require.Equal(t, specs.NoRejectionPath, result.Slices[0].Gaps[0].Kind)
			require.False(t, result.Slices[0].Converged)
			require.Equal(t, []string{
				`library.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
			}, reportedLines(result.Slices[0].Diagnostics))
		})

		t.Run("the answer for the view gap of the slice pattern model converges at attempt 1 with one request, closes its gap, and the source holds its spec block at the end of the slice", func(t *testing.T) {
			model := llm.NewFake(answer(deskOccupancyAnswer))
			var attempts []suggest.Attempt

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SlicePatternLibraryLending, 3),
				suggest.WithProgress(func(attempt suggest.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 1)
			require.Len(t, result.Slices, 1)
			slice := result.Slices[0]
			require.Equal(t, "Desk Occupancy", slice.Name)
			require.True(t, slice.Converged)
			require.Equal(t, 1, slice.Attempts)
			require.Equal(t, []*ast.Spec{{
				Name: "shows the desk that a reader claims",
				Given: []*ast.SpecElement{{Name: "DeskClaimed", Payload: []*ast.PayloadField{
					stringField("sessionId", "S-1"), stringField("deskId", "D-7"), stringField("memberId", "M-1042"),
				}}},
				Then: &ast.ThenView{ViewName: "DeskOccupancyView"},
			}}, slice.Specs)
			require.Equal(t, []suggest.Attempt{{Slice: "Desk Occupancy", GapCount: 1, Number: 1, MaxAttempts: 3, Closed: 1}}, attempts)
			require.Equal(t, withSpecOfDeskOccupancy(t), result.Source)
			require.Empty(t, lines(result.Diff, "-"))
			var added []string
			for _, line := range strings.Split(strings.TrimSuffix(deskOccupancyBlock, "\n"), "\n") {
				added = append(added, "+"+line)
			}
			require.Equal(t, added, lines(result.Diff, "+"))
		})

		t.Run("the answer for the view gap of a slice in an aggregate names each event of its boundary in given and converges at attempt 1", func(t *testing.T) {
			model := llm.NewFake(answer(reviewMemberLoansAnswer), answer(deskOccupancyAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withoutTheSpecOfReviewMemberLoans(t), 3))
			require.NoError(t, err)

			require.Len(t, result.Slices, 2)
			slice := result.Slices[0]
			require.Equal(t, "Review Member Loans", slice.Name)
			require.True(t, slice.Converged)
			require.Equal(t, 1, slice.Attempts)
			require.Equal(t, []*ast.Spec{{
				Name: "lists the copies that a member holds",
				Given: []*ast.SpecElement{
					{Name: "CopyBorrowed", Payload: []*ast.PayloadField{
						stringField("loanId", "L-1"), stringField("memberId", "M-1042"), stringField("copyId", "C-93204"), stringField("dueOn", "2026-12-04"),
					}},
					{Name: "CopyReturned", Payload: []*ast.PayloadField{
						stringField("loanId", "L-1"), stringField("copyId", "C-93204"), stringField("returnedAt", "2026-12-01T10:00:00Z"),
					}},
				},
				Then: &ast.ThenView{ViewName: "MemberLoansView"},
			}}, slice.Specs)
		})

		t.Run("the answer for an automation gap on an event names the on event in when and the command of the automation in then, converges at attempt 1, and the source holds its spec block at the end of the slice", func(t *testing.T) {
			source := withSliceInLoan(t, remindBorrower)
			model := llm.NewFake(answer(remindBorrowerAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3))
			require.NoError(t, err)

			require.Len(t, result.Slices, 1)
			slice := result.Slices[0]
			require.Equal(t, "Remind Borrower", slice.Name)
			require.True(t, slice.Converged)
			require.Equal(t, 1, slice.Attempts)
			require.Equal(t, []*ast.Spec{{
				Name: "reminds a member who borrows a copy",
				Given: []*ast.SpecElement{{Name: "CopyReturned", Payload: []*ast.PayloadField{
					stringField("loanId", "L-0"), stringField("copyId", "C-1"),
				}}},
				When: &ast.SpecElement{Name: "CopyBorrowed", Payload: []*ast.PayloadField{
					stringField("loanId", "L-1"), stringField("memberId", "M-1042"), stringField("copyId", "C-93204"), stringField("dueOn", "2026-12-04"),
				}},
				Then: &ast.ThenCommand{CommandName: "RemindMember"},
			}}, slice.Specs)
			require.Equal(t, replaced(t, source, "        command = RemindMember\n      }\n    }\n  }\n}\n\ncontext",
				"        command = RemindMember\n      }\n"+remindBorrowerBlock+"    }\n  }\n}\n\ncontext"), result.Source)
		})

		t.Run("the answer for an automation gap on a schedule has no when and names the command of the automation in then, and converges at attempt 1", func(t *testing.T) {
			model := llm.NewFake(answer(recallHourlyAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withSliceInLoan(t, recallHourly), 3))
			require.NoError(t, err)

			require.Len(t, result.Slices, 1)
			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 1, result.Slices[0].Attempts)
			require.Equal(t, []*ast.Spec{{
				Name:  "recalls the overdue copies each hour",
				Given: []*ast.SpecElement{},
				Then:  &ast.ThenCommand{CommandName: "RecallCopy"},
			}}, result.Slices[0].Specs)
		})

		t.Run("the first specs of a command converge though the source then reports spec/command-without-spec for a later command of the same slice", func(t *testing.T) {
			source := replaced(t, lendingWithNoSpec(t), "      event \"CopyBorrowed\" {", `      command "WaiveFee" {
      }

      event "CopyBorrowed" {`)
			model := llm.NewFake(answer(firstSpecsOfBorrowACopy(t)))
			borrowACopy := request(source, 1)
			borrowACopy.Slices = []string{"Borrow a Copy"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, borrowACopy)
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, []string{
				`command "WaiveFee" is not exercised by any spec`,
				`command "ReserveCopy" is not exercised by any spec`,
			}, messagesOfRule(oracle.Check(result.Source, filename), "spec/command-without-spec"))
		})

		t.Run("the first spec of a command converges though each event entry of the command whose event only another context declares then reports spec/outcome-without-spec", func(t *testing.T) {
			source := `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow a Copy" {
      command "BorrowCopy" {
        fields {
          copyId = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          copyId = required(string)
          loanId = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> event:    BorrowCopy -> MemberNotified
        command -> event:    BorrowCopy -> FineCharged
      FLOW
    }
  }
}

context "Notices" {
  aggregate "Notice" {
    slice "Notify a Member" {
      command "NotifyMember" {
        fields {
          copyId = required(string)
        }
      }

      event "MemberNotified" {
        fields {
          copyId = required(string)
          sentAt = required(timestamp)
        }
      }

      event "FineCharged" {
        fields {
          copyId = required(string)
          amount = required(int)
        }
      }

      flow = <<-FLOW
        command -> event:    NotifyMember -> MemberNotified
        command -> event:    NotifyMember -> FineCharged
      FLOW
    }
  }
}
`
			borrowsACopy := `{"specs": [{"gap": 1, "name": "borrows a copy", "given": [],
				"when": {"name": "BorrowCopy", "payload": {"copyId": "C-1"}},
				"then": {"events": [{"name": "CopyBorrowed", "payload": {"copyId": "C-1", "loanId": "L-1"}}]}}]}`
			model := llm.NewFake(answer(borrowsACopy))
			borrowACopy := request(source, 1)
			borrowACopy.Slices = []string{"Borrow a Copy"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, borrowACopy)
			require.NoError(t, err)

			require.Len(t, result.Slices[0].Gaps, 1)
			require.True(t, result.Slices[0].Converged)
			require.Equal(t, []string{
				`command "BorrowCopy" can produce event "MemberNotified", but no spec on this slice states that outcome`,
				`command "BorrowCopy" can produce event "FineCharged", but no spec on this slice states that outcome`,
			}, messagesOfRule(oracle.Check(result.Source, filename), "spec/outcome-without-spec"))
		})
	})

	t.Run("request", func(t *testing.T) {
		t.Run("each request holds the effort given and the schema of the slice", func(t *testing.T) {
			model := llm.NewFake(answer(firstGapOnly), answer(workedExample))

			_, err := suggest.Specs(context.Background(), model, llm.EffortHigh, request(test.SpecGapLibraryLending, 3))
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

	})

	t.Run("slices", func(t *testing.T) {
		t.Run("a model with gaps in two slices sends one request for each attempt of each slice, and no request holds the gaps of two slices", func(t *testing.T) {
			model := llm.NewFake(answer(firstGapOnly), answer(workedExample), answer(reserveACopyAnswer))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withGapInReserveACopy(t), 3))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 3)
			for _, sent := range model.Requests()[:2] {
				require.Regexp(t, `(?m)^Gap \d+\b.*\bBorrowCopy\b`, sent.Messages[0].Content)
				require.NotRegexp(t, `(?m)^Gap \d+\b.*\bReserveCopy\b`, sent.Messages[0].Content)
			}
			require.Regexp(t, `(?m)^Gap \d+\b.*\bReserveCopy\b`, model.Requests()[2].Messages[0].Content)
			require.NotRegexp(t, `(?m)^Gap \d+\b.*\bBorrowCopy\b`, model.Requests()[2].Messages[0].Content)
			require.Equal(t, []int{2, 1}, []int{result.Slices[0].Attempts, result.Slices[1].Attempts})
		})

		t.Run("the slices of the request limit the requests to those slices", func(t *testing.T) {
			model := llm.NewFake(answer(reserveACopyAnswer))
			limited := request(withGapInReserveACopy(t), 3)
			limited.Slices = []string{"Reserve a Copy"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, limited)
			require.NoError(t, err)

			require.Len(t, model.Requests(), 1)
			require.Regexp(t, `(?m)^Gap 1\b.*\bReserveCopy\b`, model.Requests()[0].Messages[0].Content)
			require.Len(t, result.Slices, 1)
			require.Equal(t, "Reserve a Copy", result.Slices[0].Name)
		})

		t.Run("a slice name that the model does not declare answers ErrUnknownSlice with the name, and sends no request", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))
			unknown := request(test.SpecGapLibraryLending, 3)
			unknown.Slices = []string{"Borrow a Copy", "Return a Copy"}

			_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, unknown)

			require.ErrorIs(t, err, suggest.ErrUnknownSlice)
			require.ErrorContains(t, err, "Return a Copy")
			require.NotContains(t, err.Error(), "Borrow a Copy")
			require.Empty(t, model.Requests())
		})

		t.Run("a source that does not parse answers an error that holds each of its parse diagnostics, and sends no request", func(t *testing.T) {
			for _, tc := range []struct {
				name        string
				extra       string
				diagnostics int
			}{
				{name: "one parse diagnostic", extra: "foobar {\n}\n", diagnostics: 1},
				{name: "two parse diagnostics", extra: "foobar {\n}\n\nbazqux {\n}\n", diagnostics: 2},
			} {
				t.Run(tc.name, func(t *testing.T) {
					source := test.SpecGapLibraryLending + tc.extra
					_, parseDiagnostics := oracle.Parse(source, filename)
					require.Len(t, parseDiagnostics, tc.diagnostics)
					model := llm.NewFake(answer(workedExample))

					_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3))

					require.Error(t, err)
					for _, entry := range parseDiagnostics {
						require.ErrorContains(t, err, entry.String())
					}
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("a model with no gap, or slices of the request with no gap, make no request and a result with no slice", func(t *testing.T) {
			noGap := request(billingWithItsSpec(t), 3)
			gaplessSlice := request(withMembership(t), 3)
			gaplessSlice.Slices = []string{"Issue a Card"}

			for _, sent := range []suggest.Request{noGap, gaplessSlice} {
				model := llm.NewFake(answer(workedExample))

				result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, sent)
				require.NoError(t, err)

				require.Empty(t, model.Requests())
				require.Empty(t, result.Slices)
				require.Empty(t, result.Source)
			}
		})

		t.Run("with only the slice of the first specs of one command, the slice converges though the source reports spec/command-without-spec for the command of another slice", func(t *testing.T) {
			model := llm.NewFake(answer(firstSpecsOfBorrowACopy(t)))
			borrowACopy := request(lendingWithNoSpec(t), 1)
			borrowACopy.Slices = []string{"Borrow a Copy"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, borrowACopy)
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, []string{`command "ReserveCopy" is not exercised by any spec`},
				messagesOfRule(oracle.Check(result.Source, filename), "spec/command-without-spec"))
		})

		t.Run("a slice that does not converge keeps the relabelled diagnostics of its last attempt, and the source holds the specs of the slice that converges", func(t *testing.T) {
			model := llm.NewFake(
				llm.Response{Text: firstGapOnly, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				llm.Response{Text: reserveACopyAnswer, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			)

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withGapInReserveACopy(t), 1))
			require.NoError(t, err)

			require.False(t, result.Slices[0].Converged)
			require.Empty(t, result.Slices[0].Specs)
			require.Equal(t, []string{
				`library.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
				`library.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
			}, reportedLines(result.Slices[0].Diagnostics))
			require.True(t, result.Slices[1].Converged)
			require.Contains(t, result.Source, `spec "refuses a reservation to a member who holds five copies"`)
			require.NotContains(t, result.Source, `spec "refuses a copy already on loan"`)
			require.Equal(t, llm.Usage{InputTokens: 150, OutputTokens: 27}, result.Usage)
		})

		t.Run("a model call that fails on the second slice stops the run with its error and the name of its slice, and keeps the first slice with its specs, their source and diff, and the usage of both calls", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewFake(llm.Response{Text: workedExample, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}}).
				WithError(unavailable).
				WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})
			source := withGapInReserveACopy(t)

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3))

			require.ErrorIs(t, err, unavailable)
			require.ErrorContains(t, err, `"Reserve a Copy"`)
			require.Len(t, result.Slices, 1)
			require.Equal(t, "Borrow a Copy", result.Slices[0].Name)
			require.True(t, result.Slices[0].Converged)
			require.Len(t, result.Slices[0].Specs, 3)
			require.Equal(t, replaced(t, source, lastSpecOfBorrowACopy, lastSpecOfBorrowACopy+workedExampleBlocks), result.Source)
			require.Equal(t, addedLinesOf(workedExampleBlocks), lines(result.Diff, "+"))
			require.Equal(t, llm.Usage{InputTokens: 140, OutputTokens: 29}, result.Usage)
		})

		t.Run("a model call that fails on the first slice answers a result with no slice, no source and the usage of the call", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withGapInReserveACopy(t), 3))

			require.ErrorIs(t, err, unavailable)
			require.ErrorContains(t, err, `"Borrow a Copy"`)
			require.Equal(t, suggest.Result{Usage: llm.Usage{InputTokens: 40, OutputTokens: 9}}, result)
		})

		t.Run("an attempt bound below 1 answers an error and sends no request", func(t *testing.T) {
			for _, bound := range []int{0, -1} {
				for _, source := range []string{test.SpecGapLibraryLending, test.BillingPayments} {
					model := llm.NewFake(answer(workedExample))

					_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, bound))

					require.ErrorContains(t, err, strconv.Itoa(bound))
					require.Empty(t, model.Requests())
				}
			}
		})
	})

	t.Run("progress", func(t *testing.T) {
		attemptsOf := func(t *testing.T, model llm.Model, source string) []suggest.Attempt {
			t.Helper()
			var attempts []suggest.Attempt

			_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3),
				suggest.WithProgress(func(attempt suggest.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			return attempts
		}

		t.Run("an answer that closes the three gaps reports the slice, its gaps, the attempt and its bound, 3 closed and no added diagnostic", func(t *testing.T) {
			attempts := attemptsOf(t, llm.NewFake(answer(workedExample)), test.SpecGapLibraryLending)

			require.Equal(t, []suggest.Attempt{{Slice: "Borrow a Copy", GapCount: 3, Number: 1, MaxAttempts: 3, Closed: 3}}, attempts)
		})

		t.Run("an answer that closes one gap and adds a warning reports 1 closed and the warning, without the finding of the open gap", func(t *testing.T) {
			outside := `{"specs": [{"gap": 1, "name": "refuses a desk that another reader holds",
				"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-8", "memberId": "M-2207"}}],
				"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
				"then": {"rejected": "OneReaderPerDesk"}}]}`

			attempts := attemptsOf(t, llm.NewFake(answer(outside), answer(deskUseAnswer)), deskUse)

			require.Len(t, attempts, 2)
			require.Equal(t, 1, attempts[0].Closed)
			require.Equal(t, []string{
				`library.emod:79: [spec/given-outside-boundary] given event "DeskClaimed" states deskId "D-8" while command "ClaimDesk"'s when payload states deskId "D-7", so tag "desk" excludes it from the query`,
			}, reportedLines(attempts[0].Added))
			require.Empty(t, attempts[0].UnusableReason)
			require.Equal(t, 2, attempts[1].Closed)
		})

		t.Run("an unusable answer reports its reason and 0 closed", func(t *testing.T) {
			attempts := attemptsOf(t, llm.NewFake(answer("I cannot write these suggest."), answer(workedExample)), test.SpecGapLibraryLending)

			require.Contains(t, attempts[0].UnusableReason, "not JSON")
			require.Equal(t, 0, attempts[0].Closed)
			require.Empty(t, attempts[0].Added)
			require.Empty(t, attempts[1].UnusableReason)
		})

		t.Run("an answer that does not conform to the schema reports its reason and 0 closed, also after a checked attempt", func(t *testing.T) {
			output, err := schema.Parse(json.RawMessage(`{"type": "object", "required": ["specs"]}`))
			require.NoError(t, err)
			notConforming := output.Check(`{}`)
			require.ErrorIs(t, notConforming, schema.ErrNotConforming)

			attempts := attemptsOf(t, llm.NewFake(answer(firstGapOnly)).WithError(notConforming), test.SpecGapLibraryLending)

			require.Len(t, attempts, 3)
			require.Equal(t, 1, attempts[0].Closed)
			require.Empty(t, attempts[0].UnusableReason)
			for _, attempt := range attempts[1:] {
				require.Equal(t, notConforming.Error(), attempt.UnusableReason)
				require.Equal(t, 0, attempt.Closed)
				require.Empty(t, attempt.Added)
			}
		})
	})

	t.Run("prompt", func(t *testing.T) {
		t.Run("the user turn holds each line of the slice as the file writes it, with its description and its specs", func(t *testing.T) {
			source := replaced(t, test.SpecGapLibraryLending, "    slice \"Borrow a Copy\" {\n",
				"    slice \"Borrow a Copy\" {\n      description = \"A member takes a copy home\"\n\n")
			start := strings.Index(source, `    slice "Borrow a Copy" {`)
			end := strings.Index(source, "\n\n    slice \"Reserve a Copy\" {")
			sliceLines := strings.Split(source[start:end], "\n")
			require.Contains(t, sliceLines, `      description = "A member takes a copy home"`)
			require.Contains(t, sliceLines, `      spec "borrows a copy no one holds" {`)

			turnLines := strings.Split(userTurnOf(t, source), "\n")

			for _, line := range sliceLines {
				require.Contains(t, turnLines, line)
			}
		})

		t.Run("the user turn is the one message of the request, and holds each gap with its number, its command, its invariant and its statement, and each of its findings", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
			require.NoError(t, err)

			require.Len(t, model.Requests()[0].Messages, 1)
			require.Equal(t, "user", model.Requests()[0].Messages[0].Role)
			turn := model.Requests()[0].Messages[0].Content
			require.Contains(t, turn, "Borrow a Copy")

			require.Regexp(t, `(?m)^Gap 1\b.*\bBorrowCopy\b.*\bOneLoanPerCopy\b`, turn)
			require.Regexp(t, `(?m)^Gap 2\b.*\bBorrowCopy\b.*\bFiveLoansPerMember\b`, turn)
			require.Contains(t, turn, "A copy is on loan to at most one member at one time")
			require.Contains(t, turn, "A member holds at most five copies at one time")
			for _, finding := range []string{
				`library.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
				`library.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
				`library.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
			} {
				require.Contains(t, turn, finding)
			}
		})

		t.Run("the user turn holds each line of a declaration that another slice writes, and no line of a spec of that slice", func(t *testing.T) {
			turnLines := strings.Split(userTurnOf(t, test.SpecGapLibraryLending), "\n")

			for _, line := range []string{
				`      event "CopyReserved" {`,
				`        fields {`,
				`          reservationId = required(uuid)`,
				`          memberId      = required(string)`,
				`          copyId        = required(string)`,
				`        }`,
				`      }`,
			} {
				require.Contains(t, turnLines, line)
			}
			for _, line := range []string{
				`      spec "reserves a copy on loan to another member" {`,
				`        then  = [CopyReserved]`,
				`      spec "refuses a reservation to a member who holds five copies" {`,
				`        given = [CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed]`,
				`        when  = ReserveCopy`,
			} {
				require.Contains(t, strings.Split(test.SpecGapLibraryLending, "\n"), line)
				require.NotContains(t, turnLines, line)
			}
		})

		t.Run("for a slice of a dcb context, the user turn holds the tags of each event of the boundary and the decides_on of the command", func(t *testing.T) {
			turnLines := strings.Split(userTurnOf(t, readingRoomWithRelease(t)), "\n")

			for _, line := range []string{
				`      decides_on {`,
				`        events = [DeskClaimed, DeskReleased]`,
				`        where  = tag(desk, deskId)`,
				`    event "DeskReleased" {`,
				`      tags {`,
				`        desk   = deskId`,
				`        reader = memberId`,
				`        releasedAt = required(timestamp)`,
			} {
				require.Contains(t, turnLines, line)
			}
		})

		t.Run("the user turn names the scope of the slice and each invariant of the scope with its statement", func(t *testing.T) {
			reserveACopy := userTurns(t, withGapInReserveACopy(t), 2)[1]
			claimDesk := userTurnOf(t, readingRoomWithRelease(t))

			require.Contains(t, reserveACopy, `"Loan"`)
			require.Contains(t, reserveACopy, `"Lending"`)
			require.Contains(t, reserveACopy, "A copy is on loan to at most one member at one time")
			require.Contains(t, claimDesk, `"Reading Room"`)
			require.Contains(t, claimDesk, "A session ends once")
		})

		t.Run("the user turn states the boundary of each gap", func(t *testing.T) {
			claimDesk := userTurnOf(t, readingRoomWithRelease(t))
			after := claimDesk[strings.Index(claimDesk, "\nGap 1 ")+1:]
			gapOfClaimDesk := after[:strings.Index(after+"\n\n", "\n\n")]
			require.Regexp(t, `\bDeskClaimed\b`, gapOfClaimDesk)
			require.Regexp(t, `\bDeskReleased\b`, gapOfClaimDesk)

			turn := userTurnOf(t, deskUse)

			first := turn[strings.Index(turn, "\nGap 1 "):strings.Index(turn, "\nGap 2 ")]
			second := turn[strings.Index(turn, "\nGap 2 "):]
			require.Regexp(t, `\bDeskClaimed\b`, first)
			require.NotRegexp(t, `\bDeskReleased\b`, first)
			require.Regexp(t, `\bDeskReleased\b`, second)
			require.NotRegexp(t, `\bDeskClaimed\b`, second)
		})

		t.Run("the user turn holds a declaration of another slice once, wherever it sits, and a declaration of the slice only in the slice", func(t *testing.T) {
			borrowACopy := strings.Split(userTurnOf(t, test.SpecGapLibraryLending), "\n")
			reserveACopy := strings.Split(userTurns(t, withBorrowRejectionInReserveACopy(t, withGapInReserveACopy(t)), 2)[1], "\n")

			count := func(lines []string, line string) int {
				var found int
				for _, each := range lines {
					if each == line {
						found++
					}
				}
				return found
			}
			require.Equal(t, 1, count(borrowACopy, `      event "CopyBorrowed" {`))
			require.Equal(t, 1, count(borrowACopy, `      command "BorrowCopy" {`))
			require.Regexp(t, `(?m)^Gap \d+\b.*\bReserveCopy\b`, strings.Join(reserveACopy, "\n"))
			require.Equal(t, 1, count(reserveACopy, `      event "CopyBorrowed" {`))
			require.Equal(t, 1, count(reserveACopy, `      command "BorrowCopy" {`))
			require.Equal(t, 0, count(reserveACopy, `    slice "Borrow a Copy" {`))
		})

		t.Run("the system prompt holds the text and the outcome of each kind of gap that the slice holds, and no text or outcome of another kind", func(t *testing.T) {
			for _, tc := range []struct {
				name       string
				source     string
				rejection  bool
				outcome    bool
				view       bool
				automation bool
			}{
				{name: "a slice with rejection gaps and an outcome gap", source: test.SpecGapLibraryLending, rejection: true, outcome: true},
				{name: "a slice with only a rejection gap", source: readingRoom, rejection: true},
				{name: "a slice with only an outcome gap", source: withOnlyTheOutcomeGap(t), outcome: true},
				{name: "a slice with only a view gap", source: test.SlicePatternLibraryLending, view: true},
				{name: "a slice with only an automation gap", source: withSliceInLoan(t, remindBorrower), automation: true},
				{name: "a slice with a view gap and an automation gap", source: withSliceInLoan(t, chaseBorrowedCopy), view: true, automation: true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					texts := withoutRuleDescriptions(systemPromptOf(t, tc.source))

					for kind, held := range map[string]bool{
						"rejection-without-spec":    tc.rejection,
						"invariant-never-exercised": tc.rejection,
						"no-rejection-path":         tc.rejection,
						"outcome-without-spec":      tc.outcome,
						"view-without-spec":         tc.view,
						"automation-without-spec":   tc.automation,
					} {
						if held {
							require.Regexp(t, `(?:^|[^/\w-])`+kind+`\b`, texts, kind)
						} else {
							require.NotContains(t, texts, kind)
						}
					}
					for outcome, held := range map[string]bool{
						"rejected(": tc.rejection,
						"view(":     tc.view,
						"command(":  tc.automation,
					} {
						if held {
							require.Contains(t, texts, outcome)
						} else {
							require.NotContains(t, texts, outcome)
						}
					}
				})
			}
		})

		t.Run("the system prompt of a slice whose gaps carry no finding holds the description of spec/given-outside-boundary, and of no other rule", func(t *testing.T) {
			system := systemPromptOf(t, withSliceInLoan(t, chaseBorrowedCopy))

			for _, rule := range linter.Rules() {
				if rule.Name == "spec/given-outside-boundary" {
					require.Contains(t, system, rule.Description, rule.Name)
				} else {
					require.NotContains(t, system, rule.Description, rule.Name)
				}
			}
		})

		t.Run("the system prompt of a slice with only an outcome gap holds the description of spec/outcome-without-spec and of spec/given-outside-boundary, and of no other rule", func(t *testing.T) {
			system := systemPromptOf(t, withOnlyTheOutcomeGap(t))

			sent := map[string]bool{"spec/outcome-without-spec": true, "spec/given-outside-boundary": true}
			for _, rule := range linter.Rules() {
				if sent[rule.Name] {
					require.Contains(t, system, rule.Description, rule.Name)
				} else {
					require.NotContains(t, system, rule.Description, rule.Name)
				}
			}
		})

		t.Run("no text of the request says that a rejection spec has no outcome", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
			require.NoError(t, err)

			for _, text := range []string{model.Requests()[0].System, model.Requests()[0].Messages[0].Content} {
				require.NotRegexp(t, `(?i)\bno outcome\b`, text)
			}
		})

		t.Run("the user turn says that each answer must give an outcome gap of a command that no spec exercises a spec, and writes its finding of spec/command-without-spec", func(t *testing.T) {
			asksForASpec := func(line string) bool { return strings.Contains(line, "must give this gap a spec") }
			finding := `library.emod:15: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`

			block := gapBlock(t, userTurnOf(t, withoutTheSpecOfBorrowACopy(t)), 3)
			workedExampleBlock := gapBlock(t, userTurnOf(t, test.SpecGapLibraryLending), 3)

			require.Regexp(t, `^Gap 3\b.*\boutcome-without-spec\b.*\bBorrowCopy\b.*\bCopyBorrowed\b`, block[0])
			require.True(t, slices.ContainsFunc(block, asksForASpec))
			require.True(t, slices.ContainsFunc(block, func(line string) bool { return strings.Contains(line, finding) }))
			require.False(t, slices.ContainsFunc(workedExampleBlock, asksForASpec))
		})

		t.Run("the user turn writes the outcome gap with its number, its kind, its command, its event and its outcome events, then its boundary and its one finding", func(t *testing.T) {
			turn := userTurnOf(t, test.SpecGapLibraryLending)

			block := gapBlock(t, turn, 3)
			require.Regexp(t, `^Gap 3\b.*\boutcome-without-spec\b.*\bBorrowCopy\b`, block[0])
			require.Regexp(t, `\bReservationCollected\b`, block[0])
			require.Regexp(t, `\bCopyBorrowed\b`, block[0])
			require.NotRegexp(t, `\bCopyReserved\b`, block[0])
			finding := `library.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`
			boundary := slices.IndexFunc(block, func(line string) bool { return strings.Contains(line, "CopyReserved") })
			findings := slices.IndexFunc(block, func(line string) bool { return strings.Contains(line, finding) })
			require.Positive(t, boundary)
			require.Greater(t, findings, boundary)
			require.Len(t, slices.DeleteFunc(slices.Clone(block), func(line string) bool { return !strings.Contains(line, ".emod:") }), 1)
			require.Regexp(t, `(?m)^Gap 1\b.*\bBorrowCopy\b.*\bOneLoanPerCopy\b`, turn)
			require.Regexp(t, `(?m)^Gap 2\b.*\bBorrowCopy\b.*\bFiveLoansPerMember\b`, turn)
		})

		t.Run("the user turn holds an outcome event that another slice declares once, with its fields, and an outcome event of the slice only in the slice", func(t *testing.T) {
			for _, tc := range []struct {
				name, source, otherSlice string
			}{
				{
					name:       "a slice of another aggregate declares it, outside the boundary",
					source:     withReservationCollectedInAnotherAggregate(t),
					otherSlice: `    slice "Collect a Reservation" {`,
				},
				{
					name:       "another slice of the aggregate declares it, inside the boundary",
					source:     withReservationCollectedInReserveACopy(t),
					otherSlice: `    slice "Reserve a Copy" {`,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					turn := userTurnOf(t, tc.source)
					turnLines := strings.Split(turn, "\n")

					count := func(line string) int {
						return len(slices.DeleteFunc(slices.Clone(turnLines), func(each string) bool { return each != line }))
					}
					require.Equal(t, 1, strings.Count(turn, `      event "ReservationCollected" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }`))
					require.Equal(t, 1, count(`      event "CopyBorrowed" {`))
					require.Equal(t, 0, count(tc.otherSlice))
				})
			}
		})

		t.Run("the user turn writes the view gap with its number, its kind and its view, then its boundary, says that no lint rule reports it, and holds no finding for it", func(t *testing.T) {
			turn := userTurnOf(t, test.SlicePatternLibraryLending)

			block := gapBlock(t, turn, 1)
			require.Regexp(t, `^Gap 1\b.*\bview-without-spec\b.*\bDeskOccupancyView\b`, block[0])
			require.Regexp(t, `\bno when\b`, block[0])
			require.True(t, slices.ContainsFunc(block[1:], func(line string) bool {
				return regexp.MustCompile(`\bboundary\b.*\bDeskClaimed\b`).MatchString(line)
			}))
			require.Regexp(t, `(?i)\bno lint rule\b`, strings.Join(block, "\n"))
			require.False(t, slices.ContainsFunc(block, func(line string) bool { return strings.Contains(line, ".emod:") }))
			require.NotContains(t, turn, "Gap 2 ")
		})

		t.Run("the user turn of a view gap holds each line of the declaration of an event of its boundary that another slice declares", func(t *testing.T) {
			turnLines := strings.Split(userTurnOf(t, test.SlicePatternLibraryLending), "\n")

			for _, line := range []string{
				`    event "DeskClaimed" {`,
				`      tags {`,
				`        desk   = deskId`,
				`        reader = memberId`,
				`        sessionId = required(string)`,
				`        claimedAt = required(timestamp)`,
			} {
				require.Contains(t, turnLines, line)
			}
		})

		t.Run("the user turn writes an automation gap on an event with its kind, its automation, its on event and its command, then its boundary, and says that no lint rule reports it", func(t *testing.T) {
			block := gapBlock(t, userTurnOf(t, withSliceInLoan(t, remindBorrower)), 1)

			require.Regexp(t, `^Gap 1\b.*\bautomation-without-spec\b`, block[0])
			for _, name := range []string{"RemindOnBorrow", "CopyBorrowed", "RemindMember"} {
				require.Regexp(t, `\b`+name+`\b`, block[0])
			}
			require.Regexp(t, `\bwhen CopyBorrowed\b`, block[0])
			require.True(t, slices.ContainsFunc(block[1:], func(line string) bool {
				return regexp.MustCompile(`\bboundary\b.*\bCopyBorrowed\b.*\bCopyReturned\b`).MatchString(line)
			}))
			require.Regexp(t, `(?i)\bno lint rule\b`, strings.Join(block, "\n"))
			require.False(t, slices.ContainsFunc(block, func(line string) bool { return strings.Contains(line, ".emod:") }))
		})

		t.Run("the user turn writes an automation gap on a schedule with no when, its automation, its schedule and its command", func(t *testing.T) {
			block := gapBlock(t, userTurnOf(t, withSliceInLoan(t, recallHourly)), 1)

			require.Regexp(t, `^Gap 1\b.*\bautomation-without-spec\b.*\bno when\b`, block[0])
			for _, name := range []string{"RecallEachHour", `"1h"`, "RecallCopy"} {
				require.Contains(t, block[0], name)
			}
		})

		t.Run("the user turn holds each line of the declaration of the on event of each automation gap that another slice declares", func(t *testing.T) {
			source := withSliceInLoan(t, `
    slice "Remind Borrower" {
      automation "RemindOnBorrow" {
        on      = CopyBorrowed
        command = RemindMember
      }

      automation "RecallOnReturn" {
        on      = CopyReturned
        command = RecallCopy
      }
    }
`)
			turnLines := strings.Split(userTurnOf(t, source), "\n")

			for _, opening := range []string{`      event "CopyBorrowed" {`, `      event "CopyReturned" {`} {
				for _, line := range declarationLines(t, source, opening) {
					require.Contains(t, turnLines, line)
				}
			}
		})

		t.Run("the user turn of an automation gap holds each line of the declarations of its on event and of its boundary events from other slices, and no line of the view that it reads or of the command that it issues", func(t *testing.T) {
			source := strings.TrimSuffix(withSpecOfDeskOccupancy(t), "}\n") + remindSeatedReader + "}\n"
			turn := userTurnOf(t, source)
			turnLines := strings.Split(turn, "\n")

			for _, opening := range []string{`    event "DeskClaimed" {`, `      event "CopyBorrowed" {`, `      event "CopyReturned" {`} {
				for _, line := range declarationLines(t, source, opening) {
					require.Contains(t, turnLines, line)
				}
			}
			require.NotContains(t, turn, `view "MemberLoansView" {`)
			require.NotContains(t, turn, `command "RemindMember" {`)
		})

		t.Run("the system prompt holds the description of each rule that a gap carries and of spec/given-outside-boundary, and of no other rule", func(t *testing.T) {
			model := llm.NewFake(answer(workedExample))

			_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
			require.NoError(t, err)

			system := model.Requests()[0].System
			sent := map[string]bool{"flow/rejection-without-spec": true, "spec/no-rejection-path": true, "spec/outcome-without-spec": true, "spec/given-outside-boundary": true}
			for _, rule := range linter.Rules() {
				if sent[rule.Name] {
					require.Contains(t, system, rule.Description, rule.Name)
				} else {
					require.NotContains(t, system, rule.Description, rule.Name)
				}
			}
		})
	})

	t.Run("unusable answer", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			source   func(t *testing.T) string
			answer   string
			old, new string
			reason   string
		}{
			{
				name:   "a gap number that the slice does not have",
				old:    `"gap": 2`,
				new:    `"gap": 4`,
				reason: `"refuses a sixth copy to one member".*\bgap 4\b`,
			},
			{
				name:   "a gap number below 1",
				old:    `"gap": 1`,
				new:    `"gap": 0`,
				reason: `"refuses a copy already on loan".*\bgap 0\b`,
			},
			{
				name:   "two specs for one gap",
				old:    `"gap": 2`,
				new:    `"gap": 1`,
				reason: `"refuses a copy already on loan".*"refuses a sixth copy to one member".*\bgap 1\b`,
			},
			{
				name:   "a when that names a command other than the command of the gap",
				old:    `"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				new:    `"when": {"name": "ReserveCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204"}}`,
				reason: `"refuses a copy already on loan".*\bReserveCopy\b`,
			},
			{
				name:   "a rejected that names an invariant that the gap does not hold",
				old:    `"rejected": "OneLoanPerCopy"`,
				new:    `"rejected": "FiveLoansPerMember"`,
				reason: `"refuses a copy already on loan".*\bFiveLoansPerMember\b`,
			},
			{
				name:   "a given that names an event that another aggregate declares",
				source: withMembership,
				old:    `"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]`,
				new:    `"given": [{"name": "CardIssued", "payload": {"memberId": "M-2207"}}]`,
				reason: `"refuses a copy already on loan".*\bCardIssued\b`,
			},
			{
				name:   "a spec with no name",
				old:    `"name": "refuses a copy already on loan"`,
				new:    `"name": " "`,
				reason: `\bgap 1\b.*\bname\b`,
			},
			{
				name:   "a payload value that is an object",
				old:    `"memberId": "M-2207"`,
				new:    `"memberId": {"id": "M-2207"}`,
				reason: `"refuses a copy already on loan".*\bmemberId\b.*\bCopyBorrowed\b`,
			},
			{
				name:   "an object in the payload of when",
				old:    `"dueOn": "2026-12-04"}}`,
				new:    `"dueOn": {"day": 4}}}`,
				reason: `"refuses a copy already on loan".*\bdueOn\b.*\bBorrowCopy\b`,
			},
			{
				name:   "a given event of the boundary of another gap of the slice",
				source: func(*testing.T) string { return deskUse },
				answer: deskUseAnswer,
				old:    `"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-2207"}}]`,
				new:    `"given": [{"name": "DeskReleased", "payload": {"sessionId": "S-1", "releasedAt": null}}]`,
				reason: `"refuses a desk that another reader holds".*\bDeskReleased\b`,
			},
			{
				name:   "a then of the outcome gap that names an event that its command does not produce",
				old:    collectedReservation,
				new:    `{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}`,
				reason: `"collects a copy the member reserved".*\bCopyReserved\b`,
			},
			{
				name:   "a then of the outcome gap that leaves out the event of the gap",
				old:    ",\n      " + collectedReservation,
				new:    "",
				reason: `"collects a copy the member reserved".*\bReservationCollected\b`,
			},
			{
				name:   "a then of the outcome gap that is a rejection",
				old:    collectsThen,
				new:    `"then": {"rejected": "OneLoanPerCopy"}`,
				reason: `"collects a copy the member reserved".*\blist of events\b`,
			},
			{
				name:   "a payload value of a then event that is an object",
				old:    collectedReservation,
				new:    `{"name": "ReservationCollected", "payload": {"reservationId": {"id": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40"}, "memberId": "M-1042", "copyId": "C-93204"}}`,
				reason: `"collects a copy the member reserved".*\breservationId\b.*\bReservationCollected\b`,
			},
			{
				name:   "a then of a rejection gap that is a list of events",
				old:    `"then": {"rejected": "OneLoanPerCopy"}`,
				new:    `"then": {"events": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]}`,
				reason: `"refuses a copy already on loan".*\blist of events\b`,
			},
			{
				name:   "a payload value that is a list",
				old:    `"memberId": "M-2207"`,
				new:    `"memberId": ["M-2207"]`,
				reason: `"refuses a copy already on loan".*\bmemberId\b.*\bCopyBorrowed\b`,
			},
			{
				name:   "no when in the spec of a rejection gap",
				old:    `"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				new:    `"when": null`,
				reason: `"refuses a copy already on loan".*\bno when\b.*\bBorrowCopy\b`,
			},
			{
				name:   "a when in the spec of a view gap",
				source: func(*testing.T) string { return test.SlicePatternLibraryLending },
				answer: deskOccupancyAnswer,
				old:    `"when": null`,
				new:    `"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}}`,
				reason: `"shows the desk that a reader claims".*\bClaimDesk\b`,
			},
			{
				name:   "a given of a view gap that names an event that its view does not subscribe to",
				source: func(*testing.T) string { return test.SlicePatternLibraryLending },
				answer: deskOccupancyAnswer,
				old:    `"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042", "claimedAt": null}}]`,
				new:    `"given": [{"name": "ExternalDeskBookingImported", "payload": {"externalRef": "X-1", "deskId": "D-7", "memberId": "M-1042", "importedAt": null}}]`,
				reason: `"shows the desk that a reader claims".*\bExternalDeskBookingImported\b`,
			},
			{
				name:   "a then of a view gap that names a view other than the view of the gap",
				source: func(*testing.T) string { return test.SlicePatternLibraryLending },
				answer: deskOccupancyAnswer,
				old:    `"then": {"view": "DeskOccupancyView"}`,
				new:    `"then": {"view": "MemberLoansView"}`,
				reason: `"shows the desk that a reader claims".*\bMemberLoansView\b`,
			},
			{
				name:   "a then of a view gap that is a rejection",
				source: func(*testing.T) string { return test.SlicePatternLibraryLending },
				answer: deskOccupancyAnswer,
				old:    `"then": {"view": "DeskOccupancyView"}`,
				new:    `"then": {"rejected": "OneReaderPerDesk"}`,
				reason: `"shows the desk that a reader claims".*\bno view\b.*\bDeskOccupancyView\b`,
			},
			{
				name:   "a then of a rejection gap that is a view",
				old:    `"then": {"rejected": "OneLoanPerCopy"}`,
				new:    `"then": {"view": "MemberLoansView"}`,
				reason: `"refuses a copy already on loan".*\bno rejection\b`,
			},
			{
				name:   "a when of an automation gap that names an event other than its on event",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    `"when": {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				new:    `"when": {"name": "CopyReturned", "payload": {"loanId": "L-1", "copyId": "C-93204", "returnedAt": null}}`,
				reason: `"reminds a member who borrows a copy".*\bCopyReturned\b.*\bCopyBorrowed\b`,
			},
			{
				name:   "no when for an automation gap on an event",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    `"when": {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				new:    `"when": null`,
				reason: `"reminds a member who borrows a copy".*\bno when\b.*\bCopyBorrowed\b`,
			},
			{
				name:   "a when for an automation gap on a schedule",
				source: func(t *testing.T) string { return withSliceInLoan(t, recallHourly) },
				answer: recallHourlyAnswer,
				old:    `"when": null`,
				new:    `"when": {"name": "CopyBorrowed", "payload": {"loanId": "L-1", "memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				reason: `"recalls the overdue copies each hour".*\bCopyBorrowed\b`,
			},
			{
				name:   "a given of an automation gap that names an event that the view it reads does not subscribe to",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    `"given": [{"name": "CopyReturned", "payload": {"loanId": "L-0", "copyId": "C-1", "returnedAt": null}}]`,
				new:    `"given": [{"name": "MemberReminded", "payload": {"loanId": "L-0", "memberId": "M-1042", "remindedAt": null}}]`,
				reason: `"reminds a member who borrows a copy".*\bMemberReminded\b`,
			},
			{
				name:   "a then of an automation gap that names a command that its automation does not issue",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    `"then": {"command": "RemindMember"}`,
				new:    `"then": {"command": "RecallCopy"}`,
				reason: `"reminds a member who borrows a copy".*\bRecallCopy\b.*\bRemindMember\b`,
			},
			{
				name:   "a then of an automation gap that is a view",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    `"then": {"command": "RemindMember"}`,
				new:    `"then": {"view": "OverdueLoansView"}`,
				reason: `"reminds a member who borrows a copy".*\bno command\b.*\bRemindMember\b`,
			},
			{
				name:   "no spec for the automation gap",
				source: func(t *testing.T) string { return withSliceInLoan(t, remindBorrower) },
				answer: remindBorrowerAnswer,
				old:    remindBorrowerAnswer,
				new:    `{"specs": []}`,
				reason: `\bgap 1\b.*\bno spec\b`,
			},
			{
				name:   "no spec for the view gap",
				source: func(*testing.T) string { return test.SlicePatternLibraryLending },
				answer: deskOccupancyAnswer,
				old:    deskOccupancyAnswer,
				new:    `{"specs": []}`,
				reason: `\bgap 1\b.*\bno spec\b`,
			},
		} {
			t.Run("an answer with "+tc.name+" is unusable, with a reason that names the spec and the element, and a valid next answer converges", func(t *testing.T) {
				source, valid := test.SpecGapLibraryLending, workedExample
				if tc.source != nil {
					source = tc.source(t)
				}
				if tc.answer != "" {
					valid = tc.answer
				}
				unusable := replaced(t, valid, tc.old, tc.new)
				model := llm.NewFake(answer(unusable), answer(valid))

				result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(source, 3))
				require.NoError(t, err)

				require.True(t, result.Slices[0].Converged)
				require.Equal(t, 2, result.Slices[0].Attempts)
				messages := model.Requests()[1].Messages
				require.Equal(t, unusable, messages[1].Content)
				require.Regexp(t, `(?m)^generated\.emod:1: .*`+tc.reason, messages[2].Content)
			})
		}

		t.Run("in a slice with a rejection entry gap and a view gap, an answer that gives only the rejection entry gap its spec is unusable with the reason of the view gap, and an answer with both specs converges", func(t *testing.T) {
			onlyTheRejection := `{"specs": [` + releaseDeskRejection + `]}`
			both := `{"specs": [` + releaseDeskRejection + `, ` + releaseDeskView + `]}`
			model := llm.NewFake(answer(onlyTheRejection), answer(both))
			source := request(withReleaseDesk(), 3)
			source.Slices = []string{"Release Desk"}

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, source)
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 2, result.Slices[0].Attempts)
			require.Regexp(t, `(?m)^generated\.emod:1: .*\bgap 2\b.*\bno spec\b`, model.Requests()[1].Messages[2].Content)
			require.Len(t, result.Slices[0].Specs, 2)
		})

		t.Run("an answer that gives a command that no spec exercises only its rejection specs is unusable with a reason that names its outcome gaps, and the next answer with all four specs converges", func(t *testing.T) {
			model := llm.NewFake(answer(withoutTheOutcomeSpec(t)), answer(firstSpecsOfBorrowACopy(t)))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withoutTheSpecOfBorrowACopy(t), 3))
			require.NoError(t, err)

			require.Len(t, result.Slices, 1)
			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 2, result.Slices[0].Attempts)
			require.Regexp(t, `(?m)^generated\.emod:1: .*\bgap 3\b.*\bgap 4\b.*\bno spec\b`, model.Requests()[1].Messages[2].Content)
			require.Len(t, result.Slices[0].Specs, 4)
		})

		t.Run("in the worked example with no spec, an answer that gives the outcome gap of ReservationCollected no spec is unusable with a reason that names that gap", func(t *testing.T) {
			withoutTheCollection := replaced(t, firstSpecsOfBorrowACopy(t), ",\n  "+replaced(t, collectsAReservedCopy, `"gap": 3`, `"gap": 4`), "")
			model := llm.NewFake(answer(withoutTheCollection))
			borrowACopy := request(lendingWithNoSpec(t), 1)
			borrowACopy.Slices = []string{"Borrow a Copy"}
			var attempts []suggest.Attempt

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, borrowACopy,
				suggest.WithProgress(func(attempt suggest.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.False(t, result.Slices[0].Converged)
			require.Len(t, attempts, 1)
			require.Regexp(t, `\bgap 4\b.*\bno spec\b`, attempts[0].UnusableReason)
			require.NotRegexp(t, `\bgap [123]\b`, attempts[0].UnusableReason)
		})
	})

	t.Run("checked answer", func(t *testing.T) {
		t.Run("a field that the on event of an automation gap does not declare and a literal that its type does not allow go to the check, which sends their diagnostics", func(t *testing.T) {
			for _, tc := range []struct {
				name, new, line string
			}{
				{
					name: "an undeclared field",
					new:  `"dueOn": "2026-12-04", "shelf": "A-1"}}`,
					line: `^generated\.emod:\d+: payload field "shelf" is not declared on event "CopyBorrowed"$`,
				},
				{
					name: "a date that is not a date",
					new:  `"dueOn": "next week"}}`,
					line: `^generated\.emod:\d+: payload value "next week" for field "dueOn" is not a valid date\b`,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					model := llm.NewFake(answer(replaced(t, remindBorrowerAnswer, `"dueOn": "2026-12-04"}}`, tc.new)), answer(remindBorrowerAnswer))

					result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(withSliceInLoan(t, remindBorrower), 3))
					require.NoError(t, err)

					require.True(t, result.Slices[0].Converged)
					require.Equal(t, 2, result.Slices[0].Attempts)
					sent := lines(model.Requests()[1].Messages[2].Content, "generated.emod:")
					require.Len(t, sent, 1)
					require.Regexp(t, tc.line, sent[0])
				})
			}
		})

		t.Run("a field that a given event of a view gap does not declare and a literal that its type does not allow go to the check, which sends their diagnostics", func(t *testing.T) {
			for _, tc := range []struct {
				name, new, line string
			}{
				{
					name: "an undeclared field",
					new:  `"claimedAt": null, "seat": "S-4"`,
					line: `^generated\.emod:232: payload field "seat" is not declared on event "DeskClaimed"$`,
				},
				{
					name: "a timestamp that is not a timestamp",
					new:  `"claimedAt": "yesterday"`,
					line: `^generated\.emod:232: payload value "yesterday" for field "claimedAt" is not a valid timestamp\b`,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					model := llm.NewFake(answer(replaced(t, deskOccupancyAnswer, `"claimedAt": null`, tc.new)), answer(deskOccupancyAnswer))

					result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SlicePatternLibraryLending, 3))
					require.NoError(t, err)

					require.True(t, result.Slices[0].Converged)
					require.Equal(t, 2, result.Slices[0].Attempts)
					sent := lines(model.Requests()[1].Messages[2].Content, "generated.emod:")
					require.Len(t, sent, 1)
					require.Regexp(t, tc.line, sent[0])
				})
			}
		})
		t.Run("a payload field that the element does not declare goes to the check, after the declared fields in the order of its name", func(t *testing.T) {
			undeclared := replaced(t, workedExample,
				`"when": {"name": "BorrowCopy", "payload": {"memberId": "M-1042", "copyId": "C-93204", "dueOn": "2026-12-04"}}`,
				`"when": {"name": "BorrowCopy", "payload": {"zone": "Z", "memberId": "M-1042", "loanId": "L-1", "branch": "B", "desk": "D"}}`)
			model := llm.NewFake(answer(undeclared))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
			require.NoError(t, err)

			require.False(t, result.Slices[0].Converged)
			require.Equal(t, []string{
				`library.emod:53: payload field "branch" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "desk" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "loanId" is not declared on command "BorrowCopy"`,
				`library.emod:53: payload field "zone" is not declared on command "BorrowCopy"`,
			}, reportedLines(result.Slices[0].Diagnostics))
		})

		t.Run("a field that the element does not declare and a literal that its type does not allow go to the check, which sends their diagnostics", func(t *testing.T) {
			for _, tc := range []struct {
				name, old, new, line string
			}{
				{
					name: "an undeclared field",
					old:  `"dueOn": "2026-12-04"}}`,
					new:  `"dueOn": "2026-12-04", "loanId": "L-1"}}`,
					line: `generated.emod:53: payload field "loanId" is not declared on command "BorrowCopy"`,
				},
				{
					name: "a date that is not a date",
					old:  `"dueOn": "2026-12-04"}}`,
					new:  `"dueOn": "next week"}}`,
					line: `generated.emod:53: payload value "next week" for field "dueOn" is not a valid date (expected YYYY-MM-DD)`,
				},
				{
					name: "an undeclared field of a then event",
					old:  collectedReservation,
					new:  `{"name": "ReservationCollected", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204", "loanId": "L-1"}}`,
					line: `generated.emod:66: payload field "loanId" is not declared on event "ReservationCollected"`,
				},
				{
					name: "a uuid of a then event that is not canonical",
					old:  collectedReservation,
					new:  `{"name": "ReservationCollected", "payload": {"reservationId": "R-77", "memberId": "M-1042", "copyId": "C-93204"}}`,
					line: `generated.emod:66: payload value "R-77" for field "reservationId" is not a valid uuid (expected 8-4-4-4-12 hexadecimal digits)`,
				},
				{
					name: "a uuid that is not canonical",
					old:  `"given": [{"name": "CopyBorrowed", "payload": {"memberId": "M-2207", "copyId": "C-93204", "dueOn": null}}]`,
					new:  `"given": [{"name": "ReservationCollected", "payload": {"reservationId": "R-77", "memberId": "M-2207", "copyId": "C-93204"}}]`,
					line: `generated.emod:52: payload value "R-77" for field "reservationId" is not a valid uuid (expected 8-4-4-4-12 hexadecimal digits)`,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					model := llm.NewFake(answer(replaced(t, workedExample, tc.old, tc.new)), answer(workedExample))

					result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 3))
					require.NoError(t, err)

					require.True(t, result.Slices[0].Converged)
					require.Equal(t, 2, result.Slices[0].Attempts)
					require.Equal(t, []string{tc.line}, lines(model.Requests()[1].Messages[2].Content, "generated.emod:"))
				})
			}
		})

		t.Run("a given whose tagged field states another value than the when of a dcb command goes to the check, which sends the finding", func(t *testing.T) {
			outside := `{"specs": [{"gap": 1, "name": "refuses a desk that another reader holds",
				"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-8", "memberId": "M-2207"}}],
				"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
				"then": {"rejected": "OneReaderPerDesk"}}]}`
			model := llm.NewFake(answer(outside), answer(replaced(t, outside, `"deskId": "D-8"`, `"deskId": "D-7"`)))

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(readingRoom, 3))
			require.NoError(t, err)

			require.True(t, result.Slices[0].Converged)
			require.Equal(t, 2, result.Slices[0].Attempts)
			require.Equal(t, []string{
				`generated.emod:49: [spec/given-outside-boundary] given event "DeskClaimed" states deskId "D-8" while command "ClaimDesk"'s when payload states deskId "D-7", so tag "desk" excludes it from the query`,
			}, lines(model.Requests()[1].Messages[2].Content, "generated.emod:"))
		})

		t.Run("with the first specs of a command, a date that is not in the form YYYY-MM-DD does not converge, and its attempt adds only the diagnostic of that literal", func(t *testing.T) {
			wrongDate := replaced(t, firstSpecsOfBorrowACopy(t), borrowsACopyNoOneHolds,
				strings.Replace(borrowsACopyNoOneHolds, `"dueOn": "2026-12-04"}}]}`, `"dueOn": "04/12/2026"}}]}`, 1))
			model := llm.NewFake(answer(wrongDate))
			borrowACopy := request(lendingWithNoSpec(t), 1)
			borrowACopy.Slices = []string{"Borrow a Copy"}
			var attempts []suggest.Attempt

			result, err := suggest.Specs(context.Background(), model, llm.EffortMedium, borrowACopy,
				suggest.WithProgress(func(attempt suggest.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.False(t, result.Slices[0].Converged)
			require.Len(t, attempts, 1)
			require.Len(t, attempts[0].Added, 1)
			require.Contains(t, attempts[0].Added[0].Message, "04/12/2026")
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
				new:  `"gap": 4`,
			},
			{
				name: "fails a gap number below 1",
				old:  `"gap": 1`,
				new:  `"gap": 0`,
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
				name: "fails a then that states both a rejection and a list of events",
				old:  `"then": {"events": [`,
				new:  `"then": {"rejected": "OneLoanPerCopy", "events": [`,
			},
			{
				name: "fails a then event that no outcome gap of the slice can state",
				old:  collectedReservation,
				new:  `{"name": "CopyReserved", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204"}}`,
			},
			{
				name: "fails a then event whose payload names a field that the event does not declare",
				old:  collectedReservation,
				new:  `{"name": "ReservationCollected", "payload": {"reservationId": "6f1c2a8e-4b7d-4e0a-9c3f-2d5b8a1e7f40", "memberId": "M-1042", "copyId": "C-93204", "loanId": "L-1"}}`,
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
			for _, tc := range []struct {
				name    string
				output  *schema.Output
				objects int
			}{
				{name: "a slice with rejection gaps and an outcome gap", output: schemaSent(t, test.SpecGapLibraryLending), objects: 16},
				{name: "a slice with only a view gap", output: schemaSent(t, test.SlicePatternLibraryLending), objects: 5},
				{name: "a slice with a rejection entry gap and a view gap", output: schemaSent(t, withReleaseDesk(), "Release Desk"), objects: 10},
				{name: "a slice with a view gap and an automation gap", output: schemaSent(t, withSliceInLoan(t, chaseBorrowedCopy)), objects: 8},
			} {
				t.Run(tc.name, func(t *testing.T) {
					var objects int
					for _, object := range schemaObjects(tc.output.Document()) {
						for _, bound := range []string{"maxItems", "minItems", "maxLength", "minLength", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"} {
							require.NotContains(t, object, bound)
						}
						properties, found := object["properties"].(map[string]any)
						if !found {
							continue
						}
						objects++
						require.Equal(t, false, object["additionalProperties"])
						var required []string
						for _, name := range object["required"].([]any) {
							required = append(required, name.(string))
						}
						var names []string
						for name := range properties {
							names = append(names, name)
						}
						require.ElementsMatch(t, names, required)
					}

					require.Equal(t, tc.objects, objects)
				})
			}
		})

		t.Run("an element with no fields takes an empty payload, and a gap with no event in its boundary takes an empty given", func(t *testing.T) {
			output := schemaSent(t, fieldlessRoom)
			var walk func(node any)
			walk = func(node any) {
				switch value := node.(type) {
				case map[string]any:
					if required, found := value["required"]; found {
						require.IsType(t, []any{}, required)
					}
					if anyOf, found := value["anyOf"]; found {
						require.NotEmpty(t, anyOf)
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
			walk(output.Document())

			closeRoom := `{"specs": [{"gap": 1, "name": "refuses a room that is closed", "given": [],
				"when": {"name": "CloseRoom", "payload": {}}, "then": {"rejected": "OneClosePerRoom"}}]}`
			require.NoError(t, output.Check(closeRoom))
			require.Error(t, output.Check(replaced(t, closeRoom, `"given": []`, `"given": [{"name": "RoomClosed", "payload": {}}]`)))
		})

		t.Run("the then of a slice with rejection gaps and an outcome gap is an anyOf of the rejected object and the events object, whose items are the outcome events with their fields", func(t *testing.T) {
			then := thenSchemaOf(schemaSent(t, test.SpecGapLibraryLending))

			anyOf, shapes := shapesOf(then)
			require.True(t, anyOf)
			require.ElementsMatch(t, []string{"rejected", "events"}, shapes)
			require.Equal(t, []string{
				"CopyBorrowed(copyId, dueOn, memberId)",
				"ReservationCollected(copyId, memberId, reservationId)",
			}, elementsOf(propertyOf(then, "events")["items"].(map[string]any)))
		})

		t.Run("a slice with only rejection gaps has one rejected object for then, and fails a list of events", func(t *testing.T) {
			claimDesk := `{"specs": [{"gap": 1, "name": "refuses a desk that another reader holds",
				"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-2207"}}],
				"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
				"then": {"rejected": "OneReaderPerDesk"}}]}`
			output := schemaSent(t, readingRoom)

			anyOf, shapes := shapesOf(thenSchemaOf(output))
			require.False(t, anyOf)
			require.Equal(t, []string{"rejected"}, shapes)
			require.NoError(t, output.Check(claimDesk))
			require.Error(t, output.Check(replaced(t, claimDesk, `"then": {"rejected": "OneReaderPerDesk"}`,
				`"then": {"events": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042"}}]}`)))
		})

		t.Run("a slice with only an outcome gap has one events object for then, and fails a rejection", func(t *testing.T) {
			collects := `{"specs": [` + replaced(t, collectsAReservedCopy, `"gap": 3`, `"gap": 1`) + `]}`
			output := schemaSent(t, withOnlyTheOutcomeGap(t))

			anyOf, shapes := shapesOf(thenSchemaOf(output))
			require.False(t, anyOf)
			require.Equal(t, []string{"events"}, shapes)
			require.NoError(t, output.Check(collects))
			require.Error(t, output.Check(replaced(t, collects, collectsThen, `"then": {"rejected": "OneLoanPerCopy"}`)))
		})

		t.Run("each list of the schema of a slice with an outcome gap, a view gap or an automation gap is a JSON list", func(t *testing.T) {
			for _, output := range []*schema.Output{
				schemaSent(t, test.SpecGapLibraryLending),
				schemaSent(t, withOnlyTheOutcomeGap(t)),
				schemaSent(t, test.SlicePatternLibraryLending),
				schemaSent(t, withReleaseDesk(), "Release Desk"),
				schemaSent(t, withSliceInLoan(t, chaseBorrowedCopy)),
			} {
				var lists int
				for _, object := range schemaObjects(output.Document()) {
					for _, key := range []string{"required", "enum", "anyOf"} {
						if list, found := object[key]; found {
							lists++
							require.IsType(t, []any{}, list, key)
						}
					}
				}

				require.Positive(t, lists)
			}
		})

		t.Run("a gap with one event in its boundary takes that event in given", func(t *testing.T) {
			claimDesk := `{"specs": [{"gap": 1, "name": "refuses a desk that another reader holds",
				"given": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-2207"}}],
				"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
				"then": {"rejected": "OneReaderPerDesk"}}]}`

			require.NoError(t, schemaSent(t, readingRoom).Check(claimDesk))
		})

		t.Run("an outcome gap with one outcome event takes that event in then, and fails a rejection", func(t *testing.T) {
			source := replaced(t, readingRoom, `    spec "seats a reader at a free desk" {
      when = ClaimDesk({ memberId = "M-1042", deskId = "D-7" })
      then = [DeskClaimed({ sessionId = "S-1", deskId = "D-7", memberId = "M-1042" })]
    }`, `    spec "refuses a desk that another reader holds" {
      given = [DeskClaimed]
      when  = ClaimDesk
      then  = rejected(OneReaderPerDesk)
    }`)
			seatsAReader := `{"specs": [{"gap": 1, "name": "seats a reader at a free desk", "given": [],
				"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}},
				"then": {"events": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042"}}]}}]}`

			output := schemaSent(t, source)

			require.NoError(t, output.Check(seatsAReader))
			require.Error(t, output.Check(replaced(t, seatsAReader,
				`"then": {"events": [{"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042"}}]}`,
				`"then": {"rejected": "OneReaderPerDesk"}`)))
		})

		t.Run("the schema of a slice with only a view gap passes its answer, takes no value in when, and has one view object for then", func(t *testing.T) {
			output := schemaSent(t, test.SlicePatternLibraryLending)

			require.NoError(t, output.Check(deskOccupancyAnswer))
			require.Equal(t, []string{"null"}, whenArms(whenSchemaOf(output)))
			anyOf, shapes := shapesOf(thenSchemaOf(output))
			require.False(t, anyOf)
			require.Equal(t, []string{"view"}, shapes)
			for _, failing := range []struct{ old, new string }{
				{`"then": {"view": "DeskOccupancyView"}`, `"then": {"rejected": "OneReaderPerDesk"}`},
				{`"then": {"view": "DeskOccupancyView"}`, `"then": {"view": "MemberLoansView"}`},
				{`"when": null`, `"when": {"name": "ClaimDesk", "payload": {"memberId": "M-1042", "deskId": "D-7"}}`},
				{`"when": null`, `"when": {"name": "DeskClaimed", "payload": {"sessionId": "S-1", "deskId": "D-7", "memberId": "M-1042", "claimedAt": null}}`},
			} {
				require.Error(t, output.Check(replaced(t, deskOccupancyAnswer, failing.old, failing.new)), failing.new)
			}
		})

		t.Run("the then of a slice with two view gaps takes either view, in the order of the gaps", func(t *testing.T) {
			source := replaced(t, test.SlicePatternLibraryLending, "  slice \"Desk Occupancy\" {\n",
				"  slice \"Desk Occupancy\" {\n    view \"FreeDesksView\" {\n      subscribes = [DeskClaimed]\n    }\n\n")

			then := thenSchemaOf(schemaSent(t, source))

			require.Equal(t, map[string]any{"type": "string", "enum": []any{"FreeDesksView", "DeskOccupancyView"}}, then["properties"].(map[string]any)["view"])
		})

		t.Run("the schema of a slice with an automation gap on an event takes its on event with its fields in when and its command in then, and fails another command, a view and a rejection", func(t *testing.T) {
			output := schemaSent(t, withSliceInLoan(t, remindBorrower))

			require.NoError(t, output.Check(remindBorrowerAnswer))
			require.Equal(t, []string{"CopyBorrowed(copyId, dueOn, loanId, memberId)"}, whenArms(whenSchemaOf(output)))
			require.Equal(t, map[string]any{"type": "string", "enum": []any{"RemindMember"}}, thenSchemaOf(output)["properties"].(map[string]any)["command"])
			for _, failing := range []string{
				`"then": {"command": "RecallCopy"}`,
				`"then": {"view": "OverdueLoansView"}`,
				`"then": {"rejected": "OneCopyPerLoan"}`,
			} {
				require.Error(t, output.Check(replaced(t, remindBorrowerAnswer, `"then": {"command": "RemindMember"}`, failing)), failing)
			}
		})

		t.Run("the schema of a slice with an automation gap on a schedule takes no value in when and its command in then, and fails another command, a view and a rejection", func(t *testing.T) {
			output := schemaSent(t, withSliceInLoan(t, recallHourly))

			require.NoError(t, output.Check(recallHourlyAnswer))
			require.Equal(t, []string{"null"}, whenArms(whenSchemaOf(output)))
			for _, failing := range []string{
				`"then": {"command": "RemindMember"}`,
				`"then": {"view": "OverdueLoansView"}`,
				`"then": {"rejected": "OneCopyPerLoan"}`,
			} {
				require.Error(t, output.Check(replaced(t, recallHourlyAnswer, `"then": {"command": "RecallCopy"}`, failing)), failing)
			}
		})

		t.Run("the schema of a slice with two automation gaps takes each on event and no value in when, and each command that they issue in then", func(t *testing.T) {
			source := withSliceInLoan(t, `
    slice "Remind Borrower" {
      automation "RemindOnBorrow" {
        on      = CopyBorrowed
        command = RemindMember
      }

      automation "RecallOnReturn" {
        on      = CopyReturned
        command = RecallCopy
      }

      automation "RecallEachHour" {
        every   = "1h"
        command = RecallCopy
      }
    }
`)

			output := schemaSent(t, source)

			require.Equal(t, []string{"CopyBorrowed(copyId, dueOn, loanId, memberId)", "CopyReturned(copyId, loanId, returnedAt)", "null"}, whenArms(whenSchemaOf(output)))
			require.Equal(t, map[string]any{"type": "string", "enum": []any{"RemindMember", "RecallCopy"}}, thenSchemaOf(output)["properties"].(map[string]any)["command"])
		})

		t.Run("the schema of a slice with a view gap and an automation gap takes the on event or no value in when, and an anyOf of the view object and the command object in then", func(t *testing.T) {
			output := schemaSent(t, withSliceInLoan(t, chaseBorrowedCopy))

			require.Equal(t, []string{"CopyBorrowed(copyId, dueOn, loanId, memberId)", "null"}, whenArms(whenSchemaOf(output)))
			anyOf, shapes := shapesOf(thenSchemaOf(output))
			require.True(t, anyOf)
			require.ElementsMatch(t, []string{"view", "command"}, shapes)
			require.Equal(t, map[string]any{"type": "string", "enum": []any{"RemindMember"}}, propertyOf(thenSchemaOf(output), "command"))
			require.NoError(t, output.Check(chaseBorrowedCopyAnswer))
		})

		t.Run("the when of a slice whose gaps all have a command takes only those commands", func(t *testing.T) {
			require.Equal(t, []string{"BorrowCopy(copyId, dueOn, memberId)"}, whenArms(whenSchemaOf(schemaSent(t, test.SpecGapLibraryLending))))
		})

		t.Run("the schema of a slice with a rejection entry gap and a view gap takes the command or no value in when, and an anyOf of the rejected object and the view object in then", func(t *testing.T) {
			output := schemaSent(t, withReleaseDesk(), "Release Desk")

			require.Equal(t, []string{"ReleaseDesk(deskId)", "null"}, whenArms(whenSchemaOf(output)))
			anyOf, shapes := shapesOf(thenSchemaOf(output))
			require.True(t, anyOf)
			require.ElementsMatch(t, []string{"rejected", "view"}, shapes)
			require.Equal(t, map[string]any{"type": "string", "enum": []any{"ReleasedDesksView"}}, propertyOf(thenSchemaOf(output), "view"))
			require.NoError(t, output.Check(`{"specs": [`+releaseDeskRejection+`, `+releaseDeskView+`]}`))
		})

		t.Run("the schema of a slice is the same text on each run", func(t *testing.T) {
			var sent []string
			for range 3 {
				model := llm.NewFake(answer(workedExample))
				_, err := suggest.Specs(context.Background(), model, llm.EffortMedium, request(test.SpecGapLibraryLending, 1))
				require.NoError(t, err)
				sent = append(sent, string(model.Requests()[0].Schema))
			}

			require.Equal(t, []string{sent[0], sent[0], sent[0]}, sent)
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
