# AIService.Ask answers a question about the model from the exact queries of each name that the question holds

## Contents
1. Task 1: List each element that the model declares, of the kinds that a trace starts from
2. Task 2: Answer a question from the exact facts of each name that it holds
3. Task 3: Cut an answer into its text and the elements that it cites
4. Task 4: Answer a question through `AIService.Ask`

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-007: Ask a question about the model** (goal G1). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`: the section "The ask mode", and the row of `AIService.Ask` in
"The Go side" (`query.References`, `query.Trace` and one model call). `AIService.Ask` takes
`context.Context` as its first parameter, as `Edit` and `CheckSettings` do.

This change lets the desktop app answer a question about the open model from the exact answers of
`internal/query`. The Go side finds each name of the model that the question holds, runs the queries of
`emod references` and `emod trace` for it, and gives those answers to the model as the facts. The model only
orders the facts and puts them in words. The answer comes back cut into its text and the elements that it
cites, and the answer says, for each element, whether the model declares it.

The criteria of the story that this change satisfies:

- The answer takes its facts from the exact references and paths of each name that the question holds: the
  same answers as `emod references` and `emod trace`.
- A name in the answer that the model does not declare gets the mark "not in the model": the answer of
  `AIService.Ask` says, for each element that it cites, whether the model declares it.
- A question never changes the text of the model: the answer of `AIService.Ask` holds no model source.

How this change reads the criteria, where the story does not settle them:

- **The elements of a model.** An element is a kind and a name that `query.Trace` resolves: the kinds of
  `query.TraceKinds` (command, event, view, screen, automation, translation, invariant, external system).
  One function of `internal/query` lists them, so that the names of a question, the citations of an answer
  and `emod trace` agree on what the model declares. A context, a slice and an aggregate are places, not
  elements.
- **The names of a question.** A name of the model is in the question when the question holds it as a whole
  word, as the model writes it: `RoomHeld` is in "What reads RoomHeld?", and it is not in "What reads
  RoomHeldLate?" or "What reads room held?". Each name counts once.
- **The facts of a name.** For each name of the question, and for each kind that the model declares the name
  as: the JSON that `emod references <file> <name> --format json` prints, for a kind of
  `query.ReferenceKinds`; the JSON that `emod trace <file> <name> --format json` prints, which is what follows
  from the element; and the JSON that `emod trace <file> <name> --upstream --format json` prints, which is
  what leads to it. Both trees keep the views. When a query answers an error, for example an invariant name
  that two scopes declare, the fact is the message of that error, as the CLI prints it.
- **The paths between two names.** A question about the paths between two names gets the facts of each name:
  so the tree of what follows from the first name and the tree of what leads to the second. The exact paths
  between two names wait for model-queries/US-003 (`emod trace <file> <from> <to>`), which is not in the
  code.
- **The prompt.** The user turn holds the JSON export of the model with its diagnostics (when the export
  succeeds), the model source, the facts and the question, as the user turn of a change by instruction holds
  the export, the source and the instruction. The system prompt tells the model to take each fact from the
  facts and the export only, to say so when they do not answer the question, and to cite each element that
  it names in one fixed form that holds the kind and the name. The prompt does not hold the grounding text of
  a change by instruction (the CUE schema, the lint rules and the example models): the facts come from the
  queries, and the model writes no emod source. One model call, with the effort of the configuration, and no
  repair loop.
- **The answer.** The text of the model's answer, cut into parts in order. A part is a run of text, or one
  element that the answer cites. A citation in the fixed form names a kind and a name. It resolves to the
  element of that kind and name when the model declares it; else to the element that the model declares with
  that name, the first in the order of the list of elements; else it is an element that is not in the model.
  A citation of a kind outside `query.TraceKinds` (a context, a slice) and a citation that does not close stay
  text as the model wrote them. The name of an element that the model declares, written as a whole word in the
  text outside a citation, is a part of that element too, so that a name that the model forgot to cite still
  links. Joined, the texts of the parts give the answer with each citation replaced by the name it cites.
- **`AIService.Ask`.** The request is `{ question, source, filename }`; an unknown key, an empty question or
  an empty source is refused before any model call. The answer is
  `{ parts: [{ text, kind, name, in_model }], usage: { input_tokens, output_tokens } }`; a text part has an
  empty kind and name and `in_model` false. A refusal or a failure answers the `{"error": "..."}` envelope of
  `ModelService`. A question that has not ended after 5 minutes stops, and its answer says that the provider
  did not answer in 5m0s. A cancel of the context stops the call. A question sends no `ai:progress`.

## Boundaries

**Out of scope:**
- The exact paths between two names. A question about them gets the tree of what follows from the first
  name and the tree of what leads to the second; the paths wait for model-queries/US-003.
- A surface that sends a question: the AI panel has no ask mode in this change, and no page code calls
  `AIService.Ask`.
- A focus for a question: the selected node does not change the facts. The names that the question holds
  decide them.
- A name of the model that the question holds in another case or spelling, such as `room held` for
  `RoomHeld`.
- Contexts, slices and aggregates as elements of an answer: a citation of one stays text, with no link and no
  mark.
- A check or a repair loop of the answer: an answer holds no model source, and nothing applies it.
- The questions and answers before this one: each question is one call that holds no earlier question.
- A command of the CLI that asks a question.
- A count of the tokens of a question that failed: a failed question answers the error envelope with no
  tokens.

**Deferred:** None. The paths between two names belong to model-queries/US-003.

## Codebase Context

- **The exact queries.** `query.References(model, name, kind)` (`internal/query/references.go:113-144`)
  answers `[]NameReferences` for the kinds of `query.ReferenceKinds` (command, event, view, screen,
  invariant), and an `*UnknownNameError` for a name it does not find. `query.Trace(model, from, options)`
  (`internal/query/trace.go:77-120`) answers a `Tree` of what follows from an element, or with
  `TraceOptions.Upstream` what leads to it, for each kind of `query.TraceKinds`; two declarations of one
  name answer an `*AmbiguousNameError`, which `TraceOptions.Kind` narrows. `emod references --format json`
  and `emod trace --format json` print `json.Marshal` of these answers (`internal/cli/references.go:51-62`,
  `internal/cli/trace.go:45-62`).
- **The elements of a model.** `newGraph` (`internal/query/trace.go:148-221`) collects a node for each
  element that `Trace` resolves, in `graph.order`, and keeps the last of two declarations of one kind and name
  (`trace.go:223-230`). Each invariant node has the scope in its key, so two scopes give two nodes with one
  `Element`. `query.Declarations` (`internal/query/names.go:32-69`) lists only screens, contexts, commands,
  events and views, so it cannot say whether the model declares an automation, a translation, an external
  system or an invariant. The trace test model (`internal/query/trace_test.go:13-108`) declares an element of
  each kind of `query.TraceKinds`.
- **The precedent of a model call.** `edit.Propose` (`internal/ai/edit/edit.go:60-108`) builds the system
  prompt and a user turn with the JSON export of `pipeline.RunPipelineExportJSON` and the source, and its
  tests (`internal/ai/edit/edit_test.go:325-413`) read the request that `llm.Fake` records. `oracle.Parse`
  (`internal/oracle/oracle.go:17`) gives the model that the parser recovers. `llm.NewFake` records each
  request (`internal/llm/fake.go:52`); `llm.NewBroken` answers an error with tokens.
- **The answer format is the prompt's.** `internal/llm/repair` owns the cut of an answer into the text
  around its fenced block (`internal/llm/repair/repair.go:116-133`, `tasks/learnings.md:2064-2069`). The
  citation form of an answer belongs to `internal/ai/ask` in the same way: one place writes the form into the
  prompt and reads it back.
- **The service.** `AIService.Edit` (`internal/desktop/ai_service.go:182-244`) resolves the configuration,
  requires an API key, adds a deadline to the context, connects through the wrapper that hides the API key
  (`ai_service.go:52-69`, `tasks/learnings.md:1924-1929`) and answers JSON. `editRequestIn`
  (`ai_service.go:298-316`) refuses an unknown key and an empty value. The wire types (`ai_service.go:444-549`)
  are unexported tagged structs beside the service (`tasks/learnings.md:1869-1874`), and
  `TestServiceWireKeys` reads their keys with a pattern that matches a tag with no option, such as
  `json:"in_model"`, and not `json:"kind,omitempty"` (`internal/desktop/binding_names_test.go:318-327`).
- **The guards.** `TestCancellableCalls` (`internal/desktop/cancellable_calls_test.go:16-34`) reads every
  method of a registered service that takes `context.Context` first, and fails when `platform.desktop.js`
  calls one other than through `cancelOnAbort`; with no call of `AIService.Ask` in the page it passes.
  `TestBindingNames` requires only that the page calls methods that Go exports.
- **Tests of the service.** The group `edit` of `TestAIService` (`internal/desktop/ai_service_test.go:903-1266`)
  holds the answer, the refusals, the deadline and the cancel inside `synctest.Test` with
  `llm.NewUnresponsive()` (`ai_service_test.go:1206-1236`), and the hidden API key (`ai_service_test.go:1238-1265`).
  Each leaf sets HOME (`tasks/learnings.md:1966-1971`).
- **Builds.** `internal/pipeline` and `internal/desktop` build only after `task build:wasm`
  (`tasks/learnings.md:1730-1735`). No file of `internal/frontend` changes, so `task build:desktop` is not
  needed.
- **Lessons in `tasks/learnings.md` that apply:** "Tests that pin the wording or layout of a prompt are
  raised as change detectors" (`tasks/learnings.md:1415-1420`); "A leaf that a prompt leaves out a sentence
  compares the lines of the two user turns" (`tasks/learnings.md:2119-2124`); "A walk over nested lists needs
  two items at each level in the same fixture" (`tasks/learnings.md:1744-1749`); "query.Declarations holds
  screens, which have no context, aggregate or slice" (`tasks/learnings.md:1737-1742`); "testing/synctest pins
  a deadline and a cancel of a model call with no real clock" (`tasks/learnings.md:1917-1922`); "clerk finish
  refuses an unplanned private type as a design change" (`tasks/learnings.md:2071-2076`).

## Tasks

### Task 1: List each element that the model declares, of the kinds that a trace starts from

**Behavior:** A new function of `internal/query` lists each element that `query.Trace` resolves: each kind
and name of `query.TraceKinds` that the model declares, once, in the order of the trace graph. The
list and `Trace` agree: `Trace` with the kind of a listed element never answers an `*UnknownNameError` for
it, and a kind and name that `Trace` answers an `*UnknownNameError` for is not in the list.

**Acceptance Criteria:**
- [x] For the trace test model, which declares an element of each kind of `query.TraceKinds`, the list holds
  each kind and name that the model declares, once, in the order of the trace graph, as one whole list.
- [x] A name that the model declares twice as one kind, and an invariant name that two scopes declare, is
  in the list once.
- [x] A name that the model declares as two kinds is in the list once for each kind.
- [x] No context, slice or aggregate is in the list.
- [x] For each element of the list of each example model, `Trace` with its name and kind answers no
  `*UnknownNameError`.

**Affected Files/Modules:**
- `internal/query/trace.go` — the function that lists the elements, from the nodes of the trace graph
- `internal/query/trace_test.go` — a group for the list in `TestTrace`

**Patterns to Follow:**
- `internal/query/trace.go:148-230`
- `internal/query/trace.go:305-349`
- `internal/query/trace_test.go:13-121`
- `internal/query/trace_test.go:408-500`
- `internal/query/references_test.go:575-619`

**Testable:** Yes — through the exported function and `query.Trace`.

**Certainty:** high — `newGraph` already collects these nodes in `graph.order` (`trace.go:148-230`), and
`resolve` reads the same order (`trace.go:305-325`).

**Blast radius:** low — a read of the model that no surface shows yet.

**Verification:** `go test -tags unit ./internal/query/...`

**Depends on:** None

### Task 2: Answer a question from the exact facts of each name that it holds

**Behavior:** A new package, `internal/ai/ask`, answers a question about a model source with one model
call. It finds each element of the model whose name the question holds as a whole word, and gives the model,
as the facts, the answers of `query.References` and of `query.Trace` (what follows, and what leads to it) for
each such name and each kind that the model declares it as, in the JSON that `emod references --format json`
and `emod trace --format json` print. The user turn also holds the JSON export of the model with its
diagnostics, the model source and the question. The answer holds the text of the model as one text part, and
the tokens of the call.

**Acceptance Criteria:**
- [x] For a question that holds the name of an event of `examples/specs_hotel.emod`, the user turn holds the
  JSON of `query.References` for that name and the JSON of `query.Trace` for it, downstream and upstream, each
  as `json.Marshal` writes it.
- [x] For a question that holds the name of an automation, the user turn holds the JSON of both trees of
  that name, and no answer of `query.References` for it.
- [x] For a question that holds two names, the user turn holds the facts of each, so the tree of what
  follows from the first and the tree of what leads to the second.
- [x] A question that holds a name only inside a longer word, or in another case, gets no facts for it: each
  line of its user turn is also a line of the user turn of the same question with no name of the model.
- [x] A name that the question holds twice gets its facts once.
- [x] When a query answers an error for a name, the user turn holds the message of that error as the fact.
- [x] The user turn holds the JSON export of the model with its diagnostics, the source and the question;
  when the export fails, it holds the source and the question.
- [x] One request goes to the model, with the effort given, and its system prompt does not hold the grounding
  text of a change by instruction.
- [x] The answer holds the whole text of the model as one text part, and the tokens of the call; a failed
  call answers its error and its tokens.
- [x] No leaf pins a sentence of the prompt.

**Affected Files/Modules:**
- `internal/ai/ask/ask.go` (new) — the request, the answer, the facts and the prompt
- `internal/ai/ask/ask_test.go` (new) — `TestQuestion`

**Patterns to Follow:**
- `internal/ai/edit/edit.go:60-108`
- `internal/ai/edit/edit_test.go:1-53`
- `internal/ai/edit/edit_test.go:325-413`
- `internal/ai/edit/edit_test.go:468-479`
- `internal/ai/edit/changes_test.go:242-250`
- `internal/cli/references.go:51-62`
- `internal/cli/trace.go:45-62`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2119-2124`

