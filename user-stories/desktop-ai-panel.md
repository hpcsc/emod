# AI Panel in the Desktop App

**Proposal:** `docs/proposals/ai/03-desktop-ai-panel.md`

## Overview

In a workshop, the facilitator shares the desktop app on the screen, and the group changes the model
together. The direct edits of the app change one node, one field or one arrow at a time. The changes that a
workshop asks for are structural: a new rule, a split of a view, a new name for an event in each place that
uses it. An agent user gets these changes through the MCP server. A domain expert, and many facilitators,
have no AI in the app where they work.

This feature puts an AI panel in the desktop app:

- The facilitator sets the provider and the API key in a dialog, with no shell and no edit of a file.
- The panel names the host that gets the model source.
- The facilitator types a change in words. The panel shows the change as a diff that passes the check, and
  nothing changes until a person accepts it.
- The panel answers questions about the model from the exact queries. It also gives the review, the first
  draft and the spec suggestions of the other AI proposals a place in the app.

The web viewer stays free of AI. The design is in
[the proposal](../docs/proposals/ai/03-desktop-ai-panel.md).

## Goals

The goals are G1 to G8 in [the proposal](../docs/proposals/ai/03-desktop-ai-panel.md): one AI panel with
its parts in order, the model call in the Go process, no AI code in the web viewer, an accepted change as an
unsaved edit, the check before Accept, a hidden panel with no AI configured, the provider and the host in
the header, and Cancel for a call that runs.

## Delivery Order

```mermaid
flowchart LR
    A["US-001<br/>Settings dialog"]
    B["US-002<br/>Key store"]
    C["US-003<br/>Panel and host"]
    D["US-004<br/>Change by instruction"]
    E["US-005<br/>Undo"]
    F["US-006<br/>Cancel"]
    G["US-007<br/>Ask"]
    H["US-008<br/>Review"]
    I["US-009<br/>New model"]
    J["US-010<br/>Suggest specs"]
    K["US-011<br/>Convert to DCB"]

    A --> B
    A --> C
    C --> D
    C --> G
    D --> E
    D --> F
    D --> H
    D --> I
    D --> J
    D --> K

    classDef critical fill:#fde68a,stroke:#b45309,stroke-width:2px,color:#1f2937
    class A,C,D critical
```

US-001 is the start: each other story needs the AI menu and the settings dialog. After the panel of US-003,
US-004 is the bottleneck: six stories use its proposal of a change, its diff and its Accept. The critical
path is four stories deep: the settings, the panel, the change by instruction, then any of the six stories
after it.

US-008 to US-010 also need the logic of other AI proposals: the review of
[02](../docs/proposals/ai/02-semantic-model-review.md), the questions and the draft of
[04](../docs/proposals/ai/04-model-from-conversation.md), and the spec suggestions of
[05](../docs/proposals/ai/05-spec-suggestions.md). US-011 delivers the DCB brief of 02 itself, so it needs
no other proposal.

## User Stories

### US-001: Set up the AI provider in the desktop app

**Goals:** G1

**Description:** As a facilitator who starts the app from the Finder or the Dock, I want to set the AI
provider and the model in a dialog, so that I can turn AI on with no shell and no edit of a file.

**Acceptance Criteria:**
- [ ] The menu bar has an AI menu with the item Settings…. Settings… opens a dialog with the provider
  (`anthropic` or `openai`), the endpoint, the model, the cheap model and the effort. The dialog shows a
  field only for the providers that use it.
- [ ] The dialog opens with the settings that the app uses at that time, from the same sources and in the
  same order as `emod ai status`.
- [ ] A setting that an environment variable gives shows as read-only, with the name of the variable. The
  variable wins over the file, so Save does not change what the app uses for that setting.
- [ ] Check sends one small request with the settings in the dialog, also before Save. The dialog shows the
  result and its tokens, or the error of the provider.
- [ ] Save writes the settings to `~/.config/emod/config` with mode `0600`. It keeps each line of the file
  that the dialog does not show, the comments too. After Save, `emod ai status` reports the same settings,
  and the next AI call of the app uses them with no restart.
- [ ] When the configuration refuses the settings, for example an unknown provider or the `openai` provider
  with no model, the dialog shows the error, and Save does not write the file.
- [ ] Below the fields, the dialog shows the source of the API key, for example `ANTHROPIC_API_KEY`, or that
  no key is set. It never shows the key, and the page of the app never gets the key.

