//go:build unit

package diagnostic_test

import (
	"testing"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/stretchr/testify/require"
)

func TestEntry(t *testing.T) {
	t.Run("severity", func(t *testing.T) {
		t.Run("each level reports the name tools match on", func(t *testing.T) {
			require.Equal(t, "info", diagnostic.Info.String())
			require.Equal(t, "warning", diagnostic.Warning.String())
			require.Equal(t, "error", diagnostic.Error.String())
		})
	})

	t.Run("string", func(t *testing.T) {
		t.Run("reads as filename:line: message", func(t *testing.T) {
			d := &diagnostic.Entry{
				Filename: "minimal.emod",
				Line:     3,
				Column:   1,
				Message:  `unrecognized keyword "foobar"; expected one of: model, screen, context`,
			}

			require.Equal(t,
				`minimal.emod:3: unrecognized keyword "foobar"; expected one of: model, screen, context`,
				d.String())
		})

		t.Run("names the rule in brackets when one produced the entry", func(t *testing.T) {
			d := &diagnostic.Entry{
				Filename: "file.emod",
				Line:     5,
				Column:   1,
				RuleName: "state-obsession",
				Message:  "message",
			}

			require.Equal(t, "file.emod:5: [state-obsession] message", d.String())
		})

		t.Run("omits the brackets when no rule produced the entry", func(t *testing.T) {
			d := &diagnostic.Entry{
				Filename: "file.emod",
				Line:     3,
				Column:   1,
				Message:  "message",
			}

			require.Equal(t, "file.emod:3: message", d.String())
		})
	})

	t.Run("with filename", func(t *testing.T) {
		t.Run("copies each entry with the filename and leaves the entries it was given as they were", func(t *testing.T) {
			given := []*diagnostic.Entry{
				{Filename: "generated.emod", Line: 42, Column: 9, Message: `event "InvoiceSent" does not exist`, Severity: diagnostic.Error},
				{Filename: "generated.emod", Line: 7, Column: 3, Message: `event "OrderUpdated" uses a generic state-change suffix`, Severity: diagnostic.Warning, RuleName: "state-obsession"},
			}

			named := diagnostic.WithFilename(given, "billing.emod")

			require.Equal(t, []*diagnostic.Entry{
				{Filename: "billing.emod", Line: 42, Column: 9, Message: `event "InvoiceSent" does not exist`, Severity: diagnostic.Error},
				{Filename: "billing.emod", Line: 7, Column: 3, Message: `event "OrderUpdated" uses a generic state-change suffix`, Severity: diagnostic.Warning, RuleName: "state-obsession"},
			}, named)
			require.Equal(t, "generated.emod", given[0].Filename)
			require.Equal(t, "generated.emod", given[1].Filename)
		})
	})
}
