//go:build unit

package review_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hpcsc/emod/internal/ai/review"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/stretchr/testify/require"
)

const sharedSpecNames = `emod = 1

model "Shop" {
}

context "Shop" {
  aggregate "Cart" {
    slice "Add Item" {
      command "AddItem" {
      }

      spec "is refused when the cart is closed" {
        when = AddItem
        then = rejected(CartOpen)
      }
    }

    slice "Remove Item" {
      command "RemoveItem" {
      }

      spec "is refused when the cart is closed" {
        when = RemoveItem
        then = rejected(CartOpen)
      }
    }

    slice "Check Out" {
      command "CheckOut" {
      }
    }
  }
}
`

const sharedInvariantNames = `emod = 1

model "Lending" {
}

context "Lending" {
  mode = mixed

  invariants {
    OneCopyPerLoan = "A loan covers one copy"
  }

  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers one copy of one title"
    }
  }
}
`

const sharedCommandNames = `emod = 1

model "Shop" {
}

context "Billing" {
  aggregate "Invoice" {
    slice "Send Invoice" {
      command "Notify" {
      }
    }
  }
}

context "Shipping" {
  mode = dcb

  slice "Ship Order" {
    command "Notify" {
    }
  }
}
`

const dcbSpecs = `emod = 1

model "Shop" {
}

context "Shipping" {
  mode = dcb

  slice "Ship Order" {
    command "ShipOrder" {
    }

    spec "ships a paid order" {
      when = ShipOrder
      then = rejected(OrderPaid)
    }
  }

  slice "Cancel Order" {
    command "CancelOrder" {
    }

    spec "cancels an open order" {
      when = CancelOrder
      then = rejected(OrderOpen)
    }
  }
}
`

func parsedModel(t *testing.T, source, filename string) *ast.Model {
	t.Helper()
	model, diagnostics := oracle.Parse(source, filename)
	require.Empty(t, diagnostics)
	return model
}

func lending(t *testing.T) *ast.Model {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", "lending.emod"))
	require.NoError(t, err)
	return parsedModel(t, string(source), "lending.emod")
}

func positionsIn(model *ast.Model, elements []review.Element) map[review.Element]ast.Position {
	found := map[review.Element]ast.Position{}
	for _, element := range elements {
		if position, ok := element.PositionIn(model); ok {
			found[element] = position
		}
	}
	return found
}

func nodePositionsIn(model *ast.Model, elements []review.Element) map[review.Element]ast.Position {
	found := map[review.Element]ast.Position{}
	for _, element := range elements {
		if position, ok := element.NodePositionIn(model); ok {
			found[element] = position
		}
	}
	return found
}

