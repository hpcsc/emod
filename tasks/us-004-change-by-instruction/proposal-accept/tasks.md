# Accept puts a proposed change into the source panel as an unsaved edit while that panel holds the text the change was made from

## Contents
1. Task 1: Apply the source of `ai:apply` in the viewer as a Render applies the source panel
2. Task 2: Show the check result of a proposal with Accept or Try Again
3. Task 3: Put on the store whether the diagram holds an edit that the source panel does not hold
4. Task 4: Turn Send and Accept off while the diagram holds an edit that the source panel does not hold
5. Task 5: Mark a proposal out of date when the source panel no longer holds the text it was made from

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-004: Change the model with an instruction**. The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "Where each step runs" (apply an accepted change, write the
file), "The edit flow" (steps 7 and 8, "Accept and new findings", "Text that changed", "Diagram edits"),
"Interface" (the bus event `ai:apply`) and "Risks and Mitigations".

This change lets the group take a proposal into the model. The panel shows the check result of a proposal
from the diagnostics that it adds: "Passes the check" and Accept, the new findings and "Accept with N new
findings", or the new errors and Try Again with no Accept. Accept puts the new text into the source panel
through the path of a Render, so the diagram redraws and the window shows unsaved work, and File ▸ Save
writes the file. The panel keeps the text and the file that each call was made from: when the source panel
no longer holds them, the proposal is out of date, Accept is off, and "Run again on the current text" sends
the instruction again. While the diagram holds an edit that the source panel does not hold, or the panel
shows a conflict, Send and Accept are off, and the panel says to resolve the diagram edit first.

The criteria of the story that this change satisfies:

- The check compares the result with the text before the change. With no new finding, the panel shows
  "Passes the check" and Accept. With new warnings or info findings only, it shows them and "Accept with N
  new findings". With a new error, it shows the errors and Try Again, and no Accept. (The comparison is in
  the answer of `AIService.Edit`; this change shows it.)
- Accept puts the new text in the source panel as an unsaved edit. The diagram redraws, the window shows
  unsaved work, and File ▸ Save writes the file. Close, Quit and the file watch behave as for a typed edit.
  The AI never writes the file.
- When the text of the source panel changes before the result arrives, because the user types, the file
  reloads from disk or another file opens, the panel marks the result as out of date. Accept is then off,
  and "Run again on the current text" sends the instruction again.
- While the diagram holds an edit that the source panel does not hold, or the source panel shows a
  conflict, Send is off, and the panel tells the user to resolve the edit first.

How this change reads the criteria, where the story does not settle them:

- A new finding is a diagnostic in `added` of the proposal; a new error is one with the severity `error`.
  The diagnostics in `removed` are not new findings. The label says "Accept with 1 new finding" for one.
- Try Again sends the instruction of the proposal again, with the text of the source panel at that time.
- Accept goes through `renderPanelSource`, the function of Render, with the new text and the open file left
  as it is. So the source panel closes after Accept as it does after a Render, and a text that does not parse
  keeps the diagram on screen marked out of date, as a Render does.
- A proposal is out of date while the text of the source panel differs from the text that its call sent, or
  while another file is open than the one its call was made for. The check holds when the answer arrives and
  at each change of the text after it. When the text is the sent text again in the same file, the proposal
  is current again.
- Accept is off, as Send is, while the diagram holds an edit that the source panel does not hold or the
  source panel shows a conflict, because a render of the panel text then discards that edit.
- After Accept, the proposal leaves the panel. The instruction stays in its field.

## Boundaries

**Out of scope:**
- A write of the file by the panel. Only File ▸ Save writes it, as for a typed edit.
- Undo AI Change and its stack of texts.
- Cancel, and Escape in the panel.
- A change of what a diagram edit, the conflict notice, Keep Diagram Edits or Keep Source Edits do.
- The web viewer: `viewer.js` is shared, so it answers `ai:apply` there too, but nothing in the web viewer
  emits the event.

**Deferred:**
- The focus from the selected node, and the list of the elements that a proposal adds, removes or changes.
- The progress of each attempt while a call runs.

## Codebase Context

- The chat of the AI panel (`internal/frontend/desktop/ai-chat.js`, `AIChat`) sends an instruction, the
  text of the source panel and the name of the open file to `AIService.Edit`, keeps one call at a time, and
  shows the notes, the diff and Reject of the last proposal. A proposal holds `added` and `removed` as
  diagnostic records with `severity`, `rule`, `line` and `message` (`internal/diagnostic/record.go:3-9`).
  The panel module gets the store that the viewer gives `mountAIPanel`.
