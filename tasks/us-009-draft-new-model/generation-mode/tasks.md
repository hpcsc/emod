# The generation mode of the AI panel turns a description into a new model with no file

## Contents
1. Task 1: Open the AI panel in its generation mode
2. Task 2: Open the generation mode from File ▸ New Model from Description… after the question about unsaved work
3. Task 3: Show the questions of a description as a form with option buttons
4. Task 4: Show the draft of the answers as a diagram with its assumptions
5. Task 5: Open an accepted draft as a new model with no file
6. Task 6: Describe a new model from a description in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-009: Draft a new model from a description** (goal G1). The design is
in `docs/proposals/ai/03-desktop-ai-panel.md`, section "New model from description", and the File menu row of
"Menus and keys". The desktop row of "Surfaces" in `docs/proposals/ai/04-model-from-conversation.md` says that
the panel shows the questions as a form with option buttons, and the draft as a diagram with the assumptions
beside it, and that the user accepts it and picks a file name.

This change lets a facilitator start a new model in a workshop from a description in words. File ▸ New Model
from Description… opens the AI panel in its generation mode, after the question about unsaved work that an
Open asks. The facilitator types the description; the panel shows the questions of the AI as a form with
option buttons; after the answers, it shows the draft as a diagram with its assumptions, and the result of the
check. Accept opens the draft as a new model with no file, and File ▸ Save then asks where to write it.

The criteria of the story that this change satisfies:

- File ▸ New Model from Description… opens the panel in its generation mode. With unsaved work in the window,
  the app first asks the question that it asks before an Open.
- After the user types the description, the panel shows the questions of the AI as a form with option buttons.
- After the answers, the panel shows the draft as a diagram, with its assumptions beside it. The draft passes
  the check.
- Accept opens the draft as a new model with no file. File ▸ Save then asks where to write it.

`AIService.GenerateQuestions` and `AIService.GenerateDraft` answer the questions, the draft, its check, its
assumptions and its SVG; this change calls them and does not change them.

How this change reads the story, where the story and the proposals do not settle it:

- **The menu item.** File ▸ New Model from Description… is the first item of the File menu, before Open…. It
  hides while AI is not configured, with the items of the AI menu (goal G6), and it emits
  `ai:new-model-requested`.
- **The question first.** The page asks the Status. With AI configured and no call of the chat running, it runs
  the turn about unsaved work that the viewer gives the desktop platform for a close or a quit: the same
  question, on the same queue and by the same policy as an Open. Cancel leaves the window and the panel as they
  were. Save, Discard, or a window with no unsaved work opens the panel in the generation mode. The platform
  contract gets no new function.
- **The generation mode** shows in the panel in place of the chat, under the same header, until Close, Reject
  or an opened draft returns the panel to the chat. Its steps go down the panel: the description with Send;
  the questions as a form with Draft; the draft with Accept and Reject, or Try Again and Reject. A new Send of
  the description removes the form and the draft below it, as the chat shows one result at a time.
- **The form.** Each question shows its text, its choices as option buttons with their letters, and a field for
  a free answer. One choice is pressed at a time, and a second click on it lets it go; a pressed choice empties
  the free answer, and a typed free answer lets the choice go. A question with no answer becomes an assumption
  of the draft, and the form says so. A description that leaves no question open shows a line that says so,
  and Draft.
- **The draft** shows its assumptions in their numbers, its rules with the name of each slice, the SVG of its
  diagram as an image in a box that scrolls, and the result of its check. A draft that converged shows that it
  passes the check, with Accept and Reject. A draft that did not converge shows each diagnostic that remains,
  with Try Again (the same description, questions and answers) and Reject, and no Accept. A draft with no SVG
  shows a line that it cannot be drawn. The panel keeps its width; the assumptions are in the same view as the
  diagram, above it.
