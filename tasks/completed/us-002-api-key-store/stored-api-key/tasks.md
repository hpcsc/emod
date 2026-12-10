# emod takes the API key of the endpoint from the key store after the environment

## Contents
1. Task 1: Read the API key of a provider and a host from the key store
2. Task 2: Take the API key from the key store after the environment in the configuration
3. Task 3: Use and name the key of the key store in `emod ai` and `emod ai status`
4. Task 4: Use and name the key of the key store in `AIService.Status` and `AIService.CheckSettings`
5. Task 5: Describe the key store in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-002: Keep the API key in the OS credential store**. The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`, "Key storage": the OS credential store through
`github.com/zalando/go-keyring`, the credentials file, one key for each provider and host, the order of
the sources, and the tests with `keyring.MockInit` and `keyring.MockInitWithError`. The keys of the
configuration and their sources are in `docs/proposals/ai/completed/00-llm-foundation.md`,
"Configuration".

This change gives emod a third source of the API key, the key store, after `EMOD_AI_API_KEY` and the key
variable of the provider. The key store is the OS credential store (the Keychain on macOS, the Credential
Manager on Windows, the Secret Service on Linux) with the credentials file
`~/.config/emod/credentials.json` beside it. It keeps each key under the provider and the host of the
endpoint, for example `anthropic/api.anthropic.com` or `openai/openrouter.ai`. The configuration in
`internal/llm/config` reads it, so `emod ai`, `emod ai status` and the desktop app take the key in one
order, and the source of the key names where the key came from: `the OS credential store`, or the path of
the credentials file.

The criteria of the story that this change satisfies:

- emod takes the API key from the first source that gives one: `EMOD_AI_API_KEY`, then
  `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` for the provider, then the key store for the provider and the
  host. The CLI, the LSP and the desktop app use this order, so a key in the key store also works in
  `emod ai`.
- The store keeps each key under the provider and the host of the endpoint, for example
  `anthropic/api.anthropic.com` or `openai/openrouter.ai`. A change of the endpoint to another host does
  not send the key of the old host to the new host.
- With `EMOD_AI_KEY_STORE=file`, emod reads the key only in the file, and never opens the OS credential
  store.
- `emod ai status` and the dialog name the source of the key, for example `the OS credential store` or
  `EMOD_AI_API_KEY`. Neither shows the key, and the page of the app never gets the key. The dialog shows
  the source that `AIService.Status` answers.

The rules that this change decides, where the story does not settle them:

- A key in the key store for the provider and the host turns AI on, as `EMOD_AI_API_KEY` does. The user
  gave that key to emod. `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` alone still does not turn AI on, because
  another tool can hold it.
- For an empty endpoint, the key store uses the host of the API of the provider: `api.anthropic.com` for
  `anthropic` and `api.openai.com` for `openai`. The host of an endpoint is its host and its port, in
  lower case. An endpoint with no host has no key in the key store.
- When the OS credential store fails on a read, emod reads the credentials file next, and reports no
  error for the OS credential store.
- `EMOD_AI_KEY_STORE` accepts `file` or no value. emod refuses any other value, and the message names the
  accepted value. emod reads it only from the environment.

## Boundaries

**Out of scope:**
- A write to the key store. Nothing in emod saves or removes a key; a key gets into the key store only
  through the tools of the OS or a credentials file that the user writes.
- The API key field of the settings dialog, Clear, and the request of the dialog for a key of a new host.
  The dialog keeps its line for the source of the key, with the words that it has.
- The LSP makes no AI call. The order of the sources lives in the configuration, which each AI surface
  reads through `config.Load` or `config.ResolveSettings`.
- `Config.Host()`, and the host that `emod ai status` and `AIService.Status` show, stay as they are: an
  empty endpoint shows the API of the provider. Only the key store names `api.anthropic.com` or
  `api.openai.com`.
- `cmd/emod-desktop/main.go`: this change adds no parameter to `desktop.NewAIService`; the service opens
  the key store of the home directory at each call.
- `internal/frontend/`: no file of the page changes.

**Deferred:**
- A command that prints the key, such as `EMOD_AI_API_KEY_COMMAND` (an open question of the proposal).
- A check of the mode of a credentials file that emod reads.
- A read of the real OS credential store on each platform is a manual step for the user. The tests
  replace the OS credential store with `keyring.MockInit` and `keyring.MockInitWithError`, and no test
  opens the keychain of the developer.

## Codebase Context

- `internal/llm/config/config.go` holds the configuration. `apiKeyOf` (lines 276-286) gives the key and
  its source from `EMOD_AI_API_KEY`, then the key variable of the provider (`apiKeyVariables`).
  `ResolveSettings` (lines 152-197) refuses a configuration with no setting and no `EMOD_AI_API_KEY`
  (`ErrNotConfigured`), checks the provider, takes the key, checks the effort, then the model.
  `RequireAPIKey` (lines 199-204) requires a key for `anthropic`. `Resolve` (lines 123-150) reads the
  config file and calls both. `Load` (lines 261-267) is `Resolve` with `os.Getenv` and `Path()`.
  `APIKeySources` (lines 206-213) gives the source of each provider for the dialog. `Config.Host()`
  (lines 57-68) gives the host and port of an endpoint, "the Anthropic API" for an empty one, and no host
  for an endpoint that is not a URL.
- `readFile` and `parseFile` (lines 322-349) read the config file in the home directory, treat a missing
  file as empty, and name a line that does not parse by its number only, because its text can hold a key.
  `Path()` (lines 253-259) gives `~/.config/emod/config`.
- `github.com/zalando/go-keyring v0.2.6` is an indirect requirement in `go.mod`, through the `wails3`
  tool. A direct import moves it to the direct requirements on `go mod tidy`, and links it and its
  dependencies, which `go.mod` already lists (`godbus/dbus/v5`, `danieljoos/wincred`,
  `al.essio.dev/pkg/shellescape`), into `emod` and `emod-desktop`. The version then follows the `wails3`
  tool's requirement of the same module. On macOS it calls `/usr/bin/security`, on Linux it talks D-Bus in
  Go, and on Windows it calls the Credential Manager through syscalls, so the release build of `emod`,
  with `CGO_ENABLED=0` for linux and darwin (`.goreleaser.yaml`), still needs no C toolchain. Its OS
  credential store is a package variable: `keyring.MockInit` and `keyring.MockInitWithError` replace it
  for the whole test binary. On darwin, `Set` stores the key with a `go-keyring-base64:` prefix, and `Get`
  removes it.
- Tests: `internal/llm/config/config_test.go` calls `Resolve` and `ResolveSettings` about 45 times with
  `mapEnv`. `write_unix_test.go` already holds the `TestMain` of the package, built only outside Windows.
  `internal/cli/ai_test.go` runs `emod ai` in the test process through `config.Load`, so it reads
  `os.Getenv`; `withoutAISettings` (lines 28-38) clears the AI variables and sets a temporary `HOME`.
  `internal/desktop/ai_service_test.go` gives `AIService` its environment through `environment(...)` and
  sets `HOME` in `configFileInHome` (lines 643-653); the package has no `TestMain`, and `task test:race`
  runs it with the race detector. `cmd/emod/main_test.go` builds the binary and strips every `EMOD_AI_*`
  variable; its MCP tests reach no AI code.
- `internal/llm/isolation_test.go` keeps the WASM build and `internal/llm/repair` free of the AI packages
  and the provider SDK. `internal/mcp/isolation_test.go:43-45` shows the guard that one package alone
  imports a library, with `test.PackagesImporting`, which reads the imports of the non-test files.
- `internal/desktop/ai_service.go`: `Status` (lines 79-104) answers `configured`, the provider, the model,
  the host, the tested tier and `api_key_sources`; `CheckSettings` (lines 106-148) resolves the settings of
  the request with the variables, requires the key and connects. `NewAIService` wraps the connection so
  that each model hides `cfg.APIKey` in its text and its errors.
- `internal/cli/ai.go`: `aiSetup` (lines 13-19) says that the API key goes only in the environment;
  `printSettings` (lines 140-151) prints `API key: from <source>`.
- The settings dialog reads `api_key_sources` of `AIService.Status` for the chosen provider and prints
  `from <source>`, so the source of the key store reaches the dialog with no change to the page.
- Lessons in `tasks/learnings.md` that apply: "On Linux ~/.config/emod is the desktop app's folder, so a
  CLI config file lives inside it"; "task build:wasm cannot show that the WASM build excludes the provider
  SDK"; "Packages that embed internal/frontend do not build until task build:wasm runs"; "mise exec under
  a scratch HOME installs every mise tool into that HOME"; "AIService hides the API key in the connection
  that NewAIService wraps, so a new model-calling method gets it for free"; "A criterion that needs the
  user's cloud credentials cannot be closed by a run"; "task test runs no gofmt, so run gofmt -l on the
  files of a task before clerk finish".

## Tasks

### Task 1: Read the API key of a provider and a host from the key store

**Behavior:** `config.KeyStore` finds the API key of a provider and a host. It reads the OS credential
store under the service `emod` and the name `<provider>/<host>`, then the credentials file, a JSON object
from each name to its key. It answers the key and its source: `the OS credential store`, or the path of
the credentials file. `config.NewKeyStore` makes the store of a credentials file, and reads
`EMOD_AI_KEY_STORE` from the environment that it gets. `config.CredentialsPath` gives
`~/.config/emod/credentials.json`. Only `internal/llm/config` imports the library of the OS credential
store.

**Acceptance Criteria:**
- [x] A key in the OS credential store under the name of the provider and the host is answered with the
  source `the OS credential store`, also when the credentials file holds another key under the same name.
- [x] A key that only the credentials file holds is answered with the path of the file as its source,
  also when the OS credential store fails.
- [x] A name that neither holds answers no key and no error, also with no credentials file. A key under
  the name of another host or another provider is not answered.
- [x] With `EMOD_AI_KEY_STORE=file`, a key in the OS credential store under the same name is not
  answered, and a key in the credentials file is; the test shows that the store reads nothing from the OS
  credential store.
- [x] A value of `EMOD_AI_KEY_STORE` other than `file` is refused, and the message names `file`.
- [x] A credentials file that does not parse is refused with its path, and the message holds no text of
  the file.
- [x] No package but `internal/llm/config` imports `github.com/zalando/go-keyring`, in a guard of
  `internal/llm/isolation_test.go`.
- [x] `go.mod` lists `github.com/zalando/go-keyring` as a direct requirement, and `go mod tidy` changes
  neither `go.mod` nor `go.sum`.
- [x] `internal/llm/config` builds with cgo off for linux, darwin and windows.

**Affected Files/Modules:**
- `internal/llm/config/key_store.go` — new: `KeyStore`, `NewKeyStore`, `CredentialsPath`, `KeyStore.Key`
- `internal/llm/config/key_store_test.go` — new: `TestKeyStore`; each leaf that reaches the OS credential
  store calls `keyring.MockInit` or `keyring.MockInitWithError` first
- `internal/llm/isolation_test.go` — the guard that only the configuration imports the library
- `go.mod` — `github.com/zalando/go-keyring` moves to the direct requirements (written by `go mod tidy`)

**Patterns to Follow:**
- `internal/llm/config/config.go:322-349`
- `internal/llm/config/config.go:253-259`
- `internal/mcp/isolation_test.go:43-45`

**Testable:** Yes

**Certainty:** medium — the file read follows `readFile` and `Path` (`internal/llm/config/config.go:253-259`,
`322-349`), but no code here reads the OS credential store, and its test double is a package variable that
each leaf must set.

**Blast radius:** high — it reads API keys from the OS credential store and from a file in the home
directory.

**Verification:** `mise exec -- task test:unit`; `go mod tidy` leaves the tree clean; `go build` of
`./internal/llm/config` with `CGO_ENABLED=0` for `GOOS` linux, darwin and windows.

**Depends on:** None

### Task 2: Take the API key from the key store after the environment in the configuration

**Behavior:** `config.ResolveSettings` and `config.Resolve` take the key store. The API key comes from
`EMOD_AI_API_KEY`, then the key variable of the provider, then the key store for the provider and the
host of the endpoint. A key in the key store turns AI on, as `EMOD_AI_API_KEY` does. `config.Load` opens
the key store of the home directory with `os.Getenv`. The message of `RequireAPIKey` names the key store
beside the two variables. `AIService` opens the key store of the home directory at each call and passes
it on. No test opens the OS credential store of the developer.

**Acceptance Criteria:**
- [x] With no variable that gives a key, the configuration takes the key of the key store for its provider
  and its host, with the source of the key store; `EMOD_AI_API_KEY` and the key variable of the provider
  each win over it.
- [x] A key that the key store holds for one host is not taken for an endpoint at another host, or for
  another provider at the same host.
- [x] An empty endpoint takes the key under `api.anthropic.com` for `anthropic` and under `api.openai.com`
  for `openai`; an endpoint of `https://API.anthropic.com/v1` takes the key under `api.anthropic.com`; an
  endpoint with a port takes the key under the host and the port; an endpoint that is not a URL takes no
  key of the key store.
