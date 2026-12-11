# The review reports each problem of meaning that lint cannot see on an element of the model

## Contents
1. Task 1: Send the whole model to one review call at effort high
2. Task 2: Find the declaration of an element by its kind, its name and its scope
3. Task 3: Give each finding of the answer at the declaration of its element
4. Task 4: Drop a finding whose rule, kind, confidence or severity is outside the review
5. Task 5: Send the finding schema with the request, and refuse an answer outside it
6. Task 6: Refuse a source that does not parse, with no model call

## Story Reference

`user-stories/semantic-model-review.md` → **US-001: Review a model for problems that lint cannot see**
(goals G1, G3, G4, G5 and G6 of `docs/proposals/ai/02-semantic-model-review.md`: semantic findings that lint
cannot report, findings that go through `internal/diagnostic` as lint findings do, precision before recall,
findings that are advisory and anchored to an element, and an AI finding that never fails a build). The design
is in that proposal, sections "Lint and review: a division of labour", "What the model reads", "The finding
schema", "Precision controls" and Phase 1 of "Implementation Plan".

This change adds the package `internal/ai/review` with one exported function, `review.Review`. It sends the
whole model to the model in one call at effort `high`, with structured output, and gives back the findings that
lint cannot give. Each finding is on an element of the model, and its position comes from the parsed model,
never from the answer of the AI. Each finding is also a `diagnostic.Entry`, with the element, the confidence,
the direction and the evidence beside it. The function gives the tokens of the call in every case.

The criteria of the story that this change satisfies, all seven:

- The review takes the source of a model and its file name. It gives the findings, in the order of their
  position in the source, and the tokens of the model call. It never changes the source and writes no file.
- The model call holds the whole model: the source with line numbers, the JSON export, and the diagnostics
  that `emod validate` reports for the source. It also holds each lint rule with its description as a concern
  not to report, each review rule with its meaning, the finding schema, and a short glossary of the emod
  concepts. The review asks for effort `high`.
- Each finding has a rule ID, a message of one sentence, an element, a severity, a confidence from 0.0 to 1.0,
  a direction for a fix, and the evidence in the model. The rule ID is one of `ai/hollow-event`,
  `ai/boundary-smell`, `ai/missing-event`, `ai/missing-slice`, `ai/command-overloaded`, `ai/weak-naming`,
  `ai/language-drift`, `ai/unstated-invariant`, `ai/spec-history-gap`, `ai/spec-contradicts-intent` and
  `ai/other`. The element has a kind (context, aggregate, slice, command, event, view, automation,
  translation, invariant or spec), a name, and a scope when the name alone is ambiguous. The review drops a
  finding with another rule ID, another kind, or a confidence outside 0.0 to 1.0, and the other findings stay.
- Each finding has the line and the column of the declaration of its element, from the parsed model and not
  from the answer of the AI. For `billing.emod` of the worked example, an `ai/missing-event` finding on the
  command `ChargeSubscription` is at line 83, the line of `command "ChargeSubscription"`. The review drops a
  finding on an element that the model does not declare. It also drops a finding whose name matches two
  elements of its kind when no scope picks one.
- The severity of each finding is `info` or `warning`, never `error`. A finding that the answer of the AI
  marks `error` has the severity `warning`.
- Each finding is also a diagnostic entry of `internal/diagnostic`, as a lint finding is: the file name, the
  line, the column, the message, the severity, and the rule ID as the rule name. Its text is the text of a lint
  finding, for example `billing.emod:83: [ai/missing-event] command "ChargeSubscription" has only the success
  event "SubscriptionCharged", but a payment provider can decline a charge`. The element, the confidence, the
  direction and the evidence stay with the entry for each surface that shows them.
- For a source that does not parse, the review makes no model call and gives an error with the parse
  diagnostics. When the model call fails, or the answer is not a list of findings, the review gives the error,
  no findings, and the tokens that the call used.

How this change reads the criteria, where the story does not settle them:

