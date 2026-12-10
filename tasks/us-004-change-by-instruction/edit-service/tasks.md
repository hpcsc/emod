# AIService.Edit answers the change that a model proposes for an instruction, checked against the text before the change

## Contents
1. Task 1: Name the diagnostics that one check adds to another
2. Task 2: Converge the repair loop against a baseline, and keep the last answer
3. Task 3: Write the unified line diff of two texts
4. Task 4: Gather the text that teaches a model the emod language
5. Task 5: Propose a change to a model source for an instruction
6. Task 6: Answer a proposal through `AIService.Edit`

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-004: Change the model with an instruction**. The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: "Where each step runs", "The Go side", "The edit flow" (steps 3
to 5, "The notes", "The diff", "Accept and new findings"), "Interface" (`AIService.Edit`), "Worked Example"
and "Risks and Mitigations". The repair loop is in `docs/proposals/ai/completed/00-llm-foundation.md`, "The
repair loop" and "Options for edits".

This change adds the Go side of a change by instruction. `AIService.Edit` takes an instruction, the text of
the source panel and the name of its file. In the Go process of the desktop app it checks the text, asks
the configured model for the whole changed source, runs the repair loop against the findings that the text
already had, and answers a proposal: the new source, a unified diff, the diagnostics that the change adds
and removes, whether the loop converged, the number of attempts, the notes of the model and the tokens. No
part of the answer holds the API key.

The criteria of the story that this change satisfies:

- The check compares the result with the text before the change, so the findings that the file already had
  do not count. (The answer names the diagnostics that the change adds and removes. What the panel shows for
  them is outside this change.)
- The model call, the repair loop and the check run in the Go process of the app. The page never gets the
  API key.

How this change reads the story, where the story does not settle it:

- A diagnostic of the proposal matches a diagnostic of the text before the change when both have the same
  severity, the same rule and the same message. The file, the line and the column do not count, because a
  change moves lines and the loop checks under a name of its own. Each diagnostic matches at most one, so a
  second copy of a finding counts as added.
- The check is `oracle.Check`, the check of the source panel and of the repair loop: each rule of
  `emod validate` and `emod lint` except the rules that read the disk next to the file.
- The loop makes at most 4 attempts, as the worked example of the proposal shows.
- The notes are the text of the last answer outside its fenced block. The prompt asks for the assumptions
  and the open questions there in each answer, the answers to the repair feedback too.
- `AIService.Edit` uses the configuration that `AIService.Status` answers at the time of the call, with the
  effort of that configuration. A call with no API key for a provider that needs one is refused, as Check
  refuses it.
- A call that has not ended after 10 minutes stops and answers that the provider did not answer in that
  time.
- A call that fails after one or more model calls answers the error and the tokens of those calls, so that
  the tokens of the session can count them.
- An empty instruction or an empty model source is refused before any model call.

## Boundaries

**Out of scope:**
- A cancel from the page. `AIService.Edit` takes the context of the call, and an ended context stops the
  call, but nothing in the page ends it.
- The rules that read the disk next to the file, such as `screen/missing-image-asset`.
- The DCB knowledge of the semantic review in the prompt.
- A CLI command that changes a model with an instruction.
- The repair loop with no baseline: its feedback, when it converges, and the output of `emod ai` stay as
  they are.
- A change to the AI configuration. An endpoint with no host stays accepted, and a call with it fails to
  connect, as Check does.
- A change to the methods of `AIService` that exist, and to its private helpers `readSettings`, `keyStore`
  and `connect`, which `Edit` reads as they are.

**Deferred:**
- The page: no part of the AI panel calls `AIService.Edit` or reads its answer.
- A report of each attempt while the loop runs. `AIService.Edit` reports nothing until it answers.
- A focus for the change, and the list of the elements that the change adds, removes or changes.

## Codebase Context

- The repair loop: `repair.Generate` (`internal/llm/repair/repair.go:43-80`) asks the model, takes the
  source out of the first fenced block (`repair.go:94-103`), checks it with `oracle.Check` under the name
  `generated.emod` (`repair.go:82-92`), and sends the answer and the diagnostics back
  (`repair.go:105-114`) until no diagnostic is left or `maxAttempts` is reached. `repair.WithProgress`
  (`repair.go:31-41`) is the one option today. `Outcome` (`repair.go:16-22`) holds the source, whether the
  loop converged, the attempts, the diagnostics and the usage, also after a failed call. Its tests are
  `TestGenerate` (`internal/llm/repair/repair_test.go:38-300`), on `llm.Fake` (`internal/llm/fake.go`).
