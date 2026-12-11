# The generator asks the questions that a description leaves open

## Contents
1. Task 1: Ask the model for the questions of a description
2. Task 2: Refuse an answer that breaks the form of the questions
3. Task 3: Send the form of the questions as a schema that both providers accept

## Story Reference

`user-stories/model-from-conversation.md` → **US-001: Ask the questions that a description leaves open**
(goal G2 of `docs/proposals/ai/04-model-from-conversation.md`: before the draft, the generator asks up to
seven questions about actors, outcomes, boundaries, order, failures, external systems and consistency, each
with lettered options). The design is in that proposal, sections "How It Works", "Step 1: questions" and
"Implementation Plan" (Phase 1).

This change adds the package `internal/ai/generate` with one exported function, `generate.Questions`. It
sends a description to the model in one call at effort `medium`, with structured output, and gives back the
questions that the model asks about the gaps of the description that change the structure of the model. Each
question has a number from 1, a topic, a text and up to four choices with the letters A to D. The function
gives the tokens of the call in every case.

The criteria of the story that this change satisfies, all six:

- For a description, the generator gives at most seven questions. It numbers them from 1, in the order of
  the model. Each question has a topic, a text and up to four options, and the generator gives the options
  the letters A to D in order. The topic is one of `actors`, `outcomes`, `boundaries`, `order`, `failures`,
  `external-systems` and `consistency`.
- The questions come from one call to the model at effort `medium`. The call sends the description. It tells
  the model to ask only about a gap that changes the structure of the model, and to ask no question when the
  description has no such gap.
- The call tells the model to ask a `consistency` question only when the description names a rule that spans
  two or more entities, for example "a member holds at most five copies at one time".
- When the model asks no question, the generator gives an empty list.
- When the response of the model does not fit the form of the questions, for example eight questions, five
  options for one question, or a topic outside the list, the generator gives an error that names the
  problem, and no questions.
- The generator gives the tokens of the call. When the call fails, or the caller cancels it, the generator
  gives the error, the tokens of the call, and no questions.

How this change reads the criteria, where the story does not settle them:

- **An option is a choice.** The code calls an option of a question a choice (`generate.Choice`, with a
  `Letter` and a `Text`), because `Option` is the functional option type of `internal/ai/edit`,
  `internal/llm/repair`, both provider adapters and `internal/diagram`. The system prompt can still say
  "options" to the model.
- **The form of the questions.** The form is what the schema of the request states: a JSON object with the
  one key `questions`, a list of objects each with the keys `topic`, `text` and `choices` and no other key,
  a topic from the list of seven, a text and a list of choice texts. To that the generator adds what the
  schema does not carry: at most seven questions, at most four choices for a question, and a text that is not
  blank on each question and each choice. An answer outside this form is refused whole: the generator never
  keeps the first seven questions or the first four choices.
- **The limits stay out of the schema.** The structured output of the Anthropic API does not support the
  length keywords of a JSON Schema array (and the Go SDK sends a schema as it is), so the schema holds no
  length keyword. The system prompt states the limits, and the check of the form enforces them.
- **What the call sends.** The system prompt holds the instructions: what the questions are for, the seven
  topics, the limits, the `consistency` rule with its example, and that the model asks nothing when the
  description has no gap that changes the structure. The description is the one user turn. The call sends no
  grounding of `internal/ai/grounding` (no CUE schema, no lint rules, no example models): the questions are
  about the domain, not the syntax of emod.
- **A question with no choice.** The story says "up to four options", so a question with no choice is in the
  form. A surface shows a free answer only for such a question.
- **An empty list.** An answer with no question gives a questionnaire whose list of questions is empty, not
  missing, so a caller that writes it as JSON writes an empty list.

## Boundaries

**Out of scope:**
- A surface: no CLI command, no desktop service, no MCP prompt, and no change to `site/content/docs/ai.md`.
  Nothing outside the package calls `generate.Questions`.
- The answers: reading an option letter or a free answer, and matching an answer to a question.
- The draft: the draft call, its prompt, the repair loop, the assumptions and the `# Rule:` comments.
- A second round of questions, and a free chat.
- A check of the description itself: an empty description goes to the model as it is.
- A check that the questions are good ones: the model writes the words, so they change from run to run. The
  code fixes the form of the questions and the instructions of the call, not the words.
- `internal/ai/grounding`, `internal/llm/repair`, `internal/llm/schema` and the provider adapters do not
  change.