- **The column is the column of the name.** The parser keeps the position of the name of a declaration (its
  opening quote), and that is where lint reports a finding on the same element and what the JSON export writes
  as its `position`. So the finding on `ChargeSubscription` is at line 83, column 15. The JSON example of the
  proposal shows column 7, the column of the keyword `command`, which the AST does not keep.
- **The diagnostics in the call are those of `oracle.Check`.** The proposal takes them from `oracle.Run`, as
  the desktop app, the editor and the MCP tools run the checks. They are the diagnostics of `emod validate`
  except the one rule that reads the disk, `screen/missing-image-asset`: the review reads no file.
- **The finding schema states the form, not the values.** Both provider adapters refuse a whole answer that
  does not conform to the schema of the request, so an enum of rule IDs or kinds in the schema would turn one
  finding with an unknown rule ID into a failed review, against the criterion that the other findings stay.
  The schema therefore fixes the keys and their JSON types, with every object closed and every key required,
  and holds no enum, no length keyword and no numeric bound (the Anthropic structured output refuses numeric
  bounds). The system prompt lists the rule IDs, the kinds and the severities; the review checks each finding.
- **The form and the values.** An answer that the finding schema refuses is not a list of findings, and the
  whole review fails: an answer that is not JSON, one with no list of findings, a finding with a missing key,
  an extra key or a value of another JSON type. A rule ID, a kind, a severity or a confidence outside its set
  drops that one finding.
- **A scope.** The schema always has the key `scope`, empty when the name alone picks the element, because the
  strict mode of the OpenAI provider needs each key to be required. A scope is the name of a slice, an aggregate
  or a context. It picks the declaration that a block of that name declares itself; only when no block of that
  name declares one does it pick the declaration that a block of that name holds through another block. So the
  scope of a context picks the invariant of that context over an invariant of the same name of one of its
  aggregates, and the scope of a context picks a command of one of its slices. A scope that picks nothing, also
  for a name that is unique without it, drops the finding.
- **A severity outside the three.** The story caps `error` to `warning`. A finding whose severity is not
  `info`, `warning` or `error` is dropped, as a value outside the schema of the review.
- **A DCB rule.** `ai/dcb-boundary-mismatch` and `ai/dcb-tag-without-concern` are not rules of this review, so
  a finding with one of them is dropped as an unknown rule ID. An unknown rule ID never becomes `ai/other`.
- **A source that parses but does not export.** A spec payload such as `-007` parses and passes the checks but
  makes the JSON export fail. The review then gives the error of the export and makes no call, so that every
  call holds the JSON export.
- **A source with validation errors.** It parses, so it gets a review, and the model sees its diagnostics.
- **The entry.** A finding embeds a `diagnostic.Entry`, so the finding is the entry: `String()` gives the text
  of a lint finding, and a surface that shows diagnostics takes the entry with no conversion.
- **The text of a finding.** The review does not check the words of the message, the direction or the
  evidence; the model writes them.

## Boundaries

**Out of scope:**
- A surface: no CLI command, no desktop service or button, no MCP prompt, no LSP command, and no change to
  `site/content/docs/ai.md`. Nothing outside the package calls `review.Review`.
- A confidence threshold: the review keeps a finding at any confidence from 0.0 to 1.0.
- A filter of the findings that repeat a lint finding: the review keeps a finding on an element that a related
  lint rule also reports.
- The DCB knowledge: the review sends no DCB brief and reports no DCB rule.
- A fix: the review writes no source and does not use the repair loop.
- The move of a finding to its element after a change of the text. `Element.PositionIn` gives the position in
  a new parse, but no code here moves a finding.
- A cache, a critic pass, an evaluation corpus, a JSON or text output with the extra fields, and a review of a
  large model in parts.
- A change to lint, to the rule descriptions, to `internal/query`, to `internal/llm` (the schema package and
  the adapters) and to `internal/ai/edit`.

