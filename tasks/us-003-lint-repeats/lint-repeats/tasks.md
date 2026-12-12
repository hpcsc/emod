# The review leaves out a finding that repeats a lint finding of a related rule on the same element

## Contents
1. Task 1: Drop a weak-naming or hollow-event finding on an element that a name rule of lint reports
2. Task 2: Drop an overloaded-command finding on a command that lint reports as left-chair

## Story Reference

`user-stories/semantic-model-review.md` → **US-003: Leave out a finding that repeats a lint finding**
(goal G4 of `docs/proposals/ai/02-semantic-model-review.md`: precision is more important than recall, and a
noisy review is worse than no review). The design is in that proposal, sections "Lint and review: a division
of labour" and "Precision controls", item 4, "Duplicate filter".

This change makes `review.Review` leave out a finding that repeats a lint finding on the same element. The
system prompt already tells the model not to report a lint concern, but the model does not always obey. A weak
name that lint reports by its suffix, and a weak name that the review reports by its meaning, are one problem
for the group, so the group must read it one time. The relations between the review rules and the lint rules
are fixed in the package, as the proposal fixes them, and no caller changes them.

The criteria of the story that this change satisfies, all four:

- The review drops an `ai/weak-naming` or `ai/hollow-event` finding on an element when lint reports
  `state-obsession`, `property-sourcing`, `command-in-disguise`, `command-past-tense` or `view-naming` on the
  same element. For example, when lint reports `state-obsession` on the event `OrderUpdated`, the review drops
  an `ai/hollow-event` finding on `OrderUpdated`.
- The review drops an `ai/command-overloaded` finding on a command when lint reports `left-chair` on the same
  command.
- A finding stays when lint reports a related rule only on another element. For example, an `ai/hollow-event`
  finding on `OrderProcessed` stays when lint reports `state-obsession` only on `OrderUpdated`.
- A finding stays when lint reports only an unrelated rule on the same element. For example, an
  `ai/missing-event` finding on a command stays when lint reports `spec/no-rejection-path` on that command.

How this change reads the criteria, where the story does not settle them:

- **A lint finding is on an element when it is at the position of the finding.** A lint finding has a line and
  a column, not an element. Each related rule reports at the name of the declaration of its element (the
  opening quote), and a finding of the review is at the name of the declaration of its element too. So a lint
  finding is on the element of a finding when its line and column are the line and the column of the finding.
  This is the assumption "a lint finding on an element" of the stories file.
- **The lint findings are those that the user turn lists.** The drop reads `linter.Lint` on the parsed model,
  which gives the lint findings of `oracle.Check` for the same source. A diagnostic of the validator has no
  related rule, so it never drops a finding. The drop runs `linter.Lint` itself, rather than take the
  diagnostics that `Review` builds for the user turn, so that the change to `Review` is one statement.
- **The relation is by rule, not by kind.** The story relates the two review rules to the five name rules on
  any element. So an `ai/hollow-event` finding on a command where lint reports `command-past-tense`, or on a view
  where lint reports `view-naming`, is dropped too.
- **The drop of a repeat is the last filter of the review.** A finding outside the values of the review, or on
  an element that the model does not declare, is dropped as before, and each other filter of the findings reads
  them before the drop of a repeat. This is the order of "Precision controls" in the proposal: the confidence
  threshold (1) before the duplicate filter (4). So a filter that counts the findings it drops counts the same
  findings whether lint reports a related rule or not, and the report never holds a repeat.
- **The report does not count the repeats.** The story asks for no count, and the report keeps its fields.
- **The DCB relation.** The proposal also relates `ai/dcb-tag-without-concern` to `dcb/orphan-tag-key`. This
  review does not report `ai/dcb-tag-without-concern`, so that relation is not here.
- **`spec/outcome-without-spec`.** No review rule relates to it. It is the counterpart of `ai/missing-event`
  (an outcome with no spec, against an outcome with no event), not the same problem, and it reports at the event
  name of a flow entry, not at a declaration.

## Boundaries

**Out of scope:**
- A surface: no CLI command, no desktop service or button, no MCP prompt, no LSP command, and no change to
  `site/content/docs/ai.md`. `AIService.Review` of the desktop (`internal/desktop/ai_service.go`) is the one caller
  outside the package, and it shows the findings that stay with no change.
