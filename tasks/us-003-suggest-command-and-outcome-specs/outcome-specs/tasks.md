# `emod ai specs` suggests a spec for each outcome event of an exercised command that no spec of its slice states

## Contents
1. Task 1: Find a gap for each outcome event that spec/outcome-without-spec reports
2. Task 2: Hold the gap list to the findings of spec/outcome-without-spec on every model of the repository
3. Task 3: Accept a list of events as the then of the spec of an outcome gap
4. Task 4: Ask for the spec of each outcome gap in the request
5. Task 5: Name the outcome gaps in the output and the docs of emod ai specs

## Story Reference

`user-stories/spec-suggestions.md` → **US-003: Suggest specs for commands and outcome events with no spec**
(goals G1 to G4 of `docs/proposals/ai/05-spec-suggestions.md`). The design is in sections "1. The gap list",
"2. The structured call" and "3. Render, insert and check" of the proposal, and its worked example
(`docs/proposals/ai/05-spec-suggestions.md:284-359`) shows the outcome gap: "Borrow a Copy" has 3 gaps, and
the first suggestion states `ReservationCollected`.

This change gives the gap list a gap for each finding of `spec/outcome-without-spec`: an event of a
`command -> event:` entry that no spec of its slice states, for a command that a spec of the slice exercises.
`emod ai specs` asks the language model for a spec for each such gap. The spec names the command in `when`,
and its `then` is a list of events that holds the event of the gap. emod writes the spec from the structured
answer and checks the result as it checks a rejection spec.

The criteria of the story that this change satisfies:

- `emod ai specs` finds a gap for each finding of `spec/outcome-without-spec`. The suggested spec names the
  command in `when`, and its `then` list holds the event. For the slice "Borrow a Copy" of the worked example,
  the suggestions hold a spec whose `then` names `ReservationCollected`, next to the two rejection specs.
- A `then` list names only events of the `command -> event:` entries of the command in its slice. An answer
  that names another event is a failed attempt. The payloads of the `then` events meet the conditions for
  fields and literals that rejection specs meet.
- The gaps and the lint rules agree for `spec/outcome-without-spec`: for each model in `examples/`, each
  finding of the rule belongs to a gap of its slice, and the findings of `emod lint` for the rule do not
  change.

How this change reads the criteria, where the story does not settle them:

- **The kind.** `specs.OutcomeWithoutSpec` (`"outcome-without-spec"`), the name of the rule, beside the three
  rejection kinds.
- **What an outcome gap holds.** Its slice, the command of the entry, `Event` (the event of the entry, which
  the `then` of the spec must hold), `OutcomeEvents` (the events of the `command -> event:` entries of the
  command in the slice, in the order of the flow: the events that the `then` can name), the boundary of the
  command (the same events that a rejection gap of the command has), and the finding of the entry as its one
  finding. The command and each event resolve in the context of the slice, as the command of a rejection entry
  does; an entry whose command or event the context does not declare, or with an empty name, gets no gap.
- **The order.** In each slice, the outcome gaps come after the gaps of the three rejection kinds, in the order
  of the flow. So the gap numbers of the rejection gaps do not move: the outcome gap of the worked example is
  gap 3. The answer gives its specs in any order, and the diff shows them in the order of the answer.
- **The finding of `spec/no-rejection-path`.** It joins only the gaps whose spec states a rejection, as now. An
  outcome gap does not carry it, because a spec whose `then` is a list of events does not close it, and an
  outcome gap does not take the place of the `specs.NoRejectionPath` gap of its command.
- **The shape of `then`.** A slice whose gaps are of one shape gets one object for `then`; a slice with
  rejection gaps and outcome gaps gets an `anyOf` of the `rejected` object and the `events` object. The render
  checks the shape that the kind of each gap needs.
- **Words.** The docs call each `then` shape of a spec an outcome (`tasks/learnings.md:2484-2489`). In the text
  of this change an outcome event is an event of a `command -> event:` entry, and the `then` of an outcome gap is
  "a list of events". No text says that a rejection spec has no outcome.

## Boundaries

**Out of scope:**
- A gap for an event entry of a command that no spec of its slice exercises, and a gap for a command that no
  spec exercises: the gap list gives an outcome gap only where `spec/outcome-without-spec` reports one.
- A model with no specs: its slices get no outcome gap here.
- Any change to the convergence check: a slice converges when its result adds no diagnostic to the diagnostics
  of the source without the findings of its gaps, and keeps none of those findings.
