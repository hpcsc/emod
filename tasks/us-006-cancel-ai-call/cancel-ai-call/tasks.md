# Cancel stops an AI call that runs, with its request to the provider

## Contents
1. Task 1: Pin that a cancelled model call ends its request at the provider
2. Task 2: Stop the call that runs in the AI panel with Cancel or Escape
3. Task 3: Stop the Check of the settings dialog with Cancel or a close of the dialog
4. Task 4: Cancel the AIService binding call of each call that the page stops
5. Task 5: Describe Cancel in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-006: Cancel an AI call that runs** (goal G8). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "The Go side", the Cancel bullet (each method that calls a model
takes `context.Context` first; Wails v3 binds it and its runtime returns a `CancellablePromise`; the page
cancels the promise, Wails cancels the context, and the adapter stops the HTTP request), "Menus and keys"
(in the panel, Escape cancels the call that runs) and the risk "A long call blocks the workshop" (confirm
that the binding of Wails v3 passes the cancel of the promise to the context, because Wails v3 is a beta).

This change lets a facilitator stop an AI call that takes too long, so that a slow provider does not block
the workshop. While a call of the AI panel runs, the panel shows Cancel. Cancel, or Escape in the panel,
stops the call: the page cancels the binding call of `AIService`, Wails cancels the context of the Go call,
and the adapter of the provider ends its HTTP request. The panel says that the call stopped, nothing in the
model changes, and Send is on again at once. Check in the settings dialog stops the same way.

The criteria of the story that this change satisfies:

- While a call runs, the panel shows Cancel. Cancel, or Escape in the panel, stops the call and its request
  to the provider.
- After Cancel, the panel shows that the call stopped, and nothing in the model changes.
- Cancel works for each call of the panel, and for Check in the settings dialog.
- After Cancel, the user can send a new instruction at once.

How this change reads the criteria, where the story does not settle them:

- **The calls.** The calls of the panel are the calls that Send, Cmd-Enter, Ctrl-Enter, Try Again and Run
  again on the current text start, from the Status that the panel asks first to the answer of
  `AIService.Edit`. The call of the settings dialog is Check. Each call goes through one path of its module,
  which gives the call an `AbortSignal` and shows Cancel, so a call that the chat starts through that path
  gets Cancel with no code of its own. On the Go side, each method of a service that takes
  `context.Context` first calls a model; the page calls each such binding so that an abort cancels it, and a
  guard fails for a binding that the page calls in another way.
- **Cancel shows only while a call runs.** Before the first call and after an answer, the panel and the
  dialog have no Cancel.
- **Escape in the panel** is an Escape while a call runs and the focus is inside the AI panel. That Escape
  reaches no other handler of the page, so the detail panel stays open and the selected node, which is the
  focus of the next call, stays selected. An Escape while no call runs does what it does today. A call that
  a button of the chat starts (Send, Try Again, Run again on the current text) moves the focus to Cancel, so
  that Escape right after the click stops it; Cmd-Enter and Ctrl-Enter leave the focus in the instruction
  field. When the call ends, a focus that Cancel held goes to the instruction field.
- **The call stopped.** The page shows the stop at the Cancel, and does not wait for Go. The line that says
  that the model works gives way to a line that says that the call stopped and that the model did not
  change. The attempt lines that showed before the Cancel stay until the next Send. No proposal shows. The
  answer of the stopped call, and each report of its attempts that arrives after the Cancel, show nothing.
- **Nothing in the model changes.** A stopped call emits no `ai:apply`. The source panel, the diagram, the
  marker of unsaved work, the accepted proposals and AI ▸ Undo AI Change stay as they were before the Send.
- **At once.** Right after Cancel, Send is on (with an instruction typed and no diagram edit unresolved),
  also while the stopped call has not ended in Go. A new call then runs with its own Cancel, and the late
  end of the stopped call changes nothing of it.
