# The review leaves out each finding below a confidence threshold

## Contents
1. Task 1: Leave out each finding below the confidence threshold, 0.7 unless the caller sets another
2. Task 2: Give the threshold and the number of findings below it in the report
3. Task 3: Refuse a confidence threshold outside 0.0 to 1.0 before any call

## Story Reference

`user-stories/semantic-model-review.md` → **US-002: Leave out the findings below a confidence threshold**
(goal G4 of `docs/proposals/ai/02-semantic-model-review.md`: precision is more important than recall, each
finding has a confidence, and emod removes the findings below a threshold). The design is in that proposal,
section "Precision controls", item 1, and Phase 1 of "Implementation Plan".

This change gives `review.Review` of `internal/ai/review` a threshold of confidence. The review drops each
finding with a confidence below the threshold, and keeps a finding at the threshold. The threshold is 0.7
unless the caller sets another one with an option. The report of a review gives the threshold and the number of
findings that it dropped, so that a surface can show a line such as
`3 findings (0 below the confidence threshold 0.70)`. A threshold outside 0.0 to 1.0 is an error, and the
review then makes no model call.

The criteria of the story that this change satisfies, all four:

- The review drops each finding with a confidence below the threshold. A finding with a confidence equal to the
  threshold stays. For example, with the default threshold, a finding at 0.70 stays and a finding at 0.69
  drops.
- The default threshold is 0.7. The caller of a review can set another threshold from 0.0 to 1.0.
- A threshold outside 0.0 to 1.0 gives an error, and the review makes no model call.
- The review gives the threshold and the number of findings that the threshold drops, so that a surface can
  show a line such as `3 findings (0 below the confidence threshold 0.70)`.

How this change reads the criteria, where the story does not settle them:

- **The option.** The caller sets the threshold with `review.WithThreshold`, a variadic option of
  `review.Review`, as `edit.WithProgress` is an option of `edit.Propose`. Each call of `review.Review` that sets
  no option compiles as it is, and gets the threshold 0.7.
- **What the threshold applies to.** The threshold applies to the findings that pass the checks of the review:
  a rule ID, a kind, a severity and a confidence inside the review, and an element that the model declares. A
  finding that those checks drop is not below the threshold, whatever its confidence, and the count leaves it
  out. So a finding with the confidence 1.5 or -0.2 is a value outside the review, as before, and never a
  finding below the threshold.
- **The ends.** The range 0.0 to 1.0 includes both ends. At 0.0 every finding that passes the checks stays; at
  1.0 only a finding at 1.0 stays.
- **A threshold that is not a number.** A NaN is not a value from 0.0 to 1.0, so it is an error, as 1.5 is.
  Infinities are errors too.
- **The order of the refusals.** The review checks the threshold first, before it parses the source. A bad
  threshold with a source that does not parse gives the error of the threshold, not a `*ParseError`.
- **The error.** The error of a bad threshold is a plain error whose text names the threshold that the caller
  gave. It is not a `*ParseError`, and the package exports no type or value for it.
- **A review that fails.** A review that gives an error gives no findings, so it also gives no threshold and no
  count: the report of a refusal stays empty, and the report of a failed call holds only the tokens, as before.
- **The request.** The threshold does not reach the model. The system prompt, the user turn, the schema and the
  effort are the same for every threshold, so the model cannot set its confidences to pass it.
- **The line of a surface.** The review gives the numbers and the threshold as data. The text of the line, and
  its form of the threshold with two decimals, belong to the surface that shows it.

## Boundaries

**Out of scope:**
- A surface: no CLI command or flag (`--min-confidence` is Phase 3), no desktop service or button, no MCP
  prompt, no LSP command, and no change to `site/content/docs/ai.md`. Nothing outside the package calls
  `review.Review`.
- A threshold for each rule. One threshold applies to each rule.
- A change to the request: the system prompt, the user turn and the finding schema do not name the threshold.
- A change to the checks of the values and of the element, and to the order of the findings.
- The drop of a finding that repeats a related lint finding on the same element.
- The text of the line `3 findings (0 below the confidence threshold 0.70)`. The review gives its numbers, not
  its text.
- A threshold or a count in the report of a review that gives an error.
- A change to `internal/llm`, to lint, to `internal/query` and to `internal/ai/edit`.

**Deferred:**
- The final default threshold, which the evaluation corpus of Phase 4 measures. Until then the default is 0.7.
- The critic pass `--verify` of Phase 4.

## Codebase Context

- **The review.** `internal/ai/review/review.go:132-155`: `Review(ctx, model, source, filename) (Report, error)`
  parses the source (`oracle.Parse`), refuses a source that does not parse with `*ParseError`, exports the
  JSON, makes one call at `llm.EffortHigh`, reads the answer through the finding schema
  (`findingsOutputIn`), and gives `Report{Findings: output.findingsIn(parsed, filename), Usage: ...}`.
  `findingsIn` (`review.go:52-63`) keeps each finding that passes the checks of its values and of its element,
  and sorts the findings by position with a stable sort. `Report` (`review.go:20-23`) has `Findings` and
  `Usage`. `Finding.Confidence` is a `float64` from 0.0 to 1.0 after the check of `hasConfidenceInRange`
  (`review.go:116-118`).