- [x] With no setting and no variable, a key in the key store under `anthropic/api.anthropic.com` turns
  AI on with the defaults of `anthropic`; with no such key, the configuration still answers
  `ErrNotConfigured`.
- [x] An `anthropic` configuration with no key from any source is refused, and the message keeps its first
  words and names the key store.
- [x] A key store that cannot be read, or a refused `EMOD_AI_KEY_STORE`, is answered as the error of the
  configuration.
- [x] `withoutAISettings` of `internal/cli/ai_test.go` sets `EMOD_AI_KEY_STORE=file` in its temporary
  home, and a `TestMain` of `internal/desktop` replaces the OS credential store with `keyring.MockInit`, so
  no test of either package opens the OS credential store.
- [x] `TestResolve`, `TestResolveSettings`, `TestAI` and `TestAIService` pass with their expected values
  as they are.

**Affected Files/Modules:**
- `internal/llm/config/config.go` — `ResolveSettings`, `Resolve`, `RequireAPIKey`, `Load` and `apiKeyOf`
  take the key store
- `internal/llm/config/config_test.go` — each call passes a key store at a temporary path; new leaves for
  the third source, the host and the opt-in
- `internal/desktop/ai_service.go` — `Status`, `SaveSettings` and `CheckSettings` pass the key store of the
  home directory to `ResolveSettings`
