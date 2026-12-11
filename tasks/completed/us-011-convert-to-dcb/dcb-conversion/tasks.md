# Convert to DCB on the context menu of a context in aggregate mode sends that context to the AI panel as a conversion

## Contents
1. Task 1: Name the mode of each context in the diagram document
2. Task 2: Show on the menu of a context the items that a module outside the viewer adds
3. Task 3: Send a conversion of a context to DCB from the chat
4. Task 4: Add Convert to DCB to the menu of a context in aggregate mode
5. Task 5: Describe Convert to DCB in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-011: Convert a context to DCB** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: "Convert to DCB" on a context). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, sections "Convert to DCB", "The page side" (the context menu
function in `ctx-actions.js`) and "Menus and keys".

This change lets a facilitator right-click a context in aggregate mode and choose Convert to DCB. The AI panel
opens and sends one change that converts that context, with the context as the focus. The result is a proposal
as for each change, so the group reads the tags and the `decides_on` clauses in the diff and accepts or rejects
the conversion as one change.

The criteria of the story that this change satisfies:

- The context menu of a context in aggregate mode has the item Convert to DCB. A context in DCB mode, and the
  web viewer, have no such item.
- Convert to DCB sends a change with that context as the focus. The panel shows the result as for each other
  change: the list of changes, the diff, the check result, Accept and Reject.

`AIService.Edit` takes the conversion with the key `convert_to_dcb`, puts the DCB brief into its prompt, and
checks the result with the rules of the DCB check. This change calls it and does not change it.

How this change reads the criteria, where the story does not settle them:

- **The mode on the page.** The page has the diagram document only, and no node of it names a mode today. The
  node of a context gets the key `mode` with the mode that the context declares. A context that declares no
  mode, or `mode = aggregate`, is in aggregate mode, as the linter reads it (`internal/linter/linter.go:270-280`).
- **The context menu of a context.** A right-click on the band or the label of a context and a right-click on
  the row or the label of one of its aggregates open the same menu today: it adds a slice to the first
  aggregate (`internal/frontend/static/ui.js:989-1012`). Convert to DCB shows on that menu and converts the
  context, whichever of the two the right-click landed on. The menu of a slice, a block or an arrow shows no
  added item.
- **The function that `ctx-actions.js` gives.** `CtxActions.addItem(store, nodeType, item)` keeps an item for
  one store; the menu of a container shows, after Add Slice, the label of each item added for `context` whose
  `shows` holds for the context; a click runs it with that context node and closes the menu. The model does
  not change, so the viewer emits no `diagram:edited`. With no item added the menus are as they are, and the
  web viewer adds none.
- **No item in DCB mode.** A context in mode `dcb` or `mixed` gets no Convert to DCB. A `mixed` context already
  takes tags and `decides_on`.
- **No item with no AI.** The item shows only while the last status of the AI panel says AI is configured, as
  the AI menu hides Show AI Panel with no AI configured.
- **What a click sends.** The panel opens, the chat switches to the change mode, and the chat sends one change
  through the path of each call: the instruction `Convert context "<name>" to mode dcb.`, the text that the
  source panel holds, the file name, the focus `{ kind: "context", name }` and `convert_to_dcb: true`. It goes
  through the status check, the progress of each attempt, Cancel, Escape and the tokens of the session. The
  instruction field keeps the text that the user typed. While a call runs, or while the diagram holds an edit
  that the source panel does not hold, the click opens the panel and sends nothing, and the panel shows why as
  for Send.
- **The result.** It is a proposal: `Focus: context <name>`, the notes, the list of changes, the check, Accept
  or Try Again, Reject, and the diff. Try Again and "Run again on the current text" send the conversion again,
  with the same context as the focus, whatever node is selected then. Accept and Undo work as for each change.

## Boundaries

**Out of scope:**
- The prompt and the check of a conversion: `AIService.Edit`, `internal/ai/edit` and `internal/ai/dcb` do not
  change.
- An added item on the menu of a slice, a block or an arrow.
- Convert to DCB for a context in mode `dcb` or `mixed`, as a native menu item, or as a key.
- The importer: `importer.ImportDiagram` reads no `mode`, and keeps dropping the mode, the tags and the
  `decides_on` of a model, as it does today.
- The JSON export, the CUE export and `internal/cue/schema.cue`: no mode, no tags and no `decides_on`.
- The list of changes of a conversion: an element that moves from an aggregate to its context lists as removed
  and added, as each element whose aggregate changes does.
- A conversion that waits until a call ends or a diagram edit is resolved: the click sends nothing then.
- The web viewer: no item, no AI code, and no change of what its menus show.

