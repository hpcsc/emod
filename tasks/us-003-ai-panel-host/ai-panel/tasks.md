# AI ▸ Show AI Panel opens a panel beside the diagram in the desktop app while AI is configured

## Contents
1. Task 1: Show an AI panel beside the diagram that opens only while AI is configured
2. Task 2: Mount the AI panel through the platform seam, in the desktop app only
3. Task 3: Open and close the AI panel from AI ▸ Show AI Panel
4. Task 4: Show the AI menu items only while AI is configured
5. Task 5: Open the AI panel after the Save that turns AI on

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-003: See which host gets the model, in the AI panel**. The
design is in `docs/proposals/ai/03-desktop-ai-panel.md`: "The page side" (the platform function
`mountAiPanel(store)`, `ai-panel.js` in `internal/frontend/desktop/`, the copy step of `build:desktop`,
and the guards `binding_names_test.go` and `event_names_test.go`), "Events and page functions"
(`ai:panel-requested`), "Menus and keys" (the AI menu), and the risk "AI code reaches the web viewer".

This change gives the desktop app an AI panel. AI ▸ Show AI Panel opens the panel beside the diagram and
closes it again. With no AI configured, the app hides the panel and Show AI Panel, so the AI menu holds
only Settings…. A Save in the settings dialog that configures AI shows Show AI Panel and opens the panel,
with no restart. The web viewer and the viewer of `emod diagram --serve` get no AI panel and no AI code.

The criteria of the story that this change satisfies:

- AI ▸ Show AI Panel opens the panel beside the diagram, and closes it again.
- With no AI configured, the app hides the panel and each AI menu item except AI ▸ Settings…. After a
  Save in the settings dialog configures AI, the panel and the menu items show with no restart.
- The static web viewer and the viewer of `emod diagram --serve` show no AI panel and no AI menu, and
  their files hold no AI code.

How this change reads the criteria, where the story does not settle them:

- "AI configured" is what `AIService.Status` answers as `configured`. A config file whose settings the
  configuration refuses is not configured. A configuration with no API key is configured, as `Status`
  answers it today.
- The panel is closed each time the page starts. "The panel shows" after a Save means that the Save that
  turns AI on opens the panel: the status before the Save said that AI is not configured, and the status
  after it says that AI is configured. A Save while AI was already configured leaves the panel open or
  closed as it was.
- The items of the AI menu that need AI configured are each item but Settings…. In this change that is
  Show AI Panel.

## Boundaries

**Out of scope:**
- The header of the panel: the provider, the model, the host of the endpoint, the notice of the tested
  tier, and the statement that the model source goes to that host. The panel shows its title only.
- The chat, the edit flow, Send, the diff and Accept; Undo; Cancel; the ask mode; the Review button; the
  tokens of the session. The AI menu holds Show AI Panel and Settings… only.
- A read of the store by the panel. `mountAiPanel` takes the store, as the platform seam of the design
  says, and the panel reads neither the source panel nor the selection.
- The settings dialog. `internal/frontend/desktop/ai-settings.js` does not change: not its fields, its
  Check or its Save.
- The API key and the source of the key.
- A change to `internal/frontend/static/viewer.html`, or to the style of the web viewer. The markup and
  the style of the panel are in `ai-panel.js`.
- A close button in the panel, a key shortcut for Show AI Panel, and a label of the menu item that
  changes with the state of the panel.

**Deferred:**
- When another program changes the config file while the app runs, the panel follows the change at the
  next Show AI Panel, and the AI menu follows it at the next launch or at the next Save in the dialog.
- A reload of the page closes the panel.

## Codebase Context

- The AI menu exists with Settings… (`cmd/emod-desktop/main.go:64-74`), which emits
  `ai:settings-requested`. `applicationMenu` takes the Open Recent item from `main` as an argument.
- `desktop.AIService` (`internal/desktop/ai_service.go`) has `Settings`, `SaveSettings`, `Status` and
  `CheckSettings`, and `NewAIService(getenv, connect)`. `Status` answers `configured`, `provider`,
  `model`, `host`, `tested_tier` and `api_key_sources`, or the `{"error"}` envelope when the configuration
  refuses the settings. `SaveSettings` writes the config file only when `config.ResolveSettings` accepts
  the settings, and refuses `config.ErrNotConfigured` too, so an accepted Save always leaves AI
  configured.
