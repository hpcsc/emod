# The prompt of a change holds the DCB brief when the change converts a context to DCB or the model has a DCB context

## Contents
1. Task 1: Write the DCB brief that the check stands behind
2. Task 2: Add the rules of the DCB check and the source of each DCB context to the DCB system prompt
3. Task 3: Give the DCB system prompt to a conversion and to each change of a model with a DCB context
4. Task 4: Take a conversion to DCB through `AIService.Edit`

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-011: Convert a context to DCB** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: "Convert to DCB" on a context). The design of the brief and of the
system prompt is in `docs/proposals/ai/02-semantic-model-review.md`, sections "DCB knowledge", "The brief",
"The system prompt" and "The conversion of a context"; the conversion is in
`docs/proposals/ai/03-desktop-ai-panel.md`, section "Convert to DCB".

This change adds the package `internal/ai/dcb` with the DCB brief and `dcb.SystemPrompt`, puts that system
prompt into the prompt of an edit, and lets `AIService.Edit` take a change that converts a context to DCB. The
model then gets the same guidance on tags, `decides_on` and the smallest boundary for each change that works
on DCB, and the check of each result keeps judging the tags, the `decides_on` clauses and the modes.

The criteria of the story that this change satisfies:

- The check of the result holds the `dcb/*` rules and the mode rules `dcb-in-aggregate-mode` and
  `aggregate-in-dcb-mode`, so a result that breaks them shows the new findings.
- The prompt of a conversion, and of each change to a context in DCB mode, holds the DCB brief: how an event
  declares its tags, how a command declares its `decides_on` clause, how to choose the smallest boundary that
  still protects each invariant, and the steps of a conversion. Each rule that the brief names is a rule of the
  check, and its example passes the check.

It also gives `AIService.Edit` the half of "Convert to DCB sends a change with that context as the focus" that
lives in Go: the request key that marks a change as a conversion.

How this change reads the criteria, where the story does not settle them:

- **The brief.** `internal/ai/dcb/brief.md`, embedded with `go:embed`, states each point of "The brief" in
  proposal 02: the tag form `tags { <key> = <field> }`, the `decides_on` form with `events` and a `where`
  predicate of `tag(<key>, <field>)` terms joined with `&&`, `||`, `!` and parentheses, as section 9 of
  `docs/dsl-reference.md` writes them; that in mode `dcb` the slices sit directly under the context and the
  invariants sit on the context; that the boundary of a command is the smallest set of event types and the
  narrowest predicate that still lets it check each invariant that it protects; what `&&` and `||` read; that a
  tag key names a concern that a decision routes on; and the steps of a conversion. Its one fenced `emod` block
  is a whole model cut from `examples/dcb_model.emod`. Skeletons with placeholders use a plain fence or inline
  code, so that no `emod` block holds a placeholder.
- **The DCB system prompt.** `dcb.SystemPrompt(model, contextName)` holds, in order: the brief; the rules of
  the DCB check, each with its description from `internal/linter` (each rule whose name starts with `dcb/`,
  and `dcb-in-aggregate-mode`, `aggregate-in-dcb-mode` and `spec/given-outside-boundary`, which judge a
  boundary too); and the emod source of the context as `formatter.Format` prints it, which holds its events
  with their fields and tags, its commands with their fields and `decides_on`, its flows, its invariants and
  the specs of its slices. Proposal 02 takes that last part from `export.ExportJSON`, but the JSON export holds
  no mode, no tags and no `decides_on` (`internal/export/json.go:47-118`), so the source carries them instead.
- **An empty context name.** `dcb.SystemPrompt(model, "")` holds the source of each DCB context of the model,
  in the order of the model, and is empty for a model with no DCB context. A DCB context is a context in mode
  `dcb` or `mixed`, the two modes in which the linter runs the `dcb/*` rules (`internal/linter/linter.go:122-140`).
  A name that the model does not declare gives the brief and the rules, with no source.
- **Where the brief joins the prompt.** `edit.Propose` adds the DCB system prompt to the system prompt of each
  attempt, after the grounding: for a conversion, the DCB system prompt of the context of the focus; for each
  other change, `dcb.SystemPrompt(model, "")`, which is empty for a model with no DCB context. The model is the
  one that `oracle.Run` already parses from the source of the request. The focus of a change that is not a
  conversion does not narrow it: a change focused on a context in aggregate mode of a model that also has a DCB
  context gets the brief too, because the model can still change the DCB context.
