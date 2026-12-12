# The generator drafts a model that passes the check, with its assumptions

## Contents
1. Task 1: Draft a model from a description through the repair loop
2. Task 2: Give the error and the tokens of the calls before it when a draft call fails or the caller cancels it
3. Task 3: Report each attempt of the draft to the caller while the loop runs
4. Task 4: Send each question with its answer, and each open question as a gap to state as an assumption
5. Task 5: Hold the grammar of emod in the system prompt of the draft
6. Task 6: State the house rules of the draft in the system prompt
7. Task 7: Read the assumptions and the rules from the comments of the draft

## Story Reference

`user-stories/model-from-conversation.md` → **US-003: Draft a model that passes the check, with its
assumptions** (goals G1, G3, G4, G5 and G7 of `docs/proposals/ai/04-model-from-conversation.md`: a valid,
idiomatic `.emod` draft from a description; each assumption stated as a comment at the top of the file; a
draft with the questions skipped; no finding of any severity; an honest result when the loop does not
converge). The design is in that proposal, sections "Step 2: the draft", "What the prompt holds", "Step 3: the
check and the repair loop", "Interface" and "Implementation Plan" (Phase 1). The Open Questions of the stories
file hold assumptions that this change follows.

This change adds the draft call to the package `internal/ai/generate`, beside `generate.Questions`. The
function `generate.DraftModel` takes a description, the questions that `generate.Questions` gave and the
answers of the group as data, and runs the repair loop of `internal/llm/repair` until the draft passes the
full check or the limit of attempts is reached. It gives the source of the last draft, whether it converged,
the number of attempts, the assumptions and the rules that the comments of the draft state, the diagnostics
that stay, and the tokens of every call. A caller can watch each attempt with `generate.WithProgress`.

The criteria of the story that this change satisfies, all eight:

- The generator asks for the draft in one call at effort `high`, or at the effort that the caller sets. The
  call sends the description, each question with its answer, and each question with no answer as a gap to
  state as an assumption. The caller can also skip the questions. The call then tells the model to state each
  gap of the description as an assumption.
- The prompt of the draft holds the grammar of emod: the CUE schema that `emod schema` prints, and a summary
  of `docs/dsl-reference.md` with the four slice patterns, `screen` and `shows`, `flow`, `fields`,
  `source = external(...)`, `type` and `description`. It holds each lint rule in the words of the linter, so a
  new lint rule reaches the prompt with no edit of the prompt. It holds the example
  `examples/all_patterns.emod`, which passes the check.
- The prompt holds the house rules of the draft: a comment `# Assumption <n>: <text>` above `model` for each
  assumption, a comment `# Rule: <text>` above the slice that a rule from the answers constrains, a
  `description` of one sentence on each slice, the aggregate style, and no `spec` and no `invariants` block.
  It also asks for a trigger with the view that it reads when a person starts a step, an event for each
  failure that the business records, and a translation for each external system.
- The repair loop runs the full check on each attempt: the parser, the validator and the linter. A draft
  passes only with no finding of any severity, info included. Each attempt that does not pass sends its
  findings back with their rule names, up to the limit of attempts: 4, or the limit that the caller sets.
- While the loop runs, the generator reports each attempt to the caller: its number, the limit and its
  findings.
- For a draft that passes, the generator gives the draft text, that it passed, the number of attempts, the
  assumptions in the order of their `# Assumption` comments, and the rules, each with its text and the name of
  the slice below its `# Rule:` comment. For the draft of the worked example of the proposal, it gives the two
  assumptions, and one rule on the slice "Classify Email".
- When the loop reaches the limit with findings, the generator gives the last draft, that it did not pass,
  the number of attempts and the findings that stay. It never reports that the draft passed.
- The generator gives the tokens of the draft: the sum of each attempt. When a call fails, or the caller
  cancels the run, the generator gives the error, the tokens of the attempts before it, and no draft.

How this change reads the criteria, where the story does not settle them:

- **Skipping the questions is a request with no questions.** A request with no questions and no answers
  tells the model to state each gap of the description as an assumption. An empty questionnaire, which
  `generate.Questions` gives for a description with no gap, gives the same user turn. No flag tells the two
  apart, because the call sends the same thing for both.