**Deferred:** None.

## Codebase Context

- **The diagram document.** `jsonDiagramNode` (`internal/export/diagram.go:48-73`) is a node of the document;
  `appendContext` (`diagram.go:244-265`) writes the node of a context with its optional `description`. The
  group `diagram json` of `internal/export/export_test.go` pins the context node
  (`export_test.go:3368-3395`). `emod_export` with format `diagram-json` answers the same document to MCP
  clients (`internal/mcp/server.go:338`). The importer decodes the document with no check of unknown keys
  (`internal/importer/diagram_edit.go:73`, `internal/importer/importer.go:258-265`). The viewer keeps each node of
  the document as it is (`internal/frontend/static/model.js:37`).
- **The context menu.** `showContextMenu(store, x, y, target)` (`internal/frontend/static/ui.js:953-982`) writes
  the items of a block, a container or a slice; `firstAggregateIdIn` and `containerMenuIdAt` (`ui.js:989-1012`) map a right-click on
  the band of a context to its first aggregate. The `contextmenu` listener is at `ui.js:1202-1262`. The click on
  an item runs `CtxActions.apply` (`internal/frontend/static/ctx-actions.js:65-87`) and emits `diagram:edited`
  when the model changed (`internal/frontend/static/viewer.js:1292-1316`).
  `internal/frontend/tests/construct-marks.test.js:235-244` pins the menu state `{ targetAggId: 'agg1' }` for
  the band of a context and the row of its aggregate. `viewer.test.js` has `menuItemFor(action)`
  (`internal/frontend/tests/viewer.test.js:213-220`) and `fromMenu` (`viewer.test.js:2834-2837`).
- **The chat.** `AIChat.mount` (`internal/frontend/desktop/ai-chat.js:185-260`) builds the mode control, the
  field, Send and Cancel. `switchMode` and `canSend` are at `ai-chat.js:261-275`. `sendInstruction` and
  `sendQuestion` (`ai-chat.js:353-373`) start a call through `runCall` (`ai-chat.js:375-421`). `editRequestOf`
  (`ai-chat.js:423-432`) writes the request; `selectedFocus` (`ai-chat.js:441-445`) reads the selection, and its
  body is read by a guard (`internal/desktop/binding_names_test.go:258-265`), so leave its form as it is.
  `sendAgain` (`ai-chat.js:523-525`) sends the latest instruction again for Try Again and Run again.
- **The panel.** `AIPanel.mount(store, service)` (`internal/frontend/desktop/ai-panel.js:61-108`) gives the chat
  an edit that asks `service.status()` first and refuses when AI is not configured (`ai-panel.js:110-128`).
  `setOpen` and `configured` are at `ai-panel.js:198-209`. `ai-panel.js` and `ai-chat.js` import the shared
  modules as `../static/<module>.js`, a path that holds both in the repo and in the frontend that
  `build:desktop` assembles (`Taskfile.yml:61-79`), so `../static/ctx-actions.js` is the module that the viewer
  imports.
- **The guide.** `site/content/docs/ai.md` has "Change the model with an instruction" (`ai.md:287-347`),
  "Undo an accepted change" (`ai.md:348-368`), "Ask a question about the model" (`ai.md:369-410`) and "Data that
  leaves your machine" (`ai.md:411-433`). `TestAIGuide` (`internal/desktop/ai_guide_test.go:13-80`) pairs each
  quoted label with the file that writes it; `sectionOf` reads one section, with the ranges "Change the model
  with an instruction" to "Undo an accepted change" and "Ask a question about the model" to "Data that leaves
  your machine".

## Tasks

### Task 1: Name the mode of each context in the diagram document

**Behavior:** The node of a context in the diagram document gets the key `mode` with the mode that the context
declares: `aggregate`, `dcb` or `mixed`. A context that declares no mode gets no key, so the document of a model
that declares no mode keeps its bytes. No other node gets the key, and the importer does not read it.

**Acceptance Criteria:**
- [x] A context with `mode = dcb` gives a node whose `mode` is `dcb`; `mode = mixed` gives `mixed`;
  `mode = aggregate` gives `aggregate`.
- [x] A context that declares no mode gives a node with no `mode` key.
- [x] For each model of `examples.All()` that declares no mode, no node of its diagram document has a `mode`
  key.
- [x] In the document of `examples/dcb_model.emod`, the node of the context is the only node with a `mode` key.
- [x] `go test -tags unit ./internal/importer/... ./internal/pipeline/...` passes.

