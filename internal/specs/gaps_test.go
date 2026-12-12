//go:build unit

package specs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
	"github.com/hpcsc/emod/internal/test"
)

func TestGaps(t *testing.T) {
	t.Run("rejection entries", func(t *testing.T) {
		t.Run("the slice of the worked example gets a gap for each rejection entry, in the order of the flow, and no gap for the finding of its command, which each gap closes too", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneLoanPerCopy"},
					Findings: []string{
						`spec-gaps.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveLoansPerMember"},
					Findings: []string{
						`spec-gaps.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a gap in an aggregate holds its slice, its context, its aggregate and the declarations that its entry names", func(t *testing.T) {
			model := test.WithoutSpecs(test.RejectionLibraryLendingModel(t))
			lending := model.Contexts[0]
			loan := lending.Aggregates[0]
			borrowCopy := loan.Slices[0]

			gap := rejectionGaps(specs.Gaps(model))[0]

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

			gap := rejectionGaps(specs.Gaps(model))[2]

			require.Same(t, claimDesk, gap.Slice)
			require.Same(t, readingRoom, gap.Context)
			require.Nil(t, gap.Aggregate)
			require.Same(t, claimDesk.Commands[0], gap.Command)
			require.Same(t, readingRoom.Invariants[0], gap.Invariants[0])
		})

		t.Run("a rejection entry that a spec of its own slice exercises gets no gap", func(t *testing.T) {
			model := test.RejectionLibraryLendingModel(t)

			require.Empty(t, rejectionGaps(specs.Gaps(model)))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a nil model has no gap", func(t *testing.T) {
			require.Empty(t, specs.Gaps(nil))
		})

		t.Run("a model with no rejection entry has no gap of a rejection kind", func(t *testing.T) {
			model := test.WithoutRejections(test.RejectionLibraryLendingModel(t))

			require.Empty(t, rejectionGaps(specs.Gaps(model)))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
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
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})
	})

	t.Run("commands", func(t *testing.T) {
		t.Run("a command that only happy-path specs exercise gets a gap in the slice that declares it, whose invariants are each invariant of its scope, in declaration order", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A copy is on loan to at most one member at one time"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      spec "refuses a copy that is not on loan" {
        when = ReturnCopy
        then = rejected(OneCopyPerLoan)
      }

      spec "refuses a copy of a member over the limit" {
        when = ReturnCopy
        then = rejected(FiveCopiesPerMember)
      }
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{{
				Kind:       specs.NoRejectionPath,
				Slice:      "Borrow Copy",
				Command:    "BorrowCopy",
				Invariants: []string{"OneCopyPerLoan", "FiveCopiesPerMember"},
				Findings: []string{
					`lending.emod:29: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
				},
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("the commands of one slice get their gaps in the order of their declaration", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "RenewLoan" {
      }

      command "BorrowCopy" {
      }

      spec "renews a loan" {
        when = RenewLoan
        then = [LoanRenewed]
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      spec "refuses a copy that is not on loan" {
        when = ReturnCopy
        then = rejected(OneCopyPerLoan)
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "RenewLoan",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:13: [spec/no-rejection-path] command "RenewLoan" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:16: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("the finding of the second command of a slice joins the gap of its rejection entry", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "RenewLoan" {
      }

      command "BorrowCopy" {
      }

      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW

      spec "renews a loan" {
        when = RenewLoan
        then = [LoanRenewed]
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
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
						`lending.emod:20: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
						`lending.emod:16: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "RenewLoan",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:13: [spec/no-rejection-path] command "RenewLoan" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a command that only happy-path specs exercise gets no gap in a scope with no invariant, though the rule reports it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []string{
				`lending.emod:9: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
			}, linesOf(linter.Lint(model)))
			require.Empty(t, rejectionGaps(specs.Gaps(model)))
		})

		t.Run("the command of an invariant gap adds its finding to that gap, and gets no gap of its own", func(t *testing.T) {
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

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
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
					`lending.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
				},
			}}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a command whose rejection entry sits in a later slice gets its own gap first, and the gap of the entry names its finding too", func(t *testing.T) {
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

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Recall Copy" {
      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Recall Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:24: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
						`lending.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a command of another context with the same name gets its own gap, and each gap of that name names both findings, as the rule matches a command by its name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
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
  }
}

context "Archive" {
  aggregate "Shelf" {
    invariants {
      OneCopyPerShelfSlot = "A shelf slot holds at most one copy"
    }

    slice "Borrow Archived Copy" {
      command "BorrowCopy" {
      }

      spec "borrows an archived copy" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Shelve Copy" {
      command "ShelveCopy" {
      }

      spec "refuses a slot that holds a copy" {
        when = ShelveCopy
        then = rejected(OneCopyPerShelfSlot)
      }
    }
  }
}
`, "library.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`library.emod:17: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
						`library.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
						`library.emod:30: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Archived Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerShelfSlot"},
					Findings: []string{
						`library.emod:30: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
						`library.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("within a slice, the command gaps come after the rejection entry gaps and the invariant gaps", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A copy is on loan to at most one member at one time"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RenewLoan" {
      }

      command "ReturnCopy" {
      }

      flow = <<-FLOW
        command -> rejected: ReturnCopy -> OneCopyPerLoan
      FLOW

      spec "renews a loan" {
        when = RenewLoan
        then = [LoanRenewed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow Copy",
					Command:    "ReturnCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:24: [flow/rejection-without-spec] command "ReturnCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
						`lending.emod:20: [spec/command-without-spec] command "ReturnCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:       specs.InvariantNeverExercised,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveCopiesPerMember"},
					Findings: []string{
						`lending.emod:10: [spec/invariant-never-exercised] invariant "FiveCopiesPerMember" in aggregate "Loan" is not referenced by any rejection`,
						`lending.emod:14: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "RenewLoan",
					Invariants: []string{"OneCopyPerLoan", "FiveCopiesPerMember"},
					Findings: []string{
						`lending.emod:17: [spec/no-rejection-path] command "RenewLoan" is exercised by specs but none states a rejection`,
					},
				},
			}, recordsOf(rejectionGaps(specs.Gaps(model))))
		})
	})

	t.Run("boundary", func(t *testing.T) {
		t.Run("each gap of the worked example has each event of its aggregate, an event of another slice among them, in declaration order", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)

			require.Equal(t, [][]string{
				{"CopyBorrowed", "ReservationCollected", "CopyReserved"},
				{"CopyBorrowed", "ReservationCollected", "CopyReserved"},
			}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a gap in an aggregate has the events of its aggregate only, and the gap of a dcb command with no decides_on has each event of its context", func(t *testing.T) {
			model := test.WithoutSpecs(test.RejectionLibraryLendingModel(t))

			require.Equal(t, [][]string{
				{"CopyBorrowed", "CopyReturned"},
				{"CopyBorrowed", "CopyReturned"},
				{"DeskClaimed", "DeskReleased"},
			}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("the gap of a dcb command whose decides_on lists one of two events of its context has that one event", func(t *testing.T) {
			model := parsed(t, deskClaims, "reading.emod")

			require.Equal(t, [][]string{{"DeskReleased"}}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a gap in an aggregate has no event of a sibling aggregate", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }

  aggregate "Reservation" {
    slice "Reserve Copy" {
      event "CopyReserved" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, [][]string{{"CopyBorrowed"}}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("an invariant gap and a command gap on a dcb context have the events of the decides_on of their own command", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskReleased]
      }
    }

    command "MoveDesk" {
      decides_on {
        events = [DeskClaimed]
      }
    }

    event "DeskClaimed" {
    }

    event "DeskReleased" {
    }

    spec "moves a reader to a free desk" {
      when = MoveDesk
      then = [DeskClaimed]
    }
  }
}
`, "reading.emod")
			gaps := rejectionGaps(specs.Gaps(model))

			require.Equal(t, []specs.Kind{specs.InvariantNeverExercised, specs.NoRejectionPath}, []specs.Kind{gaps[0].Kind, gaps[1].Kind})
			require.Equal(t, [][]string{{"DeskReleased"}, {"DeskClaimed"}}, boundariesOf(gaps))
		})

		t.Run("the boundary holds the event of its own context, not an event of another context with the same name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Archive" {
  aggregate "Desk" {
    slice "Log Desk Claim" {
      event "DeskClaimed" {
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskClaimed]
      }
    }

    event "DeskClaimed" {
    }

    flow = <<-FLOW
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW
  }
}
`, "reading.emod")
			readingRoomDeskClaimed := model.Contexts[1].Slices[0].Events[0]

			gaps := rejectionGaps(specs.Gaps(model))

			require.Len(t, gaps, 1)
			require.Len(t, gaps[0].Boundary, 1)
			require.Same(t, readingRoomDeskClaimed, gaps[0].Boundary[0])
		})

		t.Run("each event that a translation of a slice of the aggregate declares is in the boundary, in source order", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Import Loan" {
      translation "PartnerLoanImport" {
        external_system = "Partner Library API"
        command         = ImportLoan

        event "LoanImported" {
        }
      }

      command "ImportLoan" {
      }

      event "LoanRecorded" {
      }

      translation "BranchLoanImport" {
        external_system = "Branch Library API"
        command         = ImportLoan

        event "LoanTransferred" {
        }
      }

      flow = <<-FLOW
        command -> rejected: ImportLoan -> OneCopyPerLoan
      FLOW
    }
  }
}
`, "lending.emod")

			require.Equal(t, [][]string{{"LoanImported", "LoanRecorded", "LoanTransferred"}}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("an event with an empty name and a translation with no event add nothing to the boundary, in an aggregate and on a dcb context", func(t *testing.T) {
			entry := func(command, invariant string) *ast.Rejection {
				return &ast.Rejection{CommandName: command, InvariantName: invariant}
			}
			model := &ast.Model{Contexts: []*ast.Context{
				{
					Name: "Lending",
					Aggregates: []*ast.Aggregate{{
						Name:       "Loan",
						Invariants: []*ast.Invariant{{Name: "OneCopyPerLoan"}},
						Slices: []*ast.Slice{{
							Name:     "Borrow Copy",
							Commands: []*ast.Command{{Name: "BorrowCopy"}},
							Events:   []*ast.Event{{Name: ""}, {Name: "CopyBorrowed"}},
							Translations: []*ast.Translation{
								{Name: "CatalogueSync"},
								{Name: "PartnerLoanImport", Event: &ast.Event{Name: ""}},
							},
							Rejections: []*ast.Rejection{entry("BorrowCopy", "OneCopyPerLoan")},
						}},
					}},
				},
				{
					Name:       "Reading Room",
					Mode:       "dcb",
					Invariants: []*ast.Invariant{{Name: "OneReaderPerDesk"}},
					Slices: []*ast.Slice{{
						Name: "Claim Desk",
						Commands: []*ast.Command{{
							Name:      "ClaimDesk",
							DecidesOn: &ast.DecidesOnClause{Events: []string{"", "DeskClaimed"}},
						}},
						Events:     []*ast.Event{{Name: ""}, {Name: "DeskClaimed"}},
						Rejections: []*ast.Rejection{entry("ClaimDesk", "OneReaderPerDesk")},
					}},
				},
			}}

			require.Equal(t, [][]string{{"CopyBorrowed"}, {"DeskClaimed"}}, boundariesOf(rejectionGaps(specs.Gaps(model))))
		})

		t.Run("a spec whose given names each event of the boundary adds no finding of spec/given-outside-boundary", func(t *testing.T) {
			for name, model := range map[string]func(t *testing.T) *ast.Model{
				"the worked example": func(t *testing.T) *ast.Model {
					return test.SpecGapLibraryLendingModel(t)
				},
				"a lending model with no spec": func(t *testing.T) *ast.Model {
					return test.WithoutSpecs(test.RejectionLibraryLendingModel(t))
				},
				"a dcb model whose command decides on one of two events": func(t *testing.T) *ast.Model {
					return parsed(t, deskClaims, "reading.emod")
				},
			} {
				t.Run(name, func(t *testing.T) {
					count := len(rejectionGaps(specs.Gaps(model(t))))
					require.Positive(t, count)

					for i := range count {
						closing := model(t)
						gap := rejectionGaps(specs.Gaps(closing))[i]
						addSpec(gap, boundaryNames(gap))

						require.Empty(t, givenOutsideBoundary(closing), "gap %d of %s", i, gap.Command.Name)
					}
				})
			}
		})

		t.Run("a spec whose given names an event outside the boundary adds a finding of spec/given-outside-boundary", func(t *testing.T) {
			model := parsed(t, deskClaims, "reading.emod")
			gap := rejectionGaps(specs.Gaps(model))[0]
			addSpec(gap, []string{"DeskClaimed"})

			require.Equal(t, []string{
				`closed.emod:41: [spec/given-outside-boundary] given event "DeskClaimed" names an event command "ClaimDesk"'s decides_on does not list`,
			}, givenOutsideBoundary(model))
		})
	})

	t.Run("outcome events", func(t *testing.T) {
		t.Run("the slice of the worked example gets a gap for the event that no spec states, after its two rejection entry gaps", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneLoanPerCopy"},
					Findings: []string{
						`spec-gaps.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveLoansPerMember"},
					Findings: []string{
						`spec-gaps.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow a Copy",
					Command:       "BorrowCopy",
					Event:         "ReservationCollected",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
					Findings: []string{
						`spec-gaps.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("the gap of the worked example has the boundary of the rejection gaps of its command: each event of its aggregate", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)

			require.Equal(t, [][]string{
				{"CopyBorrowed", "ReservationCollected", "CopyReserved"},
				{"CopyBorrowed", "ReservationCollected", "CopyReserved"},
				{"CopyBorrowed", "ReservationCollected", "CopyReserved"},
			}, boundariesOf(specs.Gaps(model)))
		})

		t.Run("the gap of an entry of a dcb command whose decides_on lists one of two events of its context has that one event", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      decides_on {
        events = [DeskReleased]
      }
    }

    event "DeskClaimed" {
    }

    event "DeskReleased" {
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW

    spec "refuses a desk that a reader holds" {
      when = ClaimDesk
      then = rejected(OneReaderPerDesk)
    }
  }
}
`, "reading.emod")
			gaps := specs.Gaps(model)

			require.Equal(t, []specs.Kind{specs.OutcomeWithoutSpec}, kindsOf(gaps))
			require.Equal(t, [][]string{{"DeskReleased"}}, boundariesOf(gaps))
		})

		t.Run("an event entry that a spec of its slice states gets no gap, and each other entry of the command gets one in the order of the flow, with the events of the entries of its command as its outcome events", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RenewLoan" {
      }

      event "CopyBorrowed" {
      }

      event "LoanOpened" {
      }

      event "ReservationCollected" {
      }

      event "LoanRenewed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
        command -> event: BorrowCopy -> ReservationCollected
        command -> event: RenewLoan -> LoanRenewed
        command -> event: BorrowCopy -> LoanOpened
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "renews a loan" {
        when = RenewLoan
        then = [LoanRenewed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "ReservationCollected",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected", "LoanOpened"},
					Findings: []string{
						`lending.emod:29: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "LoanOpened",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected", "LoanOpened"},
					Findings: []string{
						`lending.emod:31: [spec/outcome-without-spec] command "BorrowCopy" can produce event "LoanOpened", but no spec on this slice states that outcome`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an event entry whose command no spec exercises gets a gap with the finding of spec/command-without-spec, beside a slice whose spec exercises its own command", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      event "CopyReturned" {
      }

      event "LoanClosed" {
      }

      flow = <<-FLOW
        command -> event: ReturnCopy -> CopyReturned
        command -> event: ReturnCopy -> LoanClosed
      FLOW

      spec "returns a copy on loan" {
        when = ReturnCopy
        then = [CopyReturned]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "CopyBorrowed",
					OutcomeEvents: []string{"CopyBorrowed"},
					Findings: []string{
						`lending.emod:9: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Return Copy",
					Command:       "ReturnCopy",
					Event:         "LoanClosed",
					OutcomeEvents: []string{"CopyReturned", "LoanClosed"},
					Findings: []string{
						`lending.emod:32: [spec/outcome-without-spec] command "ReturnCopy" can produce event "LoanClosed", but no spec on this slice states that outcome`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a command that only a happy-path spec exercises has its no-rejection-path gap first, then its outcome gap, which holds only the finding of its entry", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      spec "refuses a copy that is not on loan" {
        when = ReturnCopy
        then = rejected(OneCopyPerLoan)
      }
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      event "ReservationCollected" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
        command -> event: BorrowCopy -> ReservationCollected
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.NoRejectionPath,
					Slice:      "Borrow Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:23: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "ReservationCollected",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
					Findings: []string{
						`lending.emod:34: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an entry whose command or event the context of its slice does not declare gets no gap, though another context declares it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A copy is on loan to at most one member at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
        command -> event: BorrowCopy -> CopyArchived
        command -> event: RenewCopy -> CopyBorrowed
      FLOW

      spec "refuses a copy already on loan" {
        when = BorrowCopy
        then = rejected(OneCopyPerLoan)
      }

      spec "refuses a renewal of a copy already on loan" {
        when = RenewCopy
        then = rejected(OneCopyPerLoan)
      }
    }
  }
}

context "Archive" {
  aggregate "Shelf" {
    slice "Archive Copy" {
      command "RenewCopy" {
      }

      event "CopyArchived" {
      }
    }
  }
}
`, "library.emod")

			require.Equal(t, []string{
				`library.emod:20: [spec/outcome-without-spec] command "BorrowCopy" can produce event "CopyBorrowed", but no spec on this slice states that outcome`,
				`library.emod:21: [spec/outcome-without-spec] command "BorrowCopy" can produce event "CopyArchived", but no spec on this slice states that outcome`,
				`library.emod:22: [spec/outcome-without-spec] command "RenewCopy" can produce event "CopyBorrowed", but no spec on this slice states that outcome`,
			}, linesOf(findingsOfRule(linter.Lint(model), "spec/outcome-without-spec")))
			require.Equal(t, []gapRecord{{
				Kind:          specs.OutcomeWithoutSpec,
				Slice:         "Borrow Copy",
				Command:       "BorrowCopy",
				Event:         "CopyBorrowed",
				OutcomeEvents: []string{"CopyBorrowed"},
				Findings: []string{
					`library.emod:20: [spec/outcome-without-spec] command "BorrowCopy" can produce event "CopyBorrowed", but no spec on this slice states that outcome`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("an entry with an empty name gets no gap, and adds no event to the outcome events, beside a command and an event with an empty name", func(t *testing.T) {
			entryAt := func(command, event string, line int) *ast.Flow {
				return &ast.Flow{
					CommandName: command,
					EventName:   event,
					EventPos:    ast.Position{Filename: "lending.emod", Line: line, Column: 35},
				}
			}
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Lending",
				Aggregates: []*ast.Aggregate{{
					Name: "Loan",
					Slices: []*ast.Slice{{
						Name:     "Borrow Copy",
						Commands: []*ast.Command{{Name: ""}, {Name: "BorrowCopy"}},
						Events:   []*ast.Event{{Name: ""}, {Name: "CopyBorrowed"}},
						Flows: []*ast.Flow{
							entryAt("", "CopyBorrowed", 12),
							entryAt("BorrowCopy", "", 13),
							entryAt("BorrowCopy", "CopyBorrowed", 14),
						},
						Specs: []*ast.Spec{
							{When: &ast.SpecElement{Name: ""}, Then: &ast.ThenEvents{}},
							{Name: "borrows a copy no one holds", When: &ast.SpecElement{Name: "BorrowCopy"}, Then: &ast.ThenEvents{}},
						},
					}},
				}},
			}}}

			require.Equal(t, []gapRecord{{
				Kind:          specs.OutcomeWithoutSpec,
				Slice:         "Borrow Copy",
				Command:       "BorrowCopy",
				Event:         "CopyBorrowed",
				OutcomeEvents: []string{"CopyBorrowed"},
				Findings: []string{
					`lending.emod:14: [spec/outcome-without-spec] command "BorrowCopy" can produce event "CopyBorrowed", but no spec on this slice states that outcome`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})
	})

	t.Run("commands with no spec", func(t *testing.T) {
		t.Run("in the worked example with no spec, each command gets its rejection gaps, then an outcome gap for each of its event entries in the order of the flow, with no finding", func(t *testing.T) {
			model := test.WithoutSpecs(test.SpecGapLibraryLendingModel(t))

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
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow a Copy",
					Command:       "BorrowCopy",
					Event:         "CopyBorrowed",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow a Copy",
					Command:       "BorrowCopy",
					Event:         "ReservationCollected",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Reserve a Copy",
					Command:    "ReserveCopy",
					Invariants: []string{"FiveLoansPerMember"},
					Findings: []string{
						`spec-gaps.emod:70: [flow/rejection-without-spec] command "ReserveCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Reserve a Copy",
					Command:       "ReserveCopy",
					Event:         "CopyReserved",
					OutcomeEvents: []string{"CopyReserved"},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("when the model has a spec, each gap of a command that no spec exercises holds the finding of spec/command-without-spec, after the finding of its entry in a rejection gap and as the one finding of an outcome gap", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)
			model.Contexts[0].Aggregates[0].Slices[0].Specs = nil

			require.Equal(t, []gapRecord{
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"OneLoanPerCopy"},
					Findings: []string{
						`spec-gaps.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:       specs.RejectionWithoutSpec,
					Slice:      "Borrow a Copy",
					Command:    "BorrowCopy",
					Invariants: []string{"FiveLoansPerMember"},
					Findings: []string{
						`spec-gaps.emod:43: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "FiveLoansPerMember", but no spec on this slice exercises that rejection`,
						`spec-gaps.emod:15: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow a Copy",
					Command:       "BorrowCopy",
					Event:         "CopyBorrowed",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
					Findings: []string{
						`spec-gaps.emod:15: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow a Copy",
					Command:       "BorrowCopy",
					Event:         "ReservationCollected",
					OutcomeEvents: []string{"CopyBorrowed", "ReservationCollected"},
					Findings: []string{
						`spec-gaps.emod:15: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a command with no event entry has the event of the translation of its slice that issues it as its outcome event, and a spec of the slice that exercises it stops the gap", func(t *testing.T) {
			source, err := os.ReadFile("../../examples/all_patterns.emod")
			require.NoError(t, err)
			read := func() *ast.Model {
				model, _ := oracle.Parse(string(source), "all_patterns.emod")
				return model
			}
			ofImport := func(gaps []specs.Gap) []specs.Gap {
				return slices.DeleteFunc(gaps, func(gap specs.Gap) bool { return gap.Slice.Name != "Import External Booking" })
			}

			require.Equal(t, []gapRecord{{
				Kind:          specs.OutcomeWithoutSpec,
				Slice:         "Import External Booking",
				Command:       "ImportExternalReservation",
				Event:         "ExternalReservationImported",
				OutcomeEvents: []string{"ExternalReservationImported"},
			}}, recordsOf(ofImport(specs.Gaps(test.WithoutSpecs(read())))))
			require.Empty(t, ofImport(specs.Gaps(read())))
		})

		t.Run("a translation whose command has an event entry in its slice adds no gap of its own", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Hotel" {
}

context "Reservations" {
  aggregate "Reservation" {
    slice "Import Booking" {
      command "ImportBooking" {
      }

      event "BookingRecorded" {
      }

      translation "PartnerImport" {
        external_system = "Partner API"
        command         = ImportBooking

        event "BookingImported" {
        }
      }

      flow = <<-FLOW
        command -> event: ImportBooking -> BookingRecorded
      FLOW
    }
  }
}
`, "hotel.emod")

			require.Equal(t, []gapRecord{{
				Kind:          specs.OutcomeWithoutSpec,
				Slice:         "Import Booking",
				Command:       "ImportBooking",
				Event:         "BookingRecorded",
				OutcomeEvents: []string{"BookingRecorded"},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a translation with no event, with an event with an empty name, or whose command its context does not declare gets no gap, beside a translation that gets one", func(t *testing.T) {
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Reservations",
				Aggregates: []*ast.Aggregate{{
					Name: "Reservation",
					Slices: []*ast.Slice{{
						Name:     "Import Bookings",
						Commands: []*ast.Command{{Name: "ImportStay"}, {Name: "ImportRoom"}, {Name: "ImportBooking"}, {Name: "ImportReview"}},
						Translations: []*ast.Translation{
							{Name: "StayImport", Command: "ImportStay"},
							{Name: "RoomImport", Command: "ImportRoom", Event: &ast.Event{Name: ""}},
							{Name: "GuestImport", Command: "ImportGuest", Event: &ast.Event{Name: "GuestImported"}},
							{Name: "BookingImport", Command: "ImportBooking", Event: &ast.Event{Name: "BookingImported"}},
							{Name: "ReviewImport", Command: "ImportReview", Event: &ast.Event{Name: "ReviewImported"}},
						},
					}},
				}},
			}}}
			gaps := specs.Gaps(model)

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Import Bookings",
					Command:       "ImportBooking",
					Event:         "BookingImported",
					OutcomeEvents: []string{"BookingImported"},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Import Bookings",
					Command:       "ImportReview",
					Event:         "ReviewImported",
					OutcomeEvents: []string{"ReviewImported"},
				},
			}, recordsOf(gaps))
			require.Equal(t, [][]string{
				{"GuestImported", "BookingImported", "ReviewImported"},
				{"GuestImported", "BookingImported", "ReviewImported"},
			}, boundariesOf(gaps))
		})

		t.Run("a command that no spec of its slice exercises gets its outcome gaps, and a translation of a command with no event entry its gap, beside a command of the slice that a spec exercises and an entry of another command", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RenewLoan" {
      }

      command "ImportLoan" {
      }

      event "CopyBorrowed" {
      }

      event "LoanRenewed" {
      }

      translation "PartnerLoanImport" {
        external_system = "Partner API"
        command         = ImportLoan

        event "LoanImported" {
        }
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
        command -> event: RenewLoan -> LoanRenewed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "RenewLoan",
					Event:         "LoanRenewed",
					OutcomeEvents: []string{"LoanRenewed"},
					Findings: []string{
						`lending.emod:12: [spec/command-without-spec] command "RenewLoan" is not exercised by any spec`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "ImportLoan",
					Event:         "LoanImported",
					OutcomeEvents: []string{"LoanImported"},
					Findings: []string{
						`lending.emod:15: [spec/command-without-spec] command "ImportLoan" is not exercised by any spec`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a command that a spec of another slice exercises, and no spec of its own slice, gets an outcome gap for each of its event entries, with no finding", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      event "LoanOpened" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
        command -> event: BorrowCopy -> LoanOpened
      FLOW
    }

    slice "Review Loans" {
      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "CopyBorrowed",
					OutcomeEvents: []string{"CopyBorrowed", "LoanOpened"},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "LoanOpened",
					OutcomeEvents: []string{"CopyBorrowed", "LoanOpened"},
				},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a command with no event entry, no translation event and no rejection entry in its slice gets no gap, though the rule reports it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Renew Loan" {
      command "RenewLoan" {
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      event "CopyReturned" {
      }

      flow = <<-FLOW
        command -> event: ReturnCopy -> CopyReturned
      FLOW
    }
  }
}
`, "lending.emod")

			require.Equal(t, []string{
				`lending.emod:19: [spec/command-without-spec] command "RenewLoan" is not exercised by any spec`,
				`lending.emod:24: [spec/command-without-spec] command "ReturnCopy" is not exercised by any spec`,
			}, linesOf(findingsOfRule(linter.Lint(model), "spec/command-without-spec")))
			require.Equal(t, []gapRecord{{
				Kind:          specs.OutcomeWithoutSpec,
				Slice:         "Return Copy",
				Command:       "ReturnCopy",
				Event:         "CopyReturned",
				OutcomeEvents: []string{"CopyReturned"},
				Findings: []string{
					`lending.emod:24: [spec/command-without-spec] command "ReturnCopy" is not exercised by any spec`,
				},
			}}, recordsOf(specs.Gaps(model)))
		})

		t.Run("the finding of a command of another context with the same name joins the gaps of both commands, after the finding of the command of the gap, as the rule matches a command by its name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
      FLOW
    }
  }
}

context "Archive" {
  aggregate "Shelf" {
    slice "Borrow Archived Copy" {
      command "BorrowCopy" {
      }

      event "ArchivedCopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> ArchivedCopyBorrowed
      FLOW
    }

    slice "Shelve Copy" {
      command "ShelveCopy" {
      }

      spec "shelves a returned copy" {
        when = ShelveCopy
        then = [CopyShelved]
      }
    }
  }
}
`, "library.emod")

			require.Equal(t, []gapRecord{
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Copy",
					Command:       "BorrowCopy",
					Event:         "CopyBorrowed",
					OutcomeEvents: []string{"CopyBorrowed"},
					Findings: []string{
						`library.emod:9: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
						`library.emod:25: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
				{
					Kind:          specs.OutcomeWithoutSpec,
					Slice:         "Borrow Archived Copy",
					Command:       "BorrowCopy",
					Event:         "ArchivedCopyBorrowed",
					OutcomeEvents: []string{"ArchivedCopyBorrowed"},
					Findings: []string{
						`library.emod:25: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
						`library.emod:9: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
					},
				},
			}, recordsOf(specs.Gaps(model)))
		})
	})

	t.Run("views", func(t *testing.T) {
		t.Run("the only gap of the slice pattern model is the view of its dcb slice that holds no spec, with no command, no invariant and no finding", func(t *testing.T) {
			model := test.SlicePatternLibraryLendingModel(t)
			gaps := specs.Gaps(model)

			require.Equal(t, []gapRecord{{
				Kind:  specs.ViewWithoutSpec,
				Slice: "Desk Occupancy",
				View:  "DeskOccupancyView",
			}}, recordsOf(gaps))
			require.Equal(t, [][]string{{"DeskClaimed"}}, boundariesOf(gaps))
		})

		t.Run("a view gap in an aggregate holds its slice, its context, its aggregate, its view and the events of its aggregate that the view subscribes to", func(t *testing.T) {
			model := test.SlicePatternLibraryLendingModel(t)
			lending := model.Contexts[0]
			loan := lending.Aggregates[0]
			reviewMemberLoans := loan.Slices[1]
			reviewMemberLoans.Specs = nil

			gap := specs.Gaps(model)[0]

			require.Equal(t, specs.ViewWithoutSpec, gap.Kind)
			require.Same(t, reviewMemberLoans, gap.Slice)
			require.Same(t, lending, gap.Context)
			require.Same(t, loan, gap.Aggregate)
			require.Same(t, reviewMemberLoans.Views[0], gap.View)
			require.Len(t, gap.Boundary, 2)
			require.Same(t, loan.Slices[0].Events[0], gap.Boundary[0])
			require.Same(t, loan.Slices[4].Events[0], gap.Boundary[1])
		})

		t.Run("the boundary of a view in an aggregate holds the events of its own aggregate, in the order of subscribes, and no event of another aggregate", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      event "CopyBorrowed" {
      }
    }

    slice "Return Copy" {
      event "CopyReturned" {
      }
    }

    slice "Review Loans" {
      view "LoansView" {
        subscribes = [CopyReturned, MemberRegistered, CopyBorrowed]
      }
    }
  }

  aggregate "Member" {
    slice "Register Member" {
      event "MemberRegistered" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, [][]string{{"CopyReturned", "CopyBorrowed"}}, boundariesOf(specs.Gaps(model)))
		})

		t.Run("the boundary of a view on a dcb context holds an event that only another context declares, from the first context of the model that declares it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Return Copy" {
      event "CopyReturned" {
      }
    }
  }
}

context "Catalog" {
  aggregate "Title" {
    slice "Borrow Copy" {
      event "CopyBorrowed" {
      }
    }
  }
}

context "Archive" {
  mode = dcb

  slice "Archive Loan" {
    event "CopyBorrowed" {
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Desk Activity" {
    view "DeskActivityView" {
      subscribes = [CopyBorrowed]
    }
  }
}
`, "library.emod")

			gaps := specs.Gaps(model)

			require.Equal(t, [][]string{{"CopyBorrowed"}}, boundariesOf(gaps))
			require.Same(t, model.Contexts[1].Aggregates[0].Slices[0].Events[0], gaps[0].Boundary[0])
		})

		t.Run("the boundary of a view on a dcb context holds the event of its own context, not an event of an earlier context with the same name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Claim Desk Elsewhere" {
      event "DeskClaimed" {
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed]
    }
  }

  slice "Claim Desk" {
    event "DeskClaimed" {
    }
  }
}
`, "library.emod")

			gaps := specs.Gaps(model)

			require.Equal(t, [][]string{{"DeskClaimed"}}, boundariesOf(gaps))
			require.Same(t, model.Contexts[1].Slices[1].Events[0], gaps[0].Boundary[0])
		})

		t.Run("a subscribed name that no event declares adds nothing to the boundary, and a name that subscribes repeats is in it once, in an aggregate and on a dcb context", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      event "CopyBorrowed" {
      }
    }

    slice "Review Loans" {
      view "LoansView" {
        subscribes = [CopyBorrowed, CopyLost, CopyBorrowed]
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    event "DeskClaimed" {
    }
  }

  slice "Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskBooked, DeskClaimed]
    }
  }
}
`, "library.emod")

			require.Equal(t, [][]string{{"CopyBorrowed"}, {"DeskClaimed"}}, boundariesOf(specs.Gaps(model)))
		})

		t.Run("a slice that declares two views and no spec gets a gap for each, in declaration order", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Review Loans" {
      view "OverdueLoansView" {
        subscribes = [CopyBorrowed]
      }

      view "MemberLoansView" {
        subscribes = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{Kind: specs.ViewWithoutSpec, Slice: "Review Loans", View: "OverdueLoansView"},
				{Kind: specs.ViewWithoutSpec, Slice: "Review Loans", View: "MemberLoansView"},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a slice with a rejection entry and a view and no spec gets the gap of the entry first and the gap of the view after it", func(t *testing.T) {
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

      spec "refuses a copy already on loan" {
        when = BorrowCopy
        then = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Loans" {
      view "LoansView" {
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
					Slice:      "Review Loans",
					Command:    "BorrowCopy",
					Invariants: []string{"OneCopyPerLoan"},
					Findings: []string{
						`lending.emod:27: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneCopyPerLoan", but no spec on this slice exercises that rejection`,
					},
				},
				{Kind: specs.ViewWithoutSpec, Slice: "Review Loans", View: "LoansView"},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a slice that holds a spec gets no view gap, whatever the outcome of its spec, and a slice beside them that holds none gets one", func(t *testing.T) {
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

      event "CopyBorrowed" {
      }

      view "BorrowedCopiesView" {
        subscribes = [CopyBorrowed]
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      view "ReturnedCopiesView" {
        subscribes = [CopyBorrowed]
      }

      spec "refuses a copy that is not on loan" {
        when = ReturnCopy
        then = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Loans" {
      view "LoansView" {
        subscribes = [CopyBorrowed]
      }

      spec "lists the loans" {
        given = [CopyBorrowed]
        then  = view(LoansView)
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed]
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }

      spec "reminds a member when a copy becomes due" {
        when = CopyBorrowed
        then = command(RemindMember)
      }
    }

    slice "Browse Copies" {
      view "CopiesView" {
        subscribes = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{Kind: specs.ViewWithoutSpec, Slice: "Browse Copies", View: "CopiesView"},
			}, recordsOf(gapsOfKinds(specs.Gaps(model), specs.ViewWithoutSpec)))
		})

		t.Run("a view with an empty name gets no gap, beside a view of the same slice that gets one", func(t *testing.T) {
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Lending",
				Aggregates: []*ast.Aggregate{{
					Name: "Loan",
					Slices: []*ast.Slice{{
						Name:  "Review Loans",
						Views: []*ast.View{{Name: ""}, {Name: "LoansView"}},
					}},
				}},
			}}}

			require.Equal(t, []gapRecord{
				{Kind: specs.ViewWithoutSpec, Slice: "Review Loans", View: "LoansView"},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a spec whose given names each event of the boundary of a view gap and whose then names its view adds no finding of spec/given-outside-boundary", func(t *testing.T) {
			model := func() *ast.Model { return test.WithoutSpecs(test.SlicePatternLibraryLendingModel(t)) }
			count := len(gapsOfKinds(specs.Gaps(model()), specs.ViewWithoutSpec))
			require.Equal(t, 4, count)

			for i := range count {
				closing := model()
				gap := gapsOfKinds(specs.Gaps(closing), specs.ViewWithoutSpec)[i]
				addViewSpec(gap, boundaryNames(gap))

				require.Empty(t, givenOutsideBoundary(closing), "the gap of %s", gap.View.Name)
			}
		})

		t.Run("a spec of a view gap in an aggregate whose given names an event of another context adds a finding of spec/given-outside-boundary", func(t *testing.T) {
			model := test.WithoutSpecs(test.SlicePatternLibraryLendingModel(t))
			gap := gapsOfKinds(specs.Gaps(model), specs.ViewWithoutSpec)[0]
			addViewSpec(gap, []string{"CopyBorrowed", "DeskClaimed"})

			findings := givenOutsideBoundary(model)

			require.Len(t, findings, 1)
			require.Contains(t, findings[0], `given event "DeskClaimed"`)
		})
	})

	t.Run("automations", func(t *testing.T) {
		t.Run("each automation of a slice that holds no spec gets a gap, with its on event or none for a schedule, and the events that the view it reads subscribes to", func(t *testing.T) {
			model := test.AutomationScheduleLibraryLendingModel(t)
			gaps := gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)

			require.Equal(t, []gapRecord{
				{Kind: specs.AutomationWithoutSpec, Slice: "Chase Overdue Copy", Automation: "RemindMemberEachMorning"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Chase Overdue Copy", Automation: "RecallOnSecondReminder", OnEvent: "MemberReminded"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Chase Overdue Copy", Automation: "SweepOverdueLoans"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Close Reading Room", Automation: "CloseDesksAtNight"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Close Reading Room", Automation: "RemindReaderOfLoans", OnEvent: "DeskReleased"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Close Reading Room", Automation: "SweepIdleDesks"},
			}, recordsOf(gaps))
			require.Equal(t, [][]string{{"CopyBorrowed"}, nil, nil, {"DeskClaimed", "DeskReleased"}, {"CopyBorrowed"}, nil}, boundariesOf(gaps))
			require.Same(t, model.Contexts[0].Aggregates[0].Slices[0].Events[0], gaps[4].Boundary[0])
		})

		t.Run("an automation gap holds its slice, its context, its automation and the declaration of its on event", func(t *testing.T) {
			model := test.AutomationScheduleLibraryLendingModel(t)
			readingRoom := model.Contexts[1]
			closeReadingRoom := readingRoom.Slices[3]

			gap := gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)[4]

			require.Same(t, closeReadingRoom, gap.Slice)
			require.Same(t, readingRoom, gap.Context)
			require.Nil(t, gap.Aggregate)
			require.Same(t, closeReadingRoom.Automations[1], gap.Automation)
			require.Same(t, readingRoom.Slices[1].Events[0], gap.OnEvent)
			require.Nil(t, gap.View)
		})

		t.Run("a slice with a view and an automation and no spec gets the gap of the view first and the gap of the automation after it", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RemindMember" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Chase Overdue Copy" {
      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed]
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{Kind: specs.ViewWithoutSpec, Slice: "Chase Overdue Copy", View: "OverdueLoansView"},
				{Kind: specs.AutomationWithoutSpec, Slice: "Chase Overdue Copy", Automation: "RemindOnDueDate", OnEvent: "CopyBorrowed"},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("the on event of an automation in an aggregate is the event of its own context, not an event of an earlier context with the same name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Archive" {
  mode = dcb

  slice "Archive Loan" {
    event "CopyBorrowed" {
    }
  }
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "RemindMember" {
      }

      event "CopyBorrowed" {
      }
    }

    slice "Chase Overdue Copy" {
      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }
    }
  }
}
`, "library.emod")

			gaps := gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)

			require.Len(t, gaps, 1)
			require.Same(t, model.Contexts[1].Aggregates[0].Slices[0].Events[0], gaps[0].OnEvent)
		})

		t.Run("the on event of an automation in an aggregate can be an event that only a later context declares, and is the one of the first such context", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "RemindMember" {
      }
    }

    slice "Chase Overdue Copy" {
      automation "RemindOnDeskRelease" {
        on      = DeskReleased
        command = RemindMember
      }
    }
  }
}

context "Archive" {
  mode = dcb

  slice "Archive Release" {
    event "Archived" {
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Release Desk" {
    event "DeskReleased" {
    }
  }
}

context "Study Hall" {
  mode = dcb

  slice "Release Carrel" {
    event "DeskReleased" {
    }
  }
}
`, "library.emod")

			gaps := gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)

			require.Len(t, gaps, 1)
			require.Same(t, model.Contexts[2].Slices[0].Events[0], gaps[0].OnEvent)
		})

		t.Run("the view that an automation reads is the view of its own context, not a view of an earlier context with the same name", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Archive" {
  mode = dcb

  slice "Archive Loan" {
    event "CopyArchived" {
    }

    view "LoansView" {
      subscribes = [CopyArchived]
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    command "ReleaseDesk" {
    }

    event "DeskClaimed" {
    }

    view "ClaimsView" {
      subscribes = [DeskClaimed]
    }

    view "LoansView" {
      subscribes = [DeskClaimed]
    }

    spec "lists the claimed desks" {
      given = [DeskClaimed]
      then  = view(LoansView)
    }
  }

  slice "Close Reading Room" {
    automation "CloseDesksAtNight" {
      every   = "0 22 * * *"
      reads   = LoansView
      command = ReleaseDesk
    }
  }
}
`, "library.emod")

			require.Equal(t, [][]string{{"DeskClaimed"}}, boundariesOf(gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)))
		})

		t.Run("an automation whose on names no declared event, whose command names no declared command, that states both on and every, or neither, gets no gap, beside one that gets a gap", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "RemindMember" {
      }

      event "CopyBorrowed" {
      }
    }

    slice "Chase Overdue Copy" {
      automation "RemindOnLostCopy" {
        on      = CopyLost
        command = RemindMember
      }

      automation "RecallOnDueDate" {
        on      = CopyBorrowed
        command = RecallCopy
      }

      automation "RemindTwice" {
        on      = CopyBorrowed
        every   = "15m"
        command = RemindMember
      }

      automation "RemindSometime" {
        command = RemindMember
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{Kind: specs.AutomationWithoutSpec, Slice: "Chase Overdue Copy", Automation: "RemindOnDueDate", OnEvent: "CopyBorrowed"},
			}, recordsOf(specs.Gaps(model)))
		})

		t.Run("a slice with an automation that holds a spec gets no automation gap, and a slice beside it that holds none gets one", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "RemindMember" {
      }

      command "RecallCopy" {
      }

      event "CopyBorrowed" {
      }
    }

    slice "Chase Overdue Copy" {
      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }

      spec "reminds a member when a copy becomes due" {
        when = CopyBorrowed
        then = command(RemindMember)
      }
    }

    slice "Sweep Overdue Loans" {
      automation "RecallOverdueCopy" {
        every   = "15m"
        command = RecallCopy
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []gapRecord{
				{Kind: specs.AutomationWithoutSpec, Slice: "Sweep Overdue Loans", Automation: "RecallOverdueCopy"},
			}, recordsOf(gapsOfKinds(specs.Gaps(model), specs.AutomationWithoutSpec)))
		})

		t.Run("an automation with an empty name gets no gap, and an automation that reads no view does not read a view with an empty name", func(t *testing.T) {
			model := &ast.Model{Contexts: []*ast.Context{{
				Name: "Lending",
				Aggregates: []*ast.Aggregate{{
					Name: "Loan",
					Slices: []*ast.Slice{{
						Name:     "Sweep Overdue Loans",
						Commands: []*ast.Command{{Name: "RecallCopy"}},
						Events:   []*ast.Event{{Name: "CopyBorrowed"}},
						Views:    []*ast.View{{Name: "", Subscribes: []string{"CopyBorrowed"}}},
						Automations: []*ast.Automation{
							{Name: "", Schedule: "15m", Command: "RecallCopy"},
							{Name: "RecallOverdueCopy", Schedule: "15m", Command: "RecallCopy"},
						},
					}},
				}},
			}}}
			gaps := specs.Gaps(model)

			require.Equal(t, []gapRecord{
				{Kind: specs.AutomationWithoutSpec, Slice: "Sweep Overdue Loans", Automation: "RecallOverdueCopy"},
			}, recordsOf(gaps))
			require.Equal(t, [][]string{nil}, boundariesOf(gaps))
		})

		t.Run("each slice of each model of the repository that holds no spec has a gap for each view and each automation that can converge, with no finding, and a slice that holds a spec has none", func(t *testing.T) {
			counts := make(map[string]int)
			for _, named := range elementModels(t) {
				t.Run(named.name, func(t *testing.T) {
					gaps := gapsOfKinds(specs.Gaps(named.model), specs.ViewWithoutSpec, specs.AutomationWithoutSpec)

					require.Equal(t, expectedElementGaps(named.model), elementsOfGaps(gaps))
					for _, gap := range gaps {
						require.Empty(t, gap.Findings)
						require.Nil(t, gap.Command)
						require.Empty(t, gap.Invariants)
						switch {
						case gap.View != nil:
							counts["view"]++
						case gap.OnEvent != nil:
							counts["automation on an event"]++
						default:
							counts["automation on a schedule"]++
						}
					}
				})
			}

			require.Positive(t, counts["view"])
			require.Positive(t, counts["automation on an event"])
			require.Positive(t, counts["automation on a schedule"])
		})

		t.Run("a spec for each view gap and each automation gap of each model of the repository adds no error and no finding of spec/given-outside-boundary", func(t *testing.T) {
			for _, named := range elementModels(t) {
				t.Run(named.name, func(t *testing.T) {
					before := errorsAndBoundaryFindings(named.model)
					for _, gap := range gapsOfKinds(specs.Gaps(named.model), specs.ViewWithoutSpec, specs.AutomationWithoutSpec) {
						if gap.View != nil {
							addViewSpec(gap, boundaryNames(gap))
						} else {
							addAutomationSpec(gap, boundaryNames(gap))
						}
					}

					require.ElementsMatch(t, before, errorsAndBoundaryFindings(named.model))
				})
			}
		})
	})

	t.Run("agreement with the lint rules", func(t *testing.T) {
		t.Run("each finding of the rules of the gaps belongs to a gap, and each finding of a gap is one that the rules report, on each model of the repository", func(t *testing.T) {
			checked := make(map[string]int)
			for _, model := range repositoryModels(t) {
				t.Run(model.name, func(t *testing.T) {
					require.Empty(t, disagreements(model.model, specs.Gaps(model.model)))
				})
				for _, finding := range linter.Lint(model.model) {
					checked[finding.RuleName]++
				}
			}

			for _, rule := range gapRules {
				require.Positive(t, checked[rule], "no model reports %s", rule)
			}
		})

		t.Run("the check accepts the two findings that no rejection spec can close", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }
  }

  aggregate "Reservation" {
    invariants {
      OneHoldPerCopy = "A copy is held for at most one member at one time"
    }

    slice "Review Holds" {
      view "HoldsView" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []string{
				`lending.emod:9: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
				`lending.emod:21: [spec/invariant-never-exercised] invariant "OneHoldPerCopy" in aggregate "Reservation" is not referenced by any rejection`,
			}, linesOf(linter.Lint(model)))
			require.Empty(t, rejectionGaps(specs.Gaps(model)))
			require.Empty(t, disagreements(model, nil))
		})

		t.Run("the check names a command finding that only a gap of another slice holds", func(t *testing.T) {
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

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Recall Copy" {
      flow = <<-FLOW
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW
    }
  }
}
`, "lending.emod")
			gaps := specs.Gaps(model)

			require.Equal(t, []string{
				`no gap holds the finding lending.emod:13: [spec/no-rejection-path] command "BorrowCopy" is exercised by specs but none states a rejection`,
			}, disagreements(model, gaps[1:]))
		})

		t.Run("the check names the finding of an outcome gap that the gap list lacks", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)
			gaps := specs.Gaps(model)

			require.Equal(t, []string{
				`no gap holds the finding spec-gaps.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
			}, disagreements(model, gaps[:2]))
		})

		t.Run("the check names an outcome finding that only a gap of another slice holds", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)
			gaps := specs.Gaps(model)
			moved := gaps[2]
			moved.SliceRef = ast.SliceRef{Slice: model.Contexts[0].Aggregates[0].Slices[1], Context: moved.Context, Aggregate: moved.Aggregate}

			require.Equal(t, []string{
				`no gap holds the finding spec-gaps.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`,
			}, disagreements(model, []specs.Gap{gaps[0], gaps[1], moved}))
		})

		t.Run("with only its first spec, each example with a spec and two or more commands reports spec/command-without-spec", func(t *testing.T) {
			paths, err := filepath.Glob("../../examples/*.emod")
			require.NoError(t, err)
			reporting := 0
			for _, path := range paths {
				source, err := os.ReadFile(path)
				require.NoError(t, err)
				model, _ := oracle.Parse(string(source), filepath.Base(path))
				specCount, commandCount := 0, 0
				for _, slice := range model.AllSlices() {
					specCount += len(slice.Specs)
					commandCount += len(slice.Commands)
				}
				if specCount == 0 || commandCount < 2 {
					continue
				}

				require.NotEmpty(t, findingsOfRule(linter.Lint(withOnlyFirstSpec(model)), "spec/command-without-spec"), filepath.Base(path))
				reporting++
			}

			require.Positive(t, reporting)
		})

		t.Run("in each example with no spec that is not written to fail, each command with an event entry, a translation event or a rejection entry in its slice is the command of a gap of that slice", func(t *testing.T) {
			paths, err := filepath.Glob("../../examples/*.emod")
			require.NoError(t, err)
			checked := 0
			for _, path := range paths {
				if strings.HasSuffix(path, "_test.emod") {
					continue
				}
				source, err := os.ReadFile(path)
				require.NoError(t, err)
				parsedModel, _ := oracle.Parse(string(source), filepath.Base(path))
				model := test.WithoutSpecs(parsedModel)
				gaps := specs.Gaps(model)
				for _, ref := range model.SliceRefs() {
					for _, command := range ref.Slice.Commands {
						if !statesSomethingIn(ref.Slice, command.Name) {
							continue
						}
						require.True(t, slices.ContainsFunc(gaps, func(gap specs.Gap) bool {
							return gap.Slice == ref.Slice && gap.Command != nil && gap.Command.Name == command.Name
						}), "%s: %s in slice %q", filepath.Base(path), command.Name, ref.Slice.Name)
						checked++
					}
				}
			}

			require.Positive(t, checked)
		})

		t.Run("the check names the finding of spec/command-without-spec of a command whose gaps the gap list lacks", func(t *testing.T) {
			model := parsed(t, returnCopyWithNoSpec, "lending.emod")

			require.Empty(t, disagreements(model, specs.Gaps(model)))
			require.Equal(t, []string{
				`no gap holds the finding lending.emod:26: [spec/command-without-spec] command "ReturnCopy" is not exercised by any spec`,
			}, disagreements(model, nil))
		})

		t.Run("the check names a finding of spec/command-without-spec that only a gap of another slice holds", func(t *testing.T) {
			model := parsed(t, returnCopyWithNoSpec, "lending.emod")
			gaps := specs.Gaps(model)
			require.Len(t, gaps, 1)
			moved := gaps[0]
			moved.SliceRef = ast.SliceRef{Slice: model.Contexts[0].Aggregates[0].Slices[0], Context: moved.Context, Aggregate: moved.Aggregate}

			require.Equal(t, []string{
				`no gap holds the finding lending.emod:26: [spec/command-without-spec] command "ReturnCopy" is not exercised by any spec`,
			}, disagreements(model, []specs.Gap{moved}))
		})

		t.Run("the check accepts the finding of spec/command-without-spec of a command with nothing in its slice that makes a gap", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Renew Loan" {
      command "RenewLoan" {
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []string{
				`lending.emod:19: [spec/command-without-spec] command "RenewLoan" is not exercised by any spec`,
			}, linesOf(findingsOfRule(linter.Lint(model), "spec/command-without-spec")))
			require.Empty(t, specs.Gaps(model))
			require.Empty(t, disagreements(model, nil))
		})

		t.Run("the check names the finding of spec/command-without-spec of a command whose only gap is an invariant gap that the gap list lacks", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A copy is on loan to at most one member at one time"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      spec "refuses a copy that is not on loan" {
        when = ReturnCopy
        then = rejected(OneCopyPerLoan)
      }
    }
  }
}
`, "lending.emod")

			require.Equal(t, []specs.Kind{specs.InvariantNeverExercised}, kindsOf(specs.Gaps(model)))
			require.Empty(t, disagreements(model, specs.Gaps(model)))
			require.Equal(t, []string{
				`no gap holds the finding lending.emod:10: [spec/invariant-never-exercised] invariant "FiveCopiesPerMember" in aggregate "Loan" is not referenced by any rejection`,
				`no gap holds the finding lending.emod:14: [spec/command-without-spec] command "BorrowCopy" is not exercised by any spec`,
			}, disagreements(model, nil))
		})

		t.Run("the check names the finding of a gap that the gap list lacks", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)
			gaps := specs.Gaps(model)

			require.Equal(t, []string{
				`no gap holds the finding spec-gaps.emod:42: [flow/rejection-without-spec] command "BorrowCopy" can be rejected by invariant "OneLoanPerCopy", but no spec on this slice exercises that rejection`,
			}, disagreements(model, gaps[1:]))
		})
	})
}

func TestGap(t *testing.T) {
	t.Run("shown open by its findings", func(t *testing.T) {
		shownOpen := func(gaps []specs.Gap) []bool {
			var shown []bool
			for _, gap := range gaps {
				shown = append(shown, gap.ShownOpenByItsFindings())
			}

			return shown
		}

		t.Run("a rejection gap and an outcome gap that carry the finding of their own rule are shown open", func(t *testing.T) {
			gaps := specs.Gaps(test.SpecGapLibraryLendingModel(t))

			require.Equal(t, []specs.Kind{specs.RejectionWithoutSpec, specs.RejectionWithoutSpec, specs.OutcomeWithoutSpec}, kindsOf(gaps))
			require.Equal(t, []bool{true, true, true}, shownOpen(gaps))
		})

		t.Run("an invariant gap and a no-rejection-path gap, which carry the finding of their own rule, are shown open", func(t *testing.T) {
			model := parsed(t, `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A copy is on loan to at most one member at one time"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      command "RenewLoan" {
      }

      command "ReturnCopy" {
      }

      flow = <<-FLOW
        command -> rejected: ReturnCopy -> OneCopyPerLoan
      FLOW

      spec "renews a loan" {
        when = RenewLoan
        then = [LoanRenewed]
      }
    }
  }
}
`, "lending.emod")
			gaps := specs.Gaps(model)

			require.Equal(t, []specs.Kind{specs.RejectionWithoutSpec, specs.InvariantNeverExercised, specs.NoRejectionPath}, kindsOf(gaps))
			require.Equal(t, []bool{true, true, true}, shownOpen(gaps))
		})

		t.Run("an outcome gap of a command that no spec exercises is not shown open by its finding of spec/command-without-spec, and a rejection gap of the same command is", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)
			model.Contexts[0].Aggregates[0].Slices[0].Specs = nil
			gaps := specs.Gaps(model)

			require.Equal(t, []specs.Kind{specs.RejectionWithoutSpec, specs.RejectionWithoutSpec, specs.OutcomeWithoutSpec, specs.OutcomeWithoutSpec}, kindsOf(gaps))
			require.Equal(t, []bool{true, true, false, false}, shownOpen(gaps))
		})

		t.Run("a gap with no finding is not shown open, and a rejection gap with the one finding of its entry is", func(t *testing.T) {
			viewGaps := specs.Gaps(test.SlicePatternLibraryLendingModel(t))
			noSpecGaps := specs.Gaps(test.WithoutSpecs(test.SpecGapLibraryLendingModel(t)))

			require.Equal(t, []specs.Kind{specs.ViewWithoutSpec}, kindsOf(viewGaps))
			require.Equal(t, []bool{false}, shownOpen(viewGaps))
			require.Equal(t, []specs.Kind{
				specs.RejectionWithoutSpec, specs.RejectionWithoutSpec, specs.OutcomeWithoutSpec, specs.OutcomeWithoutSpec,
				specs.RejectionWithoutSpec, specs.OutcomeWithoutSpec,
			}, kindsOf(noSpecGaps))
			require.Equal(t, []bool{true, true, false, false, true, false}, shownOpen(noSpecGaps))
		})
	})
}

func TestKind(t *testing.T) {
	t.Run("then form", func(t *testing.T) {
		t.Run("each kind of a rejection asks for a rejection, the kind of an outcome event for a list of events, the kind of a view for its view, and the kind of an automation for its command", func(t *testing.T) {
			forms := make(map[specs.Kind]specs.ThenForm)
			for _, kind := range []specs.Kind{specs.RejectionWithoutSpec, specs.InvariantNeverExercised, specs.NoRejectionPath, specs.OutcomeWithoutSpec, specs.ViewWithoutSpec, specs.AutomationWithoutSpec} {
				forms[kind] = kind.ThenForm()
			}

			require.Equal(t, map[specs.Kind]specs.ThenForm{
				specs.RejectionWithoutSpec:    specs.RejectedForm,
				specs.InvariantNeverExercised: specs.RejectedForm,
				specs.NoRejectionPath:         specs.RejectedForm,
				specs.OutcomeWithoutSpec:      specs.EventsForm,
				specs.ViewWithoutSpec:         specs.ViewForm,
				specs.AutomationWithoutSpec:   specs.CommandForm,
			}, forms)
		})

		t.Run("a kind that the package does not declare has no form, not the form of a rejection", func(t *testing.T) {
			require.Empty(t, specs.Kind("no-such-kind").ThenForm())
		})
	})
}

var gapRules = []string{"flow/rejection-without-spec", "spec/invariant-never-exercised", "spec/no-rejection-path", "spec/outcome-without-spec", "spec/command-without-spec"}

var rejectionKinds = []specs.Kind{specs.RejectionWithoutSpec, specs.InvariantNeverExercised, specs.NoRejectionPath}

func rejectionGaps(gaps []specs.Gap) []specs.Gap {
	return gapsOfKinds(gaps, rejectionKinds...)
}

func gapsOfKinds(gaps []specs.Gap, kinds ...specs.Kind) []specs.Gap {
	return slices.DeleteFunc(slices.Clone(gaps), func(gap specs.Gap) bool {
		return !slices.Contains(kinds, gap.Kind)
	})
}

type namedModel struct {
	name  string
	model *ast.Model
}

// The checked-in models validate clean, so only their twins with fewer specs
// report the rules of the gaps.
func repositoryModels(t *testing.T) []namedModel {
	t.Helper()

	paths, err := filepath.Glob("../../examples/*.emod")
	require.NoError(t, err)
	require.NotEmpty(t, paths, "the examples folder must hold a model")

	var models []namedModel
	for _, path := range paths {
		source, err := os.ReadFile(path)
		require.NoError(t, err)
		name := filepath.Base(path)
		read := func() *ast.Model {
			model, _ := oracle.Parse(string(source), name)
			return model
		}
		models = append(models,
			namedModel{name + " as it is", read()},
			namedModel{name + " with no spec", test.WithoutSpecs(read())},
			namedModel{name + " with no rejection spec", withoutRejectionSpecs(read())},
			namedModel{name + " with only its rejection specs", withOnlyRejectionSpecs(read())},
			namedModel{name + " with only its first spec", withOnlyFirstSpec(read())},
		)
	}

	for _, fixture := range []struct{ name, source string }{
		{"rejections.emod", test.RejectionLibraryLending},
		{"invariants.emod", test.InvariantLibraryLending},
		{"spec-gaps.emod", test.SpecGapLibraryLending},
	} {
		read := func() *ast.Model {
			model, _ := oracle.Parse(fixture.source, fixture.name)
			return model
		}
		models = append(models,
			namedModel{fixture.name + " as it is", read()},
			namedModel{fixture.name + " with no spec", test.WithoutSpecs(read())},
			namedModel{fixture.name + " with only its rejection specs", withOnlyRejectionSpecs(read())},
		)
	}

	return models
}

func elementModels(t *testing.T) []namedModel {
	t.Helper()

	paths, err := filepath.Glob("../../examples/*.emod")
	require.NoError(t, err)
	require.NotEmpty(t, paths, "the examples folder must hold a model")

	sources := []struct{ name, source string }{
		{"slice-patterns.emod", test.SlicePatternLibraryLending},
		{"automation-schedules.emod", test.AutomationScheduleLibraryLending},
		{"automation-reads.emod", test.AutomationReadsLibraryLending},
	}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		require.NoError(t, err)
		sources = append(sources, struct{ name, source string }{filepath.Base(path), string(source)})
	}

	var models []namedModel
	for _, each := range sources {
		read := func() *ast.Model {
			model, _ := oracle.Parse(each.source, each.name)
			return model
		}
		models = append(models,
			namedModel{each.name + " as it is", read()},
			namedModel{each.name + " with no spec", test.WithoutSpecs(read())},
		)
	}

	return models
}

func expectedElementGaps(model *ast.Model) []string {
	declaredEvents := make(map[string]bool)
	declaredCommands := make(map[string]bool)
	for _, slice := range model.AllSlices() {
		for _, event := range slice.Events {
			declaredEvents[event.Name] = true
		}
		for _, translation := range slice.Translations {
			if translation.Event != nil {
				declaredEvents[translation.Event.Name] = true
			}
		}
		for _, command := range slice.Commands {
			declaredCommands[command.Name] = true
		}
	}

	var expected []string
	for _, slice := range model.AllSlices() {
		if len(slice.Specs) > 0 {
			continue
		}
		for _, view := range slice.Views {
			expected = append(expected, slice.Name+": view "+view.Name)
		}
		for _, automation := range slice.Automations {
			onEvent := automation.OnEvent != "" && automation.Schedule == "" && declaredEvents[automation.OnEvent]
			schedule := automation.OnEvent == "" && automation.Schedule != ""
			if (onEvent || schedule) && declaredCommands[automation.Command] {
				expected = append(expected, slice.Name+": automation "+automation.Name)
			}
		}
	}

	return expected
}

func elementsOfGaps(gaps []specs.Gap) []string {
	var elements []string
	for _, gap := range gaps {
		if gap.View != nil {
			elements = append(elements, gap.Slice.Name+": view "+gap.View.Name)
		} else {
			elements = append(elements, gap.Slice.Name+": automation "+gap.Automation.Name)
		}
	}

	return elements
}

func errorsAndBoundaryFindings(model *ast.Model) []string {
	var messages []string
	for _, d := range oracle.Check(formatter.Format(model), "closed.emod") {
		if d.Severity == diagnostic.Error || d.RuleName == "spec/given-outside-boundary" {
			messages = append(messages, d.Message)
		}
	}

	return messages
}

func withoutRejectionSpecs(model *ast.Model) *ast.Model {
	for _, slice := range model.AllSlices() {
		slice.Specs = slices.DeleteFunc(slice.Specs, func(spec *ast.Spec) bool {
			_, rejected := spec.Then.(*ast.ThenRejected)
			return rejected
		})
	}

	return model
}

func withOnlyFirstSpec(model *ast.Model) *ast.Model {
	kept := false
	for _, slice := range model.AllSlices() {
		if !kept && len(slice.Specs) > 0 {
			slice.Specs = slice.Specs[:1]
			kept = true
			continue
		}
		slice.Specs = nil
	}

	return model
}

func withOnlyRejectionSpecs(model *ast.Model) *ast.Model {
	for _, slice := range model.AllSlices() {
		slice.Specs = slices.DeleteFunc(slice.Specs, func(spec *ast.Spec) bool {
			_, events := spec.Then.(*ast.ThenEvents)
			return events
		})
	}

	return model
}

func disagreements(model *ast.Model, gaps []specs.Gap) []string {
	reported := linter.Lint(model)

	var found []string
	for _, finding := range reported {
		if !slices.Contains(gapRules, finding.RuleName) || heldInPlace(model, gaps, finding) || closedByNoSpec(model, finding) || commandWithNoGap(model, finding) {
			continue
		}
		found = append(found, "no gap holds the finding "+finding.String())
	}
	for _, gap := range gaps {
		for _, finding := range gap.Findings {
			if !slices.ContainsFunc(reported, func(d *diagnostic.Entry) bool { return *d == *finding }) {
				found = append(found, "the rules do not report the finding "+finding.String())
			}
		}
	}

	return found
}

func heldInPlace(model *ast.Model, gaps []specs.Gap, finding *diagnostic.Entry) bool {
	for _, gap := range gaps {
		if !slices.ContainsFunc(gap.Findings, func(d *diagnostic.Entry) bool { return *d == *finding }) {
			continue
		}
		switch finding.RuleName {
		case "flow/rejection-without-spec", "spec/no-rejection-path", "spec/outcome-without-spec":
			if ref, ok := sliceAt(model, finding); ok && gap.Slice == ref.Slice {
				return true
			}
		case "spec/invariant-never-exercised":
			if scope, ok := invariantScopeAt(model, finding); ok && gap.Context == scope.Context && gap.Aggregate == scope.Aggregate {
				return true
			}
		case "spec/command-without-spec":
			if ref, _, ok := commandAt(model, finding); ok && gap.Slice == ref.Slice {
				return true
			}
		}
	}

	return false
}

func commandWithNoGap(model *ast.Model, finding *diagnostic.Entry) bool {
	if finding.RuleName != "spec/command-without-spec" {
		return false
	}
	ref, command, ok := commandAt(model, finding)

	return ok && !statesSomethingIn(ref.Slice, command.Name) && !commandOfInvariantGap(ref, command)
}

func statesSomethingIn(slice *ast.Slice, commandName string) bool {
	return slices.ContainsFunc(slice.Flows, func(flow *ast.Flow) bool { return flow.CommandName == commandName }) ||
		slices.ContainsFunc(slice.Rejections, func(rejection *ast.Rejection) bool { return rejection.CommandName == commandName }) ||
		slices.ContainsFunc(slice.Translations, func(translation *ast.Translation) bool {
			return translation.Command == commandName && translation.Event != nil
		})
}

func commandOfInvariantGap(ref ast.SliceRef, command *ast.Command) bool {
	unexercised := slices.ContainsFunc(ref.ScopeInvariants(), func(invariant *ast.Invariant) bool {
		return linter.InvariantNeverExercised(ref.Context, ref.Aggregate, invariant) != nil
	})
	if !unexercised {
		return false
	}
	for _, scopeRef := range ref.Context.SliceRefs() {
		if scopeRef.Aggregate != ref.Aggregate {
			continue
		}
		for _, declared := range scopeRef.Slice.Commands {
			if declared.Name != "" {
				return declared == command
			}
		}
	}

	return false
}

func closedByNoSpec(model *ast.Model, finding *diagnostic.Entry) bool {
	switch finding.RuleName {
	case "spec/no-rejection-path":
		ref, _, ok := commandAt(model, finding)
		if !ok {
			return false
		}
		if ref.Aggregate != nil {
			return len(ref.Aggregate.Invariants) == 0
		}
		return len(ref.Context.Invariants) == 0
	case "spec/invariant-never-exercised":
		scope, ok := invariantScopeAt(model, finding)
		if !ok {
			return false
		}
		for _, ref := range scope.Context.SliceRefs() {
			if ref.Aggregate != scope.Aggregate {
				continue
			}
			for _, command := range ref.Slice.Commands {
				if command.Name != "" {
					return false
				}
			}
		}
		return true
	}

	return false
}

func positionOf(finding *diagnostic.Entry) ast.Position {
	return ast.Position{Filename: finding.Filename, Line: finding.Line, Column: finding.Column}
}

func sliceAt(model *ast.Model, finding *diagnostic.Entry) (ast.SliceRef, bool) {
	for _, ref := range model.SliceRefs() {
		if ref.Slice.NamePos.Filename == finding.Filename && ref.Slice.NamePos.Line <= finding.Line && finding.Line <= ref.Slice.ClosePos.Line {
			return ref, true
		}
	}

	return ast.SliceRef{}, false
}

func commandAt(model *ast.Model, finding *diagnostic.Entry) (ast.SliceRef, *ast.Command, bool) {
	for _, ref := range model.SliceRefs() {
		for _, command := range ref.Slice.Commands {
			if command.NamePos == positionOf(finding) {
				return ref, command, true
			}
		}
	}

	return ast.SliceRef{}, nil, false
}

func invariantScopeAt(model *ast.Model, finding *diagnostic.Entry) (ast.SliceRef, bool) {
	for _, context := range model.Contexts {
		for _, invariant := range context.Invariants {
			if invariant.NamePos == positionOf(finding) {
				return ast.SliceRef{Context: context}, true
			}
		}
		for _, aggregate := range context.Aggregates {
			for _, invariant := range aggregate.Invariants {
				if invariant.NamePos == positionOf(finding) {
					return ast.SliceRef{Context: context, Aggregate: aggregate}, true
				}
			}
		}
	}

	return ast.SliceRef{}, false
}

const returnCopyWithNoSpec = `emod = 1

