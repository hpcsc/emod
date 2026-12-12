# `emod ai specs --format json` prints the result of a run as one JSON document

## Contents
1. Task 1: Print a run of emod ai specs as one JSON document with --format json, and refuse any other format
2. Task 2: Give each slice result of the document its gaps
3. Task 3: Write one spec block as emod fmt writes it
4. Task 4: Give one spec the JSON object that emod export writes for it
5. Task 5: Give each slice result of the document its suggested specs as data and as emod source
6. Task 6: Give the document the diagnostics of a slice that does not converge and the error of a failed call
7. Task 7: Print the document after the write of --apply

## Story Reference

`user-stories/spec-suggestions.md` → **US-006: Read the suggestions as JSON** (goal G1 of
`docs/proposals/ai/05-spec-suggestions.md`). The section "Interface" of the proposal gives `emod ai specs` the flag
`--format text|json`, and says that `--format json` returns "for each slice, the gaps, the suggested specs as
structured data and as `.emod` text, the check result and the attempts; then the diff and the token usage". The
story's Context says why: a script around emod reads the result with no parse of the text output, and the structured
data of a suggestion is what a Given-When-Then card shows.

This change adds `--format json` to `emod ai specs`. With it, the command makes the same calls as with no flag and
prints one JSON document on stdout, and nothing else: the result of each slice with its gaps, its suggested specs as
data and as emod source, whether it converged, its attempts, the diagnostics of its last attempt when it did not, and
its tokens; then the source with the suggestions, the diff and the tokens of the run.

The criteria of the story that this change satisfies:

- `emod ai specs <file> --format json` prints one JSON document on stdout, and nothing else on stdout. For each
  slice, the document holds the gaps, the suggested specs as structured data and as `.emod` text, the check result
  and the number of attempts. Then it holds the diff and the token usage.
- Each gap holds its kind, its slice, the element under test, and the finding that it carries. A gap that no lint
  rule reports holds no finding.
- For a slice that does not converge, the document holds the diagnostics of its last attempt and no suggestion. The
  exit codes are the exit codes of the text output.
- For the same answers of the language model, the JSON and the text output hold the same gaps, the same suggestions
  and the same diff.
- With no AI configured, the document says so and holds the setup steps, and the exit code is 0. `--format` with a
  value other than `text` or `json` stops the command with exit code 1.

How this change reads the criteria, where the story does not settle them:

- **The keys follow the Go result.** The document holds `configured`, then `notice`, `slices`, `source`, `diff`,
  `usage`, `written` and `error`; `slices`, `source`, `diff` and `usage` are the fields of `suggest.Result`. A slice
  result holds `name`, `gaps`, `specs`, `converged`, `attempts`, `diagnostics` and `usage`, the fields of
  `suggest.SliceResult`. `usage` holds `input_tokens` and `output_tokens`, as the answers of the desktop service do.
  `source`, the whole file as `emod fmt` writes it with the specs of each slice that converged, is in the Go result,
  and a script can write it with no second call. `notice`, `written` and `error` are left out when they have no value.
- **A gap.** A gap holds `kind`, `slice`, `context` and `aggregate`, then the keys of the elements that its kind names,
  each as a name or a list of names (`command`, `invariants`, `event`, `outcome_events`, `view`, `automation`,
  `on_event`), then `boundary` and `findings`. The element under test is `command`, `view` or `automation`, by the
  kind. `findings` holds the records of `emod lint --format json`, and is an empty list for a gap that no lint rule
  reports.
- **A suggested spec.** A spec holds `spec`, the object that `emod export --format json` writes for a spec in a model,
  and `source`, the `spec` block as `emod fmt` writes it at column 0. emod has one JSON form of a spec.
- **The check result** is `converged` with `diagnostics`: the records of the diagnostics of the last attempt for a
  slice that does not converge, and an empty list for a slice that converges. Their lines count the lines of the file
  as `emod fmt` writes it with the specs of the last attempt added, as the text output prints them, and their `file`
  is the path of the user's file. A script matches them by rule and message, as the check of emod does.
- **No AI configured.** The document holds `configured` false and `setup`, the setup steps that `emod ai` prints, also
  for a file that does not parse, as the text output prints the setup then.
