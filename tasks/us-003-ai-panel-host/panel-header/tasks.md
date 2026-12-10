# The header of the AI panel names where the model source goes

## Contents
1. Task 1: Keep the notice of the tested tier beside the rule that decides the tier
2. Task 2: Answer the notice of the tested tier through `AIService.Status`
3. Task 3: Name the provider, the model and the host in the header of the AI panel
4. Task 4: Show the notice of the tested tier in the header
5. Task 5: State in the panel that the model source goes to the host in the header
6. Task 6: Describe the AI panel in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-003: See which host gets the model, in the AI panel**. The
design is in `docs/proposals/ai/03-desktop-ai-panel.md`: "The settings dialog and the header", the row
`Status()` of "The Go side", and the risk "The model source goes to a remote provider". The notice is the
one of "Support tiers" in `docs/proposals/ai/completed/00-llm-foundation.md`: "When the configured model
is not in the tested tier, the CLI prints one notice for each run, and the desktop panel shows the notice
in its header."

This change gives the AI panel its header. The header names the provider, the model and the host of the
endpoint, for example `openai · llama3.1 · localhost:11434`. For a model outside the tested tier, the
header shows the notice that `emod ai` prints. Below the header, the panel states that the model source
goes to that host. After a Save in the settings dialog, the header and the statement show the new
values, with no restart.

The criteria of the story that this change satisfies:

- The header of the panel shows the provider, the model and the host of the endpoint, for example
  `openai · llama3.1 · localhost:11434`. After a change of the settings, the header shows the new values.
- For a model outside the tested tier, the header shows the notice of the AI foundation.
- Until the first AI call of a session, the panel states that the model source goes to the host in the
  header.

How this change reads the criteria, where the story does not settle them:

- The host is what `AIService.Status` answers as `host`, which is what `emod ai status` names as the
  endpoint: the host and the port of the endpoint, or the API of the provider when the endpoint is empty
  (`the Anthropic API`, `the OpenAI API`).
- "A change of the settings" is a Save that the service accepts. A change that another program makes to
  the config file shows at the next AI ▸ Show AI Panel, which asks `AIService.Status` again.
- "The first AI call of a session" is the first call of the panel that sends the model source. The panel
  makes no such call, so the statement shows for the whole life of the page. Check in the settings dialog
  sends a fixed prompt and no part of the model, so it does not end the statement.
- The notice has one copy, in `internal/llm/config`. `emod ai` prints it and the header shows it.

## Boundaries

**Out of scope:**
- The tokens of the session in the header. The panel makes no call, so it has no tokens to count.
- The chat, Send, the diff, Accept, Undo, Cancel, the ask mode and the Review button.
- The source of the API key in the panel. The settings dialog shows it.
- A change to the host that `AIService.Status` answers for an empty endpoint. The header shows what
  `Status` answers.
- A change to the text of the notice, or to the output of `emod ai` and `emod ai status`.
- A change to `internal/frontend/desktop/ai-settings.js`, or to any file of `internal/frontend/static/`.
- When the panel opens and closes, and when it is hidden. The header follows the status that the panel
  gets, and changes no rule of when the panel is open.

**Deferred:**
- The end of the statement at the first call of the session that sends the model source. Its test goes
  with that call, because no call exists to end it.

## Codebase Context

- The AI panel: `internal/frontend/desktop/ai-panel.js` exports `AIPanel`, with `mount`, `showStatus`,
  `toggle` and `showStatusAfterSave`. `platform.desktop.js` gives the panel the decoded answer of
  `AIService.Status` at mount, at each AI ▸ Show AI Panel, and after each Save that the service accepts.
  The panel opens only while the status says that AI is configured, and its markup and style are in the
  module. `TestServiceWireKeys` (`internal/desktop/binding_names_test.go`) has a subtest that pairs each
  field that `ai-panel.js` reads off the status with a key that `ai_service.go` writes, so a new read is
  guarded with no change to the guard.
