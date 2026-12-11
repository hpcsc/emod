# Model from a Conversation: the Generator

**Proposal:** `docs/proposals/ai/04-model-from-conversation.md`

## Overview

The first `.emod` file is the hardest step for a new user. The facilitator knows the business process, but
the structure of an event model is not obvious: contexts, slices, the four slice patterns, past-tense
events and imperative commands. A generator that writes a full model in one step fills each gap in the
description with a guess. The draft passes the check, it looks finished, and it hides each guess. In a
workshop, these gaps are the questions that the group exists to answer.

This file holds the stories of Phase 1 of the proposal, the generator:

- The generator reads a description and asks up to seven questions about the gaps that change the structure
  of the model.
- The user answers each question with an option or a free answer. A question with no answer becomes an
  assumption.
- The generator writes a draft that passes the full check after the repair loop. The draft states each
  assumption, and each rule from the answers, as a comment.

The generator has no surface of its own. The caller is the surface that runs it: first the "New Model from
Description" mode of the AI panel, in desktop-ai-panel/US-009, which comes after these stories. The command
`emod ai generate`, the MCP prompt and the evaluation corpus are not in this file. The design is in
[the proposal](../docs/proposals/ai/04-model-from-conversation.md).

## Goals

The goals are G1 to G7 in [the proposal](../docs/proposals/ai/04-model-from-conversation.md). These stories
deliver the part of G1 to G5 and G7 that the generator holds: the questions, the answers, the draft that
passes the full check, its assumptions, and an honest result when the repair loop does not converge.

## Delivery Order

```mermaid
flowchart LR
    A["US-001<br/>Questions"]
    B["US-002<br/>Answers as text"]
    C["US-003<br/>Draft and assumptions"]
    D["US-004<br/>Draft in DCB"]

    A --> B
    A --> C
    C --> D

    classDef critical fill:#fde68a,stroke:#b45309,stroke-width:2px,color:#1f2937
    class A,C,D critical
```

US-001 is the start: the answers and the draft both need the questions. After it, US-002 and US-003 can
run at the same time. The critical path is three stories deep: the questions, the draft with its
assumptions, then the draft in DCB.

desktop-ai-panel/US-009 needs US-001 and US-003. US-004 also needs the DCB brief that
desktop-ai-panel/US-011 delivers.

## User Stories

### US-001: Ask the questions that a description leaves open

**Goals:** G2

**Description:** As a facilitator who starts a model from a description, I want the generator to ask about
the gaps in the description that change the structure of the model, so that the group answers them before
the draft and the draft does not fill them with guesses.

**Acceptance Criteria:**
- [ ] For a description, the generator gives at most seven questions. It numbers them from 1, in the order
  of the model. Each question has a topic, a text and up to four options, and the generator gives the
  options the letters A to D in order. The topic is one of `actors`, `outcomes`, `boundaries`, `order`,
  `failures`, `external-systems` and `consistency`.
- [ ] The questions come from one call to the model at effort `medium`. The call sends the description. It
  tells the model to ask only about a gap that changes the structure of the model, and to ask no question
  when the description has no such gap.
- [ ] The call tells the model to ask a `consistency` question only when the description names a rule that
  spans two or more entities, for example "a member holds at most five copies at one time".
- [ ] When the model asks no question, the generator gives an empty list, and the draft can start with no
  answers.
- [ ] When the response of the model does not fit the form of the questions, for example eight questions,
  five options for one question, or a topic outside the list, the generator gives an error that names the
  problem, and no questions.
- [ ] The generator gives the tokens of the call. When the call fails, or the caller cancels it, the
  generator gives the error, the tokens of the call, and no questions.

**Context:** This story has no surface of its own. desktop-ai-panel/US-009 gives it its first surface: the
AI panel shows the questions as a form with option buttons. The command `emod ai generate` of Phase 2
prints them later. The worked example of the proposal shows four questions for a description of inbound
customer email. The model writes the questions, so their words change from run to run. The criteria fix
the form of the questions and the instructions of the call, not the words. A question is worth the time of
the group only when its answer changes the structure of the model: for example, an external event in place
of a command, or a slice that the draft leaves out.

### US-002: Read the answers from lines of text

**Goals:** G2, G4

**Description:** As a facilitator who types the answers, or a script that keeps them in a file, I want to
answer each question with a short line such as `2B` or `2: The mail provider sends a webhook`, so that I can
pick an option or write my own answer in one form for the prompt and for a file.

**Acceptance Criteria:**
- [ ] `2B` picks option B of question 2. `2: <text>` gives `<text>` as a free answer to question 2. The
  generator accepts a letter in lower case, and spaces around the number, the letter, the colon and the
  text.
- [ ] One line holds one free answer, or one or more option answers with spaces between them, for example
  `1A 2B 3A 4A` as in the worked example. A free answer takes the rest of its line.
- [ ] A question that no line answers stays open, and US-003 makes it an assumption. Text with no answer
  leaves each question open.
