# The settings dialog keeps the API key of its endpoint in the key store

## Contents
1. Task 1: Save and clear the API key of a provider and a host in the key store
2. Task 2: Save the typed API key through `AIService.SaveSettings`, and check with it through `AIService.CheckSettings`
3. Task 3: Answer and clear the key of the provider and the host of the dialog through `AIService`
4. Task 4: Give the settings dialog an API key field that follows the provider and the host of its fields
5. Task 5: Clear the API key of the provider and the host from the settings dialog
6. Task 6: Describe the API key field of the settings dialog in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-002: Keep the API key in the OS credential store**. The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`, "Key storage" (the credentials file when the OS
credential store fails, one key for each provider and host, Clear) and "The settings dialog and the
header".

This change gives the settings dialog an API key field for the `anthropic` and `openai` providers. Save
puts the typed key in the key store under the provider and the host of the endpoint of the dialog: the OS
credential store, or the credentials file `~/.config/emod/credentials.json` with mode `0600` when the OS
credential store fails. Clear removes the key of the provider and the host from both. Below the field,
the dialog names the source of the key for the provider and the host in its fields, and asks for a key
when no source gives one for that host. The page sends a typed key to the service, and no answer gives a
key back.

The criteria of the story that this change satisfies:

- The settings dialog has an API key field for the `anthropic` and `openai` providers. Save puts the key
  in the OS credential store: the Keychain on macOS, the Credential Manager on Windows, and the Secret
  Service on Linux. `~/.config/emod/config` never holds the key.
- When the OS credential store fails, for example on a Linux machine with no Secret Service, Save writes
  the key to `~/.config/emod/credentials.json` with mode `0600`, and the dialog names that file. When the
  store works again, the next Save removes the copy from the file.
- Clear removes the key of the provider and the host from the OS credential store and from the file.
- The dialog clause of the criterion on hosts: after a change of the endpoint to another host, the dialog
  asks for a key for the new host.
- The dialog clause of the criterion on sources: the dialog names the source of the key, never shows the
  key, and the page never gets a key from the service.
- The write clause of the criterion on `EMOD_AI_KEY_STORE=file`: Save and Clear change only the file, and
  never open the OS credential store.

The rules that this change decides, where the story does not settle them:

- An accepted Save closes the dialog, as it does today. The dialog names the credentials file in the
  source of the key, which it shows at each open, so after a Save that wrote the file it names the file at
  the next open.
- "The next Save removes the copy from the file" applies to each Save while the OS credential store
  works, also with no typed key: Save moves the key that the credentials file holds for the provider and
  the host into the OS credential store.
- An empty API key field keeps the key that the key store holds. A variable that gives the key wins over
  the field, as it does for the other settings: the field is read-only and names the variable, and Save
  saves no typed key.
- Save refuses a typed key for an endpoint with no host, because the key store has no name for it.
- A typed key loses the spaces and line breaks around it, which a paste often adds.
- Check sends the typed key when no variable gives one, so that the user can check a key before Save.

## Boundaries

**Out of scope:**
- The order of the sources of the API key and the rule of one key for each provider and host. The
  configuration holds both, and this change calls it.
- A copy of a key from one host to another. For a new host, the user types the key again.
- The AI panel, its header, the platform function `mountAiPanel`, the AI menu items other than
  Settings…, and the rule that hides them with no AI configured.
- `cmd/emod-desktop/main.go`: this change adds no parameter to `desktop.NewAIService`.
- `internal/frontend/static/`: the web viewer and the viewer of `emod diagram --serve` get no key field,
  no AI markup and no AI style.
- A setting of `EMOD_AI_KEY_STORE` in the dialog or in the config file.

**Deferred:**
- A note in the dialog right after a Save that wrote the credentials file.
- A Save and a Clear against the real OS credential store of each platform are a manual step for the
  user. The tests replace the OS credential store with `keyring.MockInit` and
  `keyring.MockInitWithError`.

## Codebase Context

- `config.KeyStore` in `internal/llm/config/keystore.go` reads a key of a provider and a host from the OS
  credential store under the service `emod` and the name `<provider>/<host>`, then from the credentials
  file, a JSON object from each name to its key. It answers the source `the OS credential store` or the
  path of the file, and reads only the file with `EMOD_AI_KEY_STORE=file`. `config.NewKeyStore` and
  `config.CredentialsPath` make the store of the home directory. `config.ResolveSettings` takes the key
  store as the third source of the key, and `AIService` opens it at each call. The host of an empty
  endpoint is `api.anthropic.com` for `anthropic` and `api.openai.com` for `openai`.
- `internal/llm/config/write.go`: `replaceFile` (lines 71-95) writes a file whole through a working file
  and a rename, with mode `0600`, and `resolveLinks` (lines 52-69) writes the file at the end of a link.
  `write_unix_test.go:18-60` tests the mode under several umasks.
- `go-keyring`'s OS credential store is a package variable: `keyring.MockInit` gives an empty store in
  memory, and `keyring.MockInitWithError` a store that fails each call. `internal/desktop/main_test.go`
  calls `keyring.MockInit` for the package; a leaf that needs a fresh or a failing store calls one of
  them itself.
- `internal/desktop/ai_service.go`: `SaveSettings` (lines 58-77) checks the settings with
  `ResolveSettings`, writes the config file and answers `Settings()`. `settingsIn` (lines 150-165)
  decodes the request with `DisallowUnknownFields` into the tagged type `settings` and takes the value of
  each setting that a variable gives from the variable. `CheckSettings` (lines 106-148) connects with the
  settings of the request. `NewAIService` wraps the connection, so each model hides `cfg.APIKey` in its
  text and its errors. The answer types (`setting`, `settings`, `status`, `check`) are unexported and
  tagged.
- `internal/frontend/desktop/ai-settings.js` exports `AISettings = { openDialog }`. `openDialog(settings,
  status, service)` builds the fields from the `FIELDS` table and `fieldRow` (lines 355-372);
  `addAPIKeySource` (lines 319-340) shows `from <source>` below the fields from `status.api_key_sources`.
  `addCheckButton` (lines 204-258) counts the edits of the fields so that a late answer does not show over
  newer values; `addSaveButton` (lines 260-288) closes the dialog on an accepted Save. `valuesOf` sends
  each control as `{ value }` under its key. The module imports neither the Wails runtime nor the
  bindings.
- `internal/frontend/desktop/platform.desktop.js` (lines 556-588) opens the dialog on
  `ai:settings-requested` with the answers of `Settings` and `Status`, and gives it `saveSettings` and
  `checkSettings`, which unwrap the error envelope. `internal/frontend/tests/bindings-stub.js`
  (lines 101-118) stubs `AIService`.
- `internal/desktop/binding_names_test.go`: `TestBindingNames` requires that each `AIService` method that
  `platform.desktop.js` calls is exported by Go. `TestServiceWireKeys` (lines 170-227) pairs the `FIELDS`
  table and the reads of `settings` in `ai-settings.js` with the keys of the `settings` answer, so a key
  field kept out of the `Settings` answer stays out of that table.
- `internal/frontend/tests/ai-settings.test.js` (source of the key at lines 292-340, save at 446-540) and
  `internal/frontend/tests/platform.desktop.test.js` (lines 1439-1650) test the dialog through the stub.
- The JS check needs `mise exec -- task build:wasm` once in a fresh worktree, then
  `mise exec -- task test:viewer`.
- Lessons in `tasks/learnings.md` that apply: "An accepted Save closes the AI settings dialog, so a
  criterion about what the dialog shows after a save holds only at the next open"; "Plan a desktop
  service's tagged wire types in design.yaml, and a JS module under functions"; "An overlay over the
  viewer must stop keys at the document in the capture phase and keep the focus"; "A Go symbol consumed
  only by generated JS bindings reads as dead code"; "A failure after the working file exists is reachable
  two ways: a darwin ACL on the rename, RLIMIT_FSIZE on the write"; "Audit refuters run in a copy with no
  internal/frontend/node_modules and no internal/frontend/generated"; "A probe module reports what it saw
  in the built app by writing JSON through FileService.Write".

## Tasks

### Task 1: Save and clear the API key of a provider and a host in the key store

**Behavior:** `KeyStore.Save` puts a key under the name of a provider and a host in the OS credential
store, and removes the copy of that name from the credentials file. When the OS credential store fails,
it writes the key to the credentials file instead. It answers the source of the key that it saved.
`KeyStore.Clear` removes the key of the name from the OS credential store and from the credentials file.
With `EMOD_AI_KEY_STORE=file`, both change only the credentials file. The credentials file has mode
`0600` after each write.

**Acceptance Criteria:**
- [x] Save puts the key in the OS credential store, answers `the OS credential store`, and `Key` then
  answers it; the credentials file holds no copy of that name.
- [x] With the OS credential store failing, Save writes the key to the credentials file, answers the path
  of the file, keeps each other name of the file, and the file has mode `0600`.
- [x] A Save while the OS credential store works removes the copy of the same name from the credentials
  file, and keeps each other name.
- [x] Clear removes the key of the name from the OS credential store and from the credentials file, keeps
  each other name and each key of another host or provider, and a name that neither holds is no error.
- [x] With `EMOD_AI_KEY_STORE=file`, Save and Clear change only the credentials file: a key in the OS
  credential store under the same name stays, and Save puts nothing there.
- [x] A Save or a Clear on a credentials file that does not parse is refused, and the file keeps its
  bytes.
- [x] No error of Save or Clear holds the key.

**Affected Files/Modules:**
- `internal/llm/config/keystore.go` — `KeyStore.Save` and `KeyStore.Clear`
- `internal/llm/config/keystore_test.go` — leaves for Save and Clear

**Patterns to Follow:**
- `internal/llm/config/write.go:71-95`
- `internal/llm/config/write.go:52-69`
- `internal/llm/config/write_unix_test.go:18-60`

**Testable:** Yes

**Certainty:** medium — the write follows `replaceFile` (`internal/llm/config/write.go:71-95`) and its mode
tests, but no write here falls back from one store to another or removes a copy from the other.

**Blast radius:** high — it writes and removes API keys, and a removed key cannot be read back.

**Verification:** `mise exec -- task test:unit`

**Depends on:** None

### Task 2: Save the typed API key through `AIService.SaveSettings`, and check with it through `AIService.CheckSettings`

**Behavior:** The request of `SaveSettings` and of `CheckSettings` carries the five settings and the typed
API key. `SaveSettings` saves a typed key under the provider and the host of the saved settings, and with
no typed key it saves again the key that the credentials file holds for them, which moves it into the OS
credential store when that works. A Save of the default provider with only a typed key configures AI.
`CheckSettings` sends the typed key when no variable gives a key. No answer holds the typed key.

**Acceptance Criteria:**
- [x] A Save with a typed key puts it in the key store under the provider and the host of the saved
  endpoint, and the config file holds no line with the key.
- [x] A Save with every setting empty and only a typed key is accepted, and the configuration then takes
  the key under `anthropic/api.anthropic.com`.
- [x] A Save with no typed key keeps the key that the key store holds; with the key in the credentials
  file and the OS credential store working, the Save moves it into the OS credential store.
- [x] With the OS credential store failing, a Save with a typed key writes it to the credentials file, and
  `Status` then names the path of the file.
- [x] A typed key is saved without the spaces and the line breaks around it.
- [x] When a variable gives the key, a Save saves no typed key.
- [x] A Save with a typed key for an endpoint with no host, and a Save that the configuration refuses, are
  refused, save no key and write no file.
- [x] Check connects with the typed key when no variable gives one, and with the key of the variable
  otherwise.
- [x] No answer of `SaveSettings` or `CheckSettings`, a refusal too, holds the typed key, and a model that
  repeats it shows `[API key]` in its place.
- [x] A request with a key that the service does not read is refused, as it is today.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — the tagged request type with the API key; `SaveSettings` and
  `CheckSettings`
- `internal/desktop/ai_service_test.go` — leaves of `save` and `check` for the typed key

**Patterns to Follow:**
- `internal/desktop/ai_service.go:58-77`
- `internal/desktop/ai_service.go:150-165`
- `internal/desktop/ai_service_test.go:117-200`
- `internal/desktop/ai_service_test.go:432-470`
- `task:1`

**Testable:** Yes

**Certainty:** medium — it extends `SaveSettings` and `settingsIn` (`internal/desktop/ai_service.go:58-77`,
`150-165`), but no value of the request so far goes anywhere but the config file, and none must stay out
of every answer.

**Blast radius:** high — a typed API key crosses from the page into the key store and into a request to
the provider.

**Verification:** `mise exec -- task test:unit` and `mise exec -- task test:race`

**Depends on:** Task 1

### Task 3: Answer and clear the key of the provider and the host of the dialog through `AIService`

**Behavior:** `AIService.APIKeySource(request)` answers the source of the key and the host for the
provider and the endpoint of the request, with the value of a setting that a variable gives taken from the
variable, as the configuration finds them. `AIService.ClearAPIKey(request)` removes the key of the
provider and the host of the request from the key store, and answers the source and the host after the
removal. Neither answer holds a key.

**Acceptance Criteria:**
- [x] `APIKeySource` answers `the OS credential store` and the host for a provider and an endpoint whose
  key the key store holds, the variable for a key that a variable gives, and no source with the host for
  a host whose key no source gives.
- [x] `APIKeySource` for an endpoint at another host than the one whose key the key store holds answers no
  source and the new host.
- [x] `ClearAPIKey` removes the key of the provider and the host of the request from the OS credential
  store and from the credentials file, keeps the key of each other host, and answers the source after the
  removal, which is the variable when a variable gives the key.
- [x] `ClearAPIKey` for a host whose key the key store does not hold answers no error.
- [x] Each answers the error envelope for a request that it cannot read, for a key store that fails, and
  without a home directory.
- [x] No answer of either holds a key.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `APIKeySource`, `ClearAPIKey` and their tagged answer type
- `internal/desktop/ai_service_test.go` — leaves of `api key source` and `clear`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:79-104`
- `internal/desktop/ai_service.go:150-165`
- `internal/desktop/ai_service_test.go:476-560`
- `task:1`
- `task:2`