- **What stays on stderr.** An error that stops the command before the first model call prints no document: a
  `--format` other than `text` or `json` (checked before the configuration), a missing or unreadable file, the
  diagnostics of a file that does not parse, `--attempts` below 1, a `--slice` that names no slice, a setting that is
  not valid, the refusal of `--apply` on an unformatted file, and a connection that fails. An error after the calls,
  of a model call or of the write of `--apply`, goes into `error` of the document and also to stderr.
- **No progress.** With `--format json`, the command prints no line for a slice or an attempt, and no notice line. The
  document holds the number of attempts of each slice, and the notice of the tested tier in `notice`.
- **`--apply` with `--format json`.** The write runs as with text, the document comes last, and it holds `written`
  true when the run wrote the file. The lines that `--apply` adds to the text output are not printed.

## Boundaries

**Out of scope:**
- A JSON form of an error that stops the command before the first model call; such an error stays on stderr, and
  stdout stays empty.
- A line or a record for each attempt in the JSON output, on stdout or on stderr.
- A mapping of the line numbers of the diagnostics of a slice that does not converge into the user's file.
- Any change to what a call sends, to `suggest.Specs` and `suggest.Result`, to the gap list, or to the lines and the
  order of the text output.
- The row of `emod ai specs` in the README, the usage line of the command, and the paragraph of `emod ai specs` in
  "Data that leaves your machine".
- A JSON output of `emod ai` or of `emod ai status`.
- Any change to the model document of `emod export --format json`, with one exception: `canonicalNumber` keeps the
  zero before an exponent, so a payload number such as `0e5` exports as `0e5` in JSON and in CUE, where the JSON
  export failed on it and the CUE export wrote `e5`. An answer of the language model can give such a number for an
  `int` field, and the answer converges.
- The spec export `emod specs export` and its JSON fixtures, the action Suggest Specs of the desktop app and its wire
  types, and the MCP prompt `suggest-specs`.

**Deferred:** none.

## Codebase Context

- **The command.** `RunAISpecs` (`internal/cli/ai_specs.go:14-89`) loads the configuration and prints the setup text
  of `emod ai` (`internal/cli/ai.go:13-23`) when AI is not configured, reads and parses the file, checks
  `--attempts`, prints the notice of the tested tier, connects, calls `suggest.Specs` with `printSpecsAttempt` as its
  progress (`ai_specs.go:91-105`), and prints the result. Before this change runs, three deliverables on main change
  it: spec-suggestions/US-004 `view-automation-specs`, spec-suggestions/US-003 `command-specs` (its Task 7 keeps the
  slices that ended before a failed model call, and prints them before the error), and spec-suggestions/US-005
  `apply-suggestions` (the flag `--apply`: the option type `AISpecsOption` with the private `aiSpecsOptions{apply}`
  and `WithApply`, the variadic parameter `opts ...AISpecsOption`, the refusal of an unformatted file, the print of a
  result in `printSpecsResult`, the write in `replaceFile`, and the last line). Read each on main before Task 1.
- **The seams.** This change adds the field `format` to `aiSpecsOptions` and `WithFormat` below `WithApply`, adds
  `--format` after `--apply` in the flag list of `specs` in `internal/cli/app.go:386-400`, and makes four points of
  `RunAISpecs` choose by the format: the setup text, the notice, the progress option, and the print after the calls.
  `printSpecsResult`, `printSpecsAttempt` and `replaceFile` do not change. The JSON types and their print live in the
  new file `internal/cli/ai_specs_json.go`.
- **The result.** `suggest.Result{Slices, Source, Diff, Usage}` and
  `suggest.SliceResult{Name, Gaps, Specs, Converged, Attempts, Diagnostics, Usage}`
  (`internal/ai/suggest/suggest.go:29-44`). `SliceResult.Diagnostics` already carries the path of the user's file
  (`suggest.go:159`). `specs.Gap` embeds `ast.SliceRef` and holds `Kind`, `Command`, `Invariants`, `Boundary`,
  `Findings`, `Event` and `OutcomeEvents` (`internal/specs/gaps.go:40-54`); `view-automation-specs` adds `View`,
  `Automation` and `OnEvent`. `recordsOf` in `internal/specs/gaps_test.go:2202-2232` already turns a gap into names.
