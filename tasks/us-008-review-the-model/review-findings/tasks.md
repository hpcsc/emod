# The AI findings show in the diagnostics panel at the current place of their elements

## Contents
1. Task 1: Show in the diagnostics panel the diagnostics that a module outside the viewer adds
2. Task 2: Move findings to their elements in a new text through AIService.MoveFindings
3. Task 3: Show the findings of a review in the diagnostics panel with the AI label and the confidence
4. Task 4: Move the findings after each change of the text of the source panel
5. Task 5: Drop the findings when another model opens

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-008: Review the model from the panel** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: the Review button). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, section "The Review button", and in
`docs/proposals/ai/02-semantic-model-review.md`, section "Desktop app" and Phase 6.

This change shows each finding of a review in the diagnostics panel of the viewer, beside the diagnostics of the
check, with the label `AI` and its confidence. A finding stays on its element while the group changes the text: after
each change, the finding moves to the place of its element in the new text, and a finding whose element is gone
leaves the panel.

The criteria of the story that this change satisfies:

- The findings show in the diagnostics panel next to the lint findings, each with an `AI` label and its confidence.
  (The marks on the diagram are not part of this change.)
- After a change of the text, each finding moves to its element in the new text. A finding whose element is gone
  drops out.

How this change reads the criteria, where the story does not settle them:

- **Where a finding shows.** In the list of the diagnostics panel, after the diagnostics of the parse, in the order of
  their place in the source. Each shows its severity, its location, the label `AI`, the rule in brackets, the message
  and its confidence as `confidence 0.85`, with two decimals. The badge counts both lists by severity. The source
  panel shows no finding: its gutter and the line under the caret keep showing the diagnostics of the parse only.
- **The panel opens.** A review that answers opens the diagnostics panel, also when the facilitator closed it before,
  because the facilitator asked for the review. A move leaves the panel open or closed as it is.
- **A click on a finding.** It does what a click on a diagnostic does: the caret moves to the line of the finding and
  the diagram highlights the node declared at that line.
- **A new review.** Its findings replace the findings of the last review. A review with no finding clears them. A
  review that fails, is stopped, or is refused leaves them as they are.
- **The move.** The Go side finds the element of each finding in the parse of the new text, as `Element.PositionIn`
  finds it, and gives the finding the line and the column of the element. It is the same check that the review makes
  on the answer of the model, so a finding never points at a line that only the old text had.
- **When a finding moves.** After each change of the text of the source panel: a typed key, an accepted change, an
  Undo, a reload of the same file from disk. The page sends one move at a time, and sends again with the newest text
  when the text changed while a move was out. A review that answers for a text that changed while it ran moves at
  once.
- **A text that does not parse.** The findings stay where they were until the text parses again, because a half-typed
  line would otherwise drop every finding below it.
- **Another model.** An open of another file, an Open Recent, a drop, an open from the system, or a model with no file
  takes every finding out of the panel. A save or a Save As of the reviewed model keeps them, and they follow the new
  path.
- **The web viewer.** The diagnostics panel can show diagnostics that a module outside the viewer adds, and nothing in
  the web viewer or in `emod diagram --serve` adds one, so their panel draws as it does today.

## Boundaries

**Out of scope:**
- The diagram: no mark on a node for a finding in this change.
- The source panel: no gutter mark and no line under the caret for a finding.
- The direction and the evidence of a finding: the panel does not show them.
- Findings sorted among the diagnostics of the parse: they follow them.
- Findings kept across a reload of the page or across another model.
- `internal/ai/review` does not change; the move uses `Element.PositionIn` as it is.
- AI code in `internal/frontend/static`: the viewer adds a way to show added diagnostics, and names no AI, no review
  and no finding.

**Deferred:**
- A mark on the diagram for the node of each finding.
- The rejection of a finding, and a finding sent to the AI panel as an instruction.

## Codebase Context

- **The diagnostics panel.** `updateDiagnosticsPanel(store, diagnostics, options)` (`internal/frontend/static/ui.js:300-344`)
  draws `store.diagnostics` as `.diag-item` rows with the severity, the location, the rule and the message, each
  through `Renderer.esc`; `handleDiagnosticClick` (`:354-401`) reads the row's index into `store.diagnostics`, emits
  `diagnostic:clicked`, and highlights the nodes whose position has the file and the line of the diagnostic;
  `viewer.js:79-88` redraws the panel on `diagnostics:changed` and moves the caret on `diagnostic:clicked`. The CSS of
  the rows is in `internal/frontend/static/viewer.html:344-380`. `Severity.buildCountText` and `Severity.mostSevere`
  (`internal/frontend/static/severity.js`) make the badge. `internal/frontend/tests/diagnostics-highlight.test.js`
  builds the panel with a fresh `createStore`.
