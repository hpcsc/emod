# Semantic Model Review

**Proposal:** `docs/proposals/ai/02-semantic-model-review.md`

## Overview

`emod lint` checks the form of a model: its names, its counts and its structure. A model can pass each lint
rule and still have problems of meaning. An event names a step in code, not a fact of the business. A
command emits only a success event, but the business can refuse or fail the action. A slice description
states a rule that no invariant declares. A reviewer in a workshop finds these problems. No rule on names,
counts or structure can find them.

This feature gives emod the core of a semantic review:

- The review sends the whole model to the AI, with the lint findings, and gets back the findings that lint
  cannot give.
- Each finding is on an element of the model, with its rule, its confidence, its severity, a direction for
  a fix and its evidence. emod takes the position of each finding from the model, not from the AI.
- emod drops a finding on an element that the model does not declare, a finding below the confidence
  threshold, and a finding that repeats a related lint finding. The severity of a finding is never `error`.

The stories of this file have no surface of their own. The Review button of the AI panel in the desktop
app, [`desktop-ai-panel/US-008`](desktop-ai-panel.md#us-008-review-the-model-from-the-panel), is the first
surface of the review. The design is in [the proposal](../docs/proposals/ai/02-semantic-model-review.md).

## Goals

The goals are G1 to G10 in [the proposal](../docs/proposals/ai/02-semantic-model-review.md). The stories of
this file deliver Phase 1 of its Implementation Plan, the core review, and serve G1, G3, G4, G5 and G6:
semantic findings that lint cannot report, findings as diagnostic entries, a confidence threshold, findings
anchored to elements, and a severity that never fails a build. [Open Questions](#open-questions) lists the
goals and the phases that have no story here.

## Delivery Order

```mermaid
flowchart LR
    A["US-001<br/>Findings on elements"]
    B["US-002<br/>Confidence threshold"]
    C["US-003<br/>Lint duplicates"]

    A --> B
    A --> C

    classDef critical fill:#fde68a,stroke:#b45309,stroke-width:2px,color:#1f2937
    class A,B,C critical
```

US-001 is the bottleneck: the two other stories drop findings that US-001 gives. After it, US-002 and
US-003 can start at the same time. The critical path is two stories deep, and the two chains tie.

The first surface, `desktop-ai-panel/US-008`, waits for all three stories, so that the group never sees a
review with no filters. `clerk feature` cannot see a dependency across two stories files, so the diagram
does not show this order.

## User Stories

### US-001: Review a model for problems that lint cannot see

**Goals:** G1, G3, G4, G5, G6

**Description:** As a facilitator who challenges a model in a workshop, I want a review that reports the
problems of meaning that lint cannot see, each on an element of the model, so that the group discusses each
problem at the place in the model where it is.

**Acceptance Criteria:**
- [ ] The review takes the source of a model and its file name. It gives the findings, in the order of
  their position in the source, and the tokens of the model call. It never changes the source and writes no
  file.
- [ ] The model call holds the whole model: the source with line numbers, the JSON export, and the
  diagnostics that `emod validate` reports for the source. It also holds each lint rule with its
  description as a concern not to report, each review rule with its meaning, the finding schema, and a
  short glossary of the emod concepts. The review asks for effort `high`.
- [ ] Each finding has a rule ID, a message of one sentence, an element, a severity, a confidence from 0.0
  to 1.0, a direction for a fix, and the evidence in the model. The rule ID is one of `ai/hollow-event`,
  `ai/boundary-smell`, `ai/missing-event`, `ai/missing-slice`, `ai/command-overloaded`, `ai/weak-naming`,
  `ai/language-drift`, `ai/unstated-invariant`, `ai/spec-history-gap`, `ai/spec-contradicts-intent` and
  `ai/other`. The element has a kind (context, aggregate, slice, command, event, view, automation,
  translation, invariant or spec), a name, and a scope when the name alone is ambiguous. The review drops a
  finding with another rule ID, another kind, or a confidence outside 0.0 to 1.0, and the other findings
  stay.
- [ ] Each finding has the line and the column of the declaration of its element, from the parsed model
  and not from the answer of the AI. For `billing.emod` of the worked example, an `ai/missing-event`
  finding on the command `ChargeSubscription` is at line 83, the line of `command "ChargeSubscription"`.
  The review drops a finding on an element that the model does not declare. It also drops a finding whose
  name matches two elements of its kind when no scope picks one.
- [ ] The severity of each finding is `info` or `warning`, never `error`. A finding that the answer of the
  AI marks `error` has the severity `warning`.
- [ ] Each finding is also a diagnostic entry of `internal/diagnostic`, as a lint finding is: the file name,
  the line, the column, the message, the severity, and the rule ID as the rule name. Its text is the text of
  a lint finding, for example `billing.emod:83: [ai/missing-event] command "ChargeSubscription" has only
  the success event "SubscriptionCharged", but a payment provider can decline a charge`. The element, the
  confidence, the direction and the evidence stay with the entry for each surface that shows them.
- [ ] For a source that does not parse, the review makes no model call and gives an error with the parse
  diagnostics. When the model call fails, or the answer is not a list of findings, the review gives the
  error, no findings, and the tokens that the call used.

**Context:** This story is groundwork with no surface of its own.
[`desktop-ai-panel/US-008`](desktop-ai-panel.md#us-008-review-the-model-from-the-panel), the Review button
of the AI panel, gives it its first surface. The command `emod ai review` comes later, in Phase 3 of the
proposal. Lint owns each question that a match on a name, a count or the structure can decide. The review
owns the questions that need knowledge of the domain, and the table "Lint and review: a division of labour"
of the proposal gives each concern one owner. The worked example of the proposal, `billing.emod`, passes
`emod validate` and `emod lint` with no finding, and the review reports three findings on it. A position
that the AI gives can be wrong, so each position comes from the parsed model. Only deterministic checks
report `error`, because a finding with a probability must not block like a fact. The DCB rules
`ai/dcb-boundary-mismatch` and `ai/dcb-tag-without-concern` need the DCB knowledge of Phase 2, so this
review does not report them. The review writes no `.emod` source, so it does not use the repair loop.

### US-002: Leave out the findings below a confidence threshold

**Goals:** G4

**Description:** As a facilitator, I want the review to leave out the findings that it is not sure of, so
that the group spends the workshop on real problems and trusts the findings that it sees.

**Acceptance Criteria:**
- [ ] The review drops each finding with a confidence below the threshold. A finding with a confidence
  equal to the threshold stays. For example, with the default threshold, a finding at 0.70 stays and a
  finding at 0.69 drops.
- [ ] The default threshold is 0.7. The caller of a review can set another threshold from 0.0 to 1.0.
- [ ] A threshold outside 0.0 to 1.0 gives an error, and the review makes no model call.
- [ ] The review gives the threshold and the number of findings that the threshold drops, so that a
  surface can show a line such as `3 findings (0 below the confidence threshold 0.70)`.

**Context:** This story is groundwork with no surface of its own.
[`desktop-ai-panel/US-008`](desktop-ai-panel.md#us-008-review-the-model-from-the-panel) gives it its first
surface, and the flag `--min-confidence` of `emod ai review` sets the threshold in Phase 3. A noisy review
is worse than no review: a group that sees false findings ignores the next findings. The evaluation
corpus of Phase 4 measures the precision of the review and sets the final default. Until then, the default
is 0.7. One threshold applies to each rule.

**Depends on:** US-001

### US-003: Leave out a finding that repeats a lint finding

**Goals:** G4

**Description:** As a facilitator, I want the review to leave out a finding that repeats a lint finding on
the same element, so that the group reads each problem one time.

**Acceptance Criteria:**
- [ ] The review drops an `ai/weak-naming` or `ai/hollow-event` finding on an element when lint reports
  `state-obsession`, `property-sourcing`, `command-in-disguise`, `command-past-tense` or `view-naming` on
  the same element. For example, when lint reports `state-obsession` on the event `OrderUpdated`, the review
  drops an `ai/hollow-event` finding on `OrderUpdated`.
- [ ] The review drops an `ai/command-overloaded` finding on a command when lint reports `left-chair` on the
  same command.
- [ ] A finding stays when lint reports a related rule only on another element. For example, an
  `ai/hollow-event` finding on `OrderProcessed` stays when lint reports `state-obsession` only on
  `OrderUpdated`.
- [ ] A finding stays when lint reports only an unrelated rule on the same element. For example, an
  `ai/missing-event` finding on a command stays when lint reports `spec/no-rejection-path` on that command.

**Context:** This story is groundwork with no surface of its own.
[`desktop-ai-panel/US-008`](desktop-ai-panel.md#us-008-review-the-model-from-the-panel) gives it its first
surface. The prompt of US-001 tells the AI not to report a lint concern, but the AI does not always obey.
A weak name that lint reports by its suffix, and a weak name that the review reports by its meaning, are
one problem for the group. The relations between the review rules and the lint rules are fixed in the
proposal, and no surface changes them.

**Depends on:** US-001

## Non-Goals

- The command `emod ai review`: its flags, its exit codes, its text and JSON output, its behaviour with no
  provider configured, and the cache. They are Phase 3 of the proposal.
- The DCB knowledge of Phase 2: the DCB rules of the review, the suggestions for a `dcb/*` finding, their
  render and their check. `desktop-ai-panel/US-011` delivers the DCB brief, and the review uses it later.
- The critic pass `--verify` and the evaluation corpus of Phase 4.
- The MCP prompt `review-model` (Phase 5), the Review button and the marks on the diagram (Phase 6,
  `desktop-ai-panel/US-008`), and the LSP command, its code lens and its hover (Phase 7).
- A fix in a finding. A finding gives a direction, and the review never changes the source.
- A change to lint. The lint rules stay, and `emod lint` works with no provider configured.
- A threshold for each rule, and a review of a large model in parts.

## Open Questions

- **Goals with no story in this file.**
  - G2, the review in each surface: the CLI and CI (Phase 3), the MCP prompt `review-model` (Phase 5), the
    Review button of the desktop app (Phase 6, `desktop-ai-panel/US-008`), and the LSP command (Phase 7).
  - G7, G8 and G9, the DCB knowledge, the DCB suggestions and their check (Phase 2).
    `desktop-ai-panel/US-011` delivers the DCB brief of G7.
  - G10, the tests and the evaluation corpus. The tests with `llm.Fake` and no network are a property of
    each story of this file, not a story. The corpus is Phase 4.
- **Goals that the stories serve only in part.** `clerk feature` shows a goal as done when each story that
  names it merges. These goals stay open after the stories of this file merge:
  - G1 names the command `emod ai review` (Phase 3). The stories give the review, not the command.
  - G3 names the JSON shape of `emod lint --format json` with more fields. That formatter is Phase 3.
  - G6 names the cache and the review in CI (Phase 3). US-001 gives only the severity cap.
- **Phases with no story in this file.** Phases 2 to 7. The story of Phase 6 is in another file:
  `desktop-ai-panel/US-008`.
- **The first surface waits for this file.** `clerk feature` cannot see a dependency on a story of another
  feature, so it reports `desktop-ai-panel/US-008` as ready after `desktop-ai-panel/US-004`. Plan it only
  after US-001, US-002 and US-003 of this file merge.
- **Assumption: a source that does not parse.** The review makes no model call and gives the parse
  diagnostics. A source that parses but has validation errors gets a review, and the AI sees the errors
  with the lint findings.
- **Assumption: a value outside the schema.** The review drops a finding with an unknown rule ID, an
  unknown kind or a confidence outside 0.0 to 1.0, and keeps the other findings of the answer. Only an
  answer that is not a list of findings fails the whole review. An unknown rule ID does not become
  `ai/other`.
- **Assumption: a severity of `error`.** A finding that the AI marks `error` gets `warning`, not `info`.
- **Assumption: a name that matches two elements.** With no scope that picks one, the review drops the
  finding and does not guess the element. For example, two slices can each have a spec with the same name,
  and a context and an aggregate can each declare an invariant with the same name.
- **Assumption: a finding about the whole model.** The schema has no kind for the whole model. A finding
  such as `ai/language-drift` names one element that uses one of the two words.
- **Assumption: the order of the findings.** The review gives the findings in the order of their position
  in the source, as the worked example of the proposal shows them.
- **Assumption: the threshold.** The caller sets the threshold for each review. 0.7 is the default until
  the corpus of Phase 4 gives a value. A threshold outside 0.0 to 1.0 is an error, and a finding at the
  threshold stays.
- **Assumption: a lint finding on an element.** A lint finding has a line, not an element. The duplicate
  filter takes a lint finding to be on an element when lint reports it at the declaration of that element.
- **Assumption: the DCB relation of the duplicate filter.** The relation of `ai/dcb-tag-without-concern`
  to `dcb/orphan-tag-key` comes with the DCB rules of Phase 2, because the review of this file does not
  report `ai/dcb-tag-without-concern`.
- **Assumption: the effort and the AI model.** The review asks for effort `high`, and the caller gives
  the AI model, which is `EMOD_AI_MODEL` in each surface. The flag `--effort` of the CLI is Phase 3.
- **Assumption: the persona.** The stories name the facilitator, because the first surface of the review
  is the AI panel of the desktop app.
- **The open questions of [the proposal](../docs/proposals/ai/02-semantic-model-review.md#open-questions)
  apply:** the storage of a rejected finding, a threshold for each rule, the calibration of the confidence,
  very large models, and new rule IDs.
