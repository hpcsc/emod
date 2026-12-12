# `emod ai specs --apply` writes the suggestions of each slice that converges into the file

## Contents
1. Task 1: Refuse `--apply` on a file that `emod fmt` would change, before any model call
2. Task 2: Write the suggestions of each slice that converges into the file with `--apply`
3. Task 3: Write nothing when the file changed after emod read it
4. Task 4: End the output with the number of suggestions and the next step
5. Task 5: Document `--apply` in the help, the README and the AI guide

## Story Reference

`user-stories/spec-suggestions.md` → **US-005: Write the suggestions into the file** (goals G2, G3 and G5 of
`docs/proposals/ai/05-spec-suggestions.md`). The design is in section "3. Render, insert and check" and in
"Interface" (`emod ai specs`, flag `--apply`) of the proposal; the assumptions 8 to 11 of the stories file are
about `--apply`.

This change gives `emod ai specs` the flag `--apply`. With it, the command makes its own calls, prints the same
lines and the same diff as a run with no flag, and then writes the specs of each slice that converges into the
file. The file must be formatted, so that the write adds only the new `spec` blocks. The command writes nothing
when the file changed after emod read it, so that an edit in an editor is not lost. With no flag, the output ends
with the number of suggestions and the line `Run again with --apply to write them.`

The criteria of the story:

1. `emod ai specs <file> --apply` writes the suggestions of each slice that converges into the file. It prints
   the diff that it writes and the check result, as a run with no `--apply` does. (Task 2)
2. `--apply` needs a formatted file. When `emod fmt --check` fails on the file, emod makes no call, writes
   nothing, tells the user to run `emod fmt` first, and exits with code 1. (Task 1)
3. The file changes only by the new `spec` blocks: a diff of the file before and after the write holds only added
   lines. (Task 2)
4. A slice that does not converge adds nothing to the file. emod writes the suggestions of the other slices, and
   the exit code is 1. (Task 2)
5. After `--apply`, `emod validate` reports no diagnostic that the file did not have before, and no finding of a
   gap that a suggestion closed. For the worked example of the proposal, `emod validate library.emod` reports
   nothing and exits with code 0. (Task 2; Task 5 states the findings that the first specs of a model cause)
6. When the file on disk changes while the calls run, `--apply` writes nothing, says that the file changed, and
   exits with code 1. (Task 3)
7. With no `--apply`, the output ends with the number of suggestions and the line
   `Run again with --apply to write them.` (Task 4)

## Boundaries

**Out of scope:**
- Carried from the story's Non-Goals: the spec export `emod specs export`; the action Suggest Specs of the desktop
  app; the MCP prompt `suggest-specs` and an MCP tool for the gap list; the evaluation corpus; new invariants or
  new outcomes; complete payloads; lint rules for a view slice or an automation slice with no spec; a check that
  the history and the values are right for the business; the baseline option of the repair loop.
- A flag that writes the suggestions of an earlier run with no new call. `--apply` makes its own calls, so the
  specs that it writes can differ from the diff of an earlier run with no flag (assumption 9 of the stories file).
- The insert of suggestions that a person picks one by one, with no model call. The write takes the file with the
  specs of each converged slice as the suggestion package gives it, and no exported function of the suggestion
  package changes.
- A write into a file that `emod fmt` would change. The command refuses it, and does not format the file first.
- A merge of the suggestions into a file that changed after emod read it. The command writes nothing.
- A second check of the file with the specs of all converged slices together, before the write. Each slice
  converges by its own check against the diagnostics of the file before the call, and the write takes that file
  as it is.
- A check before the calls that the file can be written. A file that emod cannot write fails at the write, after
  the calls.
- A lock that stops another process from writing the file between the compare and the write.
- Output for scripts. The output stays text.
- Line numbers of the diagnostics of a slice that does not converge in the user's file. They stay the line
  numbers of the file as `emod fmt` writes it, with the specs of the last attempt added.
- What the calls send to the provider. `--apply` sends the same requests as a run with no flag.

**Deferred:** None.

## Codebase Context

Line numbers are those of `main` when this breakdown was written. Other changes to `emod ai specs` (the gaps of
views and automations, and the first specs of a command) move them, so read the current
`internal/cli/ai_specs.go`, `internal/cli/ai_specs_test.go` and the section `## Suggest specs` of
`site/content/docs/ai.md` before Task 1.

