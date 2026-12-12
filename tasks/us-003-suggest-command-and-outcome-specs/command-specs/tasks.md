# `emod ai specs` suggests the first specs of each command that no spec exercises, also in a model with no specs

## Contents
1. Task 1: Give spec/command-without-spec one predicate that the linter and the gap list both call
2. Task 2: Find a gap for each outcome event of a command that no spec of its slice exercises
3. Task 3: Hold the gap list to the findings of spec/command-without-spec on every model of the repository
4. Task 4: Let the repair loop take a baseline for each source that it checks
5. Task 5: Let a slice converge with the findings that the first specs of a command cause, and nothing else
6. Task 6: Suggest the first specs of a model with no specs through emod ai specs, and document them
7. Task 7: Keep the suggestions of the slices before a model call that fails

## Story Reference

`user-stories/spec-suggestions.md` → **US-003: Suggest specs for commands and outcome events with no spec**
(goals G1 to G4 of `docs/proposals/ai/05-spec-suggestions.md`). The gap of a command with no spec is the row
"Command with no spec" of the gap table in section "1. The gap list" of the proposal. The story's Context says
why it matters: a model with no specs is the usual state after the first workshop, and there the lint reports
nothing, because `spec/command-without-spec` waits for the first spec.

This change gives each command that no spec exercises a gap for each event that it can produce, so that
`emod ai specs` suggests the first specs of the command: a spec for each outcome event, next to the rejection
specs that the gap list already asks for. In a model with no specs, each command gets them. The first specs of a
model make the lint report the commands that are still without a spec, and the first specs of a command make
the lint report that none of them states a rejection. The check of a slice accepts these two findings, and the
finding of an event entry that gets no gap, and only these. A model call that fails keeps the suggestions of the
slices that ended before it.

The criteria of the story that this change satisfies:

- `emod ai specs` finds a gap for each finding of `spec/command-without-spec`. In a model with no specs, each
  command is a gap. The suggested spec names the command in `when`, and its `then` lists events of the
  `command -> event:` entries of that command.
- For a command with no spec and two or more events in its `command -> event:` entries, the suggestions name
  each of these events in a `then` list, so the new specs add no `spec/outcome-without-spec` finding.
- In a model with no specs, the first specs make `spec/command-without-spec` report each command of the other
  slices. These findings do not stop a slice from converging, also with `--slice`. Each other new diagnostic
  still stops it, with the one exception below.
- The gaps and the lint rules agree for `spec/command-without-spec`: for each model in `examples/`, each finding
  of the rule belongs to a gap of its slice, and the findings of `emod lint` for the rule do not change.

How this change reads the criteria, where the story does not settle them:

- **One gap for each spec, and no kind of its own.** A command that no spec of its slice exercises gets one gap
  of kind `specs.OutcomeWithoutSpec` for each of its outcome events in the slice, in the order of the flow, and
  its rejection gaps as before. The spec of each gap names the command in `when`, and its `then` is a list of
  events that holds the event of the gap. So "each command is a gap" reads as "each command is the command of a
  gap", and each outcome event of the command is named by a spec of the same call. The finding of
  `spec/command-without-spec` joins each gap whose command has its name, because any spec of the command closes
  it and the rule matches a command by its name across the model (`tasks/learnings.md:2309-2314`).
- **The outcome events of a command with no event entry.** A command that a translation of its slice issues, and
  that has no `command -> event:` entry, has the event of that translation as its outcome event
  (`ImportExternalReservation` in `examples/all_patterns.emod`). The criterion says "events of the
  `command -> event:` entries"; this reading extends it to the translation slice, whose pattern has no such entry.
- **A command with no gap.** A command with no outcome event and no rejection entry in its slice, and not the
  command of an invariant gap, gets no gap: no `then` list can name an event for it. Its finding of
  `spec/command-without-spec` is the one finding of the rule that no gap holds.
