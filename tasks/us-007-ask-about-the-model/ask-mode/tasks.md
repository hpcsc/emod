# The ask mode of the AI panel answers a question with a link to the node of each element that the answer names

## Contents
1. Task 1: Ask a question in the ask mode of the chat
2. Task 2: Select the node of an element with a click on its name in an answer
3. Task 3: Mark each name of an answer that the model does not declare
4. Task 4: Send a question from the AI panel to `AIService.Ask`
5. Task 5: Describe the ask mode in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-007: Ask a question about the model** (goal G1). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, section "The ask mode": the answer names model elements, the panel
shows each name as a link, a click selects the node and starts the highlight of the model queries proposal,
each name that the model does not declare gets the mark "not in the model", and nothing in ask mode changes
the text.

This change lets a domain expert in a workshop ask a question about the open model in the AI panel and read
an answer whose facts come from the exact queries of the model. Each element that the answer names is a link
to its node on the diagram, so the group sees the element that the answer talks about.

The criteria of the story that this change satisfies:

- The panel has an ask mode. A question in ask mode never changes the text of the model.
- Each model element that the answer names is a link. A click selects the node and starts the highlight of
  the exact model queries.
- A name in the answer that the model does not declare gets the mark "not in the model".

The facts of the answer (criterion 2) come from `AIService.Ask`, which this change calls and does not change.

How this change reads the criteria, where the story does not settle them:

- **The ask mode.** The chat has two modes, a change mode and an ask mode, with a control that switches
  between them. The change mode is the chat as it is, and the panel starts in it. In the ask mode, the field
  takes a question, and Send, Cmd-Enter and Ctrl-Enter send it. The mode stays until the user switches it.
- **What a question sends.** The question, the text that the source panel holds at the Send, and the name of
  the open file: `{ question, source, filename }`. A question sends no focus and no call number, and Go sends
  no attempt reports for it.
- **The call.** A question goes through the one path of a call of the chat, so it gets Cancel, Escape in the
  panel, the line that the model works, the line of a stopped call, and the drop of the answer of a stopped
  call, with no code of its own. The panel asks for the Status first, as before a change, refuses when AI is
  not configured, and the first question ends the statement of where the model source goes. The tokens of an
  answer count in the tokens of the session.
- **Send.** Send is off in both modes by the same rule: while a call runs, with an empty field, or while the
  diagram holds an edit that the source panel does not hold, because the facts come from the text of the
  source panel.
- **One result at a time.** A Send in either mode removes the result that the chat shows, a proposal or an
  answer, and the attempt lines. A switch of the mode leaves the result shown and the call that runs as they
  are.
- **The answer.** The chat shows the parts of the answer in order, under a heading: a text part as text, an
  element part in the model as a link with its name, and an element part not in the model as its name with
  the mark "not in the model". An answer has no Accept, no Reject, no check and no diff. An answer with no
  part says that the model gave no answer. An error envelope shows its error, as for a change.
- **Never changes the text.** A question and its answer emit no `ai:apply`. The source panel, the diagram,
  the marker of unsaved work, the accepted proposals and the answer that the chat tells the shell about Undo
  stay as they were before the Send.
- **A click on a link** emits `bus.emit('node:select', { store, kind, name })` with the kind and the name of the
  element. The viewer then selects the node as a click on its block does: it highlights the node and the
  nodes that it touches, dims the arrows that do not touch it, keeps the field editor shut, and moves the
  canvas to the node. In a hidden slice, it selects the original of a copy that the diagram draws, and moves
  the canvas to that copy. A click changes no text and sends no request.
- **A link that selects nothing.** The viewer selects nothing for an element that it does not draw: an element
  in a slice or a context that the visibility tree hides, with no drawn copy; a kind that the diagram draws no
  node for (an invariant, an external system); or any click while a field of the open field editor holds the
  focus. For such a click, the chat shows one line that names the element and says that the diagram cannot
  select it now, and the selection stays as it was. The line goes away at the next click that selects, and at
  the next Send. The "not in the model" mark never comes from the viewer: it comes from `in_model` in the
  answer of `AIService.Ask`.

## Boundaries

**Out of scope:**
- The exact paths between two names. A question about them gets the tree of what follows from the first
  name and the tree of what leads to the second; the paths wait for model-queries/US-003.