- **The command.** `cli.RunAISpecs(ctx, path, slices, attempts, loadConfig, connect)` (`internal/cli/ai_specs.go:14-89`)
  runs these steps in order: `loadConfig` (with no AI configured it prints the setup steps and returns nil, for
  any file), `readSourceFile`, `oracle.Parse` (parse diagnostics stop it with exit code 1), the check of
  `--attempts`, the notice of the tested tier, `connect`, then `suggest.Specs` with `suggest.WithProgress(printSpecsAttempt)`.
  After the call it handles an unknown `--slice`, prints the line of a run with no gap, then prints the
  diagnostics of each slice that did not converge, the diff, the count (`3 suggestions.`) and the token line
  (`Tokens: N input, M output`), and returns the `LintError` of the slices that did not converge
  (`:58-88`). On a model call that fails, `suggest.Specs` keeps the slices that ended before it, with the source
  and the diff of those that converged, and `RunAISpecs` prints that result before it returns the error.
- **The flags.** The command `specs` of `emod ai` is at `internal/cli/app.go:387-400`: `--slice`, `--attempts`
  and `--effort`, and an `Action` that calls `RunAISpecs`. `RunAISpecs` has 23 calls in
  `internal/cli/ai_specs_test.go` today, and more after the two changes above.
- **The file that the write takes.** `suggest.Result.Source` is the file in the form of `emod fmt` with the specs
  of each converged slice added at the end of their slice, and `Result.Diff` is the diff from the request source
  to it (`internal/ai/suggest/suggest.go:102-106`). The private `withSpecs` builds it (`:187-193`). It is empty
  when no slice converged.
- **Formatted.** `emod fmt --check` fails when `formatter.Format` of the parsed file differs from its bytes
  (`internal/cli/fmt.go:33-39`). A file whose only difference is a missing `emod = 1` header fails it
  (`tasks/learnings.md:26-29`). Because `formatter.Format` writes the specs of a slice last and keeps each comment
  with its construct (`internal/formatter/formatter.go:84-130`), the specs added to a formatted file add lines
  and change none.
- **Writes of a model file.** `emod fmt` and `emod slices arrange` write the whole file with `os.WriteFile`
  (`internal/cli/fmt.go:42-46`, `internal/cli/slices_arrange.go:43-49`). `mcp.Root.Replace`
  (`internal/mcp/root.go:60-89`) opens the file for reading and writing, reads it through the same handle,
  refuses a file that does not hold the text that the tool read, writes the new text from the start and then
  truncates, so a failed write never leaves an empty file. Its leaves cover a changed text, a text of the same
  length and a text that holds only the start (`internal/mcp/root_test.go:738-760`, `:834-846`). `mcp.Root`
  confines a path to a root folder and refuses a link to outside it, so the command cannot use it for a path that
  a person gives. The desktop app writes through a working file and a rename (`internal/desktop/file_service.go:116-152`).
- **The worked example.** `test.SpecGapLibraryLending` (`internal/test/fixtures.go:949-1039`) is formatted. The
  tests hold the answer of the worked example (`workedExampleAnswer`) and its three blocks
  (`workedExampleBlocks`) in `internal/cli/ai_specs_test.go:24-75`. A probe while planning: the fixture with the
  three blocks after the spec "borrows a copy no one holds" passes `emod fmt --check`, and `emod validate` on it
  prints nothing and exits 0. `withGapInReserveACopy` (`:219-229`) removes the spec of "Reserve a Copy"; with the
  answers `firstGapOnlyAnswer` and `reserveACopyAnswer`, "Borrow a Copy" does not converge and "Reserve a Copy"
  does (`:711-732`). A probe: after the spec of "Reserve a Copy" is written, `emod validate` reports the four
  findings of "Borrow a Copy" that the file had before, and the two findings of `ReserveCopy` are gone.
- **The first specs of a model.** In a model with no specs, the first specs of one slice make
  `spec/command-without-spec` report each command of the other slices, and `spec/no-rejection-path` report a
  command whose first specs state no rejection; a slice converges with these findings. A probe while planning on
  `examples/dcb_model.emod` (no spec, no invariant) with one happy-path spec in "Place Order": `emod validate`
  reports one `spec/no-rejection-path` and three `spec/command-without-spec` findings and exits 1. So after
  `--apply` on such a model, `emod validate` can report findings that the file did not have before.
