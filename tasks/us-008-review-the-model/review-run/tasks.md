# The facilitator starts the AI review of the open model from the app

## Contents
1. Task 1: Review the source that the page sends through AIService.Review
2. Task 2: Add the Review button to the chat, which shows the count of the findings
3. Task 3: Route the review of the chat through the status check and the tokens of the session
4. Task 4: Call AIService.Review from the desktop page so that Cancel ends the request
5. Task 5: Add AI ▸ Review Model, which opens the panel and starts the review

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-008: Review the model from the panel** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: the Review button). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, sections "The Review button", the row of `Review` in "The Go side",
and "Menus and keys", and in `docs/proposals/ai/02-semantic-model-review.md`, section "Desktop app" and Phase 6.

This change lets a facilitator start the semantic review of the open model from the app: with the Review button of
the AI panel, or with AI ▸ Review Model. The review runs in the Go process with the configured provider, through
`internal/ai/review`, and the chat shows how many findings it gave and how many the confidence threshold left out.

The criterion of the story that this change satisfies:

- AI ▸ Review Model, and the Review button in the panel, start the review of the open model.

How this change reads the criterion, where the story does not settle it:

- **What the review reads.** The text that the source panel holds and the name of the open file, as a change and a
  question send them. A model with no file sends no file name, and the findings then name the file `input.emod`,
  the name that the parse of the viewer gives pasted source, so that each finding and each node of the diagram
  name the same file.
- **The Review button.** It sits in the action row of the chat, after Send, in the change mode and in the ask mode
  alike. It is on while no call runs, no diagram edit is unresolved, and the source panel holds text; it is off
  otherwise, as Send is.
- **The call.** A review goes through the path of each call of the panel: the status check, the statement about the
  host, Cancel, Escape and the tokens of the session. The chat shows `The model is working on the review…` while it
  runs, and `The call stopped. The model did not change.` after a Cancel. A review sends no `ai:progress`, because it
  makes one model call and has no repair loop.
- **The result.** One line: `3 findings (0 below the confidence threshold 0.70)`, with `1 finding` for one, and the
  threshold with two decimals, from `findings`, `below_threshold` and `threshold` of the answer. One result shows at
  a time, so a review removes the proposal or the answer that the chat shows, as a Send does.
- **The threshold.** The app sets none: `AIService.Review` calls `review.Review` with no option, so the threshold is
  the default of the review.
- **A failure.** The chat shows the error line. A source that does not parse gets its parse errors, one on each
  line, and makes no model call. A failed review answers the error envelope with no usage, as a failed question
  does.
- **The deadline.** A review stops after 5 minutes with `the provider did not answer in 5m0s`, as a question does.
- **AI ▸ Review Model.** The item follows Show AI Panel and comes before Undo AI Change, and hides with them while AI
  is not configured. A click opens the panel and starts the review as the Review button does, with the focus on
  Cancel so that Escape stops it. While the Review button is off, the click opens the panel and starts nothing.

## Boundaries

**Out of scope:**
- The findings themselves on any surface: the diagnostics panel, the diagram, the chat. The chat shows their count
  only.
- A threshold that the facilitator sets in the app, and any change to the settings dialog.
- `internal/ai/review`: the prompt, the checks of the answer, the threshold and the drop of a repeat do not change.
- Progress lines for a review, a cache of reviews, and a critic pass.
- The AI guide in `site/content/docs/ai.md`.
- `internal/frontend/static`: the web viewer and `emod diagram --serve` do not change.

**Deferred:**
- Each finding of a review shown in the diagnostics panel, its mark on the diagram, its move with the text, and the
  actions on it.

## Codebase Context

- **The service.** `desktop.AIService` (`internal/desktop/ai_service.go`) has `Edit` (`:184-236`) and `Ask`
  (`:238-275`), each with a request type read with `DisallowUnknownFields` (`editRequestIn`, `askRequestIn`,
  `:329-367`), `configForCall` (`:401-419`) for the configuration and the API key, `s.connect` that hides the API key
  in each answer and error (`:54-71`, `:492-522`), a deadline constant (`:19-26`), and its tagged wire types
  (`:524-656`). `pipeline.ErrorJSON` writes the error envelope. A failed `Ask` answers the envelope with no usage.
