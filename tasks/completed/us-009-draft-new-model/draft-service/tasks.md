# AIService runs the generator of a new model from a description for the desktop page

## Contents
1. Task 1: Answer the questions that a description leaves open with `AIService.GenerateQuestions`
2. Task 2: Answer the draft of a description and its answers with `AIService.GenerateDraft`
3. Task 3: Report each attempt of a draft to the page as an attempt report
4. Task 4: Answer a converged draft arranged and in the layout of `emod fmt`
5. Task 5: Answer the diagram of a draft as SVG

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-009: Draft a new model from a description** (goal G1). The design
is in `docs/proposals/ai/03-desktop-ai-panel.md`: the rows of `GenerateQuestions` and `GenerateDraft` in "The
Go side", and "New model from description". The desktop row of "Surfaces" in
`docs/proposals/ai/04-model-from-conversation.md` says that the desktop app uses the same
`internal/ai/generate` code, and "Step 3: the check and the repair loop" of that proposal says how a converged
draft is written.

This change gives the Go process of the desktop app the two model calls of a new model from a description.
`AIService.GenerateQuestions` answers the questions that a description leaves open, each with its number,
its topic and its choices with their letters. `AIService.GenerateDraft` answers the draft that the
description and the answers give: its source, whether it passed the check, its assumptions, its rules, the
diagnostics that remain, its diagram, and the tokens of its calls. Both are Wails bindings that the page can
cancel, and both read the API key in the Go process only.

The criteria of the story that this change underpins, on the Go side of the binding:

- After the user types the description, the panel shows the questions of the AI (criterion 2): this change
  answers the questions, numbered, with the letters of their choices, as data that a form can show.
- After the answers, the panel shows the draft as a diagram, with its assumptions beside it, and the draft
  passes the check (criterion 3): this change answers the draft, the result of its check, its assumptions and
  the SVG of its diagram.

How this change reads the story, where the story and the proposals do not settle it:

- **The request of the questions** has the one key `description`. The answer has the keys `questions` and
  `usage`; each question has `number`, `topic`, `text` and `choices`, and each choice has `letter` and
  `text`. `questions` is an empty list when the model asks no question, and `choices` is an empty list for a
  question with no choice; neither is null.
- **The request of a draft** has the keys `description`, `questions` (the questions as `GenerateQuestions`
  answered them), `answers` and `call_number`. Each answer has `number`, `letter` and `text`, as
  `generate.Answer` has. The answer of a draft has the keys `source`, `svg`, `converged`, `attempts`,
  `assumptions`, `rules`, `diagnostics` and `usage`; each rule has `slice` and `text`, and each diagnostic is a
  `diagnostic.Record`. The lists are empty, never null.
- **Effort and attempts.** The questions go at the effort that `generate.Questions` fixes (medium). The draft
  goes at the effort and with the number of attempts that the generator gives to a request that leaves them
  unset (high, 4 attempts), as proposal 04 says. The effort of the settings dialog, which Edit and Ask use, does
  not apply to these two calls.
- **Deadlines.** A call of the questions stops after 5 minutes, as Ask does. A draft stops after 10 minutes, as
  Edit does. Each stops when the page cancels it.
- **Refusals before any model call** answer the error envelope with no `usage`, as for Edit: a request with an
  unknown key or that is not JSON, a blank description, a configuration that is not set, and a provider that
  needs an API key and has none. An answer that does not fit the questions gets the error of the generator, and
  the model gets no call.
- **A failure after a model call** answers its error with the tokens of every call, as a failed Edit does. The
  private type `failedEdit` becomes `failedCall`, because Edit, the questions and the draft now all answer it.
- **A converged draft** is answered arranged by `arrange.Model` and written by `formatter.Format`, so that the
  model that the page opens passes `emod validate`, `emod fmt --check` and `emod slices arrange --check`, as
  proposal 04 says of the file that the CLI writes. The comments of its assumptions and rules stay.
- **A draft that did not converge** is answered as the model wrote it, with `converged` false and the
  diagnostics of its last attempt. The desktop never writes the comment `# DRAFT DID NOT PASS THE CHECK`: the
  page offers no Accept for such a draft.
