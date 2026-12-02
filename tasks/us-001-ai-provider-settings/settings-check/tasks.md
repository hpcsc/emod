# Check sends the settings of the dialog to the provider with the API key whose source the dialog names

## Contents
1. Task 1: Connect to a provider from a package that the desktop app can import
2. Task 2: Answer the configuration and the source of its API key through `AIService.Status`
3. Task 3: Show the source of the API key below the fields of the dialog
4. Task 4: Send one small request with the settings of the dialog through `AIService.CheckSettings`
5. Task 5: Check the settings from the dialog
6. Task 6: Describe the settings dialog in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-001: Set up the AI provider in the desktop app**. The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`: "The Go side" (the rows `Status()` and
`CheckSettings(ctx, request)`, and the use of `context.Context` for each call to a model) and "The
settings dialog and the header".

This change gives the settings dialog a Check and the source of the API key. Check sends one small
request with the settings in the dialog, also before Save. The dialog shows the result and its tokens,
or the error of the provider. Below the fields, the dialog shows the source of the API key from
`AIService.Status`, for example `ANTHROPIC_API_KEY`, or that no key is set. It never shows the key, and
the page of the app never gets the key.

The criteria of the story that this change satisfies:

- Check sends one small request with the settings in the dialog, also before Save. The dialog shows the
  result and its tokens, or the error of the provider.
- Below the fields, the dialog shows the source of the API key, for example `ANTHROPIC_API_KEY`, or that
  no key is set. It never shows the key, and the page of the app never gets the key.

## Boundaries

**Out of scope:**
- The API key field of the dialog, the OS credential store and `credentials.json`. The API key comes
  only from the environment of the app.
- The AI panel, its header, the platform function `mountAiPanel`, and the rule that hides the panel when
  AI is not configured. The page reads only the source of the key and the error from the answer of
  `AIService.Status`.
- A change to `internal/frontend/static/`. The web viewer and the viewer of `emod diagram --serve` get
  no AI code, no AI markup and no AI style.

**Deferred:**
- The dialog has no Cancel for a Check that runs. When the dialog closes while a Check runs, the request
  runs to its end and its answer goes nowhere.
- Check sends one request. It runs no repair loop, and its answer is not checked as an emod source.
- A Check against a provider that needs the user's paid account is a manual step. The tests reach a
  provider only through `llm.Fake` and through local `httptest` servers.

## Codebase Context

- The settings dialog exists with Save: `internal/frontend/desktop/ai-settings.js`,
  `internal/desktop/ai_service.go` (`Settings`, `SaveSettings`), and the functions of
  `platform.desktop.js` that call them. `config.ReadSettings`, `config.ResolveSettings` and
  `config.RequireAPIKey` give the settings, resolve them with no key required, and require the key.
- `connectModel` (`internal/cli/ai.go:162-187`) builds the adapter of the provider from a
  `config.Config`. It is private to `internal/cli`, and `cmd/emod-desktop` cannot import `internal/cli`
  without the whole CLI in the desktop binary. `internal/cli/app.go` passes it to `RunAI`.
- `RunAI` (`internal/cli/ai.go:61-125`) runs a repair loop of up to three attempts and prints the tokens
  (`printTokens`). Check sends one request. `llm.Model.Generate` answers an `llm.Response` with `Text` and
  `Usage` (`InputTokens`, `OutputTokens`). `llm.Fake` (`internal/llm/fake.go`, `unit` tag) queues
  answers and records each request.
- `internal/cli/ai_test.go:95-200` holds `connectTo`, `usedAnswer`, and the `httptest` gateways
  `apiGateway` (the Messages API) and `chatGateway` (the OpenAI-compatible API).
- `printSettings` (`internal/cli/ai.go:141-156`) names an empty endpoint "the Anthropic API" or "the OpenAI
  API". `outsideTestedTier` is the notice for each provider other than `anthropic`.
- `internal/llm/isolation_test.go` requires that the WASM build and `internal/llm/repair` reach no
  adapter. A new package that imports the adapters is reached by neither.
- Wails v3 binds a method whose first parameter is `context.Context` with the context of the call, and
  the page gets a promise that it can cancel (the proposal, "The Go side"). No method of
  `internal/desktop` takes a context yet. The stub in `bindings-stub.js` takes the request alone.
- `internal/desktop/binding_names_test.go` `TestServiceWireKeys` pairs the keys that a Go struct writes
  with the fields that a page module reads.
- `site/content/docs/ai.md` documents the keys, the config file, the API key and `emod ai status`.
- Lessons in `tasks/learnings.md` that apply: "Moving private code out of internal/cli is not a pure
  move: clerk mutants owes it the tests it never had"; "emod ai runs end to end offline through
  --ai-endpoint pointed at an httptest server"; "Tests that pin the wording or layout of a prompt are
  raised as change detectors"; "A criterion that needs the user's cloud credentials cannot be closed by a
  run"; "emod reports AI usage in tokens, with no price"; "A Go symbol consumed only by generated JS
  bindings reads as dead code".

## Tasks

### Task 1: Connect to a provider from a package that the desktop app can import

**Behavior:** `provider.Connect` in `internal/llm/provider` gives the `llm.Model` of the provider that a
`config.Config` names: the `openai` adapter or the `anthropic` adapter, with the API key, the endpoint,
the model, the cheap model and the effort of the configuration. `emod ai` connects through it, and its
output does not change. `connectModel` leaves `internal/cli`.

**Acceptance Criteria:**
- [x] An `anthropic` configuration gives a model that sends its request to the endpoint of the
  configuration with the key of the configuration, through a local `httptest` server.
- [x] An `openai` configuration gives a model that does the same through a local `httptest` server.
- [x] An error of the constructor of an adapter is answered as the error of `Connect`.
- [x] `internal/cli` holds no code that builds an adapter, and `TestAI` passes with no change to its
  expected values.
- [x] `TestIsolation` of `internal/llm` passes.

**Affected Files/Modules:**
- `internal/llm/provider/provider.go` — new: `Connect`
- `internal/llm/provider/provider_test.go` — new: `TestConnect`
- `internal/cli/ai.go` — `connectModel` goes
- `internal/cli/app.go` — `emod ai` connects through `provider.Connect`

**Patterns to Follow:**
- `internal/cli/ai.go:162-187`
- `internal/cli/ai_test.go:95-200`

**Testable:** Yes

**Certainty:** high — it moves `connectModel` (`internal/cli/ai.go:162-187`) and tests it with the
gateways of `internal/cli/ai_test.go:95-200`.

**Blast radius:** high — the connection takes the API key to the endpoint, and a defect sends a key to
another provider or host.

**Verification:** `task test:unit` and `task test:integration`

**Depends on:** None

### Task 2: Answer the configuration and the source of its API key through `AIService.Status`

**Behavior:** `AIService.Status` reads the config file and the environment at each call and answers
whether AI is configured. When it is, it answers the provider, the model, the host of the endpoint,
whether emod tests its AI features on that provider, and the source of the API key, or that no key is
set. A configuration with no API key is configured, with no key source. When the configuration refuses
the settings, it answers the message of the configuration. It never answers the key, and it makes no
call to a model.

**Acceptance Criteria:**
- [x] With no AI setting, the answer says that AI is not configured.
- [x] With `EMOD_AI_API_KEY` set, the source is `EMOD_AI_API_KEY`; with only the key variable of the
  provider set, the source is that variable; with no key, the answer says that no key is set.
- [x] An empty endpoint answers the API of the provider, and an endpoint URL answers its host.
- [x] A refused configuration answers its message.
- [x] With a key set in the environment, the answer holds no part of the key.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `Status`
- `internal/desktop/ai_service_test.go` — the status

**Patterns to Follow:**
- `internal/cli/ai.go:128-156`
- `internal/llm/config/config.go:97-106`

**Testable:** Yes

**Certainty:** high — `RunAIStatus` and `printSettings` (`internal/cli/ai.go:128-156`) report the same
configuration and the source of its key.

**Blast radius:** high — the answer goes to the page, which must never get the API key.

**Verification:** `task test:unit` and `task test:race`

**Depends on:** None

### Task 3: Show the source of the API key below the fields of the dialog

**Behavior:** Below the fields, the dialog shows the source of the API key from `AIService.Status`, for
example `ANTHROPIC_API_KEY`, or that no key is set. When the configuration refuses the settings, it shows
the message of the configuration there. The dialog asks `AIService.Status` at each open and after each
save. A guard requires each field that the page reads off the status answer to be a key that
`ai_service.go` writes.

**Acceptance Criteria:**
- [x] The dialog shows the source of the key, or that no key is set, below the fields.
- [x] A refused configuration shows its message in that place.
- [x] After a save, the dialog shows the source that `AIService.Status` answers then.
- [x] A guard fails when the page reads a field of the status answer that `ai_service.go` does not
  write.
- [x] `TestBindingNames` passes with `Status` called from `platform.desktop.js`.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — the function that calls `AIService.Status`
- `internal/frontend/desktop/ai-settings.js` — the line of the key source
- `internal/frontend/tests/ai-settings.test.js` — tests of the line
- `internal/frontend/tests/bindings-stub.js` — a stub of `AIService.Status`
- `internal/desktop/binding_names_test.go` — the wire keys of the status answer

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:124-138`
- `internal/desktop/binding_names_test.go:162-215`