- **An answer that does not fit the questions is refused before any call.** The answers arrive as data, so
  the generator checks them against the questions: an answer to a number that no question has, a letter that
  its question has no choice for, a second answer to one question, and an answer with both a letter and a
  text or with neither give an error that names the question, with no call and no tokens. A wrong answer
  costs no tokens.
- **The effort and the limit.** A request that leaves the effort unset drafts at `llm.EffortHigh`; one that
  leaves the limit at 0 allows 4 attempts. A limit below 0 is refused before any call, as `repair.Generate`
  refuses it.
- **The prompt of the draft does not use `grounding.Text()`.** That text holds every example of
  `examples.All()`: `dcb_model` teaches mode `dcb`, which the draft must not use without a `consistency`
  answer, and `specs_hotel` teaches specs, which the draft must not hold. The system prompt of the draft reads
  `cue.Schema`, `linter.Rules()` and the one example `all_patterns` itself, and `internal/ai/grounding` does
  not change.
- **The summary of the reference is a file.** `internal/ai/generate/prompt/dsl-summary.md`, embedded with
  `go:embed`, as `internal/ai/dcb/brief.md` is. The house rules are Go text in `prompt.go`, because they write
  the two comment forms from the same constants that the reader of the comments uses.
- **The example has specs.** `examples/all_patterns.emod` holds specs, rejections in its flows and
  `invariants` blocks. The house rules win over the example: they tell the model that the draft holds no
  `spec` and no `invariants` block, and so no `command -> rejected:` line in a flow, even though the example
  does. This is an assumption of the stories file.
- **The trigger of the story is a `shows` block.** The language has no `trigger` keyword today. A person
  starts a step at a screen: a top-level `screen` and a `shows` block in the slice, with `reads` naming the
  view that the person reads and `command` naming the command (`docs/dsl-reference.md` section 6, Command
  Pattern).
- **"Passed" is converged, and "findings" are diagnostics.** The draft says `Converged`, as
  `repair.Outcome` and `edit.Proposal` do and as the `--json` key of the proposal does, and `Diagnostics`, as
  the repair loop does.
- **The assumptions and the rules come from the last answer, whether or not it converged.** A surface that
  shows a draft that did not pass can still show its assumptions. A source that does not parse gives the
  comments that the parser still attaches, and an answer with no source gives none.
- **One comment line for each assumption and each rule.** The house rules ask for one line each, and the
  reader reads one line. The reader allows spaces and tabs around `#`, the word, the number and the colon,
  and trims the text.
- **The diagnostics name the file `generated.emod`.** The repair loop checks each draft under that name, and
  the draft has no file yet. A surface that writes the draft relabels them.

## Boundaries

**Out of scope:**
- A surface: no CLI command, no desktop service, no MCP prompt, and no change to `site/content/docs/ai.md`.
  Nothing outside the package calls `generate.DraftModel`.
- Reading answers from lines of text such as `2B` or `2: <text>`. The answers arrive as data.
- `formatter.Format` and `arrange.Model` on the draft: the source of the draft is the source of the last
  answer as the language model wrote it.
- The comment `# DRAFT DID NOT PASS THE CHECK: <n> diagnostics`, and the header comment "Draft by
  `emod ai generate`": a surface writes them.
- A check that the draft holds an assumption for each open question, a rule for each rule of the answers, no
  `spec` and no `invariants` block. The house rules ask for them, and the full check is the only check.
- An assumption comment anywhere but above `model`, a rule comment anywhere but directly above a slice, and an
  assumption or a rule that runs over two comment lines: the reader reads none of them.
- Mode `dcb`, the DCB brief and the DCB example: every draft is in the aggregate style, also when a
  `consistency` question has an answer.
- A second round of questions, and a free chat.
- A check of the description itself: an empty description goes to the model as it is.
- `internal/ai/grounding`, `internal/ai/edit`, `internal/ai/dcb`, `internal/llm/repair`, the provider adapters,
  `examples/` and `docs/` do not change. `questions.go` and `questions_test.go` do not change.

**Deferred:**
- A draft in DCB, with tags and `decides_on`, when an answer confirms a rule across two or more entities.
- Answers from lines of text, for a prompt and a file of answers.
- The draft on a surface: a command that writes it to a file, and a panel that shows it as a diagram with its
  assumptions beside it.

## Codebase Context

