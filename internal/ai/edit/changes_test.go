//go:build unit

package edit_test

import (
	"strings"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ai/edit"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/stretchr/testify/require"
)

const extendHoldSlice = `    slice "Extend a Hold" {
      command "ExtendHold" {
        fields {
          holdId = required(string)
        }
      }

      event "HoldExtended" {
        fields {
          holdId = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ExtendHold -> HoldExtended
      FLOW
    }

`

const eventFirstSlice = `    slice "Extend a Hold" {
      event "HoldExtended" {
        fields {
          holdId = required(string)
        }
      }

      command "ExtendHold" {
        fields {
          holdId = required(string)
        }
      }
    }

`

const billingContext = `
context "Billing" {
  mode = dcb

  invariants {
    InvoicePaidOnce     = "An invoice is paid at most once"
    InvoiceNumberedOnce = "An invoice has one number"
  }

  aggregate "Ledger" {
    invariants {
      LedgerBalanced = "The entries of the ledger sum to zero"
    }

    slice "Post Entry" {
      command "PostEntry" {
        fields {
          entryId = required(string)
        }
      }
    }
  }

  aggregate "Archive" {
  }

  slice "Issue Invoice" {
    command "IssueInvoice" {
      fields {
        invoiceId = required(string)
      }
    }

    command "VoidInvoice" {
      fields {
        invoiceId = required(string)
      }
    }

    event "InvoiceIssued" {
      fields {
        invoiceId = required(string)
      }
    }

    event "InvoiceVoided" {
      fields {
        invoiceId = required(string)
      }
    }

    spec "issues an invoice" {
      when = IssueInvoice({ invoiceId = "I-1" })
      then = [InvoiceIssued({ invoiceId = "I-1" })]
    }

    spec "voids an invoice" {
      when = VoidInvoice({ invoiceId = "I-1" })
      then = [InvoiceVoided({ invoiceId = "I-1" })]
    }
  }

  slice "Invoice Totals" {
    view "InvoiceTotalsView" {
      subscribes = [InvoiceIssued]

      fields {
        invoiceId = required(string)
      }
    }

    view "OverdueInvoicesView" {
      subscribes = [InvoiceIssued, InvoiceVoided]

      fields {
        invoiceId = required(string)
      }
    }
  }

  slice "Remind Payer" {
    automation "PayerReminder" {
      on      = InvoiceIssued
      command = IssueInvoice
    }

    automation "DunningRunner" {
      on      = InvoiceVoided
      command = VoidInvoice
    }
  }

  slice "Import Payment" {
    translation "BankImport" {
      external_system = "Bank API"
      command         = IssueInvoice

      event "PaymentImported" {
        fields {
          paymentId = required(string)
        }
      }
    }

    translation "CardImport" {
      external_system = "Card API"
      command         = IssueInvoice

      event "CardPaymentImported" {
        fields {
          cardPaymentId = required(string)
        }
      }
    }
  }
}
`

const namesakes = `emod = 1

model "Namesakes" {
}

context "Orders" {
  invariants {
    OneOpen = "An order is open once"
  }

  aggregate "Order" {
    invariants {
      Settled = "An order is settled once"
    }

    slice "Archive" {
      description = "Archives an order"
    }

    slice "Place Order" {
      event "OrderNoted" {
        fields {
          placedBy = required(string)
        }
      }

      event "OrderLogged" {
        fields {
          placedAt = required(timestamp)
        }
      }
    }

    slice "Cancel Order" {
      event "OrderNoted" {
        fields {
          cancelledBy = required(string)
        }
      }

      event "OrderLogged" {
        fields {
          cancelledAt = required(timestamp)
        }
      }
    }
  }

  aggregate "Refund" {
    invariants {
      Settled = "A refund is settled once"
    }

    slice "Archive" {
      description = "Archives a refund"
    }
  }
}

context "Returns" {
  invariants {
    OneOpen = "A return is open once"
  }

  aggregate "Order" {
    slice "Archive" {
      description = "Archives a returned order"
    }
  }
}
`

func hotel(t *testing.T) string {
	t.Helper()
	for _, example := range examples.All() {
		if example.Name == "specs_hotel" {
			return example.Source
		}
	}
	require.FailNow(t, "the example specs_hotel is missing")
	return ""
}

