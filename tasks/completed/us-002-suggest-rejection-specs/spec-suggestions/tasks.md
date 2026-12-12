# Spec suggestions give each slice with a rejection gap the specs of the language model that close its gaps with no new diagnostic

## Contents
1. Task 1: Check the file that a structured answer assembles into
2. Task 2: Count an answer that cannot be assembled, or that does not conform to the schema, as a failed attempt
3. Task 3: Ask the language model for the specs of a slice in the answer schema of its gaps
4. Task 4: Refuse an answer that names an element outside its gap
5. Task 5: Send the slice, its gaps and each declaration that they name in the prompt
6. Task 6: Suggest specs for every slice with a gap, keeping the specs of each slice that converges

## Story Reference

`user-stories/spec-suggestions.md` → **US-002: Suggest rejection specs for each slice** (goals G1 to G5 of
`docs/proposals/ai/05-spec-suggestions.md`). The design is in the sections "2. The structured call" and "3.
Render, insert and check" of the proposal (`docs/proposals/ai/05-spec-suggestions.md:105-198`), and in Phases 3
and 4 of its implementation plan (`:411-418`).

This change adds `repair.WithAssemble` to the repair loop, and the package `internal/ai/specs` with
`specs.Suggest`. For each slice with a rejection gap, `Suggest` asks the language model for a structured answer
in a JSON Schema whose enums hold only the names that the gaps allow. emod writes each `spec` block from the
answer: it adds the specs to their slice and prints the whole file with `formatter.Format`. The check of that
file decides: a slice converges when the file adds no diagnostic to the diagnostics that the source had before
the call, and keeps no finding that its gaps carry. A desktop service can call `Suggest`; the command that
prints the result is not part of this change.

The criteria of the story that this change satisfies:

- Each suggestion names only elements that the model declares. `when` names the command of its gap,
  `then = rejected(...)` names an invariant in the scope of the command, and each `given` event is in the
  boundary of the command. An answer that names another element is a failed attempt.
- Each payload states only fields that its event or command declares, and each literal conforms to the declared
  type of its field. In a DCB context, a `given` payload whose tagged field states a value other than the `when`
  payload adds a `spec/given-outside-boundary` finding. An answer that breaks one of these conditions is a failed
  attempt, and emod sends its diagnostics to the language model in the next attempt.
- emod writes each `spec` block from the structured answer: it adds the specs to their slice and prints the file
  in the form of `emod fmt`. The language model never writes `.emod` text into the result. On a formatted file,
  the diff holds only the new `spec` blocks.
- A slice converges when the check of its result reports no diagnostic that the file did not have before the
  call, and no finding that its gaps carry. emod compares the diagnostics by rule name and message. A diagnostic
  that the file had before the call does not stop a slice.

It also gives the halves of two criteria that live below the command: one call for each slice with a gap, only
for the slices that `Request.Slices` names, and an error for a slice name that the model does not declare, before
any call; and a slice that does not converge gets no suggestion while the other slices get theirs.

How this change reads the criteria, where the story does not settle them:

- **The repair option.** `repair.WithAssemble(assemble)` gives the text of each answer to `assemble`, and the
  loop checks the source that `assemble` answers. `Outcome.Source` is that source. The feedback of a failed
  attempt asks for a corrected answer in the form of the request, not for emod source, whatever the order of
  `WithAssemble` and `WithBaseline`. Without `WithAssemble`, the loop does what it does today.
- **The baseline and the gaps.** `Suggest` gives `repair.WithBaseline` the diagnostics of the source without the
  findings of the gaps of the slice. A finding that a suggestion leaves open is then a diagnostic that the
  baseline does not hold, so the loop sends it back, and only a file that closes each gap and adds nothing
  converges. `diagnostic.Added` compares by rule name, message and severity, so the lines may move.
