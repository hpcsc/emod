# The diagram marks the node of each element that has an AI finding

## Contents
1. Task 1: Find the node that the diagram draws for the element of a finding
2. Task 2: Answer the place of the node of each finding from Review and MoveFindings
3. Task 3: Draw on the diagram the marks that a module outside the viewer adds
4. Task 4: Mark the node of each element that has an AI finding

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-008: Review the model from the panel** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: the Review button). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, section "The Review button", and in
`docs/proposals/ai/02-semantic-model-review.md`, section "Desktop app" and Phase 6.

This change marks on the diagram the node of each element that has a finding of the review, so that the group sees on
the diagram where the review found a problem. The marks follow the findings: a move of the text moves them, and a
finding that leaves takes its mark with it.

The criterion of the story that this change satisfies, in part:

- The diagram marks the node of each element that has a finding. (The findings in the diagnostics panel are not part
  of this change.)

How this change reads the criterion, where the story does not settle it:

- **The node of an element.** The diagram draws a node for a context, an aggregate, a slice, a command, an event, a
  view, an automation and a translation, and for the event that a translation declares; the node of such an element
  is the one declared at the name of the element. A spec and an invariant have no node of their own: the node of a
  spec is the slice that declares it, and the node of an invariant is the aggregate or the context that declares it.
- **Where the Go side finds it.** The walk of the declarations in `internal/ai/review/element.go` gives each finding the
  name position of its node beside its own, so the page finds the node by its line and its column, as the diagnostics
  panel finds a node by its line. The walk stays in `internal/ai/review`; no third walk of the declarations appears.
- **The mark.** The text `AI` at the top-left corner of the box of the node, once for each node, whatever the number of
  its findings. A copy of the element that another slice draws carries the mark too. A node that the visibility tree
  hides has no mark.
- **The way the viewer draws it.** The viewer draws marks that a module outside the viewer adds, at the nodes declared
  at a line and a column, with a text that the module gives. It draws them again after each render, and draws a new
  list in place with no render, so the selection, the highlight and the open field editor stay. The web viewer adds no
  mark.
- **The pointer.** A mark takes no pointer: a hover, a click, a drag and a right-click reach the node under it.

## Boundaries

**Out of scope:**
- A tooltip, a click or a menu on a mark.
- A count of the findings of a node on its mark.
- A mark that follows a node during a drag: the mark is on the node again when the drag ends and the diagram renders.
- A mark for an element that the review did not report, or for a diagnostic of the parse.
- `internal/query`: the walk of the declarations is not lifted out of `internal/ai/review` and `internal/ai/edit`.
- AI code in `internal/frontend/static`: the viewer adds a way to draw added marks, and names no AI, no review and no
  finding.

**Deferred:**
- The rejection of a finding, and a finding sent to the AI panel as an instruction.

## Codebase Context

- **The walk of the declarations.** `declarations(model)` (`internal/ai/review/element.go:47-93`) lists each
  declaration with its kind, its name, its name position, the block that declares it and the blocks that hold it,
  over both homes of a slice through `model.SliceRefs()`, and the event of a translation. `PositionIn` and `inScope`
  (`:15-36`) pick the one declaration of a finding. `TestElement` (`internal/ai/review/element_test.go:119-299`) holds
  the group `position`.
- **The nodes of the diagram.** `internal/export/diagram.go:244-310` gives each context, aggregate and slice a node at
  the name position of its declaration, `:483-510` each translation and the event it declares, and no node to a spec
  or an invariant (`:555`). The viewer keeps each node's `position` with `filename`, `line` and `column`.
- **Drawn nodes.** `store.layoutPositions` holds the box of each drawn node; a hidden node has none.
  `Model.originalAndCopies` and `Model.drawnIdOf` (`internal/frontend/static/model.js:242-275`) find the copies of an
  element and the drawn one (`tasks/learnings.md:2230-2235`).
- **Drawing after a render.** `diagram:before-render` clears the canvas (`internal/frontend/static/viewer.js:127-135`),
  and `initDelegation` redraws the arrow handles on `diagram:rendered` (`internal/frontend/static/ui.js:1090-1092`).
  The highlight adds a class to the drawn node in place (`ui.js:820-843`).