**Context:** An app that starts from the Finder or the Dock has no environment of a shell, so
`~/.config/emod/config` is the usual source of its settings. The keys of the configuration, the order of
their sources and the support tier of each model come from the
[AI foundation](../docs/proposals/ai/completed/00-llm-foundation.md). The CLI and the app read the same file.
In this story, the API key still comes from the environment. A local server, such as Ollama, through the
`openai` provider needs no key. US-002 adds the key to the dialog.

### US-002: Keep the API key in the OS credential store

**Goals:** G1, G2

**Description:** As a facilitator, I want to type the API key once in the settings dialog and keep it in the
credential store of my OS, so that the app and the CLI use the key with no environment variable and with no
key in a plain file.

**Acceptance Criteria:**
- [ ] The settings dialog has an API key field for the `anthropic` and `openai` providers. Save puts the key
  in the OS credential store: the Keychain on macOS, the Credential Manager on Windows, and the Secret
  Service on Linux. `~/.config/emod/config` never holds the key.
- [ ] The store keeps each key under the provider and the host of the endpoint, for example
  `anthropic/api.anthropic.com` or `openai/openrouter.ai`. A change of the endpoint to another host does not
  send the key of the old host to the new host: the dialog asks for a key for the new host.
- [ ] emod takes the API key from the first source that gives one: `EMOD_AI_API_KEY`, then
  `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` for the provider, then the key store for the provider and the
  host. The CLI, the LSP and the desktop app use this order, so a key that the dialog saves also works in
  `emod ai`.
- [ ] `emod ai status` and the dialog name the source of the key, for example `the OS credential store` or
  `EMOD_AI_API_KEY`. Neither shows the key, and the page of the app never gets the key.
- [ ] When the OS credential store fails, for example on a Linux machine with no Secret Service, Save
  writes the key to `~/.config/emod/credentials.json` with mode `0600`, and the dialog names that file.
  When the store works again, the next Save removes the copy from the file.
- [ ] Clear removes the key of the provider and the host from the OS credential store and from the file.
- [ ] With `EMOD_AI_KEY_STORE=file`, emod reads and writes the key only in the file, and never opens the OS
  credential store.

**Context:** emod takes the API key only from the environment, and a configuration file that holds the key
is an error. An app that starts from the Finder has no environment of a shell, so with no key store an
`anthropic` user cannot use AI in the app. The key belongs to one provider and one host, so a user who
points the endpoint at a proxy or at a local server does not send the key of the old host to that server.

**Depends on:** US-001

### US-003: See which host gets the model, in the AI panel

**Goals:** G3, G6, G7

**Description:** As a facilitator, I want an AI panel that names the provider, the model and the host that
get the model source, so that I know where the model of the workshop goes before I send it.

**Acceptance Criteria:**
- [ ] AI ▸ Show AI Panel opens the panel beside the diagram, and closes it again.
- [ ] With no AI configured, the app hides the panel and each AI menu item except AI ▸ Settings…. After a
  Save in the settings dialog configures AI, the panel and the menu items show with no restart.
- [ ] The header of the panel shows the provider, the model and the host of the endpoint, for example
  `openai · llama3.1 · localhost:11434`. After a change of the settings, the header shows the new values.
- [ ] For a model outside the tested tier, the header shows the notice of the AI foundation.
- [ ] Until the first AI call of a session, the panel states that the model source goes to the host in the
  header.
- [ ] The static web viewer and the viewer of `emod diagram --serve` show no AI panel and no AI menu, and
  their files hold no AI code.

**Context:** The panel is the place where the later stories show their results. The web viewer runs in a
browser, which cannot hold a key safely, so AI stays in the desktop app. A team with confidential models
uses a local server through the `openai` provider, and the header lets the group see that before a call.

**Depends on:** US-001

### US-004: Change the model with an instruction

**Goals:** G1, G2, G4, G5

**Description:** As a facilitator in a workshop, I want to type a structural change in words and see it as a
diff that passes the check, so that the group can make a change that touches many elements and keep the
model valid.

**Acceptance Criteria:**
- [ ] The user types an instruction in the panel and sends it with Send, Cmd-Enter or Ctrl-Enter. A node
  that the user selects first is the focus of the change. The panel shows the progress of each attempt of
  the repair loop, and the header adds the tokens of each call to the tokens of the session.
- [ ] The panel shows the result before it changes anything: the notes of the model (its assumptions and
  its open questions), the list of the elements that the change adds, removes or changes, and the diff. The
  list marks each change outside the focus.