- A count of the findings that repeat a lint finding, in the report or anywhere else. `Report` and `Finding`
  keep their fields, and `review.Review` keeps its signature, the options of the confidence threshold included.
- A change to the system prompt, the user turn, the finding schema, or the checks of the rule ID, the kind, the
  confidence, the severity and the element of a finding.
- A change to the confidence threshold: the drop of a repeat reads the findings that the threshold keeps, and keeps
  each of them that does not repeat a lint finding.
- A relation that a caller or a surface sets. The relations are fixed in the package.
- A lint finding that is not at the declaration of an element, such as a finding at an entry of a flow. The drop
  reads a lint finding only at the position of a finding.
- A change to lint: the lint rules, their descriptions and `emod lint` stay as they are, and `emod lint` works
  with no provider configured.
- From the stories file: the command `emod ai review` with its flags, exit codes, output and cache; the DCB
  knowledge; the critic pass `--verify` and the evaluation corpus; the MCP prompt `review-model`, the Review
  button and the marks on the diagram, and the LSP command; a fix in a finding; a threshold for each rule, and a
  review of a large model in parts.

**Deferred:**
- The relation of `ai/dcb-tag-without-concern` to `dcb/orphan-tag-key`, with the DCB rules of the review.
- The command `emod ai review`, the Review button of the AI panel with its marks on the diagram, the MCP prompt
  `review-model` and the LSP command.

## Codebase Context

- **The review.** `internal/ai/review/review.go`: `Review` (lines 134-166) checks the confidence threshold of its
  options, parses the source, exports it, makes one call, keeps the findings of `findingsOutput.findingsIn` (lines
  54-65) at or above the threshold with `options.dropBelowThreshold` (`internal/ai/review/option.go:29-34`), and in
  its last statement gives `Report{Findings, Usage, Threshold, BelowThreshold}`. `findingsIn` keeps each finding for
  which `outputFinding.findingIn` (lines 77-100) answers true: the rule ID is a review rule, the confidence is from 0.0 to 1.0, the severity is
  known, and `Element.PositionIn` finds the element. It then sorts the findings by position. A `Finding` embeds
  `diagnostic.Entry`, so its `Line`, `Column` and `RuleName` are the position and the rule ID. The parsed model is
  in scope in the last statement of `Review`.
- **The review rules.** `internal/ai/review/prompt.go:17-32`: the unexported list of the eleven review rule IDs
  with their meanings, which the system prompt and `hasReviewRule` read.
- **The positions.** `Element.PositionIn` (`internal/ai/review/element.go:15-27`) gives the `NamePos` of the
  one declaration that the element names. Each related lint rule reports at the `NamePos` of its declaration:
  `state-obsession`, `property-sourcing` and `command-in-disguise` at an event
  (`internal/linter/linter.go:540-586`), `command-past-tense` at a command (lines 617-628), `view-naming` at a view
  (lines 630-635) and `left-chair` at a command (lines 720-725). `spec/no-rejection-path` reports at the command too
  (line 761). A prototype over the
  model that `orders.emod` describes below gave each lint finding at the line and column that `PositionIn`
  gives for its element.
- **The lint findings.** `oracle.Check` (`internal/oracle/oracle.go`) is the parse, the validator and
  `linter.Lint` of the same parse. The user turn lists them (`internal/ai/review/review.go:151-156`).
- **The fixture.** `internal/ai/review/testdata/orders.emod` does not exist. A model of one context "Sales"
  with an aggregate "Order" gives these lint findings, and the validator reports nothing for it:
  - the slice "Place Order" declares the command `PlaceOrder`, the events `OrderPlaced`, `OrderUpdated` and
    `OrderProcessed`, and a flow of three event entries from `PlaceOrder`: `left-chair` and
    `spec/command-without-spec` at `PlaceOrder`, `state-obsession` at `OrderUpdated`, and nothing at
    `OrderProcessed`, whose name is at the column of the name of `OrderUpdated`;
  - the slice "Change Status" declares the command `OrderCancelled`, the events `OrderStatusChanged` and
    `RefundInitiated`, a flow of two event entries, and one happy-path spec whose `then` names both events:
    `command-past-tense` and `spec/no-rejection-path` at `OrderCancelled`, `property-sourcing` at
    `OrderStatusChanged` and `command-in-disguise` at `RefundInitiated`;
  - the slice "List Orders" declares the view `Orders`, which subscribes to two events and has two fields:
    `view-naming` at `Orders`.
  Each event has two fields or more, so `clickbait-event` reports nothing. The one spec names every outcome of
  the command that it exercises, so a rule on an outcome that no spec names reports nothing either.