- **Accept** emits `ai:open-draft` with the source of the draft. The viewer opens it through the one function
  that replaces the open model, with no file: the question about unsaved work comes again only when the window
  holds unsaved work at that moment (so after a Discard at the start it comes a second time). The draft is then
  the model of the window with no file: the window reports unsaved work, the title names the model of the
  draft, the shell watches no file and records no recent file, and File ▸ Save asks where to write it. The
  panel returns to the chat once the window shows the draft as a model with no file; while the question is open,
  and after its Cancel, the draft and its Accept stay.
- **The calls** go through the path of each AI call of the panel: the Status first, the refusal when AI is not
  configured, the end of the line that says where the model source goes, and the tokens of the session. Each
  goes through `cancelOnAbort`. Cancel and Escape in the generation mode stop the call that runs, and the focus
  moves to Cancel after Send, Draft and Try Again. A call shows a line that the model works while it runs, a
  line that it stopped after a Cancel, and its error when it fails.
- **Two views, one panel.** The generation mode opens only when no call of the chat runs; otherwise the panel
  shows the chat with a notice to cancel that call first. The context menu offers no Convert to DCB while the
  generation mode shows. Each attempt report reaches only the view whose call it is, also when the chat and the
  generation mode number their calls alike.
- **The web viewer** gets the listener of `ai:open-draft` in `viewer.js`, as it has the listener of `ai:apply`;
  nothing in the web viewer emits it, and no AI module ships to it.

## Boundaries

**Out of scope:**
- The chat does not change: `internal/frontend/desktop/ai-chat.js` and its tests keep their code. Its change
  and ask modes, its proposals and its Undo work as before.
- `AIService`, `internal/ai/generate`, and every Go file of `internal/desktop` other than the guards.
- A draft that did not converge cannot be opened, and the page never writes the comment
  `# DRAFT DID NOT PASS THE CHECK`.
- An edit of the draft before Accept, a second round of questions, a record of the questions and the answers
  beside the model, and drafts in DCB mode.
- The line that says where the model source goes keeps its words; the first call of the generation mode ends it
  as any first call does.
- The platform contract (`platform.js`, `platform.browser.js`) gets no new function.

**Deferred:** none of the story.

## Codebase Context

- `internal/frontend/desktop/ai-panel.js` — `AIPanel.mount` (lines 62-121) builds the panel, mounts the chat and
  adds the Convert to DCB item; `callAfterStatus` (123-139) puts each call behind the Status, the refusal and
  the tokens; `showAttempt` (175-180) hands each report to the chat; `setOpen` (211-214); `isMounted` (216-218).
- `internal/frontend/desktop/ai-chat.js` — the precedent of a view of the panel: `runCall` (408-438), Cancel and
  Escape (244-251, 440-455), `focusCancelAfter` (351-356), the attempt lines (594-614, 653-671), the check view
  (769-792), the proposal view with Accept, Try Again and Reject (673-705), and the emit of `ai:apply` on Accept
  (532-542).
- `internal/frontend/desktop/platform.desktop.js` — `aiPanelService` (563-584) and `cancelOnAbort` (607-617);
  the subscriptions of the AI menu (586-605); the handler that the viewer registers with `onLeaveRequested`
  (397-401), which `leaveBy` (409-422) runs before a close or a quit.
- `internal/frontend/static/viewer.js` — `openModel` (682-690) is the one function that hands another model to
  `renderPanelSource`, behind the guarded question of `clearedToReplace` (699-724); `onLeaveRequested` registers
  that turn (696-698); `renderAcceptedProposal` (751-757) listens to `ai:apply`; `renderPanelSource` (246-347)
  forgets the open file when it gets a file of null; `writeModel` (1176-1215) asks for a location when no file is
  open; `modelIsModified` (59-61) counts any text of a model with no file as unsaved work.
- `cmd/emod-desktop/ai_menu.go` — `newAIMenu` (21-33) builds the items that hide while AI is not configured, and
  `apply` (54-58) hides them; `cmd/emod-desktop/main.go` — `applicationMenu` (38-73) builds the File menu, and
  line 217 passes it the AI items.
