//go:build unit

package export_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/diagram"
	"github.com/hpcsc/emod/internal/export"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

func TestExport(t *testing.T) {
	t.Run("model json", func(t *testing.T) {
		t.Run("serializes model name and empty collections as omitted fields", func(t *testing.T) {
			model := &ast.Model{Name: "TestModel"}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)
			require.Equal(t, "TestModel", doc["name"])
			_, hasActors := doc["actors"]
			require.False(t, hasActors, "nil actors should be omitted")
			_, hasContexts := doc["contexts"]
			require.False(t, hasContexts, "nil contexts should be omitted")
		})

		t.Run("serializes context with aggregate and slice containing command with typed fields", func(t *testing.T) {
			model := &ast.Model{
				Name: "Hotel",
				Contexts: []*ast.Context{
					{
						Name: "Reservations",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Reservation",
								Slices: []*ast.Slice{
									{
										Name: "Make Reservation",
										Commands: []*ast.Command{
											{
												Name: "MakeReservation",
												Fields: []*ast.Field{
													{Name: "guestId", Type: "string", Modifier: "required"},
													{Name: "roomType", Type: "string", Modifier: "required"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			contexts := doc["contexts"].([]any)
			c := contexts[0].(map[string]any)
			require.Equal(t, "Reservations", c["name"])

			aggs := c["aggregates"].([]any)
			agg := aggs[0].(map[string]any)
			require.Equal(t, "Reservation", agg["name"])

			slices := agg["slices"].([]any)
			s := slices[0].(map[string]any)
			require.Equal(t, "Make Reservation", s["name"])

			cmds := s["commands"].([]any)
			cmd := cmds[0].(map[string]any)
			require.Equal(t, "MakeReservation", cmd["name"])

			fields := cmd["fields"].([]any)
			require.Len(t, fields, 2)

			f0 := fields[0].(map[string]any)
			require.Equal(t, "guestId", f0["name"])
			require.Equal(t, "string", f0["type"])
			require.Equal(t, "required", f0["modifier"])

			f1 := fields[1].(map[string]any)
			require.Equal(t, "roomType", f1["name"])
			require.Equal(t, "string", f1["type"])
			require.Equal(t, "required", f1["modifier"])
		})

		t.Run("serializes event with source external and ExternalName", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Receive",
										Events: []*ast.Event{
											{
												Name:         "PaymentReceived",
												Source:       "external",
												ExternalName: "Stripe",
												Fields: []*ast.Field{
													{Name: "paymentId", Type: "string", Modifier: "required"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			events := s["events"].([]any)
			e := events[0].(map[string]any)
			require.Equal(t, "PaymentReceived", e["name"])
			require.Equal(t, "external", e["source"])
			require.Equal(t, "Stripe", e["external_name"])
		})

		t.Run("serializes view with fields and subscribes", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Views: []*ast.View{
											{
												Name: "RoomsView",
												Fields: []*ast.Field{
													{Name: "roomId", Type: "string", Modifier: "required"},
													{Name: "status", Type: "string", Modifier: "optional"},
												},
												Subscribes: []string{"RoomReserved", "GuestCheckedOut"},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			views := s["views"].([]any)
			v := views[0].(map[string]any)
			require.Equal(t, "RoomsView", v["name"])

			fields := v["fields"].([]any)
			require.Len(t, fields, 2)

			f0 := fields[0].(map[string]any)
			require.Equal(t, "roomId", f0["name"])
			require.Equal(t, "string", f0["type"])
			require.Equal(t, "required", f0["modifier"])

			f1 := fields[1].(map[string]any)
			require.Equal(t, "status", f1["name"])
			require.Equal(t, "string", f1["type"])
			require.Equal(t, "optional", f1["modifier"])

			subs := v["subscribes"].([]any)
			require.Len(t, subs, 2)
			require.Equal(t, "RoomReserved", subs[0])
			require.Equal(t, "GuestCheckedOut", subs[1])
		})

		t.Run("serializes automation with cross-context target", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Notify",
										Automations: []*ast.Automation{
											{
												Name:          "OrderNotifier",
												OnEvent:       "OrderPlaced",
												Command:       "SendNotification",
												TargetContext: "Notifications",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			autos := s["automations"].([]any)
			a := autos[0].(map[string]any)
			require.Equal(t, "OrderNotifier", a["name"])
			require.Equal(t, "OrderPlaced", a["on_event"])
			require.Equal(t, "SendNotification", a["command"])
			require.Equal(t, "Notifications", a["target_context"])
		})

		t.Run("serializes translation with external system and nested event", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Import",
										Translations: []*ast.Translation{
											{
												Name:           "BookingImport",
												ExternalSystem: "Booking.com API",
												Reads:          "WebhookView",
												Command:        "ImportBooking",
												Event: &ast.Event{
													Name: "BookingImported",
													Fields: []*ast.Field{
														{Name: "bookingId", Type: "string", Modifier: "required"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			trans := s["translations"].([]any)
			tl := trans[0].(map[string]any)
			require.Equal(t, "BookingImport", tl["name"])
			require.Equal(t, "Booking.com API", tl["external_system"])
			require.Equal(t, "WebhookView", tl["reads"])
			require.Equal(t, "ImportBooking", tl["command"])

			nestedEvent := tl["event"].(map[string]any)
			require.Equal(t, "BookingImported", nestedEvent["name"])
			fields := nestedEvent["fields"].([]any)
			require.Len(t, fields, 1)
			require.Equal(t, "bookingId", fields[0].(map[string]any)["name"])
		})

		t.Run("serializes flows", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Flows: []*ast.Flow{
											{
												CommandName: "MakeReservation",
												EventName:   "ReservationMade",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			flows := s["flows"].([]any)
			f := flows[0].(map[string]any)
			require.Equal(t, "MakeReservation", f["command_name"])
			require.Equal(t, "ReservationMade", f["event_name"])
		})

		t.Run("field modifier omitted when empty", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{
												Name: "Cmd",
												Fields: []*ast.Field{
													{Name: "name", Type: "string"},
													{Name: "age", Type: "int", Modifier: "optional"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			cmd := s["commands"].([]any)[0].(map[string]any)
			fields := cmd["fields"].([]any)

			f0 := fields[0].(map[string]any)
			require.Equal(t, "name", f0["name"])
			require.Equal(t, "string", f0["type"])
			_, hasMod := f0["modifier"]
			require.False(t, hasMod, "empty modifier should be omitted")

			f1 := fields[1].(map[string]any)
			require.Equal(t, "age", f1["name"])
			require.Equal(t, "int", f1["type"])
			require.Equal(t, "optional", f1["modifier"])
		})

		t.Run("multiple contexts produce a full document with no actors key", func(t *testing.T) {
			model := &ast.Model{
				Name: "App",
				Contexts: []*ast.Context{
					{
						Name: "Orders",
						Aggregates: []*ast.Aggregate{
							{Name: "Order"},
						},
					},
					{
						Name: "Payments",
						Aggregates: []*ast.Aggregate{
							{Name: "Payment"},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			require.Equal(t, "App", doc["name"])
			require.NotContains(t, doc, "actors")

			contexts := doc["contexts"].([]any)
			require.Len(t, contexts, 2)
			require.Equal(t, "Orders", contexts[0].(map[string]any)["name"])
			require.Equal(t, "Payments", contexts[1].(map[string]any)["name"])
		})

		t.Run("comments are serialized on all node types", func(t *testing.T) {
			model := &ast.Model{
				Comments: []*ast.Comment{{Text: "# System model"}},
				Name:     "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Invariants: []*ast.Invariant{
									{
										Comments:  []*ast.Comment{{Text: "# Invariant comment"}},
										Name:      "OneThingPerAgg",
										Statement: "An aggregate holds one thing",
									},
								},
								Slices: []*ast.Slice{
									{
										Name:     "S",
										Comments: []*ast.Comment{{Text: "# Slice comment"}},
										Commands: []*ast.Command{
											{
												Comments: []*ast.Comment{{Text: "# Cmd comment"}},
												Name:     "DoThing",
											},
										},
										Specs: []*ast.Spec{
											{
												Comments: []*ast.Comment{{Text: "# Spec comment"}},
												Name:     "does the thing nobody has done yet",
												When:     &ast.SpecElement{Name: "DoThing"},
												Then:     &ast.ThenEvents{Events: []*ast.SpecElement{{Name: "ThingDone"}}},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			modelComments := doc["comments"].([]any)
			require.Len(t, modelComments, 1)
			require.Equal(t, "# System model", modelComments[0].(map[string]any)["text"])

			aggregate := firstOf(t, firstOf(t, doc, "contexts"), "aggregates")
			invariant := firstOf(t, aggregate, "invariants")
			require.Equal(t, []any{map[string]any{"text": "# Invariant comment"}}, invariant["comments"])

			s := firstSliceOf(t, doc)
			sliceComments := s["comments"].([]any)
			require.Len(t, sliceComments, 1)
			require.Equal(t, "# Slice comment", sliceComments[0].(map[string]any)["text"])

			cmd := s["commands"].([]any)[0].(map[string]any)
			cmdComments := cmd["comments"].([]any)
			require.Len(t, cmdComments, 1)
			require.Equal(t, "# Cmd comment", cmdComments[0].(map[string]any)["text"])

			require.Equal(t, []any{map[string]any{"text": "# Spec comment"}}, firstOf(t, s, "specs")["comments"])
		})

		t.Run("nil model returns null-JSON", func(t *testing.T) {
			raw, err := export.ExportJSON(nil)
			require.NoError(t, err)
			require.Equal(t, "null", string(raw))
		})

		t.Run("output is valid json with correct key structure", func(t *testing.T) {
			model := &ast.Model{
				Name: "Full",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:        "S",
										Appearances: []*ast.Appearance{{Screen: "Form", Reads: []string{"V"}}},
										Commands: []*ast.Command{
											{Name: "Cmd", Fields: []*ast.Field{{Name: "id", Type: "string"}}},
										},
										Events: []*ast.Event{
											{
												Name:         "Evt",
												Source:       "external",
												ExternalName: "Provider",
											},
										},
										Views: []*ast.View{
											{Name: "MyView", Subscribes: []string{"Evt"}},
										},
										Automations: []*ast.Automation{
											{Name: "Auto", OnEvent: "Evt", Command: "DoIt"},
										},
										Flows: []*ast.Flow{
											{CommandName: "Cmd", EventName: "Evt"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			require.Equal(t, "Full", doc["name"])
			require.NotContains(t, doc, "actors")
			require.Len(t, doc["contexts"], 1)

			c := doc["contexts"].([]any)[0].(map[string]any)
			agg := c["aggregates"].([]any)[0].(map[string]any)
			s := agg["slices"].([]any)[0].(map[string]any)

			require.Equal(t, "Form", s["shows"].([]any)[0].(map[string]any)["screen"])
			require.Len(t, s["commands"], 1)
			require.Len(t, s["events"], 1)
			require.Len(t, s["views"], 1)
			require.Len(t, s["automations"], 1)
			require.Len(t, s["flows"], 1)
		})

		t.Run("includes position for model name", func(t *testing.T) {
			model := &ast.Model{
				Name:    "TestModel",
				NamePos: ast.Position{Filename: "test.cue", Line: 1, Column: 1},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			pos := doc["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(1), pos["line"])
			require.Equal(t, float64(1), pos["column"])
		})

		t.Run("includes positions for context name and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name:     "Ctx",
						NamePos:  ast.Position{Filename: "test.cue", Line: 5, Column: 1},
						OpenPos:  ast.Position{Filename: "test.cue", Line: 5, Column: 6},
						ClosePos: ast.Position{Filename: "test.cue", Line: 10, Column: 1},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			ctxs := doc["contexts"].([]any)
			c := ctxs[0].(map[string]any)

			pos := c["position"].(map[string]any)
			require.Equal(t, float64(5), pos["line"])

			openPos := c["open_position"].(map[string]any)
			require.Equal(t, float64(5), openPos["line"])
			require.Equal(t, float64(6), openPos["column"])

			closePos := c["close_position"].(map[string]any)
			require.Equal(t, float64(10), closePos["line"])
		})

		t.Run("includes positions for aggregate name and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name:     "Agg",
								NamePos:  ast.Position{Filename: "test.cue", Line: 3, Column: 3},
								OpenPos:  ast.Position{Filename: "test.cue", Line: 3, Column: 8},
								ClosePos: ast.Position{Filename: "test.cue", Line: 7, Column: 1},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			ctxs := doc["contexts"].([]any)
			c := ctxs[0].(map[string]any)
			aggs := c["aggregates"].([]any)
			agg := aggs[0].(map[string]any)

			require.Equal(t, float64(3), agg["position"].(map[string]any)["line"])
			require.Equal(t, float64(8), agg["open_position"].(map[string]any)["column"])
			require.Equal(t, float64(7), agg["close_position"].(map[string]any)["line"])
		})

		t.Run("includes positions for slice name and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:     "S",
										NamePos:  ast.Position{Filename: "test.cue", Line: 4, Column: 5},
										OpenPos:  ast.Position{Filename: "test.cue", Line: 4, Column: 8},
										ClosePos: ast.Position{Filename: "test.cue", Line: 8, Column: 3},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			require.Equal(t, float64(4), s["position"].(map[string]any)["line"])
			require.Equal(t, float64(8), s["close_position"].(map[string]any)["line"])
		})

		t.Run("includes positions for command name and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{
												Name:     "Cmd",
												NamePos:  ast.Position{Filename: "test.cue", Line: 5, Column: 7},
												OpenPos:  ast.Position{Filename: "test.cue", Line: 5, Column: 12},
												ClosePos: ast.Position{Filename: "test.cue", Line: 7, Column: 5},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			cmds := s["commands"].([]any)
			cmd := cmds[0].(map[string]any)
			require.Equal(t, float64(5), cmd["position"].(map[string]any)["line"])
			require.Equal(t, float64(12), cmd["open_position"].(map[string]any)["column"])
			require.Equal(t, float64(7), cmd["close_position"].(map[string]any)["line"])
		})

		t.Run("includes positions for event name/source/external and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Events: []*ast.Event{
											{
												Name:            "Evt",
												NamePos:         ast.Position{Filename: "test.cue", Line: 6, Column: 7},
												Source:          "external",
												SourcePos:       ast.Position{Filename: "test.cue", Line: 6, Column: 13},
												ExternalName:    "Provider",
												ExternalNamePos: ast.Position{Filename: "test.cue", Line: 6, Column: 23},
												OpenPos:         ast.Position{Filename: "test.cue", Line: 6, Column: 28},
												ClosePos:        ast.Position{Filename: "test.cue", Line: 8, Column: 5},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			events := s["events"].([]any)
			e := events[0].(map[string]any)

			require.Equal(t, float64(6), e["position"].(map[string]any)["line"])
			require.Equal(t, float64(13), e["source_position"].(map[string]any)["column"])
			require.Equal(t, float64(23), e["external_name_position"].(map[string]any)["column"])
			require.Equal(t, float64(28), e["open_position"].(map[string]any)["column"])
			require.Equal(t, float64(8), e["close_position"].(map[string]any)["line"])
		})

		t.Run("includes positions for field name/type/modifier", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{
												Name: "Cmd",
												Fields: []*ast.Field{
													{
														Name:     "id",
														NamePos:  ast.Position{Filename: "test.cue", Line: 7, Column: 9},
														Type:     "string",
														TypePos:  ast.Position{Filename: "test.cue", Line: 7, Column: 13},
														Modifier: "required",
														ModPos:   ast.Position{Filename: "test.cue", Line: 7, Column: 21},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			cmds := s["commands"].([]any)
			cmd := cmds[0].(map[string]any)
			fields := cmd["fields"].([]any)
			f := fields[0].(map[string]any)

			require.Equal(t, float64(7), f["position"].(map[string]any)["line"])
			require.Equal(t, float64(13), f["type_position"].(map[string]any)["column"])
			require.Equal(t, float64(21), f["modifier_position"].(map[string]any)["column"])
		})

		t.Run("includes positions for flow command and event", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Flows: []*ast.Flow{
											{
												CommandName: "MakeReservation",
												CommandPos:  ast.Position{Filename: "test.cue", Line: 9, Column: 11},
												EventName:   "ReservationMade",
												EventPos:    ast.Position{Filename: "test.cue", Line: 9, Column: 28},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			flows := s["flows"].([]any)
			f := flows[0].(map[string]any)
			require.Equal(t, float64(11), f["command_position"].(map[string]any)["column"])
			require.Equal(t, float64(28), f["event_position"].(map[string]any)["column"])
		})

		t.Run("includes positions for view name and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Views: []*ast.View{
											{
												Name:     "MyView",
												NamePos:  ast.Position{Filename: "test.cue", Line: 4, Column: 5},
												OpenPos:  ast.Position{Filename: "test.cue", Line: 4, Column: 13},
												ClosePos: ast.Position{Filename: "test.cue", Line: 6, Column: 3},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			views := s["views"].([]any)
			v := views[0].(map[string]any)
			require.Equal(t, float64(4), v["position"].(map[string]any)["line"])
			require.Equal(t, float64(6), v["close_position"].(map[string]any)["line"])
		})

		t.Run("includes positions for automation name/activation event/delay/reads/command/target and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Automations: []*ast.Automation{
											{
												Name:             "Auto",
												NamePos:          ast.Position{Filename: "test.cue", Line: 5, Column: 5},
												OnEvent:          "Evt",
												OnEventPos:       ast.Position{Filename: "test.cue", Line: 5, Column: 11},
												After:            "24h",
												AfterPos:         ast.Position{Filename: "test.cue", Line: 5, Column: 21},
												Reads:            "MyView",
												ReadsPos:         ast.Position{Filename: "test.cue", Line: 5, Column: 14},
												Command:          "DoIt",
												CommandPos:       ast.Position{Filename: "test.cue", Line: 5, Column: 16},
												TargetContext:    "Other",
												TargetContextPos: ast.Position{Filename: "test.cue", Line: 5, Column: 22},
												OpenPos:          ast.Position{Filename: "test.cue", Line: 5, Column: 28},
												ClosePos:         ast.Position{Filename: "test.cue", Line: 7, Column: 3},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			autos := s["automations"].([]any)
			a := autos[0].(map[string]any)
			require.Equal(t, float64(5), a["position"].(map[string]any)["line"])
			require.Equal(t, float64(11), a["on_event_position"].(map[string]any)["column"])
			require.Equal(t, "24h", a["after"])
			require.Equal(t, float64(21), a["after_position"].(map[string]any)["column"])
			require.Equal(t, "MyView", a["reads"])
			require.Equal(t, float64(14), a["reads_position"].(map[string]any)["column"])
			require.Equal(t, float64(16), a["command_position"].(map[string]any)["column"])
			require.Equal(t, float64(22), a["target_context_position"].(map[string]any)["column"])
			require.Equal(t, float64(7), a["close_position"].(map[string]any)["line"])
		})

		t.Run("includes the position of a scheduled automation's every entry", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Aggregates: []*ast.Aggregate{{
						Name: "Agg",
						Slices: []*ast.Slice{{
							Name: "S",
							Automations: []*ast.Automation{{
								Name:        "Auto",
								NamePos:     ast.Position{Filename: "test.emod", Line: 5, Column: 5},
								Schedule:    "0 9 * * *",
								SchedulePos: ast.Position{Filename: "test.emod", Line: 6, Column: 13},
								Command:     "DoIt",
								CommandPos:  ast.Position{Filename: "test.emod", Line: 7, Column: 16},
							}},
						}},
					}},
				}},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			autos := s["automations"].([]any)
			a := autos[0].(map[string]any)
			require.Equal(t, "0 9 * * *", a["every"])
			require.Equal(t, map[string]any{
				"filename": "test.emod",
				"line":     float64(6),
				"column":   float64(13),
			}, a["every_position"])
		})

		t.Run("includes positions for translation name/external/reads/command and braces with nested event", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Translations: []*ast.Translation{
											{
												Name:           "Import",
												NamePos:        ast.Position{Filename: "test.cue", Line: 6, Column: 5},
												ExternalSystem: "API",
												ExternalPos:    ast.Position{Filename: "test.cue", Line: 6, Column: 13},
												Reads:          "V",
												ReadsPos:       ast.Position{Filename: "test.cue", Line: 6, Column: 18},
												Command:        "Do",
												CommandPos:     ast.Position{Filename: "test.cue", Line: 6, Column: 21},
												OpenPos:        ast.Position{Filename: "test.cue", Line: 6, Column: 26},
												ClosePos:       ast.Position{Filename: "test.cue", Line: 9, Column: 3},
												Event: &ast.Event{
													Name:    "Done",
													NamePos: ast.Position{Filename: "test.cue", Line: 7, Column: 7},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			s := firstSliceOf(t, doc)
			trans := s["translations"].([]any)
			tl := trans[0].(map[string]any)
			require.Equal(t, float64(6), tl["position"].(map[string]any)["line"])
			require.Equal(t, float64(13), tl["external_position"].(map[string]any)["column"])
			require.Equal(t, float64(18), tl["reads_position"].(map[string]any)["column"])
			require.Equal(t, float64(21), tl["command_position"].(map[string]any)["column"])
			require.Equal(t, float64(26), tl["open_position"].(map[string]any)["column"])
			require.Equal(t, float64(9), tl["close_position"].(map[string]any)["line"])

			nestedEvent := tl["event"].(map[string]any)
			require.Equal(t, float64(7), nestedEvent["position"].(map[string]any)["line"])
		})

		t.Run("files an automation's schedule, its delay and the view it reads in the key order a translation files its entries in", func(t *testing.T) {
			at := func(column int) ast.Position {
				return ast.Position{Filename: "test.emod", Line: 5, Column: column}
			}
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Slices: []*ast.Slice{{
						Name: "S",
						// The parser rejects an automation stating both an activation
						// event and a schedule, but records both, so one object here
						// puts both keys into the single order read back below.
						Automations: []*ast.Automation{{
							Name: "Auto", NamePos: at(5),
							OnEvent: "Evt", OnEventPos: at(11),
							Schedule: "0 9 * * *", SchedulePos: at(13),
							After: "24h", AfterPos: at(20),
							Reads: "MyView", ReadsPos: at(14),
							Command: "DoIt", CommandPos: at(16),
						}},
						Translations: []*ast.Translation{{
							Name: "Import", NamePos: at(5),
							ExternalSystem: "API", ExternalPos: at(13),
							Reads: "MyView", ReadsPos: at(18),
							Command: "DoIt", CommandPos: at(21),
						}},
					}},
				}},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			keyOrder := emittedKeyOrder(t, raw)
			require.Equal(t, []string{
				"name", "position",
				"on_event_position", "every_position", "after_position", "reads_position", "command_position",
				"on_event", "every", "after", "reads", "command",
			}, keyOrder["Auto"])
			require.Equal(t, []string{
				"name", "position",
				"external_position", "reads_position", "command_position",
				"external_system", "reads", "command",
			}, keyOrder["Import"])
		})

		t.Run("includes position for comments", func(t *testing.T) {
			model := &ast.Model{
				Comments: []*ast.Comment{
					{Text: "# comment", Position: ast.Position{Filename: "test.cue", Line: 1, Column: 1}},
				},
				Name: "Test",
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			comments := doc["comments"].([]any)
			c := comments[0].(map[string]any)
			pos := c["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(1), pos["line"])
			require.Equal(t, float64(1), pos["column"])
		})

		t.Run("zero-value positions are omitted from output", func(t *testing.T) {
			model := &ast.Model{Name: "NoPos"}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			_, hasModelPos := doc["position"]
			require.False(t, hasModelPos, "zero-value position should be omitted")
		})

		t.Run("carries the description of every construct that accepts one", func(t *testing.T) {
			raw, err := export.ExportJSON(buildFullModel())
			require.NoError(t, err)

			var doc map[string]any
			require.NoError(t, json.Unmarshal(raw, &doc))

			require.Equal(t, map[string]any{
				"model":             "How the whole system earns its keep",
				"context":           "The language boundary the model lives inside",
				"aggregate":         "The thing decisions are made about",
				"slice":             "One decision and everything it needs",
				"screen":            "Where the decision starts",
				"command":           "The request the person makes",
				"event":             "The fact the decision leaves behind",
				"view":              "What the person reads before deciding",
				"automation":        "The decision nobody has to make by hand",
				"translation":       "How a partner's words become ours",
				"translation event": "The fact a partner reported",
			}, descriptionsByConstruct(t, doc))
		})

		t.Run("omits the description key entirely for a model that describes nothing", func(t *testing.T) {
			raw, err := export.ExportJSON(test.HotelReservationModel(t))
			require.NoError(t, err)

			var doc map[string]any
			require.NoError(t, json.Unmarshal(raw, &doc))

			require.Empty(t, descriptionsAnywhere(doc),
				"an undescribed model must not carry the key, not even empty-valued")
		})

		t.Run("keeps a description's exact text", func(t *testing.T) {
			raw, err := export.ExportJSON(awkwardlyDescribedModel())
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			require.NoError(t, json.Unmarshal(raw, &doc))

			event := firstSliceOf(t, doc)["events"].([]any)[0].(map[string]any)
			require.Equal(t, awkwardText, doc["description"])
			require.Equal(t, awkwardText, event["description"])
		})

		t.Run("keeps a field named after a keyword under the name it was declared with", func(t *testing.T) {
			raw, err := export.ExportJSON(test.KeywordFieldSearchCatalogModel(t))
			require.NoError(t, err)

			var doc map[string]any
			require.NoError(t, json.Unmarshal(raw, &doc))

			require.Equal(t, keywordFieldsByOwner, fieldsByOwner(doc))
		})

		t.Run("files every invariant under the scope that declared it, in declaration order", func(t *testing.T) {
			require.Equal(t, libraryLendingInvariants, invariantsByOwner(modelDocOf(t, test.InvariantLibraryLendingModel(t))))
		})

		t.Run("files a slice under the aggregate or the context that declares it, in declaration order", func(t *testing.T) {
			require.Equal(t, map[string][]string{
				"Loan":         {"Borrow Copy", "Return Copy", "Review Member Loans"},
				"Reading Room": {"Claim Desk", "Release Desk"},
			}, sliceNamesByOwner(modelDocOf(t, test.SpecLibraryLendingModel(t))))
		})

		t.Run("files every spec under the slice that states it, in declaration order", func(t *testing.T) {
			require.Equal(t, libraryLendingSpecs, specsByOwner(modelDocOf(t, test.SpecLibraryLendingModel(t))))
		})

		t.Run("files every payload under the reference that states it, in declaration order", func(t *testing.T) {
			require.Equal(t, payloadLibraryLendingSpecs, specsByOwner(modelDocOf(t, test.PayloadLibraryLendingModel(t))))
		})

		t.Run("the exported document names the same payloads the fixture's own transcription does", func(t *testing.T) {
			var stated []string
			for _, payload := range test.PayloadLibraryLendingPayloads {
				for _, value := range payload.Values {
					stated = append(stated, fmt.Sprintf("%s/%s/%s", payload.SpecName, payload.Reference, value.Field))
				}
			}

			exported := transcribedPayloadFieldsOf(
				specsByOwner(modelDocOf(t, test.PayloadLibraryLendingModel(t))),
				[]string{"Borrow Copy", "Return Copy", "Claim Desk", "Release Desk"})

			require.Equal(t, stated, exported)
		})

		t.Run("a number keeps its digits rather than the float64 they round to", func(t *testing.T) {
			tests := []struct {
				name    string
				literal string
				kind    ast.LiteralKind
				want    string
			}{
				{name: "a leading zero is trimmed, which JSON has no literal for", literal: "007", kind: ast.IntegerLiteral, want: "7"},
				{name: "a leading zero ahead of a fraction is trimmed", literal: "00.5", kind: ast.DecimalLiteral, want: "0.5"},
				{name: "a trailing zero survives", literal: "12.50", kind: ast.DecimalLiteral, want: "12.50"},
				{name: "an integer wider than an int64 keeps every digit", literal: "99999999999999999999", kind: ast.IntegerLiteral, want: "99999999999999999999"},
				{name: "a zero ahead of an exponent stays", literal: "0e5", kind: ast.IntegerLiteral, want: "0e5"},
				{name: "a leading zero ahead of an exponent is trimmed to one zero", literal: "00E-2", kind: ast.DecimalLiteral, want: "0E-2"},
			}

			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					raw, err := export.ExportJSON(modelStatingPayload(tc.literal, tc.kind))
					require.NoError(t, err)

					require.Contains(t, string(raw), `{"name":"shelfMark","value":`+tc.want+`}`)
					require.NoError(t, json.Unmarshal(raw, &map[string]any{}),
						"the document has to read back as JSON, which %q does not", tc.literal)
				})
			}
		})

		t.Run("the keys of a spec element are emitted in the order its siblings emit theirs", func(t *testing.T) {
			raw, err := export.ExportJSON(test.PayloadLibraryLendingModel(t))
			require.NoError(t, err)

			order := emittedKeyOrder(t, raw)

			// A slice emits its specs after its commands and events, and
			// emittedKeyOrder files an object under its own name, so the entry a
			// construct's name carries is the spec element that repeated it.
			require.Equal(t, []string{"name", "payload"}, order["BorrowCopy"],
				"a spec element opens with its name and then its children, like every other json document type")
			require.Equal(t, []string{"name", "value"}, order["catalogueNumber"],
				"a payload field opens with its name and then what it states")
			require.Equal(t, []string{"name", "position", "type_position", "modifier_position", "type", "modifier"}, order["returnedAt"],
				"the sibling whose key list makes the element's own order non-arbitrary")
		})

		t.Run("files every spec of the slice-pattern fixture under its slice with all four outcomes", func(t *testing.T) {
			require.Equal(t, slicePatternLibraryLendingSpecs, specsByOwner(modelDocOf(t, test.SlicePatternLibraryLendingModel(t))))
		})

		t.Run("one spec with no position is the object of its name, given, when and then, each payload value as its JSON type", func(t *testing.T) {
			spec := &ast.Spec{
				Name: "collects a reserved copy",
				Given: []*ast.SpecElement{{Name: "CopyReserved", Payload: []*ast.PayloadField{
					{Name: "reservationId", Value: "R-7", Kind: ast.StringLiteral},
				}}},
				When: &ast.SpecElement{Name: "BorrowCopy", Payload: []*ast.PayloadField{
					{Name: "position", Value: "2", Kind: ast.IntegerLiteral},
					{Name: "fee", Value: "12.50", Kind: ast.DecimalLiteral},
					{Name: "express", Value: "true", Kind: ast.BooleanLiteral},
				}},
				Then: &ast.ThenEvents{Events: []*ast.SpecElement{
					{Name: "CopyBorrowed"},
					{Name: "ReservationCollected", Payload: []*ast.PayloadField{{Name: "waived", Value: "false", Kind: ast.BooleanLiteral}}},
				}},
			}

			raw, err := export.ExportSpecJSON(spec)

			require.NoError(t, err)
			require.Equal(t, `{"name":"collects a reserved copy",`+
				`"given":[{"name":"CopyReserved","payload":[{"name":"reservationId","value":"R-7"}]}],`+
				`"when":{"name":"BorrowCopy","payload":[{"name":"position","value":2},{"name":"fee","value":12.50},{"name":"express","value":true}]},`+
				`"then":{"events":[{"name":"CopyBorrowed"},{"name":"ReservationCollected","payload":[{"name":"waived","value":false}]}]}}`, string(raw))
		})

		t.Run("one spec names its rejection, its view or its command under then", func(t *testing.T) {
			for _, tc := range []struct {
				name string
				then ast.ThenClause
				want string
			}{
				{name: "a rejection", then: &ast.ThenRejected{InvariantName: "OneLoanPerCopy"}, want: `{"rejected":"OneLoanPerCopy"}`},
				{name: "a view", then: &ast.ThenView{ViewName: "MemberLoansView"}, want: `{"view":"MemberLoansView"}`},
				{name: "a command", then: &ast.ThenCommand{CommandName: "RemindMember"}, want: `{"command":"RemindMember"}`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					raw, err := export.ExportSpecJSON(&ast.Spec{Name: "states one outcome", Then: tc.then})

					require.NoError(t, err)
					require.Equal(t, `{"name":"states one outcome","then":`+tc.want+`}`, string(raw))
				})
			}
		})

		t.Run("each spec of a parsed model is the object that the model document files under its slice, positions included", func(t *testing.T) {
			for name, model := range map[string]*ast.Model{
				"every slice pattern": test.SlicePatternLibraryLendingModel(t),
				"payloads":            test.PayloadLibraryLendingModel(t),
			} {
				t.Run(name, func(t *testing.T) {
					var filed []map[string]any
					for _, context := range objectsUnder(modelDocOf(t, model), "contexts") {
						for _, aggregate := range objectsUnder(context, "aggregates") {
							for _, slice := range objectsUnder(aggregate, "slices") {
								filed = append(filed, objectsUnder(slice, "specs")...)
							}
						}
						for _, slice := range objectsUnder(context, "slices") {
							filed = append(filed, objectsUnder(slice, "specs")...)
						}
					}

					var single []map[string]any
					for _, context := range model.Contexts {
						var slices []*ast.Slice
						for _, aggregate := range context.Aggregates {
							slices = append(slices, aggregate.Slices...)
						}
						for _, slice := range append(slices, context.Slices...) {
							for _, spec := range slice.Specs {
								raw, err := export.ExportSpecJSON(spec)
								require.NoError(t, err)
								var object map[string]any
								require.NoError(t, json.Unmarshal(raw, &object))
								single = append(single, object)
							}
						}
					}

					require.NotEmpty(t, filed)
					require.Contains(t, filed[0], "position")
					require.Equal(t, filed, single)
				})
			}
		})

		t.Run("one spec with a payload number that a JSON number cannot hold fails with an error that names the number", func(t *testing.T) {
			spec := &ast.Spec{
				Name: "seats a party",
				When: &ast.SpecElement{Name: "ClaimTable", Payload: []*ast.PayloadField{{Name: "guests", Value: "-007", Kind: ast.IntegerLiteral}}},
				Then: &ast.ThenRejected{InvariantName: "OnePartyPerTable"},
			}

			_, err := export.ExportSpecJSON(spec)

			require.ErrorContains(t, err, `"-007"`)
		})

		t.Run("includes positions for spec name/when/outcome and braces", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Aggregates: []*ast.Aggregate{{
						Name: "Agg",
						Slices: []*ast.Slice{{
							Name: "S",
							Specs: []*ast.Spec{
								{
									Name:    "refuses a copy already on loan",
									NamePos: ast.Position{Filename: "test.emod", Line: 6, Column: 7},
									OpenPos: ast.Position{Filename: "test.emod", Line: 6, Column: 41},
									When: &ast.SpecElement{
										Name:    "BorrowCopy",
										NamePos: ast.Position{Filename: "test.emod", Line: 7, Column: 14},
									},
									Then: &ast.ThenRejected{
										InvariantName: "OneCopyPerLoan",
										InvariantPos:  ast.Position{Filename: "test.emod", Line: 8, Column: 23},
									},
									ClosePos: ast.Position{Filename: "test.emod", Line: 9, Column: 7},
								},
								{
									Name:    "lists the loans a member holds",
									NamePos: ast.Position{Filename: "test.emod", Line: 11, Column: 7},
									OpenPos: ast.Position{Filename: "test.emod", Line: 11, Column: 42},
									Then: &ast.ThenView{
										ViewName: "MemberLoansView",
										ViewPos:  ast.Position{Filename: "test.emod", Line: 12, Column: 18},
									},
									ClosePos: ast.Position{Filename: "test.emod", Line: 13, Column: 7},
								},
								{
									Name:    "reminds a member when a copy becomes due",
									NamePos: ast.Position{Filename: "test.emod", Line: 15, Column: 7},
									OpenPos: ast.Position{Filename: "test.emod", Line: 15, Column: 55},
									When: &ast.SpecElement{
										Name:    "CopyBorrowed",
										NamePos: ast.Position{Filename: "test.emod", Line: 16, Column: 14},
									},
									Then: &ast.ThenCommand{
										CommandName: "RemindMember",
										CommandPos:  ast.Position{Filename: "test.emod", Line: 17, Column: 21},
									},
									ClosePos: ast.Position{Filename: "test.emod", Line: 18, Column: 7},
								},
							},
						}},
					}},
				}},
			}

			specs := firstSliceOf(t, modelDocOf(t, model))["specs"].([]any)
			require.Len(t, specs, 3)

			require.Equal(t, map[string]any{
				"name":           "refuses a copy already on loan",
				"position":       map[string]any{"filename": "test.emod", "line": float64(6), "column": float64(7)},
				"open_position":  map[string]any{"filename": "test.emod", "line": float64(6), "column": float64(41)},
				"when":           map[string]any{"name": "BorrowCopy"},
				"when_position":  map[string]any{"filename": "test.emod", "line": float64(7), "column": float64(14)},
				"close_position": map[string]any{"filename": "test.emod", "line": float64(9), "column": float64(7)},
				"then": map[string]any{
					"rejected":          "OneCopyPerLoan",
					"rejected_position": map[string]any{"filename": "test.emod", "line": float64(8), "column": float64(23)},
				},
			}, specs[0])
			require.Equal(t, map[string]any{
				"name":           "lists the loans a member holds",
				"position":       map[string]any{"filename": "test.emod", "line": float64(11), "column": float64(7)},
				"open_position":  map[string]any{"filename": "test.emod", "line": float64(11), "column": float64(42)},
				"close_position": map[string]any{"filename": "test.emod", "line": float64(13), "column": float64(7)},
				"then": map[string]any{
					"view":          "MemberLoansView",
					"view_position": map[string]any{"filename": "test.emod", "line": float64(12), "column": float64(18)},
				},
			}, specs[1])
			require.Equal(t, map[string]any{
				"name":           "reminds a member when a copy becomes due",
				"position":       map[string]any{"filename": "test.emod", "line": float64(15), "column": float64(7)},
				"open_position":  map[string]any{"filename": "test.emod", "line": float64(15), "column": float64(55)},
				"when":           map[string]any{"name": "CopyBorrowed"},
				"when_position":  map[string]any{"filename": "test.emod", "line": float64(16), "column": float64(14)},
				"close_position": map[string]any{"filename": "test.emod", "line": float64(18), "column": float64(7)},
				"then": map[string]any{
					"command":          "RemindMember",
					"command_position": map[string]any{"filename": "test.emod", "line": float64(17), "column": float64(21)},
				},
			}, specs[2])
		})

		t.Run("files the outcome object's value and position keys like its siblings", func(t *testing.T) {
			t.Run("view outcome places position ahead of value", func(t *testing.T) {
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Slices: []*ast.Slice{{
							Name: "S",
							Specs: []*ast.Spec{{
								Name: "lists a view",
								Then: &ast.ThenView{
									ViewName: "MyView",
									ViewPos:  ast.Position{Filename: "test.emod", Line: 2, Column: 5},
								},
							}},
						}},
					}},
				}

				raw, err := export.ExportJSON(model)
				require.NoError(t, err)

				keyOrder := emittedKeyOrder(t, raw)
				require.Equal(t, []string{"view_position", "view"}, keyOrder["then"])
			})

			t.Run("command outcome places position ahead of value", func(t *testing.T) {
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Slices: []*ast.Slice{{
							Name: "S",
							Specs: []*ast.Spec{{
								Name: "issues a command",
								Then: &ast.ThenCommand{
									CommandName: "DoIt",
									CommandPos:  ast.Position{Filename: "test.emod", Line: 2, Column: 5},
								},
							}},
						}},
					}},
				}

				raw, err := export.ExportJSON(model)
				require.NoError(t, err)

				keyOrder := emittedKeyOrder(t, raw)
				require.Equal(t, []string{"command_position", "command"}, keyOrder["then"])
			})
		})

		t.Run("rejects a spec outcome re-keyed with Go-field spelling", func(t *testing.T) {
			cueBin := lookupCue(t)
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Slices: []*ast.Slice{{
						Name:     "S",
						Views:    []*ast.View{{Name: "MyView"}},
						Commands: []*ast.Command{{Name: "DoIt"}},
						Specs: []*ast.Spec{
							{
								Name: "reads a view",
								Then: &ast.ThenView{
									ViewName: "MyView",
									ViewPos:  ast.Position{Filename: "test.emod", Line: 3, Column: 5},
								},
							},
							{
								Name: "issues a command",
								Then: &ast.ThenCommand{
									CommandName: "DoIt",
									CommandPos:  ast.Position{Filename: "test.emod", Line: 4, Column: 5},
								},
							},
						},
					}},
				}},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			rekeyed := strings.ReplaceAll(string(raw), `"view":`, `"viewName":`)
			rekeyed = strings.ReplaceAll(rekeyed, `"view_position":`, `"viewNamePosition":`)
			rekeyed = strings.ReplaceAll(rekeyed, `"command":`, `"commandName":`)
			rekeyed = strings.ReplaceAll(rekeyed, `"command_position":`, `"commandNamePosition":`)

			dir := t.TempDir()
			schemaPath := filepath.Join(dir, "schema.cue")
			schemaData, err := os.ReadFile("../cue/schema.cue")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(schemaPath, schemaData, 0o644))

			modelPath := filepath.Join(dir, "model.json")
			require.NoError(t, os.WriteFile(modelPath, []byte(rekeyed), 0o644))

			output, err := exec.Command(cueBin, "vet", "-d", "#Model", schemaPath, modelPath).CombinedOutput()
			require.Error(t, err, "schema accepted a spec outcome keyed with Go-field spelling")
			require.Contains(t, string(output), "viewName")
			require.Contains(t, string(output), "commandName")
		})

		t.Run("rejection edges", func(t *testing.T) {
			t.Run("files a rejection object's keys where the flow object beside it files its own", func(t *testing.T) {
				raw, err := export.ExportJSON(test.RejectionLibraryLendingModel(t))
				require.NoError(t, err)

				keyOrder := emittedKeyOrder(t, raw)

				// The flow's own list comes from this same subtest, so the
				// expectation is a sibling rather than an arbitrary literal.
				require.Equal(t,
					[]string{"command_name", "command_position", "event_name", "event_position"},
					keyOrder["flows"])
				require.Equal(t,
					[]string{"command_name", "command_position", "invariant_name", "invariant_position"},
					keyOrder["rejections"])
			})

			t.Run("wires each position key to its own AST position", func(t *testing.T) {
				raw, err := export.ExportJSON(test.RejectionLibraryLendingModel(t))
				require.NoError(t, err)

				var doc map[string]any
				require.NoError(t, json.Unmarshal(raw, &doc))

				var rejection map[string]any
				for _, slice := range exportedSlices(doc) {
					for _, entry := range objectsUnder(slice, "rejections") {
						if entry["invariant_name"] == "OneReaderPerDesk" {
							rejection = entry
						}
					}
				}
				require.NotNil(t, rejection)

				commandPos := rejection["command_position"].(map[string]any)
				invariantPos := rejection["invariant_position"].(map[string]any)

				// The two names sit on one line at different columns, so swapping
				// the two keys' values fails here and nowhere else.
				require.Equal(t, commandPos["line"], invariantPos["line"])
				require.Less(t, commandPos["column"].(float64), invariantPos["column"].(float64),
					"the command is written before the invariant on a rejection entry's line")
			})

			t.Run("a rejection-stating model's export conforms to the embedded schema", func(t *testing.T) {
				// Without this, #Rejection and #Slice.rejections? are vetted by
				// nothing positive: cue vet only constrains keys a document has,
				// so a wrong key name in the shipped schema passes every other
				// leaf here.
				requireConformsToSchema(t, lookupCue(t), test.RejectionLibraryLendingModel(t))
			})

			t.Run("both formats carry every edge the fixture states, under both slice homes", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := test.RejectionLibraryLendingModel(t)

				requireBothFormatsAgree(t, cueBin, model)

				for name, doc := range exportedDocs(t, cueBin, model) {
					require.Equal(t, rejectionsBySlice, rejectionEdgesIn(doc), "in the %s export", name)
				}
			})

			t.Run("a document keyed with the Go field spelling is refused by the schema", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := test.RejectionLibraryLendingModel(t)

				// The CUE export is the document that conforms; ExportJSON's
				// output carries *_position keys the closed #Model rejects on
				// its own, so re-keying that would fail for the wrong reason and
				// the assertion below could not tell the two apart.
				cueOutput, err := export.ExportCUE(model)
				require.NoError(t, err)
				conforming := string(cueExportJSON(t, cueBin, cueOutput))

				vet := func(document string) (string, error) {
					dir := t.TempDir()
					schemaPath := filepath.Join(dir, "schema.cue")
					schemaData, readErr := os.ReadFile("../cue/schema.cue")
					require.NoError(t, readErr)
					require.NoError(t, os.WriteFile(schemaPath, schemaData, 0o644))
					modelPath := filepath.Join(dir, "model.json")
					require.NoError(t, os.WriteFile(modelPath, []byte(document), 0o644))

					out, vetErr := exec.Command(cueBin, "vet", "-d", "#Model", schemaPath, modelPath).CombinedOutput()
					return string(out), vetErr
				}

				_, err = vet(conforming)
				require.NoError(t, err, "the unmodified document must pass, or the refusal below says nothing")

				rekeyed := strings.ReplaceAll(conforming, `"invariant_name"`, `"invariantName"`)
				require.NotEqual(t, conforming, rekeyed, "the re-keying has to change something")

				output, err := vet(rekeyed)
				require.Error(t, err, "schema accepted a rejection keyed with Go-field spelling")
				require.Contains(t, output, "invariantName")
			})

			t.Run("a model stating no rejection edge exports no rejections key in either format", func(t *testing.T) {
				cueBin := lookupCue(t)
				stated := test.RejectionLibraryLendingModel(t)
				unstated := test.WithoutRejections(stated)

				require.Equal(t, test.RejectionLibraryLendingRejections, test.DeclaredRejections(stated))
				require.Empty(t, test.DeclaredRejections(unstated),
					"the twin has to lose the edges of both slice homes, or the comparison below is answered by whichever home it kept")

				for name, doc := range exportedDocs(t, cueBin, unstated) {
					require.Empty(t, rejectionEdgesIn(doc), "in the %s export", name)
					require.Empty(t, keysNamed(doc, "rejections"), "in the %s export", name)
				}
			})

			t.Run("the diagram document still carries no rejection key", func(t *testing.T) {
				stated := test.RejectionLibraryLendingModel(t)
				invariants := []string{"OneCopyPerLoan", "OneReaderPerDesk"}

				// The searches have to find the feature where it does belong,
				// or finding none in the diagram document says nothing. A raw
				// text search cannot ask this: the fixture's filename is
				// rejections.emod, so it matches every position object.
				modelDoc := modelDocOf(t, stated)
				require.NotEmpty(t, keysNamed(modelDoc, "rejections"))
				require.NotEmpty(t, keysNamed(modelDoc, "invariant_name"))
				require.ElementsMatch(t, invariants, textAnywhere(modelDoc, invariants))

				diagramDoc := diagramDocOf(t, stated)
				require.Empty(t, keysNamed(diagramDoc, "rejections"))
				require.Empty(t, keysNamed(diagramDoc, "invariant_name"))
				require.Empty(t, textAnywhere(diagramDoc, invariants),
					"an invariant is not a diagram-JSON node")
			})
		})

		t.Run("screens and shows blocks", func(t *testing.T) {
			at := func(line, column int) ast.Position {
				return ast.Position{Filename: "shop.emod", Line: line, Column: column}
			}
			position := func(line, column int) map[string]any {
				return map[string]any{"filename": "shop.emod", "line": float64(line), "column": float64(column)}
			}
			// shopModel declares a screen that a slice shows, a screen that no
			// slice shows, and beside the shows block the command and the
			// automation whose documents the new ones file their keys like.
			shopModel := func() *ast.Model {
				return &ast.Model{
					Name:     "Shop",
					NamePos:  at(1, 7),
					Comments: []*ast.Comment{{Text: "# Shop"}},
					Screens: []*ast.Screen{
						{
							Comments:    []*ast.Comment{{Text: "# Where a shopper pays"}},
							Name:        "CheckoutPage",
							NamePos:     at(4, 8),
							Description: "The page a shopper pays on",
							OpenPos:     at(4, 23),
							ClosePos:    at(6, 1),
						},
						{Name: "CartDrawer", NamePos: at(8, 8), OpenPos: at(8, 21), ClosePos: at(9, 1)},
					},
					Contexts: []*ast.Context{{
						Name: "Shop",
						Slices: []*ast.Slice{{
							Comments: []*ast.Comment{{Text: "# Discounts"}},
							Name:     "Apply Discount",
							NamePos:  at(12, 9),
							OpenPos:  at(12, 26),
							ClosePos: at(30, 3),
							Appearances: []*ast.Appearance{{
								Comments:    []*ast.Comment{{Text: "# The shopper enters a code"}},
								Screen:      "CheckoutPage",
								ScreenPos:   at(14, 17),
								Reads:       []string{"CartView", "DiscountView"},
								ReadsPos:    []ast.Position{at(15, 18), at(15, 28)},
								Commands:    []string{"ApplyDiscount", "ClearCart"},
								CommandsPos: []ast.Position{at(16, 18), at(16, 33)},
								OpenPos:     at(13, 11),
								ClosePos:    at(17, 5),
							}},
							Commands: []*ast.Command{{
								Comments:    []*ast.Comment{{Text: "# The code a shopper types"}},
								Name:        "ApplyDiscount",
								NamePos:     at(19, 13),
								Description: "Take a code off the total",
								OpenPos:     at(19, 29),
								ClosePos:    at(20, 5),
							}},
							Automations: []*ast.Automation{{
								Comments:    []*ast.Comment{{Text: "# Codes expire"}},
								Name:        "ExpireCodes",
								NamePos:     at(22, 16),
								Description: "Drop a code past its date",
								OnEvent:     "DiscountApplied",
								OnEventPos:  at(23, 17),
								Reads:       "DiscountView",
								ReadsPos:    at(24, 17),
								Command:     "ClearCart",
								CommandPos:  at(25, 17),
								OpenPos:     at(22, 30),
								ClosePos:    at(26, 5),
							}},
						}},
					}},
				}
			}

			t.Run("files the screens after the comments and before the contexts, the shows list first in each slice, and the keys of each like a sibling", func(t *testing.T) {
				raw, err := export.ExportJSON(shopModel())
				require.NoError(t, err)

				keyOrder := emittedKeyOrder(t, raw)

				require.Equal(t, map[string][]string{
					"model":      {"name", "position", "comments", "screens", "contexts"},
					"slice":      {"name", "position", "open_position", "close_position", "comments", "shows", "commands", "automations"},
					"screen":     {"name", "description", "position", "open_position", "close_position", "comments"},
					"command":    {"name", "description", "position", "open_position", "close_position", "comments"},
					"shows":      {"screen", "screen_position", "reads_position", "command_position", "open_position", "close_position", "comments", "reads", "command"},
					"automation": {"name", "description", "position", "on_event_position", "reads_position", "command_position", "open_position", "close_position", "comments", "on_event", "reads", "command"},
				}, map[string][]string{
					"model":      keyOrder["Shop"],
					"slice":      keyOrder["Apply Discount"],
					"screen":     keyOrder["CheckoutPage"],
					"command":    keyOrder["ApplyDiscount"],
					"shows":      keyOrder["shows"],
					"automation": keyOrder["ExpireCodes"],
				})
			})

			t.Run("gives each screen in declaration order, also one that no slice shows, and each position key the position of its own entry", func(t *testing.T) {
				doc := modelDocOf(t, shopModel())

				require.Equal(t, []any{
					map[string]any{
						"name":           "CheckoutPage",
						"description":    "The page a shopper pays on",
						"position":       position(4, 8),
						"open_position":  position(4, 23),
						"close_position": position(6, 1),
						"comments":       []any{map[string]any{"text": "# Where a shopper pays"}},
					},
					map[string]any{
						"name":           "CartDrawer",
						"position":       position(8, 8),
						"open_position":  position(8, 21),
						"close_position": position(9, 1),
					},
				}, doc["screens"])
				require.Equal(t, []any{
					map[string]any{
						"screen":           "CheckoutPage",
						"screen_position":  position(14, 17),
						"reads_position":   []any{position(15, 18), position(15, 28)},
						"command_position": []any{position(16, 18), position(16, 33)},
						"open_position":    position(13, 11),
						"close_position":   position(17, 5),
						"comments":         []any{map[string]any{"text": "# The shopper enters a code"}},
						"reads":            []any{"CartView", "DiscountView"},
						"command":          []any{"ApplyDiscount", "ClearCart"},
					},
				}, exportedSlices(doc)[0]["shows"])
			})

			t.Run("gives the reads and the command of a shows block as lists, also for one entry", func(t *testing.T) {
				doc := modelDocOf(t, test.ScreenLibraryLendingModel(t))
				shows := objectsUnder(exportedSlices(doc)[0], "shows")

				require.Equal(t, []map[string]any{{"reads": []any{"MemberLoansView"}, "command": []any{"BorrowCopy"}}},
					[]map[string]any{{"reads": shows[0]["reads"], "command": shows[0]["command"]}})
			})

			t.Run("gives the screens of the shared screen fixture in declaration order", func(t *testing.T) {
				doc := modelDocOf(t, test.ScreenLibraryLendingModel(t))

				require.Equal(t, []any{
					map[string]any{
						"name":        "LendingDesk",
						"description": "The terminal a librarian lends and takes back copies at",
						"comments":    []any{map[string]any{"text": "# The terminal a librarian lends and takes back copies at"}},
					},
					map[string]any{"name": "OverdueReport"},
					map[string]any{"name": "DeskKiosk"},
				}, withoutPositions(doc["screens"]))
			})

			t.Run("gives the image of a screen after the keys that every block shares, its position after the position of the name, and no key for a screen with no image", func(t *testing.T) {
				raw, err := export.ExportJSON(test.ScreenImageLibraryLendingModel(t))
				require.NoError(t, err)
				var doc map[string]any
				require.NoError(t, json.Unmarshal(raw, &doc))
				screens := objectsUnder(doc, "screens")
				imagePosition := func(line, column int) map[string]any {
					return map[string]any{"filename": "screen-images.emod", "line": float64(line), "column": float64(column)}
				}

				keyOrder := emittedKeyOrder(t, raw)
				require.Equal(t, []string{
					"name", "description", "position", "image_position",
					"open_position", "close_position", "comments",
					"image",
				}, keyOrder["LendingDesk"])
				require.Equal(t, []string{"name", "position", "open_position", "close_position"}, keyOrder["OverdueReport"])
				require.Equal(t, []map[string]any{
					{"image": "./wireframes/lending-desk.png", "image_position": imagePosition(10, 17)},
					{"image": nil, "image_position": nil},
					{"image": "../mockups/desk-kiosk.png", "image_position": imagePosition(17, 11)},
				}, []map[string]any{
					{"image": screens[0]["image"], "image_position": screens[0]["image_position"]},
					{"image": screens[1]["image"], "image_position": screens[1]["image_position"]},
					{"image": screens[2]["image"], "image_position": screens[2]["image_position"]},
				})
			})

			t.Run("writes the image of a screen into the CUE export after its description", func(t *testing.T) {
				cue, err := export.ExportCUE(test.ScreenImageLibraryLendingModel(t))
				require.NoError(t, err)

				require.Regexp(t, `description: "The terminal a librarian lends and takes back copies at"\n\s*image: +"\./wireframes/lending-desk\.png"\n`, string(cue))
				require.Regexp(t, `name: +"DeskKiosk"\n\s*image: +"\.\./mockups/desk-kiosk\.png"\n`, string(cue))
			})

			t.Run("a model that declares no screen and no shows block writes neither key", func(t *testing.T) {
				raw, err := export.ExportJSON(&ast.Model{
					Name:     "Shop",
					Contexts: []*ast.Context{{Name: "Shop", Slices: []*ast.Slice{{Name: "Pay", Commands: []*ast.Command{{Name: "Pay"}}}}}},
				})
				require.NoError(t, err)

				require.NotContains(t, string(raw), `"screens"`)
				require.NotContains(t, string(raw), `"shows"`)
			})
		})
	})

	t.Run("model json with diagnostics", func(t *testing.T) {
		t.Run("empty diagnostics produces diagnostics: []", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			raw, err := export.ExportJSONDiagnostics(model, nil)
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok, "diagnostics should be present")
			require.Empty(t, diags, "nil diagnostics should produce empty array")

			modelVal, ok := doc["model"].(map[string]any)
			require.True(t, ok, "model should be present")
			require.Equal(t, "Test", modelVal["name"])
		})

		t.Run("empty diagnostics slice produces diagnostics: []", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			raw, err := export.ExportJSONDiagnostics(model, []*diagnostic.Entry{})
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok)
			require.Empty(t, diags)
		})

		t.Run("single warning diagnostic with rule name", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     10,
					Column:   5,
					Message:  "unused view",
					Severity: diagnostic.Warning,
					RuleName: "unused-view",
				},
			}

			raw, err := export.ExportJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			d := doc["diagnostics"].([]any)[0].(map[string]any)
			require.Equal(t, "test.cue", d["file"])
			require.Equal(t, float64(10), d["line"])
			require.Equal(t, float64(5), d["column"])
			require.Equal(t, "unused view", d["message"])
			require.Equal(t, "warning", d["severity"])
			require.Equal(t, "unused-view", d["rule_name"])
		})

		t.Run("multiple diagnostics with different severities", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     5,
					Column:   1,
					Message:  "syntax error",
					Severity: diagnostic.Error,
				},
				{
					Filename: "test.cue",
					Line:     10,
					Column:   3,
					Message:  "unused field",
					Severity: diagnostic.Warning,
					RuleName: "unused-field",
				},
			}

			raw, err := export.ExportJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diagList := doc["diagnostics"].([]any)
			require.Len(t, diagList, 2)

			d0 := diagList[0].(map[string]any)
			require.Equal(t, "syntax error", d0["message"])
			require.Equal(t, "error", d0["severity"])
			_, hasRule0 := d0["rule_name"]
			require.False(t, hasRule0, "diagnostic without rule_name should omit the field")

			d1 := diagList[1].(map[string]any)
			require.Equal(t, "unused field", d1["message"])
			require.Equal(t, "warning", d1["severity"])
			require.Equal(t, "unused-field", d1["rule_name"])
		})

		t.Run("nil model produces model: null", func(t *testing.T) {
			raw, err := export.ExportJSONDiagnostics(nil, nil)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok)
			require.Empty(t, diags)

			require.Nil(t, doc["model"], "nil model should produce null")
		})

		t.Run("full valid model produces diagnostics: [] with complete model", func(t *testing.T) {
			model := &ast.Model{
				Name: "Full",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{Name: "Agg"},
						},
					},
				},
			}

			raw, err := export.ExportJSONDiagnostics(model, nil)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok)
			require.Empty(t, diags)

			modelVal, ok := doc["model"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, "Full", modelVal["name"])
			require.NotContains(t, modelVal, "actors")
			require.Len(t, modelVal["contexts"], 1)

			// Verify ExportJSON is unchanged — bare model JSON is still valid
			bareRaw, err := export.ExportJSON(model)
			require.NoError(t, err)
			var bareDoc map[string]any
			err = json.Unmarshal(bareRaw, &bareDoc)
			require.NoError(t, err)
			require.Equal(t, "Full", bareDoc["name"])
			_, hasDiags := bareDoc["diagnostics"]
			require.False(t, hasDiags, "ExportJSON should not include diagnostics")
		})

		t.Run("diagnostic without rule_name omits rule_name field", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     1,
					Column:   1,
					Message:  "error message",
					Severity: diagnostic.Error,
				},
			}

			raw, err := export.ExportJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			d := doc["diagnostics"].([]any)[0].(map[string]any)
			require.Equal(t, "error message", d["message"])
			require.Equal(t, "error", d["severity"])
			_, hasRule := d["rule_name"]
			require.False(t, hasRule, "empty rule_name should be omitted")
		})
	})

	t.Run("diagram json", func(t *testing.T) {
		t.Run("minimal model produces valid JSON with empty arrays", func(t *testing.T) {
			model := &ast.Model{Name: "TestModel"}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)
			require.Equal(t, "TestModel", doc["model_name"])

			nodes, ok := doc["nodes"].([]any)
			require.True(t, ok)
			require.Empty(t, nodes)

			edges, ok := doc["edges"].([]any)
			require.True(t, ok)
			require.Empty(t, edges)
		})

		t.Run("full model with all node types produces correct nodes", func(t *testing.T) {
			model := &ast.Model{
				Name: "Full",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:        "S",
										Appearances: []*ast.Appearance{{Screen: "Form", Reads: []string{"V"}}},
										Commands: []*ast.Command{
											{Name: "Cmd"},
										},
										Events: []*ast.Event{
											{Name: "Evt"},
										},
										Views: []*ast.View{
											{Name: "MyView", Subscribes: []string{"Evt"}},
										},
										Automations: []*ast.Automation{
											{Name: "Auto", OnEvent: "Evt", Command: "DoIt"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			require.Len(t, nodes, 8)

			types := make([]string, 0, len(nodes))
			for _, n := range nodes {
				types = append(types, n.(map[string]any)["type"].(string))
			}
			require.Equal(t, []string{"context", "aggregate", "slice", "command", "event", "shows", "view", "automation"}, types)
		})

		t.Run("parentId chains are correct for hierarchical nodes", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{Name: "Cmd"},
										},
										Events: []*ast.Event{
											{Name: "Evt"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)

			contextNode := nodes[0].(map[string]any)
			require.Equal(t, "context", contextNode["type"])
			require.Nil(t, contextNode["parentId"])

			// aggregate-1 should reference context-1
			aggregate := nodes[1].(map[string]any)
			require.Equal(t, "aggregate", aggregate["type"])
			require.Equal(t, "context-1", aggregate["parentId"])

			// slice-1 should reference aggregate-1
			sliceNode := nodes[2].(map[string]any)
			require.Equal(t, "slice", sliceNode["type"])
			require.Equal(t, "aggregate-1", sliceNode["parentId"])

			// command-1 should reference slice-1
			command := nodes[3].(map[string]any)
			require.Equal(t, "command", command["type"])
			require.Equal(t, "slice-1", command["parentId"])

			// event-1 should reference slice-1
			event := nodes[4].(map[string]any)
			require.Equal(t, "event", event["type"])
			require.Equal(t, "slice-1", event["parentId"])
		})

		t.Run("a shows node gives the views it reads as a list, and an automation and a translation node give one name", func(t *testing.T) {
			model := &ast.Model{
				Name: "Shop",
				Contexts: []*ast.Context{{
					Name: "Shop",
					Slices: []*ast.Slice{{
						Name:        "Apply Discount",
						Appearances: []*ast.Appearance{{Screen: "CheckoutPage", Reads: []string{"CartView", "DiscountView"}}},
						Automations: []*ast.Automation{{Name: "ExpireDiscount", Reads: "DiscountView"}},
						Translations: []*ast.Translation{
							{Name: "PartnerCart", ExternalSystem: "Partner", Reads: "CartView"},
							{Name: "PartnerOffer", ExternalSystem: "Partner", Reads: "DiscountView"},
						},
					}},
				}},
			}

			doc := diagramDocOf(t, model)

			readsByLabel := make(map[string]any)
			for _, node := range objectsUnder(doc, "nodes") {
				if reads, states := node["reads"]; states {
					readsByLabel[node["label"].(string)] = reads
				}
			}
			require.Equal(t, map[string]any{
				"CheckoutPage":   []any{"CartView", "DiscountView"},
				"ExpireDiscount": "DiscountView",
				"PartnerCart":    "CartView",
				"PartnerOffer":   "DiscountView",
			}, readsByLabel)
		})

		t.Run("gives a screen node its image, and each shows node the image of its screen", func(t *testing.T) {
			doc := diagramDocOf(t, test.ScreenImageLibraryLendingModel(t))

			type labelled struct {
				Label string
				Image any
			}
			nodesOf := func(typ string) []labelled {
				var nodes []labelled
				for _, node := range objectsUnder(doc, "nodes") {
					if node["type"] == typ {
						nodes = append(nodes, labelled{node["label"].(string), node["image"]})
					}
				}
				return nodes
			}

			require.Equal(t, []labelled{
				{"LendingDesk", "./wireframes/lending-desk.png"},
				{"OverdueReport", nil},
				{"DeskKiosk", "../mockups/desk-kiosk.png"},
			}, nodesOf("screen"))
			require.Equal(t, []labelled{
				{"LendingDesk", "./wireframes/lending-desk.png"},
				{"LendingDesk", "./wireframes/lending-desk.png"},
				{"OverdueReport", nil},
				{"DeskKiosk", "../mockups/desk-kiosk.png"},
				{"DeskKiosk", "../mockups/desk-kiosk.png"},
			}, nodesOf("shows"))
		})

		t.Run("the document of a model with no image carries no image key", func(t *testing.T) {
			plain := test.WithoutScreenImages(test.ScreenImageLibraryLendingModel(t))
			require.Empty(t, test.DeclaredScreenImages(plain))

			doc := diagramDocOf(t, plain)

			require.Empty(t, textAnywhere(doc, test.ScreenImageLibraryLendingImages))
			for _, node := range objectsUnder(doc, "nodes") {
				require.NotContains(t, node, "image", "node %s", node["id"])
			}
		})

		t.Run("a shows node that reads no view states no reads", func(t *testing.T) {
			model := &ast.Model{
				Name: "Shop",
				Contexts: []*ast.Context{{
					Name: "Shop",
					Slices: []*ast.Slice{
						{Name: "Browse", Appearances: []*ast.Appearance{{Screen: "FrontPage"}}},
						{Name: "Apply Discount", Appearances: []*ast.Appearance{{Screen: "CheckoutPage", Reads: []string{"CartView"}}}},
					},
				}},
			}

			doc := diagramDocOf(t, model)

			statesReads := make(map[string]bool)
			for _, node := range objectsUnder(doc, "nodes") {
				if node["type"] == "shows" {
					_, states := node["reads"]
					statesReads[node["label"].(string)] = states
				}
			}
			require.Equal(t, map[string]bool{"FrontPage": false, "CheckoutPage": true}, statesReads)
		})

		t.Run("each shows node carries the description of the screen it shows, and a screen with no description gives none", func(t *testing.T) {
			model := &ast.Model{
				Name: "Shop",
				Screens: []*ast.Screen{
					{Name: "CheckoutPage", Description: "Where a guest pays for the cart"},
					{Name: "FrontPage"},
				},
				Contexts: []*ast.Context{{
					Name: "Shop",
					Slices: []*ast.Slice{
						{Name: "Browse", Appearances: []*ast.Appearance{{Screen: "FrontPage"}}},
						{Name: "Apply Discount", Appearances: []*ast.Appearance{{Screen: "CheckoutPage"}}},
						{Name: "Place Order", Appearances: []*ast.Appearance{{Screen: "CheckoutPage"}}},
					},
				}},
			}

			doc := diagramDocOf(t, model)

			var described []string
			for _, node := range objectsUnder(doc, "nodes") {
				if node["type"] == "shows" {
					description, _ := node["description"].(string)
					described = append(described, node["label"].(string)+": "+description)
				}
			}
			require.Equal(t, []string{
				"FrontPage: ",
				"CheckoutPage: Where a guest pays for the cart",
				"CheckoutPage: Where a guest pays for the cart",
			}, described)
		})

		t.Run("screens and shows blocks", func(t *testing.T) {
			// edgesAtShows names each edge that starts or ends at a shows node by
			// the type, the label and the slice of each end.
			edgesAtShows := func(doc map[string]any) []string {
				nodes := make(map[string]map[string]any)
				for _, node := range objectsUnder(doc, "nodes") {
					nodes[node["id"].(string)] = node
				}
				end := func(node map[string]any) string {
					return fmt.Sprintf("%s %s in %s", node["type"], node["label"], nodes[node["parentId"].(string)]["label"])
				}
				var edges []string
				for _, edge := range objectsUnder(doc, "edges") {
					source, target := nodes[edge["source"].(string)], nodes[edge["target"].(string)]
					if source["type"] == "shows" || target["type"] == "shows" {
						edges = append(edges, fmt.Sprintf("%s: %s -> %s", edge["type"], end(source), end(target)))
					}
				}
				return edges
			}

			t.Run("gives each screen declaration a node with no parent, in declaration order, before the first context", func(t *testing.T) {
				model := test.ScreenLibraryLendingModel(t)
				nodes := objectsUnder(diagramDocOf(t, model), "nodes")
				positionOf := func(pos ast.Position) map[string]any {
					return map[string]any{"filename": pos.Filename, "line": float64(pos.Line), "column": float64(pos.Column)}
				}

				require.Equal(t, []map[string]any{
					{
						"id": "screen-1", "type": "screen", "label": "LendingDesk", "parentId": nil,
						"description": "The terminal a librarian lends and takes back copies at",
						"position":    positionOf(model.Screens[0].NamePos),
						"comments": []any{map[string]any{
							"text":     "# The terminal a librarian lends and takes back copies at",
							"position": positionOf(model.Screens[0].Comments[0].Position),
						}},
					},
					{"id": "screen-2", "type": "screen", "label": "OverdueReport", "parentId": nil, "position": positionOf(model.Screens[1].NamePos)},
					{"id": "screen-3", "type": "screen", "label": "DeskKiosk", "parentId": nil, "position": positionOf(model.Screens[2].NamePos)},
				}, nodes[:3])
				require.Equal(t, "context", nodes[3]["type"])
			})

			t.Run("gives each shows block a node in its slice, labelled with its screen, with its reads and its command as lists and no screen key", func(t *testing.T) {
				doc := diagramDocOf(t, test.ScreenLibraryLendingModel(t))
				nodes := make(map[string]map[string]any)
				for _, node := range objectsUnder(doc, "nodes") {
					nodes[node["id"].(string)] = node
				}

				var shows []map[string]any
				for _, node := range objectsUnder(doc, "nodes") {
					if node["type"] == "shows" {
						_, keyed := node["screen"]
						shows = append(shows, map[string]any{
							"label": node["label"], "slice": nodes[node["parentId"].(string)]["label"],
							"reads": node["reads"], "command": node["command"], "screen key": keyed,
						})
					}
				}

				require.Equal(t, []map[string]any{
					{"label": "LendingDesk", "slice": "Borrow Copy", "reads": []any{"MemberLoansView"}, "command": []any{"BorrowCopy"}, "screen key": false},
					{"label": "LendingDesk", "slice": "Return Copy", "reads": nil, "command": []any{"ReturnCopy", "RenewLoan"}, "screen key": false},
					{"label": "OverdueReport", "slice": "Chase Overdue Copy", "reads": []any{"MemberLoansView", "DeskOccupancyView"}, "command": []any{"RecallCopy"}, "screen key": false},
					{"label": "DeskKiosk", "slice": "Chase Overdue Copy", "reads": []any{"DeskOccupancyView"}, "command": nil, "screen key": false},
					{"label": "DeskKiosk", "slice": "Claim Desk", "reads": []any{"DeskOccupancyView"}, "command": []any{"ClaimDesk"}, "screen key": false},
				}, shows)
			})

			t.Run("gives a shows node the position of its screen entry and its comments", func(t *testing.T) {
				doc := diagramDocOf(t, &ast.Model{
					Name: "Shop",
					Contexts: []*ast.Context{{
						Name: "Shop",
						Slices: []*ast.Slice{{
							Name: "Apply Discount",
							Appearances: []*ast.Appearance{{
								Comments:  []*ast.Comment{{Text: "# The shopper enters a code"}},
								Screen:    "CheckoutPage",
								ScreenPos: ast.Position{Filename: "shop.emod", Line: 9, Column: 17},
								OpenPos:   ast.Position{Filename: "shop.emod", Line: 8, Column: 11},
							}},
						}},
					}},
				})

				require.Equal(t, []map[string]any{{
					"id": "shows-1", "type": "shows", "label": "CheckoutPage", "parentId": "slice-1",
					"position": map[string]any{"filename": "shop.emod", "line": float64(9), "column": float64(17)},
					"comments": []any{map[string]any{"text": "# The shopper enters a code"}},
				}}, nodesOfType(doc["nodes"].([]any), "shows"))
			})

			t.Run("joins each reads entry from its view or the copy of it, and each command entry to the command it names, both in the slice of the shows block", func(t *testing.T) {
				doc := diagramDocOf(t, test.ScreenLibraryLendingModel(t))

				require.ElementsMatch(t, []string{
					"reads: view MemberLoansView in Review Member Loans -> shows LendingDesk in Borrow Copy",
					"shows_command: shows LendingDesk in Borrow Copy -> command BorrowCopy in Borrow Copy",
					"shows_command: shows LendingDesk in Return Copy -> command ReturnCopy in Return Copy",
					"shows_command: shows LendingDesk in Return Copy -> command RenewLoan in Return Copy",
					"reads: view_copy MemberLoansView in Chase Overdue Copy -> shows OverdueReport in Chase Overdue Copy",
					"reads: view_copy DeskOccupancyView in Chase Overdue Copy -> shows OverdueReport in Chase Overdue Copy",
					"shows_command: shows OverdueReport in Chase Overdue Copy -> command RecallCopy in Chase Overdue Copy",
					"reads: view_copy DeskOccupancyView in Chase Overdue Copy -> shows DeskKiosk in Chase Overdue Copy",
					"reads: view DeskOccupancyView in Browse Desk Occupancy -> shows DeskKiosk in Claim Desk",
					"shows_command: shows DeskKiosk in Claim Desk -> command ClaimDesk in Claim Desk",
				}, edgesAtShows(doc))
			})

			t.Run("joins a command entry to the command of its own slice or to the copy of a far one, and to no command it does not name", func(t *testing.T) {
				doc := diagramDocOf(t, &ast.Model{
					Name: "Shop",
					Contexts: []*ast.Context{{
						Name: "Shop",
						Slices: []*ast.Slice{
							{Name: "Cancel Order", Appearances: []*ast.Appearance{{Screen: "OrderPage", Commands: []string{"RefundOrder"}}}},
							{
								Name:        "Apply Discount",
								Appearances: []*ast.Appearance{{Screen: "CheckoutPage", Commands: []string{"ApplyDiscount"}}},
								Commands:    []*ast.Command{{Name: "ApplyDiscount"}, {Name: "ClearCart"}, {Name: "RemoveDiscount"}},
								Automations: []*ast.Automation{{Name: "ExpireDiscount", Schedule: "0 0 * * *", Command: "RemoveDiscount"}},
							},
							{Name: "Refund Order", Commands: []*ast.Command{{Name: "RefundOrder"}}},
							{Name: "Reapply Discount", Commands: []*ast.Command{{Name: "ApplyDiscount"}}},
						},
					}},
				})

				require.ElementsMatch(t, []string{
					"shows_command: shows OrderPage in Cancel Order -> command_copy RefundOrder in Cancel Order",
					"shows_command: shows CheckoutPage in Apply Discount -> command ApplyDiscount in Apply Discount",
				}, edgesAtShows(doc))
			})
		})

		t.Run("view node with fields and subscribes", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Views: []*ast.View{
											{
												Name: "RoomsView",
												Fields: []*ast.Field{
													{Name: "roomId", Type: "string", Modifier: "required"},
													{Name: "status", Type: "string", Modifier: "optional"},
												},
												Subscribes: []string{"RoomReserved", "GuestCheckedOut"},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, view
			require.Len(t, nodes, 4)

			view := nodes[3].(map[string]any)
			require.Equal(t, "view", view["type"])
			require.Equal(t, "slice-1", view["parentId"])
			require.Equal(t, "RoomsView", view["label"])

			fields := view["fields"].([]any)
			require.Len(t, fields, 2)
			f0 := fields[0].(map[string]any)
			require.Equal(t, "roomId", f0["name"])
			require.Equal(t, "string", f0["type"])
			require.Equal(t, "required", f0["modifier"])
			f1 := fields[1].(map[string]any)
			require.Equal(t, "status", f1["name"])
			require.Equal(t, "string", f1["type"])
			require.Equal(t, "optional", f1["modifier"])

			subs := view["subscribes"].([]any)
			require.Len(t, subs, 2)
			require.Equal(t, "RoomReserved", subs[0])
			require.Equal(t, "GuestCheckedOut", subs[1])
		})

		t.Run("automation node with on_event/reads/command/target_context", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Notify",
										Automations: []*ast.Automation{
											{
												Name:          "OrderNotifier",
												OnEvent:       "OrderPlaced",
												Reads:         "PendingOrdersView",
												Command:       "SendNotification",
												TargetContext: "Notifications",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, automation
			require.Len(t, nodes, 4)

			auto := nodes[3].(map[string]any)
			require.Equal(t, "automation", auto["type"])
			require.Equal(t, "slice-1", auto["parentId"])
			require.Equal(t, "OrderNotifier", auto["label"])
			require.Equal(t, "OrderPlaced", auto["on_event"])
			require.Equal(t, "PendingOrdersView", auto["reads"])
			require.Equal(t, "SendNotification", auto["command"])
			require.Equal(t, "Notifications", auto["target_context"])
		})

		t.Run("translation node with external_system/reads/command and nested event", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Import",
										Translations: []*ast.Translation{
											{
												Name:           "BookingImport",
												ExternalSystem: "Booking.com API",
												Reads:          "WebhookView",
												Command:        "ImportBooking",
												Event: &ast.Event{
													Name: "BookingImported",
													Fields: []*ast.Field{
														{Name: "bookingId", Type: "string", Modifier: "required"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, translation_nested_event, translation
			require.Len(t, nodes, 5)

			trans := nodes[4].(map[string]any)
			require.Equal(t, "translation", trans["type"])
			require.Equal(t, "slice-1", trans["parentId"])
			require.Equal(t, "BookingImport", trans["label"])
			require.Equal(t, "Booking.com API", trans["external_system"])
			require.Equal(t, "WebhookView", trans["reads"])
			require.Equal(t, "ImportBooking", trans["command"])

			nestedEvent := trans["event"].(map[string]any)
			require.Equal(t, "BookingImported", nestedEvent["name"])
			fields := nestedEvent["fields"].([]any)
			require.Len(t, fields, 1)
			require.Equal(t, "bookingId", fields[0].(map[string]any)["name"])
		})

		t.Run("new node types have correct parentId chains", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:        "S",
										Appearances: []*ast.Appearance{{Screen: "Form", Reads: []string{"V"}}},
										Views: []*ast.View{
											{Name: "RoomsView"},
										},
										Automations: []*ast.Automation{
											{Name: "Auto"},
										},
										Translations: []*ast.Translation{
											{Name: "Import"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, shows, view, automation, translation
			require.Len(t, nodes, 7)

			// shows should reference slice-1
			shows := findNodeByType(nodes, "shows")
			require.Equal(t, "slice-1", shows["parentId"])

			// view should reference slice-1
			view := findNodeByType(nodes, "view")
			require.Equal(t, "slice-1", view["parentId"])

			// automation should reference slice-1
			auto := findNodeByType(nodes, "automation")
			require.Equal(t, "slice-1", auto["parentId"])

			// translation should reference slice-1
			trans := findNodeByType(nodes, "translation")
			require.Equal(t, "slice-1", trans["parentId"])
		})

		t.Run("edges are created from flows", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{Name: "MakeReservation"},
										},
										Events: []*ast.Event{
											{Name: "ReservationMade"},
										},
										Flows: []*ast.Flow{
											{
												CommandName: "MakeReservation",
												EventName:   "ReservationMade",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "command-1", edge["source"])
			require.Equal(t, "event-1", edge["target"])
			require.Equal(t, "flow", edge["type"])
		})

		t.Run("subscription edges from event to subscribing view", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Events: []*ast.Event{
											{Name: "ReservationMade"},
										},
										Views: []*ast.View{
											{
												Name:       "RoomsView",
												Subscribes: []string{"ReservationMade"},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "event-1", edge["source"])
			require.Equal(t, "view-1", edge["target"])
			require.Equal(t, "subscription", edge["type"])
		})

		t.Run("automation_trigger edges from event to automation", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Events: []*ast.Event{
											{Name: "OrderPlaced"},
										},
										Automations: []*ast.Automation{
											{
												Name:    "OrderNotifier",
												OnEvent: "OrderPlaced",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "event-1", edge["source"])
			require.Equal(t, "auto-1", edge["target"])
			require.Equal(t, "automation_trigger", edge["type"])
		})

		t.Run("automation_command edges from automation to command", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{Name: "SendNotification"},
										},
										Automations: []*ast.Automation{
											{
												Name:    "OrderNotifier",
												Command: "SendNotification",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "auto-1", edge["source"])
			require.Equal(t, "command-1", edge["target"])
			require.Equal(t, "automation_command", edge["type"])
		})

		t.Run("reads, translation_command and implicit flow edges from translation", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "Import",
										Views: []*ast.View{
											{Name: "WebhookView"},
										},
										Commands: []*ast.Command{
											{Name: "ImportBooking"},
										},
										// No standalone Events — the translation's nested event creates the event node
										Translations: []*ast.Translation{
											{
												Name:           "BookingImport",
												ExternalSystem: "Booking.com API",
												Reads:          "WebhookView",
												Command:        "ImportBooking",
												Event: &ast.Event{
													Name: "BookingImported",
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 3)

			var readsEdge, cmdEdge, flowEdge map[string]any
			for _, e := range edges {
				edge := e.(map[string]any)
				switch edge["type"] {
				case "reads":
					readsEdge = edge
				case "translation_command":
					cmdEdge = edge
				case "flow":
					flowEdge = edge
				}
			}
			require.NotNil(t, readsEdge, "should have a reads edge")
			require.Equal(t, "view-1", readsEdge["source"])
			require.Equal(t, "trans-1", readsEdge["target"])

			require.NotNil(t, cmdEdge, "should have a translation_command edge")
			require.Equal(t, "trans-1", cmdEdge["source"])
			require.Equal(t, "command-1", cmdEdge["target"])

			require.NotNil(t, flowEdge, "should have an implicit flow edge for command→event")
			require.Equal(t, "command-1", flowEdge["source"])
			// Nested event node created by the translation (event-1 in Pass 1 order)
			require.Equal(t, "event-1", flowEdge["target"])
		})

		t.Run("declaring the flow a translation implies does not add a second flow edge", func(t *testing.T) {
			translationModel := func(declareFlow bool) *ast.Model {
				slice := &ast.Slice{
					Name:     "Take Payment",
					Commands: []*ast.Command{{Name: "Charge"}},
					Translations: []*ast.Translation{{
						Name:           "StripeWebhook",
						ExternalSystem: "Stripe",
						Command:        "Charge",
						Event:          &ast.Event{Name: "Charged"},
					}},
				}
				if declareFlow {
					slice.Flows = []*ast.Flow{{CommandName: "Charge", EventName: "Charged"}}
				}
				return &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Payments",
						Aggregates: []*ast.Aggregate{{
							Name:   "Payment",
							Slices: []*ast.Slice{slice},
						}},
					}},
				}
			}

			edgesOf := func(m *ast.Model) []any {
				raw, err := export.ExportDiagramJSON(m)
				require.NoError(t, err)
				var doc map[string]any
				require.NoError(t, json.Unmarshal(raw, &doc))
				return doc["edges"].([]any)
			}

			implied := edgesOf(translationModel(false))
			declared := edgesOf(translationModel(true))

			require.ElementsMatch(t, implied, declared,
				"spelling the flow out must not add a second edge for the same pair")
		})

		t.Run("draws a reads edge from a view to the shows block and to the automation that read it, and none for a name no slice declares", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Lending",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Loan",
								Slices: []*ast.Slice{
									{
										Name:  "Review Member Loans",
										Views: []*ast.View{{Name: "MemberLoansView"}},
									},
									{
										Name:        "Borrow Copy",
										Appearances: []*ast.Appearance{{Screen: "LendingDesk", Reads: []string{"MemberLoansView"}}},
										Automations: []*ast.Automation{
											{Name: "RecallOverdueCopy", Reads: "MemberLoansView"},
										},
									},
									{
										Name:        "Return Copy",
										Appearances: []*ast.Appearance{{Screen: "ReturnsCounter", Reads: []string{"AvailableCopiesView"}}},
										Automations: []*ast.Automation{
											{Name: "ChaseOverdueCopy", Reads: "AvailableCopiesView"},
										},
									},
									{
										Name:        "Renew Loan",
										Appearances: []*ast.Appearance{{Screen: "RenewalDesk"}},
										Automations: []*ast.Automation{
											{Name: "RenewQuietly"},
										},
									},
								},
							},
						},
					},
				},
			}

			doc := diagramDocOf(t, model)

			require.ElementsMatch(t, []map[string]any{
				{"source": "view-1", "target": "shows-1", "type": "reads"},
				{"source": "view-1", "target": "auto-1", "type": "reads"},
			}, objectsUnder(doc, "edges"),
				"MemberLoansView is the only view declared, so the shows block and the automation of Borrow Copy are the only two ends a wire can reach; AvailableCopiesView resolves to no node, and Renew Loan reads nothing")
		})

		t.Run("cross-slice subscription edge resolves across boundaries", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Orders",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Order",
								Slices: []*ast.Slice{
									{
										Name: "Place Order",
										Events: []*ast.Event{
											{Name: "OrderPlaced"},
										},
									},
								},
							},
						},
					},
					{
						Name: "Notifications",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Notification",
								Slices: []*ast.Slice{
									{
										Name: "Show Notifications",
										Views: []*ast.View{
											{
												Name:       "NotificationView",
												Subscribes: []string{"OrderPlaced"},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "event-1", edge["source"])
			require.Equal(t, "view-1", edge["target"])
			require.Equal(t, "subscription", edge["type"])
		})

		t.Run("cross-slice automation_command resolves across boundaries", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Orders",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Order",
								Slices: []*ast.Slice{
									{
										Name: "Process Order",
										Automations: []*ast.Automation{
											{
												Name:    "OrderNotifier",
												Command: "SendNotification",
											},
										},
									},
								},
							},
						},
					},
					{
						Name: "Notifications",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Notification",
								Slices: []*ast.Slice{
									{
										Name: "Send",
										Commands: []*ast.Command{
											{Name: "SendNotification"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "auto-1", edge["source"])
			require.Equal(t, "command-1", edge["target"])
			require.Equal(t, "automation_command", edge["type"])
		})

		t.Run("unresolved name references silently skipped", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{Name: "ExistingCmd"},
										},
										Events: []*ast.Event{
											{Name: "ExistingEvent"},
										},
										Flows: []*ast.Flow{
											{CommandName: "ExistingCmd", EventName: "ExistingEvent"},
										},
										Views: []*ast.View{
											{
												Name:       "MyView",
												Subscribes: []string{"NonExistentEvent"},
											},
										},
										Automations: []*ast.Automation{
											{
												Name:    "Auto",
												OnEvent: "NonExistentEvent",
												Command: "NonExistentCmd",
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			// Only the flow edge should be emitted (command→event)
			// Subscription references non-existent event → silently skipped
			// Automation trigger references non-existent event → silently skipped
			// Automation command references non-existent command → silently skipped
			edges := doc["edges"].([]any)
			require.Len(t, edges, 1)

			edge := edges[0].(map[string]any)
			require.Equal(t, "command-1", edge["source"])
			require.Equal(t, "event-1", edge["target"])
			require.Equal(t, "flow", edge["type"])
		})

		t.Run("two-pass resolution produces all edge types in complex model", func(t *testing.T) {
			model := &ast.Model{
				Name: "Full",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:        "S",
										Appearances: []*ast.Appearance{{Screen: "Form", Reads: []string{"V"}, Commands: []string{"Cmd"}}},
										Commands: []*ast.Command{
											{Name: "Cmd"},
										},
										Events: []*ast.Event{
											{Name: "Evt"},
										},
										Views: []*ast.View{
											{Name: "MyView", Subscribes: []string{"Evt"}},
										},
										Automations: []*ast.Automation{
											{Name: "Auto", OnEvent: "Evt", Command: "Cmd"},
										},
										Flows: []*ast.Flow{
											{CommandName: "Cmd", EventName: "Evt"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			edges := doc["edges"].([]any)
			// Expected: flow, shows_command, subscription, automation_trigger, automation_command
			require.Len(t, edges, 5)

			edgeTypes := make(map[string]bool)
			for _, e := range edges {
				edge := e.(map[string]any)
				edgeTypes[edge["type"].(string)] = true
			}
			require.True(t, edgeTypes["flow"], "flow edge should exist")
			require.True(t, edgeTypes["shows_command"], "shows_command edge should exist")
			require.True(t, edgeTypes["subscription"], "subscription edge should exist")
			require.True(t, edgeTypes["automation_trigger"], "automation_trigger edge should exist")
			require.True(t, edgeTypes["automation_command"], "automation_command edge should exist")
		})

		t.Run("command and event nodes include fields array", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{
												Name: "MakeReservation",
												Fields: []*ast.Field{
													{Name: "guestId", Type: "string", Modifier: "required"},
												},
											},
										},
										Events: []*ast.Event{
											{
												Name: "ReservationMade",
												Fields: []*ast.Field{
													{Name: "roomId", Type: "string"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)

			var command, event map[string]any
			for _, n := range nodes {
				node := n.(map[string]any)
				switch node["type"] {
				case "command":
					command = node
				case "event":
					event = node
				}
			}
			require.NotNil(t, command, "command node should exist")
			require.NotNil(t, event, "event node should exist")

			cmdFields := command["fields"].([]any)
			require.Len(t, cmdFields, 1)
			f0 := cmdFields[0].(map[string]any)
			require.Equal(t, "guestId", f0["name"])
			require.Equal(t, "string", f0["type"])
			require.Equal(t, "required", f0["modifier"])

			evtFields := event["fields"].([]any)
			require.Len(t, evtFields, 1)
			f1 := evtFields[0].(map[string]any)
			require.Equal(t, "roomId", f1["name"])
			require.Equal(t, "string", f1["type"])
			_, hasMod := f1["modifier"]
			require.False(t, hasMod, "empty modifier should be omitted")
		})

		t.Run("nil model returns null JSON", func(t *testing.T) {
			raw, err := export.ExportDiagramJSON(nil)
			require.NoError(t, err)
			require.Equal(t, "null", string(raw))
		})

		t.Run("model with empty slices produces correct nodes and edges", func(t *testing.T) {
			model := &ast.Model{
				Name: "Empty",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name:   "Agg",
								Slices: []*ast.Slice{},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			require.Len(t, nodes, 2) // context and aggregate only

			edges := doc["edges"].([]any)
			require.Empty(t, edges)
		})

		t.Run("includes position for context node", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name:    "Ctx",
						NamePos: ast.Position{Filename: "test.cue", Line: 5, Column: 1},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			require.Len(t, nodes, 1)
			node := nodes[0].(map[string]any)
			require.Equal(t, "context", node["type"])

			pos := node["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(5), pos["line"])
			require.Equal(t, float64(1), pos["column"])
		})

		t.Run("mode of a context", func(t *testing.T) {
			t.Run("the node of each context names the mode that the context declares, and no other node has a mode", func(t *testing.T) {
				model := &ast.Model{
					Name: "Shop",
					Contexts: []*ast.Context{
						{Name: "Orders", Mode: "dcb", Slices: []*ast.Slice{{Name: "Place Order"}}},
						{Name: "Stock", Mode: "mixed", Aggregates: []*ast.Aggregate{{Name: "Item", Slices: []*ast.Slice{{Name: "Restock"}}}}},
						{Name: "Billing", Mode: "aggregate", Aggregates: []*ast.Aggregate{{Name: "Invoice", Slices: []*ast.Slice{{Name: "Issue Invoice"}}}}},
					},
				}

				require.Equal(t, map[string]any{
					"context Orders":  "dcb",
					"context Stock":   "mixed",
					"context Billing": "aggregate",
				}, diagramModesByNode(diagramDocOf(t, model)))
			})

			t.Run("a context that declares no mode gets no mode key", func(t *testing.T) {
				model := &ast.Model{
					Name: "Shop",
					Contexts: []*ast.Context{
						{Name: "Billing", Aggregates: []*ast.Aggregate{{Name: "Invoice", Slices: []*ast.Slice{{Name: "Issue Invoice"}}}}},
						{Name: "Orders", Mode: "dcb"},
					},
				}

				require.Equal(t, map[string]any{"context Orders": "dcb"}, diagramModesByNode(diagramDocOf(t, model)))
			})

			t.Run("no node of an example that declares no mode has a mode key", func(t *testing.T) {
				var checked []string
				for _, example := range examples.All() {
					model, diagnostics := oracle.Parse(example.Source, example.Name+".emod")
					require.Empty(t, diagnostics, example.Name)
					if declaresMode(model) {
						continue
					}
					checked = append(checked, example.Name)

					require.Empty(t, diagramModesByNode(diagramDocOf(t, model)), example.Name)
				}

				require.NotEmpty(t, checked)
			})

			t.Run("in the document of the DCB example the context is the only node with a mode key", func(t *testing.T) {
				model, diagnostics := oracle.Parse(exampleSource(t, "dcb_model"), "dcb_model.emod")
				require.Empty(t, diagnostics)

				require.Equal(t, map[string]any{"context Fulfillment": "dcb"}, diagramModesByNode(diagramDocOf(t, model)))
			})
		})

		t.Run("includes position for aggregate node", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name:    "Agg",
								NamePos: ast.Position{Filename: "test.cue", Line: 3, Column: 3},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			require.Len(t, nodes, 2)
			agg := nodes[1].(map[string]any)
			require.Equal(t, "aggregate", agg["type"])

			pos := agg["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(3), pos["line"])
			require.Equal(t, float64(3), pos["column"])
		})

		t.Run("includes position for slice node", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name:    "S",
										NamePos: ast.Position{Filename: "test.cue", Line: 4, Column: 5},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice
			require.Len(t, nodes, 3)
			slice := nodes[2].(map[string]any)
			require.Equal(t, "slice", slice["type"])

			pos := slice["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(4), pos["line"])
			require.Equal(t, float64(5), pos["column"])
		})

		t.Run("includes position for command node", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{
												Name:    "Cmd",
												NamePos: ast.Position{Filename: "test.cue", Line: 5, Column: 7},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, command
			require.Len(t, nodes, 4)
			cmd := nodes[3].(map[string]any)
			require.Equal(t, "command", cmd["type"])

			pos := cmd["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(5), pos["line"])
			require.Equal(t, float64(7), pos["column"])
		})

		t.Run("includes position for event node", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Events: []*ast.Event{
											{
												Name:    "Evt",
												NamePos: ast.Position{Filename: "test.cue", Line: 6, Column: 7},
											},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			nodes := doc["nodes"].([]any)
			// context, aggregate, slice, event
			require.Len(t, nodes, 4)
			evt := nodes[3].(map[string]any)
			require.Equal(t, "event", evt["type"])

			pos := evt["position"].(map[string]any)
			require.Equal(t, "test.cue", pos["filename"])
			require.Equal(t, float64(6), pos["line"])
			require.Equal(t, float64(7), pos["column"])
		})

		t.Run("zero-value position is omitted from diagram nodes", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{
					{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{
							{
								Name: "Agg",
								Slices: []*ast.Slice{
									{
										Name: "S",
										Commands: []*ast.Command{
											{Name: "Cmd"},
										},
										Events: []*ast.Event{
											{Name: "Evt"},
										},
									},
								},
							},
						},
					},
				},
			}

			raw, err := export.ExportDiagramJSON(model)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			for _, n := range doc["nodes"].([]any) {
				node := n.(map[string]any)
				_, hasPos := node["position"]
				require.False(t, hasPos, "node %s (%s) should not have position", node["id"], node["type"])
			}
		})

		t.Run("carries every described construct's own prose on the node drawn for it", func(t *testing.T) {
			require.Equal(t, describedHotelReservationNodeDescriptions(),
				diagramDescriptionsByLabel(diagramDocOf(t, test.DescribedHotelReservationModel(t))))
		})

		t.Run("a model describing nothing carries no description key, while its described twin carries one per described construct", func(t *testing.T) {
			require.Len(t, descriptionsAnywhere(diagramDocOf(t, test.DescribedHotelReservationModel(t))),
				len(describedHotelReservationNodeDescriptions()),
				"the walk has to find descriptions where they do belong, or finding none below says nothing")

			require.Empty(t, descriptionsAnywhere(diagramDocOf(t, test.HotelReservationModel(t))),
				"an undescribed model must not carry the key, not even empty-valued, or its bytes change")
		})

		t.Run("an automation node states the delay it fires after, beside the activation event and schedule of its siblings", func(t *testing.T) {
			delaying := test.AutomationDelayLibraryLendingModel(t)

			require.Equal(t, test.AutomationDelayLibraryLendingDelays, test.DeclaredDelays(delaying),
				"the model has to state delays in both slice homes, or the read-back below says nothing")

			automations := nodesOfType(diagramDocOf(t, delaying)["nodes"].([]any), "automation")

			require.Equal(t, test.AutomationDelayLibraryLendingDelays, statedUnder(automations, "after"))
			require.Equal(t, test.DeclaredActivationEvents(delaying), statedUnder(automations, "on_event"))
			require.Equal(t, test.DeclaredSchedules(delaying), statedUnder(automations, "every"))
		})

		t.Run("the arrow to an automation carries no key of its own, whatever the automation fires after", func(t *testing.T) {
			doc := diagramDocOf(t, test.AutomationDelayLibraryLendingModel(t))

			var triggerEdges []map[string]any
			for _, e := range doc["edges"].([]any) {
				edge := e.(map[string]any)
				if edge["type"] == "automation_trigger" {
					triggerEdges = append(triggerEdges, edge)
				}
			}

			require.NotEmpty(t, triggerEdges, "the fixture has to draw activation arrows, or finding no key on them proves nothing")
			for _, edge := range triggerEdges {
				require.Equal(t, []string{"source", "target", "type"}, sortedKeysOf(edge))
			}
		})

		// jsonDiagramEvent forks jsonEvent precisely so a new AST field cannot
		// leak into the node-and-edge contract, which is why the wire type has
		// to be shown absent here rather than assumed absent.
		t.Run("a model binding wire types produces the same diagram document as the same model binding none", func(t *testing.T) {
			binding := test.WireTypeLibraryLendingModel(t)
			unbound := test.WithoutWireTypes(binding)

			require.Equal(t, test.WireTypeLibraryLendingWireTypes, test.DeclaredWireTypes(binding),
				"the model has to bind wire types, or comparing the two documents says nothing")
			require.Empty(t, test.DeclaredWireTypes(unbound))

			bound, err := export.ExportDiagramJSON(binding)
			require.NoError(t, err)
			without, err := export.ExportDiagramJSON(unbound)
			require.NoError(t, err)

			require.Equal(t, string(without), string(bound))
			require.Empty(t, textAnywhere(diagramDocOf(t, binding), test.WireTypeLibraryLendingWireTypes),
				"a wire type must reach no diagram node, however many the model binds")
		})

		t.Run("carries the description of a slice an aggregate holds and of a slice its context declares directly", func(t *testing.T) {
			doc := diagramDocOf(t, &ast.Model{
				Name: "Library Lending",
				Contexts: []*ast.Context{{
					Name: "Lending",
					Aggregates: []*ast.Aggregate{{
						Name: "Loan",
						Slices: []*ast.Slice{{
							Name:        "Borrow Copy",
							Description: "A member takes a copy off the shelf",
						}},
					}},
					Slices: []*ast.Slice{{
						Name:        "Claim Desk",
						Description: "A reader takes a seat in the reading room",
					}},
				}},
			})

			require.Equal(t, map[string]string{
				"Borrow Copy": "A member takes a copy off the shelf",
				"Claim Desk":  "A reader takes a seat in the reading room",
			}, diagramDescriptionsByLabel(doc))
		})

		t.Run("carries every commented construct's own notes on the node drawn for it, while a model commenting only itself carries none", func(t *testing.T) {
			commented := diagramDocOf(t, commentedLibraryLendingModel())

			require.Equal(t, commentedLibraryLendingNodeComments(), diagramCommentsByLabel(commented))

			require.Len(t, commentsAnywhere(commented), len(commentedLibraryLendingNodeComments()),
				"the walk has to find comments where they do belong, or finding none below says nothing")
			require.Empty(t, commentsAnywhere(diagramDocOf(t, test.HotelReservationModel(t))),
				"a note written on the model belongs to no node, and an uncommented construct must not carry the key even empty-valued, or its bytes change")
		})

		t.Run("fields named after keywords reach the node field lists and nothing else", func(t *testing.T) {
			keywordNamed := diagramDocOf(t, test.KeywordFieldSearchCatalogModel(t))
			ordinaryNamed := diagramDocOf(t, test.WithOrdinaryFieldNames(test.KeywordFieldSearchCatalogModel(t)))

			require.Equal(t, keywordFieldsByOwner, diagramFieldsByLabel(keywordNamed))

			translation := findNodeByType(keywordNamed["nodes"].([]any), "translation")
			nestedEvent := translation["event"].(map[string]any)
			require.Equal(t, keywordFieldsByOwner["VendorSearchImported"],
				fieldSpecs(nestedEvent["fields"].([]any)))

			require.NotEqual(t, diagramFieldsByLabel(keywordNamed), diagramFieldsByLabel(ordinaryNamed),
				"the twin has to be named differently, or the comparison below says nothing")
			require.Equal(t, withoutFieldLists(ordinaryNamed), withoutFieldLists(keywordNamed),
				"a field name belongs to the field list it was declared in; no id, label, edge or metadata is drawn from it")
		})

		t.Run("a model declaring invariants still produces a document free of them", func(t *testing.T) {
			model := test.InvariantLibraryLendingModel(t)

			require.ElementsMatch(t, libraryLendingInvariantText(), invariantTextAnywhere(modelDocOf(t, model)),
				"the search has to find invariants where they do belong, or finding none below says nothing")
			require.Empty(t, invariantTextAnywhere(diagramDocOf(t, model)),
				"the diagram document is nodes and edges; an invariant is neither")
		})

		t.Run("a model stating specs still produces a document free of them", func(t *testing.T) {
			stated := test.SpecLibraryLendingModel(t)
			unstated := test.WithoutSpecs(stated)

			require.Empty(t, test.DeclaredSpecNames(unstated),
				"the twin has to lose the specs of both slice homes, or the last comparison below is answered by whichever home it kept")
			require.ElementsMatch(t, libraryLendingSpecText(), specTextAnywhere(modelDocOf(t, stated)),
				"the search has to find spec text where it does belong, or finding none below says nothing")

			require.Empty(t, specTextAnywhere(diagramDocOf(t, stated)),
				"the diagram document is nodes and edges; a scenario is neither")
			require.Equal(t, diagramDocOf(t, unstated), diagramDocOf(t, stated),
				"nor does an event a spec names in its given or then history reach a node or an edge of its own")
		})

		t.Run("a model stating rejection edges still produces a diagram document free of them", func(t *testing.T) {
			stated := test.RejectionLibraryLendingModel(t)
			unstated := test.WithoutRejections(stated)

			require.NotEqual(t, stated, unstated,
				"the twin has to state no rejection edge, or the comparison below says nothing")
			require.Equal(t, test.RejectionLibraryLendingRejections, test.DeclaredRejections(stated))
			require.Empty(t, test.DeclaredRejections(unstated),
				"the twin has to lose the edges of both slice homes, or the comparison below is answered by whichever home it kept")

			rejectedInvariants := []string{"OneCopyPerLoan", "OneReaderPerDesk"}
			require.ElementsMatch(t, rejectedInvariants, textAnywhere(modelDocOf(t, stated), rejectedInvariants),
				"the search has to find the invariant names where they do belong, or finding none below says nothing")

			require.Empty(t, textAnywhere(diagramDocOf(t, stated), rejectedInvariants),
				"an invariant is not a diagram-JSON node, so nothing the edge names reaches the document")
			require.Equal(t, diagramDocOf(t, unstated), diagramDocOf(t, stated),
				"a rejection edge has no representation in the node-and-edge contract")
		})

		t.Run("the slice-pattern fixture produces a diagram document with no trace of specs", func(t *testing.T) {
			stated := test.SlicePatternLibraryLendingModel(t)
			unstated := test.WithoutSpecs(stated)

			require.NotEqual(t, stated, unstated,
				"the twin has to state no spec, or the comparison below says nothing")
			require.Equal(t, test.SlicePatternLibraryLendingSpecNames, test.DeclaredSpecNames(stated))
			require.Empty(t, test.DeclaredSpecNames(unstated),
				"the twin has to lose the specs of both slice homes, or the last comparison below is answered by whichever home it kept")

			statedRaw, err := export.ExportDiagramJSON(stated)
			require.NoError(t, err)
			unstatedRaw, err := export.ExportDiagramJSON(unstated)
			require.NoError(t, err)
			require.Equal(t, unstatedRaw, statedRaw,
				"the diagram document is nodes and edges; a scenario is neither")

			require.Empty(t, slicePatternSpecTextAnywhere(diagramDocOf(t, stated)),
				"the diagram document carries no spec text")
		})

		t.Run("the payload fixture produces a diagram document with no trace of an example value", func(t *testing.T) {
			stated := test.PayloadLibraryLendingModel(t)
			unstated := test.WithoutSpecPayloads(stated)

			require.NotEqual(t, stated, unstated,
				"the twin has to state no payload, or the comparison below says nothing")
			require.Equal(t, test.PayloadLibraryLendingPayloads, test.DeclaredSpecPayloads(stated))
			require.Empty(t, test.DeclaredSpecPayloads(unstated),
				"the twin has to lose the payloads of both slice homes, or the last comparison below is answered by whichever home it kept")

			require.ElementsMatch(t, payloadFixtureValueText(), payloadValueTextAnywhere(modelDocOf(t, stated)),
				"the search has to find every value in the model document, or finding none in the diagram document says nothing")

			statedRaw, err := export.ExportDiagramJSON(stated)
			require.NoError(t, err)
			unstatedRaw, err := export.ExportDiagramJSON(unstated)
			require.NoError(t, err)
			require.Equal(t, unstatedRaw, statedRaw,
				"the diagram document is nodes and edges; an example value is neither")

			require.Empty(t, payloadValueTextAnywhere(diagramDocOf(t, stated)),
				"the diagram document carries no payload value")
		})

		t.Run("the view an automation reads reaches its node and draws an edge of its own, beside the one its slice's shows block draws", func(t *testing.T) {
			reading := test.AutomationReadsLibraryLendingModel(t)
			unread := test.WithoutAutomationReads(reading)

			require.Equal(t, test.AutomationReadsLibraryLendingViewNames, test.DeclaredAutomationReads(reading),
				"the model has to keep reading a view in both slice homes once the twin is taken, or the comparisons below run over a copy of itself")
			require.Empty(t, test.DeclaredAutomationReads(unread),
				"the twin has to lose the reads of both slice homes, or whichever home it kept answers the comparisons below")

			readingDoc := diagramDocOf(t, reading)
			unreadDoc := diagramDocOf(t, unread)

			require.Equal(t, test.AutomationReadsLibraryLendingViewNames, diagramAutomationReads(readingDoc))
			require.Empty(t, diagramAutomationReads(unreadDoc))

			require.Equal(t, test.AutomationReadsLibraryLendingViewNames, viewsReadBy(readingDoc, "automation"))
			require.Empty(t, viewsReadBy(unreadDoc, "automation"))
			require.Equal(t, []string{"MemberLoansView"}, viewsReadBy(readingDoc, "shows"),
				"the shows block of this model reads MemberLoansView, the view its own slice declares")
			require.Equal(t, []string{"MemberLoansView"}, viewsReadBy(unreadDoc, "shows"),
				"taking the automations' reads leaves the shows block's own edge standing")
		})

		t.Run("every view a shows block or an automation reads draws its edge, across both slice homes and across a context boundary", func(t *testing.T) {
			require.Equal(t, test.ScreenLibraryLendingAppearanceReads, viewsReadBy(diagramDocOf(t, test.ScreenLibraryLendingModel(t)), "shows"),
				"the shows blocks of the screen fixture read views in both slice homes, and two of them read a view the other context declares")
			require.Equal(t, test.AppearanceReadsLibraryLendingAutomationViewNames, viewsReadBy(diagramDocOf(t, test.AppearanceReadsLibraryLendingModel(t)), "automation"),
				"and the automation RemindReaderOfLoans reads one back across that boundary the other way")
		})

		t.Run("each twin loses the reads edges of its own construct and keeps every other wire", func(t *testing.T) {
			showing := test.ScreenLibraryLendingModel(t)
			unreadScreens := test.WithoutAppearanceReads(test.ScreenLibraryLendingModel(t))
			reading := test.AppearanceReadsLibraryLendingModel(t)
			unreadAutomations := test.WithoutAutomationReads(test.AppearanceReadsLibraryLendingModel(t))

			require.Empty(t, test.DeclaredAppearanceReads(unreadScreens),
				"each twin has to lose what its own construct reads in both slice homes, or whichever home it kept answers the comparisons below")
			require.Empty(t, test.DeclaredAutomationReads(unreadAutomations))
			require.Equal(t, test.DeclaredAutomationReads(showing), test.DeclaredAutomationReads(unreadScreens),
				"and to leave the other construct reading, or the differential says nothing about which field the edge is drawn from")

			showingDoc, unreadScreensDoc := diagramDocOf(t, showing), diagramDocOf(t, unreadScreens)
			readingDoc, unreadAutomationsDoc := diagramDocOf(t, reading), diagramDocOf(t, unreadAutomations)

			require.Empty(t, viewsReadBy(unreadScreensDoc, "shows"))
			require.Equal(t, viewsReadBy(showingDoc, "automation"), viewsReadBy(unreadScreensDoc, "automation"))
			require.Empty(t, viewsReadBy(unreadAutomationsDoc, "automation"))

			require.Equal(t, edgesExcept(showingDoc, "reads"), edgesExcept(unreadScreensDoc, "reads"))
			require.Equal(t, edgesExcept(readingDoc, "reads"), edgesExcept(unreadAutomationsDoc, "reads"))
		})

		t.Run("the cadence a scheduled automation runs on reaches its node, beside the event the rest activate on", func(t *testing.T) {
			scheduled := test.AutomationScheduleLibraryLendingModel(t)

			require.Equal(t, test.AutomationScheduleLibraryLendingSchedules, test.DeclaredSchedules(scheduled),
				"the model has to run on a schedule in both slice homes, or the read-back below runs over a copy of itself")

			doc := diagramDocOf(t, scheduled)

			require.Equal(t, test.AutomationScheduleLibraryLendingSchedules, diagramSchedules(doc))
			require.Equal(t, test.AutomationScheduleLibraryLendingActivationEvents, diagramActivationEvents(doc))
		})

		t.Run("a scheduled automation draws no activation edge, while the automations activating on an event still draw one", func(t *testing.T) {
			doc := diagramDocOf(t, test.AutomationScheduleLibraryLendingModel(t))

			require.Equal(t, test.AutomationScheduleLibraryLendingSchedules, diagramSchedules(doc),
				"the document has to hold the scheduled automations, or one holding none answers the comparison below")

			require.Equal(t, []string{"RecallOnSecondReminder", "RemindReaderOfLoans"}, activationEdgeTargets(doc),
				"an activation edge needs a source node, and a cadence is not one")
		})

		t.Run("a copy of a subscribed event", func(t *testing.T) {
			t.Run("is drawn in the slice of each view that subscribes to it from two or more slices away, naming the event it copies", func(t *testing.T) {
				doc := diagramDocOf(t, test.SubscribedEventsHotelStaysModel(t))

				require.Equal(t, []string{
					"RoomReserved in See Stay History copies event RoomReserved in Reserve Room",
					"GuestCheckedIn in See Stay History copies event GuestCheckedIn in Check In",
					"BreakfastOrdered in See Stay History copies event BreakfastOrdered in Import Breakfast Orders",
					"RoomReserved in See Occupancy copies event RoomReserved in Reserve Room",
					"GuestCheckedIn in See Occupancy copies event GuestCheckedIn in Check In",
					"GuestCheckedOut in See Occupancy copies event GuestCheckedOut in Check Out",
					"RoomReserved in Plan Cleaning copies event RoomReserved in Reserve Room",
					"GuestCheckedIn in Plan Cleaning copies event GuestCheckedIn in Check In",
					"GuestCheckedOut in Plan Cleaning copies event GuestCheckedOut in Check Out",
				}, eventCopiesIn(doc))
			})

			t.Run("starts a subscription edge at the copy of an event two or more slices away, and at the event in the slice next to it", func(t *testing.T) {
				doc := diagramDocOf(t, test.SubscribedEventsHotelStaysModel(t))

				require.Equal(t, []string{
					"event_copy RoomReserved",
					"event_copy GuestCheckedIn",
					"event_copy BreakfastOrdered",
					"event GuestCheckedOut",
				}, edgeSourcesInto(doc, "subscription", "StayHistoryView"))
			})

			t.Run("starts every subscription edge into a view that subscribes to only three events at copies, when each is two or more slices away", func(t *testing.T) {
				doc := diagramDocOf(t, test.SubscribedEventsHotelStaysModel(t))

				require.Equal(t, []string{
					"event_copy RoomReserved",
					"event_copy GuestCheckedIn",
					"event_copy GuestCheckedOut",
				}, edgeSourcesInto(doc, "subscription", "OccupancyView"))
			})

			t.Run("points a copy at the element in the slice the SVG names, which comes first in source order though an aggregate slice that declares it again is written first", func(t *testing.T) {
				at := func(line int) ast.Position { return ast.Position{Filename: "test.emod", Line: line, Column: 1} }
				model := &ast.Model{
					Name: "Rooms",
					Contexts: []*ast.Context{{
						Name:   "Bookings",
						Slices: []*ast.Slice{{Name: "Book Direct", NamePos: at(2), Events: []*ast.Event{{Name: "RoomBooked"}}}},
						Aggregates: []*ast.Aggregate{{
							Name: "Room",
							Slices: []*ast.Slice{
								{Name: "Book Partner", NamePos: at(10), Events: []*ast.Event{{Name: "RoomBooked"}}},
								{Name: "Between", NamePos: at(20)},
								{Name: "List Rooms", NamePos: at(30), Views: []*ast.View{{Name: "RoomsView", Subscribes: []string{"RoomBooked"}}}},
							},
						}},
					}},
				}
				copies := diagram.NewElementCopies(model)
				require.Equal(t, []diagram.DeclaredElement{{Kind: diagram.ElementEvent, Name: "RoomBooked", Slice: model.Contexts[0].Slices[0]}},
					copies.In(model.Contexts[0].Aggregates[0].Slices[2]), "the SVG says the copy is from Book Direct")

				require.Equal(t, []string{
					"RoomBooked in List Rooms copies event RoomBooked in Book Direct",
				}, copiesOfTypeIn(diagramDocOf(t, model), "event_copy"))
			})
		})

		t.Run("a copy of an activating event", func(t *testing.T) {
			t.Run("starts the activation edge into an automation at the copy of an event two or more slices away, and at an event its own slice declares", func(t *testing.T) {
				doc := diagramDocOf(t, test.AutomationDelayLibraryLendingModel(t))

				require.Equal(t, map[string][]string{
					"RemindAfterGracePeriod": {"event_copy CopyBorrowed"},
					"RecallOnSecondReminder": {"event MemberReminded"},
				}, map[string][]string{
					"RemindAfterGracePeriod": edgeSourcesInto(doc, "automation_trigger", "RemindAfterGracePeriod"),
					"RecallOnSecondReminder": edgeSourcesInto(doc, "automation_trigger", "RecallOnSecondReminder"),
				})
			})

			t.Run("is drawn in the automation's slice, naming the event it copies", func(t *testing.T) {
				doc := diagramDocOf(t, test.AutomationDelayLibraryLendingModel(t))

				require.Contains(t, eventCopiesIn(doc),
					"CopyBorrowed in Chase Overdue Copy copies event CopyBorrowed in Borrow Copy")
			})
		})

		t.Run("a copy of a produced event", func(t *testing.T) {
			t.Run("is drawn in the slice of the command whose flow produces it from two or more slices away, naming the event it copies", func(t *testing.T) {
				doc := diagramDocOf(t, farFlowModel())

				require.Equal(t, []string{
					"AttemptPlanned in Make Attempt copies event AttemptPlanned in Plan Attempt",
				}, eventCopiesIn(doc))
			})

			t.Run("ends a flow edge at the copy of an event two or more slices away, and at the event in the slice next to it", func(t *testing.T) {
				doc := diagramDocOf(t, farFlowModel())

				require.Equal(t, map[string][]string{
					"MakeAttempt":  {"event AttemptMade", "event_copy AttemptPlanned"},
					"RetryAttempt": {"event AttemptPlanned"},
				}, map[string][]string{
					"MakeAttempt":  edgeTargetsOutOf(doc, "flow", "MakeAttempt"),
					"RetryAttempt": edgeTargetsOutOf(doc, "flow", "RetryAttempt"),
				})
			})
		})

		t.Run("a copy of a read view or an issued command", func(t *testing.T) {
			t.Run("is drawn in the slice that reads the view from two or more slices away, naming the view it copies", func(t *testing.T) {
				doc := diagramDocOf(t, test.AppearanceReadsLibraryLendingModel(t))

				require.Equal(t, []string{
					"DeskOccupancyView in Chase Overdue Copy copies view DeskOccupancyView in Browse Desk Occupancy",
					"MemberLoansView in Chase Overdue Copy copies view MemberLoansView in Review Member Loans",
					"DeskOccupancyView in Claim Desk copies view DeskOccupancyView in Browse Desk Occupancy",
					"MemberLoansView in Close Reading Room copies view MemberLoansView in Review Member Loans",
				}, copiesOfTypeIn(doc, "view_copy"))
			})

			t.Run("is drawn in the slice that issues the command from two or more slices away, naming the command it copies", func(t *testing.T) {
				doc := diagramDocOf(t, test.AppearanceReadsLibraryLendingModel(t))

				require.Equal(t, []string{
					"ReleaseDesk in Close Reading Room copies command ReleaseDesk in Release Desk",
					"RemindMember in Close Reading Room copies command RemindMember in Chase Overdue Copy",
				}, copiesOfTypeIn(doc, "command_copy"))
			})

			t.Run("points a copy at the view it copies when that view is not the first its slice declares", func(t *testing.T) {
				model := &ast.Model{
					Name: "Partner Bookings",
					Contexts: []*ast.Context{{
						Name: "Bookings",
						Aggregates: []*ast.Aggregate{{
							Name: "Booking",
							Slices: []*ast.Slice{
								{Name: "Read Bookings", Views: []*ast.View{{Name: "BookingsView"}, {Name: "PartnersView"}}},
								{Name: "Between"},
								{Name: "Chase Partners", Automations: []*ast.Automation{{Name: "ChasePartners", Reads: "PartnersView"}}},
							},
						}},
					}},
				}

				require.Equal(t, []string{
					"PartnersView in Chase Partners copies view PartnersView in Read Bookings",
				}, copiesOfTypeIn(diagramDocOf(t, model), "view_copy"))
			})

			t.Run("starts a reads edge at the copy of a view two or more slices away, and at the view in the slice next to it", func(t *testing.T) {
				doc := diagramDocOf(t, test.AppearanceReadsLibraryLendingModel(t))

				readers := []string{"RecallOverdueCopy", "FreeDeskAtClosing", "RemindReaderOfLoans"}
				read := make(map[string][]string, len(readers))
				for _, reader := range readers {
					read[reader] = edgeSourcesInto(doc, "reads", reader)
				}
				require.Equal(t, map[string][]string{
					"RecallOverdueCopy":   {"view_copy MemberLoansView"},
					"FreeDeskAtClosing":   {"view DeskOccupancyView"},
					"RemindReaderOfLoans": {"view_copy MemberLoansView"},
				}, read)
			})

			t.Run("ends a command edge at the copy of a command two or more slices away, and at the command in the automation's own slice", func(t *testing.T) {
				doc := diagramDocOf(t, test.AppearanceReadsLibraryLendingModel(t))

				automations := []string{"RemindOnDueDate", "RecallOverdueCopy", "FreeDeskAtClosing", "RemindReaderOfLoans"}
				issued := make(map[string][]string, len(automations))
				for _, automation := range automations {
					issued[automation] = edgeTargetsOutOf(doc, "automation_command", automation)
				}
				require.Equal(t, map[string][]string{
					"RemindOnDueDate":     {"command RemindMember"},
					"RecallOverdueCopy":   {"command RecallCopy"},
					"FreeDeskAtClosing":   {"command_copy ReleaseDesk"},
					"RemindReaderOfLoans": {"command_copy RemindMember"},
				}, issued)
			})

			t.Run("ends a shows_command edge at the copy of a command two or more slices away, and at the command in the slice next to it", func(t *testing.T) {
				model := &ast.Model{
					Name: "Shop",
					Contexts: []*ast.Context{{
						Name: "Shop",
						Slices: []*ast.Slice{
							{Name: "Place Order", Commands: []*ast.Command{{Name: "PlaceOrder"}}},
							{Name: "Cancel Order", Commands: []*ast.Command{{Name: "CancelOrder"}}},
							{Name: "Review Orders", Appearances: []*ast.Appearance{{Screen: "OrderHistory", Commands: []string{"PlaceOrder", "CancelOrder"}}}},
						},
					}},
				}

				doc := diagramDocOf(t, model)

				require.Equal(t, []string{"command_copy PlaceOrder", "command CancelOrder"},
					edgeTargetsOutOf(doc, "shows_command", "OrderHistory"))
			})

			t.Run("joins a translation to the copies in its slice, and starts the flow it implies at the copy of its command", func(t *testing.T) {
				doc := diagramDocOf(t, farTranslationModel())

				require.Equal(t, map[string][]string{
					"reads into PartnerFeed":             {"view_copy PartnersView"},
					"translation_command of PartnerFeed": {"command_copy ImportBooking"},
					"flow into BookingImported":          {"command_copy ImportBooking"},
				}, map[string][]string{
					"reads into PartnerFeed":             edgeSourcesInto(doc, "reads", "PartnerFeed"),
					"translation_command of PartnerFeed": edgeTargetsOutOf(doc, "translation_command", "PartnerFeed"),
					"flow into BookingImported":          edgeSourcesInto(doc, "flow", "BookingImported"),
				})
			})
		})

		t.Run("an edge with no copy", func(t *testing.T) {
			t.Run("starts at the first slice that declares its element, which the copy rule measures from, when two slices declare it", func(t *testing.T) {
				model := &ast.Model{
					Name: "Rooms",
					Contexts: []*ast.Context{{
						Name: "Bookings",
						Aggregates: []*ast.Aggregate{{
							Name: "Room",
							Slices: []*ast.Slice{
								{Name: "Book Direct", Events: []*ast.Event{{Name: "RoomBooked"}}},
								{Name: "List Rooms", Views: []*ast.View{{Name: "RoomsView", Subscribes: []string{"RoomBooked"}}}},
								{Name: "Between"},
								{Name: "Book Partner", Events: []*ast.Event{{Name: "RoomBooked"}}},
							},
						}},
					}},
				}
				doc := diagramDocOf(t, model)
				byID := make(map[string]map[string]any)
				for _, node := range objectsUnder(doc, "nodes") {
					byID[node["id"].(string)] = node
				}

				var sourceSlices []any
				for _, edge := range objectsUnder(doc, "edges") {
					if edge["type"] == "subscription" {
						source := byID[edge["source"].(string)]
						sourceSlices = append(sourceSlices, byID[source["parentId"].(string)]["label"])
					}
				}
				require.Equal(t, []any{"Book Direct"}, sourceSlices)
			})

			t.Run("starts at the element its own slice declares, though an earlier slice declares it too", func(t *testing.T) {
				model := &ast.Model{
					Name: "Watch",
					Contexts: []*ast.Context{{
						Name: "Watching",
						Aggregates: []*ast.Aggregate{{
							Name: "Watch",
							Slices: []*ast.Slice{
								{Name: "Declares Own", Events: []*ast.Event{{Name: "Own"}}},
								{Name: "Declares Far", Events: []*ast.Event{{Name: "Far"}}},
								{Name: "Between"},
								{
									Name:   "Watch",
									Events: []*ast.Event{{Name: "Own"}},
									Views:  []*ast.View{{Name: "WatchView", Subscribes: []string{"Own", "Far"}}},
								},
							},
						}},
					}},
				}
				doc := diagramDocOf(t, model)
				byID := make(map[string]map[string]any)
				for _, node := range objectsUnder(doc, "nodes") {
					byID[node["id"].(string)] = node
				}

				var ownFrom []any
				for _, edge := range objectsUnder(doc, "edges") {
					if source := byID[edge["source"].(string)]; edge["type"] == "subscription" && source["label"] == "Own" {
						ownFrom = append(ownFrom, byID[source["parentId"].(string)]["label"])
					}
				}
				require.Equal(t, []any{"Watch"}, ownFrom)
			})

			t.Run("starts at the element its own slice declares, though an earlier slice of the same name declares it too", func(t *testing.T) {
				doc := diagramDocOf(t, &ast.Model{
					Name: "Orders",
					Contexts: []*ast.Context{
						{Name: "Ordering", Aggregates: []*ast.Aggregate{{Name: "Order", Slices: []*ast.Slice{
							{Name: "Cancel", Events: []*ast.Event{{Name: "OrderCancelled"}}},
							{Name: "Ship"},
							{Name: "Deliver"},
						}}}},
						{Name: "Refunds", Aggregates: []*ast.Aggregate{{Name: "Refund", Slices: []*ast.Slice{{
							Name:   "Cancel",
							Events: []*ast.Event{{Name: "OrderCancelled"}},
							Views:  []*ast.View{{Name: "CancelView", Subscribes: []string{"OrderCancelled"}}},
						}}}}},
					},
				})
				var cancelSlices []string
				eventIn := make(map[string]string)
				for _, node := range objectsUnder(doc, "nodes") {
					switch {
					case node["type"] == "slice" && node["label"] == "Cancel":
						cancelSlices = append(cancelSlices, node["id"].(string))
					case node["type"] == "event":
						eventIn[node["parentId"].(string)] = node["id"].(string)
					}
				}
				require.Len(t, cancelSlices, 2)

				var sources []string
				for _, edge := range objectsUnder(doc, "edges") {
					if edge["type"] == "subscription" {
						sources = append(sources, edge["source"].(string))
					}
				}
				require.Equal(t, []string{eventIn[cancelSlices[1]]}, sources, "the edge starts at the event of the Cancel slice of Refunds")
			})

			t.Run("joins a command to its event, although a slice declares an event with no name", func(t *testing.T) {
				model := &ast.Model{
					Name: "Orders",
					Contexts: []*ast.Context{{
						Name: "Ordering",
						Aggregates: []*ast.Aggregate{{
							Name: "Order",
							Slices: []*ast.Slice{
								{Name: "Unnamed", Events: []*ast.Event{{Name: ""}}},
								{Name: "Between"},
								{
									Name:     "Place Order",
									Commands: []*ast.Command{{Name: "PlaceOrder"}},
									Events:   []*ast.Event{{Name: "OrderPlaced"}},
									Flows:    []*ast.Flow{{CommandName: "PlaceOrder", EventName: "OrderPlaced"}},
								},
							},
						}},
					}},
				}

				require.Equal(t, []string{"command PlaceOrder"}, edgeSourcesInto(diagramDocOf(t, model), "flow", "OrderPlaced"))
			})
		})

		t.Run("draws the copies the diagram package decides, in every slice of every model", func(t *testing.T) {
			for name, model := range map[string]*ast.Model{
				"subscribed events": test.SubscribedEventsHotelStaysModel(t),
				"automation delays": test.AutomationDelayLibraryLendingModel(t),
				"shows reads":       test.AppearanceReadsLibraryLendingModel(t),
				"a far translation": farTranslationModel(),
				"a far flow":        farFlowModel(),
			} {
				decided := make(map[string][]string)
				copies := diagram.NewElementCopies(model)
				for _, s := range model.AllSlices() {
					for _, c := range copies.In(s) {
						decided[s.Name] = append(decided[s.Name], copyNodeTypes[c.Kind]+" "+c.Name)
					}
				}

				require.Equal(t, decided, copyNodesBySlice(diagramDocOf(t, model)), name)
			}
		})
	})

	t.Run("diagram json with diagnostics", func(t *testing.T) {
		t.Run("empty diagnostics produces empty array with diagram", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			raw, err := export.ExportDiagramJSONDiagnostics(model, nil)
			require.NoError(t, err)
			require.True(t, json.Valid(raw))

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok, "diagnostics should be present")
			require.Empty(t, diags, "nil diagnostics should produce empty array")

			diagram, ok := doc["diagram"].(map[string]any)
			require.True(t, ok, "diagram should be present")
			require.Equal(t, "Test", diagram["model_name"])
		})

		t.Run("single warning diagnostic with rule name", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     10,
					Column:   5,
					Message:  "unused view",
					Severity: diagnostic.Warning,
					RuleName: "unused-view",
				},
			}

			raw, err := export.ExportDiagramJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			d := doc["diagnostics"].([]any)[0].(map[string]any)
			require.Equal(t, "test.cue", d["file"])
			require.Equal(t, float64(10), d["line"])
			require.Equal(t, float64(5), d["column"])
			require.Equal(t, "unused view", d["message"])
			require.Equal(t, "warning", d["severity"])
			require.Equal(t, "unused-view", d["rule_name"])
		})

		t.Run("multiple diagnostics with different severities", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     5,
					Column:   1,
					Message:  "syntax error",
					Severity: diagnostic.Error,
				},
				{
					Filename: "test.cue",
					Line:     10,
					Column:   3,
					Message:  "unused field",
					Severity: diagnostic.Warning,
					RuleName: "unused-field",
				},
			}

			raw, err := export.ExportDiagramJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diagList := doc["diagnostics"].([]any)
			require.Len(t, diagList, 2)

			d0 := diagList[0].(map[string]any)
			require.Equal(t, "syntax error", d0["message"])
			require.Equal(t, "error", d0["severity"])
			_, hasRule0 := d0["rule_name"]
			require.False(t, hasRule0, "diagnostic without rule_name should omit the field")

			d1 := diagList[1].(map[string]any)
			require.Equal(t, "unused field", d1["message"])
			require.Equal(t, "warning", d1["severity"])
			require.Equal(t, "unused-field", d1["rule_name"])
		})

		t.Run("the parsed envelope is the diagnostics envelope with whether the source parsed added", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{{Filename: "test.emod", Line: 3, Column: 1, Message: "unexpected \"}\"", Severity: diagnostic.Error}}

			plain, err := export.ExportDiagramJSONDiagnostics(model, diags)
			require.NoError(t, err)
			unparsed, err := export.ExportDiagramJSONParsed(model, diags, false)
			require.NoError(t, err)
			parsed, err := export.ExportDiagramJSONParsed(model, diags, true)
			require.NoError(t, err)

			withParsed := func(value string) map[string]json.RawMessage {
				var doc map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(plain, &doc))
				doc["parsed"] = json.RawMessage(value)
				return doc
			}
			decoded := func(raw []byte) map[string]json.RawMessage {
				var doc map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(raw, &doc))
				return doc
			}
			require.Equal(t, withParsed("false"), decoded(unparsed))
			require.Equal(t, withParsed("true"), decoded(parsed))
		})

		t.Run("nil model produces diagram null", func(t *testing.T) {
			raw, err := export.ExportDiagramJSONDiagnostics(nil, nil)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			diags, ok := doc["diagnostics"].([]any)
			require.True(t, ok)
			require.Empty(t, diags)

			require.Nil(t, doc["diagram"], "nil model should produce null diagram")
		})

		t.Run("diagnostic without rule_name omits rule_name field", func(t *testing.T) {
			model := &ast.Model{Name: "Test"}
			diags := []*diagnostic.Entry{
				{
					Filename: "test.cue",
					Line:     1,
					Column:   1,
					Message:  "error message",
					Severity: diagnostic.Error,
				},
			}

			raw, err := export.ExportDiagramJSONDiagnostics(model, diags)
			require.NoError(t, err)

			var doc map[string]any
			err = json.Unmarshal(raw, &doc)
			require.NoError(t, err)

			d := doc["diagnostics"].([]any)[0].(map[string]any)
			require.Equal(t, "error message", d["message"])
			require.Equal(t, "error", d["severity"])
			_, hasRule := d["rule_name"]
			require.False(t, hasRule, "empty rule_name should be omitted")
		})
	})

	t.Run("cue", func(t *testing.T) {
		t.Run("exports minimal model with name only", func(t *testing.T) {
			model := &ast.Model{Name: "TestModel"}

			raw, err := export.ExportCUE(model)
			require.NoError(t, err)

			output := string(raw)
			require.Contains(t, output, `name: "TestModel"`)
			require.NotContains(t, output, "actors")
			require.NotContains(t, output, "contexts")
		})

		t.Run("handles nil model without panicking", func(t *testing.T) {
			raw, err := export.ExportCUE(nil)
			require.NoError(t, err)
			require.Empty(t, string(raw))
		})

		t.Run("field modifiers are omitted when unset", func(t *testing.T) {
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Aggregates: []*ast.Aggregate{{
						Name: "Agg",
						Slices: []*ast.Slice{{
							Name: "S",
							Commands: []*ast.Command{{
								Name: "Cmd",
								Fields: []*ast.Field{
									{Name: "name", Type: "string"},
									{Name: "age", Type: "int", Modifier: "optional"},
								},
							}},
						}},
					}},
				}},
			}

			raw, err := export.ExportCUE(model)
			require.NoError(t, err)

			require.NotContains(t, string(raw), `modifier: ""`)
			require.Contains(t, string(raw), `modifier: "optional"`)
		})

		t.Run("descriptions are omitted when a model describes nothing", func(t *testing.T) {
			raw, err := export.ExportCUE(test.HotelReservationModel(t))
			require.NoError(t, err)

			require.NotContains(t, string(raw), "description",
				"an undescribed model must not carry the key, not even empty-valued")
		})

		t.Run("states the event an automation activates on after its description and ahead of the view it reads and the command", func(t *testing.T) {
			model := &ast.Model{
				Name: "Lending",
				Contexts: []*ast.Context{{
					Name: "Lending",
					Slices: []*ast.Slice{{
						Name: "Chase Overdue Copy",
						Automations: []*ast.Automation{{
							Name:        "RecallOverdueCopy",
							Description: "Recalls a copy a waiting member asked for",
							OnEvent:     "CopyBorrowed",
							Reads:       "MemberLoansView",
							Command:     "RecallCopy",
						}},
					}},
				}},
			}

			raw, err := export.ExportCUE(model)
			require.NoError(t, err)

			require.Regexp(t,
				`description: "Recalls a copy a waiting member asked for"\n\s+on_event: "CopyBorrowed"\n\s+reads: "MemberLoansView"\n\s+command: "RecallCopy"`,
				string(raw))
		})

		// The exported CUE is only useful if the cue tool can read it back, so the
		// structural assertions below decode it with the real compiler instead of
		// matching text fragments, which pass wherever a fragment happens to sit.
		t.Run("decoded structure", func(t *testing.T) {
			t.Run("nests a command with its typed fields inside slice, aggregate and context", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Hotel",
					Contexts: []*ast.Context{{
						Name: "Reservations",
						Aggregates: []*ast.Aggregate{{
							Name: "Reservation",
							Slices: []*ast.Slice{{
								Name: "Make Reservation",
								Commands: []*ast.Command{{
									Name: "MakeReservation",
									Fields: []*ast.Field{
										{Name: "guestId", Type: "string", Modifier: "required"},
										{Name: "roomType", Type: "string", Modifier: "required"},
									},
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, "Make Reservation", slice["name"])
				require.Equal(t, []any{map[string]any{
					"name": "MakeReservation",
					"fields": []any{
						map[string]any{"name": "guestId", "type": "string", "modifier": "required"},
						map[string]any{"name": "roomType", "type": "string", "modifier": "required"},
					},
				}}, slice["commands"])
			})

			t.Run("keeps an external event's source and provider name", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Slices: []*ast.Slice{{
								Name: "Receive",
								Events: []*ast.Event{{
									Name:         "PaymentReceived",
									Source:       "external",
									ExternalName: "Stripe",
									Fields: []*ast.Field{
										{Name: "paymentId", Type: "string", Modifier: "required"},
									},
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, []any{map[string]any{
					"name":          "PaymentReceived",
					"source":        "external",
					"external_name": "Stripe",
					"fields": []any{
						map[string]any{"name": "paymentId", "type": "string", "modifier": "required"},
					},
				}}, slice["events"])
			})

			t.Run("keeps a view's fields and subscriptions", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Slices: []*ast.Slice{{
								Name: "S",
								Views: []*ast.View{{
									Name: "RoomsView",
									Fields: []*ast.Field{
										{Name: "roomId", Type: "string", Modifier: "required"},
										{Name: "status", Type: "string", Modifier: "optional"},
									},
									Subscribes: []string{"RoomReserved", "GuestCheckedOut"},
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, []any{map[string]any{
					"name": "RoomsView",
					"fields": []any{
						map[string]any{"name": "roomId", "type": "string", "modifier": "required"},
						map[string]any{"name": "status", "type": "string", "modifier": "optional"},
					},
					"subscribes": []any{"RoomReserved", "GuestCheckedOut"},
				}}, slice["views"])
			})

			t.Run("keeps an automation's activation event, command and target context", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Slices: []*ast.Slice{{
								Name: "Notify",
								Automations: []*ast.Automation{{
									Name:          "OrderNotifier",
									OnEvent:       "OrderPlaced",
									Command:       "SendNotification",
									TargetContext: "Notifications",
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, []any{map[string]any{
					"name":           "OrderNotifier",
					"on_event":       "OrderPlaced",
					"command":        "SendNotification",
					"target_context": "Notifications",
				}}, slice["automations"])
			})

			t.Run("nests a translation's event inside the translation", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Slices: []*ast.Slice{{
								Name: "Import",
								Translations: []*ast.Translation{{
									Name:           "BookingImport",
									ExternalSystem: "Booking.com API",
									Reads:          "WebhookView",
									Command:        "ImportBooking",
									Event: &ast.Event{
										Name: "BookingImported",
										Fields: []*ast.Field{
											{Name: "bookingId", Type: "string", Modifier: "required"},
										},
									},
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, []any{map[string]any{
					"name":            "BookingImport",
					"external_system": "Booking.com API",
					"reads":           "WebhookView",
					"command":         "ImportBooking",
					"event": map[string]any{
						"name": "BookingImported",
						"fields": []any{
							map[string]any{"name": "bookingId", "type": "string", "modifier": "required"},
						},
					},
				}}, slice["translations"])
			})

			t.Run("keeps a flow's command and event names", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Name: "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Slices: []*ast.Slice{{
								Name: "S",
								Flows: []*ast.Flow{{
									CommandName: "MakeReservation",
									EventName:   "ReservationMade",
								}},
							}},
						}},
					}},
				}

				slice := firstSliceOf(t, exportedCUEDoc(t, cueBin, model))

				require.Equal(t, []any{map[string]any{
					"command_name": "MakeReservation",
					"event_name":   "ReservationMade",
				}}, slice["flows"])
			})

			t.Run("keeps a description's exact text", func(t *testing.T) {
				cueBin := lookupCue(t)

				doc := exportedCUEDoc(t, cueBin, awkwardlyDescribedModel())

				event := firstSliceOf(t, doc)["events"].([]any)[0].(map[string]any)
				require.Equal(t, awkwardText, doc["description"])
				require.Equal(t, awkwardText, event["description"])
			})

			t.Run("keeps comments attached to the element they document", func(t *testing.T) {
				cueBin := lookupCue(t)
				model := &ast.Model{
					Comments: []*ast.Comment{{Text: "# System model"}},
					Name:     "Test",
					Contexts: []*ast.Context{{
						Name: "Ctx",
						Aggregates: []*ast.Aggregate{{
							Name: "Agg",
							Invariants: []*ast.Invariant{{
								Comments:  []*ast.Comment{{Text: "# Invariant comment"}},
								Name:      "OneThingPerAgg",
								Statement: "An aggregate holds one thing",
							}},
							Slices: []*ast.Slice{{
								Name:     "S",
								Comments: []*ast.Comment{{Text: "# Slice comment"}},
								Commands: []*ast.Command{{
									Comments: []*ast.Comment{{Text: "# Cmd comment"}},
									Name:     "DoThing",
								}},
								Specs: []*ast.Spec{{
									Comments: []*ast.Comment{{Text: "# Spec comment"}},
									Name:     "does the thing nobody has done yet",
									When:     &ast.SpecElement{Name: "DoThing"},
									Then:     &ast.ThenEvents{Events: []*ast.SpecElement{{Name: "ThingDone"}}},
								}},
							}},
						}},
					}},
				}

				doc := exportedCUEDoc(t, cueBin, model)
				aggregate := firstOf(t, firstOf(t, doc, "contexts"), "aggregates")
				slice := firstSliceOf(t, doc)

				require.Equal(t, []any{map[string]any{"text": "# System model"}}, doc["comments"])
				require.Equal(t, []any{map[string]any{"text": "# Invariant comment"}},
					firstOf(t, aggregate, "invariants")["comments"])
				require.Equal(t, []any{map[string]any{"text": "# Slice comment"}}, slice["comments"])
				require.Equal(t, []any{map[string]any{"text": "# Cmd comment"}},
					slice["commands"].([]any)[0].(map[string]any)["comments"])
				require.Equal(t, []any{map[string]any{"text": "# Spec comment"}},
					firstOf(t, slice, "specs")["comments"])
			})
		})

		t.Run("output conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), buildFullModel())
		})

		t.Run("a model whose fields are named after keywords conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.KeywordFieldSearchCatalogModel(t))
		})

		t.Run("a model declaring invariants conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.InvariantLibraryLendingModel(t))
		})

		t.Run("a model stating specs conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.SpecLibraryLendingModel(t))
		})

		t.Run("a model stating example payloads conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.PayloadLibraryLendingModel(t))
		})

		t.Run("a model whose automations read views conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.AutomationReadsLibraryLendingModel(t))
		})

		t.Run("a model whose screens name images conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.ScreenImageLibraryLendingModel(t))
		})

		t.Run("a model whose automations run on a schedule conforms to the schema's Model definition", func(t *testing.T) {
			requireConformsToSchema(t, lookupCue(t), test.AutomationScheduleLibraryLendingModel(t))
		})

		t.Run("CUE and JSON exports describe the same model", func(t *testing.T) {
			requireBothFormatsAgree(t, lookupCue(t), buildFullModel())
		})

		t.Run("CUE and JSON exports agree on fields named after keywords", func(t *testing.T) {
			cueBin := lookupCue(t)

			requireBothFormatsAgree(t, cueBin, test.KeywordFieldSearchCatalogModel(t))

			doc := exportedCUEDoc(t, cueBin, test.KeywordFieldSearchCatalogModel(t))
			require.Equal(t, keywordFieldsByOwner, fieldsByOwner(doc))
		})

		t.Run("CUE and JSON exports agree on the screens and the shows blocks, which conform to the schema and read back as transcribed", func(t *testing.T) {
			cueBin := lookupCue(t)
			showing := test.ScreenLibraryLendingModel(t)

			requireBothFormatsAgree(t, cueBin, showing)
			requireConformsToSchema(t, cueBin, showing)

			for format, doc := range exportedDocs(t, cueBin, showing) {
				var reads, commands []string
				for _, slice := range exportedSlices(doc) {
					for _, appearance := range objectsUnder(slice, "shows") {
						if read, states := appearance["reads"].([]any); states {
							for _, view := range read {
								reads = append(reads, view.(string))
							}
						}
						if issued, issues := appearance["command"].([]any); issues {
							for _, command := range issued {
								commands = append(commands, command.(string))
							}
						}
					}
				}

				require.Equal(t, test.ScreenLibraryLendingAppearanceReads, reads, "%s export", format)
				require.Equal(t, test.ScreenLibraryLendingAppearanceCommands, commands, "%s export", format)
			}
		})

		t.Run("CUE and JSON exports agree on the comments of a screen and of a shows block", func(t *testing.T) {
			requireBothFormatsAgree(t, lookupCue(t), &ast.Model{
				Name:    "Shop",
				Screens: []*ast.Screen{{Comments: []*ast.Comment{{Text: "# Where a shopper pays"}}, Name: "CheckoutPage"}},
				Contexts: []*ast.Context{{
					Name: "Shop",
					Slices: []*ast.Slice{{
						Name: "Apply Discount",
						Appearances: []*ast.Appearance{{
							Comments: []*ast.Comment{{Text: "# The shopper enters a code"}},
							Screen:   "CheckoutPage",
						}},
					}},
				}},
			})
		})

		t.Run("CUE and JSON exports agree on the invariants a model declares", func(t *testing.T) {
			requireBothFormatsAgree(t, lookupCue(t), test.InvariantLibraryLendingModel(t))
		})

		t.Run("CUE and JSON exports agree on the specs a model states", func(t *testing.T) {
			requireBothFormatsAgree(t, lookupCue(t), test.SpecLibraryLendingModel(t))
		})

		t.Run("CUE and JSON exports agree on the payloads a model states", func(t *testing.T) {
			cueBin := lookupCue(t)
			stating := test.PayloadLibraryLendingModel(t)

			requireBothFormatsAgree(t, cueBin, stating)

			for format, doc := range exportedDocs(t, cueBin, stating) {
				require.Equal(t, payloadLibraryLendingSpecs, specsByOwner(doc), "%s export", format)
			}
		})

		t.Run("a payload value CUE spells differently from emod is written so CUE reads it back", func(t *testing.T) {
			tests := []struct {
				name  string
				value string
				kind  ast.LiteralKind
				want  any
			}{
				{name: "a backslash CUE would otherwise read as an escape", value: `C:\hotel\rates`, kind: ast.StringLiteral, want: `C:\hotel\rates`},
				{name: "a tab", value: "two\tcolumns", kind: ast.StringLiteral, want: "two\tcolumns"},
				{name: "a double quote, which no emod source can hold", value: `the "quiet" room`, kind: ast.StringLiteral, want: `the "quiet" room`},
				{name: "a leading zero, which is no CUE integer", value: "007", kind: ast.IntegerLiteral, want: float64(7)},
				{name: "a trailing zero", value: "12.50", kind: ast.DecimalLiteral, want: 12.5},
				{name: "a zero ahead of an exponent", value: "0e5", kind: ast.IntegerLiteral, want: float64(0)},
			}

			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					cueBin := lookupCue(t)
					model := modelStatingPayload(tc.value, tc.kind)

					// cue export fails outright on a document CUE cannot read,
					// so decoding at all is half the assertion.
					doc := exportedCUEDoc(t, cueBin, model)

					require.Equal(t, tc.want, payloadOf(t, doc, "Borrow Copy", "borrows a copy")["shelfMark"])
					requireConformsToSchema(t, cueBin, model)
				})
			}
		})

		t.Run("CUE and JSON exports agree on the slice-pattern fixture with all four outcomes", func(t *testing.T) {
			cueBin := lookupCue(t)

			requireBothFormatsAgree(t, cueBin, test.SlicePatternLibraryLendingModel(t))

			docs := exportedDocs(t, cueBin, test.SlicePatternLibraryLendingModel(t))
			for format, doc := range docs {
				require.Equal(t, slicePatternLibraryLendingSpecs, specsByOwner(doc), "%s export", format)
			}
		})

		t.Run("CUE and JSON exports agree on the view each automation reads", func(t *testing.T) {
			cueBin := lookupCue(t)
			reading := test.AutomationReadsLibraryLendingModel(t)

			requireBothFormatsAgree(t, cueBin, reading)

			docs := exportedDocs(t, cueBin, reading)
			for format, doc := range docs {
				require.Equal(t, libraryLendingAutomationReads, automationReadsByOwner(doc), "%s export", format)
			}
			require.ElementsMatch(t, namesCarrying(libraryLendingAutomationReads, "reads"),
				positionedAutomationReads(docs[jsonFormat]),
				"the automation that reads no view is filed no position to read it from either")
		})

		t.Run("CUE and JSON exports agree on the event each automation activates on", func(t *testing.T) {
			cueBin := lookupCue(t)
			activated := test.AutomationReadsLibraryLendingModel(t)

			require.Equal(t, test.AutomationReadsLibraryLendingActivationEvents,
				test.DeclaredActivationEvents(activated),
				"the model has to activate on an event in both slice homes, or the comparisons below say nothing")

			for format, doc := range exportedDocs(t, cueBin, activated) {
				require.Equal(t, test.AutomationReadsLibraryLendingActivationEvents,
					exportedActivationEvents(doc), "%s export", format)
			}
		})

		t.Run("CUE and JSON exports agree on the schedule each automation runs on and on the events the rest activate on", func(t *testing.T) {
			cueBin := lookupCue(t)
			scheduled := test.AutomationScheduleLibraryLendingModel(t)

			require.Equal(t, test.AutomationScheduleLibraryLendingSchedules,
				test.DeclaredSchedules(scheduled),
				"the model has to run on a schedule in both slice homes, or the comparisons below say nothing")

			requireBothFormatsAgree(t, cueBin, scheduled)

			for format, doc := range exportedDocs(t, cueBin, scheduled) {
				require.Equal(t, test.AutomationScheduleLibraryLendingSchedules,
					exportedSchedules(doc), "%s export", format)
				require.Equal(t, test.AutomationScheduleLibraryLendingActivationEvents,
					exportedActivationEvents(doc), "%s export", format)
			}
		})

		t.Run("the schedule keys reach neither export of a model whose automations activate on events instead", func(t *testing.T) {
			cueBin := lookupCue(t)
			scheduled := test.AutomationScheduleLibraryLendingModel(t)
			activated := test.AutomationReadsLibraryLendingModel(t)

			require.Equal(t, test.AutomationScheduleLibraryLendingSchedules, test.DeclaredSchedules(scheduled),
				"the scheduled model has to state a cadence, or finding the keys nowhere proves nothing")
			require.Empty(t, test.DeclaredSchedules(activated),
				"the model read back for absence must state no cadence of its own")

			scheduleKeys := []string{"every", "every_position"}
			scheduledDocs := exportedDocs(t, cueBin, scheduled)
			require.ElementsMatch(t, scheduleKeys, textAnywhere(scheduledDocs[jsonFormat], scheduleKeys))
			require.Equal(t, []string{"every"}, textAnywhere(scheduledDocs[cueFormat], scheduleKeys),
				"the CUE export carries no positions, so the value key is the only one there to find")

			for format, doc := range exportedDocs(t, cueBin, activated) {
				require.Empty(t, textAnywhere(doc, scheduleKeys), "%s export", format)
			}
		})

		// A field states its own type under the same key, so the absence has to
		// be read off the event objects rather than searched for in the bytes.
		t.Run("an event binding no wire type carries no type key at all, not one holding the empty string", func(t *testing.T) {
			cueBin := lookupCue(t)
			unfeatured := test.HotelReservationModel(t)

			require.Empty(t, test.DeclaredWireTypes(unfeatured),
				"the unfeatured witness must bind no wire type, or it cannot witness the absent key")

			for format, doc := range exportedDocs(t, cueBin, unfeatured) {
				events := exportedEvents(doc)
				require.NotEmpty(t, events, "%s export: a document holding no event witnesses nothing", format)
				for _, event := range events {
					_, carried := event["type"]
					require.False(t, carried,
						"%s export: event %v carries the key its model never bound", format, event["name"])
				}
			}
		})

		t.Run("an event files its wire type after the prefix it shares with every sibling and ahead of its own values", func(t *testing.T) {
			at := func(line int) ast.Position {
				return ast.Position{Filename: "test.emod", Line: line, Column: 5}
			}
			model := &ast.Model{
				Name: "Test",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Slices: []*ast.Slice{{
						Name: "S",
						Events: []*ast.Event{{
							Name:            "Evt",
							NamePos:         at(3),
							Description:     "The fact the decision leaves behind",
							WireType:        "com.acme.full.evt",
							Source:          "external",
							SourcePos:       at(5),
							ExternalName:    "Provider",
							ExternalNamePos: at(6),
							OpenPos:         at(3),
							ClosePos:        at(9),
							Comments:        []*ast.Comment{{Text: "why it matters"}},
							Fields:          []*ast.Field{{Name: "id", Type: "string"}},
						}},
						Views: []*ast.View{{
							Name:        "MyView",
							NamePos:     at(11),
							Description: "What the person reads before deciding",
							OpenPos:     at(11),
							ClosePos:    at(15),
							Comments:    []*ast.Comment{{Text: "why it matters"}},
							Fields:      []*ast.Field{{Name: "id", Type: "string"}},
						}},
					}},
				}},
			}

			raw, err := export.ExportJSON(model)
			require.NoError(t, err)

			keyOrder := emittedKeyOrder(t, raw)
			require.Equal(t, []string{
				"name", "description", "position", "source_position", "external_name_position",
				"open_position", "close_position", "comments",
				"type", "source", "external_name", "fields",
			}, keyOrder["Evt"])
			require.Equal(t, []string{
				"name", "description", "position",
				"open_position", "close_position", "comments",
				"fields",
			}, keyOrder["MyView"],
				"the wire type joins an event's own values; the prefix it shares with every sibling is unchanged")
		})

		t.Run("both exports carry the image of each screen that states one, in declaration order", func(t *testing.T) {
			cueBin := lookupCue(t)
			imaged := test.ScreenImageLibraryLendingModel(t)

			require.Equal(t, test.ScreenImageLibraryLendingImages, test.DeclaredScreenImages(imaged),
				"the model has to state images, or the comparisons below say nothing")

			requireBothFormatsAgree(t, cueBin, imaged)

			for format, doc := range exportedDocs(t, cueBin, imaged) {
				require.Equal(t, test.ScreenImageLibraryLendingImages, statedUnder(objectsUnder(doc, "screens"), "image"), "%s export", format)
			}
		})

		t.Run("the image key reaches neither export of a model with no image", func(t *testing.T) {
			cueBin := lookupCue(t)
			imaged := test.ScreenImageLibraryLendingModel(t)
			plain := test.WithoutScreenImages(imaged)

			require.Equal(t, test.ScreenImageLibraryLendingImages, test.DeclaredScreenImages(imaged),
				"the model has to state images, or finding the key nowhere proves nothing")
			require.Empty(t, test.DeclaredScreenImages(plain))

			requireBothFormatsAgree(t, cueBin, plain)

			for format, doc := range exportedDocs(t, cueBin, plain) {
				require.Empty(t, statedUnder(objectsUnder(doc, "screens"), "image"), "%s export", format)
				require.Empty(t, textAnywhere(doc, test.ScreenImageLibraryLendingImages), "%s export", format)
			}
		})

		t.Run("both exports carry every wire type a model binds, including the event a translation nests", func(t *testing.T) {
			cueBin := lookupCue(t)
			binding := test.WireTypeLibraryLendingModel(t)

			require.Equal(t, test.WireTypeLibraryLendingWireTypes, test.DeclaredWireTypes(binding),
				"the model has to bind wire types in both slice homes, or the comparisons below say nothing")

			requireBothFormatsAgree(t, cueBin, binding)

			for format, doc := range exportedDocs(t, cueBin, binding) {
				require.Equal(t, test.WireTypeLibraryLendingWireTypes, exportedWireTypes(doc), "%s export", format)
			}
		})

		t.Run("the wire type key reaches neither export of a model binding none", func(t *testing.T) {
			cueBin := lookupCue(t)
			binding := test.WireTypeLibraryLendingModel(t)
			unbound := test.WithoutWireTypes(binding)

			require.Equal(t, test.WireTypeLibraryLendingWireTypes, test.DeclaredWireTypes(binding),
				"the model has to bind wire types, or finding the key nowhere proves nothing")
			require.Empty(t, test.DeclaredWireTypes(unbound),
				"the twin has to lose the wire types of both slice homes and of the nested event")

			requireBothFormatsAgree(t, cueBin, unbound)

			bound := exportedDocs(t, cueBin, binding)
			require.Equal(t, test.WireTypeLibraryLendingWireTypes,
				textAnywhere(bound[jsonFormat], test.WireTypeLibraryLendingWireTypes))

			for format, doc := range exportedDocs(t, cueBin, unbound) {
				require.Empty(t, exportedWireTypes(doc), "%s export", format)
				require.Empty(t, textAnywhere(doc, test.WireTypeLibraryLendingWireTypes), "%s export", format)
			}
		})

		t.Run("both exports carry every delay a model states, beside the activation events and schedules of the same document", func(t *testing.T) {
			cueBin := lookupCue(t)
			delaying := test.AutomationDelayLibraryLendingModel(t)

			require.Equal(t, test.AutomationDelayLibraryLendingDelays, test.DeclaredDelays(delaying),
				"the model has to state delays in both slice homes, or the comparisons below say nothing")

			requireBothFormatsAgree(t, cueBin, delaying)

			for format, doc := range exportedDocs(t, cueBin, delaying) {
				require.Equal(t, test.AutomationDelayLibraryLendingDelays, exportedDelays(doc), "%s export", format)
				require.Equal(t, test.DeclaredActivationEvents(delaying), exportedActivationEvents(doc), "%s export", format)
				require.Equal(t, test.DeclaredSchedules(delaying), exportedSchedules(doc), "%s export", format)
			}
		})

		t.Run("the delay key reaches neither export of a model whose automations state none", func(t *testing.T) {
			cueBin := lookupCue(t)
			delaying := test.AutomationDelayLibraryLendingModel(t)
			undelayed := test.AutomationScheduleLibraryLendingModel(t)

			require.Equal(t, test.AutomationDelayLibraryLendingDelays, test.DeclaredDelays(delaying),
				"the delayed model has to state delays, or finding the key nowhere proves nothing")
			require.Empty(t, test.DeclaredDelays(undelayed),
				"the undelayed model has to state none, or it is not the witness this compares against")

			requireBothFormatsAgree(t, cueBin, undelayed)

			for format, doc := range exportedDocs(t, cueBin, delaying) {
				require.Equal(t, test.AutomationDelayLibraryLendingDelays, exportedDelays(doc), "%s export", format)
			}
			for format, doc := range exportedDocs(t, cueBin, undelayed) {
				require.Empty(t, exportedDelays(doc), "%s export", format)
				require.Empty(t, textAnywhere(doc, test.AutomationDelayLibraryLendingDelays), "%s export", format)
			}
		})

		t.Run("a wire type carrying characters both formats escape round-trips its exact text", func(t *testing.T) {
			cueBin := lookupCue(t)
			model := &ast.Model{
				Name: "Awkward",
				Contexts: []*ast.Context{{
					Name: "Ctx",
					Aggregates: []*ast.Aggregate{{
						Name: "Agg",
						Slices: []*ast.Slice{{
							Name:   "S",
							Events: []*ast.Event{{Name: "Evt", WireType: awkwardText}},
						}},
					}},
				}},
			}

			requireBothFormatsAgree(t, cueBin, model)

			for format, doc := range exportedDocs(t, cueBin, model) {
				require.Equal(t, []string{awkwardText}, exportedWireTypes(doc), "%s export", format)
			}
		})

		t.Run("an automation reading no view reaches neither export, while its slice's shows block still reads one", func(t *testing.T) {
			cueBin := lookupCue(t)
			reading := test.AutomationReadsLibraryLendingModel(t)
			unread := test.WithoutAutomationReads(reading)

			require.Equal(t, test.AutomationReadsLibraryLendingViewNames, test.DeclaredAutomationReads(reading),
				"the model has to read a view in both slice homes, or the comparisons below say nothing")
			require.Empty(t, test.DeclaredAutomationReads(unread),
				"the twin has to lose the reads of both slice homes, or a home it kept answers the comparisons below")

			requireBothFormatsAgree(t, cueBin, unread)

			readingNoView := automationsReadingNoView(libraryLendingAutomationReads)
			readingShows := map[string][]any{"Borrow Copy": {"MemberLoansView"}}
			docs := exportedDocs(t, cueBin, unread)
			for format, doc := range docs {
				require.Equal(t, readingNoView, automationReadsByOwner(doc), "%s export", format)
				require.Equal(t, readingShows, showsReadsByOwner(doc), "%s export", format)
			}
			require.Empty(t, positionedAutomationReads(docs[jsonFormat]))
		})

		t.Run("an automation reading no view leaves the translation beside it still reading one", func(t *testing.T) {
			cueBin := lookupCue(t)
			owner := "Chase Overdue Copy"
			reading := &ast.Model{
				Name: "Lending",
				Contexts: []*ast.Context{{
					Name: "Lending",
					Slices: []*ast.Slice{{
						Name: owner,
						Automations: []*ast.Automation{{
							Name:    "RecallOverdueCopy",
							OnEvent: "CopyBorrowed",
							Reads:   "MemberLoansView",
							Command: "RecallCopy",
						}},
						Translations: []*ast.Translation{{
							Name:           "AcknowledgeOverdueNotice",
							ExternalSystem: "NoticeGateway",
							Reads:          "MemberLoansView",
							Command:        "CloseOverdueNotice",
						}},
					}},
				}},
			}
			unread := test.WithoutAutomationReads(reading)

			require.Equal(t, []string{"MemberLoansView"}, test.DeclaredAutomationReads(reading))
			require.Empty(t, test.DeclaredAutomationReads(unread),
				"the twin has to lose what its automation reads, or the comparisons below say nothing")

			readingTranslation := map[string][]map[string]any{
				owner: {{"name": "AcknowledgeOverdueNotice", "reads": "MemberLoansView"}},
			}
			requireReadsOf := func(model *ast.Model, automations map[string][]map[string]any) {
				for format, doc := range exportedDocs(t, cueBin, model) {
					require.Equal(t, automations, automationReadsByOwner(doc), "%s export", format)
					require.Equal(t, readingTranslation, translationReadsByOwner(doc), "%s export", format)
				}
			}

			requireReadsOf(reading, map[string][]map[string]any{
				owner: {{"name": "RecallOverdueCopy", "reads": "MemberLoansView"}},
			})
			requireReadsOf(unread, map[string][]map[string]any{
				owner: {{"name": "RecallOverdueCopy"}},
			})
		})
	})

	t.Run("examples/all_patterns.emod", func(t *testing.T) {
		t.Run("exports to JSON and CUE with the shows block under its slice", func(t *testing.T) {
			cueBin := lookupCue(t)

			source, err := os.ReadFile("../../examples/all_patterns.emod")
			require.NoError(t, err)

			model, diagnostics := oracle.Parse(string(source), "examples/all_patterns.emod")
			require.Empty(t, diagnostics)

			for format, doc := range exportedDocs(t, cueBin, model) {
				reserveSlice := sliceNamed(t, doc, "Reserve a Room")
				require.NotNil(t, reserveSlice, "%s export", format)
				require.Equal(t, []any{map[string]any{
					"screen":  "ReservationForm",
					"reads":   []any{"AvailableRoomsView"},
					"command": []any{"ReserveRoom"},
				}}, withoutPositions(reserveSlice["shows"]), "%s export", format)
				require.NotContains(t, reserveSlice, "trigger", "%s export", format)
			}
		})
	})
}