- A Go service that shows a native menu: `desktop.RecentMenu` (`internal/desktop/recent_files.go:14-24`)
  is the interface, `NewRecentFiles` shows it before it returns (`recent_files.go:49-59`), and
  `recentMenu` (`cmd/emod-desktop/recent_menu.go`) applies a change in place before the app runs and
  through `application.InvokeAsync` after `started` (`recent_menu.go:78-100`, `main.go:155-165`).
- The platform seam: `internal/frontend/static/platform.js` re-exports `platform.browser.js`, and
  `build:desktop` overwrites it with `internal/frontend/desktop/platform.desktop.js`
  (`Taskfile.yml:61-71`). `viewer.test.js` pins the contract and both implementations
  (`viewer.test.js:7273-7307`) and requires that no file of `static/` imports the Wails runtime or the
  bindings (`viewer.test.js:7242-7271`). `viewer.test.js` mocks `../static/platform.js` with a factory
  (`viewer.test.js:50-80`), so each name that `viewer.js` imports must be in the mock.
- `viewer.js` `init` (`internal/frontend/static/viewer.js:147-199`) builds the store and puts the elements
  of the page in it before it wires the modules.
- The layout of the page: `body` is a column of the header bar, `#canvas-container` and the status bar
  `#stats` (`internal/frontend/static/viewer.html:15-62`). The minimap, the bottom dock, the legend and
  the visibility panel are absolute inside `#canvas-container`; `#detail-panel` is fixed at the right of
  the window (`viewer.html:1053-1070`). No element sits beside `#canvas-container` today.
- `internal/frontend/desktop/ai-settings.js` is the desktop module with its own markup and style
  (`STYLE`, one exported object `AISettings`). `build:desktop` copies it beside `platform.js`, and
  `TestFrontendAssembly` (`internal/desktop/frontend_assembly_test.go:16-40`) requires a copy of each
  module that `platform.desktop.js` imports.
- Guards that read both sides: `TestShellEventNames` (`internal/desktop/event_names_test.go`) compares
  the events that `cmd/emod-desktop` emits with the events that `platform.desktop.js` subscribes to;
  `TestServiceWireKeys` (`internal/desktop/binding_names_test.go:170-228`) pairs the keys of the Go
  answers with the fields that the page reads. `TestDesktopIsolation`
  (`internal/desktop/desktop_isolation_test.go:44-49`) requires that `build:web` names no desktop target.
- `emod diagram --serve` serves `frontend.FS`, which embeds `internal/frontend/static/*` and
  `generated/*` only (`internal/frontend/embed.go`, `internal/viewer/serve.go:33-42`).
- Lessons in `tasks/learnings.md` that apply: "A parity guard is vacuous until the far side of the
  boundary calls it"; "application.InvokeAsync panics before app.Run"; "Rebuilding a Wails application
  menu discards the items AppKit injected at launch"; "Smoke-test a native menu with a CGO probe";
  "A probe module reports what it saw in the built app"; "A CGO probe can photograph the page through
  WKWebView's own snapshot"; "A jsdom assertion on text content cannot see that the text is off screen";
  "Logic a breakdown leaves in cmd/emod-desktop is moved into internal/desktop by the audit"; "Packages
  that embed internal/frontend do not build until task build:wasm runs".

## Tasks

### Task 1: Show an AI panel beside the diagram that opens only while AI is configured

**Behavior:** `internal/frontend/desktop/ai-panel.js` exports `AIPanel`. `mount` adds the panel, closed,
with the title AI. A second `mount` adds no second panel. `showStatus` gives the panel the answer of
`AIService.Status`: a status that says AI is not configured, or that holds an error, closes the panel.
`toggle` opens a closed panel when the status that the panel holds says that AI is configured, and
closes an open panel. While the panel is open, it is a column at the right of the window, from the
header bar of the viewer to its status bar. The area of the diagram gets narrower by the width of the
panel, so the panel covers no part of the diagram. The panels that float over the diagram stay in the
area of the diagram, and the detail panel does not cover the AI panel. The markup and the style of the
panel are in the module.

**Acceptance Criteria:**
- [x] `mount` adds one panel, closed. A second `mount` adds no second panel.
- [x] After a status that says AI is configured, `toggle` opens the closed panel, and the next `toggle`
  closes it.
- [x] With no status, with a status that says AI is not configured, and with a status that holds an
  error, `toggle` opens no panel.
- [x] A status that says AI is not configured, or that holds an error, closes an open panel.
- [x] While the panel is open, the panel and `#canvas-container` are in one row, with the panel at the
  right. (The suite checks the structure. Task 3 checks the layout in the built app.)
- [x] The module imports neither the Wails runtime nor the generated bindings, and no file of
  `internal/frontend/static/` changes.