- Any change to what `emod lint`, `emod validate`, the language server, the MCP tools, the web viewer or the
  desktop app report.
- What a model call that fails keeps of the slices before it, and the line numbers of the diagnostics of a slice
  that does not converge.
- Gaps of view slices and automation slices.

**Deferred:** The gaps of a command that no spec exercises, the first specs of a model with no specs, and the
findings that those first specs make the lint report.

## Codebase Context

- **The rule.** `linter.OutcomeWithoutSpec(slice, flow)` (`internal/linter/linter.go:267-292`) answers the
  finding of one event entry: at info, at the event name, only when a spec of the slice names the command in
  `when` and no such spec lists the event in its `then` (`statesEvent`, `linter.go:294-306`).
- **The gap list.** `specs.Gaps` (`internal/specs/gaps.go:35-72`) builds the rejection entry gaps and the
  invariant gaps of each slice, then the `specs.NoRejectionPath` gaps, then joins each `spec/no-rejection-path`
  finding to the gaps of its command (`gaps.go:94-106`), then concatenates the slices. `rejectionEntryGaps`
  (`gaps.go:108-131`) is the model of a gap for one flow entry; `boundary` and `eventsOf` (`gaps.go:153-193`)
  give the events of a scope; `declaredCommand` (`gaps.go:205-218`) resolves a command in a context.
- **The suggestion.** `groupBySlice` (`internal/ai/suggest/slice_gaps.go:21-36`) numbers the gaps of each slice
  from 1. `schemaOf` (`internal/ai/suggest/schema.go:12-47`) writes `then` as one object with a `rejected` enum;
  `elementSchema` (`schema.go:49-59`) writes one element with its fields. `specFor`
  (`internal/ai/suggest/answer.go:66-95`) checks the `when`, the `rejected` invariant and each `given` event,
  and `specElement` (`answer.go:97-147`) builds a payload. `systemPrompt`, `userTurn`, `writeGap` and
  `declarationsOutside` (`internal/ai/suggest/prompt.go:11-112`) build the request.
- **The worked example.** `test.SpecGapLibraryLending` (`internal/test/fixtures.go`) reports
  `spec/outcome-without-spec` for `ReservationCollected` at `spec-gaps.emod:41`
  (`internal/oracle/oracle_test.go:194`). The leaves of `TestSpecs` (`internal/ai/suggest/suggest_test.go:26-75`)
  and `TestAISpecs` (`internal/cli/ai_specs_test.go:24-60`) answer it with the two rejection specs, and the
  finding of `ReservationCollected` stays in the baseline. Once it is the finding of a gap, an answer converges
  only with the spec of that gap too.
- **The command.** `RunAISpecs` (`internal/cli/ai_specs.go:58-65`) prints the line of a run with no gap; the
  usage of `emod ai specs` is at `internal/cli/app.go:388-389`; the README row is at `README.md:106`; the AI guide
  has the command table row at `site/content/docs/ai.md:19`, the section `## Suggest rejection specs` at
  `ai.md:214-290`, and the paragraph of the data that leaves the machine at `ai.md:557-566`. The docs leaves of
  `TestAISpecs` (`internal/cli/ai_specs_test.go:870-921`) guard each of them.
- **A parallel story.** spec-suggestions/US-004 (`tasks/us-004-suggest-view-and-automation-specs/plan.yaml`)
  changes the same functions for view and automation gaps: the kind constants and the fields of `Gap`, one
  statement in `Gaps`, a filter of the rejection kinds in the existing leaves of `TestGaps`, the arms of `then`
  in `schemaOf` and `specFor`, one text for each kind in `specsPrompt`, and the same wording in the command and
  the docs. This change uses the same structure and the same exact wording, so that the run that lands second
  keeps both changes (`tasks/learnings.md:2135-2140`).

## Tasks

### Task 1: Find a gap for each outcome event that spec/outcome-without-spec reports

**Behavior:** `specs.Gaps` answers a gap of kind `specs.OutcomeWithoutSpec` for each event entry that
`linter.OutcomeWithoutSpec` reports. The gap holds its slice, the command of the entry, `Event`,
`OutcomeEvents`, the boundary of the command and the finding of the entry. In each slice, the outcome gaps come
after the gaps of the rejection kinds, in the order of the flow. The `spec/no-rejection-path` finding of a
command does not join an outcome gap. Until the answer can state a list of events, `suggest.Specs` leaves out
the gaps of kind `specs.OutcomeWithoutSpec`, so `emod ai specs` answers as before.