**Testable:** Yes — through the exported function, with `llm.NewFake` and `llm.NewBroken`.

**Certainty:** medium — `edit.Propose` (`edit.go:60-108`) is the precedent of a prompt with the JSON export
and the source, but no prompt yet holds the answers of `internal/query`, and this call has no repair loop and
no source in its answer.

**Blast radius:** high — the prompt is what leaves the machine for the provider: the model source, its JSON
export, the facts and the question.

**Verification:** `task build:wasm`, then `go test -tags unit ./internal/ai/...`

**Depends on:** Task 1

### Task 3: Cut an answer into its text and the elements that it cites

**Behavior:** The answer of a question is cut into parts in order: runs of text, and one part for each
element that the answer cites in the fixed form of the prompt, or names outside a citation as a whole word.
Each element part holds the kind and the name of the element, and whether the model declares it. A citation
resolves by its kind and name first, then by its name alone in the order of the list of elements. A
citation of a kind outside `query.TraceKinds`, and a citation that does not close, stay text as the model
wrote them. The system prompt shows the citation form that the cut reads.

**Acceptance Criteria:**
- [ ] A citation of an element that the model declares is a part of that element, in the model, whose text is
  its name.
- [ ] A citation of a kind and a name that the model does not declare is a part of that element, not in the
  model.