- Guards: `TestShellEventNames` (`internal/desktop/event_names_test.go`) pairs each emitted event with a
  subscription; `TestCancellableCalls` (`internal/desktop/cancellable_calls_test.go:22-33`) requires
  `cancelOnAbort` for each method that takes a context; `TestServiceWireKeys`
  (`internal/desktop/binding_names_test.go:180-347`) pairs the keys that a page module reads or sends with the
  JSON tags of `ai_service.go`; `TestAIMenuImplementation` (`internal/desktop/ai_service_test.go:2226-2300`)
  reads the shell's AI menu; `TestFrontendAssembly` (`internal/desktop/frontend_assembly_test.go:16-40`)
  requires `build:desktop` to copy each module that the platform imports; `TestAIGuide`
  (`internal/desktop/ai_guide_test.go`) pairs each label of the guide with its source; "one function replaces the
  open model" (`internal/frontend/tests/viewer.test.js:6681`) pins `openModel` as the only opener.
- Tests: `internal/frontend/tests/ai-panel.test.js` (groups at 171-963), `platform.desktop.test.js` (the close
  and quit group at 892, the AI groups at 1499-2222), `bindings-stub.js` (`cancellableCall` at 105-154),
  `viewer.test.js` ("a model arriving over unsaved edits" at 4924, "an AI proposal the user accepted" at 5345),
  and `ai-chat.test.js` as the precedent of a view's leaves (cancel at 447-698, attempts at 699).

## Tasks

### Task 1: Open the AI panel in its generation mode

**Behavior:** A new module `internal/frontend/desktop/ai-generation.js` holds the generation mode. `AIPanel.mount`
mounts it hidden beside the chat. `AIPanel.openGenerationMode(clearedToReplace)` opens the panel in the
generation mode: when AI is configured and no call of the chat runs, it asks `clearedToReplace`, and when that
answers true it hides the chat, shows the generation mode with an empty description field that holds the
focus, and shows Send off until the field holds text. Close returns the panel to the chat as it was. While a
call of the chat runs, the panel shows the chat with a notice to cancel that call first, and asks nothing. The
context menu offers no Convert to DCB while the generation mode shows. `build:desktop` copies the new module
beside `platform.js`.

**Acceptance Criteria:**
- [ ] With AI configured and no call of the chat running, `openGenerationMode` asks `clearedToReplace` once, then
  opens the panel with the generation mode in place of the chat and the focus in the description field.
- [ ] When `clearedToReplace` answers false, the panel and the chat stay as they were.
- [ ] With AI not configured, nothing opens and `clearedToReplace` is not asked.
- [ ] While a call of the chat runs, the panel shows the chat with the notice, and `clearedToReplace` is not asked.
- [ ] Send in the generation mode is off with an empty or blank description, and on with text.
- [ ] Close shows the chat again with its text, its result and its mode as they were before the generation mode.
- [ ] While the generation mode shows, the context menu of a context in aggregate mode has no Convert to DCB; after
  Close it has it again.
- [ ] `openGenerationMode` before the panel is mounted asks nothing and throws nothing (a leaf with a new copy of the
  module through `vi.resetModules`).
- [ ] `TestFrontendAssembly` passes, with `build:desktop` copying `ai-generation.js` beside `platform.js`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-generation.js` — new; the generation mode with the description field, Send and Close
- `internal/frontend/desktop/ai-panel.js` — mounts the generation mode; `openGenerationMode`; Convert to DCB not
  offered while it shows; knows when a call of the chat runs through the calls it gives the chat
- `internal/frontend/tests/ai-generation.test.js` — new; one umbrella `describe('the generation mode')`
- `internal/frontend/tests/ai-panel.test.js` — a group for the generation mode; a leaf in "Convert to DCB"
- `Taskfile.yml` — one copy line in `build:desktop`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:185-260`
- `internal/frontend/desktop/ai-panel.js:62-121`
- `internal/frontend/desktop/ai-panel.js:123-139`
- `internal/frontend/desktop/ai-panel.js:189-218`
- `internal/frontend/tests/ai-panel.test.js:171-238`
- `internal/frontend/tests/ai-panel.test.js:873-963`
- `internal/desktop/frontend_assembly_test.go:16-40`
- `Taskfile.yml:61-79`
- `tasks/learnings.md:1983-1989`
- `tasks/learnings.md:2074-2080`
- `tasks/learnings.md:2004-2010`
- `tasks/learnings.md:2373-2379`