- **A Cancel during the Status step** stops the call before its request: the panel sends no `AIService.Edit`.
- **The tokens of a stopped call.** Wails drops the answer of a binding call that the page cancelled, so the
  page never gets the tokens of a stopped call, and the tokens of the session do not count them.
- **Check.** While a check runs, the dialog shows Cancel. Cancel stops the check, the dialog says that the
  check stopped, and Check sends a new request at once. A close of the dialog stops the check that runs: Close,
  Escape, an accepted Save, and an open of the dialog that replaces it. A refused Save leaves the dialog
  open and the check running. Escape in the dialog keeps its meaning: it closes the dialog.

## Boundaries

**Out of scope:**
- A count of the tokens that a stopped call spent before the Cancel.
- A change of `AIService`: `CheckSettings` and `Edit` already take `context.Context` first and stop at its
  cancel. The deadlines of Check (two minutes) and of a change by instruction (ten minutes) stay as they are.
- A Cancel of the calls that call no model: Status, Settings, SaveSettings, APIKeySource, ClearAPIKey and
  SetUndoAvailable.
- A menu item or a native key for Cancel. Escape stops a call only with the focus in the AI panel.
- A new request after a Cancel by the page itself: the user sends again.
- Cancel in the web viewer, which has no AI panel and no settings dialog.

**Deferred:** None. Each criterion of the story is in this change.

## Codebase Context

- **The Go side already stops at a cancel.** `AIService.CheckSettings(ctx, request)` and
  `AIService.Edit(ctx, request)` (`internal/desktop/ai_service.go:134-244`) take `context.Context` first, add
  their deadline to it, and pass it to `connect` and to the model. The leaves
  `stops the request when the call is cancelled before the deadline` and
  `stops the call when its context is cancelled before the deadline`
  (`internal/desktop/ai_service_test.go:841-857`, `ai_service_test.go:1221-1236`) cancel a call of
  `llm.NewUnresponsive()` inside `synctest.Test` and read `context canceled`. A Go test can only reach the
  context; nothing yet shows that the adapters end the HTTP request.
- **The adapters.** `cmd/emod-desktop/main.go:182` gives `NewAIService` the function `provider.Connect`
  (`internal/llm/provider/provider.go:12-37`), which builds the `openai` or the `anthropic` adapter. The
  `openai` adapter builds its request with `http.NewRequestWithContext` (`internal/llm/openai/adapter.go:149`);
  the `anthropic` adapter passes the context to the SDK (`internal/llm/anthropic/adapter.go:117`).
  `internal/llm/provider/provider_test.go:29-56` serves both through an `httptest` gateway.
- **The Wails binding (v3.0.0-beta.9, read from the module cache).** The generated binding of a method
  whose first parameter is `context.Context` leaves the context out (`tasks/learnings.md:1917-1922`).
  `Call` in `internal/runtime/desktop/@wailsio/runtime/src/calls.ts` answers a `CancellablePromise`; its
  cancel sends `CancelCall` with the id of the call. `cancellable.ts` gives the promise `cancel` and
  `cancelOn(signal)`; a cancel rejects the promise with a `CancelError` at once, and a promise that `then`
  derives forwards a cancel to its parent. On the Go side,
  `pkg/application/messageprocessor_call.go:19-37` cancels the context of the running call, which
  `messageprocessor_call.go:60` made for that call. The page never gets the answer of a cancelled call.
- **The chat.** `AIChat.mount(container, store, edit, setUndoAvailable)`
  (`internal/frontend/desktop/ai-chat.js:143-410`) mounts into the AI panel itself: its container is the
  `aside` of the panel. `send` (`ai-chat.js:276-301`) sets `calling`, numbers the call, shows the line that
  says that the model works through `showCallState` (`ai-chat.js:319-333`), calls `edit(request)`, and in its
  `finally` sets `calling` to false whatever call is the latest. Try Again and Run again on the current text
  call `send` through `sendAgain` (`ai-chat.js:374-376`). `showAttempt` drops the reports of any call but the
  latest (`ai-chat.js:385-398`). The instruction field takes Cmd-Enter and Ctrl-Enter (`ai-chat.js:180-185`).
