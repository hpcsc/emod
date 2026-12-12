# `emod ai specs` suggests a spec for each gap that no lint rule reports

## Contents
1. Task 1: Find a gap for each view of a slice that holds no spec
2. Task 2: Suggest the spec of a view gap
3. Task 3: Find a gap for each automation of a slice that holds no spec
4. Task 4: Suggest the spec of an automation gap
5. Task 5: Give the system prompt the rules of each kind of gap that the slice holds
6. Task 6: Describe the gaps of views and automations in `emod ai specs` and its docs

## Story Reference

`user-stories/spec-suggestions.md` → **US-004: Suggest specs for view and automation slices with no spec**
(goals G1 to G4 of `docs/proposals/ai/05-spec-suggestions.md`). The design is in the rows "View with no spec" and
"Automation with no spec" of section "1. The gap list" of the proposal (`docs/proposals/ai/05-spec-suggestions.md:93-94`),
in sections "2. The structured call" and "3. Render, insert and check" (`:105-198`), and in Phases 2 and 4 of its
implementation plan. The spec of a view slice and of an automation slice is in `docs/dsl-reference.md:564-594`.

This change gives the gap list of `internal/specs` a gap for each view and each automation of a slice that holds no
spec, and makes `suggest.Specs` of `internal/ai/suggest` ask the language model for the spec of each of these gaps.
The spec of a view gap has no `when`, `then = view(<view>)`, and a `given` of events that the view subscribes to.
The spec of an automation gap names the `on` event of the automation in `when`, or has no `when` for an automation
on an `every` schedule, and `then = command(<command>)` names the command that the automation issues. No lint rule
reports these gaps, so a gap of this kind carries no finding, and emod checks in the render that the answer gives it
a spec. `emod ai specs` and its docs say that the command suggests these specs too.

The criteria of the story that this change satisfies:

- `emod ai specs` finds a gap for each view slice with no spec. The suggested spec has no `when`, has
  `then = view(<view>)` with the view of the slice, and its `given` names only events that the view subscribes to.
- `emod ai specs` finds a gap for each automation slice with no spec. The suggested spec names the `on` event of the
  automation in `when`, or has no `when` for an automation with an `every` schedule. Its `then = command(<command>)`
  names the command that the automation issues.
- An answer that names another view, command or event is a failed attempt. The payloads meet the conditions of
  US-002 for fields and literals.
- No lint rule reports these gaps. Such a gap closes when its slice holds a spec, and its slice converges when the
  slice closes its gaps and adds no diagnostic.
- A view slice or an automation slice that holds a spec has no gap of this story.

How this change reads the criteria, where the story does not settle them:

- **One gap for each view and each automation.** A slice that holds no spec gets a gap of kind
  `specs.ViewWithoutSpec` for each view that it declares and a gap of kind `specs.AutomationWithoutSpec` for each
  automation that it declares, in declaration order, after each other gap of the slice: the views first, then the
  automations. A slice that holds any spec, of any outcome, gets neither kind. A slice with a view and an automation
  and no spec therefore gets two gaps, and needs two specs.
- **A gap closes when the answer gives it a spec.** "Its slice holds a spec" reads as: the answer gives this gap a
  spec that the render accepts, so the assembled slice holds that spec. The check cannot see such a gap open, because
  no lint rule reports it. So the render refuses an answer that gives a gap with no finding no spec: the attempt is
  unusable, its reason names the gap, and the next request sends the reason. A usable answer therefore gives each
  such gap a spec, and the count of closed gaps of `suggest.Attempt` and the convergence of the repair loop work as
  they do: a gap with no finding has no finding left in the check. The cost: in a slice with a view gap and a gap
  with a finding, an answer that gives only the second its spec is unusable as a whole, so its line reports the
  reason and 0 closed, not 1 of 2.
- **The boundary of a view gap.** The events that its view subscribes to, in the order of `subscribes`, each once.
  For a slice in an aggregate, only the events that the slices of that aggregate declare, because
  `spec/given-outside-boundary` checks each `given` of each spec of an aggregate slice against its aggregate
  (`internal/linter/linter.go:1006-1035`), so another event would never converge. For a slice declared directly on a
  context, each subscribed event, resolved in the context of the slice first and else in the first context of the
  model, in source order, that declares it. A subscribed name that no event declares adds nothing.
- **The boundary of an automation gap.** The events that the view it `reads` subscribes to, filtered and resolved as
  for a view gap, with the view resolved in the same way. An automation that reads no view has no boundary, so its
  spec has no `given`.
- **The `when` of an automation gap.** `Gap.OnEvent` is the event that its `on` names, resolved as above; it is nil
  for an automation on an `every` schedule. An automation that states neither `on` nor `every`, or both, or whose
  `on` event or `command` the model does not declare, gets no gap: the validator reports it, and a spec that names it
  could not converge.
- **No command.** `Gap.Command`, `Gap.Invariants` and `Gap.Findings` are empty for both kinds. `Gap.View` is the view
  of a view gap and `Gap.Automation` the automation of an automation gap, whose `Command` is the name that the
  `then` of its spec names.