- `emod ai` (`internal/cli/ai.go:61-98`) is the one caller of the loop. `TestAI`
  (`internal/cli/ai_test.go:213`) pins its output.
- A diagnostic is a `diagnostic.Entry` (`internal/diagnostic/entry.go:24-38`): the file, the line, the
  column, the message, the severity and the rule. `diagnostic.Records` (`internal/diagnostic/record.go:11-23`)
  gives the JSON record of each entry, with `rule` only when a rule made it.
- The check: `oracle.Check(source, filename)` (`internal/oracle/oracle.go:43-48`). The JSON export with its
  diagnostics: `pipeline.RunPipelineExportJSON` (`internal/pipeline/pipeline.go:69-75`).
- The grounding: the CUE schema is `cue.Schema` (`internal/cue/embed.go`), the lint rules with their
  descriptions are `linter.Rules()` (`internal/linter/descriptions.go:24-30`), and the example models are
  `examples.All()` (`examples/example.go:16-38`). The MCP server serves the same three as resources
  (`internal/mcp/server.go:264-276`, `496-508`). No code joins them into one text, and `internal/ai/` does
  not exist.
- No code in the repository computes a line diff. `go.mod` requires `github.com/google/go-cmp` directly and
  `github.com/sergi/go-diff` only as an indirect requirement; the diff adds no module.
- `desktop.AIService` (`internal/desktop/ai_service.go`): `CheckSettings` (`ai_service.go:110-156`)
  resolves settings, requires an API key with `config.RequireAPIKey`, connects, calls the model under a
  deadline and answers JSON. `currentStatus` (`ai_service.go:193-225`) resolves the saved configuration
  through `readSettings` and `keyStore` (`ai_service.go:175-191`). `NewAIService` wraps the connection so
  that each model hides the API key in its text and its errors (`ai_service.go:36-54`, `253-265`). Each
  answer is a tagged unexported struct beside the service (`ai_service.go:267-296`). A method lives in
  the file that declares its type: `clerk lint` refuses a second file with the same receiver
  (`type-methods-split`), so `Edit` goes in `ai_service.go`. The bindings are
  generated from each exported method of each non-test file of the package, and `TestBindingNames`
  (`internal/desktop/binding_names_test.go:22-36`) reads them all.
- Tests of the service: `TestAIService` (`internal/desktop/ai_service_test.go`) with the fake connection
  (`ai_service_test.go:47-59`), `configFileInHome` (`ai_service_test.go:1033-1043`), the deadline leaves in
  `testing/synctest` (`ai_service_test.go:557-586`) and the leaves that hide the API key
  (`ai_service_test.go:589-630`). `internal/desktop/main_test.go` holds the one `TestMain` of the package.
- Lessons in `tasks/learnings.md` that apply: "Tests that pin the wording or layout of a prompt are raised
  as change detectors"; "The repair loop replays blank answers"; "Text under examples/ or docs/ reaches the
  binary only through the Go package beside it"; "A Wails v3 bound method whose first parameter is
  context.Context gets the context of the call"; "testing/synctest pins a deadline and a cancel of a model
  call with no real clock"; "AIService hides the API key in the connection that NewAIService wraps"; "Each
  AIService method reads the home directory, so every internal/desktop leaf that calls one sets HOME";
  "Plan a desktop service's tagged wire types in design.yaml"; "oracle.Check lints the model that the parser
  recovers".

## Tasks

### Task 1: Name the diagnostics that one check adds to another

**Behavior:** `diagnostic.Added(before, after)` answers the entries of `after` that `before` holds no match
for, and `diagnostic.Removed(before, after)` answers the entries of `before` that `after` holds no match for.
Two entries match when they have the same severity, the same rule and the same message; the file, the line
and the column do not count. Each entry matches at most one entry of the other list. Each answer keeps the
order of the list that it comes from.

**Acceptance Criteria:**
- [x] A warning that both lists hold, on different lines and under different file names, is neither added
  nor removed.
