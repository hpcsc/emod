# Selecting any node highlights what it touches on the diagram

## Contents
1. Task 1: Dim the arrows that do not touch a selected node of any kind
2. Task 2: Highlight the selected element and the node at the other end of each arrow that stays
3. Task 3: Select a node with a click on its block
4. Task 4: Select the element of a copy with a click on the copy
5. Task 5: Select a node by the kind and the name of its element from outside the canvas

## Story Reference

`user-stories/model-queries.md` → **US-004: Select any node to see what it touches** (goal G4). The design
is in `docs/proposals/model-queries-proposal.md`, section "Highlights in the web viewer and the desktop
app", items 1 (select any node), 4 (event copies) and 5 (Escape).

This change lets a facilitator click any node of the diagram and see who produces the element and who reads
it. The arrows into and out of the node stay at full strength, every other arrow dims, and the viewer
highlights the node at the other end of each arrow that stays. A copy of an element stands for its
original. The change is in the one frontend that the web viewer, `emod diagram --serve` and the desktop app
serve.

The criteria of the story that this change satisfies:

- When the user selects a command, an event, a trigger, a view, an automation or a translation, the arrows
  into and out of that node stay as they are, and the viewer dims each other arrow.
- The viewer highlights the node at the other end of each arrow that stays. For example, a selection of
  `RoomReserved` in `examples/all_patterns.emod` highlights `ReserveRoom`, the views `AvailableRoomsView`,
  `PendingConfirmationsView` and `UnconfirmedReservationsView`, and the automation
  `ConfirmationEmailReactor`.
- An event copy stands for its original. A selection of the copy or of the original keeps the arrows of
  both, and highlights both.
- A selection of another node moves the dim arrows and the highlighted nodes to that node. Escape clears
  the selection: no arrow is dim and no node is highlighted.
- The selection works the same in the web viewer, in `emod diagram --serve` and in the desktop app.

How this change reads the criteria, where the story does not settle them:

- **The kinds.** A trigger is the box that the viewer draws for a `shows` block of a slice, labelled with
  its screen (node type `shows`). The six kinds are the node types `command`, `event`, `shows`, `view`,
  `automation` and `translation`. A context, an aggregate and a slice are not nodes that a click selects.
- **Select.** A left click on a block selects it. The field editor stays shut: a click is also how a block
  is aimed at, so the editor keeps opening only from "Open field editor" on the context menu of the block.
  Opening the field editor also selects the node, as today, and so does an entry of "Shown in". There is
  one selection, `store.interaction.selectedNodeId`, whichever gesture made it.
- **Copies.** The rule for an event copy holds for each copy: of an event, of a view and of a command. The
  hover over a view already treats a view copy so. The original and each of its copies are one element. A
  selection of a copy is a selection of its original, and the canvas centres on the original, as a click on
  a copy does today.
- **Stay as they are, dims.** An arrow that stays keeps full strength. A dim arrow, with its labels, takes
  the opacity of the dim of today (0.15). The arrow under the pointer keeps its strength, as today.
- **Highlights.** The highlight is the `hl` state of the viewer. The selected node, its original and each
  copy of its element are part of the highlight, so that the stylesheet does not dim them. Each node that is
  not highlighted dims, as for each other highlight of the viewer. For a `shows` node, each appearance of its
  screen stays highlighted, as today.
- **The other end.** The nodes at the other end are the ends of the arrows that stay, so the highlight and
  the arrows at full strength cannot disagree. A copy at the other end is highlighted where the diagram
  draws it.
- **Moves.** A click on another block moves the selection. When the field editor of another node is open,
  it closes. While a field of the open field editor holds the focus, a click on a block changes nothing, as
  a click on the canvas changes nothing then. Therefore a typed value never goes to another node.
- **Clears.** Escape, a click on the empty canvas and the close button of the field editor clear the
  selection.
- **What a click selection does not change.** Delete and Backspace delete only the node whose field
  editor is open, as today. The tooltip stays away only from the node whose field editor is open, as today.
  The hover over a view dims the arrows that do not touch the view while the pointer is over it, and then
  goes back to the selection; it changes no highlight.