- **The schema of a slice.** `when` takes the command of each gap that has one, the on event of each automation gap
  that has one, and no value when a gap of the slice has no `when`. `then` takes the outcome of each gap of the
  slice: `rejected` with the invariants of the gaps, `view` with the views of the view gaps, `command` with the
  commands that the automations of the gaps issue. A slice whose gaps state one outcome gets one object for `then`,
  as today; a slice whose gaps state two or more gets an `anyOf` of their objects. A slice whose gaps all have a
  command and an invariant therefore gets the schema that it gets today.
- **What a request holds.** The user turn writes a view gap with its view and its boundary, and an automation gap
  with its automation, its on event or its schedule, the command that it issues and its boundary, and says that no
  lint rule reports them. The declaration of an on event from another slice is sent whole, as the declarations of
  the boundary events are. The declaration of the view that an automation reads, and of the command that it issues,
  is not sent: the slice names them.
- **A model with no spec.** There, the first spec makes `spec/command-without-spec` report each command of the
  model, a diagnostic that the source did not have, so a view or an automation slice of such a model does not
  converge. This change adds no exception for it; the tests use models that hold a spec.
- **The models of the tests.** No new shared fixture. `test.SlicePatternLibraryLending` passes the check with no
  diagnostic and has one gap: the view gap of "Desk Occupancy", on the DCB context "Reading Room". The tests build
  the other cases from it, from `test.AutomationScheduleLibraryLending`, and from sources written in the test.

## Boundaries

**Out of scope:**
- A lint rule for a view slice or an automation slice with no spec, and any change to what a lint rule, `emod lint`
  or `emod validate` reports.
- A gap for a view or an automation of a slice that holds a spec, and a gap for a translation.
- An exception that lets a slice converge when its spec makes `spec/command-without-spec` report the commands of a
  model with no spec.
- A change to how `suggest.Specs` groups the gaps, builds the baseline or counts closed gaps
  (`internal/ai/suggest/suggest.go` and `sliceGaps.closed` stay as they are), to the repair loop, or to an adapter.
- The declaration of the view that an automation reads and of the command that it issues in the user turn.
- What `emod ai specs` does when a model call fails on a later slice, and the line numbers of the diagnostics of a
  slice that does not converge: both stay as they are.
- Writing the file, the JSON output, the desktop app, the MCP server and `internal/desktop/ai_guide_test.go`.
- A new shared fixture in `internal/test/fixtures.go`.

**Deferred:** Suggestions for a command that no spec exercises and for an outcome event that no spec names; writing
the suggestions into the file; the JSON output; the Suggest Specs action of the desktop app.

## Codebase Context

- **What main holds from US-003 `outcome-specs`** (range `2fec8e5..b020041`, `decisions.md` entries 2 and 3). The line
  numbers below are from before that range; the names in this list win where the two disagree.
  - `specs.ThenForm` with `RejectedForm` and `EventsForm`, and `Kind.ThenForm()`, which answers "" for a kind that it
    does not map (`internal/specs/gaps.go:11-38`). A view gap and an automation gap need a form each, `ViewForm` and
    `CommandForm`, and a case in `Kind.ThenForm`. Four readers in `internal/ai/suggest` switch on the form:
    `answerSpec.thenFor`, `thenOf`, and `systemPrompt` and `thenSchema` through `sliceGaps.asksFor(form)`; a new form
    needs a case or a check in each (`tasks/learnings.md`, "Each gap kind maps to a form of then").
  - `answerOutcome` of this plan is `answerThen` (`internal/ai/suggest/answer.go:31-34`), with `Rejected` and `Events`;
    this plan adds `View` and `Command` to it.
  - The outcome gap (`specs.OutcomeWithoutSpec`, `Gap.Event`, `Gap.OutcomeEvents`, `internal/specs/outcome_gaps.go`)
    comes after the gaps of the rejection kinds of a slice; the view gaps and the automation gaps of this plan come
    after the outcome gaps.
  - The filter `rejectionGaps` over `rejectionKinds` is in `internal/specs/gaps_test.go`; the leaves of this plan keep
    it and add no second filter.
  - `emod ai specs` already says "gap" for a gap of any kind: the two lines of a run with no gap, the usage of `specs`,
    the rows of `README.md` and of the AI page, the heading `## Suggest specs` and the row of exit code 0 are the words
    that Task 6 asks for, and their leaves exist.
  - Decisions for the design check of this run (`decisions.md` entry 2): (a) a `then` field typed by its form in
    `Gap`, in place of flat fields; (b) one table entry for each form in `internal/ai/suggest`, in place of four
    switches.
- **The gap list.** `specs.Gaps` (`internal/specs/gaps.go:34-72`) builds the gaps of each slice in source order:
  the rejection entry and invariant gaps (`entryAndInvariantGaps`, `:74-92`), then the command gaps and the
  `spec/no-rejection-path` findings that join each gap of a command (`hasGapOfCommand` and `addToGapsOfCommand`,
  `:94-106`, both read `Gap.Command` of every gap), then concatenates them. `boundary` and `eventsOf` (`:153-193`)
  give the events of an aggregate, or of the `decides_on` of a DCB command; `declaredCommand` (`:205-218`) resolves a
  name within one context. `Gap` embeds `ast.SliceRef` (`tasks/learnings.md:2330-2335`).
