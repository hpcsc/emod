# `emod ai specs` prints the suggested rejection specs of a file as a diff

## Contents
1. Task 1: Add `emod ai specs`, and stop before any call when nothing can be asked
2. Task 2: Print each slice and each attempt while the calls run
3. Task 3: Print the diff, the number of suggestions and the tokens, and leave the file as it is
4. Task 4: Run `emod ai specs` end to end through a stand-in provider
5. Task 5: Document `emod ai specs` and the data that each of its calls sends

## Story Reference

`user-stories/spec-suggestions.md` → **US-002: Suggest rejection specs for each slice** (goals G1 to G5 of
`docs/proposals/ai/05-spec-suggestions.md`). The interface of the command is in section "Interface" of the
proposal (`docs/proposals/ai/05-spec-suggestions.md:239-263`), and its output in the worked example
(`:315-347`).

This change adds the command `emod ai specs <file>`. It finds the rejection gaps of each slice, asks the
language model for the specs that close them through `suggest.Specs` of `internal/ai/suggest`, prints a line for
each slice and for each attempt, then the diff of the specs of each slice that converged, the number of
suggestions and the tokens. It never changes the file. The README and the AI page of the docs describe it, with
the data that each of its calls sends.

The criteria of the story that this change satisfies:

- emod sends one call to the language model for each slice with a gap, and prints the name of the slice and its
  number of gaps. `--slice <name>`, which the user can give more than one time, limits the calls to those
  slices. A `--slice` name that the model does not declare stops the command with exit code 1 before any call. A
  model with no gap gets no call: emod says so and exits with code 0. `--effort` sets the effort of the calls.
  With no `--effort`, the effort comes from `EMOD_AI_EFFORT`, and its default is `medium`.
- `--attempts <n>` limits the attempts for each slice, and its default is 3. A slice that does not converge gets
  no suggestion: emod prints the diagnostics of its last attempt, and the other slices still get their
  suggestions. The exit code is 1 when a slice does not converge, and 0 when each slice converges.
- emod prints the diff, the number of suggestions and the tokens of the calls, and does not change the file. With
  no AI configured, the command prints the setup steps of `emod ai` and exits with code 0. A file that does not
  parse stops the command with its parse diagnostics and exit code 1, before any call. For a language model
  outside the tested tier, the output shows the notice that `emod ai` shows.
- The README lists `emod ai specs`. The AI page of the docs describes the command, and its section on the data
  that leaves the machine lists what each call sends: the source and the description of the slice, its gaps, each
  invariant in scope with its statement, the declared fields of each event and command that the slice can name,
  the boundary, the tags of each event in a DCB context, and the specs that the slice already has.

It also gives the output halves of two criteria whose behaviour lives in `suggest.Specs`: the line of each
attempt, for example `attempt 1: closes 2 gaps, adds no diagnostic`, and the formatted file whose diff, on a
formatted file, holds only the new `spec` blocks.

How this change reads the criteria, where the story does not settle them:

- **The order of the checks.** As `emod ai` does, the command reads the AI configuration first: with no AI
  configured, it prints the setup steps and exits with code 0, whatever the file holds. Then it reads the file: a
  missing file or a file that does not parse exits with code 1 and its diagnostics. Then `suggest.Specs` refuses
  an unknown `--slice` name, or answers no slice for a model with no gap. Each of these comes before any call.
  So a file that does not parse, with no AI configured, gets the setup steps and exit code 0.
- **The effort.** `--effort` wins over `--ai-effort`, `EMOD_AI_EFFORT` and the config file, and the default stays
  `medium`. The command passes the value of `--effort` to `config.Load` in the place of `--ai-effort`, so a value
  that is not a level stops the command with the error of the configuration and exit code 1, before any call.
- **`--slice`.** A repeated string flag. A name that holds a comma stays one name.
- **`--attempts`.** An integer with the default 3; a value below 1 stops the command with exit code 1 before any
  call.
- **The output.** For each slice with a gap, `slice "<name>": <n> gaps`, then one indented line for each attempt:
  `attempt <n>: closes <k> gaps, adds no diagnostic`, or `adds <m> diagnostics`, or the reason of an unusable
  answer. A slice that does not converge prints the diagnostics of its last attempt, one on each line. Then the
  diff of `Result.Diff`, then `<n> suggestions.`, then the token line of `emod ai`
  (`Tokens: <in> input, <out> output`). One gap, one diagnostic and one suggestion take the singular.