- **What the check of a slice accepts.** The baseline of each checked source is the diagnostics of the source
  before the call without the findings of the gaps of the slice, plus three findings that the checked source
  reports:
  - the finding of `spec/command-without-spec` of each command that is not the command of a gap of the slice.
    It covers `--slice`, and the view and automation slices of spec-suggestions/US-004, whose gaps have no
    command.
  - the finding of `spec/no-rejection-path` of each command of a gap of the slice, unless a gap of the slice
    carries that finding. The first specs of a command that has no rejection entry state no rejection, so the
    rule reports the command. In a scope with no invariant no spec can close it (each slice of
    `examples/dcb_model.emod`); in a scope with an invariant, the next run of `emod ai specs` gives the command its
    `specs.NoRejectionPath` gap.
  - the finding of `spec/outcome-without-spec` of each event entry that no outcome gap of the slice holds. Such an
    entry names an event that the context of the slice does not declare, so it gets no gap and no answer can state
    its event; the finding stays in the file, as the AI guide says. For such a command, the criterion "the new
    specs add no `spec/outcome-without-spec` finding" holds for each entry whose event the context declares.
- **An outcome gap that no check can see open.** The render refuses an answer that gives no spec to a gap that
  carries no finding, or to an outcome gap that carries no finding of `spec/outcome-without-spec`. The first is the
  rule of spec-suggestions/US-004 for its view and automation gaps. The second keeps a rejection spec of a command
  that its slice does not exercise from leaving the outcome events of the command without a spec: such an answer
  is a failed attempt whose reason names the open gaps, and the next attempt gives each of them its spec.
- **A model call that fails.** The result keeps each slice that ended before the failed call, the source and the
  diff of those that converged, and the tokens of each call. `emod ai specs` prints them, then the error, and
  exits with code 1. In a model with no specs the command sends one call for each slice, so a failure late in a
  run would otherwise drop the work of each slice before it.

## Boundaries

**Out of scope:**
- A gap of its own for a command that no spec exercises, apart from the gaps of its outcome events and its
  rejection entries; a new kind of gap.
- A rejection spec for a command whose first specs state no rejection, in the same run: the finding of
  `spec/no-rejection-path` that those specs cause stays in the file for the next run.
- A gap for the event of a translation whose command a spec of its slice exercises.
- Any change to what `emod lint`, `emod validate`, the language server, the MCP tools, the web viewer or the
  desktop app report.
- The line numbers of the diagnostics of a slice that does not converge: they stay the lines of the formatted file
  with the specs of the last attempt added, as the AI guide says.
- `--apply`, `--format json`, and gaps of view slices and automation slices.
- A change to `edit.Propose` or to the behaviour of `repair.WithBaseline`.

**Deferred:** none.

## Codebase Context

- **The rule.** `checkCommandWithoutSpec` (`internal/linter/linter.go:737-745`) reads `hasSpec` and
  `exercisedCommands`, which `Lint` builds once over every spec of the model (`linter.go:98-107`), and
  `checkSlice` calls it for each command (`linter.go:193-206`). `linter.NoRejectionPath`
  (`linter.go:747-773`) is the precedent of an exported predicate for one command that walks the specs of both
  homes with no sort (`tasks/learnings.md:2316-2321`). `TestLint` groups the rule at
  `internal/linter/linter_test.go:4823-5157`; the outcome group checks its predicate against `Lint` at
  `linter_test.go:4424-4466`.
- **The gap list.** `specs.Gaps` (`internal/specs/gaps.go:35-72`) joins each `spec/no-rejection-path` finding to
  the gaps of its command by name (`addToGapsOfCommand`, `gaps.go:98-106`); a leaf pins that join across two
  contexts (`internal/specs/gaps_test.go:892-968`). The outcome gaps of an exercised command come from the change
  that adds `specs.OutcomeWithoutSpec`, in `internal/specs/outcome_gaps.go`. A translation names the command that
  it issues and holds its own event (`internal/ast/ast.go:368-383`).
- **The check of a slice.** `suggestFor` (`internal/ai/suggest/suggest.go:109-162`) passes the repair loop
  `repair.WithBaseline` of the diagnostics of the source without the findings of the gaps of the slice
  (`suggest.go:142`). `repair.WithBaseline` (`internal/llm/repair/repair.go:55-62`) fixes one list for every
  attempt, and `Generate` checks each assembled source against it (`repair.go:101-110`). The two findings that the
  first specs cause exist only in the checked source, so the baseline must be read from it.
