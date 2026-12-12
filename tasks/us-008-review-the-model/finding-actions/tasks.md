# The facilitator acts on each AI finding from the diagnostics panel

## Contents
1. Task 1: Show the buttons of an added diagnostic in its row of the diagnostics panel
2. Task 2: Reject a finding for as long as the window shows the page
3. Task 3: Send a finding to the AI panel as an instruction with its element as the focus
4. Task 4: Describe the review in the AI guide

## Story Reference

`user-stories/desktop-ai-panel.md` → **US-008: Review the model from the panel** (goal G1 of
`docs/proposals/ai/03-desktop-ai-panel.md`: the Review button). The design is in
`docs/proposals/ai/03-desktop-ai-panel.md`, section "The Review button", and in
`docs/proposals/ai/02-semantic-model-review.md`, section "Desktop app" ("The facilitator can reject a finding. A
rejected finding stays hidden for the session." and "The facilitator can send a finding to the chat of the AI panel
as an instruction. The chat then proposes an edit through the repair loop, and the group accepts or rejects the
diff.").

This change gives each finding of the review two buttons in the diagnostics panel. Reject hides a finding that the
group does not accept. Send to AI panel turns a finding that the group accepts into a change: the chat sends an
instruction made from the finding, with its element as the focus, and shows the proposal as for each change. The AI
guide then describes the review from end to end.

The criterion of the story that this change satisfies:

- The facilitator can reject a finding, or send it to the panel as an instruction for a change.

How this change reads the criterion, where the story does not settle it:

- **Where the buttons are.** In the row of each finding in the diagnostics panel, after its detail: `Reject` and
  `Send to AI panel`. They are buttons, so Tab reaches them in the desktop app. A click on a button does only what the
  button says: the caret does not move and the diagram highlights nothing.
- **The session.** The page in the window. A rejected finding stays hidden until the window reloads the page or
  closes. A later review in the same page leaves out a finding of the same rule on the same element (the kind, the
  name and the scope); a finding of another rule on that element, or of that rule on another element, still shows.
- **What Reject takes away.** The finding leaves the diagnostics panel, and its mark leaves the diagram when no other
  finding is on its node.
- **The instruction.** It names the rule, the kind and the name of the element, the message and the direction of the
  finding. The panel opens, the chat switches to the change mode, writes the instruction into the instruction field,
  and sends it at once, with the element as the focus, as Convert to DCB sends its conversion. It goes through the
  status check, the progress of each attempt, Cancel, Escape and the tokens of the session, and the focus moves to
  Cancel. The result is a proposal, with `Focus: <kind> <name>`.
- **Try Again and Run again.** They send the same instruction with the same focus, whatever node is selected then. A
  focus that the model no longer declares widens to the whole model, as `AIService.Edit` reads each focus.
- **When it sends nothing.** While a call runs, or while the diagram holds an edit that the source panel does not hold,
  the click opens the panel and sends nothing, as Send is off then. With AI not configured, the panel refuses as for
  Send.
- **The finding after a send.** It stays in the panel. An accepted change moves it, or takes it away when its element
  is gone, as each change of the text does.
- **The guide.** A section `## Review the model` after `## Ask a question about the model`, and one paragraph in
  `## Data that leaves your machine` on what a review sends.

## Boundaries

**Out of scope:**
- A rejection that outlives the page: no comment in the source, no file beside the model.
- An undo of a rejection.
- A send that waits until a call ends or a diagram edit is resolved: the click sends nothing then.
- An instruction that the facilitator edits before it is sent: the chat sends it at once, and the field keeps it for a
  later Send.
- The review, its move and its marks: they do not change.
- AI code in `internal/frontend/static`: the viewer adds buttons to an added diagnostic, and names no AI, no review and
  no finding.

**Deferred:** None.

## Codebase Context

- **The added diagnostics.** `UI.setAddedDiagnostics(store, diagnostics, options)` in `internal/frontend/static/ui.js`
  keeps `store.addedDiagnostics` and draws each one in the diagnostics panel after the diagnostics of the parse, with
  its label and its detail; a click on its row emits `diagnostic:clicked` and highlights its node as
  `handleDiagnosticClick` (`ui.js:354-401`) does for a row of the parse. The CSS of a row is in
  `internal/frontend/static/viewer.html:344-380`. Its suite is `internal/frontend/tests/added-diagnostics.test.js`.
- **Items that a module adds.** `CtxActions.addedItemsOfMenu` and `runAddedItem`
  (`internal/frontend/static/ctx-actions.js:96-121`) run an item that a desktop module added, with the node of the menu.
- **The findings.** `AIFindings` (`internal/frontend/desktop/ai-findings.js`) holds the findings of the last review,
  shows them as added diagnostics with the label `AI`, gives the viewer a mark for the node of each, moves them after
  each change of the text, and drops them for another model. Its suite is `internal/frontend/tests/ai-findings.test.js`.
- **A call from outside the chat.** `convertToDCB` (`internal/frontend/desktop/ai-chat.js:362-384`) switches to the change
  mode, sends a change with a focus through `sendEdit` and `runCall`, and focuses Cancel; `sendAgain` (`:562-571`)
  sends a conversion again as a conversion and any other instruction with the focus of the selection
  (`selectedFocus`, `:480-484`). `AIPanel.mount` adds Convert to DCB with a run that opens the panel and calls the
  chat (`internal/frontend/desktop/ai-panel.js:110-120`).
- **The focus of a change.** `edit.Focus.scope` (`internal/ai/edit/changes.go:36-58`) widens to the whole model when no
  declaration has the kind and the name of the focus. `TestServiceWireKeys` pairs the keys of a focus that the chat
  sends with the tags of `focus` (`internal/desktop/binding_names_test.go:258-265`).
- **The guide.** `site/content/docs/ai.md` has `## Change the model with an instruction`, `### Undo an accepted change`,
  `### Convert a context to DCB`, `## Ask a question about the model` and `## Data that leaves your machine`, in that
  order. `TestAIGuide` (`internal/desktop/ai_guide_test.go`) pairs each label that the guide quotes with the source
  that shows it, cuts the guide with `sectionOf` (`:157-166`), and two of its leaves end the section on a question at
  `## Data that leaves your machine`.

## Tasks

### Task 1: Show the buttons of an added diagnostic in its row of the diagnostics panel

**Behavior:** An added diagnostic can carry buttons, each with a label and a function to run. The diagnostics panel
shows them in its row, after its detail, and a click on one runs its function with the added diagnostic and does
nothing else.

**Acceptance Criteria:**
- [ ] An added diagnostic with two buttons shows two buttons in its row, after its detail, in the order given.
- [ ] A click on a button runs its function with the added diagnostic, and emits no `diagnostic:clicked`, moves no
  caret and highlights no node.
- [ ] A click on the row outside its buttons does what a click on the row does without buttons.
- [ ] Each button is a button of type button, so Tab reaches it, and Enter or Space on it runs its function.
- [ ] A label with markup shows as text.
- [ ] A row with no buttons draws as it does without them.
- [ ] No file of `internal/frontend/static` names AI, a review or a finding.

**Affected Files/Modules:**
- `internal/frontend/static/ui.js` — the buttons of a row of an added diagnostic, and the click on them
- `internal/frontend/static/viewer.html` — the style of the buttons of a row
- `internal/frontend/tests/added-diagnostics.test.js` — a group `buttons`

**Patterns to Follow:**
- `internal/frontend/static/ui.js:299-409`
- `internal/frontend/static/ctx-actions.js:96-121`
- `internal/frontend/static/viewer.html:344-380`
- `tasks/learnings.md:2272-2277`
- `tasks/learnings.md:1861-1866`
- `tasks/learnings.md:526-530`

**Testable:** Yes

**Certainty:** medium — the added items of the context menu are the precedent for a function that a module adds; no
row of the viewer holds a control whose click must not reach the row.

**Blast radius:** low — the panel ships to the web viewer, where nothing adds a button.

**Verification:** `task test:viewer` passes with no Errors line.

**Depends on:** None

### Task 2: Reject a finding for as long as the window shows the page

**Behavior:** Each finding in the diagnostics panel has the button `Reject`. A click hides the finding for as long as
the window shows the page, also from a later review.

**Acceptance Criteria:**
- [ ] Each finding shows the button `Reject`.
- [ ] Reject takes the finding out of the diagnostics panel.
- [ ] Reject takes the mark off the node of the finding when no other finding is on that node, and keeps it when one
  is.
- [ ] A later review leaves out a finding of the same rule on the same element (kind, name and scope), and shows a
  finding of another rule on that element and a finding of that rule on another element.
- [ ] A move of the text keeps a rejected finding out.
- [ ] A new page, as after a reload, shows such a finding again at its next review.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-findings.js` — the button `Reject` and the rejected findings
- `internal/frontend/tests/ai-findings.test.js` — a group `reject`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:625-660`
- `task:1`
- `tasks/learnings.md:2084-2089`

**Testable:** Yes

**Certainty:** medium — the accepted proposals of the chat are a list that the page keeps for its life; a rejection
that a later review must still honour, keyed by the rule and the element, has no precedent.

**Blast radius:** low — it hides a finding and sends nothing.

**Verification:** `task test:viewer` passes with no Errors line.

**Depends on:** Task 1

### Task 3: Send a finding to the AI panel as an instruction with its element as the focus

**Behavior:** Each finding in the diagnostics panel has the button `Send to AI panel`. A click opens the AI panel, and
the chat sends an instruction made from the finding, with the element of the finding as the focus, as a change.

**Acceptance Criteria:**
- [ ] Each finding shows the button `Send to AI panel`.
- [ ] A click opens the panel, switches the chat to the change mode, writes the instruction into the instruction field,
  and sends one change with the instruction, the text of the source panel, the name of the open file, and the focus
  with the kind and the name of the element of the finding.
- [ ] The instruction holds the rule, the kind and the name of the element, the message and the direction of the
  finding.
- [ ] The focus moves to Cancel, and Escape stops the call.
- [ ] The proposal shows `Focus: <kind> <name>` for the element of the finding, also for a spec or an invariant.
- [ ] Try Again and Run again on the current text send the same instruction with the same focus, also when another
  node is selected then.
- [ ] While a call runs, or while the diagram holds an edit that the source panel does not hold, the click opens the
  panel and sends nothing.
- [ ] With AI not configured, the click sends no change, and the chat says that the instruction was not sent.
- [ ] The finding stays in the diagnostics panel after the send.
- [ ] `AIChat.mount` answers `sendInstruction(instruction, focus)`, which does what the click asks of the chat.

**Affected Files/Modules:**
- `internal/frontend/desktop/ai-chat.js` — `sendInstruction`, and Try Again and Run again with the focus of the call
- `internal/frontend/tests/ai-chat.test.js` — a group `an instruction from outside the chat`
- `internal/frontend/desktop/ai-panel.js` — gives `AIFindings` a function that opens the panel and calls
  `sendInstruction`
- `internal/frontend/tests/ai-panel.test.js` — leaves of the hand-off
- `internal/frontend/desktop/ai-findings.js` — the button `Send to AI panel` and the instruction of a finding
- `internal/frontend/tests/ai-findings.test.js` — a group `send to the AI panel`

**Patterns to Follow:**
- `internal/frontend/desktop/ai-chat.js:358-395`
- `internal/frontend/desktop/ai-chat.js:480-484`
- `internal/frontend/desktop/ai-chat.js:562-571`
- `internal/frontend/desktop/ai-panel.js:110-120`
- `internal/frontend/tests/ai-chat.test.js:2044-2345`
- `internal/frontend/tests/ai-panel.test.js:873-963`
- `internal/ai/edit/changes.go:36-58`
- `tasks/learnings.md:2362-2374`
- `tasks/learnings.md:2306-2311`

**Testable:** Yes

**Certainty:** medium — Convert to DCB is the precedent for a change sent from outside the chat with a focus; an
instruction that comes from a finding, and a Try Again that keeps a focus that no selection gave, vary it.

**Blast radius:** high — one click sends the model source to the provider.

**Verification:** `task test:viewer` passes with no Errors line.

**Depends on:** Task 1

### Task 4: Describe the review in the AI guide

**Behavior:** The AI guide has a section on the review: how to start it, what the chat and the diagnostics panel show,
how the findings follow the text, the marks, Reject, Send to AI panel, Cancel and Escape. Its section on the data that
leaves the machine says what a review sends.

**Acceptance Criteria:**
- [ ] The guide has `## Review the model` after `## Ask a question about the model` and before `## Data that leaves your
  machine`. The two leaves of `TestAIGuide` that end the section on a question at `## Data that leaves your machine`
  end it at `## Review the model`.
- [ ] The section quotes, as the app writes them, **Review**, **AI ▸ Review Model**, the form of the count line, the
  label `AI`, the detail of the confidence, **Reject**, **Send to AI panel** and **Cancel**, and says that Escape in the
  AI panel stops the review.
- [ ] The section says that a finding moves with its element as the text changes, leaves when its element is gone or
  another model opens, stays where it was while the text does not parse, and that the review never changes the text.
- [ ] The section says that a rejected finding stays hidden until the window reloads the page or closes.
- [ ] `## Data that leaves your machine` says that a review sends the model source, its JSON export and the diagnostics
  of the checks to the host that the header of the AI panel names, with the API key for that host.
- [ ] `TestAIGuide` pairs each quoted label with the source that shows it, written with its quotes, and reads the
  labels that another section also quotes (`Reject`, `Cancel`) in the section on the review only; a rename of one label
  in its source fails its row.

**Affected Files/Modules:**
- `site/content/docs/ai.md` — the section on the review, and a paragraph on what a review sends
- `internal/desktop/ai_guide_test.go` — new leaves of `TestAIGuide`, and the end of the section on a question

**Patterns to Follow:**
- `internal/desktop/ai_guide_test.go:79-104`
- `internal/desktop/ai_guide_test.go:106-155`
- `internal/desktop/ai_guide_test.go:157-175`
- `site/content/docs/ai.md:372-449`
- `site/content/docs/ai.md:449-476`
- `tasks/learnings.md:2195-2200`
- `tasks/learnings.md:2279-2284`

**Testable:** Yes

**Certainty:** high — each AI story of the panel added its section and its rows to `TestAIGuide` in the same way.

**Blast radius:** low — documentation and its guard.

**Verification:** `go test -tags unit ./internal/desktop/...` passes; renaming `Reject` in `ai-findings.js` makes a row
of `TestAIGuide` fail.

**Depends on:** Task 2, Task 3

## Summary

- 4 tasks. The viewer's buttons first (Task 1); then the two actions, Reject (Task 2) and Send to AI panel (Task 3),
  which do not depend on each other; the guide last, because it quotes the labels of every part of the review.
- The criterion "The facilitator can reject a finding, or send it to the panel as an instruction for a change" is
  covered by Tasks 1 to 3; Task 4 documents the whole review.
- Task 3 is blast radius high: one click sends the model source to the provider. Tasks 1 to 3 are medium certainty;
  Task 4 repeats the guide rows of earlier stories.