- **A conversion.** `edit.Request.ConvertToDCB` says that the instruction converts the context of the focus
  to mode `dcb`. `AIService.Edit` reads it from the boolean key `convert_to_dcb`, and refuses a conversion whose
  focus is missing or is not a context, before any model call. A request without the key is a change as
  before, so the page as it is keeps working.
- **The check.** No code of the check changes: `oracle.Check` runs the linter, which holds every rule above,
  and the repair loop compares each attempt with the baseline. A finding that the source already had does not
  count. An added `dcb/untagged-event` is an error, so the panel offers Try Again; the mode rules are
  warnings, so the panel offers "Accept with N new findings".

## Boundaries

**Out of scope:**
- A page that sends a conversion: no file under `internal/frontend` changes, and no request of the page holds
  `convert_to_dcb`.
- A typed instruction that asks for a conversion: it is a change as any other, and gets the brief only when the
  model already has a DCB context.
- A question in the ask mode: `internal/ai/ask` gets no brief.
- The suggestion schema, `dcb.Suggest`, `dcb.Render` and `parser.ParsePredicate`.
- The JSON export, the CUE export and `internal/cue/schema.cue`: they keep holding no mode, no tags and no
  `decides_on`.
- The grounding of `internal/ai/grounding`, the user turn of an edit, the number of attempts and the deadline
  of 10 minutes.
- The list of changes: an element that a conversion moves from an aggregate to its context lists as removed
  and added, as each element whose aggregate changes does today.
- A refusal of a conversion of a context that is already in mode `dcb`, or that the source does not declare.

**Deferred:** The suggestions for one `dcb/*` finding, their check and their render belong to the semantic
model review of proposal 02, which reuses `internal/ai/dcb` and `dcb.SystemPrompt` as this change names them.

## Codebase Context

- **The edit.** `edit.Propose` (`internal/ai/edit/edit.go:60-95`) parses the source with `oracle.Run`, builds the
  system prompt as `grounding.Text()` and `editPrompt` (`edit.go:19-21`, `edit.go:66-70`), and runs
  `repair.Generate` with `repair.WithBaseline`. `edit.Request` (`edit.go:23-28`) holds the instruction, the
  source, the file name and the focus. The leaves of `TestPropose` pin the system prompt with
  `require.Contains(..., grounding.Text())` (`internal/ai/edit/edit_test.go:325-332`), the added diagnostics of
  answers that never converge (`edit_test.go:165-205`), and a user turn that leaves out a sentence by its lines
  (`edit_test.go:395-408`). `hotel(t)` (`internal/ai/edit/changes_test.go:242-251`) reads
  `examples/specs_hotel.emod`, whose context `Reservations` is in aggregate mode with invariants and specs.
- **The focus.** `edit.Focus` (`internal/ai/edit/changes.go:31-58`) already takes a context as the focus: the
  changes of that context are in focus (`internal/ai/edit/changes_test.go:535-549`).
- **The grounding.** `grounding.Text()` (`internal/ai/grounding/grounding.go:12-28`) writes the CUE schema, each
  rule of `linter.Rules()` with its description, and each example model, `examples/dcb_model.emod` among them.
  Its test (`internal/ai/grounding/grounding_test.go:15-44`) checks each rule with its description.
- **The rules.** `linter.Rules()` and `linter.RuleDescription` (`internal/linter/descriptions.go:14-30`). The
  DCB rules are at `descriptions.go:46-51` and `spec/given-outside-boundary` at `descriptions.go:62`. The
  linter runs the mode rules by mode and the `dcb/*` rules in `dcb` and `mixed` mode
  (`internal/linter/linter.go:113-140`); a context with no mode is in aggregate mode (`linter.go:270-280`).
- **The embedded text.** `docs/dsl_reference.go` embeds `dsl-reference.md` beside it, and its test compares the
  file with the value (`docs/dsl_reference_test.go:15-24`). `internal/oracle/oracle_test.go:127-141` and
  `oracle_test.go:496-523` check each fenced `emod` block of a document with `oracle.Check`.
- **The language.** Section 9 of `docs/dsl-reference.md` (`docs/dsl-reference.md:749-809`) gives the tag form,
  the `decides_on` form and the predicate operators. `examples/dcb_model.emod` is canonical `emod fmt` output; its
  first 72 lines and a closing brace (the slices "Place Order" and "Authorize Payment") pass `emod validate`
  with no diagnostic.
- **The formatter.** `formatter.Format(model)` (`internal/formatter/formatter.go:15-41`) prints the version
  header, the model block, then each context.