// sliceNamed returns the slice with the given name from a decoded model document.
func sliceNamed(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()

	for _, context := range objectsUnder(doc, "contexts") {
		for _, aggregate := range objectsUnder(context, "aggregates") {
			for _, slice := range objectsUnder(aggregate, "slices") {
				if slice["name"] == name {
					return slice
				}
			}
		}
	}
	return nil
}

// findNodeByType finds a diagram node by its type field in a nodes array.
func findNodeByType(nodes []any, typ string) map[string]any {
	matched := nodesOfType(nodes, typ)
	if len(matched) == 0 {
		return nil
	}
	return matched[0]
}

func sortedKeysOf(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	return keys
}

// nodesOfType keeps the diagram nodes of one type, in the order the exporter
// emitted them.
func nodesOfType(nodes []any, typ string) []map[string]any {
	var matched []map[string]any
	for _, n := range nodes {
		node := n.(map[string]any)
		if node["type"] == typ {
			matched = append(matched, node)
		}
	}
	return matched
}

// lookupCue returns the cue binary to shell out to, skipping the test when the
// tool is not installed. The subtests that use it check generated CUE against
// the real schema, which needs the actual compiler rather than a stand-in.
func lookupCue(t *testing.T) string {
	t.Helper()
	cueBin, err := exec.LookPath("cue")
	if err != nil {
		t.Skip("cue not installed; skipping schema conformance check")
	}
	return cueBin
}