- **The diagram** is the SVG of the lane diagram that `emod diagram` writes by default, made by
  `diagram.ExportSVG` from the source that the answer holds. A source that does not parse, and an answer with
  no source, give an empty `svg`.

## Boundaries

**Out of scope:**
- No page calls `GenerateQuestions` or `GenerateDraft`, and no menu item starts them. The generated bindings
  expose both, and nothing in the page uses them.
- `internal/ai/generate` does not change: not its prompts, not its types, not its check of the answers.
- The CLI command `emod ai generate`, a second round of questions, a record of the conversation beside the
  draft, and drafts in DCB mode.
- The comment `# DRAFT DID NOT PASS THE CHECK`, and a written file of any kind: neither method writes to disk.
- The edit flow keeps its behaviour: `AIService.Edit` answers and reports as before, with the one change that
  its failure type has the name `failedCall`.

**Deferred:** the generation mode of the AI panel that shows the questions as a form and the draft as a
diagram, and the open of an accepted draft as a new model with no file.

## Codebase Context

- `internal/ai/generate/questions.go` — `generate.Questions(ctx, model, description)` answers a
  `Questionnaire{Questions, Usage}`; each `Question{Number, Topic, Text, Choices}` has `Choice{Letter, Text}`.
  It answers the usage of the call also with its error.
- `internal/ai/generate/draft.go` — `generate.DraftModel(ctx, model, DraftRequest, ...Option)` answers a
  `Draft{Source, Converged, Attempts, Assumptions, Rules, Diagnostics, Usage}`; `DraftRequest{Description,
  Questions, Answers, Effort, MaxAttempts}`; `Answer{Number, Letter, Text}`; `Rule{Slice, Text}`;
  `WithProgress` reports each `Attempt{Number, MaxAttempts, Diagnostics}`. It refuses answers that do not fit
  the questions before any call. It leaves the format, the arrange step and the comment of a draft that did not
  converge to the surface (`tasks/us-003-draft-with-assumptions/decisions.md`, entry 1).
- `internal/desktop/ai_service.go` — `AIService.Edit` (lines 184-236) is the precedent of a bound call with a
  repair loop, progress, a deadline and a failure with tokens; `AIService.Ask` (238-275) of a bound call with
  one model call; `configForCall` (401-419) resolves the configuration of a call; `editRequestIn` (329-350)
  decodes with `DisallowUnknownFields`; `reportAttempt` (387-399) writes an `attemptReport` (632-637) to the
  `AIProgressListener`; the tagged wire types are at 555-643, `failedEdit` at 609-612. `NewAIService` wraps
  `connect` so that no answer holds the API key (`tasks/learnings.md:1913-1919`).
- `internal/desktop/ai_service_test.go` — the group `edit` (920-1327) and the group `ask` (1328-1571) of
  `TestAIService`, with the deadline and cancel leaves in `synctest` at 1254-1299 and 1497-1539;
  `connection` and `heardProgress` (58-100); the helpers `editOf`, `askOf` and `configFileInHome` (2325-2486).
- `internal/desktop/cancellable_calls_test.go:16-34` — `TestCancellableCalls` names the methods that take
  `context.Context` first, and requires the page to call each only through `cancelOnAbort`.
- `internal/desktop/binding_names_test.go:326-336` — the row of `TestServiceWireKeys` that reads the keys of
  `failedEdit`.
- `internal/mcp/server.go:432-445` and `internal/cli/slices_arrange.go:33-46` — parse, `arrange.Model`, then
  `formatter.Format`. `internal/formatter/formatter.go:15-60` writes the comments of the model and of each slice.
- `internal/diagram/svg.go:13-14` — `diagram.ExportSVG(model, style, opts...)`, which `emod diagram` calls
  through `diagram.Export` (`internal/cli/diagram.go:87`); the style is ignored.
- `internal/llm/repair/repair.go:61-110` — the loop converges only when the check of an attempt reports no
  diagnostic of any severity; an answer with no source fails with its own diagnostic.
- `internal/ai/generate/draft_test.go:28-145` — a draft that passes the check, with assumption comments above
  `model`.

## Tasks

### Task 1: Answer the questions that a description leaves open with `AIService.GenerateQuestions`

