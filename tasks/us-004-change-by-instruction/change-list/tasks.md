# The list of changes of a proposal marks each change outside the node that the user selected

## Contents
1. Task 1: List the elements that one model adds, removes or changes against another
2. Task 2: Mark each change inside or outside a focus
3. Task 3: Propose a change about a focus, with its list of changes
4. Task 4: Read the focus from an `AIService.Edit` request, and answer the list of changes
5. Task 5: Send the selected node as the focus of a call
6. Task 6: Show the list of changes before the diff, with each change outside the focus marked

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-004: Change the model with an instruction**. The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "The edit flow" (step 1 and "The list of changes"), "Interface"
(`focus` in the request and `changes` in the response of `AIService.Edit`), "Worked Example" ("Changes (all
in focus)") and the risk "The model changes parts that the user did not ask about".

This change gives a proposal its list of changes. emod computes the list from the parse of the text before
the change and of the proposed text, with no AI: each element that the proposal adds, removes or changes.
A node that the user selects before Send is the focus of the call: the prompt names it as the element that
the instruction is about, and the list marks each change outside it, because that is the change that a
person does not expect. The panel shows the list before the diff.

The criteria of the story that this change satisfies:

- A node that the user selects first is the focus of the change.
- The panel shows the list of the elements that the change adds, removes or changes. The list marks each
  change outside the focus.

How this change reads the criteria, where the story does not settle them:

- The selected node is the node whose detail panel is open: `store.interaction.selectedNodeId`, which the
  viewer sets when the detail panel opens and clears when it closes. The focus is the type and the label of
  that node, read at each send.
- The list covers contexts, aggregates, slices, commands, events, views, automations, translations,
  invariants, specs and screens: the elements of the proposal and the nodes that the diagram draws. An
  element is the same in both texts when it has the same kind, the same name and the same place: the
  context, the aggregate and the slice that declare it. A renamed element lists as one removed and one
  added. An element is changed when its declaration differs in more than its place in the file; a change
  inside a child that the list names on its own does not make the parent changed.
- A change is in focus when its element lies in the context that declares the focus element. For a focus
  that is a context, that is the context itself. A screen has no context, so for a screen focus only that
  screen is in focus. With no focus, or with a focus that the text before the change does not declare, the
  list marks no change. This reading follows the worked example: with the event `RoomHeld` as the focus, the
  new invariant and the new slice of its context are in focus.
- The list shows the added and the changed elements in the order of the new text, and then the removed
  elements in the order of the text before the change.

## Boundaries

**Out of scope:**
- A change of what the selection of the viewer is, or of when the detail panel opens and closes.
- A focus on more than one node, or on an arrow.
- A change of the diff, the notes, the check result, Accept or Reject.
- A list for a text that does not parse: each side lists the elements that the parser recovers.

**Deferred:**
- The progress of each attempt while a call runs.

## Codebase Context

- `edit.Propose` (`internal/ai/edit/edit.go`) takes an `edit.Request` (the instruction, the source, the
  file name), checks the source to get the baseline, builds the prompt and runs the repair loop; it answers
  an `edit.Proposal` with the new source, the diff, the added and the removed diagnostics, the notes and the
  tokens. `AIService.Edit` (`internal/desktop/ai_service.go`) reads the request with the keys `instruction`,
  `source` and `filename`, refuses any other key, and writes the proposal through the tagged struct
  `proposal`. The page reads it in the chat (`internal/frontend/desktop/ai-chat.js`), which shows the notes,
  the diff, the check result, Accept and Reject.
- The AST: `ast.Model` (`internal/ast/ast.go:33-45`) holds the screens and the contexts; a context holds its
  invariants, its slices and its aggregates (`ast.go:73-86`), an aggregate its invariants and its slices
  (`ast.go:133-143`), and a slice its commands, events, views, automations, translations and specs
  (`ast.go:153-171`). `Model.SliceRefs` (`ast.go:47-59`) pairs each slice with the context and the aggregate
  that declare it. `oracle.Parse` (`internal/oracle/oracle.go:14-19`) gives a best-effort model also for a
  text with diagnostics.