- **The desktop app.** The desktop build copies `internal/frontend/static/` into its frontend, and
  `emod diagram --serve` serves the same files from the binary. No file under `internal/frontend/desktop/`
  changes. The AI panel reads the selection as the focus of a change by instruction
  (`ai-chat.js`, `selectedFocus`), so a node selected by a click is that focus. A selection of a copy holds
  its original, so the focus is never a copy.
- **An entry point for other modules.** A module outside the canvas, such as the AI panel, selects a node by
  the kind and the name of its element through one bus event, `node:select`. It shares the one selection
  path with the click.

## Boundaries

**Out of scope:**

The non-goals of the feature, as `user-stories/model-queries.md` states them:

- An LLM in any part of this feature, and an `emod ai ask` command.
- The ask mode of the AI panel in the desktop app. It uses the answers of this feature as facts, and its
  stories come from the desktop AI panel proposal.
- The MCP prompts `review-model` and `suggest-specs`, which tell the host to call the two tools.
- Questions about the quality of a model, such as "is this event a real business fact?".
- Queries across more than one `.emod` file.
- Highlights of invariants and external systems in the viewer. The diagram has no node for them.
- A change to the hover in the viewer.

The boundaries this change adds:

- The chain that follows from a node or leads to it, and the paths between two nodes. The selection shows
  one step: the arrows that touch the element and the nodes at their other end.
- A Shift-click.
- The original of a copy at the other end. A copy at the other end of an arrow that stays is highlighted
  where the diagram draws it, and its original elsewhere in the diagram is not highlighted for it.
- The arrows of the other appearances of a screen. A selection of a `shows` node keeps the arrows of that
  box only. The other appearances stay highlighted, as today.
- A selection that outlives a redraw. A redraw of the diagram clears a selection that no open field editor
  holds. The field editor keeps its node through an in-place redraw, as today, and its selection with it.
- A tap on a touch screen. A tap on a block selects nothing, as it opens nothing today.
- A selection of a context, an aggregate or a slice. A click on the label of a context or an aggregate
  highlights its contents, as today.
- A new place where the field editor opens. A click does not open it.
- A change to what Delete and Backspace delete, to the tooltip, or to the focus rules of the AI panel.
- A way for `node:select` to tell apart two elements of one kind and one name in two contexts. It selects
  the first node that the diagram lists.
- Any Go change. The diagram document already gives each copy its `copy_of` and each arrow its two ends.

**Deferred:** None. Each criterion of the story is in this change.

## Codebase Context

**What a selection is today.** `showDetailPanel` (`internal/frontend/static/ui.js:464-472`) sets
`store.interaction.selectedNodeId`, highlights the appearances of a screen for a `shows` node, and calls
`dimArrowsNotTouching(store, node.id)`. `hideDetailPanel` (`ui.js:777-784`) clears the selection, the
highlight and the dim. The field editor opens only from the context menu of a block ("Open field editor",
`viewer.js:1293-1301`); a left click on a block does nothing but counts as a click on something
(`ui.js:1120-1123`). `viewer.test.js` opens the editor with `openFieldEditorFor` (`viewer.test.js:209-220`).

**The dim.** `dimArrowsNotTouching` (`ui.js:110-128`) acts only on a view. It marks each element of each
arrow whose `data-source` or `data-target` is the view or one of its copies (`viewAndItsCopies`,
`ui.js:130-136`) with `touches-view`, and puts `dims-arrows` on the canvas. The stylesheet dims each other
arrow and edge label to 0.15 (`viewer.html:1321-1324`). The hover calls the same function: a pointer over a
view dims for the view, a pointer over another block or off the canvas goes back to the selection
(`ui.js:1005-1015`). The proposal renames the class `touches-selection`.

**The highlight.** `highlightElements`, `addHighlight` and `clearHighlights` (`ui.js:787-806`) put `hl` on
nodes and `has-highlights` on the canvas. The stylesheet paints a highlighted block in the stroke and the
fill of its type, and dims each block that is not highlighted (`viewer.html:1281-1310`). The diagnostics
panel, the label of a context or an aggregate, an arrow click and a click on a copy use the same highlight,
and each of them closes the field editor first, so one highlight shows at a time.