**Testable:** Yes — vitest through `AIGeneration.mount` and `AIPanel.mount` with a hand-built store and a
recording service; `TestFrontendAssembly` for the copy.

**Certainty:** medium — the chat (`ai-chat.js:185-260`) is a view that the panel mounts and shows; no second view
has replaced it in the panel before, and the panel must learn whether a call of the chat runs without a change
to the chat.

**Blast radius:** low — no call leaves the page, and the window's model does not change.

**Verification:** `task test:viewer`; `task build:wasm`, then `go test -tags unit ./internal/desktop/...`

**Depends on:** None

### Task 2: Open the generation mode from File ▸ New Model from Description… after the question about unsaved work

**Behavior:** The shell's AI menu builds the item New Model from Description…, which emits
`ai:new-model-requested`; `apply` hides it with the AI items while AI is not configured, in place and with no
rebuild of the menu. `applicationMenu` puts it first in the File menu, before Open…. The desktop platform
subscribes to the event: it asks the Status, shows it in the panel, and calls `AIPanel.openGenerationMode` with
the turn about unsaved work that the viewer registered with `onLeaveRequested`. Nothing is closed and nothing
quits: the turn only asks, and a Save or a Discard clears the way.

**Acceptance Criteria:**
- [ ] The File menu starts with New Model from Description…, before Open…, and the item emits
  `ai:new-model-requested`.
- [ ] `apply` of the shell's AI menu hides New Model from Description… while AI is not configured and shows it while
  AI is configured, as it hides the AI items; nothing rebuilds the menu.
- [ ] `TestShellEventNames` passes with `ai:new-model-requested` on both sides.
- [ ] With unsaved work, the event asks the question about unsaved work once; Cancel leaves the panel and the window
  as they were; Discard opens the generation mode with the window's text unchanged; Save writes the model, then
  opens the generation mode.
- [ ] With no unsaved work, the event asks no question and opens the generation mode.
- [ ] With AI not configured in the Status, the event asks no question and opens nothing.
- [ ] With no viewer registered for the turn, the event opens nothing and throws nothing.
- [ ] The event runs the handler that the viewer registers with `onLeaveRequested`, and no question of its own, so
  its question takes its turn on the viewer's queue with each open, close and quit.
- [ ] A close and a quit still go through the same turn and then leave, as before.
- [ ] In the built app, with a stand-in OpenAI chat server configured: the File menu shows the item while AI is
  configured and hides it after the settings are cleared; with unsaved work, the item raises the question, and
  Discard opens the generation mode with the focus in the description field.

**Affected Files/Modules:**
- `cmd/emod-desktop/ai_menu.go` — the item, built in `newAIMenu`, hidden by `apply`
- `cmd/emod-desktop/main.go` — the File menu starts with the item
- `internal/desktop/ai_service_test.go` — leaves in `TestAIMenuImplementation` for the item, its event, its hide and
  its place in the File menu
- `internal/frontend/desktop/platform.desktop.js` — the subscription to `ai:new-model-requested`
- `internal/frontend/tests/platform.desktop.test.js` — a group for the shell asking for a new model from a
  description

**Patterns to Follow:**
- `cmd/emod-desktop/ai_menu.go:21-58`
- `cmd/emod-desktop/main.go:38-73`
- `internal/desktop/ai_service_test.go:2226-2300`
- `internal/frontend/desktop/platform.desktop.js:397-422`
- `internal/frontend/desktop/platform.desktop.js:586-597`
- `internal/frontend/static/viewer.js:682-724`
- `internal/frontend/tests/platform.desktop.test.js:892-1029`
- `internal/frontend/tests/platform.desktop.test.js:1518-1583`
- `task:1`
- `tasks/learnings.md:944-949`
- `tasks/learnings.md:1034-1039`
- `tasks/learnings.md:1088-1093`
- `tasks/learnings.md:2143-2149`
- `tasks/learnings.md:1363-1369`
- `tasks/learnings.md:1990-1996`