- **The render.** `specsFor` (`internal/ai/suggest/answer.go:47-73`) refuses a gap number that the slice does not
  have and two specs for one gap, and sends a gap with no spec to the check, whose findings show it open
  (`tasks/learnings.md:2421-2426`). It refuses an answer that gives no spec to a gap for which
  `numberedGap.needsSpecInEachAnswer` (`internal/ai/suggest/slice_gaps.go:16-18`) answers true, today a gap with no
  finding; `writeGap` (`internal/ai/suggest/prompt.go:115-126`) reads the same method and tells the model that such a
  gap needs a spec in each answer.
- **A failed call.** `Specs` returns `Result{Usage: result.Usage}` and the error when a call fails
  (`internal/ai/suggest/suggest.go:91-95`); `RunAISpecs` prints the tokens and returns the error
  (`internal/cli/ai_specs.go:53-56`). `repair.Generate` keeps the usage of every call on an error
  (`repair.go:70-71`).
- **Fixtures.** `test.WithoutSpecs` (`internal/test/fixtures.go:4072-4076`) copies a model with no spec.
  `test.BillingPayments` has no spec, so the leaves of a model with no gap
  (`internal/ai/suggest/suggest_test.go:761-776`, `internal/cli/ai_specs_test.go:412-422`) need another model once
  its command is a gap. The examples: `examples/dcb_model.emod` has no spec and no invariant;
  `examples/all_patterns.emod` has a translation slice; `examples/specs_hotel.emod` has commands with no
  rejection entry in an aggregate with invariants.
- **A parallel story.** spec-suggestions/US-004 is on main. It adds view and automation gaps with no command and no
  finding (`internal/specs/view_automation_gaps.go`), only in a slice that holds no spec, and the rule that the render
  refuses an answer that gives such a gap no spec. It leaves `internal/ai/suggest/suggest.go`, `internal/linter` and
  `internal/llm/repair` alone, and its view and automation slices in a model with no spec converge only with the
  first acceptance of this change.

## Tasks

### Task 1: Give spec/command-without-spec one predicate that the linter and the gap list both call

**Behavior:** `internal/linter` exports `CommandWithoutSpec(model, command)`, which answers the finding of
`spec/command-without-spec` for one command, or nil when the model has no spec or a spec of the model names the
command in `when`. `Lint` reports the rule only through it, with the same findings as before. It walks the specs
of both homes of each context with no sort.

**Acceptance Criteria:**
- [x] `Lint` decides `spec/command-without-spec` only through `CommandWithoutSpec`; no other function of the
  package decides it.
- [x] Each leaf of the group `spec/command-without-spec` of `TestLint`, each leaf of `TestCheck` in
  `internal/oracle`, and `TestRuleDescription` pass with no change to their expected values.
- [x] For a model with specs in two slices of two contexts, a model with no spec, and a model whose one spec sits in
  another slice than its command, the non-nil answers of `CommandWithoutSpec` over every command are, as whole
  lines, the findings of the rule that `Lint` reports.
- [x] It answers nil for a command that a spec of another slice or of another context names by the same name, and
  for each command of a model with no spec.

**Affected Files/Modules:**
- `internal/linter/linter.go` — `CommandWithoutSpec`, and `Lint` calling it
- `internal/linter/linter_test.go` — leaves in the group `spec/command-without-spec` of `TestLint`

**Patterns to Follow:**
- `internal/linter/linter.go:98-107`
- `internal/linter/linter.go:193-206`
- `internal/linter/linter.go:737-773`
- `internal/linter/linter_test.go:4424-4466`
- `internal/linter/linter_test.go:4823-5157`
- `internal/linter/descriptions_test.go:47-56`
- `tasks/learnings.md:2316-2321`

**Testable:** Yes — through `linter.Lint` and `linter.CommandWithoutSpec`, with models parsed from sources in the
test.

