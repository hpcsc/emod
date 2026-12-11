//go:build unit

package specs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
	"github.com/hpcsc/emod/internal/test"
)

func TestGaps(t *testing.T) {
	t.Run("rejection entries", func(t *testing.T) {
		t.Run("the slice of the worked example gets a gap for each rejection entry, in the order of the flow", func(t *testing.T) {
			model := parsed(t, test.SpecGapLibraryLending, "spec-gaps.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneLoanPerCopy"},
					Findings: []string{
						`spec-gaps.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveLoansPerMember"},
					Findings: []string{
						`spec-gaps.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("each rejection entry of a model with no spec gets a gap, in an aggregate and on a dcb context", func(t *testing.T) {
			model := test.WithoutSpecs(test.RejectionLibraryLendingModel(t))

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`rejections.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Return Copy",
					Command:    "ReturnCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`rejections.emod:75: [flow/rejection-without-spec] command "ReturnCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Claim Desk",
					Command:    "ClaimDesk",
					Invariants: []string{"OneReaderPerDesk"},
					Findings: []string{
						`rejections.emod:136: [flow/rejection-without-spec] command "ClaimDesk" can be rejected by invariant "OneReaderPerDesk", but no spec on this slice exercises that rejection`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a gap in an aggregate holds its slice, its context, its aggregate and the declarations that its entry names", func(t *testing.T) {
			model := test.WithoutSpecs(test.RejectionLibraryLendingModel(t))
			lending := model.Contexts[0]
			loan := lending.Aggregates[0]
			borrowCopy := loan.Slices[0]

			gap := specs.Gaps(model)[0]

			require.Same(t, borrowCopy, gap.Slice)
			require.Same(t, lending, gap.Context)
			require.Same(t, loan, gap.Aggregate)
			require.Same(t, borrowCopy.Commands[0], gap.Command)
			require.Same(t, loan.Invariants[0], gap.Invariants[0])
		})

		t.Run("a gap on a dcb context holds its slice, its context, no aggregate and the declarations that its entry names", func(t *testing.T) {
			model := test.WithoutSpecs(test.RejectionLibraryLendingModel(t))
			readingRoom := model.Contexts[1]
			claimDesk := readingRoom.Slices[0]

			gap := specs.Gaps(model)[2]

			require.Same(t, claimDesk, gap.Slice)
			require.Same(t, readingRoom, gap.Context)
			require.Nil(t, gap.Aggregate)
			require.Same(t, claimDesk.Commands[0], gap.Command)
			require.Same(t, readingRoom.Invariants[0], gap.Invariants[0])
		})

		t.Run("a rejection entry that a spec of its own slice exercises gets no gap", func(t *testing.T) {
			model := test.RejectionLibraryLendingModel(t)

			require.Empty(t, specs.Gaps(model))
		})

		t.Run("an entry whose command its context does not declare gets no gap, though another context declares it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      flow = <<-FLOW
        command -> rejected: RenewCopy -> OneCopyPerLoan
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }
}

context "Archive" {
  aggregate "Copy" {
    slice "Renew Copy" {
      command "RenewCopy" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.RejectionWithoutSpec,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:18: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an entry whose invariant its scope does not declare gets no gap, though the enclosing context declares it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  mode = mixed

  invariants {
    DeskFreeAtClosing = "No desk stays claimed past the closing hour"
  }

  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      flow = <<-FLOW
        command -> rejected: BorrowCopy -> DeskFreeAtClosing
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.RejectionWithoutSpec,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:24: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an entry with an empty name gets no gap, beside a command and an invariant with an empty name", func(t *testing.T) {
			entryAt := func(command, invariant string, line int) *ast.Rejection {
				return &ast.Rejection{
					CommandName:   command,
					InvariantName: invariant,
					InvariantPos:  ast.Position{Filename: "lending.emod", Line: line, Column: 41},
				}
			}
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Lending",
				Aggregates: []*ast.Aggregate{{
					Name:       "Loan",
					Invariants: []*ast.Invariant{{Name: ""}, {Name: "OneCopyPerLoan"}},
					Slices: []*ast.Slice{{
						Name:     "Borrow Copy",
						Commands: []*ast.Command{{Name: ""}, {Name: "BorrowCopy"}},
						Rejections: []*ast.Rejection{
							entryAt("", "OneCopyPerLoan", 12),
							entryAt("BorrowCopy", "", 13),
							entryAt("BorrowCopy", "OneCopyPerLoan", 14),
						},
					}},
				}},
			}}}

			require.Equal(t, []gapRecord{{
				Kind:       specs.RejectionWithoutSpec,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:14: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a nil model has no gap", func(t *testing.T) {
			require.Empty(t, specs.Gaps(nil))
		})

		t.Run("a model with no rejection entry has no gap", func(t *testing.T) {
			model := test.WithoutRejections(test.RejectionLibraryLendingModel(t))

			require.Empty(t, specs.Gaps(model))
		})

		t.Run("a rejection spec in another slice does not stop the gap", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }

    slice "Return Copy" {
      spec "refuses a copy already on loan" {
        when = BorrowCopy
        then = rejected(OneCopyPerLoan)
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.RejectionWithoutSpec,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:17: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})
	})

	t.Run("invariants", func(t *testing.T) {
		t.Run("each invariant that no rejection names gets a gap with the first command of its scope, in an aggregate and on a dcb context", func(t *testing.T) {
			model := test.InvariantLibraryLendingModel(t)

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`invariants.emod:13: [spec/invariant-never-exercised] invariant "OneCopyPerLoan" in aggregate "Loan" is not referenced by any rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveCopiesPerMember"},
					Findings: []string{
						`invariants.emod:14: [spec/invariant-never-exercised] invariant "FiveCopiesPerMember" in aggregate "Loan" is not referenced by any rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Claim Desk",
					Command:    "ClaimDesk",
					Invariants: []string{"OneReaderPerDesk"},
					Findings: []string{
						`invariants.emod:64: [spec/invariant-never-exercised] invariant "OneReaderPerDesk" in context "Reading Room" is not referenced by any rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Claim Desk",
					Command:    "ClaimDesk",
					Invariants: []string{"OneDeskPerReader"},
					Findings: []string{
						`invariants.emod:65: [spec/invariant-never-exercised] invariant "OneDeskPerReader" in context "Reading Room" is not referenced by any rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Claim Desk",
					Command:    "ClaimDesk",
					Invariants: []string{"DeskFreeAtClosing"},
					Findings: []string{
						`invariants.emod:66: [spec/invariant-never-exercised] invariant "DeskFreeAtClosing" in context "Reading Room" is not referenced by any rejection`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("the gap goes past a first slice that declares no command, to the first slice that declares one", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Review Loans" {
      view "LoansView" {
      }
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.InvariantNeverExercised,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:9: [spec/invariant-never-exercised] invariant "OneCopyPerLoan" in aggregate "Loan" is not referenced by any rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a slice that declares two commands gives the gap its first command", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RenewLoan" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.InvariantNeverExercised,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:9: [spec/invariant-never-exercised] invariant "OneCopyPerLoan" in aggregate "Loan" is not referenced by any rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a command with an empty name is passed over", func(t *testing.T) {
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Lending",
				Aggregates: []*ast.Aggregate{{
					Name: "Loan",
					Invariants: []*ast.Invariant{
						{Name: "OneCopyPerLoan", NamePos: ast.Position{Filename: "lending.emod", Line: 5, Column: 7}},
					},
					Slices: []*ast.Slice{
						{
							Name:     "Draft Loan",
							NamePos:  ast.Position{Filename: "lending.emod", Line: 8, Column: 5},
							Commands: []*ast.Command{{Name: ""}},
						},
						{
							Name:     "Borrow Copy",
							NamePos:  ast.Position{Filename: "lending.emod", Line: 12, Column: 5},
							Commands: []*ast.Command{{Name: ""}, {Name: "BorrowCopy"}},
						},
					},
				}},
			}}}

			require.Equal(t, []gapRecord{{
				Kind:       specs.InvariantNeverExercised,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan"},
				Findings: []string{
					`lending.emod:5: [spec/invariant-never-exercised] invariant "OneCopyPerLoan" in aggregate "Loan" is not referenced by any rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an invariant whose scope declares no command gets no gap", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Review Loans" {
      view "LoansView" {
      }
    }
  }

  aggregate "Reservation" {
    invariants {
      OneHoldPerCopy = "A copy is held for at most one member at one time"
    }

    slice "Hold Copy" {
      command "HoldCopy" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.InvariantNeverExercised,
				Slice:      "Hold Copy",
				Command:    "HoldCopy",
				Invariants: []string{"OneHoldPerCopy"},
				Findings: []string{
					`lending.emod:20: [spec/invariant-never-exercised] invariant "OneHoldPerCopy" in aggregate "Reservation" is not referenced by any rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("the gap of a context invariant goes to a slice of the context, not to an earlier slice of its aggregate", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  mode = mixed

  invariants {
    DeskFreeAtClosing = "No desk stays claimed past the closing hour"
  }

  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }
    }
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.InvariantNeverExercised,
				Slice:      "Claim Desk",
				Command:    "ClaimDesk",
				Invariants: []string{"DeskFreeAtClosing"},
				Findings: []string{
					`lending.emod:10: [spec/invariant-never-exercised] invariant "DeskFreeAtClosing" in context "Lending" is not referenced by any rejection`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an invariant that a rejection entry names has only the gap of the entry, and the gaps of the other invariants follow it in declaration order", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      FiveCopiesPerMember = "A member holds at most five copies at one time"
      OneCopyPerLoan      = "A copy is on loan to at most one member at one time"
      OneRenewalPerLoan   = "A loan is renewed at most one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:19: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveCopiesPerMember"},
					Findings: []string{
						`lending.emod:9: [spec/invariant-never-exercised] invariant "FiveCopiesPerMember" in aggregate "Loan" is not referenced by any rejection`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneRenewalPerLoan"},
					Findings: []string{
						`lending.emod:11: [spec/invariant-never-exercised] invariant "OneRenewalPerLoan" in aggregate "Loan" is not referenced by any rejection`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})
	})
}

type gapRecord struct {
	Kind       specs.Kind
	Slice      string
	Command    string
	Invariants []string
	Findings   []string
}

func recordsOf(gaps []specs.Gap) []gapRecord {
	var records []gapRecord
	for _, gap := range gaps {
		record := gapRecord{Kind: gap.Kind, Slice: gap.Slice.Name, Command: gap.Command.Name}
		for _, invariant := range gap.Invariants {
			record.Invariants = append(record.Invariants, invariant.Name)
		}
		for _, finding := range gap.Findings {
			record.Findings = append(record.Findings, finding.String())
		}
		records = append(records, record)
	}

	return records
}

func parsed(t *testing.T, source, filename string) *ast.Model {
	t.Helper()

	model, diagnostics := oracle.Parse(source, filename)
	require.Empty(t, diagnostics)

	return model
}