**Affected Files/Modules:**
- `internal/export/diagram.go` — `Mode` on `jsonDiagramNode`, written by `appendContext`
- `internal/export/export_test.go` — leaves in the group `diagram json`

**Patterns to Follow:**
- `internal/export/diagram.go:48-73`
- `internal/export/diagram.go:244-265`
- `internal/export/export_test.go:3368-3395`
- `tasks/learnings.md:41-44`
- `tasks/learnings.md:201-204`
- `tasks/learnings.md:256-259`

**Testable:** Yes — through `export.ExportDiagramJSON`, decoding the document.

**Certainty:** high — the context node already writes an optional `description` (`diagram.go:249-257`), and the
group `diagram json` pins the context node (`export_test.go:3368-3395`).

**Blast radius:** low — an optional key on a context node, absent for a model that declares no mode;
`emod_export` with format `diagram-json` answers it to MCP clients, and no reader of the document fails on an
unknown key.

**Verification:** `go test -tags unit ./internal/export/... ./internal/importer/... ./internal/pipeline/...`

**Depends on:** None

### Task 2: Show on the menu of a context the items that a module outside the viewer adds

**Behavior:** `ctx-actions.js` gives `CtxActions.addItem(store, nodeType, item)`, `CtxActions.itemsFor(store,
nodeType, node)` and `CtxActions.runItem(store, action)`. An item is `{ action, label, shows(node), run(node) }`.
The menu of a container, opened over a context or one of its aggregates, shows after Add Slice the label of each
item added for `context` whose `shows` holds for the context of the container: the context that the menu targets,
or the context that holds the aggregate that it targets. A click on such an item runs it once with that context
node and closes the menu, and the viewer emits no `diagram:edited`. With no item added, each menu shows what it
shows today.

**Acceptance Criteria:**
- [x] `itemsFor` answers the items added for that store and that node type whose `shows` holds, in the order
  added; an item added for one store is not an item of another store.
- [x] With an item added for `context` whose `shows` holds, a right-click on the band of a context in aggregate
  mode shows Add Slice and the label of the item; a right-click on the row of one of its aggregates shows the
  same items.
- [x] An item whose `shows` does not hold for that context does not show.
- [x] A click on the item runs it once with the node of the context, closes the menu, emits no
  `diagram:edited`, and leaves `store.nodes` as they were.
- [x] With no item added, the menu of a context holds exactly Add Slice, as in the web viewer.
- [x] The menu of a slice header and the menu of a block show no item added for `context`.
- [x] The menu state of a container menu with no added item stays as
  `internal/frontend/tests/construct-marks.test.js` pins it.

**Affected Files/Modules:**
- `internal/frontend/static/ctx-actions.js` — `addItem`, `itemsFor` and `runItem`
- `internal/frontend/static/ui.js` — the added items in the menu of a container
- `internal/frontend/static/viewer.js` — a click on an added item runs it and closes the menu
- `internal/frontend/tests/ctx-actions.test.js` — the items of a store
- `internal/frontend/tests/viewer.test.js` — the menu of a context with and without an added item

**Patterns to Follow:**
- `internal/frontend/static/ctx-actions.js:1-91`
- `internal/frontend/static/ui.js:949-1012`
- `internal/frontend/static/ui.js:1202-1262`
- `internal/frontend/static/viewer.js:1292-1316`
- `internal/frontend/tests/ctx-actions.test.js:1-125`
- `internal/frontend/tests/viewer.test.js:209-220`
- `internal/frontend/tests/viewer.test.js:2834-2837`
- `internal/frontend/tests/construct-marks.test.js:124-129`
- `internal/frontend/tests/construct-marks.test.js:235-244`
- `tasks/learnings.md:526-530`
- `tasks/learnings.md:531-535`
- `tasks/learnings.md:1255-1260`

**Testable:** Yes — through `CtxActions` and through a right-click and a click on the rendered viewer in
`viewer.test.js`.

**Certainty:** medium — the built-in items of `showContextMenu` (`ui.js:953-982`) and their click
(`viewer.js:1292-1316`) are the precedent; no item has been added from another module at run time, and the
context of a menu that targets the first aggregate (`ui.js:989-1012`) is read here for the first time.

**Blast radius:** low — the code ships to the web viewer, which adds no item, so its menus stay as they are; an
added item changes no model.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 3: Send a conversion of a context to DCB from the chat