- [ ] A citation of a name that the model declares only as another kind is a part of the element that the
  model declares, in the model.
- [ ] A citation of a context or a slice, and a citation that does not close, stay text as the model wrote
  them.
- [ ] The name of an element of the model, as a whole word in the text outside a citation, is a part of that
  element; inside a longer word it stays text.
- [ ] Joined, the texts of the parts give the answer with each citation replaced by the name it cites, for an
  answer with citations at its start, its end and side by side.
- [ ] An answer with no citation and no name of the model is one text part; an empty answer has no part.
- [ ] An answer written in the citation form that the system prompt shows is cut into the element it cites.

**Affected Files/Modules:**
- `internal/ai/ask/ask.go` — the cut of an answer, and the citation form in the system prompt
- `internal/ai/ask/ask_test.go` — a group for the parts in `TestQuestion`

**Patterns to Follow:**
- `internal/llm/repair/repair.go:116-133`
- `internal/llm/repair/repair.go:25-28`
- `task:1`
- `task:2`
- `tasks/learnings.md:2064-2069`
- `tasks/learnings.md:1415-1420`

**Testable:** Yes — through the exported function, with answers of `llm.NewFake`.

**Certainty:** medium — `repair.fencedBlock` (`repair.go:116-133`) is the precedent of a cut of a model
answer by a form that the prompt asks for, but it cuts one block, and this cut reads many citations inline and
resolves each against the elements of the model.