**Testable:** Yes — the platform through vitest with the runtime and binding stubs and a registered turn; the
shell through the source guards of `internal/desktop`; the native menu only in the built app.

**Certainty:** medium — the AI menu (`ai_menu.go:21-58`) hides its items in place and `leaveBy`
(`platform.desktop.js:409-422`) runs the viewer's turn; no item of the File menu has hidden with the AI items
before, and no gesture has run that turn to open something other than a close or a quit.

**Blast radius:** high — the question is what keeps a facilitator's unsaved work; a turn that opens the mode on
Cancel, or a subscription that skips the turn, lets a later Accept replace the work.

**Verification:** `task test:viewer`; `task build:wasm`, then `go test -tags unit ./internal/desktop/...`; the
check in the built app after `task build:desktop`

**Depends on:** Task 1

### Task 3: Show the questions of a description as a form with option buttons

**Behavior:** `aiPanelService` gets `generateQuestions(request, signal)`, which calls
`AIService.GenerateQuestions` with the JSON of the request through `cancelOnAbort`. The panel gives the
generation mode a call that asks the Status first, refuses when AI is not configured, ends the line that says
where the model source goes, and adds the tokens of the answer to the session. Send in the generation mode
sends the description, shows that the model works with Cancel, and then shows the questions as a form: each
with its text, its choices as option buttons with their letters, and a field for a free answer, then Draft. A
question with no answer becomes an assumption, and the form says so; a description with no open question says
so. Cancel and Escape stop the call, and an error shows in the generation mode.

**Acceptance Criteria:**
- [ ] Send, Cmd-Enter and Ctrl-Enter send `{ description }` to `AIService.GenerateQuestions`, and the focus moves
  to Cancel.
- [ ] The answer shows each question in order with its number, its text, an option button for each choice with its
  letter and its text, and a field for a free answer; a question with no choice shows the field alone.
- [ ] One choice of a question is pressed at a time and shows as pressed to a screen reader; a second click lets it
  go; a pressed choice empties the free answer, and a typed free answer lets the pressed choice go.
- [ ] The form says that a question with no answer becomes an assumption of the draft, and an answer with no
  question shows the line that the description leaves no question open, with Draft.
- [ ] A new Send removes the form, and Send is off while a call runs.
- [ ] Cancel and Escape in the generation mode stop the call once, show the line that the call stopped, and show no
  form for its late answer; a Cancel during the Status sends nothing.
- [ ] An error envelope and a failed binding call show their error, and Send is on again.
- [ ] The panel asks the Status before the call, refuses when AI is not configured, and adds the tokens of the
  answer, and of a failed call that spent tokens, to the tokens of the session.
- [ ] Each option button and the free answer field are reached by Tab.
- [ ] `TestCancellableCalls`, `TestBindingNames` and `TestServiceWireKeys` pass; new rows pair the fields that the
  generation mode reads off the questions and their choices with the JSON tags of `questionnaire`, `question` and
  `choice`, and the row of the answer of a call covers `questionnaire` and `failedCall`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-generation.js` — Send, the call, the form, Cancel and Escape
- `internal/frontend/desktop/ai-panel.js` — the call of the questions behind the Status
- `internal/frontend/desktop/platform.desktop.js` — `generateQuestions` of `aiPanelService`
- `internal/frontend/tests/ai-generation.test.js` — leaves under the umbrella of the generation mode
- `internal/frontend/tests/ai-panel.test.js` — leaves in "the status before a call" and "tokens of the session"
- `internal/frontend/tests/platform.desktop.test.js` — a group for the questions of a description, with cancel
- `internal/frontend/tests/bindings-stub.js` — a `GenerateQuestions` stub through `cancellableCall`
- `internal/desktop/binding_names_test.go` — rows for the questions and their choices

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:351-356`
- `internal/frontend/desktop/ai-chat.js:408-455`
- `internal/frontend/desktop/ai-chat.js:244-251`
- `internal/frontend/desktop/ai-panel.js:86-94`
- `internal/frontend/desktop/platform.desktop.js:563-584`
- `internal/frontend/tests/ai-chat.test.js:447-698`
- `internal/frontend/tests/ai-panel.test.js:557-849`
- `internal/frontend/tests/platform.desktop.test.js:1584-1862`
- `internal/frontend/tests/bindings-stub.js:105-154`
- `internal/desktop/binding_names_test.go:238-336`
- `task:1`
- `tasks/learnings.md:2150-2156`
- `tasks/learnings.md:2094-2100`
- `tasks/learnings.md:2262-2268`
- `tasks/learnings.md:2164-2170`
- `tasks/learnings.md:2352-2358`

