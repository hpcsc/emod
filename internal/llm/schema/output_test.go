//go:build unit

package schema_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/stretchr/testify/require"
)

const eventSchema = `{
	"type": "object",
	"properties": {
		"name": {"type": "string"},
		"fields": {"type": "array", "items": {"type": "string"}}
	},
	"required": ["name", "fields"],
	"additionalProperties": false
}`

func TestOutput(t *testing.T) {
	t.Run("check", func(t *testing.T) {
		t.Run("passes JSON that conforms to the schema", func(t *testing.T) {
			output, err := schema.Parse(json.RawMessage(eventSchema))
			require.NoError(t, err)

			require.NoError(t, output.Check(`{"name": "OrderPlaced", "fields": ["orderId"]}`))
		})

		t.Run("fails text that is not JSON with an error that is ErrNotConforming and says so", func(t *testing.T) {
			output, err := schema.Parse(json.RawMessage(eventSchema))
			require.NoError(t, err)

			err = output.Check("OrderPlaced has one field")

			require.ErrorIs(t, err, schema.ErrNotConforming)
			require.NotErrorIs(t, err, errors.New("the structured output is not JSON"))
			require.ErrorContains(t, err, "the structured output is not JSON")
			cause := errors.Unwrap(err)
			require.Error(t, cause)
			require.ErrorContains(t, err, cause.Error())
		})

		t.Run("fails JSON that breaks the schema with an error that is ErrNotConforming and names the reason", func(t *testing.T) {
			output, err := schema.Parse(json.RawMessage(eventSchema))
			require.NoError(t, err)

			err = output.Check(`{"name": "OrderPlaced"}`)

			require.ErrorIs(t, err, schema.ErrNotConforming)
			require.ErrorContains(t, err, "the structured output does not conform to the request schema")
			require.ErrorContains(t, err, "fields")
		})
	})
}