- **The service.** `AIService.Edit` (`internal/desktop/ai_service.go:184-235`) decodes `editRequest`
  (`ai_service.go:564-570`) with `DisallowUnknownFields` and refuses a focus with no kind or name
  (`ai_service.go:328-346`); `focus.selected` (`ai_service.go:556-562`) gives the `edit.Focus`. Its leaves are in
  the group `edit` of `TestAIService` (`internal/desktop/ai_service_test.go:916-1000`), with a table of
  refusals (`ai_service_test.go:1106-1160`) and `editRequestWithFocusOf` (`ai_service_test.go:2343-2350`).

## Tasks

### Task 1: Write the DCB brief that the check stands behind

**Behavior:** The package `internal/ai/dcb` holds `brief.md` and embeds it with `go:embed`.
`dcb.SystemPrompt(model, contextName)` answers the brief. The brief states each point of "The brief" in
proposal 02, with the tag form and the `decides_on` form as section 9 of `docs/dsl-reference.md` writes them. It
says which part of a `tag(<key>, <field>)` term names the tag key and which names a field, as the validator and
`spec/given-outside-boundary` read them. Where its guidance answers a rule of the check, it names that rule in
one fixed form. Its one fenced `emod` block is a whole model cut from `examples/dcb_model.emod`.

**Acceptance Criteria:**
- [x] `dcb.SystemPrompt` of a model answers text that holds the whole of `brief.md` as the file in the package
  folder holds it.
- [x] Each rule name that the brief writes in its fixed form is a rule of `linter.RuleDescription`.
- [x] The rule names that the test reads from the brief include `dcb/untagged-event`, `dcb/query-too-broad`,
  `dcb/single-tag-everywhere`, `dcb/orphan-tag-key`, `dcb-in-aggregate-mode`, `aggregate-in-dcb-mode` and
  `spec/given-outside-boundary`, so a reader of the fixed form that finds nothing fails.
- [x] A copy of the brief with one rule name misspelled fails the rule check, and the failure names the
  misspelled name.
- [x] The brief holds at least one fenced `emod` block; each one passes `oracle.Check` with no diagnostic, and
  each of its lines is a line of `examples/dcb_model.emod`.
- [x] The brief states the steps of a conversion: the context gets `mode = dcb` with each slice directly under
  it, the invariants of each aggregate move to the context, each event gets tags for the entities that its
  invariants concern, each command gets a `decides_on` that reads the events that its invariants need, and each
  spec stays.

**Affected Files/Modules:**
- `internal/ai/dcb/brief.md` — new; the brief
- `internal/ai/dcb/prompt.go` — new; the embedded brief and `SystemPrompt`
- `internal/ai/dcb/prompt_test.go` — new; `TestSystemPrompt` with a group for the brief

**Patterns to Follow:**
- `docs/dsl_reference.go:1-8`
- `docs/dsl_reference_test.go:15-24`
- `internal/oracle/oracle_test.go:127-141`
- `internal/oracle/oracle_test.go:496-523`
- `internal/linter/descriptions.go:14-30`
- `internal/linter/descriptions.go:46-51`
- `docs/dsl-reference.md:749-809`
- `docs/proposals/ai/02-semantic-model-review.md:238-260`
- `tasks/learnings.md:448-452`
- `tasks/learnings.md:468-472`
- `tasks/learnings.md:601-605`
- `tasks/learnings.md:720-724`
- `tasks/learnings.md:1506-1511`

**Testable:** Yes — through `dcb.SystemPrompt`, `linter.RuleDescription`, `oracle.Check` and `examples.All()`,
with the text of `brief.md` read from the package folder.

**Certainty:** medium — `docs/dsl_reference.go` embeds a markdown file beside its package and
`oracle_test.go:127-141` checks each fenced `emod` block with `oracle.Check`; no file of the repo teaches how to
choose a DCB boundary, and no test judges that prose beyond its rule names and its example.

**Blast radius:** low — text that the model reads; the check judges each result and a person accepts it.

**Verification:** `go test -tags unit ./internal/ai/dcb/...`

**Depends on:** None

### Task 2: Add the rules of the DCB check and the source of each DCB context to the DCB system prompt

**Behavior:** After the brief, `dcb.SystemPrompt(model, contextName)` holds the rules of the DCB check, each
with its description, and then the emod source of the named context as `formatter.Format` prints it. With an
empty name it holds the source of each context in mode `dcb` or `mixed`, in the order of the model, and the
whole answer is empty for a model with no such context. A name that the model does not declare gives the brief
and the rules, with no source.