- **The option pattern.** `internal/ai/edit/edit.go:51-67`: `type Option func(*options)`, an unexported
  `options` struct, `WithProgress`, and the defaults that `Propose` sets before it applies each option.
  `internal/llm/repair/repair.go:37-56` is the same pattern.
- **A bound refused before any call.** `internal/llm/repair/repair.go:61-65` refuses an attempt bound below 1
  with an error that names the bound, before it asks the model; its leaf is
  `internal/llm/repair/repair_test.go:226-232`. No code of the repository refuses a NaN.
- **The tests.** `internal/ai/review/review_test.go` holds `TestReview` (build tag `unit`, package
  `review_test`), the one umbrella of `Review`, with its groups `request`, `findings`, `schema`, `form`,
  `values`, `refusals` and `failures`, and the helpers `billing`, `answer`, `findingText`, `answerOf` and
  `summaries` (`review_test.go:37-47`, `641-655`). The threshold is an option of `Review`, not a type, so its
  leaves are one new group `threshold` of `TestReview`, between the groups `values` and `refusals`
  (`review_test.go:534-536`), and no other test file or umbrella holds them. `llm.NewFake` records each
  request (`Requests()`).
- **The leaves that a default of 0.7 moves.** Two leaves of `TestReview` expect a finding below 0.7 to stay:
  "sixteen findings on one element keep the order of the answer, after a finding that the source declares
  first" (`review_test.go:310-328`, confidences 0.5 to 0.66) and "a finding with a confidence outside 0.0 to
  1.0 is dropped, and the findings at 0.0 and 1.0 stay" (`review_test.go:475-490`). Five leaves compare the
  whole report of a review that succeeds (`review_test.go:207`, `277`, `298`, `336`, `532`). The other leaves
  have findings at 0.7 or above, or a report of an error.
- **The isolation guard.** `internal/ai/review/isolation_test.go` refuses an import of `os`, `io/fs` or
  `path/filepath` in a file of the package outside its tests.
- **The drop of a finding that repeats a lint finding.** Another change to `review.Review` drops a finding
  that repeats a related lint finding on the same element. Where both drops are in `Review`, the threshold
  applies to the findings that the checks of the values and of the element keep, the drop of a repeat comes
  after it, and each leaf of `TestReview` that expects a finding below 0.7 to stay gives the threshold 0.0.

## Tasks

### Task 1: Leave out each finding below the confidence threshold, 0.7 unless the caller sets another

**Behavior:** `review.Review` takes options. With no option, it drops each finding with a confidence below 0.7.
With `review.WithThreshold`, the caller sets another threshold. A finding at the threshold stays.

**Acceptance Criteria:**
- [ ] With no option, a finding at 0.70 stays and a finding at 0.69 drops.
- [ ] With a threshold of 0.5 from `review.WithThreshold`, a finding at 0.5 stays and a finding at 0.49 drops.
- [ ] With a threshold of 0.0, each finding that passes the checks of its values and of its element stays, one
  at 0.0 included. With a threshold of 1.0, only a finding at 1.0 stays.
- [ ] The findings that stay keep the order of their position in the source, with findings at one position in
  the order of the answer.
- [ ] The request of the review is the same for each threshold: the system prompt, the user turn, the schema
  and the effort of a review with no option equal those of a review with a threshold of 0.95.
- [ ] Each existing call of `review.Review` compiles with no change.
- [ ] The two leaves of `TestReview` whose findings below 0.7 stay give the threshold 0.0, so each keeps
  testing what its name says: the leaf of the sixteen findings on one element, and the leaf of the confidences
  outside 0.0 to 1.0.
- [ ] The new leaves are in one new group `threshold` of `TestReview`, between the groups `values` and
  `refusals`, and call the helpers of `review_test.go`. No other umbrella and no other test file holds them.

**Affected Files/Modules:**
- `internal/ai/review/threshold.go` — new: the option type, `WithThreshold`, the default of 0.7, and the drop of
  the findings below the threshold.
- `internal/ai/review/review.go` — `Review` takes the options, sets the default, and applies the threshold to
  the findings that `findingsIn` gives.
- `internal/ai/review/review_test.go` — the new group `threshold` of `TestReview` with the leaves of the drop;
  the two leaves named above give the threshold 0.0.

**Patterns to Follow:**
- `internal/ai/edit/edit.go:51-67`
- `internal/ai/review/review.go:132-155`
- `internal/ai/review/review_test.go:310-328`
- `internal/ai/review/review_test.go:412-534`
- `internal/ai/review/review_test.go:641-655`
- `tasks/learnings.md:792-797`
- `tasks/learnings.md:2175-2181`
- `tasks/learnings.md:2392-2398`
- `tasks/learnings.md:1534-1540`

