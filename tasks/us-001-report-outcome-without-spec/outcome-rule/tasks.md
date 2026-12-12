# `emod lint` reports each outcome of an exercised command that no spec of its slice names

## Contents
1. Task 1: State each outcome of an exercised command in the models that the repository checks
2. Task 2: Report each event entry whose command a spec of its slice exercises and whose event no `then` of those specs names
3. Task 3: State the rule in the section on flows of the DSL reference

## Story Reference

`user-stories/spec-suggestions.md` → **US-001: Report an outcome event that no spec names** (story ID
`spec-suggestions/US-001`, goals G1 and G2 of `docs/proposals/ai/05-spec-suggestions.md`). The design is the row
"Outcome event with no spec" of section "1. The gap list (no AI)" of the proposal
(`docs/proposals/ai/05-spec-suggestions.md:81-103`) and Phase 2 of its implementation plan (`:407-409`); the worked
example is at `docs/proposals/ai/05-spec-suggestions.md:284-313`. The assumption "When `spec/outcome-without-spec`
reports" of the stories file (`user-stories/spec-suggestions.md:345-349`) settles when the rule reports.

This change adds the lint rule `spec/outcome-without-spec`. For each `command -> event:` entry, it reports the
event when a spec of the same slice exercises the command and no spec of that slice states the event as an
outcome of the command. A model author sees each branch of a command that has no scenario, with no AI. The
predicate of the rule is an exported function of `internal/linter`, as the predicates of the three rejection
rules are, so that the gap list of `internal/specs` can give a gap for each finding with the same predicate.

The criteria of the story that this change satisfies:

1. `emod lint` reports `spec/outcome-without-spec` for each event in a `command -> event:` entry that no `then`
   list of a spec in the same slice names. The finding names the command and the event, and points at the line
   of the flow entry. For the slice "Borrow a Copy" of the worked example in the proposal, the rule reports
   `ReservationCollected` and does not report `CopyBorrowed`.
2. The rule reports an event only when a spec of the same slice names its command in `when`. A command that no
   spec exercises gets only the finding of `spec/command-without-spec`, and a model with no specs gets no
   finding of this rule.
3. A `then` list that names the event with other events, or with a payload, counts as a spec for the event. A
   spec in another slice does not count, as for `flow/rejection-without-spec`.
4. The finding has the severity info, as the findings of `flow/rejection-without-spec` and
   `spec/command-without-spec` have.
5. The finding shows in each place that lists lint findings: `emod lint` and `emod validate` in text and JSON,
   the editor through the language server, the MCP tool `emod_check`, and the diagnostics panel of the web
   viewer and the desktop app.
6. `emod lint --explain spec/outcome-without-spec` and the MCP tool `emod_explain_rule` print a description of
   the rule. The DSL reference states the rule in the section on flows, next to `flow/rejection-without-spec`.

How this change reads the criteria, where the story does not settle them:

- **A spec states an outcome when both halves match.** An event entry `C -> E` is stated by a spec of its slice
  whose `when` names `C` and whose `then` list names `E`. A spec of another command whose `then` names `E` does not
  state it, as `exercisesRejection` (`internal/linter/linter.go:248-262`) matches both the command and the
  invariant of a rejection entry. Criterion 1 reads "no `then` list of a spec in the same slice"; the two readings
  differ only for a spec of another command that names the event.
- **A spec exercises a command whatever its `then`.** A slice whose only spec of `C` is a rejection spec reports
  each event entry of `C`. This is criterion 2 as written.
- **A command that only a spec of another slice exercises** gets no finding of this rule, and no finding of
  `spec/command-without-spec`, because that rule matches the command across the model. This is criterion 2 and
  criterion 3 as written.
- **The names of the entry are read as written.** The rule does not resolve the command or the event against the
  declarations, as `flow/rejection-without-spec` does not. An entry with an empty command name or event name gets
  no finding, because the parser keeps an empty name in a source that does not parse
  (`tasks/learnings.md:1800-1805`).
- **The position and the message.** The finding sits at the event name of the entry, on the line of the entry, as
  `flow/rejection-without-spec` sits at the invariant name. The message is `command "<command>" can produce event
  "<event>", but no spec on this slice states that outcome`.