**Testable:** Yes — vitest with the binding stubs and the recording service; the guards through `go test`.

**Certainty:** medium — a Send of the chat (`ai-chat.js:408-455`, `ai-panel.js:86-94`, `platform.desktop.js:563-584`)
takes each step of this call; no panel view has shown a form with option buttons before.

**Blast radius:** high — this is the path of the page that sends the description to the provider; the Status first
and the refusal guard it.

**Verification:** `task test:viewer`; `task build:wasm`, then `go test -tags unit ./internal/desktop/...`

**Depends on:** Task 1

### Task 4: Show the draft of the answers as a diagram with its assumptions

**Behavior:** `aiPanelService` gets `generateDraft(request, signal)` through `cancelOnAbort`, and the panel gives
the generation mode a call behind the Status, as for the questions. Draft sends the description, the questions
as they arrived, the answers of the form and a call number, shows that the model works with Cancel and the line
of each attempt, then shows the draft: its assumptions in their numbers, its rules with their slices, the SVG of
its diagram as an image in a box that scrolls, and its check. A converged draft passes the check and gets Accept
and Reject; a draft that did not converge shows each diagnostic that remains with Try Again and Reject, and no
Accept. The panel hands each attempt report only to the view whose call it is.

**Acceptance Criteria:**
- [ ] Draft sends `{ description, questions, answers, call_number }`: the questions as `GenerateQuestions` answered
  them, an answer with the letter of each pressed choice or the text of each free answer, and no answer for a
  question left open; the focus moves to Cancel.
- [ ] Each attempt report of the draft call shows a line with the number of the attempt and its count of
  diagnostics, and a report of another call shows nothing.
- [ ] A report of a draft call never shows in the chat, and a report of a chat call never shows in the generation
  mode, also when the two calls have the same number.
- [ ] A converged draft shows its assumptions in order with their numbers, its rules each with its slice, its diagram
  as an image of its `svg`, the line that it passes the check, Accept and Reject.
- [ ] The image shows the SVG as an image and never as markup of the page: a draft whose names hold markup adds no
  element to the page.
- [ ] A draft that did not converge shows each diagnostic that remains with its line, severity and rule, Try Again and
  Reject, and no Accept; Try Again sends the same description, questions and answers again.
- [ ] A draft with an empty `svg` shows a line that it cannot be drawn, and its assumptions and its check.
- [ ] Reject returns the panel to the chat, and the window's model does not change.
- [ ] Cancel and Escape stop the draft call once and show the line that the call stopped; a late answer of the
  stopped call shows nothing.