// exportedCUEDoc exports model as CUE and decodes it with the cue tool, so the
// assertions run against the structure a consumer would read rather than the
// text layout.
func exportedCUEDoc(t *testing.T, cueBin string, model *ast.Model) map[string]any {
	t.Helper()

	raw, err := export.ExportCUE(model)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(cueExportJSON(t, cueBin, raw), &doc))

	return doc
}

// cueExportJSON converts exported CUE into JSON using the cue tool.
func cueExportJSON(t *testing.T, cueBin string, cueSource []byte) []byte {
	t.Helper()

	path := filepath.Join(t.TempDir(), "exported.cue")
	require.NoError(t, os.WriteFile(path, cueSource, 0644))

	out, err := exec.Command(cueBin, "export", path, "--out", "json").CombinedOutput()
	require.NoError(t, err, "cue export failed: %s\nCUE input:\n%s", out, cueSource)

	return out
}

func firstOf(t *testing.T, parent map[string]any, field string) map[string]any {
	t.Helper()

	items, ok := parent[field].([]any)
	require.True(t, ok && len(items) > 0, "no %s in %v", field, parent)

	return items[0].(map[string]any)
}

func firstSliceOf(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()

	context := firstOf(t, doc, "contexts")
	aggregate := firstOf(t, context, "aggregates")

	return firstOf(t, aggregate, "slices")
}