**Certainty:** high — `linter.NoRejectionPath` (`internal/linter/linter.go:747-773`) is an exported predicate of
one command over the specs of the model, and `checkCommandWithoutSpec` (`linter.go:737-745`) holds the rule.

**Blast radius:** low — every surface reads the rule, and the existing leaves fail on a moved line; no data and no
setting changes.

**Verification:** `go test -tags unit ./internal/linter/... ./internal/oracle/...`

**Depends on:** None

### Task 2: Find a gap for each outcome event of a command that no spec of its slice exercises

**Behavior:** For each command that no spec of a slice names in `when`, `specs.Gaps` answers a gap of kind
`specs.OutcomeWithoutSpec` for each event entry of the command in the slice, in the order of the flow; for such a
command with no event entry that a translation of the slice issues, one gap for the event of the translation. Such
a gap carries no finding of `spec/outcome-without-spec`. The finding that `linter.CommandWithoutSpec` answers for a
command joins each gap of the model whose command has its name, of each kind; a gap with no command is passed
over. Until the check of a slice accepts the findings that the first specs of a command cause, `suggest.Specs`
leaves out each outcome gap that carries no finding of `spec/outcome-without-spec`, so `emod ai specs` answers as
before.

**Acceptance Criteria:**
- [x] For `test.WithoutSpecs` of `test.SpecGapLibraryLending`, `Gaps` answers for "Borrow a Copy" the rejection gaps
  of `OneLoanPerCopy` and `FiveLoansPerMember`, then the outcome gaps of `CopyBorrowed` and `ReservationCollected`,
  each with no finding; and for "Reserve a Copy" the rejection gap of `FiveLoansPerMember`, then the outcome gap of
  `CopyReserved`.
- [x] For `test.SpecGapLibraryLending` with the one spec of "Borrow a Copy" removed, the same four gaps of "Borrow a
  Copy" hold the finding of `spec/command-without-spec` for `BorrowCopy`: after the finding of its entry in each
  rejection gap, and as the one finding of each outcome gap.
- [x] For `examples/all_patterns.emod` with no spec, the slice "Import External Booking" has one outcome gap of
  `ImportExternalReservation`, whose event and one outcome event are `ExternalReservationImported`.
- [x] A command that a spec of another slice exercises, and that no spec of its own slice exercises, has an outcome
  gap for each of its event entries, with no finding. The leaf of the group "outcome events" that gave such an
  entry no gap now expects these gaps.
- [x] A command with no event entry, no translation event and no rejection entry in its slice gets no gap, though
  `spec/command-without-spec` reports it.
- [x] The finding of a command of another context with the same name joins the gaps of both commands, as the leaf of
  the join of `spec/no-rejection-path` shows for that rule.
- [x] The existing leaves of `TestGaps` keep their expected records through the filter of their kinds. Each leaf of
  `TestSpecs` and `TestAISpecs` passes; a leaf that pins the findings of a rejection gap whose command no spec
  exercises gains the finding of `spec/command-without-spec`, and no other expected value changes.

**Affected Files/Modules:**
- `internal/specs/outcome_gaps.go` — the outcome gaps of a command that no spec of its slice exercises, and the
  join of the `spec/command-without-spec` findings
- `internal/specs/gaps.go` — one statement in `Gaps` that joins the `spec/command-without-spec` findings after the
  outcome gaps are in place, and the doc comments of `Kind` and `Gap`
- `internal/specs/gaps_test.go` — leaves in the group "outcome events" and a group "commands with no spec"
- `internal/ai/suggest/suggest.go` — `Specs` leaves out an outcome gap that carries no finding of
  `spec/outcome-without-spec`

**Patterns to Follow:**
- `internal/specs/gaps.go:35-72`
- `internal/specs/gaps.go:94-131`
- `internal/specs/gaps.go:174-193`
- `internal/specs/gaps_test.go:892-968`
- `internal/ast/ast.go:368-383`
- `internal/ai/suggest/suggest.go:85-100`
- `tasks/learnings.md:2309-2314`
- `task:1`

**Testable:** Yes — through `specs.Gaps` with `test.SpecGapLibraryLendingModel`, `test.WithoutSpecs`, the example
models and small sources in the test.