**Acceptance Criteria:**
- [x] The prompt holds each rule of `linter.Rules()` whose name starts with `dcb/`, and
  `dcb-in-aggregate-mode`, `aggregate-in-dcb-mode` and `spec/given-outside-boundary`, each with its
  description; it holds the description of no other rule.
- [x] For the context `Reservations` of `examples/specs_hotel.emod`, the prompt holds each line of that context
  as the example writes it: its invariants, its specs, and its events with their fields.
- [x] For the context of `examples/dcb_model.emod`, the prompt holds its `tags` blocks and its `decides_on`
  blocks as the example writes them.
- [x] For a model with two contexts, the prompt for one holds no line that only the other context writes.
- [x] With an empty name, for a model with a context in mode `dcb`, one in mode `mixed` and one in aggregate
  mode, the prompt holds the lines of the first two and no line that only the third writes.
- [x] With an empty name, a model with no context in mode `dcb` or `mixed` gives an empty prompt.
- [x] A name that the model does not declare gives a prompt that holds the brief and the rules, and no line of
  a context.
- [x] No leaf pins the wording of the prompt beyond the brief, the rule descriptions and the lines of the
  source.

**Affected Files/Modules:**
- `internal/ai/dcb/prompt.go` — the rules of the DCB check and the source of the context
- `internal/ai/dcb/prompt_test.go` — groups for the rules and for the context

**Patterns to Follow:**
- `internal/ai/grounding/grounding.go:12-32`
- `internal/ai/grounding/grounding_test.go:15-44`
- `internal/formatter/formatter.go:15-41`
- `internal/linter/linter.go:113-140`
- `internal/linter/linter.go:268-280`
- `internal/export/json.go:47-118`
- `internal/ai/edit/edit_test.go:395-408`
- `internal/ai/edit/changes_test.go:242-251`
- `tasks/learnings.md:1415-1420`
- `tasks/learnings.md:2119-2124`
- `task:1`

**Testable:** Yes — through `dcb.SystemPrompt` with models that `oracle.Parse` reads from `examples.All()` and
from small sources in the test, compared by their lines.

**Certainty:** medium — `grounding.Text()` (`grounding.go:17-20`) lists rules with their descriptions and
`formatter.Format` (`formatter.go:15-41`) prints a model; no code prints one context of a model alone, and the
meaning of an empty name is a choice that proposal 02 leaves open.

**Blast radius:** low — it prints source that the edit already sends, and reads no file and no setting.

**Verification:** `go test -tags unit ./internal/ai/dcb/...`

**Depends on:** Task 1

### Task 3: Give the DCB system prompt to a conversion and to each change of a model with a DCB context

**Behavior:** `edit.Request` gains `ConvertToDCB`. The system prompt of each attempt of `edit.Propose` holds,
after the grounding, `dcb.SystemPrompt` of the context of the focus for a conversion, and
`dcb.SystemPrompt(model, "")` for each other change, where the model is the one that `oracle.Run` parses from the
source of the request. A change to a model with no DCB context sends the system prompt that it sent before. The
check of each attempt does not change, so the added diagnostics of a conversion name the rules of the DCB check
that its result breaks.

**Acceptance Criteria:**
- [x] A conversion of the context `Reservations` of `examples/specs_hotel.emod` sends a system prompt that holds
  the grounding and `dcb.SystemPrompt` of that model and that context, in each request of the loop.
- [x] A change to `examples/dcb_model.emod` that is not a conversion sends a system prompt that holds
  `dcb.SystemPrompt(model, "")`, with or without a focus.
- [x] A change to a model with no DCB context that is not a conversion sends a system prompt that holds no line
  of the brief.
- [x] A conversion whose answers each keep an aggregate block in the context that they put in mode `dcb`
  answers a proposal that did not converge, whose added diagnostics name `aggregate-in-dcb-mode`.
- [x] A conversion whose answers each leave an event of the converted context with no tags answers
  `dcb/untagged-event` as an added error.
- [x] A conversion whose answers each add tags to an event but keep the context in aggregate mode answers
  `dcb-in-aggregate-mode` as added.
- [x] A `dcb/*` finding that another context of the source already had is not added.
- [x] A conversion whose answer the check passes against the baseline converges at attempt 1.
- [x] The leaves compare the added diagnostics as whole entries, and assert the system prompt by what it holds,
  not by its wording.

**Affected Files/Modules:**
- `internal/ai/edit/edit.go` — `Request.ConvertToDCB`, and the DCB system prompt in the system prompt
- `internal/ai/edit/edit_test.go` — a group for the DCB system prompt in `TestPropose`, and leaves for the
  findings of a conversion