- [x] Two copies of one finding after one copy before answer one added entry.
- [x] An entry with the same message and another severity, or another rule, is added, and the entry before
  it is removed.
- [x] With an empty `before`, each entry of `after` is added; with an empty `after`, each entry of `before`
  is removed.

**Affected Files/Modules:**
- `internal/diagnostic/compare.go` — new: `Added` and `Removed`
- `internal/diagnostic/compare_test.go` — new

**Patterns to Follow:**
- `internal/diagnostic/entry.go:24-38`
- `internal/diagnostic/record.go:11-23`
- `internal/diagnostic/record_test.go:13-60`

**Testable:** Yes

**Certainty:** high — `diagnostic.Records` (`internal/diagnostic/record.go:11-23`) is a function over the
same entries in the same package, and its test is the shape of the new one.

**Blast radius:** low — a pure function; a wrong match changes which findings a proposal calls new, and the
user still reads the diff before any text changes.

**Verification:** `task test:unit`

**Depends on:** None

### Task 2: Converge the repair loop against a baseline, and keep the last answer

**Behavior:** `repair.WithBaseline(baseline)` makes the loop compare each checked source with the baseline.
An attempt passes when its source adds no diagnostic to the baseline. The feedback names only the
diagnostics that the source adds, and asks for the whole corrected source in one fenced block without
telling the model to leave out other text. Each attempt and the outcome report the diagnostics that the
source adds. `Outcome.Answer` holds the text of the last answer of the model, with and without a baseline,
also when the loop does not converge. Without a baseline the loop, its feedback and its reports stay as
they are.

**Acceptance Criteria:**
- [x] With a baseline that holds the findings of a source, an answer of that source converges at attempt 1,
  and the outcome reports no diagnostic.
- [x] An answer that adds one warning to the baseline goes back to the model with that warning and with no
  diagnostic of the baseline; the next answer, which removes the warning, converges at attempt 2.
- [x] An answer that removes a finding of the baseline and adds none converges.
- [x] Each attempt reports the diagnostics that its source adds to the baseline.
- [x] `Outcome.Answer` is the whole text of the last answer, with its fenced block and the text around it,
  also after the last attempt of a loop that does not converge.
- [x] Each leaf of `TestGenerate` that exists passes unchanged, and `TestAI` passes with no change.

**Affected Files/Modules:**
- `internal/llm/repair/repair.go` — `WithBaseline`, the field `Answer` of `Outcome`, the feedback with a
  baseline
- `internal/llm/repair/repair_test.go` — leaves of the baseline and of the last answer

**Patterns to Follow:**
- `internal/llm/repair/repair.go:31-41`
- `internal/llm/repair/repair.go:43-80`
- `internal/llm/repair/repair.go:105-114`
- `internal/llm/repair/repair_test.go:86-157`
- `internal/llm/repair/repair_test.go:215-255`
- `tasks/learnings.md:1415-1420`

**Testable:** Yes

**Certainty:** high — `WithProgress` (`internal/llm/repair/repair.go:31-41`) is an option of the same loop,
and the leaves of repair and progress (`repair_test.go:86-157`, `215-255`) are the shape of the new ones.

**Blast radius:** low — the loop with no baseline keeps its behaviour, and `TestAI` pins the output of
`emod ai`.

**Verification:** `task test:unit`

**Depends on:** Task 1

### Task 3: Write the unified line diff of two texts

**Behavior:** `textdiff.Unified(before, after)` answers the unified diff of the lines of two texts. Each
hunk starts with a header of the form `@@ -start,count +start,count @@` and holds up to three lines of
context before and after its changed lines. A removed line starts with `-`, an added line with `+` and a
line of context with a space. Changes with six or fewer unchanged lines between them share a hunk. The
diff is minimal: a line that both texts keep, in the same order, never shows as removed and added again.
Equal texts answer an empty text. The package adds no module to `go.mod`.

**Acceptance Criteria:**
- [x] One line added in the middle of a ten-line text answers one hunk with three lines of context on each
  side and the start and the count of both texts in its header.
- [x] Two changes with seven unchanged lines between them answer two hunks; two changes with six answer one.
- [x] A change in the first line and a change in the last line answer hunks with the context that exists.
- [x] A replaced line answers a `-` line and a `+` line.
- [x] Equal texts answer an empty text; an empty `before` answers each line of `after` as added.
- [x] `go mod tidy -diff` reports nothing.