**Acceptance Criteria:**
- [x] For `test.SpecGapLibraryLending`, `Gaps` answers three gaps of "Borrow a Copy": the two rejection entry gaps
  with their records unchanged, then a gap of kind `specs.OutcomeWithoutSpec` with the command `BorrowCopy`, the
  event `ReservationCollected`, the outcome events `CopyBorrowed` and `ReservationCollected` in that order, and
  the one finding `spec-gaps.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event "ReservationCollected", but no spec on this slice states that outcome`.
- [x] The boundary of that gap is the boundary of the rejection gaps of `BorrowCopy`: each event of the aggregate
  `Loan`, `CopyReserved` among them. For an entry of a DCB command whose `decides_on` lists one event, the
  boundary is that event.
- [x] An event entry that a spec of its slice states gets no gap. An event entry whose command no spec of its
  slice exercises gets no gap, also in a model with a spec in another slice.
- [x] A command that only a happy-path spec exercises, with an event entry that the spec does not state, no
  rejection entry, and an invariant in its scope, has its `specs.NoRejectionPath` gap first and then its outcome
  gap; the outcome gap holds only the finding of `spec/outcome-without-spec`.
- [x] An entry whose command or event the context of the slice does not declare gets no gap, though another
  context declares it; an entry with an empty command or event name gets no gap.
- [x] The existing leaves of `TestGaps` keep their expected records: each reads the gaps of the three rejection
  kinds through one filter of the test.
- [x] Each leaf of `TestSpecs` in `internal/ai/suggest` and of `TestAISpecs` in `internal/cli` passes with no
  change: "Borrow a Copy" still sends 2 gaps.

**Affected Files/Modules:**
- `internal/specs/outcome_gaps.go` — new; the outcome gaps of one slice
- `internal/specs/gaps.go` — the kind `OutcomeWithoutSpec`, the fields `Event` and `OutcomeEvents` of `Gap` and
  its doc comment, and one statement in `Gaps` that appends the outcome gaps of each slice after the join of the
  `spec/no-rejection-path` findings
- `internal/specs/gaps_test.go` — a group "outcome events" of `TestGaps`; the filter of the rejection kinds in the
  existing leaves; the event and the outcome events in the record of a gap
- `internal/ai/suggest/slice_gaps.go` — `groupBySlice` leaves out the gaps of kind `specs.OutcomeWithoutSpec`

**Patterns to Follow:**
- `internal/specs/gaps.go:35-72`
- `internal/specs/gaps.go:108-131`
- `internal/specs/gaps.go:153-193`
- `internal/specs/gaps.go:205-218`
- `internal/linter/linter.go:267-306`
- `internal/specs/gaps_test.go:23-50`
- `internal/specs/gaps_test.go:1725-1739`
- `internal/ai/suggest/slice_gaps.go:21-36`
- `tasks/learnings.md:2309-2314`
- `tasks/learnings.md:2330-2335`
- `tasks/learnings.md:2484-2489`

**Testable:** Yes — through `specs.Gaps` with `test.SpecGapLibraryLendingModel` and small sources in the test.

**Certainty:** high — `rejectionEntryGaps` (`internal/specs/gaps.go:108-131`) is a gap for one flow entry with the
finding of its exported predicate, and `linter.OutcomeWithoutSpec` is that predicate for an event entry.