**Patterns to Follow:**
- `internal/ai/edit/edit.go:19-28`
- `internal/ai/edit/edit.go:60-95`
- `internal/ai/edit/edit_test.go:160-230`
- `internal/ai/edit/edit_test.go:325-332`
- `internal/ai/edit/edit_test.go:395-408`
- `internal/ai/edit/changes.go:31-58`
- `internal/ai/edit/changes_test.go:242-251`
- `tasks/learnings.md:438-442`
- `tasks/learnings.md:2057-2062`
- `tasks/learnings.md:1415-1420`
- `task:2`

**Testable:** Yes — through `edit.Propose` with `llm.NewFake`, reading the system prompt of each request with
`Requests()`, and the added diagnostics of the proposal.

**Certainty:** high — `edit.Propose` already builds its system prompt from `grounding.Text()` (`edit.go:66-70`),
and its leaves pin that prompt (`edit_test.go:325-332`) and the added diagnostics of answers that never
converge (`edit_test.go:165-205`).

**Blast radius:** low — the system prompt gains fixed text and a reprint of the source that the edit already
sends; the check and the decision of a person do not change.

**Verification:** `go test -tags unit ./internal/ai/...`

**Depends on:** Task 2

### Task 4: Take a conversion to DCB through `AIService.Edit`

**Behavior:** `editRequest` gains the boolean key `convert_to_dcb`, and `AIService.Edit` passes it to
`edit.Request.ConvertToDCB`. A request with `convert_to_dcb` true and no focus, or with a focus whose kind is not
`context`, answers the error envelope and makes no model call. A request without the key is a change as before.

**Acceptance Criteria:**
- [x] With a fake model, a request with `convert_to_dcb` true and the focus `{ kind: "context", name }` sends a
  system prompt that holds `dcb.SystemPrompt` of that context, and answers the proposal with `in_focus` true for
  the changes of that context.
- [x] A conversion whose answer keeps an aggregate block under mode `dcb` answers an added record whose rule is
  `aggregate-in-dcb-mode`.
- [x] A request with `convert_to_dcb` true and no focus, or with a focus of kind `event`, answers an error that
  says a conversion to DCB needs the context as the focus, and makes no model call.
- [x] A request whose `convert_to_dcb` is not a boolean answers an error of reading the edit request, and makes
  no model call.
- [x] A request without `convert_to_dcb`, for a model with no DCB context, sends a system prompt that holds no
  line of the brief.
- [x] Each new leaf sets HOME.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `editRequest.ConvertToDCB`, its refusal, and the conversion in the request
  of `edit.Propose`
- `internal/desktop/ai_service_test.go` — leaves in the group `edit` of `TestAIService`, and rows of its
  refusals

**Patterns to Follow:**
- `internal/desktop/ai_service.go:184-235`
- `internal/desktop/ai_service.go:328-346`
- `internal/desktop/ai_service.go:551-570`
- `internal/desktop/ai_service_test.go:916-1000`
- `internal/desktop/ai_service_test.go:1106-1160`
- `internal/desktop/ai_service_test.go:2343-2350`
- `tasks/learnings.md:1924-1929`
- `tasks/learnings.md:1966-1971`
- `task:3`

**Testable:** Yes — through `desktop.NewAIService` and `Edit`, with `llm.NewFake` behind the connection of the
test.

**Certainty:** high — the focus of an edit request and its refusals (`ai_service.go:328-346`,
`ai_service_test.go:1106-1160`) have the shape of the new key and its refusal.

**Blast radius:** low — a request key of a binding that only the page of the app calls; the configuration, the
API key, the host and the deadline do not change.

**Verification:** `task build:wasm`, then `go test -tags unit ./internal/desktop/...`

**Depends on:** Task 3

## Summary

- 4 tasks.
- Order: the brief and its check first (Task 1), then the rest of the DCB system prompt (Task 2), then the edit
  that sends it and the findings of a conversion (Task 3), then the request key of the service (Task 4). Each
  task leaves the suite green: the package has no caller until Task 3, and the key has no sender in the page.
- Criteria: the DCB brief in the prompt of a conversion and of each change to a DCB context, with rule names
  that are rules of the check and an example that passes it, in Tasks 1, 2 and 3; the findings of the rules of
  the DCB check in the result of a conversion, in Tasks 3 and 4.
- Certainty: Tasks 3 and 4 repeat the prompt and the request key of the edit; Tasks 1 and 2 are medium, because
  the brief is new prose and one context printed alone has no precedent. No task is low.
- Blast radius: low for each task: no task touches the API key, the configuration, the host, or what a person
  must accept.