model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      command "BorrowCopy" {
      }

      event "CopyBorrowed" {
      }

      flow = <<-FLOW
        command -> event: BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
      }

      event "CopyReturned" {
      }

      flow = <<-FLOW
        command -> event: ReturnCopy -> CopyReturned
      FLOW
    }
  }
}
`

const deskClaims = `emod = 1

model "Library" {
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        deskId = required(string)
      }

      decides_on {
        events = [DeskReleased]
        where  = tag(desk, deskId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk = deskId
      }

      fields {
        deskId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        deskId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId)
      }
    }

    event "DeskReleased" {
      tags {
        desk = deskId
      }

      fields {
        deskId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }
}
`

func boundariesOf(gaps []specs.Gap) [][]string {
	var boundaries [][]string
	for _, gap := range gaps {
		boundaries = append(boundaries, boundaryNames(gap))
	}

	return boundaries
}

func boundaryNames(gap specs.Gap) []string {
	var names []string
	for _, event := range gap.Boundary {
		names = append(names, event.Name)
	}

	return names
}

func addSpec(gap specs.Gap, given []string) {
	spec := &ast.Spec{
		Name: "closes the gap",
		When: &ast.SpecElement{Name: gap.Command.Name},
		Then: &ast.ThenRejected{InvariantName: gap.Invariants[0].Name},
	}
	for _, name := range given {
		spec.Given = append(spec.Given, &ast.SpecElement{Name: name})
	}
	gap.Slice.Specs = append(gap.Slice.Specs, spec)
}

func addAutomationSpec(gap specs.Gap, given []string) {
	spec := &ast.Spec{
		Name: "closes the gap",
		Then: &ast.ThenCommand{CommandName: gap.Automation.Command},
	}
	if gap.OnEvent != nil {
		spec.When = &ast.SpecElement{Name: gap.OnEvent.Name}
	}
	for _, name := range given {
		spec.Given = append(spec.Given, &ast.SpecElement{Name: name})
	}
	gap.Slice.Specs = append(gap.Slice.Specs, spec)
}

func addViewSpec(gap specs.Gap, given []string) {
	spec := &ast.Spec{
		Name: "closes the gap",
		Then: &ast.ThenView{ViewName: gap.View.Name},
	}
	for _, name := range given {
		spec.Given = append(spec.Given, &ast.SpecElement{Name: name})
	}
	gap.Slice.Specs = append(gap.Slice.Specs, spec)
}

func givenOutsideBoundary(model *ast.Model) []string {
	var lines []string
	for _, d := range oracle.Check(formatter.Format(model), "closed.emod") {
		if d.RuleName == "spec/given-outside-boundary" {
			lines = append(lines, d.String())
		}
	}

	return lines
}

func kindsOf(gaps []specs.Gap) []specs.Kind {
	var kinds []specs.Kind
	for _, gap := range gaps {
		kinds = append(kinds, gap.Kind)
	}

	return kinds
}

func findingsOfRule(diagnostics []*diagnostic.Entry, rule string) []*diagnostic.Entry {
	var findings []*diagnostic.Entry
	for _, d := range diagnostics {
		if d.RuleName == rule {
			findings = append(findings, d)
		}
	}

	return findings
}

func linesOf(diagnostics []*diagnostic.Entry) []string {
	var lines []string
	for _, d := range diagnostics {
		lines = append(lines, d.String())
	}

	return lines
}

type gapRecord struct {
	Kind          specs.Kind
	Slice         string
	Command       string
	Invariants    []string
	Event         string
	OutcomeEvents []string
	View          string
	Automation    string
	OnEvent       string
	Findings      []string
}

func recordsOf(gaps []specs.Gap) []gapRecord {
	var records []gapRecord
	for _, gap := range gaps {
		record := gapRecord{Kind: gap.Kind, Slice: gap.Slice.Name}
		if gap.Command != nil {
			record.Command = gap.Command.Name
		}
		if gap.View != nil {
			record.View = gap.View.Name
		}
		if gap.Automation != nil {
			record.Automation = gap.Automation.Name
		}
		if gap.OnEvent != nil {
			record.OnEvent = gap.OnEvent.Name
		}
		for _, invariant := range gap.Invariants {
			record.Invariants = append(record.Invariants, invariant.Name)
		}
		if gap.Event != nil {
			record.Event = gap.Event.Name
		}
		for _, event := range gap.OutcomeEvents {
			record.OutcomeEvents = append(record.OutcomeEvents, event.Name)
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
