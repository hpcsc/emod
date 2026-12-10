# AI ▸ Undo AI Change puts back the text from before the last accepted AI change

## Contents
1. Task 1: Go back one accepted proposal at a time with the undo of the chat
2. Task 2: Keep the accepted proposals with the model through a save, and end them when another file opens
3. Task 3: Add AI ▸ Undo AI Change, off until `AIService.SetUndoAvailable` turns it on
4. Task 4: Tell the shell whether Undo can go back, each time the answer changes
5. Task 5: Go back one accepted proposal from AI ▸ Undo AI Change
6. Task 6: Describe AI ▸ Undo AI Change in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-005: Undo an accepted AI change** (goal G4). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "The edit flow" step 9 (the panel keeps a stack of the texts
before each accepted change; Undo writes the text before the last change through the same path; Undo is
available while the source panel holds the text that the last accepted change wrote), "Events and page
functions" (`ai:undo-requested` is an event from the menu), "Menus and keys" (AI menu: Show AI Panel,
Review Model, Undo AI Change, Settings…) and the Phase 3 text of the Implementation Plan (vitest covers the
undo stack).

This change lets a workshop try a change on the diagram and go back when it is wrong. Each Accept in the
chat keeps an accepted proposal. AI ▸ Undo AI Change puts back the text from before the last accepted proposal
through `ai:apply`, the path of Accept, so the diagram redraws and the window shows unsaved work as for a
typed edit. Each Undo goes back one accepted proposal. The item is on only while the source panel holds the
text that the last accepted proposal wrote, in the file that was open at its Accept, with no diagram edit
unresolved. Undo never writes the file; File ▸ Save writes it.

The criteria of the story that this change satisfies:

- AI ▸ Undo AI Change puts back the text from before the last accepted change, through the same path as
  Accept: the diagram redraws, and the window shows unsaved work.
- Each Undo goes back one accepted change, so a series of Undo goes back through the accepted changes of the
  session in reverse order.
- Undo is on only while the source panel holds the text that the last accepted change wrote. After the user
  types, the file reloads from disk or another file opens, Undo AI Change is off.
- Undo never writes the file. File ▸ Save writes it.

How this change reads the criteria, where the story does not settle them:

- An accepted proposal holds the text that the source panel held before the Accept, the text that the source
  panel holds after the Accept wrote the proposal, and the file that was open at the Accept. Undo compares
  the source panel with the text that the panel holds after the write, not with the source of the proposal.
- Undo can go back while three things hold: the source panel holds the text that the last accepted proposal
  wrote, the open file is the file of that proposal, and no diagram edit is unresolved (`store.unappliedDiagramEdit`
  and `store.conflict` are both off). The native item is on exactly then, and the chat checks the same rule
  again at the click, because the native item changes after the page asks for the change.
- The window shows unsaved work after an Undo by the rule of a typed edit: while the text differs from the
  file on disk. An Undo that puts back exactly the text of the file on disk, for example the Undo of the
  first accepted proposal since the file opened, clears the marker, as typing that text back does.
- A Reject changes no accepted proposal. A Save, a first save of pasted source and a Save As keep the accepted
  proposals, which follow the model to its new location; Undo stays on after them. A typed edit, an applied
  diagram edit and a reload keep the accepted proposals but change the text of the source panel, so Undo is off
  until the panel holds the text that the last accepted proposal wrote again. An open of another file ends
  every accepted proposal. An Accept after an Undo goes on top of the accepted proposals that remain, and the
  undone proposal does not come back.
- While a diagram edit is unresolved, Undo is off, as Accept is: a render of another text puts a conflict or
  an unapplied diagram edit aside and loses it. A click that arrives in that state changes nothing.
- A call that runs does not stop Undo. Its answer shows out of date when it arrives, by the rule of a proposal
  out of date.
- The AI menu shows Undo AI Change after Show AI Panel and before Settings…. It hides with the other AI items
  while AI is not configured, and keeps its on or off state.
- Undo AI Change has no button in the panel and no key. The AI menu reaches it with the panel open or closed,
  and Undo has no redo, so a key next to the undo and redo keys of the text field could lose an accepted
  proposal by a slip.