- **A refused answer.** An error of `assemble` makes a failed attempt whose one diagnostic holds the reason. By the
  assumption of the stories file, an answer that does not conform to the schema is a failed attempt too:
  `schema.Output.Check` wraps `schema.ErrNotConforming`, and under `WithAssemble` the loop counts a model error
  that wraps it as a failed attempt whose reason the next request sends. The adapters answer no text with that
  error today, so the next request replays an empty answer, which the Anthropic adapter sends as `(empty)`. Any
  other model error still stops the loop.
- **The schema of a slice.** An object with the key `specs`: a list of objects with `gap` (the index of a gap of
  the slice, as an integer enum), `name`, `given`, `when` and `then`. `given` is a list whose items are one of the
  events of the boundaries of the gaps; `when` is one of the commands of the gaps; each names itself by an enum
  of one name and has a `payload` object with each declared field of that element. `then` is an object with the
  key `rejected`, an enum of the invariants of the gaps. A payload field is a string for the types `string`,
  `date`, `timestamp` and `uuid`, an integer for `int`, a number for `decimal`, a boolean for `bool`, any of the
  three for a domain type, and null for a field that the spec leaves out. Each object allows no other property
  and requires each property that it lists, and the schema holds no length or numeric bound, as the Anthropic
  structured output and the OpenAI strict mode need.
- **What the render refuses, and what the check reports.** The schema is per slice, so the render checks what
  depends on the gap: a gap number that the slice has, at most one spec for each gap, the command of the gap
  in `when`, an invariant of the gap in `rejected`, each `given` event in the boundary of the gap, a spec name
  that is not empty, and a payload value that is a string, a number, a boolean or null. A gap that the answer
  gives no spec goes to the check, which reports the finding of the open gap, so the number of gaps that an
  attempt closes keeps its meaning. A name or a string with a double quote or a line break is written with
  the escapes of HCL, which the parser reads back unchanged. The fields and the literals of a payload go to
  the check: the validator reports a field that the element does not declare and a literal that the type does
  not allow, and `spec/given-outside-boundary` reports a tagged field that differs, so the next attempt sends
  those diagnostics.
- **The render.** A payload states its fields in the order that the element declares them. A number keeps the
  digits that the answer writes (`tasks/learnings.md:586-590`); null leaves the field out. Each spec goes to the
  end of its slice, where `emod fmt` writes specs.
- **The result.** `Result.Source` is the source with the specs of each slice that converged, printed with
  `formatter.Format`, and `Result.Diff` is `textdiff.Unified` of the source and that text. When no slice
  converges, both are empty. `SliceResult.Diagnostics` of a slice that did not converge holds the diagnostics of
  its last attempt: what it adds, the findings that it leaves open, or the reason of a refused answer.
- **The prompt.** The system prompt states what emod asks for: one spec for each gap, a history that breaks the
  invariant, values that agree across `given`, `when` and `then`, a short name in the words of the domain, and the
  description of each rule that a gap carries. The user turn holds the source of the slice as the file writes it,
  which holds its description and its specs; each gap with its command, its invariants and its findings; each
  invariant of the scope with its statement; the declaration of each command of the gaps and of each event of
  their boundaries as the file writes it, which holds their fields and, in a DCB context, their tags and the
  `decides_on` of the command; and the boundary of each gap.
- **A failed call.** A model call that fails with an error other than a non-conforming answer, or a cancelled
  context, stops `Suggest` with that error and the usage of each call so far. A slice that does not converge does
  not stop the other slices.
- **Two packages named specs.** The proposal names both `internal/specs` and `internal/ai/specs`. Inside
  `internal/ai/specs`, `specs.Gap` and `specs.Gaps` are the gap list, as `html/template` refers to
  `text/template` by the same name.

## Boundaries

**Out of scope:**
- Gaps of any kind other than the rejection gaps: a command with no spec, an outcome event with no spec, a view
  slice and an automation slice.
- The exception for the first specs of a model with no specs: there, each `spec/command-without-spec` finding
  that a suggestion causes is a new diagnostic and stops its slice.