- `query.Declarations` (`internal/query/names.go:18-70`) lists each declared name with its kind, its
  context, its aggregate and its slice; a screen carries no place.
- Models compared with their places left out: `formatter_test.go` compares a model with its formatted
  parse through `go-cmp` with `cmpopts.IgnoreTypes(ast.Position{})`
  (`internal/formatter/formatter_test.go:50-56`), and `internal/parser/integration_test.go:18` ignores the
  positions and the lists of positions. `go-cmp` is a direct requirement of `go.mod`.
- The diagram nodes have the types `screen`, `context`, `aggregate`, `slice`, `command`, `event`, `shows`,
  `view`, `automation` and `translation` (`internal/export/diagram.go:234-490`), and `store.nodeById` holds
  each node by its id. The detail panel sets `store.interaction.selectedNodeId` (`internal/frontend/static/ui.js:464-470`)
  and its close clears it.
- The diagnostics panel shows a list with a mark on each entry (`internal/frontend/static/ui.js:275-318`).
- Guards: `TestServiceWireKeys` (`internal/desktop/binding_names_test.go:170-238`) pairs the fields that a
  page module reads off an answer with the JSON tags that the Go struct writes.
- Lessons in `tasks/learnings.md` that apply: "A lane-diagram name is not an identity: key per-element
  lookups by the declaring slice"; "query.Declarations holds screens, which have no context, aggregate or
  slice"; "A walk over nested lists needs two items at each level in the same fixture"; "A selection in the
  viewer is the open detail panel"; "A criterion about what the user sees in colour needs a computed-style
  assertion"; "Tests that pin the wording or layout of a prompt are raised as change detectors".

## Tasks

### Task 1: List the elements that one model adds, removes or changes against another

**Behavior:** `edit.Changes(before, after, focus)` answers the elements that `after` adds, removes or
changes against `before`: contexts, aggregates, slices, commands, events, views, automations,
translations, invariants, specs and screens. Each change has its action (added, removed or changed), the
kind and the name of its element. An element is the same in both models when it has the same kind, the
same name and the same place. A changed element differs in more than its place in the file, and a change
inside a child that the list names on its own does not make the parent changed. With no focus, every
change is in focus.

**Acceptance Criteria:**
- [x] A new slice with a command and an event in the hotel model lists the slice, the command and the event
  as added, and no other element.
- [x] A removed invariant lists as removed.
- [x] A changed field of a command lists the command as changed, and not its slice, its aggregate or its
  context.
- [x] A block moved to another line with no other change lists nothing.
- [x] A renamed event lists the old name as removed and the new name as added.
- [x] Two events of one name in two slices are told apart by their slice, in a fixture that holds two
  slices with two such events each.
- [x] The added and the changed elements come in the order of `after`, then the removed elements in the
  order of `before`.

**Affected Files/Modules:**
- `internal/ai/edit/changes.go` — new: `Change`, `Focus` and `Changes`
- `internal/ai/edit/changes_test.go` — new

**Patterns to Follow:**
- `internal/formatter/formatter_test.go:50-56`
- `internal/parser/integration_test.go:18`
- `internal/query/names.go:18-70`
- `internal/ast/ast.go:33-171`
- `tasks/learnings.md:1604-1609`
- `tasks/learnings.md:1744-1749`

**Testable:** Yes

**Certainty:** medium — `formatter_test.go` (`internal/formatter/formatter_test.go:50-56`) compares whole
models with the positions left out, and `query.Declarations` (`internal/query/names.go:18-70`) places each
name, but no code compares two models element by element or leaves the children out of a parent.

**Blast radius:** low — a list on the screen; the diff still shows each line.

**Verification:** `task test:unit`

**Depends on:** None

### Task 2: Mark each change inside or outside a focus

**Behavior:** A focus is the kind and the name of an element. With a focus that `before` declares, each
change is in focus when its element lies in the context that declares the focus element; for a focus that
is a context, that is the context itself; for a screen, only that screen is in focus. With no focus, or a
focus that `before` does not declare, every change is in focus.

