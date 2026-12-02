# Save writes the settings of the dialog to the config file

## Contents
1. Task 1: Write the AI settings into the config file and keep every other line
2. Task 2: Replace the config file whole, owner-only, at the file that a link names
3. Task 3: Check the settings as the configuration does, with no API key required
4. Task 4: Save the settings through `AIService.SaveSettings`
5. Task 5: Save the settings from the dialog

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-001: Set up the AI provider in the desktop app**. The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`: "The Go side" (the rows `Settings()` and
`SaveSettings(request)`) and "The settings dialog and the header".

This change gives the settings dialog a Save. Save writes the settings of the dialog to
`~/.config/emod/config` with mode `0600`. It keeps each line of the file that the dialog does not show,
and each comment. It leaves the line of a setting that an environment variable gives as it is. When the
configuration refuses the settings, the dialog shows the error and the file keeps its bytes. After Save,
`emod ai status` reports the same settings, and the next AI call of the app uses them with no restart.

The criteria of the story that this change satisfies:

- A setting that an environment variable gives shows as read-only, with the name of the variable. The
  variable wins over the file, so Save does not change what the app uses for that setting. (The second
  sentence of the criterion.)
- Save writes the settings to `~/.config/emod/config` with mode `0600`. It keeps each line of the file
  that the dialog does not show, the comments too. After Save, `emod ai status` reports the same
  settings, and the next AI call of the app uses them with no restart.
- When the configuration refuses the settings, for example an unknown provider or the `openai` provider
  with no model, the dialog shows the error, and Save does not write the file.

## Boundaries

**Out of scope:**
- The API key field of the dialog, the OS credential store and `credentials.json`. Save writes no API
  key, and the config file never holds one.
- The AI panel, its header, the platform function `mountAiPanel`, and the rule that hides the panel when
  AI is not configured.
- A change to `internal/frontend/static/`. The web viewer and the viewer of `emod diagram --serve` get
  no AI code, no AI markup and no AI style.

**Deferred:**
- Save sends no request to a provider. Nothing in the dialog checks the settings against a provider.
- The dialog does not show the source of the API key.

## Codebase Context

- The settings dialog exists: `internal/frontend/desktop/ai-settings.js` shows the five settings, and a
  field whose setting a variable gives is read-only. `internal/desktop/ai_service.go` answers
  `AIService.Settings` from `config.ReadSettings`. `platform.desktop.js` opens the dialog on
  `ai:settings-requested`.
- `config.readFile` (`internal/llm/config/config.go:166-202`) defines the format of the config file. Each
  line is `KEY=VALUE`. A line that starts with `#` is a comment, and a blank line is skipped. A line
  without `=` is refused. The spaces around the key and the value are removed, and one pair of the same
  quotes around the value is removed. A `#` after a value is part of the value. The last line of a key
  wins. A value with a line break, with spaces around it, or with a pair of quotes around it therefore
  does not read back as the same value.
- `Resolve` (`config.go:59-139`) checks in this order: the API key in the file, no AI setting at all, the
  provider, the source of the key, the key for `anthropic`, the effort, and the model for `openai`. A
  check of the dialog's settings that does not require the key must still make each of the other checks.
- **Save does not require an API key.** An app that starts from the Finder or the Dock has no key in its
  environment, and the dialog has no key field. A Save that required a key would refuse every
  `anthropic` Save from such an app. Save checks the settings as the configuration resolves them, with
  that one requirement removed. `Resolve` keeps the requirement, so each AI call still needs a key.
- `FileService.Write` (`internal/desktop/file_service.go:95-215`) replaces a file through a working file
  beside it that it renames over the target. It follows a symbolic link to the file that the link names,
  and it removes a file that it created when the write fails. It carries the mode of the file it
  replaces. The config file takes `0600` at each write instead. `~/.config/emod/config` can be a link
  into a repository of dotfiles, and a rename over the link replaces the link with a regular file.
- `internal/desktop/file_service_unix_test.go` holds the umask leaf behind `unit && !windows`.
  `syscall.Umask` does not exist on Windows, and the default umask `022` hides a literal mode.
- On Linux, `~/.config/emod` is also the folder of `recent-files.json`. On macOS it can be missing. Save
  creates the folder when it is missing.
- `emod ai status` prints the result of `Resolve` (`internal/cli/ai.go:128-156`), so a `Resolve` of the
  saved file with the same environment is what `emod ai status` reports.
- Lessons in `tasks/learnings.md` that apply: "A mode assertion cannot discriminate under the umask it was
  written on"; "A cleanup or ordering guard that asserts the request, not the landing, cannot fail";
  "A darwin deny-delete ACL is the only reachable failure after a working file exists"; "A resolves
  assertion must await the promise the code produced, not the helper's tail".

## Tasks

### Task 1: Write the AI settings into the config file and keep every other line