- **The panel.** `AIPanel.mount(store, service)` gives the chat an `edit` that asks `service.status()` first
  and then `service.edit(request)`, and adds the tokens of the answer (`internal/frontend/desktop/ai-panel.js:85-130`).
- **The settings dialog.** `addCheckButton` (`internal/frontend/desktop/ai-settings.js:213-267`) keeps
  `checking`, shows the line `Checking the settings with one small request…`, and calls
  `service.checkSettings(values)`. `close` (`ai-settings.js:198-208`) is the one path that removes the
  dialog: Close, Escape (`ai-settings.js:178-183`), an accepted Save (`ai-settings.js:283`) and a second
  `openDialog` (`ai-settings.js:138-143`) all reach it. The module imports neither the Wails runtime nor the
  bindings (`internal/frontend/tests/ai-settings.test.js`, group `imports`).
- **The platform.** `aiPanelService` (`internal/frontend/desktop/platform.desktop.js:565-575`) and
  `checkSettings` (`platform.desktop.js:610-618`) call `AIService.Edit` and `AIService.CheckSettings`.
  `answerOf` (`platform.desktop.js:604-608`) turns a rejected call into `{ error }`.
- **Keys of the page.** `ui.js` listens for keydown on `document`, and its Escape hides the detail panel and
  clears the highlights (`internal/frontend/static/ui.js:1235-1250`). The settings dialog takes keys at
  `document` in the capture phase (`tasks/learnings.md:1868-1873`).
- **The stubs.** `internal/frontend/tests/bindings-stub.js:104-142` answers `CheckSettings` and `Edit` with a
  plain promise of the string in `answers`, which has no cancel. `heldEdit` (`internal/frontend/tests/ai-chat.test.js:41-52`)
  and `waitingService` (`internal/frontend/tests/ai-settings.test.js:97-117`) hold a call open.
- **The guards.** `TestBindingNames` (`internal/desktop/binding_names_test.go:22-37`) reads the services that
  `main.go` registers and the methods that `platform.desktop.js` calls, and its helpers read every non-test
  file of the package (`binding_names_test.go:39-56`, `binding_names_test.go:141-170`).
  `TestServiceWireKeys` reads names such as `proposal`, `change`, `report`, `status` and `usage` in the desktop
  modules as fields of a service answer (`tasks/learnings.md:2175-2180`). `TestAIGuide`
  (`internal/desktop/ai_guide_test.go:13-60`) pairs each label that the guide quotes with the file that
  writes it.
- **Builds.** `cmd/emod-desktop` compiles only after `task build:desktop` assembles its frontend; a check in
  the built app needs `task build:wasm` first. No file is added to `internal/frontend/desktop`, so the copy
  steps of `build:desktop` do not change.
- **Lessons in `tasks/learnings.md` that apply:** "A Wails v3 bound method whose first parameter is
  context.Context gets the context of the call" (`tasks/learnings.md:1917-1922`); "testing/synctest pins a
  deadline and a cancel of a model call" (`tasks/learnings.md:1924-1929`); "An overlay over the viewer must
  stop keys at the document" (`tasks/learnings.md:1868-1873`); "A change to what ai-chat.js reads off the
  store or an answer also changes ai-panel.test.js and platform.desktop.test.js" (`tasks/learnings.md:2119-2124`);
  "vitest reports an unhandled rejection as Errors with every test passed" (`tasks/learnings.md:2112-2117`);
  "A parity guard is vacuous until the far side of the boundary calls it" (`tasks/learnings.md:911-916`);
  "A guard that parses Go source reads the whole package" (`tasks/learnings.md:1498-1503`); the probe lessons
  for a check in the built app (`tasks/learnings.md:1910-1915`, `tasks/learnings.md:1952-1957`,
  `tasks/learnings.md:2099-2104`, `tasks/learnings.md:2182-2187`).

## Tasks

### Task 1: Pin that a cancelled model call ends its request at the provider