- **The exit code of a slice that does not converge.** 1, with a message on stderr that names the number of
  slices that did not converge, after the diff of the others and the tokens.
- **The docs guard.** The README and `site/content/docs/ai.md` hold tokens that a test can read: the command
  name, its three flags, and the items of what each call sends. The guard lives beside the command, in
  `internal/cli/ai_specs_test.go`, and reads the paragraph of the command in the section on the data that leaves
  the machine.

## Boundaries

**Out of scope:**
- A write of the file: no flag of this command writes it, and the output does not end with a line that offers
  one.
- A JSON output of the command: it prints text only.
- Gaps of any kind other than the rejection gaps.
- The settings lines that `emod ai` and `emod ai status` print: this command prints only the tier notice.
- A deadline of its own: the calls run until they end, as the calls of `emod ai` do.
- The desktop app, the MCP server and `internal/desktop/ai_guide_test.go`.
- A change to `suggest.Specs`, to the repair loop or to an adapter.

**Deferred:** Writing the suggestions into the file, the JSON output, and the gaps of commands, outcome events,
views and automations.

## Codebase Context

- **The AI command.** `RunAI` (`internal/cli/ai.go:60-105`) loads the configuration, prints `aiSetup`
  (`ai.go:13-23`) and returns nil when AI is not configured, prints `cfg.TestedTierNotice()`, connects, and ends
  with `printTokens` (`ai.go:154-156`) and a `LintError` with exit code 1 when the loop did not converge.
  `diagnosticCount` (`ai.go:120-125`) takes the singular for one.
- **Registration.** The command `ai` and its subcommand `status` (`internal/cli/app.go:352-373`) take the
  configuration from `aiConfigLoader` (`app.go:47-57`), which reads the `--ai-*` flags; an action is one line,
  `reportExitError(RunX(...))`. No command of the app declares a repeated or an integer flag yet.
- **The file.** `parseModelFile` (`internal/cli/parse.go:33-45`) gives the missing-file error and the parse
  diagnostics as a `LintError` with exit code 1 (`tasks/learnings.md:96-100`).
- **Tests.** `internal/cli/ai_test.go` holds `configLoader`, `connectTo` and `usedAnswer` (`:106-125`),
  `captureStdout` (`internal/cli/lint_test.go:935-954`), and the stand-in gateways `apiGateway` and `chatGateway`
  (`ai_test.go:127-212`), which record each request body for an end-to-end run offline
  (`tasks/learnings.md:1408-1413`). The group `round trip` (`ai_test.go:555-729`) runs `RunAI` with a fake model
  and through a gateway; the group `not configured` (`ai_test.go:213-265`) runs `emod ai` through `NewApp`.
- **The docs.** `README.md:91-106` lists each command in a table. `site/content/docs/ai.md` lists the commands
  that use AI (`:10-17`), describes `emod ai` with its output and exit codes (`:180-211`), and has the section
  "Data that leaves your machine" (`:411-433`). `internal/desktop/ai_guide_test.go:66-76` and `:109-116` guard
  the paragraphs of that section with tokens.
- **The suggestions.** `suggest.Specs`, `suggest.Request`, `suggest.Result`, `suggest.SliceResult`, `suggest.Attempt`,
  `suggest.WithProgress` and `suggest.ErrUnknownSlice` of `internal/ai/suggest`, and the fixture
  `test.SpecGapLibraryLending`, the library model of the worked example, give the suggestions and their data.

## Tasks

### Task 1: Add `emod ai specs`, and stop before any call when nothing can be asked

**Behavior:** The command `ai` gains the subcommand `specs <file>` with `--slice` (repeated), `--attempts`
(default 3) and `--effort`. `RunAISpecs` loads the configuration, with `--effort` in the place of `--ai-effort`:
with no AI configured it prints the setup steps of `emod ai` and returns nil. Otherwise it reads and parses the
file, refuses an `--attempts` below 1, connects, and calls `suggest.Specs`. An unknown `--slice` name exits with
code 1 and names the slice; a model with no gap prints that the file has no rejection gap and exits with code 0.
None of these makes a model call.