**Testable:** Yes

**Certainty:** high — both are the key store behind the envelope and the request decode of `Status` and
`settingsIn` (`internal/desktop/ai_service.go:79-104`, `150-165`), with the leaves of
`ai_service_test.go:476-560`.

**Blast radius:** high — `ClearAPIKey` removes an API key, and the answer goes to the page, which must
never get a key.

**Verification:** `mise exec -- task test:unit` and `mise exec -- task test:race`

**Depends on:** Task 1, Task 2

### Task 4: Give the settings dialog an API key field that follows the provider and the host of its fields

**Behavior:** The dialog has an API key field for `anthropic` and `openai`, empty at each open, whose
text never shows on the screen. Save and Check send its value with the other fields. A key that a
variable gives makes the field read-only, with the name of the variable. Below the field, the dialog names
the source of the key for the provider and the endpoint in its fields, from `AIService.APIKeySource`, at
each open and after each change of the provider or the endpoint; when no source gives a key, it asks for
the key of that host. `platform.desktop.js` gives the dialog `apiKeySource` beside `saveSettings` and
`checkSettings`.

**Acceptance Criteria:**
- [x] The field shows for each provider, is empty at each open, and is a password field with no spelling
  check and no autocomplete.
- [x] Save and Check send the typed key with the values of the other fields, and an empty field sends an
  empty key.