**Behavior:** `AIService.GenerateQuestions(ctx, request)` reads the description from the request, resolves the
configuration of the call, connects through the connection that hides the API key, and answers the questions
of `generate.Questions` with their numbers, topics, texts and lettered choices, and the tokens of the call.
It refuses a bad request, a blank description and a configuration that cannot call before any model call. A
failure after the call answers its error with its tokens; Edit answers the same failure type, which now has
the name `failedCall`. The call stops at its deadline and when the page cancels it.

**Acceptance Criteria:**
- [x] A description gets the questions of the model, each with its number, topic, text and choices with their
  letters A to D, in order, and the input and output tokens of the call.
- [x] The user turn that the model gets holds the description, and no model source.
- [x] A model that asks no question gives an empty list of questions, and a question with no choice an empty
  list of choices; neither is null.
- [x] A request with an unknown key, a request that is not JSON, and a blank description answer the error
  envelope and connect to no model.
- [x] With no configuration, and with a provider that needs an API key and has none, the answer is the error
  envelope of the configuration, and no model is connected.
- [x] A model call that fails, and an answer of the model that does not fit the form of the questions, answer
  the error with the tokens of the call.
- [x] A provider error that holds the API key answers it as `[API key]`.
- [x] A call that has not ended after 5 minutes answers that the provider did not answer in 5 minutes, and a
  call whose context is cancelled stops; both leaves run in `testing/synctest` with `llm.NewUnresponsive()`.
- [x] A failed Edit still answers its error and its tokens, under the type name `failedCall`, and the row of
  `TestServiceWireKeys` for the answer of a call reads `failedCall`.
- [x] `TestCancellableCalls` names `GenerateQuestions` among the methods that take `context.Context` first.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `GenerateQuestions`, its request and answer types, the deadline, the
  rename of `failedEdit` to `failedCall`
- `internal/desktop/ai_service_test.go` — a group `questions` in `TestAIService`
- `internal/desktop/cancellable_calls_test.go` — the methods leaf names `GenerateQuestions`
- `internal/desktop/binding_names_test.go` — the row of the answer of a call reads `failedCall`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:238-275`
- `internal/desktop/ai_service.go:352-367`
- `internal/desktop/ai_service.go:401-419`
- `internal/desktop/ai_service.go:609-630`
- `internal/desktop/ai_service_test.go:1328-1571`
- `internal/desktop/cancellable_calls_test.go:16-34`
- `internal/desktop/binding_names_test.go:326-336`
- `internal/ai/generate/questions.go:123-138`
- `tasks/learnings.md:1900-1919`
- `tasks/learnings.md:1955-1961`
- `tasks/learnings.md:1858-1864`

**Testable:** Yes — through the exported method with `llm.Fake`, `llm.NewUnresponsive()` and the
`connection` fake of the test file, with HOME set on the outer test.

**Certainty:** high — `AIService.Ask` (`ai_service.go:238-275`) makes one model call with this
configuration, deadline, cancel and refusal path, and `generate.Questions` answers the data that the wire
types carry.

**Blast radius:** high — the method reads the API key and sends the description to the provider.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`

**Depends on:** None

### Task 2: Answer the draft of a description and its answers with `AIService.GenerateDraft`

**Behavior:** `AIService.GenerateDraft(ctx, request)` reads the description, the questions, the answers and
the call number from the request, and answers the draft of `generate.DraftModel`: its source, whether it
converged, the number of attempts, its assumptions, its rules with their slices, the diagnostics of its last
attempt as records, and the tokens of every call. The draft goes at the effort and the number of attempts that
the generator gives to a request that leaves them unset. A bad request and a blank description are refused
before any model call; answers that do not fit the questions get the error of the generator with no model
call. A failure after a call answers its error with the tokens of every call. The call stops at its deadline
and when the page cancels it.

**Acceptance Criteria:**
- [x] A description with its questions and answers gets the draft of the model: its source, `converged` true,
  the number of attempts, its assumptions in order, its rules with the name of each slice, an empty list of
  diagnostics, and the tokens of every call.
- [x] The user turn that the model gets holds the description, each answered question with its answer (a
  letter as its choice, or the free text), and each open question as a gap.