func TestElement(t *testing.T) {
	t.Run("position", func(t *testing.T) {
		t.Run("each element of the ten kinds with no scope is at the name of its declaration", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "lending.emod", Line: line, Column: column}
			}
			expected := map[review.Element]ast.Position{
				{Kind: "context", Name: "Catalogue"}:             at(9, 9),
				{Kind: "aggregate", Name: "Title"}:               at(10, 13),
				{Kind: "slice", Name: "Add Title"}:               at(11, 11),
				{Kind: "command", Name: "AddTitle"}:              at(12, 15),
				{Kind: "event", Name: "TitleAdded"}:              at(18, 13),
				{Kind: "context", Name: "Lending"}:               at(31, 9),
				{Kind: "invariant", Name: "OneDeskPerReader"}:    at(35, 5),
				{Kind: "invariant", Name: "OneReaderPerDesk"}:    at(36, 5),
				{Kind: "aggregate", Name: "Member"}:              at(39, 13),
				{Kind: "slice", Name: "Join Library"}:            at(40, 11),
				{Kind: "command", Name: "JoinLibrary"}:           at(41, 15),
				{Kind: "aggregate", Name: "Loan"}:                at(49, 13),
				{Kind: "invariant", Name: "FiveCopiesPerMember"}: at(51, 7),
				{Kind: "invariant", Name: "OneLoanPerCopy"}:      at(52, 7),
				{Kind: "slice", Name: "Borrow Copy"}:             at(55, 11),
				{Kind: "command", Name: "BorrowCopy"}:            at(56, 15),
				{Kind: "command", Name: "RenewLoan"}:             at(62, 15),
				{Kind: "event", Name: "CopyBorrowed"}:            at(68, 13),
				{Kind: "event", Name: "LoanRenewed"}:             at(74, 13),
				{Kind: "spec", Name: "borrows a free copy"}:      at(85, 12),
				{Kind: "spec", Name: "renews a loan"}:            at(90, 12),
				{Kind: "slice", Name: "Show Loans"}:              at(97, 11),
				{Kind: "view", Name: "LoansView"}:                at(98, 12),
				{Kind: "view", Name: "OverdueLoansView"}:         at(102, 12),
				{Kind: "slice", Name: "Recall Copy"}:             at(108, 9),
				{Kind: "command", Name: "RecallCopy"}:            at(109, 13),
				{Kind: "automation", Name: "OverdueRecaller"}:    at(115, 16),
				{Kind: "automation", Name: "NightlyRecaller"}:    at(121, 16),
				{Kind: "slice", Name: "Import Copies"}:           at(128, 9),
				{Kind: "command", Name: "ImportCopy"}:            at(129, 13),
				{Kind: "translation", Name: "SupplierFeed"}:      at(135, 17),
				{Kind: "event", Name: "CopyDelivered"}:           at(140, 13),
				{Kind: "translation", Name: "DonationFeed"}:      at(147, 17),
				{Kind: "event", Name: "CopyDonated"}:             at(152, 13),
			}
			elements := make([]review.Element, 0, len(expected))
			for element := range expected {
				elements = append(elements, element)
			}

			require.Equal(t, expected, positionsIn(lending(t), elements))
		})

		t.Run("an element whose name the model declares only as another kind is not found", func(t *testing.T) {
			found := positionsIn(lending(t), []review.Element{
				{Kind: "command", Name: "CopyBorrowed"},
				{Kind: "screen", Name: "LendingDesk"},
				{Kind: "model", Name: "Lending"},
			})

			require.Empty(t, found)
		})

		t.Run("an element with an empty name is not found, also beside a command block that the parse keeps with an empty name", func(t *testing.T) {
			source := "emod = 1\n\nmodel \"Shop\" {\n}\n\ncontext \"Shop\" {\n  aggregate \"Cart\" {\n    slice \"Add Item\" {\n      command {\n      }\n    }\n  }\n}\n"
			recovered, diagnostics := oracle.Parse(source, "shop.emod")
			require.NotEmpty(t, diagnostics)
			require.Equal(t, "", recovered.SliceRefs()[0].Slice.Commands[0].Name)

			found := positionsIn(recovered, []review.Element{{Kind: "command"}, {Kind: "command", Scope: "Add Item"}})

			require.Empty(t, found)
		})

		t.Run("a spec name that two slices share is not found with no scope", func(t *testing.T) {
			found := positionsIn(parsedModel(t, sharedSpecNames, "shop.emod"), []review.Element{{Kind: "spec", Name: "is refused when the cart is closed"}})

			require.Empty(t, found)
		})

		t.Run("a spec name that two slices share is found in the slice that the scope names", func(t *testing.T) {
			first := review.Element{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Add Item"}
			second := review.Element{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Remove Item"}

			found := positionsIn(parsedModel(t, sharedSpecNames, "shop.emod"), []review.Element{first, second})

			require.Equal(t, map[review.Element]ast.Position{
				first:  {Filename: "shop.emod", Line: 12, Column: 12},
				second: {Filename: "shop.emod", Line: 22, Column: 12},
			}, found)
		})

		t.Run("a spec name that two slices share is not found with the scope of a slice that holds neither, or of the aggregate that holds both", func(t *testing.T) {
			found := positionsIn(parsedModel(t, sharedSpecNames, "shop.emod"), []review.Element{
				{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Check Out"},
				{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Cart"},
			})

			require.Empty(t, found)
		})

		t.Run("an invariant name that a context and its aggregate share is not found with no scope", func(t *testing.T) {
			found := positionsIn(parsedModel(t, sharedInvariantNames, "lending.emod"), []review.Element{{Kind: "invariant", Name: "OneCopyPerLoan"}})

			require.Empty(t, found)
		})

		t.Run("an invariant name that a context and its aggregate share is found in the block that the scope names, as the context declares one itself", func(t *testing.T) {
			ofAggregate := review.Element{Kind: "invariant", Name: "OneCopyPerLoan", Scope: "Loan"}
			ofContext := review.Element{Kind: "invariant", Name: "OneCopyPerLoan", Scope: "Lending"}

			found := positionsIn(parsedModel(t, sharedInvariantNames, "lending.emod"), []review.Element{ofAggregate, ofContext})

			require.Equal(t, map[review.Element]ast.Position{
				ofAggregate: {Filename: "lending.emod", Line: 15, Column: 7},
				ofContext:   {Filename: "lending.emod", Line: 10, Column: 5},
			}, found)
		})

		t.Run("a command name that two contexts declare is found in the context that the scope names, and not with no scope", func(t *testing.T) {
			inBilling := review.Element{Kind: "command", Name: "Notify", Scope: "Billing"}
			inShipping := review.Element{Kind: "command", Name: "Notify", Scope: "Shipping"}

			found := positionsIn(parsedModel(t, sharedCommandNames, "shop.emod"), []review.Element{inBilling, inShipping, {Kind: "command", Name: "Notify"}})

			require.Equal(t, map[review.Element]ast.Position{
				inBilling:  {Filename: "shop.emod", Line: 9, Column: 15},
				inShipping: {Filename: "shop.emod", Line: 19, Column: 13},
			}, found)
		})

		t.Run("a scope finds the element that a block of its name declares or holds", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "lending.emod", Line: line, Column: column}
			}
			expected := map[review.Element]ast.Position{
				{Kind: "command", Name: "BorrowCopy", Scope: "Borrow Copy"}:         at(56, 15),
				{Kind: "command", Name: "BorrowCopy", Scope: "Loan"}:                at(56, 15),
				{Kind: "command", Name: "BorrowCopy", Scope: "Lending"}:             at(56, 15),
				{Kind: "event", Name: "CopyDelivered", Scope: "Import Copies"}:      at(140, 13),
				{Kind: "event", Name: "CopyDelivered", Scope: "Lending"}:            at(140, 13),
				{Kind: "slice", Name: "Borrow Copy", Scope: "Loan"}:                 at(55, 11),
				{Kind: "slice", Name: "Borrow Copy", Scope: "Lending"}:              at(55, 11),
				{Kind: "slice", Name: "Recall Copy", Scope: "Lending"}:              at(108, 9),
				{Kind: "aggregate", Name: "Loan", Scope: "Lending"}:                 at(49, 13),
				{Kind: "invariant", Name: "FiveCopiesPerMember", Scope: "Loan"}:     at(51, 7),
				{Kind: "invariant", Name: "FiveCopiesPerMember", Scope: "Lending"}:  at(51, 7),
				{Kind: "invariant", Name: "OneDeskPerReader", Scope: "Lending"}:     at(35, 5),
				{Kind: "spec", Name: "renews a loan", Scope: "Borrow Copy"}:         at(90, 12),
				{Kind: "automation", Name: "NightlyRecaller", Scope: "Recall Copy"}: at(121, 16),
				{Kind: "translation", Name: "DonationFeed", Scope: "Import Copies"}: at(147, 17),
				{Kind: "view", Name: "OverdueLoansView", Scope: "Show Loans"}:       at(102, 12),
			}
			elements := make([]review.Element, 0, len(expected))
			for element := range expected {
				elements = append(elements, element)
			}

			require.Equal(t, expected, positionsIn(lending(t), elements))
		})

		t.Run("a scope that names no block that holds the element finds nothing, also when the name alone is unique", func(t *testing.T) {
			found := positionsIn(lending(t), []review.Element{
				{Kind: "command", Name: "BorrowCopy", Scope: "Show Loans"},
				{Kind: "command", Name: "BorrowCopy", Scope: "Member"},
				{Kind: "command", Name: "BorrowCopy", Scope: "Catalogue"},
				{Kind: "command", Name: "BorrowCopy", Scope: "Lending Desk"},
				{Kind: "invariant", Name: "OneDeskPerReader", Scope: "Loan"},
				{Kind: "aggregate", Name: "Loan", Scope: "Catalogue"},
			})

			require.Empty(t, found)
		})

		t.Run("a context with any scope finds nothing", func(t *testing.T) {
			found := positionsIn(lending(t), []review.Element{
				{Kind: "context", Name: "Lending", Scope: "Lending"},
				{Kind: "context", Name: "Lending", Scope: "Catalogue"},
			})

			require.Empty(t, found)
		})
	})

	t.Run("node position", func(t *testing.T) {
		t.Run("an element of a kind that the diagram draws, and the event that a translation declares, is at the name of its own declaration", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "lending.emod", Line: line, Column: column}
			}
			expected := map[review.Element]ast.Position{
				{Kind: "context", Name: "Lending"}:                      at(31, 9),
				{Kind: "aggregate", Name: "Loan"}:                       at(49, 13),
				{Kind: "slice", Name: "Borrow Copy"}:                    at(55, 11),
				{Kind: "slice", Name: "Recall Copy"}:                    at(108, 9),
				{Kind: "command", Name: "BorrowCopy"}:                   at(56, 15),
				{Kind: "event", Name: "CopyBorrowed"}:                   at(68, 13),
				{Kind: "view", Name: "LoansView"}:                       at(98, 12),
				{Kind: "automation", Name: "OverdueRecaller"}:           at(115, 16),
				{Kind: "translation", Name: "SupplierFeed"}:             at(135, 17),
				{Kind: "event", Name: "CopyDelivered"}:                  at(140, 13),
				{Kind: "event", Name: "CopyDonated"}:                    at(152, 13),
				{Kind: "command", Name: "RecallCopy", Scope: "Lending"}: at(109, 13),
			}
			elements := make([]review.Element, 0, len(expected))
			for element := range expected {
				elements = append(elements, element)
			}

			require.Equal(t, expected, nodePositionsIn(lending(t), elements))
		})

		t.Run("a spec is at the name of the slice that declares it, in a slice of an aggregate", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "lending.emod", Line: line, Column: column}
			}

			found := nodePositionsIn(lending(t), []review.Element{
				{Kind: "spec", Name: "borrows a free copy"},
				{Kind: "spec", Name: "renews a loan", Scope: "Borrow Copy"},
			})

			require.Equal(t, map[review.Element]ast.Position{
				{Kind: "spec", Name: "borrows a free copy"}:                 at(55, 11),
				{Kind: "spec", Name: "renews a loan", Scope: "Borrow Copy"}: at(55, 11),
			}, found)
		})

		t.Run("a spec name that two slices of an aggregate share is at the name of the slice that the scope names", func(t *testing.T) {
			first := review.Element{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Add Item"}
			second := review.Element{Kind: "spec", Name: "is refused when the cart is closed", Scope: "Remove Item"}

			found := nodePositionsIn(parsedModel(t, sharedSpecNames, "shop.emod"), []review.Element{first, second})

			require.Equal(t, map[review.Element]ast.Position{
				first:  {Filename: "shop.emod", Line: 8, Column: 11},
				second: {Filename: "shop.emod", Line: 18, Column: 11},
			}, found)
		})

		t.Run("a spec is at the name of the slice that declares it, in a slice that a context in mode dcb declares", func(t *testing.T) {
			shipping := review.Element{Kind: "spec", Name: "ships a paid order"}
			cancelling := review.Element{Kind: "spec", Name: "cancels an open order"}

			found := nodePositionsIn(parsedModel(t, dcbSpecs, "shop.emod"), []review.Element{shipping, cancelling})

			require.Equal(t, map[review.Element]ast.Position{
				shipping:   {Filename: "shop.emod", Line: 9, Column: 9},
				cancelling: {Filename: "shop.emod", Line: 19, Column: 9},
			}, found)
		})

		t.Run("an invariant of an aggregate is at the name of the aggregate, and an invariant of a context at the name of the context", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "lending.emod", Line: line, Column: column}
			}

			found := nodePositionsIn(lending(t), []review.Element{
				{Kind: "invariant", Name: "FiveCopiesPerMember"},
				{Kind: "invariant", Name: "OneLoanPerCopy"},
				{Kind: "invariant", Name: "OneDeskPerReader"},
			})

			require.Equal(t, map[review.Element]ast.Position{
				{Kind: "invariant", Name: "FiveCopiesPerMember"}: at(49, 13),
				{Kind: "invariant", Name: "OneLoanPerCopy"}:      at(49, 13),
				{Kind: "invariant", Name: "OneDeskPerReader"}:    at(31, 9),
			}, found)
		})

		t.Run("an invariant name that a context and its aggregate share is at the name of the block that the scope names", func(t *testing.T) {
			ofAggregate := review.Element{Kind: "invariant", Name: "OneCopyPerLoan", Scope: "Loan"}
			ofContext := review.Element{Kind: "invariant", Name: "OneCopyPerLoan", Scope: "Lending"}

			found := nodePositionsIn(parsedModel(t, sharedInvariantNames, "lending.emod"), []review.Element{ofAggregate, ofContext})

			require.Equal(t, map[review.Element]ast.Position{
				ofAggregate: {Filename: "lending.emod", Line: 13, Column: 13},
				ofContext:   {Filename: "lending.emod", Line: 6, Column: 9},
			}, found)
		})

		t.Run("an element of another kind, with no name, with a scope that does not hold it, or with a name that two blocks share and no scope, has no node position", func(t *testing.T) {
			found := nodePositionsIn(lending(t), []review.Element{
				{Kind: "command", Name: "CopyBorrowed"},
				{Kind: "screen", Name: "LendingDesk"},
				{Kind: "spec"},
				{Kind: "command", Name: "BorrowCopy", Scope: "Show Loans"},
				{Kind: "spec", Name: "renews a loan", Scope: "Show Loans"},
				{Kind: "invariant", Name: "OneDeskPerReader", Scope: "Loan"},
				{Kind: "context", Name: "Lending", Scope: "Lending"},
			})
			sharedSpec := nodePositionsIn(parsedModel(t, sharedSpecNames, "shop.emod"), []review.Element{{Kind: "spec", Name: "is refused when the cart is closed"}})
			sharedInvariant := nodePositionsIn(parsedModel(t, sharedInvariantNames, "lending.emod"), []review.Element{{Kind: "invariant", Name: "OneCopyPerLoan"}})

			require.Empty(t, found)
			require.Empty(t, sharedSpec)
			require.Empty(t, sharedInvariant)
		})
	})
}