**Blast radius:** low — no surface reads the new gaps: `suggest.Specs` leaves them out, and the lint does not
change.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/ai/suggest/...`, then `task test:unit`.

**Depends on:** None

### Task 2: Hold the gap list to the findings of spec/outcome-without-spec on every model of the repository

**Behavior:** The leaf of `TestGaps` that holds the gap list to the lint rules also checks
`spec/outcome-without-spec`: each finding of the rule belongs to a gap of the slice that holds its line, and each
finding of a gap is a finding that `linter.Lint` reports. The leaf reads each example also with only its
rejection specs, so the examples report the rule.

**Acceptance Criteria:**
- [x] The rules of the leaf are the three rejection rules and `spec/outcome-without-spec`, and each reports at
  least one finding that the leaf checks across the models.
- [x] The leaf reads each `.emod` file of `examples/` also with only its rejection specs (each spec whose `then`
  is a list of events removed), and in that form each example with an event entry of a command that a rejection
  spec exercises reports `spec/outcome-without-spec`.
- [x] A finding of `spec/outcome-without-spec` counts as held only by a gap of the slice that holds its line.
- [x] Given the gaps of `test.SpecGapLibraryLending` without its outcome gap, the check of the leaf names the
  finding of `ReservationCollected`.

**Affected Files/Modules:**
- `internal/specs/gaps_test.go` — the group "agreement with the lint rules": its rules, its models and the check
  of a finding in its slice

**Patterns to Follow:**
- `internal/specs/gaps_test.go:1317-1428`
- `internal/specs/gaps_test.go:1431-1478`
- `internal/specs/gaps_test.go:1480-1519`
- `task:1`

**Testable:** Yes — through `specs.Gaps` and `linter.Lint` over models parsed by `oracle.Parse`.

**Certainty:** high — the leaf exists for the three rejection rules (`internal/specs/gaps_test.go:1317-1428`), and
`withoutRejectionSpecs` (`gaps_test.go:1469-1478`) is the model of a copy with some specs removed.

**Blast radius:** low — a test that reads checked-in models.

**Verification:** `go test -tags unit ./internal/specs/...`

**Depends on:** Task 1

### Task 3: Accept a list of events as the then of the spec of an outcome gap

**Behavior:** `suggest.Specs` asks for the outcome gaps too. The schema of a slice with an outcome gap gives
`then` an `events` list whose items are the outcome events of the outcome gaps of the slice, each with its
declared fields; a slice with rejection gaps and outcome gaps gets an `anyOf` of the `rejected` object and the
`events` object for `then`, and a slice with gaps of one shape gets one object. The render turns an `events` list
into `ast.ThenEvents` and builds the payload of each event from its declared fields, as for `given` and `when`.
It refuses the spec of an outcome gap whose `then` is not a list of events, names an event that is not an
outcome event of the gap, or does not hold the event of the gap, and the spec of a rejection gap whose `then` is
not `rejected`. The prompt keeps its rejection text until Task 4.

**Acceptance Criteria:**
- [x] For `test.SpecGapLibraryLending`, an answer with the three specs of the worked example of the proposal
  ("collects a copy the member reserved", whose `given` names `CopyReserved` and whose `then` lists
  `CopyBorrowed` and `ReservationCollected`, and the two rejection specs) converges at attempt 1 with one request.
  Its slice holds 3 gaps and the 3 specs, the `reservationId` of each payload stays a string, the source holds the
  three blocks at the end of the slice, and the diff only adds their lines.
- [x] The existing leaves of `TestSpecs` and `TestAISpecs` that answer the worked example give gap 3 its spec too,
  and their counts follow the proposal: `slice "Borrow a Copy": 3 gaps`, `attempt 1: closes 3 gaps, adds no diagnostic`
  and `3 suggestions.`. The leaves that answer one gap of the slice name the open findings that the check
  reports, the finding of `ReservationCollected` among them.
- [x] The spec of gap 3 is unusable, with a reason that names the spec and the event or the outcome, when its
  `then` names `CopyReserved`, leaves out `ReservationCollected`, or is `rejected(OneLoanPerCopy)`; a spec of a
  rejection gap whose `then` is a list of events is unusable; in each case a valid next answer converges.
- [x] A `then` event with a field that the event does not declare, or with a literal that the declared type does
  not allow, goes to the check, which sends its diagnostic.
- [x] An answer that gives gap 3 no spec does not converge, and its last attempt reports the finding of
  `ReservationCollected`.
- [x] The schema of "Borrow a Copy" passes the answer of the worked example; its `then` is an `anyOf` of the
  `rejected` object and the `events` object; the items of `events` name `CopyBorrowed` and `ReservationCollected`
  with their fields; a slice with only rejection gaps keeps its one `rejected` object, and a slice with only
  outcome gaps has one `events` object. Each list of the schema is a JSON list, never null.

**Affected Files/Modules:**
- `internal/ai/suggest/answer.go` — `answerOutcome` takes `events`; `specFor` checks the `then` by the kind of the
  gap
- `internal/ai/suggest/schema.go` — the `events` arm of `then`, and the `anyOf` of the arms that the gaps of a
  slice state
- `internal/ai/suggest/slice_gaps.go` — `groupBySlice` takes each gap again; the outcome events of the gaps of a
  slice
- `internal/ai/suggest/suggest_test.go` — the answer of the worked example with gap 3, the leaves of this task in
  the groups "result", "unusable answer", "checked answer" and "schema"
- `internal/cli/ai_specs_test.go` — the answers of the worked example with gap 3, and the counts that follow

**Patterns to Follow:**
- `internal/ai/suggest/answer.go:13-32`
- `internal/ai/suggest/answer.go:43-147`
- `internal/ai/suggest/schema.go:12-86`
- `internal/ai/suggest/slice_gaps.go:56-81`
- `internal/ai/suggest/suggest_test.go:26-75`
- `internal/ai/suggest/suggest_test.go:1039-1213`
- `internal/ai/suggest/suggest_test.go:1214-1413`
- `internal/cli/ai_specs_test.go:24-60`
- `docs/proposals/ai/05-spec-suggestions.md:317-345`
- `tasks/learnings.md:2414-2419`
- `tasks/learnings.md:2421-2426`
- `tasks/learnings.md:2428-2433`
- `tasks/learnings.md:2435-2440`
- `task:1`

**Testable:** Yes — through `suggest.Specs` with `llm.Fake` and canned answers, and through `cli.RunAISpecs` with
the stand-in gateways.

**Certainty:** medium — `specFor` and `schemaOf` (`internal/ai/suggest/answer.go:66-95`,
`internal/ai/suggest/schema.go:12-47`) are the precedents, and `when` is already an `anyOf` of elements; no spec
of a suggestion has had a list of events as its `then`, and no `then` has had two arms.

**Blast radius:** high — from this task on, `emod ai specs` sends the outcome gaps of a slice and the declarations
of their events, from the user's model, to the host of the configured provider with the API key
(`tasks/learnings.md:2491-2496`).

**Verification:** `go test -tags unit ./internal/ai/suggest/... ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 1