// buildFullModel returns a model with all node types populated, each carrying a
// distinct description so a description filed under the wrong construct shows up
// as a mismatch rather than passing unnoticed.
func buildFullModel() *ast.Model {
	return &ast.Model{
		Name:        "Full",
		Description: "How the whole system earns its keep",
		Screens:     []*ast.Screen{{Name: "Form", Description: "Where the decision starts"}},
		Contexts: []*ast.Context{
			{
				Name:        "Ctx",
				Description: "The language boundary the model lives inside",
				Aggregates: []*ast.Aggregate{
					{
						Name:        "Agg",
						Description: "The thing decisions are made about",
						Slices: []*ast.Slice{
							{
								Name:        "S",
								Description: "One decision and everything it needs",
								Appearances: []*ast.Appearance{{Screen: "Form", Reads: []string{"V"}, Commands: []string{"Cmd"}}},
								Commands: []*ast.Command{
									{
										Name:        "Cmd",
										Description: "The request the person makes",
										Fields:      []*ast.Field{{Name: "id", Type: "string"}},
									},
								},
								Events: []*ast.Event{
									{
										Name:         "Evt",
										Description:  "The fact the decision leaves behind",
										WireType:     "com.acme.full.evt",
										Source:       "external",
										ExternalName: "Provider",
									},
								},
								Views: []*ast.View{
									{
										Name:        "MyView",
										Description: "What the person reads before deciding",
										Subscribes:  []string{"Evt"},
									},
								},
								Automations: []*ast.Automation{
									{
										Name:        "Auto",
										Description: "The decision nobody has to make by hand",
										OnEvent:     "Evt",
										Command:     "DoIt",
									},
								},
								Translations: []*ast.Translation{
									{
										Name:           "Trans",
										Description:    "How a partner's words become ours",
										ExternalSystem: "Partner API",
										Reads:          "MyView",
										Command:        "Cmd",
										Event: &ast.Event{
											Name:        "PartnerEvt",
											Description: "The fact a partner reported",
											WireType:    "com.acme.full.partner-evt",
										},
									},
								},
								Flows: []*ast.Flow{
									{CommandName: "Cmd", EventName: "Evt"},
								},
							},
						},
					},
				},
			},
		},
	}
}