- **The surfaces.** Each surface that lists lint findings reads `linter.Lint` through `internal/oracle`: `emod lint`
  and `emod validate` (`internal/cli/lint.go:107`, `internal/cli/validate.go:27`), the language server
  (`internal/lsp/server.go:390`), `emod_check` (`internal/mcp/server.go:291`), and the pipeline of the web viewer and
  the desktop app (`internal/pipeline/pipeline.go:58`). `emod lint --explain` and `emod_explain_rule` both read
  `linter.RuleDescription` (`internal/cli/lint.go:81`, `internal/mcp/server.go:306`). So the rule needs no code on
  any surface. The leaves pin it at the CLI and at `oracle.Check`, the chain that the other surfaces call.
- **The repository's own models.** Every lint finding makes `emod validate` exit 1, and many leaves hold a model to
  a clean check or to an exact list of findings. A prototype of the rule over the suite named the models that
  trip it; each gets a spec that states its outcome before the rule exists.

## Boundaries

**Out of scope:**
- From the stories file: the spec export `emod specs export`; the action Suggest Specs of the desktop app; the MCP
  prompt `suggest-specs` and an MCP tool for the gap list; the evaluation corpus; new invariants or new outcomes;
  lint rules for a view slice or an automation slice with no spec; a check that a spec is right for the business.
- A gap for an outcome event, and any suggestion of a spec: the gap list of `internal/specs` does not change, and
  no surface asks a language model for anything.
- Any change to what `flow/rejection-without-spec`, `spec/command-without-spec`, `spec/no-rejection-path` and
  `spec/invariant-never-exercised` report: each keeps its findings, its messages, its positions and its severity.
- Any change to the code of a surface: the language server, the MCP server, the pipeline, the web viewer and the
  desktop app list the new findings through the chain they already call.
- A resolution of the names of an event entry against the declarations; the validator reports an undeclared event.
- A new event entry in any model: the models of the repository get specs for the outcomes that they already state.

**Deferred:** A spec suggestion that closes a finding of this rule, and the gap that carries the finding.

## Codebase Context

- **The precedent rule.** `RejectionWithoutSpec` (`internal/linter/linter.go:231-246`) answers the finding of
  `flow/rejection-without-spec` for one rejection entry of a slice, at info, through `info`; `exercisesRejection`
  (`linter.go:248-262`) matches both halves of the entry against the specs of the slice. `checkSlice`
  (`linter.go:169-229`) calls it for each rejection entry of each slice, and `Lint` (`linter.go:50-155`) calls
  `checkSlice` over `ctx.SliceRefs()`, which covers both slice homes, then sorts by position.
  `checkCommandWithoutSpec` (`linter.go:691-699`) is the model-wide rule for a command that no spec exercises.
- **Event entries.** `ast.Flow` (`internal/ast/ast.go:305-311`) holds `CommandName`, `CommandPos`, `EventName` and
  `EventPos`; `Slice.Flows` holds the `command -> event:` entries and `Slice.Rejections` the other kind
  (`ast.go:313-324`). A `then` list is `*ast.ThenEvents` with `Events []*ast.SpecElement` (`ast.go:239-243`); the
  other shapes are `ThenRejected`, `ThenView` and `ThenCommand`.
- **Rule names and descriptions.** `ruleDescriptions` (`internal/linter/descriptions.go:32-62`) feeds
  `RuleDescription`, `Rules()`, `emod lint --explain`, `emod_explain_rule`, the `emod://rules` resource, and the
  grounding text of every AI prompt (`internal/ai/grounding/grounding.go:17-20`). The guard in
  `internal/linter/descriptions_test.go:47-56` requires a description for each rule name that a call of `info`,
  `warning` or `errorEntry` sets as a string literal. `descriptions.go` is not gofmt-clean, so its entry is added by
  hand (`tasks/learnings.md:1772-1777`).