**Deferred:**
- The answers to the questions, as an option letter or a free answer.
- A draft from the description and the answers, with its assumptions, and a draft in DCB when an answer
  confirms a rule across entities.
- The form with option buttons in the AI panel, and the printed questions of a command.

## Codebase Context

- **The port.** `internal/llm/model.go`: `llm.Model.Generate(ctx, llm.GenerateRequest) (llm.Response, error)`.
  `GenerateRequest` has `System`, `Messages`, `Schema` (a `json.RawMessage`) and `Effort`
  (`llm.EffortMedium`). `llm.Response` has `Text` and `Usage`; an adapter that fails still returns the usage
  of the call with its error.
- **Test doubles** (build tag `unit`): `llm.NewFake(responses...)` records each request (`Requests()`) and
  checks no schema; `llm.NewBroken().WithError(err).WithUsage(usage)` fails every call;
  `llm.NewUnresponsive()` waits for the context to end and returns its error.
- **Structured output in the adapters.** `internal/llm/anthropic/adapter.go:107-131` sends `Schema` as
  `output_config.format` unchanged and checks the answer locally with `internal/llm/schema`;
  `internal/llm/openai/adapter.go:88-120` sends it as `response_format` with `strict: true`, and after a
  refusal of `response_format` puts the schema in the system prompt and takes the JSON out of a fenced block
  (`withSchemaInstruction`, line 202). Both return an answer that does not conform to the schema as an error
  that holds "does not conform to the request schema". No feature of the repository sends a schema yet; the
  adapter tests use a schema of an object with `additionalProperties: false` and every property required
  (`internal/llm/anthropic/adapter_test.go:246-256`).
- **What the providers accept.** The Anthropic structured output supports the basic types, `enum`, `const`,
  `anyOf`, `allOf`, `$ref`, and needs `additionalProperties: false` on every object; it does not support
  numeric bounds, string length keywords or array constraints beyond `minItems` of 0 or 1. The OpenAI strict
  mode needs `additionalProperties: false` on every object and every property listed in `required`.
- **The precedent of a single AI call.** `internal/ai/ask/ask.go`: a system prompt held in a Go constant
  (line 20), `ask.Question` (line 51) sends one request with the effort and one user turn, and returns
  `ask.Answer{Usage}` with the error when the call fails. `internal/ai/edit/edit.go` (line 60) is the
  precedent with the repair loop; this change has none.
- **Strict reading of JSON that names the problem.** `internal/desktop/ai_service.go:327-346` decodes a request
  with unknown fields refused, then refuses each blank field with an error that says what is wrong.
- **Tests.** `internal/ai/ask/ask_test.go`: build tag `unit`, an `answer(text, input, output)` helper for a
  `llm.Response` (line 45), the request test (line 267) and the failure test (line 296). The cancel of a model
  call runs in `testing/synctest` (`internal/desktop/ai_service_test.go:854-870`). One umbrella `TestQuestions`
  in `questions_test.go`, groups by operation, sentence-named leaves, `testify/require`.
- **Learnings that apply.** Tests that pin the wording of a prompt are raised as change detectors
  (`tasks/learnings.md:1415-1420`); `testing/synctest` pins a cancel of a model call
  (`tasks/learnings.md:1917-1922`); `clerk finish` refuses an unplanned private type
  (`tasks/learnings.md:2071-2076`); `task test` runs no `gofmt` (`tasks/learnings.md:1534-1539`); a criterion
  that needs the user's cloud credentials is a manual step (`tasks/learnings.md:1436-1441`).
- **The planned design** is `tasks/us-001-description-questions/generator-questions/design.yaml`:
  `Questionnaire`, `Question`, `Choice`, the private `questionsOutput`, and `generate.Questions`.

## Tasks

### Task 1: Ask the model for the questions of a description

**Behavior:** `generate.Questions` sends one request to the model at effort `medium`: the instructions of the
questions as the system prompt, and the description as the one user turn. It reads the answer of the model
as JSON of the questions, numbers the questions from 1 in the order of the answer, gives the choices of each
question the letters A, B, C and D in order, and gives the tokens of the call. An answer with no question
gives an empty list and no error. A call that fails, or that the caller cancels, gives the error, the tokens
of the call and no questions.

**Acceptance Criteria:**
- [x] One call of `generate.Questions` sends one request, at `llm.EffortMedium`, with one message: a user
  turn that holds the description.