**Acceptance Criteria:**
- [x] With the event `RoomHeld` as the focus, a new invariant and a new slice of the context `Reservations`
  are in focus.
- [x] A change in another context is outside the focus.
- [x] With the context `Reservations` as the focus, its elements are in focus, and the elements of another
  context are not.
- [x] With the screen `ReservationForm` as the focus, a change of that screen is in focus, and a change of a
  slice is not.
- [x] With no focus, and with a focus that names no element of `before`, every change is in focus.

**Affected Files/Modules:**
- `internal/ai/edit/changes.go` — the focus of each change
- `internal/ai/edit/changes_test.go` — leaves of the focus

**Patterns to Follow:**
- `task:1`
- `internal/query/names.go:18-70`
- `tasks/learnings.md:1737-1742`

**Testable:** Yes

**Certainty:** medium — `query.Declarations` (`internal/query/names.go:18-70`) gives the context of each
command, event, view, automation and translation, but slices, invariants and specs reach their context only
through the AST, and no code yet scopes a name to a context for a comparison.

**Blast radius:** low — the mark of a list on the screen; the diff shows each line whatever the mark.

**Verification:** `task test:unit`

**Depends on:** Task 1

### Task 3: Propose a change about a focus, with its list of changes

**Behavior:** `edit.Request` takes an optional focus. With a focus, the user turn of the prompt names it as
the element that the instruction is about; with none, the prompt names no focus. The proposal holds the list
of changes from the sent source to its source, each marked in or outside the focus.

**Acceptance Criteria:**
- [x] With the event `RoomHeld` as the focus, the user turn names the kind and the name of the focus.
- [x] With no focus, the user turn names no element as the focus, and no leaf pins the sentences of the
  prompt.
- [x] A proposal that adds the invariant `HoldExtendedOnce` and the slice `Extend a Hold`, with `RoomHeld` as
  the focus, lists both as added and in focus.
- [x] A proposal whose source equals the sent source lists no change.

**Affected Files/Modules:**
- `internal/ai/edit/edit.go` — the focus in the request and the prompt, the changes in the proposal
- `internal/ai/edit/edit_test.go` — leaves of the focus and the changes

**Patterns to Follow:**
- `task:2`
- `internal/oracle/oracle.go:14-19`
- `internal/cli/ai.go:61-98`
- `tasks/learnings.md:1415-1420`

**Testable:** Yes

**Certainty:** medium — `RunAI` (`internal/cli/ai.go:61-98`) builds a fixed prompt for the loop, and the
proposal already builds its user turn from the request; the variation is a part of the prompt that the
request can leave out.

**Blast radius:** low — the focus is a kind and a name that the model source already holds, so no more of
the model leaves the machine.

**Verification:** `task test:unit`

**Depends on:** Task 2

### Task 4: Read the focus from an `AIService.Edit` request, and answer the list of changes

**Behavior:** `AIService.Edit` reads an optional `focus` with the keys `kind` and `name` from the request,
and refuses a focus with another key or with an empty kind or name. The answer holds `changes`: a list of
`{action, kind, name, in_focus}` in the order of the proposal.

**Acceptance Criteria:**
- [x] A request with a focus answers the changes of the proposal with `in_focus` for each.
- [x] A request with no focus answers each change with `in_focus` true.
- [x] A focus with an unknown key, or with an empty kind or name, answers the error envelope, and the service
  connects to no model.
- [x] `TestServiceWireKeys` has a subtest that pairs each field that the chat reads off a change with a key
  that `internal/desktop/ai_service.go` writes, and it passes.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — the focus of the request of `Edit`, the changes of its answer
- `internal/desktop/ai_service_test.go` — leaves of the focus and the changes in the group `edit`
- `internal/desktop/binding_names_test.go` — the subtest of the fields of a change

**Patterns to Follow:**
- `internal/desktop/ai_service.go:158-173`
- `internal/desktop/binding_names_test.go:219-237`
- `tasks/learnings.md:1974-1979`

**Testable:** Yes