- [ ] A line that names a question that does not exist, a letter that its question has no option for, a
  second answer to one question, or text in neither form, for example `two: yes`, gives an error. The error
  names the line and the problem, and the generator gives no answers.
- [ ] The generator gives each answer with the number of its question, and its option letter or its text.
  This is the form of `answers` in the `--json` object of the proposal.

**Context:** This story has no surface of its own. Its first surface is the prompt for the answers and
`--answers <file>` of `emod ai generate`, Phase 2 of the proposal, which is not in this file.
desktop-ai-panel/US-009 takes the answers from a form with option buttons, so this story is not on its
path. A script answers in two steps: it gets the questions, then it gives a file of answers, so the script
never waits for a prompt. An error stops the run before the call for the draft, so a wrong answers file
costs no tokens.

**Depends on:** US-001

### US-003: Draft a model that passes the check, with its assumptions

**Goals:** G1, G3, G4, G5, G7

**Description:** As a facilitator, I want a draft from the description and the answers that passes the full
check and states each assumption, so that the workshop starts from a valid model and the group sees each
guess that the draft holds.

**Acceptance Criteria:**
- [ ] The generator asks for the draft in one call at effort `high`, or at the effort that the caller sets.
  The call sends the description, each question with its answer, and each question with no answer as a gap
  to state as an assumption. The caller can also skip the questions. The call then tells the model to state
  each gap of the description as an assumption.
- [ ] The prompt of the draft holds the grammar of emod: the CUE schema that `emod schema` prints, and a
  summary of `docs/dsl-reference.md` with the four slice patterns, `screen` and `shows`, `flow`, `fields`,
  `source = external(...)`, `type` and `description`. It holds each lint rule in the words of the linter,
  so a new lint rule reaches the prompt with no edit of the prompt. It holds the example
  `examples/all_patterns.emod`, which passes the check.
- [ ] The prompt holds the house rules of the draft: a comment `# Assumption <n>: <text>` above `model` for
  each assumption, a comment `# Rule: <text>` above the slice that a rule from the answers constrains, a
  `description` of one sentence on each slice, the aggregate style, and no `spec` and no `invariants` block.
  It also asks for a trigger with the view that it reads when a person starts a step, an event for each
  failure that the business records, and a translation for each external system.
- [ ] The repair loop runs the full check on each attempt: the parser, the validator and the linter. A draft
  passes only with no finding of any severity, info included. Each attempt that does not pass sends its
  findings back with their rule names, up to the limit of attempts: 4, or the limit that the caller sets.
- [ ] While the loop runs, the generator reports each attempt to the caller: its number, the limit and its
  findings.
- [ ] For a draft that passes, the generator gives the draft text, that it passed, the number of attempts,
  the assumptions in the order of their `# Assumption` comments, and the rules, each with its text and the
  name of the slice below its `# Rule:` comment. For the draft of the worked example of the proposal, it
  gives the two assumptions, and one rule on the slice "Classify Email".
- [ ] When the loop reaches the limit with findings, the generator gives the last draft, that it did not
  pass, the number of attempts and the findings that stay. It never reports that the draft passed.
- [ ] The generator gives the tokens of the draft: the sum of each attempt. When a call fails, or the caller
  cancels the run, the generator gives the error, the tokens of the attempts before it, and no draft.

**Context:** This story has no surface of its own. desktop-ai-panel/US-009 gives it its first surface: the
AI panel shows the draft as a diagram, with its assumptions beside it. The command `emod ai generate` of
Phase 2 writes it to a file later. In the worked example, the first attempt has two findings,
`automation/missing-todo-list` and `view/never-read`, and the second attempt passes. The check proves that
the draft is valid, not that it is true for the domain, so the assumptions are the part that the group
checks with the domain experts. The draft holds no spec, because the lint rules `spec/command-without-spec`
and `spec/no-rejection-path` then ask for a spec and a rejection on each command, and the model invents
rules to meet them. The `# Rule:` comments carry the stated rules to the Specify step. The parts of this
story ship as one: a draft that passes the check with no assumptions is the generator that the proposal
argues against, because it looks finished and hides each guess.

**Depends on:** US-001

### US-004: Draft in DCB when the answers name a rule across entities

**Goals:** G1, G5

**Description:** As a facilitator whose domain has a rule that spans two or more entities, I want the draft
to use DCB for that rule, so that the draft protects the rule with tags and `decides_on` clauses and does
not force the entities into one aggregate.

**Acceptance Criteria:**
- [ ] When the questions hold a `consistency` question with an answer, the prompt of the draft adds the DCB
  brief and the example `examples/dcb_model.emod`. It tells the model to put a rule that the answer
  confirms across two or more entities in a context with `mode = dcb`, with `tags` on its events and
  `decides_on` on its commands.
- [ ] With no `consistency` question, or with no answer to it, the prompt holds neither the DCB brief nor
  the DCB example, and asks for the aggregate style.
- [ ] A DCB draft passes the same full check as each other draft. The repair loop sends back each finding
  of the `dcb/*` rules and of the mode rules `dcb-in-aggregate-mode` and `aggregate-in-dcb-mode`.