- **Marks that exist.** The renderer draws the prose marks of a node at its right corner (`internal/frontend/static/renderer.js:304-353`),
  each with `data-marker`, which the tooltip of `HOVER_TARGETS` (`ui.js:198`) answers
  (`tasks/learnings.md:505-510`). A text that takes no pointer sets `pointer-events` to `none` (`renderer.js:159`,
  `:615`).
- **The findings of the page.** `AIFindings` (`internal/frontend/desktop/ai-findings.js`) holds the findings of the last
  review, shows them as added diagnostics, moves them after each change of the text, and drops them for another
  model.
- **The hand-built stores.** `ai-panel.test.js` and `platform.desktop.test.js` build their own store and mount the real
  panel (`tasks/learnings.md:2383-2388`).

## Tasks

### Task 1: Find the node that the diagram draws for the element of a finding

**Behavior:** `Element.NodePositionIn(model)` answers the name position of the declaration whose node the diagram draws
for the element: the element itself, the slice of a spec, or the aggregate or the context of an invariant.

**Acceptance Criteria:**
- [ ] For an element of each kind with a node of its own (context, aggregate, slice, command, event, view, automation,
  translation), `NodePositionIn` answers the position that `PositionIn` answers.
- [ ] For a spec, it answers the name position of the slice that declares it, in a slice of an aggregate and in a slice
  that a context in mode `dcb` declares.
- [ ] For an invariant of an aggregate, it answers the name position of the aggregate; for an invariant of a context,
  the name position of the context.
- [ ] For the event that a translation declares, it answers the name position of that event.
- [ ] An element that `PositionIn` does not find, for any reason, is not found by `NodePositionIn` either.

**Affected Files/Modules:**
- `internal/ai/review/element.go` — `NodePositionIn`, and the position of the declaring block in the walk
- `internal/ai/review/element_test.go` — a group `node position` of `TestElement`

**Patterns to Follow:**
- `internal/ai/review/element.go:15-93`
- `internal/ai/review/element_test.go:119-299`
- `internal/export/diagram.go:244-310`
- `tasks/learnings.md:151-155`
- `tasks/learnings.md:2404-2409`
- `tasks/learnings.md:1743-1748`

**Testable:** Yes

**Certainty:** high — the walk already names the declaring block of each declaration; this adds its position.

**Blast radius:** low — a new method with one caller in the desktop service.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes.

**Depends on:** None

### Task 2: Answer the place of the node of each finding from Review and MoveFindings

**Behavior:** Each finding that `AIService.Review` and `AIService.MoveFindings` answer carries `node_line` and
`node_column`, the line and the column of the declaration whose node the diagram draws for its element.

**Acceptance Criteria:**
- [ ] A finding on a command answers `node_line` and `node_column` equal to its `line` and `column`.
- [ ] A finding on a spec answers the line and the column of the name of its slice; a finding on an invariant of an
  aggregate, those of the name of the aggregate.
- [ ] After a move, `node_line` and `node_column` are those of the new text; the values that the page sends are not
  kept.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `NodeLine` and `NodeColumn` of `finding`, in the answers of `Review` and
  `MoveFindings`
- `internal/desktop/ai_service_test.go` — leaves in the groups `review` and `move findings`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:369-385`
- `internal/desktop/ai_service.go:585-630`
- `task:1`
- `tasks/learnings.md:1868-1873`

**Testable:** Yes

**Certainty:** high — the conversion of a finding to its wire type gains two keys from the method of Task 1.

**Blast radius:** low — two keys of an answer that only the desktop page reads.

**Verification:** `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 1

### Task 3: Draw on the diagram the marks that a module outside the viewer adds

**Behavior:** `UI.setAddedMarks(store, marks)` keeps a list of marks in `store.addedMarks`, each with a line, a column
and a text, and draws the text at the top-left corner of the box of each drawn node declared at that line and column,
and of each drawn copy of it.

**Acceptance Criteria:**
- [ ] `createStore` answers `addedMarks` as an empty list.
- [ ] A mark at the line and the column of a command, an event, a slice, an aggregate and a context shows its text at
  the top-left corner of the box of each of them.
