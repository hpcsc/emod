//go:build unit

package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/cli"
	"github.com/stretchr/testify/require"
)

// nonConformingWireTypeEmod binds a wire type that does not read as reverse-DNS
// kebab-case, which wire/type-format reports at info severity and no other rule
// reports. Its slice carries a full flow and its event real fields so that an
// orphan or a clickbait event cannot ride along in the count.
const nonConformingWireTypeEmod = `emod = 1

model "Reservations" {
}

context "Booking" {
  aggregate "Reservation" {
    slice "Reserve Room" {
      command "ReserveRoom" {
        fields {
          guestId  = required(string)
          roomType = required(string)
        }
      }

      event "RoomReserved" {
        type = "RoomReserved"

        fields {
          reservationId = required(string)
          guestId       = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ReserveRoom -> RoomReserved
      FLOW
    }
  }
}
`

// singleTagDCBEmod uses one tag key across every decides_on predicate, which
// the dcb/single-tag-everywhere rule reports at info severity.
const singleTagDCBEmod = `model "Orders" {}

context "Fulfillment" {
  mode = dcb

  slice "Place Order" {
    command "PlaceOrder" {
      fields {
        customerId = string
        total = int
      }
    }

    event "OrderPlaced" {
      tags {
        entity = customerId
      }
      fields {
        orderId = string
        customerId = string
        total = int
      }
    }

    flow = <<-FLOW
      command -> event:    PlaceOrder -> OrderPlaced
    FLOW
  }

  slice "Authorize Payment" {
    command "AuthorizePayment" {
      decides_on {
        events = [OrderPlaced]
        where  = tag(entity, customerId)
      }
      fields {
        authCode = string
      }
    }

    event "PaymentAuthorized" {
      tags {
        entity = customerId
      }
      fields {
        paymentId = string
        customerId = string
        authCode = string
      }
    }

    flow = <<-FLOW
      command -> event:    AuthorizePayment -> PaymentAuthorized
    FLOW
  }
}
`

// singleTagWithUntaggedEmod drops the tags of one event in the same model, so
// the info diagnostic above is joined by a dcb/untagged-event error.
const singleTagWithUntaggedEmod = `model "Orders" {}

context "Fulfillment" {
  mode = dcb

  slice "Place Order" {
    command "PlaceOrder" {
      fields {
        customerId = string
        total = int
      }
    }

    event "OrderPlaced" {
      tags {
        entity = customerId
      }
      fields {
        orderId = string
        customerId = string
        total = int
      }
    }

    flow = <<-FLOW
      command -> event:    PlaceOrder -> OrderPlaced
    FLOW
  }

  slice "Authorize Payment" {
    command "AuthorizePayment" {
      decides_on {
        events = [OrderPlaced]
        where  = tag(entity, customerId)
      }
      fields {
        authCode = string
      }
    }

    event "PaymentAuthorized" {
      fields {
        paymentId = string
        authCode = string
      }
    }

    flow = <<-FLOW
      command -> event:    AuthorizePayment -> PaymentAuthorized
    FLOW
  }
}
`

// viewNeverReadEmod declares MemberLoansView beside a view an automation reads,
// which view/never-read reports and no other rule does. The read view is what
// carries the model past the rule's own guard.
const viewNeverReadEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [MemberReminded]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }
    }
  }
}
`

// missingImageEmod trips screen/missing-image-asset and no other rule: its one
// screen names a mockup that nobody has drawn yet.
const missingImageEmod = `emod = 1

model "Shop" {
}

screen "CheckoutPage" {
  image = "./wireframes/checkout.png"
}

context "Shop" {
  aggregate "Cart" {
    slice "Check Out" {
      shows {
        screen = CheckoutPage
      }
    }
  }
}
`

// automationWithoutViewEmod wires an automation straight from an event to a
// command, which automation/missing-todo-list reports and no other rule does.
const automationWithoutViewEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
      FLOW
    }
  }
}
`

const commandWithoutSpecEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW
    }
  }
}
`

const noRejectionPathEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "returns a copy the member holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = [CopyReturned]
      }
    }
  }
}
`

const invariantNeverExercisedEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A loan covers exactly one copy"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }
  }
}
`

const givenOutsideBoundaryEmod = `emod = 1