## Boundaries

**Out of scope:**
- A redo of an undone change.
- A button or a key for Undo AI Change in the AI panel.
- A write of the file by Undo. Only File ▸ Save writes it.
- A change of how the viewer applies `ai:apply`: Undo uses that path as it is, and `viewer.js` does not
  change. Nothing in the web viewer emits `ai:apply` or keeps accepted proposals.
- An undo of a typed edit, a diagram edit or a reload. Undo AI Change goes back over accepted AI changes
  only, and the undo of the text field stays as it is.
- A limit on the number of accepted proposals.
- Accepted proposals that outlive the page: a page that loads again starts with none, and the item is off.
- A line in the chat that reports an Undo. The diagram, the source panel and the marker show it.
- Cancel of a call that runs, the ask mode, Review Model and the other items of the AI menu.

**Deferred:** None. Each criterion of the story is in this change.

## Codebase Context

- **Accept.** `AIChat.mount(container, store, edit)` (`internal/frontend/desktop/ai-chat.js:143-372`)
  answers `{ showAttempt }`. Accept (`ai-chat.js:329-336`) checks at the click that no diagram edit is
  unresolved and that the proposal is not out of date, removes the proposal, and emits `ai:apply` with the
  store and the source of the proposal. The chat follows `diagram-edit:changed`, `source:changed`,
  `model:updated` and `model:saved` through `forThisStore` (`ai-chat.js:186-197`), and each of them runs
  `showWhichButtonsAreOn` (`ai-chat.js:207-212`). A proposal is out of date by the text and the file
  (`ai-chat.js:234-236`); `followSave` (`ai-chat.js:247-252`) moves the file of the call on `model:saved`;
  `sameFile` (`ai-chat.js:516-522`) compares the path and the name.
- **The path of Accept.** `viewer.js` answers `ai:apply` for its own store with `startRender(source)`
  (`internal/frontend/static/viewer.js:725-752`). `startRender` puts a conflict or an unapplied diagram edit
  aside, writes the text into the source panel with a script assignment, and calls `renderPanelSource`,
  which redraws the diagram and calls `reportModified`. The marker compares the text to save with the
  content of the open file (`viewer.js:38-61`), so a text that equals the file clears it. The viewer leaves
  of `ai:apply` (`internal/frontend/tests/viewer.test.js:4647-4760`) show that it draws, marks unsaved work,
  writes no file, and that File ▸ Save writes the text that it applied. The native undo of the source field
  cannot go back past a script write (`tasks/us-004-change-by-instruction/decisions.md` entry 15).
- **The open file.** An open (`viewer.js:294-298`), a reload (`viewer.js:1020-1035`), a kept version after a
  change on disk (`viewer.js:984-988`) and a save that adopts its target (`viewer.js:1195-1199`) each put a
  new object in `store.currentFile`. Only `model:saved { store, previousFile }` tells a save apart;
  `model:updated` fires after an open has named its file (`viewer.test.js:4760-4775`) and at each redraw in
  place.
- **The source panel.** Each write of the source field, typed or by a script, emits `source:changed`
  (`internal/frontend/static/source-panel.js:29-44`). The HTML textarea answers its value with each line
  break as a line feed, so the text that the panel holds after a write can differ from the text written.
  The chat suite and the platform suite have no viewer and a plain textarea: a leaf that needs the panel to
  change on `ai:apply` stands in for the viewer, as the helpers `writeSourcePanel`, `openFile` and `saveAt`
  do (`internal/frontend/tests/ai-chat.test.js:1151-1170`).
- **The panel and the platform.** `AIPanel.mount(store, service)` mounts the chat with an edit that asks
  `Status` first (`internal/frontend/desktop/ai-panel.js:61-119`); `AIPanel.showAttempt` hands a report to
  the chat and does nothing with no panel mounted (`ai-panel.js:155-160`, `ai-panel.js:189-191`).
  `platform.desktop.js` gives the panel `aiPanelService` (`internal/frontend/desktop/platform.desktop.js:557-570`)
  and passes the shell event `ai:progress` to `AIPanel.showAttempt` (`platform.desktop.js:574`).
  `setWindowModified` (`platform.desktop.js:165-224`) sends a state of the page to
  `WindowService.SetModified` only when it moves, always the first time, and in a queue, because each
  binding call runs on its own goroutine and two in flight land in either order.