- **The review.** `review.Review(ctx, model, source, filename, opts ...review.Option) (review.Report, error)` in
  `internal/ai/review/review.go`. `Report` has `Findings`, `Usage`, `Threshold` and `BelowThreshold`; each `Finding`
  embeds `diagnostic.Entry` (`Filename`, `Line`, `Column`, `Message`, `Severity`, `RuleName`) and adds `Element`
  (`Kind`, `Name`, `Scope`), `Confidence`, `Direction` and `Evidence`. A source that does not parse answers
  `*review.ParseError` with its `Diagnostics`. `Threshold` and `BelowThreshold` come from
  semantic-model-review/US-002.
- **The default file name.** `pipeline.ExtractRequest` (`internal/pipeline/pipeline.go:32-47`) names pasted source
  `input.emod` through the unexported constant `pastedSourceFilename`, and every node of the diagram that the
  viewer's parse answers carries that name in its position.
- **The chat.** `AIChat.mount(container, store, edit, setUndoAvailable, ask)` in
  `internal/frontend/desktop/ai-chat.js:185`. The action row holds Send (`:206-210`); `canSend` and
  `showWhichButtonsAreOn` (`:272-285`) keep it in step with the source panel, the running call and the diagram edit;
  `runCall(call, workingLine, start, showResult)` (`:408-438`) runs each call with Cancel, Escape and the error line;
  `convertToDCB` (`:362-384`) is a call started from outside the instruction field. The answer of mount is
  `{ showAttempt, undo, convertToDCB }` (`:618`).
- **The panel.** `AIPanel.mount(store, service)` (`internal/frontend/desktop/ai-panel.js:62-121`) gives the chat each
  call through `callAfterStatus` (`:123-139`), which asks the status first, refuses when AI is not configured, ends
  the statement about the host, and adds the tokens (`addTokens`, `:141-150`). `AIPanel.undo` (`:182-187`) is how the
  shell reaches the chat.
- **The page.** `aiPanelService` (`internal/frontend/desktop/platform.desktop.js:565-578`) calls each `AIService`
  method that takes a context through `cancelOnAbort` (`:613-617`); `TestCancellableCalls`
  (`internal/desktop/cancellable_calls_test.go`) enforces it for each such method. The shell's events are
  subscribed with `Events.On` (`:586-597`), and `TestShellEventNames` (`internal/desktop/event_names_test.go`) pairs
  them with the `EmitEvent` calls of `cmd/emod-desktop`.
- **The AI menu.** `newAIMenu` (`cmd/emod-desktop/ai_menu.go:21-33`) builds Show AI Panel and Undo AI Change; `apply`
  hides each item of `items` while AI is not configured. `TestAIMenuImplementation`
  (`internal/desktop/ai_service_test.go:2227-2302`) reads the shell's source, and its leaf at `:2251-2266` pins the
  items as `showPanel` then `undo`.
- **The guards.** `TestServiceWireKeys` (`internal/desktop/binding_names_test.go:180-345`) pairs the keys that the page
  reads and sends with the JSON tags of `ai_service.go`. It reads `\breport` in `ai-chat.js` as an attempt report and
  `\banswer` in `ai-panel.js` as the answer of a call (`tasks/learnings.md:2160-2165`), so the answer of a review in
  the page takes another name.
- **The stubs.** `internal/frontend/tests/bindings-stub.js:104-150` answers each cancellable `AIService` method with
  `cancellableCall`, whose `cancel` records `CancelCall`.

## Tasks

### Task 1: Review the source that the page sends through AIService.Review

**Behavior:** `AIService.Review(ctx, request)` reads the source and the file name that the page sends, reviews the
source with the configured model through `review.Review`, and answers the findings, the threshold, the number of
findings below the threshold and the tokens of the call.

**Acceptance Criteria:**
- [x] A review that succeeds answers `findings`, `threshold`, `below_threshold` and `usage` (`input_tokens`,
  `output_tokens`). Each finding has `file`, `line`, `column`, `severity`, `message`, `rule_name`, `confidence`,
  `direction`, `evidence` and `element` with `kind`, `name` and `scope`, the keys and the spelling of a diagnostic
  that the viewer's parse answers.