**Certainty:** medium — `addToGapsOfCommand` (`internal/specs/gaps.go:98-106`) is the precedent of a finding that
joins the gaps of a command by name, and `rejectionEntryGaps` (`gaps.go:108-131`) of a gap for one flow entry; a gap
that the lint does not report yet, and the event of a translation as an outcome event, are choices of this plan.

**Blast radius:** low — `suggest.Specs` leaves the new gaps out, and the lint does not change.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/ai/suggest/...`, then `task test:unit`.

**Depends on:** Task 1

### Task 3: Hold the gap list to the findings of spec/command-without-spec on every model of the repository

**Behavior:** The leaf of `TestGaps` that holds the gap list to the lint rules also checks
`spec/command-without-spec`: each finding belongs to a gap of the slice that declares the command, except the
finding of a command with no gap, and each finding of a gap is a finding that `linter.Lint` reports. The leaf reads
each example also with only its first spec, so the examples report the rule. A second leaf holds that, in each
example with no spec, each command is the command of a gap of its slice.

**Acceptance Criteria:**
- [x] The rules of the leaf include `spec/command-without-spec`, and it reports at least one finding that the leaf
  checks across the models.
- [x] The leaf reads each `.emod` file of `examples/` also with only its first spec, and in that form each example
  with two or more commands reports `spec/command-without-spec`.
- [x] A finding of `spec/command-without-spec` counts as held only by a gap of the slice that declares the command;
  the finding of a command with no outcome event, no rejection entry and no invariant gap is the one exception.
- [x] For each example with no spec, each command that has an event entry, a translation event or a rejection entry
  in its slice is the command of a gap of that slice.
- [x] Given the gaps of a model without the gaps of one command, the check names the finding of that command.

**Affected Files/Modules:**
- `internal/specs/gaps_test.go` — the group "agreement with the lint rules": its rules, its models, the check of a
  command finding in its slice and its exception, and the leaf of a model with no spec

**Patterns to Follow:**
- `internal/specs/gaps_test.go:1317-1428`
- `internal/specs/gaps_test.go:1431-1478`
- `internal/specs/gaps_test.go:1480-1600`
- `task:2`

**Testable:** Yes — through `specs.Gaps` and `linter.Lint` over models parsed by `oracle.Parse`.

**Certainty:** high — the leaf exists for the rejection rules (`internal/specs/gaps_test.go:1317-1428`), with its
exceptions in `closedByNoSpec` (`gaps_test.go:1521-1551`) and a finding located by `commandAt`
(`gaps_test.go:1567-1577`).

**Blast radius:** low — a test that reads checked-in models.

**Verification:** `go test -tags unit ./internal/specs/...`

**Depends on:** Task 2

### Task 4: Let the repair loop take a baseline for each source that it checks

**Behavior:** `repair.WithBaselineFor(baseline)` takes a function that answers the baseline of a source. For each
source that the loop checks (the assembled source under `repair.WithAssemble`), the loop calls the function with
that source, and the attempt converges when the check adds no diagnostic to what the function answers. The
feedback is the feedback of `repair.WithBaseline`. An unusable attempt calls no function. `repair.WithBaseline`
behaves as before.

**Acceptance Criteria:**
- [x] With a function that answers the warning that a checked source holds, an answer that adds that warning
  converges at attempt 1; with a function that answers nothing, the same answer fails its attempt with the warning.
- [x] The function receives the source of each checked attempt, the assembled source under `repair.WithAssemble`, and
  is not called for an unusable attempt.
- [x] The feedback of a failed attempt names each diagnostic that the source adds to its baseline and no diagnostic of
  that baseline.
- [x] The progress of each attempt and the outcome of the last one report the diagnostics that the source adds to its
  baseline.
- [x] Each leaf of the groups "baseline" and "assemble" of `TestGenerate` passes with no change.

**Affected Files/Modules:**
- `internal/llm/repair/repair.go` — `WithBaselineFor`, and the loop that reads the baseline of each checked source
- `internal/llm/repair/repair_test.go` — a group "baseline for a source" of `TestGenerate`

**Patterns to Follow:**
- `internal/llm/repair/repair.go:40-68`
- `internal/llm/repair/repair.go:70-125`
- `internal/llm/repair/repair_test.go:351-448`
- `internal/llm/repair/repair_test.go:450-520`
- `tasks/learnings.md:2449-2454`

**Testable:** Yes — through `repair.Generate` with `llm.Fake`.

**Certainty:** high — `repair.WithBaseline` (`internal/llm/repair/repair.go:55-62`) is the same option with a fixed
list, and `Generate` checks each source in one place (`repair.go:101-110`).

**Blast radius:** low — no caller uses the option until Task 5, and `edit.Propose` keeps `repair.WithBaseline`.

**Verification:** `go test -tags unit ./internal/llm/...`

**Depends on:** None

### Task 5: Let a slice converge with the findings that the first specs of a command cause, and nothing else

**Behavior:** `suggest.Specs` asks for each gap again. Each slice passes the repair loop
`repair.WithBaselineFor`: the baseline of a checked source is the diagnostics of the source before the call without
the findings of the gaps of the slice, plus, read from the checked source with `linter.CommandWithoutSpec` and
`linter.NoRejectionPath`, the finding of `spec/command-without-spec` of each command that is not the command of a
gap of the slice, and the finding of `spec/no-rejection-path` of each command of a gap of the slice that no gap of
the slice carries. The render refuses an answer that gives no spec to a gap that carries no finding, as main does,
or to an outcome gap that carries no finding of `spec/outcome-without-spec`, and its reason names each such gap. The
gap line of the user turn says that each answer must give such a gap a spec, and lists the findings that it carries.

**Acceptance Criteria:**
- [x] For `test.WithoutSpecs` of `test.SpecGapLibraryLending`, an answer with four specs for "Borrow a Copy" and one
  with two specs for "Reserve a Copy" converge at attempt 1; the attempt of "Borrow a Copy" closes 4 gaps and adds no
  diagnostic; the source holds the six specs, and no spec of it leaves an outcome event of its command unnamed.
- [x] With `Request.Slices` set to "Borrow a Copy" alone, the same answer converges, though the check of its source
  reports `spec/command-without-spec` for `ReserveCopy`; `Result.Source` holds that finding.
- [x] In the same model, an answer whose spec states a date that is not in the form `YYYY-MM-DD` does not converge,
  and its attempt adds only the diagnostic of that literal.
- [x] For `test.SpecGapLibraryLending` with the one spec of "Borrow a Copy" removed, an answer with only the two
  rejection specs is unusable, with a reason that names gaps 3 and 4; the next answer with the four specs converges.
- [x] For `test.WithoutSpecs` of `test.SpecGapLibraryLending`, an answer that gives the outcome gap of
  `ReservationCollected` no spec is unusable, with a reason that names that gap.
- [x] For "Place Order" of `examples/dcb_model.emod`, a context with no invariant and no spec, one spec that states
  `OrderPlaced` converges at attempt 1, and `Result.Source` reports `spec/no-rejection-path` for `PlaceOrder`. A
  command with no rejection entry in an aggregate with an invariant converges in the same way, and the gap list of
  its `Result.Source` holds the `specs.NoRejectionPath` gap of the command.
- [x] An answer that gives a `specs.NoRejectionPath` gap no spec still does not converge: the finding that a gap
  carries is never part of the baseline.
- [x] The leaves of a model with no gap in `TestSpecs` and `TestAISpecs` read a model whose every command has its
  specs, because the command of `test.BillingPayments` is now a gap.

**Affected Files/Modules:**
- `internal/ai/suggest/suggest.go` — `Specs` takes each gap again; `suggestFor` passes the baseline of each checked
  source
- `internal/ai/suggest/answer.go` — `specsFor` refuses an answer that gives such a gap no spec, and names each such gap
- `internal/ai/suggest/slice_gaps.go` — `numberedGap.needsSpecInEachAnswer` answers true for such an outcome gap too
- `internal/ai/suggest/prompt.go` — `writeGap` lists the findings of such a gap after the line that asks for its spec
- `internal/ai/suggest/suggest_test.go` — leaves in the groups "result", "slices" and "unusable answer"
- `internal/cli/ai_specs_test.go` — the leaf of a model with no gap

**Patterns to Follow:**
- `internal/ai/suggest/suggest.go:68-162`
- `internal/ai/suggest/answer.go:47-73`
- `internal/ai/suggest/slice_gaps.go:16-18`
- `internal/ai/suggest/prompt.go:115-126`
- `internal/llm/repair/repair.go:55-62`
- `internal/linter/linter.go:747-773`
- `internal/ai/suggest/suggest_test.go:761-776`
- `internal/ai/suggest/suggest_test.go:1039-1140`
- `internal/cli/ai_specs_test.go:412-422`
- `tasks/learnings.md:2421-2426`
- `task:4`

**Testable:** Yes — through `suggest.Specs` with `llm.Fake` and canned answers.

**Certainty:** medium — `suggestFor` (`internal/ai/suggest/suggest.go:109-162`) passes a baseline to the repair loop
today, and the linter predicates answer each finding; a baseline that grows with the checked source, and the two
findings that it accepts, are choices of this plan.

**Blast radius:** high — from this task on, `emod ai specs` sends each slice whose command no spec exercises, and in a
model with no specs each command slice, with its declarations, to the host of the configured provider with the API
key.

**Verification:** `go test -tags unit ./internal/ai/suggest/... ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 2, Task 4