- **Items added from outside the viewer.** `CtxActions.addItemForContexts` (`internal/frontend/static/ctx-actions.js:90-121`)
  and `store.addedItemsForContexts` (`internal/frontend/static/store.js:21`) are how a desktop module adds to a menu
  of the viewer with no AI code in it (`tasks/learnings.md:2376-2381`).
- **One request at a time.** `tokenizePanelText` (`internal/frontend/static/viewer.js:760-788`) keeps one request open
  and sends again when the text changed meanwhile. `source:changed` fires for a typed key and for each write of the
  panel from a script (`internal/frontend/static/source-panel.js:27-45`).
- **Another file.** The chat follows the open file with `model:updated`, `model:saved { previousFile }` and
  `sameFile` (`internal/frontend/desktop/ai-chat.js:252-255`, `:321-339`, `:625-660`, `:837-843`); a save moves
  `store.currentFile` with no event of an open (`tasks/learnings.md:2139-2144`).
- **The element of a finding.** `review.Element.PositionIn(model)` (`internal/ai/review/element.go:15-27`) finds the one
  declaration of the kind and the name, inside the scope when one is given, and answers its name position; `oracle.Parse`
  gives the model and the parse diagnostics of a source.
- **The service.** `AIService.Review` answers a `reviewReport` of `finding` values; the requests of `AIService` are
  read with `DisallowUnknownFields` (`internal/desktop/ai_service.go:329-367`).
- **The panel.** `AIPanel.mount` (`internal/frontend/desktop/ai-panel.js:62-121`) builds the chat and gives it each call
  of the service; it reads the answer of each call in `callAfterStatus` (`:123-139`). A desktop module that a desktop
  module imports must be copied by `build:desktop` (`Taskfile.yml:64-71`), which `TestFrontendAssembly`
  (`internal/desktop/frontend_assembly_test.go:17-40`) enforces.
- **The hand-built stores.** `ai-panel.test.js` and `platform.desktop.test.js` build their own store and mount the real
  panel, so a new field of the store that a desktop module reads goes into both (`tasks/learnings.md:2383-2388`).

## Tasks

### Task 1: Show in the diagnostics panel the diagnostics that a module outside the viewer adds

**Behavior:** `UI.setAddedDiagnostics(store, diagnostics, options)` keeps a list of diagnostics in
`store.addedDiagnostics` and redraws the diagnostics panel, which lists them after the diagnostics of the parse, each
with its label and its detail.

**Acceptance Criteria:**
- [x] `createStore` answers `addedDiagnostics` as an empty list.
- [x] The panel lists the added diagnostics after the diagnostics of the parse. Each shows its severity, its location,
  its label, its rule in brackets, its message and its detail; a diagnostic of the parse shows no label and no detail.
- [x] A label, a detail and a message that hold markup show as text.
- [x] The badge counts the diagnostics of the parse and the added ones by severity, and the panel shows while either
  list has an entry; with both lists empty, the badge and the panel hide.
- [x] A redraw of the panel after a parse keeps the added diagnostics.
- [x] Setting a list opens a panel that the user closed; with `reopen: false`, it leaves the panel closed.
- [x] A click on an added diagnostic emits `diagnostic:clicked` with it, and highlights the node declared at its file
  and its line; with no such node, the row is marked as not rendered, as for a diagnostic of the parse.
- [x] No file of `internal/frontend/static` names AI, a review or a finding.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — `setAddedDiagnostics`, and the list, the badge and the click of the panel
- `internal/frontend/static/store.js` — `addedDiagnostics`
- `internal/frontend/static/viewer.html` — the style of the label and the detail of a row
- `internal/frontend/tests/added-diagnostics.test.js` — new

**Patterns to Follow:**
- `internal/frontend/static/ui.js:299-434`
- `internal/frontend/static/ctx-actions.js:90-121`
- `internal/frontend/static/store.js:1-76`
- `internal/frontend/static/viewer.html:344-380`
- `internal/frontend/tests/diagnostics-highlight.test.js:1-60`
- `tasks/learnings.md:1254-1259`
- `tasks/learnings.md:2223-2228`
- `tasks/learnings.md:521-525`

**Testable:** Yes

**Certainty:** medium — the panel and the items of `CtxActions` are the precedents; no surface of the viewer draws
entries that it did not compute beside its own.