- **The shell.** `desktop.AIMenu` (`internal/desktop/ai_service.go:26-31`) has `Show(configured bool)`;
  `NewAIService` shows the menu before it returns (`ai_service.go:48-67`, `ai_service.go:396-402`).
  `WindowService.SetModified` (`internal/desktop/window_service.go:38-54`) hands each answer of the page to
  a shell interface. `cmd/emod-desktop/ai_menu.go` builds Show AI Panel and changes its items in place,
  before the app runs directly and after it through `application.InvokeAsync`, because a menu rebuild drops
  the items that macOS adds at launch and `InvokeAsync` panics before `app.Run`. `applicationMenu` appends
  Settings… after the items of `aiMenu` (`cmd/emod-desktop/main.go:64-69`). Clear Menu of Open Recent starts
  off and turns on in place (`cmd/emod-desktop/recent_menu.go:69`, `recent_menu.go:99-102`).
  `internal/desktop` links no GUI framework.
- **The guards.** `TestBindingNames` (`internal/desktop/binding_names_test.go:22-37`) requires each
  `AIService` method that `platform.desktop.js` calls to be exported by Go. `TestShellEventNames`
  (`internal/desktop/event_names_test.go:23-33`) requires the events that `cmd/emod-desktop` emits and the
  events that `platform.desktop.js` subscribes to be the same set. `TestAIMenuImplementation`
  (`internal/desktop/ai_service_test.go:1893-1931`) reads `ai_menu.go`, which no test target builds.
  `TestAIGuide` (`internal/desktop/ai_guide_test.go:13-37`) pairs each label that the guide quotes with the
  file that writes it.
- **Builds.** `cmd/emod-desktop` compiles only after `task build:desktop` assembles its frontend; a check of
  the desktop frontend needs `task build:wasm` first.
- **Lessons in `tasks/learnings.md` that apply:** "A rule about the open file must say what a save does"
  (`tasks/learnings.md:2154-2160`); "Plan a shell event subscription in the same task as its first visible
  effect" (`tasks/learnings.md:2168-2173`); "A change to what ai-chat.js reads off the store or an answer
  also changes ai-panel.test.js and platform.desktop.test.js" (`tasks/learnings.md:2119-2124`); "vitest
  reports an unhandled rejection as Errors with every test passed" (`tasks/learnings.md:2112-2117`); "Test
  the before-mount path of a frontend module with module-level state through vi.resetModules"
  (`tasks/learnings.md:2001-2006`); "A criterion satisfied in prose is unguarded until something reads the
  prose" (`tasks/learnings.md:1131-1136`); the probe lessons for a check in the built app
  (`tasks/learnings.md:1910-1915`, `tasks/learnings.md:2008-2013`, `tasks/learnings.md:2099-2104`).

## Tasks

### Task 1: Go back one accepted proposal at a time with the undo of the chat

**Behavior:** Each Accept in the chat keeps an accepted proposal: the text that the source panel held before
the Accept and the text that the source panel holds after the Accept wrote the proposal. `AIChat.mount`
answers `undo` beside `showAttempt`. While the source panel holds the text that the last accepted proposal
wrote, and no diagram edit is unresolved, `undo` emits `ai:apply` with the store and the text from before
that proposal, and that proposal leaves the accepted proposals; the one before it is then the last accepted
proposal. In any other state, `undo` emits nothing and keeps every accepted proposal. A Reject changes no
accepted proposal. An Accept after an Undo goes on top of the accepted proposals that remain. `undo` starts no
call and emits no other event.

**Acceptance Criteria:**
- [x] After an Accept, with a stand-in for the viewer that writes each `ai:apply` into the source panel,
  `undo` emits one `ai:apply` with the store and the text that the source panel held before the Accept, and
  the source panel then holds that text.
- [x] After three Accepts with no edit between them, three calls of `undo` emit the texts from before the
  third, the second and the first Accept, in that order, and a fourth emits nothing.
