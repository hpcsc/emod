# Spec Suggestions

**Proposal:** `docs/proposals/ai/05-spec-suggestions.md`

## Overview

Event modeling ends each slice with Given-When-Then specs. emod holds them in `spec` blocks with example
payloads, and the lint rules report the specs that a model does not have. The lint rules do not write a
spec, and a person needs time to write it. For a rejection spec, the author must find the history that
breaks the invariant. For each spec, the author must fill payload values that agree across `given`, `when`
and `then`. In a workshop, the time ends after the happy path, and the invariants stay without a scenario.

This feature splits the work into two parts:

- emod finds the gaps of each slice from the model, with no AI: the spec that is absent, the element under
  test, and the outcome that the spec states. A new lint rule reports each outcome event that no spec
  names.
- `emod ai specs` asks the language model for the history, the payload values and the name of each spec.
  emod writes each `spec` block from the structured answer, and checks the result against the diagnostics
  that the file had before the call. A person reads a diff, and nothing changes the file until the person
  gives `--apply`.

These stories cover Phases 2 to 4 of the implementation plan of
[the proposal](../docs/proposals/ai/05-spec-suggestions.md): the gap list, the repair option
`repair.WithAssemble`, and the suggestions. The action Suggest Specs of the desktop app is
[desktop-ai-panel/US-010](desktop-ai-panel.md#us-010-suggest-specs-for-a-slice), and it comes after these
stories.

In this file, "the model" is the event model in the `.emod` file, and "the language model" is the AI model
of the provider. "The check" is the validation and the lint that `emod validate` runs. A "finding" is a
diagnostic of one lint rule.

## Goals

The goals are G1 to G7 in [the proposal](../docs/proposals/ai/05-spec-suggestions.md): the command
`emod ai specs`, a suggestion that closes its gap and adds no diagnostic, only declared names, payloads that
conform, a diff before each change, the desktop and MCP surfaces, and the spec export. The stories of this
file serve G1 to G5.

## Delivery Order

```mermaid
flowchart LR
    A["US-001<br/>Outcome lint rule"]
    B["US-002<br/>Rejection specs"]
    C["US-003<br/>Command and outcome specs"]
    D["US-004<br/>View and automation specs"]
    E["US-005<br/>Apply"]
    F["US-006<br/>JSON output"]

    A --> C
    B --> C
    B --> D
    B --> E
    B --> F

    classDef critical fill:#fde68a,stroke:#b45309,stroke-width:2px,color:#1f2937
    class A,B,C,D,E,F critical
```

US-002 is the bottleneck: four stories wait on it, because it holds the call, the render, the check
against the baseline and the diff that each later story uses. US-001 needs no other story, so start it at
the same time as US-002.

The critical path is two stories deep. Each chain has that depth, so each story is on a critical path.
US-003 is the only story that waits on two stories. The action Suggest Specs of the desktop app
(desktop-ai-panel/US-010) comes after US-002, US-003 and US-004.

## User Stories

### US-001: Report an outcome event that no spec names

**Goals:** G1, G2

**Description:** As a model author, I want `emod lint` to report each event that a command can produce and
that no spec of its slice states, so that I see each branch of a command that has no scenario.

**Acceptance Criteria:**
- [ ] `emod lint` reports `spec/outcome-without-spec` for each event in a `command -> event:` entry that no
  `then` list of a spec in the same slice names. The finding names the command and the event, and points
  at the line of the flow entry. For the slice "Borrow a Copy" of the worked example in the proposal, the
  rule reports `ReservationCollected` and does not report `CopyBorrowed`.
- [ ] The rule reports an event only when a spec of the same slice names its command in `when`. A command
  that no spec exercises gets only the finding of `spec/command-without-spec`, and a model with no specs
  gets no finding of this rule.
- [ ] A `then` list that names the event with other events, or with a payload, counts as a spec for the
  event. A spec in another slice does not count, as for `flow/rejection-without-spec`.
- [ ] The finding has the severity info, as the findings of `flow/rejection-without-spec` and
  `spec/command-without-spec` have.
- [ ] The finding shows in each place that lists lint findings: `emod lint` and `emod validate` in text
  and JSON, the editor through the language server, the MCP tool `emod_check`, and the diagnostics panel of
  the web viewer and the desktop app.
- [ ] `emod lint --explain spec/outcome-without-spec` and the MCP tool `emod_explain_rule` print a
  description of the rule. The DSL reference states the rule in the section on flows, next to
  `flow/rejection-without-spec`.

**Context:** In the worked example of the proposal, `BorrowCopy` produces `CopyBorrowed`, and for a
reserved copy also `ReservationCollected`. The lint finds the two rejection entries with no spec, but no
lint rule finds the branch to `ReservationCollected`. This rule is the finding that the outcome gap of
US-003 carries, and a suggestion for that gap converges when the finding is gone. Therefore the rule serves
G1 and G2, and a model author can use it with no AI.

### US-002: Suggest rejection specs for each slice

**Goals:** G1, G2, G3, G4, G5

**Description:** As a model author after a workshop, I want emod to suggest a rejection spec for each
invariant that no spec exercises, with a history that breaks the invariant, so that each invariant gets a
scenario and I do not find the history by hand.

**Acceptance Criteria:**
- [ ] `emod ai specs <file>` finds the rejection gaps of each slice: a `command -> rejected:` entry that no
  spec of its slice exercises, an invariant that no `then = rejected(...)` spec in its scope names, and a
  command with specs but no rejection spec, in a scope that declares an invariant. Each gap names each
  lint finding that its spec closes. A finding that the spec of another gap closes adds no gap of its own:
  for the slice "Borrow a Copy" of the worked example, the gaps are the two rejection entries, and the
  `spec/no-rejection-path` finding of `BorrowCopy` adds no third gap.
- [ ] The gaps and the lint rules agree. For each model in `examples/`, each finding of
  `flow/rejection-without-spec`, `spec/invariant-never-exercised` and `spec/no-rejection-path` belongs to a
  gap of its slice. The one exception is a `spec/no-rejection-path` finding in a scope with no invariant,
  because no rejection spec can name an invariant there. The findings of `emod lint` for these three lint
  rules do not change.
- [ ] emod sends one call to the language model for each slice with a gap, and prints the name of the
  slice and its number of gaps. `--slice <name>`, which the user can give more than one time, limits the
  calls to those slices. A `--slice` name that the model does not declare stops the command with exit code
  1 before any call. A model with no gap gets no call: emod says so and exits with code 0. `--effort` sets
  the effort of the calls. With no `--effort`, the effort comes from `EMOD_AI_EFFORT`, and its default is
  `medium`.
- [ ] Each suggestion names only elements that the model declares. `when` names the command of its gap,
  `then = rejected(...)` names an invariant in the scope of the command, and each `given` event is in the
  boundary of the command. In an aggregate, the boundary is the events that the slices of the aggregate
  declare. In a DCB context, it is the events of the `decides_on` clause of the command. An answer that
  names another element is a failed attempt.
- [ ] Each payload states only fields that its event or command declares, and each literal conforms to the
  declared type of its field, by the table of the proposal. In a DCB context, a `given` payload whose tagged
  field states a value other than the `when` payload adds a `spec/given-outside-boundary` finding. An
  answer that breaks one of these conditions is a failed attempt, and emod sends its diagnostics to the
  language model in the next attempt.
- [ ] emod writes each `spec` block from the structured answer: it adds the specs to their slice and prints
  the file in the form of `emod fmt`. The language model never writes `.emod` text into the result. On a
  formatted file, the diff holds only the new `spec` blocks.
- [ ] A slice converges when the check of its result reports no diagnostic that the file did not have
  before the call, and no finding that its gaps carry. emod compares the diagnostics by rule name and
  message, because the line numbers move. A diagnostic that the file had before the call does not stop a
  slice. The output prints one line for each attempt, for example
  `attempt 1: closes 2 gaps, adds no diagnostic`.
- [ ] `--attempts <n>` limits the attempts for each slice, and its default is 3. A slice that does not
  converge gets no suggestion: emod prints the diagnostics of its last attempt, and the other slices still
  get their suggestions. The exit code is 1 when a slice does not converge, and 0 when each slice
  converges.
- [ ] emod prints the diff, the number of suggestions and the tokens of the calls, and does not change the
  file. With no AI configured, the command prints the setup steps of `emod ai` and exits with code 0. A
  file that does not parse stops the command with its parse diagnostics and exit code 1, before any call.
  For a language model outside the tested tier, the output shows the notice that `emod ai` shows.
- [ ] The README lists `emod ai specs`. The AI page of the docs describes the command, and its section on
  the data that leaves the machine lists what each call sends: the source and the description of the
  slice, its gaps, each invariant in scope with its statement, the declared fields of each event and
  command that the slice can name, the boundary, the tags of each event in a DCB context, and the specs that
  the slice already has.

**Context:** The rejection gaps come first, because they need the most judgement. The history must break
the invariant: for `FiveLoansPerMember`, five `CopyBorrowed` events for one member. The DCB boundary is the
same boundary that `spec/given-outside-boundary` checks, so the check finds a `given` event outside it.

This story also holds the repair option `repair.WithAssemble` of Phase 3. The option turns the structured
answer into the whole file before the check, and no other feature uses it. Alone it gives a user nothing to
see, so it ships with its first use. Its three cases in the proposal are the behaviour of this story: a
result that converges, a result that adds a diagnostic and then converges, and a result that never
converges. The baseline option `repair.WithBaseline` exists already: the change by instruction of the
desktop panel uses it.

The gap list of Phase 2 has no surface of its own: the proposal shows the gaps only through
`emod ai specs` and the desktop panel. Therefore this story delivers the rejection gaps and the shared
predicates of their three lint rules. The parts of this story ship as one: with no gaps, the call has
nothing to ask for, and with no check, a suggestion can add diagnostics to the file.

### US-003: Suggest specs for commands and outcome events with no spec

**Goals:** G1, G2, G3, G4

**Description:** As a model author, I want emod to suggest a spec for each command that no spec exercises
and for each outcome event that no spec names, so that each branch of a command gets a scenario, also in a
model that has no specs.

**Acceptance Criteria:**
- [ ] `emod ai specs` finds a gap for each finding of `spec/command-without-spec`. In a model with no specs,
  each command is a gap. The suggested spec names the command in `when`, and its `then` lists events of
  the `command -> event:` entries of that command.
- [ ] `emod ai specs` finds a gap for each finding of `spec/outcome-without-spec`. The suggested spec names
  the command in `when`, and its `then` list holds the event. For the slice "Borrow a Copy" of the worked
  example, the suggestions hold a spec whose `then` names `ReservationCollected`, next to the two
  rejection specs of US-002.
- [ ] A `then` list names only events of the `command -> event:` entries of the command in its slice. An
  answer that names another event is a failed attempt. The payloads of the `then` events meet the
  conditions of US-002 for fields and literals.
- [ ] For a command with no spec and two or more events in its `command -> event:` entries, the suggestions
  name each of these events in a `then` list, so the new specs add no `spec/outcome-without-spec` finding.
- [ ] In a model with no specs, the first specs make `spec/command-without-spec` report each command of
  the other slices. These findings do not stop a slice from converging, also with `--slice`, because each
  of these commands is a gap already. Each other new diagnostic still stops it.
- [ ] The gaps and the lint rules agree. For each model in `examples/`, each finding of
  `spec/command-without-spec` and `spec/outcome-without-spec` belongs to a gap of its slice. The findings
  of `emod lint` for these two lint rules do not change.

**Context:** A model with no specs is the usual state after the first workshop, and there the lint rules
report nothing, because `spec/command-without-spec` waits for the first spec. The gap list reports each
command of such a model, so the first run of `emod ai specs` gives the group a happy path for each
command. The worked example of the proposal shows the outcome gap: only the happy path of `BorrowCopy` has a
spec, and the branch to `ReservationCollected` has none.

**Depends on:** US-001, US-002

### US-004: Suggest specs for view and automation slices with no spec

**Goals:** G1, G2, G3, G4

**Description:** As a model author, I want emod to suggest a spec for each view slice and each automation
slice that has no spec, so that the group sees what a view shows after a history, and which command an
automation issues.

**Acceptance Criteria:**
- [ ] `emod ai specs` finds a gap for each view slice with no spec. The suggested spec has no `when`, has
  `then = view(<view>)` with the view of the slice, and its `given` names only events that the view
  subscribes to.
- [ ] `emod ai specs` finds a gap for each automation slice with no spec. The suggested spec names the `on`
  event of the automation in `when`, or has no `when` for an automation with an `every` schedule. Its
  `then = command(<command>)` names the command that the automation issues.
- [ ] An answer that names another view, command or event is a failed attempt. The payloads meet the
  conditions of US-002 for fields and literals.
- [ ] No lint rule reports these gaps. Such a gap closes when its slice holds a spec, and its slice
  converges when the slice closes its gaps and adds no diagnostic.
- [ ] A view slice or an automation slice that holds a spec has no gap of this story.

**Context:** The gap list of the proposal reports these slices, but no lint rule does. A lint rule for them
is an open question of the proposal. By the DSL reference, a view spec omits `when`, and the spec of a
schedule-driven automation omits `when` too.

**Depends on:** US-002

### US-005: Write the suggestions into the file

**Goals:** G2, G3, G5

**Description:** As a model author, I want to write the suggestions into the file with one flag after I read
the diff, so that I do not copy each `spec` block by hand.

**Acceptance Criteria:**
- [ ] `emod ai specs <file> --apply` writes the suggestions of each slice that converges into the file. It
  prints the diff that it writes and the check result, as a run with no `--apply` does.
- [ ] `--apply` needs a formatted file. When `emod fmt --check` fails on the file, emod makes no call,
  writes nothing, tells the user to run `emod fmt` first, and exits with code 1.
- [ ] The file changes only by the new `spec` blocks: a diff of the file before and after the write holds
  only added lines.
- [ ] A slice that does not converge adds nothing to the file. emod writes the suggestions of the other
  slices, and the exit code is 1.
- [ ] After `--apply`, `emod validate` reports no diagnostic that the file did not have before, and no
  finding of a gap that a suggestion closed. For the worked example of the proposal,
  `emod validate library.emod` reports nothing and exits with code 0.
- [ ] When the file on disk changes while the calls run, `--apply` writes nothing, says that the file
  changed, and exits with code 1.
- [ ] With no `--apply`, the output ends with the number of suggestions and the line
  `Run again with --apply to write them.`

**Context:** A run with `--apply` makes its own calls, so the specs that it writes can differ from the diff
of an earlier run with no flag. The diff that it prints is the change that it writes, so the person reads
the change in the same output. In the desktop app, Accept writes the suggestions that the person read, with
no new call (desktop-ai-panel/US-010).

**Depends on:** US-002

### US-006: Read the suggestions as JSON

**Goals:** G1

**Description:** As a developer who writes a script around emod, I want the gaps and the suggestions as
JSON, so that the script reads the result with no parse of the text output.

**Acceptance Criteria:**
- [ ] `emod ai specs <file> --format json` prints one JSON document on stdout, and nothing else on stdout.
  For each slice, the document holds the gaps, the suggested specs as structured data and as `.emod` text,
  the check result and the number of attempts. Then it holds the diff and the token usage.
- [ ] Each gap holds its kind, its slice, the element under test, and the finding that it carries. A gap
  that no lint rule reports holds no finding.
- [ ] For a slice that does not converge, the document holds the diagnostics of its last attempt and no
  suggestion. The exit codes are the exit codes of the text output.
- [ ] For the same answers of the language model, the JSON and the text output hold the same gaps, the same
  suggestions and the same diff.
- [ ] With no AI configured, the document says so and holds the setup steps, and the exit code is 0.
  `--format` with a value other than `text` or `json` stops the command with exit code 1.

**Context:** The proposal gives the JSON output to scripts and to the desktop app. The structured data of
each suggestion is what a Given-When-Then card of the desktop panel shows.

**Depends on:** US-002

## Non-Goals

- The spec export `emod specs export`, Phase 1 and G7 of the proposal.
- The action Suggest Specs of the desktop app. It is desktop-ai-panel/US-010.
- The MCP prompt `suggest-specs`, and an MCP tool for the gap list. They are Phase 5 of the proposal.
- The evaluation corpus and its measures, Phase 6 of the proposal.
- New invariants or new outcomes. A suggestion exercises only invariants and outcome events that the model
  states.
- Complete payloads. A payload in a spec stays partial.
- Lint rules for a view slice or an automation slice with no spec.
- A check that the history and the values are right for the business. The person who reads the diff
  decides that.
- The baseline option of the repair loop, `repair.WithBaseline`. It exists already.

## Open Questions

**Goals and phases with no story in this file**

- G6 has no story in this file. Its desktop part is desktop-ai-panel/US-010, which serves a goal of the
  desktop panel proposal and not G6. Its MCP part, the `suggest-specs` prompt of Phase 5, has no story in
  any stories file. `clerk feature` reports G6 as `no-story`.
- G7 has no story: the spec export of Phase 1 is out of the scope of this file. `clerk feature` reports G7
  as `no-story`.
- Phase 1 (spec export), Phase 5 (the desktop action and the MCP prompt) and Phase 6 (evaluation) have no
  story in this file.
- desktop-ai-panel/US-010 needs US-002, US-003 and US-004 for the gaps of each kind of slice, and the
  structured result of US-006. `clerk feature` cannot see a dependency on another stories file, so plan
  US-010 after these stories merge.

**The split of the phases**

- The gap list of Phase 2 has no story of its own, because the proposal gives the gaps no surface with no
  AI. Each suggestion story delivers the gaps of its kind, and the lint rules of that kind share their
  predicates with it. US-001 is the part of Phase 2 that a user sees alone. If the gaps must ship before
  the AI, a surface such as the `emod_spec_gaps` tool, an open question of the proposal, makes them a story.
- `repair.WithAssemble` of Phase 3 is part of US-002. Its Context says why.
- Phase 4 is five stories: three by the kind of gap (US-002 to US-004), and two by flag (US-005 for
  `--apply` and US-006 for `--format json`).

**Assumptions**

- **One gap for each spec.** The worked example shows three lint findings for "Borrow a Copy" and one gap
  that no lint rule reports, but its output says "3 gaps". Assumption: a finding that the spec of another
  gap of the slice closes adds no gap of its own. For example, the `spec/no-rejection-path` finding of a
  command goes with a rejection entry of that command, and the `spec/invariant-never-exercised` finding of
  an invariant goes with a rejection entry that names it.
- **The slice of an invariant gap.** An invariant belongs to a scope, not to a slice. Assumption: its gap
  goes to the slice of a rejection entry that names the invariant, or else to the first slice of the scope,
  in source order, that declares a command.
- **When `spec/outcome-without-spec` reports.** The proposal defines the lint rule as an event that no
  `then` list of the slice names. Assumption: the lint rule reports only for a command that a spec of its
  slice exercises, at the severity info. So a command with no spec gets one finding, from
  `spec/command-without-spec`, and a model with no specs gets no finding, as for the other spec rules. The
  DSL reference states the lint rule in its section on flows.
- **An answer that does not conform to the schema.** The foundation lets each feature decide what such an
  answer does. Assumption: it is a failed attempt of its slice, and the next attempt sends the reason. It
  does not stop the other slices.
- **The first specs of a model.** Assumption: in a model with no specs, the findings of
  `spec/command-without-spec` that the first specs cause do not stop a slice (US-003). Without this
  exception, no slice of such a model converges, also with `--slice`.
- **A gap with no lint finding.** Assumption: a gap of a view slice or an automation slice closes when its
  slice holds a spec. A command gap in a model with no specs closes when a spec exercises the command.
- **The effort.** The proposal gives `--effort` the default `medium`, and the foundation gives
  `EMOD_AI_EFFORT` the same default. Assumption: `--effort` wins over `EMOD_AI_EFFORT`.
- **An unformatted file with no `--apply`.** The proposal asks for a formatted file only for `--apply`.
  Assumption: with no `--apply`, emod accepts an unformatted file, and the diff then also shows the changes
  of the format.
- **`--apply` calls the language model again.** The specs that `--apply` writes can differ from the diff of
  the run before it. Assumption: `--apply` prints the diff that it writes. A flag that writes the result of
  an earlier run is a question for the user.
- **A file that changes during the calls.** The proposal does not say what `--apply` does then.
  Assumption: it writes nothing, so that an edit in an editor is not lost.
- **The exit code of `--apply` on an unformatted file.** Assumption: 1, as for `emod fmt --check`.
- **JSON with no AI configured.** Assumption: a JSON document that says that AI is not configured and holds
  the setup steps, with exit code 0, so that a script always reads JSON.
- **Values that agree.** The check proves the agreement of values only for the tagged fields of a DCB
  context, through `spec/given-outside-boundary`. For each other field, the person reads the diff, and the
  evaluation of Phase 6 measures it. So a test can prove only part of G4.
- **Translation slices.** The gap table of the proposal has no row for a translation slice. Assumption: a
  translation slice gets only the gaps that the rows of the table give it.
- The open questions of [the proposal](../docs/proposals/ai/05-spec-suggestions.md#open-questions) apply:
  the cheap model, a gap tool for MCP hosts, and lint rules for views and automations.