// awkwardText mixes the characters both formats have to escape with text
// outside ASCII. It stands for any opaque string an author may write, not for a
// description in particular: the exporters escape a description and a wire type
// through the same path.
const awkwardText = `Guest said "hold it" \ paid 50% — café`

func awkwardlyDescribedModel() *ast.Model {
	return &ast.Model{
		Name:        "Awkward",
		Description: awkwardText,
		Contexts: []*ast.Context{{
			Name: "Ctx",
			Aggregates: []*ast.Aggregate{{
				Name: "Agg",
				Slices: []*ast.Slice{{
					Name: "S",
					Events: []*ast.Event{{
						Name:        "Evt",
						Description: awkwardText,
					}},
				}},
			}},
		}},
	}
}

// describedHotelReservationNodeDescriptions is the prose a diagram document of
// test.DescribedHotelReservation files by node label: the description every
// construct states, plus a second copy of the translation event's, because the
// exporter draws that event a node of its own beside nesting it in the
// translation, and a second copy of the screen's on the node of the shows block
// that shows it.
func describedHotelReservationNodeDescriptions() map[string]string {
	byLabel := maps.Clone(test.DescribedHotelReservationDescriptions)
	byLabel["BookingImported"] = "A partner site reported a booking"
	byLabel["ReservationForm shows"] = "The booking form on the public site"
	return byLabel
}