- [x] After an Accept and a typed change of the source panel, `undo` emits nothing; when the source panel
  holds the text that the Accept wrote again, `undo` puts back the text from before the Accept.
- [x] While `store.unappliedDiagramEdit` or `store.conflict` is set, `undo` emits nothing and the accepted
  proposal stays; when the diagram edit resolves with the text of the Accept still in the source panel, `undo`
  puts back the text from before the Accept.
- [x] Undo is on right after an Accept also when the source of the proposal and the text that the source
  panel holds after the write differ in their line breaks.
- [x] A Reject between two Accepts leaves both accepted proposals. After an Undo and a new Accept, the next
  `undo` puts back the text from before the new Accept, and the one after it the text from before the first
  Accept.
- [x] `undo` sends no request to the edit function, and emits no event other than `ai:apply`.
- [x] An `undo` while a call runs puts back the text, and the answer of the call then shows out of date.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the accepted proposals, and `undo` in the answer of `mount`
- `internal/frontend/tests/ai-chat.test.js` — a group for Undo

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:329-336`
- `internal/frontend/desktop/ai-chat.js:199-236`
- `internal/frontend/desktop/ai-chat.js:349-371`
- `internal/frontend/static/viewer.js:725-752`
- `internal/frontend/tests/ai-chat.test.js:144-156`
- `internal/frontend/tests/ai-chat.test.js:959-993`
- `internal/frontend/tests/ai-chat.test.js:1030-1150`
- `internal/frontend/tests/ai-chat.test.js:1151-1200`

**Testable:** Yes

**Certainty:** medium — Accept (`ai-chat.js:329-336`) emits `ai:apply` behind the same guards, but no part of
the chat keeps a list of past texts, and the guard compares the source panel with the text that an Accept
wrote rather than with the text that a call sent.

**Blast radius:** high — a destructive write: `undo` replaces the text of the source panel, and a wrong guard
writes over typed work or drops a diagram edit that no undo of the text field brings back.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 2: Keep the accepted proposals with the model through a save, and end them when another file opens

**Behavior:** An accepted proposal also holds the file that was open at its Accept, and `undo` puts it back only
while that file is open. A save that adopts a new location, as a first save of pasted source or a Save As
does, moves the accepted proposals to the saved file, so `undo` works after it as before. A reload of the open
file keeps the accepted proposals, but the source panel then holds the text from disk, so `undo` does nothing
until the panel holds the text that the last accepted proposal wrote again. An open of another file ends every
accepted proposal: `undo` does nothing after it, also when the first file opens again.

**Acceptance Criteria:**
- [x] After an Accept on `hotel.emod` and a Save As to another folder, `undo` puts back the text from before
  the Accept.
- [x] After an Accept on pasted source with no open file and a first save of it, `undo` puts back the text
  from before the Accept.
- [x] After an Accept and a reload of the same file with other text, `undo` emits nothing.
- [x] After an Accept and an open of another file that holds the text that the Accept wrote, `undo` emits
  nothing; after the first file opens again with that text, `undo` still emits nothing.
- [x] After an Accept and a Save to the same path, `undo` puts back the text from before the Accept.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the file of each accepted proposal, followed on a save and ended
  by an open
- `internal/frontend/tests/ai-chat.test.js` — leaves for a save, a reload and an open

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:247-252`
- `internal/frontend/desktop/ai-chat.js:516-522`
- `internal/frontend/tests/ai-chat.test.js:1151-1250`
- `internal/frontend/static/viewer.js:1195-1199`
- `internal/frontend/tests/viewer.test.js:4760-4775`
- `tasks/learnings.md:2154-2160`

**Testable:** Yes

**Certainty:** medium — the out-of-date check follows a save the same way (`ai-chat.js:247-252`), but no state
of the chat ends yet when another file opens, and `model:updated` fires for an open and for each redraw in
place alike.

**Blast radius:** high — the rule decides whether `undo` may replace the text of the source panel with a text
of another model.

**Verification:** `task test:viewer`

**Depends on:** Task 1

### Task 3: Add AI ▸ Undo AI Change, off until `AIService.SetUndoAvailable` turns it on