- `AIService.Status` (`internal/desktop/ai_service.go:79-104`) answers `configured`, `provider`, `model`,
  `host`, `tested_tier` and `api_key_sources`, or the `{"error"}` envelope. `Config.Host`
  (`internal/llm/config/config.go:57-68`) gives the host and the port of the endpoint, or the API of the
  provider for an empty endpoint. `Config.InTestedTier` (`config.go:70-72`) is true for `anthropic` only.
- The notice is `outsideTestedTier` in `internal/cli/ai.go:21-22`. `RunAI` prints it when the
  configuration is outside the tested tier (`ai.go:69-72`), and `TestAI` asserts its first sentence
  (`internal/cli/ai_test.go:358`). `internal/desktop` cannot import `internal/cli`.
- The status tests of `AIService` compare the whole answer (`internal/desktop/ai_service_test.go:476-530`),
  so a new key changes the expected answer of each configured status.
- The settings dialog shows a field of the status answer (`internal/frontend/desktop/ai-settings.js:319-340`),
  and `ai-settings.test.js` builds a status answer for its tests (`ai-settings.test.js:25-27`).
- The AI guide `site/content/docs/ai.md` has "Set up AI in the desktop app" (`ai.md:159-186`), "Data that
  leaves your machine" (`ai.md:188-198`) and "Tested and compatible models" (`ai.md:200-207`).
- Lessons in `tasks/learnings.md` that apply: "Moving private code out of internal/cli is not a pure
  move: clerk mutants owes it the tests it never had"; "A jsdom assertion on text content cannot see that
  the text is off screen"; "A criterion satisfied in prose is unguarded until something reads the prose";
  "A probe module reports what it saw in the built app by writing JSON through FileService.Write";
  "Packages that embed internal/frontend do not build until task build:wasm runs".

## Tasks

### Task 1: Keep the notice of the tested tier beside the rule that decides the tier

**Behavior:** `config.Config.TestedTierNotice` answers the notice for a configuration outside the tested
tier, and an empty text inside it. The text is the text that `emod ai` prints today. `emod ai` prints the
notice through it, and its output does not change. `internal/cli` holds no copy of the text.

**Acceptance Criteria:**
- [x] An `openai` configuration answers the notice, with the text written in the test. An `anthropic`
  configuration answers an empty text.
- [x] `TestAI` passes with no change to its expected values.
- [x] `internal/cli` holds no copy of the notice.
- [x] `TestIsolation` of `internal/llm` passes.

**Affected Files/Modules:**
- `internal/llm/config/config.go` — `TestedTierNotice`, with the text of the notice
- `internal/llm/config/config_test.go` — the notice, in the group of the tested tier
- `internal/cli/ai.go` — `RunAI` prints the notice of the configuration; `outsideTestedTier` goes

**Patterns to Follow:**
- `internal/llm/config/config.go:70-72`
- `internal/llm/config/config_test.go:42-51`
- `internal/cli/ai.go:21-22`
- `internal/cli/ai.go:69-72`
- `internal/cli/ai_test.go:345-360`

**Testable:** Yes

**Certainty:** high — `InTestedTier` (`config.go:70-72`) holds the rule that the text goes beside, and
its test (`config_test.go:42-51`) is the shape of the new one.

**Blast radius:** low — the output of `emod ai` stays the same, and `TestAI` pins it.

**Verification:** `task test:unit` and `task test:integration`

**Depends on:** None

### Task 2: Answer the notice of the tested tier through `AIService.Status`

**Behavior:** `AIService.Status` answers `notice`: the notice of `Config.TestedTierNotice` for a
configuration outside the tested tier, and an empty text for a configuration in the tested tier and
when AI is not configured. No other key of the answer changes.

**Acceptance Criteria:**
- [x] An `openai` configuration answers the notice, with the text written in the test.
- [x] An `anthropic` configuration, and an answer that says AI is not configured, answer an empty notice.
- [x] Each other key of the status answers as before.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `notice` in the status answer
- `internal/desktop/ai_service_test.go` — the notice in the status