**Affected Files/Modules:**
- `internal/textdiff/textdiff.go` — new
- `internal/textdiff/textdiff_test.go` — new

**Patterns to Follow:**
- `docs/proposals/ai/03-desktop-ai-panel.md:373-420`

**Testable:** Yes

**Certainty:** low — an algorithm this repo has not used before: no code here computes a line diff.

**Blast radius:** low — the diff is what a person reads before Accept; a wrong diff misleads, but changes
no text.

**Verification:** `task test:unit`; `go mod tidy -diff`

**Depends on:** None

### Task 4: Gather the text that teaches a model the emod language

**Behavior:** `grounding.Text()` answers the text that teaches a model the emod language: the CUE schema of
emod, each lint rule with its name and its description, and each example model with its name, its
description and its source. A prompt of an AI feature can start with it. It reads nothing from the disk.

**Acceptance Criteria:**
- [ ] The text holds the CUE schema, the name and the description of each rule of `linter.Rules()`, and the
  name, the description and the source of each model of `examples.All()`.
- [ ] No leaf pins the sentences that join them.

**Affected Files/Modules:**
- `internal/ai/grounding/grounding.go` — new
- `internal/ai/grounding/grounding_test.go` — new

**Patterns to Follow:**
- `internal/mcp/server.go:264-276`
- `internal/mcp/server.go:496-508`
- `internal/cue/embed.go`
- `examples/example.go:16-38`
- `internal/linter/descriptions.go:24-30`
- `tasks/learnings.md:1506-1511`

**Testable:** Yes

**Certainty:** high — the MCP server serves the same three sources (`internal/mcp/server.go:264-276`,
`496-508`); this text joins them.

**Blast radius:** low — fixed text of the repository, with no part of the user's model.

**Verification:** `task test:unit`

**Depends on:** None

### Task 5: Propose a change to a model source for an instruction

**Behavior:** `edit.Propose` takes a model, the effort and a request: the instruction, the model source and
the name of its file. It checks the source to get the baseline. The system prompt holds the grounding and
asks for the smallest change that does the instruction, as the whole changed source in one fenced block,
with the assumptions and the open questions of the model outside that block in each answer. The user turn
holds the JSON export of the model with its diagnostics, the source and the instruction. It runs the repair
loop with the baseline, at most 4 attempts and the effort given, and answers a `Proposal`: the source of
the last attempt, the unified diff from the sent source to it, the diagnostics that it adds to the baseline
and that it removes from the baseline, whether the loop converged, the number of attempts, the notes (the
text of the last answer outside its fenced block) and the tokens of every call. On a failed model call it
answers the error and a proposal that holds the tokens of every call.

**Acceptance Criteria:**
- [ ] For a source with no findings and an answer that passes the check, the proposal holds the source of
  the answer, converged, 1 attempt, no added and no removed diagnostic, a diff whose `+` lines are the added
  lines, and the tokens of the answer.
- [ ] For a source that already has a finding, an answer that keeps the finding converges at attempt 1 with
  no added diagnostic.
- [ ] An answer that adds a warning, then an answer that removes it, converge at attempt 2, and the second
  request to the model names the warning.
- [ ] Four answers that each add an error answer a proposal that did not converge, with 4 attempts, the
  source of the fourth answer and the error as added.
- [ ] An answer that removes a finding of the baseline answers that finding as removed.
- [ ] The notes are the text of the last answer outside its fenced block, without the spaces around it; an
  answer with no such text answers empty notes.
- [ ] The system prompt holds the grounding; the user turn holds the source and the instruction. No leaf
  pins the sentences of the prompt.
- [ ] Each request to the model has the effort given.
- [ ] A model call that fails answers its error, and a proposal with the tokens of each earlier call and of
  the failed one.

**Affected Files/Modules:**
- `internal/ai/edit/edit.go` — new: `Request`, `Proposal`, `Propose`
- `internal/ai/edit/edit_test.go` — new

**Patterns to Follow:**
- `internal/cli/ai.go:61-98`
- `internal/pipeline/pipeline.go:69-75`
- `internal/oracle/oracle.go:43-48`
- `internal/llm/fake.go:17-42`
- `internal/llm/repair/repair_test.go:26-37`
- `tasks/learnings.md:1415-1420`