### Task 6: Suggest the first specs of a model with no specs through emod ai specs, and document them

**Behavior:** `emod ai specs` on a model with no specs prints a line for each slice with its gaps, a line for each
attempt, the diff of the specs of each slice and their number, and exits with code 0 when each slice converges; with
`--slice`, the same for that slice alone. The section `## Suggest specs` of the AI guide names
`spec/command-without-spec` among the findings that make a gap, says that a command that no spec exercises gets a
spec for each of its outcome events and that in a model with no specs each command does, and says which two findings
do not stop a slice: the findings of `spec/command-without-spec` that the first specs of a model cause for the other
commands, and the finding of `spec/no-rejection-path` that the first specs of a command cause when none of them states
a rejection, which a later run closes in a scope with an invariant. The paragraph of `emod ai specs` in "Data that
leaves your machine" is read against `userTurn`, `systemPrompt` and `schemaOf`, and changes only where they send
something that it does not name.

**Acceptance Criteria:**
- [x] `emod ai specs` through the stand-in Anthropic gateway on a file with `test.SpecGapLibraryLending` and no spec
  prints `slice "Borrow a Copy": 4 gaps`, `slice "Reserve a Copy": 2 gaps`, the diff of the six specs and
  `6 suggestions.`, and exits with code 0; the file holds the same bytes after the command.