- **Tests.** `TestReview` in `internal/ai/review/review_test.go` is the umbrella of `review.Review`
  (`tasks/learnings.md:413-416`), with the groups request, findings, schema, form, values, threshold, refusals and
  failures. The helpers `answer`, `answerOf`, `findingText` and `summaries` (lines 45-47 and 830-844) build an answer
  and read the findings of a report as one line each. A leaf guards its precondition with `oracle.Check`, as lines
  101-116 do, and reads a testdata fixture as lines 38-43 and 436-437 do. Every existing leaf keeps its meaning:
  `billing.emod` has no lint finding, and the leaves on `lending.emod` use `ai/missing-slice`, which relates to
  no lint rule.
- **Learnings that apply.** An expected value comes from the story, never from the code under test
  (`tasks/learnings.md:101-104`); one umbrella holds the groups of one function (`tasks/learnings.md:2163-2168`);
  a method lives in the file that declares its type (`clerk lint`, rule `type-methods-split`); `task test` runs no
  `gofmt` (`tasks/learnings.md:1522-1526`).
- **The planned design** is `tasks/us-003-lint-repeats/lint-repeats/design.yaml`: no new type and no
  exported name. `Report` owns the rule that it holds no repeat; the new file `repeats.go` holds the unexported
  relation `relatedLintRules` and the function `withoutLintRepeats`, which `Review` calls in its last statement.

## Tasks

### Task 1: Drop a weak-naming or hollow-event finding on an element that a name rule of lint reports

**Behavior:** `review.Review` drops an `ai/weak-naming` or `ai/hollow-event` finding when lint reports
`state-obsession`, `property-sourcing`, `command-in-disguise`, `command-past-tense` or `view-naming` at the
position of the finding, which is the name of the declaration of its element. The relation of each review rule
to its related lint rules is one unexported list in the new file `repeats.go`. The function
`withoutLintRepeats` in that file runs `linter.Lint` on the parsed model one time and keeps a finding only when
no lint finding of a related rule is at its line and column. `Review` calls it in its last statement, on the
findings that every check before it and the confidence threshold keep, so it is the last filter of the review. A finding of another review
rule on the same element stays, and a finding of these two rules on an element where lint reports no related
rule stays.

**Acceptance Criteria:**
- [x] `internal/ai/review/testdata/orders.emod` is the model that the Codebase Context describes. A leaf checks,
  with `oracle.Check`, that its lint findings are at the positions that the Codebase Context names, written out
  in the test from the text of the fixture, and that no diagnostic of the checks is at the name of
  `OrderProcessed`.
- [x] For each of the five name rules, an `ai/weak-naming` finding and an `ai/hollow-event` finding on the
  element that lint reports with that rule are both dropped, and a finding of another review rule in the same
  answer stays. Each of the ten pairs of a review rule and a lint rule drops one finding in the leaves, so no
  pair of the relation is untested. For example, with `state-obsession` on `OrderUpdated`, the review drops an
  `ai/hollow-event` finding on `OrderUpdated`.
- [x] An `ai/hollow-event` finding on `OrderProcessed` stays when lint reports `state-obsession` only on
  `OrderUpdated`. The two names are at one column on two lines, so this leaf fails for a match on the column
  alone.
- [x] An `ai/missing-event` finding on the command `OrderCancelled` stays, while lint reports
  `spec/no-rejection-path` and `command-past-tense` on it: a lint rule that relates to another review rule does
  not drop it.
- [x] An answer whose every finding repeats a lint finding gives an empty list of findings, not a missing one,
  the tokens of the call, the threshold 0.7 and no finding below it: one `require.Equal` of the whole report.
- [x] Each other leaf asserts the findings of the report with `summaries` in one `require.Equal`. Each finding
  of the leaves has the confidence 0.9, above the default confidence threshold of 0.7 of the proposal, so that
  no leaf depends on a finding of low confidence.
- [x] The leaves are in a new group "lint repeats" of `TestReview`, after the group "failures", the last group
  of the umbrella, and use the helpers of the file as they are.
