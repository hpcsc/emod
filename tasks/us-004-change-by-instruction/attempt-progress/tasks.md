# The AI panel shows each attempt of the repair loop while a call runs

## Contents
1. Task 1: Report each attempt of a proposal as it ends
2. Task 2: Tell an `AIProgressListener` each attempt of an `AIService.Edit` call
3. Task 3: Emit `ai:progress` from the shell and give it to the AI panel
4. Task 4: Show a line for each attempt of the call that the panel waits on
5. Task 5: Describe changing the model with an instruction in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-004: Change the model with an instruction**. The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "The Go side" (the `AIProgressListener` and
`window.EmitEvent("ai:progress", ...)`), "The page side" (the guards), "The edit flow" (step 4: each attempt
sends one `ai:progress` event), "Interface" (the event `ai:progress`), "Worked Example" (the lines of the
attempts) and the risk "A long call blocks the workshop". The report of an attempt is
`repair.WithProgress` in `docs/proposals/ai/completed/00-llm-foundation.md`, "The repair loop".

This change shows the repair loop at work. Each attempt of a call ends with a report: its number, the bound,
and the diagnostics that its source adds to the text before the change. `AIService.Edit` gives each report
to a listener that the shell supplies, with the number that the page gave the call; the shell emits it to
the page as `ai:progress`, and the panel shows one line for each attempt of the call that it waits on, as the
worked example shows: `attempt 1 of 4: adds 2 findings`, then `attempt 2 of 4: passes the check`. The AI
guide then describes the whole change by instruction.

The criterion of the story that this change satisfies:

- The panel shows the progress of each attempt of the repair loop. (Send, the focus and the tokens of the
  session are outside this change.)

How this change reads the criterion, where the story does not settle it:

- An attempt line names the number of the attempt, the bound, and the number of new findings with each of
  them, or that the attempt passes the check. A model call that fails reports no attempt, as the loop does
  today.
- The page gives each call a number, and each report carries it. The panel shows only the reports of the
  call that it waits on, so a report that arrives after another call starts shows nothing.
- The lines of a call stay above its proposal until the next call starts.

## Boundaries

**Out of scope:**
- Cancel and Escape for a call that runs.
- The tokens of each attempt in its line: the header counts the tokens of each call.
- A report of the Check of the settings dialog, which makes one model call and no repair loop.
- A change of `emod ai` and of what it prints for each attempt.
- The web viewer: the event and its listener live in the desktop shell and the desktop platform module.

**Deferred:**
- None.

## Codebase Context

- `repair.WithProgress` (`internal/llm/repair/repair.go:31-41`) reports each attempt when its check ends:
  `repair.Attempt` (`repair.go:24-29`) holds the number, the bound, the diagnostics and the usage of the
  attempt; with a baseline the diagnostics are the ones that the source adds. `emod ai` words each attempt in
  `printAttempt` (`internal/cli/ai.go:100-113`).
- `edit.Propose(ctx, model, effort, request)` (`internal/ai/edit/edit.go`) runs the repair loop with a
  baseline for an `AIService.Edit` call, and passes no progress today. `AIService.Edit`
  (`internal/desktop/ai_service.go`) reads the request through the tagged struct `editRequest`, refuses an
  unknown key, and writes the answer through `proposal`.
- `NewAIService(getenv, connect, menu)` (`internal/desktop/ai_service.go:36-54`) takes the AI menu as an
  interface that the shell supplies (`ai_service.go:23-28`), and shows nothing to a nil menu. `OpenFileWatch`
  takes its `OpenFileListener` the same way (`internal/desktop/open_file_watch.go:22-45`). Each test of the
  service builds it with `NewAIService` or through the helpers `serviceWithNoModel` and `serviceShowing`
  (`internal/desktop/ai_service_test.go:1045-1058`); `ai_service_unix_test.go` uses `serviceShowing`.