**Behavior:** The AI menu holds Undo AI Change after Show AI Panel and before Settings…. It starts off, and
it hides with the other AI items while AI is not configured. `AIService.SetUndoAvailable` takes whether Undo
can go back, as `WindowService.SetModified` takes whether the window holds unsaved work, and tells the AI
menu each answer in the order that it gets them. The shell's AI menu turns the item on or off in place,
never by a rebuild of the menu: directly before the app runs, and on the main thread after. A service with
no menu tells nothing. A click of the item does nothing yet.

**Acceptance Criteria:**
- [x] `SetUndoAvailable` with true, false and true tells the menu true, false and true, in that order.
- [x] `SetUndoAvailable` on a service with a nil menu tells nothing and does not panic.
- [x] `TestAIMenuImplementation` checks that `ai_menu.go` builds Undo AI Change off, as one of the items
  that hide while AI is not configured.
- [x] `TestAIMenuImplementation` checks that the method of the shell's AI menu that turns Undo AI Change on
  or off changes the item in place before the app runs and through `application.InvokeAsync` after it, and
  rebuilds no menu.
- [x] After `task build:desktop`, `go vet ./cmd/emod-desktop/...` passes.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `AIMenu.EnableUndo` and `AIService.SetUndoAvailable`
- `internal/desktop/ai_service_test.go` — a group "undo" in `TestAIService`, the fakes of `AIMenu`, and leaves
  in `TestAIMenuImplementation`
- `cmd/emod-desktop/ai_menu.go` — the item Undo AI Change and `EnableUndo`

**Patterns to Follow:**
- `internal/desktop/window_service.go:38-54`
- `internal/desktop/ai_service.go:26-31`
- `internal/desktop/ai_service.go:396-402`
- `cmd/emod-desktop/ai_menu.go:20-52`
- `cmd/emod-desktop/recent_menu.go:69`
- `cmd/emod-desktop/recent_menu.go:99-102`
- `internal/desktop/window_service_test.go:17-68`
- `internal/desktop/ai_service_test.go:62-80`
- `internal/desktop/ai_service_test.go:1712-1730`
- `internal/desktop/ai_service_test.go:1893-1931`

**Testable:** Yes — the service through `TestAIService` with a recording menu; the shell through the source
checks of `TestAIMenuImplementation`, because `cmd/emod-desktop` is in no test target.

**Certainty:** high — `WindowService.SetModified` hands each answer of the page to a shell interface
(`window_service.go:38-54`), `aiMenu.Show` changes its items in place (`ai_menu.go:40-52`), and Clear Menu
turns on and off the same way (`recent_menu.go:69`, `recent_menu.go:99-102`).

**Blast radius:** low — the state of a menu item; the chat checks the rule of Undo again at the click.

**Verification:** `go test -tags unit ./internal/desktop/...`, `task test:race`, and `go vet ./cmd/emod-desktop/...`
after `task build:desktop`

**Depends on:** None

### Task 4: Tell the shell whether Undo can go back, each time the answer changes

**Behavior:** The chat tells whether Undo can go back when it mounts, and again at each event that can change
the answer: an Accept, an Undo, a write of the source panel, an open, a reload, a save, and a change of a
diagram edit or a conflict. `AIChat.mount` takes the function that it tells as its fourth parameter; a chat
mounted with none tells nothing. `AIPanel.mount` gives the chat the `setUndoAvailable` of its service, and
`platform.desktop.js` gives the panel a `setUndoAvailable` that sends the answer to
`AIService.SetUndoAvailable`: the first answer of the page always, a later one only when it moves, and one
call at a time, so the shell ends on the last answer of the page.

**Acceptance Criteria:**
- [x] A chat tells false when it mounts.
- [x] The answer that the chat tells last is true after an Accept, false after a typed change, true again
  when the source panel holds the text of the Accept, and false after the Undo of the only accepted proposal.
  With two accepted proposals, it is true after one Undo.
- [x] The answer that the chat tells last is false while `store.unappliedDiagramEdit` or `store.conflict` is
  set, and true when the diagram edit resolves with the text of the Accept in the source panel.