**Behavior:** For each provider that `provider.Connect` builds, `anthropic` and `openai`, a cancel of the
context of `Generate` while the provider holds the request ends that request at the provider: the server sees
the context of its request end, and `Generate` answers an error that is `context.Canceled`. The adapter
sends the request once and does not send it again after the cancel. This is the last link of a Cancel in
the app: the page cancels the binding call, Wails cancels the context, and the adapter ends the request.

**Acceptance Criteria:**
- [ ] For `anthropic` and for `openai`, a gateway that holds the request until its context ends sees that
  context end after the test cancels the context of `Generate`, and `Generate` answers an error for which
  `errors.Is` with `context.Canceled` is true.
- [ ] For each provider, the gateway counts exactly one request.
- [ ] The leaves wait on the arrival of the request at the gateway and on the end of its context, never on a
  clock and never on a sleep.

**Affected Files/Modules:**
- `internal/llm/provider/provider_test.go` — a gateway that holds a request, and a leaf for a cancel of each
  provider in `TestConnect`

**Patterns to Follow:**
- `internal/llm/provider/provider_test.go:29-56`
- `internal/llm/provider/provider_test.go:95-120`
- `internal/llm/openai/adapter.go:149`
- `internal/llm/anthropic/adapter.go:117`
- `internal/desktop/ai_service_test.go:841-857`

**Testable:** Yes — through `provider.Connect` and `llm.Model.Generate`, against an `httptest` server. The
request goes over a real loopback connection, so the leaves do not run in `testing/synctest`; they wait on
channels that the gateway closes.

**Certainty:** high — the gateway of `provider_test.go:29-56` serves both adapters, and both adapters already
pass the context to their HTTP request (`openai/adapter.go:149`, `anthropic/adapter.go:117`); the leaves only
read the outcome back.

**Blast radius:** low — tests only; no code of the app changes.

**Verification:** `go test -tags unit ./internal/llm/provider/...`

**Depends on:** None

### Task 2: Stop the call that runs in the AI panel with Cancel or Escape

**Behavior:** Each call of the chat goes through one path that owns the call that runs. The path gives the
call function a new `AbortSignal` as its second argument, after the request, and shows Cancel while the call
runs. Cancel, or Escape with the focus inside the AI panel, aborts that signal, and the chat shows at once a
line that says that the call stopped and that the model did not change, in the place of the line that says
that the model works. Send is then on again. The path ends only the call that runs: the answer, the failure
or the rejection of a stopped call or of an older call shows nothing and changes no state of a newer call.
A report of an attempt of a stopped call shows nothing; the attempt lines that showed before the Cancel stay
until the next Send. A call that a button of the chat starts moves the focus to Cancel; when the call ends, a
focus that Cancel held goes to the instruction field. An Escape that stops a call reaches no other handler of
the page; an Escape while no call runs does what it does today.

**Acceptance Criteria:**
- [ ] While a call runs, the chat shows Cancel; before the first Send and after the answer of a call, it shows
  no Cancel.
- [ ] Cancel aborts the signal that the call function got for that call, and the chat then shows the line
  that the call stopped and the model did not change, no line that says that the model works, and no
  proposal.
- [ ] The signal of a call that ends with its answer is not aborted.
- [ ] Escape with the focus in the instruction field while a call runs stops the call as Cancel does, and a
  keydown listener on `document` does not hear that Escape. Escape while no call runs aborts nothing, and the
  listener on `document` hears it.
- [ ] After a click of Send, the focus is on Cancel, and Escape then stops the call. After Cmd-Enter, the
  focus stays in the instruction field. After the answer of a call started by a click of Send, the focus is
  in the instruction field.
- [ ] Right after Cancel, Send is on, and Send sends a new request while the stopped call has not answered.
  When the stopped call then answers with a proposal, with an error, or with a rejection, the chat shows
  nothing of it, emits no `ai:apply`, and the new call still shows Cancel with Send off.