- The shell: `openFileEvents` (`cmd/emod-desktop/open_file_events.go:9-24`) implements `OpenFileListener`
  with `window.EmitEvent`, and `main.go` builds the AI service (`cmd/emod-desktop/main.go:182-183`) and the
  watch (`main.go:185-186`). `cmd/emod-desktop` is in no test target and builds only after
  `task build:desktop`.
- The page: `platform.desktop.js` subscribes to each shell event with `Events.On` and hands its data on
  (`internal/frontend/desktop/platform.desktop.js:288-319`). `TestShellEventNames`
  (`internal/desktop/event_names_test.go:23-33`) requires the names that `cmd/emod-desktop` emits and the
  names that `platform.desktop.js` subscribes to to be the same set. The test stub of the runtime keeps each
  listener in `listeners` (`internal/frontend/tests/wails-runtime-stub.js:27-32`), and
  `platform.desktop.test.js` fires a shell event through it (`internal/frontend/tests/platform.desktop.test.js:1205-1270`).
- The chat (`internal/frontend/desktop/ai-chat.js`) sends one call at a time and shows, for the last
  proposal, the focus, the notes, the list of changes, the diff, the check result with Accept or Try Again,
  Reject, and the state out of date. `TestServiceWireKeys` (`internal/desktop/binding_names_test.go:170-238`)
  pairs the fields that the chat reads off the answers of `AIService.Edit` with the tags of `ai_service.go`.
- The AI guide: `site/content/docs/ai.md` has "The AI panel" (`ai.md:244-260`) and "Data that leaves your
  machine" (`ai.md:262-276`).
- Lessons in `tasks/learnings.md` that apply: "Each AIService method reads the home directory, so every
  internal/desktop leaf that calls one sets HOME"; "A probe module reports what it saw in the built app by
  writing JSON through FileService.Write"; "This machine has no Ollama, so a stand-in OpenAI chat server on
  port 11434 checks the desktop Check"; "emod reports AI usage in tokens, with no price"; "A criterion
  satisfied in prose is unguarded until something reads the prose".

## Tasks

### Task 1: Report each attempt of a proposal as it ends

**Behavior:** `edit.Propose` takes options. With `edit.WithProgress(report)`, it gives `report` each attempt
of its repair loop as the attempt ends: the number, the bound and the diagnostics that the source of the
attempt adds to the text before the change. With no option it reports nothing, as today.

**Acceptance Criteria:**
- [x] A model that answers a source with a new warning, then a source that passes, reports two attempts:
  attempt 1 of 4 with the warning, then attempt 2 of 4 with no diagnostic.
- [x] A source that keeps a finding of the text before the change reports that attempt with no diagnostic.
- [x] A model call that fails reports no attempt for that call.
- [x] With no option, `edit.Propose` answers as before.

**Affected Files/Modules:**
- `internal/ai/edit/edit.go` — `Option` and `WithProgress`
- `internal/ai/edit/edit_test.go` — leaves of the reports

**Patterns to Follow:**
- `internal/llm/repair/repair.go:31-41`
- `internal/llm/repair/repair_test.go:215-255`

**Testable:** Yes

**Certainty:** high — `repair.WithProgress` (`internal/llm/repair/repair.go:31-41`) is the same option one
layer down, and its leaves (`repair_test.go:215-255`) are the shape of the new ones.

**Blast radius:** low — a report of an attempt; the proposal stays as it is.

**Verification:** `task test:unit`

**Depends on:** None

### Task 2: Tell an `AIProgressListener` each attempt of an `AIService.Edit` call

**Behavior:** `NewAIService` takes an `AIProgressListener` after the AI menu; the shell supplies it, and a
nil listener hears nothing. The request of `AIService.Edit` takes `call`, a number that the page gives the
call. For each attempt of the call, the service gives the listener the JSON of the attempt: `call`,
`attempt`, `max_attempts`, and `added`, the diagnostic records of the attempt. The shell passes no listener
yet. No report holds the API key.