- Any command, flag, output text or exit code: no file of `internal/cli` changes.
- Any write of a file: `Suggest` answers text and never writes.
- A check of the file that holds the specs of several slices together.
- A change to an `llm.Model` adapter, to `repair.WithBaseline`, or to what `repair.Generate` does without
  `WithAssemble`.
- The texts of the two errors of `schema.Output.Check`: they keep their words.
- A desktop binding, an MCP tool or an MCP prompt.

**Deferred:** Printing the suggestions as a diff with their tokens; writing them into the file; the JSON form of
the result; the suggestions of the desktop app.

## Codebase Context

- **The repair loop.** `repair.Generate` (`internal/llm/repair/repair.go:61-102`) sends the request, cuts the
  source out of the answer (`sourceOf`, `:116-122`), checks it (`check`, `:104-114`) and sends the failing
  diagnostics back with `checkFeedback` or `baselineFeedback` (`:135-155`). `WithBaseline` (`:51-58`) sets the
  `failing` and `feedback` of the private `options` (`:37-43`). Any model error ends the loop at `:79-83`. Its
  tests are `TestGenerate` (`internal/llm/repair/repair_test.go`), with the group `baseline` (`:322-420`) and the
  leaf that a non-conforming answer stops the loop (`:290-299`). `internal/llm/isolation_test.go:28-33` keeps the
  repair loop free of provider adapters.
- **The schema check.** `schema.Parse` and `Output.Check` (`internal/llm/schema/output.go:16-52`) answer "the
  structured output is not JSON" and "the structured output does not conform to the request schema"; both
  adapters call `Check` (`internal/llm/anthropic/adapter.go:107-131`, `internal/llm/openai/adapter.go:88-150`)
  and return its error with no text. `internal/llm/anthropic/adapter_test.go:246-317` tests a schema of the
  request and both errors.
- **A feature on the repair loop.** `edit.Propose` (`internal/ai/edit/edit.go:60-95`) runs `oracle.Run` for the
  baseline, `repair.Generate` with `WithBaseline` and `WithProgress`, and relabels the diagnostics with the file
  name (`:110-118`). Its tests drive `llm.NewFake` and read `Requests()` (`internal/ai/edit/edit_test.go:116-241`,
  `:325-414`).
- **The AST and its print.** `ast.Spec`, `ast.SpecElement`, `ast.PayloadField`, `ast.LiteralKind` and
  `ast.ThenRejected` (`internal/ast/ast.go:197-246`). `formatter.Format` writes specs last in a slice
  (`internal/formatter/formatter.go:85-130`, `:213-232`) and a literal by its kind (`:344-365`).
  `internal/pipeline/pipeline.go:138-170` parses a source, edits the AST and prints it. `textdiff.Unified`
  (`internal/textdiff/textdiff.go:17-28`) gives the diff.
- **The check of a payload.** The validator reports a payload field that the element does not declare and a
  literal that its type does not allow (`internal/validator/validator.go:537-679`), and a rejection spec in a
  slice with no command (`:458-483`). `spec/given-outside-boundary` reports a `given` outside the boundary or
  with a tagged field that differs (`internal/linter/linter.go:954-1056`).
- **The gap list.** `specs.Gaps` and `specs.Gap` of `internal/specs`, and the fixture
  `test.SpecGapLibraryLending`, the library model of the worked example, give the rejection gaps of each slice
  with their findings and their boundaries.

## Tasks

### Task 1: Check the file that a structured answer assembles into

**Behavior:** `repair.WithAssemble(assemble)` makes `repair.Generate` give the text of each answer to `assemble`
and check the source that `assemble` answers, in place of a source cut out of the answer. `Outcome.Source` is the
assembled source. With `WithBaseline` too, the assembled source is compared with the baseline. The feedback of a
failed attempt holds each failing diagnostic and asks for a corrected answer in the form of the request, with
either order of the two options.