- **The tests of the gap list.** `TestGaps` (`internal/specs/gaps_test.go`) has the groups "rejection entries",
  "invariants", "commands", "boundary" and "agreement with the lint rules". Its leaves compare `recordsOf` of the
  whole gap list (`:1716-1739`), which reads `gap.Command.Name`, and `addSpec` (`:1685-1695`) builds a rejection spec
  from a gap. `test.RejectionLibraryLending` and `test.InvariantLibraryLending` declare the view slice "Review Member
  Loans" with no spec, and the sources at `:349-388`, `:458-498` and `:1334-1372` declare a view slice with no spec,
  so each of those leaves meets a view gap. `repositoryModels` (`:1431-1467`) reads each model of `examples/`.
- **The suggestion.** `suggest.Specs` (`internal/ai/suggest/suggest.go:68-107`) runs one repair loop for each slice
  with a gap, with `WithBaseline` of the source's diagnostics without the gap findings and `WithAssemble` of the
  render (`:109-162`). `sliceGaps` (`internal/ai/suggest/slice_gaps.go`) numbers the gaps of a slice and answers their
  commands, boundary, invariants and findings; `closed` (`:92-101`) counts a gap none of whose findings the check
  still reports. `schemaOf` (`internal/ai/suggest/schema.go:12-47`) builds the answer schema; `answer.specsFor` and
  `answerSpec.specFor` (`internal/ai/suggest/answer.go:43-95`) render it and refuse what depends on the gap;
  `systemPrompt`, `userTurn`, `writeGap` and `declarationsOutside` (`internal/ai/suggest/prompt.go:11-112`) build the
  request. `sliceGaps.commands`, `writeGap` and `specFor` read `Gap.Command` of every gap.
- **The tests of the suggestion.** `TestSpecs` (`internal/ai/suggest/suggest_test.go:469`) has the groups "result",
  "request", "slices", "progress", "prompt", "unusable answer", "checked answer" and "schema", with the helpers
  `replaced`, `userTurnOf`, `userTurns` and `schemaSent` (`:300-446`). Every source of these tests is built from
  `test.SpecGapLibraryLending`, `test.BillingPayments` or a source without a view or an automation.
- **The check of a view and an automation spec.** The outcome must suit the slice: `view(...)` needs a view in the
  slice and `command(...)` an automation (`internal/validator/validator.go:458-483`); the names must be declared
  (`:502-535`); a payload is checked against the fields of its event, and the `when` of an automation spec against
  the fields of its event, unless a command has the same name (`:537-556`, `:587-604`).
- **The command.** `RunAISpecs` (`internal/cli/ai_specs.go:58-65`) prints the line of a run with no gap; the `Usage`
  of `specs` is at `internal/cli/app.go:388-389`. `TestAISpecs` (`internal/cli/ai_specs_test.go`) pins both lines
  (`:412-445`), the help (`:948-971`) and the docs (`:870-922`) through `docSection` and `words` (`:280-294`).
- **The docs.** `README.md:106` and `site/content/docs/ai.md:19` describe the command; the section "Suggest rejection
  specs" (`site/content/docs/ai.md:214-291`) lists the kinds of gap and the exit codes; the paragraph of
  `emod ai specs` in "Data that leaves your machine" is at `:557-566`.
- **The models.** `examples/specs_hotel.emod:154-165` is a view slice with no spec in an aggregate;
  `examples/all_patterns.emod:294-312` is a view in an aggregate that subscribes an event of another aggregate, and
  its spec leaves that event out. `test.AutomationScheduleLibraryLending` (`internal/test/fixtures.go:1818-2029`)
  holds no spec, and declares automations on an event and on a schedule, with and without `reads`, in both homes of
  a slice, one of which reads a view of another context.

## Tasks

### Task 1: Find a gap for each view of a slice that holds no spec

**Behavior:** `specs.Gaps` answers a gap of kind `specs.ViewWithoutSpec` for each view of a slice that holds no
spec, after every other gap of the slice, in the order of the views. The gap holds its slice as an `ast.SliceRef`,
its view as `Gap.View`, no command, no invariant, no finding, and its boundary: the events that the view subscribes
to, in the order of `subscribes`; for a slice in an aggregate, only those that the aggregate declares; for a slice
on a context, each, resolved in the context of the slice first. A slice that holds a spec gets no view gap. The
leaves of `TestGaps` about the rejection gaps read only the rejection kinds.

**Acceptance Criteria:**
- [x] For `test.SlicePatternLibraryLending`, `Gaps` answers exactly one gap: kind `specs.ViewWithoutSpec`, slice
  "Desk Occupancy", view `DeskOccupancyView`, no command, no invariant, no finding, and the boundary `DeskClaimed`;
  the leaf compares one record of the whole gap list with values written in the test.
- [x] With the specs of "Review Member Loans" removed from that model, its view gap holds the slice, the context
  "Lending" and the aggregate "Loan" (the same pointers as the model), and the boundary `CopyBorrowed`,
  `CopyReturned`.
- [x] A view of an aggregate slice that subscribes an event that another aggregate declares, beside events of its
  own aggregate, has only the events of its own aggregate in its boundary.