- **JSON in the CLI.** Each command with `--format` refuses another value first with the same message and
  `ErrUnsupportedFormat` (`internal/cli/lint.go:93-100`). `RunReferences` marshals one value to stdout
  (`internal/cli/references.go:55-62`). `diagnostic.Records` is the record of `emod lint --format json`
  (`internal/diagnostic/record.go:3-23`), with `rule` only when a rule goes with it
  (`tasks/learnings.md:1438-1443`). `jsonText` writes a value with the HTML escape off
  (`internal/mcp/server.go:533-541`); `source` and `diff` hold `<<-FLOW`. The desktop's proposal answer uses the key
  names `source`, `diff`, `converged`, `attempts` and `usage` (`internal/desktop/ai_service.go:826-841`).
- **A spec as data and as source.** `convertSpec` writes a spec of the model document of `emod export --format json`
  (`internal/export/json.go:209-238`, `:456-552`); a zero position has no key (`json.go:302-313`), and a payload
  number travels as its digits (`tasks/learnings.md:581-584`), so a number that JSON cannot hold fails
  (`tasks/learnings.md:1515-1520`). A number of an answer comes from valid JSON, so the document of a run cannot fail
  on it. `writeSpec` writes the entries of a spec block, and `writeSlice` its label and comments
  (`internal/formatter/formatter.go:125-129`, `:213-232`).
- **Tests.** The leaves of `TestAISpecs` (`internal/cli/ai_specs_test.go`) drive `cli.RunAISpecs` with `llm.Fake` and
  `configLoader`/`connectTo` (`internal/cli/ai_test.go:106-125`), and the command line through `runCommandLine`
  (`internal/cli/glossary_test.go:18-23`) and the stand-in gateways (`internal/cli/ai_test.go:127-200`). The answer
  of the worked example and its blocks are `workedExampleAnswer` and `workedExampleBlocks`
  (`ai_specs_test.go:25-77`); the two-slice model is `withGapInReserveACopy` (`ai_specs_test.go:219-229`); a DCB
  slice is `deskUse` (`ai_specs_test.go:105-174`). The docs leaf of the flags lists each flag of the command
  (`ai_specs_test.go:909-920`), so a new flag needs its row in the AI guide in the same task. `TestGlossary` decodes a
  JSON stdout and compares it whole (`internal/cli/glossary_test.go:215-235`).
- **Where the leaves go.** `TestAISpecs` is the one umbrella of `RunAISpecs`, grouped by operation with `t.Run`. The
  leaves of the JSON output are its group "json": `TestAISpecs` runs `t.Run("json", testAISpecsJSON)` as its last
  group, after "help", and `testAISpecsJSON` in the new `internal/cli/ai_specs_json_test.go` holds the groups of the
  JSON output and the helpers of their leaves. That file has no `Test…` function of its own, and
  `internal/cli/ai_specs_test.go`, which the plans of US-003, US-004 and US-005 also change, gains only the line that
  runs the group and the flag in the list of the docs leaf.

## Tasks

### Task 1: Print a run of emod ai specs as one JSON document with --format json, and refuse any other format

**Behavior:** `emod ai specs` declares `--format`, `text` or `json`, with the default `text`; the value reaches
`RunAISpecs` as the option `cli.WithFormat`. A format other than `text` or `json` stops the command before it loads
the configuration, with exit code 1, the message of the other commands that take `--format`, and the cause
`ErrUnsupportedFormat`; stdout stays empty and no model call is made. With `json`, a run with no AI configured prints
the setup document and exits 0. A configured run prints no line of a slice or an attempt, no notice line and no line
of the result; after the calls it prints one document with `configured` true, `notice` for a model outside the tested
tier, `slices` with the `name`, `converged`, `attempts` and `usage` of each slice result, `source`, `diff` and
`usage`, and it returns the error that the text output returns for the same run. With `text`, the command prints what
it prints with no `--format`. The AI guide names `--format` in the flag table and the exit codes, and its new
subsection `### Read the suggestions as JSON`, at the end of `## Suggest specs`, says that stdout holds the document
and nothing else, names each key of the document and of a slice result, and gives the document with no AI configured
and for a model with no gap.