**Acceptance Criteria:**
- [x] An answer whose assembled source passes the check converges at attempt 1, and `Outcome.Source` is the
  assembled source and not the text of the answer.
- [x] An answer whose assembled source adds a diagnostic to the baseline goes back to the model with that
  diagnostic, and a second answer whose assembled source adds none converges at attempt 2.
- [x] Answers whose assembled sources each add a diagnostic do not converge within the bound, and
  `Outcome.Diagnostics` holds what the last assembled source adds.
- [x] `assemble` gets the text of each answer as the model answers it, with a fence or without one.
- [x] The feedback holds each failing diagnostic as `diagnostic.String` writes it, and the next request holds the
  same feedback with `WithAssemble` before `WithBaseline` and after it.
- [x] The schema and the effort of the request are on each request of the loop.
- [x] Without `WithAssemble`, each leaf of `TestGenerate` passes with no change to its expected values.

**Affected Files/Modules:**
- `internal/llm/repair/repair.go` — `WithAssemble`, and the assembled source in the check, the outcome and the
  feedback
- `internal/llm/repair/repair_test.go` — a group `assemble` in `TestGenerate`

**Patterns to Follow:**
- `internal/llm/repair/repair.go:37-58`
- `internal/llm/repair/repair.go:61-102`
- `internal/llm/repair/repair.go:135-155`
- `internal/llm/repair/repair_test.go:322-420`
- `docs/proposals/ai/05-spec-suggestions.md:160-198`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2057-2069`

**Testable:** Yes — through `repair.Generate` with `llm.NewFake` and an `assemble` written in the test.

**Certainty:** high — `WithBaseline` (`internal/llm/repair/repair.go:51-58`) sets the parts of `options` that the
new option sets, and the group `baseline` (`repair_test.go:322-420`) has the shape of the three cases.

**Blast radius:** low — an option that no caller passes yet; the loop without it does not change.

**Verification:** `go test -tags unit ./internal/llm/...`

**Depends on:** None

### Task 2: Count an answer that cannot be assembled, or that does not conform to the schema, as a failed attempt

**Behavior:** An error of `assemble` makes the attempt fail with one diagnostic that holds the error text, with no
rule name, and the next request sends the answer and that reason. `schema.Output.Check` wraps the new
`schema.ErrNotConforming` in both of its errors and keeps their texts. Under `WithAssemble`, a model error that
wraps `schema.ErrNotConforming` is a failed attempt: its usage counts, and the next request sends the text that
the call answered and the reason. Without `WithAssemble`, that error stops the loop, as today; any other model
error stops the loop in both cases.

**Acceptance Criteria:**
- [x] An answer that `assemble` refuses fails its attempt with one diagnostic that holds the error text and no rule
  name; the next request holds the reason; a next answer that assembles and passes converges at attempt 2.
- [x] `Check` of text that is not JSON, and of JSON that breaks the schema, each answer an error that
  `errors.Is` `schema.ErrNotConforming` and that still holds "is not JSON" or "does not conform to the request
  schema".
- [x] Under `WithAssemble`, a model whose first call answers an error that wraps `schema.ErrNotConforming` and
  whose second answers a passing answer converges at attempt 2; the usage holds both calls, and the second
  request holds the reason.
- [x] Under `WithAssemble`, non-conforming answers on every call do not converge within the bound, and
  `Outcome.Diagnostics` holds the reason of the last.
- [x] Without `WithAssemble`, the same error stops the loop with that error and the usage of the call.
- [x] An error that does not wrap `schema.ErrNotConforming` stops the loop under `WithAssemble` too.
- [x] `TestIsolation` of `internal/llm` passes: the repair loop reaches no provider adapter.

**Affected Files/Modules:**
- `internal/llm/repair/repair.go` — a refused answer and a non-conforming answer as a failed attempt
- `internal/llm/repair/repair_test.go` — leaves in the group `assemble`, and a model of the test that fails once
- `internal/llm/schema/output.go` — `ErrNotConforming`, wrapped by both errors of `Check`
- `internal/llm/schema/output_test.go` — new; `TestOutput` with a group for `Check`

**Patterns to Follow:**
- `internal/llm/repair/repair.go:104-114`
- `internal/llm/repair/repair_test.go:277-320`
- `internal/llm/schema/output.go:16-52`
- `internal/llm/anthropic/adapter_test.go:246-317`
- `internal/llm/isolation_test.go:20-40`
- `user-stories/spec-suggestions.md:350-352`
- `tasks/learnings.md:1401-1406`
- `task:1`

**Testable:** Yes — through `repair.Generate` with `llm.NewFake` and a model type of the test, and through
`schema.Parse` and `Output.Check`.

**Certainty:** high — `check` (`internal/llm/repair/repair.go:104-114`) already makes a failed attempt with one
diagnostic for an answer with no source, and the adapter tests (`internal/llm/anthropic/adapter_test.go:293-317`)
reach both errors of `Check`.

**Blast radius:** low — the errors keep their texts, and the loop changes only under the new option.

**Verification:** `go test -tags unit ./internal/llm/...`

**Depends on:** Task 1

### Task 3: Ask the language model for the specs of a slice in the answer schema of its gaps

**Behavior:** `specs.Suggest(ctx, model, effort, request)` parses `Request.Source` with `oracle.Run`, takes the
gaps of `specs.Gaps`, and for each slice with a gap runs `repair.Generate` with a system prompt and a user turn
that name the slice and its gaps, the schema of the answer of the slice, the effort, `Request.Attempts`,
`WithBaseline` of the diagnostics of the source without the findings of the gaps of the slice, and `WithAssemble`
of an assemble that renders the specs of the answer, adds them to the end of the slice in a new parse of the
source, and prints the file with `formatter.Format`. `Result` holds a `SliceResult` for each slice with a gap,
the source with the specs of each slice that converged, its diff, and the usage.

**Acceptance Criteria:**
- [x] For `test.SpecGapLibraryLending`, the answer of the worked example (the two rejection specs of the
  proposal, as JSON in the schema) converges at attempt 1 with one request; the `SliceResult` of "Borrow a Copy"
  holds the two specs.
- [x] `Result.Source` is the fixture as `formatter.Format` prints it with the two spec blocks of the worked
  example at the end of "Borrow a Copy", written out in the test; `Result.Diff` holds only added lines.
- [x] The schema of the request is read by `schema.Parse`; `Check` passes the answer of the worked example, and
  fails an answer whose `when` names `ReserveCopy`, whose `rejected` names an invariant of no gap, whose `given`
  names an event of no boundary, whose payload names a field that the element does not declare, or that holds a
  key that the form does not have.
- [x] Each object of the schema sets `additionalProperties` to false and lists each of its properties as
  required, and a walk of the schema finds no `maxItems`, `minItems`, `maxLength`, `minLength`, `minimum`,
  `maximum`, `exclusiveMinimum`, `exclusiveMaximum` or `multipleOf`.
- [x] In the schema, the payload field `dueOn` of type `date` takes a string or null, and `reservationId` of type
  `uuid` takes a string or null; a field of type `int` takes an integer or null.
- [x] A payload of the answer states its fields in the order that the element declares them, whatever the order
  of the answer; a number keeps the digits that the answer writes; a null leaves the field out.
- [x] An answer whose specs close one gap of the two does not converge within the bound; the `SliceResult` holds
  no spec, its diagnostics hold the finding of the open gap, and `Result.Source` and `Result.Diff` are empty.
- [x] For a source that already has a finding outside the gaps, an answer that closes both gaps converges at
  attempt 1.
- [x] Each request holds the effort given and the schema of the slice.

**Affected Files/Modules:**
- `internal/ai/specs/suggest.go` — new; `Request`, `Result`, `SliceResult`, `Suggest`
- `internal/ai/specs/answer.go` — new; the schema of the answer of a slice, and the render of an answer into specs
- `internal/ai/specs/prompt.go` — new; a system prompt and a user turn that name the slice and its gaps
- `internal/ai/specs/suggest_test.go` — new; `TestSuggest` with groups for the schema and for the result

**Patterns to Follow:**
- `internal/ai/edit/edit.go:60-95`
- `internal/ai/edit/edit.go:110-118`
- `internal/ai/edit/edit_test.go:116-241`
- `internal/pipeline/pipeline.go:138-170`
- `internal/formatter/formatter.go:213-232`
- `internal/formatter/formatter.go:344-365`
- `internal/ast/ast.go:197-246`
- `internal/llm/anthropic/adapter_test.go:246-256`
- `internal/textdiff/textdiff.go:17-28`
- `docs/proposals/ai/05-spec-suggestions.md:117-146`
- `docs/proposals/ai/05-spec-suggestions.md:319-343`
- `tasks/learnings.md:36-40`
- `tasks/learnings.md:586-590`
- `task:2`

**Testable:** Yes — through `specs.Suggest` with `llm.NewFake` and canned JSON answers, reading the schema of each
request with `schema.Parse`.

**Certainty:** medium — `edit.Propose` (`internal/ai/edit/edit.go:60-95`) is the feature on the repair loop and
`internal/pipeline/pipeline.go:138-170` prints an edited AST; no feature sends a schema yet, and only a live call
shows that a provider accepts the schema of a slice.

**Blast radius:** low — a new package that no surface calls; it reads text and writes no file.

**Verification:** `go test -tags unit ./internal/ai/... ./internal/llm/...`, and `gofmt -l internal/ai/specs`
prints nothing. Manual, for the user, and not a criterion that a run closes (it needs the user's credentials and
spends tokens): one live call of `specs.Suggest` on `test.SpecGapLibraryLending` through `config.Load` and
`provider.Connect`, in a scratch program outside the repository, shows that the configured provider accepts the
schema.

**Depends on:** Task 2

### Task 4: Refuse an answer that names an element outside its gap

**Behavior:** `answer.specsFor` refuses an answer, before the check, that gives a gap two specs, names a gap that the
slice does not have, names in `when` a command other than the command of its gap, names in `rejected` an
invariant that its gap does not hold, names in `given` an event outside the boundary of its gap, holds a spec
with no name, or holds a payload value that is an object or a list. The reason names the spec and the element.
A gap that the answer gives no spec goes to the check, which reports the finding of the open gap. A spec name or
a string with a double quote or a line break is written with the escapes of HCL. The fields and the literals of
a payload go to the check, and its diagnostics go back to the language model.

**Acceptance Criteria:**
- [x] Each case of refusal fails its attempt with the reason, which names the spec and the element; the next
  request holds the reason, and a valid next answer converges at attempt 2.
- [x] A `given` event that the model declares in another aggregate is refused as outside the boundary.
- [x] A payload field that the element does not declare, and a literal that the declared type does not allow
  (`dueOn = "next week"` for a `date`, a `reservationId` that is not a canonical UUID), are not refused: the
  validator's diagnostic is added, the next request holds it, and a valid next answer converges at attempt 2.
- [x] In a DCB context, a `given` payload whose tagged field states a value other than the `when` payload adds a
  `spec/given-outside-boundary` finding, which the next request holds.
- [x] The leaves compare the added diagnostics as whole lines.

**Affected Files/Modules:**
- `internal/ai/specs/answer.go` — the refusals of `answer.specsFor`
- `internal/ai/specs/suggest_test.go` — a group for refused and failed answers

**Patterns to Follow:**
- `internal/validator/validator.go:537-679`
- `internal/linter/linter.go:954-1056`
- `internal/ai/edit/edit_test.go:148-206`
- `tasks/learnings.md:36-40`
- `tasks/learnings.md:438-442`
- `tasks/learnings.md:601-605`
- `task:3`

**Testable:** Yes — through `specs.Suggest` with `llm.NewFake`, reading the user turns of `Requests()`.

**Certainty:** high — the validator and `spec/given-outside-boundary` already report the payload cases, and the
refusals are checks of the answer against the fields of a `specs.Gap`.

**Blast radius:** low — a new package that no surface calls.

**Verification:** `go test -tags unit ./internal/ai/...`

**Depends on:** Task 3

### Task 5: Send the slice, its gaps and each declaration that they name in the prompt

**Behavior:** The system prompt states what emod asks for: one spec for each gap, a `given` that breaks the
invariant of the gap, values that agree across `given`, `when` and `then`, a short name in the words of the domain
in the style of the specs of the slice, and the description of each rule that a gap of the slice carries and of
`spec/given-outside-boundary`. The user turn holds the source of the slice as the file writes it; each gap with
its index, its kind, its command, its invariants with their statements and its findings; each invariant of the
scope with its statement; the declaration of each command of the gaps and of each event of their boundaries as
the file writes it; and the boundary of each gap.

**Acceptance Criteria:**
- [x] For "Borrow a Copy" of `test.SpecGapLibraryLending`, the user turn holds each line of the slice as the
  fixture writes it, with its description and its spec "borrows a copy no one holds".
- [x] It holds each gap with its index, `BorrowCopy`, its invariant and the statement of the invariant, and each of
  its findings as `diagnostic.String` writes it.
- [x] It holds each line of the declaration of `CopyReserved`, which the slice "Reserve a Copy" declares, and no
  line of a spec of "Reserve a Copy".
- [x] For a slice of a DCB context, it holds the `tags` block of each event of the boundary and the `decides_on`
  block of the command, as the file writes them.
- [x] The system prompt holds the description of `flow/rejection-without-spec`, `spec/no-rejection-path` and
  `spec/given-outside-boundary` from `linter.RuleDescription`, and of no rule that no gap of the slice carries
  other than `spec/given-outside-boundary`.
- [x] No leaf pins the wording of the prompt beyond the lines of the source, the names, the statements, the
  findings and the rule descriptions.

**Affected Files/Modules:**
- `internal/ai/specs/prompt.go` — the system prompt and the user turn
- `internal/ai/specs/suggest_test.go` — a group for the prompt

**Patterns to Follow:**
- `internal/ai/edit/edit.go:97-108`
- `internal/ai/edit/edit_test.go:325-414`
- `internal/ai/grounding/grounding.go:12-32`
- `internal/linter/descriptions.go:14-30`
- `docs/proposals/ai/05-spec-suggestions.md:105-116`
- `docs/proposals/ai/05-spec-suggestions.md:148-158`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2119-2124`
- `task:3`