- **The package.** `internal/ai/generate/questions.go` holds `generate.Questions`, `Questionnaire`,
  `Question{Number, Topic, Text, Choices}` and `Choice{Letter, Text}` (lines 36-51). It already declares the
  private names `systemPrompt`, `questionsPrompt`, `topics`, `topicNames`, `maxQuestions`, `maxChoices` and
  `questionsOutput`, so the draft takes other names (the planned design names `draftPrompt` and `draftTurn`).
  `questions_test.go` (package `generate_test`, build tag `unit`) declares the helpers `description` (the
  description of the worked example), `answer(text, input, output)` for an `llm.Response`, `requestOf`,
  `schemaOf` and `nodesOf`; `draft_test.go` uses them and declares none of these names again.
- **The repair loop.** `internal/llm/repair/repair.go:60-102`: `repair.Generate(ctx, model, request,
  maxAttempts, opts...)` checks each answer with `oracle.Check` (parser, validator and linter) under the file
  name `generated.emod`; any diagnostic of any severity fails the attempt; the feedback (line 135) lists each
  `diagnostic.Entry.String()`, which carries the rule name in brackets. An answer with no source fails with its
  own diagnostic "the answer holds no emod source" (line 104). `Outcome.Source` is the text of the first fenced
  block, or the whole answer when it has none. On an error the outcome holds the usage of every call, the
  failed one included. A `maxAttempts` below 1 is an error before any call. `repair.WithProgress` reports a
  `repair.Attempt{Number, MaxAttempts, Diagnostics, Usage}` after each check.
- **The precedent of a feature on the repair loop.** `internal/ai/edit/edit.go`: the limit constant (line 19),
  `Attempt`, `Option`, `options` and `WithProgress` (lines 45-61), `Propose` (lines 63-98), which maps
  `repair.Attempt` to its own `Attempt` and returns `Proposal{Usage}` with the error, and `userTurn` (lines
  108-119). Its tests: the proposal group (`internal/ai/edit/edit_test.go:268-393`, the answer with no source
  at 359-378), the effort (554-565), the progress (677-728) and the failure (730-741).
- **The precedent of a prompt file.** `internal/ai/dcb/prompt.go:13-14` embeds `brief.md`; its tests
  (`internal/ai/dcb/prompt_test.go:90-166`) read the file from disk (`readBrief`, line 356), require the whole
  file in the prompt, require each fenced `emod` block to pass `oracle.Check` and to equal what `emod fmt`
  prints for it, and require each rule name that the text names to be a rule of the check.
- **The grammar sources.** `internal/cue/embed.go:7-8` (`cue.Schema`, what `emod schema` prints),
  `internal/linter/descriptions.go:9-30` (`linter.Rules()` in name order, `Rule{Name, Description}`, the
  orphan rules of the validator included), `examples/example.go:16-40` (`examples.All()`, each `Example` with
  `Name`, `Description` and `Source`; `all_patterns` is one of three). `internal/ai/grounding/grounding.go:12-32`
  formats the schema, the rule list and the examples for the edit; its tests are
  `internal/ai/grounding/grounding_test.go:16-45`. The guard that each example passes the check is in
  `internal/cli/validate_test.go`.
- **Comments in the parsed model.** The parser attaches to each construct the comments that lead up to it
  (`internal/parser/parser.go:80-89`), with the `#` in `ast.Comment.Text`: the comments above `model`,
  including those above `emod = 1`, are `ast.Model.Comments`, and a comment between two slices is the
  `Comments` of the slice below it. `ast.Model.AllSlices()` (`internal/ast/ast.go:62-71`) gives every slice in
  source order, both those of an aggregate and those that a context in mode `dcb` declares directly. No code
  reads the text of a comment for its meaning yet; `internal/ai/ask/ask.go:24-32` and `121-123` are the
  precedent of a form that a prompt asks for, written and read from the same constants.
- **The worked example.** The draft of the proposal (`docs/proposals/ai/04-model-from-conversation.md`, lines
  239-353) passes `emod validate` with no diagnostic. With the line `reads = ComplaintsToEscalateView` of the
  automation `CaseOpener` removed, the check reports exactly two diagnostics, `view/never-read` on
  `ComplaintsToEscalateView` and `automation/missing-todo-list` on `CaseOpener`: the first attempt of the
  proposal. With one spec on the slice "Classify Email" (given `EmailReceived`, when `ClassifyEmail`, then
  `EmailClassified`), the check reports only two diagnostics of severity info, `spec/no-rejection-path` and
  `spec/command-without-spec`. Its header line "Draft by `emod ai generate`" holds backticks, which a Go raw
  string cannot hold; the fixture keeps a header comment without them.