- The Render path: `renderPanelSource(text, file, options)` (`internal/frontend/static/viewer.js:252-348`)
  writes the text into the source panel, parses it, redraws the diagram in place, shows the diagnostics and
  calls `reportModified` (`viewer.js:423-425`). Render (`viewer.js:706-722`) calls it after it puts a
  conflict or an unapplied diagram edit aside. `hasUnsavedWork` and `windowDiffersFromFile`
  (`viewer.js:427-433`) decide the marker, the questions on close and quit, and the question after a change
  on disk (`viewer.js:879-916`). Saves go through `saveModel` (`viewer.js:1114`).
- Diagram edits: `diagramHasUnappliedEdit` (`viewer.js:444-447`) compares two counters in the closure of
  `init`; `countDiagramEdit` (`viewer.js:479-500`) counts each edit, `enterConflict`, `keepSourceEdits`,
  `discardDiagramEdits` (`viewer.js:554-593`) and `writeAppliedSource` (`viewer.js:595-620`) move them.
  `UI.showConflict` and `UI.hideConflict` (`internal/frontend/static/ui.js:427-441`) set `store.conflict`.
  Nothing tells the bus when either changes, and the store has no field for the unapplied edit
  (`internal/frontend/static/store.js:1-33`).
- Each write of the source panel, typed or by a script, emits `source:changed` on the bus
  (`internal/frontend/static/source-panel.js:17-45`). The bus is one module, `internal/frontend/static/bus.js`,
  and every viewer module imports it. A desktop module that imports a module of `static/` by `../static/`
  reaches the same file in the source tree and in the frontend that `build:desktop` assembles, and
  `TestFrontendAssembly` (`internal/desktop/frontend_assembly_test.go:100-129`) follows only `./` imports.
- The settings dialog drops the result of a Check when the fields changed while it ran
  (`internal/frontend/desktop/ai-settings.js:216-248`).
- Tests: `viewer.test.js` opens a model as a file with `openBilling` (`internal/frontend/tests/viewer.test.js:277-330`);
  its groups on unsaved edits (`viewer.test.js:2043-2224`), diagram edits and conflicts
  (`viewer.test.js:2225-3100`), saving (`viewer.test.js:1599-1822`), a change on disk over unsaved edits
  (`viewer.test.js:5006-5421`) and close (`viewer.test.js:5600-5679`) are the shape of the new leaves.
- Lessons in `tasks/learnings.md` that apply: "A viewer test started from INITIAL_DATA cannot see a diagram
  edit"; "A render nobody asked for is low certainty for the audit, not the build"; "A host failure claims a
  render number without drawing, so a render that stands down on a moved number drops the user's edits"; "An
  in-place redraw closes the field editor unless it reads it before and restores it after"; "A question
  raised from the guard queue can still lose the open file to a save already in flight"; "A timer the viewer
  arms outlives the vitest test that armed it"; "A probe module reports what it saw in the built app by
  writing JSON through FileService.Write".

## Tasks

### Task 1: Apply the source of `ai:apply` in the viewer as a Render applies the source panel

**Behavior:** The viewer listens on the bus for `ai:apply` with a store and a source. For its own store, it
renders the source as Render renders the source panel: the source panel holds the new text, the diagram
redraws, the diagnostics show, and the window reports unsaved work when the text differs from the file.
File ▸ Save then writes the new text; Close and Quit ask about the unsaved work; a change of the file on
disk asks which version to keep. The apply writes no file. An event with the store of another page does
nothing.

**Acceptance Criteria:**
- [x] After `ai:apply` with the hotel model plus one slice, on an opened file, the source panel holds the
  new text, the diagram holds the new slice, and the last report of unsaved work is true.
- [x] A save after it writes the new text to the path of the open file.
- [x] A request to close after it asks about unsaved edits, and a change on disk after it asks which version
  to keep.
- [x] The apply itself calls no save and writes no file.
- [x] An `ai:apply` whose source does not parse keeps the diagram on screen marked out of date, as a Render
  of that text does.
- [x] An `ai:apply` with the store of another page changes nothing.