- [x] A review that finds nothing answers an empty list of findings, not null.
- [x] With a model answer that holds one finding at a confidence of 0.5 and two at 0.9, the answer holds the two
  findings, `below_threshold` 1 and `threshold` 0.7.
- [x] A request with no file name answers findings whose `file` is `input.emod`, the name that the viewer's parse
  gives pasted source.
- [x] A request with an unknown key, a request that is not JSON, and a source that is empty or only spaces each answer
  the error envelope and make no model call.
- [x] A source that does not parse answers the error envelope with each parse error on its own line, and makes no
  model call.
- [x] With AI not configured, or with no API key for the provider, the review answers the error envelope that `Edit`
  and `Ask` answer, and makes no model call.
- [x] A model that does not answer in 5 minutes gives `the provider did not answer in 5m0s`; a cancel of the context
  gives `context canceled`.
- [x] No answer holds the API key, also when the model echoes it.

**Affected Files/Modules:**
- `internal/desktop/ai_service.go` — `Review`, `reviewTimeout`, the request reader, and the wire types
  `reviewRequest`, `reviewReport`, `finding` and `findingElement`
- `internal/pipeline/pipeline.go` — the name of pasted source becomes exported, so that the desktop service names the
  same file as the viewer's parse
- `internal/desktop/ai_service_test.go` — a group `review` of `TestAIService`, after the group `ask`

**Patterns to Follow:**
- `internal/desktop/ai_service.go:238-275` (`Ask`)
- `internal/desktop/ai_service.go:352-367` (`askRequestIn`)
- `internal/desktop/ai_service.go:378-385` (`answerPartsOf`)
- `internal/desktop/ai_service.go:614-630` (`askRequest`, `answer`, `answerPart`)
- `internal/desktop/ai_service_test.go:1328-1571` (group `ask`; the deadline and cancel leaves at `:1509-1535` run in
  `testing/synctest` with `llm.NewUnresponsive`, and the HOME of each leaf is set first)
- `internal/pipeline/pipeline.go:32-47`
- `internal/ai/review/review.go:132-155`
- `tasks/learnings.md:1910-1928`
- `tasks/learnings.md:1965-1970`
- `tasks/learnings.md:1868-1873`

**Testable:** Yes

**Certainty:** high — the method repeats `Ask` with another package behind it.

**Blast radius:** high — the review sends the model source, its JSON export and the findings of the checks to the
provider, and reads the API key through `configForCall`.

**Verification:** `go test -tags unit ./internal/desktop/... ./internal/pipeline/...` passes.

**Depends on:** None

### Task 2: Add the Review button to the chat, which shows the count of the findings

**Behavior:** The chat has a Review button after Send. A click sends the text of the source panel and the name of the
open file as a review through the path of each call, and shows one line with the number of findings, the number below
the confidence threshold, and the threshold.

**Acceptance Criteria:**
- [x] `AIChat.mount` takes a review function after the ask function, and its answer has a `review` function that does
  what a click on Review does.
- [x] Review shows in the change mode and in the ask mode. It is off while a call runs, while the diagram holds an edit
  that the source panel does not hold, and while the source panel holds no text; it turns on again when each of these
  ends.
- [x] A click sends `source` and `filename`, and no other key; a model with no open file sends no file name.
- [x] While the review runs, the chat shows `The model is working on the review…`, Send and Review are off, and Cancel
  shows; the focus moves to Cancel.
- [x] An answer with three findings, 0 below and the threshold 0.7 shows `3 findings (0 below the confidence threshold
  0.70)`; an answer with one finding, two below and the threshold 0.75 shows `1 finding (2 below the confidence
  threshold 0.75)`.
- [x] Cancel and Escape stop the review and show `The call stopped. The model did not change.`; a late answer of a
  stopped review shows nothing.
- [x] An answer with an error shows the error line.
- [x] A review removes the proposal or the answer that the chat shows, and the attempts of the last change.
- [x] `TestServiceWireKeys` pairs the keys of the review request that the chat sends with the tags of `reviewRequest`,
  and requires each field that the chat reads off the answer of a review to be a key that `reviewReport` writes.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — the Review button, its rule, the review call, and the count line