- **Validate.** `cli.RunValidate(path, "text")` returns an error for any diagnostic, info included
  (`internal/cli/validate.go:13-38`).
- **Tests.** `TestAISpecs` (`internal/cli/ai_specs_test.go:334`) groups its leaves by "not configured", "file",
  "slices", "attempts", "connection", "effort", "progress", "result", "request", "docs", "notice" and "help".
  The helpers are `writeTemp`, `captureStdout`, `captureStderr`, `configLoader`, `connectTo`, `usedAnswer`,
  `withAnthropicGateway`, `runCommandLine`, `requireExitCode`, `linesWithPrefix`, `addedLines`, `requireInOrder`,
  `replaced` and `readFile`. `llm.Fake.Requests()` shows that no request was sent. A command entry in
  `internal/cli/app.go` needs a unit leaf through `runCommandLine` (`tasks/learnings.md:1452-1457`).
- **Docs.** The row of the command is at `README.md:106` and `site/content/docs/ai.md:19`. The section
  `## Suggest specs` (`site/content/docs/ai.md:214-306`) has the flag table (`:240-244`), the example (`:268-291`),
  the paragraph "The command never changes the file." (`:293-295`) and the exit codes (`:303-306`). Its leaves are
  at `internal/cli/ai_specs_test.go:889-982`; the leaf at `:909-920` requires the section to name each flag that
  the command declares. The help leaves are at `:1008-1031`.

## Tasks

### Task 1: Refuse `--apply` on a file that `emod fmt` would change, before any model call

**Behavior:** `emod ai specs` declares the flag `--apply`. With `--apply`, a file whose bytes `emod fmt` would
change stops the command after the parse and the check of `--attempts`, before the notice and the connection:
emod makes no model call, writes nothing, says that the file is not formatted and that `emod fmt` must run first,
and exits with code 1. With no AI configured, `--apply` prints the setup steps of `emod ai` and exits 0, as the
command does for any file today. With no `--apply`, an unformatted file still gets its calls. With `--apply` on a
formatted file, the command sends its requests as with no flag. The flag reaches `cli.RunAISpecs` as the option
`cli.WithApply`, so no existing call of `RunAISpecs` changes.

**Acceptance Criteria:**
- [x] `emod ai specs <file> --apply` on the worked example with its `emod = 1` header line removed returns a
  `LintError` with exit code 1 and exactly the message
  `<path> is not formatted, so --apply writes nothing. Run emod fmt <path> first.`; the model receives no request,
  and the file keeps its bytes. (Story criterion 2)
- [x] The same unformatted file with no `--apply` sends its request to the model.
- [x] With no AI configured, `--apply` on the same unformatted file prints the setup steps of `emod ai`, returns
  no error, and connects to no model.
- [x] With `--apply` on the formatted worked example, the model receives the request of the slice "Borrow a Copy".
- [x] Through the command line, `emod ai specs <file> --apply` on the unformatted file exits 1 with the message on
  stderr, and the stand-in gateway receives no request.
- [x] `emod ai specs --help` lists `--apply` with the usage
  `Write the suggestions of each slice that converges into the file; the file must be formatted`.
- [x] The flag table of the section `## Suggest specs` has a row for `--apply`, so the docs leaf that matches each
  declared flag to the section lists `apply` with `slice`, `attempts` and `effort`.
- [x] Each existing call of `cli.RunAISpecs` in the tests compiles and passes unchanged.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — `RunAISpecs` takes options; the type `AISpecsOption`, its private settings and
  `WithApply`; the refusal of an unformatted file with `--apply`
- `internal/cli/app.go` — the flag `--apply` of `specs` and its option in the `Action`
- `internal/cli/ai_specs_test.go` — a new group "apply" after "result"; the help leaf and the flag list of the
  docs leaf
- `site/content/docs/ai.md` — the row of `--apply` in the flag table of `## Suggest specs`