func replaced(t *testing.T, source, old, new string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(source, old), "the source holds %q once", old)
	return strings.Replace(source, old, new, 1)
}

func parsed(t *testing.T, source string) *ast.Model {
	t.Helper()
	model, diagnostics := oracle.Parse(source, "hotel.emod")
	require.Empty(t, diagnostics)
	return model
}

func inFocus(action, kind, name string) edit.Change {
	return edit.Change{Action: action, Kind: kind, Name: name, InFocus: true}
}

func outside(action, kind, name string) edit.Change {
	return edit.Change{Action: action, Kind: kind, Name: name, InFocus: false}
}

const holdExtendedOnce = "      HoldExtendedOnce          = \"A hold is extended at most once\"\n"

func withHoldExtension(t *testing.T, source string) string {
	t.Helper()
	extended := replaced(t, source, "      HoldReleasedOnce          = \"A hold is released exactly once\"\n",
		"      HoldReleasedOnce          = \"A hold is released exactly once\"\n"+holdExtendedOnce)
	return replaced(t, extended, `    slice "Release Hold" {`, extendHoldSlice+`    slice "Release Hold" {`)
}

func withVoidInvoiceChanged(t *testing.T, source string) string {
	t.Helper()
	return replaced(t, source, "    command \"VoidInvoice\" {\n      fields {\n        invoiceId = required(string)\n",
		"    command \"VoidInvoice\" {\n      fields {\n        invoiceId = required(string)\n        reason    = required(string)\n")
}