- [x] The system prompt tells the model to ask only about a gap of the description that changes the
  structure of the model, for example an external event in place of a command or a slice that the draft
  leaves out, and to ask no question when the description has no such gap; to ask at most seven questions,
  each with up to four options; to give each question one of the seven topics; and to ask a `consistency`
  question only when the description names a rule that spans two or more entities, for example "a member
  holds at most five copies at one time". A test checks that the system prompt names each of the seven topics,
  written out in the test as the story lists them; the sentences of the instructions are read at review and
  pinned by no test.
- [x] The system prompt holds no text of `grounding.Text()`, and the description is not in it.
- [x] For an answer of three questions with three, four and two choices, the questionnaire holds the
  questions numbered 1, 2 and 3 in the order of the answer, each with its topic and its text, and its choices
  lettered from A in order, and the tokens of the call: one whole `require.Equal` of the questionnaire.
- [x] For an answer with no question, the questionnaire holds an empty list of questions (not a missing one)
  and the tokens of the call, with no error.
- [x] A model that fails gives its error (`require.ErrorIs`), the tokens of the call and no questions.
- [x] A call that the caller cancels while the model has not answered gives an error that is
  `context.Canceled`, and no questions.

**Affected Files/Modules:**
- `internal/ai/generate/questions.go` — new: the package, `Questionnaire`, `Question`, `Choice`,
  `questionsOutput`, the list of topics, the limits, the system prompt and `generate.Questions`
- `internal/ai/generate/questions_test.go` — new: `TestQuestions` with the groups for the request, the
  questions and the failures

**Patterns to Follow:**
- `internal/ai/ask/ask.go:20-22`
- `internal/ai/ask/ask.go:51-67`
- `internal/ai/ask/ask_test.go:45-56`
- `internal/ai/ask/ask_test.go:267-305`
- `internal/desktop/ai_service_test.go:854-870` — the cancel runs in `testing/synctest` with
  `llm.NewUnresponsive()`; no clock is planned