**Behavior:** `AIChat.mount` answers `convertToDCB(contextName)` beside `showAttempt` and `undo`. It removes the
result and the attempt lines that the chat shows, switches the chat to the change mode, and starts through
`runCall` a change with the instruction `Convert context "<name>" to mode dcb.`, the text of the source panel,
the open file, the focus `{ kind: "context", name }` and `convert_to_dcb: true`. The line of the running call
names the conversion. The instruction field keeps its text. While a call runs, or while a diagram edit is
unresolved, it starts nothing. Try Again and "Run again on the current text" send a conversion again as a
conversion with its context as the focus. A typed instruction sends no `convert_to_dcb` key and keeps the
selection as its focus.

**Acceptance Criteria:**
- [x] `convertToDCB('Reservations')` calls the edit of the chat once with `call_number`, the instruction
  `Convert context "Reservations" to mode dcb.`, the source, the file name, the focus
  `{ kind: 'context', name: 'Reservations' }` and `convert_to_dcb: true`.
- [x] The proposal of a conversion shows `Focus: context Reservations`, the list of changes, the check, Accept or
  Try Again, Reject and the diff, as for a typed instruction; Accept emits `ai:apply`, and Undo takes it back.
- [x] In the ask mode, `convertToDCB` switches the chat to the change mode: the Change control is checked and the
  field takes an instruction.
- [x] The text that the user typed in the field stays in the field.
- [x] While a call runs, `convertToDCB` starts no second call; while the diagram holds an edit that the source
  panel does not hold, it starts no call and the chat shows the notice to resolve the diagram edit.
- [x] Try Again after a conversion that adds an error, and "Run again on the current text" after the source
  changed, each send `convert_to_dcb: true` with the context as the focus, with another node selected.
- [x] A typed instruction sends no `convert_to_dcb` key, and Try Again after it sends none.
- [x] Cancel and Escape stop a conversion that runs, and the chat shows the line of a stopped call.
- [x] Each stub answer of an edit in `ai-chat.test.js` holds each key that the chat reads, so vitest reports no
  unhandled error.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — `convertToDCB`, the conversion in the request, and a conversion in
  Try Again and Run again
- `internal/frontend/tests/ai-chat.test.js` — a group for a conversion

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:185-260`
- `internal/frontend/desktop/ai-chat.js:261-275`
- `internal/frontend/desktop/ai-chat.js:336-373`
- `internal/frontend/desktop/ai-chat.js:375-445`
- `internal/frontend/desktop/ai-chat.js:523-525`
- `internal/frontend/tests/ai-chat.test.js:199-345`
- `internal/frontend/tests/ai-chat.test.js:1645-1680`
- `internal/frontend/tests/ai-chat.test.js:1681-1796`
- `internal/frontend/tests/ai-chat.test.js:1797-2011`
- `internal/desktop/binding_names_test.go:258-265`
- `tasks/learnings.md:2105-2110`
- `tasks/learnings.md:2112-2117`
- `tasks/learnings.md:2168-2173`

**Testable:** Yes — through `AIChat.mount` with a fake edit, as `ai-chat.test.js` drives Send and Try Again.

**Certainty:** high — `sendInstruction` and `sendQuestion` (`ai-chat.js:353-373`) each start a call through
`runCall` (`ai-chat.js:375-421`), and `sendAgain` (`ai-chat.js:523-525`) sends the latest call again.

**Blast radius:** high — a conversion sends the model source to the provider, as a Send does.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 4: Add Convert to DCB to the menu of a context in aggregate mode

**Behavior:** `AIPanel.mount` adds the item `Convert to DCB` (action `convert-to-dcb`) for `context` with
`CtxActions.addItem`. It shows for a context node with no `mode` or with `mode` `aggregate`, while the last status
of the panel says AI is configured, and never for `dcb` or `mixed`. Its run opens the panel and calls
`convertToDCB` of the chat with the label of the context, so the conversion goes through the status check, the
tokens of the session and Cancel as each change.

**Acceptance Criteria:**
- [x] After a mount with a configured status, a context node with no `mode` and one with `mode` `aggregate` get
  the item Convert to DCB, and one with `mode` `dcb` or `mixed` does not.
- [x] With a status that says AI is not configured, no context node gets the item.
- [x] Running the item on a hidden panel opens the panel and sends one edit through the service, with
  `convert_to_dcb: true` and the context as the focus; the tokens of its answer add to the tokens of the session.
- [x] When the status at the call says AI is not configured, running the item shows the refusal of a change and
  sends no edit.
- [x] In the built app, with a probe module and the stand-in OpenAI server: a right-click on the band of the
  context `Reservations` of `examples/specs_hotel.emod` shows Convert to DCB; a click sends one request whose
  system prompt holds the brief and whose user turn holds the instruction and names the context as the focus;
  the chat shows the proposal. A right-click on the context of `examples/dcb_model.emod` shows no Convert to DCB.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the item Convert to DCB, added at mount
- `internal/frontend/tests/ai-panel.test.js` — a group for the item

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:61-128`
- `internal/frontend/desktop/ai-panel.js:176-209`
- `internal/frontend/tests/ai-panel.test.js:169-237`
- `internal/frontend/tests/ai-panel.test.js:555-717`
- `internal/frontend/tests/ai-panel.test.js:848-870`
- `tasks/learnings.md:1994-1999`
- `tasks/learnings.md:2085-2090`
- `tasks/learnings.md:2092-2097`
- `tasks/learnings.md:2133-2138`
- `tasks/learnings.md:1904-1909`
- `tasks/learnings.md:1945-1950`
- `task:2`
- `task:3`

