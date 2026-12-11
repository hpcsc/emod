# The gap list names each rejection spec that a slice lacks, with the lint findings that the spec closes

## Contents
1. Task 1: Give the three rejection rules one predicate that the linter and the gap list both call
2. Task 2: Find a gap for each rejection entry that no spec of its slice exercises
3. Task 3: Find a gap for each invariant that no rejection in its scope names
4. Task 4: Find a gap for each command whose specs state no rejection, in a scope with an invariant
5. Task 5: State the boundary of each gap
6. Task 6: Hold the gap list to the findings of the three rejection rules on every model of the repository

## Story Reference

`user-stories/spec-suggestions.md` → **US-002: Suggest rejection specs for each slice** (goals G1 and G2 of
`docs/proposals/ai/05-spec-suggestions.md`). The design of the gap list is in section "1. The gap list (no AI)"
of the proposal (`docs/proposals/ai/05-spec-suggestions.md:81-103`) and in Phase 2 of its implementation plan;
the worked example is at `docs/proposals/ai/05-spec-suggestions.md:284-359`.

This change adds the package `internal/specs` with `specs.Gaps`: the rejection specs that a model does not
have, found from the model with no AI. Each gap names its slice, the command that its spec exercises, the
invariants that its spec can name, the events that its `given` can name, and each lint finding that its spec
closes. The predicates of the three lint rules move behind exported functions of `internal/linter`, which the
linter and the gap list both call, so the two cannot disagree.

The criteria of the story that this change satisfies:

- The gap list finds the rejection gaps of each slice: a `command -> rejected:` entry that no spec of its slice
  exercises, an invariant that no `then = rejected(...)` spec in its scope names, and a command with specs but
  no rejection spec, in a scope that declares an invariant. Each gap names each lint finding that its spec
  closes. A finding that the spec of another gap closes adds no gap of its own: for the slice "Borrow a Copy" of
  the worked example, the gaps are the two rejection entries, and the `spec/no-rejection-path` finding of
  `BorrowCopy` adds no third gap.
- The gaps and the lint rules agree. For each model in `examples/`, each finding of
  `flow/rejection-without-spec`, `spec/invariant-never-exercised` and `spec/no-rejection-path` belongs to a gap
  of its slice. The one exception is a `spec/no-rejection-path` finding in a scope with no invariant. The
  findings of `emod lint` for these three rules do not change.

How this change reads the criteria, where the story does not settle them:

- **One predicate for each rule.** `linter.RejectionWithoutSpec(slice, rejection)`,
  `linter.InvariantNeverExercised(context, aggregate, invariant)` and `linter.NoRejectionPath(model, command)`
  each answer the finding of their rule for one element, or nil. `Lint` reports the three rules only through
  them, and `specs.Gaps` calls them. So the finding that a gap carries is the entry that `Lint` reports: the same
  rule name, message, position and severity.
- **The kinds.** `specs.RejectionWithoutSpec`, `specs.InvariantNeverExercised` and `specs.NoRejectionPath`,
  named after the rule whose finding the gap carries first.
- **A rejection entry gap.** For each rejection entry that `linter.RejectionWithoutSpec` reports: the slice of
  the entry, the command that the entry names (declared in the context of the slice), and the invariant that
  the entry names (declared in the scope of the slice). An entry with an empty name, or whose command or
  invariant the model does not declare, gets no gap: the validator reports that entry.
- **An invariant that a rejection entry names.** `spec/invariant-never-exercised` counts rejection entries as
  references, so such an invariant has no finding of its own. Its rejection entry gap covers it, and the spec of
  that gap names the invariant. So the invariant gaps are exactly the findings of
  `spec/invariant-never-exercised`.
- **The slice of an invariant gap.** By the assumption of the stories file, the first slice of the scope, in
  source order, that declares a command. The command of the gap is the first command that this slice declares.
  An invariant whose scope declares no command gets no gap, because no spec can name a command there: this is
  a second exception to the agreement of the criterion, next to the one that the story names.
- **A command finding that another gap closes.** A `spec/no-rejection-path` finding of a command adds no gap
  when another gap of the model has that command, because the spec of that gap states a rejection of the
  command. The finding is then the second finding of each such gap. Otherwise, in a scope that declares an
  invariant, the finding makes a gap of kind `specs.NoRejectionPath` in the slice that declares the command,
  whose spec can name each invariant of the scope. In a scope with no invariant, it makes no gap.