- [ ] A report of an attempt of the stopped call that arrives after the Cancel shows nothing, and the attempt
  lines that showed before the Cancel stay until the next Send.
- [ ] Cancel stops a call that Try Again starts and a call that Run again on the current text starts.
- [ ] After a Cancel, the source panel holds the text that it held before the Send, no `ai:apply` was
  emitted, and the last answer that the chat told about Undo is the one that it told before the Send.
- [ ] `TestServiceWireKeys` passes: no new name in `ai-chat.js` reads as a field of a service answer.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the one path of a call: its signal, Cancel, Escape in the
  container, the line of a stopped call, and the end of only the call that runs
- `internal/frontend/tests/ai-chat.test.js` — a group for Cancel, with a held edit that records the signal
  of each call

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:276-301`
- `internal/frontend/desktop/ai-chat.js:319-333`
- `internal/frontend/desktop/ai-chat.js:374-398`
- `internal/frontend/desktop/ai-chat.js:180-186`
- `internal/frontend/desktop/ai-settings.js:178-183`
- `internal/frontend/static/ui.js:1235-1250`
- `internal/frontend/tests/ai-chat.test.js:41-52`
- `internal/frontend/tests/ai-chat.test.js:360-416`
- `internal/frontend/tests/ai-chat.test.js:497-515`
- `tasks/learnings.md:2112-2117`
- `tasks/learnings.md:2175-2180`

**Testable:** Yes

**Certainty:** medium — the chat's running call (`ai-chat.js:276-301`) and its drop of reports of other calls
(`ai-chat.js:385-398`) are the precedent, but no part of the chat ends a call before its answer, and today
the `finally` of any call turns Send on, also for a call that a newer call replaced.

**Blast radius:** low — a wrong rule shows a stopped call's proposal or leaves Send off; the chat writes no
text at a Cancel, and a shown proposal still needs Accept.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 3: Stop the Check of the settings dialog with Cancel or a close of the dialog

**Behavior:** The dialog gives `service.checkSettings` a new `AbortSignal` as its second argument, after the
values, and shows Cancel while the check runs. Cancel aborts that signal: the dialog says at once that the
check stopped, in the place of the line that says that the check runs, and Check sends a new request at once.
The answer or the error of a stopped check shows nothing, also when it arrives after a newer check started.
Each close of the dialog aborts the signal of the check that runs: Close, Escape, an accepted Save and an
open of the dialog that replaces it.

**Acceptance Criteria:**
- [ ] While a check runs, the dialog shows Cancel; before the first Check and after the answer of a check, it
  shows no Cancel.
- [ ] Cancel aborts the signal that `checkSettings` got, and the dialog says that the check stopped and shows
  no line that says that the check runs.
- [ ] Right after Cancel, Check sends a new request. When the stopped check then answers, or fails, the
  dialog shows nothing of it, and the newer check shows its own answer.
- [ ] Close, Escape, an accepted Save and a second open of the dialog each abort the signal of the check that
  runs. A refused Save does not.
- [ ] Cancel sends no save, and the fields keep their values.
- [ ] The dialog still imports neither the Wails runtime nor the generated bindings.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-settings.js` — the signal of a check, Cancel, and the abort at a close
- `internal/frontend/tests/ai-settings.test.js` — leaves in the group `check`; `waitingService` records the
  signal of each check

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:213-267`
- `internal/frontend/desktop/ai-settings.js:196-210`
- `internal/frontend/desktop/ai-settings.js:269-297`
- `internal/frontend/tests/ai-settings.test.js:97-117`
- `internal/frontend/tests/ai-settings.test.js:825-920`
- `internal/frontend/tests/ai-settings.test.js:665-707`

**Testable:** Yes

**Certainty:** medium — the check of the dialog (`ai-settings.js:213-267`) already ignores a second Check and
a result for changed fields, and `close` is one path for every close (`ai-settings.js:196-210`), but nothing in
the dialog ends a check before its answer.

**Blast radius:** low — a wrong rule leaves Check off or shows the answer of a stopped check; Check writes no
setting and no file.

**Verification:** `task test:viewer`

**Depends on:** None

### Task 4: Cancel the AIService binding call of each call that the page stops

**Behavior:** In `platform.desktop.js`, one function ties a binding call to an `AbortSignal`: when the signal
aborts, it cancels the call, through the `CancellablePromise` that the Wails binding answers. The `edit` of
`aiPanelService` and `checkSettings` take the signal as their second argument and call `AIService.Edit` and
`AIService.CheckSettings` through it; the JSON that each binding gets does not change. `AIPanel.mount` gives
the chat an `edit` that passes the signal on to `service.edit`, and that sends no request when the signal
aborted while the panel asked for the Status. A guard reads, for each service that `main.go` registers, the
methods whose first parameter is `context.Context`, and requires `platform.desktop.js` to call each of them
only through that function. In the built app, a Cancel then ends the request at the provider.

**Acceptance Criteria:**
- [ ] In the desktop platform, with `AIService.Edit` held, a Cancel in the mounted panel cancels that binding
  call once; the answer released after it shows nothing in the panel and adds no tokens to the session.
- [ ] A Cancel while the panel waits on `AIService.Status` sends no `AIService.Edit`, and the panel keeps the
  statement about the host for the next call.
- [ ] A Send after a Cancel sends a new `AIService.Edit` while the cancelled call is still held, and its
  answer shows.
- [ ] With `AIService.CheckSettings` held, a Cancel in the settings dialog cancels that binding call once,
  and so does a close of the dialog.
- [ ] The request that `AIService.Edit` and `AIService.CheckSettings` get holds the same keys as before: the
  signal is not in the JSON.
- [ ] A call that ends with its answer is not cancelled.
- [ ] `TestCancellableCalls` finds `CheckSettings` and `Edit` among the methods that take `context.Context`
  first, reading every non-test file of `internal/desktop`, and fails with the name of the method when
  `platform.desktop.js` calls either of them other than through the function that cancels it on an abort.
- [ ] `TestBindingNames` and `TestServiceWireKeys` pass.
- [ ] In the built app, with a stand-in OpenAI chat server on port 11434 that holds each request and logs when
  the client closes one, and a model opened through `file:open-recent-requested`: a Send and then Cancel show
  the line that the call stopped, the source panel keeps its text, and the server logs the request closed by
  the client; Escape in the instruction field does the same for the next call; a Send right after a Cancel
  reaches the server and its answer shows as a proposal; in the settings dialog, Check and then Cancel show
  that the check stopped and the server logs the request closed, and so does Check and then Escape.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — the function that cancels a binding call on an abort;
  `edit` of `aiPanelService` and `checkSettings` take the signal
- `internal/frontend/desktop/ai-panel.js` — the `edit` that the chat gets passes the signal on, and sends
  nothing after an abort during the Status
- `internal/frontend/tests/platform.desktop.test.js` — leaves in "a Send in the AI panel" and in the group
  `check` of "the shell asking for the AI settings"
- `internal/frontend/tests/ai-panel.test.js` — `recordingService` records the signal of each edit, and leaves
  in "the status before a call" and "tokens of the session"
- `internal/frontend/tests/bindings-stub.js` — `Edit` and `CheckSettings` answer a stand-in of the Wails
  `CancellablePromise`: a promise in `answers` holds the call, and each cancel goes into `calls`
- `internal/desktop/cancellable_calls_test.go` (new) — `TestCancellableCalls`

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:565-575`
- `internal/frontend/desktop/platform.desktop.js:598-618`
- `internal/frontend/desktop/ai-panel.js:85-119`
- `internal/frontend/tests/bindings-stub.js:38-59`
- `internal/frontend/tests/bindings-stub.js:104-142`
- `internal/frontend/tests/platform.desktop.test.js:1583-1772`
- `internal/frontend/tests/platform.desktop.test.js:2196-2240`
- `internal/frontend/tests/ai-panel.test.js:53-72`
- `internal/frontend/tests/ai-panel.test.js:509-573`
- `internal/desktop/binding_names_test.go:22-56`
- `internal/desktop/binding_names_test.go:141-170`
- `tasks/learnings.md:911-916`
- `tasks/learnings.md:1498-1503`
- `tasks/learnings.md:1917-1922`
- `tasks/learnings.md:2119-2124`
- `tasks/learnings.md:1910-1915`
- `tasks/learnings.md:1952-1957`
- `tasks/learnings.md:2099-2104`