- **Test doubles** (build tag `unit`): `llm.NewFake(responses...)` records each request and, once its answers
  run out, fails with the error and the usage of `WithError` and `WithUsage`; `llm.NewBroken()` fails every
  call; `llm.NewUnresponsive()` waits for the context to end.
- **Learnings that apply.** Tests that pin the wording of a prompt are raised as change detectors
  (`tasks/learnings.md:1415-1420`); a leaf that a prompt lists each item checks it at the start of a line
  (`tasks/learnings.md:2301-2306`); a leaf that a prompt leaves out a sentence compares the lines of the two user
  turns (`tasks/learnings.md:2119-2124`); a form that a prompt asks for is read back with spaces allowed
  (`tasks/learnings.md:2259-2264`); an example in a prompt text shows what the text teaches
  (`tasks/learnings.md:2322-2327`); a rule description is prompt text (`tasks/learnings.md:2308-2313`); read
  the diagnostics of a repair outcome from the outcome, not from a second check
  (`tasks/learnings.md:2057-2062`), and the source with `Outcome.Source` (`tasks/learnings.md:2064-2069`); a
  slice has two homes (`tasks/learnings.md:151-154`); `testing/synctest` pins a cancel
  (`tasks/learnings.md:1917-1922`); `clerk finish` refuses an unplanned private type
  (`tasks/learnings.md:2071-2076`); `task test` runs no `gofmt` (`tasks/learnings.md:1534-1539`); a criterion
  that needs the user's cloud credentials is a manual step (`tasks/learnings.md:1436-1441`).
- **The planned design** is `tasks/us-003-draft-with-assumptions/generator-draft/design.yaml`: `DraftRequest`,
  `Answer`, `Draft`, `Rule`, `Attempt`, `Option`, the private `options`, `generate.DraftModel`,
  `generate.WithProgress`, and the private `draftPrompt` and `draftTurn`.

## Tasks

### Task 1: Draft a model from a description through the repair loop

**Behavior:** `generate.DraftModel` sends a system prompt that asks for the whole emod source of an event
model in one fenced code block, and the description as the one user turn, through `repair.Generate`. Each
attempt runs the full check, and an attempt passes only with no diagnostic of any severity, info included.
Each attempt that does not pass goes back to the model with each diagnostic and its rule name. The request
runs at `llm.EffortHigh` unless it sets an effort, with a limit of 4 attempts unless it sets one. The draft
gives the source of the last answer, whether it converged, the number of attempts, the diagnostics of the last
attempt and the tokens of every call.

**Acceptance Criteria:**
- [x] An answer that holds the draft of the worked example passes at the first attempt: the draft holds its
  source, converged, 1 attempt, no diagnostic and the tokens of the call, in one whole `require.Equal` of the
  draft.
- [x] A first answer that holds the worked example with no `reads` on `CaseOpener`, then the worked example,
  give a draft that converged at attempt 2. The second request ends with a user turn that holds each
  diagnostic of the first attempt with its rule name in brackets, `[view/never-read]` and
  `[automation/missing-todo-list]`, and the tokens of the draft are the sum of both calls.