- [ ] The check compares the result with the text before the change, so the findings that the file already
  had do not count. With no new finding, the panel shows "Passes the check" and Accept. With new warnings
  or info findings only, it shows them and "Accept with N new findings". With a new error, it shows the
  errors and Try Again, and no Accept.
- [ ] Accept puts the new text in the source panel as an unsaved edit. The diagram redraws, the window
  shows unsaved work, and File ▸ Save writes the file. Close, Quit and the file watch behave as for a typed
  edit. The AI never writes the file.
- [ ] Reject discards the result, and nothing changes.
- [ ] When the text of the source panel changes before the result arrives, because the user types, the file
  reloads from disk or another file opens, the panel marks the result as out of date. Accept is then off,
  and "Run again on the current text" sends the instruction again.
- [ ] While the diagram holds an edit that the source panel does not hold, or the source panel shows a
  conflict, Send is off, and the panel tells the user to resolve the edit first.
- [ ] The model call, the repair loop and the check run in the Go process of the app. The page never gets
  the API key.

**Context:** The worked example of the proposal shows this flow for "A guest can extend a hold once, by one
more day" on `examples/specs_hotel.emod`. The check is the same check as `emod validate` and `emod lint`. A
valid change can still be wrong for the domain, so the notes state the assumptions of the model for the
group to discuss.

**Depends on:** US-003

### US-005: Undo an accepted AI change

**Goals:** G4

**Description:** As a facilitator, I want to undo the last AI change that the group accepted, so that the
group can try a change on the diagram and go back when it is wrong.

**Acceptance Criteria:**
- [ ] AI ▸ Undo AI Change puts back the text from before the last accepted change, through the same path as
  Accept: the diagram redraws, and the window shows unsaved work.
- [ ] Each Undo goes back one accepted change, so a series of Undo goes back through the accepted changes of
  the session in reverse order.
- [ ] Undo is on only while the source panel holds the text that the last accepted change wrote. After the
  user types, the file reloads from disk or another file opens, Undo AI Change is off.
- [ ] Undo never writes the file. File ▸ Save writes it.

**Depends on:** US-004

### US-006: Cancel an AI call that runs

**Goals:** G8

**Description:** As a facilitator, I want to stop an AI call that takes too long, so that a slow provider
does not block the workshop.

**Acceptance Criteria:**
- [ ] While a call runs, the panel shows Cancel. Cancel, or Escape in the panel, stops the call and its
  request to the provider.
- [ ] After Cancel, the panel shows that the call stopped, and nothing in the model changes.
- [ ] Cancel works for each call of the panel, and for Check in the settings dialog.
- [ ] After Cancel, the user can send a new instruction at once.

**Depends on:** US-004

### US-007: Ask a question about the model

**Goals:** G1

**Description:** As a domain expert in a workshop, I want to ask a question about the model in words and
get an answer from the exact references and paths of the model, so that the group gets a true answer with
no search of the diagram.

**Acceptance Criteria:**
- [ ] The panel has an ask mode. A question in ask mode never changes the text of the model.
- [ ] The answer takes its facts from the exact references and paths of each name that the question holds:
  the same answers as `emod references` and `emod trace`.
- [ ] Each model element that the answer names is a link. A click selects the node and starts the highlight
  of the exact model queries.
- [ ] A name in the answer that the model does not declare gets the mark "not in the model".

**Context:** The exact answers come from the
[model queries proposal](../docs/proposals/model-queries-proposal.md). The model only orders the facts and
puts them in words, so the facts of the answer stay true for the model.

**Depends on:** US-003

### US-008: Review the model from the panel

**Goals:** G1

**Description:** As a facilitator, I want to start the semantic review of the model from the app and see its
findings next to the lint findings, so that the group can challenge the model in the workshop.

**Acceptance Criteria:**
- [ ] AI ▸ Review Model, and the Review button in the panel, start the review of the open model.
- [ ] The findings show in the diagnostics panel next to the lint findings, each with an `AI` label and its
  confidence. The diagram marks the node of each element that has a finding.
- [ ] The facilitator can reject a finding, or send it to the panel as an instruction for a change.
- [ ] After a change of the text, each finding moves to its element in the new text. A finding whose element
  is gone drops out.

**Context:** The review logic comes from the
[semantic model review](../docs/proposals/ai/02-semantic-model-review.md). That proposal has no stories file.
Plan this story after the review exists.

**Depends on:** US-004