- [ ] An error envelope with its tokens shows the error, and the tokens count in the session.
- [ ] `TestCancellableCalls` and `TestServiceWireKeys` pass; new rows pair the fields that the generation mode reads
  off a draft and its rules with the JSON tags of `draft` and `rule`, and the keys of a draft request that it sends
  with those of `draftRequest`; the row of the answer of a call covers `draft`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-generation.js` — Draft, the attempts, the draft view, Try Again and Reject
- `internal/frontend/desktop/ai-panel.js` — the call of a draft behind the Status; the route of each attempt report
- `internal/frontend/desktop/platform.desktop.js` — `generateDraft` of `aiPanelService`
- `internal/frontend/tests/ai-generation.test.js` — leaves under the umbrella of the generation mode
- `internal/frontend/tests/ai-panel.test.js` — leaves for the route of the reports, and the tokens of a draft
- `internal/frontend/tests/platform.desktop.test.js` — leaves for a draft call with cancel, and for the report of an
  attempt in the generation mode
- `internal/frontend/tests/bindings-stub.js` — a `GenerateDraft` stub through `cancellableCall`
- `internal/desktop/binding_names_test.go` — rows for a draft, its rules and its request

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:594-614`
- `internal/frontend/desktop/ai-chat.js:653-705`
- `internal/frontend/desktop/ai-chat.js:769-792`
- `internal/frontend/desktop/ai-panel.js:175-180`
- `internal/frontend/tests/ai-chat.test.js:699-830`
- `internal/frontend/tests/platform.desktop.test.js:2179-2222`
- `internal/desktop/binding_names_test.go:267-296`
- `internal/desktop/binding_names_test.go:391-404`
- `task:3`
- `tasks/learnings.md:2150-2156`
- `tasks/learnings.md:2373-2379`
- `tasks/learnings.md:2164-2170`

**Testable:** Yes — vitest with the binding stubs, stub reports through `AIPanel.showAttempt`, and the guards
through `go test`.

**Certainty:** medium — the chat's attempts, check and decisions (`ai-chat.js:594-705`, `769-792`) show each part
of a draft; no view has shown an SVG answer as an image, and the panel has never routed reports between two views.

**Blast radius:** high — Draft and Try Again send the description and the answers to the provider.

**Verification:** `task test:viewer`; `task build:wasm`, then `go test -tags unit ./internal/desktop/...`

**Depends on:** Task 3

### Task 5: Open an accepted draft as a new model with no file

**Behavior:** Accept emits `ai:open-draft` with the store and the source of the draft. The viewer opens the
source through `openModel` with a file of null, so the one function that replaces the open model asks the
question about unsaved work when the window holds unsaved work, and renders the draft as the model of the window
with no file. The generation mode returns the panel to the chat once the window shows the draft as a model with
no file; while the question is open, and after its Cancel, the draft and Accept stay. File ▸ Save then asks
where to write the model.

**Acceptance Criteria:**
- [ ] After Accept, the source panel holds the source of the draft, the diagram shows its model, no file is open,
  the window reports unsaved work, and the title names the model of the draft.
- [ ] Accept over a window with no unsaved work asks no question; over unsaved work it asks the question once;
  Cancel keeps the window's model and the draft with Accept in the panel; Discard opens the draft.
- [ ] After a Discard at the start and no edit since, Accept asks the question again, as the window still holds
  that work.
- [ ] The opened draft stops the watch of the file that the window had, and records no recent file.
- [ ] File ▸ Save after Accept asks for a location with the name of the model of the draft, and after the save the
  window names the saved file and reports no unsaved work.
- [ ] The panel shows the chat again after the draft opens, and a proposal that the chat showed is out of date.
- [ ] "one function replaces the open model" passes: `openModel` stays the only caller that passes a file to
  `renderPanelSource`.
- [ ] In the built app, with a stand-in OpenAI chat server that answers the questions as JSON and the draft as a
  fenced block that passes `emod validate`: File ▸ New Model from Description…, a description, a picked choice
  and Draft show the image of the draft with its assumptions; Accept puts the draft in the source panel and the
  diagram with no file; File ▸ Save shows the location dialog.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-generation.js` — Accept, and the return to the chat once the draft is open
- `internal/frontend/static/viewer.js` — the listener of `ai:open-draft`, through `openModel` with no file
- `internal/frontend/tests/viewer.test.js` — a group for an accepted draft
- `internal/frontend/tests/ai-generation.test.js` — leaves for Accept and the return to the chat

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:682-724`
- `internal/frontend/static/viewer.js:751-757`
- `internal/frontend/static/viewer.js:246-347`
- `internal/frontend/static/viewer.js:1176-1215`
- `internal/frontend/desktop/ai-chat.js:532-542`
- `internal/frontend/tests/viewer.test.js:4924-5159`
- `internal/frontend/tests/viewer.test.js:5345-5716`
- `internal/frontend/tests/viewer.test.js:6681-6720`
- `task:4`
- `tasks/learnings.md:2122-2135`
- `tasks/learnings.md:998-1003`
- `tasks/learnings.md:1244-1250`
- `tasks/learnings.md:2081-2087`
- `tasks/learnings.md:1893-1899`
- `tasks/learnings.md:1934-1940`
- `tasks/learnings.md:686-691`