**Testable:** Yes — through `specs.Suggest` with `llm.NewFake`, reading the system prompt and the user turn of
`Requests()`, compared by their lines.

**Certainty:** medium — `edit.userTurn` (`internal/ai/edit/edit.go:97-108`) and `grounding.Text`
(`internal/ai/grounding/grounding.go:12-28`) build prompts from the model and the rules; no code cuts the source of
one slice or one declaration out of a file.

**Blast radius:** low — text that the language model reads; the check judges each answer.

**Verification:** `go test -tags unit ./internal/ai/...`

**Depends on:** Task 3

### Task 6: Suggest specs for every slice with a gap, keeping the specs of each slice that converges

**Behavior:** `Suggest` runs one loop for each slice with a gap, in source order, limited to the slices that
`Request.Slices` names. A name that the model does not declare answers an error that wraps
`specs.ErrUnknownSlice` and names it, and a source that does not parse answers an error that holds its parse
diagnostics, both before any call. A model with no gap makes no call. A slice that does not converge keeps no
spec and the diagnostics of its last attempt; the other slices keep theirs. `WithProgress` reports each attempt:
the slice, its number of gaps, the attempt and its bound, and the number of gaps that it closes with the
diagnostics that it adds, or the reason of a refused answer. A failed call stops `Suggest` with its error and
the usage so far.