**Deferred:**
- A confidence threshold that the caller sets, and the number of findings that it drops.
- The drop of a finding that repeats a related lint finding on the same element.
- The DCB review rules with the DCB brief.
- The command `emod ai review`, the Review button of the AI panel with its marks on the diagram, the MCP
  prompt `review-model` and the LSP command.

## Codebase Context

- **The port.** `internal/llm/model.go`: `llm.Model.Generate(ctx, llm.GenerateRequest) (llm.Response, error)`.
  `GenerateRequest` has `System`, `Messages`, `Schema` (a `json.RawMessage`) and `Effort` (`llm.EffortHigh`).
  `llm.Response` has `Text` and `Usage`; an adapter that fails still returns the usage of the call.
- **Test doubles** (build tag `unit`): `llm.NewFake(responses...)` records each request (`Requests()`) and
  checks no schema; `llm.NewBroken().WithError(err).WithUsage(usage)` fails every call.
- **The nearest precedent.** `internal/ai/generate/questions.go`: one call with a system prompt, one user turn,
  a JSON Schema in `Schema`, an unexported list that the prompt and the check both read (`topics`, line 19),
  a strict read of the answer into `questionsOutput` (lines 53-75), and `Questionnaire{Questions, Usage}` with
  the usage also on an error (lines 123-138). Its tests check the schema node by node
  (`internal/ai/generate/questions_test.go:83-152`). `internal/ai/ask/ask.go:51-94` is the precedent of a
  user turn that holds the source and the JSON export of a model.
- **Structured output in the adapters.** `internal/llm/anthropic/adapter.go:107-131` and
  `internal/llm/openai/adapter.go:88-139` send `Schema` and check the answer with
  `internal/llm/schema` (`Parse` and `Output.Check`, `internal/llm/schema/output.go:16-52`); an answer that does
  not conform is an error of the call, with its usage. The Anthropic structured output supports `enum` but no
  numeric bound and no length keyword; the OpenAI strict mode needs `additionalProperties: false` on every
  object and every property in `required`.
- **The checks.** `internal/oracle/oracle.go`: `Parse` gives the parse diagnostics only; `Run` and `Check` add
  the validator and lint findings of the model that the parser recovers (lines 17-48). `CheckFile` adds the
  rule that reads the disk; the review does not call it.
- **The JSON export.** `export.ExportJSON(model)` (`internal/export/json.go:315-319`) writes each element with a
  `position` of its name. It fails on a spec payload number that a JSON number cannot hold
  (`tasks/learnings.md:1527-1532`; the fixture of `internal/ai/ask/ask_test.go:251-264`).
- **The lint rules.** `linter.Rules()` (`internal/linter/descriptions.go:24-30`) gives each rule with its
  description, in name order. A description is prompt text (`tasks/learnings.md:2308-2313`).
- **The diagnostic entry.** `diagnostic.Entry` (`internal/diagnostic/entry.go:24-38`) has `Filename`, `Line`,
  `Column`, `Message`, `Severity` (`Error`, `Warning`, `Info`) and `RuleName`; `String()` prints
  `<file>:<line>: [<rule>] <message>`.
- **The positions.** The parser stores the position of a declaration's name at its opening quote
  (`internal/parser/parser.go:163-168`), and lint reports each finding on an element there (for example
  `internal/linter/linter.go:696`). A slice hangs off an aggregate or directly off a context
  (`ast.Model.SliceRefs`), an event can be declared by a translation, and an invariant by a context or an
  aggregate. `internal/ai/edit/changes.go:118-176` walks every one of these declarations with its context,
  aggregate and slice; it is private to `internal/ai/edit`, and this change walks the model in its own package.
  `internal/query` has no kind for an aggregate, a slice or a spec, so a kind here is a plain string, as
  `edit.Change.Kind` is.
- **The worked example.** The `billing.emod` of the proposal is not in the repository. Its lines 47, 83 and 102
  declare the slice "Pause Subscription" (name at column 11), the command `ChargeSubscription` (column 15) and
  the spec "charges the plan price" (column 12); `emod validate` and `emod lint` report nothing for it.