**Acceptance Criteria:**
- [x] `cli.RunAISpecs` with `cli.WithFormat("json")` and `llm.Fake` answering `workedExampleAnswer` on
  `test.SpecGapLibraryLending` returns no error, and its stdout is one JSON value with nothing before or after it. The
  raw bytes hold the top-level keys in the order `configured`, `slices`, `source`, `diff`, `usage`; decoded,
  `configured` is true, `slices` holds one slice result named "Borrow a Copy" with `converged` true, `attempts` 1 and
  the tokens of the answer, `source` is the file with the three blocks of `workedExampleBlocks` at the end of the slice,
  the added lines of `diff` are the lines of those blocks, and `usage` holds the tokens of the run.
- [x] A configured run of the `openai` provider puts the notice that `emod ai` prints into `notice`; a run of the
  `anthropic` provider has no key `notice`.
- [x] A model with no gap prints the document with `configured` true, `slices` an empty list, `source` and `diff`
  empty, and `usage` of zero tokens; no request is sent and the error is nil.
- [x] With no AI configured, the document is exactly `configured` false and `setup` with the setup text of `emod ai`,
  the error is nil and no model is connected; `emod ai specs <file> --format json` prints that document also for a
  file that does not parse.
- [x] `emod ai specs <file> --format yaml` exits 1 with `unsupported format "yaml"; supported formats: text, json` on
  stderr, an empty stdout and no request, also with no AI configured; through `cli.RunAISpecs` the error is
  `ErrUnsupportedFormat`. `--format text` prints the lines that a run with no `--format` prints.
- [x] `emod ai specs --help` lists `--format` with its default `text`.
- [x] The docs leaf of `TestAISpecs` lists `format` among the flags of the command; the flag table of
  `## Suggest specs` has a `--format` row, and its exit-code 1 row names a `--format` other than `text` or `json`.
- [x] A docs leaf reads the subsection `### Read the suggestions as JSON` and finds each key of the document and of
  the slice result of the first criterion, and the sentence that stdout holds the document and nothing else.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the field `format` of `aiSpecsOptions`, `WithFormat`, the refusal of a format, and the
  four points of `RunAISpecs` that choose by the format
- `internal/cli/ai_specs_json.go` — new: `specsDocument`, `setupDocument`, `sliceResultRecord`, `usageRecord`,
  `specsDocumentOf`, `printSpecsDocument`
- `internal/cli/app.go` — the flag `--format` after `--apply`, and `WithFormat` in the Action of `specs`
- `internal/cli/ai_specs_test.go` — two lines only: `format` in the flag list of the docs leaf, and
  `t.Run("json", testAISpecsJSON)` as the last group of `TestAISpecs`
- `internal/cli/ai_specs_json_test.go` — new: `testAISpecsJSON`, the group "json" of `TestAISpecs`, with the groups
  "format", "not configured", "document", "help" and "docs" inside it
- `site/content/docs/ai.md` — the `--format` row, the exit-code 1 row, and the new subsection