- `internal/frontend/tests/ai-chat.test.js` — a group `a review`
- `internal/desktop/binding_names_test.go` — two leaves of `TestServiceWireKeys`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:202-285`
- `internal/frontend/desktop/ai-chat.js:362-384` (`convertToDCB`)
- `internal/frontend/desktop/ai-chat.js:397-438` (`sendQuestion`, `runCall`)
- `internal/frontend/desktop/ai-chat.js:472-478` (`askRequestOf`)
- `internal/frontend/tests/ai-chat.test.js:447-698` (group `cancel`)
- `internal/frontend/tests/ai-chat.test.js:2044-2345` (group `a conversion to DCB`)
- `internal/desktop/binding_names_test.go:248-336`
- `tasks/learnings.md:2160-2165`
- `tasks/learnings.md:2362-2367`
- `tasks/learnings.md:2104-2109`

**Testable:** Yes

**Certainty:** medium — `convertToDCB` and `runCall` are the precedents; no button but Send has been in the action
row, with a rule of its own that does not read the instruction field.

**Blast radius:** high — a click sends the model source to the provider.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 1

### Task 3: Route the review of the chat through the status check and the tokens of the session

**Behavior:** `AIPanel.mount` gives the chat a review function that asks the status first, refuses when AI is not
configured, ends the statement about the host, and adds the tokens of the review to the session.

**Acceptance Criteria:**
- [x] With AI configured, a review calls the review of the service after the status, and the session tokens grow by
  the usage of the answer.
- [x] With AI not configured, the review of the service is not called, the panel closes, and the chat shows `AI is
  not configured, so the review was not started.`
- [x] The first review of a session ends the statement that each AI call sends the model source to the host, as the
  first change does.
- [x] A review answer with an error and no usage leaves the session tokens as they were.
- [x] `TestServiceWireKeys` requires each field that `ai-panel.js` reads off the answer of a call to be a key of the
  review report too.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-panel.js` — the review function given to `AIChat.mount`
- `internal/frontend/tests/ai-panel.test.js` — leaves in the groups `the status before a call` and `tokens of the
  session`
- `internal/desktop/binding_names_test.go` — the leaf on the answer of a call

**Patterns to Follow:**
- `internal/frontend/desktop/ai-panel.js:86-94`
- `internal/frontend/desktop/ai-panel.js:123-150`
- `internal/frontend/tests/ai-panel.test.js:557-849`
- `internal/desktop/binding_names_test.go:326-336`

**Testable:** Yes

**Certainty:** high — the review repeats the path that `edit` and `ask` take through `callAfterStatus`.

**Blast radius:** low — the service refuses an unconfigured review again, and the tokens are a display.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 2

### Task 4: Call AIService.Review from the desktop page so that Cancel ends the request

**Behavior:** The desktop page calls `AIService.Review` with the request of the chat through `cancelOnAbort`, so a
click on Review in the mounted page reaches the service and a Cancel cancels the binding call.

**Acceptance Criteria:**
- [x] A click on Review in the mounted desktop page sends `AIService.Review` after `AIService.Status`, with the text of
  the source panel and the name of the open file, and no `AIService.Edit` or `AIService.Ask`.
- [x] A model with no open file sends no file name.
- [x] The count line of the answer shows in the panel, and no file is written, no unsaved work is reported, and the
  window title stays.
- [x] Cancel during a review cancels the binding call of `AIService.Review`.
- [x] `TestCancellableCalls` passes with `Review` among the methods that take a context first.

**Affected Files/Modules:**
- `internal/frontend/desktop/platform.desktop.js` — `aiPanelService.review`
- `internal/frontend/tests/bindings-stub.js` — `AIService.Review` through `cancellableCall`
- `internal/frontend/tests/platform.desktop.test.js` — a group `Review Model` of its own, beside `Undo AI Change`, with the
  fixtures of a review in one place