- **Tests of the precedent.** The group `flow/rejection-without-spec` of `TestLint` in internal/linter
  (`internal/linter/linter_test.go:4234-4423`) builds models from the AST; `linesReportedBy` and `reportedLines`
  (`linter_test.go:7333-7355`) give whole formatted lines. The CLI group (`internal/cli/lint_test.go:1064-1182`)
  holds a fixture that trips that rule and no other, with text, JSON and validate leaves; `TestLintExplain`
  (`lint_test.go:1903-2060`) pins phrases of each description and lists each rule. `cmd/emod/main_test.go:536-555`
  pins the number of rules, and only `task test:integration` runs it (`tasks/learnings.md:1779-1784`).
- **The worked example.** `test.SpecGapLibraryLending` (`internal/test/fixtures.go:953`) is the library model of the
  proposal; its slice "Borrow a Copy" has the happy-path spec that names `CopyBorrowed` and not
  `ReservationCollected`. The leaf "rejection specs that a slice lacks" of `TestCheck`
  (`internal/oracle/oracle_test.go:188-198`) pins its three findings as whole lines.
- **The models that the rule trips.** A prototype of the rule (both halves, empty names skipped) over the suite on
  main failed these leaves, and no other: the clean leaf of `test.EveryConstructLibraryLending`
  (`internal/oracle/oracle_test.go:89-93`; slice "Borrow Copy", `BorrowCopy -> LoanOpened`); the text and JSON
  leaves of `rejectionWithoutSpecEmod` (`internal/cli/lint_test.go:1073-1171`; `BorrowCopy -> CopyBorrowed` and
  `ReturnCopy -> CopyReturned`); the three conversion leaves of `TestPropose` that read `lendingInAggregateMode` and
  `lendingInDCBMode` (`internal/ai/edit/edit_test.go:119-205`, `:634-676`); the leaf that each fenced block of the
  DCB brief passes the check (`internal/ai/dcb/prompt_test.go:125-134`, for `internal/ai/dcb/brief.md:189-258`);
  the leaf "a slice stating no rejection edge reports nothing however many specs and flows it declares"
  (`internal/linter/linter_test.go:4375-4382`); the oracle leaf of `test.SpecGapLibraryLending`; and the rule count
  of `cmd/emod/main_test.go:551`. With a spec for each of those outcomes, only the oracle leaf of the worked example
  and the rule count moved, and `task test:unit` and `task test:integration` passed. The examples, the
  `internal/parser/testdata` models and the fenced blocks of `README.md` and `docs/dsl-reference.md` trip nothing.
- **A transcription.** `everyConstructFormattedEmod` (`internal/cli/fmt_test.go:1084-1452`) restates what `emod fmt`
  writes for `test.EveryConstructLibraryLending`, and the leaf at `fmt_test.go:1870-1874` compares the two, so a
  change to the fixture moves it (`tasks/learnings.md:443-446`).
- **The DSL reference.** Section `## 7. Flows` (`docs/dsl-reference.md:629-652`) states
  `flow/rejection-without-spec` in its last bullet (`:650`); `view/never-read` (`:440`) is the form of a bullet that
  names its explain command. `docs/dsl_reference_test.go:38-44` pins the explain command of each rule about a
  screen.

## Tasks

### Task 1: State each outcome of an exercised command in the models that the repository checks

**Behavior:** Each model that a leaf of the repository holds to a clean check, or to an exact list of findings,
states each outcome of an exercised command: for each event entry whose command a spec of its slice exercises, a
spec of that slice whose `when` names the command lists the event in its `then`. The models are
`test.EveryConstructLibraryLending`, the CLI fixture `rejectionWithoutSpecEmod`, the edit fixtures
`lendingInAggregateMode` and `lendingInDCBMode`, the worked conversion of the DCB brief, and the slice of the
`TestLint` leaf "a slice stating no rejection edge reports nothing however many specs and flows it declares". No
rule reads this yet, and each leaf that reads these models passes.

**Acceptance Criteria:**
- [x] In each of the models above, each event entry whose command a spec of its slice exercises has a spec of that
  slice whose `when` names the command and whose `then` list names the event. The added spec or `then` entry
  states what the domain does, such as lending a copy, opening a loan or taking a copy back, and adds no event
  entry, no event and no command.