**Certainty:** high — the settings request is decoded with unknown keys refused
(`internal/desktop/ai_service.go:158-173`), and each wire-key guard is a subtest of the same shape
(`internal/desktop/binding_names_test.go:219-237`).

**Blast radius:** low — the answer adds the names of elements that the proposed source already holds.

**Verification:** `task build:wasm`, then `task test:unit` and `task test:race`

**Depends on:** Task 3

### Task 5: Send the selected node as the focus of a call

**Behavior:** When a node is selected, Send, Try Again and "Run again on the current text" send its type and
its label as the focus of the call, and the panel shows the focus of the call beside its instruction, for
example `Focus: event RoomHeld`. With no node selected, the request holds no focus. The panel reads the
selection at each send.

**Acceptance Criteria:**
- [x] With the detail panel of the event `RoomHeld` open, Send sends the focus `{kind: "event", name:
  "RoomHeld"}`.
- [x] With no node selected, the request holds no focus.
- [x] After the detail panel closes, the next Send sends no focus.
- [x] The panel shows the focus of the call of the shown proposal, and none for a call with no focus.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the focus of each call
- `internal/frontend/tests/ai-chat.test.js` — leaves of the focus

**Patterns to Follow:**
- `internal/frontend/static/ui.js:464-470`
- `internal/frontend/static/ui.js:663-667`
- `internal/frontend/static/store.js:22-33`
- `tasks/learnings.md:1772-1777`

**Testable:** Yes

**Certainty:** high — the field editor reads the selected node off the store the same way
(`internal/frontend/static/ui.js:663-667`).

**Blast radius:** low — the focus names an element that the sent source already holds.

**Verification:** `task test:viewer`

**Depends on:** Task 4

### Task 6: Show the list of changes before the diff, with each change outside the focus marked

**Behavior:** Between the notes and the diff, the panel shows the list of changes of a proposal: one line
for each change with its action, its kind and its name. A change outside the focus has a mark that its text
shows, not only its colour, and the heading of the list says how many changes are outside the focus, or
that all are in focus. A proposal with no change says that it changes no element.

**Acceptance Criteria:**
- [x] The six changes of the worked example show as an added invariant `HoldExtendedOnce`, an added slice
  `Extend a Hold`, and its command `ExtendHold`, its event `HoldExtended` and its two specs, with no mark,
  under a heading that says that all are in focus.
- [x] A change outside the focus carries a mark in its text and a style of its own, which a computed style
  shows, and the heading counts it.
- [x] Removed and changed elements show their action.
- [x] In the built app with a stand-in OpenAI chat server on port 11434 and the event `RoomHeld` selected,
  the list shows between the notes and the diff of the open panel, on the screen.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the list of changes
- `internal/frontend/tests/ai-chat.test.js` — leaves of the list

**Patterns to Follow:**
- `internal/frontend/static/ui.js:275-318`
- `tasks/learnings.md:1276-1281`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1953-1958`

**Testable:** Yes — the list in the viewer suite; its place on the screen in the built app.

**Certainty:** medium — the diagnostics panel shows a list with a mark on each entry
(`internal/frontend/static/ui.js:275-318`); the variation is a mark that depends on the focus of the call.

**Blast radius:** low — the list is read before Accept, and the diff shows each line whatever the list says.

**Verification:** `task test:viewer`; `task build:desktop` and the check in the built app with a probe module

**Depends on:** Task 4

## Summary

- Six tasks. The list comes first, in Go and with no AI (Task 1), then the mark of the focus (Task 2). The
  proposal carries the focus into the prompt and answers the list (Task 3), and the service reads and writes
  them on the wire (Task 4). The page sends the selected node as the focus (Task 5) and shows the list
  (Task 6).
- No task has a high blast radius: the focus and the list add names that the model source already holds,
  and the diff stays the full account of the change. No task is `low` certainty: models are compared with
  their places left out in `formatter_test.go`, and `query.Declarations` scopes the names.
- The criteria covered: the selected node as the focus (Tasks 3 and 5), and the list of changes with each
  change outside the focus marked (Tasks 1, 2, 4 and 6).