- `internal/llm/fake.go`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:1917-1922`
- `tasks/learnings.md:418-421`

**Testable:** Yes — through `generate.Questions` with `llm.Fake`, `llm.Broken` and `llm.Unresponsive`.

**Certainty:** high — it repeats `ask.Question`: one request with a system prompt constant, a fixed effort and
one user turn, read back into a struct that carries the usage, also with the error.

**Blast radius:** low — nothing outside the package calls it, so no description leaves the machine through
this change.

**Verification:** `go test -tags unit ./internal/ai/generate/...` passes, `gofmt -l internal/ai/generate` prints
nothing, and `task test` passes.

**Depends on:** None

### Task 2: Refuse an answer that breaks the form of the questions

**Behavior:** When the answer of the model does not fit the form of the questions, `generate.Questions` gives an
error that names the problem, with the number of the question it is in where there is one, the tokens of the
call, and no questions. The form is a JSON object with the one key `questions`, a list of questions with
the keys `topic`, `text` and `choices` and no other key, a topic from the list of seven, at most seven
questions, at most four choices for a question, and a text that is not blank on each question and each
choice. The check refuses the whole answer; it never keeps the first seven questions or the first four
choices.

**Acceptance Criteria:**
- [ ] An answer of eight questions gives an error that names eight questions and the limit of seven, the
  tokens of the call and no questions.
- [ ] An answer with a question of five choices gives an error that names the number of that question, five
  choices and the limit of four, and no questions.
- [ ] An answer with a topic outside the list gives an error that names that topic and the number of its
  question, and no questions.
- [ ] An answer with a blank text on a question, or on a choice, gives an error that names the question, and
  no questions.
- [ ] An answer that is not JSON, that has no key `questions`, or that has a key that the form does not
  have, gives an error, and no questions.
- [ ] An answer of exactly seven questions, one of them with exactly four choices, and a question with no
  choice, are in the form and give their questions.
- [ ] Each error of the form carries the tokens of the call.

**Affected Files/Modules:**
- `internal/ai/generate/questions.go` — the check of the form after the answer is read
- `internal/ai/generate/questions_test.go` — a group for the form

**Patterns to Follow:**
- `internal/desktop/ai_service.go:327-346`
- `internal/llm/schema/output.go:42-52`
- `internal/ai/ask/ask_test.go:296-305`
- `task:1`

**Testable:** Yes — through `generate.Questions` with `llm.Fake` answers that break the form, one leaf for each
kind of break.

**Certainty:** high — the strict decode and the errors that name what is wrong repeat
`AIService.editRequestIn`, and the limits and the topic list are the ones that Task 1 already holds.

**Blast radius:** low — an error here stops the questions before any surface shows them, and nothing calls the
package yet.

**Verification:** `go test -tags unit ./internal/ai/generate/...` passes, `gofmt -l internal/ai/generate` prints
nothing, and `task test` passes.

**Depends on:** Task 1

### Task 3: Send the form of the questions as a schema that both providers accept

**Behavior:** The request of `generate.Questions` carries a JSON Schema in `GenerateRequest.Schema`, so a
provider gives the questions as structured output. The schema states the part of the form of the questions
that a JSON Schema can carry: an object with the key `questions`, a list of objects with `topic`, `text` and
`choices`, and a topic from the list of seven. Every object of the schema allows no other property and requires each property it lists, as the
Anthropic structured output and the OpenAI strict mode need. The schema holds no length keyword of an array
or a string and no numeric bound, which the Anthropic structured output does not support, so the limits of
seven questions and four choices stay in the system prompt and the check of the form.

**Acceptance Criteria:**
- [ ] The schema of the request is read by `schema.Parse` of `internal/llm/schema` with no error.
- [ ] A well-formed answer of three questions passes `Check` of that schema; an answer with a topic outside
  the list fails it, and so does an answer with a key that the form does not have.
- [ ] The topic list of the schema is the seven topics of the story, written out in the test.
- [ ] Each object in the schema sets `additionalProperties` to false and lists each of its properties as
  required.
- [ ] No object in the schema holds `maxItems`, `minItems`, `maxLength`, `minLength`, `minimum`, `maximum`,
  `exclusiveMinimum`, `exclusiveMaximum` or `multipleOf`: a walk of the whole schema document finds none.

**Affected Files/Modules:**
- `internal/ai/generate/questions.go` — the schema of the questions, built from the same list of topics as
  the system prompt and the check of the form, in the request
- `internal/ai/generate/questions_test.go` — a group for the schema

**Patterns to Follow:**
- `internal/llm/anthropic/adapter_test.go:246-256`
- `internal/llm/anthropic/adapter.go:107-131`
- `internal/llm/openai/adapter.go:88-120`
- `internal/llm/schema/output.go:16-52`
- `task:2`

**Testable:** Yes — through the schema of the request that `llm.Fake` records, read with `internal/llm/schema`.

**Certainty:** medium — the schema shape and its local check have a precedent in the adapter tests
(`internal/llm/anthropic/adapter_test.go:246-256`), but no feature sends a schema yet, and the keyword limits
of the Anthropic structured output are written nowhere in the repository: no offline test shows that a
provider accepts the schema.

**Blast radius:** low — a schema that a provider refuses fails the call with an error and the tokens, and no
surface calls the package yet.

**Verification:** `go test -tags unit ./internal/ai/generate/...` passes, `gofmt -l internal/ai/generate` prints
nothing, and `task test` passes. Manual, for the user, and not a criterion that a run closes (it needs the
user's credentials and spends tokens): one live call of `generate.Questions` with the description of the
worked example of the proposal ("Customers email us. We classify each email, and each complaint becomes a
support case for an agent."), through `config.Load` and `provider.Connect` in a scratch program outside the
repository, shows that the configured provider accepts the schema and answers questions in the form.

**Depends on:** Task 2

## Summary

- **Total tasks:** 3.
- **Why three, under five:** the story is one exported function in one new package of two files, with no
  surface. Its three behaviours are the call with the questions it reads, the refusal of an answer that breaks
  the form, and the schema that the providers accept. A fourth task would split one of them into a task that
  has no test of its own.
- **Ordering:** Task 1 makes the call and reads a well-formed answer, with the failure and the cancel, because
  the other two build on the questions it reads. Task 2 adds the check of the form, which also holds the
  limits that the schema cannot carry. Task 3 adds the schema last, so that its tests can show that the schema
  and the check agree on the form.
- **Criteria covered:** all six criteria of the story. The form and the numbering (criterion 1) are in Task 1,
  with the limits in Task 2 and the schema in Task 3; the one call at `medium` and its instructions (criteria 2
  and 3) and the empty list (criterion 4) are in Task 1; the broken form (criterion 5) is in Task 2; the tokens
  and the failure and the cancel (criterion 6) are in Task 1, and the tokens of a broken form in Task 2.
- **Assessments:** the story is routine apart from the schema. Tasks 1 and 2 are high certainty with named
  precedents; Task 3 is medium because the repository has no feature that sends a schema. Every task is low
  blast radius, because nothing outside the package calls it.