**Patterns to Follow:**
- `internal/cli/fmt.go:33-39`
- `internal/cli/ai_specs.go:24-42`
- `internal/ai/suggest/suggest.go:56-71`
- `internal/cli/app.go:387-400`
- `internal/cli/ai_specs_test.go:337-365`
- `internal/cli/ai_specs_test.go:381-412`
- `internal/cli/ai_specs_test.go:466-479`
- `internal/cli/ai_specs_test.go:909-920`
- `internal/cli/ai_specs_test.go:1008-1021`
- `tasks/learnings.md:26-29`
- `tasks/learnings.md:86-89`
- `tasks/learnings.md:1452-1457`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake`, and through `runCommandLine` with the stand-in
Anthropic gateway.

**Certainty:** high — the rule of `emod fmt --check` is at `internal/cli/fmt.go:33-39`, the refusals before the
connection at `internal/cli/ai_specs.go:24-42`, and the option pattern at `internal/ai/suggest/suggest.go:56-71`.

**Blast radius:** low — the task adds a refusal that writes nothing; the requests of a run do not change.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** None

### Task 2: Write the suggestions of each slice that converges into the file with `--apply`

**Behavior:** With `--apply`, after the lines that a run with no `--apply` prints, emod writes the file with the
specs of each converged slice (`suggest.Result.Source`) into the file. A slice that does not converge adds
nothing, and the exit code stays 1 for it. When no slice converges, or the model has no gap, the file keeps its
bytes. When a model call fails, emod writes the specs of the slices that converged before it, then returns the
error of the call with exit code 1. A write that fails returns its error, which names the path, with exit code 1.
In this task the write replaces the whole file, as `emod fmt` does.

**Acceptance Criteria:**
- [x] With `--apply` and the answer of the worked example, `RunAISpecs` returns no error, and the file then equals
  `test.SpecGapLibraryLending` with `workedExampleBlocks` inserted after the spec "borrows a copy no one holds".
  So a diff of the file before and after holds only added lines. (Story criteria 1 and 3)
- [x] The output of that run holds the same progress lines, the same diff and the same count as a run with the
  same answers and no `--apply` on a copy of the file. (Story criterion 1)
- [x] After that run, `cli.RunValidate(path, "text")` returns no error and prints nothing. (Story criterion 5)
- [x] On `withGapInReserveACopy`, where "Borrow a Copy" does not converge and "Reserve a Copy" converges,
  `--apply` writes only the spec of "Reserve a Copy", and returns the `LintError`
  `AI did not converge for 1 slice, so emod suggests no spec for it` with exit code 1. `cli.RunValidate` on the
  written file then reports exactly the four findings of "Borrow a Copy" that the file had before the run, each
  as a whole line, and no finding of `ReserveCopy`. (Story criteria 4 and 5)
- [x] Two slices that do not converge leave the file with its bytes, and a model with no gap leaves it with its
  bytes and sends no request.
- [x] A model call that fails for "Reserve a Copy" after "Borrow a Copy" converged writes the three specs of
  "Borrow a Copy" into the file, prints their diff, and returns the error of the call (`llm.ErrNoMoreResponses`
  with `llm.Fake`).
- [x] With no `--apply`, the file keeps its bytes when every slice converges (the existing leaf of the group
  "result").
- [x] Through the command line and the stand-in Anthropic gateway, `emod ai specs <file> --apply` writes the
  three specs of the worked example into the file.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — `RunAISpecs` writes `Result.Source` with `--apply`, after the print of the
  result, also on a model call that fails
- `internal/cli/ai_specs_test.go` — leaves in the group "apply"

**Patterns to Follow:**
- `internal/cli/fmt.go:42-46`
- `internal/ai/suggest/suggest.go:102-106`
- `internal/cli/ai_specs.go:44-88`
- `internal/cli/ai_specs_test.go:219-229`
- `internal/cli/ai_specs_test.go:677-784`
- `internal/cli/ai_specs_test.go:798-818`
- `internal/cli/validate.go:13-38`
- `tasks/learnings.md:306-309`
- `tasks/learnings.md:2449-2454`
- `task:1`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake`, `cli.RunValidate` on the written file, and
`runCommandLine` with the stand-in Anthropic gateway.

**Certainty:** medium — the write of `emod fmt` (`internal/cli/fmt.go:42-46`) and `Result.Source`
(`internal/ai/suggest/suggest.go:102-106`) are the precedents; the variation is the result of a model call that
fails, which keeps the converged slices before it only in code that is not on `main` while this breakdown is
written.

**Blast radius:** high — the task writes the user's model file, so a fault replaces the model with other text.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 1

### Task 3: Write nothing when the file changed after emod read it