- **Tests.** One umbrella per type: `TestReview` in `review_test.go`, `TestElement` in `element_test.go`
  (`tasks/learnings.md:418-421`), groups by operation, sentence-named leaves, `testify/require`, fresh fixtures
  in each leaf. Never write emod source with `%q` (`tasks/learnings.md:36-40`).
- **Learnings that apply.** A test that pins the wording of a prompt is a change detector
  (`tasks/learnings.md:1415-1420`); a list in a prompt is checked at the start of a line
  (`tasks/learnings.md:2301-2306`); an example in a prompt is the model to copy (`tasks/learnings.md:2322-2327`);
  the parse diagnostics are not what `oracle.Run` reports (`tasks/learnings.md:1520-1525`); a walk must skip
  the empty name (`tasks/learnings.md:1800-1805`); a slice has two homes (`tasks/learnings.md:151-155`); an index
  keyed by name must be scoped (`tasks/learnings.md:606-610`); `clerk finish` refuses an unplanned private type
  (`tasks/learnings.md:2071-2076`); `task test` runs no `gofmt` (`tasks/learnings.md:1534-1539`); a criterion
  that needs the user's credentials is a manual step (`tasks/learnings.md:1436-1441`).
- **The planned design** is `tasks/us-001-semantic-model-review/semantic-review/design.yaml`: `Report`,
  `Finding`, `Element` with `PositionIn`, `ParseError`, the private `findingsOutput`, `outputFinding` and
  `declaration`, and `review.Review`.

## Tasks

### Task 1: Send the whole model to one review call at effort high

**Behavior:** `review.Review` sends one request to the model at `llm.EffortHigh`. The system prompt tells the
model to report the problems of meaning that lint cannot see, each on one element of the model. It lists each
of the eleven review rules with its meaning, each lint rule with its description as a concern not to report,
the ten kinds of an element, the severities `info` and `warning`, and the concepts of emod with their meaning.
The one user turn holds the source with the number of each line, the JSON export of the model and the
diagnostics that the checks report for the source. The review reads the list of findings of the answer and
gives the tokens of the call. A model that fails gives its error, the tokens of the call and no findings.

**Acceptance Criteria:**
- [x] `internal/ai/review/testdata/billing.emod` is the worked example of the proposal, byte for byte.
- [x] One call of `review.Review` sends one request at `llm.EffortHigh`, with one message: a user turn.
- [x] For `billing.emod`, each line of the source is a line of the user turn after its number: the test reads
  the fixture and checks every line, so line 83 is the number 83 followed by
  `      command "ChargeSubscription" {`.
- [x] The user turn holds the JSON export of the source as `export.ExportJSON` writes it.
- [x] For a source that parses with a validator error and a lint finding, each diagnostic of `oracle.Check` for
  the source is a line of the user turn, as its `String()`. For a model whose screen names an image file that is
  not there, no line of the user turn names `screen/missing-image-asset`.
- [x] The system prompt lists each rule of `linter.Rules()` at the start of a line, with its description.
- [x] The system prompt lists each of the eleven review rule IDs at the start of a line (`(?m)^\W*<id>\b`),
  written out in the test as the story lists them, and holds neither `ai/dcb-boundary-mismatch` nor
  `ai/dcb-tag-without-concern`.
- [x] The system prompt names each of the ten kinds and the severities `info` and `warning`, and lists each of
  the concepts `model`, `context`, `mode`, `aggregate`, `invariants`, `slice`, `description`, `screen`,
  `shows`, `command`, `event`, `view`, `automation`, `translation`, `flow`, `spec`, `tags` and `decides_on` at
  the start of a line. The sentences of the instructions and the meanings are read at review and pinned by no
  test; a prompt that shows an example finding shows one that obeys its own rules.
- [x] The system prompt is the same for two different sources and holds neither of them.
- [x] An answer of an empty list of findings gives a report with an empty list of findings (not a missing one)
  and the tokens of the call: one `require.Equal` of the report.