model "Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }
  }

  aggregate "Reader" {
    invariants {
      OneReaderPerFloor = "A reader stays on one floor"
    }

    slice "Claim Floor" {
      command "ClaimFloor" {
        fields {
          readerId = required(string)
          floorId  = required(string)
        }
      }

      event "FloorClaimed" {
        fields {
          claimId  = required(string)
          readerId = required(string)
          floorId  = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ClaimFloor -> FloorClaimed
      FLOW

      spec "claims a floor" {
        when = ClaimFloor
        then = [FloorClaimed]
      }

      spec "refuses a floor another reader holds" {
        when = ClaimFloor
        then = rejected(OneReaderPerFloor)
      }

      spec "refuses when the member already borrowed a copy" {
        given = [CopyBorrowed]
        when  = ClaimFloor
        then  = rejected(OneReaderPerFloor)
      }
    }
  }
}
`

// givenValueOutsideBoundaryEmod states a given payload value the when payload
// contradicts on the field ClaimDesk's lone tag predicate routes on, which the
// value-level arm of spec/given-outside-boundary reports and no other rule does.
// Every command declares the field its predicate tags and carries a happy-path
// spec and a rejection, both events are tagged, the context spends two distinct
// tag keys and every declared key is routed on, and each slice states a flow, so
// the four dcb/* rules, the three sibling spec/* rules and the orphan checks all
// stay quiet.
const givenValueOutsideBoundaryEmod = `model "Library Lending" {}

context "Reading Room" {
  mode = dcb

  invariants {
    OneDeskPerReader = "A reader holds at most one desk"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId)
      }
      fields {
        memberId = string
        deskId = string
      }
    }
    event "DeskClaimed" {
      tags {
        desk = deskId
      }
      fields {
        sessionId = string
        deskId = string
        memberId = string
      }
    }
    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
    spec "claims a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }
    spec "refuses a desk another reader holds" {
      given = [DeskClaimed({ deskId = "D-4210" })]
      when = ClaimDesk({ deskId = "D-5817" })
      then = rejected(OneDeskPerReader)
    }
  }
  slice "Release Desk" {
    command "ReleaseDesk" {
      decides_on {
        events = [DeskReleased]
        where  = tag(reader, memberId)
      }
      fields {
        sessionId = string
        memberId = string
      }
    }
    event "DeskReleased" {
      tags {
        reader = memberId
      }
      fields {
        sessionId = string
        memberId = string
        releasedAt = timestamp
      }
    }
    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
    spec "frees a desk its reader holds" {
      when = ReleaseDesk
      then = [DeskReleased]
    }
    spec "refuses to free a desk nobody holds" {
      when = ReleaseDesk
      then = rejected(OneDeskPerReader)
    }
  }
}
`

// conjunctiveValueOutsideBoundaryEmod joins two tag predicates with "and" and
// disagrees on exactly one of the two fields they tag, which the value-level arm
// of spec/given-outside-boundary reports once and no other rule does. The
// conjunction is what makes the model worth a fixture of its own: each predicate
// the query requires is checked separately, so the field the payloads agree on
// has to stay silent while its sibling reports. Spending two tag keys on one
// command is also what lets a single slice keep dcb/single-tag-everywhere and
// dcb/orphan-tag-key quiet.
const conjunctiveValueOutsideBoundaryEmod = `model "Library Lending" {}

context "Reading Room" {
  mode = dcb

  invariants {
    OneDeskPerReader = "A reader holds at most one desk"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
      fields {
        memberId = string
        deskId = string
      }
    }
    event "DeskClaimed" {
      tags {
        desk = deskId
        reader = memberId
      }
      fields {
        sessionId = string
        deskId = string
        memberId = string
      }
    }
    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
    spec "claims a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }
    spec "refuses a desk another reader holds" {
      given = [DeskClaimed({ deskId = "D-4210", memberId = "M-40817" })]
      when = ClaimDesk({ deskId = "D-5817", memberId = "M-40817" })
      then = rejected(OneDeskPerReader)
    }
  }
}
`

// parenthesisedConjunctiveValueEmod is conjunctiveValueOutsideBoundaryEmod with
// redundant parentheses around each operand. parsePrimary returns a
// parenthesised sub-expression unwrapped, so the two models are one tree and
// must lint alike.
const parenthesisedConjunctiveValueEmod = `model "Library Lending" {}

context "Reading Room" {
  mode = dcb

  invariants {
    OneDeskPerReader = "A reader holds at most one desk"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskClaimed]
        where  = (tag(desk, deskId)) && (tag(reader, memberId))
      }
      fields {
        memberId = string
        deskId = string
      }
    }
    event "DeskClaimed" {
      tags {
        desk = deskId
        reader = memberId
      }
      fields {
        sessionId = string
        deskId = string
        memberId = string
      }
    }
    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
    spec "claims a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }
    spec "refuses a desk another reader holds" {
      given = [DeskClaimed({ deskId = "D-4210", memberId = "M-40817" })]
      when = ClaimDesk({ deskId = "D-5817", memberId = "M-40817" })
      then = rejected(OneDeskPerReader)
    }
  }
}
`

// lateFeeValueEmod states a decimal-typed tagged field on both sides of a spec
// whose given payload writes 12.50, so the numeric comparison is exercised over
// a model the lexer and parser produced rather than an AST a test assembled —
// the tokenizer, the literal kind the parser records and compareNumberLiterals
// only compose here. whenFee is what the when payload states against it.
func lateFeeValueEmod(whenFee string) string {
	return `model "Library Lending" {}