**Behavior:** The write of `--apply` replaces the file in place, and only when the file still holds the bytes
that emod read at the start of the run. It opens the file for reading and writing, reads it through the same
handle, and compares the bytes with the source that the run read. When they differ, `--apply` writes nothing and
returns a `LintError` with exit code 1 and exactly the message
`<path> changed after emod read it, so --apply writes nothing. Run the command again.` When they are equal, it
writes the new text from the start of the file and then cuts the file to its length, so a write that fails never
leaves an empty file. The file keeps its mode and its hard links, and a write through a symbolic link changes the
file that the link names. A file that its owner cannot write keeps its bytes, and the error names the path.

**Acceptance Criteria:**
- [ ] When the file holds other text after emod read it (the test's `connect` function writes the file before it
  returns the model), `--apply` returns the `LintError` with the message and exit code 1, and the file holds that
  other text. The diff and the count are still printed before the error. (Story criterion 6)
- [ ] The same refusal holds for a text of the same length as the source, for a text that holds only the start of
  the source, and for the source with one line added at its end; each time the file keeps the text of the test.
- [ ] A file that the `connect` function writes again with the same bytes is not a change: `--apply` writes the
  three specs of the worked example.
- [ ] A file with mode `0640` keeps mode `0640` after the write.
- [ ] `--apply` through a symbolic link to the model file writes the specs into the file that the link names, and
  the link stays a link.
- [ ] A file with mode `0400` keeps its bytes and its mode; `RunAISpecs` returns an error that names the path,
  with exit code 1.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — the private `replaceFile`, which the write of `--apply` calls in place of the
  write of the whole file
- `internal/cli/ai_specs_test.go` — leaves in the group "apply"

**Patterns to Follow:**
- `internal/mcp/root.go:60-89`
- `internal/mcp/root_test.go:738-760`
- `internal/mcp/root_test.go:834-846`
- `internal/llm/config/write_unix_test.go:77-90`
- `tasks/learnings.md:1864-1869`
- `tasks/learnings.md:1473-1485`
- `tasks/learnings.md:2449-2454`
- `task:2`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake` and a `connect` function that writes the file.

**Certainty:** high — `mcp.Root.Replace` (`internal/mcp/root.go:60-89`) compares and writes in place, and its
leaves (`internal/mcp/root_test.go:738-760`, `:834-846`) are the cases of a changed file.

**Blast radius:** high — a fault here overwrites an edit that a person saved during the calls, or cuts the
user's model short.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 2

### Task 4: End the output with the number of suggestions and the next step

**Behavior:** After the calls, the command prints the diagnostics of each slice that did not converge, the diff,
the token line and then the count, in that order, from one function, `printSpecsResult`. Then `RunAISpecs`
prints the last line: with no `--apply` and one or more suggestions, `Run again with --apply to write them.`;
with `--apply` and a write, `Wrote the suggestions into <path>.`; else no line after the count. The token line
moves from after the count to before it.

**Acceptance Criteria:**
- [ ] With no `--apply`, the answer of the worked example gives an output that ends with
  `\nTokens: 1500 input, 300 output\n3 suggestions.\nRun again with --apply to write them.\n` (the existing leaf of
  the group "result" changes its order). (Story criterion 7)
- [ ] With no `--apply`, one converged slice of two gives an output that ends with
  `1 suggestion.\nRun again with --apply to write them.\n`.
- [ ] Two slices that do not converge give an output that ends with `\n0 suggestions.\n`, with no line after it.
- [ ] With `--apply`, the worked example gives an output that ends with
  `3 suggestions.\nWrote the suggestions into <path>.\n`.
- [ ] With `--apply` on a file that changed after emod read it, the output ends with `3 suggestions.\n`, and
  stdout has no line that starts with `Wrote`.
- [ ] A model call that fails after one converged slice prints the token line of both calls, then the count of
  that slice, then `Run again with --apply to write them.`, and returns the error of the call.

**Affected Files/Modules:**
- `internal/cli/ai_specs.go` — `printSpecsResult`, and the last line in `RunAISpecs`
- `internal/cli/ai_specs_test.go` — the leaves of the groups "result" and "apply" that read the last lines

**Patterns to Follow:**
- `internal/cli/ai_specs.go:67-88`
- `internal/cli/ai_specs_test.go:677-784`
- `internal/cli/ai_specs_test.go:275-284`
- `task:2`
- `task:3`

**Testable:** Yes — through `cli.RunAISpecs` with `llm.Fake` and `captureStdout`.

**Certainty:** high — the print of the result is at `internal/cli/ai_specs.go:67-88`, and its leaves at
`internal/cli/ai_specs_test.go:677-784`.

**Blast radius:** high — the last lines of the text output of a CLI command change and the token line moves, so a
script that reads the output sees another order.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 3

### Task 5: Document `--apply` in the help, the README and the AI guide

**Behavior:** The usage of `emod ai specs` says that `--apply` writes the suggestions. The rows of the command in
the README and on the AI page name `--apply` and no longer say that the command never changes the file. The
section `## Suggest specs` replaces the paragraph "The command never changes the file." with a paragraph on
`--apply`: it needs a formatted file and asks you to run `emod fmt` first; it makes its own calls, so its specs can
differ from the diff of an earlier run; it writes the specs of each slice that converges and adds only the new
`spec` blocks; it writes nothing when the file changed after emod read it; after the write, `emod validate`
reports no diagnostic that the file did not have before and no finding of a gap that a suggestion closed, except
the `spec/command-without-spec` findings of the commands of other slices and the `spec/no-rejection-path` findings
that the first specs of a model cause. The example ends with the lines that the worked example prints, and the
row of exit code 1 names `--apply` on a file that is not formatted and a file that changed after emod read it.