**Patterns to Follow:**
- `internal/cli/lint.go:93-100`
- `internal/cli/validate_test.go:1280-1300`
- `internal/cli/references.go:55-62`
- `internal/mcp/server.go:533-541`
- `internal/cli/ai_specs.go:14-89`
- `internal/cli/ai.go:13-23`
- `internal/ai/suggest/suggest.go:56-66`
- `internal/desktop/ai_service.go:826-841`
- `internal/cli/glossary_test.go:215-235`
- `internal/cli/ai_specs_test.go:334-365`
- `internal/cli/ai_specs_test.go:429-440`
- `internal/cli/ai_specs_test.go:909-920`
- `internal/cli/ai_specs_test.go:984-1033`
- `tasks/learnings.md:1452-1457`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake`, and through `runCommandLine` for the flag, the help and
the refusal.

**Certainty:** medium — the refusal of a format (`internal/cli/lint.go:93-100`), a JSON value on stdout
(`internal/cli/references.go:55-62`) and the option of a run (`internal/ai/suggest/suggest.go:56-66`) are precedents;
no AI command has printed JSON, so a document that also takes the place of the progress lines, the notice and the
setup text has none.

**Blast radius:** high — the task fixes the top-level keys of a document that scripts outside this repository parse,
and the rule that stdout holds it and nothing else.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** None

### Task 2: Give each slice result of the document its gaps

**Behavior:** Each slice result holds `gaps`, a gap record for each gap of `suggest.SliceResult.Gaps`, in that order.
A gap record holds `kind`, `slice`, `context` and `aggregate` (empty for a slice of a context), then the keys of the
elements that its kind names, each as a name or a list of names: `command`, `invariants`, `event`, `outcome_events`,
`view`, `automation` and `on_event`; then `boundary`, the names of its boundary events, and `findings`, the records of
`emod lint --format json` of the findings that the gap carries. A key of an element that the kind does not name is
left out. A gap that no lint rule reports has `findings` as an empty list. The subsection of the AI guide names each
key of a gap and the keys that each kind of gap holds.

**Acceptance Criteria:**
- [x] For the run of the worked example, `gaps` of "Borrow a Copy" equals, in one comparison, the gap records of the
  gaps that the text output counts for it: the two of kind `rejection-without-spec` with the command `BorrowCopy`, the
  invariant of each and their findings, and the one of kind `outcome-without-spec` with the command, the event
  `ReservationCollected` and the outcome events; each with the slice, the context "Lending", the aggregate "Loan" and
  the boundary, and each finding with the path of the file, its line in that file, its rule, `info` and its message.
- [x] A gap that no lint rule reports, the view gap of a view slice with no spec, has `findings` as an empty list, the
  key `view`, and no key `command`; an automation gap has `automation` and `on_event`, and an automation on an `every`
  schedule has no key `on_event`.
- [x] A gap of kind `invariant-never-exercised` and a gap of kind `no-rejection-path` hold their `command` and the
  `invariants` of their scope.
- [x] A gap of a slice of a DCB context (`deskUse`) has `aggregate` as an empty string.
- [x] A docs leaf finds each key of a gap record in the subsection.

**Affected Files/Modules:**
- `internal/cli/ai_specs_json.go` — `gapRecord`, and `gaps` in `sliceResultRecord`
- `internal/cli/ai_specs_json_test.go` — the group "gaps" inside `testAISpecsJSON`, and the docs leaf
- `site/content/docs/ai.md` — the keys of a gap in the subsection

**Patterns to Follow:**
- `internal/specs/gaps.go:40-54`
- `internal/specs/gaps_test.go:2202-2232`
- `internal/diagnostic/record.go:3-23`
- `internal/cli/ai_specs_test.go:105-174`
- `tasks/learnings.md:1438-1443`
- `tasks/learnings.md:2330-2335`
- `task:1`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake`; a slice that does not converge still lists its gaps, so
the leaves of the view and automation gaps need no answer that converges.

**Certainty:** high — `recordsOf` (`internal/specs/gaps_test.go:2212-2232`) turns each field of a gap into names, and
`diagnostic.Records` (`internal/diagnostic/record.go:11-23`) turns the findings into records.

**Blast radius:** high — the task fixes the keys of a gap in a document that scripts parse.

**Verification:** `go test -tags unit ./internal/cli/...`

**Depends on:** Task 1

### Task 3: Write one spec block as emod fmt writes it

**Behavior:** `formatter.FormatSpec` gives the source of one spec: the `spec "<name>" {` block that `formatter.Format`
writes for the spec inside its slice, with its comments above it and the alignment of `emod fmt`, at column 0, ending
with a line break. It writes no version header. `formatter.Format` writes the same bytes as before.

**Acceptance Criteria:**
- [x] For a spec built in the test with two `given` events with payloads, a `when` with a payload and a `then` of each
  form (a list of events, `rejected(...)`, `view(...)`, `command(...)`), `FormatSpec` gives the block written out in
  the test.
- [x] A spec with no `given` and no `when` gives a block with its `then` line only.
- [x] For each spec of a fixture with specs in an aggregate slice and in a slice of a context, the lines of
  `FormatSpec`, each indented as the `spec` line of that spec in `Format` of the model, are the lines that `Format`
  writes for that spec, its comments included.
- [x] The leaves of `TestFormatHCL` that exist pass unchanged.

**Affected Files/Modules:**
- `internal/formatter/formatter.go` — `FormatSpec`
- `internal/formatter/formatter_test.go` — leaves in the group "written form" of `TestFormatHCL`