**Blast radius:** low — a wrong cut shows a wrong link or mark; it writes nothing and sends nothing.

**Verification:** `task build:wasm`, then `go test -tags unit ./internal/ai/...`

**Depends on:** Task 1, Task 2

### Task 4: Answer a question through `AIService.Ask`

**Behavior:** `AIService.Ask(ctx, request)` reads `{ question, source, filename }`, resolves the
configuration and the API key as `Edit` does, adds a deadline of 5 minutes to the context, connects through
the connection that hides the API key, and answers the question through `internal/ai/ask`. The answer is
`{ parts, usage }`, with the keys `text`, `kind`, `name` and `in_model` on each part, and an empty list and
not null for no part. A refused request, a configuration with no provider or no API key, a failed call, the
deadline and a cancel answer the error envelope, with no model call for a refused request. A question sends
no report to the progress listener.

**Acceptance Criteria:**
- [ ] With a fake model, `Ask` answers the parts and the tokens of the answer; the keys of the answer are
  exactly `parts` and `usage`, and the keys of a part are exactly `text`, `kind`, `name` and `in_model`.
- [ ] A citation of a name that the model source does not declare answers a part with `in_model` false.
- [ ] An answer with no part answers `[]` for `parts`.
- [ ] A request with an unknown key, an empty question or an empty source answers an error and makes no model
  call.
