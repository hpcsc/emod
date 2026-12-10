# The AI panel shows the change that the model proposes for a typed instruction

## Contents
1. Task 1: Send a typed instruction from the AI panel to `AIService.Edit`
2. Task 2: Ask for the status before each call, and end the statement of where the model source goes
3. Task 3: Show the notes and the diff of a proposal
4. Task 4: Count the tokens of the session in the header
5. Task 5: Discard a proposal with Reject

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-004: Change the model with an instruction**. The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "The page side", "The edit flow" (steps 1, 2, 6 and 8, "The
notes", "The diff"), "The settings dialog and the header" (the statement before the first call and the
tokens of the session), "Interface" (`AIService.Edit`), "Menus and keys" (Cmd-Enter or Ctrl-Enter sends) and
"Worked Example".

This change gives the AI panel a chat. Below the header, the user types an instruction and sends it with
Send, Cmd-Enter or Ctrl-Enter. The panel asks `AIService.Status` again, shows that status in the header,
and sends the instruction, the text of the source panel and the name of the open file to
`AIService.Edit`. It shows the notes of the model and the diff of the proposal, and nothing in the source
panel, the diagram or the file changes. Reject removes the proposal. The header adds the tokens of each
call to the tokens of the session, and the statement that the model source goes to the host ends with the
first call of the session.

The criteria of the story that this change satisfies:

- The user types an instruction in the panel and sends it with Send, Cmd-Enter or Ctrl-Enter. The header
  adds the tokens of each call to the tokens of the session. (The focus and the progress of each attempt
  are outside this change.)
- The panel shows the result before it changes anything: the notes of the model (its assumptions and its
  open questions) and the diff. (The list of the elements that the change adds, removes or changes is
  outside this change.)
- Reject discards the result, and nothing changes.

The panel also ends the statement that the model source goes to the host in the header, which shows until
the first AI call of a session, and asks for the status before the call that sends the model source, so
that a change of the config file by another program shows in the header before the model source leaves.

How this change reads the criteria, where the story does not settle them:

- A session is the life of the page, from its load to its reload or its close.
- Each call asks `AIService.Status` first and gives the panel that status, as AI ▸ Show AI Panel does. The
  panel sends the call only when that status says AI is configured. The statement ends when the panel sends
  the first call of the session, and no later status brings it back. The text that the endpoint names no
  host is a warning about the configuration, not the statement, and it stays while the status names no
  host.
- The tokens of the session are the sum of the input tokens and of the output tokens of each answer of
  `AIService.Edit`, a failure that carries tokens too. Check in the settings dialog shows its own tokens and
  does not count. The header shows no tokens before the first call that answers some.
- One call at a time: Send is off while a call runs and while the instruction holds no text.
- The instruction stays in its field after Send and after Reject, so the user can change it and send it
  again.
- The file name is the name of the open file. A model with no file sends no file name.

## Boundaries

**Out of scope:**
- A change of the source panel, the diagram, the window title, the marker of unsaved work or the file by
  the panel. The panel only shows a proposal.
- Cancel, and Escape in the panel. Escape keeps what the viewer does with it today.
- The ask mode, Undo AI Change and the Review button.
- The web viewer: the chat lives in `internal/frontend/desktop/`, which only `build:desktop` copies.
- A change to `AIService` or to any Go file other than the wire-key guard.

**Deferred:**
- Accept, and what the panel shows of the check result: "Passes the check", the new findings, Try Again.
- Send and Accept off while the diagram holds an edit that the source panel does not hold, and a proposal
  marked out of date when the text of the source panel changes.
- The focus from the selected node, and the list of the elements that a proposal adds, removes or changes.
- The progress of each attempt while a call runs.

## Codebase Context

- `AIService.Edit(ctx, request)` (`internal/desktop/ai_service.go`) takes `{"instruction", "source",
  "filename"}` and answers a proposal `{"source", "diff", "added", "removed", "converged", "attempts",
  "notes", "usage": {"input_tokens", "output_tokens"}}`, or `{"error", "usage"}`. The binding in the page
  takes the request alone; the context is the call's own
  (`tasks/learnings.md:1918-1923`). `added` and `removed` are diagnostic records
  (`internal/diagnostic/record.go:3-9`).