**Copies.** A copy is a node of type `event_copy`, `view_copy` or `command_copy` with `copy_of` set to its
original (`model.js:223-240`). The exporter draws a copy in a slice that is two or more slices away from
the original, and the arrow starts or ends at the copy. In `examples/all_patterns.emod`, `RoomReserved` is
`event-1`, with copies `event_copy-1` (slice "Send Confirmation Email") and `event_copy-3` (slice "View
Unconfirmed Reservations"). Its arrows are `ReserveRoom -> RoomReserved`, `RoomReserved -> AvailableRoomsView`,
`event_copy-1 -> PendingConfirmationsView`, `event_copy-1 -> ConfirmationEmailReactor` and
`event_copy-3 -> UnconfirmedReservationsView`. A click on a copy today hides the field editor, highlights the
original and centres the canvas on it through `node:show` (`showOriginalOf`, `ui.js:138-143`). A copy has no
context menu, so no field editor opens on it.

**Readers of the selection.** The tooltip stays away from the selected node (`hoveredNode`, `ui.js:73-78`).
Delete and Backspace delete the selected node (`ui.js:1252-1266`). The field editor saves a field on blur
into the selected node (`ui.js:586-612`). `diagram:before-render` clears the selection (`viewer.js:127-135`),
and `restoreFieldEditor` opens the editor again after an in-place redraw (`ui.js:690-708`). The AI panel
takes the selected node as the focus of a change (`internal/frontend/desktop/ai-chat.js:361-365`).

**Bus events.** Modules talk over one bus (`bus.js`). `viewer.js` handles the events that come from other
modules: `node:delete` (`viewer.js:90-106`), `node:show` (`viewer.js:142-144`, centres the canvas) and
`ai:apply`. A viewer test gets the page store through the `mountAIPanel` mock and emits on the bus
(`viewer.test.js:4657-4667`). `ai-chat.js` imports `bus.js` and gets the store from `AIChat.mount`.

**Kinds of elements.** `internal/query` names the kinds `command`, `event`, `view`, `screen`, `automation`,
`translation`, `invariant`, `external_system` and `context` (`internal/query/names.go:12-15`,
`references.go:12-15`, `trace.go:12`). The viewer draws a screen only as `shows` boxes, labelled with the
screen; `Model.appearancesOf` lists them in the order of their slices (`model.js:242-250`).

**One frontend.** `task build:desktop` copies `internal/frontend/static/*` into
`cmd/emod-desktop/frontend/static/` (`Taskfile.yml:61-73`), `task build:web` copies it into `web/`
(`Taskfile.yml:110-120`), and `emod diagram --serve` serves it from `internal/frontend.FS`
(`internal/viewer/serve.go:33-41`). The desktop modules differ in nothing that a selection reads.

**Tests.** vitest on jsdom under `internal/frontend/tests/` (`task test:viewer`). Playwright under
`e2e-viewer/tests/` against the web bundle (`task test:e2e:viewer`). An e2e test can read an example file
(`e2e-viewer/tests/diagram-edits.spec.js:1-5`). `copies.spec.js` reads the computed paint and opacity of a
block and an arrow (`e2e-viewer/tests/copies.spec.js:316-327`).

## Tasks

### Task 1: Dim the arrows that do not touch a selected node of any kind

**Behavior:** While the field editor of a command, an event, a `shows` node, a view, an automation or a
translation is open, each arrow that starts or ends at the node, or at the original or a copy of its element,
stays at full strength. Each other arrow dims, with its labels. The hover over a view behaves as before.

**Acceptance Criteria:**
- [x] For each of the six kinds, with its field editor open, exactly the arrows that touch the node, its
  original or a copy of its element are at full strength, and every other arrow and edge label is dim.
- [x] With the field editor of a view open, the arrows of each copy of the view stay at full strength, as
  before; with the field editor of an event that has copies, the arrows of each copy stay too.
- [x] With the field editor of a node that no arrow touches, every arrow is dim.
- [x] The class that marks an arrow that stays is `touches-selection`, and no file under
  `internal/frontend/` names `touches-view`. A dim arrow and its labels are at 0.15 opacity, and the arrow
  under the pointer keeps its strength.
- [x] The hover is unchanged: a pointer over a view keeps only the arrows of the view; a pointer over a block
  that is no view, or off the canvas, goes back to the arrows of the selection, or to no dim when nothing is
  selected. The leaf that said every arrow stays at full strength while the field editor of a block that is
  no view is open now says that the arrows of that block stay.
- [x] `Model.originalAndCopies` gives the original and each copy of the element that a node draws, from the
  original or from a copy, and the dim reads it. `ui.js` holds no copy rule of its own.
- [x] In a real browser, on `examples/all_patterns.emod`, with the field editor of `ReserveRoom` open, the
  computed opacity of its two arrows is 1 and the computed opacity of an arrow that does not touch it is
  0.15.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — the dim acts on any node kind and reads the copy rule from the model;
  `viewAndItsCopies` goes.
- `internal/frontend/static/model.js` — `Model.originalAndCopies`.
- `internal/frontend/static/viewer.html` — the dim rule names `touches-selection`.
- `internal/frontend/tests/viewer.test.js` — "the arrows around a view" gains leaves for each kind and for
  event copies; its reads of the class move to the new name.
- `e2e-viewer/tests/selection.spec.js` — new; renders `examples/all_patterns.emod` and reads computed
  opacity.
- `e2e-viewer/tests/helpers.js`, `e2e-viewer/tests/copies.spec.js` — the paint and opacity readers of
  `copies.spec.js` move to `helpers.js`, so the two specs share them.

**Patterns to Follow:**
- `internal/frontend/static/ui.js:110-136`
- `internal/frontend/static/ui.js:1005-1015`
- `internal/frontend/static/viewer.html:1315-1324`
- `internal/frontend/static/model.js:223-240`
- `internal/frontend/tests/viewer.test.js:1141-1264`
- `internal/frontend/tests/viewer.test.js:209-220`
- `e2e-viewer/tests/copies.spec.js:316-327`
- `e2e-viewer/tests/copies.spec.js:461-480`
- `e2e-viewer/tests/diagram-edits.spec.js:1-5`
- `tasks/learnings.md:1275-1281`
- `tasks/learnings.md:1771-1777`

**Testable:** Yes

**Certainty:** high — `dimArrowsNotTouching` and `viewAndItsCopies` (`ui.js:110-136`) already do this for a
view and its copies; the task widens them to every kind.

**Blast radius:** low

**Verification:** `task test:viewer` passes. `task test:e2e:viewer` passes.

**Depends on:** None

### Task 2: Highlight the selected element and the node at the other end of each arrow that stays

**Behavior:** While a node is selected, the viewer highlights the node, the original and each copy of its
element, and the node at the other end of each arrow that stays. For a `shows` node, each appearance of its
screen stays highlighted too. Each other node dims, as for each highlight of the viewer. A selection of
another node moves the highlight, and a clear removes it.

**Acceptance Criteria:**
- [x] In a diagram shaped like `examples/all_patterns.emod` around `RoomReserved`, the field editor of
  `RoomReserved` highlights exactly `RoomReserved`, its two copies, `ReserveRoom`, `AvailableRoomsView`,
  `PendingConfirmationsView`, `UnconfirmedReservationsView` and `ConfirmationEmailReactor`.
- [x] The nodes at the other end are the ends of the arrows that the dim of Task 1 keeps. A copy at the
  other end is highlighted where the diagram draws it.
- [x] A selection of a node that no arrow touches highlights that node and its copies only.
- [x] A selection of a `shows` node highlights each appearance of its screen, the node at the other end of
  each of its arrows, and itself. The leaves of "the appearances of a screen" that expect no highlight for a
  selection of a node of another kind now state the new rule: the selected node and the ends of its arrows
  are highlighted, and no appearance is highlighted for it.
- [x] Opening the field editor of another node moves the highlight and the dim to that node. Escape, the
  close button and a click on the canvas leave no node highlighted and no arrow dim.
- [x] A selection sends no edit and leaves the source panel as it is, in a leaf that opens the model as a
  file.
- [x] In a real browser, on `examples/all_patterns.emod`, with the field editor of `RoomReserved` open, the
  seven nodes and the two copies above take the computed stroke of the highlight, and a node that is not
  highlighted takes the computed opacity of a dim block.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — the selection highlights its element and the other ends, beside the
  appearances of a screen.
- `internal/frontend/tests/viewer.test.js` — leaves for the highlight; the leaves of "the appearances of a
  screen" move to the new rule.
- `internal/frontend/tests/detail-panel.test.js` — only if its store fixture lacks a key that the highlight
  reads.
- `e2e-viewer/tests/selection.spec.js` — the computed paint of the highlight on `examples/all_patterns.emod`.

**Patterns to Follow:**
- `internal/frontend/static/ui.js:464-472`
- `internal/frontend/static/ui.js:777-806`
- `internal/frontend/static/model.js:242-250`
- `internal/frontend/static/viewer.html:1281-1310`
- `internal/frontend/tests/viewer.test.js:983-1139`
- `internal/frontend/tests/viewer.test.js:4151-4225`
- `internal/frontend/tests/detail-panel.test.js:8-21`
- `e2e-viewer/tests/copies.spec.js:351-358`
- `tasks/learnings.md:1757-1763`
- `tasks/learnings.md:2104-2110`
- `task:1`

**Testable:** Yes

**Certainty:** medium — the highlight of the appearances of a screen in `showDetailPanel` (`ui.js:469-472`)
is the precedent, but no highlight yet comes from the arrows that the dim keeps, and none joins two sets of
nodes in one highlight.

**Blast radius:** low

**Verification:** `task test:viewer` passes. `task test:e2e:viewer` passes. Build the web bundle with
`task build:web`, serve it, render `examples/all_patterns.emod`, open the field editor of `RoomReserved`,
and look.

**Depends on:** Task 1

### Task 3: Select a node with a click on its block

**Behavior:** A left click on a command, an event, a `shows` node, a view, an automation or a translation
selects it: its arrows stay, the other arrows dim, and the highlight of Task 2 shows. The field editor stays
shut. A click on another block moves the selection, and closes a field editor that is open on another node.
Escape and a click on the empty canvas clear the selection.

**Acceptance Criteria:**
- [x] A click on a block of each of the six kinds gives the same arrows at full strength and the same
  highlight as the field editor of that block, and the field editor stays shut. The leaf "stays shut when a
  block is left-clicked" and `e2e-viewer/tests/interaction.spec.js` "leaves the field editor closed when the
  node is clicked" pass unchanged.
- [x] A click on a second block moves the dim and the highlight to it. With the field editor of the first
  block open, the editor closes. A click on the block whose field editor is open keeps the editor open.
- [x] After a click selection, Escape and a click on the empty canvas leave no arrow dim and no node
  highlighted.
- [x] While a field of the open field editor holds the focus, a click on another block changes nothing: the
  editor stays open on its node, and the typed value goes to that node only.
- [x] After a click selection alone, Delete and Backspace with the focus outside any text field delete
  nothing. With the field editor open, they delete its node, as the leaves of "Delete and Backspace with a
  diagram element selected" say.
- [x] The tooltip of a node selected by a click shows when the pointer is over it. The node whose field
  editor is open shows none, as before.
- [x] A click selection sends no edit and leaves the source panel as it is.
- [x] In a real browser, on `examples/all_patterns.emod`, a click on `RoomReserved` gives the computed
  opacity and stroke of Task 2; a click on `ReserveRoom` then moves them; Escape then clears them. A drag
  that moves a block leaves no arrow dim after the drop.
- [x] No file under `internal/frontend/desktop/` changes. `task build:desktop` succeeds, and its copies of
  the changed modules are the same bytes as `internal/frontend/static/`.
- [x] `site/content/docs/viewer.md` says that a click on a node keeps the arrows into and out of it, dims
  the other arrows, highlights the nodes at their other end, and that Escape or a click on the empty canvas
  clears the selection.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — the click on a block selects through `UI.selectNode`; the guard of a
  focused field; Delete and the tooltip key on the open field editor.
- `internal/frontend/static/interaction.js` — only if a drag that moves a block reaches the click as a
  selection.
- `internal/frontend/tests/viewer.test.js` — leaves for the click selection, its moves, its clear, the
  focused field and Delete.
- `internal/frontend/tests/tooltip.test.js` — the leaf for the node whose field editor is open shows the
  editor; a leaf for a node selected by a click.
- `e2e-viewer/tests/selection.spec.js` — the click, the move, Escape and the drag in a real browser.
- `site/content/docs/viewer.md` — a paragraph on the selection.

**Patterns to Follow:**
- `internal/frontend/static/ui.js:1059-1135`
- `internal/frontend/static/ui.js:1234-1268`
- `internal/frontend/static/ui.js:73-78`
- `internal/frontend/static/ui.js:586-612`
- `internal/frontend/static/ui.js:138-143`
- `internal/frontend/static/interaction.js:676-718`
- `internal/frontend/tests/viewer.test.js:937-981`
- `internal/frontend/tests/viewer.test.js:4151-4225`
- `internal/frontend/tests/viewer.test.js:6308-6356`
- `internal/frontend/tests/tooltip.test.js:270-289`
- `e2e-viewer/tests/interaction.spec.js:279-286`
- `tasks/learnings.md:1757-1763`
- `tasks/learnings.md:2118-2124`
- `tasks/learnings.md:695-701`
- `tasks/learnings.md:1680-1686`
- `task:2`

**Testable:** Yes

**Certainty:** medium — the click delegation with its guard for a focused field (`ui.js:1059-1135`) and the
click on a copy, which highlights with no field editor (`ui.js:138-143`), are the precedent, but no
selection exists yet with no field editor open, and Delete, the tooltip and the save of a field on blur must
now tell the two apart.

**Blast radius:** low — the selection writes nothing to the model; the two paths that write, Delete and the
save of a field on blur, keep acting only on the node whose field editor is open, and leaves pin both.

**Verification:** `task test:viewer` passes. `task test:e2e:viewer` passes. `task build:desktop` succeeds
and its copies of `ui.js`, `model.js` and `interaction.js` match `internal/frontend/static/` byte for byte.
Build the web bundle with `task build:web`, serve it, render `examples/all_patterns.emod`, click nodes of
each kind, press Escape, and look. Run `emod diagram --serve examples/all_patterns.emod` and the desktop app
on the same file, and click `RoomReserved` in each.

**Depends on:** Task 2

### Task 4: Select the element of a copy with a click on the copy

**Behavior:** A click on a copy of an event, a view or a command selects the element that it copies. The
arrows of the original and of each copy stay, the original and each copy are highlighted with the nodes at
the other end, and the canvas centres on the original, as a click on a copy does today.

**Acceptance Criteria:**
- [ ] A click on a copy gives the same arrows at full strength and the same highlight as a click on its
  original, and both the copy and the original are highlighted. The leaf "highlights the … it copies when
  clicked", which expects the copy not highlighted, now expects both.
- [ ] The canvas centres on the original, as the leaves of "a copy" and `e2e-viewer/tests/copies.spec.js`
  "brings the event it copies to the middle of the canvas when clicked" say.
- [ ] The page store that the AI panel reads names the original as the selected node, so the focus of a
  change is never a copy.
- [ ] While a field of the open field editor holds the focus, a click on a copy changes nothing.
- [ ] A click on a copy whose original the diagram no longer holds changes nothing. A click on a copy asks
  the pipeline nothing.
- [ ] In a real browser, on `examples/all_patterns.emod`, a click on the copy of `RoomReserved` in the slice
  "View Unconfirmed Reservations" gives the computed highlight of `RoomReserved` and of
  `UnconfirmedReservationsView`, and the computed opacity 1 of the arrow from `ReserveRoom`.
- [ ] `site/content/docs/viewer.md` says that a click on a copy selects the element that it copies.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — the click on a copy selects its original through `UI.selectNode`, then
  centres the canvas on it.
- `internal/frontend/tests/viewer.test.js` — the leaves of "a copy" for the selection.
- `e2e-viewer/tests/selection.spec.js` — the click on a copy in a real browser.
- `site/content/docs/viewer.md` — one sentence on copies.

**Patterns to Follow:**
- `internal/frontend/static/ui.js:138-143`
- `internal/frontend/tests/viewer.test.js:2588-2716`
- `internal/frontend/tests/viewer.test.js:4657-4667`
- `e2e-viewer/tests/copies.spec.js:360-371`
- `task:3`

**Testable:** Yes

**Certainty:** high — `showOriginalOf` (`ui.js:138-143`) already handles the click on a copy, and Task 3
supplies the selection path that it now calls.

**Blast radius:** low

**Verification:** `task test:viewer` passes. `task test:e2e:viewer` passes.

**Depends on:** Task 3

### Task 5: Select a node by the kind and the name of its element from outside the canvas

**Behavior:** A module outside the canvas emits `node:select` on the bus with the page store, a kind and a
name. The viewer finds the node that draws that element, selects it as a click does, and centres the canvas
on it. The kinds are the kinds that `internal/query` names for elements the diagram draws: `command`,
`event`, `view`, `automation`, `translation` and `screen`. A screen selects its first appearance in the
order of the slices. A kind or a name that the diagram does not draw changes nothing.

**Acceptance Criteria:**
- [ ] `node:select` with kind `event` and name `RoomReserved` gives the same arrows at full strength and the
  same highlight as a click on `RoomReserved`, leaves the field editor shut, and centres the canvas on
  `RoomReserved`.
- [ ] With kind `screen`, it selects the first appearance of the screen in the order of the slices, and each
  appearance is highlighted.
- [ ] It never selects a copy: for an element with copies, it selects the original.
- [ ] A kind the diagram draws no node for (`invariant`, `external_system`, `context`), or a name the diagram
  does not hold, changes nothing, and a selection that was there stays.
- [ ] It sends no edit and leaves the source panel as it is.
- [ ] No file under `internal/frontend/desktop/` changes, and "only the desktop app holds AI code" passes.

**Affected Files/Modules:**
- `internal/frontend/static/viewer.js` — handles `node:select`.
- `internal/frontend/static/model.js` — `Model.nodeNamed`.
- `internal/frontend/tests/viewer.test.js` — leaves for `node:select`, with the store from the
  `mountAIPanel` mock.

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:90-106`
- `internal/frontend/static/viewer.js:142-144`
- `internal/frontend/static/ui.js:636-643`
- `internal/frontend/static/model.js:242-250`
- `internal/frontend/tests/viewer.test.js:4657-4667`
- `internal/frontend/tests/viewer.test.js:1056-1121`
- `internal/query/names.go:12-15`
- `internal/query/references.go:12-15`
- `tasks/learnings.md:2104-2110`
- `tasks/learnings.md:1007-1012`
- `task:3`

**Testable:** Yes

**Certainty:** high — `node:show` and `node:delete` (`viewer.js:90-106`, `142-144`) are bus events from
other modules that `viewer.js` handles, an entry of "Shown in" selects a node and then centres on it
(`ui.js:636-643`), and `Model.appearancesOf` (`model.js:242-250`) finds the appearances of a screen.

**Blast radius:** low

**Verification:** `task test:viewer` passes.

**Depends on:** Task 3

## Summary

- **Total tasks:** 5, all JavaScript in `internal/frontend/static`, with their vitest and Playwright leaves.
  The story needs no Go change, because the diagram document already gives each copy its original and each
  arrow its two ends.
- **Ordering:** Task 1 widens the dim that exists, through the selection that exists (the field editor), so
  the first commit changes the least. Task 2 adds the highlight to the same selection. Task 3 adds the new
  gesture, the click, which is the riskier change because Delete, the tooltip and the save of a field read
  the selection. Task 4 moves the click on a copy onto that path. Task 5 adds the entry point for other
  modules last, on the path that Task 3 makes.
- **Story criteria:** criterion 1 → Tasks 1 and 3. Criterion 2 → Task 2, with its example in a real browser
  on `examples/all_patterns.emod`. Criterion 3 → Task 1 (arrows of the copies), Task 2 (highlight of the
  copies) and Task 4 (a selection of the copy). Criterion 4 → Task 2 (through the field editor) and Task 3
  (through a click). Criterion 5 → each task: the behaviour is in the one frontend that each distribution
  serves, and Task 3 checks the desktop build and `emod diagram --serve`. None is deferred.
- **Decisions to confirm:** a click selects with no field editor. Delete and the tooltip keep keying on the
  open field editor, so a click cannot arm a delete. A selection of a copy holds its original. A copy at the
  other end is highlighted where it is drawn, and its original is not. A redraw clears a click selection.
  `node:select` takes the kinds of `internal/query`.