**Acceptance Criteria:**
- [x] `emod ai specs <file>` with no AI setting prints the setup steps of `emod ai`, exits with code 0 and connects
  to no model.
- [x] A missing file argument, a file that does not exist, and a file that does not parse each exit with code 1,
  with the message of `parseModelFile` or the parse diagnostics, and send no request.
- [x] `--slice` with a name that the model does not declare exits with code 1, names the slice, and sends no
  request.
- [x] A model with no rejection gap prints one line that says so, exits with code 0, and sends no request; so does
  `--slice` with a slice that has no gap.
- [x] `--attempts 0` exits with code 1 and sends no request; `--effort` with a value that is not a level exits
  with code 1, names the effort, and sends no request.
- [x] `emod ai specs --help` lists the three flags, and `--slice "Borrow a Copy, Again"` reaches `suggest.Specs`
  as one name.
- [x] The leaves that run `emod ai specs` through `NewApp` are unit leaves, so `clerk mutants` reaches the entry of
  `app.go`.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — new; `RunAISpecs` up to the call of `suggest.Specs`
- `internal/cli/ai_specs_test.go` — new; `TestAISpecs` with groups for the refusals before any call
- `internal/cli/app.go` — the subcommand `specs`, its flags, and the configuration with `--effort`

**Patterns to Follow:**
- `internal/cli/ai.go:60-105`
- `internal/cli/app.go:47-57`
- `internal/cli/app.go:352-373`
- `internal/cli/parse.go:33-45`
- `internal/cli/ai_test.go:106-125`
- `internal/cli/ai_test.go:213-265`
- `tasks/learnings.md:6-9`
- `tasks/learnings.md:91-100`
- `tasks/learnings.md:1464-1469`
- `tasks/learnings.md:1730-1735`

**Testable:** Yes — through `cli.RunAISpecs` with `configLoader` and `connectTo`, and through `cli.NewApp` with a
scratch HOME and no AI setting.

**Certainty:** high — `RunAI` (`internal/cli/ai.go:60-105`) has each step up to the call, and the subcommand
`status` (`internal/cli/app.go:365-372`) shows the registration under `ai`.

**Blast radius:** low — the command reads the configuration and the file, and this task makes no model call and
writes nothing.

**Verification:** `mise exec -- task build:wasm` once, then `go test -tags unit ./internal/cli/...`

**Depends on:** None

### Task 2: Print each slice and each attempt while the calls run

**Behavior:** `RunAISpecs` prints the tier notice of `emod ai` for a model outside the tested tier, then, through
`suggest.WithProgress`, the line `slice "<name>": <n> gaps` before the first attempt of each slice, and an indented
line for each attempt: the gaps that it closes and the diagnostics that it adds, or the reason of an unusable
answer. It passes `--slice` to `suggest.Request.Slices`, `--attempts` to `suggest.Request.MaxAttemptsPerSlice`,
and the effort of the configuration to `suggest.Specs`.

**Acceptance Criteria:**
- [ ] For `test.SpecGapLibraryLending` and the answer of the worked example, the output holds
  `slice "Borrow a Copy": 2 gaps` followed by `  attempt 1: closes 2 gaps, adds no diagnostic`.
- [ ] An answer that closes one gap and adds a warning prints `closes 1 gap, adds 1 diagnostic`, and an unusable
  answer prints its reason.
- [ ] For a model with gaps in two slices, the output holds the line of each slice before the lines of its
  attempts, and `--slice` with one of them prints only that slice and sends only its requests.
- [ ] `--effort high` sends the effort high in each request; with no `--effort`, `EMOD_AI_EFFORT=low` sends low;
  with neither, each request has medium.
- [ ] `--attempts 2` sends at most two requests for a slice whose answers never converge.
- [ ] With the `openai` provider, the output holds the notice of the tested tier that `emod ai` prints.
- [ ] The leaves compare the lines of a slice and of its attempts as whole lines.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the progress lines, the notice, and the request of `suggest.Specs`
- `internal/cli/ai_specs_test.go` — a group for the calls