**Patterns to Follow:**
- `internal/desktop/ai_service.go:79-104`
- `internal/desktop/ai_service_test.go:476-530`

**Testable:** Yes

**Certainty:** high — `Status` answers `tested_tier` from the same configuration in the same place
(`ai_service.go:79-104`).

**Blast radius:** low — the answer goes to the page, and the notice is fixed text with no part of the
configuration in it.

**Verification:** `task test:unit` and `task test:race` after `task build:wasm`

**Depends on:** Task 1

### Task 3: Name the provider, the model and the host in the header of the AI panel

**Behavior:** The header of the panel shows the provider, the model and the host of the status that the
panel holds, in that order, with a middle dot between each two: `openai · llama3.1 · localhost:11434`.
Each status that the panel gets replaces the header: at mount, at each AI ▸ Show AI Panel, and after each
Save that the service accepts. So after a Save that changes the settings, the header shows the new
values with no restart, also while the panel stays open.

**Acceptance Criteria:**
- [x] With a status of the provider `openai`, the model `llama3.1` and the host `localhost:11434`, the
  header reads `openai · llama3.1 · localhost:11434`.
- [x] With the host `the Anthropic API`, the header ends with `the Anthropic API`.
- [x] After an accepted Save, the open panel shows the provider, the model and the host of the status
  that `AIService.Status` answers after the Save.
- [x] At a Show AI Panel after a change of the config file, the header shows the values of the new
  status.
- [x] `TestServiceWireKeys` passes with the fields that the header reads.
- [ ] In the built app, started with `HOME` set to a scratch folder whose config file names the `openai`
  provider, the endpoint `http://localhost:11434/v1` and the model `llama3.1`: the open panel shows
  `openai · llama3.1 · localhost:11434` at its top, on the screen. After a Save in the settings dialog
  with the model `qwen2.5`, it shows `openai · qwen2.5 · localhost:11434`.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the header
- `internal/frontend/tests/ai-panel.test.js` — tests of the header
- `internal/frontend/tests/platform.desktop.test.js` — the header after a Save and after a request

**Patterns to Follow:**
- `internal/frontend/desktop/ai-settings.js:319-340`
- `internal/frontend/tests/ai-settings.test.js:25-27`
- `internal/frontend/tests/platform.desktop.test.js:1602-1650`
- `tasks/learnings.md:1911-1916`

**Testable:** Yes — the header, in the viewer suite. Its place on the screen is checked in the built app,
because jsdom has no layout.

**Certainty:** high — the settings dialog shows a field of the status answer in the same way
(`ai-settings.js:319-340`), and the panel already gets the status at each moment that this task needs.

**Blast radius:** high — the header is where a workshop reads which host gets the model source; a stale
or wrong host lets the group believe that a confidential model stays on a local server when a call sends
it to a remote provider.

**Verification:** `task test:viewer`; `task test:unit` after `task build:wasm`; `task build:desktop`; the
check in the built app, with a probe module

**Depends on:** None

### Task 4: Show the notice of the tested tier in the header

**Behavior:** When the status holds a notice, the header shows it below the line of the provider, the
model and the host. A status with no notice shows none. A Save that moves to a provider in the tested
tier removes the notice, and a Save that moves out of the tested tier adds it.

**Acceptance Criteria:**
- [ ] A status of the provider `openai` with a notice shows that notice in the header.
- [ ] A status of the provider `anthropic` with an empty notice shows no notice.
- [ ] After a Save from `openai` to `anthropic`, the header has no notice. After a Save from `anthropic`
  to `openai`, it has the notice.
- [ ] In the built app with the `openai` configuration of Task 3, the notice shows in the header of the
  open panel, on the screen.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the notice in the header
- `internal/frontend/tests/ai-panel.test.js` — tests of the notice

**Patterns to Follow:**
- `task:3`

**Testable:** Yes

