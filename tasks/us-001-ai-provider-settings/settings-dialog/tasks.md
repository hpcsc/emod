# The AI menu opens a dialog that shows the provider settings the app uses

## Contents
1. Task 1: Read each AI setting with the environment variable that gives it
2. Task 2: Answer the AI settings of the app through `AIService.Settings`
3. Task 3: Show the AI settings in a dialog
4. Task 4: Open the settings dialog from AI ▸ Settings…
5. Task 5: Show a setting that an environment variable gives as read-only

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-001: Set up the AI provider in the desktop app**. The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`: "The Go side", "The page side" and "The settings
dialog and the header".

This change gives the desktop app an AI menu with the item Settings…. Settings… opens a dialog with the
provider (`anthropic` or `openai`), the endpoint, the model, the cheap model and the effort. The dialog
opens with the settings that the app uses at that time. It reads them from the environment and from
`~/.config/emod/config`, in the order that `emod ai status` reads them. A setting that an environment
variable gives shows as read-only, with the name of the variable.

The criteria of the story that this change satisfies:

- The menu bar has an AI menu with the item Settings…. Settings… opens a dialog with the provider
  (`anthropic` or `openai`), the endpoint, the model, the cheap model and the effort. The dialog shows a
  field only for the providers that use it.
- The dialog opens with the settings that the app uses at that time, from the same sources and in the
  same order as `emod ai status`.
- A setting that an environment variable gives shows as read-only, with the name of the variable. (The
  first sentence of the criterion.)

## Boundaries

**Out of scope:**
- The API key field of the dialog, the OS credential store and `credentials.json`.
- The AI panel, its header, the platform function `mountAiPanel`, and the rule that hides the panel when
  AI is not configured.
- A change to `internal/frontend/static/`. The web viewer and the viewer of `emod diagram --serve` get
  no AI code, no AI markup and no AI style.

**Deferred:**
- The dialog writes no file. It has no Save, and no value in it reaches `~/.config/emod/config`.
- The dialog sends no request to a provider. It has no Check.
- The dialog does not show the source of the API key. No answer to the page holds a value that comes
  from the API key.

## Codebase Context

- `internal/llm/config/config.go` holds the five keys of this dialog (`EMOD_AI_PROVIDER`,
  `EMOD_AI_ENDPOINT`, `EMOD_AI_MODEL`, `EMOD_AI_MODEL_CHEAP`, `EMOD_AI_EFFORT`), the format of the config
  file (`readFile`, `withoutQuotes`), the order of the sources and the defaults (`Resolve`), and the path
  of the file (`Load`). `Resolve` refuses an `anthropic` configuration with no API key. An app that
  starts from the Finder or the Dock has no key in its environment, so a dialog that read its values
  through `Resolve` cannot open in the usual case.
- `internal/cli/ai.go` `RunAIStatus` and `printSettings` are what `emod ai status` prints.
- Both adapters, `internal/llm/anthropic/adapter.go` and `internal/llm/openai/adapter.go`, read the
  endpoint, the model, the cheap model and the effort. Each of the five settings applies to both
  providers. The rule "a field only for the providers that use it" therefore shows all five fields for
  each provider. A field that only one provider uses follows the same rule.
- `internal/desktop` is what the shell binds to. Each service answers JSON with the `{"error": "..."}`
  envelope (`service.go`, `file_service.go`), imports no GUI framework, and runs under the `unit` tag and
  the race detector (`task test:race`).
- `cmd/emod-desktop/main.go` builds the menu in `applicationMenu` and registers each service.
  `internal/desktop/binding_names_test.go` reads the registered services from `main.go` with a regular
  expression. The expression matches `application.NewService(&desktop.X{})`, or a variable that holds the
  result of `desktop.NewX(...)`. It does not match a constructor call inside `NewService`. The test then
  requires `platform.desktop.js` to call one or more methods of each registered service, and requires
  each service that `platform.desktop.js` imports to be registered.
- `internal/desktop/event_names_test.go` requires the events that `cmd/emod-desktop` emits to be the
  events that `platform.desktop.js` subscribes to. A menu item and its subscription land in one commit.
- The Wails `Menu` (`pkg/application/menu.go` in wails v3.0.0-beta.9) has `AddSubmenu`, which appends
  after the last menu, `FindByRole` and `RemoveMenuItem`. It has no insert at an index. The default menu
  of each platform ends with the Window menu and the Help menu.
- `internal/frontend/desktop/platform.desktop.js` is the only module of the desktop frontend.
  `build:desktop` copies it over `static/platform.js` in `cmd/emod-desktop/frontend/`. A module that it
  imports must be copied beside it, or the window comes up blank. `desktop_isolation_test.go` requires
  `build`, `build:wasm` and `build:web` to name nothing with `desktop` in it.
- `internal/frontend/tests/viewer.test.js` ("the platform seam has one contract") requires the export
  block of `platform.desktop.js` to equal the contract of `static/platform.js`. The dialog therefore
  opens from inside the desktop module and adds no export to the seam.
- The page has no dialog with form fields. The overlays of the page are the notices of
  `static/viewer.html` (`#stale-notice`, `#conflict-notice`). jsdom 25.0.1, which `task test:viewer`
  runs, implements no `showModal`, `show` or `close` on the `<dialog>` element.