- [x] A model that fails gives its error (`require.ErrorIs`), a report with the tokens of the call and no
  findings.

**Affected Files/Modules:**
- `internal/ai/review/review.go` — new: the package, `Report`, `Finding`, `findingsOutput` and `review.Review`
- `internal/ai/review/prompt.go` — new: the eleven review rules with their meanings, the ten kinds, the
  concepts, the system prompt and the user turn
- `internal/ai/review/review_test.go` — new: `TestReview` with the groups for the request and the failures
- `internal/ai/review/testdata/billing.emod` — new: the worked example of the proposal

**Patterns to Follow:**
- `internal/ai/generate/questions.go:123-138`
- `internal/ai/generate/questions.go:19-27`
- `internal/ai/generate/questions.go:140-153`
- `internal/ai/ask/ask.go:75-94`
- `internal/linter/descriptions.go:24-30`
- `internal/oracle/oracle.go:24-48`
- `internal/ai/ask/ask_test.go:237-282`
- `internal/ai/generate/questions_test.go:20-81`
- `internal/ai/generate/questions_test.go:373-383`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2301-2306`
- `tasks/learnings.md:2322-2327`

**Testable:** Yes — through `review.Review` with `llm.Fake` and `llm.Broken`.

**Certainty:** high — it repeats `generate.Questions`: one request with a system prompt built from unexported
lists, a fixed effort and one user turn, read back into a struct that carries the usage, also with the error.

**Blast radius:** low — nothing outside the package calls it, so no model leaves the machine through this
change.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** None

### Task 2: Find the declaration of an element by its kind, its name and its scope

**Behavior:** `Element.PositionIn(model)` gives the position of the name of the one declaration that the
element names, or false. It reads each declaration of the ten kinds: the contexts, the aggregates, the slices
of an aggregate and the slices directly under a context, the commands, the events of a slice and of its
translations, the views, the automations, the translations, the invariants of a context and of an aggregate,
and the specs. An empty scope picks among all the declarations of the kind and the name. A scope picks the
declaration that a block of that name declares itself, and only when no block of that name declares one, the
declaration that a block of that name holds through another block. Exactly one declaration gives its position;
none or two give false.

**Acceptance Criteria:**
- [x] In a model that declares an element of each of the ten kinds, each element with no scope gives the line
  and the column of its name, written in the test from the source. The model holds a slice of an aggregate and a
  slice directly under a context in mode `mixed` or `dcb`, an event of a slice and an event of a translation,
  and an invariant of a context and one of an aggregate, and each of them is found.
- [x] An element whose name the model declares only as another kind is not found: the kind `command` with the
  name of an event, and the kind `screen` with the name of a declared screen.
- [x] An element with an empty name is not found, also in a model whose parse keeps an unlabelled command block
  with an empty name.
- [x] A spec name that two slices share, with no scope, is not found; with the name of one slice as the scope,
  the spec of that slice is found; with the name of a slice that holds neither spec, nothing is found.
- [x] An invariant name that a context and one of its aggregates both declare, with no scope, is not found;
  with the aggregate as the scope, the invariant of the aggregate is found; with the context as the scope, the
  invariant of the context is found, because the context declares it itself.
- [x] A command name that two contexts declare is found in the context that the scope names.
- [x] A scope that names no block that holds the element finds nothing, also when the name alone is unique;
  a context with any scope finds nothing.

**Affected Files/Modules:**
- `internal/ai/review/element.go` — new: `Element`, `declaration`, the walk of the declarations and
  `PositionIn`
- `internal/ai/review/element_test.go` — new: `TestElement` with the group for the position

**Patterns to Follow:**
- `internal/ai/edit/changes.go:118-176`
- `internal/ai/edit/changes_test.go:381-453`
- `tasks/learnings.md:151-155`
- `tasks/learnings.md:606-610`
- `tasks/learnings.md:1800-1805`
- `tasks/learnings.md:1744-1749`

**Testable:** Yes — through `Element.PositionIn` on models parsed with `oracle.Parse`.

**Certainty:** medium — `edit.elements` (`internal/ai/edit/changes.go:118-176`) walks every kind in both slice
homes, translation events and both invariant homes with their context, aggregate and slice; no code resolves a
name with a scope that picks by the block that declares or holds it, or refuses a name that two declarations
share.

**Blast radius:** low — a pure function over the parsed model, with no caller outside the package.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** None

### Task 3: Give each finding of the answer at the declaration of its element

**Behavior:** `review.Review` reads each finding of the answer: its rule ID, message, element, severity,
confidence, direction and evidence. It finds the element with `PositionIn` on the parsed source and gives the
finding as a `diagnostic.Entry` with the file name of the review, the line and the column of the name of the
element, the message, the severity and the rule ID as the rule name, with the element, the confidence, the
direction and the evidence beside it. A finding whose element `PositionIn` does not find is dropped, and the
other findings stay. The findings come in the order of their position in the source; two findings at one
position keep the order of the answer.

**Acceptance Criteria:**
- [x] `oracle.Check` reports no diagnostic for `billing.emod`.
- [x] For `billing.emod` and an answer of the three findings of the worked example in the reverse order of the
  source (`ai/spec-history-gap` on the spec "charges the plan price", `ai/missing-event` on the command
  `ChargeSubscription`, `ai/unstated-invariant` on the slice "Pause Subscription"), with the messages, the
  confidences 0.81, 0.86 and 0.88, the directions and the evidences of the proposal, the report holds the three
  findings at line 47 column 11, line 83 column 15 and line 102 column 12, in that order, each with the file
  name `billing.emod`, its message, its severity, its rule ID as the rule name, its element, its confidence,
  its direction and its evidence, and the tokens of the call: one `require.Equal` of the report, with the
  values written in the test.
- [x] The `String()` of the finding on `ChargeSubscription` is
  `billing.emod:83: [ai/missing-event] command "ChargeSubscription" has only the success event "SubscriptionCharged", but a payment provider can decline a charge`.
- [x] A finding on the command `ChargeCustomer`, which `billing.emod` does not declare, is dropped, and the
  other findings of the answer stay.
- [x] A finding on a spec whose name two slices share, with no scope, is dropped; with the name of one slice
  as the scope, it is at the spec of that slice.
- [x] Two findings on one element keep the order of the answer.

**Affected Files/Modules:**
- `internal/ai/review/review.go` — `outputFinding`, the read of each finding and the order by position
- `internal/ai/review/review_test.go` — the group for the findings

**Patterns to Follow:**
- `internal/ai/generate/questions.go:53-75`
- `internal/ai/generate/questions.go:107-117`
- `internal/query/names.go:163-171`
- `internal/diagnostic/entry.go:24-38`
- `task:2`
- `tasks/learnings.md:161-165`
- `tasks/learnings.md:2126-2131`

**Testable:** Yes — through `review.Review` with `llm.Fake` answers.

**Certainty:** high — the read of the answer repeats `questionsOutput` of `internal/ai/generate/questions.go`,
the order repeats the sort by `Position.Compare` of `internal/query/names.go:163-171`, and the element comes
from Task 2.

**Blast radius:** low — nothing outside the package calls it.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** Task 1, Task 2

### Task 4: Drop a finding whose rule, kind, confidence or severity is outside the review

**Behavior:** Before it finds the element of a finding, `review.Review` checks its values: the rule ID is one of
the eleven review rule IDs, the kind is one of the ten kinds, the confidence is from 0.0 to 1.0, and the
severity is `info`, `warning` or `error`. A finding with another value is dropped, and the other findings stay.
A finding that the answer marks `error` has the severity `warning`. The check reads the same lists as the system
prompt.

**Acceptance Criteria:**
- [ ] A finding with the rule ID `ai/dcb-boundary-mismatch`, `ai/dcb-tag-without-concern`, the lint rule
  `state-obsession`, or an ID outside the list such as `ai/unknown-rule`, is dropped, and a valid finding of the
  same answer stays. No finding with an unknown rule ID comes back as `ai/other`.
- [ ] A finding with the kind `screen` on a screen that the model declares, or the kind `model`, is dropped,
  and the other findings stay.
- [ ] A finding with the confidence 1.01 or -0.01 is dropped; a finding with the confidence 0.0 and one with
  1.0 stay.
- [ ] A finding that the answer marks `error` has the severity `diagnostic.Warning`; `warning` gives
  `diagnostic.Warning` and `info` gives `diagnostic.Info`.
- [ ] A finding with the severity `critical`, or an empty severity, is dropped.
- [ ] An answer whose every finding is dropped gives an empty list of findings and the tokens of the call, with
  no error.

**Affected Files/Modules:**
- `internal/ai/review/review.go` — the check of the values of each finding and the cap of the severity
- `internal/ai/review/review_test.go` — the group for the values

**Patterns to Follow:**
- `internal/ai/generate/questions.go:77-105`
- `task:1`
- `task:3`

**Testable:** Yes — through `review.Review` with `llm.Fake` answers on `billing.emod`.

**Certainty:** high — the check of a value against an unexported list repeats the topic check of
`internal/ai/generate/questions.go:77-105`, here as a filter of one finding rather than a refusal of the answer.

**Blast radius:** low — nothing outside the package calls it.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing.

**Depends on:** Task 3

### Task 5: Send the finding schema with the request, and refuse an answer outside it

**Behavior:** The request of the review carries the finding schema: a JSON object with the one key `findings`,
a list of findings, each with the keys `rule_id`, `message`, `element`, `severity`, `confidence`, `direction`
and `evidence`, and an element with the keys `kind`, `name` and `scope`. Every object is closed and requires
each of its keys; the schema holds no enum, no length keyword and no numeric bound, so an adapter keeps an
answer with one finding outside the values of the review and the review drops that finding alone. Before it
reads a finding, the review checks the answer against the same schema with `internal/llm/schema`. An answer
that the schema refuses gives an error that says the answer is not a list of findings, the tokens of the call
and no findings. The system prompt tells the model to give an empty scope when the name alone picks the
element.

**Acceptance Criteria:**
- [ ] The request carries a `Schema` that `schema.Parse` accepts.
- [ ] The answer of the three findings of the worked example passes the schema.
- [ ] An answer with one finding of the rule ID `ai/dcb-boundary-mismatch`, the kind `screen`, the severity
  `critical` and the confidence 1.5 passes the schema.
- [ ] Each object of the schema (the answer, a finding, an element) allows no other property and requires each
  property that it lists.
- [ ] The schema holds no `enum`, no length keyword and no numeric bound.
- [ ] Each of these answers gives an error that says the answer is not a list of findings, a report with the
  tokens of the call and no findings: an answer that is not JSON, JSON followed by text, `{}`, a `findings`
  value that is not a list, a finding with no `evidence`, a finding with a key outside the form, an element with
  no `scope`, and a confidence that is not a number.

**Affected Files/Modules:**
- `internal/ai/review/prompt.go` — the finding schema, and the sentence on the empty scope
- `internal/ai/review/review.go` — the schema in the request and the check of the answer against it
- `internal/ai/review/review_test.go` — the groups for the schema and the form

**Patterns to Follow:**
- `internal/ai/generate/questions.go:155-173`
- `internal/ai/generate/questions_test.go:83-152`
- `internal/llm/schema/output.go:16-52`
- `internal/llm/anthropic/adapter.go:107-131`
- `internal/llm/openai/adapter.go:88-139`
- `tasks/learnings.md:1436-1441`

**Testable:** Yes — through `review.Review` with `llm.Fake`, and through `schema.Parse` of the `Schema` of the
request.

**Certainty:** medium — `questionsSchema` (`internal/ai/generate/questions.go:155-173`) and its tests are the
precedent; the variation is a schema that leaves the sets of values out on purpose and an answer that the
feature checks against its own schema, and no offline test shows that a provider accepts the schema.

**Blast radius:** low — nothing outside the package calls it.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes and `gofmt -l internal/ai/review` prints
nothing. Manual step for the user, with their credentials: a scratch program calls `review.Review` on the
worked example through the configured provider (`EMOD_AI_PROVIDER`, `EMOD_AI_MODEL`) and shows that the
provider accepts the schema and answers a list of findings.

**Depends on:** Task 3

### Task 6: Refuse a source that does not parse, with no model call

**Behavior:** Before any call, `review.Review` parses the source. For a source that does not parse it gives a
`*review.ParseError` with the parse diagnostics of `oracle.Parse`, and makes no model call. For a source that
parses but whose JSON export fails, it gives the error of the export and makes no model call. The package opens
and writes no file.

**Acceptance Criteria:**
- [ ] For a source with a syntax error whose recovered part also has a validator finding, so that `oracle.Run`
  reports more than `oracle.Parse`, `review.Review` gives a `*review.ParseError` (`errors.As`) whose diagnostics
  are those of `oracle.Parse`, a report with no findings and no tokens, and the model receives no request.
- [ ] The text of the `ParseError` is the `String()` of each parse diagnostic, one on each line.
- [ ] A source that parses with the spec payload `-007`, which `export.ExportJSON` refuses, gives an error that
  is not a `ParseError`, a report with no findings and no tokens, and the model receives no request.
- [ ] The non-test Go files of `internal/ai/review` import none of `os`, `io/fs` and `path/filepath`: a guard
  that parses each non-test `.go` file of the package folder, so a new file cannot escape it.

**Affected Files/Modules:**
- `internal/ai/review/review.go` — `ParseError`, and the parse and the export before the call
- `internal/ai/review/review_test.go` — the group for the refusals, and the guard

**Patterns to Follow:**
- `internal/cli/parse.go:33-45`
- `internal/query/trace.go:50-62`
- `internal/ai/ask/ask_test.go:251-264`
- `internal/linter/descriptions_test.go:81-95`
- `tasks/learnings.md:1520-1525`
- `tasks/learnings.md:1527-1532`
- `tasks/learnings.md:1499-1504`

**Testable:** Yes — through `review.Review` with `llm.Fake`, and a guard over the Go source of the package.

**Certainty:** high — the stop at `oracle.Parse` repeats `parseModelFile` (`internal/cli/parse.go:33-45`), an
error type that carries data repeats `query.AmbiguousNameError`, and the guard repeats the source walk of
`internal/linter/descriptions_test.go:81-95`.

**Blast radius:** low — nothing outside the package calls it.

**Verification:** `go test -tags unit ./internal/ai/review/...` passes, `gofmt -l internal/ai/review` prints
nothing, and `task test` passes.

**Depends on:** Task 1

## Summary

- Six tasks in one new package, `internal/ai/review`. Task 1 makes the call and gives the tokens; Task 2 finds
  a declaration on its own, so Task 3 can put each finding of the answer on its element; Task 4 filters the
  values that the schema leaves to the review; Task 5 sends the schema and refuses an answer outside its form;
  Task 6 refuses a source before any call. Tasks 1 and 2 have no dependency on each other.
- Criteria of the story: the first (the source and file name in, the findings in order and the tokens out, no
  file) in Tasks 1, 3 and 6; the second (what the call holds) in Tasks 1 and 5; the third (the fields, the rule
  IDs, the kinds, the drops) in Tasks 3 and 4; the fourth (the position from the parsed model, the drop of an
  undeclared or ambiguous element) in Tasks 2 and 3; the fifth (the severity) in Task 4; the sixth (the
  diagnostic entry and its text) in Task 3; the seventh (no parse, a failed call, an answer that is not a list
  of findings) in Tasks 6, 1 and 5. None is deferred.
- One manual step stays for the user: a live call that shows that the configured provider accepts the schema.