- [x] `test.EveryConstructLibraryLending` keeps each property that its comment (`internal/test/fixtures.go:2719-2743`)
  names as load-bearing, among them a payload short enough to stay on one line and one long enough to wrap, and
  the comment names the new rule beside `view/never-read` as a rule that the fixture keeps clean.
- [x] The paragraph of `internal/ai/dcb/brief.md` above its worked conversion stays true of each spec that the
  conversion holds, and each fenced block of the brief passes `oracle.Check` and equals what `emod fmt` prints for
  it. `lendingInAggregateMode` and `lendingInDCBMode` state the same specs as the worked conversion.
- [x] The `TestLint` leaf keeps its claim: a slice with no rejection entry reports no finding of
  `flow/rejection-without-spec`, however many specs and event entries it has.
- [x] The only expected value that moves is `everyConstructFormattedEmod`, which restates the text of
  `test.EveryConstructLibraryLending`; each other leaf that reads these models passes with no change to its expected
  values.

**Affected Files/Modules:**
- `internal/test/fixtures.go` — `EveryConstructLibraryLending`: the outcome `LoanOpened` of `BorrowCopy`, and its
  comment
- `internal/cli/fmt_test.go` — `everyConstructFormattedEmod`, which restates the fixture
- `internal/cli/lint_test.go` — `rejectionWithoutSpecEmod`: a spec of each slice that states its outcome
- `internal/ai/edit/edit_test.go` — `lendingInAggregateMode` and `lendingInDCBMode`
- `internal/ai/dcb/brief.md` — the worked conversion and the paragraph above it
- `internal/linter/linter_test.go` — the slice of the leaf at `:4375-4382`

**Patterns to Follow:**
- `tasks/completed/us-008-flag-automations-with-no-todo-list.md:211-333`
- `internal/test/fixtures.go:2719-2743`
- `internal/cli/fmt_test.go:1870-1874`
- `internal/ai/dcb/prompt_test.go:125-166`
- `internal/ai/edit/edit_test.go:634-676`
- `tasks/learnings.md:428-431`
- `tasks/learnings.md:443-446`
- `tasks/learnings.md:660-663`
- `tasks/learnings.md:2315-2320`

**Testable:** No — no rule reads the change yet; the leaves that read each model hold it, and the rule of Task 2 is
what observes it.

**Certainty:** high — US-008 moved the models of the repository before its rule existed
(`tasks/completed/us-008-flag-automations-with-no-todo-list.md:211-333`), and a prototype of the rule over the suite
named exactly these models.

**Blast radius:** low — test fixtures and the example of the DCB brief; the brief is static prompt text that holds
no data of the user.

**Verification:** `go test -tags unit ./internal/test/... ./internal/cli/... ./internal/ai/... ./internal/linter/...
./internal/oracle/... ./internal/formatter/... ./internal/diagram/...`, then `mise exec -- task test:unit`.

**Depends on:** None

### Task 2: Report each event entry whose command a spec of its slice exercises and whose event no `then` of those specs names

**Behavior:** `linter.OutcomeWithoutSpec(slice, flow)` answers the finding of `spec/outcome-without-spec` for one
event entry of the slice, or nil. It reports when a spec of the slice names the command of the entry in `when`,
and no spec of the slice whose `when` names that command lists the event in its `then`. `Lint` reports the rule
only through this function, for each event entry of each slice in both homes, at info, at the event name of the
entry, with the message `command "<command>" can produce event "<event>", but no spec on this slice states that
outcome`. `ruleDescriptions` describes the rule, so `emod lint --explain spec/outcome-without-spec`,
`emod_explain_rule` and the `emod://rules` resource print it.

**Acceptance Criteria:**
- [ ] For `test.SpecGapLibraryLending`, `oracle.Check` reports exactly four lines, compared whole: the three of the
  worked example and `spec-gaps.emod:41: [spec/outcome-without-spec] command "BorrowCopy" can produce event
  "ReservationCollected", but no spec on this slice states that outcome`. No line names `CopyBorrowed`.