- **The scope.** The aggregate of a slice nested in an aggregate; the context of a slice declared directly on a
  `mode dcb` or `mode mixed` context. A rejection in an aggregate slice must name an invariant of that aggregate
  (`tasks/learnings.md:720-724`).
- **The boundary.** For a slice in an aggregate, each event that the slices of that aggregate declare, their
  own events and the events that their translations declare, in declaration order. For a slice declared
  directly on a context, each event of the `decides_on` clause of the command, resolved in that context; for a
  command with no `decides_on`, each event that the context declares, because `spec/given-outside-boundary`
  checks nothing for it. The boundary holds events, not names, so that the fields and the tags of each event are
  at hand.
- **The order.** The gaps come slice by slice in source order. Within a slice: the rejection entry gaps in the
  order of the flow, then the invariant gaps in the order of their declaration, then the command gaps in the
  order of their declaration.
- **The worked example.** `test.SpecGapLibraryLending` in `internal/test/fixtures.go` is the library model of
  the worked example: the slice "Borrow a Copy" as the proposal writes it, and a slice "Reserve a Copy" that
  declares `CopyReserved` and reports nothing. `oracle.Check` reports exactly the three findings that the
  proposal shows.

## Boundaries

**Out of scope:**
- A gap for a command that no spec exercises, for an outcome event that no `then` list names, for a view slice
  or for an automation slice: the gap list holds rejection gaps only.
- The lint rule `spec/outcome-without-spec`.
- Any change to what `emod lint`, `emod validate`, the language server, the MCP tools, the web viewer or the
  desktop app report: the three rules keep each finding, its message, its position and its severity.
- Any surface for the gap list: no command, no MCP tool and no desktop binding reads it.
- Any model call, and any import of `internal/llm` by `internal/specs` or `internal/linter`.
- The walk of `spec/given-outside-boundary`: it keeps its own code, and the gap list states the boundary beside
  it.
- The spec export of Phase 1 of the proposal, which will share the package `internal/specs`.

**Deferred:** Asking a language model for a spec that closes a gap, the check of that spec, and the command
that prints it.

## Codebase Context

- **The three rules.** `Lint` (`internal/linter/linter.go:50-159`) builds `exercisedCommands` and
  `commandsWithRejection` model-wide, keyed by command name (`linter.go:97-110`), and walks each slice with
  `checkSlice` (`linter.go:140-146`, `linter.go:175-229`). `checkRejectionsWithoutSpec` and `exercisesRejection`
  (`linter.go:231-266`) are slice-local. `checkNoRejectionPath` (`linter.go:711-719`) reports at the name of the
  command; `checkCommandWithoutSpec` (`linter.go:701-709`) shares its maps and stays as it is.
  `checkInvariantNeverExercised`, `rejectionReferences` and `scopeUnexercisedInvariants`
  (`linter.go:816-881`) walk each context and each aggregate, and count both rejection specs and rejection
  entries as references.
- **Rule names.** `internal/linter/descriptions_test.go:47-56` and its `reportedRules` (`:82-133`) parse every
  non-test file of the package: a rule name is set only through `info`, `warning` and `errorEntry`, as a string
  literal (`tasks/learnings.md:1499-1504`).
- **The tests of the three rules.** `TestLint` groups `flow/rejection-without-spec`
  (`internal/linter/linter_test.go:4234-4423`), `spec/no-rejection-path` (`linter_test.go:4759-5023`) and
  `spec/invariant-never-exercised` (`linter_test.go:5024-5500`), with `linesReportedBy` and `reportedLines`
  (`linter_test.go:7238-7260`).
- **Scopes and boundaries.** `ast.Model.SliceRefs` and `ast.Context.SliceRefs` (`internal/ast/ast.go:49-131`)
  answer each slice with its context and its aggregate, in source order. `declarationsIn`
  (`internal/linter/linter.go:917-944`) resolves commands and events within one context, over both slice homes
  and translation events; `checkGivenOutsideBoundary` (`linter.go:954-1020`) is the check that the boundary must
  not be wider than (`tasks/learnings.md:606-610`).