- A focus for a question: the selected node is not sent, and does not change the facts.
- An answer out of date: a change of the text after the Send does not mark the answer.
- The questions and answers of the session: each Send replaces the result shown.
- A link for a context, a slice or an aggregate: the answer gives them as text.
- The chain highlight of model-queries/US-005: a click starts the selection highlight only.
- A menu item, a native key or a context menu entry for the ask mode, or a key that switches the mode.
- The ask mode in the web viewer, which has no AI panel.
- A change of `AIService.Ask`, of `internal/ai/ask` or of `internal/frontend/static`: the viewer already
  handles `node:select`.

**Deferred:** None. The paths between two names belong to model-queries/US-003.

## Codebase Context

- **The service.** `AIService.Ask(ctx, request)` (`internal/desktop/ai_service.go`) reads
  `{ question, source, filename }` and answers `{ parts: [{ text, kind, name, in_model }], usage }`, or the
  `{"error": "..."}` envelope; a text part has an empty kind and name and `in_model` false. Its Wails binding
  is `AIService.Ask(request)`, and it answers a `CancellablePromise` (`tasks/learnings.md:1911-1916`). The wire
  types are `askRequest`, `answer` and `answerPart`; read them before Task 1, because the keys named here are
  the planned ones.
- **The chat.** `AIChat.mount(container, store, edit, setUndoAvailable)`
  (`internal/frontend/desktop/ai-chat.js:144-458`) builds the instruction field, Send and Cancel, and the
  listeners. `send` (`ai-chat.js:292-301`) removes the proposal and the attempt lines, records the call, and
  starts it through `runCall(call, start, showAnswer)` (`ai-chat.js:303-332`), which gives `start` an
  `AbortSignal`, shows Cancel, and drops the answer of a call that no longer runs. `canSend`
  (`ai-chat.js:209-215`) is the rule of Send. `proposalView` and `changesView` (`ai-chat.js:508-565`) build a
  result, and `changesView` marks a change `(outside the focus)`. `selectedFocus` (`ai-chat.js:361-365`) reads
  the selection as `store.nodeById.get(store.interaction.selectedNodeId)`; its body is read by a guard
  (`internal/desktop/binding_names_test.go:258-266`), so leave its form as it is.
- **The panel.** `AIPanel.mount(store, service)` (`internal/frontend/desktop/ai-panel.js:61-102`) gives the
  chat an edit that asks `service.status()` first, calls `signal.throwIfAborted()`, refuses when AI is not
  configured, marks the call as sent, and adds the tokens of the answer (`ai-panel.js:104-131`).
- **The platform.** `aiPanelService` (`internal/frontend/desktop/platform.desktop.js:565-575`) calls
  `AIService.Edit` through `cancelOnAbort(call, signal)` (`platform.desktop.js:610-614`) and `answerOf`
  (`platform.desktop.js:604-608`). `TestCancellableCalls` (`internal/desktop/cancellable_calls_test.go:16-34`)
  fails when the page calls `AIService.Ask` other than through `cancelOnAbort`.
- **The stubs.** `internal/frontend/tests/bindings-stub.js:105-153` answers `Edit` and `CheckSettings` through
  `cancellableCall(name, arg)`, whose cancel records `['CancelCall', name]`; the `answers` bag lists a default
  for each binding.
- **The selection.** The viewer handles `node:select` (`internal/frontend/static/viewer.js:146-149`) with
  `Model.nodeNamed` and `Model.drawnIdOf` (`internal/frontend/static/model.js:264-275`) and `UI.selectNode`
  (`internal/frontend/static/ui.js:149-157`), which answers whether it selected. The kinds of `node:select`
  are the kinds of `internal/query` as `model.js:264` spells them. A screen selects its first drawn appearance,
  a node of type `shows` with the screen name as its label (`tasks/learnings.md:2098-2103`), so a selected
  screen is never a node of type `screen`. The selection is `store.interaction.selectedNodeId`
  (`tasks/learnings.md:2210-2215`), and a lookup by name counts only a drawn node
  (`tasks/learnings.md:2238-2243`). `bus.emit` calls each listener at once (`internal/frontend/static/bus.js`).
  The selection highlight puts `hl` on the node and the nodes that it touches, `dims-arrows` on the canvas,
  and `full-strength` on each arrow that stays (`internal/frontend/static/ui.js:108-125`), which a check in
  the built app can read.