**Blast radius:** low — the panel ships to the web viewer, where nothing adds a diagnostic.

**Verification:** `task test:viewer` passes with no Errors line.

**Depends on:** None

### Task 2: Move findings to their elements in a new text through AIService.MoveFindings

**Behavior:** `AIService.MoveFindings(request)` takes a source, a file name and findings, finds the element of each
finding in the parse of the source, and answers the findings whose element the source declares, at the line and the
column of the element.

**Acceptance Criteria:**
- [x] A finding on the event `PaymentTaken` moves two lines down when two lines are added above `PaymentTaken`, and
  keeps every other key as it was sent.
- [x] A finding whose element the source no longer declares, such as an event that was renamed, is left out.
- [x] A finding whose element the source declares two times with no scope that picks one is left out, as the review
  leaves it out.
- [x] The answer lists the findings in the order of their place in the source, by line and then by column.
- [x] Each finding names the file of the request, and `input.emod` for a request with no file name.
- [x] A request with no findings answers an empty list, not null.
- [x] A source that does not parse answers the error envelope with each parse error on its own line.
- [x] A request with an unknown key, or that is not JSON, answers the error envelope.
- [x] The move answers with AI not configured and makes no model call.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `MoveFindings`, the request reader, `findingsToMove` and `movedFindings`
- `internal/desktop/ai_service_test.go` — a group `move findings` of `TestAIService`, after the group `review`

**Patterns to Follow:**
- `internal/ai/review/element.go:15-36`
- `internal/ai/review/review.go:52-63`
- `internal/desktop/ai_service.go:352-367`
- `internal/desktop/ai_service_test.go:1328-1400`
- `tasks/learnings.md:2244-2249`
- `tasks/learnings.md:2390-2395`

**Testable:** Yes

**Certainty:** high — `Element.PositionIn` is the check, and the request reader repeats `askRequestIn`.

**Blast radius:** low — a parse with no model call, no setting and no key.

**Verification:** `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** None

### Task 3: Show the findings of a review in the diagnostics panel with the AI label and the confidence

**Behavior:** A new desktop module, `AIFindings`, holds the findings of the last review and shows them in the
diagnostics panel as added diagnostics with the label `AI` and the confidence. `AIPanel.mount` mounts it and hands it
each review that answers.

**Acceptance Criteria:**
- [x] A review that answers two findings, at the confidences 0.9 and 0.856, shows two added diagnostics with the label
  `AI` and the details `confidence 0.90` and `confidence 0.86`, with the severity, the location, the rule and the
  message of each finding.
- [x] A review that answers opens a diagnostics panel that the user closed.
- [x] A second review replaces the findings of the first; a review with no findings clears them.
- [x] A review that answers an error, a review that is stopped, and a review that is refused for AI not configured
  leave the findings as they are.
- [ ] `AIFindings` remembers the text and the file that each review was sent for.
- [x] `build:desktop` copies `ai-findings.js`, and `TestFrontendAssembly` passes.
- [x] `TestServiceWireKeys` requires each field that `ai-findings.js` reads off a finding to be a key that `finding`
  writes.
- [x] The hand-built stores of `ai-panel.test.js` and `platform.desktop.test.js` carry `addedDiagnostics`, and both
  suites pass.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-findings.js` — new
- `internal/frontend/tests/ai-findings.test.js` — new
- `internal/frontend/desktop/ai-panel.js` — mounts `AIFindings` and hands it each review that answers
- `internal/frontend/tests/ai-panel.test.js` — leaves of the hand-off, and the hand-built store
- `internal/frontend/tests/platform.desktop.test.js` — the hand-built store, and a leaf that a review in the mounted
  page fills the diagnostics panel