- [x] The answer that the chat tells last is true after a Save As, and false after an open of another file.
- [x] `AIPanel.mount` gives the chat the `setUndoAvailable` of its service.
- [x] In the desktop platform, a mount of the AI panel sends `AIService.SetUndoAvailable(false)`, an Accept
  sends true, and two typed changes after it send one false.
- [x] When an earlier call of `SetUndoAvailable` is held and lands after a later answer is stated, the last
  value that lands is the last answer of the page.
- [x] A refused call of `SetUndoAvailable` does not stop a later answer from reaching the shell.
- [x] `TestBindingNames` passes with the new call of `AIService` in `platform.desktop.js`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — tells the answer at mount and at each change
- `internal/frontend/tests/ai-chat.test.js` — leaves of the answer that the chat tells
- `internal/frontend/desktop/ai-panel.js` — gives the chat the `setUndoAvailable` of its service
- `internal/frontend/tests/ai-panel.test.js` — the recording service gains `setUndoAvailable`, and a leaf
- `internal/frontend/desktop/platform.desktop.js` — `setUndoAvailable` in `aiPanelService`
- `internal/frontend/tests/platform.desktop.test.js` — leaves of the calls of `SetUndoAvailable`
- `internal/frontend/tests/bindings-stub.js` — `AIService.SetUndoAvailable`, held and refused as
  `WindowService.SetModified` is

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:165-224`
- `internal/frontend/desktop/platform.desktop.js:557-570`
- `internal/frontend/desktop/ai-panel.js:85-87`
- `internal/frontend/desktop/ai-chat.js:186-212`
- `internal/frontend/tests/platform.desktop.test.js:253-433`
- `internal/frontend/tests/bindings-stub.js:36-58`
- `internal/frontend/tests/ai-panel.test.js:53-75`
- `tasks/learnings.md:2112-2124`

**Testable:** Yes

**Certainty:** medium — `setWindowModified` (`platform.desktop.js:165-224`) sends a state of the page to a
shell binding only when it moves and one call at a time, but here the state starts in the chat module and
reaches the binding through the service that `AIPanel.mount` gets.

**Blast radius:** low — the state of a menu item; the chat checks the rule again at the click, so a wrong
state changes no text.

**Verification:** `task test:viewer`, and `go test -tags unit ./internal/desktop/...`

**Depends on:** Task 2, Task 3

### Task 5: Go back one accepted proposal from AI ▸ Undo AI Change

**Behavior:** A click of Undo AI Change emits the shell event `ai:undo-requested`. `platform.desktop.js`
subscribes to it and calls `AIPanel.undo`, which calls the `undo` of the mounted chat and does nothing with no
panel mounted. So the click puts back the text from before the last accepted proposal through `ai:apply`: the
diagram redraws, the window shows unsaved work while that text differs from the file on disk, and nothing
writes the file until File ▸ Save.

**Acceptance Criteria:**
- [ ] After an Accept in the mounted panel, with a stand-in for the viewer that writes each `ai:apply` into
  the source panel, `ai:undo-requested` emits `ai:apply` with the store and the text from before the Accept,
  and `AIService.SetUndoAvailable(false)` follows it.
- [ ] `ai:undo-requested` calls no `FileService.Write`, opens no save dialog, and calls no `AIService.Edit`.
- [ ] `ai:undo-requested` when Undo cannot go back changes nothing.
- [ ] `ai:undo-requested` with no AI panel mounted throws nothing.
- [ ] `TestShellEventNames` passes with `ai:undo-requested` emitted by `cmd/emod-desktop/ai_menu.go` and
  subscribed in `platform.desktop.js`.
- [ ] In the built app with a stand-in OpenAI chat server on port 11434 and a model opened through
  `file:open-recent-requested`: AI ▸ Undo AI Change is off before an Accept and on after it; a click of it
  puts back the text from before the Accept, the diagram loses the slice that the Accept added, and the item
  is off again; after another Accept, a key typed in the source panel turns the item off; after an Accept, a
  Save and an Undo, the window shows unsaved work, the file on disk still holds the accepted text, and File ▸
  Save then writes the text from before the Accept, which a probe module reads back through
  `FileService.Read`.

**Affected Files/Modules:**
- `cmd/emod-desktop/ai_menu.go` — the click of Undo AI Change emits `ai:undo-requested`
- `internal/frontend/desktop/platform.desktop.js` — the subscription to `ai:undo-requested`
- `internal/frontend/desktop/ai-panel.js` — `AIPanel.undo`
- `internal/frontend/tests/platform.desktop.test.js` — a group for the shell asking for an Undo

**Patterns to Follow:**
- `cmd/emod-desktop/ai_menu.go:20-27`
- `internal/frontend/desktop/platform.desktop.js:572-580`
- `internal/frontend/desktop/ai-panel.js:155-160`
- `internal/frontend/desktop/ai-panel.js:189-191`
- `internal/frontend/tests/platform.desktop.test.js:1773-1815`
- `tasks/learnings.md:2168-2173`
- `tasks/learnings.md:2001-2006`
- `tasks/learnings.md:1910-1915`
- `tasks/learnings.md:2008-2013`
- `tasks/learnings.md:2099-2104`

**Testable:** Yes — the event in the platform suite; the native item and the file on disk in the built app.

**Certainty:** high — `ai:progress` reaches the chat through the platform and the panel the same way
(`platform.desktop.js:574`, `ai-panel.js:155-160`), and Show AI Panel emits its event from the same menu
(`ai_menu.go:20-27`).

**Blast radius:** low — the click reaches the `undo` of the chat, which decides when the text changes; this
task decides nothing about it.

**Verification:** `task test:viewer`, `go test -tags unit ./internal/desktop/...`, and the check in the built
app after `task build:wasm` and `task build:desktop`

**Depends on:** Task 4

### Task 6: Describe AI ▸ Undo AI Change in the AI guide

**Behavior:** The section "Change the model with an instruction" of `site/content/docs/ai.md` says what
AI ▸ Undo AI Change does, in the words of the story for a reader of the guide: it puts back the text from
before the last accepted AI change as an unsaved edit and the diagram shows it; each Undo goes back one
accepted change; it is off after a typed edit, a diagram edit, a reload or an open of another file, and while
a diagram edit is unresolved; a Save keeps it on; an undone change does not come back; and Undo never writes
the file, which File ▸ Save writes. The section "The AI panel" names the item among the items that hide while
AI is not configured.

**Acceptance Criteria:**
- [ ] `TestAIGuide` fails when the guide or `cmd/emod-desktop/ai_menu.go` stops naming `Undo AI Change`.
- [ ] `TestAIGuide` fails when the guide stops saying that Undo never writes the file and that **File ▸
  Save** writes it.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — Undo AI Change in "Change the model with an instruction" and "The AI panel"
- `internal/desktop/ai_guide_test.go` — the label of the menu item and the sentence on the file

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:13-49`
- `site/content/docs/ai.md:266-337`
- `tasks/learnings.md:1131-1136`