### Task 4: Ask for the spec of each outcome gap in the request

**Behavior:** The system prompt opens with what a gap is, then has one text for each kind of gap that the slice
holds: the rejection text as now, and an outcome text. The outcome text says that `given` is a history that leads
the command to the outcome, `when` is the command of the gap, `then` is a list of events that holds the event of
the gap and names only the outcome events of the gap, and the payload values agree across the spec. The system
prompt holds the description of `spec/outcome-without-spec` when the slice holds an outcome gap. The user turn
writes an outcome gap with its number, its kind, its command, its event and its outcome events, then its boundary
and its findings, and leaves out the line of findings for a gap that carries none. It holds the declaration of
each outcome event that another slice declares, once.

**Acceptance Criteria:**
- [x] The system prompt of "Borrow a Copy" holds the rejection text, the outcome text and the description of
  `spec/outcome-without-spec`; the system prompt of a slice with only rejection gaps holds no outcome text, and that
  of a slice with only outcome gaps holds no rejection text.
- [x] The leaf that the system prompt holds the description of each rule that a gap carries and of
  `spec/given-outside-boundary`, and of no other rule, holds `spec/outcome-without-spec` for the worked example.
- [x] The user turn of the worked example writes gap 3 on a line that starts with `Gap 3` and names
  `outcome-without-spec`, `BorrowCopy`, `ReservationCollected` and `CopyBorrowed`, then its boundary and its one
  finding; gaps 1 and 2 are written as before.
- [x] An outcome event that another slice declares is in the user turn once, as the file writes it, with its
  fields; an outcome event of the slice is only in the slice.
- [x] No text of the prompt says that a rejection spec has no outcome.

**Affected Files/Modules:**
- `internal/ai/suggest/prompt.go` — the opening and the text of each kind in `specsPrompt` and `systemPrompt`;
  `writeGap`; `declarationsOutside`
- `internal/ai/suggest/suggest_test.go` — the leaves of this task in the group "prompt"

**Patterns to Follow:**
- `internal/ai/suggest/prompt.go:11-41`
- `internal/ai/suggest/prompt.go:43-84`
- `internal/ai/suggest/prompt.go:94-112`
- `internal/ai/suggest/suggest_test.go:888-1037`
- `tasks/learnings.md:2100-2105`
- `tasks/learnings.md:2282-2287`
- `tasks/learnings.md:2295-2300`
- `tasks/learnings.md:2484-2489`
- `task:3`

**Testable:** Yes — through the requests that `llm.Fake` records for `suggest.Specs`.