- `internal/frontend/tests/bindings-stub.js` and `wails-runtime-stub.js` stand in for the generated
  bindings and the Wails runtime. A test fires a shell event through `runtime.listeners`.
- Lessons in `tasks/learnings.md` that apply: "A parity guard is vacuous until the far side of the
  boundary calls it, so it belongs to that task"; "A Go symbol consumed only by generated JS bindings
  reads as dead code"; "A guard over a copy chain must pin the source, not only the destination"; "Logic a
  breakdown leaves in cmd/emod-desktop is moved into internal/desktop by the audit, so plan it there";
  "Reading Wails' source settles what a call does, not what AppKit does around it"; "Smoke-test a native
  menu with a CGO probe; AppleScript is refused from this harness"; "JS Events.Emit round-trips through Go
  to the page's own listeners, so a probe module can drive shell-emitted events"; "On Linux ~/.config/emod
  is the desktop app's folder, so a CLI config file lives inside it".

## Tasks

### Task 1: Read each AI setting with the environment variable that gives it

**Behavior:** `config.ReadSettings` answers the provider, the endpoint, the model, the cheap model and
the effort as `config.Settings`. Each `config.Setting` holds three things. The first is the value: from
the environment variable when it is set, and from the config file otherwise, in the order of `Resolve`.
The second is the name of the variable when a variable gives the value. The third is the default that
the configuration uses when no source gives a value, for the provider that the settings name.
`ReadSettings` answers also when no API key is set, and also when the configuration refuses a value,
because the dialog must open to correct it. It refuses a config file that holds `EMOD_AI_API_KEY`, as
`Resolve` does. `config.Settings` has no place for the API key. `config.Path` names
`~/.config/emod/config`, and `Load` reads the file at that path.

**Acceptance Criteria:**
- [x] For each of the five settings, a value that an environment variable gives wins over the value of
  the config file, and the setting names that variable.
- [x] A value that only the config file gives names no variable.
- [x] A setting that no source gives has no value, and has the default that `Resolve` uses for the
  provider that the settings name.
- [x] The settings are answered with no API key in the environment, also for the `anthropic` provider.
- [x] The settings are answered when a value is one that `Resolve` refuses, for example an unknown
  effort.
- [x] A config file that holds `EMOD_AI_API_KEY` is refused with the message of `Resolve`, and the
  message does not hold the key.
- [x] `config.Path` and `Load` name the same file.

**Affected Files/Modules:**
- `internal/llm/config/config.go` — `Setting`, `Settings`, `ReadSettings` and `Path`; `Load` reads the
  file at `Path`
- `internal/llm/config/config_test.go` — an umbrella for the settings beside `TestResolve`

**Patterns to Follow:**
- `internal/llm/config/config.go:57-139`
- `internal/llm/config/config.go:141-147`
- `internal/llm/config/config.go:166-202`
- `internal/llm/config/config_test.go:15-70`

**Testable:** Yes

**Certainty:** medium — `Resolve` (`config.go:57-139`) has the order of the sources and the defaults,
but no function here reports the source and the default of each setting, or answers with no API key.

**Blast radius:** low — it reads the environment and the file, and `Settings` has no place for the API
key.

**Verification:** `task test:unit`

**Depends on:** None

### Task 2: Answer the AI settings of the app through `AIService.Settings`