- [x] The same file with `--slice "Borrow a Copy"` prints only that slice and its four specs, and exits with code 0.
- [x] The docs leaf of the section reads `spec/command-without-spec` once in its list of findings, and one sentence for
  each of the two findings that do not stop a slice, each with a token that occurs once in the section.
- [x] The leaf of the data paragraph passes, and each item that the request builders copy from the file is named once.

**Affected Files/Modules:**
- `internal/cli/ai_specs_test.go` — leaves in the groups "result" and "docs"
- `site/content/docs/ai.md` — the section `## Suggest specs`, and the data paragraph where the request builders send
  more than it names

**Patterns to Follow:**
- `internal/cli/ai_specs_test.go:184-212`
- `internal/cli/ai_specs_test.go:660-692`
- `internal/cli/ai_specs_test.go:870-921`
- `site/content/docs/ai.md:214-290`
- `site/content/docs/ai.md:557-566`
- `tasks/learnings.md:1156-1161`
- `tasks/learnings.md:2505-2510`
- `tasks/learnings.md:2512-2517`
- `task:5`

**Testable:** Yes — through `cli.RunAISpecs` with the stand-in gateways and the docs leaves of `TestAISpecs`.

**Certainty:** high — the leaves of the worked example through the gateway (`internal/cli/ai_specs_test.go:660-692`)
and the docs leaves (`ai_specs_test.go:870-921`) are the precedents.