**Testable:** Yes

**Certainty:** high — `saveFile` (`platform.desktop.js:124-138`) turns an answer into a value or an
error, and `TestServiceWireKeys` (`binding_names_test.go:162-215`) is the guard of the keys.

**Blast radius:** low — the page shows the source, and `AIService.Status` holds no key to show.

**Verification:** `task test:viewer` and `task test:unit`

**Depends on:** Task 2

### Task 4: Send one small request with the settings of the dialog through `AIService.CheckSettings`

**Behavior:** `AIService.CheckSettings` takes the context of the call and the values of the dialog as
JSON. A setting that a variable gives keeps the value of the variable. The service resolves the
settings with `config.ResolveSettings`, requires a key with `config.RequireAPIKey`, connects through the
connection that it was built with, and sends one small request in the context of the call. It answers
the text of the answer with its input tokens and its output tokens, or the message of the
configuration, or the error of the provider. It writes no file. `desktop.NewAIService` takes the
connection, and `cmd/emod-desktop/main.go` gives it `provider.Connect`.

**Acceptance Criteria:**
- [x] A check sends exactly one request to the model, and answers its text, its input tokens and its
  output tokens.
- [x] The request uses the values of the dialog, also when the config file holds other values, and the
  file keeps its bytes.
- [x] A setting that a variable gives takes the value of the variable, whatever the request holds.
- [x] A refused configuration, and `anthropic` settings with no key, answer the message of the
  configuration and send no request.