// commentedLibraryLendingModel comments a construct of every kind a node is
// drawn for, in both homes a slice has, and comments the model itself, which no
// node stands for.
func commentedLibraryLendingModel() *ast.Model {
	return &ast.Model{
		Name:     "Library Lending",
		Comments: []*ast.Comment{{Text: "# The lending side of the library"}},
		Screens: []*ast.Screen{{
			Name:     "LendingDesk",
			Comments: []*ast.Comment{{Text: "# The terminal at the front of the library"}},
		}},
		Contexts: []*ast.Context{{
			Name:     "Lending",
			Comments: []*ast.Comment{{Text: "# Everything the library knows about a copy leaving the building"}},
			Aggregates: []*ast.Aggregate{{
				Name:     "Loan",
				Comments: []*ast.Comment{{Text: "# One copy held by one member over one date range"}},
				Slices: []*ast.Slice{{
					Name:     "Borrow Copy",
					Comments: []*ast.Comment{{Text: "# A member takes a copy off the shelf"}},
					Appearances: []*ast.Appearance{{
						Screen:   "LendingDesk",
						Comments: []*ast.Comment{{Text: "# The desk terminal the librarian types into"}},
					}},
					Commands: []*ast.Command{{
						Name: "BorrowCopy",
						Comments: []*ast.Comment{
							{Text: "# Ask the library to hand a copy over"},
							{Text: "# The deposit is taken at the desk, not here"},
						},
					}},
					Events: []*ast.Event{{
						Name:     "CopyBorrowed",
						Comments: []*ast.Comment{{Text: "# A copy left the building"}},
					}},
					Views: []*ast.View{{
						Name:     "AvailableCopiesView",
						Comments: []*ast.Comment{{Text: "# Every copy still on the shelf"}},
					}},
					Automations: []*ast.Automation{{
						Name:     "RecallOverdueCopy",
						Comments: []*ast.Comment{{Text: "# Chases a copy nobody brought back"}},
					}},
				}},
			}},
			Slices: []*ast.Slice{{
				Name:     "Import Partner Loan",
				Comments: []*ast.Comment{{Text: "# A partner branch reports a loan of its own"}},
				Translations: []*ast.Translation{{
					Name:     "PartnerLoanImport",
					Comments: []*ast.Comment{{Text: "# Restates a partner branch's notice in the library's own language"}},
					Event: &ast.Event{
						Name:     "PartnerLoanImported",
						Comments: []*ast.Comment{{Text: "# A partner branch reported a loan"}},
					},
				}},
			}},
		}},
	}
}