- **Fixtures.** `test.RejectionLibraryLending` (`internal/test/fixtures.go:754-952`) has rejection entries in an
  aggregate and in a DCB context, with specs; `test.InvariantLibraryLending` (`fixtures.go:407-540`) has five
  invariants and no rejection; `test.WithoutSpecs` (`fixtures.go:3974-3985`) copies a model with no spec.
  `internal/oracle/oracle_test.go:174-186` pins the findings of a fixture as whole lines.
- **Examples.** `examples/*.emod` hold three models that validate clean and one authored to fail;
  `internal/cli/validate_test.go:1302` reads the folder. The clean models report none of the three rules as they
  are, so the agreement guard also reads them with their specs removed.

## Tasks

### Task 1: Give the three rejection rules one predicate that the linter and the gap list both call

**Behavior:** `internal/linter` exports `RejectionWithoutSpec(slice, rejection)`,
`InvariantNeverExercised(context, aggregate, invariant)` and `NoRejectionPath(model, command)`. Each answers the
finding of its rule for one element, or nil when the rule does not report it. `InvariantNeverExercised` takes a
nil aggregate for an invariant of the context. `Lint` reports the three rules only through these functions, and
reports the same findings as before.

**Acceptance Criteria:**
- [x] `Lint` decides `flow/rejection-without-spec`, `spec/invariant-never-exercised` and `spec/no-rejection-path`
  only through the three exported functions; no other function of the package decides them.
- [x] Each leaf of the groups `flow/rejection-without-spec`, `spec/no-rejection-path` and
  `spec/invariant-never-exercised` of `TestLint`, each leaf of `TestCheck` in `internal/oracle`, and
  `TestRuleDescription` pass with no change to their expected values.
- [x] For `test.WithoutSpecs` of `test.RejectionLibraryLending`, for `test.InvariantLibraryLending`, and for a model
  of the test in which two commands have only happy-path specs, the non-nil answers of each function over every
  element of its kind are, as whole formatted lines, the findings of its rule that `Lint` reports for the model;
  each of the three rules reports at least one finding across these models.
- [x] Each function answers nil for an element that its rule does not report: a rejection entry that a spec of
  its slice exercises, an invariant that a rejection names, a command that no spec exercises, and a command with
  a rejection spec.

**Affected Files/Modules:**
- `internal/linter/linter.go` — the three exported functions, and `Lint` calling them
- `internal/linter/linter_test.go` — a group of `TestLint` for the three functions

**Patterns to Follow:**
- `internal/linter/linter.go:97-110`
- `internal/linter/linter.go:231-266`
- `internal/linter/linter.go:701-719`
- `internal/linter/linter.go:816-881`
- `internal/linter/linter_test.go:7238-7260`
- `internal/linter/descriptions_test.go:47-56`
- `tasks/learnings.md:438-442`
- `tasks/learnings.md:1499-1504`
- `tasks/learnings.md:1513-1518`

**Testable:** Yes — through `linter.Lint` and the three exported functions, with models parsed from the shared
fixtures.

**Certainty:** high — each predicate exists at `internal/linter/linter.go:231-266`, `:711-719` and `:816-881`;
the change puts it behind an exported name, and the groups of `TestLint` pin each line it reports.

**Blast radius:** low — the lint output of every surface reads these rules, and the existing groups fail on a
moved line; no data and no setting changes.

**Verification:** `go test -tags unit ./internal/linter/... ./internal/oracle/...`, and `gofmt -l internal/linter`
prints nothing.

**Depends on:** None

### Task 2: Find a gap for each rejection entry that no spec of its slice exercises

**Behavior:** `specs.Gaps(model)` answers a gap of kind `specs.RejectionWithoutSpec` for each rejection entry that
`linter.RejectionWithoutSpec` reports. The gap holds its slice as an `ast.SliceRef`, the command that the entry
names, the invariant that the entry names as its one invariant, and the finding of the entry as its first
finding. `test.SpecGapLibraryLending` holds the library model of the worked example of the proposal.

**Acceptance Criteria:**
- [x] `oracle.Check` of `test.SpecGapLibraryLending` reports exactly three lines: `spec/no-rejection-path` for
  `BorrowCopy`, and `flow/rejection-without-spec` for `OneLoanPerCopy` and for `FiveLoansPerMember`, with the
  messages of the worked example; the leaf compares whole lines.