- `internal/desktop/ai_service_test.go` — the call of `config.Resolve` passes a key store
- `internal/desktop/main_test.go` — new: `TestMain` that calls `keyring.MockInit`
- `internal/cli/ai_test.go` — `withoutAISettings` sets `EMOD_AI_KEY_STORE=file`

**Patterns to Follow:**
- `internal/llm/config/config.go:276-286`
- `internal/llm/config/config.go:152-204`
- `internal/llm/config/config_test.go:466-553`
- `task:1`

**Testable:** Yes

**Certainty:** medium — the source order extends `apiKeyOf` (`internal/llm/config/config.go:276-286`) and
its tests (`config_test.go:466-553`), but no source so far depends on the host of the endpoint, and none
but `EMOD_AI_API_KEY` turns AI on.

**Blast radius:** high — it decides which key goes to which provider and host, for each AI surface.

**Verification:** `mise exec -- task test:unit` and `mise exec -- task test:race`

**Depends on:** Task 1

### Task 3: Use and name the key of the key store in `emod ai` and `emod ai status`

**Behavior:** `emod ai` sends the key of the key store to the host it belongs to, and `emod ai status`
names its source. The setup text of an unconfigured `emod ai` names the key store as the third place of
the API key.

**Acceptance Criteria:**
- [x] With `EMOD_AI_KEY_STORE=file`, `EMOD_AI_PROVIDER=anthropic` and a credentials file in the home
  directory that holds the key of the host of a local gateway, `emod ai status` prints
  `API key: from <path of the credentials file>` and not the key, and calls no model.
