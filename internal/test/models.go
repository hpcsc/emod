package test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/parser"
)

func HotelReservationModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, HotelReservation, "hotel.emod")
}

func DescribedHotelReservationModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, DescribedHotelReservation, "described.emod")
}

func KeywordFieldSearchCatalogModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, KeywordFieldSearchCatalog, "keyword-fields.emod")
}

func InvariantLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, InvariantLibraryLending, "invariants.emod")
}

func EveryConstructLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, EveryConstructLibraryLending, "every-construct.emod")
}

func SpecLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, SpecLibraryLending, "specs.emod")
}

func PayloadLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, PayloadLibraryLending, "payloads.emod")
}

func RejectionLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, RejectionLibraryLending, "rejections.emod")
}

func SpecGapLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, SpecGapLibraryLending, "spec-gaps.emod")
}

func SlicePatternLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, SlicePatternLibraryLending, "slice-patterns.emod")
}

func AutomationReadsLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, AutomationReadsLibraryLending, "automation-reads.emod")
}

func ScreenLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, ScreenLibraryLending, "screens.emod")
}

func ScreenImageLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, ScreenImageLibraryLending, "screen-images.emod")
}

func AppearanceReadsLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, AppearanceReadsLibraryLending, "reads.emod")
}

func AutomationScheduleLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, AutomationScheduleLibraryLending, "automation-schedule.emod")
}

func AutomationDelayLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, AutomationDelayLibraryLending, "automation-delay.emod")
}

func WireTypeLibraryLendingModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, WireTypeLibraryLending, "wire-types.emod")
}

func SubscribedEventsHotelStaysModel(t *testing.T) *ast.Model {
	t.Helper()

	return parseFixture(t, SubscribedEventsHotelStays, "subscribed-events.emod")
}

// parseFixture runs a fixture through the parser rather than handing back a
// model built in Go, so what a test reads back cannot drift from what an author
// writing that source would get.
func parseFixture(t *testing.T, source, filename string) *ast.Model {
	t.Helper()

	model, diagnostics := parser.Parse(source, filename)
	require.Empty(t, diagnostics)

	return model
}