func TestChanges(t *testing.T) {
	t.Run("list", func(t *testing.T) {
		t.Run("a new slice with a command and an event lists the slice, the command and the event as added, and no other element", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, `    slice "Release Hold" {`, extendHoldSlice+`    slice "Release Hold" {`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
			}, changes)
		})

		t.Run("a removed invariant lists as removed", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, "      HoldReleasedOnce          = \"A hold is released exactly once\"\n", "")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("removed", "invariant", "HoldReleasedOnce")}, changes)
		})

		t.Run("a changed field of a command lists the command as changed, and not its slice, its aggregate or its context", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, "          guestName = required(string)\n          checkIn   = required(date)\n",
				"          guestName = optional(string)\n          checkIn   = required(date)\n")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("changed", "command", "ReserveRoom")}, changes)
		})

		t.Run("a change of a spec, a view or an automation in a slice of both texts lists that element, and not its slice", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, "        then  = rejected(OneOutstandingHoldPerRoom)\n      }\n",
				"        then  = rejected(OneOutstandingHoldPerRoom)\n      }\n\n      spec \"holds a room for a returning guest\" {\n        when = HoldRoom({ roomId = \"101\" })\n        then = [RoomHeld({ roomId = \"101\" })]\n      }\n")
			after = replaced(t, after, `"Rooms bookable right now — neither held nor reserved"`, `"Rooms that a guest can book now"`)
			after = replaced(t, after, `        after   = "24h"`, `        after   = "48h"`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("added", "spec", "holds a room for a returning guest"),
				inFocus("changed", "view", "AvailableRoomsView"),
				inFocus("changed", "automation", "ExpiredHoldReleaser"),
			}, changes)
		})

		t.Run("a changed event of a translation lists the event as changed, and not the translation", func(t *testing.T) {
			before := hotel(t) + billingContext
			after := replaced(t, before, "          paymentId = required(string)\n", "          paymentId = required(string)\n          amount    = required(int)\n")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("changed", "event", "PaymentImported")}, changes)
		})

		t.Run("a changed statement of an invariant lists the invariant as changed", func(t *testing.T) {
			before := hotel(t) + billingContext
			after := replaced(t, before, `"An invoice is paid at most once"`, `"An invoice is paid exactly once"`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("changed", "invariant", "InvoicePaidOnce")}, changes)
		})

		t.Run("a block moved to another line with no other change lists nothing", func(t *testing.T) {
			before := hotel(t)
			start := strings.Index(before, `    slice "Available Rooms" {`)
			end := strings.Index(before, `    slice "Unreleased Holds" {`)
			after := replaced(t, before[:start]+before[end:], `    slice "Reserve a Room" {`, before[start:end]+`    slice "Reserve a Room" {`)
			require.Less(t, strings.Index(after, `slice "Available Rooms"`), strings.Index(after, `slice "Reserve a Room"`))

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Empty(t, changes)
		})

		t.Run("a renamed event lists the old name as removed and the new name as added", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, `event "HoldReleased" {`, `event "HoldFreed" {`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("added", "event", "HoldFreed"),
				inFocus("removed", "event", "HoldReleased"),
			}, changes)
		})

		t.Run("a new screen and a new context list each element that they declare as added, in the order of the text", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n}\n\nscreen \"InvoiceList\" {\n}\n") + billingContext

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("added", "screen", "InvoiceList"),
				inFocus("added", "context", "Billing"),
				inFocus("added", "invariant", "InvoicePaidOnce"),
				inFocus("added", "invariant", "InvoiceNumberedOnce"),
				inFocus("added", "aggregate", "Ledger"),
				inFocus("added", "invariant", "LedgerBalanced"),
				inFocus("added", "slice", "Post Entry"),
				inFocus("added", "command", "PostEntry"),
				inFocus("added", "aggregate", "Archive"),
				inFocus("added", "slice", "Issue Invoice"),
				inFocus("added", "command", "IssueInvoice"),
				inFocus("added", "command", "VoidInvoice"),
				inFocus("added", "event", "InvoiceIssued"),
				inFocus("added", "event", "InvoiceVoided"),
				inFocus("added", "spec", "issues an invoice"),
				inFocus("added", "spec", "voids an invoice"),
				inFocus("added", "slice", "Invoice Totals"),
				inFocus("added", "view", "InvoiceTotalsView"),
				inFocus("added", "view", "OverdueInvoicesView"),
				inFocus("added", "slice", "Remind Payer"),
				inFocus("added", "automation", "PayerReminder"),
				inFocus("added", "automation", "DunningRunner"),
				inFocus("added", "slice", "Import Payment"),
				inFocus("added", "translation", "BankImport"),
				inFocus("added", "event", "PaymentImported"),
				inFocus("added", "translation", "CardImport"),
				inFocus("added", "event", "CardPaymentImported"),
			}, changes)
		})

		for _, namesake := range []struct {
			scenario string
			removed  string
			change   edit.Change
		}{
			{
				scenario: "an event removed from the first of two slices that declare events of one name lists that event once",
				removed:  "      event \"OrderLogged\" {\n        fields {\n          placedAt = required(timestamp)\n        }\n      }\n",
				change:   inFocus("removed", "event", "OrderLogged"),
			},
			{
				scenario: "an invariant removed from the first of two aggregates that declare invariants of one name lists that invariant once",
				removed:  "      Settled = \"An order is settled once\"\n",
				change:   inFocus("removed", "invariant", "Settled"),
			},
			{
				scenario: "an invariant removed from the first of two contexts that declare invariants of one name lists that invariant once",
				removed:  "    OneOpen = \"An order is open once\"\n",
				change:   inFocus("removed", "invariant", "OneOpen"),
			},
			{
				scenario: "a slice removed from the first of two aggregates and of two contexts that declare slices of one name lists that slice once",
				removed:  "    slice \"Archive\" {\n      description = \"Archives an order\"\n    }\n",
				change:   inFocus("removed", "slice", "Archive"),
			},
		} {
			t.Run(namesake.scenario, func(t *testing.T) {
				before := namesakes
				after := replaced(t, before, namesake.removed, "")

				changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

				require.Equal(t, []edit.Change{namesake.change}, changes)
			})
		}

		t.Run("a changed event of one slice lists that event once, when another slice declares an event of the same name", func(t *testing.T) {
			before := namesakes
			after := replaced(t, before, "          placedBy = required(string)\n", "          placedBy = optional(string)\n")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("changed", "event", "OrderNoted")}, changes)
		})

		t.Run("one of two equal events of one name in one slice, removed, lists as removed", func(t *testing.T) {
			after := namesakes
			before := replaced(t, after, "      event \"OrderLogged\" {\n        fields {\n          placedAt",
				"      event \"OrderNoted\" {\n        fields {\n          placedBy = required(string)\n        }\n      }\n\n      event \"OrderLogged\" {\n        fields {\n          placedAt")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{inFocus("removed", "event", "OrderNoted")}, changes)
		})

		t.Run("the added and the changed elements come in the order of the new text, then the removed elements", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, `    slice "Release Hold" {`, eventFirstSlice+`    slice "Release Hold" {`)
			after = replaced(t, after, "          guestName = required(string)\n          checkIn   = required(date)\n",
				"          guestName = optional(string)\n          checkIn   = required(date)\n")
			after = replaced(t, after, "      RoomNotDoubleBooked       = \"A room has at most one active reservation for any date range\"\n", "")

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("changed", "command", "ReserveRoom"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "event", "HoldExtended"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("removed", "invariant", "RoomNotDoubleBooked"),
			}, changes)
		})

		t.Run("the removed elements come in the order of the text before the change", func(t *testing.T) {
			after := hotel(t)
			before := replaced(t, after, `    slice "Release Hold" {`, eventFirstSlice+`    slice "Release Hold" {`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), nil)

			require.Equal(t, []edit.Change{
				inFocus("removed", "slice", "Extend a Hold"),
				inFocus("removed", "event", "HoldExtended"),
				inFocus("removed", "command", "ExtendHold"),
			}, changes)
		})
	})

	t.Run("focus", func(t *testing.T) {
		t.Run("with the event RoomHeld as the focus, a new invariant and a new slice of its context are in focus", func(t *testing.T) {
			before := hotel(t)
			after := withHoldExtension(t, before)

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "event", Name: "RoomHeld"})

			require.Equal(t, []edit.Change{
				inFocus("added", "invariant", "HoldExtendedOnce"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
			}, changes)
		})

		t.Run("with the event RoomHeld as the focus, a change in another context is outside the focus", func(t *testing.T) {
			before := hotel(t) + billingContext
			after := withVoidInvoiceChanged(t, withHoldExtension(t, before))

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "event", Name: "RoomHeld"})

			require.Equal(t, []edit.Change{
				inFocus("added", "invariant", "HoldExtendedOnce"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
				outside("changed", "command", "VoidInvoice"),
			}, changes)
		})

		t.Run("with the context Reservations as the focus, its elements are in focus and the elements of another context are not", func(t *testing.T) {
			before := hotel(t) + billingContext
			after := withVoidInvoiceChanged(t, replaced(t, before, `event "HoldReleased" {`, `event "HoldFreed" {`))
			after = replaced(t, after, `context "Billing" {`, "context \"Billing\" {\n  description = \"Bills the guests\"\n")

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "context", Name: "Reservations"})

			require.Equal(t, []edit.Change{
				inFocus("added", "event", "HoldFreed"),
				outside("changed", "context", "Billing"),
				outside("changed", "command", "VoidInvoice"),
				inFocus("removed", "event", "HoldReleased"),
			}, changes)
		})

		t.Run("with the screen ReservationForm as the focus, a change of that screen is in focus, and a change of another screen, of a slice or of an event of the same name is not", func(t *testing.T) {
			before := replaced(t, hotel(t), "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n}\n\nscreen \"HoldList\" {\n}\n")
			after := replaced(t, before, "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n  description = \"Books a room\"\n}\n")
			after = replaced(t, after, "screen \"HoldList\" {\n}\n", "screen \"HoldList\" {\n  description = \"Lists the holds\"\n}\n")
			after = replaced(t, after, `event "HoldReleased" {`, `event "ReservationForm" {`)
			after = replaced(t, after, "    slice \"Release Hold\" {\n", "    slice \"Release Hold\" {\n      description = \"Frees a held room\"\n\n")

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "screen", Name: "ReservationForm"})

			require.Equal(t, []edit.Change{
				inFocus("changed", "screen", "ReservationForm"),
				outside("changed", "screen", "HoldList"),
				outside("changed", "slice", "Release Hold"),
				outside("added", "event", "ReservationForm"),
				outside("removed", "event", "HoldReleased"),
			}, changes)
		})

		t.Run("with a shows block of the screen ReservationForm as the focus, the changes of the contexts of the slices that show it and of that screen are in focus", func(t *testing.T) {
			before := replaced(t, hotel(t), "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n}\n\nscreen \"HoldList\" {\n}\n") + billingContext
			after := withVoidInvoiceChanged(t, withHoldExtension(t, before))
			after = replaced(t, after, "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n  description = \"Books a room\"\n}\n")
			after = replaced(t, after, "screen \"HoldList\" {\n}\n", "screen \"HoldList\" {\n  description = \"Lists the holds\"\n}\n")
			after = replaced(t, after, `view "OverdueInvoicesView" {`, `view "ReservationForm" {`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "shows", Name: "ReservationForm"})

			require.Equal(t, []edit.Change{
				inFocus("changed", "screen", "ReservationForm"),
				outside("changed", "screen", "HoldList"),
				inFocus("added", "invariant", "HoldExtendedOnce"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
				outside("changed", "command", "VoidInvoice"),
				outside("added", "view", "ReservationForm"),
				outside("removed", "view", "OverdueInvoicesView"),
			}, changes)
		})

		t.Run("with a shows block of the screen ReservationForm as the focus, a slice that shows the screen in its second shows block puts its context in focus", func(t *testing.T) {
			before := hotel(t) + replaced(t, billingContext, "  slice \"Issue Invoice\" {\n",
				"  slice \"Issue Invoice\" {\n    shows {\n      screen = InvoiceList\n    }\n\n    shows {\n      screen = ReservationForm\n    }\n\n")
			after := withVoidInvoiceChanged(t, before)

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "shows", Name: "ReservationForm"})

			require.Equal(t, []edit.Change{inFocus("changed", "command", "VoidInvoice")}, changes)
		})

		t.Run("with the event RoomHeld as the focus, a change of a screen is outside the focus", func(t *testing.T) {
			before := hotel(t)
			after := replaced(t, before, "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n  description = \"Books a room\"\n}\n")
			after = replaced(t, after, `event "HoldReleased" {`, `event "HoldFreed" {`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "event", Name: "RoomHeld"})

			require.Equal(t, []edit.Change{
				outside("changed", "screen", "ReservationForm"),
				inFocus("added", "event", "HoldFreed"),
				inFocus("removed", "event", "HoldReleased"),
			}, changes)
		})

		t.Run("with a focus that two contexts declare, the changes of both contexts are in focus", func(t *testing.T) {
			before := namesakes + "\ncontext \"Shipping\" {\n  invariants {\n    ShippedOnce = \"An order ships once\"\n  }\n}\n"
			after := replaced(t, before, "      description = \"Archives a returned order\"\n", "      description = \"Archives an order that came back\"\n")
			after = replaced(t, after, "          placedBy = required(string)\n", "          placedBy = optional(string)\n")
			after = replaced(t, after, `"An order ships once"`, `"An order ships at most once"`)

			changes := edit.Changes(parsed(t, before), parsed(t, after), &edit.Focus{Kind: "invariant", Name: "OneOpen"})

			require.Equal(t, []edit.Change{
				inFocus("changed", "event", "OrderNoted"),
				inFocus("changed", "slice", "Archive"),
				outside("changed", "invariant", "ShippedOnce"),
			}, changes)
		})

		for _, unknown := range []struct {
			scenario string
			focus    *edit.Focus
		}{
			{scenario: "with no focus, every change is in focus", focus: nil},
			{scenario: "with a focus that names no element of the text before the change, every change is in focus", focus: &edit.Focus{Kind: "event", Name: "RoomBooked"}},
			{scenario: "with a focus whose name the text before the change declares for another kind, every change is in focus", focus: &edit.Focus{Kind: "command", Name: "RoomHeld"}},
			{scenario: "with a focus that only the proposed text declares, every change is in focus", focus: &edit.Focus{Kind: "event", Name: "HoldExtended"}},
			{scenario: "with a focus of another kind that is named as a screen that a slice shows, every change is in focus", focus: &edit.Focus{Kind: "event", Name: "ReservationForm"}},
			{scenario: "with a shows block of a screen that no slice of the text before the change shows as the focus, every change is in focus", focus: &edit.Focus{Kind: "shows", Name: "InvoiceList"}},
		} {
			t.Run(unknown.scenario, func(t *testing.T) {
				before := hotel(t) + billingContext
				after := withVoidInvoiceChanged(t, withHoldExtension(t, before))

				changes := edit.Changes(parsed(t, before), parsed(t, after), unknown.focus)

				require.Equal(t, []edit.Change{
					inFocus("added", "invariant", "HoldExtendedOnce"),
					inFocus("added", "slice", "Extend a Hold"),
					inFocus("added", "command", "ExtendHold"),
					inFocus("added", "event", "HoldExtended"),
					inFocus("changed", "command", "VoidInvoice"),
				}, changes)
			})
		}
	})
}