- [ ] The rule reports an event entry only when a spec of the same slice names its command in `when`, whatever the
  `then` of that spec is; a slice whose only spec of the command is a rejection spec reports each event entry of the
  command. A command that no spec of the slice exercises gets no finding of this rule: in a model with a spec
  elsewhere it gets only the finding of `spec/command-without-spec`, and a model with no spec gets no finding of
  this rule.
- [ ] A spec of the slice whose `when` names the command stops the finding when its `then` list names the event
  alone, with other events, or with a payload. A spec of another slice, a spec of another command whose `then`
  names the event, and a spec whose `then` is `rejected(...)`, `view(...)` or `command(...)` do not stop it.
- [ ] An event entry with an empty command name or an empty event name gets no finding, also beside a `then` list
  that holds an empty name, with the real parser output of a source that does not parse.
- [ ] The rule reports in a slice of an aggregate and in a slice that a `mode dcb` context declares directly.
- [ ] Each finding has the severity info. The leaves of the `spec/outcome-without-spec` group of `TestLint` in
  internal/linter compare whole formatted lines, filtered by the rule name where another rule also reports.
- [ ] For `test.SpecGapLibraryLending` and for each model of the group, the non-nil answers of
  `OutcomeWithoutSpec` over every event entry are, as whole lines, the findings of the rule that `Lint` reports.
- [ ] `TestLint` in internal/cli has a group `spec/outcome-without-spec` with a fixture that trips this rule and no
  other: `emod lint` in text prints the one whole line at the line of the entry and exits 1; `emod lint` in JSON
  gives one record with the severity info, the rule, the file and the line, and exits 1; `emod validate` fails with
  the same line.
- [ ] `emod lint --explain spec/outcome-without-spec` prints a description that says when the rule reports (a spec
  of the slice names the command in `when`), what stops it (a spec of that command on the slice whose `then` lists
  the event), and that a spec of another slice does not count. The description writes DSL syntax as the parser
  reads it, and a leaf of `TestLintExplain` pins these phrases. The list of rules of that test names the rule, and
  `linter.Rules()` lists it.
- [ ] The rule count of `cmd/emod/main_test.go` is 28, so the `emod://rules` resource lists the rule with the
  description that `emod lint --explain` prints.
- [ ] No code of the language server, the MCP server or the pipeline changes. Each other leaf of the repository
  passes with no change to its expected values.

**Affected Files/Modules:**
- `internal/linter/linter.go` — `OutcomeWithoutSpec`, and `checkSlice` calling it for each event entry
- `internal/linter/descriptions.go` — the description, added by hand beside `flow/rejection-without-spec`
- `internal/linter/linter_test.go` — the `spec/outcome-without-spec` group of `TestLint`
- `internal/oracle/oracle_test.go` — the fourth line of the leaf of `test.SpecGapLibraryLending`
- `internal/cli/lint_test.go` — the `spec/outcome-without-spec` group of `TestLint`, a leaf of `TestLintExplain`,
  and the list of rules
- `cmd/emod/main_test.go` — the rule count

**Patterns to Follow:**
- `internal/linter/linter.go:169-229`
- `internal/linter/linter.go:231-262`
- `internal/linter/descriptions.go:32-62`
- `internal/linter/descriptions_test.go:47-56`
- `internal/linter/linter_test.go:4234-4423`
- `internal/linter/linter_test.go:7333-7355`
- `internal/oracle/oracle_test.go:188-198`
- `internal/cli/lint_test.go:1064-1182`
- `internal/cli/lint_test.go:1600-1635`
- `internal/cli/lint_test.go:1903-2060`
- `cmd/emod/main_test.go:536-555`
- `tasks/learnings.md:6-9`
- `tasks/learnings.md:146-149`
- `tasks/learnings.md:151-154`
- `tasks/learnings.md:433-436`
- `tasks/learnings.md:438-441`
- `tasks/learnings.md:1499-1504`
- `tasks/learnings.md:1772-1777`
- `tasks/learnings.md:1779-1784`
- `tasks/learnings.md:1800-1805`
- `tasks/learnings.md:2301-2306`
- `tasks/learnings.md:2329-2334`
- `tasks/learnings.md:2350-2355`
- `task:1`