**Behavior:** `config.WriteSettings` writes `config.Settings` to the config file at a path. Each of the
five keys whose setting no variable gives gets the line of its value: in its place when the file has a
line for the key, and after the last line when it has none. An empty value leaves no line for its key.
A setting that a variable gives keeps its line as it is. Each other line, comment and blank line keeps
its text and its order. A value that does not read back as the same value is refused, and the file
keeps its bytes. A missing file is created. After a write, `config.ReadSettings` with no variables reads
back the values that were written.

**Acceptance Criteria:**
- [x] A file with comments, blank lines and keys that the dialog does not show keeps each of them, in
  their order, after a write.
- [x] A key that the file holds gets its value in place; a key that the file does not hold gets a line
  after the last line.
- [x] An empty value leaves no line for its key, and a file with two lines for one key reads back the
  written value.
- [x] A setting that a variable gives keeps its line, byte for byte.
- [x] A value with a line break, with spaces around it, or with a pair of quotes around it is refused,
  and the file keeps its bytes.
- [x] A missing file is created with the values.

**Affected Files/Modules:**
- `internal/llm/config/write.go` — new: `WriteSettings`
- `internal/llm/config/write_test.go` — new: an umbrella for the write

**Patterns to Follow:**
- `internal/llm/config/config.go:166-202`
- `internal/llm/config/config_test.go:15-70`

**Testable:** Yes

**Certainty:** medium — `readFile` (`config.go:166-202`) defines the format that the write must read
back, but no writer here edits a file and keeps each line that it does not own.

**Blast radius:** high — it rewrites a file that the user owns, and a defect loses their lines or their
comments.

**Verification:** `task test:unit`

**Depends on:** None

### Task 2: Replace the config file whole, owner-only, at the file that a link names

**Behavior:** The write puts the new content in a working file beside the config file and renames it over
the config file, so a write that fails leaves the file as it was. The file has mode `0600` after each
write, also when it had another mode before. A config file that is a symbolic link stays a link, and
the write lands in the file that the link names. A folder that the write creates is owner-only. A file
that the write created is removed again when the write fails.

**Acceptance Criteria:**
- [x] After a write, the file has mode `0600`, also when it had mode `0644` before, and also under the
  umask `077` and the umask `000`.
- [x] A config file that is a symbolic link is a link after the write, and the file that it names holds
  the new content.
- [x] A write that fails leaves the bytes of the file as they were, and leaves no working file beside
  it.
- [x] A missing folder is created owner-only.

**Affected Files/Modules:**
- `internal/llm/config/write.go` — the replace, the mode and the link
- `internal/llm/config/write_test.go` — the link and the failed write
- `internal/llm/config/write_unix_test.go` — new: the mode under a umask, behind `unit && !windows`

**Patterns to Follow:**
- `internal/desktop/file_service.go:115-215`
- `internal/desktop/file_service_unix_test.go:1-40`

**Testable:** Yes

**Certainty:** high — `FileService` replaces a file through a renamed working file and follows a link
(`file_service.go:115-215`), and its umask leaf (`file_service_unix_test.go:1-40`) is the test of a
mode.

**Blast radius:** high — a write that replaces the link, or that leaves the file part-written, damages a
file that the user owns.

**Verification:** `task test:unit`, on macOS and on Linux

**Depends on:** Task 1

### Task 3: Check the settings as the configuration does, with no API key required

**Behavior:** `config.ResolveSettings` gives the `config.Config` that the values of `config.Settings`
resolve to, as the settings give them. It refuses an unknown provider, an unknown
effort and the `openai` provider with no model, with the messages of `Resolve`. With no setting and no
`EMOD_AI_API_KEY`, it answers `ErrNotConfigured`, as `Resolve` does. It takes the API key and its source
from the environment, as `Resolve` does, but it does not require a key. `config.RequireAPIKey` is the
requirement of a key for a resolved `Config`, with the message of `Resolve`. `Resolve` is
`ResolveSettings` of the settings that the flags, the environment and the file give, followed by
`RequireAPIKey`. `Resolve` keeps each answer it gives today but one: settings that it refuses and that
also lack the API key of `anthropic` get the refusal of the settings, not the requirement of the key.
Each key goes only to the provider that `Resolve` sends it to today.

**Acceptance Criteria:**
- [x] An unknown provider, an unknown effort and the `openai` provider with no model are refused with
  the messages of `Resolve`.
- [x] `anthropic` settings with no API key in the environment resolve, with no key and no source of a
  key.
- [x] `RequireAPIKey` refuses a resolved `anthropic` configuration with no key with the message of
  `Resolve`, and accepts an `openai` configuration with no key.
- [x] No setting and no `EMOD_AI_API_KEY` answer `ErrNotConfigured`.
- [x] The defaults of each provider are those of `Resolve`.
- [x] Each subtest of `TestResolve` passes with no change to its expected values.