**Acceptance Criteria:**
- [ ] `emod ai specs --help` shows the usage
  `Suggest the specs that each slice lacks and print them as a diff; --apply writes them into the file`, and
  `emod ai --help` lists `specs` with the start of it.
- [ ] The rows of `emod ai specs` in `README.md` and in the introduction of the AI page name `--apply`, do not say
  that the command never changes the file, and do not say "rejection".
- [ ] A docs leaf reads the paragraph of `--apply` in the section `## Suggest specs` and finds in it, once each:
  `emod fmt`, `changed after emod read it`, `its own calls`, `spec/command-without-spec` and
  `spec/no-rejection-path`. The leaf that read "never changes the file" reads this paragraph instead.
- [ ] The example of the section shows each line that the worked example prints through the Anthropic Messages
  API with no `--apply`, in order, the token line included, and ends with `Run again with --apply to write them.`
- [ ] The row of exit code 1 names `--apply` on a file that is not formatted and a file that changed after emod
  read it; the row of exit code 0 does not change.

**Affected Files/Modules:**
- `internal/cli/app.go` — the usage of `specs`
- `internal/cli/ai_specs_test.go` — the help leaves and the docs leaves
- `README.md` — the row of `emod ai specs`
- `site/content/docs/ai.md` — the row of `emod ai specs`, and the section `## Suggest specs`

**Patterns to Follow:**
- `internal/cli/app.go:387-400`
- `internal/cli/ai_specs_test.go:889-982`
- `internal/cli/ai_specs_test.go:1008-1031`
- `site/content/docs/ai.md:214-306`
- `README.md:106`
- `tasks/learnings.md:1156-1161`
- `task:4`

**Testable:** Yes — through the help leaves with `runCommandLine`, and the docs leaves that read `README.md` and
`site/content/docs/ai.md`.

**Certainty:** high — the help leaves (`internal/cli/ai_specs_test.go:1008-1031`) and the docs leaves
(`:889-982`) are the precedents.

**Blast radius:** low — the task changes words of the help and the docs; what the command sends and writes does
not change.

**Verification:** `go test -tags unit ./internal/cli/...`, then `task test:unit`.

**Depends on:** Task 4

## Summary

- 5 tasks.
- Order: the flag and its refusal first, so that no commit writes an unformatted file (Task 1); then the write of
  the converged slices (Task 2); then the compare that keeps an edit made during the calls, which replaces the
  write of the whole file and owns the errors of the new write (Task 3); then the last lines of the output, which
  depend on whether a write happened (Task 4); then the words of the help and the docs (Task 5). Each task leaves
  the suite green; the flag row of the guide lands in Task 1 because the docs leaf requires each declared flag.
- Criteria: 1 in Task 2 (and its last line in Task 4), 2 in Task 1, 3 in Task 2, 4 in Task 2, 5 in Task 2 with its
  exception stated in Task 5, 6 in Task 3, 7 in Task 4. No criterion is deferred.
- Certainty: Tasks 1, 3, 4 and 5 repeat code of the repository; Task 2 is medium because the result of a failed
  model call that it writes comes from code that lands just before this work. The story is routine apart from that.
- Blast radius: Tasks 2 and 3 write the user's model file; Task 4 changes the order of the text output.