- **The guards.** `TestServiceWireKeys` (`internal/desktop/binding_names_test.go:248-316`) reads the fields that
  a desktop module reads off a named local, and requires each to be a key that `ai_service.go` writes. It reads
  `proposal`, `change` and `report` in `ai-chat.js`, and `status`, `usage` and `answer` in `ai-panel.js`
  (`tasks/learnings.md:2168-2173`), so a local of the ask mode must not take one of those names unless it holds
  that answer; a variable named `change` for the change mode would read as a field of a change. Its reader
  matches a tag with no option (`binding_names_test.go:318-327`). `TestAIGuide`
  (`internal/desktop/ai_guide_test.go:13-107`) pairs each label that the guide quotes with the file that
  writes it, and `sectionOf` (`ai_guide_test.go:89-98`) reads one section for a label that two sections quote.
- **The tests.** `ai-chat.test.js`, `ai-panel.test.js` and `platform.desktop.test.js` each build their own store
  and their own stub answers, and the panel and the platform mount the real chat, so a new key that the chat
  reads off an answer changes all three suites (`tasks/learnings.md:2112-2117`). `heldEdit`
  (`internal/frontend/tests/ai-chat.test.js:41-52`) holds a call open, and the group `cancel`
  (`ai-chat.test.js:418-686`) drives Cancel and Escape. vitest reports an unhandled rejection as Errors with
  every test passed (`tasks/learnings.md:2105-2110`).
- **Builds.** No file is added to `internal/frontend/desktop`, so the copy steps of `task build:desktop` do
  not change. A check in the built app needs `task build:wasm` and `task build:desktop`.
- **Lessons in `tasks/learnings.md` that apply:** the built-app checks of the AI panel
  (`tasks/learnings.md:1904-1909`, `tasks/learnings.md:1945-1950`, `tasks/learnings.md:2092-2097`,
  `tasks/learnings.md:2133-2138`, `tasks/learnings.md:2196-2201`); "A parity guard is vacuous until the far
  side of the boundary calls it" (`tasks/learnings.md:911-916`); "A task that adds a test group for a feature
  that an earlier task already tests puts both groups under one umbrella" (`tasks/learnings.md:2182-2187`);
  "A label that the AI guide quotes in two sections needs sectionOf" (`tasks/learnings.md:2203-2208`).

## Tasks

### Task 1: Ask a question in the ask mode of the chat

**Behavior:** The chat shows a control with the change mode and the ask mode, in the change mode at its
mount. In the ask mode, the field asks for a question, and Send, Cmd-Enter and Ctrl-Enter send
`{ question, source, filename }` to the ask function that the chat gets, through the one path of a call of the
chat, with the `AbortSignal` of the call. The chat shows the parts of the answer in order under a heading,
each part as its text; an answer with no part shows that the model gave no answer, and an error envelope or a
failure shows its error. A Send in either mode removes the result shown and the attempt lines. A question
emits no `ai:apply` and changes nothing that a change by instruction changes. Send is off in the ask mode by
the rule of the change mode.

**Acceptance Criteria:**
- [x] At its mount the chat is in the change mode, and a Send sends an edit as it does today.
- [x] In the ask mode, Send, Cmd-Enter and Ctrl-Enter send `{ question, source, filename }` to the ask
  function, with the text that the source panel holds at the Send, and send no edit.
- [x] While a question runs, the chat shows Cancel and the line that the model works; Cancel and Escape in
  the panel stop it as they stop a change, and the answer of a stopped question shows nothing.
- [x] The answer shows the text of its parts in order under its heading, with no Accept, Reject, check or diff;
  an answer with no part shows the line that the model gave no answer; an error envelope and a rejected call
  show their error.
- [x] After a question and its answer, the source panel holds the text that it held before the Send, no
  `ai:apply` was emitted, and the last answer that the chat told about Undo is the one that it told before the
  Send.
- [x] A question removes a proposal that the chat shows, and a change removes an answer that the chat shows.
  A switch of the mode keeps the result shown and the call that runs.
- [x] In the ask mode, Send is off while a call runs, with an empty field, and while the diagram holds an edit
  that the source panel does not hold.
- [x] `TestServiceWireKeys` fails when the chat reads a field of an answer or of a part that `ai_service.go`
  does not write.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the mode control, the question, the call through the one path of a
  call, and the view of an answer
- `internal/frontend/tests/ai-chat.test.js` — a group for the ask mode, with an ask function that records its
  requests and signals