**Testable:** Yes — the platform and the panel through vitest with the stubs; the guard through
`go test`; the cancel of the real Wails binding and the end of the request only in the built app.

**Certainty:** medium — `aiPanelService` and `checkSettings` (`platform.desktop.js:565-618`) are the calls to
change, and `TestBindingNames` reads both sides of the binding (`binding_names_test.go:22-56`), but no page
code cancels a binding call yet, and the cancel path of the Wails v3 beta binding is read from its source and
not yet seen in the built app.

**Blast radius:** low — a wrong wiring leaves a request running at the provider or breaks the request of
`Edit` or `CheckSettings`; it writes no text, no setting and no key.

**Verification:** `task test:viewer`, `go test -tags unit ./internal/desktop/...`, and the check in the built
app after `task build:wasm` and `task build:desktop`

**Depends on:** Task 2, Task 3

### Task 5: Describe Cancel in the AI guide

**Behavior:** The section "Change the model with an instruction" of `site/content/docs/ai.md` says that
while a call runs the panel shows **Cancel**, that Cancel or Escape in the panel stops the call and its
request to the provider, that the panel then says that the call stopped and nothing in the model changes,
that Send works again at once, and that the tokens of a stopped call do not count in the tokens of the
session. The section "Set up AI in the desktop app" says that Cancel stops a Check that runs, and that a
close of the dialog stops it too.