**Patterns to Follow:**
- `internal/formatter/formatter.go:15-41`
- `internal/formatter/formatter.go:125-129`
- `internal/formatter/formatter.go:213-232`
- `internal/formatter/formatter_test.go:60-67`
- `tasks/learnings.md:26-29`
- `tasks/learnings.md:2414-2419`

**Testable:** Yes — through `formatter.FormatSpec` and `formatter.Format`.

**Certainty:** high — `writeSlice` writes the block of each spec with its label and comments
(`internal/formatter/formatter.go:125-129`), and `Format` turns a body into text (`formatter.go:15-41`).

**Blast radius:** low — a new function with no caller until Task 5; `Format` does not change.

**Verification:** `go test -tags unit ./internal/formatter/...`

**Depends on:** None

### Task 4: Give one spec the JSON object that emod export writes for it

**Behavior:** `export.ExportSpecJSON` gives the JSON object that `export.ExportJSON` writes for a spec under its
slice: `name`, `given`, `when` and `then`, each payload a list of name and value, a number as a JSON number with its
digits, a boolean as a boolean and a string as a string. A spec with no positions, as an answer of the language model
gives it, has no position key. A payload number that a JSON number cannot hold fails, as `ExportJSON` fails on it.
The model document of `emod export --format json` keeps its keys; a payload number such as `0e5` keeps the zero
before its exponent.

**Acceptance Criteria:**
- [x] For a spec built in the test with no positions, a `given`, a `when` and a list of events, with a string, an
  integer, a decimal and a boolean in its payloads, `ExportSpecJSON` gives the JSON written out in the test, with its
  keys in the order `name`, `given`, `when`, `then`.
- [x] `then` is `events` for a list of events, `rejected` with the invariant, `view` with the view, and `command` with
  the command.
- [x] For each spec of a parsed model, the decoded object equals the decoded spec object under its slice in
  `ExportJSON` of that model, positions included.
- [x] A payload number `-007` gives an error that names the number.

**Affected Files/Modules:**
- `internal/export/json.go` — `ExportSpecJSON`
- `internal/export/export_test.go` — leaves in the group "model json", next to the leaves of specs

**Patterns to Follow:**
- `internal/export/json.go:209-238`
- `internal/export/json.go:316-319`
- `internal/export/json.go:456-552`
- `internal/export/export_test.go:1248-1330`
- `tasks/learnings.md:96-99`
- `tasks/learnings.md:581-584`
- `tasks/learnings.md:1515-1520`

**Testable:** Yes — through `export.ExportSpecJSON` and `export.ExportJSON`.

**Certainty:** high — `convertSpec` builds the object (`internal/export/json.go:456-471`), and `ExportJSON` marshals a
converted value (`json.go:316-319`).

**Blast radius:** low — a new function with no caller until Task 5; the model document does not change.

**Verification:** `go test -tags unit ./internal/export/...`

**Depends on:** None

### Task 5: Give each slice result of the document its suggested specs as data and as emod source

**Behavior:** Each slice result holds `specs`, a record for each spec of `suggest.SliceResult.Specs` in that order,
with `spec` from `export.ExportSpecJSON` and `source` from `formatter.FormatSpec`. For the same answers, the JSON and
the text output hold the same slices with the same number of gaps, the same specs and the same diff. The subsection
of the AI guide names the keys of a spec record, says that `spec` is the object of a spec in
`emod export --format json`, and shows the record of one spec of the worked example.

**Acceptance Criteria:**
- [ ] For the run of the worked example, `specs` of "Borrow a Copy" holds three records in the order of the answer;
  the `spec` of "refuses a copy already on loan" is the object written out in the test, and its `source` is its block
  of `workedExampleBlocks` at column 0.
- [ ] On the two-slice model of `withGapInReserveACopy` with answers that make both slices converge, one run with text
  and one with JSON, each with its own `llm.Fake` and the same answers: the slice results have the names and the
  numbers of gaps of the lines `slice "<name>": <n> gaps` of the text output, in the same order; the `source` of each
  spec, each line indented as in the diff and marked as added, gives the added lines of the text output that are not
  blank; the number of spec records is the number of the line of suggestions; and the text output holds the `diff` of
  the document unchanged.
- [ ] The record of a spec in the subsection, decoded, equals the first spec record of the document of the worked
  example.