- [x] An answer whose only diagnostics are of severity info (the worked example with one spec on "Classify
  Email") does not converge: it goes back to the model, and with a limit of 1 the draft did not converge and
  holds both info diagnostics.
- [x] Four answers that each fail the check give a draft that did not converge, with the source of the fourth
  answer, 4 attempts and the diagnostics of the fourth, and the model gets no fifth request. With a limit of
  2 in the request, two failing answers give 2 attempts and the model gets no third request.
- [x] Four answers that hold no emod source give a draft that did not converge, with the diagnostic that the
  answer holds no emod source, read from the outcome of the loop and not from a second check.
- [x] Each request to the model has `llm.EffortHigh` when the request leaves the effort unset, and
  `llm.EffortLow` when the request sets it.
- [x] A request with a limit below 0 gives an error and sends no request to the model.
- [x] Each request holds one message before the feedback: a user turn that holds the description. The system
  prompt is not empty and does not hold the description.

**Affected Files/Modules:**
- `internal/ai/generate/draft.go` — new: `DraftRequest` with `Description`, `Effort` and `MaxAttempts`;
  `Draft` with `Source`, `Converged`, `Attempts`, `Diagnostics` and `Usage`; the default effort and limit;
  `generate.DraftModel`
- `internal/ai/generate/prompt.go` — new: `draftPrompt`, which asks for the whole source in one fenced code
  block, and `draftTurn`, which holds the description
- `internal/ai/generate/draft_test.go` — new: the umbrella `TestDraftModel` with the groups for the request
  and the draft, and the worked example of the proposal as fixtures

**Patterns to Follow:**
- `internal/ai/edit/edit.go:63-98`
- `internal/ai/edit/edit.go:19`
- `internal/ai/edit/edit_test.go:268-393`
- `internal/ai/edit/edit_test.go:554-565`
- `internal/llm/repair/repair.go:60-114`
- `internal/ai/generate/questions_test.go:19-23`
- `tasks/learnings.md:2057-2062`
- `tasks/learnings.md:2064-2069`
- `tasks/learnings.md:1415-1420`

**Testable:** Yes — through `generate.DraftModel` with `llm.Fake` answers of the worked example and its
variants.

**Certainty:** high — it repeats `edit.Propose` on `repair.Generate` without a baseline: one request with a
system prompt, an effort and one user turn, and the outcome read into the draft.

**Blast radius:** low — nothing outside the package calls it, so no description leaves the machine through
this change.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes.

**Depends on:** None

### Task 2: Give the error and the tokens of the calls before it when a draft call fails or the caller cancels it

**Behavior:** When a call of the loop fails, `generate.DraftModel` gives the error of the model and a draft
that holds only the tokens of every call so far, the failed one included: no source, no attempt and no
diagnostic. A call that the caller cancels gives the cancel of the context and no draft.

**Acceptance Criteria:**
- [x] A model that answers one draft that fails the check and then fails gives its error (`require.ErrorIs`)
  and a draft that holds only the tokens of the first call and of the failed one, in one whole
  `require.Equal` of the draft.
- [x] A model that fails at the first call gives its error and a draft that holds only the tokens of that
  call.
- [x] A call that the caller cancels while the model has not answered gives an error that is
  `context.Canceled` and an empty draft; the leaf runs in `testing/synctest` with `llm.NewUnresponsive()`.

**Affected Files/Modules:**
- `internal/ai/generate/draft.go` — the draft of an error
- `internal/ai/generate/draft_test.go` — a group for the failures

**Patterns to Follow:**
- `internal/ai/edit/edit.go:77-79`
- `internal/ai/edit/edit_test.go:730-741`
- `internal/ai/generate/questions_test.go:373-407`
- `tasks/learnings.md:1917-1922`
- `task:1`

**Testable:** Yes — through `generate.DraftModel` with `llm.Fake` and `WithError`, `llm.Broken` and
`llm.Unresponsive`.

**Certainty:** high — it repeats the error arm of `edit.Propose` and the cancel leaf of `generate.Questions`.

**Blast radius:** low — the error path gives tokens and no draft, and nothing calls the package yet.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes.

**Depends on:** Task 1

### Task 3: Report each attempt of the draft to the caller while the loop runs

**Behavior:** `generate.WithProgress` gives `generate.DraftModel` a function that it calls after the check of
each attempt, with the number of the attempt, the limit and the diagnostics of the attempt. A call that fails
reports no attempt.

**Acceptance Criteria:**
- [ ] For the two answers of the worked example, the reports are attempt 1 of 4 with the two diagnostics of
  `view/never-read` and `automation/missing-todo-list`, reported before the second request, then attempt 2 of
  4 with no diagnostic, in one whole `require.Equal` of the reports.
- [ ] With a limit of 2 in the request and two failing answers, each report names the limit 2.
- [ ] A model that answers one failing draft and then fails reports attempt 1 only.

**Affected Files/Modules:**
- `internal/ai/generate/draft.go` — `Attempt`, `Option`, `options` and `generate.WithProgress`, and the
  report of each attempt of the loop
- `internal/ai/generate/draft_test.go` — a group for the progress

**Patterns to Follow:**
- `internal/ai/edit/edit.go:45-61`
- `internal/ai/edit/edit.go:70-76`
- `internal/ai/edit/edit_test.go:677-728`
- `internal/llm/repair/repair.go:30-49`
- `task:2`

**Testable:** Yes — through `generate.DraftModel` with a progress function that records each attempt and the
number of requests that the fake holds at that point.

**Certainty:** high — it repeats `edit.WithProgress`, which maps `repair.Attempt` to an attempt of its own.

**Blast radius:** low — the report only reads the attempt, and nothing calls the package yet.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes.

**Depends on:** Task 2

### Task 4: Send each question with its answer, and each open question as a gap to state as an assumption

**Behavior:** `DraftRequest` holds the questions that `generate.Questions` gave and the answers of the group.
The user turn holds the description, each question with its answer (the letter and the text of the picked
choice, or the free text), and each question with no answer, with its choices, as a gap that the draft states
as an assumption. A request with no questions tells the model to state each gap of the description as an
assumption. Before any call, `generate.DraftModel` refuses an answer that does not fit the questions: a
number that no question has, a letter that its question has no choice for, a second answer to one question,
or an answer with both a letter and a text or with neither (a blank text is no text). The error names the
number of the question and the problem, and the draft holds no tokens.

**Acceptance Criteria:**
- [ ] For the four questions of the worked example and the answers 1A, 2B, 3A and 4A, the user turn holds the
  description, the text of each question and the text of each picked choice.
- [ ] A free answer to question 2 puts its text in the user turn, and no choice text of question 2 is given
  as its answer.
- [ ] With question 3 open and the other three answered, the user turn holds the text of question 3 as a gap to
  state as an assumption, apart from the answered questions. The leaf finds the question by its text and
  checks what the turn puts with it, not the sentences around it.
- [ ] A request with no questions holds the description and asks for each gap of the description as an
  assumption; it holds no line of a question.
- [ ] Each refusal, one leaf each: an answer to question 9 of four, the letter E for a question with two
  choices, two answers to question 2, an answer with both a letter and a text, and an answer with neither.
  Each gives an error that names the number of its question, sends no request to the model, and gives an
  empty draft.

**Affected Files/Modules:**
- `internal/ai/generate/draft.go` — `Answer`; `Questions` and `Answers` on `DraftRequest`; the check of the
  answers against the questions before any call
- `internal/ai/generate/prompt.go` — `draftTurn` with the questions, the answers and the gaps
- `internal/ai/generate/draft_test.go` — a group for the answers

**Patterns to Follow:**
- `internal/ai/edit/edit.go:108-119`
- `internal/ai/generate/questions.go:77-105`
- `internal/ai/generate/questions.go:36-51`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2119-2124`
- `task:3`

**Testable:** Yes — through the user turn that `llm.Fake` records, and through the errors of
`generate.DraftModel` with a fake that records no request.

**Certainty:** high — the user turn repeats `edit.userTurn`, and the refusal that names the question repeats
the check of the form in `questions.go`.

**Blast radius:** low — a refusal stops the draft before any call, and nothing calls the package yet.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes.

**Depends on:** Task 3

### Task 5: Hold the grammar of emod in the system prompt of the draft

**Behavior:** The system prompt of the draft holds the CUE schema of emod (`cue.Schema`), the summary of
`docs/dsl-reference.md` in the new file `internal/ai/generate/prompt/dsl-summary.md`, each lint rule of
`linter.Rules()` with its name and its description on one line, and the source of the example
`all_patterns` from `examples.All()`. The summary covers the model, contexts, aggregates and slices, the four
slice patterns (command, view, automation, translation), `screen` and `shows`, `flow`, `fields`,
`source = external(...)`, `type` and `description`, and states only what the reference states. Its fenced
`emod` blocks are whole models that pass the check, as `emod fmt` prints them, with no `spec` and no
`invariants` block, because an example in a prompt is the model to copy. The system prompt holds neither the
other examples nor the text of `grounding.Text()`.

**Acceptance Criteria:**
- [ ] The system prompt holds `cue.Schema`.
- [ ] Each rule of `linter.Rules()` starts a line of the system prompt, with its description later on that
  line.
- [ ] The system prompt holds the source of `examples/all_patterns.emod`, read by the test from the file, and
  holds neither the source of `examples/dcb_model.emod` nor that of `examples/specs_hotel.emod`.
- [ ] The system prompt holds the whole of `prompt/dsl-summary.md`, read by the test from the file.
- [ ] The summary names each construct of the story at the start of a line, as a heading or a list item:
  `command`, `view`, `automation`, `translation`, `screen`, `shows`, `flow`, `fields`, `source`, `type` and
  `description`, written out in the test; and it holds `external(`.
- [ ] Each fenced `emod` block of the summary passes `oracle.Check` with no diagnostic, equals what
  `formatter.Format` prints for it, and holds no `spec` and no `invariants` block; the summary holds at least
  one such block.
- [ ] Each lint rule name that the summary names is a rule of `linter.Rules()`.
- [ ] The sentences of the summary are read at review against `docs/dsl-reference.md` and pinned by no test.

**Affected Files/Modules:**
- `internal/ai/generate/prompt/dsl-summary.md` — new: the summary of the reference
- `internal/ai/generate/prompt.go` — the embed of the summary, and `draftPrompt` with the schema, the summary,
  the rule list and the example
- `internal/ai/generate/draft_test.go` — a group for the grammar in the prompt

**Patterns to Follow:**
- `internal/ai/dcb/prompt.go:13-14`
- `internal/ai/dcb/prompt_test.go:90-166`
- `internal/ai/dcb/prompt_test.go:356-410`
- `internal/ai/grounding/grounding.go:12-32`
- `internal/ai/grounding/grounding_test.go:16-45`
- `examples/example.go:16-40`
- `tasks/learnings.md:2301-2306`
- `tasks/learnings.md:2308-2313`
- `tasks/learnings.md:2322-2327`
- `tasks/learnings.md:1506-1511`
- `task:4`

**Testable:** Yes — through the system prompt that `llm.Fake` records, and through the file of the summary
read from disk.

**Certainty:** medium — the embedded prompt file and its guards repeat `internal/ai/dcb`, and the schema, the
rule list and an example repeat `grounding.Text()`; no precedent covers a summary of the reference, whose
prose no test can show to be right, or a prompt that takes one example of `examples.All()` by its name.

**Blast radius:** low — the text reaches no model until a surface calls the package.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes. At review, read the
summary against `docs/dsl-reference.md` sections 3 to 8 and 10.

**Depends on:** Task 4

### Task 6: State the house rules of the draft in the system prompt

**Behavior:** The system prompt of the draft states the house rules after the grammar: a comment
`# Assumption <n>: <text>` above `model` for each assumption, numbered from 1, one line each; a comment
`# Rule: <text>` directly above the slice that a rule from the answers constrains, one line each; a
`description` of one sentence on each slice, told apart from the description of the domain in the user turn;
the aggregate style, with each slice in an aggregate of a context in the default mode; no `spec`, no
`invariants` block and no `command -> rejected:` line, also where the example holds them; a screen with a
`shows` block that `reads` the view a person reads when a person starts a step; an event for each failure
that the business records; a translation for each external system; and the whole source in one fenced code
block. The two comment forms are written from private constants that the reader of the comments uses too.

**Acceptance Criteria:**
- [ ] The system prompt shows the form of the assumption comment and the form of the rule comment, each at
  the start of a line, checked by a pattern that lets the placeholder text of the form change.
- [ ] The system prompt still holds the grammar of the prompt and does not hold the description.
- [ ] The other house rules are read at review and pinned by no test.

**Affected Files/Modules:**
- `internal/ai/generate/prompt.go` — the house rules and the constants of the two comment forms
- `internal/ai/generate/draft_test.go` — the leaves of the house rules in the group of the prompt

**Patterns to Follow:**
- `internal/ai/ask/ask.go:24-32`
- `internal/ai/ask/ask.go:71-72`
- `internal/ai/generate/questions.go:140-153`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2259-2264`
- `task:5`

**Testable:** Yes — the two comment forms through the system prompt that `llm.Fake` records; the rest of the
house rules is prose for review.

**Certainty:** medium — `internal/ai/ask` is the precedent of a prompt that writes a form from constants that
its reader reads; the house rules are prose that only a live call shows the model to follow, and the trigger
of the story has to be told as a `shows` block.

**Blast radius:** low — the text reaches no model until a surface calls the package.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes. Manual, for the user, and
not a criterion that a run closes (it needs the user's credentials and spends tokens): one live call of
`generate.DraftModel` with the description of the worked example and the answers 1A, 2B, 3A and 4A to the
questions of the proposal, through `config.Load` and `provider.Connect` in a scratch program outside the
repository, shows a draft that converges with assumption comments above `model` and a rule comment above a
slice.

**Depends on:** Task 5

### Task 7: Read the assumptions and the rules from the comments of the draft

**Behavior:** The draft gives the assumptions and the rules of the source of the last answer, whether it
converged or not. Each comment above `model` in the assumption form gives the text after its colon, in the
order of the comments. Each comment directly above a slice in the rule form gives a rule with the name of that
slice and the text after its colon, in the order of the slices in the source; a slice of an aggregate and a
slice that a context declares directly both count. The reader allows spaces and tabs around `#`, the word,
the number and the colon, trims the text, skips every other comment, and builds its patterns from the
constants that the house rules write.

**Acceptance Criteria:**
- [ ] For the two answers of the worked example, the draft holds the source of the second, converged, 2
  attempts, the two assumptions "The mail provider sends each email to the system as an external event." and
  "Nobody checks a classification before the system acts on it.", one rule on the slice "Classify Email" with
  the text "an email gets exactly one classification.", no diagnostic, and the tokens of both calls, in one
  whole `require.Equal` of the draft. The fixture keeps a header comment above `model` that is not an
  assumption.
- [ ] An assumption comment and a rule comment written with extra spaces and tabs around `#`, the word, the
  number and the colon are read with their texts trimmed.
- [ ] A rule comment above a slice that a context in mode `dcb` declares directly gives a rule with the name of
  that slice.
- [ ] An assumption comment above a context, and a rule comment above an aggregate, give no assumption and no
  rule.
- [ ] A draft that did not converge gives the assumptions and the rules of its last answer, and four answers
  with no emod source give none.
- [ ] Each leaf of the earlier tasks that compares a whole draft of a fixture with assumption or rule comments
  holds them in its expected draft.

**Affected Files/Modules:**
- `internal/ai/generate/draft.go` — `Rule`; `Assumptions` and `Rules` on `Draft`; the reader of the comments
  of the parsed source
- `internal/ai/generate/draft_test.go` — a group for the assumptions and the rules, and the expected drafts of
  the earlier leaves

**Patterns to Follow:**
- `internal/ai/ask/ask.go:24-32`
- `internal/ai/ask/ask.go:133-144`
- `internal/parser/parser.go:80-89`
- `internal/ast/ast.go:62-71`
- `tasks/learnings.md:2259-2264`
- `tasks/learnings.md:151-154`
- `tasks/learnings.md:2057-2062`
- `task:6`

**Testable:** Yes — through the draft that `generate.DraftModel` gives for `llm.Fake` answers with comments.

**Certainty:** medium — `internal/ai/ask` is the precedent of reading back a form that the prompt asks for;
no code reads the text of an `ast.Comment` for its meaning yet, and the comments of a slice of a context in
mode `dcb` have no reader.

**Blast radius:** low — the reader only reads the source of the draft, and nothing calls the package yet.

**Verification:** `mise exec -- go test -tags unit ./internal/ai/generate/...` passes,
`mise exec -- gofmt -l internal/ai/generate` prints nothing, and `task test` passes.

**Depends on:** Task 6

## Summary

- **Total tasks:** 7.
- **Ordering:** Task 1 builds the call on the repair loop with a minimal prompt and the result, because each
  later task adds to it. Task 2 adds the failure and the cancel, and Task 3 the report of each attempt, both on
  the loop of Task 1. Task 4 adds the questions and the answers to the request and the user turn. Task 5 adds
  the grammar to the system prompt, and Task 6 the house rules after it, with the comment forms. Task 7 reads
  the comments that Task 6 asks for, with the same constants, and so closes the worked example.
- **Criteria covered:** all eight criteria of the story. The call, the effort, the answers, the gaps and the
  skipped questions (criterion 1) are in Tasks 1 and 4; the grammar (criterion 2) in Task 5; the house rules
  (criterion 3) in Task 6; the full check, info included, the feedback with rule names and the limit
  (criterion 4) in Task 1; the report of each attempt (criterion 5) in Task 3; the draft that passes with its
  assumptions and its rules, and the worked example (criterion 6), in Tasks 1 and 7; the draft that does not
  pass (criterion 7) in Task 1; the tokens (criterion 8) in Task 1, and the failure and the cancel in Task 2.
- **Assessments:** Tasks 1 to 4 are high certainty with named precedents in `internal/ai/edit` and
  `internal/ai/generate`. Tasks 5 to 7 are medium: the summary and the house rules are prose that only a live
  call can judge, and no code reads comments for their meaning yet. Every task is low blast radius, because
  nothing outside the package calls it.