context "Reading Room" {
  mode = dcb

  invariants {
    OneFeePerLoan = "A loan carries at most one late fee"
  }

  slice "Charge Late Fee" {
    command "ChargeLateFee" {
      decides_on {
        events = [LateFeeCharged]
        where  = tag(fee, lateFee) && tag(member, memberId)
      }
      fields {
        memberId = string
        lateFee = decimal
      }
    }
    event "LateFeeCharged" {
      tags {
        fee = lateFee
        member = memberId
      }
      fields {
        chargeId = string
        memberId = string
        lateFee = decimal
      }
    }
    flow = <<-FLOW
      command -> event:    ChargeLateFee -> LateFeeCharged
    FLOW
    spec "charges a fee no one has paid" {
      when = ChargeLateFee
      then = [LateFeeCharged]
    }
    spec "refuses a fee already charged" {
      given = [LateFeeCharged({ lateFee = 12.50, memberId = "M-40817" })]
      when = ChargeLateFee({ lateFee = ` + whenFee + `, memberId = "M-40817" })
      then = rejected(OneFeePerLoan)
    }
  }
}
`
}

const givenOutsideBoundaryDCBEmod = `model "Library Lending" {}

context "Reading Room" {
  mode = dcb

  invariants {
    OneDeskPerReader = "A reader holds at most one desk"
  }

  slice "Desk Operations" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(region, regionId)
      }
      fields {
        memberId = string
        deskId = string
      }
    }
    command "ReleaseDesk" {
      fields {
        sessionId = string
      }
    }
    event "DeskClaimed" {
      tags {
        desk = deskId
        region = regionId
      }
      fields {
        sessionId = string
        deskId = string
        memberId = string
        regionId = string
      }
    }
    event "DeskReleased" {
      tags {
        desk = deskId
        region = regionId
      }
      fields {
        sessionId = string
        deskId = string
        memberId = string
        regionId = string
        releasedAt = timestamp
      }
    }
    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
    spec "claims a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }
    spec "refuses when reader is seated" {
      when = ClaimDesk
      then = rejected(OneDeskPerReader)
    }
    spec "claims a desk after release" {
      given = [DeskReleased]
      when = ClaimDesk
      then = [DeskClaimed]
    }
    spec "releases a desk" {
      when = ReleaseDesk
      then = [DeskReleased]
    }
    spec "refuses to release a free desk" {
      when = ReleaseDesk
      then = rejected(OneDeskPerReader)
    }
  }
}
`

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	// Deferred for the reason captureStderr's restore is: an assertion failing
	// inside fn unwinds through runtime.Goexit, past any plain restore below.
	defer func() { os.Stdout = old }()

	fn()

	err = w.Close()
	require.NoError(t, err)

	var buf bytes.Buffer
	_, err = io.Copy(&buf, r)
	require.NoError(t, err)
	return buf.String()
}

func TestLint(t *testing.T) {
	t.Run("clean file produces no error", func(t *testing.T) {
		path := writeTemp(t, "clean.emod", validEmod)

		err := cli.RunLint(path, "text")

		require.NoError(t, err)
	})

	t.Run("file with naming violations returns error with file path, line number, rule name, and explanation", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  aggregate "Order" {
    slice "Update Order" {
      command "UpdateOrder" {
        fields {
          orderId = required(string)
        }
      }

      event "OrderUpdated" {
        fields {
          orderId = required(string)
        }
      }
    }
  }
}
`
		path := writeTemp(t, "problematic.emod", input)

		err := cli.RunLint(path, "text")

		require.Error(t, err)
		require.Contains(t, err.Error(), path)
		require.Contains(t, err.Error(), ":15:")
		require.Contains(t, err.Error(), "state-obsession")
		require.Contains(t, err.Error(), "OrderUpdated")
	})

	t.Run("missing file argument returns error", func(t *testing.T) {
		err := cli.RunLint("", "text")

		require.ErrorIs(t, err, cli.ErrMissingFileArgument)
	})

	t.Run("nonexistent file returns error naming the file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nonexistent.emod")

		err := cli.RunLint(missing, "text")

		require.Error(t, err)
		require.Contains(t, err.Error(), missing)
	})

	t.Run("unparseable file returns error with file path and line number", func(t *testing.T) {
		path := writeTemp(t, "invalid.emod", invalidEmod)

		err := cli.RunLint(path, "text")

		require.Error(t, err)
		require.Contains(t, err.Error(), path)
		require.Contains(t, err.Error(), ":1:")
	})

	t.Run("multiple lint violations are all reported", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  aggregate "Order" {
    slice "Bad Events" {
      command "UpdateOrder" {
        fields {
          orderId = required(string)
        }
      }

      event "OrderUpdated" {
        fields {
          orderId = required(string)
        }
      }

      event "PaymentInitiated" {
        fields {
          paymentId = required(string)
        }
      }
    }
  }
}
`
		path := writeTemp(t, "multiple.emod", input)

		err := cli.RunLint(path, "text")

		require.Error(t, err)
		require.Contains(t, err.Error(), "state-obsession")
		require.Contains(t, err.Error(), "command-in-disguise")
	})

	t.Run("flow/rejection-without-spec", func(t *testing.T) {
		// Written to fire flow/rejection-without-spec and nothing else. Both
		// invariants are declared and both are exercised by a rejection spec
		// somewhere in the aggregate, so spec/invariant-never-exercised stays
		// quiet; both commands carry a spec and a rejection scenario, so
		// spec/command-without-spec and spec/no-rejection-path do too; a spec of
		// each command names its event, so spec/outcome-without-spec does too; and
		// both have a flow, so neither command nor event is orphaned. What is missing
		// is the one thing under test: nothing on "Borrow Copy" exercises the
		// rejection its own flow block states.
		const rejectionWithoutSpecEmod = `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A loan covers exactly one copy of one title"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> rejected: BorrowCopy -> FiveCopiesPerMember
      FLOW

      spec "lends a copy to a member" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        when = BorrowCopy
        then = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "takes a copy back" {
        when = ReturnCopy
        then = [CopyReturned]
      }

      spec "refuses a return of a copy the member does not hold" {
        when = ReturnCopy
        then = rejected(FiveCopiesPerMember)
      }
    }
  }
}
`

		t.Run("text output names the rule, the command, the invariant and the line", func(t *testing.T) {
			path := writeTemp(t, "rejection-without-spec.emod", rejectionWithoutSpecEmod)

			err := cli.RunLint(path, "text")

			require.Error(t, err)
			require.Len(t, strings.Split(strings.TrimSpace(err.Error()), "\n"), 1,
				"the fixture is written to trip this rule and no other")
			require.Contains(t, err.Error(), "flow/rejection-without-spec")
			require.Contains(t, err.Error(), "BorrowCopy")
			require.Contains(t, err.Error(), "FiveCopiesPerMember")
			require.Contains(t, err.Error(), ":31:",
				"the diagnostic sits on the rejection entry's invariant name")
		})

		t.Run("json output reports info severity and exit code 1", func(t *testing.T) {
			path := writeTemp(t, "rejection-without-spec.emod", rejectionWithoutSpecEmod)

			output := captureStdout(t, func() {
				err := cli.RunLint(path, "json")
				var lintErr *cli.LintError
				require.True(t, errors.As(err, &lintErr))
				require.Equal(t, 1, lintErr.ExitCode)
			})

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "flow/rejection-without-spec", entries[0]["rule"])
		})

		t.Run("an info diagnostic is still a diagnostic, so validate fails too", func(t *testing.T) {
			path := writeTemp(t, "rejection-without-spec.emod", rejectionWithoutSpecEmod)

			err := cli.RunValidate(path, "text")

			require.Error(t, err)
			require.Contains(t, err.Error(), "flow/rejection-without-spec")
		})

	})

	t.Run("spec/outcome-without-spec", func(t *testing.T) {
		// Written to fire spec/outcome-without-spec and nothing else. The one
		// invariant has a rejection entry and a rejection spec, so
		// flow/rejection-without-spec, spec/no-rejection-path and
		// spec/invariant-never-exercised stay quiet; a spec exercises the one
		// command, so spec/command-without-spec does too; and each event has a
		// flow and fields beyond its identifier. What is missing is the one
		// thing under test: no spec of BorrowCopy names ReservationCollected.
		const outcomeWithoutSpecEmod = `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on at most one loan at a time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "ReservationCollected" {
        fields {
          reservationId = required(string)
          memberId      = required(string)
          copyId        = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> event:    BorrowCopy -> ReservationCollected
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW

      spec "lends a copy that is on no loan" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }
  }
}
`
		const finding = `:38: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`

		t.Run("text output prints the one finding at the line of the event entry and exits 1", func(t *testing.T) {
			path := writeTemp(t, "outcome-without-spec.emod", outcomeWithoutSpecEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+finding, err.Error())
		})

		t.Run("json output gives one record at info severity, with the rule, the file and the line, and exits 1", func(t *testing.T) {
			path := writeTemp(t, "outcome-without-spec.emod", outcomeWithoutSpecEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "spec/outcome-without-spec", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(38), entries[0]["line"])
		})

		t.Run("validate fails with the same line", func(t *testing.T) {
			path := writeTemp(t, "outcome-without-spec.emod", outcomeWithoutSpecEmod)

			err := cli.RunValidate(path, "text")

			require.Error(t, err)
			require.Equal(t, path+finding, err.Error())
		})
	})

	t.Run("json format on clean file outputs empty array", func(t *testing.T) {
		path := writeTemp(t, "clean.emod", validEmod)

		output := captureStdout(t, func() {
			err := cli.RunLint(path, "json")
			require.NoError(t, err)
		})

		require.Equal(t, "[]\n", output)
	})

	t.Run("json format on warning-only file outputs warning severity and exit code 1", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  aggregate "Order" {
    slice "Update Order" {
      command "PlaceOrder" {
        fields {
          orderId = required(string)
          reason  = required(string)
        }
      }

      event "OrderUpdated" {
        fields {
          orderId = required(string)
          reason  = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    PlaceOrder -> OrderUpdated
      FLOW
    }
  }
}
`
		path := writeTemp(t, "warnings.emod", input)

		var output string
		output = captureStdout(t, func() {
			err := cli.RunLint(path, "json")
			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Empty(t, lintErr.Message, "json output carries the diagnostics; the error only carries the exit code")
		})

		var entries []map[string]interface{}
		err := json.Unmarshal([]byte(output), &entries)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, "warning", entries[0]["severity"])
		require.Equal(t, "state-obsession", entries[0]["rule"])
	})

	t.Run("json format on error-only file outputs error severity and exit code 2", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  mode = dcb

  slice "Events" {
    command "PlaceOrder" {
      fields {
        orderId = required(string)
        total   = required(int)
      }
    }

    event "OrderPlaced" {
      fields {
        orderId = required(string)
        total   = required(int)
      }
    }

    flow = <<-FLOW
      command -> event:    PlaceOrder -> OrderPlaced
    FLOW
  }
}
`
		path := writeTemp(t, "errors.emod", input)

		var output string
		output = captureStdout(t, func() {
			err := cli.RunLint(path, "json")
			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 2, lintErr.ExitCode)
			require.Empty(t, lintErr.Message, "json output carries the diagnostics; the error only carries the exit code")
		})

		var entries []map[string]interface{}
		err := json.Unmarshal([]byte(output), &entries)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, "error", entries[0]["severity"])
		require.Equal(t, "dcb/untagged-event", entries[0]["rule"])
	})

	t.Run("json format on mixed warnings and errors outputs both severities and exit code 2", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  aggregate "Order" {
    slice "Bad Events" {
      command "UpdateOrder" {
        fields {
          orderId = required(string)
        }
      }

      event "OrderUpdated" {
        fields {
          orderId = required(string)
        }
      }
    }
  }
}
`
		path := writeTemp(t, "mixed.emod", input)

		var output string
		output = captureStdout(t, func() {
			err := cli.RunLint(path, "json")
			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 2, lintErr.ExitCode)
			require.Empty(t, lintErr.Message, "json output carries the diagnostics; the error only carries the exit code")
		})

		var entries []map[string]interface{}
		err := json.Unmarshal([]byte(output), &entries)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(entries), 2)

		hasWarning := false
		hasError := false
		for _, e := range entries {
			sev, _ := e["severity"].(string)
			if sev == "warning" {
				hasWarning = true
			}
			if sev == "error" {
				hasError = true
			}
		}
		require.True(t, hasWarning, "expected at least one warning severity entry")
		require.True(t, hasError, "expected at least one error severity entry")
	})

	t.Run("json format reports all file and line fields", func(t *testing.T) {
		input := `emod = 1

model "Test" {
}

context "Orders" {
  aggregate "Order" {
    slice "Bad Events" {
      event "OrderUpdated" {
        fields {
          orderId = required(string)
        }
      }
    }
  }
}
`
		path := writeTemp(t, "fields.emod", input)

		output := captureStdout(t, func() {
			_ = cli.RunLint(path, "json")
		})

		var entries []map[string]interface{}
		err := json.Unmarshal([]byte(output), &entries)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(entries), 1)

		entry := entries[0]
		require.Equal(t, path, entry["file"])
		require.NotEqual(t, 0, entry["line"])
		require.NotEmpty(t, entry["message"])
	})

	t.Run("invalid format returns error", func(t *testing.T) {
		path := writeTemp(t, "clean.emod", validEmod)

		err := cli.RunLint(path, "unknown")

		require.ErrorIs(t, err, cli.ErrUnsupportedFormat)
		var lintErr *cli.LintError
		require.True(t, errors.As(err, &lintErr))
		require.Equal(t, 1, lintErr.ExitCode)
	})

	t.Run("info severity", func(t *testing.T) {
		t.Run("json output reports info severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "single_tag.emod", singleTagDCBEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "dcb/single-tag-everywhere", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(3), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "entity")
		})

		t.Run("an error alongside info entries raises the exit code to 2", func(t *testing.T) {
			path := writeTemp(t, "info_and_error.emod", singleTagWithUntaggedEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 2, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			severities := make([]any, 0, len(entries))
			for _, e := range entries {
				severities = append(severities, e["severity"])
			}
			require.Equal(t, []any{"info", "error"}, severities)
		})

		t.Run("text output formats info entries like other severities", func(t *testing.T) {
			path := writeTemp(t, "single_tag.emod", singleTagDCBEmod)

			err := cli.RunLint(path, "text")

			require.Error(t, err)
			require.Contains(t, err.Error(), path+":3:")
			require.Contains(t, err.Error(), "[dcb/single-tag-everywhere]")
		})

		t.Run("a non-conforming wire type trips wire/type-format and no other rule", func(t *testing.T) {
			path := writeTemp(t, "wire_type.emod", nonConformingWireTypeEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "wire/type-format", entries[0]["rule"])
			require.Equal(t, float64(17), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "RoomReserved")
		})

		t.Run("an info diagnostic is still a diagnostic, so lint and validate both report the wire type", func(t *testing.T) {
			path := writeTemp(t, "wire_type.emod", nonConformingWireTypeEmod)

			for name, run := range map[string]func() error{
				"lint":     func() error { return cli.RunLint(path, "text") },
				"validate": func() error { return cli.RunValidate(path, "text") },
			} {
				t.Run(name, func(t *testing.T) {
					err := run()

					require.Error(t, err)
					require.Contains(t, err.Error(), "[wire/type-format]")
					require.Contains(t, err.Error(), `"RoomReserved"`)
					require.Contains(t, err.Error(), "reverse-DNS kebab-case")
				})
			}
		})
	})

	t.Run("screen image that leads to no file", func(t *testing.T) {
		t.Run("json output reports the rule at warning severity, at the image, and exits 1", func(t *testing.T) {
			path := writeTemp(t, "shop.emod", missingImageEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "screen/missing-image-asset", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(7), entries[0]["line"])
		})

		t.Run("text output names the rule, the screen and the path as written", func(t *testing.T) {
			path := writeTemp(t, "shop.emod", missingImageEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+`:7: [screen/missing-image-asset] screen "CheckoutPage" names image "./wireframes/checkout.png", which leads to no file`, err.Error())
		})

		t.Run("reports nothing once the file is at the path", func(t *testing.T) {
			path := writeTemp(t, "shop.emod", missingImageEmod)
			mockups := filepath.Join(filepath.Dir(path), "wireframes")
			require.NoError(t, os.Mkdir(mockups, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(mockups, "checkout.png"), []byte("png"), 0o644))

			require.NoError(t, cli.RunLint(path, "text"))
		})
	})

	t.Run("automation reading no view", func(t *testing.T) {
		t.Run("json output reports the rule at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "no_todo_list.emod", automationWithoutViewEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "automation/missing-todo-list", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(45), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "RemindOnDueDate")
		})

		t.Run("text output names the rule, the automation and the line it is declared on", func(t *testing.T) {
			path := writeTemp(t, "no_todo_list.emod", automationWithoutViewEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+`:45: [automation/missing-todo-list] automation "RemindOnDueDate" reads no view, so nothing in the model shows what work is outstanding; project a view of pending work and read it`, err.Error())
		})
	})

	t.Run("view read by nothing", func(t *testing.T) {
		t.Run("json output reports the rule at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "never_read.emod", viewNeverReadEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "view/never-read", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(66), entries[0]["line"])
		})

		t.Run("text output names the rule, the view and the line it is declared on", func(t *testing.T) {
			path := writeTemp(t, "never_read.emod", viewNeverReadEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+`:66: [view/never-read] view "MemberLoansView" is read by no screen, automation or translation, so nothing in the model says who acts on it; give the shows block of the screen that opens on it a reads entry, or name it as a processor's todo list`, err.Error())
		})
	})

	t.Run("spec/command-without-spec", func(t *testing.T) {
		t.Run("json output reports the rule at info severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "uncovered_command.emod", commandWithoutSpecEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "spec/command-without-spec", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(45), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "ReturnCopy")
		})

		t.Run("text output names the rule, the command and the line it is declared on", func(t *testing.T) {
			path := writeTemp(t, "uncovered_command.emod", commandWithoutSpecEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), path)
			require.Contains(t, err.Error(), "[spec/command-without-spec]")
			require.Contains(t, err.Error(), `command "ReturnCopy" is not exercised by any spec`)
		})
	})

	t.Run("spec/no-rejection-path", func(t *testing.T) {
		t.Run("json output reports the rule at info severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "no_rejection.emod", noRejectionPathEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "info", entries[0]["severity"])
			require.Equal(t, "spec/no-rejection-path", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(45), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "ReturnCopy")
		})

		t.Run("text output names the rule, the command and the line it is declared on", func(t *testing.T) {
			path := writeTemp(t, "no_rejection.emod", noRejectionPathEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), path)
			require.Contains(t, err.Error(), "[spec/no-rejection-path]")
			require.Contains(t, err.Error(), `command "ReturnCopy" is exercised by specs but none states a rejection`)
		})
	})

	t.Run("spec/invariant-never-exercised", func(t *testing.T) {
		t.Run("json output reports the rule at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "unexercised_invariant.emod", invariantNeverExercisedEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "spec/invariant-never-exercised", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(10), entries[0]["line"])
			require.Contains(t, entries[0]["message"], "FiveCopiesPerMember")
			require.Contains(t, entries[0]["message"], "Loan")
		})

		t.Run("text output names the rule, the invariant and the line it is declared on", func(t *testing.T) {
			path := writeTemp(t, "unexercised_invariant.emod", invariantNeverExercisedEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), path)
			require.Contains(t, err.Error(), "[spec/invariant-never-exercised]")
			require.Contains(t, err.Error(), `invariant "FiveCopiesPerMember" in aggregate "Loan" is not referenced by any rejection`)
		})
	})

	t.Run("spec/given-outside-boundary", func(t *testing.T) {
		t.Run("json output reports the rule at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "outside_boundary.emod", givenOutsideBoundaryEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "spec/given-outside-boundary", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Contains(t, entries[0]["message"], "CopyBorrowed")
			require.Contains(t, entries[0]["message"], "aggregate")
		})

		t.Run("text output names the rule, the event and the line it is written on", func(t *testing.T) {
			path := writeTemp(t, "outside_boundary.emod", givenOutsideBoundaryEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), path)
			require.Contains(t, err.Error(), "[spec/given-outside-boundary]")
			require.Contains(t, err.Error(), `given event "CopyBorrowed" names an event declared by aggregate "Loan" instead of aggregate "Reader"`)
		})

		t.Run("DCB arm: json output reports the DCB-arm message at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "outside_boundary_dcb.emod", givenOutsideBoundaryDCBEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1)
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "spec/given-outside-boundary", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Contains(t, entries[0]["message"], "DeskReleased")
			require.Contains(t, entries[0]["message"], "decides_on")
		})

		t.Run("DCB arm: text output names the rule, the event and the line it is written on", func(t *testing.T) {
			path := writeTemp(t, "outside_boundary_dcb.emod", givenOutsideBoundaryDCBEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), path)
			require.Contains(t, err.Error(), "[spec/given-outside-boundary]")
			require.Contains(t, err.Error(), `given event "DeskReleased" names an event command "ClaimDesk"'s decides_on does not list`)
		})

		t.Run("value arm: json output reports the value-level message at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "value_outside_boundary.emod", givenValueOutsideBoundaryEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1, "the fixture is written to trip this arm and no other rule")
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "spec/given-outside-boundary", entries[0]["rule"])
			require.Equal(t, path, entries[0]["file"])
			require.Equal(t, float64(39), entries[0]["line"],
				"the line the given payload is written on")
			require.Equal(t, `given event "DeskClaimed" states deskId "D-4210" while command "ClaimDesk"'s `+
				`when payload states deskId "D-5817", so tag "desk" excludes it from the query`, entries[0]["message"])
		})

		t.Run("value arm: text output names the rule, the field and the line the given payload is written on", func(t *testing.T) {
			path := writeTemp(t, "value_outside_boundary.emod", givenValueOutsideBoundaryEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+`:39: [spec/given-outside-boundary] given event "DeskClaimed" states deskId "D-4210" `+
				`while command "ClaimDesk"'s when payload states deskId "D-5817", so tag "desk" excludes it from the query`,
				err.Error())
		})

		t.Run("value arm: validate fails on the same model", func(t *testing.T) {
			path := writeTemp(t, "value_outside_boundary.emod", givenValueOutsideBoundaryEmod)

			err := cli.RunValidate(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Contains(t, err.Error(), "[spec/given-outside-boundary]")
			require.Contains(t, err.Error(), `states deskId "D-4210"`)
		})

		t.Run("conjunction: json output reports the disagreeing field alone at warning severity and exits 1", func(t *testing.T) {
			path := writeTemp(t, "conjunctive_value.emod", conjunctiveValueOutsideBoundaryEmod)

			var err error
			output := captureStdout(t, func() {
				err = cli.RunLint(path, "json")
			})

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)

			var entries []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(output), &entries))
			require.Len(t, entries, 1,
				"the payloads agree on the field the second predicate tags, and the fixture trips no other rule")
			require.Equal(t, "warning", entries[0]["severity"])
			require.Equal(t, "spec/given-outside-boundary", entries[0]["rule"])
			require.Equal(t, float64(40), entries[0]["line"])
			require.Equal(t, `given event "DeskClaimed" states deskId "D-4210" while command "ClaimDesk"'s `+
				`when payload states deskId "D-5817", so tag "desk" excludes it from the query`, entries[0]["message"])
		})

		t.Run("conjunction: text output names the rule and the disagreeing field", func(t *testing.T) {
			path := writeTemp(t, "conjunctive_value.emod", conjunctiveValueOutsideBoundaryEmod)

			err := cli.RunLint(path, "text")

			var lintErr *cli.LintError
			require.True(t, errors.As(err, &lintErr))
			require.Equal(t, 1, lintErr.ExitCode)
			require.Equal(t, path+`:40: [spec/given-outside-boundary] given event "DeskClaimed" states deskId "D-4210" `+
				`while command "ClaimDesk"'s when payload states deskId "D-5817", so tag "desk" excludes it from the query`,
				err.Error())
		})

		t.Run("value arm: a number parsed from source compares by value, not by the text it was written with", func(t *testing.T) {
			t.Run("12.5 against a given payload's 12.50 reports nothing", func(t *testing.T) {
				path := writeTemp(t, "late_fee.emod", lateFeeValueEmod("12.5"))

				require.NoError(t, cli.RunLint(path, "text"))
			})

			t.Run("12.75 against the same given payload reports once", func(t *testing.T) {
				path := writeTemp(t, "late_fee.emod", lateFeeValueEmod("12.75"))

				err := cli.RunLint(path, "text")

				require.Error(t, err)
				require.Equal(t, path+`:40: [spec/given-outside-boundary] given event "LateFeeCharged" states lateFee 12.50 `+
					`while command "ChargeLateFee"'s when payload states lateFee 12.75, so tag "fee" excludes it from the query`,
					err.Error())
			})
		})

		t.Run("conjunction: redundant parentheses report exactly what the same model without them does", func(t *testing.T) {
			bare := writeTemp(t, "conjunctive_value.emod", conjunctiveValueOutsideBoundaryEmod)
			parenthesised := writeTemp(t, "parenthesised_value.emod", parenthesisedConjunctiveValueEmod)

			bareErr := cli.RunLint(bare, "text")
			parenthesisedErr := cli.RunLint(parenthesised, "text")

			require.Error(t, bareErr)
			require.Error(t, parenthesisedErr)
			require.Equal(t,
				strings.Replace(bareErr.Error(), bare, "<model>", 1),
				strings.Replace(parenthesisedErr.Error(), parenthesised, "<model>", 1))
		})
	})
}