- [x] A guard fails when `ai-panel.js` reads a field of the status that `ai_service.go` does not write.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — new: `AIPanel` with `mount`, `showStatus` and `toggle`, and
  the style of the panel
- `internal/frontend/tests/ai-panel.test.js` — new: tests of the panel
- `internal/desktop/binding_names_test.go` — a subtest of `TestServiceWireKeys` for the fields that
  `ai-panel.js` reads off the status

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:12-127`
- `internal/frontend/desktop/ai-settings.js:129-202`
- `internal/frontend/desktop/ai-settings.js:412-418`
- `internal/frontend/tests/ai-settings.test.js:1-40`
- `internal/desktop/binding_names_test.go:209-217`

**Testable:** Yes

**Certainty:** medium — `ai-settings.js:12-202` is a desktop module with its own markup and style, but no
panel of this viewer sits beside the diagram: each one floats over `#canvas-container`
(`viewer.html:56-62`), and this one makes the area of the diagram narrower.

**Blast radius:** low — the panel reads only whether AI is configured.

**Verification:** `task test:viewer`, and `task test:unit` after `task build:wasm`

**Depends on:** None

### Task 2: Mount the AI panel through the platform seam, in the desktop app only

**Behavior:** The platform contract in `internal/frontend/static/platform.js` gets `mountAiPanel(store)`.
`viewer.js` calls it one time at start, after it puts the elements of the page in the store.
`platform.browser.js` exports a `mountAiPanel` that does nothing. `platform.desktop.js` imports `AIPanel`,
and its `mountAiPanel` mounts the panel, closed. `build:desktop` copies `ai-panel.js` beside
`platform.js`. A guard requires that no file of `internal/frontend/static/` names a module of
`internal/frontend/desktop/` or `AIService`. So the web viewer and the viewer of `emod diagram --serve`
hold no AI code, and show no AI panel.

**Acceptance Criteria:**
- [x] At start, the viewer calls `mountAiPanel` one time, with its store.
- [x] The contract, the browser implementation and the desktop implementation export the same names,
  with `mountAiPanel` among them.
- [x] The browser `mountAiPanel` leaves the page as it was.
- [x] The desktop `mountAiPanel` adds the panel, closed.
- [x] A guard fails when a file of `internal/frontend/static/` names `ai-panel.js`, `ai-settings.js` or
  `AIService`, or imports a module from `internal/frontend/desktop/`. The guard also checks that the
  desktop modules hold these names, so it cannot pass by checking for text that no file holds.
- [x] `TestFrontendAssembly` passes with `ai-panel.js` imported from `platform.desktop.js`.
  `TestDesktopIsolation` passes with no change.
- [x] After `task build:web`, no file of `web/` is `ai-panel.js` or `ai-settings.js`.

**Affected Files/Modules:**
- `internal/frontend/static/platform.js` — `mountAiPanel` in the contract
- `internal/frontend/static/platform.browser.js` — a `mountAiPanel` that does nothing
- `internal/frontend/static/viewer.js` — `init` calls `mountAiPanel` with the store
- `internal/frontend/desktop/platform.desktop.js` — imports `AIPanel`; `mountAiPanel` mounts it
- `Taskfile.yml` — `build:desktop` copies `ai-panel.js` beside `platform.js`
- `internal/frontend/tests/viewer.test.js` — `mountAiPanel` in the platform mock and in the contract, the
  call at start, and the guard of the files of `static/`
- `internal/frontend/tests/platform.browser.test.js` — the browser `mountAiPanel` leaves the page
- `internal/frontend/tests/platform.desktop.test.js` — the desktop `mountAiPanel` adds the panel

**Patterns to Follow:**
- `internal/frontend/tests/viewer.test.js:7242-7307`
- `internal/frontend/static/platform.browser.js:150-154`
- `internal/frontend/tests/platform.browser.test.js:238-248`
- `Taskfile.yml:61-71`
- `internal/desktop/frontend_assembly_test.go:16-40`
- `internal/frontend/static/viewer.js:147-199`

**Testable:** Yes

**Certainty:** high — the seam has taken new host operations before, `viewer.test.js:7273-7307` pins its
three copies, and `frontend_assembly_test.go:16-40` pins the copy of each module that
`platform.desktop.js` imports.

**Blast radius:** low — the change to `static/` is one call and one function that does nothing, and
`viewer.test.js` drives `init`.

**Verification:** `task test:viewer`; `task test:unit` after `task build:wasm`; `task build:web`;
`task build:desktop`