**Affected Files/Modules:**
- `internal/llm/config/config.go` — `ResolveSettings` and `RequireAPIKey`; `Resolve` uses both
- `internal/llm/config/config_test.go` — an umbrella for `ResolveSettings`

**Patterns to Follow:**
- `internal/llm/config/config.go:57-139`
- `internal/llm/config/config_test.go:177-260`

**Testable:** Yes

**Certainty:** high — it takes the checks of `Resolve` (`config.go:57-139`) apart along the line between
the five settings and the API key, and `TestResolve` pins each answer that must not move.

**Blast radius:** high — `Resolve` picks which API key goes to which provider, and a defect sends a key
to the wrong provider.

**Verification:** `task test:unit` and `task test:integration`

**Depends on:** None

### Task 4: Save the settings through `AIService.SaveSettings`

**Behavior:** `AIService.SaveSettings` takes the values of the dialog as JSON. A setting that a variable
gives keeps the value of the variable, whatever the request holds: `config.Settings.WithVariables`
gives each setting the value of its variable. The service checks the result with
`config.ResolveSettings`, and writes the config file with `config.WriteSettings` only when the check
passes. When the configuration refuses the settings, it answers the `{"error": "..."}` envelope with the
message of the configuration, and the file keeps its bytes. After a save, `Resolve` with the same
environment gives the settings of the dialog, and the next `Settings` call answers them.

**Acceptance Criteria:**
- [x] After a save, `config.Resolve` of the file with the same environment gives the provider, the
  endpoint, the model, the cheap model and the effort of the request.
- [x] After a save, `AIService.Settings` answers the saved values with no new service.
- [x] A request for a setting that a variable gives does not change the line of that setting in the
  file.
- [x] An unknown provider, an unknown effort and the `openai` provider with no model answer the error of
  the configuration, and the file keeps its bytes.
- [x] A save with no API key in the environment writes the file.
- [x] A request that is not valid JSON answers the envelope, and the file keeps its bytes.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `SaveSettings`
- `internal/desktop/ai_service_test.go` — the save

**Patterns to Follow:**
- `internal/desktop/file_service.go:95-113`
- `task:1`
- `task:3`

**Testable:** Yes

**Certainty:** high — `FileService.Write` (`file_service.go:95-113`) takes a request and answers a
document or the envelope, and the check and the write exist from `task:1` and `task:3`.

**Blast radius:** high — it decides when a file that the user owns is rewritten.

**Verification:** `task test:unit` and `task test:race`

**Depends on:** Task 2, Task 3

### Task 5: Save the settings from the dialog

**Behavior:** The dialog has Save. Save sends the values of the fields through a function of
`platform.desktop.js` that calls `AIService.SaveSettings`. When the file is written, the dialog closes.
When the configuration refuses the settings, the dialog shows the error and stays open with the values
that the user typed.

**Acceptance Criteria:**
- [ ] Save sends the values of the fields of the dialog to `AIService.SaveSettings`.
- [ ] A save that writes the file closes the dialog.
- [ ] A refused save shows the error of the configuration in the dialog, and the fields keep the values
  that the user typed.
- [ ] A Save pressed again while one save runs sends no second request.
- [ ] `TestBindingNames` passes with `SaveSettings` called from `platform.desktop.js`.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — the function that calls `AIService.SaveSettings`
- `internal/frontend/desktop/ai-settings.js` — the Save button, the error and the close
- `internal/frontend/tests/ai-settings.test.js` — tests of Save
- `internal/frontend/tests/bindings-stub.js` — a stub of `AIService.SaveSettings`

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:124-138`
- `internal/frontend/tests/bindings-stub.js:20-25`

**Testable:** Yes

**Certainty:** high — `saveFile` (`platform.desktop.js:124-138`) sends a request to a service and turns
the envelope into an error.

**Blast radius:** low — the decision of what to write is in `AIService.SaveSettings`.

**Verification:** `task test:viewer`, `task test:unit` and `task build:desktop`. In the built app, started
with `HOME` set to a scratch folder so that the check never writes the real config file: Save writes
`$HOME/.config/emod/config` with mode `0600` (`stat`), a comment line in the file stays, and
`HOME=<the same folder> emod ai status` reports the saved settings.

**Depends on:** Task 4

## Summary

- Five tasks. The write of the file comes first, in two steps: what the file holds (Task 1), then how it
  lands on disk (Task 2). The check of the settings without the key requirement is independent of the
  write (Task 3). The service joins the two (Task 4), and the dialog calls the service (Task 5).
- Tasks 1, 2, 3 and 4 have a high blast radius: they rewrite a file that the user owns, or they change
  the code that picks which API key goes to which provider.
- The criteria covered: Save writes the file with mode `0600` and keeps the other lines and the comments
  (Tasks 1, 2, 4 and 5); `emod ai status` and the next call see the saved settings (Task 4); the
  refusal of the configuration (Tasks 3, 4 and 5); a variable wins over Save (Tasks 1 and 4). Check and
  the source of the API key are not in this change.
