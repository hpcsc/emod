//go:build unit

package query_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/query"
	"github.com/stretchr/testify/require"
)

const hotelModel = `screen "BookingForm" {
}

context "Hotel" {
  aggregate "Stay" {
    invariants {
      RoomFree = "A room holds one booking at a time"
    }

    slice "Book Room" {
      shows {
        screen  = BookingForm
        reads   = RoomsView
        command = BookRoom
      }

      command "BookRoom" {
      }

      event "RoomBooked" {
      }

      flow = <<-FLOW
        command -> event:    BookRoom -> RoomBooked
        command -> rejected: BookRoom -> RoomFree
      FLOW
    }

    slice "Show Rooms" {
      view "RoomsView" {
        subscribes = [RoomBooked]
      }
    }

    slice "Confirm Booking" {
      automation "Confirmer" {
        on      = RoomBooked
        after   = "15m"
        command = SendConfirmation

        target {
          context = Mail
        }
      }
    }

    slice "Sweep Bookings" {
      automation "Sweeper" {
        every   = "0 2 * * *"
        reads   = RoomsView
        command = ReleaseRoom
      }

      command "ReleaseRoom" {
      }

      event "RoomReleased" {
      }

      flow = <<-FLOW
        command -> event: ReleaseRoom -> RoomReleased
      FLOW
    }

    slice "Import Booking" {
      translation "PartnerImport" {
        external_system = "Partner API"
        command         = BookRoom

        event "BookingImported" {
        }
      }
    }
  }
}

context "Mail" {
  aggregate "Message" {
    slice "Send Confirmation" {
      command "SendConfirmation" {
      }

      event "ConfirmationSent" {
      }

      flow = <<-FLOW
        command -> event: SendConfirmation -> ConfirmationSent
      FLOW
    }
  }
}
`

type walked struct {
	Label string
	After string
	Name  string
	From  string
	Depth int
}

func walkOf(tree query.Tree) []walked {
	steps := make([]walked, len(tree.Steps))
	for i, step := range tree.Steps {
		steps[i] = walked{Label: step.Label, After: step.After, Name: step.Name, From: step.From.Name, Depth: step.Depth}
	}
	return steps
}