**Acceptance Criteria:**
- [ ] A call with the number 7, whose model answers a source with a new warning and then a source that
  passes, gives the listener two reports: attempt 1 of 4 with the warning, and attempt 2 of 4 with no
  diagnostic, each with the call 7.
- [ ] With a nil listener, `AIService.Edit` answers as before.
- [ ] An API key that the model writes into a source that a report names reaches the report as `[API key]`.
- [ ] Each leaf of `TestAIService` and `TestAIMenuImplementation` passes with the new parameter.
- [ ] `task build:desktop` and the production build of `cmd/emod-desktop` succeed.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `AIProgressListener`, the field and the parameter of `NewAIService`,
  `call` in the request of `Edit`, the reports, and the wire type of a report
- `internal/desktop/ai_service_test.go` — leaves of the reports; each `NewAIService` call and helper gets the
  listener
- `cmd/emod-desktop/main.go` — `NewAIService` gets no listener

**Patterns to Follow:**
- `internal/desktop/ai_service.go:23-54`
- `internal/desktop/open_file_watch.go:22-45`
- `internal/desktop/ai_service_test.go:61-69`
- `internal/desktop/ai_service_test.go:1045-1058`
- `tasks/learnings.md:1974-1979`

**Testable:** Yes

**Certainty:** high — `NewAIService` already takes the AI menu as an interface that the shell supplies
(`internal/desktop/ai_service.go:23-54`), as `OpenFileWatch` takes its listener
(`internal/desktop/open_file_watch.go:22-45`).

**Blast radius:** low — the reports carry the diagnostics of sources that the answer already holds, through
the connection that hides the API key.

**Verification:** `task build:wasm`, then `task test:unit` and `task test:race`; `task build:desktop`

**Depends on:** Task 1

### Task 3: Emit `ai:progress` from the shell and give it to the AI panel

**Behavior:** The shell supplies an `AIProgressListener` that emits each report to the window as
`ai:progress`. `platform.desktop.js` subscribes to `ai:progress`, decodes each report and gives it to the AI
panel.

**Acceptance Criteria:**
- [ ] `TestShellEventNames` passes, with `ai:progress` emitted by `cmd/emod-desktop` and subscribed to by
  `platform.desktop.js`.
- [ ] An `ai:progress` event in `platform.desktop.test.js` reaches the panel as the decoded report.
- [ ] `task build:desktop` and the production build of `cmd/emod-desktop` succeed.

**Affected Files/Modules:**
- `cmd/emod-desktop/ai_progress_events.go` — new: the listener that emits `ai:progress`
- `cmd/emod-desktop/main.go` — `NewAIService` gets the listener
- `internal/frontend/desktop/platform.desktop.js` — the subscription to `ai:progress`
- `internal/frontend/tests/platform.desktop.test.js` — a report reaches the panel

**Patterns to Follow:**
- `cmd/emod-desktop/open_file_events.go:9-24`
- `cmd/emod-desktop/main.go:182-186`
- `internal/frontend/desktop/platform.desktop.js:288-319`
- `internal/desktop/event_names_test.go:23-33`
- `internal/frontend/tests/platform.desktop.test.js:1205-1270`

**Testable:** Yes — the subscription in the viewer suite, and the pair of names in `TestShellEventNames`.
The emit of the shell is checked in the built app in Task 4.

**Certainty:** high — `openFileEvents` (`cmd/emod-desktop/open_file_events.go:9-24`) is a listener of the
same shape, and `platform.desktop.js:288-319` subscribes to its events.

**Blast radius:** low — a report on the screen.

**Verification:** `task test:viewer`; `task build:wasm`, then `task test:unit`; `task build:desktop`

**Depends on:** Task 2

### Task 4: Show a line for each attempt of the call that the panel waits on

**Behavior:** While a call runs, the panel shows one line for each report of that call, in order: the
number of the attempt and the bound, then the number of new findings with each finding, or that the attempt
passes the check. The panel gives each call its number and ignores the reports of any other call. The lines
of a call stay above its proposal until the next call starts.