**Blast radius:** low — the task adds leaves and words; what a call sends is the change of Task 5.

**Verification:** `go test -tags unit ./internal/cli/...`

**Depends on:** Task 5

### Task 7: Keep the suggestions of the slices before a model call that fails

**Behavior:** When a model call fails, `suggest.Specs` returns, with the error, a result that holds each slice that
ended before the failed call, the source and the diff of those that converged, and the tokens of each call, the
failed one included. `emod ai specs` prints the lines of those slices, the diagnostics of each that did not converge,
the diff and the number of suggestions, then the tokens, and returns the error with exit code 1. The AI guide says
that a model call that fails keeps the suggestions of the slices before it.

**Acceptance Criteria:**
- [ ] For a model with gaps in two slices whose second call fails, the result holds the first slice with its specs,
  the source with those specs, its diff and the usage of both calls, and the error names the second slice.
- [ ] A call that fails on the first slice answers a result with no slice, no source and the usage of the call, as
  before.
- [ ] `emod ai specs` on that model prints the diff of the first slice, the line with the number of its suggestions
  and the token line, then returns the error with exit code 1; the file holds the same bytes.
- [ ] The section `## Suggest specs` of the AI guide says that a failed call keeps the suggestions of the slices
  before it, and its exit code 1 row keeps "a model call fails".

**Affected Files/Modules:**
- `internal/ai/suggest/suggest.go` — `Specs` on a failed call
- `internal/ai/suggest/suggest_test.go` — the leaf of a model call that fails, in the group "slices"
- `internal/cli/ai_specs.go` — `RunAISpecs` prints the result before the error
- `internal/cli/ai_specs_test.go` — the leaf of a model call that fails, in the group "result"
- `site/content/docs/ai.md` — one sentence in the section `## Suggest specs`

**Patterns to Follow:**
- `internal/ai/suggest/suggest.go:85-106`
- `internal/llm/repair/repair.go:70-71`
- `internal/ai/suggest/suggest_test.go:798-809`
- `internal/cli/ai_specs.go:53-88`
- `internal/cli/ai_specs_test.go:753-766`
- `tasks/learnings.md:2505-2510`
- `task:6`

**Testable:** Yes — through `suggest.Specs` with `llm.Fake` and an error after one answer, and through
`cli.RunAISpecs` with `llm.Fake`.

**Certainty:** high — `repair.Generate` keeps the usage of every call on an error (`internal/llm/repair/repair.go:70-71`),
and `RunAISpecs` prints a result in one place (`internal/cli/ai_specs.go:67-88`).

**Blast radius:** low — the task changes what the command prints after a failed call; it sends nothing new and writes
no file.

**Verification:** `go test -tags unit ./internal/ai/suggest/... ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 6

## Summary

- 7 tasks.
- Order: the predicate of the rule (Task 1), the gaps of a command that no spec of its slice exercises, kept out of
  the suggestion (Task 2), the guard that ties them to the rule (Task 3), the repair option that reads a baseline from
  each checked source (Task 4), then the check that accepts the findings of first specs, which puts the new gaps into
  the request (Task 5), the command and the docs for a model with no specs (Task 6), and the result of a failed call
  (Task 7). Each task leaves the suite green: the restriction of Task 2 keeps `emod ai specs` as it is until Task 5
  lifts it with the check that the new gaps need.
- Criteria: a gap for each finding of `spec/command-without-spec`, and each command of a model with no specs, in
  Tasks 2 and 3; each outcome event of a command with no spec named by a spec, in Tasks 2 and 5; the findings that do
  not stop a slice, with `--slice`, in Tasks 5 and 6; the agreement with the rule in Tasks 1 and 3. Task 7 is a
  decision of this plan, not a criterion of the story.
- Certainty: Tasks 1, 3, 4, 6 and 7 repeat code of the repository; Tasks 2 and 5 are medium, because the gaps that
  the lint does not report yet and the findings that the check accepts are choices of this plan.
- Blast radius: high for Task 5 only, where the request first holds the new gaps; low for the others.