- `internal/desktop/binding_names_test.go` — subtests of `TestServiceWireKeys` for the answer and its parts

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:144-200`
- `internal/frontend/desktop/ai-chat.js:209-222`
- `internal/frontend/desktop/ai-chat.js:278-332`
- `internal/frontend/desktop/ai-chat.js:383-390`
- `internal/frontend/desktop/ai-chat.js:508-540`
- `internal/frontend/tests/ai-chat.test.js:1-181`
- `internal/frontend/tests/ai-chat.test.js:418-686`
- `internal/frontend/tests/ai-chat.test.js:1681-1796`
- `internal/desktop/binding_names_test.go:248-305`
- `tasks/learnings.md:2112-2117`
- `tasks/learnings.md:2168-2173`
- `tasks/learnings.md:911-916`

**Testable:** Yes — through `AIChat.mount` with a fake ask function, and `TestServiceWireKeys` with
`go test`.

**Certainty:** medium — `send` and `runCall` (`ai-chat.js:292-332`) and `proposalView` (`ai-chat.js:508-540`)
are the precedent of a call and its result, but the chat has one kind of call today, and no mode chooses which
call a Send starts and which result shows.

**Blast radius:** high — a Send in the ask mode sends the model source to the provider, and the mode must
never let an answer reach the source panel.

**Verification:** `task test:viewer`, and `task build:wasm`, then `go test -tags unit ./internal/desktop/...`

**Depends on:** None

### Task 2: Select the node of an element with a click on its name in an answer

**Behavior:** Each element part of an answer that is in the model shows as a link with its name. A click on
the link emits `node:select` on the bus with the store of the chat and the kind and the name of the element,
so the viewer selects the node, starts the selection highlight and moves the canvas to it. When the click
leaves no node of that element selected, the chat shows one line that names the element and says that the
diagram cannot select it now, and the selection stays as it was. The line goes away at the next click that
selects, and at the next Send. A click changes no text and sends no request.

**Acceptance Criteria:**
- [x] An element part in the model shows as a link with its name, and a text part shows as text.
- [x] A click on a link emits `node:select` once, with the store of the chat and the kind and the name of the
  element as the answer gives them.
- [x] When a listener of `node:select` selects the node of the element, the chat shows no line about it; for a
  screen, the selected node is an appearance of type `shows` with the screen name as its label.
- [x] When no listener selects a node of the element, the chat shows one line that names the kind and the name
  of the element, and `store.interaction.selectedNodeId` is the one that it was before the click.
- [x] A click that selects after a click that did not removes the line, and a second click that does not select
  shows one line, not two.
- [x] A click on a link emits no `ai:apply`, calls neither the edit nor the ask function, and leaves the source
  panel as it was.
- [x] A link is reachable with the keyboard, and Enter on it selects as a click does.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the links of an answer, and the line for a link that selects nothing
- `internal/frontend/tests/ai-chat.test.js` — leaves under the group of the ask mode, with a listener of
  `node:select` that stands in for the viewer

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:146-149`
- `internal/frontend/static/model.js:264-275`
- `internal/frontend/static/ui.js:149-157`
- `internal/frontend/desktop/ai-chat.js:361-365`
- `internal/frontend/desktop/ai-chat.js:604-609`
- `task:1`
- `tasks/learnings.md:2098-2103`
- `tasks/learnings.md:2210-2215`
- `tasks/learnings.md:2238-2243`
- `tasks/learnings.md:2182-2187`

**Testable:** Yes — through `AIChat.mount`, with a listener of `node:select` on the shared bus that selects a
node of the test store or does nothing.

**Certainty:** medium — the viewer's handler of `node:select` (`viewer.js:146-149`) and `selectedFocus`
(`ai-chat.js:361-365`) are the precedents of the event and of a read of the selection, but no desktop module
emits `node:select` yet, and the chat must tell from the selection whether the click selected.

**Blast radius:** low — a link selects a node or shows a line; it writes no text and sends nothing.

**Verification:** `task test:viewer`

**Depends on:** Task 1

### Task 3: Mark each name of an answer that the model does not declare

**Behavior:** An element part of an answer that is not in the model shows its name followed by the mark
`not in the model`, in a style of its own and not as a link. A click on it emits no `node:select`.

**Acceptance Criteria:**
- [x] An element part with `in_model` false shows its name and the mark `not in the model`, and no link.
- [x] A click on such a name emits no `node:select` and shows no line.
- [x] In an answer that cites one element in the model and one not in the model, only the second has the mark,
  and only the first is a link.