**Acceptance Criteria:**
- [ ] `TestAIGuide` fails when the guide or `ai-chat.js` stops quoting Cancel, or the line that says that the
  call stopped.
- [ ] `TestAIGuide` fails when the guide or `ai-settings.js` stops quoting the line that says that the check
  stopped.
- [ ] `TestAIGuide` fails when the guide stops saying that Escape in the panel stops the call.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — Cancel in "Change the model with an instruction" and in "Set up AI in the
  desktop app"
- `internal/desktop/ai_guide_test.go` — the labels of Cancel and of a stopped call and check

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:13-60`
- `site/content/docs/ai.md:213-227`
- `site/content/docs/ai.md:284-338`
- `tasks/learnings.md:1131-1136`

**Testable:** Yes — `TestAIGuide` checks the labels and the sentence on Escape, and leaves the rest of the
prose free.

**Certainty:** high — `TestAIGuide` (`ai_guide_test.go:13-60`) already pairs each label of the guide with the
file that writes it, and the sections of Check and of the change by instruction are in place.

**Blast radius:** low — documentation.

**Verification:** `go test -tags unit -run TestAIGuide ./internal/desktop/`

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the Go link first (Task 1), which pins that the adapters end the request when the context ends and
  changes no code; then the two places where a person stops a call, each against a fake service (Task 2, the
  chat; Task 3, the settings dialog); then the platform and the panel, which pass each abort on to the
  binding call (Task 4) — the first task where a Cancel reaches Go, so the guard of the cancellable calls and
  the check in the built app land there; the guide last (Task 5).
- Criteria: criterion 1 in Tasks 1, 2 and 4; criterion 2 in Task 2, with the built-app check of Task 4;
  criterion 3 in Tasks 2, 3 and 4 (the calls of the chat, Check, and the guard over each method that takes
  `context.Context` first); criterion 4 in Tasks 2, 3 and 4. No criterion is deferred.
- No task has certainty low: the Go side already takes and honours the context, and the Wails cancel path is
  read from the source of v3.0.0-beta.9. The variations are a call that the page ends before its answer, and a
  binding call that the page cancels; the built app confirms the second.