**Affected Files/Modules:**
- `internal/cli/ai_specs_json.go` — `specRecord`, and `specs` in `sliceResultRecord`
- `internal/cli/ai_specs_json_test.go` — the group "specs" inside `testAISpecsJSON`, and the docs leaf
- `site/content/docs/ai.md` — the keys of a spec and the example record in the subsection

**Patterns to Follow:**
- `internal/cli/ai_specs_test.go:25-77`
- `internal/cli/ai_specs_test.go:219-229`
- `internal/cli/ai_specs_test.go:255-273`
- `internal/cli/ai_specs_test.go:677-696`
- `tasks/learnings.md:101-104`
- `task:2`
- `task:3`
- `task:4`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake`, once with each format.

**Certainty:** high — Tasks 3 and 4 give the two forms of a spec, and the leaves of the worked example
(`internal/cli/ai_specs_test.go:677-696`) read the text output that the comparison reads.

**Blast radius:** high — the task fixes the keys of a suggested spec in a document that scripts parse.

**Verification:** `go test -tags unit ./internal/cli/...`

**Depends on:** Task 2, Task 3, Task 4

### Task 6: Give the document the diagnostics of a slice that does not converge and the error of a failed call

**Behavior:** A slice result that does not converge holds `diagnostics`, the records of the diagnostics of its last
attempt in the order that the text output prints them, each with the path of the user's file and the line that the
text output prints, and `specs` as an empty list. A slice result that converges holds `diagnostics` as an empty list.
When a model call fails, the document holds the slices that the result of `suggest.Specs` keeps, its `source`, `diff`
and `usage`, and `error` with the message of the error; the error also reaches stderr, and stdout holds the document
alone. The exit codes and the message on stderr are those of the text output for the same run. The subsection of the
AI guide says what `diagnostics` holds and what its lines count, that a script matches them by rule and message,
what a failed model call gives, and that the exit codes are those of the text output.

**Acceptance Criteria:**
- [ ] On the two-slice model of `withGapInReserveACopy` with the answers of the leaf "one of two slices that does not
  converge" of `TestAISpecs` and two attempts, the slice result of "Borrow a Copy" has `converged` false, `attempts` 2,
  `specs` an empty list, and `diagnostics` the records of the two diagnostics that the text output prints for it,
  with their path, line, rule, severity and message; the slice result of "Reserve a Copy" has `diagnostics` an empty
  list; stdout is one JSON value; the error is a `LintError` with exit code 1 and the message of the text output.
- [ ] For a model call that fails on the second of two slices, the document holds the slice result of the first with
  its specs, the source and the diff of those specs, the usage of both calls, and an `error` that names the second
  slice; `cli.RunAISpecs` returns the error of the call, and stdout is one JSON value. A call that fails on the first
  slice gives `slices` an empty list and the usage of the call.
- [ ] A run in which each slice converges has no key `error`, and its error is nil.
- [ ] A docs leaf reads in the subsection the sentence on the lines of the diagnostics and the sentence on a failed
  model call, each by a token that occurs once in the subsection.

**Affected Files/Modules:**
- `internal/cli/ai_specs_json.go` — `diagnostics` in `sliceResultRecord`, and `error` in `specsDocument`
- `internal/cli/ai_specs.go` — the print of the document after a model call that fails
- `internal/cli/ai_specs_json_test.go` — the group "check result" inside `testAISpecsJSON`, and the docs leaf
- `site/content/docs/ai.md` — the diagnostics, the failed call and the exit codes in the subsection

**Patterns to Follow:**
- `internal/cli/ai_specs_test.go:711-732`
- `internal/cli/ai_specs_test.go:772-784`
- `internal/cli/ai_specs.go:50-88`
- `internal/ai/suggest/suggest.go:91-95`
- `site/content/docs/ai.md:296-306`
- `tasks/learnings.md:1156-1161`
- `tasks/learnings.md:2505-2510`
- `task:5`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake` and `llm.ErrNoMoreResponses` for the failed call.

**Certainty:** medium — the leaves of a slice that does not converge and of a failed call
(`internal/cli/ai_specs_test.go:711-732`, `:772-784`) are the precedents; the result of a failed call is what
`command-specs` Task 7 leaves in `suggest.Specs` and `RunAISpecs`, which is not on main when this plan is written.