- [x] The mark comes only from `in_model` of the part: an element part in the model whose node the diagram
  does not draw is a link with no mark.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the mark of a part that is not in the model
- `internal/frontend/tests/ai-chat.test.js` — leaves under the group of the ask mode

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:551-565`
- `internal/frontend/desktop/ai-chat.js:94-97`
- `task:2`

**Testable:** Yes — through `AIChat.mount` with a fake ask function.

**Certainty:** high — `changesView` (`ai-chat.js:551-565`) marks each change outside the focus with its own
text and style, the same shape as this mark.

**Blast radius:** low — a wrong mark misleads the reader of one answer; it writes nothing and sends nothing.

**Verification:** `task test:viewer`

**Depends on:** Task 1

### Task 4: Send a question from the AI panel to `AIService.Ask`

**Behavior:** `aiPanelService` gets `ask(request, signal)`, which calls `AIService.Ask` with the JSON of the
request through `cancelOnAbort`, and answers the decoded answer or the error. `AIPanel.mount` gives the chat
an ask function that asks the Status first and shows it, sends nothing when the signal aborted during the
Status, refuses when AI is not configured, marks the call as sent so the statement of where the model source
goes ends, calls `service.ask(request, signal)`, and adds the tokens of the answer to the tokens of the
session. The bindings stub answers `Ask` as it answers `Edit`. In the built app, a question reaches the
provider with its facts, the answer shows its links and its marks, and a click on a link selects the node on
the diagram.

**Acceptance Criteria:**
- [x] A question in the mounted panel sends `{ question, source, filename }` to `AIService.Ask`, with the name
  of the open file, and no file name for a model with no file.
- [x] The panel asks for the Status before the question; with AI not configured it sends no `AIService.Ask`
  and shows the refusal; the first question ends the statement of where the model source goes.
- [x] A Cancel in the panel cancels the `AIService.Ask` binding call once; a Cancel during the Status sends no
  `AIService.Ask`; a question that ends with its answer is not cancelled.
- [x] The tokens of an answer count in the tokens of the session, and a refused question counts none.
- [x] An error envelope of `AIService.Ask`, and a failed binding call, show their error in the chat.
- [x] A question writes no file, reports no unsaved work, and keeps the window title.
- [x] `TestCancellableCalls`, `TestBindingNames` and `TestServiceWireKeys` pass, and the subtest of the fields
  that the AI panel reads off an answer covers the answer of `AIService.Ask`.
- [x] In the built app, with a stand-in OpenAI chat server on port 11434 and `examples/specs_hotel.emod` opened
  through `file:open-recent-requested`: a question that names `RoomHeld` reaches the server with the JSON that
  `emod references examples/specs_hotel.emod RoomHeld --format json` prints in its user turn; an answer that
  cites `RoomHeld`, an invariant and a name that the model does not declare shows a link, a link and a name
  with the mark `not in the model`; a click on the `RoomHeld` link selects its block on the screen; a click on
  the invariant link shows the line that the diagram cannot select it; the source panel keeps its text; and a
  Cancel of a held question shows the line of a stopped call while the server logs the request closed by the
  client.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — `ask` of `aiPanelService`, through `cancelOnAbort`
- `internal/frontend/desktop/ai-panel.js` — the ask that the chat gets: the Status first, the refusal, the end of
  the statement, the tokens
- `internal/frontend/tests/platform.desktop.test.js` — a group for a question in the AI panel, with cancel and
  the status before the call
- `internal/frontend/tests/ai-panel.test.js` — leaves in "the status before a call" and "tokens of the session";
  `recordingService` answers an ask
- `internal/frontend/tests/bindings-stub.js` — an `Ask` stub through `cancellableCall`, and its default answer
- `internal/desktop/binding_names_test.go` — the subtest of the fields that the AI panel reads off an answer
  covers the answer of `AIService.Ask`

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:565-581`
- `internal/frontend/desktop/platform.desktop.js:604-614`
- `internal/frontend/desktop/ai-panel.js:85-131`
- `internal/frontend/tests/bindings-stub.js:105-153`
- `internal/frontend/tests/platform.desktop.test.js:1583-1862`
- `internal/frontend/tests/ai-panel.test.js:53-75`
- `internal/frontend/tests/ai-panel.test.js:511-714`
- `internal/desktop/binding_names_test.go:297-305`
- `internal/desktop/cancellable_calls_test.go:16-34`
- `tasks/learnings.md:1904-1909`
- `tasks/learnings.md:1945-1950`
- `tasks/learnings.md:2092-2097`
- `tasks/learnings.md:2133-2138`
- `tasks/learnings.md:2196-2201`