- [x] A request with no questions and no answers gets a draft.
- [x] A draft that does not converge within its attempts answers `converged` false, the diagnostics of its last
  attempt as records with their rule names, and its source as the model wrote it.
- [x] An answer that names no question, two answers to one question, a letter that is not a choice of its
  question, and an answer with both a letter and a text get the error of the generator, and the model gets no
  call.
- [x] A request with an unknown key, a request that is not JSON, a blank description, no configuration, and a
  provider with no API key answer the error envelope and connect to no model.
- [x] A model call that fails after a first attempt answers its error and the tokens of both calls.
- [x] The draft goes at the high effort, whatever effort the settings name.
- [x] A call that has not ended after 10 minutes answers that the provider did not answer in 10 minutes, and a
  call whose context is cancelled stops; both leaves run in `testing/synctest`.
- [x] Each list of the answer is empty, never null, when the draft has no item of it.
- [x] `TestCancellableCalls` names `GenerateDraft` among the methods that take `context.Context` first.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `GenerateDraft`, its request, answer and rule types, the deadline
- `internal/desktop/ai_service_test.go` — a group `draft` in `TestAIService`
- `internal/desktop/cancellable_calls_test.go` — the methods leaf names `GenerateDraft`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:184-236`
- `internal/desktop/ai_service.go:329-350`
- `internal/desktop/ai_service.go:555-612`
- `internal/desktop/ai_service_test.go:920-1327`
- `internal/ai/generate/draft.go:125-165`
- `internal/ai/generate/draft_test.go:28-145`
- `task:1`
- `tasks/learnings.md:2046-2059`
- `tasks/learnings.md:2408-2413`

**Testable:** Yes — through the exported method with `llm.Fake` answers in fenced blocks and the `connection`
fake; the deadline and cancel leaves in `testing/synctest`.

**Certainty:** high — `AIService.Edit` (`ai_service.go:184-236`) runs a repair loop with this configuration,
deadline, cancel and failure with tokens, and `editRequestIn` (329-350) decodes a request with a nested
object the same way.

**Blast radius:** high — the method reads the API key and sends the description and the answers to the
provider.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`

**Depends on:** Task 1

### Task 3: Report each attempt of a draft to the page as an attempt report

**Behavior:** As each attempt of a draft ends, `GenerateDraft` writes an attempt report to the
`AIProgressListener`, with the call number of the request, the number of the attempt, the highest number of
attempts, and the diagnostics of that attempt under `added`, as Edit reports the findings that its attempt
adds. The shell emits each report to the page as `ai:progress`, as it does for Edit. `reportAttempt` takes
the parts of a report rather than an `edit.Attempt`, so Edit and the draft write the same report.

**Acceptance Criteria:**
- [x] A draft that converges on its second attempt reports two attempts with the call number of its request:
  the first with the diagnostics of the first attempt, the second with none.
- [x] Each report has the keys `call_number`, `attempt`, `max_attempts` and `added`, and `added` is an empty list
  for an attempt that passes the check.
- [x] A service with no listener drafts and reports nothing, with no panic.
- [x] A call that fails before its first attempt ends reports nothing.
- [x] The reports of Edit keep their keys and their values: its leaves pass unchanged.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `reportAttempt` takes the parts of a report; `GenerateDraft` reports
  through `generate.WithProgress`
- `internal/desktop/ai_service_test.go` — leaves in the group `draft`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:387-399`
- `internal/desktop/ai_service.go:203-211`
- `internal/desktop/ai_service_test.go:58-100`
- `internal/ai/generate/draft.go:113-124`
- `task:2`

**Testable:** Yes — the `heardProgress` listener of the test file records each report.

**Certainty:** high — `reportAttempt` (`ai_service.go:387-399`) writes the report of Edit, and
`generate.WithProgress` gives the same three parts.

**Blast radius:** low — a report reaches only the page, and holds no source and no key.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`

**Depends on:** Task 2

### Task 4: Answer a converged draft arranged and in the layout of `emod fmt`