**Testable:** Yes — viewer.test.js through the bus with the platform mocks; the generation mode through vitest;
the whole path only in the built app.

**Certainty:** medium — an accepted proposal (`viewer.js:751-757`) and an open behind the question
(`viewer.js:682-724`) each exist; no entry point has opened a model with no file before, though
`renderPanelSource` already takes a file of null.

**Blast radius:** high — Accept replaces the model of the window; a path that skips the question discards unsaved
work.

**Verification:** `task test:viewer`; `task test:e2e:viewer`; the check in the built app after `task build:desktop`

**Depends on:** Task 4

### Task 6: Describe a new model from a description in the AI guide

**Behavior:** `site/content/docs/ai.md` gets a section on a new model from a description: File ▸ New Model from
Description…, the question about unsaved work, the description, the form, the draft with its assumptions and its
check, Accept, Try Again, Reject, Close, Cancel and Escape, and File ▸ Save after Accept. The section on the data
that leaves the machine says that a new model from a description sends the description, the questions and the
answers, with the grammar, the lint rules and an example model in the prompt, and no text of the open model.
`TestAIGuide` pairs each label that the section quotes with its source.

**Acceptance Criteria:**
- [ ] The guide names File ▸ New Model from Description… as the shell's menu writes it, and quotes the labels of the
  generation mode as `ai-generation.js` writes them, each in its section, with the label written as the source
  writes the string.
- [ ] The section says that the AI never writes the file, that Accept opens the draft with no file, and that File ▸
  Save asks where to write it.
- [ ] The section on the data that leaves the machine says what a new model from a description sends, and that it
  sends no text of the open model.
- [ ] The rows of the section on a question still read only that section: the new section has its own heading, and
  each row that cut the section on a question at the next heading reads up to the heading that now follows it.
- [ ] Each new row fails when its label is renamed in its source.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — the section, and a sentence in the data that leaves the machine
- `internal/desktop/ai_guide_test.go` — rows for the menu item and the labels of the generation mode

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:14-175`
- `site/content/docs/ai.md:407-476`
- `task:5`
- `tasks/learnings.md:2185-2191`
- `tasks/learnings.md:2269-2275`

**Testable:** Yes — `TestAIGuide` through `go test`.

**Certainty:** high — `TestAIGuide` (`ai_guide_test.go:14-175`) pairs the labels of the chat, the menu and the
settings dialog with the guide, section by section, through `sectionOf`.

**Blast radius:** low — prose and a guard.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`; `task test`

**Depends on:** Task 5

## Summary

- Six tasks. Task 1 builds the generation mode in the panel, so that Task 2 subscribes the menu event to a
  visible effect. Task 3 sends the description and shows the form; Task 4 sends the answers and shows the draft;
  Task 5 opens an accepted draft through the viewer; Task 6 writes the guide after every label exists.
- All four criteria of US-009 are covered: criterion 1 by Tasks 1 and 2, criterion 2 by Task 3, criterion 3 by
  Task 4 with the check that `AIService.GenerateDraft` answers, and criterion 4 by Task 5.
- Tasks 3 to 5 add leaves to `ai-generation.test.js`, `ai-panel.test.js` and `platform.desktop.test.js`; each puts
  them under one umbrella of the generation mode per file, with the fixtures in one place.