- [x] `emod ai` with the same settings sends that key to the gateway.
- [x] `emod ai` with the endpoint at a gateway whose host the key store holds no key for is refused with
  the message of a missing key, and the gateway gets no request.
- [x] With `EMOD_AI_API_KEY` set as well, `emod ai status` names `EMOD_AI_API_KEY`.
- [x] The setup text names the key store and `~/.config/emod/credentials.json`, and no longer says that
  the key goes only in the environment.

**Affected Files/Modules:**
- `internal/cli/ai.go` — the setup text
- `internal/cli/ai_test.go` — leaves of `TestAI` for the key store

**Patterns to Follow:**
- `internal/cli/ai_test.go:400-466`
- `internal/cli/ai_test.go:107-135`
- `internal/cli/ai_test.go:316-340`
- `internal/cli/ai.go:13-19`

**Testable:** Yes

**Certainty:** high — the leaves repeat the status leaves and the gateway that records the key of each
request (`internal/cli/ai_test.go:107-135`, `316-340`, `400-466`).

**Blast radius:** low — it changes the setup text; the rule that picks the key and its host is in the
configuration.

**Verification:** `mise exec -- task test:unit`

**Depends on:** Task 2

### Task 4: Use and name the key of the key store in `AIService.Status` and `AIService.CheckSettings`

**Behavior:** `AIService.Status` answers a configuration whose key comes from the key store as
configured, and its `api_key_sources` name the key store for each provider whose key it holds for the
host of the configured endpoint. `AIService.CheckSettings` sends the key of the key store for the provider
and the host of the request, and no key of another host. No answer holds a key of the key store. The
dialog shows the source that `Status` answers, with no change to the page.