**Patterns to Follow:**
- `internal/cli/ai.go:107-125`
- `internal/cli/ai_test.go:555-600`
- `internal/cli/lint_test.go:935-954`
- `internal/ai/edit/edit_test.go:415-452`
- `tasks/learnings.md:438-442`
- `task:1`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.NewFake` and `captureStdout`, reading the requests of the
fake.

**Certainty:** high — `printAttempt` (`internal/cli/ai.go:107-118`) prints the attempts of `emod ai`, and the
group `round trip` (`internal/cli/ai_test.go:555-600`) pins them as whole lines.

**Blast radius:** high — this task makes the command send the source of a slice of the user's model, with the
API key, to the host of the provider.

**Verification:** `go test -tags unit ./internal/cli/...`

**Depends on:** Task 1

### Task 3: Print the diff, the number of suggestions and the tokens, and leave the file as it is

**Behavior:** After the calls, `RunAISpecs` prints the diagnostics of the last attempt of each slice that did not
converge, the diff of `Result.Diff`, `<n> suggestions.` and the token line of `emod ai`. It never writes the file.
It exits with code 1 when a slice did not converge, with a message that names how many, and with code 0 when each
slice converged.

**Acceptance Criteria:**
- [ ] For `test.SpecGapLibraryLending` written to a file and the answer of the worked example, the output holds
  the diff whose added lines are the two spec blocks of the worked example and which removes no line, then
  `2 suggestions.`, then the token line with the sum of the calls; the exit code is 0.
- [ ] The file holds the same bytes after the command as before, also when every slice converges.
- [ ] When one of two slices does not converge, the output holds the diagnostics of its last attempt, one on each
  line with the path of the file, and the diff of the other slice; the exit code is 1, and stderr names one slice
  that did not converge.
- [ ] When no slice converges, the output holds no diff and `0 suggestions.`, and the exit code is 1.
- [ ] A model call that fails prints the tokens spent before it and exits with code 1 with its error.
- [ ] One suggestion takes the singular.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the diagnostics, the diff, the count, the tokens and the exit code
- `internal/cli/ai_specs_test.go` — a group for the result

**Patterns to Follow:**
- `internal/cli/ai.go:85-105`
- `internal/cli/ai.go:154-156`
- `internal/cli/ai_test.go:623-704`
- `docs/proposals/ai/05-spec-suggestions.md:319-347`
- `tasks/learnings.md:6-9`
- `tasks/learnings.md:2126-2131`
- `task:2`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.NewFake`, `captureStdout`, and the bytes of the file in
`t.TempDir` read before and after.

**Certainty:** high — `RunAI` (`internal/cli/ai.go:85-105`) prints the diagnostics of a loop that did not converge,
the tokens and exit code 1, and `internal/cli/ai_test.go:623-704` pins them.

**Blast radius:** high — the exit code and the promise that the file does not change are what a script and a
person rely on while the command offers no write.

**Verification:** `go test -tags unit ./internal/cli/...`

**Depends on:** Task 2

### Task 4: Run `emod ai specs` end to end through a stand-in provider

**Behavior:** Leaves run `emod ai specs` through `cli.NewApp` with `--ai-endpoint` pointed at the stand-in gateways
of `internal/cli/ai_test.go`, with the real adapters, the configuration, the repair loop and the output, and no
network. They read each request body that the gateway records.

**Acceptance Criteria:**
- [ ] Through `apiGateway` (the Anthropic Messages API), a run on `test.SpecGapLibraryLending` sends one request,
  whose body holds the schema of the slice as its output format and the effort of `--effort`, and prints the diff
  of the two specs and exit code 0.
- [ ] Through `chatGateway` (the OpenAI chat API), the same run sends the schema as `response_format` and prints
  the notice of the tested tier.
- [ ] A gateway whose first answer does not conform to the schema and whose second answers the worked example
  makes the slice converge at attempt 2, and the second request holds the reason.
- [ ] The user turn of the request holds the lines of "Borrow a Copy" and no line of a spec of "Reserve a Copy".

**Affected Files/Modules:**
- `internal/cli/ai_specs_test.go` — a group for a run through the gateways

**Patterns to Follow:**
- `internal/cli/ai_test.go:127-212`
- `internal/cli/ai_test.go:338-388`
- `internal/cli/ai_test.go:705-729`
- `tasks/learnings.md:1408-1413`
- `tasks/learnings.md:1436-1441`
- `task:3`