**Testable:** Yes — the platform and the panel through vitest with the stubs; the guards through `go test`;
the request at the provider, the links on the real diagram and the cancel of the real binding only in the
built app.

**Certainty:** high — `aiPanelService.edit` and the edit after the Status (`platform.desktop.js:565-575`,
`ai-panel.js:104-131`) do each step for a change, and the built-app checks of an edit, a selection and a
Cancel are recorded in `tasks/learnings.md:2092-2097`, `2133-2138` and `2196-2201`.

**Blast radius:** high — this is the path of the page that sends a question with the model source to the
provider; the Status first, the refusal and the end of the statement of where the model source goes guard it.

**Verification:** `task test:viewer`; `task build:wasm`, then `go test -tags unit ./internal/desktop/...`; the
check in the built app after `task build:desktop`

**Depends on:** Task 1, Task 2, Task 3

### Task 5: Describe the ask mode in the AI guide

**Behavior:** `site/content/docs/ai.md` gets a section "Ask a question about the model", after "Undo an
accepted change" and before "Data that leaves your machine". It names the control of the ask mode, says that
the facts of an answer are the answers of `emod references` and `emod trace` for each name that the question
holds, as the model writes it, and that a question about the paths between two names gets the tree of what
follows from the first and the tree of what leads to the second. It says that each element that the answer
names is a link that selects its node and starts the highlight, what the line says when the diagram cannot
select an element (a hidden slice or context, an invariant or an external system, a field of the field editor
that holds the focus), what the mark `not in the model` means, that Cancel and Escape stop a question as they
stop a change, that the tokens count in the session, and that a question never changes the text. "Data that
leaves your machine" says what a question sends to the host.

**Acceptance Criteria:**
- [x] `TestAIGuide` fails when the section on the ask mode or `ai-chat.js` stops quoting a label of the ask mode:
  the control of the mode, the mark `not in the model`, the line for an element that the diagram cannot select,
  and the line of an answer with no part.
- [x] `TestAIGuide` fails when the section on the ask mode stops quoting Cancel, read with `sectionOf`.
- [x] `TestAIGuide` fails when "Data that leaves your machine" stops saying that a question sends the model
  source, its JSON export, the facts of the exact queries and the question to the host that the header of the
  AI panel names.
- [x] The section says that a question never changes the text of the model.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — the section on the ask mode, and a question in "Data that leaves your machine"
- `internal/desktop/ai_guide_test.go` — the labels of the ask mode, and the sentence of the data that a
  question sends

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:13-107`
- `site/content/docs/ai.md:287-347`
- `site/content/docs/ai.md:369-388`
- `tasks/learnings.md:2203-2208`
- `tasks/learnings.md:1132-1137`

**Testable:** Yes — `TestAIGuide` checks the labels and the sentence of the data, and leaves the rest of the
prose free.

**Certainty:** high — `TestAIGuide` (`ai_guide_test.go:13-107`) already pairs each label of a section with the
file that writes it, and `sectionOf` reads one section.

**Blast radius:** low — documentation; the panel's own statement of where the model source goes does not
change.

**Verification:** `task build:wasm`, then `go test -tags unit -run TestAIGuide ./internal/desktop/`

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the chat first, against a fake ask function (Task 1); then the two views of an element part, each
  with its own criterion (Task 2, the link; Task 3, the mark); then the panel and the platform, which pass the
  question to `AIService.Ask` with its Cancel and its tokens, where the built app shows the whole flow
  (Task 4); the guide last (Task 5).
- Criteria: criterion 1 (the ask mode, no change of the text) in Tasks 1 and 4; criterion 3 (the link that
  selects and starts the highlight) in Tasks 2 and 4; criterion 4 (the mark) in Tasks 3 and 4. Criterion 2
  (the facts) is the answer of `AIService.Ask`, and the built-app check of Task 4 shows the facts in the
  request.
- Certainty: Tasks 3, 4 and 5 repeat a pattern of the repo; Tasks 1 and 2 vary one. No task is low: the call,
  the selection event and the guards each have a precedent.