// commentedLibraryLendingNodeComments is the prose a diagram document of
// commentedLibraryLendingModel files by node label: the comments every construct
// carries, plus a second copy of the translation event's, because the exporter
// draws that event a node of its own beside nesting it in the translation. The
// model's own comment is left out — it belongs to no node.
func commentedLibraryLendingNodeComments() map[string][]string {
	return map[string][]string{
		"Lending":                 {"# Everything the library knows about a copy leaving the building"},
		"Loan":                    {"# One copy held by one member over one date range"},
		"Borrow Copy":             {"# A member takes a copy off the shelf"},
		"LendingDesk":             {"# The terminal at the front of the library"},
		"LendingDesk shows":       {"# The desk terminal the librarian types into"},
		"BorrowCopy":              {"# Ask the library to hand a copy over", "# The deposit is taken at the desk, not here"},
		"CopyBorrowed":            {"# A copy left the building"},
		"AvailableCopiesView":     {"# Every copy still on the shelf"},
		"RecallOverdueCopy":       {"# Chases a copy nobody brought back"},
		"Import Partner Loan":     {"# A partner branch reports a loan of its own"},
		"PartnerLoanImport":       {"# Restates a partner branch's notice in the library's own language"},
		"PartnerLoanImport event": {"# A partner branch reported a loan"},
		"PartnerLoanImported":     {"# A partner branch reported a loan"},
	}
}

// keywordFieldsByOwner transcribes what test.KeywordFieldSearchCatalog declares,
// so an export is read back against the source an author wrote rather than
// against another export of it.
var keywordFieldsByOwner = map[string][]map[string]any{
	"DefineSavedSearch": {
		{"name": "model", "type": "string", "modifier": "required"},
		{"name": "source", "type": "string", "modifier": "required"},
		{"name": "where", "type": "string", "modifier": "required"},
		{"name": "and", "type": "string"},
		{"name": "not", "type": "string"},
		{"name": "fields", "type": "string", "modifier": "required"},
		{"name": "description", "type": "string", "modifier": "optional"},
	},
	"SavedSearchDefined": {
		{"name": "searchId", "type": "string", "modifier": "required"},
		{"name": "model", "type": "string", "modifier": "required"},
		{"name": "source", "type": "string", "modifier": "required"},
		{"name": "where", "type": "string", "modifier": "required"},
		{"name": "events", "type": "string", "modifier": "required"},
		{"name": "tag", "type": "string", "modifier": "required"},
		{"name": "emod", "type": "string"},
		{"name": "description", "type": "string", "modifier": "required"},
		{"name": "definedAt", "type": "date", "modifier": "required"},
	},
	"SavedSearchesView": {
		{"name": "searchId", "type": "string", "modifier": "required"},
		{"name": "description", "type": "string", "modifier": "required"},
		{"name": "tag", "type": "string", "modifier": "required"},
		{"name": "model", "type": "string"},
		{"name": "where", "type": "string", "modifier": "required"},
		{"name": "matches", "type": "int", "modifier": "required"},
	},
	"ShareSavedSearch": {
		{"name": "searchId", "type": "string", "modifier": "required"},
		{"name": "tag", "type": "string", "modifier": "required"},
	},
	"ImportVendorSearch": {
		{"name": "source", "type": "string", "modifier": "required"},
	},
	"VendorSearchImported": {
		{"name": "vendorSearchId", "type": "string", "modifier": "required"},
		{"name": "source", "type": "string", "modifier": "required"},
		{"name": "emod", "type": "string", "modifier": "required"},
		{"name": "where", "type": "string", "modifier": "required"},
		{"name": "tag", "type": "string"},
		{"name": "model", "type": "string", "modifier": "required"},
	},
}

// libraryLendingInvariants transcribes what test.InvariantLibraryLending
// declares, so an export is read back against the source an author wrote rather
// than against another export of it. Only the two scopes that declare an
// invariant appear: the plain context above the aggregate declares none, and
// must therefore inherit none.
var libraryLendingInvariants = map[string][]map[string]any{
	"Loan": {
		{"name": "OneCopyPerLoan", "statement": "A loan covers exactly one copy of one title"},
		{"name": "FiveCopiesPerMember", "statement": "A member holds at most five copies at one time"},
	},
	"Reading Room": {
		{"name": "OneReaderPerDesk", "statement": "A desk seats at most one reader at any moment"},
		{"name": "OneDeskPerReader", "statement": "A reader holds at most one desk for the length of a session"},
		{"name": "DeskFreeAtClosing", "statement": "No desk stays claimed past the closing hour"},
	},
}

func libraryLendingInvariantText() []string {
	var text []string
	for _, invariants := range libraryLendingInvariants {
		for _, invariant := range invariants {
			text = append(text, invariant["name"].(string), invariant["statement"].(string))
		}
	}
	return text
}