- [x] An error of the connection or of the model answers the envelope with that error.
- [x] A context that is cancelled before the call answers an error and sends no request.
- [x] No answer of the check holds a part of the API key.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `CheckSettings`; `NewAIService` takes the connection
- `internal/desktop/ai_service_test.go` — the check, with `llm.Fake`
- `cmd/emod-desktop/main.go` — `NewAIService` gets `provider.Connect`

**Patterns to Follow:**
- `internal/cli/ai.go:61-125`
- `internal/cli/ai_test.go:95-106`
- `internal/llm/fake.go:1-44`

**Testable:** Yes

**Certainty:** medium — `RunAI` (`internal/cli/ai.go:61-125`) connects and calls a model, and its test
uses `llm.Fake` (`ai_test.go:95-106`), but this is the first bound method that takes a context, which
Wails cancels through the promise of the page.

**Blast radius:** high — it sends the API key of the environment to the endpoint in the dialog, which can
differ from the saved endpoint.

**Verification:** `task test:unit`, `task test:race` and `task build:desktop`

**Depends on:** Task 1

### Task 5: Check the settings from the dialog

**Behavior:** The dialog has Check. Check sends the values of the fields through a function of
`platform.desktop.js` that calls `AIService.CheckSettings`, also before Save. The dialog shows the text
of the answer and its tokens, or the error. Check changes no field and writes no file. A Check pressed
again while one runs sends no second request. A guard requires each field that the page reads off the
check answer to be a key that `ai_service.go` writes.