**Behavior:** `desktop.AIService` is built by `desktop.NewAIService` with the path of the config file and
a function that reads the environment. `Settings()` answers the five settings as a JSON document: each
with its value, its variable and its default, as `config.ReadSettings` gives them. Each call reads the
file and the environment again, so a change shows at the next call with no restart. A file that cannot
be read, or that the configuration refuses, answers the `{"error": "..."}` envelope with the reason.

**Acceptance Criteria:**
- [x] The answer holds the five settings with their values, variables and defaults.
- [x] A change to the config file between two calls shows in the second answer.
- [x] With an API key set in the environment, the answer holds no part of the key.
- [x] A config file that holds `EMOD_AI_API_KEY` answers the envelope with the reason.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — new: `AIService`, `NewAIService`, `Settings`
- `internal/desktop/ai_service_test.go` — new: `TestAIService`

**Patterns to Follow:**
- `internal/desktop/file_service.go:13-50`
- `internal/desktop/recent_files.go:41-64`
- `internal/desktop/service.go:1-20`

**Testable:** Yes

**Certainty:** high — `FileService.Read` (`file_service.go:30-50`) answers a document or the envelope,
and `RecentFiles` (`recent_files.go:41-64`) is a service built with a path.

**Blast radius:** low — the answer goes to the page, and a test requires that no part of the API key is
in it.

**Verification:** `task test:unit` and `task test:race`

**Depends on:** Task 1

### Task 3: Show the AI settings in a dialog

**Behavior:** `ai-settings.js` in `internal/frontend/desktop/` shows a dialog over the window, filled from
a settings answer. The dialog holds the provider as a choice of `anthropic` or `openai`, and then the
endpoint, the model, the cheap model and the effort. The effort is a choice of `low`, `medium`, `high`,
`xhigh`, or none for the default. The dialog shows a field only for the providers that use it. When the
user changes the provider in the dialog, the dialog shows the fields of that provider. An empty field
shows the default of its setting as its placeholder. Close and the Escape key remove the dialog. The
module holds its own markup and style. It imports neither the Wails runtime nor the generated bindings,
and takes what it needs from its caller.

**Acceptance Criteria:**
- [x] The dialog shows the five settings of the answer in their fields.
- [x] Which provider uses which field is one rule in the module, and the dialog shows a field only for
  the providers that use it.