**Certainty:** medium — `systemPrompt`, `userTurn` and `declarationsOutside` (`internal/ai/suggest/prompt.go:26-112`)
build the request; a system prompt with one text for each kind of gap has no precedent, and
spec-suggestions/US-004 writes the same structure in parallel.

**Blast radius:** high — the task changes what each request sends to the host of the configured provider.

**Verification:** `go test -tags unit ./internal/ai/suggest/...`

**Depends on:** Task 3

### Task 5: Name the outcome gaps in the output and the docs of emod ai specs

**Behavior:** The words of `emod ai specs` no longer say that it suggests only rejection specs. A run with no gap
prints `No slice of <path> has a gap, so emod makes no model call.`, and with `--slice`
`No slice that --slice names has a gap, so emod makes no model call.`. The usage of the command is
`Suggest the specs that each slice lacks and print them as a diff; the file does not change`. The README row and
the row of the command table of the AI guide drop "rejection". The section of the AI guide is
`## Suggest specs`: it names `spec/outcome-without-spec` among the findings that make a gap, shows the worked
example with 3 gaps and 3 specs, and its exit code 0 row says "the model has no gap". The paragraph of
`emod ai specs` in "Data that leaves your machine" is read against `userTurn`, `systemPrompt` and `schemaOf`, and
changes only where they send something that it does not name.

**Acceptance Criteria:**
- [ ] The two lines of a run with no gap are exactly the two texts above; the leaves that pin them read the new
  texts.
- [ ] `emod ai specs --help` shows the usage above.
- [ ] The README row and the row of the command table of the AI guide describe `emod ai specs` with no word
  "rejection".
- [ ] The docs leaves of `TestAISpecs` read the section `## Suggest specs`, which names the flags, says that the
  command never changes the file, names `spec/outcome-without-spec` once in its list of findings, and has the
  exit code rows; the exit code 0 row says that the model has no gap.
- [ ] The example of the section shows `slice "Borrow a Copy": 3 gaps`, `attempt 1: closes 3 gaps, adds no diagnostic`,
  the three specs and `3 suggestions.`, as the leaf of the worked example through the stand-in gateway prints them.
- [ ] Each item that `userTurn`, `systemPrompt` and `schemaOf` copy from the file is named once in the data
  paragraph, and the leaf of that paragraph passes.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the two lines of a run with no gap
- `internal/cli/app.go` — the usage of `emod ai specs`
- `internal/cli/ai_specs_test.go` — the leaves of the two lines, the help leaf and the docs leaves
- `README.md` — the row of `emod ai specs`
- `site/content/docs/ai.md` — the row of the command table, the section `## Suggest specs`, and the data
  paragraph where the request builders send more than it names

**Patterns to Follow:**
- `internal/cli/ai_specs.go:58-65`
- `internal/cli/app.go:386-399`
- `internal/cli/ai_specs_test.go:412-434`
- `internal/cli/ai_specs_test.go:870-921`
- `site/content/docs/ai.md:214-290`
- `site/content/docs/ai.md:557-566`
- `tasks/learnings.md:1156-1161`
- `tasks/learnings.md:2512-2517`
- `task:4`

**Testable:** Yes — through `cli.RunAISpecs`, `emod ai specs --help` and the docs leaves of `TestAISpecs`.

**Certainty:** high — the lines, the usage and the docs leaves exist (`internal/cli/ai_specs.go:58-65`,
`internal/cli/ai_specs_test.go:870-921`); the change is their words.

**Blast radius:** high — the AI guide states what each call sends to the host of the provider, and a wrong
paragraph is a wrong claim about the user's data.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the gap list first, kept out of the suggestion (Task 1), then the guard that ties it to the lint rule
  (Task 2), then the answer that can state a list of events, which puts the gaps into the request (Task 3), then
  the prompt text for them (Task 4), then the words of the command and the docs (Task 5). Each task leaves the
  suite green: the restriction of Task 1 keeps `emod ai specs` as it is until Task 3 lifts it with the render.
- Criteria: the outcome gap and the worked example in Tasks 1 and 3; the `then` that names only outcome events,
  and the payloads, in Task 3; the agreement with `spec/outcome-without-spec` in Tasks 1 and 2.
- Certainty: Tasks 1, 2 and 5 repeat code of the repository; Tasks 3 and 4 are medium, because no `then` of a
  suggestion has been a list of events, and the prompt gets one text for each kind.
- Blast radius: low until the request holds the outcome gaps (Task 3); high from there, because the request goes
  to the provider and the docs state what it holds.