**Testable:** Yes — through `AIPanel.mount` with a fake service, reading the items with `CtxActions.itemsFor`
and running the item with `CtxActions.runItem`; the built-app check covers the right-click in the native window.

**Certainty:** medium — `AIPanel.mount` gives the chat its calls through the status check
(`ai-panel.js:85-128`); no desktop module has added an item to a menu of the viewer, and no built-app check has
right-clicked a context.

**Blast radius:** high — one click on the item sends the model source to the provider.

**Verification:** `task test:viewer`; then `task build:desktop` and the built-app check with a probe module and
the stand-in OpenAI server on port 11434

**Depends on:** Task 1, Task 2, Task 3

### Task 5: Describe Convert to DCB in the AI guide

**Behavior:** `site/content/docs/ai.md` gets a section "Convert a context to DCB" after "Undo an accepted change"
and before "Ask a question about the model". It says where the item Convert to DCB shows (the menu of a context
in aggregate mode, from its band or from the row of one of its aggregates), that a context in mode `dcb` or
`mixed`, the web viewer and an app with no AI configured show no such item, that a click opens the panel and
sends one change with the context as the focus, that the result is a proposal as for each change, that the check
holds the `dcb/*` rules and the mode rules, and that Try Again and Run again keep the conversion. The section on
a change says that the prompt of a change to a model with a context in mode `dcb` or `mixed` also holds a brief
on DCB modelling. "Data that leaves your machine" says what a conversion sends.

**Acceptance Criteria:**
- [x] `TestAIGuide` fails when the section on a conversion or `ai-panel.js` stops quoting `Convert to DCB`; the row
  writes the label as `ai-panel.js` writes the string, with its quotes, and reads the guide with `sectionOf`.
- [x] `TestAIGuide` fails when the section on a conversion stops naming `dcb-in-aggregate-mode` and
  `aggregate-in-dcb-mode`.
- [x] `TestAIGuide` fails when "Data that leaves your machine" stops saying that a conversion sends what a change
  by instruction sends, with the DCB brief.
- [x] No existing `sectionOf` range of `TestAIGuide` holds the new section.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — the section on a conversion, a sentence in the section on a change, and a
  sentence in "Data that leaves your machine"
- `internal/desktop/ai_guide_test.go` — rows for the label and the sentences

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:13-80`
- `site/content/docs/ai.md:287-368`
- `site/content/docs/ai.md:411-433`
- `tasks/learnings.md:2203-2208`
- `tasks/learnings.md:2287-2292`

**Testable:** Yes — `TestAIGuide` checks the label and the sentences, and leaves the rest of the prose free.

**Certainty:** high — `TestAIGuide` (`ai_guide_test.go:13-80`) pairs each label with the file that writes it,
and `sectionOf` reads one section.

**Blast radius:** low — documentation.

**Verification:** `task build:wasm`, then `go test -tags unit -run TestAIGuide ./internal/desktop/`

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the mode of a context in the diagram document (Task 1) and the items that a module adds to the menu of
  a context (Task 2) come first, each with a test of its own and no AI code; the chat sends a conversion against
  a fake edit (Task 3); the AI panel adds Convert to DCB and joins the three, where the built app shows the whole
  flow (Task 4); the guide last (Task 5). Tasks 1, 2 and 3 do not depend on each other.
- Criteria: criterion 1 (the item for a context in aggregate mode, none in DCB mode or in the web viewer) in
  Tasks 1, 2 and 4; criterion 2 (a change with the context as the focus, shown as each change) in Tasks 3 and 4.
- Certainty: Tasks 1, 3 and 5 repeat a pattern of the repo; Tasks 2 and 4 are medium, because no module has
  added an item to the menu of the viewer. No task is low.
- Blast radius: high for Tasks 3 and 4, which add a way to send the model source to the provider; low for the
  rest.