- [x] A key that a variable gives makes the field read-only and names the variable, and its value is
  empty.
- [x] At open, the dialog names the source that the service answers for the provider and the endpoint of
  the fields, the path of the credentials file too.
- [x] After a change of the endpoint to a host whose key no source gives, the dialog asks for the key of
  that host by its name; after a change of the provider, it names the source of that provider.
- [x] An answer for values that the fields no longer hold does not show over the answer for the newer
  values.
- [x] A dialog whose source call fails shows the reason in the place of the source.
- [x] `TestBindingNames` passes with `APIKeySource`, and `TestServiceWireKeys` pairs the fields that the
  dialog reads off the answer of `APIKeySource` with the keys that the service writes.
- [x] The module still imports neither the Wails runtime nor the generated bindings.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-settings.js` — the API key field and its source, in the place of the line
  for the source
- `internal/frontend/desktop/platform.desktop.js` — `apiKeySource`, given to the dialog
- `internal/frontend/tests/ai-settings.test.js` — leaves of the API key field and its source
- `internal/frontend/tests/platform.desktop.test.js` — leaves of the call to `APIKeySource`
- `internal/frontend/tests/bindings-stub.js` — `AIService.APIKeySource`
- `internal/desktop/binding_names_test.go` — the wire keys of the answer of `APIKeySource`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:319-340`
- `internal/frontend/desktop/ai-settings.js:355-372`
- `internal/frontend/desktop/ai-settings.js:204-258`
- `internal/frontend/desktop/platform.desktop.js:556-588`
- `internal/frontend/tests/bindings-stub.js:101-118`
- `internal/desktop/binding_names_test.go:170-227`
- `internal/frontend/tests/ai-settings.test.js:292-340`
- `internal/frontend/tests/platform.desktop.test.js:1439-1650`