- [ ] In a DCB context, the draft states the rule as a `# Rule:` comment above the slice that it constrains,
  and holds no `invariants` block. The generator gives the rule with the name of that slice, as for a slice
  in an aggregate.

**Context:** This story has no surface of its own. desktop-ai-panel/US-009 gives it its first surface. The
`consistency` topic is the only way to DCB. The aggregate style is the common form that most readers know,
so the draft uses DCB only when the group confirms a rule across entities. The DCB brief is the one in
[DCB knowledge](../docs/proposals/ai/02-semantic-model-review.md#dcb-knowledge), and desktop-ai-panel/US-011
delivers it for Convert to DCB. `clerk feature` cannot see a dependency on a story of another feature, so
plan this story after desktop-ai-panel/US-011 merges. The check keeps the tags and the `decides_on` clauses
valid, but it cannot tell a correct boundary from a wrong one. The brief tells the model how to choose the
boundary.

**Depends on:** US-003

## Non-Goals

- The command `emod ai generate`: its flags, the prompt for the answers, the progress lines, `--json`, the
  token line, the exit codes and `--strict`. That is Phase 2 of the proposal.
- The MCP prompt `model-domain`, and the generation mode of the AI panel. That is Phase 3 of the proposal,
  and desktop-ai-panel/US-009.
- The evaluation corpus. That is Phase 4 of the proposal.
- A second round of questions, or a free chat.
- Specs and invariants in the draft. The Specify step and the
  [spec suggestions](../docs/proposals/ai/05-spec-suggestions.md) turn the `# Rule:` comments into them.
- A model from code or artifacts that a team has already, which is
  [07](../docs/proposals/ai/07-model-import.md), and edits to a `.emod` file that exists, which is the AI
  panel of [03](../docs/proposals/ai/03-desktop-ai-panel.md).
- New DSL syntax.

## Open Questions

**What is left of the proposal.**

- **G6 has no story in this file.** Phase 3 lets the MCP prompt `model-domain` serve the prompt of the
  generator, and desktop-ai-panel/US-009 calls the generator.
- **G1 to G5 and G7 are served in part.** The rest of each goal is in Phase 2: the command
  `emod ai generate` (G1), the command that asks the questions (G2), `--json` with the assumptions (G3),
  `--answers` and `--no-questions` (G4), and the command that shows the findings that stay, exits with
  code 1, and writes nothing with `--strict` (G7). `clerk feature` marks a goal merged when each of its
  stories merges, so after these four stories merge it reports these six goals as merged, and Phase 2 is
  still not built.
- **Phase 2 (the CLI), Phase 3 (the MCP prompt and the AI panel) and Phase 4 (the evaluation corpus) have
  no story in this file.** desktop-ai-panel/US-009 covers the AI panel part of Phase 3.

**Assumptions in these stories.**

- **The answers on one line.** The proposal says "one line for each question", but its worked example
  answers `1A 2B 3A 4A` on one line. US-002 accepts both, and a free answer takes the rest of its line.
- **Lower case and spaces.** US-002 accepts `2b` and `2 : text`. The proposal does not say.
- **A response that breaks the form of the questions.** US-001 gives an error for more than seven questions,
  more than four options or an unknown topic. It does not keep the first seven questions or the first four
  options.
- **A `consistency` question with no answer.** US-004 uses the aggregate style, and US-003 makes the gap an
  assumption.
- **The example has specs.** `examples/all_patterns.emod` holds specs and an `invariants` block, and the
  house rules forbid both in the draft. US-003 assumes that the house rules of the prompt win over the
  example. Another choice is an example with no specs for the prompt of the draft.
- **The format and the arrange step.** The proposal puts `formatter.Format` and `arrange.Model` on the
  draft that passes in Phase 2. desktop-ai-panel/US-009 opens the draft as a new model before Phase 2. These
  stories leave the step in Phase 2. If the AI panel needs the draft in the layout of `emod fmt`, add the
  step to US-003 or to desktop-ai-panel/US-009.
- **The comment on a draft that does not pass.** The proposal writes
  `# DRAFT DID NOT PASS THE CHECK: <n> diagnostics` at the top of the file. US-003 gives the last draft and
  its findings, and the surface writes the comment.
- **An assumption for each open question.** The generator tells the model to state an assumption for each
  question with no answer, but it does not check that the draft holds one.
- **The first surface of US-002.** desktop-ai-panel/US-009 takes the answers from a form, so US-002 gets no
  surface until Phase 2. Plan US-002 with Phase 2 if Phase 2 starts much later.
- **The first header comment.** The draft of the worked example starts with "Draft by `emod ai generate`.
  Check each assumption with the domain expert." A draft from the AI panel does not come from that command.
  These stories do not ask for the comment.

**Open questions of the proposal.** A second round of questions, a record of the questions and the answers
beside the draft, specs in the draft, and the limit for DCB are in
[the proposal](../docs/proposals/ai/04-model-from-conversation.md#open-questions).