**Depends on:** Task 1

### Task 3: Open and close the AI panel from AI ▸ Show AI Panel

**Behavior:** The AI menu gets Show AI Panel, above Settings…. Show AI Panel emits `ai:panel-requested`.
`platform.desktop.js` subscribes to the event. At each request it asks `AIService.Status`, gives the
answer to the panel, and toggles the panel. With AI configured, Show AI Panel opens the panel beside the
diagram, and closes it again. With AI not configured, a request opens no panel.

**Acceptance Criteria:**
- [x] With a status that says AI is configured, a request opens the closed panel, and the next request
  closes it.
- [x] With a status that says AI is not configured, with an error envelope, and with a call to `Status`
  that fails, a request opens no panel.
- [x] Each request asks `AIService.Status` again.
- [x] `TestShellEventNames` passes with `ai:panel-requested` emitted by `cmd/emod-desktop` and subscribed
  by `platform.desktop.js`. `TestBindingNames` passes.
- [x] In the built app, started with `HOME` set to a scratch folder whose config file names the `openai`
  provider, the endpoint `http://localhost:11434/v1` and the model `llama3.1`: AI ▸ Show AI Panel opens
  the panel at the right of the diagram. The area of the diagram gets narrower, and the panel covers no
  part of it. The minimap and the bottom dock stay in the area of the diagram. The detail panel of a
  selected node does not cover the AI panel. Show AI Panel closes the panel, and the diagram gets the
  full width again.

**Affected Files/Modules:**
- `cmd/emod-desktop/main.go` — Show AI Panel in the AI menu, above Settings…
- `internal/frontend/desktop/platform.desktop.js` — the subscription to `ai:panel-requested`
- `internal/frontend/tests/platform.desktop.test.js` — tests of the request

**Patterns to Follow:**
- `cmd/emod-desktop/main.go:64-74`
- `internal/frontend/desktop/platform.desktop.js:556-568`
- `internal/frontend/tests/platform.desktop.test.js:1439-1470`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1862-1867`

**Testable:** Yes — the request, in the viewer suite. The layout is checked in the built app, because
jsdom has no layout.

**Certainty:** high — Settings… (`main.go:64-74`) reaches the page by event, and `openSettings`
(`platform.desktop.js:556-568`) turns an answer of `AIService` into a value or an error.

**Blast radius:** low — the request reads the status and changes no file.

**Verification:** `task test:viewer`; `task test:unit` after `task build:wasm`; `task build:desktop`; the
check in the built app, with a probe module or a WKWebView snapshot

**Depends on:** Task 2

### Task 4: Show the AI menu items only while AI is configured

**Behavior:** `internal/desktop` declares `AIMenu`, which the shell supplies. Its `Show` shows or hides
the items of the AI menu that need AI configured, which is each item but Settings…. `NewAIService` takes
an `AIMenu`. Before it returns, it shows the menu whether AI is configured, by the rule of `Status`, so a
menu built before the app runs already hides its items. Each method of `AIService` that writes the AI
configuration shows the menu again after an accepted write: `SaveSettings`, and any other method of the
service that writes the settings or removes the API key. A refused write does not show the menu. A nil
menu is shown nothing. In the shell,
`aiMenu` in `cmd/emod-desktop/ai_menu.go` holds Show AI Panel: before the app runs it hides or shows the
item in place, and after the app starts it gives the change to the main thread. `main.go` builds Show
AI Panel before the service, and gives the `aiMenu` to `NewAIService`.

**Acceptance Criteria:**
- [ ] With no AI setting in the environment or the config file, a new service shows the menu that AI is
  not configured.
- [ ] With AI configured, a new service shows the menu that AI is configured.
- [ ] A config file whose settings the configuration refuses shows the menu that AI is not configured.
- [ ] An accepted save that configures AI shows the menu that AI is configured, from the same service.
- [ ] A refused save does not show the menu.
- [ ] A service with a nil menu answers `Settings`, `SaveSettings` and `Status` as before.
- [ ] `task test:race` passes.
- [ ] `task build:desktop` succeeds.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `AIMenu`; `NewAIService` takes it and shows it at construction and
  after an accepted save
- `internal/desktop/ai_service_test.go` — the menu, with a fake `AIMenu`; each call of `NewAIService` gets
  a menu
- `cmd/emod-desktop/ai_menu.go` — new: `aiMenu`
- `cmd/emod-desktop/main.go` — Show AI Panel is built before the service; `NewAIService` gets the
  `aiMenu`; the menu starts at `ApplicationStarted`; `applicationMenu` takes the item

**Patterns to Follow:**
- `internal/desktop/recent_files.go:14-24`
- `internal/desktop/recent_files.go:49-59`
- `cmd/emod-desktop/recent_menu.go:78-100`
- `cmd/emod-desktop/main.go:155-165`
- `internal/desktop/ai_service.go:79-104`
- `internal/desktop/ai_service_test.go:476-530`
- `tasks/learnings.md:1049-1053`

**Testable:** Yes — the service, through a fake `AIMenu`. `cmd/emod-desktop` is in no test target, and
Task 5 checks the menu in the built app.

**Certainty:** high — `NewRecentFiles` shows its `RecentMenu` before it returns
(`recent_files.go:49-59`), and `recentMenu` applies a change in place before the app runs and through
`InvokeAsync` after (`recent_menu.go:78-100`).

**Blast radius:** low — `SaveSettings` writes the config file as before, and the change adds a call to the
menu after an accepted write.

**Verification:** `task test:unit` and `task test:race` after `task build:wasm`; `task build:desktop`

**Depends on:** Task 3

### Task 5: Open the AI panel after the Save that turns AI on

**Behavior:** `platform.desktop.js` asks `AIService.Status` when it mounts the panel and gives the answer
to `AIPanel.showStatus`. After each Save that the service accepts, it asks `AIService.Status` again and
gives the answer to `AIPanel.settingsSaved`. A Save that turns AI on opens the panel: the status that
the panel held before the Save said that AI is not configured, and the status after it says that AI is
configured. After a Save while AI was already configured, the panel stays open or closed as it was. A
refused Save asks for no status. A Show AI Panel request never opens the panel through this rule, so a
request toggles the panel as Task 3 says.

**Acceptance Criteria:**
- [ ] With a status at mount that says AI is not configured, an accepted Save after which the status
  says AI is configured opens the panel.
- [ ] With a status at mount that says AI is configured, an accepted Save leaves a closed panel closed
  and an open panel open.
- [ ] A refused Save, and a Save whose call fails, ask for no status, and the panel stays as it was.
- [ ] A Show AI Panel request whose status says AI is configured, after a status that said it is not,
  opens the closed panel one time, and does not close it again in the same request.
- [ ] In the built app, started with `HOME` set to a scratch folder with no config file and no AI
  variable in the environment: the AI menu holds Settings… alone, and no panel shows. After a Save in
  the settings dialog with the `openai` provider, the endpoint `http://localhost:11434/v1` and the model
  `llama3.1`, the panel opens beside the diagram and the AI menu holds Show AI Panel, with no restart.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — the status at mount and after an accepted Save