- [x] An empty field shows the default of its setting as its placeholder.
- [x] Close and Escape remove the dialog, and the page is as it was before the dialog opened.
- [x] A second open while the dialog shows leaves one dialog on the page.
- [x] The module imports neither `/wails/runtime.js` nor the bindings.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-settings.js` — new: the settings dialog
- `internal/frontend/tests/ai-settings.test.js` — new: tests of the dialog in jsdom

**Patterns to Follow:**
- `internal/frontend/static/viewer.html:221-290`
- `internal/frontend/desktop/platform.desktop.js:1-15`
- `internal/frontend/tests/platform.desktop.test.js:1-80`

**Testable:** Yes

**Certainty:** medium — the notices of `viewer.html:221-290` set the look and the order of an overlay
over the canvas, but no module of the page builds a dialog with form fields, and jsdom 25 has no
`showModal`.

**Blast radius:** low — a dialog that shows values and changes nothing.

**Verification:** `task test:viewer`

**Depends on:** Task 2

### Task 4: Open the settings dialog from AI ▸ Settings…

**Behavior:** The menu bar has an AI menu with the item Settings…, before the Window menu and the Help
menu. Settings… emits `ai:settings-requested`. `platform.desktop.js` subscribes to the event, calls
`AIService.Settings` at each open, and opens the dialog with the answer. An answer with an error opens
the dialog with the error in it. `main.go` registers `AIService`, built with `config.Path` and the
environment of the process. `build:desktop` copies `ai-settings.js` beside `platform.js`. A guard
requires `build:desktop` to copy each module that `platform.desktop.js` imports by a relative path. A
guard requires each field that the dialog reads off the settings answer to be a key that
`ai_service.go` writes.

**Acceptance Criteria:**
- [x] The menu bar has an AI menu with the item Settings…, before the Window menu and the Help menu.
- [x] Settings… opens the dialog with the settings that `AIService.Settings` answers at that time.
- [x] An error answer opens the dialog with the error in it.
- [x] `TestShellEventNames`, `TestBindingNames` and `TestServiceRegistrations` pass with `AIService` and
  `ai:settings-requested` in them.
- [x] A guard fails when `build:desktop` does not copy a module that `platform.desktop.js` imports by a
  relative path. The guard reads the import, the source of the copy and its destination.
- [x] A guard fails when the dialog reads a field of the settings answer that `ai_service.go` does not
  write.
- [x] The export block of `platform.desktop.js` is unchanged, and `TestDesktopIsolation` passes.

**Affected Files/Modules:**
- `cmd/emod-desktop/main.go` — the AI menu with Settings…; the registration of `AIService`
- `internal/frontend/desktop/platform.desktop.js` — the import of `AIService` and of the dialog; the
  subscription to `ai:settings-requested`
- `Taskfile.yml` — `build:desktop` copies `ai-settings.js`
- `internal/frontend/tests/bindings-stub.js` — a stub of `AIService.Settings`
- `internal/frontend/tests/ai-settings.test.js` — the dialog opens from the event
- `internal/desktop/binding_names_test.go` — the wire keys of the settings answer
- `internal/desktop/frontend_assembly_test.go` — new: the copy of each imported module

**Patterns to Follow:**
- `cmd/emod-desktop/main.go:27-62`
- `cmd/emod-desktop/main.go:154-158`
- `internal/frontend/desktop/platform.desktop.js:370-378`
- `internal/frontend/tests/platform.desktop.test.js:46-70`
- `internal/desktop/binding_names_test.go:162-215`
- `internal/desktop/packaging_task_test.go:20-60`
- `internal/desktop/bundle_plist_test.go:400-444`

**Testable:** Yes — the guards and the vitest tests. The position of the menu is checked in the built
app.

**Certainty:** medium — the File items of `main.go:27-62` emit events that `platform.desktop.js`
subscribes to, but no top-level menu is added here, the Wails `Menu` has no insert at an index, and no
desktop module besides `platform.desktop.js` is copied by `build:desktop`.

**Blast radius:** low — a menu item, a subscription and a copy step.

**Verification:** `task test:unit`, `task test:viewer` and `task build:desktop`. In the built app, AI ▸
Settings… opens the dialog with the values of `emod ai status`, and the AI menu stands before Window and
Help. Where nothing can look at the window, use the probe of `tasks/learnings.md` "Smoke-test a native
menu with a CGO probe".

**Depends on:** Task 2, Task 3

### Task 5: Show a setting that an environment variable gives as read-only

**Behavior:** In the dialog, a field whose setting an environment variable gives cannot be changed, and
shows the name of the variable, for example `EMOD_AI_MODEL`. The provider choice follows the same rule.
A field that the config file gives, or that no source gives, can be changed.

**Acceptance Criteria:**
- [ ] A field whose setting a variable gives cannot be changed, and shows the name of that variable.
- [ ] A field that the config file gives, or that no source gives, can be changed and names no variable.
- [ ] The provider choice is read-only when `EMOD_AI_PROVIDER` gives it.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-settings.js` — the read-only field and the name of its variable
- `internal/frontend/tests/ai-settings.test.js` — tests of the rule

**Patterns to Follow:**
- `task:3`
- `task:4`

**Testable:** Yes

**Certainty:** high — the fields of the dialog (`task:3`) and the variable of each setting (`task:1`)
exist, and this sets one property of a field from one value.

**Blast radius:** low — a property of a field on the page.

**Verification:** `task test:viewer` and `task test:unit`

**Depends on:** Task 4

## Summary

- Five tasks. The Go side comes first, so that the dialog is built against a real answer: the settings
  with their sources (Task 1), then the service that answers them (Task 2). The dialog comes next on its
  own (Task 3), then the wiring that makes it reachable from the menu with its guards (Task 4), then the
  read-only rule (Task 5).
- Task 4 holds the menu, the registration, the subscription and the copy step in one commit, because
  the event guard and the binding guards fail when one side lands without the other.
- The criteria covered: the AI menu and the dialog with its fields (Tasks 3 and 4), the settings that
  the app uses at that time (Tasks 1, 2 and 4), and the first sentence of the read-only criterion (Tasks
  1 and 5). The second sentence of that criterion, Save, Check, the configuration's refusal and the
  source of the API key are not in this change.