// slicePatternLibraryLendingSpecs transcribes the scenarios
// test.SlicePatternLibraryLending states, filed under the slice that states each
// and naming the outcome each then declares, so an export is read back against
// the source an author wrote rather than against another export of it. Both
// homes a slice has appear — nested in an aggregate and declared directly on a
// DCB-mode context — and every one of the four outcomes is present.
var slicePatternLibraryLendingSpecs = map[string][]map[string]any{
	"Borrow Copy": {
		{
			"name": "borrows a copy no one holds",
			"when": map[string]any{"name": "BorrowCopy"},
			"then": map[string]any{"events": []any{map[string]any{"name": "CopyBorrowed"}}},
		},
		{
			"name": "refuses a copy already on loan",
			"when": map[string]any{"name": "BorrowCopy"},
			"then": map[string]any{"rejected": "OneCopyPerLoan"},
		},
		{
			"name":  "borrows a copy the member before returned",
			"given": []any{map[string]any{"name": "CopyBorrowed"}, map[string]any{"name": "CopyReturned"}},
			"when":  map[string]any{"name": "BorrowCopy"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "CopyBorrowed"}}},
		},
	},
	"Review Member Loans": {
		{
			"name": "lists the loans a member holds",
			"then": map[string]any{"view": "MemberLoansView"},
		},
	},
	"Chase Overdue Copy": {
		{
			"name": "reminds a member when a copy becomes due",
			"when": map[string]any{"name": "CopyBorrowed"},
			"then": map[string]any{"command": "RemindMember"},
		},
		{
			"name": "sanctions a member's loan",
			"when": map[string]any{"name": "RemindMember"},
			"then": map[string]any{"events": []any{map[string]any{"name": "MemberReminded"}}},
		},
		{
			"name":  "refuses to remind a member with no overdue loans",
			"given": []any{map[string]any{"name": "MemberReminded"}},
			"when":  map[string]any{"name": "RemindMember"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Sweep Overdue Loans": {
		{
			"name": "recalls copies that are overdue",
			"then": map[string]any{"command": "RecallCopy"},
		},
		{
			"name": "calls in a copy before its due date",
			"when": map[string]any{"name": "RecallCopy"},
			"then": map[string]any{"events": []any{map[string]any{"name": "CopyRecalled"}}},
		},
		{
			"name":  "refuses to recall a copy already returned",
			"given": []any{map[string]any{"name": "CopyReturned"}},
			"when":  map[string]any{"name": "RecallCopy"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Return Copy": {
		{
			"name": "returns a loaned copy to the library",
			"when": map[string]any{"name": "ReturnCopy"},
			"then": map[string]any{"events": []any{map[string]any{"name": "CopyReturned"}}},
		},
		{
			"name":  "refuses to return a copy already returned",
			"given": []any{map[string]any{"name": "CopyReturned"}},
			"when":  map[string]any{"name": "ReturnCopy"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Claim Desk": {
		{
			"name": "seats a reader at a free desk",
			"when": map[string]any{"name": "ClaimDesk"},
			"then": map[string]any{"events": []any{map[string]any{"name": "DeskClaimed"}}},
		},
		{
			"name":  "refuses a desk another reader is seated at",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ClaimDesk"},
			"then":  map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
	"Import External Desk Booking": {
		{
			"name":  "imports a desk booking from an external system",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ImportExternalDeskBooking"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "ExternalDeskBookingImported"}}},
		},
		{
			"name":  "refuses to import a booking for an occupied desk",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ImportExternalDeskBooking"},
			"then":  map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
}

// libraryLendingSpecs transcribes the scenarios test.SpecLibraryLending states,
// filed under the slice that states each, so an export is read back against the
// source an author wrote rather than against another export of it. Both homes a
// slice has appear — "Borrow Copy" and "Return Copy" sit in an aggregate,
// "Claim Desk" and "Release Desk" are declared directly on a DCB context — and
// the one slice that states no scenario is absent, so a spec cannot be inherited
// by a sibling. The two specs that state no history spell it the same way: one
// was written with no given at all, the other with an empty given list.
var libraryLendingSpecs = map[string][]map[string]any{
	"Borrow Copy": {
		{
			"name": "borrows a copy no one holds",
			"when": map[string]any{"name": "BorrowCopy"},
			"then": map[string]any{"events": []any{map[string]any{"name": "CopyBorrowed"}}},
		},
		{
			"name":  "borrows a copy the member before returned",
			"given": []any{map[string]any{"name": "CopyBorrowed"}, map[string]any{"name": "CopyReturned"}},
			"when":  map[string]any{"name": "BorrowCopy"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "CopyBorrowed"}}},
		},
		{
			"name":  "refuses a copy already on loan",
			"given": []any{map[string]any{"name": "CopyBorrowed"}},
			"when":  map[string]any{"name": "BorrowCopy"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Return Copy": {
		{
			"name":  "returns a copy the member holds",
			"given": []any{map[string]any{"name": "CopyBorrowed"}},
			"when":  map[string]any{"name": "ReturnCopy"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "CopyReturned"}}},
		},
		{
			"name":  "refuses to return a copy the member no longer holds",
			"given": []any{map[string]any{"name": "CopyBorrowed"}},
			"when":  map[string]any{"name": "ReturnCopy"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Claim Desk": {
		{
			"name": "seats a reader at a free desk",
			"when": map[string]any{"name": "ClaimDesk"},
			"then": map[string]any{"events": []any{map[string]any{"name": "DeskClaimed"}}},
		},
		{
			"name":  "refuses a desk another reader is seated at",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ClaimDesk"},
			"then":  map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
	"Release Desk": {
		{
			"name":  "frees the desk its reader is seated at",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ReleaseDesk"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "DeskReleased"}}},
		},
		{
			"name":  "refuses to free a desk already empty",
			"given": []any{map[string]any{"name": "DeskClaimed"}},
			"when":  map[string]any{"name": "ReleaseDesk"},
			"then":  map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
}

// payloadLibraryLendingSpecs transcribes the scenarios test.PayloadLibraryLending
// states as the document carries them, filed under the slice that states each.
// Every payload value is written as the JSON it lands as — a string as a string,
// a number as a number, true as a boolean — by hand rather than by running the
// exporter's own conversion, which would compare it against itself. The one loss
// the wire takes is a trailing zero: the source states lateFee as 12.50 and the
// document carries 12.5. A reference stating no payload carries a name and
// nothing else, and the leaf below requires the spec, reference and field names
// here to match test.PayloadLibraryLendingPayloads, so the two cannot drift.
var payloadLibraryLendingSpecs = map[string][]map[string]any{
	"Borrow Copy": {
		{
			"name": "borrows a copy no one holds",
			"when": map[string]any{"name": "BorrowCopy", "payload": []any{
				map[string]any{"name": "memberId", "value": "M-40817"},
				map[string]any{"name": "copyId", "value": "C-93204"},
				map[string]any{"name": "dueOn", "value": "2024-07-19"},
				map[string]any{"name": "shelfMark", "value": "AURELIA"},
			}},
			"then": map[string]any{"events": []any{
				map[string]any{"name": "CopyBorrowed", "payload": []any{
					map[string]any{"name": "loanId", "value": "7c9e6679-7425-40de-944b-e07fc1f90ae7"},
					map[string]any{"name": "borrowedAt", "value": "2024-07-05T14:32:00Z"},
					map[string]any{"name": "catalogueNumber", "value": float64(4821)},
					map[string]any{"name": "lateFee", "value": 12.5},
					map[string]any{"name": "expedited", "value": true},
				}},
			}},
		},
		{
			"name": "refuses a copy already on loan",
			"given": []any{
				map[string]any{"name": "CopyBorrowed", "payload": []any{
					map[string]any{"name": "copyId", "value": "C-93204"},
					map[string]any{"name": "expedited", "value": false},
				}},
				map[string]any{"name": "CopyReturned"},
			},
			"when": map[string]any{"name": "BorrowCopy", "payload": []any{
				map[string]any{"name": "copyId", "value": "C-93204"},
			}},
			"then": map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Return Copy": {
		{
			"name":  "returns a copy the member holds",
			"given": []any{map[string]any{"name": "CopyBorrowed"}},
			"when":  map[string]any{"name": "ReturnCopy"},
			"then":  map[string]any{"events": []any{map[string]any{"name": "CopyReturned"}}},
		},
		{
			"name":  "refuses to return a copy the member no longer holds",
			"given": []any{map[string]any{"name": "CopyBorrowed"}},
			"when":  map[string]any{"name": "ReturnCopy"},
			"then":  map[string]any{"rejected": "OneCopyPerLoan"},
		},
	},
	"Claim Desk": {
		{
			"name": "seats a reader at a desk its last reader released",
			"given": []any{map[string]any{"name": "DeskReleased", "payload": []any{
				map[string]any{"name": "deskId", "value": "D-5817"},
				map[string]any{"name": "releasedAt", "value": "2024-07-05T08:50:00Z"},
			}}},
			"when": map[string]any{"name": "ClaimDesk", "payload": []any{
				map[string]any{"name": "memberId", "value": "M-40817"},
				map[string]any{"name": "preferredZone", "value": "north gallery"},
			}},
			"then": map[string]any{"events": []any{
				map[string]any{"name": "DeskClaimed", "payload": []any{
					map[string]any{"name": "sessionId", "value": "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31"},
					map[string]any{"name": "claimedAt", "value": "2024-07-05T09:15:00Z"},
					map[string]any{"name": "quietZone", "value": true},
				}},
			}},
		},
		{
			"name": "refuses a desk another reader is seated at",
			"given": []any{map[string]any{"name": "DeskClaimed", "payload": []any{
				map[string]any{"name": "deskId", "value": "D-5817"},
				map[string]any{"name": "quietZone", "value": false},
			}}},
			"when": map[string]any{"name": "ClaimDesk", "payload": []any{
				map[string]any{"name": "memberId", "value": "M-63204"},
				map[string]any{"name": "deskId", "value": "D-5817"},
			}},
			"then": map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
	"Release Desk": {
		{
			"name": "frees the desk its reader is seated at",
			"given": []any{map[string]any{"name": "DeskClaimed", "payload": []any{
				map[string]any{"name": "deskId", "value": "D-5817"},
				map[string]any{"name": "memberId", "value": "M-40817"},
				map[string]any{"name": "quietZone", "value": false},
			}}},
			"when": map[string]any{"name": "ReleaseDesk", "payload": []any{
				map[string]any{"name": "sessionId", "value": "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31"},
				map[string]any{"name": "deskId", "value": "D-5817"},
				map[string]any{"name": "memberId", "value": "M-40817"},
			}},
			"then": map[string]any{"events": []any{
				map[string]any{"name": "DeskReleased", "payload": []any{
					map[string]any{"name": "releasedAt", "value": "2024-07-05T11:40:00Z"},
					map[string]any{"name": "seatedFor", "value": 145.25},
				}},
			}},
		},
		{
			"name": "refuses to free a desk already empty",
			"given": []any{map[string]any{"name": "DeskClaimed", "payload": []any{
				map[string]any{"name": "sessionId", "value": "3f21c8a7-6d94-4b02-9e15-7c8a3d5f2b64"},
				map[string]any{"name": "claimedAt", "value": "2024-07-04T16:05:00Z"},
				map[string]any{"name": "quietZone", "value": true},
			}}},
			"when": map[string]any{"name": "ReleaseDesk", "payload": []any{
				map[string]any{"name": "sessionId", "value": "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31"},
				map[string]any{"name": "deskId", "value": "D-5817"},
				map[string]any{"name": "memberId", "value": "M-40817"},
			}},
			"then": map[string]any{"rejected": "OneReaderPerDesk"},
		},
	},
}

// transcribedPayloadFieldsOf names every payload a transcription of exported
// specs states as "<spec>/<reference>/<field>", in the order a spec's given,
// when and then are walked, so an export transcription and the fixture's own can
// be required to name the same payloads without agreeing on how a value lands.
func transcribedPayloadFieldsOf(specsByOwner map[string][]map[string]any, owners []string) []string {
	var named []string
	appendStated := func(specName string, element map[string]any) {
		payload, ok := element["payload"].([]any)
		if !ok {
			return
		}
		for _, field := range payload {
			named = append(named, fmt.Sprintf("%s/%s/%s",
				specName, element["name"], field.(map[string]any)["name"]))
		}
	}

	for _, owner := range owners {
		for _, spec := range specsByOwner[owner] {
			specName := spec["name"].(string)
			for _, given := range elementsUnder(spec, "given") {
				appendStated(specName, given)
			}
			if when, ok := spec["when"].(map[string]any); ok {
				appendStated(specName, when)
			}
			if outcome, ok := spec["then"].(map[string]any); ok {
				for _, event := range elementsUnder(outcome, "events") {
					appendStated(specName, event)
				}
			}
		}
	}

	return named
}

// modelStatingPayload builds a model whose one spec states value on its then
// event, through the AST rather than through source: emod strings run verbatim
// from one quote to the next, so a value holding a quote is unwritable in the
// language yet still reaches the writers from the importer and the viewer.
func modelStatingPayload(value string, kind ast.LiteralKind) *ast.Model {
	return &ast.Model{
		Contexts: []*ast.Context{{
			Name: "Lending",
			Aggregates: []*ast.Aggregate{{
				Name: "Loan",
				Slices: []*ast.Slice{{
					Name:     "Borrow Copy",
					Commands: []*ast.Command{{Name: "BorrowCopy"}},
					Events:   []*ast.Event{{Name: "CopyBorrowed"}},
					Specs: []*ast.Spec{{
						Name: "borrows a copy",
						When: &ast.SpecElement{Name: "BorrowCopy"},
						Then: &ast.ThenEvents{Events: []*ast.SpecElement{{
							Name:    "CopyBorrowed",
							Payload: []*ast.PayloadField{{Name: "shelfMark", Value: value, Kind: kind}},
						}}},
					}},
				}},
			}},
		}},
	}
}

// payloadOf reads the payload the named spec's then event states, as a map of
// field name to the value the document carries, so a leaf can ask what JSON type
// a literal landed as without restating the whole document.
func payloadOf(t *testing.T, doc map[string]any, owner, specName string) map[string]any {
	t.Helper()

	for _, spec := range specsByOwner(doc)[owner] {
		if spec["name"] != specName {
			continue
		}
		outcome, ok := spec["then"].(map[string]any)
		require.True(t, ok, "spec %q states no then", specName)
		events := elementsUnder(outcome, "events")
		require.NotEmpty(t, events, "spec %q states no then events", specName)

		stated := map[string]any{}
		for _, field := range elementsUnder(events[0], "payload") {
			stated[field["name"].(string)] = field["value"]
		}
		require.NotEmpty(t, stated, "spec %q states no payload on its then event", specName)
		return stated
	}

	require.FailNowf(t, "spec not found", "%q under %q", specName, owner)
	return nil
}

func elementsUnder(parent map[string]any, key string) []map[string]any {
	listed, ok := parent[key].([]any)
	if !ok {
		return nil
	}

	elements := make([]map[string]any, 0, len(listed))
	for _, element := range listed {
		elements = append(elements, element.(map[string]any))
	}
	return elements
}

// libraryLendingAutomationReads transcribes the view every automation of
// test.AutomationReadsLibraryLending reads, filed under the slice that declares
// the automation, so an export is read back against the source an author wrote
// rather than against another export of it. Both homes a slice has appear —
// "Chase Overdue Copy" sits in an aggregate, "Close Reading Room" is declared
// directly on a DCB context — the slices declaring no automation are absent so a
// reads cannot be inherited by a sibling, and the automation reading no view
// carries no reads at all rather than an empty one.
var libraryLendingAutomationReads = map[string][]map[string]any{
	"Chase Overdue Copy": {
		{"name": "RemindOnDueDate"},
		{"name": "RecallOverdueCopy", "reads": "MemberLoansView"},
	},
	"Close Reading Room": {
		{"name": "FreeDeskAtClosing", "reads": "DeskOccupancyView"},
		{"name": "RemindReaderOfLoans", "reads": "MemberLoansView"},
	},
}

// automationsReadingNoView keeps every automation a transcription names and drops
// the view each reads, which is what test.WithoutAutomationReads leaves of the
// model. An export that dropped an automation along with its reads reads back
// short against this rather than agreeing with it.
func automationsReadingNoView(byOwner map[string][]map[string]any) map[string][]map[string]any {
	unread := make(map[string][]map[string]any, len(byOwner))
	for owner, automations := range byOwner {
		named := make([]map[string]any, 0, len(automations))
		for _, automation := range automations {
			named = append(named, map[string]any{"name": automation["name"]})
		}
		unread[owner] = named
	}
	return unread
}

// libraryLendingSpecText returns every string that reaching a spec of
// test.SpecLibraryLending puts in a document: the name each is written under and
// the invariant each rejection names, listed once because the two invariants are
// also declared as invariants and what the search answers is whether the text is
// there at all. The events a given or then history names are left out: a slice
// declares those in their own right, so finding one proves nothing.
func libraryLendingSpecText() []string {
	var text []string
	added := map[string]bool{}
	for _, specs := range libraryLendingSpecs {
		for _, spec := range specs {
			text = append(text, spec["name"].(string))
			if rejected, ok := spec["then"].(map[string]any)["rejected"].(string); ok {
				if !added[rejected] {
					text = append(text, rejected)
					added[rejected] = true
				}
			}
		}
	}
	return text
}

func sliceNamesByOwner(doc map[string]any) map[string][]string {
	return listsKeyedBy(doc, "slices", "name", objectName)
}

func specsByOwner(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "specs", "name", objectWithoutPositions)
}

func specTextAnywhere(doc map[string]any) []string {
	return textAnywhere(doc, libraryLendingSpecText())
}

func slicePatternLibraryLendingSpecText() []string {
	var text []string
	for _, specs := range slicePatternLibraryLendingSpecs {
		for _, spec := range specs {
			text = append(text, spec["name"].(string))
			if rejected, ok := spec["then"].(map[string]any)["rejected"].(string); ok {
				text = append(text, rejected)
			}
		}
	}
	return text
}

func slicePatternSpecTextAnywhere(doc map[string]any) []string {
	return textAnywhere(doc, slicePatternLibraryLendingSpecText())
}

// payloadFixtureValueText lists every string value test.PayloadLibraryLending
// states in a payload, deduplicated because two specs state the same copy id.
// Only string values are searched: a boolean and a number are spelled the same
// way by any document that carries one for another reason, so finding one would
// say nothing about payloads reaching it.
func payloadFixtureValueText() []string {
	var text []string
	seen := map[string]bool{}
	for _, payload := range test.PayloadLibraryLendingPayloads {
		for _, value := range payload.Values {
			if value.Kind != ast.StringLiteral || seen[value.Value] {
				continue
			}
			seen[value.Value] = true
			text = append(text, value.Value)
		}
	}
	return text
}

func payloadValueTextAnywhere(doc map[string]any) []string {
	return textAnywhere(doc, payloadFixtureValueText())
}

func invariantsByOwner(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "invariants", "name", wholeObject)
}

func invariantTextAnywhere(doc map[string]any) []string {
	return textAnywhere(doc, libraryLendingInvariantText())
}

// textAnywhere reports which of wanted a decoded document spells, at any key and
// any depth, naming each at most once however many places spell it: the
// invariant a rejection names is also declared as an invariant, and what the
// search answers is whether the text is there at all.
func textAnywhere(doc map[string]any, wanted []string) []string {
	unfound := make(map[string]bool)
	for _, text := range wanted {
		unfound[text] = true
	}

	var found []string
	for _, text := range stringsAnywhere(doc) {
		if unfound[text] {
			found = append(found, text)
			unfound[text] = false
		}
	}
	return found
}

func wholeObject(object map[string]any) map[string]any {
	return object
}

func objectName(object map[string]any) string {
	return object["name"].(string)
}

func objectWithoutPositions(object map[string]any) map[string]any {
	return withoutPositions(object).(map[string]any)
}

// stringsAnywhere returns every string a decoded document spells, key as well as
// value, so a search over it cannot miss text the exporter filed under a name
// the search did not think to look for.
func stringsAnywhere(node any) []string {
	var found []string
	switch n := node.(type) {
	case map[string]any:
		for key, child := range n {
			found = append(found, key)
			found = append(found, stringsAnywhere(child)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, stringsAnywhere(child)...)
		}
	case string:
		found = append(found, n)
	}
	return found
}

// fieldSpec drops the positions off an exported field, leaving the name, type
// and modifier an author wrote.
func fieldSpec(field map[string]any) map[string]any {
	spec := map[string]any{"name": field["name"], "type": field["type"]}
	if modifier, ok := field["modifier"]; ok {
		spec["modifier"] = modifier
	}
	return spec
}

func fieldSpecs(fields []any) []map[string]any {
	out := make([]map[string]any, 0, len(fields))
	for _, field := range fields {
		out = append(out, fieldSpec(field.(map[string]any)))
	}
	return out
}

func fieldsByOwner(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "fields", "name", fieldSpec)
}

func diagramFieldsByLabel(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "fields", "label", fieldSpec)
}

// readSpec keeps an exported object's name and the view it reads, leaving out
// what activates it, the command and every position, so the same read-back runs
// over both exports: only the JSON one carries positions.
func readSpec(object map[string]any) map[string]any {
	spec := map[string]any{"name": object["name"]}
	if reads, ok := object["reads"]; ok {
		spec["reads"] = reads
	}
	return spec
}

func automationReadsByOwner(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "automations", "name", readSpec)
}

func translationReadsByOwner(doc map[string]any) map[string][]map[string]any {
	return listsKeyedBy(doc, "translations", "name", readSpec)
}

// diagramAutomations keeps the automation nodes of a decoded diagram document,
// in the order the nodes were emitted — which follows declaration order across
// both slice homes, so a walk reaching only one of them reads back short.
func diagramAutomations(doc map[string]any) []map[string]any {
	return nodesOfType(doc["nodes"].([]any), "automation")
}

func diagramAutomationReads(doc map[string]any) []string {
	return statedUnder(diagramAutomations(doc), "reads")
}

func diagramSchedules(doc map[string]any) []string {
	return statedUnder(diagramAutomations(doc), "every")
}

func diagramActivationEvents(doc map[string]any) []string {
	return statedUnder(diagramAutomations(doc), "on_event")
}

// activationEdgeTargets names the automation each automation_trigger edge of a
// decoded diagram document points at, in the order the edges were emitted, so an
// automation the model gives no activating event shows up as a name the list
// should not hold.
func activationEdgeTargets(doc map[string]any) []string {
	labels := nodeLabelsByID(doc)

	var targets []string
	for _, edge := range objectsUnder(doc, "edges") {
		if edge["type"] == "automation_trigger" {
			targets = append(targets, labels[edge["target"].(string)])
		}
	}
	return targets
}

// viewsReadBy names the view each reads edge of a decoded diagram document is
// drawn from, keeping the edges that point at a node of nodeType, in the order the
// edges were emitted — which follows declaration order across both slice homes,
// so a walk reaching only one of them reads back short. Both endpoints are
// resolved through the document's own node list, so an edge naming an id no node
// carries reads back as a view with no name.
func viewsReadBy(doc map[string]any, nodeType string) []string {
	labels := nodeLabelsByID(doc)
	types := nodeTypesByID(doc)

	var views []string
	for _, edge := range objectsUnder(doc, "edges") {
		if edge["type"] == "reads" && types[edge["target"].(string)] == nodeType {
			views = append(views, labels[edge["source"].(string)])
		}
	}
	return views
}

// edgesExcept keeps every edge of a decoded diagram document that is not of
// edgeType, so a comparison across a twin answers what became of the wires the
// twin was not meant to touch.
func edgesExcept(doc map[string]any, edgeType string) []map[string]any {
	var kept []map[string]any
	for _, edge := range objectsUnder(doc, "edges") {
		if edge["type"] != edgeType {
			kept = append(kept, edge)
		}
	}
	return kept
}

func nodeLabelsByID(doc map[string]any) map[string]string {
	labels := make(map[string]string)
	for _, node := range objectsUnder(doc, "nodes") {
		labels[node["id"].(string)] = node["label"].(string)
	}
	return labels
}

// eventCopiesIn states each event_copy node of a decoded diagram document by its
// label, the slice it is drawn in, and the type, label and slice of the node its
// copy_of names, in the order the exporter wrote the copies.
func eventCopiesIn(doc map[string]any) []string {
	return copiesOfTypeIn(doc, "event_copy")
}

// copiesOfTypeIn states each node of type typ the way eventCopiesIn states an
// event copy.
func copiesOfTypeIn(doc map[string]any, typ string) []string {
	byID := make(map[string]map[string]any)
	for _, node := range objectsUnder(doc, "nodes") {
		byID[node["id"].(string)] = node
	}
	sliceOf := func(node map[string]any) any {
		if node == nil {
			return nil
		}
		parentID, _ := node["parentId"].(string)
		return byID[parentID]["label"]
	}

	var copies []string
	for _, node := range objectsUnder(doc, "nodes") {
		if node["type"] != typ {
			continue
		}
		copyOf, _ := node["copy_of"].(string)
		original := byID[copyOf]
		copies = append(copies, fmt.Sprintf("%s in %s copies %v %v in %v",
			node["label"], sliceOf(node), original["type"], original["label"], sliceOf(original)))
	}
	return copies
}

// edgeSourcesInto names the node each edge of type edgeType into the node
// labelled target starts at, by its type and label, in the order the edges were
// emitted.
func edgeSourcesInto(doc map[string]any, edgeType, target string) []string {
	labels := nodeLabelsByID(doc)
	types := nodeTypesByID(doc)

	var sources []string
	for _, edge := range objectsUnder(doc, "edges") {
		if edge["type"] == edgeType && labels[edge["target"].(string)] == target {
			source := edge["source"].(string)
			sources = append(sources, types[source]+" "+labels[source])
		}
	}
	return sources
}

// edgeTargetsOutOf names the node each edge of type edgeType out of the node
// labelled source ends at, by its type and label, in the order the edges were
// emitted.
func edgeTargetsOutOf(doc map[string]any, edgeType, source string) []string {
	labels := nodeLabelsByID(doc)
	types := nodeTypesByID(doc)

	var targets []string
	for _, edge := range objectsUnder(doc, "edges") {
		if edge["type"] == edgeType && labels[edge["source"].(string)] == source {
			target := edge["target"].(string)
			targets = append(targets, types[target]+" "+labels[target])
		}
	}
	return targets
}

// copyNodeTypes transcribes the node type the diagram document gives each kind
// of copy.
var copyNodeTypes = map[diagram.ElementKind]string{
	diagram.ElementEvent:   "event_copy",
	diagram.ElementView:    "view_copy",
	diagram.ElementCommand: "command_copy",
}

// copyNodesBySlice names, for each slice that draws a copy, the type and label of
// each copy node it holds, in the order the exporter wrote them.
func copyNodesBySlice(doc map[string]any) map[string][]string {
	labels := nodeLabelsByID(doc)
	copies := make(map[string][]string)
	for _, node := range objectsUnder(doc, "nodes") {
		if _, copied := node["copy_of"]; !copied {
			continue
		}
		slice := labels[node["parentId"].(string)]
		copies[slice] = append(copies[slice], node["type"].(string)+" "+node["label"].(string))
	}
	return copies
}

// farFlowModel has a command whose flow produces an event two slices away, and
// a command whose flow produces the same event from the slice next to it.
func farFlowModel() *ast.Model {
	return &ast.Model{
		Name: "Contact Attempts",
		Contexts: []*ast.Context{{
			Name: "Outreach",
			Aggregates: []*ast.Aggregate{{
				Name: "Outreach",
				Slices: []*ast.Slice{
					{
						Name:     "Plan Attempt",
						Commands: []*ast.Command{{Name: "PlanAttempt"}},
						Events:   []*ast.Event{{Name: "AttemptPlanned"}},
						Flows:    []*ast.Flow{{CommandName: "PlanAttempt", EventName: "AttemptPlanned"}},
					},
					{
						Name:     "Retry Attempt",
						Commands: []*ast.Command{{Name: "RetryAttempt"}},
						Flows:    []*ast.Flow{{CommandName: "RetryAttempt", EventName: "AttemptPlanned"}},
					},
					{
						Name:     "Make Attempt",
						Commands: []*ast.Command{{Name: "MakeAttempt"}},
						Events:   []*ast.Event{{Name: "AttemptMade"}},
						Flows: []*ast.Flow{
							{CommandName: "MakeAttempt", EventName: "AttemptMade"},
							{CommandName: "MakeAttempt", EventName: "AttemptPlanned"},
						},
					},
				},
			}},
		}},
	}
}

// farTranslationModel has a translation that reads a view three slices away and
// issues a command two slices away.
func farTranslationModel() *ast.Model {
	return &ast.Model{
		Name: "Partner Bookings",
		Contexts: []*ast.Context{{
			Name: "Bookings",
			Aggregates: []*ast.Aggregate{{
				Name: "Booking",
				Slices: []*ast.Slice{
					{Name: "Read Partners", Views: []*ast.View{{Name: "PartnersView"}}},
					{Name: "Record Booking", Commands: []*ast.Command{{Name: "ImportBooking"}}},
					{Name: "Between"},
					{Name: "Import Booking", Translations: []*ast.Translation{{
						Name:           "PartnerFeed",
						ExternalSystem: "Partner API",
						Reads:          "PartnersView",
						Command:        "ImportBooking",
						Event:          &ast.Event{Name: "BookingImported"},
					}}},
				},
			}},
		}},
	}
}

func nodeTypesByID(doc map[string]any) map[string]string {
	types := make(map[string]string)
	for _, node := range objectsUnder(doc, "nodes") {
		types[node["id"].(string)] = node["type"].(string)
	}
	return types
}

// exportedActivationEvents names the event every automation of a decoded model
// document activates on, in declaration order across both slice homes, so a
// rewrite that drops one or reaches only one of the homes reads back short.
func exportedActivationEvents(doc map[string]any) []string {
	return statedUnder(exportedAutomations(doc), "on_event")
}

// exportedSchedules names the cadence every automation of a decoded model
// document runs on, in declaration order across both slice homes, so a writer
// that drops one or reaches only one of the homes reads back short.
func exportedSchedules(doc map[string]any) []string {
	return statedUnder(exportedAutomations(doc), "every")
}

// exportedDelays names the delay every automation of a decoded model document
// fires after, in declaration order across both slice homes, so a writer that
// drops one or reaches only one of the homes reads back short.
func exportedDelays(doc map[string]any) []string {
	return statedUnder(exportedAutomations(doc), "after")
}

func exportedAutomations(doc map[string]any) []map[string]any {
	var automations []map[string]any
	for _, slice := range exportedSlices(doc) {
		automations = append(automations, objectsUnder(slice, "automations")...)
	}
	return automations
}

// exportedSlices returns the slices of a decoded model document in the order the
// writer emitted them: those an aggregate holds ahead of those the context
// declares directly. Walking the document by key would visit them in map order,
// which says nothing about declaration order.
func exportedSlices(doc map[string]any) []map[string]any {
	var slices []map[string]any
	for _, context := range objectsUnder(doc, "contexts") {
		for _, aggregate := range objectsUnder(context, "aggregates") {
			slices = append(slices, objectsUnder(aggregate, "slices")...)
		}
		slices = append(slices, objectsUnder(context, "slices")...)
	}
	return slices
}

// rejectionsBySlice transcribes every rejection edge test.RejectionLibraryLending
// states, filed under the slice that states it, in the order a document writer
// visits the two slice homes.
var rejectionsBySlice = map[string][]string{
	"Borrow Copy": {"BorrowCopy -> OneCopyPerLoan"},
	"Return Copy": {"ReturnCopy -> OneCopyPerLoan"},
	"Claim Desk":  {"ClaimDesk -> OneReaderPerDesk"},
}

// rejectionEdgesIn reads both halves of every rejection edge a document carries
// back out, filed under its slice, so a writer that emits one half or reaches
// one slice home reads back short against the transcription.
func rejectionEdgesIn(doc map[string]any) map[string][]string {
	edges := make(map[string][]string)
	for _, slice := range exportedSlices(doc) {
		name, named := slice["name"].(string)
		if !named {
			continue
		}
		for _, entry := range objectsUnder(slice, "rejections") {
			edges[name] = append(edges[name],
				entry["command_name"].(string)+" -> "+entry["invariant_name"].(string))
		}
	}
	if len(edges) == 0 {
		return nil
	}
	return edges
}

// exportedWireTypes names the wire type every event a document carries binds,
// visiting each slice's own events before the event its translations nest —
// the order the writers emit and the order the transcription is written in.
// An event stating no wire type contributes nothing, so a document read back
// against the transcription counts what it binds rather than how many events
// it holds.
func exportedWireTypes(doc map[string]any) []string {
	return statedUnder(exportedEvents(doc), "type")
}

// exportedEvents visits every event a document carries, each slice's own events
// before the event its translations nest — the order the writers emit and the
// order a transcription is written in.
func exportedEvents(doc map[string]any) []map[string]any {
	var events []map[string]any
	for _, slice := range exportedSlices(doc) {
		events = append(events, objectsUnder(slice, "events")...)
		for _, translation := range objectsUnder(slice, "translations") {
			if nested, nests := translation["event"].(map[string]any); nests {
				events = append(events, nested)
			}
		}
	}

	return events
}

// statedUnder leaves out the objects stating nothing under key, so a list read
// back against a transcribed one counts what the document says rather than how
// many objects it holds.
func statedUnder(objects []map[string]any, key string) []string {
	var stated []string
	for _, object := range objects {
		if value, states := object[key].(string); states {
			stated = append(stated, value)
		}
	}
	return stated
}

func objectsUnder(parent map[string]any, key string) []map[string]any {
	items, _ := parent[key].([]any)

	var objects []map[string]any
	for _, item := range items {
		objects = append(objects, item.(map[string]any))
	}
	return objects
}

// positionedAutomationReads names the automations a decoded document filed the
// position of a view name for. Only the JSON export carries positions, so a
// read-back over the CUE document finds none however the export was written.
func positionedAutomationReads(doc map[string]any) []string {
	return namesCarrying(listsKeyedBy(doc, "automations", "name", wholeObject), "reads_position")
}

// namesCarrying names every object filed under byOwner that carries key, so one
// count runs over a hand-transcribed map and over a decoded document alike.
func namesCarrying(byOwner map[string][]map[string]any, key string) []string {
	var named []string
	for _, objects := range byOwner {
		for _, object := range objects {
			if _, carries := object[key]; carries {
				named = append(named, object["name"].(string))
			}
		}
	}
	return named
}

// showsReadsByOwner names the views the shows blocks of each slice read, filed
// under the slice. What a shows block reads and what an automation reads are
// separate keys on separate objects, so a change reaching the wrong one shows up
// here as a slice that lost what its shows blocks read.
func showsReadsByOwner(doc map[string]any) map[string][]any {
	byOwner := make(map[string][]any)
	eachObject(doc, func(object map[string]any) {
		owner, named := object["name"].(string)
		if !named {
			return
		}
		for _, shows := range objectsUnder(object, "shows") {
			if reads, readsViews := shows["reads"].([]any); readsViews {
				byOwner[owner] = append(byOwner[owner], reads...)
			}
		}
	})
	return byOwner
}

// listsKeyedBy collects every list a decoded document holds under listKey, filed
// under the ownerKey of the object declaring it. Searching the whole document
// rather than the paths the list is expected on lets one that surfaces
// somewhere new show up as an unexpected entry.
func listsKeyedBy[T any](doc map[string]any, listKey, ownerKey string, entryOf func(map[string]any) T) map[string][]T {
	byOwner := make(map[string][]T)
	eachObject(doc, func(object map[string]any) {
		list, declaresList := object[listKey].([]any)
		owner, named := object[ownerKey].(string)
		if !declaresList || !named {
			return
		}
		entries := make([]T, 0, len(list))
		for _, entry := range list {
			entries = append(entries, entryOf(entry.(map[string]any)))
		}
		byOwner[owner] = entries
	})
	return byOwner
}

// keysNamed collects the value every object in the document files under key, so
// a test can ask whether a key appears anywhere without a raw text search — the
// filename in each position object answers that one for the wrong reason.
func keysNamed(doc map[string]any, key string) []any {
	var found []any
	eachObject(doc, func(object map[string]any) {
		if value, states := object[key]; states {
			found = append(found, value)
		}
	})
	return found
}

func eachObject(node any, visit func(map[string]any)) {
	switch n := node.(type) {
	case map[string]any:
		visit(n)
		for _, child := range n {
			eachObject(child, visit)
		}
	case []any:
		for _, child := range n {
			eachObject(child, visit)
		}
	}
}

// emittedKeyOrder lists the keys of every named object a raw JSON export holds,
// in the order the writer emitted them, filed under the name the object carries.
// Decoding into a map loses that order, so the raw bytes are the only place a
// reader of an exported file sees whether a construct files its keys where the
// constructs beside it file theirs.
func emittedKeyOrder(t *testing.T, raw []byte) map[string][]string {
	t.Helper()

	reader := &keyOrderReader{
		t:          t,
		decoder:    json.NewDecoder(bytes.NewReader(raw)),
		keysByName: make(map[string][]string),
	}
	reader.readValue()

	return reader.keysByName
}

type keyOrderReader struct {
	t          *testing.T
	decoder    *json.Decoder
	keysByName map[string][]string
	fieldKey   string // key whose value is currently being read
}

// readValue reads one JSON value, returning it when it is a scalar and nil when
// it opens an object or an array, so a caller can recognise the name an object
// carries without mistaking a nested one for it.
func (r *keyOrderReader) readValue() any {
	r.t.Helper()

	token := r.readToken()
	delimiter, opensNode := token.(json.Delim)
	if !opensNode {
		return token
	}

	if delimiter == '{' {
		r.readObject()
	} else {
		for r.decoder.More() {
			r.readValue()
		}
	}
	r.readToken()

	return nil
}

func (r *keyOrderReader) readObject() {
	r.t.Helper()

	var keys []string
	var name string
	for r.decoder.More() {
		key := r.readToken().(string)
		keys = append(keys, key)

		saved := r.fieldKey
		r.fieldKey = key
		if text, isText := r.readValue().(string); isText && key == "name" {
			name = text
		}
		r.fieldKey = saved
	}

	if name != "" {
		r.keysByName[name] = keys
	} else if r.fieldKey != "" {
		r.keysByName[r.fieldKey] = keys
	}
}

func (r *keyOrderReader) readToken() json.Token {
	r.t.Helper()

	token, err := r.decoder.Token()
	require.NoError(r.t, err)

	return token
}

func withoutFieldLists(node any) any {
	return withoutKeys(node, func(key string) bool { return key == "fields" })
}

func withoutPositions(node any) any {
	return withoutKeys(node, func(key string) bool {
		return key == "position" || strings.HasSuffix(key, "_position")
	})
}

func withoutKeys(node any, drop func(key string) bool) any {
	switch n := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(n))
		for key, child := range n {
			if drop(key) {
				continue
			}
			out[key] = withoutKeys(child, drop)
		}
		return out
	case []any:
		out := make([]any, len(n))
		for i, child := range n {
			out[i] = withoutKeys(child, drop)
		}
		return out
	}
	return node
}

func diagramDocOf(t *testing.T, model *ast.Model) map[string]any {
	t.Helper()

	raw, err := export.ExportDiagramJSON(model)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))

	return doc
}

func diagramModesByNode(doc map[string]any) map[string]any {
	modes := make(map[string]any)
	for _, node := range objectsUnder(doc, "nodes") {
		if mode, stated := node["mode"]; stated {
			modes[fmt.Sprintf("%s %s", node["type"], node["label"])] = mode
		}
	}
	return modes
}

func declaresMode(model *ast.Model) bool {
	for _, context := range model.Contexts {
		if context.Mode != "" {
			return true
		}
	}
	return false
}

func exampleSource(t *testing.T, name string) string {
	t.Helper()

	for _, example := range examples.All() {
		if example.Name == name {
			return example.Source
		}
	}
	require.FailNow(t, "no example named "+name)
	return ""
}

func modelDocOf(t *testing.T, model *ast.Model) map[string]any {
	t.Helper()

	raw, err := export.ExportJSON(model)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))

	return doc
}

const (
	cueFormat  = "cue"
	jsonFormat = "json"
)

// exportedDocs decodes both exports of model, filed under the format each was
// written in, so one read-back runs over both and names the format it failed on.
func exportedDocs(t *testing.T, cueBin string, model *ast.Model) map[string]map[string]any {
	t.Helper()

	return map[string]map[string]any{
		cueFormat:  exportedCUEDoc(t, cueBin, model),
		jsonFormat: modelDocOf(t, model),
	}
}

func requireConformsToSchema(t *testing.T, cueBin string, model *ast.Model) {
	t.Helper()

	cueOutput, err := export.ExportCUE(model)
	require.NoError(t, err)

	dir := t.TempDir()
	schemaPath := filepath.Join(dir, "schema.cue")
	schemaData, err := os.ReadFile("../cue/schema.cue")
	require.NoError(t, err, "failed to read schema.cue — test must run from internal/export directory")
	require.NoError(t, os.WriteFile(schemaPath, schemaData, 0644))

	// The export has to be handed to cue as data for -d to unify it with
	// #Model; vetting two CUE files only checks that both parse.
	modelPath := filepath.Join(dir, "model.json")
	require.NoError(t, os.WriteFile(modelPath, cueExportJSON(t, cueBin, cueOutput), 0644))

	output, err := exec.Command(cueBin, "vet", "-d", "#Model", schemaPath, modelPath).CombinedOutput()
	require.NoError(t, err, "cue vet failed: %s\nCUE export:\n%s", output, cueOutput)
}

// requireBothFormatsAgree decodes a model's two exports and requires that they
// describe the same model. Source positions are left out of the comparison
// because schema.cue has no place for them, so only the JSON export carries
// them; everything else has to match key for key.
func requireBothFormatsAgree(t *testing.T, cueBin string, model *ast.Model) {
	t.Helper()

	docs := exportedDocs(t, cueBin, model)

	require.Equal(t, withoutPositions(docs[jsonFormat]), docs[cueFormat])
}

func descriptionsByConstruct(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()

	context := firstOf(t, doc, "contexts")
	aggregate := firstOf(t, context, "aggregates")
	slice := firstOf(t, aggregate, "slices")
	translation := firstOf(t, slice, "translations")

	return map[string]any{
		"model":             doc["description"],
		"context":           context["description"],
		"aggregate":         aggregate["description"],
		"slice":             slice["description"],
		"screen":            firstOf(t, doc, "screens")["description"],
		"command":           firstOf(t, slice, "commands")["description"],
		"event":             firstOf(t, slice, "events")["description"],
		"view":              firstOf(t, slice, "views")["description"],
		"automation":        firstOf(t, slice, "automations")["description"],
		"translation":       translation["description"],
		"translation event": translation["event"].(map[string]any)["description"],
	}
}

// diagramObjectsByLabel files every node of a decoded diagram document under its
// label, and the event a translation node nests under the translation's label
// followed by "event", so the standalone node the exporter draws for that same
// event keeps an entry of its own rather than overwriting it. A shows node is
// filed under its label followed by "shows", so it does not overwrite the
// screen node of the same label.
func diagramObjectsByLabel(doc map[string]any) map[string]map[string]any {
	byLabel := make(map[string]map[string]any)
	for _, node := range objectsUnder(doc, "nodes") {
		if _, copies := node["copy_of"]; copies {
			continue
		}
		label := node["label"].(string)
		if node["type"] == "shows" {
			byLabel[label+" shows"] = node
			continue
		}
		byLabel[label] = node
		if event, nests := node["event"].(map[string]any); nests {
			byLabel[label+" event"] = event
		}
	}
	return byLabel
}

func diagramDescriptionsByLabel(doc map[string]any) map[string]string {
	byLabel := make(map[string]string)
	for label, object := range diagramObjectsByLabel(doc) {
		if description, describes := object["description"].(string); describes {
			byLabel[label] = description
		}
	}
	return byLabel
}

func diagramCommentsByLabel(doc map[string]any) map[string][]string {
	byLabel := make(map[string][]string)
	for label, object := range diagramObjectsByLabel(doc) {
		var texts []string
		for _, comment := range objectsUnder(object, "comments") {
			texts = append(texts, comment["text"].(string))
		}
		if len(texts) > 0 {
			byLabel[label] = texts
		}
	}
	return byLabel
}

func descriptionsAnywhere(node any) []any {
	return valuesAnywhere(node, "description")
}

func commentsAnywhere(node any) []any {
	return valuesAnywhere(node, "comments")
}

// valuesAnywhere collects what every object of a decoded document files under
// key, however deeply nested, so a document can be asked whether it carries the
// key at all rather than only where a reader thought to look.
func valuesAnywhere(node any, key string) []any {
	var found []any
	eachObject(node, func(object map[string]any) {
		if value, carries := object[key]; carries {
			found = append(found, value)
		}
	})
	return found
}