- The AI panel: `internal/frontend/desktop/ai-panel.js` exports `AIPanel` with `mount`, `showStatus`,
  `showStatusAfterSave` and `toggle`. `mount` (`ai-panel.js:56-81`) puts an `aside` beside the diagram
  with a header (`providerModelHost`, `notice`) and the statement `whereModelSourceGoes`, and keeps them in
  the module-level `mounted`. `showHeader` and `showWhereModelSourceGoes` (`ai-panel.js:113-122`) write
  them from each status. The style is a string in the module (`ai-panel.js:1-52`).
- The desktop platform: `mountAIPanel(store)` (`internal/frontend/desktop/platform.desktop.js:557-561`)
  mounts the panel and gives it the status; it ignores the store today. `togglePanel` and `openSettings`
  (`platform.desktop.js:563-578`) ask `AIService.Status` at each request, and `answerOf`
  (`platform.desktop.js:580-584`) decodes an answer or a rejected call. The settings dialog gets the calls
  it makes as a service object (`platform.desktop.js:574-608`, `ai-settings.js:131-138`).
- The Check of the settings dialog (`internal/frontend/desktop/ai-settings.js:204-258`) is the precedent of
  a call from a desktop module: a busy state, a result or an error, and its tokens
  (`ai-settings.js:233-234`).
- Selection, the source panel and the open file are on the store that the viewer gives `mountAIPanel`:
  `store.dom.sourceInput`, `store.currentFile` (`internal/frontend/static/store.js:1-33`).
- Guards: `TestBindingNames` (`internal/desktop/binding_names_test.go:22-36`) requires each `AIService`
  method that `platform.desktop.js` calls to be exported by Go. `TestServiceWireKeys`
  (`binding_names_test.go:170-238`) pairs the fields that a page module reads off an answer with the JSON
  tags of the Go struct. `TestFrontendAssembly` (`internal/desktop/frontend_assembly_test.go:17-39`)
  requires `build:desktop` (`Taskfile.yml:61-69`) to copy each module that `platform.desktop.js` imports,
  directly or through another module, beside `platform.js`. The viewer suite's "only the desktop app holds
  AI code" (`internal/frontend/tests/viewer.test.js:7287-7321`) keeps the names of the desktop modules out
  of `internal/frontend/static/`.
- Tests: `internal/frontend/tests/ai-panel.test.js` (setup at lines 1-75, header and statement at 226-345)
  and `internal/frontend/tests/platform.desktop.test.js` (the AI panel at 1473-1557, the settings at
  1558-1800). `internal/frontend/tests/bindings-stub.js:101-118` stubs `AIService`.
- `internal/frontend/static/ui.js:1234-1268` listens for keydown on the document: Escape closes the detail
  panel, and Backspace deletes the selected node unless the target is a text field.
- Lessons in `tasks/learnings.md` that apply: "Test the before-mount path of a frontend module with
  module-level state through vi.resetModules"; "viewer.html styles every header element as the dark top
  bar"; "In this repo endpoint names the configured AI URL and statement names the text of an invariant";
  "An AI endpoint with no scheme has no host"; "A probe module reports what it saw in the built app by
  writing JSON through FileService.Write"; "This machine has no Ollama, so a stand-in OpenAI chat server on
  port 11434 checks the desktop Check"; "A CGO probe can photograph the page through WKWebView's own
  snapshot"; "A criterion about what the user sees in colour needs a computed-style assertion"; "A desktop
  story's change to internal/frontend ships to the web viewer too"; "Audit refuters run in a copy with no
  internal/frontend/node_modules".

## Tasks

### Task 1: Send a typed instruction from the AI panel to `AIService.Edit`

**Behavior:** Below the header and the statement, the panel has a field for the instruction and a Send
button. Send, and Cmd-Enter or Ctrl-Enter in the field, send the instruction, the text of the source panel
and the name of the open file to `AIService.Edit` through the desktop platform. Enter alone adds a line to
the instruction. Send is off while the instruction holds no text and while a call runs, and the panel says
that a call runs. A failure of the call, an error answer or a rejected binding call, shows its message in
the panel, and Send is on again.

**Acceptance Criteria:**
- [x] Send, Cmd-Enter and Ctrl-Enter each send one request with the instruction, the text of the source
  panel and the name of the open file; Enter alone sends nothing.
- [x] A second Send while a call runs sends nothing, and an instruction of spaces sends nothing.
- [x] An error answer, and a rejected binding call, show their message in the panel, and Send is on after
  each.
- [x] `TestBindingNames` and `TestFrontendAssembly` pass: `platform.desktop.js` calls `AIService.Edit`, and
  `build:desktop` copies the chat module beside `platform.js`.