- [x] Its slice "Borrow a Copy" declares `BorrowCopy`, `CopyBorrowed` and `ReservationCollected`, the four flow
  entries of the worked example and its one spec "borrows a copy no one holds"; its slice "Reserve a Copy"
  declares `CopyReserved` with a field `reservationId` of type `uuid`. `formatter.Format` of the parsed fixture
  gives the fixture back byte for byte, so a diff against it holds only what a change adds.
- [x] For `test.SpecGapLibraryLending`, `Gaps` answers two gaps of "Borrow a Copy", in the order of the flow: each
  of kind `specs.RejectionWithoutSpec`, with the command `BorrowCopy` and the invariant `OneLoanPerCopy`, then
  `FiveLoansPerMember`, and each with the finding of its entry first.
- [x] For `test.WithoutSpecs` of `test.RejectionLibraryLending`, `Gaps` answers a rejection entry gap for each of
  its three rejection entries, in the aggregate `Loan` and in the DCB context "Reading Room".
- [x] A rejection entry that a spec of its own slice exercises gets no gap; a rejection spec in another slice
  does not stop the gap.
- [x] A rejection entry with an empty name, or whose command or invariant the model does not declare, gets no
  gap; a nil model and a model with no rejection entry answer no gap.
- [x] The leaves compare a plain record of each gap (kind, slice name, command name, invariant names, finding
  lines) with values written in the test, in one `require.Equal`.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — new; `Gap`, `Kind`, `Gaps` and the rejection entry gaps
- `internal/specs/gaps_test.go` — new; `TestGaps` with a group for rejection entries
- `internal/test/fixtures.go` — `SpecGapLibraryLending`
- `internal/oracle/oracle_test.go` — a leaf that pins the three findings of `SpecGapLibraryLending`

**Patterns to Follow:**
- `internal/linter/linter.go:231-266`
- `internal/linter/linter.go:917-944`
- `internal/ast/ast.go:49-131`
- `internal/test/fixtures.go:754-952`
- `internal/test/fixtures.go:3974-3985`
- `internal/oracle/oracle_test.go:174-186`
- `docs/proposals/ai/05-spec-suggestions.md:284-313`
- `tasks/learnings.md:131-134`
- `tasks/learnings.md:151-155`
- `tasks/learnings.md:171-175`
- `tasks/learnings.md:1800-1805`
- `task:1`

**Testable:** Yes — through `specs.Gaps` with models parsed by `oracle.Parse`, and `oracle.Check` for the
fixture.

**Certainty:** high — the predicate is `linter.RejectionWithoutSpec` of Task 1, and `declarationsIn`
(`internal/linter/linter.go:917-944`) resolves a command within one context over both slice homes.