**Testable:** Yes

**Certainty:** medium — `RunAI` (`internal/cli/ai.go:61-98`) runs the repair loop with a system prompt and
a user turn, but no caller yet sends a model source, runs the loop against a baseline or reads notes out of
the answer.

**Blast radius:** high — the prompt is what leaves the machine for the provider: the model source, its JSON
export and the instruction.

**Verification:** `task test:unit`

**Depends on:** Task 1, Task 2, Task 3, Task 4

### Task 6: Answer a proposal through `AIService.Edit`

**Behavior:** `AIService.Edit(ctx, request)` reads a JSON request with the keys `instruction`, `source` and
`filename`, and refuses any other key. It resolves the AI configuration at the call, from the same sources
as `AIService.Status`, requires an API key as `CheckSettings` does, connects through the connection of the
service, and proposes the change with the effort of the configuration. It answers the proposal as JSON:
`source`, `diff`, `added` and `removed` (each a list of diagnostic records), `converged`, `attempts`,
`notes`, and `usage` with `input_tokens` and `output_tokens`. A refusal or a failure answers the
`{"error": "..."}` envelope; a failure after one or more model calls also answers `usage`. A call that has
not ended after 10 minutes stops and answers that the provider did not answer in that time. No answer holds
the API key.

**Acceptance Criteria:**
- [ ] With a config file of the `openai` provider and a fake model that answers a source that passes the
  check, the answer is the whole proposal of that source, with its tokens.
- [ ] With no AI configured, the answer is the error envelope, and the service connects to no model.
- [ ] A request with an unknown key, an empty instruction or an empty source answers the error envelope,
  and the service connects to no model.
- [ ] A model that does not answer stops the call at 10 minutes, and the answer says that the provider did
  not answer in 10m0s; inside `testing/synctest`, the time of the call is exactly 10 minutes.
- [ ] A cancelled context stops the call, and the answer is the error envelope.
- [ ] An API key that the model writes into its answer, and one in the error of a failed call, reach the
  answer as `[API key]`.
- [ ] A model call that fails after the first attempt answers the error and the tokens of both calls.
- [ ] `TestBindingNames` passes.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — the method `Edit` of `AIService`, and its wire types `editRequest`,
  `proposal`, `usage` and `failedEdit`, beside the other methods and wire types of the service
- `internal/desktop/ai_service_test.go` — the group `edit` in `TestAIService`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:110-156`
- `internal/desktop/ai_service.go:175-225`
- `internal/desktop/ai_service.go:36-54`
- `internal/desktop/ai_service.go:267-296`
- `internal/desktop/ai_service_test.go:301-316`
- `internal/desktop/ai_service_test.go:557-586` — `testing/synctest` for the deadline and the cancel; the
  design names no clock
- `internal/desktop/ai_service_test.go:589-630`
- `internal/desktop/ai_service_test.go:1033-1043`
- `tasks/learnings.md:1918-1937`
- `tasks/learnings.md:1974-1979`

**Testable:** Yes

**Certainty:** medium — `CheckSettings` (`internal/desktop/ai_service.go:110-156`) connects, calls a model
under a deadline and answers JSON, but no method yet resolves the saved configuration for a model call or
answers tokens beside an error.

**Blast radius:** high — credential handling: the method resolves the API key and sends the model source to
the provider, and an answer that holds the key gives it to the page.

**Verification:** `task build:wasm`, then `task test:unit` and `task test:race`

**Depends on:** Task 5

## Summary

- Six tasks. The comparison of two checks comes first (Task 1), because the loop (Task 2) and the proposal
  (Task 5) both use it. The diff (Task 3) and the grounding (Task 4) stand alone. The proposal joins them
  (Task 5), and the service answers it to the page (Task 6).
- Task 3 is `low` certainty: no line diff exists in the repository. Tasks 5 and 6 have a high blast radius:
  the prompt decides what leaves the machine, and the service resolves the API key and must keep it out of
  each answer.
- The criteria covered: the check against the text before the change (Tasks 1, 2 and 5), and the model
  call, the repair loop and the check in the Go process with no key in the answer (Tasks 5 and 6).