**Acceptance Criteria:**
- [ ] Check sends the values of the fields to `AIService.CheckSettings`, also when the dialog holds
  values that are not saved.
- [ ] The dialog shows the text of the answer with its input tokens and its output tokens.
- [ ] The dialog shows the error of an answer that holds one.
- [ ] Check leaves the fields as they are.
- [ ] A Check pressed again while one runs sends no second request.
- [ ] A guard fails when the page reads a field of the check answer that `ai_service.go` does not
  write.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — the function that calls `AIService.CheckSettings`
- `internal/frontend/desktop/ai-settings.js` — the Check button and its result
- `internal/frontend/tests/ai-settings.test.js` — tests of Check
- `internal/frontend/tests/bindings-stub.js` — a stub of `AIService.CheckSettings`
- `internal/desktop/binding_names_test.go` — the wire keys of the check answer

**Patterns to Follow:**
- `task:3`
- `internal/desktop/binding_names_test.go:162-215`

**Testable:** Yes

**Certainty:** high — the line of the key source (`task:3`) reads an answer of `AIService` into the
dialog the same way.

**Blast radius:** low — the decision of what to send, and where, is in `AIService.CheckSettings`.

**Verification:** `task test:viewer`, `task test:unit` and `task build:desktop`. In the built app,
started with `HOME` set to a scratch folder: with the `openai` provider, the endpoint of a local Ollama
server and one of its models, Check shows the answer and its tokens; with a model that the server does
not have, Check shows the error of the server. A Check against the Anthropic API needs the user's key
and is a manual step for the user.

**Depends on:** Task 3, Task 4

### Task 6: Describe the settings dialog in the AI guide

**Behavior:** `site/content/docs/ai.md` tells how to set up AI in the desktop app: AI ▸ Settings… opens
the dialog; a setting that an environment variable gives is read-only; Check sends one small request
with the values of the dialog; Save writes `~/.config/emod/config` with mode `0600` and keeps the other
lines and the comments; the dialog shows the source of the API key and never the key. It also tells that
the API key comes only from the environment, which an app started from the Finder or the Dock does not
have, so a local server through the `openai` provider is the setup that needs no key.

**Acceptance Criteria:**
- [ ] The AI guide names AI ▸ Settings…, Check, Save, the config file and its mode `0600`.
- [ ] The AI guide says that the dialog shows the source of the API key and never the key.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — a section on the desktop app

**Patterns to Follow:**
- `site/content/docs/ai.md:78-158`

**Testable:** No — prose. No criterion of the story depends on it.

**Certainty:** high — the sections of `site/content/docs/ai.md:78-158` describe the same keys and the
same file.

**Blast radius:** low — documentation.

**Verification:** Read the page. The text follows the style of the other sections of the page.

**Depends on:** Task 5

## Summary

- Six tasks. The connection to a provider leaves the CLI first (Task 1), because the desktop app cannot
  import it from there. The status and the line of the key source come next (Tasks 2 and 3), and need
  no model call. The check comes after them, in Go (Task 4) and in the dialog (Task 5). The guide
  describes the finished dialog last (Task 6).
- Tasks 1, 2 and 4 have a high blast radius: each handles the API key, or the answer that the page
  gets.
- The criteria covered: Check with its result, its tokens and the error of the provider (Tasks 1, 4 and
  5); the source of the API key, never the key, and no key on the page (Tasks 2, 3 and 4). Task 6
  documents the dialog, and no criterion of the story asks for it.
