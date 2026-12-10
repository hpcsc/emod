//go:build unit

package diagnostic_test

import (
	"testing"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/stretchr/testify/require"
)

func genericSuffix(filename string, line int) *diagnostic.Entry {
	return &diagnostic.Entry{
		Filename: filename,
		Line:     line,
		Column:   3,
		Message:  `event "OrderUpdated" uses a generic state-change suffix`,
		Severity: diagnostic.Warning,
		RuleName: "state-obsession",
	}
}

func missingEvent(filename string, line int) *diagnostic.Entry {
	return &diagnostic.Entry{
		Filename: filename,
		Line:     line,
		Column:   9,
		Message:  `event "InvoiceSent" does not exist`,
		Severity: diagnostic.Error,
	}
}

func orphanCommand(filename string, line int) *diagnostic.Entry {
	return &diagnostic.Entry{
		Filename: filename,
		Line:     line,
		Column:   1,
		Message:  `command "SendEmail" is orphaned (no flow references it)`,
		Severity: diagnostic.Error,
		RuleName: "orphan-command",
	}
}

func TestUnmatched(t *testing.T) {
	t.Run("added", func(t *testing.T) {
		t.Run("a warning that both checks report on other lines and columns and under other file names is not added", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			moved := genericSuffix("generated.emod", 30)
			moved.Column = 11

			require.Empty(t, diagnostic.Added(before, []*diagnostic.Entry{moved}))
		})

		t.Run("a second copy of a diagnostic that the check before reports once is added", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			after := []*diagnostic.Entry{genericSuffix("generated.emod", 12), genericSuffix("generated.emod", 40)}

			require.Equal(t, []*diagnostic.Entry{genericSuffix("generated.emod", 40)}, diagnostic.Added(before, after))
		})

		t.Run("a diagnostic with the same message and another severity is added", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			raised := genericSuffix("generated.emod", 12)
			raised.Severity = diagnostic.Error

			require.Equal(t, []*diagnostic.Entry{raised}, diagnostic.Added(before, []*diagnostic.Entry{raised}))
		})

		t.Run("a diagnostic with the same message and another rule is added", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			renamed := genericSuffix("generated.emod", 12)
			renamed.RuleName = "generic-suffix"

			require.Equal(t, []*diagnostic.Entry{renamed}, diagnostic.Added(before, []*diagnostic.Entry{renamed}))
		})

		t.Run("a diagnostic with the same severity and rule and another message is added", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			other := genericSuffix("generated.emod", 12)
			other.Message = `event "OrderChanged" uses a generic state-change suffix`

			require.Equal(t, []*diagnostic.Entry{other}, diagnostic.Added(before, []*diagnostic.Entry{other}))
		})

		t.Run("each diagnostic of the check after an empty check is added, in its order", func(t *testing.T) {
			after := []*diagnostic.Entry{missingEvent("generated.emod", 8), genericSuffix("generated.emod", 2)}

			require.Equal(t, []*diagnostic.Entry{missingEvent("generated.emod", 8), genericSuffix("generated.emod", 2)}, diagnostic.Added(nil, after))
		})

		t.Run("only the diagnostics that the check before does not report are added, in the order of the check after", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12), missingEvent("ordering.emod", 20)}
			after := []*diagnostic.Entry{
				orphanCommand("generated.emod", 4),
				missingEvent("generated.emod", 21),
				genericSuffix("generated.emod", 50),
				orphanCommand("generated.emod", 60),
			}

			require.Equal(t, []*diagnostic.Entry{orphanCommand("generated.emod", 4), orphanCommand("generated.emod", 60)}, diagnostic.Added(before, after))
		})
	})

	t.Run("removed", func(t *testing.T) {
		t.Run("a warning that both checks report on other lines and columns and under other file names is not removed", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			moved := genericSuffix("generated.emod", 30)
			moved.Column = 11

			require.Empty(t, diagnostic.Removed(before, []*diagnostic.Entry{moved}))
		})

		t.Run("a second copy of a diagnostic that the check after reports once is removed", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12), genericSuffix("ordering.emod", 40)}
			after := []*diagnostic.Entry{genericSuffix("generated.emod", 12)}

			require.Equal(t, []*diagnostic.Entry{genericSuffix("ordering.emod", 40)}, diagnostic.Removed(before, after))
		})

		t.Run("a diagnostic whose severity changes is removed", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			raised := genericSuffix("generated.emod", 12)
			raised.Severity = diagnostic.Error

			require.Equal(t, before, diagnostic.Removed(before, []*diagnostic.Entry{raised}))
		})

		t.Run("a diagnostic whose rule changes is removed", func(t *testing.T) {
			before := []*diagnostic.Entry{genericSuffix("ordering.emod", 12)}
			renamed := genericSuffix("generated.emod", 12)
			renamed.RuleName = "generic-suffix"

			require.Equal(t, before, diagnostic.Removed(before, []*diagnostic.Entry{renamed}))
		})

		t.Run("each diagnostic of the check before an empty check is removed, in its order", func(t *testing.T) {
			before := []*diagnostic.Entry{missingEvent("ordering.emod", 8), genericSuffix("ordering.emod", 2)}

			require.Equal(t, []*diagnostic.Entry{missingEvent("ordering.emod", 8), genericSuffix("ordering.emod", 2)}, diagnostic.Removed(before, nil))
		})

		t.Run("only the diagnostics that the check after does not report are removed, in the order of the check before", func(t *testing.T) {
			before := []*diagnostic.Entry{
				orphanCommand("ordering.emod", 4),
				missingEvent("ordering.emod", 20),
				genericSuffix("ordering.emod", 50),
				orphanCommand("ordering.emod", 60),
			}
			after := []*diagnostic.Entry{genericSuffix("generated.emod", 12), missingEvent("generated.emod", 21)}

			require.Equal(t, []*diagnostic.Entry{orphanCommand("ordering.emod", 4), orphanCommand("ordering.emod", 60)}, diagnostic.Removed(before, after))
		})
	})
}