### US-009: Draft a new model from a description

**Goals:** G1

**Description:** As a facilitator who starts a new model, I want to describe the domain in words, answer the
questions of the AI, and get a draft with its assumptions, so that the workshop starts from a valid model
and the group sees each assumption.

**Acceptance Criteria:**
- [ ] File ▸ New Model from Description… opens the panel in its generation mode. With unsaved work in the
  window, the app first asks the question that it asks before an Open.
- [ ] After the user types the description, the panel shows the questions of the AI as a form with option
  buttons.
- [ ] After the answers, the panel shows the draft as a diagram, with its assumptions beside it. The draft
  passes the check.
- [ ] Accept opens the draft as a new model with no file. File ▸ Save then asks where to write it.

**Context:** The questions and the draft come from
[model from a conversation](../docs/proposals/ai/04-model-from-conversation.md). That proposal has no
stories file. Plan this story after the questions and the draft exist.

**Depends on:** US-004

### US-010: Suggest specs for a slice

**Goals:** G1

**Description:** As a domain expert, I want to see suggested Given-When-Then specs for a slice and pick the
ones that are true, so that the slice gets the rejection and branch specs that it does not have.

**Acceptance Criteria:**
- [ ] The context menu of a slice has the item Suggest Specs. The web viewer adds no such item.
- [ ] The panel shows the gaps of the slice, and each suggestion as a Given-When-Then card with a check box.
- [ ] Accept inserts the selected suggestions into the formatted model, and the result goes to the source
  panel as an unsaved edit, as for an accepted change.
- [ ] Accept makes no AI call.

**Context:** The gaps and the suggestions come from
[spec suggestions](../docs/proposals/ai/05-spec-suggestions.md). That proposal has no stories file. Plan
this story after the suggestions exist.

**Depends on:** US-004

### US-011: Convert a context to DCB

**Goals:** G1

**Description:** As a facilitator, I want to convert a context in aggregate mode to DCB from its context
menu, so that the group sees the tags and the `decides_on` clauses that the context needs, as one change to
accept or reject.

**Acceptance Criteria:**
- [ ] The context menu of a context in aggregate mode has the item Convert to DCB. A context in DCB mode, and
  the web viewer, have no such item.
- [ ] Convert to DCB sends a change with that context as the focus. The panel shows the result as for each
  other change: the list of changes, the diff, the check result, Accept and Reject.
- [ ] The check of the result holds the `dcb/*` rules and the mode rules `dcb-in-aggregate-mode` and
  `aggregate-in-dcb-mode`, so a result that breaks them shows the new findings.
- [ ] The prompt of a conversion, and of each change to a context in DCB mode, holds the DCB brief: how an
  event declares its tags, how a command declares its `decides_on` clause, how to choose the smallest
  boundary that still protects each invariant, and the steps of a conversion. Each rule that the brief names
  is a rule of the check, and its example passes the check.

**Context:** The DCB brief is the one described in
[DCB knowledge](../docs/proposals/ai/02-semantic-model-review.md#dcb-knowledge) of the semantic model
review. This story delivers the brief, and the review reuses it later. The rest of the DCB knowledge of that
proposal (the suggestions for one finding, their check and their render) belongs to the review. The check
keeps the tags and the `decides_on` clauses valid, but it cannot tell a correct boundary from a wrong one.
The brief tells the model how to choose the boundary.

**Depends on:** US-004

## Non-Goals

- AI in the static web viewer. AI in the viewer of `emod diagram --serve` is an open question of the
  [AI foundation](../docs/proposals/ai/completed/00-llm-foundation.md).
- An agent that edits in many steps with no Accept between them. Each change is one proposal and one
  decision.
- A general chat. The chat is about the open model only.
- Collaboration between users, or state on a server.
- A replacement for the direct edits on the diagram.
- New logic for the review, the generation or the spec suggestions. That logic belongs to proposals 02, 04
  and 05.

## Open Questions

- US-008 to US-010 need logic from proposals 02, 04 and 05. `clerk feature` cannot see a dependency on
  another feature, so it reports these stories as ready after US-004. Plan each of them only after its
  proposal delivers that logic: US-008 after the core review of 02, US-009 after the generator of 04, and
  US-010 after the gap list and the suggestions of 05.
- The open questions of [the proposal](../docs/proposals/ai/03-desktop-ai-panel.md#open-questions) apply: a
  command that prints the key, a CLI for edits, the chat history, the served viewer, and a large model.