- [x] A view on a context slice that subscribes an event that only another context declares has that event in its
  boundary; when its own context declares an event with the same name too, the boundary holds the event of its own
  context. A subscribed name that no event declares adds nothing, and a name that `subscribes` repeats is in the
  boundary once.
- [x] A slice that declares two views and no spec gets a gap for each, in declaration order; a slice with a
  rejection entry with no spec and a view, and no spec, gets the rejection entry gap first and the view gap after
  it. The models of these leaves have a spec for each command that they declare, so that no gap of a command joins
  the gaps that the leaf names.
- [x] A slice that holds a spec gets no view gap, whatever the outcome of the spec: a view slice with a view spec,
  and a slice with a view and only a command spec.
- [x] For each view gap of `test.SlicePatternLibraryLending` with no spec (`test.WithoutSpecs`), a spec added to the
  slice of the gap whose `given` names each event of its boundary and whose `then` names its view adds no finding of
  `spec/given-outside-boundary` to `oracle.Check`.
- [x] Each leaf of the groups "rejection entries", "invariants", "commands", "boundary" and "outcomes" of `TestGaps`
  keeps its expected values. A leaf whose model declares a view slice with no spec reads only the kinds that it is
  about, through the filter `rejectionGaps` of the test or the kind filter of its group, and `recordsOf` takes a gap
  with no command.
- [x] `specs.ViewWithoutSpec.ThenForm()` is `specs.ViewForm`.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — the kind `ViewWithoutSpec`, the form `ViewForm` and its case in `Kind.ThenForm`, the
  field `View` of `Gap` and its doc comment, and the view gaps of each slice after its other gaps in `Gaps`
- `internal/specs/view_automation_gaps.go` — new; the view gaps of a slice that holds no spec, and the boundary of a
  view
- `internal/specs/gaps_test.go` — a group "views" in `TestGaps`, the filter of the rejection leaves, and `recordsOf`

**Patterns to Follow:**
- `internal/specs/gaps.go:34-72`
- `internal/specs/gaps.go:108-131`
- `internal/specs/gaps.go:153-218`
- `internal/linter/linter.go:1006-1035`
- `internal/specs/gaps_test.go:1279-1315`
- `internal/specs/gaps_test.go:1685-1739`
- `internal/test/fixtures.go:1049-1373`
- `examples/all_patterns.emod:294-312`
- `docs/dsl-reference.md:425-441`
- `docs/dsl-reference.md:564-571`
- `tasks/learnings.md:146-150`
- `tasks/learnings.md:596-600`
- `tasks/learnings.md:2163-2168`
- `tasks/learnings.md:2330-2335`

**Testable:** Yes — through `specs.Gaps` with models parsed by `oracle.Parse`, and `oracle.Check` of a model with an
added spec, printed with `formatter.Format`.

**Certainty:** medium — `rejectionEntryGaps` and `boundary` (`internal/specs/gaps.go:108-193`) are the shape of a gap
and of its boundary; no gap yet has no command and no finding, and the boundary of a view and its filter by the
aggregate are choices of this plan.