**Testable:** Yes

**Certainty:** medium — the field and its source follow `fieldRow` and `addAPIKeySource`
(`internal/frontend/desktop/ai-settings.js:319-372`), but no field so far sends a value that the service
never gives back, and no line of the dialog asks the service again at each edit.

**Blast radius:** high — the dialog shows on a shared screen in a workshop, so a key in plain text there
leaks it.

**Verification:** `mise exec -- task test:viewer` and `mise exec -- task test:unit`

**Depends on:** Task 2, Task 3

### Task 5: Clear the API key of the provider and the host from the settings dialog

**Behavior:** A Clear button beside the API key field calls `AIService.ClearAPIKey` with the provider and
the endpoint of the fields, empties the field, and then names the source that the service answers. A
refused Clear shows its error, and the dialog stays open. `platform.desktop.js` gives the dialog
`clearAPIKey`.

**Acceptance Criteria:**
- [x] Clear sends the provider and the endpoint in the fields, also values that are not saved, and saves
  no setting.
- [x] After an accepted Clear, the field is empty and the dialog names the source that the answer gives,
  or asks for the key of the host.
- [x] A refused Clear shows the error, and the fields keep their values.
- [x] A Clear pressed again while a Clear runs sends no second request.
- [x] A dialog with the error of the settings offers no Clear.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-settings.js` — the Clear button
- `internal/frontend/desktop/platform.desktop.js` — `clearAPIKey`, given to the dialog
- `internal/frontend/tests/ai-settings.test.js` — leaves of `clear`
- `internal/frontend/tests/platform.desktop.test.js` — the call to `ClearAPIKey`
- `internal/frontend/tests/bindings-stub.js` — `AIService.ClearAPIKey`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:260-288`
- `internal/frontend/tests/ai-settings.test.js:446-540`
- `task:4`