**Testable:** Yes — through `linter.Lint`, `linter.OutcomeWithoutSpec`, `oracle.Check`, `cli.RunLint`,
`cli.RunValidate` and `cli.RunLintExplain`, and the integration test of `cmd/emod`.

**Certainty:** high — `flow/rejection-without-spec` is the precedent of each part: a slice-local exported
predicate over one flow entry (`internal/linter/linter.go:231-262`), its CLI group (`internal/cli/lint_test.go:1064-1182`)
and its oracle leaf (`internal/oracle/oracle_test.go:188-198`).

**Blast radius:** high — `emod lint` and `emod validate` exit 1 for each model whose slice exercises a command and
leaves one of its outcomes without a spec, a CLI contract that the CI of an author reads; and the description
reaches each AI prompt through `grounding.Text()`.

**Verification:** `go test -tags unit ./internal/linter/... ./internal/oracle/... ./internal/cli/... ./internal/specs/...`,
then `mise exec -- task test:unit` and `mise exec -- task test:integration`; `gofmt -l internal/linter/linter.go
internal/linter/linter_test.go` prints nothing.

**Depends on:** Task 1

### Task 3: State the rule in the section on flows of the DSL reference

**Behavior:** Section `## 7. Flows` of `docs/dsl-reference.md` states `spec/outcome-without-spec` in a bullet next to
the bullet of `flow/rejection-without-spec`: the rule reports at info severity for each `command -> event:` entry
whose command a spec of the slice exercises and whose event no `then` list of a spec of that command on the slice
names, and `emod lint --explain spec/outcome-without-spec` prints the full description. A leaf of
`TestDSLReference` pins that the section names the rule and its explain command.

**Acceptance Criteria:**
- [ ] The bullet follows the bullet of `flow/rejection-without-spec` in section 7, and states when the rule
  reports, what stops it, its severity and its explain command, with the same conditions as the description of the
  rule.
- [ ] A leaf of `TestDSLReference` cuts section 7 from its heading to the next numbered heading, and requires
  `spec/outcome-without-spec` and `` `emod lint --explain spec/outcome-without-spec` `` in it; the leaf fails when the
  bullet sits in another section.
- [ ] No heading of the reference changes, so no anchor moves, and the bullet adds no fenced `emod` block.

**Affected Files/Modules:**
- `docs/dsl-reference.md` — the bullet in section 7
- `docs/dsl_reference_test.go` — a leaf of the group `lint rules`

**Patterns to Follow:**
- `docs/dsl-reference.md:629-652`
- `docs/dsl-reference.md:440`
- `docs/dsl_reference_test.go:38-44`
- `tasks/learnings.md:31-34`
- `tasks/learnings.md:654-658`
- `tasks/learnings.md:1827-1832`
- `task:2`

**Testable:** Yes — through `docs.DSLReference`.

**Certainty:** high — `docs/dsl-reference.md:650` states `flow/rejection-without-spec` in the same section,
`:440` writes a bullet with its explain command, and `docs/dsl_reference_test.go:38-44` pins explain commands.

**Blast radius:** low — documentation that the binary embeds and the MCP server serves; no behaviour changes.

**Verification:** `go test -tags unit ./docs/...`

**Depends on:** Task 2

## Summary

- 3 tasks. The change is one lint rule, and these are its three steps; each task leaves the suite green.
- Order: the models of the repository state their outcomes first (Task 1), because every finding makes
  `emod validate` exit 1 and many leaves hold these models clean; then the rule, its description and every surface
  that lists it (Task 2); then the DSL reference (Task 3).
- Criteria: 1 to 5 and the explain half of 6 in Task 2; the reference half of 6 in Task 3. Task 1 is what lets
  Task 2 land with no other leaf moving.
- Assessments: certainty high for each task, because `flow/rejection-without-spec` is the precedent of each part
  and a prototype measured the models that the rule trips; this is a routine story, and its open points are the
  readings named in the Story Reference. Blast radius high for Task 2, because the rule changes the exit status of
  `emod lint` and `emod validate` for a model that trips it; low for Tasks 1 and 3.