- [ ] With no provider configured, or no API key for a provider that needs one, `Ask` answers the error that
  `Edit` answers, and makes no model call.
- [ ] Inside `synctest.Test`, a model that does not answer ends the call after exactly 5 minutes, with the
  error that the provider did not answer in 5m0s.
- [ ] A cancel of the context before the deadline answers `context canceled`.
- [ ] The answer hides the API key in the text of the model and in the error of a failed call.
- [ ] The progress listener hears nothing during a question.
- [ ] `TestCancellableCalls` finds `Ask` among the methods of `AIService` that take `context.Context` first,
  and `TestBindingNames` passes.
- [ ] Each new leaf sets HOME.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `Ask`, its deadline, and the wire types of its request, its answer and
  a part
- `internal/desktop/ai_service_test.go` — a group `ask` in `TestAIService`
- `internal/desktop/cancellable_calls_test.go` — `Ask` in the leaf of the group `methods`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:182-244`
- `internal/desktop/ai_service.go:298-316`
- `internal/desktop/ai_service.go:488-523`
- `internal/desktop/ai_service_test.go:903-950`
- `internal/desktop/ai_service_test.go:1206-1265`
- `internal/desktop/ai_service_test.go:2020-2140`
- `internal/desktop/cancellable_calls_test.go:16-21`
- `internal/desktop/binding_names_test.go:318-327`
- `tasks/learnings.md:1911-1916`
- `tasks/learnings.md:1917-1922`
- `tasks/learnings.md:1924-1929`
- `tasks/learnings.md:1966-1971`

**Testable:** Yes — through `desktop.NewAIService` and `Ask`, with `llm.NewFake`, `llm.NewBroken` and
`llm.NewUnresponsive`. The deadline and the cancel run in `testing/synctest`, with no real clock: the call
waits on the context, not on the network.

**Certainty:** high — `AIService.Edit` (`ai_service.go:182-244`) and its leaves (`ai_service_test.go:903-1265`)
do each step: the configuration, the API key, the deadline, the cancel, the hidden key and the wire types.

**Blast radius:** high — credential handling: the method resolves the API key and sends the model source to
the provider, and an answer that holds the key gives it to the page.

**Verification:** `task build:wasm`, then `go test -tags unit ./internal/desktop/...` and `task test:race`

**Depends on:** Task 3

## Summary

- 4 tasks, all in Go, up to the binding method that the page calls.
- Order: the list of elements first (Task 1), because the names of a question and the citations of an answer
  both resolve against it; then the facts and the prompt (Task 2); then the cut of the answer, which needs the
  prompt to show its form (Task 3); then the binding method, which wraps the answer for the page (Task 4).
- Criteria: criterion 2 (the facts) in Tasks 1 and 2; criterion 4 (the Go half: whether the model declares
  each cited element) in Tasks 1, 3 and 4; criterion 1 (the Go half: an answer holds no source) in Task 4.
  Criterion 3 (the links) and the mark that the panel shows are not in this change.
- Certainty: Task 1 and Task 4 repeat a pattern of the repo; Task 2 and Task 3 vary a precedent. No task is
  low: the queries, the model call and the service all have a precedent.