**Testable:** Yes — through `review.Review` and `review.WithThreshold` with `llm.NewFake`.

**Certainty:** high — the option repeats `edit.Option` (`internal/ai/edit/edit.go:51-67`), and the step runs on
the findings that `findingsIn` already gives.

**Blast radius:** low

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** None

### Task 2: Give the threshold and the number of findings below it in the report

**Behavior:** The report of a review that succeeds gives the threshold that the review applied and the number
of findings that the threshold dropped.

**Acceptance Criteria:**
- [ ] With no option, the report gives the threshold 0.7. With a threshold of 0.85 from `review.WithThreshold`,
  it gives 0.85.
- [ ] For an answer with findings at 0.69, 0.5, 0.7 and 0.9 on elements that the model declares, the report
  gives the two findings at 0.7 and 0.9 and the count 2 below the threshold.
- [ ] A finding that the checks of its values or of its element drop is not counted below the threshold: a
  finding at 0.2 with a rule ID outside the review, a finding at 0.3 on an element that the model does not
  declare, a finding at 0.4 with the severity `critical`, and a finding at -0.5 each leave the count at 0.
- [ ] An answer whose every finding is below the threshold gives an empty list of findings (not a missing
  one), the count of those findings, the threshold and the tokens of the call.
- [ ] For the answer of the worked example, the report gives 3 findings, 0 below the threshold and the
  threshold 0.7: the numbers of the line `3 findings (0 below the confidence threshold 0.70)`.
- [ ] A review that gives an error gives no threshold and no count: the leaves of the groups `form`,
  `refusals` and `failures` of `TestReview` pass with no change.
- [ ] The five leaves of `TestReview` that compare the whole report of a review that succeeds give the
  threshold 0.7 and the count 0 in the report that they expect.

**Affected Files/Modules:**
- `internal/ai/review/review.go` — `Report` gets the threshold and the number of findings below it; the report
  of a review that succeeds holds both.
- `internal/ai/review/threshold.go` — the drop gives the number of findings that it dropped.
- `internal/ai/review/review_test.go` — the leaves of the report in the group `threshold` of `TestReview`, and
  the five leaves that compare a whole report.

**Patterns to Follow:**
- `internal/ai/review/review.go:20-23`
- `internal/ai/review/review_test.go:200-254`
- `internal/ai/review/review_test.go:522-533`
- `task:1`
- `tasks/learnings.md:2119-2125`

**Testable:** Yes — through `review.Review` with `llm.NewFake`.

**Certainty:** high — `Report` already carries a value beside the findings (`Usage`,
`internal/ai/review/review.go:20-23`), and the count comes from the step of Task 1.

**Blast radius:** low

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** Task 1

### Task 3: Refuse a confidence threshold outside 0.0 to 1.0 before any call

**Behavior:** `review.Review` with a threshold outside 0.0 to 1.0 gives an error, sends no request to the model
and gives an empty report.

**Acceptance Criteria:**
- [ ] A threshold of 1.01, -0.01, NaN, positive infinity or negative infinity gives an error whose text names
  the threshold that the caller gave, an empty report (no findings, no tokens, no threshold) and no request to
  the model.
- [ ] The thresholds 0.0 and 1.0 are inside the range: the review makes its call and gives its findings.
- [ ] A threshold outside the range with a source that does not parse gives the error of the threshold, which
  is not a `*review.ParseError`.
- [ ] The leaves check the value that the error names, not the words of its text.

**Affected Files/Modules:**
- `internal/ai/review/threshold.go` — the check of the range.
- `internal/ai/review/review.go` — `Review` checks the threshold before it parses the source.
- `internal/ai/review/review_test.go` — the leaves of the refusal in the group `threshold` of `TestReview`.

**Patterns to Follow:**
- `internal/llm/repair/repair.go:61-65`
- `internal/llm/repair/repair_test.go:226-232`
- `internal/ai/review/review_test.go:537-551`
- `task:1`
- `tasks/learnings.md:1415-1421`

**Testable:** Yes — through `review.Review` and `review.WithThreshold` with `llm.NewFake`.

**Certainty:** medium — `repair.Generate` refuses a bad bound before any call
(`internal/llm/repair/repair.go:61-65`), but its bound is an integer; no code of the repository refuses a float
that is NaN, which every comparison with a bound lets through.

**Blast radius:** low

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** Task 1

## Summary

- 3 tasks. Task 1 is the drop with its option, because each other task reads the threshold that it sets.
  Task 2 (the report) and Task 3 (the refusal) each depend on Task 1 only.
- Criteria covered: the drop and its example at 0.70 and 0.69 (Task 1); the default 0.7 and a threshold that the
  caller sets (Task 1, and Task 2 for the threshold in the report); the error for a threshold outside 0.0 to 1.0
  with no model call (Task 3); the threshold and the number of findings that it drops (Task 2). None is
  deferred.
- The story is routine: every task repeats a pattern of the repository. Task 3 is medium for the NaN, the one
  value that a check of the two bounds does not refuse.