**Acceptance Criteria:**
- [ ] Two reports of the call that the panel waits on show `attempt 1 of 4: adds 1 finding` with the
  finding, then `attempt 2 of 4: passes the check`.
- [ ] A report with another call number shows nothing.
- [ ] The lines stay with the proposal of their call, and the next Send clears them.
- [ ] `TestServiceWireKeys` has a subtest that pairs each field that the chat reads off a report with a key
  that `internal/desktop/ai_service.go` writes, and it passes.
- [ ] In the built app with a stand-in OpenAI chat server on port 11434 that answers a source with a new
  warning and then a source that passes, the two lines show in the open panel, on the screen.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the number of each call and the line of each attempt
- `internal/frontend/tests/ai-chat.test.js` — leaves of the lines
- `internal/desktop/binding_names_test.go` — the subtest of the fields of a report

**Patterns to Follow:**
- `internal/cli/ai.go:100-113`
- `internal/desktop/binding_names_test.go:219-237`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1953-1958`

**Testable:** Yes — the lines in the viewer suite; the path from the shell to the screen in the built app.

**Certainty:** medium — `printAttempt` (`internal/cli/ai.go:100-113`) words each attempt for the CLI; the
variation is lines that belong to a numbered call and arrive while the binding call waits.

**Blast radius:** low — lines on the screen.

**Verification:** `task test:viewer`; `task build:wasm`, then `task test:unit`; `task build:desktop` and the
check in the built app with a probe module

**Depends on:** Task 3

### Task 5: Describe changing the model with an instruction in the AI guide

**Behavior:** `site/content/docs/ai.md` tells how to change the model with an instruction in the AI panel:
type the instruction and send it with Send, Cmd-Enter or Ctrl-Enter; a node selected first is the focus; the
panel shows each attempt, then the notes, the list of changes with the changes outside the focus marked, and
the diff; the check compares the result with the text before the change, and the panel shows "Passes the
check" and Accept, the new findings and "Accept with N new findings", or the errors and Try Again; Accept
puts the text in the source panel as an unsaved edit, and File ▸ Save writes the file, never the AI; Reject
changes nothing; a result is out of date when the source panel text changes, and "Run again on the current
text" sends the instruction again; Send waits while the diagram holds an edit that the source panel does not
hold; the header counts the tokens of the session, and the statement of where the model source goes ends at
the first call. "Data that leaves your machine" says that a change by instruction sends the model source,
its JSON export and the instruction to the host in the header.

**Acceptance Criteria:**
- [ ] The AI guide names Send, Cmd-Enter and Ctrl-Enter, the focus, the attempts, the notes, the list of
  changes, the diff, the three check results, Accept, Reject, out of date and Run again, and Send waiting for
  a diagram edit.
- [ ] The AI guide says that the AI never writes the file, and what a change by instruction sends to the
  host.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — a section on changing the model with an instruction, and a sentence in "Data
  that leaves your machine"

**Patterns to Follow:**
- `site/content/docs/ai.md:244-260`
- `site/content/docs/ai.md:262-276`

**Testable:** No — prose. No criterion of the story depends on it.

**Certainty:** high — "The AI panel" (`site/content/docs/ai.md:244-260`) describes the panel in the same
way.

**Blast radius:** low — documentation.

**Verification:** Read the page. The text follows the style of the other sections of the page.

**Depends on:** Task 4

## Summary

- Five tasks. The proposal reports each attempt first (Task 1), the service gives the reports to a listener
  (Task 2), the shell emits them and the platform hands them to the panel (Task 3), and the panel shows them
  (Task 4). The guide describes the whole change by instruction last (Task 5).
- No task has a high blast radius: the reports carry what the answer already holds, through the connection
  that hides the API key. Tasks 1 to 3 repeat listeners and options that exist; Task 4 is the one variation.
- The criterion covered: the progress of each attempt of the repair loop (Tasks 1 to 4).