**Behavior:** For a draft that converged, `GenerateDraft` parses the source, arranges its slices with
`arrange.Model`, and answers the text that `formatter.Format` writes. The comments of the assumptions above
`model` and of the rules above each slice stay in the text. A draft that did not converge, and an answer with
no source, are answered as the model wrote them.

**Acceptance Criteria:**
- [x] The source of a converged draft whose view slices come before the slices they read from is answered with
  those views moved after them, in the layout of `emod fmt`.
- [x] The source of a converged draft passes the full check with no diagnostic, gives the same text when
  `formatter.Format` writes its parse again, and `arrange.Model` moves no slice of its parse.
- [x] The source of a converged draft keeps each assumption comment and each rule comment, and the answer
  names the same assumptions and rules as the source holds.
- [x] A draft that did not converge, and a draft whose last answer holds no source, are answered with the
  source as the model wrote it.
- [x] No answer holds the comment `# DRAFT DID NOT PASS THE CHECK`.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — the arranged and formatted source of a converged draft
- `internal/desktop/ai_service_test.go` — leaves in the group `draft`

**Patterns to Follow:**
- `internal/mcp/server.go:432-445`
- `internal/cli/slices_arrange.go:33-46`
- `internal/formatter/formatter.go:15-60`
- `internal/arrange/arrange.go:48-70`
- `task:2`
- `tasks/learnings.md:1544-1557`
- `tasks/learnings.md:2046-2052`

**Testable:** Yes — through `GenerateDraft` with `llm.Fake` answers whose sources the test writes, read back
with the exported `oracle`, `formatter` and `arrange` functions.

**Certainty:** medium — the MCP tool `emod_slices_arrange` (`internal/mcp/server.go:432-445`) arranges and
formats a parsed source; no AI call has arranged its own answer before, and the source must keep the comments
that the answer of the draft names.

**Blast radius:** low — the text goes back to the page only; nothing is written to disk.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`

**Depends on:** Task 2

### Task 5: Answer the diagram of a draft as SVG

**Behavior:** The answer of a draft holds, under `svg`, the SVG of the lane diagram that `emod diagram` writes
for the source that the answer holds. A draft that did not converge but parses gets its diagram too, so the
page can show what the model wrote. A source that does not parse, and an answer with no source, give an empty
`svg`.

**Acceptance Criteria:**
- [x] The `svg` of a converged draft is one SVG document that names each command, each view and each event of the
  draft. The lane diagram of `emod diagram` names no slice.
- [x] The `svg` of a converged draft whose views moved in the arrange step draws the arranged source: the moved
  view is drawn right of the event that it subscribes to.
- [x] A draft that did not converge and that parses gets its `svg`.
- [x] A draft whose source does not parse, and a draft whose last answer holds no source, answer an empty `svg`.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — the SVG of the answered source
- `internal/desktop/ai_service_test.go` — leaves in the group `draft`

**Patterns to Follow:**
- `internal/diagram/svg.go:13-30`
- `internal/cli/diagram.go:40-95`
- `internal/diagram/svg_test.go`
- `task:4`
- `tasks/learnings.md:101-105`
- `tasks/learnings.md:328-332`

**Testable:** Yes — through `GenerateDraft`; the leaves read the names in the SVG and their order, and never
compare against a second call of `diagram.ExportSVG`.

**Certainty:** medium — `emod diagram` calls `diagram.ExportSVG` through `diagram.Export`
(`internal/cli/diagram.go:87`); no service answer has carried an SVG before, and the draft can fail to parse.

**Blast radius:** low — the SVG goes to the page, which shows it as an image.

**Verification:** `go test -tags unit ./internal/desktop/...` after `task build:wasm`; `task test`

**Depends on:** Task 4

## Summary

- Five tasks. Task 1 makes the first bound call and the shared failure type; Task 2 builds the draft on it;
  Task 3 adds the progress of the draft; Task 4 writes a converged draft as `emod fmt` and `emod slices
  arrange` would; Task 5 draws the source that Task 4 writes, so it comes last.
- This change underpins criteria 2 and 3 of US-009 on the Go side of the binding: the questions as data,
  and a draft that passes the check with its assumptions and its diagram. The generation mode of the panel
  that shows them, criteria 1 and 4, and the page side of criteria 2 and 3 are outside this change.