- [x] The viewer suite's "only the desktop app holds AI code" passes.
- [x] With no panel mounted, nothing that the chat adds throws.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — new: the instruction, Send and the state of a call
- `internal/frontend/tests/ai-chat.test.js` — new
- `internal/frontend/desktop/ai-panel.js` — `mount` takes the store and the service, and mounts the chat
- `internal/frontend/tests/ai-panel.test.js` — the chat below the header
- `internal/frontend/desktop/platform.desktop.js` — the service object with `status` and `edit`, given to
  the panel at mount
- `internal/frontend/tests/platform.desktop.test.js` — a Send reaches `AIService.Edit`
- `internal/frontend/tests/bindings-stub.js` — `AIService.Edit`
- `Taskfile.yml` — `build:desktop` copies `ai-chat.js` beside `platform.js`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:204-258`
- `internal/frontend/desktop/platform.desktop.js:557-608`
- `internal/frontend/desktop/ai-panel.js:56-81`
- `internal/frontend/tests/bindings-stub.js:101-118`
- `internal/frontend/tests/platform.desktop.test.js:1473-1557`
- `Taskfile.yml:61-69`
- `tasks/learnings.md:2002-2007`
- `tasks/learnings.md:2023-2028`

**Testable:** Yes

**Certainty:** medium — the Check of the settings dialog (`internal/frontend/desktop/ai-settings.js:204-258`)
makes a binding call with a busy state and shows its result or its error, but no part of the panel yet
takes typed text or a key chord.

**Blast radius:** high — this is the first gesture of the page that sends the model source to the provider;
a Send that fires on a stray key sends the model of the workshop.

**Verification:** `task test:viewer`; `task build:wasm`, then `task test:unit`; `task build:desktop`

**Depends on:** None

### Task 2: Ask for the status before each call, and end the statement of where the model source goes

**Behavior:** Before each call, the panel asks `AIService.Status` again and shows that status in the
header and below it, as AI ▸ Show AI Panel does. It sends the call only when that status says AI is
configured; for another status, the panel shows that status and sends nothing. When the panel sends the
first call of the session, the statement that each AI call sends the model source to the host ends, and no
later status brings it back, a status after a Save and a Show AI Panel too. The text that the endpoint names
no host stays while the status names no host.

**Acceptance Criteria:**
- [x] After the config file changes to another host, Send asks for the status before `AIService.Edit`, and
  the header names the new host before the request leaves.
- [x] A status that says AI is not configured, or an error, sends no request, and the panel follows that
  status as it does at a Show AI Panel.
- [x] Before the first call the panel holds the statement; after the first call it does not, also after a
  status after a Save and after a Show AI Panel.
- [x] With a status that names no host, the text that the endpoint names no host stays after a call.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the status before a call, and the end of the statement
- `internal/frontend/tests/ai-panel.test.js` — leaves of the statement after a call
- `internal/frontend/tests/platform.desktop.test.js` — the order of the status and the request

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:83-122`
- `internal/frontend/desktop/platform.desktop.js:563-570`
- `internal/frontend/tests/platform.desktop.test.js:1492-1556`
- `internal/frontend/tests/ai-panel.test.js:300-345`
- `tasks/learnings.md:2016-2021`

**Testable:** Yes

**Certainty:** high — the panel already shows each status that it gets at mount and at Show AI Panel
(`internal/frontend/desktop/ai-panel.js:83-122`, `platform.desktop.js:563-570`); a call gets its status
the same way.

**Blast radius:** high — the header and the statement tell the workshop which host gets the model source;
a call that leaves before the new host shows sends the model to a host that the screen does not name.

**Verification:** `task test:viewer`

**Depends on:** Task 1

### Task 3: Show the notes and the diff of a proposal

**Behavior:** When `AIService.Edit` answers a proposal, the panel shows the notes of the model under a
heading, then the diff: the header of each hunk, and each added line, each removed line and each line of
context, each kept with its first character and styled as what it is. A proposal with empty notes says that
the model gave no notes. The text of the source panel, the diagram, the window title and the file do not
change.

**Acceptance Criteria:**
- [ ] The notes and the lines of the diff show in the panel, in their order.
- [ ] An added line and a removed line keep their `+` and `-`, and each has a style of its own, which a
  computed style shows.
- [ ] After the proposal shows, the source panel holds the text it held before Send, and the platform
  wrote no file and reported no unsaved work.
- [ ] `TestServiceWireKeys` has a subtest that pairs each field that the chat reads off a proposal with a key
  that `internal/desktop/ai_service.go` writes, and it passes.