func TestLintExplain(t *testing.T) {
	t.Run("known rule prints description and returns no error", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("state-obsession")
			require.NoError(t, err)
		})

		require.Contains(t, output, "generic state-change suffixes")
		require.Contains(t, output, "OrderUpdated")
	})

	t.Run("dcb rule prints description and returns no error", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("dcb/query-too-broad")
			require.NoError(t, err)
		})

		require.Contains(t, output, "decides_on")
	})

	t.Run("automation rule prints description and returns no error", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("automation/missing-todo-list")
			require.NoError(t, err)
		})

		require.Contains(t, output, "todo list")
		require.Regexp(t, `\breads\b`, output)
	})

	t.Run("view rule names the screen that reads a view, and no trigger", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("view/never-read")
			require.NoError(t, err)
		})

		require.Contains(t, output, "screen")
		require.Contains(t, output, `"shows" block`)
		require.NotRegexp(t, `\btrigger\b`, output)
	})

	t.Run("spec rule prints description and returns no error", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("spec/command-without-spec")
			require.NoError(t, err)
		})

		require.Contains(t, output, "no spec exercises")
		require.Contains(t, output, "not adopted specs")
	})

	t.Run("rejection-path rule prints description and returns no error", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("spec/no-rejection-path")
			require.NoError(t, err)
		})

		require.Contains(t, output, "rejection")
		require.Contains(t, output, "happy-path")
	})

	t.Run("outcome rule says when it reports, what stops it, and that a spec of another slice does not count", func(t *testing.T) {
		output := captureStdout(t, func() {
			require.NoError(t, cli.RunLintExplain("spec/outcome-without-spec"))
		})

		for _, phrase := range []string{
			`"command -> event:"`,
			`a spec on the same slice names the command in its "when"`,
			`whose "when" names the command and whose "then" list names the event`,
			`a spec in another slice does not count`,
		} {
			require.Contains(t, output, phrase)
		}
	})

	t.Run("validator-emitted orphan rules print descriptions and return no error", func(t *testing.T) {
		for _, rule := range []string{"orphan-command", "orphan-event"} {
			output := captureStdout(t, func() {
				err := cli.RunLintExplain(rule)
				require.NoError(t, err)
			})

			require.Contains(t, output, "flow")
		}
	})

	t.Run("unknown rule returns error", func(t *testing.T) {
		err := cli.RunLintExplain("dcb/nonexistent")

		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown rule")
		require.Contains(t, err.Error(), "dcb/nonexistent")
	})

	t.Run("the boundary rule is explained once, covering its value-level arm alongside the two type-level ones", func(t *testing.T) {
		output := captureStdout(t, func() {
			err := cli.RunLintExplain("spec/given-outside-boundary")
			require.NoError(t, err)
		})

		require.Contains(t, output, "the boundary is the aggregate")
		require.Contains(t, output, "must appear in the list of events the command queries")
		require.Contains(t, output, "a different value for the tagged field")
		require.Contains(t, output, `one joined by "&&"`,
			"the description must not promise a check the or and not arms deliberately do not perform")
		require.Contains(t, output, "the field the event's own tags block binds the key to")
	})

	t.Run("screen/missing-image-asset says what it checks, which commands run it, and that the model still works", func(t *testing.T) {
		output := captureStdout(t, func() {
			require.NoError(t, cli.RunLintExplain("screen/missing-image-asset"))
		})

		for _, phrase := range []string{
			"relative to the .emod file",
			`Only "emod lint" and "emod validate" run it`,
			"the viewer, the desktop app, the editor and the MCP tools do not",
			`"emod validate" exit 1`,
			"still parses, exports and draws",
		} {
			require.Contains(t, output, phrase)
		}
	})

	t.Run("all rules have descriptions", func(t *testing.T) {
		rules := []string{
			"orphan-command",
			"orphan-event",
			"state-obsession",
			"property-sourcing",
			"command-in-disguise",
			"command-past-tense",
			"view-naming",
			"view/never-read",
			"left-chair",
			"god-view",
			"clickbait-event",
			"dcb-in-aggregate-mode",
			"aggregate-in-dcb-mode",
			"dcb/untagged-event",
			"dcb/query-too-broad",
			"dcb/single-tag-everywhere",
			"dcb/orphan-tag-key",
			"automation/missing-todo-list",
			"flow/rejection-without-spec",
			"spec/outcome-without-spec",
			"spec/command-without-spec",
			"spec/no-rejection-path",
			"spec/invariant-never-exercised",
			"spec/given-outside-boundary",
			"wire/type-format",
			"screen/missing-image-asset",
			"bed",
			"screen/never-shown",
		}
		for _, rule := range rules {
			t.Run(rule, func(t *testing.T) {
				output := captureStdout(t, func() {
					err := cli.RunLintExplain(rule)
					require.NoError(t, err)
				})
				require.NotEmpty(t, output)
			})
		}
	})
}