**Acceptance Criteria:**
- [x] A model with gaps in two slices sends one request for each attempt of each slice, and no request holds the
  gaps of two slices.
- [x] `Request.Slices` with one of the two names sends requests for that slice only; a name that the model does not
  declare answers an error that `errors.Is` `specs.ErrUnknownSlice` and names the slice, with no request.
- [x] A source that does not parse answers an error that holds each of its parse diagnostics, with no request.
- [x] A model with no gap, or `Request.Slices` that names only slices with no gap, makes no request and answers a
  result with no slice.
- [x] When the first slice does not converge and the second converges, `Result.Source` holds the specs of the
  second only, the first keeps the diagnostics of its last attempt relabelled with `Request.Filename`, and
  `Result.Usage` sums every call.
- [x] `WithProgress` reports, for an answer that closes two gaps and adds nothing, the slice, 2 gaps, attempt 1 of
  3, 2 closed and no added diagnostic; for an answer that closes one gap and adds a warning, 1 closed and that
  warning as added, without the finding of the open gap; for a refused answer, the reason and 0 closed.
- [x] A model call that fails stops `Suggest` with its error and the usage of each earlier call and of the failed
  one.
- [x] `Request.MaxAttemptsPerSlice` below 1 answers an error with no request.

**Affected Files/Modules:**
- `internal/ai/specs/suggest.go` — the slices of the request, the result of each slice, `WithProgress` and
  `ErrUnknownSlice`