**Testable:** Yes — `TestAIGuide` checks the label and the sentence, and leaves the rest of the prose free.

**Certainty:** high — `TestAIGuide` (`ai_guide_test.go:13-49`) already pairs the labels of the guide with the
files that write them, and the section on the file is its precedent.

**Blast radius:** low — documentation.

**Verification:** `go test -tags unit -run TestAIGuide ./internal/desktop/`

**Depends on:** Task 5

## Summary

- 6 tasks.
- Order: the rule of Undo first, in the chat, where Accept keeps the accepted proposals (Tasks 1 and 2, the only tasks
  with a high blast radius); then the native item and its binding (Task 3); then the report of the page that
  turns the item on and off (Task 4); then the click that reaches the chat (Task 5), which is also the first
  task with a visible effect of the shell event, so its subscription lands there; the guide last (Task 6).
- Criteria: criterion 1 in Tasks 1 and 5; criterion 2 in Task 1; criterion 3 in Tasks 1, 2, 3, 4 and 5;
  criterion 4 in Tasks 1, 5 and 6, with the viewer leaves of `ai:apply` (`viewer.test.js:4647-4760`) for the
  path that Undo reuses unchanged. No criterion is deferred.
- No task has certainty low: each part has a precedent in the repo. The variations are the list of accepted
  proposals in the chat, the end of that list at an open, and a state of the chat that reaches a binding.