- [ ] In the built app, with a stand-in OpenAI chat server on port 11434 that answers the hotel model with
  one more slice and a line of notes, Send shows the notes and the diff in the open panel, on the screen,
  and no part of the page holds the API key that the server got.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the notes and the diff
- `internal/frontend/tests/ai-chat.test.js` — leaves of the notes and the diff
- `internal/desktop/binding_names_test.go` — the subtest of the fields of a proposal

**Patterns to Follow:**
- `internal/desktop/binding_names_test.go:219-237`
- `internal/frontend/desktop/ai-panel.js:1-52`
- `tasks/learnings.md:1276-1281`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1953-1958`
- `tasks/learnings.md:1862-1867`

**Testable:** Yes — the notes and the diff, in the viewer suite. Their place on the screen is checked in
the built app, because jsdom has no layout.

**Certainty:** medium — the panel already shows the text of a status (`internal/frontend/desktop/ai-panel.js:113-122`),
but nothing in the page yet shows a diff or a block of text that a model wrote.

**Blast radius:** low — display only; the notes and the diff change no text.

**Verification:** `task test:viewer`; `task build:wasm`, then `task test:unit`; `task build:desktop` and the
check in the built app with a probe module

**Depends on:** Task 1

### Task 4: Count the tokens of the session in the header

**Behavior:** Each answer of `AIService.Edit`, and each failure that carries tokens, adds its input tokens
and its output tokens to the tokens of the session. The header shows both sums below the provider, the
model and the host. Before the first call that answers tokens, the header shows no tokens. A status, a
status after a Save and a Show AI Panel keep the count; a reload of the page starts it again. Check in the
settings dialog does not change it.

**Acceptance Criteria:**
- [ ] After answers with 14210 and 3000 input tokens and 5120 and 800 output tokens, the header shows 17210
  input and 5920 output tokens.
- [ ] A failure that answers tokens adds them; a failure with no tokens adds nothing.
- [ ] Before the first call the header has no line of tokens.
- [ ] A status after a Save, and a Show AI Panel, keep the count.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the tokens of the session in the header
- `internal/frontend/tests/ai-panel.test.js` — leaves of the tokens

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:113-116`
- `internal/frontend/desktop/ai-settings.js:233-234`
- `internal/frontend/tests/ai-panel.test.js:226-265`
- `tasks/learnings.md:1429-1434`

**Testable:** Yes

**Certainty:** high — the header shows each field of a status (`internal/frontend/desktop/ai-panel.js:113-116`),
and the settings dialog shows the tokens of a call (`ai-settings.js:233-234`).

**Blast radius:** low — a count on the screen.

**Verification:** `task test:viewer`

**Depends on:** Task 1

### Task 5: Discard a proposal with Reject

**Behavior:** A shown proposal has a Reject button. Reject removes the proposal from the panel. The source
panel, the diagram, the window title, the marker of unsaved work and the file stay as they were, and the
instruction stays in its field.

**Acceptance Criteria:**
- [ ] After Reject, the panel shows no proposal, and the source panel holds the text that it held before
  Send.
- [ ] Reject sends no request and writes no file, and the platform reports no unsaved work.
- [ ] After Reject, Send sends the instruction again.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — Reject
- `internal/frontend/tests/ai-chat.test.js` — leaves of Reject

**Patterns to Follow:**
- `task:3`
- `internal/frontend/desktop/ai-settings.js:189-200`

**Testable:** Yes

**Certainty:** high — the settings dialog removes what it shows in the same way when it closes
(`internal/frontend/desktop/ai-settings.js:189-200`).

**Blast radius:** low — Reject changes no text.

**Verification:** `task test:viewer`

**Depends on:** Task 3

## Summary

- Five tasks. The chat and its call come first (Task 1), then the status before the call and the end of the
  statement (Task 2). The notes and the diff of the answer follow (Task 3), the tokens of the session in the
  header (Task 4), and Reject (Task 5).
- Tasks 1 and 2 have a high blast radius: the first gesture that sends the model source, and the header that
  names where it goes at the time of the call. No task is `low` certainty: the settings dialog is the
  precedent of a call from a desktop module.
- The criteria covered: Send, Cmd-Enter and Ctrl-Enter, and the tokens of the session (Tasks 1 and 4); the
  notes and the diff before anything changes (Task 3); Reject (Task 5). The statement before the first call
  ends with the first call (Task 2).