**Patterns to Follow:**
- `internal/frontend/desktop/platform.desktop.js:565-584`
- `internal/frontend/desktop/platform.desktop.js:607-617`
- `internal/frontend/tests/bindings-stub.js:104-150`
- `internal/frontend/tests/platform.desktop.test.js:1727-1801` (group `cancel`)
- `internal/frontend/tests/platform.desktop.test.js:1863-2022` (group `a question`)
- `internal/desktop/cancellable_calls_test.go:15-33`
- `tasks/learnings.md:1910-1915`

**Testable:** Yes

**Certainty:** high — `aiPanelService.ask` is the same call with another method.

**Blast radius:** high — this is the binding call that sends the model source to the provider.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes.

**Depends on:** Task 3

### Task 5: Add AI ▸ Review Model, which opens the panel and starts the review

**Behavior:** The AI menu has Review Model after Show AI Panel. A click opens the AI panel and starts the review as the
Review button does, with the focus on Cancel.

**Acceptance Criteria:**
- [x] The AI menu lists Show AI Panel, Review Model and Undo AI Change in that order, and Review Model hides with the
  others while AI is not configured.
- [x] A click on Review Model emits `ai:review-requested`, and `TestShellEventNames` passes with the page subscribed to
  it.
- [x] On `ai:review-requested`, the page asks the status, opens the panel, and starts the review with the text of the
  source panel and the name of the open file; the focus is on Cancel, and Escape on it stops the review.
- [x] While a call runs, or while the diagram holds an edit that the source panel does not hold, or while the source
  panel holds no text, `ai:review-requested` opens the panel and sends nothing.
- [x] `ai:review-requested` with no panel mounted throws nothing.
- [x] The leaf of `TestAIMenuImplementation` on the items of the AI menu requires `showPanel`, the item of Review
  Model and `undo`, in that order.

**Affected Files/Modules:**
- `cmd/emod-desktop/ai_menu.go` — the item Review Model
- `internal/desktop/ai_service_test.go` — the leaf of `TestAIMenuImplementation` on the items
- `internal/frontend/desktop/ai-panel.js` — `AIPanel.review`
- `internal/frontend/tests/ai-panel.test.js` — leaves of `AIPanel.review`
- `internal/frontend/desktop/platform.desktop.js` — the subscription to `ai:review-requested`
- `internal/frontend/tests/platform.desktop.test.js` — a group `the shell asking for a review`, nested in the group
  `Review Model` of Task 4 and using its fixtures

**Patterns to Follow:**
- `cmd/emod-desktop/ai_menu.go:21-36`
- `internal/desktop/ai_service_test.go:2251-2266`
- `internal/frontend/desktop/ai-panel.js:110-120`
- `internal/frontend/desktop/ai-panel.js:182-187`
- `internal/frontend/desktop/platform.desktop.js:586-597`
- `internal/frontend/tests/platform.desktop.test.js:2121-2178` (group `the shell asking for an Undo`)
- `internal/desktop/event_names_test.go:23-33`
- `tasks/learnings.md:2362-2367`
- `tasks/learnings.md:1044-1049`
- `tasks/learnings.md:1993-1998`
- `tasks/learnings.md:2174-2179`

**Testable:** Yes — the page side with vitest; the shell side through `TestShellEventNames` and
`TestAIMenuImplementation`, which read its source, and `go build ./cmd/emod-desktop/...` after `task build:desktop`.

**Certainty:** high — Undo AI Change is a menu item of the same kind that reaches the chat through the panel.

**Blast radius:** high — one menu click sends the model source to the provider.

**Verification:** `task test:viewer` passes with no Errors line; `go test -tags unit ./internal/desktop/...` passes;
`go vet ./cmd/emod-desktop/...` passes after `task build:desktop`.

**Depends on:** Task 4

## Summary

- 5 tasks. The service comes first, because the page binds to its wire keys; then the chat, the panel and the page,
  in the order a click travels; the menu last, because it reuses the path of the button.
- The criterion "AI ▸ Review Model, and the Review button in the panel, start the review of the open model" is
  covered by Tasks 2 to 5, with the service of Task 1 behind them.
- Tasks 1, 2, 4 and 5 are blast radius high: each sends, or is the path that sends, the model source to the provider.
  Task 2 is the only medium certainty; the others repeat `Ask`, `callAfterStatus`, `aiPanelService.ask` and Undo AI
  Change.