**Testable:** Yes

**Certainty:** high — the button repeats Save (`internal/frontend/desktop/ai-settings.js:260-288`) and its
tests (`ai-settings.test.js:446-540`), on the field of task 4.

**Blast radius:** high — Clear removes an API key that the store cannot give back, so it must name the
provider and the host of the fields and no other.

**Verification:** `mise exec -- task test:viewer`

**Depends on:** Task 3, Task 4

### Task 6: Describe the API key field of the settings dialog in the AI guide

**Behavior:** "Set up AI in the desktop app" describes the API key field, Save into the OS credential
store of each platform, the credentials file with mode `0600` when that store fails and the move back on
the next Save, Clear, the request for a key of a new host, and the field that a variable makes read-only.
The text that says the dialog has no key field, and that a provider with a key needs a start from a
shell, goes.

**Acceptance Criteria:**
- [x] The section names the API key field, Save, Clear, the OS credential store of each platform, the
  credentials file, and that the dialog never shows a key.
- [x] The section says that a key belongs to one provider and one host, and that the dialog asks for a key
  after a change of the endpoint to another host.
- [x] No text says that the dialog has no field for the API key.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — "Set up AI in the desktop app"

**Patterns to Follow:**
- `site/content/docs/ai.md:156-186`

**Testable:** No

**Certainty:** high — it rewrites the section of `site/content/docs/ai.md:156-186` in its style.

**Blast radius:** low — documentation.

**Verification:** manual read against the dialog of tasks 4 and 5

**Depends on:** Task 4, Task 5

## Summary

- 6 tasks. The key store gets its writes first; the service then saves, checks with, answers and clears
  the key of the dialog; the dialog then gets the field with its source, and Clear on that field; the
  guide comes last.
- Criteria covered: the API key field and Save into the OS credential store, with no key in the config
  file (tasks 1, 2, 4); the credentials file when the OS credential store fails, named by the dialog, and
  the move back on the next Save (tasks 1, 2, 4); Clear (tasks 1, 3, 5); the request of the dialog for a
  key of a new host (tasks 3, 4); the source in the dialog with no key on the page (tasks 2, 3, 4);
  `EMOD_AI_KEY_STORE=file` for Save and Clear (task 1).
- Manual check for the user, not a criterion that a task closes: after `task build` and
  `task build:desktop`, open
  AI ▸ Settings…, type `sk-ant-not-a-key` and Save; `security find-generic-password -s emod -a
  anthropic/api.anthropic.com` then exits 0 (without `-w`, so the key does not print), and
  `./bin/emod ai status` prints `API key: from the OS credential store`. Clear in the dialog, and the same
  `security` command exits 44.
- Tasks 1 to 5 handle API keys and have a high blast radius. No task is of low certainty: the writes
  follow the config file writer, and the dialog follows its own Save and source line.