**Blast radius:** low — the gap list that `emod ai specs` reads; until the next task, `suggest.Specs` stops before
its request on a view gap, so no data leaves and no file changes.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/ai/... ./internal/cli/...`, and
`gofmt -l internal/specs` prints nothing.

**Depends on:** None

### Task 2: Suggest the spec of a view gap

**Behavior:** For a slice with a view gap, `suggest.Specs` sends a schema whose specs can take no `when` and whose
`then` can take the view of each view gap of the slice, and renders the spec of a view gap with no `when`,
`then = view(<view>)`, and a `given` of events of its boundary. The render refuses a spec of a view gap that states
a `when`, names a view other than the view of its gap, or names a `given` event outside its boundary, and an answer
that gives a gap with no finding no spec; each reason names the spec or the gap. The user turn writes a view gap
with its view and its boundary, and says that no lint rule reports it. A slice whose gaps all have a command and an
invariant gets the schema and the user turn that it gets today.

**Acceptance Criteria:**
- [x] For `test.SlicePatternLibraryLending`, `suggest.Specs` sends one request, for "Desk Occupancy". An answer whose
  one spec gives gap 1 a `given` of `DeskClaimed` with a payload, no `when`, and the view `DeskOccupancyView`
  converges at attempt 1: the `SliceResult` holds that spec, `WithProgress` reports 1 gap and 1 closed with no added
  diagnostic, `Result.Source` is the fixture with that spec block at the end of "Desk Occupancy", written out in the
  test, and `Result.Diff` holds only added lines.
- [x] With the specs of "Review Member Loans" removed from that source, a spec whose `given` names `CopyBorrowed`
  and `CopyReturned` with payloads converges at attempt 1.
- [x] Each of these answers is unusable, with a reason that names the spec or the gap and the element; the next
  request holds the reason, and a valid next answer converges at attempt 2: a spec of a view gap that states a
  `when`; a `given` event that the view does not subscribe to; an answer that gives the view gap no spec.
- [x] In a slice with a rejection entry gap and a view gap, an answer that gives only the rejection entry gap its
  spec is unusable with the reason of the view gap, and an answer that gives each gap its spec converges. The model
  of the leaf has a spec for each command that it declares.
- [x] A payload field that a `given` event does not declare, and a literal that its declared type does not allow,
  are not refused: the validator's diagnostic is added, and the next request holds it.
- [x] The schema of "Desk Occupancy", read by `schema.Parse`, passes the valid answer and fails a spec whose `then`
  names `rejected` or a view of no gap, or whose `when` names an element; each object of the schema sets
  `additionalProperties` to false and lists each of its properties as required, and no enum or required list is null.
- [x] For `test.SpecGapLibraryLending`, the `when` of the schema takes only the command `BorrowCopy`, and its `then`
  is the `anyOf` of the `rejected` object and the `events` object that main sends; each existing leaf of `TestSpecs`
  passes with no change to its expected values.
- [x] The user turn of "Desk Occupancy" holds gap 1 with its view and its boundary `DeskClaimed`, holds no finding
  for it, and holds each line of the declaration of `DeskClaimed`, which the slice "Claim Desk" declares.

**Affected Files/Modules:**
- `internal/ai/suggest/slice_gaps.go` — `commands` holds only the gaps with a command; the views of the view gaps
- `internal/ai/suggest/schema.go` — a `when` that a spec can leave out, and the view outcome
- `internal/ai/suggest/answer.go` — a `when` that an answer can leave out, the field `View` of `answerThen` and its
  case in `answerSpec.thenFor`, the `when` of a spec by the kind of its gap, and the refusal of a gap with no finding
  that the answer gives no spec
- `internal/ai/suggest/prompt.go` — the line of a view gap in the user turn
- `internal/ai/suggest/suggest_test.go` — leaves in the groups "result", "unusable answer", "checked answer",
  "schema" and "prompt"

**Patterns to Follow:**
- `internal/ai/suggest/answer.go:43-95`
- `internal/ai/suggest/schema.go:12-47`
- `internal/ai/suggest/slice_gaps.go:56-72`
- `internal/ai/suggest/prompt.go:43-112`
- `internal/ai/suggest/suggest_test.go:300-446`
- `internal/validator/validator.go:458-483`
- `internal/validator/validator.go:502-556`
- `docs/dsl-reference.md:564-571`
- `tasks/learnings.md:36-40`
- `tasks/learnings.md:2421-2440`
- `tasks/learnings.md:2449-2454`
- `task:1`

**Testable:** Yes — through `suggest.Specs` with `llm.NewFake` and canned JSON answers, reading the schema and the
user turn of each request from `Requests()`.

**Certainty:** medium — `specFor` and `schemaOf` (`internal/ai/suggest/answer.go:66-95`, `schema.go:12-47`) render and
describe a rejection spec; no spec of a suggestion yet has no `when` or a `then` other than `rejected(...)`, and the
render has never refused a gap that the answer leaves out.

**Blast radius:** high — from this task, `emod ai specs` sends the source of each view slice with no spec, a slice it
never sent, with the declarations of the events of its boundary, to the host of the configured provider with the API
key (`tasks/learnings.md:2491-2496`).

**Verification:** `go test -tags unit ./internal/ai/... ./internal/specs/...`, and `gofmt -l internal/ai/suggest`
prints nothing. Manual, for the user, and not a criterion that a run closes: one live call of `suggest.Specs` on
`test.SlicePatternLibraryLending` through `config.Load` and `provider.Connect` shows that the configured provider
accepts a schema whose `when` takes no value.

**Depends on:** Task 1

### Task 3: Find a gap for each automation of a slice that holds no spec

**Behavior:** `specs.Gaps` answers a gap of kind `specs.AutomationWithoutSpec` for each automation of a slice that
holds no spec, after the view gaps of the slice, in the order of the automations. The gap holds its automation as
`Gap.Automation`, its on event as `Gap.OnEvent` (nil for an automation on an `every` schedule), no command, no
invariant, no finding, and its boundary: the events that the view it reads subscribes to, filtered and resolved as
for a view gap, and none for an automation that reads no view. An automation that states neither `on` nor `every`,
or both, or whose `on` event or `command` the model does not declare, gets no gap. A leaf ties the gaps of views and
automations to each model of the repository.

**Acceptance Criteria:**
- [x] For `test.AutomationScheduleLibraryLending`, the automation gaps are, in this order: `RemindMemberEachMorning`
  (no on event, boundary `CopyBorrowed`), `RecallOnSecondReminder` (on event `MemberReminded`, no boundary) and
  `SweepOverdueLoans` (no on event, no boundary) in "Chase Overdue Copy"; `CloseDesksAtNight` (no on event, boundary
  `DeskClaimed`, `DeskReleased`), `RemindReaderOfLoans` (on event `DeskReleased`, boundary `CopyBorrowed` of the
  context "Lending") and `SweepIdleDesks` (no on event, no boundary) in "Close Reading Room". The leaf reads the
  gaps of the automation kind and compares one record of them with values written in the test.
- [x] In a slice with a view and an automation and no spec, the view gap comes first and the automation gap after
  it.
- [x] The on event of an automation in an aggregate slice is the event that its own context declares when another
  context declares an event with the same name (the same pointer).
- [x] An automation whose `on` names no declared event, one whose `command` names no declared command, and one that
  states both `on` and `every`, get no gap.
- [x] A slice with an automation that holds a spec gets no automation gap.
- [x] For each model of `examples/` (as it is, and with no spec) and for `test.SlicePatternLibraryLending`,
  `test.AutomationScheduleLibraryLending` and `test.AutomationReadsLibraryLending`: each slice that holds no spec
  has a gap for each of its views and for each of its automations with a declared on event or a schedule and a
  declared command, each with no finding, and a slice that holds a spec has none of these gaps.
- [x] On the same models, a spec added for each view gap and each automation gap, whose `given` names each event of
  its boundary, whose `when` names its on event or is left out, and whose `then` names its view or the command of its
  automation, adds no error and no finding of `spec/given-outside-boundary` to `oracle.Check`.
- [x] Across those models, the leaf checks at least one view gap, one automation gap on an event and one on a
  schedule, and it fails when the folder of examples yields no model.

**Affected Files/Modules:**
- `internal/specs/gaps.go` — the kind `AutomationWithoutSpec`, the form `CommandForm` and its case in
  `Kind.ThenForm`, and the fields `Automation` and `OnEvent` of `Gap`
- `internal/specs/view_automation_gaps.go` — the automation gaps of a slice that holds no spec
- `internal/specs/gaps_test.go` — a group "automations" in `TestGaps`, and a leaf for the models of the repository

**Patterns to Follow:**
- `internal/specs/gaps.go:205-218`
- `internal/specs/gaps_test.go:1317-1332`
- `internal/specs/gaps_test.go:1431-1467`
- `internal/test/fixtures.go:1818-2029`
- `internal/validator/validator.go:587-604`
- `docs/dsl-reference.md:443-494`
- `docs/dsl-reference.md:573-590`
- `tasks/learnings.md:176-180`
- `tasks/learnings.md:812-816`
- `task:1`

**Testable:** Yes — through `specs.Gaps` with models parsed by `oracle.Parse`, and `oracle.Check` of each model with
the added specs, printed with `formatter.Format`.

**Certainty:** high — the view gaps of Task 1 are the shape; the on event resolves as a subscribed event does, and the
leaf over the repository repeats `repositoryModels` (`internal/specs/gaps_test.go:1431-1467`).

**Blast radius:** low — the gap list that `emod ai specs` reads; until the next task, `suggest.Specs` stops before its
request on an automation gap, so no data leaves and no file changes.

**Verification:** `go test -tags unit ./internal/specs/... ./internal/ai/... ./internal/cli/...`, and
`gofmt -l internal/specs` prints nothing.

**Depends on:** Task 2

### Task 4: Suggest the spec of an automation gap

**Behavior:** For a slice with an automation gap, `suggest.Specs` sends a schema whose `when` can take the on event
of each automation gap of the slice with the declared fields of that event, and no value when a gap of the slice is
on a schedule, and whose `then` can take the command that each automation of the gaps issues. It renders the spec
of an automation gap with its on event in `when`, or no `when` on a schedule, and `then = command(<command>)`. The
render refuses a `when` other than the on event of the gap, a `when` for a gap on a schedule, no `when` for a gap on
an event, a command other than the one that the automation issues, and a `given` outside its boundary. The user turn
writes an automation gap with its automation, its on event or its schedule, its command and its boundary, and holds
the declaration of an on event from another slice.

**Acceptance Criteria:**
- [ ] For a source that adds to `test.SlicePatternLibraryLending` a slice of the aggregate "Loan" that declares only
  an automation on `CopyBorrowed` that reads `OverdueLoansView` and issues `RemindMember`, an answer whose spec names
  `CopyBorrowed` with a payload in `when`, events of the boundary in `given`, and the command `RemindMember`,
  converges at attempt 1, and `Result.Source` holds that spec block at the end of the new slice, written out in the
  test.
- [ ] For a slice that declares only an automation on an `every` schedule, a spec with no `when` and its command
  converges.
- [ ] Each of these answers is unusable, with a reason that names the spec and the element; the next request holds
  the reason, and a valid next answer converges at attempt 2: a `when` that names another event; no `when` for a gap
  on an event; a `when` for a gap on a schedule; a `given` event that the view the automation reads does not
  subscribe to; an answer that gives the automation gap no spec.
- [ ] A `when` payload with a field that the on event does not declare, or a literal that its type does not allow,
  is not refused: the validator's diagnostic is added, and the next request holds it.
- [ ] The schema of each of these slices, read by `schema.Parse`, passes the valid answer and fails a `then` that
  names a command that no automation of the gaps issues, a view or a `rejected`.
- [ ] For a source that adds to "Reading Room" of `test.SlicePatternLibraryLending` a slice that declares only an
  automation on `DeskClaimed` that reads `MemberLoansView` of "Lending" and issues `RemindMember`, the user turn
  holds each line of the declarations of `DeskClaimed`, `CopyBorrowed` and `CopyReturned`, as the file writes them,
  and no line of the declaration of `MemberLoansView` or of `RemindMember`.
- [ ] Each existing leaf of `TestSpecs` passes with no change to its expected values.

**Affected Files/Modules:**
- `internal/ai/suggest/slice_gaps.go` — the on events of the automation gaps, and the commands that their automations
  issue
- `internal/ai/suggest/schema.go` — the on events in `when`, and the command outcome
- `internal/ai/suggest/answer.go` — the `when` of the spec of an automation gap, and the field `Command` of
  `answerThen` and its case in `answerSpec.thenFor`
- `internal/ai/suggest/prompt.go` — the line of an automation gap, and the declaration of an on event from another
  slice
- `internal/ai/suggest/suggest_test.go` — leaves for automation gaps in the groups of Task 2

**Patterns to Follow:**
- `internal/ai/suggest/prompt.go:94-112`
- `internal/ai/suggest/suggest_test.go:300-446`
- `docs/dsl-reference.md:573-590`
- `tasks/learnings.md:176-180`
- `tasks/learnings.md:586-590`
- `tasks/learnings.md:2463-2468`
- `task:2`
- `task:3`

**Testable:** Yes — through `suggest.Specs` with `llm.NewFake` and canned JSON answers, reading the schema and the
user turn of each request from `Requests()`.

**Certainty:** high — the view spec of Task 2 is the shape of a spec with no `when` and a `then` other than
`rejected(...)`; the on event is an element with fields, as the command of a gap is.

**Blast radius:** high — from this task, `emod ai specs` sends the source of each automation slice with no spec, with
the declarations of its on event and of the events of its boundary from other slices, to the host of the configured
provider with the API key.

**Verification:** `go test -tags unit ./internal/ai/... ./internal/specs/...`, and `gofmt -l internal/ai/suggest`
prints nothing.

**Depends on:** Task 3

### Task 5: Give the system prompt the rules of each kind of gap that the slice holds

**Behavior:** The system prompt opens with what emod asks for whatever the kinds of the gaps: one spec for each gap,
values that agree across the spec, a short name in the words of the domain, and the answer in the form of the
request. Then it holds one text for each kind of gap that the slice holds: for a rejection gap, a history that
breaks the invariant and `then = rejected(...)`; for a view gap, no `when`, a history of the events that the view
subscribes to and `then = view(...)`; for an automation gap, the on event in `when` or no `when` on a schedule, a
history that gives the automation its work and `then = command(...)`. The description of each rule that a gap of
the slice carries, and of `spec/given-outside-boundary`, stays.

**Acceptance Criteria:**
- [ ] Each text names the outcome of its spec as the DSL reference writes it, and a leaf finds in the system prompt
  of a slice the outcomes of the kinds of its gaps and no other: only `rejected(` for "Borrow a Copy" of
  `test.SpecGapLibraryLending`; only `view(` for "Desk Occupancy" of `test.SlicePatternLibraryLending`; `view(` and
  `command(` for a slice with a view gap and an automation gap.
- [ ] The system prompt of a slice whose gaps carry no finding holds the description of
  `spec/given-outside-boundary` from `linter.Rules()` and of no other rule.
- [ ] Each existing leaf of the group "prompt" of `TestSpecs` passes with no change to its expected values, and no
  new leaf pins a sentence of the prompt beyond the outcomes and the rule descriptions.

**Affected Files/Modules:**
- `internal/ai/suggest/prompt.go` — `specsPrompt` and `systemPrompt`: one opening, and one text for each kind of gap
- `internal/ai/suggest/suggest_test.go` — leaves in the group "prompt"

**Patterns to Follow:**
- `internal/ai/suggest/prompt.go:11-41`
- `internal/ai/suggest/suggest_test.go:888-1038`
- `internal/linter/descriptions.go:14-30`
- `tasks/learnings.md:1403-1407`
- `tasks/learnings.md:2288-2307`
- `tasks/learnings.md:2484-2489`
- `task:4`

**Testable:** Yes — through `suggest.Specs` with `llm.NewFake`, reading the system prompt of each request from
`Requests()`.

**Certainty:** medium — `systemPrompt` (`internal/ai/suggest/prompt.go:26-41`) adds the descriptions of the rules of
the gaps of a slice to one fixed text; no prompt of the repository yet joins texts by the kinds of its input.

**Blast radius:** low — fixed text that the language model reads; it holds no data of the file, and the check judges
each answer.

**Verification:** `go test -tags unit ./internal/ai/...`

**Depends on:** Task 4

### Task 6: Describe the gaps of views and automations in `emod ai specs` and its docs

**Behavior:** `emod ai specs` says "gap" for a gap of any kind: a run with no gap prints
`No slice of <path> has a gap, so emod makes no model call.`, or with `--slice`
`No slice that --slice names has a gap, so emod makes no model call.`, and the usage of the command is
`Suggest the specs that each slice lacks and print them as a diff; the file does not change`. The README and the AI
page describe the command as one that suggests the specs that the slices lack. The section `## Suggest specs`
names the gap of each view and of each automation of a slice that holds no spec, the outcome of the spec of each,
and that no lint rule reports them, so an answer that gives one of them no spec is a failed attempt. The paragraph
of `emod ai specs` in "Data that leaves your machine" stays true against the request that the command builds.

Main already holds the two lines, the usage, the rows of the README and the AI page, the heading `## Suggest specs`
and the row of exit code 0, with their leaves; the first, third and fourth criteria below stay as guards that this
task keeps green. The work of this task is the paragraph on the gaps of views and automations, its docs leaf, the
paragraph on the data that leaves the machine, and the leaf of a view slice end to end.

**Acceptance Criteria:**
- [ ] A model with no gap prints `No slice of <path> has a gap, so emod makes no model call.` and `--slice` with
  slices with no gap prints `No slice that --slice names has a gap, so emod makes no model call.`; both exit with
  code 0 and send no request.
- [ ] `emod ai specs` on `test.SlicePatternLibraryLending`, with a fake model whose answer gives the view gap of "Desk
  Occupancy" its spec, prints `slice "Desk Occupancy": 1 gap`, `  attempt 1: closes 1 gap, adds no diagnostic`, the
  diff of the new spec block whose `then` is `view(DeskOccupancyView)`, `1 suggestion.` and the token line, exits
  with code 0, and leaves the file as it was.
- [ ] `emod ai --help` lists `specs` with its usage, and the help leaf matches `Suggest the specs`.
- [ ] The row of `emod ai specs` in `README.md` and on the AI page does not say "rejection"; the docs leaves read the
  heading `## Suggest specs`, and the row of exit code 0 says that the model has no gap.
- [ ] A docs leaf reads the paragraph of the section on the gaps of views and automations and finds in it, once
  each, tokens for the view outcome, the command outcome, the `every` schedule, and that no lint rule reports these
  gaps; each token occurs once in the paragraph.
- [ ] The paragraph of `emod ai specs` in "Data that leaves your machine" says nothing that `userTurn`, `systemPrompt`
  or `schemaOf` makes untrue after Tasks 2 to 5, such as the names that the schema of the answer holds (the views of
  the gaps, the on events and the commands that the automations issue), and each item of its guard leaf still occurs
  once.

**Affected Files/Modules:**
- `internal/cli/ai_specs_test.go` — the docs leaf of the paragraph on the gaps of views and automations, the guard
  leaf of the data paragraph, and a leaf of a view slice end to end
- `site/content/docs/ai.md` — the section `## Suggest specs` and the paragraph of `emod ai specs` in "Data that
  leaves your machine"
- `internal/cli/ai_specs.go`, `internal/cli/app.go` and `README.md` change only if a criterion above is not true on
  main

**Patterns to Follow:**
- `internal/cli/ai_specs.go:58-65`
- `internal/cli/app.go:387-400`
- `internal/cli/ai_specs_test.go:412-445`
- `internal/cli/ai_specs_test.go:660-777`
- `internal/cli/ai_specs_test.go:870-922`
- `internal/cli/ai_specs_test.go:948-971`
- `site/content/docs/ai.md:214-291`
- `site/content/docs/ai.md:557-566`
- `tasks/learnings.md:1156-1161`
- `tasks/learnings.md:2512-2517`
- `tasks/learnings.md:2456-2461`
- `task:5`

**Testable:** Yes — through `cli.RunAISpecs` with a fake model, through `NewApp` for the help, and through the docs
leaves that read `README.md` and `site/content/docs/ai.md`.

**Certainty:** high — the lines, the help and the docs of the command and their leaves exist
(`internal/cli/ai_specs.go:58-65`, `internal/cli/ai_specs_test.go:412-445`, `:870-971`); the change is their words and
one more leaf of the same shape.

**Blast radius:** high — the text output of a CLI command changes, and the docs state what the command sends to the
provider (`tasks/learnings.md:2512-2517`).

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit` (in a fresh worktree, after
`task build:wasm`).

**Depends on:** Task 5

## Summary

- 6 tasks.
- Order: the view gap end to end (Tasks 1 and 2), then the automation gap end to end (Tasks 3 and 4), then the
  system prompt, which joins the texts of the kinds (Task 5), then the words of the command and its docs (Task 6).
  Each task leaves the suite green. Between Tasks 1 and 2, and between Tasks 3 and 4, `emod ai specs` stops before its
  request on a model with such a gap; no test reaches it, and the change lands whole.
- Criteria: the view gap with its outcome and its `given` (criterion 1) in Tasks 1 and 2; the automation gap with its
  `when` and its outcome (criterion 2) in Tasks 3 and 4; an answer that names another element is a failed attempt,
  and the payloads are checked (criterion 3), in Tasks 2 and 4; no lint rule reports these gaps, a gap closes when
  the answer gives it a spec, and a slice converges when it closes its gaps and adds no diagnostic (criterion 4), in
  Tasks 2 and 4; a slice that holds a spec has no such gap (criterion 5) in Tasks 1 and 3. Task 5 gives the model the
  rules of each kind, and Task 6 the words of the command and the docs.
- Certainty: Tasks 1, 2 and 5 are medium, because a gap with no command and no finding, a spec with no `when` or a
  then other than `rejected(...)`, and a prompt joined by kinds have no precedent; Tasks 3, 4 and 6 repeat an earlier
  task or the command as it is. No task is low.
- Blast radius: Tasks 2, 4 and 6 are high: the first two widen what `emod ai specs` sends to the provider, and the last
  changes the output of a CLI command and the docs on the data that leaves the machine. Tasks 1, 3 and 5 are low.