**Affected Files/Modules:**
- `internal/frontend/static/viewer.js` — the listener of `ai:apply`
- `internal/frontend/tests/viewer.test.js` — a group for an applied AI change

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:252-348`
- `internal/frontend/static/viewer.js:706-722`
- `internal/frontend/tests/viewer.test.js:277-330`
- `internal/frontend/tests/viewer.test.js:2043-2100`
- `internal/frontend/tests/viewer.test.js:5600-5679`
- `tasks/learnings.md:1207-1213`
- `tasks/learnings.md:1248-1253`

**Testable:** Yes

**Certainty:** medium — Render (`internal/frontend/static/viewer.js:706-722`) applies the text of the source
panel through `renderPanelSource`, but no render yet starts from a bus event that a desktop module emits.

**Blast radius:** high — a destructive write: the apply replaces the text of the source panel, which is the
only copy of unsaved work until a save.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 2: Show the check result of a proposal with Accept or Try Again

**Behavior:** The panel shows the check result of a shown proposal from the diagnostics that it adds. With
none, it shows "Passes the check" and Accept. With warnings or info findings and no error, it shows each new
finding with its line and its rule, and Accept labelled "Accept with N new findings". With an error, it shows
each new error, and Try Again, and no Accept. A proposal with an empty source is one with a new error:
`AIService.Edit` answers it when the last answer of the model holds no source, with the error "the answer
holds no emod source" in `added` and a diff that removes every line, so the panel shows no diff for it.
Accept goes beside Reject, in the row with the class `ai-chat-actions`. Accept emits `ai:apply` on the bus
with the store and the source of the proposal, and the proposal leaves the panel. Try Again sends the
instruction of the proposal again, with the text of the source panel at that time. A throw while the panel
shows an answer shows as the error of the call, as a failed call does.

**Acceptance Criteria:**
- [x] A proposal with no added diagnostic shows "Passes the check" and Accept.
- [x] A proposal with one added warning shows the warning and "Accept with 1 new finding"; one with a
  warning and an info finding shows "Accept with 2 new findings".
- [x] A proposal with an added error and an added warning shows the error and Try Again, and no Accept.
- [x] A diagnostic in `removed` counts as no new finding.
- [x] A proposal with the source "" and the added error "the answer holds no emod source" shows that error
  and Try Again, with no Accept, no list of changes and no diff.
- [x] Accept emits one `ai:apply` with the store and the source of the proposal, and the proposal leaves.
- [x] An answer that the panel cannot show, such as one with no notes, shows an error in the panel and leaves
  no unhandled rejection.
- [x] Try Again sends one request with the instruction of the proposal and the text of the source panel at
  that time.
- [x] In the built app with a stand-in OpenAI chat server on port 11434, Accept of a proposal that adds a
  slice to an opened file redraws the diagram with the slice, the window shows unsaved work, and File ▸ Save
  writes the new text, which a probe module reads back through `FileService.Read`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the check result, Accept and Try Again
- `internal/frontend/tests/ai-chat.test.js` — leaves of the check result

**Patterns to Follow:**
- `internal/frontend/static/bus.js`
- `internal/frontend/static/severity.js`
- `internal/frontend/desktop/ai-settings.js:224-257`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1953-1958`

**Testable:** Yes — the check result, Accept and Try Again in the viewer suite; the whole path in the built
app.

**Certainty:** medium — the settings dialog shows a call's result by its outcome
(`internal/frontend/desktop/ai-settings.js:224-257`), but no desktop module emits on the bus of the viewer
yet.

**Blast radius:** low — which button shows; what Accept does to the source panel is Task 1, and a new error
shows before any text changes.

**Verification:** `task test:viewer`; `task build:desktop` and the check in the built app with a probe module

**Depends on:** Task 1

### Task 3: Put on the store whether the diagram holds an edit that the source panel does not hold

**Behavior:** The store says whether the diagram holds an edit that the source panel does not hold yet,
beside `store.conflict`. The viewer keeps it true from a diagram edit to the moment the source panel holds
the edit or the edit is discarded. The viewer emits one bus event, with the store, each time it or
`store.conflict` changes. Nothing else in the viewer behaves differently.

**Acceptance Criteria:**
- [ ] A drag of a node on an opened model makes it true before the apply answers, and false when the
  applied source reaches the source panel.
- [ ] Keep Source Edits, a reload from disk and an open of another file make it false.
- [ ] Each change of it, and each change of `store.conflict`, emits one event with the store; a gesture that
  changes neither emits none.
- [ ] Every other leaf of the viewer suite passes unchanged.

**Affected Files/Modules:**
- `internal/frontend/static/store.js` — the field of the unapplied diagram edit
- `internal/frontend/static/viewer.js` — the field and the event follow the diagram edits and the conflict
- `internal/frontend/tests/viewer.test.js` — leaves of the field and the event