- [x] `Report`, `Finding`, `findingsIn`, `findingIn` and the checks of each value keep their signatures and
  their bodies, and `review.Review` keeps its signature. In `review.go`, only the last statement of `Review`
  changes: the findings of the report are the findings that `withoutLintRepeats` keeps. Its imports do not
  change.
- [x] A change that compares the line alone, with no column, survives the leaves: each related rule reports at
  the name of a declaration, and no two declarations of the language are on one line. Accept that mutant with
  this reason.

**Affected Files/Modules:**
- `internal/ai/review/repeats.go` — new: the unexported relation `relatedLintRules` and the function
  `withoutLintRepeats`, which runs `linter.Lint` on the parsed model
- `internal/ai/review/review.go` — the last statement of `Review` only: the findings of the report go through
  `withoutLintRepeats` with the parsed model
- `internal/ai/review/review_test.go` — the group "lint repeats" of `TestReview`, after "failures"
- `internal/ai/review/testdata/orders.emod` — new: the fixture of the Codebase Context

**Patterns to Follow:**
- `internal/ai/review/review.go:54-65`
- `internal/ai/review/review.go:134-166`
- `internal/ai/review/review.go:114-116`
- `internal/ai/review/option.go:29-34`
- `internal/ai/review/prompt.go:17-32`
- `internal/ai/review/element.go:15-27`
- `internal/linter/linter.go:540-635`
- `internal/ai/review/review_test.go:101-116`
- `internal/ai/review/review_test.go:420-433`
- `internal/ai/review/review_test.go:830-844`
- `tasks/learnings.md:101-104`
- `tasks/learnings.md:2163-2168`

**Testable:** Yes — through `review.Review` with `llm.Fake`.

**Certainty:** medium — the drops of `findingsIn` (`review.go:52-63`) are the precedent, but no code joins a
finding of the review to a lint finding; the join by position is new, and a prototype showed that the positions
agree for each related rule.

**Blast radius:** low — the change only leaves findings out of the report; `AIService.Review` of the desktop shows
fewer findings and changes nothing else.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** None

### Task 2: Drop an overloaded-command finding on a command that lint reports as left-chair

**Behavior:** The relation of the package also relates `ai/command-overloaded` to `left-chair`. `review.Review`
drops an `ai/command-overloaded` finding on a command when lint reports `left-chair` at the name of that command.
An `ai/command-overloaded` finding stays on a command where lint reports only other rules, and an `ai/weak-naming`
finding stays on a command where lint reports `left-chair`, because `left-chair` relates only to
`ai/command-overloaded`.

**Acceptance Criteria:**
- [ ] An `ai/command-overloaded` finding on the command `PlaceOrder`, where lint reports `left-chair`, is dropped,
  and a finding of another review rule in the same answer stays.
- [ ] An `ai/command-overloaded` finding on the command `OrderCancelled` stays, while lint reports
  `command-past-tense` and `spec/no-rejection-path` on it.
- [ ] An `ai/weak-naming` finding on the command `PlaceOrder` stays, while lint reports `left-chair` and
  `spec/command-without-spec` on it.
- [ ] The leaves are in the group "lint repeats" of `TestReview`, with the fixture and the helpers that the group
  already uses, and each finding has the confidence 0.9.

**Affected Files/Modules:**
- `internal/ai/review/repeats.go` — the relation of `ai/command-overloaded` to `left-chair`
- `internal/ai/review/review_test.go` — the leaves of this task in the group "lint repeats"

**Patterns to Follow:**
- `task:1`
- `internal/linter/linter.go:720-725`

**Testable:** Yes — through `review.Review` with `llm.Fake`.

**Certainty:** high — it adds one relation to the list that Task 1 makes, and its leaves repeat the leaves of
Task 1 on the same fixture.

**Blast radius:** low — the change only leaves findings out of the report that `AIService.Review` shows.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** Task 1

## Summary

- Two tasks. Task 1 makes the drop and the relations of the five name rules, with the fixture that both tasks
  read; Task 2 adds the relation of `left-chair`. Each relation of the proposal is one task, and the
  mechanism comes with the first.
- Criteria: Task 1 covers the first, the third and the fourth criterion of the story; Task 2 covers the second,
  and checks again the fourth for `ai/command-overloaded` and `left-chair`. None is deferred.
- The work is routine: one more drop after the drops that `findingsIn` already makes, over positions that lint
  and the review already share. Only the join of a finding to a lint finding by position is new, and a
  prototype checked it.