- `internal/desktop/binding_names_test.go` — a leaf of `TestServiceWireKeys`
- `Taskfile.yml` — one copy line in `build:desktop`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:62-139`
- `internal/frontend/desktop/ai-chat.js:185-263`
- `internal/frontend/tests/ai-panel.test.js:873-963`
- `internal/desktop/binding_names_test.go:296-314`
- `internal/desktop/frontend_assembly_test.go:17-40`
- `Taskfile.yml:64-71`
- `task:1`
- `tasks/learnings.md:2383-2388`
- `tasks/learnings.md:2160-2165`
- `tasks/learnings.md:2084-2089`

**Testable:** Yes

**Certainty:** medium — `AIChat` and `AIPanel` are the shape of a desktop module; no desktop module writes into a
surface of the viewer other than the context menu.

**Blast radius:** low — it shows what the review answered, and sends nothing.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 1

### Task 4: Move the findings after each change of the text of the source panel

**Behavior:** After each change of the text of the source panel, `AIFindings` sends the text, the file name and its
findings to `AIService.MoveFindings`, one request at a time, and shows the findings that come back at their new
places.

**Acceptance Criteria:**
- [ ] After a review that gives a finding on the event `PaymentTaken`, two lines typed above `PaymentTaken` show the
  finding two lines further down.
- [ ] After `PaymentTaken` is renamed in the source panel, the finding leaves the panel.
- [ ] A change that an accepted change, an Undo or a reload of the same file from disk writes moves the findings as a
  typed change does.
- [ ] A change of the text while a move is out sends one more move with the newest text when the first answers; an
  answer for a text that the source panel no longer holds moves nothing.
- [ ] An answer with an error, as for a text that does not parse, leaves the findings where they were.
- [ ] A review that answers for a text that changed while it ran moves its findings to the current text at once.
- [ ] A move that is out when a new review answers does not replace the findings of the new review.
- [ ] With no findings, a change of the text sends no move.
- [ ] A move leaves the diagnostics panel open or closed as it was.
- [ ] `TestServiceWireKeys` pairs the keys of the move request that `ai-findings.js` sends with the tags of
  `findingsToMove`, and requires each field that it reads off the answer of a move to be a key that `movedFindings`
  writes.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-findings.js` — the move after each `source:changed`
- `internal/frontend/tests/ai-findings.test.js` — a group `the move`
- `internal/frontend/desktop/platform.desktop.js` — `aiPanelService.moveFindings`
- `internal/frontend/tests/bindings-stub.js` — `AIService.MoveFindings`
- `internal/frontend/tests/platform.desktop.test.js` — a leaf that a typed change in the mounted page calls
  `AIService.MoveFindings`
- `internal/desktop/binding_names_test.go` — two leaves of `TestServiceWireKeys`

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:760-788`
- `internal/frontend/static/source-panel.js:27-45`
- `internal/frontend/desktop/platform.desktop.js:565-584`
- `internal/frontend/tests/bindings-stub.js:121-150`
- `internal/desktop/binding_names_test.go:258-274`
- `task:2`
- `task:3`
- `tasks/learnings.md:2167-2172`
- `tasks/learnings.md:858-863`
- `tasks/learnings.md:2174-2179`

**Testable:** Yes

**Certainty:** medium — `tokenizePanelText` is the one-request-at-a-time precedent; there the answer is never
replaced by another source of the same state, while here a new review can land while a move is out.

**Blast radius:** low — a move makes no model call and writes nothing.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 2, Task 3

### Task 5: Drop the findings when another model opens

**Behavior:** `AIFindings` takes every finding out of the diagnostics panel when another model opens, and keeps them
across a save of the reviewed model.

**Acceptance Criteria:**
- [ ] An Open of another file, an Open Recent, a drop and an open from the system each take every finding out of the
  panel.
- [ ] A model with no file that replaces a reviewed file takes every finding out of the panel.
- [ ] A Save and a Save As of the reviewed model keep the findings, and an open of another file after a Save As still
  takes them out.
- [ ] A reload of the same file from disk keeps the findings and moves them.
- [ ] A move that answers after another model opened changes nothing.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-findings.js` — the file of the review, followed through `model:updated` and
  `model:saved`
- `internal/frontend/tests/ai-findings.test.js` — a group `another model`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:252-263`
- `internal/frontend/desktop/ai-chat.js:321-339`
- `internal/frontend/desktop/ai-chat.js:625-660`
- `internal/frontend/desktop/ai-chat.js:837-843`
- `tasks/learnings.md:2139-2144`
- `tasks/learnings.md:936-941`
- `tasks/learnings.md:2174-2179`

**Testable:** Yes

**Certainty:** high — the accepted proposals of the chat follow the open file with the same events and `sameFile`.

**Blast radius:** low — it hides findings and sends nothing.

**Verification:** `task test:viewer` passes with no Errors line.

**Depends on:** Task 4

## Summary

- 5 tasks. The two seams come first and stand apart: the viewer's added diagnostics (Task 1) and the Go move (Task 2).
  The desktop module then shows the findings (Task 3), moves them with the text (Task 4), and drops them for another
  model (Task 5).
- Criterion 2, its half on the diagnostics panel: Tasks 1 and 3. Criterion 4: Tasks 2, 4 and 5.
- No task is blast radius high: nothing here calls the model or reads a key. Tasks 1, 3 and 4 are medium certainty;
  Tasks 2 and 5 repeat `Element.PositionIn` and the file rule of the chat.