**Testable:** Yes — through `cli.NewApp` and the stand-in gateways, offline.

**Certainty:** high — `emod ai` already runs end to end through both gateways
(`internal/cli/ai_test.go:338-388`, `:705-729`).

**Blast radius:** low — leaves of a test only; no production code changes. They pin what leaves the machine for
each provider.

**Verification:** `go test -tags unit ./internal/cli/...`. Manual, for the user, and not a criterion that a run
closes (it needs the user's credentials and spends tokens): `emod ai specs` on a copy of the worked example with
the configured provider shows a diff of two rejection specs.

**Depends on:** Task 3

### Task 5: Document `emod ai specs` and the data that each of its calls sends

**Behavior:** The README lists `emod ai specs` in its table of commands. `site/content/docs/ai.md` lists it among
the commands that use AI, describes it in a section of its own with its flags, an example of its output and its
exit codes, and states in "Data that leaves your machine" what each call sends. A test in
`internal/cli/ai_specs_test.go` guards the tokens of that prose.

**Acceptance Criteria:**
- [ ] The README row of `emod ai specs` names the command; the guard fails when the row is removed.
- [ ] The section of the command in `site/content/docs/ai.md` names `--slice`, `--attempts` and `--effort` as
  `app.go` declares them, says that the command never changes the file, and gives the exit codes 0 and 1 with
  their cases.
- [ ] The paragraph of `emod ai specs` in "Data that leaves your machine" names each item that a call sends: the
  source and the description of the slice, its gaps, each invariant in scope with its statement, the declared
  fields of each event and command that the slice can name, the boundary, the tags of each event in a DCB
  context, the specs that the slice already has, and, after a failed attempt, each earlier answer and its
  diagnostics.
- [ ] The guard reads that paragraph by its own opening, not the whole page, and fails when one item is removed
  from it.
- [ ] The table of the commands that use AI names `emod ai specs`, and its introduction no longer counts two
  commands.
- [ ] Each fenced `emod` block that the change adds passes `oracle.Check`, or the example uses a plain fence.

**Affected Files/Modules:**
- `README.md` — the row of `emod ai specs`
- `site/content/docs/ai.md` — the command in the table, its section, and its paragraph on the data that leaves
  the machine
- `internal/cli/ai_specs_test.go` — a group for the docs

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:66-76`
- `internal/desktop/ai_guide_test.go:109-116`
- `site/content/docs/ai.md:180-211`
- `site/content/docs/ai.md:411-433`
- `README.md:91-106`
- `tasks/learnings.md:468-472`
- `tasks/learnings.md:1132-1137`
- `tasks/learnings.md:1166-1171`
- `task:4`

**Testable:** Yes — a guard over the tokens of the README and of the AI page, read from the disk.

**Certainty:** high — `internal/desktop/ai_guide_test.go:66-76` guards the paragraph of the data section that a
change by instruction sends in the same way.

**Blast radius:** high — the paragraph states what leaves the machine, which a user reads before turning the
command on.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test`.

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the command and each stop before a call first (Task 1); then the calls and their progress (Task 2); then
  the result and the exit codes (Task 3); then the run through the real adapters, offline (Task 4); then the
  docs (Task 5). Each task leaves the suite green.
- Criteria: the calls for each slice, `--slice`, `--effort` and a model with no gap, in Tasks 1 and 2; `--attempts`,
  a slice that does not converge and the exit codes, in Tasks 1 to 3; the diff, the count, the tokens, the file
  that does not change, the setup steps, the parse diagnostics and the tier notice, in Tasks 1 to 3; the README
  and the AI page, in Task 5. Task 4 shows the schema and the effort on the wire of each provider.
- Five tasks on five files, because the command reuses the setup text, the token line and the stand-in gateways
  of `emod ai`; under five, the docs or the run through the gateways would fold into the result task and leave a
  task with two reasons to fail.
- Certainty: high for each task: `emod ai` is the precedent of each step.
- Blast radius: high for Tasks 2, 3 and 5: Task 2 makes the command send the source of a slice of the user's model
  to the provider with the API key, Task 3 holds the promise that the file does not change, and Task 5 states what
  leaves the machine. Low for Task 1, which makes no call, and for Task 4, which adds leaves of a test only.
