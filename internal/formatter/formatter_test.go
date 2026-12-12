//go:build unit

package formatter_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/parser"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

func TestFormatHCL(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		models := map[string]string{
			"billing payments":      test.BillingPayments,
			"hotel reservation":     test.HotelReservation,
			"described hotel":       test.DescribedHotelReservation,
			"keyword field catalog": test.KeywordFieldSearchCatalog,
			"invariants":            test.InvariantLibraryLending,
			"specs":                 test.SpecLibraryLending,
			"rejections":            test.RejectionLibraryLending,
			"every slice pattern":   test.SlicePatternLibraryLending,
			"automation reads":      test.AutomationReadsLibraryLending,
			"shows reads":           test.AppearanceReadsLibraryLending,
			"screens":               test.ScreenLibraryLending,
			"screen images":         test.ScreenImageLibraryLending,
			"automation schedule":   test.AutomationScheduleLibraryLending,
			"automation delay":      test.AutomationDelayLibraryLending,
			"payloads":              test.PayloadLibraryLending,
			"wire types":            test.WireTypeLibraryLending,
			"every construct":       test.EveryConstructLibraryLending,
		}

		for name, source := range models {
			t.Run(name+" means the same after it is written and read back", func(t *testing.T) {
				written, parseDiags := parser.Parse(source, "test.emod")
				require.Empty(t, parseDiags)

				rendered := formatter.Format(written)
				read, readDiags := parser.Parse(rendered, "test.emod")
				for _, entry := range readDiags {
					t.Log(entry.String())
				}
				require.Empty(t, readDiags)

				test.RequireEqual(t, written, read,
					cmpopts.IgnoreTypes(ast.Position{}),
					cmpopts.IgnoreFields(ast.Model{}, "VersionDeclared"))
			})
		}
	})

	t.Run("written form", func(t *testing.T) {
		t.Run("the spec gap library is written back byte for byte", func(t *testing.T) {
			model := test.SpecGapLibraryLendingModel(t)

			require.Equal(t, test.SpecGapLibraryLending, formatter.Format(model))
		})

		t.Run("one spec is written at column 0 with its entries lined up on the =, for each form of then", func(t *testing.T) {
			given := []*ast.SpecElement{
				{Name: "CopyReserved", Payload: []*ast.PayloadField{
					{Name: "reservationId", Value: "R-7", Kind: ast.StringLiteral},
					{Name: "position", Value: "2", Kind: ast.IntegerLiteral},
				}},
				{Name: "FeeCharged", Payload: []*ast.PayloadField{
					{Name: "amount", Value: "12.50", Kind: ast.DecimalLiteral},
					{Name: "waived", Value: "false", Kind: ast.BooleanLiteral},
				}},
			}
			when := &ast.SpecElement{Name: "BorrowCopy", Payload: []*ast.PayloadField{{Name: "memberId", Value: "M-1042", Kind: ast.StringLiteral}}}
			for _, tc := range []struct {
				name string
				then ast.ThenClause
				want string
			}{
				{name: "a list of events", then: &ast.ThenEvents{Events: []*ast.SpecElement{
					{Name: "CopyBorrowed", Payload: []*ast.PayloadField{{Name: "memberId", Value: "M-1042", Kind: ast.StringLiteral}}},
					{Name: "ReservationCollected"},
				}}, want: "  then  = [CopyBorrowed({ memberId = \"M-1042\" }), ReservationCollected]\n"},
				{name: "a rejection", then: &ast.ThenRejected{InvariantName: "OneLoanPerCopy"}, want: "  then  = rejected(OneLoanPerCopy)\n"},
				{name: "a view", then: &ast.ThenView{ViewName: "MemberLoansView"}, want: "  then  = view(MemberLoansView)\n"},
				{name: "a command", then: &ast.ThenCommand{CommandName: "RemindMember"}, want: "  then  = command(RemindMember)\n"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					spec := &ast.Spec{Name: "collects a reserved copy", Given: given, When: when, Then: tc.then}

					require.Equal(t, `spec "collects a reserved copy" {
  given = [CopyReserved({ reservationId = "R-7", position = 2 }), FeeCharged({ amount = 12.50, waived = false })]
  when  = BorrowCopy({ memberId = "M-1042" })
`+tc.want+"}\n", formatter.FormatSpec(spec))
				})
			}
		})

		t.Run("a spec with no given and no when is written with its then line only", func(t *testing.T) {
			spec := &ast.Spec{Name: "shows the free desks", Then: &ast.ThenView{ViewName: "DeskOccupancyView"}}

			require.Equal(t, "spec \"shows the free desks\" {\n  then = view(DeskOccupancyView)\n}\n", formatter.FormatSpec(spec))
		})

		t.Run("each spec of a model, indented as Format indents it, is the text that Format writes for it, its comments included", func(t *testing.T) {
			model := test.SlicePatternLibraryLendingModel(t)
			aggregateSlices := model.Contexts[0].Aggregates[0].Slices
			contextSlices := model.Contexts[1].Slices
			aggregateSlices[0].Specs[1].Comments = []*ast.Comment{{Text: "# a copy on loan stays with its member"}, {Text: "# until it comes back"}}
			contextSlices[1].Specs[0].Comments = []*ast.Comment{{Text: "# a free desk"}}
			written := formatter.Format(model)

			counted := map[string]int{}
			for home, slices := range map[string][]*ast.Slice{"aggregate": aggregateSlices, "context": contextSlices} {
				for _, slice := range slices {
					for _, spec := range slice.Specs {
						opening := regexp.MustCompile(`(?m)^( +)spec "` + regexp.QuoteMeta(spec.Name) + `" \{$`).FindStringSubmatch(written)
						require.Len(t, opening, 2, "Format must write the spec %q", spec.Name)
						var indented strings.Builder
						for _, line := range strings.SplitAfter(formatter.FormatSpec(spec), "\n") {
							if line != "" {
								indented.WriteString(opening[1] + line)
							}
						}

						require.Contains(t, indented.String(), opening[0]+"\n")
						require.Contains(t, written, "\n\n"+indented.String(), "the spec %q must follow a blank line, its comments included", spec.Name)
						counted[home]++
					}
				}
			}
			require.Positive(t, counted["aggregate"])
			require.Positive(t, counted["context"])
		})
	})

	t.Run("screen image", func(t *testing.T) {
		t.Run("is read back as the paths the fixture states", func(t *testing.T) {
			read, diags := parser.Parse(formatter.Format(test.ScreenImageLibraryLendingModel(t)), "test.emod")

			require.Empty(t, diags)
			require.Equal(t, test.ScreenImageLibraryLendingImages, test.DeclaredScreenImages(read))
		})

		t.Run("is written after the description, whatever the order of the source", func(t *testing.T) {
			model, diags := parser.Parse("screen \"CheckoutPage\" {\n  image = \"./checkout.png\"\n  description = \"Where a guest pays\"\n}\n", "test.emod")
			require.Empty(t, diags)

			rendered := formatter.Format(model)

			require.Contains(t, rendered, "screen \"CheckoutPage\" {\n  description = \"Where a guest pays\"\n  image       = \"./checkout.png\"\n}\n")
		})

		t.Run("leaves a model with no image formatted as before", func(t *testing.T) {
			featured := test.ScreenImageLibraryLendingModel(t)
			plain := test.WithoutScreenImages(featured)
			require.Equal(t, test.ScreenImageLibraryLendingImages, test.DeclaredScreenImages(featured), "the twin leaves the model it is given unchanged")
			require.Empty(t, test.DeclaredScreenImages(plain))

			var withoutImageLines []string
			for _, line := range strings.SplitAfter(formatter.Format(featured), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "image ") {
					withoutImageLines = append(withoutImageLines, line)
				}
			}

			require.Equal(t, strings.Join(withoutImageLines, ""), formatter.Format(plain))
		})
	})

	t.Run("the repository's own examples", func(t *testing.T) {
		paths, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.emod"))
		require.NoError(t, err)
		require.NotEmpty(t, paths)

		for _, path := range paths {
			t.Run(filepath.Base(path)+" means the same after it is written and read back", func(t *testing.T) {
				source, err := os.ReadFile(path)
				require.NoError(t, err)

				written, parseDiags := parser.Parse(string(source), path)
				if len(parseDiags) > 0 {
					t.Skip("the example is the fixture for diagnostics, so it does not parse")
				}

				read, readDiags := parser.Parse(formatter.Format(written), path)

				require.Empty(t, readDiags)
				test.RequireEqual(t, written, read,
					cmpopts.IgnoreTypes(ast.Position{}),
					cmpopts.IgnoreFields(ast.Model{}, "VersionDeclared"))
			})
		}
	})

	t.Run("layout", func(t *testing.T) {
		t.Run("the heredoc lines up with the attribute that opens it", func(t *testing.T) {
			model, _ := parser.Parse(test.BillingPayments, "test.emod")

			rendered := formatter.Format(model)

			require.Contains(t, rendered, "      flow = <<-FLOW\n")
			require.Contains(t, rendered, "        command -> event:    TakePayment -> PaymentTaken\n")
			require.Contains(t, rendered, "      FLOW\n")
		})

		t.Run("puts one blank line between the entries of a body, and none before the first", func(t *testing.T) {
			source := `emod = 1

model "Library Lending" {
}

context "Lending" {
  slice "Import Partner Loan" {
    command "ImportPartnerLoan" {
    }

    translation "PartnerLoanImport" {
      external_system = "Partner Branch API"

      event "PartnerLoanImported" {
      }
    }
  }
}
`
			model, diags := parser.Parse(source, "test.emod")
			require.Empty(t, diags)

			require.Equal(t, source, formatter.Format(model))
		})

		t.Run("the reads of a shows block is a bare name for one view and a list for two or more", func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				written string
				want    string
			}{
				{name: "a bare name stays a bare name", written: "CartView", want: "reads  = CartView\n"},
				{name: "a list of one becomes a bare name", written: "[CartView]", want: "reads  = CartView\n"},
				{name: "a list of two stays a list, in the order written", written: "[DiscountView, CartView]", want: "reads  = [DiscountView, CartView]\n"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					source := "context \"Shop\" {\n  slice \"Apply Discount\" {\n    shows {\n      screen = CheckoutPage\n      reads = " + tc.written + "\n    }\n  }\n}\n"
					model, diags := parser.Parse(source, "shop.emod")
					require.Empty(t, diags)

					rendered := formatter.Format(model)

					require.Contains(t, rendered, "    shows {\n      screen = CheckoutPage\n      "+tc.want+"    }\n")
					again, diags := parser.Parse(rendered, "shop.emod")
					require.Empty(t, diags)
					require.Equal(t, rendered, formatter.Format(again))
				})
			}
		})

		t.Run("writes each screen after the model block and the shows blocks first in each slice", func(t *testing.T) {
			source := `emod = 1
model "Shop" {}
context "Shop" {
  slice "Apply Discount" {
    description = "A guest applies a code"
    command "ApplyDiscount" {}
    view "CartView" {}
    # what the guest sees
    shows {
      screen = CheckoutPage
      reads = [CartView]
      command = [ApplyDiscount, RemoveDiscount]
    }
  }
}
# The page a guest checks out on
screen "CheckoutPage" { description = "Where a guest reviews the cart" }
`
			model, diags := parser.Parse(source, "shop.emod")
			require.Empty(t, diags)

			rendered := formatter.Format(model)

			require.Equal(t, `emod = 1

model "Shop" {
}

# The page a guest checks out on
screen "CheckoutPage" {
  description = "Where a guest reviews the cart"
}

context "Shop" {
  slice "Apply Discount" {
    description = "A guest applies a code"

    # what the guest sees
    shows {
      screen  = CheckoutPage
      reads   = CartView
      command = [ApplyDiscount, RemoveDiscount]
    }

    command "ApplyDiscount" {
    }

    view "CartView" {
    }
  }
}
`, rendered)
			again, diags := parser.Parse(rendered, "shop.emod")
			require.Empty(t, diags)
			require.Equal(t, rendered, formatter.Format(again))
		})

		t.Run("a model built rather than read is still pinned to the supported version", func(t *testing.T) {
			rendered := formatter.Format(&ast.Model{Name: "Built"})

			require.Contains(t, rendered, "emod = 1")
		})

		t.Run("what it writes is read back by emod itself", func(t *testing.T) {
			model, _ := parser.Parse(test.BillingPayments, "test.emod")

			_, diags := parser.Parse(formatter.Format(model), "test.emod")

			require.Empty(t, diags)
		})
	})
}