**Blast radius:** high — the task fixes the keys of the check result and the rule of `error` in a document that
scripts parse.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 5

### Task 7: Print the document after the write of --apply

**Behavior:** With `--apply` and `--format json`, the refusal of an unformatted file stops the command before any
call, as with text: its message on stderr, an empty stdout, exit code 1. After the calls, the run writes the file as
`--apply` does with text, and then prints the document, last. The document holds `written` true when the run wrote
the file, and has no key `written` otherwise. Stdout holds neither `Run again with --apply to write them.` nor
`Wrote the suggestions into <path>.`. A write that finds the file changed, or that fails, puts its message into
`error` and exits as with text. In both formats the write runs before the print of the result; the text output prints
the same lines in the same order as before. The subsection of the AI guide says what `--apply` does with
`--format json`.

**Acceptance Criteria:**
- [ ] `--apply --format json` on a formatted file of the worked example: after the run the file holds the three specs,
  the document has `written` true, stdout is one JSON value, and the error is nil.
- [ ] `--format json` with no `--apply` on the same file: the document has no key `written`, the file holds the same
  bytes, and stdout holds no line `Run again with --apply to write them.`
- [ ] `--apply --format json` on an unformatted file: exit code 1, the message of the refusal on stderr, an empty
  stdout and no request.
- [ ] `--apply --format json` when the file changes during the calls: the document has no key `written` and has the
  message of a changed file in `error`, the exit code is 1, and the file holds the bytes of the change.
- [ ] The leaves of `--apply` with text in `TestAISpecs` pass unchanged.
- [ ] A docs leaf reads the sentence of the subsection on `--apply` with `--format json` by a token that occurs once in
  the subsection.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the order of the write and the print after the calls
- `internal/cli/ai_specs_json.go` — `written` in `specsDocument`
- `internal/cli/ai_specs_json_test.go` — the group "apply" inside `testAISpecsJSON`, and the docs leaf
- `site/content/docs/ai.md` — one paragraph in the subsection

**Patterns to Follow:**
- `internal/cli/ai_specs.go:53-88`
- `internal/cli/fmt.go:33-39`
- `internal/mcp/root_test.go:739-761`
- `tasks/learnings.md:2135-2140`
- `task:6`

**Testable:** Yes — through `cli.RunAISpecs` with `cli.WithApply` and `cli.WithFormat`, and `llm.Fake`; the changed
file through the same means as the leaves of `--apply` with text.

**Certainty:** medium — the write, its refusals and their leaves come from `apply-suggestions`
(`tasks/us-005-write-the-suggestions-into-the-file`), which is not on main when this plan is written; the order of the
write and the print is a choice of this plan.

**Blast radius:** high — the task prints after a write of the user's file and moves that write ahead of the print of
the text result.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 6

## Summary

- 7 tasks.
- Order: the flag and the document with its slices, the setup and the refusal (Task 1); the gaps (Task 2); the two
  forms of one spec, in internal/formatter and internal/export (Tasks 3 and 4); the specs in the document and the
  comparison with the text output (Task 5); the check result, a failed call and the exit codes (Task 6); and `--apply`
  with `--format json` (Task 7). Tasks 3 and 4 depend on nothing and can come first; each task leaves the suite green,
  and each document key arrives with the leaf and the words of the AI guide that name it.
- Criteria: one document and nothing else on stdout, in Tasks 1, 5 and 6; the gaps with their kind, slice, element and
  finding, in Task 2; the specs as structured data and as `.emod` text, in Tasks 3, 4 and 5; the check result and the
  attempts, in Tasks 1 and 6; the diff and the token usage, in Task 1; the same gaps, suggestions and diff as the text
  output, in Task 5; the exit codes, in Task 6; no AI configured and a format other than `text` or `json`, in Task 1.
  Task 7 is a decision of this plan, which the approved plan of spec-suggestions/US-005 gives to this story.
- Certainty: Tasks 2 to 5 repeat code of the repository; Tasks 1, 6 and 7 are medium, because no AI command prints
  JSON yet, and Tasks 6 and 7 build on deliverables that are not on main when this plan is written.
- Blast radius: high for Tasks 1, 2, 5, 6 and 7, which fix the keys of a document that scripts parse, and for Task 7,
  which also orders the write of the user's file; low for Tasks 3 and 4.