- `internal/frontend/desktop/ai-panel.js` — `settingsSaved`: a status that turns AI on opens the panel
- `internal/frontend/tests/platform.desktop.test.js` — tests of the Save
- `internal/frontend/tests/ai-panel.test.js` — tests of the status that turns AI on

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:580-588`
- `internal/frontend/tests/platform.desktop.test.js:1602-1650`
- `task:1`
- `task:3`
- `tasks/learnings.md:1055-1059`

**Testable:** Yes — the Save, in the viewer suite. The native menu is checked in the built app with a
CGO probe, because no suite reaches it.

**Certainty:** high — `saveSettings` (`platform.desktop.js:580-588`) resolves only for an accepted save,
and Task 3 gives the panel the status in the same way.

**Blast radius:** low — the page reads the status after the save, and the save does not change.

**Verification:** `task test:viewer`; `task build:desktop`; the check in the built app, with a probe
module for the panel and a CGO probe for the native menu

**Depends on:** Task 3, Task 4

## Summary

- Five tasks. The panel comes first as a module that the suite drives on its own (Task 1), then the seam
  that puts it in the desktop page and keeps it out of the web viewer (Task 2), then the menu item that
  opens it (Task 3). The rule that hides the menu item is in `AIService` (Task 4), and the Save that turns
  AI on opens the panel last (Task 5), when both the panel and the menu can show it.
- Each task is `low` blast radius. Task 1 is `medium` certainty, because no panel of this viewer sits
  beside the diagram today; the others repeat a pattern of this repository.
- The criteria covered: Show AI Panel opens and closes the panel beside the diagram (Tasks 1 and 3); with
  no AI configured the panel and Show AI Panel are hidden, and a Save that configures AI shows both with
  no restart (Tasks 1, 3, 4 and 5); the web viewers hold no AI code and show no AI panel (Task 2).