func TestTrace(t *testing.T) {
	t.Run("what follows", func(t *testing.T) {
		t.Run("lists each element one time, breadth-first, under the first element that reaches it", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "RoomBooked", query.TraceOptions{})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "subscribes", Name: "RoomsView", From: "RoomBooked", Depth: 1},
				{Label: "on", After: "15m", Name: "Confirmer", From: "RoomBooked", Depth: 1},
				{Label: "reads", Name: "BookingForm", From: "RoomsView", Depth: 2},
				{Label: "reads", Name: "Sweeper", From: "RoomsView", Depth: 2},
				{Label: "command", Name: "SendConfirmation", From: "Confirmer", Depth: 2},
				{Label: "command", Name: "BookRoom", From: "BookingForm", Depth: 3},
				{Label: "command", Name: "ReleaseRoom", From: "Sweeper", Depth: 3},
				{Label: "flow", Name: "ConfirmationSent", From: "SendConfirmation", Depth: 3},
				{Label: "rejected", Name: "RoomFree", From: "BookRoom", Depth: 4},
				{Label: "flow", Name: "BookingImported", From: "BookRoom", Depth: 4},
				{Label: "flow", Name: "RoomReleased", From: "ReleaseRoom", Depth: 4},
			}, walkOf(tree))
		})

		t.Run("a step carries the kind, the place and the line of the element, the element that reaches it, and a step into another context", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "Confirmer", query.TraceOptions{})

			require.NoError(t, err)
			require.Equal(t, query.Tree{
				Root: query.Node{
					Element:   query.Element{Kind: query.KindAutomation, Name: "Confirmer"},
					Context:   "Hotel",
					Aggregate: "Stay",
					Slice:     "Confirm Booking",
					Line:      36,
				},
				Steps: []query.Step{
					{
						Label: "command",
						Node: query.Node{
							Element:   query.Element{Kind: query.KindCommand, Name: "SendConfirmation"},
							Context:   "Mail",
							Aggregate: "Message",
							Slice:     "Send Confirmation",
							Line:      80,
						},
						From:           query.Element{Kind: query.KindAutomation, Name: "Confirmer"},
						CrossesContext: true,
						Depth:          1,
					},
					{
						Label: "flow",
						Node: query.Node{
							Element:   query.Element{Kind: query.KindEvent, Name: "ConfirmationSent"},
							Context:   "Mail",
							Aggregate: "Message",
							Slice:     "Send Confirmation",
							Line:      83,
						},
						From:  query.Element{Kind: query.KindCommand, Name: "SendConfirmation"},
						Depth: 2,
					},
				},
			}, tree)
		})

		t.Run("the walk reaches an invariant through rejected, and starts at an external system through from", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "Partner API", query.TraceOptions{NoViews: true})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "from", Name: "PartnerImport", From: "Partner API", Depth: 1},
				{Label: "command", Name: "BookRoom", From: "PartnerImport", Depth: 2},
				{Label: "flow", Name: "RoomBooked", From: "BookRoom", Depth: 3},
				{Label: "rejected", Name: "RoomFree", From: "BookRoom", Depth: 3},
				{Label: "flow", Name: "BookingImported", From: "BookRoom", Depth: 3},
				{Label: "on", After: "15m", Name: "Confirmer", From: "RoomBooked", Depth: 4},
				{Label: "command", Name: "SendConfirmation", From: "Confirmer", Depth: 5},
				{Label: "flow", Name: "ConfirmationSent", From: "SendConfirmation", Depth: 6},
			}, walkOf(tree))
		})

		t.Run("an element that nothing follows gives no step", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "ConfirmationSent", query.TraceOptions{})

			require.NoError(t, err)
			require.Equal(t, []query.Step{}, tree.Steps)
		})
	})

	t.Run("upstream", func(t *testing.T) {
		t.Run("lists what leads to the element, through the edges backward", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "ConfirmationSent", query.TraceOptions{Upstream: true})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "flow", Name: "SendConfirmation", From: "ConfirmationSent", Depth: 1},
				{Label: "command", Name: "Confirmer", From: "SendConfirmation", Depth: 2},
				{Label: "on", After: "15m", Name: "RoomBooked", From: "Confirmer", Depth: 3},
				{Label: "flow", Name: "BookRoom", From: "RoomBooked", Depth: 4},
				{Label: "command", Name: "BookingForm", From: "BookRoom", Depth: 5},
				{Label: "command", Name: "PartnerImport", From: "BookRoom", Depth: 5},
				{Label: "reads", Name: "RoomsView", From: "BookingForm", Depth: 6},
				{Label: "from", Name: "Partner API", From: "PartnerImport", Depth: 6},
			}, walkOf(tree))
		})
	})

	t.Run("screens", func(t *testing.T) {
		const checkoutModel = `screen "CartDrawer" {
}

screen "CheckoutPage" {
}

context "Shop" {
  slice "Show Cart" {
    event "CartUpdated" {
    }

    view "CartView" {
      subscribes = [CartUpdated]
    }
  }

  slice "Apply Discount" {
    shows {
      screen  = CheckoutPage
      reads   = CartView
      command = ApplyDiscount
    }

    command "ApplyDiscount" {
    }
  }
}

context "Billing" {
  slice "Pay Order" {
    shows {
      screen  = CheckoutPage
      command = PayOrder
    }

    command "PayOrder" {
    }
  }
}
`

		t.Run("a screen reaches each command that its shows blocks name, from the line of its declaration, and a step out of it crosses no context", func(t *testing.T) {
			tree, err := query.Trace(parse(t, checkoutModel), "CheckoutPage", query.TraceOptions{Kind: query.KindScreen})

			require.NoError(t, err)
			require.Equal(t, query.Tree{
				Root: query.Node{Element: query.Element{Kind: query.KindScreen, Name: "CheckoutPage"}, Line: 4},
				Steps: []query.Step{
					{
						Label: "command",
						Node: query.Node{
							Element: query.Element{Kind: query.KindCommand, Name: "ApplyDiscount"},
							Context: "Shop",
							Slice:   "Apply Discount",
							Line:    24,
						},
						From:  query.Element{Kind: query.KindScreen, Name: "CheckoutPage"},
						Depth: 1,
					},
					{
						Label: "command",
						Node: query.Node{
							Element: query.Element{Kind: query.KindCommand, Name: "PayOrder"},
							Context: "Billing",
							Slice:   "Pay Order",
							Line:    36,
						},
						From:  query.Element{Kind: query.KindScreen, Name: "CheckoutPage"},
						Depth: 1,
					},
				},
			}, tree)
		})

		t.Run("upstream, a screen reaches each view that its shows blocks read", func(t *testing.T) {
			tree, err := query.Trace(parse(t, checkoutModel), "CheckoutPage", query.TraceOptions{Kind: query.KindScreen, Upstream: true})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "reads", Name: "CartView", From: "CheckoutPage", Depth: 1},
				{Label: "subscribes", Name: "CartUpdated", From: "CartView", Depth: 2},
			}, walkOf(tree))
		})

		t.Run("upstream, a command reaches the screen whose shows block names it, and no step into or out of the screen crosses a context", func(t *testing.T) {
			tree, err := query.Trace(parse(t, checkoutModel), "ApplyDiscount", query.TraceOptions{Upstream: true})

			require.NoError(t, err)
			require.Equal(t, query.Tree{
				Root: query.Node{
					Element: query.Element{Kind: query.KindCommand, Name: "ApplyDiscount"},
					Context: "Shop",
					Slice:   "Apply Discount",
					Line:    24,
				},
				Steps: []query.Step{
					{
						Label: "command",
						Node:  query.Node{Element: query.Element{Kind: query.KindScreen, Name: "CheckoutPage"}, Line: 4},
						From:  query.Element{Kind: query.KindCommand, Name: "ApplyDiscount"},
						Depth: 1,
					},
					{
						Label: "reads",
						Node: query.Node{
							Element: query.Element{Kind: query.KindView, Name: "CartView"},
							Context: "Shop",
							Slice:   "Show Cart",
							Line:    12,
						},
						From:  query.Element{Kind: query.KindScreen, Name: "CheckoutPage"},
						Depth: 2,
					},
					{
						Label: "subscribes",
						Node: query.Node{
							Element: query.Element{Kind: query.KindEvent, Name: "CartUpdated"},
							Context: "Shop",
							Slice:   "Show Cart",
							Line:    9,
						},
						From:  query.Element{Kind: query.KindView, Name: "CartView"},
						Depth: 3,
					},
				},
			}, tree)
		})
	})

	t.Run("views", func(t *testing.T) {
		t.Run("the walk follows the reads of each entry of a shows block's list", func(t *testing.T) {
			const checkoutModel = `screen "CheckoutPage" {
}

context "Shop" {
  slice "Show Cart" {
    event "CartUpdated" {
    }

    event "DiscountApplied" {
    }

    view "CartView" {
      subscribes = [CartUpdated]
    }

    view "DiscountView" {
      subscribes = [DiscountApplied]
    }
  }

  slice "Apply Discount" {
    shows {
      screen = CheckoutPage
      reads  = [CartView, DiscountView]
    }
  }
}
`
			tree, err := query.Trace(parse(t, checkoutModel), "DiscountApplied", query.TraceOptions{})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "subscribes", Name: "DiscountView", From: "DiscountApplied", Depth: 1},
				{Label: "reads", Name: "CheckoutPage", From: "DiscountView", Depth: 2},
			}, walkOf(tree))
		})

		t.Run("no views leaves out the subscribes and reads edges, so the walk misses the scheduled automation", func(t *testing.T) {
			tree, err := query.Trace(parse(t, hotelModel), "RoomBooked", query.TraceOptions{NoViews: true})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "on", After: "15m", Name: "Confirmer", From: "RoomBooked", Depth: 1},
				{Label: "command", Name: "SendConfirmation", From: "Confirmer", Depth: 2},
				{Label: "flow", Name: "ConfirmationSent", From: "SendConfirmation", Depth: 3},
			}, walkOf(tree))
		})
	})

	t.Run("lookup", func(t *testing.T) {
		const twoKindsModel = `context "Desk" {
  slice "Check In" {
    command "CheckIn" {
    }

    event "CheckedIn" {
    }

    flow = <<-FLOW
      command -> event: CheckIn -> CheckedIn
    FLOW
  }

  slice "Log Check In" {
    event "CheckIn" {
    }
  }
}
`

		t.Run("a name that two kinds declare stops with each match", func(t *testing.T) {
			_, err := query.Trace(parse(t, twoKindsModel), "CheckIn", query.TraceOptions{})

			var ambiguous *query.AmbiguousNameError
			require.True(t, errors.As(err, &ambiguous))
			require.Equal(t, []query.Kind{query.KindCommand, query.KindEvent}, ambiguous.Kinds())
			require.EqualError(t, err, `the model declares "CheckIn" more than one time: as command in Desk, as event in Desk`)
		})

		t.Run("a screen that shares its name with a command is named with no context, as the model declares it", func(t *testing.T) {
			model := parse(t, `screen "CheckIn" {
}

context "Desk" {
  slice "Check In" {
    shows {
      screen  = CheckIn
      command = CheckIn
    }

    command "CheckIn" {
    }
  }
}
`)

			_, err := query.Trace(model, "CheckIn", query.TraceOptions{})

			require.EqualError(t, err, `the model declares "CheckIn" more than one time: as screen, as command in Desk`)
		})

		t.Run("a kind picks the element of that kind", func(t *testing.T) {
			tree, err := query.Trace(parse(t, twoKindsModel), "CheckIn", query.TraceOptions{Kind: query.KindCommand})

			require.NoError(t, err)
			require.Equal(t, []walked{
				{Label: "flow", Name: "CheckedIn", From: "CheckIn", Depth: 1},
			}, walkOf(tree))
		})

		t.Run("an invariant that two scopes declare stops with each scope, also with its kind", func(t *testing.T) {
			model := parse(t, `context "Stays" {
  invariants {
    Open = "The hotel takes stays only while it is open"
  }

  aggregate "Room" {
    invariants {
      Open = "A room takes stays only while it is open"
    }
  }
}
`)

			_, err := query.Trace(model, "Open", query.TraceOptions{Kind: query.KindInvariant})

			require.EqualError(t, err, `the model declares "Open" more than one time: as invariant in Stays, as invariant in Stays > Room`)
		})

		t.Run("a name that the model does not declare lists the closest element names", func(t *testing.T) {
			_, err := query.Trace(parse(t, hotelModel), "Sweepr", query.TraceOptions{})

			require.EqualError(t, err, `the model declares no element named "Sweepr"; the closest names are Sweeper`)
		})

		t.Run("a name of another kind than the one asked for names the kind that declares it", func(t *testing.T) {
			_, err := query.Trace(parse(t, hotelModel), "Sweeper", query.TraceOptions{Kind: query.KindCommand})

			require.EqualError(t, err, `the model declares "Sweeper" as automation, not as command`)
		})
	})

	t.Run("elements", func(t *testing.T) {
		t.Run("lists each element of the model once, screens first, then the elements of each slice, then the invariants", func(t *testing.T) {
			elements := query.Elements(parse(t, hotelModel))

			require.Equal(t, []query.Element{
				{Kind: query.KindScreen, Name: "BookingForm"},
				{Kind: query.KindCommand, Name: "BookRoom"},
				{Kind: query.KindEvent, Name: "RoomBooked"},
				{Kind: query.KindView, Name: "RoomsView"},
				{Kind: query.KindAutomation, Name: "Confirmer"},
				{Kind: query.KindCommand, Name: "ReleaseRoom"},
				{Kind: query.KindEvent, Name: "RoomReleased"},
				{Kind: query.KindAutomation, Name: "Sweeper"},
				{Kind: query.KindTranslation, Name: "PartnerImport"},
				{Kind: query.KindEvent, Name: "BookingImported"},
				{Kind: query.KindExternalSystem, Name: "Partner API"},
				{Kind: query.KindCommand, Name: "SendConfirmation"},
				{Kind: query.KindEvent, Name: "ConfirmationSent"},
				{Kind: query.KindInvariant, Name: "RoomFree"},
			}, elements)
		})

		t.Run("a name that two slices declare as one kind, and an invariant name that two scopes declare, is one element", func(t *testing.T) {
			model := parse(t, `context "Stays" {
  invariants {
    Open = "The hotel takes stays only while it is open"
  }

  aggregate "Room" {
    invariants {
      Open = "A room takes stays only while it is open"
    }

    slice "Book Room" {
      event "RoomBooked" {
      }
    }

    slice "Rebook Room" {
      event "RoomBooked" {
      }
    }
  }
}
`)

			require.Equal(t, []query.Element{
				{Kind: query.KindEvent, Name: "RoomBooked"},
				{Kind: query.KindInvariant, Name: "Open"},
			}, query.Elements(model))
		})

		t.Run("a name that the model declares as two kinds is one element of each kind", func(t *testing.T) {
			model := parse(t, `screen "CheckIn" {
}

context "Desk" {
  slice "Check In" {
    shows {
      screen  = CheckIn
      command = CheckIn
    }

    command "CheckIn" {
    }
  }
}
`)

			require.Equal(t, []query.Element{
				{Kind: query.KindScreen, Name: "CheckIn"},
				{Kind: query.KindCommand, Name: "CheckIn"},
			}, query.Elements(model))
		})

		t.Run("a context, an aggregate and a slice are not elements", func(t *testing.T) {
			model := parse(t, `context "Booking" {
  aggregate "Room" {
    slice "Hold Room" {
      event "RoomHeld" {
      }
    }
  }
}
`)

			require.Equal(t, []query.Element{
				{Kind: query.KindEvent, Name: "RoomHeld"},
			}, query.Elements(model))
		})

		t.Run("for each name of an example and each kind of a trace, the trace finds the name exactly when the list holds that element", func(t *testing.T) {
			for _, example := range examples.All() {
				model := parse(t, example.Source)
				elements := query.Elements(model)
				require.NotEmpty(t, elements, example.Name)

				for _, listed := range elements {
					for _, kind := range query.TraceKinds {
						_, err := query.Trace(model, listed.Name, query.TraceOptions{Kind: kind})

						var unknown *query.UnknownNameError
						inList := slices.Contains(elements, query.Element{Kind: kind, Name: listed.Name})
						require.Equal(t, !inList, errors.As(err, &unknown),
							"%s: %s %q is in the list: %t; the trace answers: %v", example.Name, kind, listed.Name, inList, err)
					}
				}
			}
		})
	})
}