- [ ] A mark at the line and the column of an element with a copy in another slice shows on the drawn node and on each
  drawn copy.
- [ ] A mark at a line and a column that no drawn node has, or of a node that the visibility tree hides, draws nothing.
- [ ] Each render of the diagram draws the marks again at the new boxes.
- [ ] A new list removes the marks of the last list and draws its own with no render: the selected node, the
  highlight and the open field editor stay as they were.
- [ ] A hover, a click, a drag and a right-click on a mark reach the node under it, and no tooltip opens for the mark.
- [ ] With an empty list, the diagram holds no mark.
- [ ] No file of `internal/frontend/static` names AI, a review or a finding.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — `setAddedMarks`, and the redraw of the marks after each render
- `internal/frontend/static/store.js` — `addedMarks`
- `internal/frontend/tests/added-marks.test.js` — new

**Patterns to Follow:**
- `internal/frontend/static/ui.js:1027-1092`
- `internal/frontend/static/ui.js:820-843`
- `internal/frontend/static/renderer.js:150-160`
- `internal/frontend/static/renderer.js:304-353`
- `internal/frontend/static/model.js:242-275`
- `internal/frontend/static/viewer.js:110-140`
- `internal/frontend/tests/diagnostics-highlight.test.js:1-60`
- `tasks/learnings.md:505-510`
- `tasks/learnings.md:2230-2235`
- `tasks/learnings.md:696-701`
- `tasks/learnings.md:403-407`

**Testable:** Yes

**Certainty:** medium — the redraw of the arrow handles after each render and the lookup of drawn copies are the
precedents; no glyph is drawn over the canvas outside the render, on blocks and containers alike.

**Blast radius:** low — paint on the canvas, which the web viewer never draws.

**Verification:** `task test:viewer` passes with no Errors line; one look at the built desktop app or at
`emod diagram --serve` with a scratch caller shows a mark on a block and on a slice, off their names.

**Depends on:** None

### Task 4: Mark the node of each element that has an AI finding

**Behavior:** `AIFindings` gives the viewer one mark `AI` for the node of each finding, and keeps the marks in step
with the findings: a review, a move, a finding that leaves, and another model.

**Acceptance Criteria:**
- [ ] After a review with findings on a command, on a spec and on an invariant of an aggregate, the command, the slice
  of the spec and the aggregate each carry the mark `AI`.
- [ ] Two findings on one node give it one mark.
- [ ] A move of the text moves the marks with their findings; a finding that leaves takes its mark with it when no
  other finding is on its node.
- [ ] A new review replaces the marks; a review with no findings, and another model, remove them.
- [ ] `TestServiceWireKeys` passes with `node_line` and `node_column` read off a finding.
- [ ] The hand-built stores of `ai-panel.test.js` and `platform.desktop.test.js` carry `addedMarks`, and both suites
  pass.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-findings.js` — the marks of the findings
- `internal/frontend/tests/ai-findings.test.js` — a group `marks`
- `internal/desktop/binding_names_test.go` — the leaf on the fields read off a finding
- `internal/frontend/tests/ai-panel.test.js` — the hand-built store
- `internal/frontend/tests/platform.desktop.test.js` — the hand-built store

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:110-120`
- `internal/desktop/binding_names_test.go:296-314`
- `task:2`
- `task:3`
- `tasks/learnings.md:2383-2388`

**Testable:** Yes

**Certainty:** medium — the added diagnostics of the findings are the precedent; the marks are a second surface fed
from the same list, which must stay in step through each change of it.

**Blast radius:** low — paint only; nothing is sent.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 2, Task 3

## Summary

- 4 tasks. The Go side first: the node of an element (Task 1) and its place in the answers (Task 2). Then the viewer's
  added marks (Task 3), which stand apart from the review, and the marks of the findings (Task 4).
- Criterion 2, its half on the diagram: all four tasks.
- No task is blast radius high. Tasks 1 and 2 are high certainty (the walk and the wire conversion exist); Tasks 3 and
  4 are medium.