- `internal/ai/specs/suggest_test.go` — groups for slices and for progress

**Patterns to Follow:**
- `internal/ai/edit/edit.go:42-58`
- `internal/ai/edit/edit_test.go:415-479`
- `internal/llm/repair/repair_test.go:236-276`
- `internal/cli/parse.go:33-45`
- `tasks/learnings.md:2057-2062`
- `tasks/learnings.md:2252-2257`
- `task:5`

**Testable:** Yes — through `specs.Suggest` and `specs.WithProgress` with `llm.NewFake` and `llm.NewBroken`.

**Certainty:** high — `edit.Propose` reports its attempts through an option (`internal/ai/edit/edit.go:42-58`),
and its tests (`internal/ai/edit/edit_test.go:415-479`) pin progress and a failed call in the same shape.

**Blast radius:** low — a new package that no surface calls.

**Verification:** `go test -tags unit ./internal/ai/... ./internal/llm/...`, then `task test:unit`.

**Depends on:** Task 5

## Summary

- 6 tasks.
- Order: the repair option and its failed attempts first (Tasks 1 and 2), because `Suggest` runs on them; then
  one slice from request to converged specs (Task 3); then what the render refuses and what the check sends back
  (Task 4); then the whole prompt (Task 5); then several slices, the limits of the request and the progress
  (Task 6). Each task leaves the suite green, and no surface calls the package.
- Criteria: names only from the model, in Tasks 3 and 4; payloads that conform and diagnostics sent back, in
  Tasks 2 and 4; specs written from the structured answer with a diff of only the new blocks, in Tasks 1 and 3;
  convergence against the baseline and the findings of the gaps, in Tasks 1 and 3; one call for each slice and
  the slices of the request, and a slice that does not converge beside one that does, in Task 6. Task 5 sends
  the data that the story lists as what each call sends.
- Certainty: Tasks 3 and 5 are medium, because no feature sends a schema yet and no code cuts one slice out of a
  file; the others repeat patterns of the repair loop and of `edit.Propose`. No task is low.
- Blast radius: low for each task: no surface calls the package, and the repair loop changes only under the new
  option.