**Certainty:** high — the header of Task 3 shows the other fields of the same status.

**Blast radius:** low — the notice is fixed text, and it changes no rule of where the model source goes.

**Verification:** `task test:viewer`; `task test:unit` after `task build:wasm`; the check in the built app

**Depends on:** Task 2, Task 3

### Task 5: State in the panel that the model source goes to the host in the header

**Behavior:** Below the header, the panel states that the model source goes to the host of the header
when the panel sends it. The statement names the host of the status that the panel holds, so a Save
that changes the endpoint changes the statement too. The panel makes no call that sends the model
source, so the statement stays for the whole life of the page. Check in the settings dialog does not end
it.

**Acceptance Criteria:**
- [ ] With the host `localhost:11434`, the panel states that the model source goes to `localhost:11434`.
- [ ] After a Save that changes the endpoint to `https://openrouter.ai/api/v1`, the statement names
  `openrouter.ai`.
- [ ] After a Check in the settings dialog, the statement is still in the panel.
- [ ] In the built app with the configuration of Task 3, the statement shows below the header of the
  open panel, on the screen.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the statement
- `internal/frontend/tests/ai-panel.test.js` — tests of the statement
- `internal/frontend/tests/platform.desktop.test.js` — the statement after a Save and after a Check

**Patterns to Follow:**
- `task:3`
- `internal/frontend/tests/platform.desktop.test.js:1557-1600`

**Testable:** Yes

**Certainty:** high — the statement reads the same status as the header of Task 3.

**Blast radius:** high — the statement is the warning that tells a workshop where the model source goes
before it leaves; a wrong host in it misleads the group as a wrong header does.

**Verification:** `task test:viewer`; the check in the built app

**Depends on:** Task 3

### Task 6: Describe the AI panel in the AI guide

**Behavior:** `site/content/docs/ai.md` tells how the AI panel works in the desktop app: AI ▸ Show AI
Panel opens the panel beside the diagram and closes it again; with no AI configured, the panel and Show
AI Panel are hidden and AI ▸ Settings… stays, and the Save that configures AI shows them; the header
names the provider, the model and the host, for example `openai · llama3.1 · localhost:11434`, and shows
the notice for a model outside the tested tier; the panel states that the model source goes to that
host. "Data that leaves your machine" says that the header of the panel names the host, and "Tested and
compatible models" says that the panel shows the notice in its header.

**Acceptance Criteria:**
- [ ] The AI guide names AI ▸ Show AI Panel, the header with the provider, the model and the host, and
  the notice of the tested tier.
- [ ] The AI guide says that the panel and Show AI Panel are hidden with no AI configured, and show after
  the Save that configures AI.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — a section on the AI panel, and a sentence in "Data that leaves your
  machine" and in "Tested and compatible models"

**Patterns to Follow:**
- `site/content/docs/ai.md:159-207`

**Testable:** No — prose. No criterion of the story depends on it.

**Certainty:** high — the sections of `site/content/docs/ai.md:159-207` describe the settings dialog in
the same way.

**Blast radius:** low — documentation.

**Verification:** Read the page. The text follows the style of the other sections of the page.

**Depends on:** Task 5

## Summary

- Six tasks. The notice gets one copy that the desktop app can import first (Task 1), and `Status`
  answers it (Task 2). The header comes next (Task 3), then the notice in it (Task 4) and the statement
  below it (Task 5). The guide describes the finished panel last (Task 6).
- Tasks 3 and 5 have a high blast radius: the header and the statement are what tells a workshop which
  host gets the model source. Every task is `high` certainty: `Status` already answers the provider, the
  model, the host and the tier, and the dialog already shows a field of the status. This change is
  routine throughout.
- The criteria covered: the header with the provider, the model and the host, and the new values after a
  Save (Task 3); the notice outside the tested tier (Tasks 1, 2 and 4); the statement of the host until
  the first call of the session (Task 5). The end of the statement at the first call that sends the
  model source is deferred to that call.