**Acceptance Criteria:**
- [x] With a key in the key store under `anthropic/api.anthropic.com` and no AI setting, `Status` answers
  configured, with the source `the OS credential store` for `anthropic`.
- [x] With the endpoint at another host in the config file, the key under `api.anthropic.com` gives no
  source for `anthropic`.
- [x] A variable that gives the key wins over the key store in the sources.
- [x] With the key of the credentials file and the OS credential store failing, `Status` names the path
  of the credentials file.
- [x] `CheckSettings` connects with the key of the key store for the host of the endpoint of the request,
  and with no key when the request names another host than the config file does.
- [x] No answer of `Status` holds the key, and a model that repeats the key of the key store in its
  answer or its error reaches the page with `[API key]` in its place.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `Status` asks `APIKeySources` with the key store and the endpoint
- `internal/llm/config/config.go` — `APIKeySources` takes the key store and the endpoint
- `internal/llm/config/config_test.go` — leaves of `APIKeySources` for the key store
- `internal/desktop/ai_service_test.go` — leaves of `status` and `check` for the key store

**Patterns to Follow:**
- `internal/desktop/ai_service.go:79-104`
- `internal/desktop/ai_service_test.go:476-560`
- `internal/desktop/ai_service_test.go:291-317`
- `internal/desktop/ai_service_test.go:432-470`

**Testable:** Yes

**Certainty:** high — `Status` and `CheckSettings` already resolve through the configuration
(`internal/desktop/ai_service.go:79-148`), and the leaves repeat `ai_service_test.go:291-317`, `432-470`
and `476-560` with a key in the replaced OS credential store.

**Blast radius:** high — `Status` answers the page, which must never get a key, and `CheckSettings` sends
a key to the endpoint of the request.

**Verification:** `mise exec -- task test:unit` and `mise exec -- task test:race`

**Depends on:** Task 2

### Task 5: Describe the key store in the AI guide

**Behavior:** The AI guide states the order of the sources of the API key, the key store with the OS
credential store of each platform and the credentials file, one key for each provider and host, the
default host of each provider, and `EMOD_AI_KEY_STORE=file`. The status example and the paragraph about
what Check sends name the key store.

**Acceptance Criteria:**
- [x] "The API key" names the three sources in their order for each provider, the name
  `<provider>/<host>` of a key, the host of an empty endpoint, and that a key of one host never goes to
  another host.
- [x] The guide states that a key in the key store turns AI on, and that `EMOD_AI_KEY_STORE=file` keeps
  emod to the credentials file.
- [x] "Data that leaves your machine" says that Check sends the key that the configuration finds for the
  provider and the host of the endpoint in the dialog.
- [x] The guide does not say that the settings dialog saves a key.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — "The API key", "Check the setup" and "Data that leaves your machine"

**Patterns to Follow:**
- `site/content/docs/ai.md:113-141`
- `site/content/docs/ai.md:188-198`

**Testable:** No

**Certainty:** high — it extends the sections of `site/content/docs/ai.md:113-141` and `188-198` in their
style.

**Blast radius:** low — documentation.

**Verification:** manual read against the code of tasks 2 to 4

**Depends on:** Task 3, Task 4

## Summary

- 5 tasks. The key store comes first, because the configuration reads it; the configuration then takes
  the key from it, with the guards that keep each test package away from the real OS credential store;
  the CLI and the desktop service then show and use the key of the key store, in either order; the guide
  comes last.
- Criteria covered: the order of the sources for the CLI, the LSP and the desktop app (tasks 2 to 4); one
  key for each provider and host, with no key of the old host for a new host (tasks 1, 2, 3, 4);
  `EMOD_AI_KEY_STORE=file` for the read (tasks 1, 2); the source of the key in `emod ai status` and in the
  dialog through `AIService.Status`, with no key in either (tasks 3, 4).
- Manual check for the user, not a criterion that a task closes: after `task build`, run
  `security add-generic-password -s emod -a anthropic/api.anthropic.com -w sk-ant-not-a-key`, then
  `EMOD_AI_PROVIDER=anthropic ./bin/emod ai status` prints `API key: from the OS credential store`; remove
  the item with `security delete-generic-password -s emod -a anthropic/api.anthropic.com`.
- Tasks 1, 2 and 4 handle API keys and have a high blast radius. Task 1 is the one of medium certainty
  for its mechanism: a library that no code here calls, whose test double is a package variable.