**Patterns to Follow:**
- `internal/frontend/static/viewer.js:444-447`
- `internal/frontend/static/viewer.js:479-500`
- `internal/frontend/static/viewer.js:554-593`
- `internal/frontend/static/viewer.js:595-620`
- `internal/frontend/static/ui.js:427-441`
- `internal/frontend/static/store.js:1-33`
- `internal/frontend/tests/viewer.test.js:2225-2280`
- `tasks/learnings.md:1758-1764`

**Testable:** Yes

**Certainty:** medium — the viewer counts the unapplied diagram edits (`internal/frontend/static/viewer.js:444-447`,
`479-500`), but keeps them in the closure of `init`, and nothing outside it follows them yet.

**Blast radius:** low — a state that the panel reads; the path of a diagram edit stays as it is.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 4: Turn Send and Accept off while the diagram holds an edit that the source panel does not hold

**Behavior:** While the store says that the diagram holds an edit that the source panel does not hold, or
that the source panel shows a conflict, Send, Try Again and Accept are off, and the panel says to resolve
the diagram edit first. When both clear, they come on again with no other gesture.

**Acceptance Criteria:**
- [ ] With an unapplied diagram edit, Send, Cmd-Enter and Ctrl-Enter send nothing, and the panel says to
  resolve the diagram edit first.
- [ ] With a conflict, the same.
- [ ] After Keep Source Edits clears the conflict, Send is on, and the message is gone.
- [ ] Accept of a shown proposal is off during the diagram edit and on after it.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — Send, Try Again and Accept follow the diagram edit
- `internal/frontend/tests/ai-chat.test.js` — leaves of the diagram edit and the conflict

**Patterns to Follow:**
- `task:2`
- `task:3`
- `internal/frontend/desktop/ai-settings.js:224-240`

**Testable:** Yes

**Certainty:** high — the event and the field of Task 3 give the state, and Send is already off while a
call runs, as Check is in the settings dialog (`internal/frontend/desktop/ai-settings.js:224-240`).

**Blast radius:** high — a destructive write: an Accept over an unapplied diagram edit renders the panel
text and discards that edit, which exists nowhere else.

**Verification:** `task test:viewer`

**Depends on:** Task 2, Task 3

### Task 5: Mark a proposal out of date when the source panel no longer holds the text it was made from

**Behavior:** The panel keeps the text and the open file of each call. While the text of the source panel
differs from that text, or another file is open, the shown proposal is out of date: the panel says so,
Accept is off, and "Run again on the current text" sends the instruction again with the text of the source
panel. This holds for an answer that arrives after the text changed, and for a change after the answer
arrived: typing, a reload from disk, an applied diagram edit and an open of another file. When the source
panel holds the sent text again in the same file, the proposal is current again.

**Acceptance Criteria:**
- [ ] Typing in the source panel while the call runs: the answer shows out of date, with no Accept.
- [ ] A reload of the file from disk after the answer makes the proposal out of date.
- [ ] An open of another file with the same text makes the proposal out of date.
- [ ] "Run again on the current text" sends one request with the instruction and the text that the source
  panel holds now, and its answer is current.
- [ ] Typing that puts back the sent text makes the proposal current again.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the text and the file of a call, out of date and Run again
- `internal/frontend/tests/ai-chat.test.js` — leaves of out of date

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:216-248`
- `internal/frontend/static/source-panel.js:17-45`
- `task:2`

**Testable:** Yes

**Certainty:** medium — the settings dialog drops the result of a Check when the fields changed while it ran
(`internal/frontend/desktop/ai-settings.js:216-248`), but it never compares the source panel or follows the
open file.

**Blast radius:** high — a destructive write: a stale Accept writes a proposal over typed work, a reload
or another file, and that work exists nowhere else.

**Verification:** `task test:viewer`

**Depends on:** Task 2

## Summary

- Five tasks. The viewer applies an accepted source first (Task 1), so that Accept has a path when the check
  result shows it (Task 2). The store then says when the diagram holds an edit that the panel text does not
  (Task 3), the chat follows it (Task 4), and a proposal goes out of date when the panel text moves away
  from it (Task 5).
- Tasks 1, 4 and 5 have a high blast radius: Accept replaces the text of the source panel, and the guards
  are what keep it from writing over typed work or a diagram edit. Task 4 is `high` certainty on the state
  of Task 3; the others vary a precedent.
- The criteria covered: the check result with Accept, "Accept with N new findings" and Try Again (Task 2);
  Accept as an unsaved edit, with Save, Close, Quit and the file watch as for a typed edit (Tasks 1 and 2);
  the result out of date with Run again (Task 5); Send off while the diagram holds an edit or a conflict
  (Tasks 3 and 4).