**Blast radius:** low — a new package that no surface calls, and a fixture that only tests read.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/oracle/... ./internal/test/...`

**Depends on:** Task 1

### Task 3: Find a gap for each invariant that no rejection in its scope names

**Behavior:** `Gaps` answers a gap of kind `specs.InvariantNeverExercised` for each invariant that
`linter.InvariantNeverExercised` reports. Its slice is the first slice of the scope, in source order, that
declares a command; its command is the first command that the slice declares; its one invariant is the
invariant, and its first finding is the finding of the invariant. An invariant whose scope declares no command
gets no gap.

**Acceptance Criteria:**
- [x] For `test.InvariantLibraryLending`, `Gaps` answers five invariant gaps: `OneCopyPerLoan` and
  `FiveCopiesPerMember` in "Borrow Copy" with the command `BorrowCopy`, and `OneReaderPerDesk`,
  `OneDeskPerReader` and `DeskFreeAtClosing` in "Claim Desk" with the command `ClaimDesk`, each with its finding.
- [x] In a scope whose first slice declares no command (a view slice first), the gap goes to the first slice that
  declares one.
- [x] A slice that declares two commands gives the gap its first command.
- [x] An invariant whose scope declares no command gets no gap.
- [x] An invariant that a rejection entry with no spec names gets no invariant gap, and the rejection entry gap of
  that entry names it.
- [x] Within a slice, the invariant gaps come after the rejection entry gaps, in the order of the declaration of
  their invariants.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — the invariant gaps
- `internal/specs/gaps_test.go` — a group for invariants

**Patterns to Follow:**
- `internal/linter/linter.go:816-881`
- `internal/test/fixtures.go:407-540`
- `internal/ast/ast.go:91-131`
- `tasks/learnings.md:720-724`
- `task:2`

**Testable:** Yes — through `specs.Gaps` with `test.InvariantLibraryLending` and small sources in the test.

**Certainty:** medium — the predicate is `linter.InvariantNeverExercised` of Task 1 and `Context.SliceRefs`
(`internal/ast/ast.go:91-113`) gives the slices of a scope in source order; the choice of the slice and the
command of an invariant gap has no precedent in the repository.

**Blast radius:** low — a new package that no surface calls.

**Verification:** `go test -tags unit ./internal/specs/...`

**Depends on:** Task 2

### Task 4: Find a gap for each command whose specs state no rejection, in a scope with an invariant

**Behavior:** For each command that `linter.NoRejectionPath` reports, `Gaps` adds the finding as the second
finding of each other gap of the model whose command is that command. When no such gap exists and the scope of
the slice that declares the command declares an invariant, `Gaps` answers a gap of kind `specs.NoRejectionPath`
in that slice, with the command, each invariant of the scope in declaration order, and the finding. In a scope
with no invariant, the finding makes no gap.

**Acceptance Criteria:**
- [x] For `test.SpecGapLibraryLending`, the finding of `spec/no-rejection-path` for `BorrowCopy` is the second
  finding of each of the two gaps of "Borrow a Copy", and `Gaps` answers no third gap.
- [x] A command that only happy-path specs exercise, with no rejection entry, in an aggregate with two invariants,
  answers one gap of kind `specs.NoRejectionPath` whose invariants are the two, in declaration order.
- [x] The same command in an aggregate with no invariant answers no gap.
- [x] A command that is the command of an invariant gap adds its finding to that gap and answers no gap of its
  own.
- [x] Within a slice, the command gaps come after the rejection entry gaps and the invariant gaps.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — the command gaps, and the finding added to another gap
- `internal/specs/gaps_test.go` — a group for commands

**Patterns to Follow:**
- `internal/linter/linter.go:97-110`
- `internal/linter/linter.go:711-719`
- `internal/linter/linter_test.go:4759-5023`
- `docs/proposals/ai/05-spec-suggestions.md:86-98`
- `user-stories/spec-suggestions.md:337-341`
- `task:3`

**Testable:** Yes — through `specs.Gaps` with `test.SpecGapLibraryLending` and small sources in the test.

**Certainty:** medium — the predicate is `linter.NoRejectionPath` of Task 1; adding a finding to the gap whose
spec closes it is new, and the assumption "one gap for each spec" of the stories file decides it.

**Blast radius:** low — a new package that no surface calls.

**Verification:** `go test -tags unit ./internal/specs/...`

**Depends on:** Task 3

### Task 5: State the boundary of each gap

**Behavior:** Each gap holds its boundary: the events that a `given` of its spec can name. For a slice in an
aggregate, each event that the slices of that aggregate declare, their own and their translations', in
declaration order. For a slice declared directly on a context, each event of the `decides_on` clause of the
command of the gap, resolved in that context; for a command with no `decides_on`, each event that the context
declares.

**Acceptance Criteria:**
- [x] For `test.SpecGapLibraryLending`, the boundary of each gap of "Borrow a Copy" is each event of the
  aggregate `Loan`, `CopyReserved` among them, in declaration order.
- [x] For `test.WithoutSpecs` of `test.RejectionLibraryLending`, the gap of `ClaimDesk`, a DCB command with no
  `decides_on`, has the events `DeskClaimed` and `DeskReleased`, and the gap of `BorrowCopy` has the events of
  the aggregate `Loan` and no event of "Reading Room".
- [x] A rejection entry of a DCB command whose `decides_on` lists one event of two that the context declares has
  that one event as its boundary.
- [x] An event that another context declares with the same name is not in the boundary, and the boundary holds
  the event of its own context.
- [x] An event that a translation of a slice of the aggregate declares is in the boundary.
- [x] For each gap of `test.SpecGapLibraryLending`, of `test.WithoutSpecs` of `test.RejectionLibraryLending` and
  of the DCB model of the test, a spec added to the slice of the gap, whose `given` names each event of the
  boundary and whose `when` names the command of the gap, adds no finding of `spec/given-outside-boundary` to
  `oracle.Check`.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — the boundary of each gap
- `internal/specs/gaps_test.go` — a group for the boundary

**Patterns to Follow:**
- `internal/linter/linter.go:883-952`
- `internal/linter/linter.go:954-1020`
- `internal/test/fixtures.go:858-952`
- `tasks/learnings.md:601-605`
- `tasks/learnings.md:606-610`
- `task:4`

**Testable:** Yes — through `specs.Gaps`, and `oracle.Check` of a source with an added spec, printed with
`formatter.Format`.

**Certainty:** medium — `declarationsIn` and `checkGivenOutsideBoundary` (`internal/linter/linter.go:917-1020`)
resolve the same events; the boundary of a DCB command with no `decides_on` is a choice of this plan.

**Blast radius:** low — a new package that no surface calls.

**Verification:** `go test -tags unit ./internal/specs/...`

**Depends on:** Task 4

### Task 6: Hold the gap list to the findings of the three rejection rules on every model of the repository

**Behavior:** A leaf of `TestGaps` reads each model of the repository with and without its specs, and checks
that each finding of the three rules that `linter.Lint` reports is a finding of a gap, and that each finding of a
gap is a finding that `linter.Lint` reports.

**Acceptance Criteria:**
- [x] The leaf reads each `.emod` file of `examples/` from the folder, each as it is, as `test.WithoutSpecs` gives
  it, and with only its rejection specs removed; and `test.RejectionLibraryLending`,
  `test.InvariantLibraryLending` and `test.SpecGapLibraryLending`, each as it is and with no spec.
- [x] For each model, each finding of `flow/rejection-without-spec` and `spec/no-rejection-path` is a finding of a
  gap of the slice that holds its line, and each finding of `spec/invariant-never-exercised` is a finding of a
  gap in a slice of the scope of its invariant.
- [x] The two exceptions, and only they, have no gap: a `spec/no-rejection-path` finding in a scope with no
  invariant, and a `spec/invariant-never-exercised` finding in a scope that declares no command.
- [x] Each finding of each gap is, as a whole entry, a finding that `linter.Lint` reports for the same model.
- [x] Across the models, each of the three rules reports at least one finding that the leaf checks, and the leaf
  fails when the folder yields no model.
- [x] Given the gaps of `test.SpecGapLibraryLending` with one gap removed, the check of the leaf fails and names
  the finding of that gap.

**Affected Files/Modules:**
- `internal/specs/gaps_test.go` — a group for the agreement with the lint rules

**Patterns to Follow:**
- `internal/cli/validate_test.go:1302-1334`
- `internal/test/fixtures.go:3974-3985`
- `internal/test/fixtures.go:4110-4150`
- `internal/linter/linter_test.go:7238-7260`
- `tasks/learnings.md:448-452`
- `tasks/learnings.md:822-826`
- `task:5`

**Testable:** Yes — through `specs.Gaps` and `linter.Lint` over models parsed by `oracle.Parse`.

**Certainty:** high — `internal/cli/validate_test.go:1302` reads the folder of examples, and `test.WithoutSpecs`
(`internal/test/fixtures.go:3974-3985`) gives a copy with no spec.

**Blast radius:** low — a test that reads checked-in models.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/linter/...`, then `task test:unit`.

**Depends on:** Task 5

## Summary

- 6 tasks.
- Order: the shared predicates first (Task 1), then one kind of gap at a time (Tasks 2 to 4), then the boundary
  that each gap holds (Task 5), then the guard that ties the gap list to the lint rules on every model (Task 6).
  Each task leaves the suite green: `Lint` keeps its findings, and the package has no caller.
- Criteria: the rejection gaps of each slice, with the findings that each spec closes and the example of "Borrow
  a Copy", in Tasks 2 to 4; the agreement of the gaps and the lint rules, and the unchanged findings of
  `emod lint`, in Tasks 1 and 6. Task 5 adds the boundary that the suggestions need for the criterion on names.
- Certainty: Tasks 1, 2 and 6 repeat code and walks of the repository; Tasks 3 to 5 are medium, because the slice
  of an invariant gap, the finding added to another gap and the boundary of a DCB command with no `decides_on`
  are choices of this plan. No task is low.
- Blast radius: low for each task: the three rules keep their findings, and nothing outside the tests reads the
  gap list.
