# Learnings

Durable facts distilled from completed implementation runs. Read before starting work
in this repo; append only learnings that generalise beyond the task that surfaced them.

## CLI diagnostic tests must assert the distinguishing message text
- Type: recurring-finding
- Learning: `internal/cli/*_test.go` tests that assert only `err.Error()` contains the path, `":1:"`, a line number, or a count are vacuous — any unrelated line-1 diagnostic satisfies them. The established repo convention is to assert the tokens that identify *this* diagnostic (see `internal/cli/validate_test.go:253-258` asserting rule names plus symbol names, and `internal/parser/parser_test.go:53-80` asserting the message names both the declared and the supported version). New CLI leaves for a new error kind must assert the same distinguishing content as the parser-level test one layer down, not just position and count.
- Apply when: adding or reviewing a test in `internal/cli` (validate, fmt, export, diagram, schema) that exercises a new error or diagnostic path.

## Run repo tooling through `mise exec --`, not bare PATH
- Type: constraint
- Learning: `/Users/davidnguyen/Personal/Code/emod/mise.toml` pins `cargo:tree-sitter-cli = "0.26.9"`, but the user's global `~/.config/mise/config.toml` pins a separate `tree-sitter = "0.25.10"` that wins on PATH in a non-activated shell. The two CLIs emit different generated output (0.26.x drops the version suffix from the `parser.c` banner and rewrites `src/tree_sitter/array.h`; `grammar.json` and `node-types.json` are identical), so a bare `task test:grammar` can leave the tree looking clean while `mise exec -- task test:grammar` produces a ~111/72-line diff. CI (`jdx/mise-action@v4`) sees only the repo pin, so the repo-pinned resolution is the one that matters. CI has no dirty-tree gate, so this drift stays green and is only caught by checking `git diff --exit-code` yourself.
- Apply when: running any Taskfile target whose output is committed (notably `task test:grammar`), or verifying that generated files in a diff are reproducible.

## A task criterion requiring "committed" output cannot close
- Type: constraint
- Learning: implement-flow commits a task only *after* it closes, so an acceptance criterion phrased as "... and the output is committed" is unsatisfiable from inside the task — the audit re-checks `git log`/`git ls-tree`, finds nothing, and reports the criterion unmet on every attempt until `maxResolve` is exhausted. This burned all 5 attempts on US-001 Task 4. Phrase the criterion against the working tree instead — "regenerating leaves the tracked files byte-identical", "the file exists and matches X". Note that "`git status` is clean" is *also* unusable: a task under review always has uncommitted work.
- Apply when: writing or reviewing acceptance criteria during decomposition, especially for tasks that produce generated or checked-in artefacts.

## New DSL keywords must stay usable as field names
- Type: pattern
- Learning: emod keywords are not reserved words — they remain valid identifiers inside `fields` blocks. The Go parser handles this with `Instance.checkIdentifierLike()` (`internal/parser/parser.go`), and the tree-sitter grammar mirrors it with a permissive `any_identifier: $ => /[a-zA-Z_][a-zA-Z0-9_]*/` plus a keyword token narrow enough to match only in its own position (e.g. `version_header` bakes the separator into the token via `token(seq('emod', /[ \t]+/))` with `token.immediate` digits, so a bare `emod` cannot pair with a number on the next line). Adding a keyword to `internal/lexer/token.go` therefore needs a corresponding "field named X" case on both sides — see `internal/parser/parser_test.go:224` "keywords are usable as field names" and `editors/tree-sitter-emod/test/corpus/version_header.txt::Field named emod inside a fields block`.
- Apply when: introducing a new keyword into the emod language, in the Go lexer/parser or the tree-sitter grammar.

## Formatter output always begins with `emod N`
- Type: convention
- Learning: `formatter.Format` unconditionally emits a version header as the first line (`emod %d` from `pinnedVersion`, preserving `Model.Version` when `VersionDeclared` is set, otherwise `ast.SupportedVersion`). Every expected string in `internal/formatter/formatter_test.go` and every canonical-output constant in `internal/cli/fmt_test.go` must start with that line, while *input* fixtures may omit the header (the parser implies version 1 and leaves `VersionDeclared` false). `fmt --check` fails a file whose only deviation is the missing header.
- Apply when: adding a formatter golden, a `RunFmt` fixture, or an `.emod` round-trip test.

## `docs/dsl-reference.md` anchors embed the section number
- Type: convention
- Learning: every heading in `docs/dsl-reference.md` is `## <n>. <Title>`, so its in-document links are number-prefixed slugs (`[Slice Patterns](#6-slice-patterns)`, `[Flows](#7-flows)`, `[Cross-References](#10-cross-references)`). Inserting, removing or reordering a section renumbers every heading below it *and* invalidates each link that cites one of those numbers — four such links exist today. Nothing catches the drift: neither `Taskfile.yml` nor `.github/workflows/ci.yml` runs a markdown link check, and a stale `#7-cross-references` link (pointing at "7. Fields") survived an earlier insertion unnoticed. After editing the section list, re-derive the anchors by listing `^## [0-9]+\.` and `\(#[0-9]+-` and reconciling the two.
- Apply when: adding, removing or reordering a numbered section in `docs/dsl-reference.md` (or any doc using `## <n>. Title` headings).

## Additive output changes owe a byte-identical receipt for models that do not use the feature
- Type: convention
- Learning: every writer in this repo (`internal/formatter`, `internal/export`, `internal/diagram/svg.go`) is expected to produce the exact bytes it produced before when the new field is absent, and the change must prove it rather than assert it. The diagram packages do this with `withoutDescriptions` (`internal/diagram/contract_test.go:589`), which strips the new prose from a model and compares shapes, fills, positions and arrows against the described render, so a change that added, moved or repainted a box fails. The undescribed `test.HotelReservation` fixture exists to be the same witness for the parser and CLI layers. State the receipt in the commit message; a reviewer reads its absence as unverified scope creep.
- Apply when: adding a field to any AST node that a formatter, exporter or diagram renderer writes out.

## A new exported field must land in JSON, CUE and `schema.cue` in the same change
- Type: constraint
- Learning: two subtests couple the three surfaces. "CUE and JSON exports describe the same model" (`internal/export/export_test.go:3317`) decodes both exports of one fixture and `require.Equal`s the documents, so teaching one format about a field fails immediately; "output conforms to the schema's Model definition" runs `cue vet -d '#Model'` against `internal/cue/schema.cue`, so the embedded schema must gain the field too. The diagram JSON document is deliberately *not* coupled: `jsonDiagramEvent` (`internal/export/diagram.go`) forks `jsonEvent` precisely so a new AST field cannot leak through a translation's inline event into the node-and-edge contract, and a subtest walks the whole diagram document asserting the key appears nowhere. Do not re-merge those two structs.
- Apply when: adding a field to the JSON or CUE export, or wondering why the diagram document has its own event type.

## Shared fixtures come in an unfeatured/featured pair, guarded by a walk that must be extended
- Type: pattern
- Learning: `internal/test/fixtures.go` holds `HotelReservation` (uses no optional feature, witnesses that plain files still parse and still render byte-identically) alongside `DescribedHotelReservation` (exercises the feature everywhere it can appear, and is the one model the formatter, export and diagram packages assert against). Keep both roles when adding the next optional feature. The guard subtest "the shared described model describes every construct that accepts one" (`internal/parser/parser_test.go:3157`) only guards what `describableConstructs` (`:4050`) actually visits — the model, its actors, then every context and the slices below it — and what its `require.Subset` list names. A construct that gains the field but is not added to both is silently unguarded: dropping its description leaves the test green while the downstream round-trip tests quietly lose that input. Verify an extension by deleting the description from the fixture and confirming the test fails.
- Apply when: adding to or editing `internal/test/fixtures.go`, or extending an optional field to a new construct.

## De-duplicate before a fan-out edit, and land the de-duplication with proof
- Type: convention
- Learning: when the same edit would be copied into N sibling writers, this repo extracts the shape first: `writeCUEList`/`lineIfSet` replaced twelve `write*List` methods, `sliceXPositions`/`contextBounds`/`layoutWidth` replaced four copies of the layout arithmetic, `svgRectAttributes`/`svgRectElement` replaced three rect builders, `blankLineBetweenBlocks` replaced the `needsBlank`/index pairs, and `buildDescribedBlock` replaced nine brace-repeat-choice spellings. The extraction is welcome; what gets flagged is shipping ~300 mechanical lines inside a field-addition commit with nothing showing the output did not move. Carry a differential receipt (randomized-model diff, or the fixture across every format) and prefer a separate preparatory commit when the refactor is larger than the feature edit. Also give extracted helpers the parameters their siblings take — a `write*` helper that hardcodes indent level 0 while every sibling takes `level` invites a nested call that silently emits at column 0.
- Apply when: an edit would otherwise be pasted into more than about three sibling functions.

## A new block entry keyword owes three things to the parser's diagnostics
- Type: pattern
- Learning: (1) every construct's `default:`/`else` branch spells out the entries it accepts — eight messages read `expected description, … in <construct>` — so a new entry means editing all of them, and the tests assert that text. (2) A keyword whose value is malformed must report once: recover by draining the rest of the line with `p.checkSameLineAs(keywordTok)` and stopping at `lexer.CloseBrace` (see `parseDescriptionInto`, `internal/parser/parser.go:1288`), not with a single `p.advance()` — one unquoted description otherwise emits five diagnostics as each remaining word fails to match a block entry. (3) Pin it with `require.Len(t, diags, 1)`; that assertion appears throughout `internal/parser/parser_test.go` and is what makes the cascade a test failure.
- Apply when: adding a keyword that may appear inside a block construct in `internal/parser/parser.go`.

## A line-oriented declaration must gate every optional trailing token on the first token's line
- Type: constraint
- Learning: block bodies in `internal/parser/parser.go` loop until `}` or EOF, so nothing but an explicit line check stops a declaration from reaching into the next line. `parseField` read name, then type, then an optional modifier guarded only by identifier-likeness, and a modifier-less field therefore ate the following line's name — `roomType string` above `guestId string required` parsed as one field `roomType string guestId` plus a bogus `string required`. The guard is `p.checkIdentifierLikeSameLineAs(nameTok)` (`checkSameLineAs` + `checkIdentifierLike`), positioned against the *first* token of the declaration, and the failure path drains with the shared `p.skipRestOfLine(tok)` — which also stops at `lexer.CloseBrace`, so `fields { guestId }` still closes its block. Formatter idempotence does not catch this class: `emod fmt` rewrote the file into the mangled shape and was then byte-stable on the wreckage. Only a parse→format→reparse comparison against the original model does (`internal/formatter/formatter_test.go:427` "round-trip through the parser").
- Apply when: adding or editing a construct in `internal/parser/parser.go` whose parts sit on one line with any part optional.

## Exercise an omitted optional part mid-block, never as the last entry
- Type: pattern
- Learning: an optional part left out at the end of a block has nothing to run into, so it witnesses nothing. Every field in `HotelReservation`, `DescribedHotelReservation` and every `.emod` under `examples/` carries a modifier, which is why a `parseField` that could swallow the next line survived every round-trip, alignment and golden test in the repo. `KeywordFieldSearchCatalog` (`internal/test/fixtures.go`) deliberately puts its modifier-less fields mid-block ahead of a further field, and that placement is the whole point of the fixture — a reviewer should read a moved-to-the-end instance as coverage lost.
- Apply when: writing a fixture, corpus case or golden that is meant to cover an optional element being absent.

## A differential receipt must first prove the twin actually differs
- Type: convention
- Learning: the strip-or-rename helper behind a differential ("the two renderings are identical apart from X") is itself untested, and one that quietly misses a nesting level — e.g. the event nested inside a `translation`, which `test.WithOrdinaryFieldNames` has to walk explicitly — turns the receipt vacuous: identical inputs trivially produce identical output. Both differentials added for keyword-named fields open with `require.NotEqual` on the part that must move (`internal/export/export_test.go:2832`, `internal/diagram/contract_test.go:203`) before asserting everything else is equal. Pair every `withoutX`/`withOrdinaryX` comparison with that guard.
- Apply when: writing a test that compares a model against a transformed twin to prove a change reached exactly one surface.

## Name an extracted helper after the contract its callers rely on
- Type: recurring-finding
- Learning: two advisories in one story landed on the same defect — a helper whose name describes the happy path while callers depend on something else it does. `skipRestOfLine` (`internal/parser/parser.go`) also halts at `lexer.CloseBrace`, which is exactly what lets `fields { guestId }` close its block, so the name understates the stop condition (`skipRestOfLineOrBlockEnd` states it). `test.WithOrdinaryFieldNames` (`internal/test/fixtures.go`) uses the Go `With…` prefix, which promises a modified copy, but renames in place and returns the same pointer, so a caller keeping a reference to the original silently loses the keyword names (`RenameFieldsToOrdinary`, or a deep copy, removes the trap). Before naming an extraction, state the postcondition a second caller would rely on, then check the name says it.
- Apply when: extracting a shared helper from duplicated code, or adding an exported helper to `internal/test`.

## Put a new parser subtest in the group that owns the construct
- Type: convention
- Learning: `internal/parser/parser_test.go` is one umbrella split into thirteen top-level `t.Run` groups named for the area under test — "version header" (:23), "model and actors" (:322), "contexts, aggregates and slices" (:568), "commands, events and flows" (:764), "triggers" (:987), "views" (:1124), "automations" (:1392), "translations" (:1622), "error reporting" (:1849), "event sources and tags" (:2251), "descriptions" (:2587), "comments" (:3295), "decides_on" (:3491). A subtest belongs to the group that owns the construct it exercises, not to whichever group happened to hold the nearest prior example: the keyword-as-field-name subtests sit in "version header" (:225, :243) because a lone `emod`-named-field case lived there, though field parsing belongs under "commands, events and flows" and construct-name rejection under "error reporting".
- Apply when: adding a subtest to `internal/parser/parser_test.go` (or any of this repo's large umbrella test files).

## A declared flag works after the file argument; an undeclared one fails in either position
- Type: constraint
- Learning: `github.com/urfave/cli/v3` parses a flag wherever it is written, so a flag the command declares is honoured after the file argument as well as before it. Under v2 emod reordered the arguments itself to get this, because v2 stopped parsing at the first argument that was not a flag; v3 needs no such code and it is gone. Verified at `5c5c647`: `emod diagram reservation.emod --format mermaid` prints mermaid and writes no file, `emod diagram reservation.emod --specs` writes a diagram carrying its spec cards, and `emod export reservation.emod --format cue` prints CUE while `--format json` prints JSON. What fails is an *undeclared* flag: only `glossary` declares `Aliases: []string{"f"}` (`internal/cli/app.go`), so `-f` exits 1 with "flag provided but not defined: -f" on `diagram`, `validate`, `lint`, `export` and `slices list` — in **both** positions, which is what shows the cause is the missing alias and not the placement. This entry previously claimed the opposite, having generalised from `-f` observations to every flag; the version had not moved at the time, so the claim was wrong when written rather than stale, and it cost US-016 a decided open question ("`--specs` is written before the file argument") resting on a constraint that does not exist. Its other half is stale too: `glossaryPathAndFormat` no longer exists, and `RunGlossary` takes its path and format directly.
- Apply when: writing an acceptance criterion or a README example that puts a flag after the file, or debugging a flag that appears to be ignored — check first whether the command declares the spelling you used.

## New file-taking CLI commands compose `parseModelFile` and `reportExitError`
- Type: convention
- Learning: `parseModelFile(command, path)` (`internal/cli/parse.go`) is the shared read → `lexer.Scan` → `parser.Parse` → `formatText(diagnostics)` opening, and it produces the missing-file `LintError` — message `"<command> requires exactly one file argument"`, `ExitCode: 1`, `Cause: ErrMissingFileArgument` — that CLI tests branch on with `errors.As`. `validate.go:25`, `export.go:33`, `lint.go:117` and `diagram.go:35` each still hand-roll that same pair; `slices` and `glossary` call the helper. On the app side every `Action` is one line, `return reportExitError(RunX(...))` (`internal/cli/app.go:12`), which unwraps `*LintError` onto `urfave.Exit("", code)` and prints the message to stderr. Compose both rather than copying an older command's body, or the new command drifts on the cause callers match and on how diagnostics reach stderr.
- Apply when: adding a command to `internal/cli` that takes an `.emod` file.

## AST-to-bytes renderers are named `Export<Format>`
- Type: convention
- Learning: every renderer that turns a model into bytes takes the `Export<Format>(model *ast.Model) ([]byte, error)` form — `diagram.ExportMermaid`, `ExportASCII`, `ExportSVG` (the diagram three take a trailing `Style`), `export.ExportJSON`, `export.ExportCUE`, `export.ExportDiagramJSON`. `internal/glossary` is the single deviation (`RenderMarkdown`, `RenderJSON`), which a reviewer flagged; it stands as written. A third verb (`Write…`, `Generate…`, `Print…`) fragments the family further, so a new renderer package takes `Export<Format>` and a new format inside `internal/glossary` matches its in-package siblings.
- Apply when: adding an output format anywhere in the repo, or naming a new package's entry point.

## An assertion whose expected value comes from the code under test is the recurring review finding
- Type: recurring-finding
- Learning: three stories running, the reviewer's surviving advisory has been an assertion that cannot fail — a CLI diagnostic test asserting only position and count, a differential comparing a twin that was never proved to differ, and now `require.Equal(t, string(rendered), string(again))` in `internal/glossary/glossary_test.go` deriving its expected value from a second call to the renderer. A repeat-call assertion only has teeth where the path ranges over a Go map: `internal/glossary` never does (`actorDescriptions` and the `seen`/`referenced` maps are lookup-only), `internal/diagram/mermaid.go:158` sorts its tag keys precisely because it does. Before writing an assertion, name an input that makes it fail; if the only such input needs the implementation changed, it is filler — and filler bolted onto a subtest named for something else (declaration order, here) also gives that subtest a second reason to fail.
- Apply when: adding a "render/format it twice" or "compare against a re-derived value" assertion, or reviewing a subtest that asserts more than the behaviour its name states.

## `internal/glossary` collects once and renders twice; the collected document is the JSON shape
- Type: pattern
- Learning: `newDocument(model)` (`internal/glossary/glossary.go`) is the only walk of the AST — `RenderMarkdown` (`markdown.go`) and `RenderJSON` (`json.go`) both start from it — and `document`/`contextSection`/`term` carry the JSON tags directly, so there is no second serialized type to keep in step. Markdown-only concerns live in `markdown.go`: `termGroup`, the heading constants and the heading levels. Two rules the shape encodes: `description` deliberately takes no `omitempty` while every collection does, because an undescribed construct must arrive with an empty string (the JSON counterpart of the heading markdown keeps) — this is the opposite of `internal/export`, whose documents `omitempty` their descriptions, so its structs are the wrong thing to copy here; and a new term kind (US-005's invariants, say) is a field on `contextSection` plus one more `termGroup` passed to `appendGroups`, not a new traversal. `slice`, `trigger`, `automation` and `translation` contribute no term of their own — a `translation`'s nested event is listed among the events — and `docs/dsl-reference.md` section 10 states that.
- Apply when: adding a term kind, an output format, or a field to the glossary, or wiring a new JSON document elsewhere in the repo.

## A second `require.Contains` on one message is often shadowed by the first
- Type: recurring-finding
- Learning: asserting that a diagnostic names both a symbol and its scope with two `require.Contains` calls silently collapses when the scope name is a substring of the symbol — `require.Contains(t, diags[0].Message, "Loan")` at `internal/validator/validator_test.go:1247` cannot fail, because `"OneCopyPerLoan"` asserted on the line above already contains `Loan`, and mutating the message to drop the scope entirely leaves the subtest green. Assert the qualified fragment the message actually spells (`aggregate "Loan"`), or follow the group's own sibling at `:1408` and `require.Equal` the whole formatted line (`shelf.emod:12: invariant "Zulu" is already declared in aggregate "Loan"`), which is the shape the ordering subtests use. Before adding a `Contains` to a message that already has one, check the new needle is not inside the old one.
- Apply when: writing or reviewing a test that asserts a diagnostic message names more than one thing (symbol plus scope, rule plus name, type plus field).

## `emod fmt` canonicalises order, so a fmt golden is never the input re-indented
- Type: constraint
- Learning: `formatter.writeSlice` (`internal/formatter/formatter.go:145`) emits a slice's entries in a fixed kind order — description, trigger, commands, events, views, automations, translations, flows, specs last — and `writeContext`/`writeAggregate` hoist every `invariant` to just after `description`, above the first nested block. The AST stores each kind in its own slice, so source interleaving is unrecoverable and formatting moves declarations: none of `test.HotelReservation`, `test.KeywordFieldSearchCatalog` or `test.InvariantLibraryLending` is byte-stable under `Format` (verified — flows migrate past translations, field columns re-align). The consequence for `internal/cli/fmt_test.go`: pin a canonical `<name>FormattedEmod` constant (`:118`, `:135`) and pass *that* to `requireFmtSettlesOn` (`:381`). Passing `readFile(t, path)` back as the expected value, or `require.Contains`-ing lines that appear verbatim in the input fixture, leaves a subtest that also passes when `RunFmt` writes the file back unchanged — flagged twice by independent reviewers on one task (`:323`).
- Apply when: adding a subtest to `internal/cli/fmt_test.go`, writing a formatter golden, or choosing an input fixture for a formatting test.

## JSON and CUE order their document keys differently — do not mirror one struct into the other
- Type: convention
- Learning: in `internal/export/json.go` every `json*` document type opens with `Name`, then `Description`, then the positions, then `Comments`, then its children; the CUE side (`cueWriter.write*`, `internal/export/cue.go`, `internal/cue/schema.cue`) opens with `comments?` and then `name`. `jsonInvariant` (`json.go:65`) shipped with `Comments` ahead of `Name`/`Statement` — the CUE order transplanted into the Go struct — so the emitted invariant object reads with its keys in a different order from every sibling. Nothing catches this: the "CUE and JSON exports describe the same model" subtest decodes both into Go values before comparing, and key order does not survive decoding. Copy the ordering from a `json*` sibling, not from the schema.
- Apply when: adding a document type or field to `internal/export/json.go`, `internal/export/cue.go` or `internal/cue/schema.cue`.

## A new shared fixture owes `internal/oracle` a zero-diagnostic subtest
- Type: convention
- Learning: `TestCheck`/"clean input" (`internal/oracle/oracle_test.go:24`) holds one `require.Empty(t, oracle.Check(...))` subtest per fixture in `internal/test/fixtures.go` — `HotelReservation`, `DescribedHotelReservation`, `KeywordFieldSearchCatalog`, `InvariantLibraryLending` — because `oracle.Check` runs lexer, parser, validator *and* linter, so the fixture is pinned as something `emod validate` and `emod lint` both accept. A fixture that trips a lint rule breaks every downstream CLI test asserting exit 0, and DCB shapes are the usual tripwire: a `mode dcb` context needs tags on its events and a `decides_on` reaching them, or `dcb/untagged-event` and `dcb/orphan-tag-key` fire. Write the fixture, add the oracle subtest, and let it tell you the model is not clean.
- Apply when: adding a constant to `internal/test/fixtures.go`, or writing a `mode dcb` model anywhere in tests or `examples/`.

## A new block entry goes after `description` and ahead of nested blocks, in every writer
- Type: convention
- Learning: an entry added to a `context`/`aggregate` body lands in seven places, all of which agree on placement — `internal/formatter` (`writeContext:113`, `writeAggregate:131`, right after `writeDescription`, before the slice/aggregate loop), the `json*` struct fields, `cueWriter` (`export.go:1247`, `:1255`), `internal/cue/schema.cue`, `internal/glossary` (the `contextSection` field and `appendContext`'s `appendGroups` call, both before the aggregate loop), the tree-sitter entry list, and `docs/dsl-reference.md`. The writer that hurts to forget is the formatter: it renders from the AST and emits only what it knows, so `emod fmt` silently *deletes* an entry it has never heard of, and neither idempotence nor an existing golden notices — the guard is a parse → format → reparse comparison against the original model, plus the featured fixture that carries the entry.
- Apply when: adding a declaration entry to a block construct in `internal/parser/parser.go`.

## The two export guards cannot see a list neither writer emits
- Type: constraint
- Learning: `jsonContext` (`internal/export/json.go`) listed `invariants` and `aggregates` but no `slices`, and `cueWriter.writeContext` matched it, so every slice a `mode dcb` context declares directly on itself was missing from both model exports while the diagram document — which walks `ctx.Slices` — carried all four of `examples/dcb_model.emod`. Neither guard reaches that class of gap: "CUE and JSON exports describe the same model" compares the two exports against each other, so a list neither writer emits agrees trivially, and `cue vet -d '#Model'` constrains only the keys a document actually has, `#Context` declaring no `slices?` key to reject it with. What does catch it is a transcribed-map subtest — `listsKeyedBy(doc, "slices", "name", …)` over a fixture declaring the construct in every position the grammar allows, read back against the names an author wrote. With the key on all three surfaces a DCB model's JSON and CUE exports carry a `slices` list under each context, while the CLI listing printed "No slices found." for the same file, walking only `ctx.Aggregates` until `c36cb90` put every walk onto the `ast` traversal helpers.
- Apply when: adding a field or a list to `internal/export/json.go`, `internal/export/cue.go` or `internal/cue/schema.cue`, or relying on the export-parity and schema-conformance subtests to cover a construct.

## `RuleName` marks a diagnostic `emod lint --explain` can describe
- Type: constraint
- Learning: `diagnostic.Entry.RuleName` is what prints the `[rule]` bracket (`internal/diagnostic/entry.go:34`), and `emod lint --explain <name>` resolves it against `ruleDescriptions` in `internal/linter/descriptions.go` — fourteen entries, none of which is a validator rule. Hard errors that no configuration can silence therefore carry no `RuleName`: the cross-reference checks and the invariant redeclaration in `internal/validator/validator.go` set only position, severity and message. The two exceptions are live bugs, not precedent — `orphanDiagnostics` (`validator.go:146`) stamps `orphan-command`/`orphan-event`, so `emod validate` prints `[orphan-command]` while `emod lint --explain orphan-command` answers `unknown rule "orphan-command"` and exits 1 (verified). Naming a new rule obliges you to register its description; if there is nothing to configure, leave the field empty.
- Apply when: adding a diagnostic to `internal/validator` or a rule to `internal/linter`.

## A slice has two homes, and much of the repo still walks only one
- Type: recurring-finding
- Learning: a slice hangs off an aggregate (`agg.Slices`) *or* directly off a `mode dcb` context (`ctx.Slices`), so every walk needs both branches. Three places get it right and are the shapes to copy: `newModelIndex` (`internal/validator/validator.go:65-70`), `contextSlices` (`internal/glossary/glossary.go:63-66`) and `declaredSlices` (`internal/test/fixtures.go`). The ones that walked aggregates only were the CLI listing and every LSP walker — `definition.go`, `hover.go`, `references.go`, `semantictokens.go` — leaving go-to-definition, hover, find-references and highlighting blind to a DCB context's own commands, events and views, until `c36cb90` moved them onto the helpers; `emod slices list examples/dcb_model.emod` lists them now (verified). `jsonContext`/`cueWriter.writeContext` were the same until `slices` was added to both plus `#Context` in `internal/cue/schema.cue`. A fixture that declares the construct in only one home cannot catch any of this, which is why `test.SpecLibraryLending` declares specs in both and `test.SpecLibraryLendingSpecNames` transcribes the two homes' names as one list.
- Apply when: writing any walk over slices (a validator rule, an exporter, a CLI listing, an LSP feature), or building a fixture for a construct that lives on a slice.

## A bracketed list's terminator set decides whether one typo cascades
- Type: constraint
- Learning: `parseIdentifiersUntil(atEnd, msg)` (`internal/parser/parser.go:748`) errors and advances on every token that is not an identifier, so its `atEnd` predicate is the whole recovery story. The spec lists pass `atSpecEventListEnd` (`:547`), which stops at `]`, `}` and the sibling entry keywords `given`/`when`/`then`, and an unclosed `given [CopyBorrowed` reports exactly one diagnostic. `parseIdentifierList` (`:718`, serving `events` and `subscribes`) passes only `p.check(CloseBracket) || p.isAtEnd()`, and an unclosed `subscribes [CopyBorrowed` swallows the rest of the file: 16 diagnostics, including `event "string" does not exist` and `event "required" does not exist` from the following `fields` block (verified). Existing tests miss it because they only close their brackets. Give a new list the block-end and sibling-keyword stops, and pin it with `require.Len(t, diags, 1)` on the *unclosed* input.
- Apply when: adding a bracketed identifier list to `internal/parser/parser.go`, or reviewing a change to `parseIdentifiersUntil`'s callers.

## Diagnostics gathered from more than one AST collection must be position-sorted
- Type: convention
- Learning: the AST keeps each kind in a field of its own, so field order is not source order: a context's invariants sit apart from its aggregates', and a spec's `Given`, `When` and `Then` are three fields the author may have written in any order (`test.SpecLibraryLending` deliberately writes one spec's `then` above its `when`). Both new checks therefore sort by `comparePositions` before emitting — `scopedInvariantDiagnostics` (`internal/validator/validator.go:281`) and `specDiagnostics` (`:339`) — and acceptance criteria in this repo ask for "declaration order" explicitly. The assertion that pins it is one `require.Equal` against `reportedLines(diags)` (`internal/validator/validator_test.go:2908`), which shows the whole list on failure; `require.Len` plus `diags[0].String()` is the dominant older spelling (34 sites) and cannot catch a misordering at all.
- Apply when: adding a validator check that collects findings from more than one AST field or scope, or asserting on a multi-diagnostic result.

## `ast.ThenClause` dispatches through five type switches, none of which errors
- Type: pattern
- Learning: `Spec.Then` is a sealed interface (`internal/ast/ast.go:111`, marker method `thenNode()`) with `ThenEvents` and `ThenRejected` today. Adding a variant means editing five sites, and every one of them fails silently on a kind it has not heard of: `parseSpecOutcome` (`internal/parser/parser.go:498`), `formatOutcome` (`internal/formatter/formatter.go:390`, `default: return ""` — so `emod fmt` deletes the whole `then` line), `convertSpecOutcome` (`internal/export/json.go:437`, returns nil — JSON omits `then`), `cueWriter.writeSpecOutcome` (`internal/export/cue.go:144`), and the two bare type assertions in the validator (`validator.go:249` for `ThenRejected`, `:344` for `ThenEvents`). There is no `.golangci.yml` in the repo, so no exhaustiveness check backs any of it. `docs/proposals/specs-and-metadata-proposal.md:358` plans `ThenView` and `ThenCommand`, so this is the next story's trap: add the variant, and the parse→format→reparse comparison against the original model is the only thing that will notice the formatter dropped it.
- Apply when: adding a variant to `ThenClause` (or to `ast.PredicateExpr`, which fans out the same way through `internal/validator`, `internal/linter` and `internal/formatter`).

## A spec is not a reference: a command only a spec exercises is still orphaned
- Type: constraint
- Learning: `index.referencedCommands` and `index.producedEvents` are filled from flows, triggers, automations, translations and external sources — not from specs. A slice holding `command BorrowCopy`, `event CopyBorrowed` and a spec naming both, with no `flow`, reports `[orphan-command]` and `[orphan-event]` (verified). So every spec-carrying fixture still needs its flow, which is what `test.SpecLibraryLending` does in all four command slices, and the `oracle.Check` zero-diagnostic subtest is what tells you if it does not. The same asymmetry is the thing to decide deliberately if a lint rule about spec coverage is ever added: today a spec proves nothing about a construct being reachable.
- Apply when: writing a fixture or `.emod` example that declares specs, or adding a rule that reasons about whether a construct is used.

## `emod fmt` moves a spec to the end of its slice and orders its entries given/when/then
- Type: constraint
- Learning: `writeSlice` appends specs after flows, and `writeSpec` (`internal/formatter/formatter.go:375`) emits `given`, then `when`, then `then`, whatever the source order was. An empty history is written by leaving the line out entirely, so `given []` and no `given` at all both format to no line (`internal/formatter/formatter_test.go` pins both spellings against one expected output). A spec written mid-block between an event and a flow therefore lands at the bottom of the block in `specFormattedEmod` (`internal/cli/fmt_test.go`), and a doc or example that shows a spec in source position is not what `emod fmt` would write. Note the contrast with a context/aggregate entry, which goes directly after `description` and above the nested blocks: a new slice-level kind appends at the end instead.
- Apply when: writing a fmt golden or a canonical constant containing specs, or adding another entry kind to a slice body.

## A spec's `when` resolves against commands *and* events; `given`/`then` against events only
- Type: constraint
- Learning: `declaresCommandOrEvent` (`internal/validator/validator.go:130`) backs `when` because a command slice's `when` names a command while an automation slice's names the triggering event; `undeclaredSpecEvents` (`:360`) checks `index.eventNames` alone, so `given [BorrowCopy]` is rejected with `event "BorrowCopy" does not exist` even though the model declares that command (verified). Only the loose half is pinned — `internal/validator/validator_test.go:1013` covers a `when` naming a declared event, but no subtest gives a `given` or `then` a name declared as a command, so "tidying" `undeclaredSpecEvents` to use `declaresCommandOrEvent` leaves every test green while widening the language. Add that subtest before touching either lookup, and keep the two deliberately different.
- Apply when: editing spec reference resolution in `internal/validator`, or implementing the proposal's "the `then` shape must match the slice pattern" rule.

## `require.NotEqual` on a stripped twin is satisfiable without stripping anything
- Type: recurring-finding
- Learning: the guard that a differential's twin really differs is weaker than it looks — container-shape churn alone answers it. `slicesWithoutSpecs` (`internal/test/fixtures.go`) leaves a nil list nil for exactly this reason: preallocating `make([]*ast.Slice, 0, n)` would make the copy unequal to the original with no spec removed. Stripping only one of a construct's homes passes it too. So pair `NotEqual` with a positive check on the content that must be gone and the content that must be found: `require.Empty(t, test.DeclaredSpecNames(unstated))` plus `require.Equal(t, test.SpecLibraryLendingSpecNames, test.DeclaredSpecNames(stated))` (`internal/diagram/contract_test.go`), and `require.ElementsMatch` that the text search finds the feature where it does belong before asserting it appears nowhere in the other document (`internal/export/export_test.go`).
- Apply when: writing or reviewing a `WithoutX`/`WithOrdinaryX` twin helper and the differential assertions built on it.

## All three spellings of `reads` resolve, and widening a reference check moves the models first
- Type: constraint
- Learning: `modelIndex.viewNames` is filled in `collect(slice)` (`internal/validator/validator.go`) over every slice of both homes, so a trigger's, an automation's and a translation's `reads` all resolve model-wide — across aggregates, across contexts, and against a `mode dcb` context's own slices. The reference checks in `referenceDiagnostics` funnel through `appendUndeclaredRef(diags, kind, name, pos, declared)`, which carries the empty-name guard, so each of the two US-002 added was one line rather than a copy of the guard/lookup/`errorAt` shape; each diagnostic sits on the *value's* position (`ReadsPos`, never the construct's name) and carries no `RuleName`, since a hard error is not something `emod lint --explain` describes. What the widening actually cost was the sweep: five shared fixtures and two checked-in `all_patterns.emod` files named views their own model never declared, and because `RunValidate` and `RunLint` are both `oracle.Check` and error on any diagnostic whatever its severity, they stopped being models the pipeline accepts the moment the check landed — taking `internal/oracle`'s leaves, roughly forty `internal/cli` subtests, two `internal/lsp` leaves and two picture-and-document guards with them. Three commits of model moves preceded the two-line production change. Note that `AutomationReadsLibraryLending` and `AutomationScheduleLibraryLending` are invisible to a scan for zero-diagnostic assertions: they already carry an expected diagnostic list, so they fail by *gaining* a line rather than by going from empty to non-empty.
- Apply when: adding a cross-reference existence check to `internal/validator`, or estimating the blast radius of any check that turns a previously-accepted model into a reporting one.

## A new optional field ships a six-part fixture kit, not a bespoke model per package
- Type: pattern
- Learning: `AutomationReadsLibraryLending` repeats the kit `SpecLibraryLending` established, and every downstream package consumes it instead of writing its own source: the fixture const in `internal/test/fixtures.go` declaring the feature in both slice homes with one instance omitted *mid-block*; the parsing accessor `…Model(t)` in `internal/test/models.go`; a hand-transcribed `…ViewNames`/`…SpecNames` var in declaration order across both homes; a `Without…` twin; a `Declared…(model)` getter that walks `declaredSlices`; and a zero-diagnostic `oracle.Check` leaf. Twins are built on `copyWithEditedSlices(model, edit func(*ast.Slice))` plus the generic `editedCopies[T](items []*T, edit func(*T)) []*T` — `WithoutSpecs` and `WithoutAutomationReads` are each two lines on it. Two mechanics are load-bearing: `editedCopies` leaves a nil list nil on purpose (preallocating an empty one answers a `NotEqual` guard with nothing stripped), and the copies are shallow, so an edit reaching inside a slice's commands/events/views/automations must nest a second `editedCopies` or it writes through to the model the caller passed and the differential compares a model with itself.
- Apply when: starting the fixture task of a story that adds an optional field to the DSL, or adding a `Without…` twin to `internal/test/fixtures.go`.

## The viewer's save path is `importer.ImportDiagram`, so a diagram-node field owes a read-back
- Type: constraint
- Learning: the viewer exports to `.emod` by handing its nodes and edges to WASM (`internal/wasm/pipeline.go:79`), which runs `importer.ImportDiagram` then `formatter.Format` — `internal/viewer/static/emod-export.js` is fifteen lines of pass-through and contains no per-construct knowledge. So a key `collectSliceNodes` (`internal/export/diagram.go`) writes onto a diagram node but `builder.buildSlice` (`internal/importer/importer.go`) does not read back is silently dropped the moment a user saves from the viewer, and nothing on the export side notices. The guard is the round-trip in `internal/importer/importer_test.go`: `require.Equal(t, source, formatter.Format(importFrom(t, source)))` with `source` already in canonical `emod fmt` form, plus `importExported(t, model)` for a shared fixture read back with its `Declared…` getter and its twin. Note the two channels are separate — a value carried as node metadata survives without any edge, and `reads` *edges* in an imported document fold onto translations only.
- Apply when: adding a field to a diagram-document node in `internal/export/diagram.go`, or reviewing a change that claims the diagram document already carried a key.

## `internal/viewer/static` is a display surface with its own vitest harness
- Type: convention
- Learning: `showDetailPanel` (`internal/viewer/static/ui.js`) renders one section per node type, and a node key no section names is invisible in the viewer however faithfully the Go pipeline carries it — the automation section listed trigger event, command and target context while the trigger and translation sections had already listed `Reads`. Its tests are JS: `internal/viewer/tests/*.test.js`, vitest on jsdom (`internal/viewer/vitest.config.js`), run by `task test:viewer`, which `npm ci`s inside `internal/viewer` and is not part of `task test:unit`. jsdom implements no SVG geometry, so a test calls `installSVGGeometry()` from `./svg-env.js` at module scope, and the spelling in files whose module under test touches geometry is the dynamic `const { UI } = await import('../static/ui.js')` (`visibility.test.js`, `detail-panel.test.js`). `showDetailPanel` had no test at all before `detail-panel.test.js`, so restructuring it belongs in its own commit — a reviewer read the twelve helpers extracted alongside one new row as unprotected churn over field-editor, node-delete and section paths the new test does not cover.
- Apply when: a story adds a field that a user should see in the viewer, or any change under `internal/viewer/static`.

## JSON key order is assertable from the raw bytes — `emittedKeyOrder` already exists
- Type: convention
- Learning: `emittedKeyOrder(t, raw)` (`internal/export/export_test.go`, with the `keyOrderReader` token walker beside it) lists the keys of every named object in the order the writer emitted them, filed under the object's `name`. That closes the gap the JSON/CUE ordering learning above records as uncatchable: a `json*` struct whose fields were transplanted from `internal/cue/schema.cue` order now fails an assertion instead of shipping. The shape to copy: build a model declaring the new construct beside the sibling it should file its keys like, export, and `require.Equal` both key lists (`"name", "position", …_position, reads_position, command_position, …`) — the sibling's list in the same subtest is what makes the expectation non-arbitrary. Decoding into `map[string]any` still loses order, so the read-back helpers (`listsKeyedBy`, `automationReadsByOwner`) answer *content* questions only.
- Apply when: adding a field to a `json*` document type in `internal/export/json.go`, or asserting where a construct files its keys.

## Assert a short keyword in a diagnostic with a `\b`-bounded `require.Regexp`
- Type: convention
- Learning: `on` sits inside `descriptiOn`, `cOntext` and `automatiOn` — all three are words of the very message under test (`expected description, on, trigger, reads, command, or target in automation, got %q`, `internal/parser/parser.go:1101`) — so `require.Contains(t, msg, "on")` passes against a parser that never learned the keyword. Both loops covering the new entry spell it `require.Regexp(t, `\b`+entry+`\b`, diags[0].Message)` (`internal/parser/parser_test.go:2937`, `:3007`). This is a different failure from the shadowing recorded above: there the needle hides inside a needle asserted a line earlier, here inside unrelated words the message has always contained. The remaining short keywords — `and`, `or`, `not`, `tag`, and US-003's `every` — all have the same problem.
- Apply when: asserting that a diagnostic or a generated line names a keyword of about four characters or fewer.

## Rename an AST field without moving a single wire name
- Type: convention
- Learning: `ast.Automation.TriggerEvent` → `OnEvent` touched 23 files, every one of them `.go`. The serialized spellings all stayed: the `json:"trigger_event"` tags in `internal/export/json.go` and `internal/importer/importer.go`, the `cueWriter` line, `internal/cue/schema.cue`, `internal/cue/embed_test.go`, the five `internal/viewer/{static,tests}` JS files reading `node.trigger_event`, and the `automation_trigger` edge type, which keeps its name for good. The receipt that the rename carried nothing is that no `.emod` source, golden or expected constant is edited — a "rename" whose diff moves an expected byte string is a wire rename in disguise. The viewer half is the trap: it is out of the Go compiler's reach and only `task test:viewer` (not part of `task test:unit`) would notice, so renaming the Go field and the wire key in one change breaks JS silently.
- Apply when: renaming a field on an `internal/ast` node, or scoping a story that wants both the Go identifier and the serialized key renamed.

## A commit-message receipt is the commit author's obligation, never an acceptance criterion
- Type: constraint
- Learning: this file asks differential receipts to be stated in the commit message, and decomposition transcribed that straight into a criterion — "No line other than the automation's activation line moves in any golden or canonical constant — state the diff in the commit message". implement-flow commits a task only after it closes, so the diff half verified from `git diff HEAD` while the commit-message half closed with no evidence available at any point (the same root cause as "A task criterion requiring 'committed' output cannot close", reached by a phrasing that reads perfectly natural). Criteria must be checkable against the working tree — "`git diff` moves exactly one line per golden" — and the commit-message wording belongs to the commit step, not to the criterion list.
- Apply when: writing an acceptance criterion whose proof is a diff, a receipt, or anything else that lands in a commit message.

## A `Declared…` getter answers `nil` for a fixture that declares none of the construct
- Type: recurring-finding
- Learning: `DeclaredActivationEvents`, `DeclaredAutomationReads` and `DeclaredSpecNames` (`internal/test/fixtures.go`) append only stated entries, so a fixture with no automation reads back `nil` and `require.Equal(t, nil, test.DeclaredActivationEvents(reparsed))` holds even if the writer emits no activation line at all. Two independent reviewers flagged the same instance: a new round-trip table case running `test.SpecLibraryLendingModel` (`internal/formatter/formatter_test.go:913`) whose only added assertion was that vacuous one, and which otherwise cloned the round-trip already asserted at `:746`. The round-trip group keeps one leaf per fixture — fold a new per-fixture assertion into the existing leaf rather than opening a parallel table, and pair the getter only with a fixture whose transcribed `…ActivationEvents`/`…ViewNames`/`…SpecNames` list is non-empty.
- Apply when: asserting on a `Declared…` getter, or adding a fixture case to `internal/formatter/formatter_test.go`'s round-trip group.

## Rename a DSL keyword by accepting both spellings first and letting `emod fmt` migrate the tree
- Type: pattern
- Learning: retiring `trigger` inside an automation runs as an ordered sequence, and the order is what keeps the suite green at every commit. The parser learns the new keyword writing into the *same* AST field, last-wins (`parseAutomation`, `internal/parser/parser.go:1057`), so no fixture, golden, example or corpus case moves; the grammar admits the new item beside the old; the Go field is renamed with no wire name touched; `emod fmt` switches to emitting only the new spelling, which is simultaneously the migration path a user's file has and the mechanical way every `.emod` in the tree is rewritten; only then is the old spelling rejected and the sources moved. Wire, schema and viewer names come after that, separately. Collapsed into one breaking commit instead, every golden, canonical constant, example and corpus case has to move in the same change as the parser, and nothing isolates a regression.
- Apply when: renaming or retiring an emod keyword, or decomposing a story that changes an existing DSL spelling.

## `docs/dsl-reference.md` is the one keyword surface no test reaches, and a retirement story forgets it
- Type: constraint
- Learning: US-002 retired `trigger` inside an automation across parser, grammar, formatter, JSON, CUE, `schema.cue`, importer and viewer over eight tasks and never touched the reference, so `docs/dsl-reference.md` still documents the rejected shape in two places: the Automation Pattern skeleton and its bullets (`:328-340`, `trigger <EventName>` plus "`trigger`: the event that activates this automation" and "`trigger` and `command` are required"), and the Cross-References row for `event <Name>` (`:630`, `automation { trigger <Name> }`). Pasting that skeleton into a file now yields two diagnostics from `emod validate` (verified: `trigger is not an automation entry: name the activation event with on`, then `automation block requires either an on event or an every schedule`). Nothing links the doc to the language — no CI check extracts or validates its snippets — so the sweep list for a keyword change has to name it explicitly, in both the pattern section and the cross-reference table, alongside the editor surfaces the fan-out learning above covers.
- Apply when: adding, renaming or retiring an emod keyword, or writing the task list for a story that changes a DSL spelling.

## Retiring a keyword needs its own parser arm, not the fall-through, and three closing braces as the receipt
- Type: pattern
- Learning: a keyword the lexer still tokenizes must get a dedicated `case` in the entry switch (`parseAutomationEntry`, `internal/parser/parser.go:1063`) — falling to `default` reports the generic "expected description, on, reads, command, or target in automation, got %q", which names no replacement. The arm reports at the keyword token with `p.errorAt` and drains with `p.skipRestOfLineOrBlockEnd(tok)` (`:1498`), and the retired word leaves the `default` message, pinned out with `require.NotRegexp(t, `\btrigger\b`, diags[0].Message)` beside the `\b`-bounded loop over the accepted entries (`internal/parser/parser_test.go:3066`). What proves the drain stopped in the right place is not `require.Len(t, diags, 1)` alone but reading back the entries written *below* the rejected line plus `require.NotZero` on `automation.ClosePos.Line`, `slice.ClosePos.Line` and `model.Contexts[0].ClosePos.Line` (`:2986-3040`) — a drain that eats the `}` leaves those zero while the diagnostic count still looks right.
- Apply when: rejecting a keyword or spelling the parser used to accept, or reviewing a recovery path that skips tokens.

## A key rename owes a retired-key negative assertion on every surface that reads the key
- Type: convention
- Learning: asserting the new key reads back passes just as well against a reader that accepts both spellings, so each of the three surfaces renamed in this run pairs its positive leaf with a retired-key one, and the shape is worth copying wholesale: `internal/cue/embed_test.go:112` vets `fullModelJSON` with the automation re-keyed the old way and requires the failure to name it (this works because `#Automation` and its siblings in `internal/cue/schema.cue` are plain closed definitions, so an unknown key is an error rather than an ignored extra); `internal/importer/importer_test.go:208` builds one document through a `documentKeying(key string)` closure, imports it twice, and requires the retired spelling to yield an empty field; `internal/viewer/tests/detail-panel.test.js:85` shows the em-dash placeholder for a node stating the value under the retired key. Without those, a reader left accepting both keys, or a schema left declaring both, ships green.
- Apply when: renaming a serialized key in `internal/export`, `internal/importer`, `internal/cue/schema.cue` or the viewer's JS.

## A diagram-node key has three readers, and they must move in one commit
- Type: constraint
- Learning: the key travels on struct tags alone — `jsonDiagramNode` (`internal/export/diagram.go:20`) writes it, `diagramNode` (`internal/importer/importer.go:35`) reads it, and `internal/viewer/static/ui.js` reads it a third time in `showDetailPanel`; no Go code in between mentions the string. Tasks 7 and 8 moved the two Go tags together for exactly the right reason (an exporter and importer keyed differently drop the value on the viewer's save path, silently) and then left the JS a commit behind, so the tree at `949b102` exports `on_event` while the panel reads `node.trigger_event` and shows `—` for every automation's activation event — with `task test:unit` and `task test:viewer` both green, because the JS test fed the old key too. Rename all three in one change, or the intermediate commit is a user-visible regression no suite can see.
- Apply when: renaming a key on a diagram-document node, or decomposing a wire-rename story into Go and viewer tasks.

## Parser diagnostics at a stored `ast.Position` go through `p.errorAtPosition`
- Type: convention
- Learning: `errorAtPosition(pos ast.Position, msg string)` (`internal/parser/parser.go:1525`) is the single constructor for a diagnostic reported away from the current token — the block-completeness checks in `decides_on`, `view`, `automation` and `translation` all call it with the position they stored (`:699`, `:702`, `:1014`, `:1054`, `:1057`, `:1178`, `:1181`, `:1184`), and `errorAt(tok, msg)` now delegates through it. Those eight sites were hand-built `&diagnostic.Entry{Filename: x.Pos.Filename, Line: …, Column: …, Message: …}` literals; a ninth copy is six lines that can silently take `p.filename` instead of the stored position's filename, or omit a field a future `Entry` gains.
- Apply when: adding a "block requires X" check or any parser diagnostic anchored to a position captured earlier rather than to `p.peek()`.

## Read a decoded export document back with `objectsUnder`/`statedUnder`, in the writer's slice order
- Type: pattern
- Learning: `internal/export/export_test.go:4177-4220` now has the generic walkers a read-back needs — `objectsUnder(parent, key)` casts a `[]any` of objects, `exportedSlices(doc)` visits each context's aggregates' slices *before* the slices that context declares directly (the order the writer emits, and the order a hand-transcribed `…ViewNames`/`…ActivationEvents` list is written in), `exportedAutomations(doc)` composes the two, and `statedUnder(objects, key)` collects only the objects that state something under the key. That last one is what makes `require.Equal` against a transcribed list mean something: padding silent objects with placeholders would turn the assertion into a count. `diagramAutomationReads` was rewritten onto `statedUnder`, so the bespoke `for _, node := range nodesOfType(...)` walker is no longer the shape to copy.
- Apply when: asserting that an export or diagram document carries a per-construct value, or adding a read-back helper to `internal/export/export_test.go`.

## A serialized key spells the DSL keyword; the Go field may name the concept
- Type: convention
- Learning: `ast.Automation.Schedule`/`SchedulePos` ship as `every` and `every_position` on every wire — `jsonAutomation` (`internal/export/json.go`) and `cueWriter.writeAutomation` (`internal/export/cue.go`), `#Automation` in `internal/cue/schema.cue`, `jsonDiagramNode`, the importer's `diagramNode`, and `node.every` in the viewer's JS — exactly as US-002's `OnEvent` ships as `on_event`. The Go identifier is free to describe the concept, but a key spelled after the field (`schedule`) splits the wire vocabulary from the language, and three negative leaves exist to catch it: `internal/cue/embed_test.go:123` re-keys the value `schedule` and requires `cue vet` to fail naming it, `automationNodeKeying` (`internal/importer/importer_test.go`) imports one node under each spelling and requires the wrong one to arrive empty, and `internal/viewer/tests/detail-panel.test.js` shows the em-dash for a node stating the value under a key the exporter never writes. A position key takes the keyword spelling plus `_position` (`every_position`, never `schedule_position`).
- Apply when: choosing the JSON, CUE or diagram-node key for a new DSL entry, or reviewing a field addition to `internal/export`, `internal/importer`, `internal/cue/schema.cue` or the viewer.

## An exactly-one-of block rule reports on top of the malformed entry's own diagnostic
- Type: constraint
- Learning: `parseAutomation` (`internal/parser/parser.go:1050`) checks the pair after the block closes — "automation block cannot declare both on and every" / "requires either an on event or an every schedule", both at the automation's name — and a malformed entry records no value, so `every nightly` as an automation's only activation line reports twice: once at `nightly`, once for the arity. `on "RoomReserved"` behaves identically, and the retired `trigger <Name>` is pinned at `require.Len(t, diags, 2)` in `internal/parser/parser_test.go`. Suppressing the arity report for one of them would make that keyword the one entry that counts as an activation form without recording one, and applying the suppression uniformly breaks the pinned trigger leaf. A test or acceptance criterion that wants exactly one diagnostic out of a malformed activation line must therefore give the block a valid sibling activation entry — the `every naming a bare identifier` fixture writes `on RoomReserved` below the offending line for that reason.
- Apply when: writing a criterion or a `require.Len(t, diags, 1)` assertion for a malformed entry of a construct whose entries carry a required-one or exclusive-choice rule.

## A mutually exclusive alternative has no stripped twin, and the importer must not fold one in
- Type: pattern
- Learning: an automation states `on` or `every`, never neither and never both, which costs two things the optional-field fixture kit takes for granted. There is no `WithoutSchedules` twin — deleting the schedule leaves a model the parser rejects — so the "nothing else moves" receipt is built by *swapping* the alternative rather than removing it: one model rendered twice differing only in which form a single automation states (`sweepingModel`, `internal/diagram/contract_test.go`; `pairedAutomations(schedule)`, `internal/viewer/tests/renderer.test.js`), with the featured twin first required to show the value so the comparison is not two identical pictures agreeing. And `foldEdges` (`internal/importer/importer.go:270`) fills `OnEvent` from an `automation_trigger` edge only when *both* forms are empty: an edge drawn onto a scheduled automation would otherwise fold into text `emod validate` rejects, which its leaf proves by re-scanning the formatted model instead of comparing fields.
- Apply when: adding an entry that is one of a mutually exclusive pair, or building the fixture kit, the differential receipt or the importer folding for one.

## A `*_position` key needs its value pinned to its own AST position
- Type: recurring-finding
- Learning: `emittedKeyOrder` pins where a position key files among its siblings and the text-search leaves pin that it appears, but both stay green when the key is wired to the wrong position — `SchedulePosition: convertPosition(a.OnEventPos)` would satisfy every assertion the `every_position` task added. The subtest that fails on a mis-wiring is "includes positions for automation name/activation event/reads/command/target and braces" (`internal/export/export_test.go`), which asserts the line and column of each of an automation's position keys, so a new `*_position` key belongs in that list and not only in the key-order expectation.
- Apply when: adding a `*_position` key to a `json*` document type in `internal/export/json.go`.

## A quoted or identifier block entry is one `case` on the `parse*EntryInto` family
- Type: convention
- Learning: `parseQuotedEntryInto(construct string, value *string, position *ast.Position)` (`internal/parser/parser.go:1396`, formerly `parseDescriptionInto`) and its sibling `parseIdentifierEntryInto` are the whole of an entry's parse-and-recover: advance the keyword, require the value token, `errorAt` the offending token, then `skipRestOfLineOrBlockEnd(keywordTok)`. The message interpolates the *consumed keyword's* value — `expected quoted string after %s in %s, got %q` — so `every` joined `description` and `external_system` as a caller without moving a byte of any existing diagnostic; hardcoding the construct's first keyword there would have made the schedule's error read "after description". Add a keyword by adding a `case` that calls one of the two: a hand-rolled advance/check/`errorAt` block drifts on the drain, and the drain is what keeps one malformed line from cascading into a diagnostic per remaining word.
- Apply when: adding a keyword entry to a block construct in `internal/parser/parser.go`.

## The viewer shows a node twice — the canvas box and the detail panel
- Type: convention
- Learning: a diagram-node key a user should see needs `appendBlockLabels` in `internal/viewer/static/renderer.js` — the box's drawn labels, plus the `<title>` inserted as the group's *first* child, which is where a group's hover tooltip is read from — as well as the `showDetailPanel` row in `ui.js`; they are separate readers, and a panel-only change leaves the automation drawing a bare name on the canvas. Assertions on a drawn label must walk the group's `<text>` elements (`drawnLabels`/`drawnText`, `internal/viewer/tests/renderer.test.js`), because `group.textContent` folds the `<title>` in and passes on the tooltip alone. The receipt that a second line fits the box is `drawnBoxes(svg)` — x, y, width, height and fill per node id — compared across a render with and without the value, after the badge's `y` is required to sit between that box's own top and bottom edge.
- Apply when: surfacing a new node field in the viewer, or asserting on what the viewer's SVG draws.

## A task's change-set assertion must name every file its own patterns require it to change
- Type: recurring-finding
- Learning: Task 8 of US-004 asserted "the only files this task changes under `editors/tree-sitter-emod` are `grammar.js` and files under `test/corpus/`" while its Patterns section said the task MUST delete `queries/highlights.scm:60` — a contradiction that forced a plan-impact finding. The two halves could have agreed from the start, because the pattern note also explained why the query file had to move: once `trigger_definition` stops admitting an `identifier`, the highlight pattern becomes impossible and tree-sitter refuses to compile the whole query file. A destructive pattern that touches a file outside a task's listed change-set is not a nit; the change-set assertion and the pattern are the two places an author reads what the task does, and a reviewer of the finished commit reads only the first.
- Apply when: decomposing a task with a "only these files change" assertion, or writing a pattern note that requires editing a file the task's change-set list does not name.

## A deletion's Verification grep can false-positive on kept wire-key assertion helpers
- Type: recurring-finding
- Learning: US-004 Task 9's verification `rg -n 'KindPos|Trigger\{[^}]*Kind' -g '*.go'` matches `_, hasKindPosition := tr["kind_position"]` locals in `internal/export/export_test.go` and `internal/cli/export_test.go`, because `KindPos` is a substring of `hasKindPosition`. Those helpers deliberately assert the retired *wire key* `kind_position` is absent (a task-carrying obligation from the earlier wire-key removal) and never reference the deleted AST field — the compiler proves the field's references are gone, and renaming them would churn tests guarding a different layer for no signal. Judge the criterion's intent (no field references, compiler-proven) over the literal grep, and record the decision instead of renaming.
- Apply when: writing a deletion task's verification grep, or closing a task whose grep matches identifiers that merely share a substring with the removed field.

## `emod fmt <file>` writes in place, so a receipt run dirties the working tree
- Type: constraint
- Learning: `emod fmt <file>` formats the file in place (gofmt `-w` style) and prints nothing to stdout — `--check` is the only flag that avoids the write. A byte-identical receipt that runs `emod fmt` against a real example or fixture therefore modifies that file in the working tree, and when the file was not already canonical (a pre-existing state several `.emod` files here are in) the diff is a wholesale reformat unrelated to the change under test. Copy the fixture to a temp path first, or `git checkout --` it afterwards.
- Apply when: verifying formatter output as part of an evidence receipt, or diffing the tree after any `emod fmt` invocation.

## An arrow between two constructs is drawn by five surfaces, and none of them reads another
- Type: pattern
- Recorded: 2026-11-18
- Observed: us-001-trigger-reads-many-views
- Learning: A relationship the diagram shows must reach each drawer. diagram.SliceEdges (internal/diagram/graph.go) is the one source of arrows for the SVG, the element copies, the edges of the diagram document (internal/export/diagram.go appendEdges) and emod trace, so one edge there gives all four an arrow. The ASCII and Mermaid diagrams walk the AST themselves (ascii.go prints a trigger's reads, Mermaid prints none, and TestExporterReadsEdges pins both). The importer reads the edge back on the two viewer save paths: foldEdges for ImportDiagram and diagramEdit for ApplyDiagram. The viewer needs EDGE_TYPE_BY_ENDS in static/model.js and edgeConfig in static/config.js, and renderer.js drops an unknown edge type or an endpoint id that no node carries with no error.
- Apply when: adding a relationship between constructs to the diagram, or extending an existing edge type to a construct that did not have it

## `EDGE_TYPE_BY_ENDS` carries only the direction the exporter writes
- Type: constraint
- Learning: the map is keyed `"<sourceType>><targetType>"` and consumed as `EDGE_TYPE_BY_ENDS[src.type + ">" + tgt.type] || "flow"` (`internal/viewer/static/model.js:158`), so each pairing is one-way on purpose. `reads` is written source=view, target=reader by the exporter and folded off the *source* label by the importer, so `"view>trigger"` and `"view>automation"` belong in the map and `"trigger>view"` must not: an arrow typed on the way in is folded by nothing, and the construct comes back off a save reading nothing while the user sees an arrow. The pin is a negative `it.each` table beside the positive one — "does not type a %s to %s arrow as %s, the direction the exporter never writes" (`internal/viewer/tests/model.test.js`).
- Apply when: adding a pairing to `EDGE_TYPE_BY_ENDS`, or reviewing a change that makes an edge type symmetric.

## An importer fold must re-check the endpoint node types, not only the edge type
- Type: constraint
- Learning: the viewer gives every arrow endpoint handles for repointing (`internal/viewer/static/renderer.js`), and a repointed arrow keeps the type it was given, so `foldEdges` can be handed a `reads` edge whose source is a command or an event. `readsDrawnFromView` (`internal/importer/importer.go:300`) therefore takes the label only when `src.Type == "view"`, and only when the node recorded no reads of its own, so node metadata beats a stale wire; without the type check a save writes `reads RecallCopy` onto an automation, which is a view reference `emod validate` rejects — the receipt is re-scanning the *formatted* model rather than comparing fields. The translation arm at `:283` is deliberately left unchecked, so it is not the shape to copy.
- Apply when: adding or editing a `case` in `foldEdges` (`internal/importer/importer.go`), or wiring a new edge type into the viewer's save path.

## Read an SVG arrow back as the two boxes it meets
- Type: convention
- Learning: `internal/diagram/contract_test.go` has `diagramConnection{source, target, paint}` (`:53`) — an arrow named by the labels of the boxes at its ends, plus the string it is painted with — and `svgConnections` (`internal/diagram/svg_test.go:438`) resolves into it: it maps each path endpoint to the box whose centre sits at that point and fails loudly when no box does. Assert connections by box label, and assert appearance by comparing a new arrow's paint against an arrow of the same kind already drawn in the *same* render (the translation's `reads` arrow was the reference for the trigger's and the automation's), never by restating coordinates or a style string — those move with layout and with the style table.
- Apply when: asserting what an arrow connects or how it is painted in `internal/diagram`'s SVG output.

## A "the save is text emod accepts" receipt must keep the parse diagnostics
- Type: recurring-finding
- Learning: `savedModelDiagnostics` (`internal/importer/importer_test.go`) returns `validator.Validate(saved)` and throws away the scan/parse half that `parseSaved` hands back beside the model, so it answers only for the validator layer. That matters because the hand-built documents in this file are minimal on purpose — automations stating neither `on`/`every` nor a command, views with no `fields` — and their formatted text carries parse diagnostics of its own (five, for the document at `:583`), so the helper reads clean over text `emod validate` would reject, and would go on reading clean if parse recovery ever dropped the construct under assertion. Either assert with a whole-pipeline check (`oracle.Check(source, filename)` runs lexer, parser, validator and linter) over a document complete enough to be one, or word the message for the layer the helper actually runs.
- Apply when: writing a receipt that a viewer save produces valid emod, or splitting a parse-and-check test helper into two.

## A second construct gaining the same field extends the existing fixture, with independent twins
- Type: pattern
- Learning: when `reads` had to answer for triggers as well as automations, the fixture kit grew sideways rather than sprouting a second model: `TriggerReadsLibraryLending` (`internal/test/fixtures.go`) declares both constructs in both slice homes and ships *two* transcriptions (`…TriggerViewNames`, `…AutomationViewNames`), two getters (`DeclaredTriggerReads`, `DeclaredAutomationReads`) and two twins (`WithoutTriggerReads`, `WithoutAutomationReads`) over the one model. The twins must be independent — each clears only its own construct — and that independence is itself asserted: the formatter round-trip runs both twins over the fixture showing one leaves the other's reads whole, and every differential states each twin's emptiness *and* the reading model's transcribed list before comparing, so a strip reaching both constructs, or neither, cannot pass. A twin that cleared every `reads` would make the picture differentials unable to say which construct's arrow appeared.
- Apply when: extending an existing optional field to a second construct, or adding a twin to a fixture that already has one.

## `ExportSVG` and `ExportASCII` ignore the `Style` they are handed
- Type: constraint
- Learning: only `ExportMermaid` (`internal/diagram/mermaid.go:18`) branches on the style; `ExportSVG` (`svg.go:12`) and `ExportASCII` (`ascii.go:21`) declare it `_ Style` and always draw the standard layout — SVG writes its four lanes unconditionally (`Wireframes`, `Commands / Views`, `Events`, `External Systems`). So a DCB- or projected-only obligation can be pinned only in Mermaid, and an SVG or ASCII subtest parameterised over `diagram.StyleDCB`/`StyleProjected` asserts nothing its `StyleAuto` case did not, so it cannot fail on a style regression.
- Apply when: writing a style-dependent acceptance criterion or test in `internal/diagram`, or asking why a DCB/projected layout change is invisible in the SVG.

## Assert diagram box placement relationally, by label
- Type: convention
- Learning: `internal/diagram/contract_test.go` reads a picture back as `[]diagramBox{label, appearance, rect}` for the SVG exporter (`svgBoxes`; the text exporters leave the table's `boxes` field nil and the placement test skips them) and states placement as relations over those rects, never as coordinates: `labelsWithin(boxes, container)` — a lane is itself a box, `boxLabelled(t, boxes, "Commands / Views").rect` — `labelsBelow(boxes, lowestEdge(rectsLabelled(t, boxes, names)))`, `boxesDrawnOver(rects, names)` for pairwise overlap, and `gearedBoxes(boxes)` to select the automations and translation reactors by their gear marking. Each assertion is `require.Equal` against a transcribed label list, so a box that moved *out* of the lane fails as loudly as one that never arrived, and the failure names the two boxes that collided. A y coordinate or a lane index restated in a test moves with every layout constant.
- Apply when: asserting where a box is drawn in SVG output, or pinning that a construct changed lanes.

## `computeLayout`'s `minW` must cover every child it placed, not the column band
- Type: constraint
- Learning: `layoutSlice` (`internal/viewer/static/layout.js`) stacks a slice through two helpers — `placeColumn(items)` centres one box of `sBoxWidth` per row, `placeRow(items)` spreads several across `sSliceWidth - 20`, which is *wider* than that band — and the stack is now five calls in draw order (triggers, processors, commands, events, views), so a row reorder is a reorder of those five lines. `minW`/`minH` are the slice's size at rest and `interaction.js:154` resizes the box live from `minW` during a drag, so a two-box row silently drew 10px outside the slice with nothing dragged. `minW` therefore starts at `sSliceWidth` and takes `max(p.x + p.w + L.slicePad - xPos)` over every placed child; a new `placeRow` call, or a row that can hold more items, must stay inside that maximum.
- Apply when: adding or widening a row in the viewer's slice stack, or touching `minW`/`minH` in `layout.js`.

## A reorder receipt asserts the sequence, not the gaps between it
- Type: recurring-finding
- Learning: a leaf named for an order that only compares consecutive deltas passes under the exact reversal the task was about — `stepsDown(...)` over `['trg1','cmd1','evt1','view1']` in `internal/viewer/tests/slice-stack.test.js` yields one equal step per band whichever direction the stack runs, so "stacks the trigger, command, event and view evenly" verifies the empty-row early return and nothing about order (raised as an advisory on US-006 Task 3). The order claim needs the positions themselves: chained `expect(a.y).toBeLessThan(b.y)`, as the sibling leaf does, or the ids sorted by y compared with `toEqual` against the expected sequence. Keep the even-step comparison for what it does prove — that an absent row costs no band.
- Apply when: writing the receipt for a layout reorder, or reviewing a test that asserts spacing, deltas or uniformity where its name claims order.

## Strengthening a test to a whole-sequence `require.Equal` means deleting the subtest it subsumes
- Type: recurring-finding
- Learning: "trigger renders as ui timeframe however its name reads" (`internal/diagram/mermaid_test.go`, `Contains`/`NotContains`, `StyleAuto` only) outlived the "every style" subtest that began asserting `require.Equal(t, timeframeSlotAssignments, nonEventTimeframes(t, output))` across all three styles, which pins every claim the older leaf makes and more. Three independent reviewers raised it, an implementer reported it fixed, and the deletion did not land — a self-reported fix is exactly what an evidence gate cannot check, which is why a carried finding needs a disposition naming the concrete change. When a task adds a structural assertion over the complete ordered output, the narrower `Contains`-based leaf is not extra safety: it is a parallel change-detector that fails twice for one regression and drifts on the next rename. Fold its one unique input flavour into the new fixture (an extra trigger name in `timeframeSlotModel`, here) and delete the subtest.
- Apply when: adding a table or whole-output `require.Equal` subtest over a surface an existing subtest already checks with `Contains`, or closing a review finding that calls a test redundant.

## The element palette is written down four times and pinned by three Go tests
- Type: constraint
- Learning: six element types — trigger, command, event, view, automation, translation — each own one fill and one stroke, stated in four places: the colour consts in `internal/diagram/layout.go`, `nodePalette` in `internal/viewer/static/config.js`, the per-class `:hover` and `.hl.<type>-block rect` rules in `internal/viewer/static/viewer.html`, and the table in `docs/dsl-reference.md` section 13. Three tests in `internal/diagram/contract_test.go` hold them together: `TestExporterPalette` over the exports themselves, `TestExporterPalettePinsViewer` against `viewerNodePalette` (which reads `../viewer/static/config.js`), and `TestExporterPaletteMatchesReference` against `dslReferencePalette` (which reads `../../docs/dsl-reference.md`) — so retuning a colour on one surface alone fails `task test:unit`, and an edit to the viewer's JS breaks a *Go* test although `task test:viewer` is a separate target. `viewer.html` is not covered there: its selected-state rules resolve to one shared `palette.highlightFill` rather than a per-type shade, and are pinned only by the JS leaves that read those rules out of the stylesheet, so repainting a type in `nodePalette` without moving its hover and selection rules leaves a stale hue that only `task test:viewer` catches. Hue-family distinctness across the palette is owned on the Go side, through `colorFamily` in `internal/diagram/contract_test.go`.
- Apply when: retuning any diagram colour, adding an element type, or wondering why a colour edit fails a test in another package.

## `docs/dsl-reference.md` section 13 is machine-read, so its table's spelling is load-bearing
- Type: constraint
- Learning: the reference is otherwise the one surface no test reaches; the palette table is the exception. `dslReferencePalette` (`internal/diagram/contract_test.go:1349`) reads `../../docs/dsl-reference.md`, locates the section by its `Diagram Palette` heading — failing with "docs/dsl-reference.md must contain a 'Diagram Palette' section" when it cannot — and parses the rows beneath it. The table is four columns, `| Element | Fill | Stroke | Notes |`, its values bare `#rrggbb` with no backticks, and each element spelled as the viewer's `nodePalette` key. Renaming the section, relabelling a row ("read model" for "view") or deleting one breaks the parse. The section is *appended* as 13 rather than inserted, which is how a numbered section is added without renumbering headings or invalidating the number-prefixed in-document links.
- Apply when: editing, reformatting or reordering `docs/dsl-reference.md`, or adding a second machine-read table to a doc.

## A cross-language expectation reader must refuse a partial table, never return it short
- Type: convention
- Learning: when the expected value has to come from a file written in another language (taking it from the exporters' own constants would compare them against themselves), the reader must fail on anything it cannot parse whole, because a per-key comparison against a map that came back short simply agrees over the keys it left out. `viewerNodePalette` (`internal/diagram/contract_test.go:1305`) is the shape: it requires the file to contain `nodePalette`, requires that block to terminate, then `require.Len(t, matches, 6, "nodePalette must list exactly six element types, got %d", len(matches))` — a length check that refuses a table one row short rather than returning it. Each refusal names the file and what it expected, so the failure points at the source rather than at the comparison downstream. The relative paths (`../viewer/static/config.js`, `../../docs/dsl-reference.md`) resolve because `go test` runs in the package directory.
- Apply when: pinning a Go value against a config, table or doc written in another language, or adding such a reader to `internal/diagram/contract_test.go`.

## One fill and stroke constant per element type — never named after the shape, never aliased
- Type: convention
- Learning: naming a colour constant after the shape two element types share paints them alike and leaves neither able to be repainted apart. Each type names its own in `internal/diagram/layout.go` — `fillAutomation`/`strokeAutomation` beside `fillTranslation`/`strokeTranslation` — and the SVG places them through `reactorBoxes`, whose `reactorBox` carries `isAutomation` so the renderer selects the pair for the type it is drawing. `fillTranslation` repeats `fillExternal`'s value (`#f5f5f5`) rather than aliasing it: a `simplify`-style pass folding two equal hex constants into one recreates the defect. The external system a translation names is not an element type and holds no palette entry of its own: it is told from the translation reactor sharing its grey by its dashed outline alone, which a leaf states as a two-key map rather than a lone `Contains(output, "dash")`.
- Apply when: adding a colour constant to `internal/diagram/layout.go`, or de-duplicating two constants that happen to hold the same value.

## A trigger's header bar is a second rect, and the two renderers order it oppositely
- Type: constraint
- Learning: a trigger is drawn as a screen — a small header bar inside the top edge — in both the SVG exporter (`svgTriggerRect`, `internal/diagram/svg.go:275`) and the viewer (`internal/viewer/static/renderer.js:308`). The bar is a `<rect>` in both, and each renderer orders it against the main box for its own reason, so the two orders are deliberately opposite and neither may be "tidied" to match the other. `svgTriggerRect` writes the header *first* and the box second, because the text label that follows attaches to the rect immediately before it — emit the header last and the label binds to the framing instead of the box. The viewer appends the main rect *first* and the header second, because `drawnBoxes` (`internal/viewer/tests/renderer.test.js:241`) reads a group's first rect as the block, which the leaf at `:362` pins by name.
- Apply when: adding a framing, badge or second shape to a diagram box in `internal/diagram/svg.go` or `internal/viewer/static/renderer.js`.

## `svgPicture` sees labelled boxes and arrows only, so it is not the receipt for a new mark
- Type: recurring-finding
- Learning: `svgPicture` (`internal/diagram/svg_test.go:531`) is documented as returning "everything the diagram draws" and backs the "prose must not add, move or repaint a shape" receipt at `:301`, but it is `svgBoxes` plus `svgArrows`, and it pairs each box with the text on it. An unlabelled mark — the trigger's header rect is the one that exists — falls outside it, so that comparison stays green if such a mark moved, was repainted or disappeared. `svgShapes` (`:354`) walks the boxes in document order and is the closer starting point when a receipt has to cover a mark rather than a labelled box. The viewer has the same trap: `drawnBoxes` (`internal/viewer/tests/renderer.test.js:241`) reads a group's first rect only, by design, so it reports the block and never the framing.
- Apply when: leaning on a "nothing else moves" receipt in `internal/diagram/svg_test.go`, or teaching a picture exporter to draw a shape that is not a rect.

## A viewer leaf must be able to fail only for the paint its name blames
- Type: recurring-finding
- Learning: a leaf asserting over colours its own change does not own fails for the wrong reason — "no two types select alike" pinning the six `.hl.<type>-block rect` rules from inside a task that only framed the trigger, or "gives the trigger the colour of the slice it sits on" comparing the trigger's fill against the *slice background's*, so recolouring the slice fails a leaf named for the trigger. Two shapes fix this. A count-based invariant splits in two, each with one reason to fail: "repaints a selected block" beside "leaves no two node types selecting alike" — a count says neither on its own. And a leaf reads the rule it blames straight out of the stylesheet and compares that one value, the way `internal/viewer/tests/renderer.test.js:551` reads `.hl.<type>-block rect` and requires `palette.highlightFill`, so the failure names the rule that drifted rather than only that two colours differ. Hue-family distinctness across the palette has its owner in Go (`colorFamily`, `internal/diagram/contract_test.go`); a per-type viewer leaf restating it adds no coverage.
- Apply when: adding a leaf to `internal/viewer/tests/renderer.test.js`, or asserting a colour relation between two elements.

## The completer reads raw lines, not the AST, so a new block owes two arms and a value-slot decision
- Type: constraint
- Learning: `GetCompletions` never asks the parser where the cursor is. `blockScanner` (`internal/lsp/completer.go:59`) walks the lines up to the cursor keeping a stack of `blockContext`, over `codeOutsideStringsAndComments(line)` so a `#`, `//` or brace inside a quoted description opens and closes nothing. A block needs *both* a `findBlockKeyword` arm (`:124`, spelling → `blockContext`) and a `keywordsFor` arm (`:217`, `blockContext` → labels); one without the other silently falls through to the parent's list, which is exactly how an automation body offered `model, actor, context`. `keywordAwaitingBrace` holds a braceless keyword only until the next line carrying code, so `command Ship` inside an automation stays a reference rather than opening a command block for the rest of the body. Value completions come from `valueSlots` (`:170`), an entry-keyword → `{nameKind, CompletionItemKind}` map holding `on` and `reads` only; it is skipped inside `ctxFields` because keywords stay legal as field names, types and modifiers (`id reads required` names no view), and its item kinds deliberately match the types `GetSemanticTokens` paints the same names with (event → `EventCompletion`, view → `ClassCompletion`). `trigger`, `view`, `translation`, `flow` and `spec` bodies still have no arm and still answer the top-level list.
- Apply when: teaching `internal/lsp/completer.go` a new block, or a new entry whose value names a declared construct.

## An `assert…` helper that returns the value it pinned whole makes every follow-up check dead
- Type: recurring-finding
- Learning: `assertHover` (`internal/lsp/hover_test.go:60`) ends `require.Equal(t, expectedContent, hover.Contents.Value)` and then `return hover.Contents.Value`, so the caller's `require.Contains`/`require.Regexp`/`require.NotContains` on the returned `content` (`:175-178`, `:200-202`, `:214`) inspect a string byte-identical to the literal the caller just passed in — they can fail only if the test's own literal is self-contradictory, never for a production reason. Two independent reviewers raised it on one task. The trap is that both halves come from advice in this file: the `\b`-bounded regexp for a short keyword like `on`, and the whole-value `require.Equal`. They do not compose — pick one per leaf. If the leaf pins the exact wording, the regexps and `NotContains` add nothing and should not be written; if the wording should stay free to change, the helper must assert only the shape (kind, non-nil, range) and let the leaf assert the words. The same applies to acceptance criteria: a criterion that names both an exact expected string and substrings it must contain is asking for a dead assertion.
- Apply when: writing a test helper that both asserts and returns a value, or writing an acceptance criterion that names both an exact expected string and fragments of it.

## A `_test.go` file always carries the `Test…` umbrella for the name it wears
- Type: convention
- Learning: every `_test.go` under `internal/` either pairs with a same-named source file or, where it does not (`internal/diagram/contract_test.go`, `internal/diagram/style_test.go`, `internal/parser/integration_test.go`), still holds the `Test<Thing>` umbrella for the thing its name states — `style_test.go` names the production type `Style` (declared in `layout.go`) and holds `TestStyle`. `internal/lsp/cursor_test.go` is the sole file in the repo with no `Test` function at all, and it takes the name of `cursor`, a production type declared in `internal/lsp/position.go`, while holding only the `posIn` document-position helper — so it reads as that type's unit test and a reader looking for one finds nothing. A helper shared by several test files in a package belongs in a file named for the helper's role, or in the umbrella that already owns it.
- Apply when: extracting a helper shared across several `_test.go` files in one package, or naming a new test file.

## A tested, defensible improvement found on the way is still a separate commit
- Type: convention
- Learning: two of US-009's five tasks drew a scope advisory for a change that was correct, tested and outside the task's stated boundary — the completer task, whose boundary said "only which keyword list is chosen changes", also taught the scanner string-literal and `#`-comment awareness; the `reads` task, whose affected set was `definition*`/`references*`, also consolidated `posIn` out of `hover_test.go` and `semantictokens_test.go` into a new file. The `pendingKeyword` latch fix in the same commit drew no advisory, and the difference is the usable filter: **a change is in scope when the task's own acceptance criteria cannot pass without it** (an automation body could not keep its list past a `command X` line), and out of scope when it merely fixes something noticed nearby, however defensible. A reviewer of the finished commit reads only the diff against the stated boundary, so the second kind lands as its own commit — before the feature when it is preparatory, after when it is cleanup.
- Apply when: an implementation task tempts you into a latent-bug fix, a helper consolidation or a rename outside its stated boundary or affected-file list.

## A lint warning fails `emod validate`, so a new rule sweeps every checked-in model before it lands
- Type: constraint
- Learning: `RunValidate` (`internal/cli/validate.go:39`) is `oracle.Check` — lexer, parser, validator *and* `linter.Lint` — and returns a `*LintError` for *any* diagnostic, severity ignored; `emod lint` behaves the same (`formatText` exits 1 whenever the list is non-empty, `formatJSON` exits 1 for warnings and 2 once an error is present). A warning-level rule is therefore not free: it turns every exit-0 assertion red for every model exhibiting the shape, which is why US-008 spent two of its three tasks moving models before the rule existed — Task 1 the three shared fixtures in `internal/test/fixtures.go` that hold `oracle.Check` clean-input leaves, Task 2 the checked-in `.emod` files (`examples/all_patterns.emod`, `internal/parser/testdata/all_patterns.emod`, `internal/parser/testdata/multi_context.emod`), each naming a view its own model already declares rather than inventing one. The models the repo ships as valid are now enumerated in one leaf, "returns no error for each model the repository ships as valid" (`internal/cli/validate_test.go`) — five paths, `examples/error_diagnostics_test.emod` deliberately not among them since it exists to produce diagnostics. Fixtures that must keep the flagged shape get no exemption: the `AutomationReads`/`TriggerReads`/`AutomationSchedule` kits moved out of oracle's "clean input" group into one named for what they now warn about, asserting the exact lines.
- Apply when: adding a rule to `internal/linter`, or adding an `.emod` file under `examples/` or `internal/parser/testdata/`.

## A lint fixture trips exactly one rule, so it is never the minimal model
- Type: convention
- Learning: each `const …Emod` in `internal/cli/lint_test.go` carries a comment naming precisely which rules it fires (`singleTagDCBEmod` "the only rule that produces info diagnostics", `automationWithoutViewEmod` "which automation/missing-todo-list reports and no other rule does") and its leaves assert `require.Len(t, entries, 1)`, so a fixture for a new rule has to keep the other fourteen quiet — `automationWithoutViewEmod` gives both its slices a full `flow` and its events real fields for that reason, since a command or event no flow names is `orphan-command`/`orphan-event`, and `left-chair`, `god-view`, `view-naming` and the `dcb/*` family are the other tripwires. Write the smallest model that shows the new shape and the count assertion fails on unrelated rules, which is exactly the point where a leaf gets weakened to `require.Contains` and stops proving the rule reports once.
- Apply when: writing the model fixture for a new rule in `internal/cli/lint_test.go` or `internal/linter/linter_test.go`.

## A rule whose message branches on model state is pinned by whole formatted lines
- Type: convention
- Learning: `automation/missing-todo-list` has two texts, chosen by whether the automation states `every`, and they share the prefix `automation %q reads no view, so ` and the suffix `; project a view of pending work and read it` — so `require.Contains` on either half passes against the wrong variant, and one on the rule name says nothing about which text was chosen. This is neither the shadowing case (a needle inside a needle asserted a line earlier) nor the short-keyword case (a needle inside unrelated words); it is two productions of one rule that only a whole-line comparison tells apart. Every leaf compares complete formatted diagnostics: `require.Equal` over `[]*diagnostic.Entry` literals (`internal/linter/linter_test.go`), over `reportedLines(diagnostics)` — one `d.String()` per entry, the helper `internal/validator/validator_test.go` already had and `internal/oracle/oracle_test.go` now carries too — and `require.Equal(t, path+":37: [rule] …", err.Error())` at the CLI layer. The list form pins order and count as well, so one leaf covers both slice homes and both texts.
- Apply when: asserting on a diagnostic whose wording varies with the model, or choosing between `Contains` and a whole-line `Equal` in a diagnostics test.

## A "no expected constant moves" criterion is unsatisfiable when the task edits a shared fixture
- Type: constraint
- Learning: US-008 Task 1 shipped with "`git diff` touches no golden, no `*FormattedEmod` constant and no transcribed name list", which cost a mid-run amendment (commit `e6970e1`) because the canonical constants *are* transcriptions of the fixtures: `keywordFieldFormattedEmod` (`internal/cli/fmt_test.go`) restates `test.KeywordFieldSearchCatalog` line for line, and the round-trip table's `activationEvents`/`triggerReads`/`automationReads` rows (`internal/formatter/formatter_test.go`) transcribe the names each fixture declares. Adding one `reads` line to a fixture necessarily moves both. Word the criterion as the amendment does — "the only expected values that move are those that restate a changed fixture's own text", naming each — so the guard still catches a golden in another package moving while staying satisfiable.
- Apply when: writing an acceptance criterion for a task that edits `internal/test/fixtures.go` or an `.emod` file a golden or transcribed list mirrors.

## A suite that pins another tool's output owes a mutated-input negative control
- Type: convention
- Learning: three tasks in one story each closed with a case that breaks a *copy* of the input and requires the run to fail, naming what it failed on — `queries_test.go` renames `trigger_definition` to `trigger_declaration` in a copy of `folds.scm` and requires the error to name both the file and the node type; `scope-assertions.test.js` mutates in both directions (rename `storage.type.emod` in a copy of the grammar, rename an expected scope in a copy of an assertion file) and additionally extends the flat keyword alternation with `on`/`every` to require the field-name assertions to fail on the *prohibited* scope. Without this, a query that compiles but captures nothing, or a grammar loaded from the wrong path, reports green and the suite proves nothing — which is the exact failure the suites were written to end. The mismatch helper asserts the position, the required scope and the scope actually produced, not just a non-zero exit.
- Apply when: writing or reviewing a test whose assertions come from an external tool's output (tree-sitter CLI, `vscode-tmgrammar-test`, any spawned formatter or linter).

## A test that shells out to a CLI runs with `-count=1`
- Type: constraint
- Learning: `task test:grammar` runs `go test -count=1 -tags grammar ./test/queries/...` because the inputs that decide the result — `grammar.js` and the `queries/*.scm` files — reach the test through the `tree-sitter` CLI, where the Go build cache cannot see them. Without `-count=1` a query file can be edited and the suite still reports a cached pass. The same holds for any test in this repo that reaches its subject through a spawned process rather than through Go imports.
- Apply when: adding a Taskfile target that runs Go tests which shell out to an external tool, or debugging a suite that stays green after its non-Go input changed.

## Untimed `exec.Command` in a test is the repo convention, and `go test`'s own timeout already bounds it
- Type: recurring-finding
- Learning: one review produced three findings (two `high`, one `medium`) against `editors/tree-sitter-emod/test/queries/treesitter_test.go` — no `context` on `tree-sitter query`, none on `tree-sitter generate`, unbounded `bytes.Buffer` capture — and execution disproved all three. The named triggers do not stall: every malformed-query and grammar-error shape returns in 20–215 ms because the CLI compiles the query before matching; the suite's own "node type the grammar does not define is rejected" leaf already proves the un-timed path returns an error. "Hang indefinitely" is unreachable regardless: `go test` injects `-test.timeout=10m0s` by default, nothing in `Taskfile.yml` or `.github/workflows` sets `-timeout 0`, and a manufactured stall produced a bounded `panic: test timed out` with a goroutine dump naming the exact line. `cmd.Stdin` left nil gets the child `os.DevNull`, closing the only genuine unbounded-wait vector. Buffer size is a build-time property of committed files (largest real capture 3.4 KB; the malformed path emits *zero* stdout bytes). Every other `exec.Command` in the repo is likewise untimed (`internal/cue/embed_test.go`, `internal/export/export_test.go`, `internal/cli/diagram.go`). The one real residual is a process leak on timeout — and `exec.CommandContext` would not fix it, since it kills the direct child, not the process group.
- Apply when: a reviewer raises a missing timeout, context or output-size bound on an `exec.Command` in this repo, or you are tempted to add `exec.CommandContext` to test-only tooling code.

## The viewer vitest pool is capped at two threads on purpose
- Type: constraint
- Learning: `internal/viewer/vitest.config.js` pins `pool: 'threads'` with `maxThreads: 2`. vitest otherwise runs one worker per core and gives each its own jsdom, so the 254 viewer tests reserve roughly a gigabyte on an eight-core machine — the entire memory cost of the repo's test suites, since the Go tests and the tree-sitter corpus together stay under a hundred megabytes. Measured: 1155 MB over 3 s becomes 367 MB over 4 s at two workers, and threads beat the default fork pool (386 MB against 514 MB at the same worker count). This matters because unattended runs execute the suite repeatedly and from several agents at once against one checkout. Do not restore the default, and give any new vitest project the same cap.
- Apply when: editing a `vitest.config.js`, adding a second JS test project, or diagnosing a machine crowded by parallel implementation worktrees.

## An ```emod fence is a promise that the block validates
- Type: convention
- Learning: `internal/oracle/oracle_test.go` "documented models" now extracts every fenced block from `README.md` and `docs/dsl-reference.md` and requires `oracle.Check` to report nothing. `emodBlocksIn` selects only lines that trim to exactly ` ```emod `, the origin passed to `Check` is `<document>:<line>` so a red run names one block rather than one document, and each document must yield at least one block so a broken extraction fails instead of passing over an empty list. Seven blocks are covered. Because `oracle.Check` is lexer + parser + validator + linter, a fenced block owes a whole model: every command referenced defined, every event produced consumed, views named `…View`, no orphan. The two blocks that are illustrations rather than models — the reference's identifiers pair, and the README's DCB sketch writing literal `...` placeholders — deliberately carry a plain ` ``` ` fence, and that is the only way to keep a fragment out of the harness.
- Apply when: adding or editing a fenced emod snippet in `README.md` or `docs/dsl-reference.md`.

## `examples/` is enumerated by its guard, and `_test.emod` means authored to fail
- Type: convention
- Recorded: 2026-11-07
- Observed: mcp-grammar
- Learning: `internal/cli/validate_test.go` stopped naming example paths by hand. `examplePaths` reads `../../examples`, splits on the `_test.emod` suffix, requires both sides non-empty, and runs each file in a subtest named after it: every file without the suffix must return no error from `cli.RunValidate`, and every file with it must return one *and* have its expected diagnostics listed in the `demonstrated` map keyed by base name, or the leaf fails with "list the diagnostics %s is authored to demonstrate". The sibling leaf, previously "returns no error for each model the repository ships as valid" and naming two examples inline, now covers `internal/parser/testdata/*.emod` only. A deliberately broken example is guarded by asserting the diagnostics it demonstrates rather than by a skip entry that silently starts passing. A new example without the suffix has one list to edit: `examples/example.go` embeds each one and `examples.All()` gives it a description, because the MCP server serves it as `emod://examples/<name>`; the guard in `examples/example_test.go` fails until the file has an entry there, and `internal/mcp/server_test.go` and the README and MCP docs page name the three that exist.
- Apply when: adding, repairing or deleting a file under `examples/`.

## The live proposals under `docs/proposals/ai/` are now the emod surface no test reaches
- Type: constraint
- Learning: with `README.md` and `docs/dsl-reference.md` covered by oracle's "documented models" leaf, the earlier learning that the reference is the one keyword surface no test reaches transfers to `docs/proposals/ai/`: seven of those files fence emod snippets and none is extracted or validated by anything. US-011's sweep had to rewrite six of them, and one hit (`08-docs-generation.md`) was in prose — "*automation* pattern: trigger event → command" — not inside a fence, so a fence-only search misses part of the surface. The historical documents in the same tree must *not* be swept: `docs/proposals/completed/`, `docs/proposals/triggers-and-automations-proposal.md`'s Before/removal-table sections, `user-stories/`, `tasks/completed/` and `tasks/learnings.md` record the world before a change and legitimately keep the retired spelling.
- Apply when: adding, renaming or retiring an emod keyword, or writing the sweep task for a story that changes a DSL spelling.

## `docs/dsl-reference.md` sub-heading anchors are cited more often than the numbered ones
- Type: constraint
- Learning: beside the number-prefixed `## <n>.` slugs the learnings already record, fourteen in-document links cite `###` sub-heading slugs — `#automation-pattern` ×6, `#command-pattern` ×3, `#translation-pattern` ×3, `#spec` ×3, `#view-pattern`, `#invariant` — against twenty `###` headings. Renaming `### Automation Pattern` to `### Trigger Pattern` while rewriting its body therefore breaks six links silently, and nothing in `Taskfile.yml` or `.github/workflows/ci.yml` checks markdown links. A task that rewrites the *body* of a pattern section must state that the heading text is held fixed, and the closing reconciliation lists both families — `^## [0-9]+\.` against `\(#[0-9]+-`, and `^### ` against `\(#[a-z]`.
- Apply when: editing, renaming or reordering any heading in `docs/dsl-reference.md`, especially a `### <Name> Pattern` one.

## A retirement sweep's "hits only in these files" criterion must whitelist the rejection tests
- Type: recurring-finding
- Learning: US-011 Task 5 could not close by the letter. Its criterion listed the prose files a retired spelling may still appear in and added "any hit in a `.go`, `.js` or grammar-corpus file means US-004 is incomplete" — but the retirement's own negative tests must spell the retired form verbatim: `internal/parser/parser_test.go` (six inline sources across the kinded-trigger rejection subtests), `internal/cli/validate_test.go:100` "returns error naming retired trigger kind replacement", and `editors/tree-sitter-emod/test/corpus/slice.txt` "Slice with trigger kind rejected". Satisfying the criterion literally would delete the guards a sibling criterion requires to hold. The same criterion's list of files *to change* was also short — it named five live proposals and the sweep found a sixth — because both halves were derived from one grep at decomposition time. Write the criterion against the behaviour ("no document presents the spelling as syntax to write today"), whitelist the negative tests, the grammar corpus error cases and the in-flight breakdown, and treat any enumerated file list as illustrative rather than exhaustive.
- Apply when: writing or closing a task whose acceptance criterion is a repository-wide search for a removed keyword, wire key or spelling.

## A guard that slices renderer.js source text by two `indexOf` markers inverts on a refactor
- Type: recurring-finding
- Learning: "uses no node fill or stroke literals outside the palette table in renderer.js" (`internal/viewer/tests/renderer.test.js:975`) scopes itself with `rendererSource.substring(rendererSource.indexOf('nodes.forEach'), rendererSource.indexOf('store.arrowData'))`. Extracting `buildBlock` and `appendEdge` above the node loop moved `store.arrowData` to offset 16438 and `nodes.forEach` to 17431, so start > end, `substring` silently swaps its bounds, and the 993-character window it now scans holds zero hex literals — injecting `svgRect(pos.x, pos.y, pos.w, pos.h, "#ff00ff", stroke, …)` into `buildBlock` still passes. Two independent reviewers raised it on one task. A marker-delimited source window is not self-checking: it must `expect` both markers found and start < end, and require a non-zero count of inspected literals, or the guard reports green on an empty region forever. Prefer the behavioural form the sibling leaf already uses — render `allElementTypes()` and compare `drawnBoxes(svg)` fills against `nodePalette` — because it survives any reordering. The same vacuity has a second shape in this suite: `expect(el.getAttribute('pointer-events')).toBeNull()` on the ctx-header rect, agg row rect and agg label pins the *absence* of an attribute no production path ever sets, so that half of "lets the pointer through the prose…" passes with the whole description feature deleted.
- Apply when: writing or reviewing a leaf in `internal/viewer/tests/` that reads a `static/*.js` file with `readFileSync`, or asserting that an attribute is absent.

## Text measurement is `layout.js`'s, and its font size and padding must not be restated
- Type: constraint
- Learning: `labelWidth` (`internal/viewer/static/layout.js:16`) is the viewer's only text measurer: it measures through a hidden `<text>` pinned at `font-size` 13 and returns the glyph width **plus a 16px pad**, both numbers private to the module. `renderer.js:11-12` re-declares them as `labelWidthFontSize`/`labelWidthPadding` so `labelAdvance` can rescale a width to another font size and `drawnWidth` can subtract the pad back off before truncating a header description — so measurement knowledge now lives in two modules and retuning layout's pad silently misplaces and mis-truncates every context and aggregate description, with layout's own tests green. When a second module needs a width, export the primitive from `layout.js` (an unpadded `textWidth(label, fontSize)` beside the padded `labelWidth`) rather than un-doing the padded one from outside.
- Apply when: fitting, truncating or positioning text in `internal/viewer/static/renderer.js` or `ui.js`, or changing `labelWidth`'s padding or measurement font size.

## The viewer has two tooltip mechanisms, and a marker glyph is its own hover target
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 3 — us-004-selection-highlight
- Learning: hover is served by an HTML overlay, not by SVG `<title>` — `ui.js` binds `pointerover`/`pointermove` and resolves `closest(HOVER_TARGETS)` where `HOVER_TARGETS = "[data-marker], .diagram-node"`, then routes through `tooltipHtmlFor`. Three consequences an SVG-shaped mental model gets wrong. (1) A marker is matched *before* the block it sits in and a slice-header marker has no `.diagram-node` ancestor at all, so every marker must carry its own `data-node-id` as well as `data-marker` (`appendMarkings` in `renderer.js`) or it hovers dead. (2) A native `<title>` on anything that is also a hover target opens *beside* the HTML tooltip; the automation cadence `<title>` inserted as the group's first child (`appendBlockLabels`) is the only one in the file and the prose marks deliberately carry none. (3) `hoveredNode` returns null for the node whose field editor is open (`fieldEditorNode`), so a tooltip leaf that opens the field editor of the node it then hovers asserts on an empty string; a node that a click selected still shows its tooltip. This narrows the earlier "the viewer shows a node twice" entry: a node value now has four readers — the drawn labels, the marker glyph, the HTML tooltip and the detail-panel row. The kinds of prose a mark can stand for are `PROSE_KINDS` in `static/config.js`, read by the renderer that writes the `data-marker` and by the tooltip that resolves it back.
- Apply when: surfacing a node value on hover, adding a glyph or badge to the canvas, or writing a leaf in `internal/frontend/tests/tooltip.test.js`.
## A row-placed block is a fraction of a stacked one, and no renderer fixture shows it
- Type: recurring-finding
- Learning: `placeRow` (`internal/viewer/static/layout.js:96-109`) splits the slice between the events, or the processors, it holds — `itemWidth = (sSliceWidth - 20 - (count-1) * L.sideGap) / count` — so a slice at its 220px minimum gives 94px at two items and 58.67px at three, against the 180px every `placeColumn` block gets. Anything drawn in a block's corner has to be measured against that width: an inset counted back from the right edge as a fixed distance crosses the block's midline and lands over its label. Every fixture in `internal/viewer/tests/renderer.test.js` puts at most one row-placed item per slice, so `placeRow` falls through to its `count > 1 ? … : sBoxWidth` else-branch and the suite only ever draws 180px boxes — a leaf meaning to exercise a narrow block needs three events (or three processors) in one slice, and can pin the width against a stacked sibling in the same render rather than against a constant. A block that narrow also cannot clear a centred label horizontally, the label spanning nearly the whole box, so what holds there is that the mark's ink and the label's ink do not overlap, not that the mark sits clear to the right of it.
- Apply when: drawing, insetting or moving anything inside a block in `internal/viewer/static/renderer.js`, or writing a leaf about where it sits.

## A comment rides a diagram node without its position, and only where a node exists
- Type: constraint
- Learning: `jsonDiagramNode.Comments` carries `convertComments(x.Comments)` for the actor, context, aggregate, both slice branches and every construct a slice declares — but the importer's `convertComments` (`internal/importer/importer.go:415`) copies `Text` only and drops the position on purpose: those positions point into the file the diagram was exported from, and a viewer save rewrites it line by line, so carrying them back anchors comments to stale lines. The second half is which constructs *have* no node: the model itself, an invariant, a spec, a flow and a `decides_on` clause, whose comments and descriptions cannot survive a viewer save at all — `ImportDiagram`'s doc comment names that set rather than claiming diagram JSON carries no comments. A round-trip receipt therefore needs a baseline stripped to exactly that set, and every leaf using it must first require the baseline still holds a construct comment, so an over-stripping helper cannot make the comparison vacuous.
- Apply when: carrying a new per-construct value through `internal/export/diagram.go` and `internal/importer/importer.go`, or writing the viewer-save round-trip receipt for one.

## `internal/viewer/static` is governed by the shared JavaScript naming guidelines
- Type: convention
- Learning: the JS under `internal/viewer/static` is reviewed against `~/.config/ai/guidelines/javascript/naming-patterns.md`, which is not auto-loaded with `CLAUDE.md` (only `comments.md` is referenced there) — so its rules get broken by default and then reported. The one that bites is factories: a function returning an object, an element or a markup string carries a `build*`/`create*` prefix (`buildTree`, `buildSVG`, `buildDescriptionHtml`, `buildFieldsHtml`, `buildTooltipHtml`), so a new HTML-returning helper named `somethingHtml()` draws a finding; verb-noun (`applyViewport`, `commitDrag`) is for operations, and private helpers take no `_` prefix. Read the file before adding functions to `ui.js`, `renderer.js`, `layout.js` or `interaction.js`.
- Apply when: adding or renaming a function in `internal/viewer/static/*.js`.

## A container's id is carried by more elements than any class list matches
- Type: recurring-finding
- Learning: a context's chrome is two `rect.ctx-header`s (rounded and square, `renderer.js:255,257`) plus `text.ctx-label`; an aggregate's is `rect.agg-row` (`renderer.js:283`), `rect.agg-area` (`renderer.js:301`) and `text.agg-label` — and every one of them carries `data-ctx-id`/`data-agg-id`, as does any mark `appendHeaderLabels` paints on the band, which takes `style.ownerAttr` and deliberately wears none of the band's classes because those drive highlight-on-click and the pan suppression `closest('.arrow-hit, .ctx-label, .agg-label')` in `interaction.js:533,790`. `closest("[data-agg-id]")` is therefore a strict superset of the `.agg-area, .agg-label` pair a class-matching handler reaches: rewriting the contextmenu delegation to the attribute form widened the right-click target to `rect.agg-row`, which had fallen through to the browser's native menu, and a reviewer raised the widening as unrequested behaviour on a task whose file list did not name it. Enumerate the id-carrying elements before trading a class chain for an attribute lookup, and state in the commit which targets the trade adds.
- Apply when: editing an event-delegation branch in `internal/viewer/static/ui.js` or `interaction.js`, or adding a new element to a context or aggregate header.

## A container has no detail panel, so its header is the only place its prose can be read
- Type: constraint
- Learning: `showDetailPanel` has exactly one caller — `viewer.js:248`, the `open-field-editor` context-menu item, resolving `menu.targetNodeId`. A context's and an aggregate's menu carries `aggOrCtxId`/`targetAggId` and offers no such item, so neither container opens a panel at all. Every value those two carry has to be readable off the swimlane header or the aggregate label row itself: the description is drawn along the band, and comments are reachable only through the hover mark in the header. This bounds the "the viewer shows a node twice" entry — a container is shown once, and a plan that plants a new container value in the detail panel has nowhere to put it.
- Apply when: planning or reviewing a task that surfaces a new per-construct value in the viewer, and deciding where a context's or aggregate's value can be read.

## Which marks a surface draws is a per-surface list, not `PROSE_KINDS`
- Type: constraint
- Learning: `appendMarkings(parent, node, band, fill, attrs, kinds)` filters `kinds || PROSE_KINDS` (`renderer.js:328,347`). Blocks and slice headers pass nothing and get every kind; the two container headers pass `headerMarkingKinds = ["comments"]` (`renderer.js:21`), because a container's description is already written along its band and a mark for it would open a tooltip repeating what is on show. Adding a third entry to `PROSE_KINDS` in `config.js` therefore turns it on for blocks and slices silently while leaving headers untouched — both halves want a deliberate decision and a leaf. `markingsLeftEdge` (`renderer.js:338`), which is what makes a header's name and description give way rather than run under the marks, takes the same `kinds` argument and must be handed the identical list as the `appendMarkings` call beside it, or the text yields to a mark that is never drawn.
- Apply when: adding a prose kind to `internal/viewer/static/config.js`, or drawing marks on a new surface in `renderer.js`.

## A leaf about how two drawn things relate must first pin that they overlap
- Type: recurring-finding
- Learning: renderer.test.js "lets the pointer through the prose to the header and row it is painted over" read `pointer-events` off the prose and off the bands beneath, but nothing required the prose to be over a band: a description moved 500px below its band passed the whole leaf. The fix is the shared `insideBand(band, el)` (`internal/viewer/tests/renderer.test.js:441`), which every spatial claim in the suite now asserts before reading its consequence — containment by `insideBand`, clearance by `inkOfCentred(mark)` against `rightEdgeOf(text)`, and `withoutMarks(...)` (line 454) to keep a mark out of a name/description pair. A "does not overlap" claim is stated ink-against-ink rather than as an ordering of anchor points, because a row-placed block's centred label spans nearly the whole box. This is the third shape of the same vacuity in this suite, after the `pointer-events` absence and the `indexOf`-windowed source guard: a consequence asserted over a premise that never held.
- Apply when: writing or reviewing a leaf in `internal/viewer/tests/renderer.test.js` claiming one drawn element sits over, inside, or clear of another.

## "Adds nothing but the mark" is four snapshot families across a plain and a featured render
- Type: pattern
- Learning: the viewer proves a new piece of canvas ink disturbs nothing by rendering one fixture twice — plain, then with the feature's field set — and requiring equality of four helpers in `internal/viewer/tests/renderer.test.js`: `drawnFrames` (line 568: every `rect.ctx-header/.agg-row/.agg-area/.slice-box/.slice-header` as class plus x/y/w/h), `namePlacements` (line 576: `.ctx-label, .agg-label`), `drawnBoxes` (line 552: each `.diagram-node`'s rect including fill) and `placements(proseIn(svg))` (line 502). Each covers what the others miss — frames alone let text shift, box positions alone let the swimlane reflow, and none of the first three sees a description that moved. Reuse all four rather than hand-rolling a narrower comparison, and add a family when a new kind of drawn thing appears.
- Apply when: adding a glyph, badge or other ornament in `internal/viewer/static/renderer.js` and writing the receipt that nothing else moved.

## A truncation budget is spent in the measurer's font size, not the drawn one
- Type: constraint
- Learning: `drawnWidth` measures through `Layout.labelWidth`, which is pinned at font-size 13, so a budget expressed in drawn pixels cannot be compared with it directly when the string is painted at another size — a 16px context name fitted against a raw pixel budget cuts too late and overruns whatever the budget was protecting. `fitWithEllipsis(text, maxWidth, fontSize)` (`renderer.js:62`) converts first, `room = maxWidth * labelWidthFontSize / fontSize`, and `labelAdvance(label, fontSize)` (line 50) does the inverse for placement. Pass the drawing font size to both whenever the text is not 13px; `ctxHeaderStyle.nameSize` is 16 and is the one that bites, while `aggHeaderStyle.nameSize` at 13 matches the measurer and hides the bug.
- Apply when: fitting, truncating or advancing past text in `internal/viewer/static/renderer.js`.

## A recovery drain must discard the unit the grammar admits, not the line it sits on
- Type: constraint
- Learning: `skipRestOfLineOrBlockEnd(tok)` fits a declaration that cannot span lines; a flow entry can, so draining a line leaves the continuation behind and the block loop reports it as a spurious second diagnostic. Two narrower fixes both failed on inputs their author had not enumerated — draining the offending token's own line eats the *next* entry when the malformed one was truncated, and special-casing "leave it alone if it is a `command` keyword" covers only the subset where the offending token itself wrapped. What works is `skipToNextFlowEntry` (`internal/parser/parser.go`), which advances to whatever starts the next entry: the opening keyword, the block's `}`, or EOF. The keyword is an unambiguous resume point only because no entry can contain it anywhere else, which is why the rejection entry's invariant slot excludes `command` while accepting every other identifier-like token. The receipt that a drain is right is not a handful of hand-picked shapes: it is every malformed shape crossed with every place the construct can wrap, which took the emod flow block from six cascading combinations to none.
- Apply when: writing or changing error recovery for a block entry in `internal/parser/parser.go`, or asserting `require.Len(t, diags, 1)` for a construct whose parts may legally sit on more than one line.

## Tightening a parser to close a hazard is a compatibility change, and the grammar is the other half
- Type: recurring-finding
- Learning: gating every token of a flow entry on the opening keyword's line closed a real hole — a truncated entry silently reading the next line's identifier as its own — and simultaneously rejected `command -> event:` entries wrapped across lines that the parser had always accepted, breaking the story's own "every existing `.emod` file stays valid with unchanged meaning". No checked-in model wrapped one, so nothing in the suite noticed. The same run shipped the mirror-image defect in the other direction: `flow_rejection_entry` in `editors/tree-sitter-emod/grammar.js` took `$.identifier` where `invariant` and `spec_then` take `$.any_identifier`, so the editor red-squiggled the lowercase `<invariantName>` the new DSL reference itself uses. Both are the same omission — changing what one side accepts without re-deriving what the other does. Before narrowing an accept-check, name the input that stops parsing and find it in `examples/`, `internal/parser/testdata/` and the fixtures; before widening the grammar, check the Go parser actually accepts what you just admitted.
- Apply when: adding or tightening a `p.check`/`checkSameLineAs` guard in `internal/parser/parser.go`, or changing which rule a slot in `grammar.js` takes.

## A leaf that pairs the feature with something independently satisfying the same rule cannot see the feature
- Type: recurring-finding
- Learning: the leaves for "a rejection edge counts as a reference for `spec/invariant-never-exercised`" each paired the edge with a spec exercising it — added to keep the sibling rule `flow/rejection-without-spec` quiet. That spec is itself a reference, so it silenced the rule on its own and six of seven leaves passed with the production change reverted. The tell is structural, not statistical: the fixture contains a second thing sufficient for the assertion's outcome. The fix is to make the feature the *only* sufficient cause and filter the other rule's diagnostics out by name (`linesReportedBy(diags, rule)`), not to quieten the other rule by adding to the model. This is the same shape as the `NotEqual`-on-a-stripped-twin and `assertHover`-returns-what-it-pinned entries above, reached from a third direction: silencing unrelated noise by enriching the fixture.
- Apply when: writing a leaf whose assertion is an absence, over a fixture built to keep some other rule or check quiet.

## The audit's own fixes need auditing; the second round is where the regression shows up
- Type: pattern
- Learning: the first adversarial pass over US-009 returned 22 confirmed defects. Fixing them introduced a new one — removing the over-strict line gate left the recovery drain anchored to a line it no longer matched, so a wrapped malformed entry reported twice where the base reported once — and the second pass caught exactly that, plus five more. A third check, done by hand as an exhaustive sweep rather than another fan-out, found six further combinations the second round's fix still missed. The rule this repo should carry: a fix that changes a code path is new work and gets the same scrutiny as the original, and the cheapest form of that scrutiny for a recovery or parsing change is enumerating the input space (every shape × every layout) rather than adding one leaf per finding. Budget for it — two review rounds plus a sweep, not one. US-011 needed three, and the reason generalises: when a defect is "this name was resolved at the wrong scope", the fix corrects the *one* lookup the audit reproduced and leaves its siblings, so round three found in the `when` command exactly what round two found in the `given` event. On a scope or resolution finding, fix every lookup in the function at once and sweep the space before re-auditing, or each round buys one row of a table you could have written out in ten minutes.
- Apply when: applying review findings that touch a code path rather than a comment, a name or a redundant test — especially a finding about how a name is resolved.

## A recovery drain that skips to the block's end deletes the entries below the bad one
- Type: recurring-finding
- Learning: US-010's first audit round found `parseSpecElementsUntilListEnd` erroring per token when an unclosed payload left it scanning the construct below (8 diagnostics for one typo). The fix — drain to `atSpecEventListEnd` and `break` — traded a cascade for silent data loss: `given [A, "oops", B]` reported once and dropped `B` from the AST entirely, and because `oracle.Check` validates the recovered model regardless of parse diagnostics, every semantic error on the dropped elements vanished with it. The second round caught exactly that. What works is neither extreme: latch a `reported bool`, report the first offending token only, then `advance()` and keep reading, so the list still yields every valid element it holds. This is the third recovery shape this repo has got wrong in the same place, after `parseIdentifiersUntil`'s terminator set and `skipToNextFlowEntry`.
- Apply when: writing or fixing error recovery for a bracketed list or block body in `internal/parser/parser.go`, especially when reducing a diagnostic cascade.

## An unclosed inner block takes the enclosing block's brace, and no local signal separates them
- Type: constraint
- Learning: every block body in this parser loops `for !p.check(lexer.CloseBrace)` and consumes the first `}` it meets, so an unclosed `fields {`, `tags {`, `spec {` or payload `{` steals the brace of whatever encloses it. For a payload the ambiguity is total: its `}` and the spec's are the same token, indentation is not read, and the closing brace of a well-formed multi-line payload also sits on a later line at a shallower column than its opening one — so line and column separate nothing. What *can* bound it is the enclosing construct's own terminator: `atPayloadEnd` stops at `]` (the spec list's bracket) and at a bare `given`/`when`/`then` (a sibling entry), which covers a payload written anywhere but last. A criterion phrased "an unclosed X reports exactly one diagnostic and the enclosing blocks all close" is therefore satisfiable only for the shapes something follows; write it naming those shapes, or it ships ticked and untrue.
- Apply when: adding a braced sub-block to a construct in `internal/parser/parser.go`, or writing an acceptance criterion about unclosed-brace recovery.

## A number literal reaches the exports as digits, never as a float64
- Type: constraint
- Learning: `internal/export` writes payload numbers through `canonicalNumber` into `json.Number` and straight into CUE. Both halves are load-bearing and each was a shipped defect the audit reproduced. Parsing to `float64` loses precision silently — `99999999999999999999` exported as `1e+20` — and it is reachable because a domain-typed field accepts any literal unchecked. Writing the source text verbatim is worse: `007` is a legal emod integer and an illegal JSON *and* CUE one, so `cue vet` rejected the whole exported document with "illegal integer number", schema included. Trimming leading zeros and carrying the remaining digits satisfies both formats and keeps `12.50` whole. Note `emod` and CUE disagree on strings in the opposite direction: emod has no escape sequences and CUE does, so `internal/formatter`'s `quoted` must *not* escape and `internal/export`'s `cueLiteral` must (`%q`) — the same value, two correct spellings.
- Apply when: carrying a literal value into `internal/export/json.go` or `cue.go`, or reviewing a change that writes a source-text number into a serialized document.

## A shared index keyed by construct name alone pools two kinds that may share one
- Type: recurring-finding
- Learning: US-010's payload check filed every command's and event's fields in one `map[string]map[string]*ast.Field` keyed by name, so a model declaring both `command Borrow` and `event Borrow` accepted on either a payload field only the other declares, and the diagnostic named the wrong kind. Nothing in the suite noticed: the shared fixtures give commands and events distinct names, which is also why `declaresCommandOrEvent` has always looked safe. A spec's `when` resolving against commands *and* events is exactly the shape that makes the collision reachable. Key such an index by kind — `commandFieldsByName` beside `eventFieldsByName` — and resolve a reference to a small `{kind, fields}` value so the lookup and the diagnostic's wording cannot disagree.
- Apply when: adding a per-construct index to `internal/validator`, or reasoning about a spec reference that resolves against more than one construct kind.

## A tag key is an indirection: the event's field is `tags`, never the predicate's `Value`
- Type: recurring-finding
- Learning: `where tag(desk = deskId)` records `Field: "desk"` (the tag key) and `Value: "deskId"`, and `predicateDiagnostics` (`internal/validator/validator.go`) checks `Field` against `index.eventTagKeys` and `Value` against `index.eventFields`. Reading that as "`Value` is the tagged field" is wrong on both sides and US-011's decomposition made exactly that call as a decided open question. `Value` names the *command's* field the query compares against; the *event's* side is whatever its own `tags { key: fieldRef }` block binds the key to, which is the entire reason the mapping has a syntax. Every model in the tree writes `tags { desk: deskId }` against `tag(desk = deskId)`, so the two coincide everywhere and nothing catches the confusion — an adversarial round reproduced both a false positive (a model whose bound field agrees, warned about on a same-named field the query never reads) and a false negative (the bound field genuinely disagreeing, silent). The validator cannot catch it either: nothing cross-checks that a predicate's field ref is the field its tag key maps to, so the divergent model validates clean. Resolve `Field` through the event's `Tags` and treat an event that binds no such key as no basis for comparison.
- Apply when: reading `ast.TagPredicate` anywhere — a lint rule, an exporter, a diagram, the LSP — or writing a decomposition note about what a `decides_on` predicate names.

## A linter index keyed by construct name must be scoped to the context
- Type: recurring-finding
- Learning: `checkGivenOutsideBoundary` built its command index from `model.AllSlices()` with `index[cmd.Name] = cmd` — last declaration wins — and `eventHomeIndex` answers with `homes[0]`, the first. Construct names are only unique within a context, so both are coin flips on a model where two contexts declare one name, and US-011 shipped both halves of that mistake one audit round apart: the event lookup read a tag mapping off another context's event, and the command lookup compared one context's payload against another context's predicate, with declaration order alone flipping the diagnostic. A model-wide index is right only for a model-wide question — `eventHomeLookup` deciding "is this a declared event at all" is fine. Anything that then reads *structure* off the resolved construct (its tags, its predicate, its fields) must resolve within the enclosing context, through one `ctx.AllSlices()` walk that covers both slice homes and translation-declared events. Note the two-sidedness: a lookup like this usually has a sibling, and fixing one leaves the other.
- Apply when: adding a rule to `internal/linter` that resolves a spec's `when`, a `given`, or any construct by name, or reviewing an index built from `model.AllSlices()`.

## A decided open question derived from a half-constraining validator check is the one to distrust
- Type: recurring-finding
- Learning: US-011's decomposition settled "which half of a `TagPredicate` is the tagged field" by reading `predicateDiagnostics`, and got it wrong — because that check constrains `Field` and `Value` *separately*, against tag keys and against event fields, and never relates them. A validator that half-constrains a relationship reads, to a planner looking for ground truth, exactly like one that fully defines it. The decomposition's own blast-radius measurement then inherited the error and reported a count that a later audit falsified. Two habits follow. When a decomposition cites a validator check as settling a semantic question, check whether that check relates the parts or merely admits each one; and when an audit contradicts a decided open question, correct the code and record the correction here rather than editing the criteria to match — the criteria were approved, and a breakdown archived with a decision the code contradicts is worse than one whose correction is written down beside it.
- Apply when: writing or reading a decomposition's "open questions, decided" section, or closing a task whose implementation contradicts one.

## A slice's own events and its translations' nested events are two fields, so collection order is not source order
- Type: constraint
- Learning: `slice.Events` and `slice.Translations[].Event` are separate AST fields, so a translation written *above* a sibling event is collected *after* it. US-012's duplicate-wire-type check walked them in collection order and reported the collision on whichever of the pair the AST yielded second, crediting the other as the prior binder — the reverse of the file for any model whose translation comes first (verified: the error landed on line 17's nested binding and named the line-26 sibling as the earlier one). The fix is to sort the *inputs* by the position the check reports at, not to sort the emitted diagnostics: `sortInDeclarationOrder(diags)` reorders the list while leaving the attribution wrong, so a check that names an *earlier* element ("already bound by X", "first declared at Y") cannot be repaired downstream. This narrows the existing "diagnostics gathered from more than one AST collection must be position-sorted" entry: sorting the output is sufficient only when each finding is self-contained.
- Apply when: writing any validator or linter check that walks both a slice's own constructs and those a translation nests, or whose message names a construct other than the one it is positioned at.

## An ordering guard needs a fixture the AST does not already yield in order, and must pin attribution
- Type: recurring-finding
- Learning: two rounds of audit killed two versions of the same guard. First, a "comes back in declaration order" leaf whose fixture spanned two contexts could not fail — `Model.SliceRefs` walks contexts in declaration order and `Context.SliceRefs` already sorts each context's slices by position, so the entries were ascending before any sort ran; deleting the sort left the whole repo green. Second, the replacement interleaved a translation-nested binding between a slice's own events but still put the earliest binding in the slice's own list, so both implementations agreed on who bound first and only the line order differed — restoring the defective shape passed. What discriminates is a fixture whose *earliest* element is the one collection order yields *last*, asserted as whole formatted lines so the prior-binder name is pinned alongside the position.
- Apply when: writing the receipt for a check that sorts, or reviewing a leaf whose name claims order.

## `clerk verify`'s dead-code check false-positives on every symbol in `internal/test`
- Type: constraint
- Learning: the check reports "defined but referenced nowhere outside its own file and the tests", which is the defining property of a fixture package — `internal/test` exists to be consumed by `_test.go` files and nothing else. US-012's `WireTypeLibraryLendingModel`, `WithoutWireTypes` and `DeclaredWireTypes` were all blocked despite having three and four cross-package consumers each, and every pre-existing kit member (`SpecLibraryLendingModel`, `WithoutSpecs`, `DeclaredSpecNames`, `DeclaredAutomationReads`) has the identical shape. The six-part fixture kit the repo mandates cannot satisfy this check by construction. Confirm the consumers with `rg -l 'test\.<Symbol>\b' --type go` and record the judgement; do not delete a live fixture to open the gate.
- Apply when: `clerk verify` blocks on dead code for a symbol declared in `internal/test`.

## Renaming a TextMate repository key drifts the unstarted breakdowns that cite it
- Type: constraint
- Learning: `tasks/us-013-*.md` and `tasks/us-017-*.md` name the VS Code grammar's `#activations` key and its `:67-84` line range inside acceptance criteria and codebase-context sections, and US-017 carries a criterion asserting that rule is unchanged. US-012 renamed the key to `#positional-keywords` — sanctioned by its own criterion, since the group had grown past activations — and silently invalidated those references; nothing links a breakdown to the file it cites. The assertion *file* `test/scopes/activations.emod` was not renamed, so `.json` affected-file lists survived and only the prose drifted. Before renaming a repository key, a query name or a rule group, grep `tasks/*.md` for it and either hold the name or report the drift; a planner reads those files as ground truth long after the rename.
- Apply when: renaming a key, group or rule in a file that unstarted breakdowns describe, or reconciling a breakdown against a tree that moved under it.

## A set that doubles as a rule's adoption guard needs the emptiness check mutated, not the collection arm
- Type: recurring-finding
- Observed: US-001 task 2 — flagging a read model nothing reads
- Learning: `view/never-read` builds one model-wide `readViews` set and treats `len(readViews) == 0` as "the model has not adopted `reads`", the same shape `spec/command-without-spec` uses for `hasSpec`. Mutation-testing it by disabling a whole collection arm (`if false && slice.Trigger.Reads != ""`) fails loudly and proves nothing about the arm's `!= ""` guard: dropping *only* the emptiness check adds `""` to the set, which leaves the set non-empty, opens the adoption guard, and reports every view of a half-drafted model — and it left the entire repository green. The two mutations are independent and only the second one witnesses that an omitted `reads` is a supported state (`checkMissingTodoList` exists for exactly that state). Run both, and give the omitted-entry case its own leaf filtered by rule name (`linesReportedBy(diags, rule)`), since an automation stating no `reads` legitimately fires the sibling rule.
- Apply when: adding a lint rule whose guard is "the model states at least one X", or mutation-testing any set that is both a lookup and a has-adopted-the-concept flag.

## A silence assertion under a guarded rule must prove the guard is not what silenced it
- Type: recurring-finding
- Observed: US-001 task 2 — flagging a read model nothing reads
- Learning: for a rule that stays silent until the model adopts a concept, `require.Empty(t, diags)` has two sufficient causes — the consumer was found, or the guard never opened — and a fixture that states its only `reads` on the construct under test hands you the second. The first version of "a reads on a dcb context's own slice counts as a consumer" did exactly that: narrowing the `readViews` walk to aggregate homes left the set empty, the guard suppressed everything, and the leaf passed under the mutation it was written to catch. The fix is a second `reads` elsewhere in the model — on a view that is itself read, so it adds no diagnostic — which keeps the set non-empty whatever the walk covers and makes the construct under test the only thing that can silence the view. This is the guard-shaped instance of "A leaf that pairs the feature with something independently satisfying the same rule cannot see the feature": there the second sufficient cause was another rule, here it is the rule's own guard.
- Apply when: writing a "no diagnostic" leaf for a rule that has an adoption guard, or reviewing one whose model states a single `reads`, spec or tag.

## Never run `audit-implement` against the checkout you are working in
- Type: constraint
- Observed: US-001 phase 3 — flagging a read model nothing reads
- Learning: the audit's verifiers prove claims by mutating the working tree, and they do not always clean up: the first round reported the shared checkout being concurrently mutated and one mutation passing spuriously because of it, and stopping the second round mid-flight left a **staged** wholesale revert of task 1 behind — `git status --porcelain` showing `M ` in the first column, three files, the exact inverse of a landed commit including doc comments added minutes earlier as an audit fix. That state fails seven leaves, so integrating it would have put a red tree on `main`. Two rules follow. Check `git status --porcelain` after every audit round and *before* trusting any command against the tree, treating a staged inverse of your own commit as residue rather than intent. And prefer running the audit from a throwaway `git worktree` at the head SHA, which is what its own verifiers fall back to when they need an uncontended checkout.
- Apply when: invoking `audit-implement`, stopping a workflow mid-flight, or finding unexplained staged changes after a background run.

## A criterion may name an artefact the repository does not have
- Type: constraint
- Observed: US-001 task 3 — flagging a read model nothing reads
- Learning: the story asked that the rule "appears in the reference's lint listing", and `docs/dsl-reference.md` has no lint listing — no rule table, no rules section. Rules reach the reference as a bullet inside the section owning the construct (`spec/invariant-never-exercised` under `### invariant`, `flow/rejection-without-spec` under `## 7. Flows`, `wire/type-format` under `### Wire Types`), and `### View Pattern` carried no bullet list at all, so `view/never-read` is that section's first. The criterion was satisfiable only by reading it as intent rather than as a literal location. A planner writing a criterion that points at a named place in a document owes one `rg` confirming the place exists; a criterion naming a container that has to be invented is a design decision smuggled in as a checkbox, and the author discovers it with the file already open.
- Apply when: writing an acceptance criterion that says a change "appears in" a table, listing, index or section of a document, or closing one whose named location you cannot find.

## Repairing a model to satisfy a new check is a modelling decision, not a rename
- Type: recurring-finding
- Observed: US-002 audit rounds 1 and 2 — resolving a trigger's and a translation's `reads`
- Learning: when a new check turns a checked-in model into a reporting one, the repair looks mechanical — point the dangling name at something that resolves — and it is not. Round 1 flagged that pointing `all_patterns.emod`'s translation at `AvailableRoomsView`, the name its trigger already read, left the fixture unable to tell the two `reads` entries apart: a stub emitting that constant passed both the formatter round-trip and the parser integration suite. The obvious repair — declare the `BookingComWebhookView` the translation had been reading — was measured as cheap (one expected value moved, whole suite green) and taken, and round 2 upheld two mediums against it: the only event available to feed that view is `ExternalReservationImported`, which the very translation reading it emits, so the flagship example gained a cycle and a read model fed by its own consumer, inverting the External System → View → Command → Event shape `docs/dsl-reference.md` documents. Cost of test churn is the wrong axis to measure a fixture repair on; ask what the model now claims about the domain. Both corpora declare fewer views than they state `reads`, so a collision there is unavoidable and is the better trade — an honest inbound view needs an event carrying `source external`, which no example declares.
- Apply when: repairing a fixture, example or testdata model so it satisfies a newly-widened validator or lint check, or judging a "the fix is cheap, the suite is green" argument for editing a checked-in model.

## A model-wide flag needs a two-context leaf, not just a two-home one
- Type: recurring-finding
- Observed: US-002 task 5 — silencing `view/never-read` on an unresolved `reads`
- Learning: "a slice has two homes" and "resolution is model-wide" are two different claims and each needs its own fixture. `readsUnresolved` was pinned first for neither: every model in the `view/never-read` group is built by `lendingWith` (`internal/linter/linter_test.go`), one context holding one aggregate, so both an aggregate-only collection walk *and* a suppression scoped per context passed the whole suite. The two mutations are independent and so are their witnesses — a leaf whose view is declared on a `mode dcb` context's own slice kills the first, and a leaf whose unresolvable `reads` sits in one context while the unread view sits in another kills the second. Note the trap that hid this: a mutation introducing a per-context flag leaves the model-wide variable unused, so `go test` fails on a *compile* error with no `--- FAIL` line, which reads exactly like a caught mutation. Add `_ = <unusedVar>` and re-run before believing a mutation was caught.
- Apply when: adding a model-wide fact to `internal/linter`'s `Lint`, or mutation-testing anything built by a single-context fixture helper.

## `clerk` resolves the wrong breakdown when `tasks/` holds several
- Type: constraint
- Observed: US-002 phase 3 — landing the run
- Learning: `next`, `status`, `finish`, `gate`, `land`, `story` and `sidecar` all take `--tasks-file`, and `clerk --help` says to pass it when `tasks/` holds more than one breakdown — which this repo always does (seven at the time of writing). Omitting it does not error: `clerk land --integrate` merged and deleted the branch correctly but returned `"archived": null`, silently leaving the breakdown in `tasks/`, and `clerk verify` reported a commit-boundary warning about a "task 7" belonging to a different story entirely. Pass `--tasks-file` on every clerk call of this run, and read `archived` in `land`'s output rather than assuming the move happened. Note also that archiving after integration puts the archive commit on the default branch instead of riding with the work, which stales the receipt — re-run the suite and re-record.
- Apply when: invoking any `clerk` subcommand in a repo whose `tasks/` holds more than one breakdown, or explaining an unexpected task number in a `clerk verify` finding.

## `noclobber` makes a scratchpad redirect fail while the command still runs
- Type: constraint
- Observed: US-002 phase 3 — capturing suite output for a receipt
- Learning: this session's zsh sets `noclobber`, so `cmd > /path/that/exists` is refused with `file exists:` and the shell returns 1 — while the pipeline's own exit status is lost. `mise exec -- task test > fullsuite.txt` reported `exit=1` with a green suite, which reads exactly like a failing test run, and a following `awk`/`grep` happily reads the *stale* file as though it were fresh output. Three commit agents hit the same trap on one run. Use `>|` to force, or a filename unique to the step. This is the same family as the `cp`/`mv`/`rm` prezto `-i` aliases already recorded under file operations.
- Apply when: redirecting command output to a scratchpad path in this session, or diagnosing an exit code that disagrees with the output it captured.

## An audit round's own fixes are the next round's findings, and test strength is where they land
- Type: recurring-finding
- Observed: US-013 phase 3 — three audit rounds over one branch
- Learning: three rounds ran 16, then 7, then 9 findings, and the shape shifted rather than shrank. Round one was mostly production defects (a formatter emitting a clause twice, a viewer label swallowing an arrow's pointer events); rounds two and three were almost entirely about the *tests written to fix round one* — a bounding-box assertion that passed on a stale placement, a `require.NotEqual` shadowed by the `require.Equal` above it, an x-bound spanning most of the canvas, three call sites where only one was pinned. Each was a guard written in a hurry to close a finding, and each was itself unfalsifiable. The lesson is not "run more rounds" but "a fix that adds a guard owes the same mutation proof the original code did": run the mutation the finding described *and* ask what else could make the new assertion pass. Note also that a narrowed re-audit is nearly free when the raising lenses cover most of the panel anyway, and that no finding from an earlier round was ever re-raised — `recheck` did its job, so the growth was genuinely new surface, not regression.
- Apply when: fixing audit findings, or deciding whether a second or third audit round is worth its cost.

## A distance-to-path check cannot see a label placed at the wrong point *along* the path
- Type: recurring-finding
- Observed: US-013 phase 3 — guarding where the viewer draws an arrow's text
- Learning: two different defects hide behind "the label is on the arrow", and one assertion sees only one of them. `Layout.edgeLabelPoint` interpolating an arrow's endpoints while `computeArrowD` draws a cubic Bézier puts the label *off* the line — a perpendicular error, caught by measuring distance to the emitted path (measured 3.6px for sibling slices, 8.2px across contexts; an audit's "~25px" was an overstatement worth checking rather than repeating). A drag that reshapes the arrow without moving the label puts it at the wrong point *along* the line — a parameter error, which a distance check often cannot see at all, and which a bounding-box check never can. The straight-segment case is the trap: a stale point frequently still lies within a pixel of the moved line. Guard the two separately — distance to the path for placement, and for tracking either an exact expected point or a gesture whose delta is perpendicular to the arrow. The derived fix is to make one function own the route (`arrowCurve`) and have the renderer and the sampler both read it, so the two can never disagree about a curve again.
- Apply when: asserting where a diagram or viewer paints text relative to a line, or reviewing a geometry assertion phrased as "is on the arrow".

## Look at the rendered page: it finds what a green viewer suite cannot
- Type: convention
- Observed: US-013 task 10 — drawing an automation's delay in the viewer
- Learning: the delay label's first placement — the midpoint between the two box centres — passed all 384 viewer tests and landed squarely on top of a command's box in the browser, because an activation arrow climbs past the command row on its way from the event to the automation. jsdom asserts structure and geometry, never overlap or legibility, so nothing in the suite could have said so. Building the bundle (`task build:web`), serving it and looking took about two minutes and produced a real fix plus a named constant for the offset. The reverse also holds: the fix then needed a test, because looking is not a regression guard. Note the viewer's detail panel does not open from a synthetic click in an automated browser session; drive `UI.showDetailPanel` through a dynamic `import()` in the page instead of chasing the interaction.
- Apply when: adding anything the viewer draws, especially text placed relative to something else.

## `emod fmt` renders each activation line independently, so a two-activation automation doubles a shared suffix
- Type: recurring-finding
- Observed: US-013 task 4 — writing the delay as a suffix
- Learning: `writeAutomation` emits the `on` line and the `every` line through separate `lineIfSet` calls, so a suffix that belongs to "whichever activation the automation states" is written by both when it states both — text no author wrote. The parser rejects that model, which is why every CLI path is gated, but `internal/wasm`'s `ExportEmod` (diagram JSON → `importer.ImportDiagram` → `formatter.Format`) is not, and the importer copies `on_event`, `every` and `after` with no cross-check. A suffix shared between two mutually exclusive lines therefore needs an explicit "not if the other one is stated" guard, and the golden that catches it is an AST built by hand, since the shape cannot be parsed from source.
- Apply when: adding a formatter suffix or modifier that could attach to more than one line of the same block.

## A breakdown's blast-radius count goes stale when sibling stories land after it
- Type: constraint
- Observed: task 1 — US-014 format the new constructs consistently
- Learning: US-014's decomposition measured its own churn by walking every checked-in model, and every count it recorded was wrong by delivery time because US-007, US-009 and US-010 landed in between and each added canonical constants of its own: the reorder moved 7 view transcriptions where the walk said 3, the flow alignment moved 4 expected values where the criterion said 'moves no existing expected value', and payloadFormattedEmod wrapped where the criterion assumed no payload could. The rule each criterion stated held exactly — only values transcribing the changed shape moved — so the fix is to re-measure and amend the criterion to name the measured set, never to tick a false count and never to bend the code toward it. A criterion phrased as a rule ('only values transcribing X move') survives the drift; one phrased as a count ('exactly these three') does not.
- Apply when: writing a blast-radius measurement into a breakdown for a story that will land after its siblings, or closing a change-set criterion whose numbers came from decomposition time

## A budget with several measured shapes needs one boundary leaf per shape
- Type: recurring-finding
- Observed: task 4 — US-014 format the new constructs consistently
- Learning: US-014's payload budget was pinned exactly-at and one-past for a single shape — a spec stating nothing but 'when', whose keyword takes no padding and which sits in no list — and the criterion read 'both boundaries asserted, so the comparison cannot be off by one'. It could: three off-by-one measurement errors each left the entire unit suite green while changing real 'emod fmt' output, because the formatter measures three different texts. Dropping the keyword column's padding from the measured head, dropping a list element's trailing separator, and measuring an element one indent level too deep were all invisible. Count the shapes the comparison actually measures — what the head contributes, what the separator contributes, which indent level applies — and give each its own exactly-at/one-past pair; asserting the fixture's own length before asserting it survives is what keeps the arithmetic honest.
- Apply when: writing or reviewing the boundary tests for any width, length or size threshold whose measured text is assembled from more than one part

## A context-level invariant is only reachable from a DCB context's own slices
- Type: constraint
- Observed: task 5 — US-014 format the new constructs consistently
- Learning: A rejection — a 'then rejected X' spec or a 'command -> rejected:' flow entry — inside an aggregate slice must name an invariant that aggregate declares; the validator reports 'invariant X is not declared in aggregate Y' otherwise. So an invariant declared on a context that holds its slices through aggregates can be referenced by nothing, and 'spec/invariant-never-exercised' fires on it every time. Context-level invariants are usable only where slices hang off the context directly, which is 'mode dcb'. This is why a fixture meant to state an invariant in both homes must put the context-level one on the DCB half, and why a criterion asking for 'an invariant on a context' is unsatisfiable unless it says which kind of context.
- Apply when: writing a fixture or example that declares an invariant on a context, or a criterion asking for one

## Fixing an over-claiming test name by naming the delivery batch trades one finding for another
- Type: recurring-finding
- Observed: task 5 — US-014 format the new constructs consistently
- Learning: An audit flagged a fixture called 'every construct the language has' for omitting an 'optional' modifier, an aggregate- or mixed-mode context and an or/not predicate. Narrowing three test names to 'every construct this batch adds' fixed the over-claim and immediately drew a fresh finding from a different lens: it names code by its plan position, which a reader of a failure cannot resolve and which stops referring to anything once the next batch lands. The only wording that satisfies both is the one that states the constructs — 'wire types, delays, rejections, spec payloads and every spec outcome' — and a fixture doc that closes by naming what it deliberately leaves to other fixtures, the way its neighbours already do. Reach for the construct list first; an increment name and a completeness claim are two ways of not saying what is covered.
- Apply when: naming a shared fixture or the tests that consume it, or fixing a name an audit called an over-claim

## The formatter measures a line in runes and pads a column in bytes
- Type: constraint
- Observed: — US-014 format the new constructs consistently
- Learning: 'fitsOnOneLine' (internal/formatter/formatter.go) counts runes, because maxLineWidth is a column budget and a payload value holding an accented letter or an em dash would otherwise be charged two or three columns for one — the shipped first version used len() and wrapped a 100-column line at 100 bytes. 'columnWidth', which drives every '%-*s' pad in the file (field names and types, tag keys, flow-block prefixes, spec keywords, payload labels), still counts bytes. The two disagree only for a non-ASCII cell, and no cell can be one today: internal/lexer/tokenizer.go admits only ASCII identifiers, and every padded column is an identifier or a keyword. The divergence is therefore unreachable rather than fixed, and it is unreachable for a reason that lives in the lexer — widen the lexer to accept a non-ASCII identifier and every aligned column in the formatter misaligns at once, with no test able to catch it beforehand.
- Apply when: changing what internal/lexer accepts as an identifier, or adding a column to the formatter that could hold text rather than an identifier

## --in-place on the default branch leaves no branch to review or to integrate
- Type: constraint
- Observed: — US-014 format the new constructs consistently
- Learning: The implement method says that with in_place on you create a feature branch if you are on the default branch and build in the main checkout. Running US-014 with '--in-place --integrate' from main, the branch step was skipped and all nine commits landed straight on main, so 'clerk land --integrate' answered 'already on main — nothing to integrate' and there was never a reviewable branch. The end state matches what the correct process would have produced only because integrate was also on; with '--no-integrate' the same miss would have put unreviewed work permanently on the default branch. It also means both audit rounds and their aborted fixup replays ran against main rather than a branch. Create the branch first — the flag turns off the worktree, not the branch.
- Apply when: starting an implement run with --in-place while the checkout is on the default branch

## State the completer's line scanner carries across lines must be bounded by the block that opened it
- Type: constraint
- Observed: US-015 navigate and complete the new constructs in the editor
- Learning: `blockScanner` (`internal/lsp/completer.go`) never parses, so any state it holds between lines outlives whatever the author has half-typed. `emod fmt` wraps a spec entry past the column budget — `given [` on one line, each element on its own below — which forced the entry keyword to survive the line that stated it; the first attempt re-derived it from each line's own bracket count and lost every element after the first, and the second held it while a bracket depth accumulated across lines with nothing resetting it. A single unclosed `[` then armed the entry to end of file: every later `{` opened a payload block instead of its real block and `GetCompletions` returned an empty list for the rest of the document, including sibling contexts and the top level — a regression against the base, found only by the audit round after the one that introduced it. The fix records `len(s.blocks)` when the list opens and clears both depth and entry once the stack drops below it. Any future cross-line field needs the same bound, and its guard is a document left deliberately unclosed with assertions on a *later sibling* block, not on the construct that owns the state.
- Apply when: adding a field to blockScanner that survives a call to consume, or reviewing a completer change that carries a keyword, bracket or brace state between lines

## An enumeration in a task silently narrows the story, and no lens audits the task file
- Type: recurring-finding
- Observed: US-015 navigate and complete the new constructs in the editor
- Learning: US-015's story criterion reads "Hovering any construct shows its kind and description"; the breakdown's Task 1 turned that into eight named constructs and omitted `spec` — in the story about specs. A spec's quoted name returned nil while the slice and invariant beside it answered. Three adversarial audit rounds missed it, and their own `coverage_gaps` said why: every lens owns changed source files, the task .md and .json are owned by none, and each lens judges intent from the diff and the brief rather than from the story. The catch came from re-reading `user-stories/*.md` against the branch, which is the one step that reads the request rather than a restatement of it. Treat any task criterion that *lists* what a story states as a category ('every construct', 'each format', 'all four patterns') as a narrowing to re-derive from the source, and expect the audit to confirm the list rather than question it.
- Apply when: decomposing a story whose criterion names a category rather than members, or validating a finished branch against the story after an audit reports clean

## Group a clerk fixup by what exists at the target commit, not by which file the fix is in
- Type: convention
- Recorded: 2026-12-10
- Observed: us-005-undo-ai-change
- Learning: `clerk fixup` stages whole files and records a diff against the branch tip, and `--replay` applies that diff at the target commit — so a hunk whose surrounding lines were introduced by a *later* commit cannot apply, and the whole replay aborts. Two conflicts cost a rebuild each on one branch. The first was a test file carrying fixes for two tasks: a leaf added by task 8 was staged into task 7's fixup, and task 7's tree has no such leaf. The second was a new subtest anchored beside one a later task added. The rule is to group by the earliest commit at which every line the hunk touches already exists, which for a file several tasks edited means splitting the work into rounds — revert the later-owned hunks, fixup the early target, restore them, fixup the late one. Where a fix is genuinely new work rather than a correction, `clerk fixup` says so itself and refuses (`no commit in <range> touches <file>`), which is the cue to give it its own commit instead of forcing a fold. Folding the whole fix into the last task that touched the file is not a way out: in us-002-stored-api-key it put renames of task 1 and task 2 code under the subject of task 4, and in us-005-undo-ai-change a design-check fix that moved the accepted proposals of ai-chat.js (built by tasks 1 and 2) into one object went under the subject of task 4 the same way; run-verifier raised it both times. When the rounds are too many, rebuild on a detached HEAD instead: for each earlier task, `git read-tree -u --reset <task commit>`, apply that task's share of the fix, `git commit -C <task commit>`; then read-tree each later commit unchanged and commit it with -C; move the branch only when `git diff <old tip> HEAD` is empty, and build each commit. A restructure that changes no behaviour can instead be its own commit right after the last task whose code it moves: commit it on that task's commit, cherry-pick the next commits that do not touch the file, and recreate each later one with `git commit-tree <its tree> -p <new parent>` and its own message, so every later tree stays byte for byte the same.
- Apply when: folding audit or design-check findings into the commits that introduced them, especially when one test file carries fixes belonging to more than one task, or a final-pass or design-check refactor runs through code that several tasks added to one file
## An empty line in a multi-line SVG label does not exist
- Type: constraint
- Observed: task 1 — US-016 render specs on diagrams
- Learning: A `<tspan>` with no character data carries no glyph, so its `dy` never advances the text position and the shift does not carry to the next tspan — the blank line simply is not drawn, and the box measured for it is that much too tall. Measured in Chrome against `svgMultilineText` (`internal/diagram/svg.go`): a 12-line card with two blank separators rendered its ink 11px from the top and 40px from the bottom of a box sized for 12 lines, with the scenarios running together. Separate blocks inside one label with a mark that carries ink — the spec card quotes each scenario's name, which is also how the DSL writes it — and never with an empty string.
- Apply when: Building a multi-line label for internal/diagram's SVG writer, or sizing a box from a line count that includes blank lines

## Looking at one rendered fixture proves nothing about text the fixture does not contain
- Type: recurring-finding
- Observed: task 1 — US-016 render specs on diagrams
- Learning: Rendering `test.SlicePatternLibraryLending` in a browser and measuring every card showed 13px of horizontal clearance, which read as "no overflow". It was a fact about that fixture: its longest scenario name is 47 characters. An audit built a 92-character name and rasterised it — 416px of text in a 260px card, clipped at both viewBox edges. The same measurement then showed the rune budget chosen from prose (~4.6px/rune) was wrong for identifier lines, which run to ~5.7px/rune, so `then [SomeCamelCaseEvent, AnotherOne]` overflows while staying under budget. When the input is arbitrary author text, look at the extreme the fixture does not contain and calibrate any width budget against the widest glyph mix, not the average — and note that `font-family="sans-serif"` resolves to a wider face than Helvetica on Linux, so the margin is smaller than a macOS measurement suggests.
- Apply when: Verifying a rendering by eye, or choosing a character budget that stands in for a text measurement

## A per-slice shape needs its column asserted, not just its label and its count
- Type: recurring-finding
- Observed: task 2 — US-016 render specs on diagrams
- Learning: "Draws one card per spec-stating slice" plus "the cards name every scenario in declaration order" leaves the binding between the two unasserted: swapping two cards' x inside `specCards` left every Go test in the repository green, so the story's headline criterion ("a card under the slice") would have survived cards drawn under the wrong slices. A card carries no slice name, so the only thing tying it to one is sharing a column with a construct that slice declares — assert that, by taking the centre x of a box the slice owns and requiring the card's x-span to contain it. The rejection badges added by US-009 already do exactly this and say why in their own message (`internal/diagram/svg_test.go`, "each slice's dashed arrow ends at the badge in its own column"); note the lookup must exclude the cards themselves, since `boxLabelled` matches on substring and a card's text names the very constructs its slice declares.
- Apply when: Adding a per-slice shape to the SVG exporter, or writing the receipt that it belongs to the slice it was drawn for

## Never restore a mutation with git checkout while the feature is uncommitted
- Type: constraint
- Observed: US-016 render specs on diagrams
- Learning: A mutation-test harness that ends each case with `git checkout -- <dir>` restores tracked files to HEAD — which, before the feature is committed, is the feature itself. One such loop erased a finished task's four tracked files in a second, leaving only the new untracked file behind; the surviving cases then reported "ok ... [no tests to run]", which reads like a caught mutation rather than a wiped tree. Mutate against a copy: back the files up to the scratchpad and restore with `/bin/cp -f`, or commit first and mutate afterwards. The same run also hit the recorded prezto trap from the other side — `rm` is aliased to `rm -i`, so deleting a scratch test file hung until the tool timeout.
- Apply when: Writing a loop that mutates production code to prove a test can fail, or reaching for git checkout to undo a temporary edit

## clerk verify reports every Test function as dead code
- Type: constraint
- Observed: task 3 — US-016 render specs on diagrams
- Learning: The dead-code check reports "defined but referenced nowhere outside its own file and the tests", which is the defining property of a `Test…` function: `go test` discovers it by name and nothing ever references it. `TestExporterSpecCards` (`internal/diagram/contract_test.go`) blocked the gate while running its leaves over the SVG exporter. This widens the recorded `internal/test` false positive from fixture symbols to any new top-level test function. Confirm with `go test -run '<Name>' -v` that it executes, record the judgement, and pass `--audit-accepted` to `clerk land`; do not delete or rename a live test to open the gate.
- Apply when: clerk verify blocks on dead code for a symbol whose name starts with Test, or for anything in internal/test

## A variadic option added to an exporter moves no call but breaks every function-value assignment
- Type: convention
- Observed: task 1 — US-016 render specs on diagrams
- Learning: Giving `ExportSVG` a trailing `...Option` left every call site in `internal/diagram` and `internal/cli` compiling unedited — which is the whole reason to prefer it over a positional parameter or a widened struct. What it does break is assignment: Go will not accept `func(*ast.Model, Style, ...Option)` where `func(*ast.Model, Style)` is declared, so `contract_test.go`'s `exporter.export` field needs a non-variadic wrapper (`exportSVGDefault`). Keep the shared field non-variadic and add a second `exportWithSpecs` field left nil for the text formats, rather than making the field variadic: a variadic field would let the harness hand mermaid and ASCII an option they cannot honour, which is the silent-ignore trap this repo already records against `Style`. A criterion phrased "every existing call compiles unedited" is satisfiable; "the diff in that file is additions only" is not.
- Apply when: Adding a functional option to an existing exported function, or writing the change-set criterion for one

## A scope prohibition needs the positive scope beside it or it is satisfied by construction
- Type: convention
- Observed: task 2 — US-017 highlight the new syntax in editors
- Learning: `- some.scope` passes whenever nothing could have produced that scope, so a prohibition on a token no rule can reach is unfalsifiable — it survives every mutation and reads as coverage. Two shipped this way in one story: the tag key `entity` prohibited a boolean scope it matches no spelling of, and fifteen field-name prohibitions in `unreserved-keywords.emod` became vacuous the moment `#field-name` guaranteed them. The fix is the same in both cases and costs one token: state the scope the position actually carries alongside the prohibition, so a mutation that changes the treatment reddens the line.
- Apply when: Writing a `- scope` assertion in editors/vscode/test/scopes/*.emod, or reviewing one whose token no rule in the grammar could match

## A mismatch helper must tie its fragments to one reported failure
- Type: convention
- Observed: task 4 — US-017 highlight the new syntax in editors
- Learning: `assertReportsMismatch` in `editors/vscode/test/scope-assertions.test.js` checked its sourceLine, required, prohibited and produced fragments with independent `output.includes` over the whole harness report. A mutation that reddens several lines — the field-name one reddens eleven — therefore lets four fragments come from four different failures, so a control passes while the line it names carries none of what it claims. Demonstrated by dropping the field-name requirement from the exact line the field-name control names: green before, red after. Slice the report into its `at [file:line:col:col]` blocks, require exactly one to quote sourceLine, and check the rest against that block only.
- Apply when: Writing or reviewing a helper that asserts an external tool's failure report names an expected position and scope

## A criterion requiring existing guards to pass unedited is unsatisfiable when the repair is what they witnessed
- Type: recurring-finding
- Observed: US-017 highlight the new syntax in editors
- Learning: US-017's Task 2 carried 'the four negative controls still pass, the on/every one unedited — extending the flat alternation must still break the field-name assertions'. Claiming a field's name is precisely what stops a positionless alternation reaching that position, so the task's own repair voided the witness the criterion demanded be preserved; satisfying it would have required the per-keyword allowlist the same task's first decision ruled out. The criterion also said 'four' where sibling stories had since made it five. A criterion that pins the *count* or the *exact wording* of guards a repair is about to change is asserting the repair does not work — pin what the guards must still catch instead, and let their witness lines move.
- Apply when: Writing an acceptance criterion that requires existing tests to pass unedited, or one that counts the tests in a file the task will change

## A decision that declines a repair by naming its cost owes that cost a measurement
- Type: recurring-finding
- Observed: US-017 highlight the new syntax in editors
- Learning: US-017's decision 3 declined to repair the single-line `fields { name type modifier }` form, reasoning that TextMate 'has no anchor for the first token after the block's opening brace short of folding it into the begin pattern's captures', and required an assertion recording the defect instead. The fold cost one optional group and one capture, all twelve fixtures stayed green, and the story's criterion carried no layout qualifier — so a criterion was closed on a recorded defect that a one-line change removed. When a decision names the alternative it is rejecting, the alternative is usually cheap enough to try before the breakdown is written.
- Apply when: Writing a decomposition decision that declines a repair on cost grounds, or implementing a task whose criterion records a defect rather than fixing it

## A directory-enumerating guard asserts nothing about a file being there
- Type: constraint
- Observed: task 3 — US-018 learn the new constructs from examples and the reference
- Learning: `examplePaths` (`internal/cli/validate_test.go`) reads `../../examples` and runs every non-`_test.emod` file through `cli.RunValidate`, so it asserts things about whatever files exist and never that a named one does. Deleting `examples/specs_hotel.emod` outright left the whole unit suite green, because `require.NotEmpty(t, authoredToValidate)` is satisfied by the siblings. Worse, `emod validate` exits 0 on a zero-byte and on a whitespace-only `.emod` (verified), so gutting an example to nothing also passes. A story criterion naming a specific example therefore needs a leaf that reads that file by name and asserts what it states; the enumerating guard is coverage for the directory, not for the artefact.
- Apply when: citing `examplePaths` as the guard for a new file under `examples/`, or writing a criterion that says an existing directory-walking test covers a named artefact

## A plan's claim about what a tool would do is an estimate until someone runs it
- Type: recurring-finding
- Observed: task 4 — US-018 learn the new constructs from examples and the reference
- Learning: US-018's Open question 5 ruled out formatting the checked-in examples because `emod fmt` "would insert the header, re-align every field column, hoist invariants, move every spec to the end of its slice and drop the file's blank lines, producing a diff that buries the story's change". Measured by copying the file to a scratch path and running `emod fmt` over the copy, the whole distance was three lines — the formatter hoists a view's `subscribes` above its `fields`, and nothing else. No header was inserted (one was already there), no field column moved, no flow was reordered. The estimate was the entire basis for the decision, and it was wrong in the direction that avoided work. A decomposition that rules something out by describing a tool's output owes one run of that tool against a copy; `emod fmt <file>` writes in place, so the copy is what makes the measurement free.
- Apply when: writing or reading a decomposition that declines a formatting, codegen or migration pass by describing how large the resulting diff would be

## A mutation written against pre-format text proves nothing and looks like a passing guard
- Type: constraint
- Observed: task 2 — US-018 learn the new constructs from examples and the reference
- Learning: After the examples were brought to `emod fmt` canonical form, a mutation loop kept matching the hand-written text: `then view AvailableRoomsView` where the formatter writes `then  view AvailableRoomsView` with two spaces, since it pads the given/when/then keyword column. The `perl -0pi -e` substitution silently matched nothing, the leaf passed, and the run read exactly like a guard that cannot fail — the failure mode a mutation proof exists to detect. Same trap for `command -> event:` (fmt pads to `command -> event:    `). Check the mutation actually changed the file (`grep -c` the old text, expect 0) before reading a green result as evidence, and write the pattern against the file as it is on disk, never against the form it was authored in.
- Apply when: writing a mutation loop over a file a formatter has rewritten, or reading a mutation run where nothing failed

## A loop-closure guard checks one edge, not that a todo list ever empties
- Type: recurring-finding
- Observed: task 2 — US-018 learn the new constructs from examples and the reference
- Learning: `todoListLoops` (`internal/cli/examples_test.go`) checks that an automation reading a view issues a command producing an event that view subscribes to — the property the specs-and-metadata proposal states as the point of its worked example. It passed on `UnconfirmedReservationsView` while that view kept a row forever in two ways: a confirmed booking, because the view never observed `ConfirmationEmailSent`, and an ended stay, because the nightly sweep's command is refused by an invariant and a rejection appends nothing to observe. Two separate audit rounds found todo-list defects this guard was green on. Which events *retire* a row is a domain judgement; the mechanical check only sees the one edge the automation itself creates, so do not read it as a completeness check, and read every `subscribes` list against the view's own name when a model gains an event.
- Apply when: adding a view or an event to a model that declares automations, or judging whether a loop-closure assertion covers a todo list emptying

## A hand-written skeleton in the reference can disagree with emod fmt, and nothing checks it
- Type: convention
- Observed: task 4 — US-018 learn the new constructs from examples and the reference
- Learning: `docs/dsl-reference.md`'s View Pattern skeleton wrote `fields { ... }` above `subscribes [...]` while `emod fmt` canonicalises `subscribes` first, so a reader copying the skeleton wrote what the formatter immediately rewrites. Only whole models behind an ```emod fence reach `internal/oracle`'s "documented models" leaf; every skeleton with `<placeholder>` names sits behind a plain fence and is checked by nothing, which is why the disagreement survived. When a change makes canonical form a deliverable for the examples the reference points at, the reference's own skeletons become part of that claim: check each one against what the formatter writes for the same construct. Verified by listing every `view … {` block in the document and comparing its entry order against `formatter.Format`.
- Apply when: adding or editing a plain-fenced skeleton in `docs/dsl-reference.md`, or making `emod fmt` canonical form a requirement anywhere

## A go list pipeline is emptied by the very package it filters
- Type: constraint
- Observed: task 8 — US-001 render a model in a native desktop window
- Learning: `go list ./...` exits 1 and prints **nothing** when any package fails to load, so `go test $(go list ./... | grep -v /broken)` runs with no package arguments and falls back to the repo root — `FAIL . [setup failed] no Go files`. `task test:unit` and `test:integration` use exactly that shape to exclude `cmd/emod-wasm`, and adding `cmd/emod-desktop` (whose `//go:embed all:frontend` cannot resolve until `task build:desktop` has assembled it) broke both on every checkout where that directory is absent — which is CI, and any fresh clone. The fix is `go list -e ./...`, which reports the broken package and exits 0 so the filter has something to filter. The trap is that it is invisible to whoever adds the exclusion: they have just run the build, so the directory exists locally and the suite is green. Verify an exclusion by deleting what makes the package unbuildable and running the suite, not by confirming the package would fail without it.
- Apply when: adding a package to the grep -v exclusion in Taskfile.yml's test:unit or test:integration, or adding any package whose //go:embed target is gitignored

## Two concurrent dynamic imports race the mock; one flush between them does not
- Type: recurring-finding
- Observed: US-001 render a model in a native desktop window
- Learning: A vitest `vi.mock` of a module reached through a dynamic `import()` binds reliably only when one import has settled before the next starts. `Model.sendParse` reaches the seam with `import('./platform.js')`, so two `render-btn` clicks fired back-to-back start two concurrent imports and the second resolves to the **real** module — the symptom is a status of '✗ WASM initialization failed: Go is not defined' and a mock call count one lower than the click count, in an isolated test file, and no number of trailing `await flush()` calls fixes it. One `await flush()` **between** the clicks fixes it completely. This cost a guard shipping untested and a commit message claiming a test was impossible; an audit round then wrote the test in one attempt. When a test looks impossible because of module mechanics, vary *where* the turn is taken, not how many.
- Apply when: writing a vitest test that drives two overlapping async operations through a module the suite mocks, especially one the code under test reaches by dynamic import

## A Wails build without -tags production keeps a live dev-server proxy path
- Type: constraint
- Observed: task 9 — US-001 render a model in a native desktop window
- Learning: `go build` of a Wails v3 app without `-tags production` compiles in `internal/assetserver`'s dev build: `GetDevServerURL()` reads `FRONTEND_DEVSERVER_URL` and the asset server proxies to whatever it names, and the bundled webview runtime is the 516 KB `runtime.debug.js` with devtools rather than the 57 KB production one. With the tag, `GetDevServerURL()` returns "" unconditionally and the path is compiled out — measured on this repo's binary, three references to that variable become none and it shrinks from 16.1 MB to 13.5 MB. `/wails/runtime.js` is served from a compiled-in constant either way, so bindings resolve in both. A criterion like 'renders with no network access' is otherwise satisfied only by the environment variable happening to be unset. Note the tag also silences the asset server's per-request logging, which is the easiest evidence that a window loaded its modules — capture that from a debug build before switching.
- Apply when: adding or reviewing a Wails build task, or judging whether a desktop binary honours a no-network criterion

## A python index-slice edit corrupts a doc when the boundary string also appears above
- Type: recurring-finding
- Observed: US-001 render a model in a native desktop window
- Learning: Ticking a task's checkboxes with `s.index(start_marker)` / `s.index(end_marker)` silently duplicates a region when the end marker also occurs *before* the start — `s[start:end]` is empty, nothing is ticked, and `s[:start] + blk + s[end:]` re-emits everything between them. Using a '**Phase N —' boundary did exactly that, because that string is also a row in the file's Contents table: the US-001 breakdown went 1009 → 1361 → 2325 lines across two commits, carrying four copies of its own `## Tasks` section, while the tasks it was meant to tick stayed unticked. `clerk lint --staged` passed every time — nothing checks a breakdown for structural damage. Assert `start < end` and that the slice starts with the heading you meant, bound on the unique `### Task N:` headings rather than prose, and diff the result before staging: line count unchanged and only checkbox lines moved.
- Apply when: editing a markdown breakdown or any structured document by string-index slicing rather than a parser

## A Go symbol consumed only by generated JS bindings reads as dead code
- Type: convention
- Observed: US-001 render a model in a native desktop window
- Learning: `clerk verify`'s dead-code check reports a method 'referenced nowhere outside its own file and the tests' for any exported symbol whose only real consumer is on the other side of a language boundary. `desktop.ModelService.ParseEmod` is called from `internal/frontend/desktop/platform.desktop.js` through bindings `wails3 generate bindings` emits, so no Go code names it. This widens the existing `internal/test` and `Test…` false positives to a third shape. Confirm with a grep for the JS caller and the generated binding, record the judgement, and pass `--audit-accepted` — and note the compiler will not catch a Go-side rename either once the tests are updated, which is why `internal/desktop/binding_names_test.go` reads the exported method names off both sides and requires them to agree.
- Apply when: clerk verify blocks on dead code for a Go symbol bound to a frontend, or adding a method to a type whose callers are generated bindings

## A jsdom assertion on text content cannot see that the text is off screen
- Type: recurring-finding
- Observed: US-001 render a model in a native desktop window
- Learning: `expect(statusEl.textContent).toContain(…)` passes on an element the user cannot see: jsdom has no layout, so a message written into a collapsed panel reads identically to one on screen. The viewer's export handler reported failures into `#render-status`, which sits inside the data panel that a successful render collapses, while the Export button sits outside it — so pressing Export after a render wrote the reason somewhere off screen, and a leaf asserting the text passed. It surfaced only when a human asked where the message was supposed to appear, and was measured by reading `getBoundingClientRect()` against `window.innerHeight` in a real browser. When a criterion is that a user is *told* something, a content assertion is a proxy; the thing itself needs either a layout-aware check or a look at the running page.
- Apply when: writing or reviewing a jsdom leaf that asserts a user-facing message, or closing a criterion phrased as the user being informed

## Wails adopts an application menu into a window only on UseApplicationMenu, and only Windows needs it
- Type: constraint
- Observed: US-002 open a model with a native file dialog
- Learning: WebviewWindowOptions.UseApplicationMenu defaults to false 'for backwards compatibility'. On macOS the application menu is always global, and on Linux webview_window_linux.go:338-341 falls back to globalApplication.applicationMenu whenever the window declares none — so both find the menu without the flag and the omission is invisible on a Mac. Windows is the exception: webview_window_windows.go:458 adopts it only when the flag is true, so a menu built with app.Menu.SetApplicationMenu simply does not exist there. Setting it changes nothing on macOS, confirmed by reading the installed menu back at runtime before and after.
- Apply when: adding or reviewing any menu in cmd/emod-desktop, or judging whether a desktop feature verified on macOS exists on the other platforms

## json.Marshal rewrites invalid UTF-8 as U+FFFD, so a Go service cannot promise bytes verbatim over JSON
- Type: recurring-finding
- Observed: US-002 open a model with a native file dialog
- Learning: encoding/json never errors on invalid UTF-8 — it substitutes U+FFFD per bad byte and reports success. Any Go service handing file contents to the frontend through a JSON envelope therefore alters a non-UTF-8 file silently, and no test notices because the round trip is self-consistent. desktop.FileService.Read refuses with 'reading <path>: not valid UTF-8' instead, which matters because US-003 writes the same string back to the path it came from: carried through, the first save on a Latin-1 model would destroy exactly the bytes that could not be read. Pair the refusal with a positive leaf on non-ASCII UTF-8, or the guard passes with the whole feature deleted.
- Apply when: putting file contents, or any caller-supplied bytes, through encoding/json on the way to a frontend

## text-overflow is inert on a flex container, and #stats span outranks a bare id selector
- Type: constraint
- Observed: US-002 open a model with a native file dialog
- Learning: Adding a truncating element to the viewer's status bar needs two things that are easy to miss together. text-overflow: ellipsis applies only to a block container, and '#stats span { display: inline-flex }' blockifies any span inside the bar to display:flex — so the rule is silently dead. Overriding it with '#stat-file-path { display: block }' also fails: (0,1,0,1) beats (0,1,0,0), so the type-qualified rule wins and the computed value stays flex. '#stats #stat-file-path' is what takes it. Four attempts against Chromium were needed to get an ellipsis to render, and every one of them left the jsdom suite green, because jsdom has no layout: read getComputedStyle().display and compare scrollWidth to clientWidth in a real browser rather than trusting the CSS you wrote.
- Apply when: adding or truncating an element inside #stats in internal/frontend/static/viewer.html, or overriding any rule that #stats span sets

## A resolves assertion must await the promise the code produced, not the helper's tail
- Type: recurring-finding
- Observed: US-002 open a model with a native file dialog
- Learning: A leaf shaped 'await expect(doIt()).resolves.toBeUndefined()' is vacuous whenever doIt ends in '.then(flush)' and the subscription it drives discards its own promise: flush resolves undefined unconditionally, and a throw inside the code under test is never observed. The fix is not more assertions but handing the promise back — 'Events.On(name, promptForFile)' instead of a wrapper that calls it and returns nothing — after which the same leaf fails on the exact defect it names. Two audit rounds disagreed about whether this leaf was vacuous; the deciding evidence was breaking the guard and re-running, not reading the code.
- Apply when: writing or reviewing a vitest leaf that asserts an async entry point does not throw, especially one reached through an event subscription

## A parity guard is vacuous until the far side of the boundary calls it, so it belongs to that task
- Type: convention
- Observed: US-002 open a model with a native file dialog
- Learning: A breakdown that lands a Go service in one task and its JS caller in a later one will put the cross-boundary name guard on the earlier task, where it cannot yet assert anything: the guard's shape is 'the JS calls are a non-empty subset of the Go methods', and with no JS caller either the NotEmpty floor fails or dropping it makes the guard pass with the feature absent. Plan the guard onto the task that introduces the caller, and expect the same shape for service registrations and wire keys — each is only assertable once both sides exist. Ticking it early is the failure to avoid; splitting one guard's edit across two commits is the other.
- Apply when: decomposing a story whose Go and frontend halves land in separate tasks, or deciding which task owns a guard that reads two files

## Audit rounds can contradict each other on a question the story never settled
- Type: convention
- Observed: US-002 open a model with a native file dialog
- Learning: One round asked for the open file's identity to be cleared when a paste replaces the model; the next called clearing it on any edit a defect. Both were 'confirmed' by reproduction, because each was right about its own scenario and the story decided neither. Taking each finding at face value oscillates the design. When two rounds pull opposite ways, the finding is really a product question: pick the reading the next story needs — here save-in-place, which requires the path to survive editing, giving text-editor semantics — state it in the Theory section and in the handover, and say which round's half you deliberately did not fix.
- Apply when: working audit findings across more than one round, or hitting a finding about behaviour the user story does not specify

## A low-certainty Wails shell task is routine once the framework API is read first
- Type: convention
- Observed: US-002 open a model with a native file dialog
- Learning: The File-menu task was planned low certainty on the grounds that cmd/emod-desktop had never built a menu or emitted an event, and it landed first try with a clean lint. What made it routine was reading menu.go, roles.go, menuitem.go and the dialogs source out of the module cache during Phase 0, before any task started — which also produced the accelerator syntax, the DefaultApplicationMenu composition and the cancel-as-empty-string contract. Budget the API read once at the start rather than pausing per task; the pause buys nothing the reading has not already answered.
- Apply when: assessing certainty for a task against an unfamiliar framework API, or deciding whether to pause on a low-certainty desktop-shell task

## A textarea normalises CRLF, so the panel is never the file's bytes
- Type: constraint
- Observed: task 2 — US-003 save a model back to the file it came from
- Learning: internal/frontend/static/viewer.js's source panel is a <textarea>, and a textarea's .value returns the API value with every CRLF and lone CR normalised to LF — measured in this repo's jsdom, and the same in a browser. Writing what the panel holds back to the file it came from therefore rewrites every line ending in a CRLF model, with a green suite: viewer.test.js already asserted the panel's value differs from what was delivered, so the trap was load-bearing before anyone tried to save. sourceToSave (module scope in viewer.js, exported for direct tests) keeps the text the file arrived with on store.currentFile.content and hands it back untouched when the panel matches its normalisation, applying the file's own convention only once it has been edited. Any future surface that writes the panel's text to disk must go through it rather than reading .value.
- Apply when: writing the source panel's text to a file, or judging whether what a textarea holds is what was read into it

## The panel's text and the open file's identity are committed at different moments
- Type: recurring-finding
- Observed: task 2 — US-003 save a model back to the file it came from
- Learning: renderPanelSource (viewer.js) sets the panel's text the instant a file arrives but commits store.currentFile only once the parse resolves — deliberately, so a render the parse rejects leaves the window naming the model still on screen. Any operation that reads both is therefore reading across a gap: a save taken between them writes the arriving model's source to the departing model's path, which three separate audit findings named. The fix is a saveQueue every save chains onto plus rendersSettled(), which re-checks latestRenderSettled after each wait because a file arriving during the wait starts another render — waiting once is not enough, and the partial fix was re-raised as HIGH in the next round. A completed save adopts its target only if store.currentFile is still the same object it captured.
- Apply when: adding any host-driven operation to the viewer that reads store.dom.sourceInput together with store.currentFile — saving, unsaved-change marking, file watching, drop handling

## A cleanup or ordering guard that asserts the request, not the landing, cannot fail
- Type: recurring-finding
- Observed: US-003 save a model back to the file it came from
- Learning: Two guards written on this branch passed with the code they named deleted, in different languages and for the same reason: each asserted a proxy for the thing. 'leaves no working file beside the target' could not fail because os.Rename consumes the working file on success and the refusal chosen never reached os.CreateTemp — so the defer that removes it was deletable. 'writes the newer of two overlapping saves last' asserted the order saveFile was *called*, which is identical with and without the queue; the discriminating assertion is that the second write is not issued at all while the first is in flight. Both were found only by mutating. Before writing a guard for cleanup or ordering, name the single line whose deletion it must redden, delete that line, and run it.
- Apply when: writing a test for a cleanup path, a queue, a serialisation, or anything whose effect is that something did NOT happen

## A mode assertion cannot discriminate under the umask it was written on
- Type: constraint
- Observed: task 1 — US-003 save a model back to the file it came from
- Learning: os.Chmod is not filtered by the umask, so a literal mode anywhere in a write path is invisible wherever the umask happens to agree with it — and 022, this machine's default and CI's, makes a hardcoded 0o644 identical to what 0o666 &^ umask produces. A leaf comparing the created file against an OS-created reference in the same directory is the right assertion and still cannot fail there; it was raised as vacuous by two audit rounds. Setting the umask inside the test is the only thing that decides it, and syscall.Umask does not exist on Windows, so that leaf lives in file_service_unix_test.go behind 'unit && !windows' rather than in the FileService umbrella. Verify any permission assertion by running it under a second umask before believing it guards anything.
- Apply when: asserting the permission bits of a file the code creates, or reviewing a leaf that does

## A Wails Menu can adopt pre-built items through NewMenuFromItems
- Type: constraint
- Observed: task 3 — US-003 save a model back to the file it came from
- Learning: application.Menu exposes Add(label) but no method taking a *MenuItem, which reads as 'a Menu can only build its own items' — a comment in cmd/emod-desktop/main.go said exactly that and it is false. application.NewMenuFromItems(item, items...) (pkg/application/menu.go:236) builds a Menu from items already made, and Menu.Prepend/Append take that Menu. This matters beyond tidiness: it is what lets NewSaveMenuItem()/NewSaveAsMenuItem() (menuitem_roles.go:310-318) supply each platform's standard accelerator instead of the file restating 'CmdOrCtrl+S' by hand, so a story criterion about standard shortcuts is met by construction rather than by a string nothing checks. NewOpenMenuItem is the exception — it sets a Role, which the framework answers itself, so an Open that must reach the frontend is still built by hand.
- Apply when: adding an item to the desktop app's menus, or hand-writing an accelerator the framework already defines

## Certainty tracks whether the mechanism is decided, not how unfamiliar the API is
- Type: convention
- Observed: US-003 save a model back to the file it came from
- Learning: This story's assessments inverted in practice. Task 1 was planned LOW certainty — nothing in the repo writes a file without truncating it, and the read-only refusal and the mid-write guarantee pull against each other — and it landed first try, green, with a clean lint, because the plan had already decided the mechanism (probe for writability, complete then replace, carry the mode). Task 3 was planned HIGH on the grounds that its framework API had been read up front, and it needed two corrections: the Menu builder it named does not take a pre-built item, and a later round showed the framework did support adoption after all, so the first correction was wrong too. What predicted difficulty was not familiarity but whether the plan had settled the mechanism; an API read only far enough to name the functions is not the same as one read far enough to know what they compose into.
- Apply when: assessing certainty for a task, or deciding whether reading a framework's API up front has actually retired the risk

## In this viewer, "the status area" is the bottom bar, not the element named for it
- Type: convention
- Observed: US-003 save a model back to the file it came from
- Learning: A story criterion asking that something 'confirms in the status area' points, by name, at #render-status — and that element sits inside #data-panel, which a successful render collapses to a 40px header, so anything written there for a frequent action is off screen. The two readings are not equivalent: satisfying the literal one passes a jsdom textContent assertion while the user sees nothing. Save's confirmation went to a new #save-status in #stats instead, verified with elementFromPoint in a real browser; failures still reveal the panel, because a reason is worth interrupting for and does not fit in a bar. Read any criterion naming a status, message or confirmation surface in this app as 'where the user can read it', decide which of the two surfaces that is, and say so in the plan — and bound anything added to #stats, which does not wrap.
- Apply when: decomposing or closing a criterion that says the user is told, confirmed, warned or informed of something in the viewer

## A fix that captures a moving target once is re-raised by the next round
- Type: recurring-finding
- Observed: US-003 save a model back to the file it came from
- Learning: Two of nineteen round-one fixes came back in round two, and both were partial rather than wrong. The HIGH one waited on latestRenderSettled once, which reads the newest render at that moment but not the one a file arriving during the wait starts — the fix has to re-check after each wait until the value stops moving. The other added a permission assertion that was correct and could not fail on the machine it ran on. Neither is caught by re-running the suite, because both pass. When a fix consists of reading a variable that other code reassigns, or of asserting a value the environment also supplies, ask what makes it settle and what makes it differ before calling it done — and expect a second round to be worth its cost specifically for these two shapes.
- Apply when: fixing an audit finding about ordering or staleness, or deciding whether a second audit round will find anything

## A refutation built on a model of the mechanism is weaker than a reproduction on the real one
- Type: recurring-finding
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: Audit round 2 refuted an out-of-order SetModified finding by modelling Wails' dispatch and sweeping a head start, measuring the reorder window at under 10 microseconds and calling it unreachable; on that evidence the serialising queue was removed. Round 3 reproduced the same claim against a real concurrent HTTP transport — Go net/http, a goroutine per request, which is what pkg/application/application.go:705 actually does — and got 61 divergences in 300 bursts, each one permanent because the frontend's de-duplication then reads the shell as already holding the value it does not. A refutation whose evidence is a simulation of the transport establishes only that the model does not reproduce it. Weigh a refuted finding by what the verifier ran against, not by how thorough the write-up reads, and prefer keeping cheap insurance over removing it on modelled evidence.
- Apply when: acting on an audit's refuted list, especially a concurrency or ordering claim whose refutation rests on a measured window rather than on the real transport

## The shell's copy of a fact outlives the page that reports it, so a decision the shell makes never trusts the page's record
- Type: constraint
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: desktop.WindowService holds the unsaved-work answer for the life of the process while platform.desktop.js's record of what it has told the shell is reloaded with the page — Cmd+R is in the default Wails menu (roles.go NewViewMenu adds Reload unconditionally), so the two disagree routinely. Every audit round found a defect here: a failed call recorded as delivered suppressed its own repair, a reloaded page skipped the call that would have cleared a veto and made the window impossible to close, and two unserialised calls left the shell holding the older answer for good. The shape that works is: de-duplicate only the answers the page volunteers, start the record as nothing-delivered, serialise the calls so the last answer is the last written, and have any path the shell itself gates on send unconditionally.
- Apply when: the frontend caches what it has told a Go service, or any shell decision is gated on state the page reports

## sync.Once cannot hold a lock open for a test: Do makes every caller wait for the first
- Type: constraint
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: A marker that blocks inside its callback to prove a lock is held across the call must not use sync.Once to block only the first invocation. Once.Do blocks every later caller until the first Do returns, which serialises the two goroutines by itself and makes the test pass whether the production code holds the lock or not — the mutation it exists to catch runs green. Guard the once-only behaviour with a plain flag under its own mutex and return immediately for later calls; then removing the lock from the code under test reddens the leaf, and keeping it makes the second call block on the lock and never arrive.
- Apply when: writing a Go test double that blocks inside a callback to observe what another goroutine can do meanwhile

## audit-implement works in the repo root whatever working directory it is given
- Type: constraint
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: The recorded advice to run the audit from a throwaway git worktree does not protect the main checkout: passing working_dir in the skill args changed nothing. Across three rounds the verifiers created their own worktrees under .claude/worktrees, and one round detached the main checkout to the audit head and then left it on the default branch, so a session that had been on its feature branch came back to main with the branch still intact but not checked out. Each round also stranded a branch per verifier — 25 of them, all pointing at the base commit. Nothing was lost either time, but assume the audit will move the checkout: note the branch and HEAD before launching, check git branch and git worktree list afterwards, and delete the worktree-wf_* branches with git branch -d, which refuses anything carrying real work.
- Apply when: launching audit-implement, or finding the checkout on an unexpected branch or the repo full of worktree-wf_* branches after one

## A story that threads one operation through a shared seam makes every task touch the same files, so fold by mechanism not by file
- Type: convention
- Recorded: 2026-11-17
- Observed: distance-copies
- Learning: US-004 added three operations to internal/frontend's platform seam, and the seam is written three times — the contract, the browser implementation and the desktop one — plus the viewer that consumes it and the two guards that scan them. Every task therefore edited the same four or five files, and five clerk fixup calls came back ambiguous because several commits in range touch each one. Splitting such a story by file is impossible and splitting the fixup by file is misleading; choose the fold target by which commit introduced the mechanism the correction is about, name it with --onto, and expect the cross-cutting design change an audit prompts to want its own commit rather than a fold, because a new seam operation belongs to no single task. The lane SVG is such a seam too: in distance-copies the copy rule, the arrow ends, the legs and the router each rewrote placeBoxes in internal/diagram/svg.go and svg_test.go, so 8 fixups came back ambiguous, 4 replays conflicted, and the fix that keyed elements by slice changed code of four task commits and stayed a commit of its own.
- Apply when: decomposing a story that adds operations to internal/frontend's platform seam or that changes placeBoxes in internal/diagram/svg.go in more than one task, or folding audit fixes on a branch whose tasks all edit the same modules
## A criterion naming an entry point a later story delivers is closed by the seam, not by the branch
- Type: constraint
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: US-004's fourth criterion reads 'Opening another model — dialog, recent files, or drop — with unsaved changes goes through the same prompt', and recent files is US-006: nothing in the app opens one, so the branch can neither satisfy nor violate that third of the criterion. What makes it answerable is putting the guard on the single function that hands a different file's model to renderPanelSource and pinning with a source scan that it is the only one, so the later entry point has nowhere unguarded to arrive. Write such a criterion against the seam rather than the list — and expect the validate step, not the audit, to surface it: every lens owns changed source files and judges intent from the diff, so a criterion naming something that does not exist is invisible to all of them.
- Apply when: decomposing a story whose criteria enumerate entry points that later stories deliver, or validating a branch against a criterion listing a surface the app does not have

## A vitest gate on a binding must still be in the answer bag when the deferred dispatch runs
- Type: convention
- Observed: us-004-know-when-there-are-unsaved-changes
- Learning: Proving that calls to a Go service are serialised needs two things the obvious test gets wrong. The stub must record when a call lands, not when it was sent — dispatch order is identical with and without a queue, which is the 'asserts the request, not the landing' trap in transport clothing, so bindings-stub.js grew a landed array beside calls. And because both the queued and the unqueued implementation dispatch a microtask later, an answer swapped into the bag immediately after the first call reaches that first call too: flush once so it is actually dispatched under the gate, make the second call, flush again so an unqueued second lands ahead of it, and only then release. Without the second flush both implementations pass.
- Apply when: writing a vitest leaf that pins the ordering of calls through internal/frontend/tests/bindings-stub.js or any promise-returning stub

## A page whose shell resolves file drops must not consume the drop event
- Type: constraint
- Observed: us-005-open-a-model-by-dropping-it-on-the-window
- Learning: With EnableFileDrop on, the Wails runtime registers its own `drop` listener on `document.documentElement` in the bubble phase (`internal/runtime/desktop/@wailsio/runtime/src/window.ts`, `}, false)`), and resolves the real paths from it on the platforms that deliver a DOM drop at all — Windows today. The viewer's own listener sits on `#data-panel-body`, a descendant, so it runs first and its `evt.stopPropagation()` stops the runtime ever seeing the drop: a file released over the panel is discarded in silence, with every suite green. macOS and Linux hide this, because there an NSView drag destination consumes the drag and no DOM drop fires. The rule is that the page stops only an event it took a file from — `if (files.length > 0) evt.stopPropagation();` in `internal/frontend/static/viewer.js` — and the guard is a leaf that attaches a listener to `document.documentElement` and requires the event to reach it. Turning `EnableFileDrop` on is what makes an existing `stopPropagation` newly destructive, so the flag and the page's listeners have to be read together.
- Apply when: adding a drop, paste or key listener that calls stopPropagation in internal/frontend/static, or turning on a Wails window option that makes the runtime listen on the document

## Two entry points opening one model need one counter, claimed where the gesture is seen
- Type: pattern
- Observed: us-005-open-a-model-by-dropping-it-on-the-window
- Learning: US-005 shipped the same ordering defect three times, one window further along each round, because the sequence number was claimed at a different moment on each side. A drop claims in `openDroppedFiles` before its read; a file the host opened claims when it arrives, which on desktop is after the picker and `FileService.Read` have both resolved — so an Open requested first lands on top of a drop made after it. Numbering them apart cannot fix that: the fix is one counter on the side that observes the gesture, which for this pair is `latestGesture` in `internal/frontend/desktop/platform.desktop.js`, shared by `promptForFile` and `deliverDrop`. `latestDelivery` in `viewer.js` then orders only what the viewer itself reads. Two windows remain and each was found by a later audit round: a drop refused by name must claim a number too, or an older read opens over the refusal it caused; and a delivery parked on the unsaved-edits question is no longer reading, so the check made before it queued says nothing about what has arrived since. Enumerate every window a delivery can wait in before calling such a fix done.
- Apply when: adding a second way to open, replace or save a model in internal/frontend, or fixing an ordering defect where the wrong one of two asynchronous deliveries wins

## An audit that cannot run the code grades every runtime finding plausible
- Type: recurring-finding
- Observed: us-005-open-a-model-by-dropping-it-on-the-window
- Learning: All three `clerk audit` rounds on US-005 reported the same coverage gap: no JavaScript was executed anywhere, because the audit worktree has no `internal/frontend/node_modules` and `task test:viewer`, `npm`, `npx` and `node` were each refused by the permission layer. Every runtime finding therefore arrived `plausible`, reasoned from reading. Two of the three were real and were confirmed in minutes by writing the reproduction the audit had already described and deleted unrun — the drop-vs-drop race, and the Open-vs-drop race one round later. So treat `plausible` as a hypothesis addressed to whoever can execute it, reproduce it before fixing, and expect the refuted list to be weak for the same reason. The same gap makes the audit's suggested fix worth testing rather than trusting: one of them proposed a leaf that turned out vacuous when mutation-tested, because the overlap it named cannot be constructed on the side of the boundary it named.
- Apply when: reading an audit round whose coverage_gaps say no code was executed, or deciding whether to act on a finding marked plausible

## Read CSS back out of the running webview, and rebuild before believing what it says
- Type: convention
- Observed: us-005-open-a-model-by-dropping-it-on-the-window
- Learning: jsdom has no cascade worth trusting and no layout, so a stylesheet rule can be pinned by reading `viewer.html` as text and still not paint. What settles it is asking the real engine: inject a probe module into the assembled frontend (`cmd/emod-desktop/frontend/`, gitignored, so nothing tracked is touched), drive the framework's own callbacks — `window._wails.handleDragEnter/handleDragOver/handlePlatformFileDrop` — and write `getComputedStyle(document.body, '::after')` back to disk through `FileService.Write`. That reported content, position, inset, z-index, pointer-events and the exact rgba fill, which is the cascade actually resolving. The trap that costs an hour: `task build:desktop` does `rm -rf cmd/emod-desktop/frontend`, so a probe injected before it is wiped, and one injected after a source edit without re-running it leaves the app serving stale markup — the probe then reports the class applied and no overlay painted, which reads exactly like a broken selector. Re-assemble, then inject, then `go build`.
- Apply when: verifying a CSS rule, a pseudo-element or anything about layout in the desktop build, or writing a probe into cmd/emod-desktop/frontend

## Rebuilding a Wails application menu discards the items AppKit injected at launch
- Type: constraint
- Observed: task 3 — us-006-reopen-a-recently-opened-model
- Learning: `Menu.Update()` on the root menu is the only way v3.0.0-beta.9 can add or remove an item once the app runs (a submenu has no native handle of its own), and on macOS it does `removeAllItems` and rebuilds the same NSMenu — which drops every item AppKit added at launch for the rest of the session: Start Dictation…, Emoji & Symbols and AutoFill from Edit, Close All from File, and the fullscreen toggle from View. Measured with a CGO probe walking `[NSApp mainMenu]`: Edit 18→11, View 9→8, File 7→6 after the first Update, with every suite green. Build a changing submenu once with a slot per entry it can hold and show changes with `SetLabel`/`SetHidden`/`SetEnabled` in place, which the framework applies natively without a rebuild; `desktop.RecentSlots` is the tested shape and `cmd/emod-desktop/recent_menu.go` the adapter.
- Apply when: adding a menu whose contents change at runtime to cmd/emod-desktop, or calling Menu.Update() anywhere in the shell.

## application.InvokeAsync panics before app.Run, and a collaborator the service shows at construction runs then
- Type: constraint
- Observed: task 3 — us-006-reopen-a-recently-opened-model
- Learning: `dispatchOnMainThread` dereferences `a.impl`, which `Run` creates, so an `InvokeAsync` before `app.Run()` is a nil-pointer panic at application.go:975 — and a shell collaborator shaped like `WindowMarker`/`RecentMenu` is called before Run when the service shows it the saved list at construction. The app died at launch with every suite green, because cmd/emod-desktop is in no test target. Gate the hand-off on a flag set from `events.Common.ApplicationStarted` (mapped on darwin, linux and windows), and apply item state in place before it: state set on a `MenuItem` before Run is picked up when the menu is built, and no binding or click can arrive until the run loop exists.
- Apply when: writing a shell collaborator a Go service may call before app.Run, or calling InvokeAsync/InvokeSync outside a framework callback.

## Smoke-test a native menu with a CGO probe; AppleScript is refused from this harness
- Type: convention
- Observed: task 3 — us-006-reopen-a-recently-opened-model
- Learning: `osascript` against System Events is refused ("Not authorised to send Apple events"), so menus can be neither read nor clicked that way. A temporary `probe_darwin.go` in cmd/emod-desktop — `init()` starting a goroutine that sleeps past launch, then `application.InvokeSync` around ObjC that walks `[NSApp mainMenu]` (title, enabled, hidden per item, item counts per top-level menu), fires the real item actions with `performActionForItemAtIndex:`, reads `[NSApp mainWindow].title`, writes a log to a path from an env var and calls `application.Get().Quit()` — verified reopen-by-menu, removal of a gone entry, Clear Menu and the menu bar's shape across changes in under a minute per run. Seed `~/Library/Application Support/emod/recent-files.json` by hand for the scenario, delete the probe before `clerk finish` (the event-name guard scans every non-test .go file there), rebuild without it, and remove the seeded directory at the end. Keep the probe in the scratchpad for reruns.
- Apply when: verifying anything in the desktop shell's native menus or window state that no suite drives.

## JS Events.Emit round-trips through Go to the page's own listeners, so a probe module can drive shell-emitted events
- Type: convention
- Observed: task 2 — us-006-reopen-a-recently-opened-model
- Learning: A JS `Events.Emit(name, data)` is processed in Go (`EmitEvent`) and the EventProcessor sends it back to every window, so a temporary `probe.js` in the assembled `cmd/emod-desktop/frontend/static/`, loaded from `index.html` and emitting `file:dropped` with real paths on a timer, drives the shell→frontend path end to end in the built app: the viewer opened the file, the seam recorded it and the list landed on disk. `task build:desktop` wipes that directory, so inject after it and compile with `go build -tags production` rather than the task.
- Apply when: verifying a shell-emitted event's frontend handling without native drag or dialogs.

## Detach clerk audit run from the Bash tool and watch it with a Monitor, never pipe it into head
- Type: constraint
- Observed: us-006-reopen-a-recently-opened-model
- Learning: A background Bash call is killed at 600s and a round takes 20–30 minutes, so the runner died mid-review with all six review lenses lost and re-run on resume. Launch with `nohup clerk audit run … >| <log> 2>&1 & disown` and arm a Monitor on the ledger's progress.log that polls `pgrep -f "clerk-audit ru[n]"` — the process is `clerk-audit run`, not `clerk audit run`, and the bracket stops pgrep matching the monitor's own shell — emitting phase headers and exiting when the runner exits; the completion signal is then the monitor's, which the nohup learning worried about. The report agent can also fail on the account's session limit; a bare `clerk audit run` resumes just that phase once it resets. And a refuter can leave a built binary at the repo root: `clerk audit round` refuses a dirty tree, so `git status --porcelain` and delete before recording. Piping the run into `head` kills it with SIGPIPE at the Nth line, mid-review, having already paid for its scope agent — the log stops at exactly N lines and looks like the harness reaping it.
- Apply when: launching, resuming or recording clerk audit run from Claude Code.

## A fixup whose hunk context was added by a later commit conflicts on replay
- Type: constraint
- Observed: us-006-reopen-a-recently-opened-model
- Learning: `clerk fixup` stages whole files and takes the fold's diff against the tip, so a hunk whose three context lines were added by a commit after the target — a comment reworded beside a type the extraction commit inserted above it, a call-signature change inside tests a later commit sprinkled lines into — cannot apply at the target and aborts the whole replay ("conflicted", branch untouched). Before marking, ask whether the lines around the change existed at the target; fold onto the later commit when they did not, and land a seam-signature change as its own commit. Recovery is `git reset --soft <tip before the fixups>`, `git reset`, then re-mark with the right targets and replay — the tree hash before and after proves the fold lossless.
- Apply when: marking fixups on a branch where later commits touched the same region, or after clerk fixup --replay reports conflicted.

## A str.replace of a short indented line is a substring match and plants stray lines
- Type: recurring-finding
- Observed: task 2 — us-006-reopen-a-recently-opened-model
- Learning: Replacing `"  stub.answers.Record = undefined;\n"` (two-space prefix) to add a line after it matched the four-space-indented occurrences inside two tests as well as the beforeEach, planting a stray assignment in each — surfaced by an audit lens as stray answer assignments. Anchor edits on a unique multi-line context, assert `s.count(old) == 1` before replacing, and read the diff before the suite; a green suite does not notice a harmless extra line.
- Apply when: editing a file with python str.replace, especially a test file with repeated setup lines.

## A recording refusal never outranks a save confirmation in the bar, and each path decides how it reports
- Type: convention
- Observed: task 2 — us-006-reopen-a-recently-opened-model
- Learning: The bar has one slot and two writers now: a save confirmation and a refused recent-files recording. Two audit rounds each found a way for the refusal to land on top of a confirmation — issued before it in the save path, or late from an earlier open. The shape that holds is a `rememberFile(file, onRefused)` seam call where the caller decides: the save path extends its own confirmation only while the bar still shows it, and the open path reports only while the bar is still empty since the open cleared it; the reason is back on the next open because a directory that refuses one recording refuses the next. Pin ordering leaves by releasing the older refusal last — releasing in order lets the newer write win and hides the bug.
- Apply when: adding a second writer to #save-status, or reporting any asynchronous host failure that can land after a user-initiated outcome.

## Reading Wails' source settles what a call does, not what AppKit does around it
- Type: convention
- Observed: task 3 — us-006-reopen-a-recently-opened-model
- Learning: US-003's learning that a shell task is routine once the framework API is read first held for menus built before Run and failed twice for one changed at runtime: reading `Menu.Update()` far enough to see it rebuilds the root did not show that the rebuild drops the items AppKit injects at launch, and reading `InvokeAsync` did not show it panics before Run — both were found only by running the built app and reading the native menu back with a probe. Plan a shell task that changes native state after launch as medium certainty at best, and budget the probe run into its verification rather than into the audit that follows.
- Apply when: assessing certainty for a cmd/emod-desktop task that changes a menu, window or dialog after the app is running, or closing such a task on a green suite alone.

## Logic a breakdown leaves in cmd/emod-desktop is moved into internal/desktop by the audit, so plan it there
- Type: convention
- Observed: us-006-reopen-a-recently-opened-model
- Learning: US-006's breakdown recorded, as a deliberate trade, that the menu's label rule stayed in the shell because a package no test target builds keeps presentation out of the service; round one moved the label rule into internal/desktop and round three moved the slot-to-path and hide bookkeeping after it, each as a confirmed finding with a suggested interface. The shell's only defensible content is framework calls and adapters: every decision — what to label, which slot answers which path, what to enable — belongs behind a small interface in internal/desktop with a fake in its test, the shape `WindowMarker`, `RecentMenu` and `MenuSlot` now share. A breakdown that leaves a rule in the shell buys a round to move it.
- Apply when: decomposing any story that adds behaviour to cmd/emod-desktop, or deciding where a rule about menu, window or dialog state lives.

## wails3 package runs the project's own Taskfile, so a repo that never ran wails3 init cannot use it
- Type: constraint
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: `commands.Package` (`internal/commands/task_wrapper.go:82` in wails/v3@v3.0.0-beta.9) does nothing but run the *project's* `package` task through the wails-patched task runner, dispatching to `darwin:package`. This repo was never scaffolded by `wails3 init`, so it has no such task and no `build/Taskfile.yml` tree — `go tool wails3 package` answers `task: Task "package" does not exist`. Adopting it would also collide with this repo's root `build` task, which produces the CLI. The proposal's §6 and §10 Phase 4 both assume `wails3 package` works, and they are wrong about it. What works instead is mirroring the framework's own `create:app:bundle` (`internal/commands/build_assets/darwin/Taskfile.yml` in the module cache) as ~8 shell lines: two Contents directories, the icns, the executable, the plist, then `codesign`. US-014 will hit the identical wall for AppImage, where the equivalent is `generate appimage`.
- Apply when: planning any wails3 packaging step for this repo, or reading the desktop proposal's build-pipeline sections as though they were verified

## macOS reports the same 32 icon representations whether or not a bundle supplies an icon
- Type: constraint
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: A CGO probe reading `[[NSRunningApplication runningApplicationWithProcessIdentifier:] icon] representations` returned exactly 32 reps (16 through 2048, each doubled) for `bin/emod.app` both before and after `CFBundleIconFile` and the `.icns` existed — macOS synthesises a standard set around whatever it has, so a representation count, a non-nil check and a size list are all satisfied by the generic application icon. The only assertion that discriminates is the image itself: render it with `CGImageForProposedRect` into an `NSBitmapImageRep`, write a PNG, and look at it. The same trap applies to `[NSWorkspace iconForFile:]`.
- Apply when: checking that a packaged app carries its own icon, or writing any assertion about an AppKit image whose fallback is a system placeholder

## A standalone CGO probe reads native window and icon state without touching the repo
- Type: convention
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: `osascript` is refused from this harness (recorded) and `screencapture` is too — "could not create image from display", no screen-recording permission — so neither Dock nor Finder can be inspected visually. Two things work. `/usr/bin/lsappinfo` reports a running app's `LSDisplayName`, `CFBundleIdentifier`, bundle path and `type="Foreground"` (which is what puts it in the Dock and ⌘-Tab), needs no build and no permission. And a probe compiled in the *scratchpad* — its own `go.mod`, taking a pid — reads `CGWindowListCopyWindowInfo` for on-screen windows (owner name, size, layer) and `NSRunningApplication.icon` / `NSWorkspace.iconForFile:` for what the Dock and Finder draw. Unlike the recorded `probe_darwin.go` shape it touches no tracked file, so nothing has to be deleted before `clerk finish` and no event-name guard sees it. `kCGWindowName` stays "(untitled)" without screen-recording permission; `kCGWindowOwnerName` does not.
- Apply when: verifying a desktop story's claim about a window, a Dock tile, an app-switcher entry or a Finder icon

## Objective-C in a cgo preamble is compiled as C and fails on the first @class
- Type: constraint
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: Putting `#import <AppKit/AppKit.h>` and ObjC bodies inside the `/* */` preamble of a Go file fails with `NSObjCRuntime.h:617:1: error: expected identifier or '('` at `@class NSString, Protocol;`, followed by `could not determine what C.<fn> refers to` — cgo compiles the preamble as C, never as Objective-C. Split it: declarations in a `.h`, bodies in a `.m` beside the Go file, and let the preamble hold only `#include "probe.h"` plus the `#cgo LDFLAGS: -framework ...` line. The `.m` is picked up automatically by the go build of that directory. Cast CoreFoundation values with `(__bridge NSDictionary *)` under ARC-less compilation or the frameworks will not type-check.
- Apply when: writing any cgo that calls AppKit, CoreGraphics or another Objective-C framework

## A criterion satisfied in prose is unguarded until something reads the prose
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: us-004-attempt-progress
- Learning: US-007's criterion "The README documents that step — Open Anyway, or `xattr -dr com.apple.quarantine` — and explains why it appears" was delivered in full and guarded by nothing: deleting the entire Gatekeeper section from README.md left every suite green, and the breakdown had classed the task "Testable: No — prose", which is true of the wording and false of the artefact. US-004 attempt-progress repeated it: its breakdown classed the AI guide task (site/content/docs/ai.md) as prose again, and audit round 1 raised it. Prose contains tokens that are not prose — a command, a path, a flag, a menu or button label — so assert those: internal/desktop/ai_guide_test.go checks that the guide quotes each label as ai-chat.js and ai-panel.js write it, which fails when a label is renamed on either side and leaves the sentences free to improve.
- Apply when: closing a story criterion whose deliverable is documentation, or writing a task that declares itself untestable because it is prose, such as a section of site/content/docs
## A guard over a copy chain must pin the source, not only the destination
- Type: recurring-finding
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: The bundle guard compared `build:desktop`'s `-o` name against `CFBundleExecutable`, and the `Contents/MacOS/` destination name against `CFBundleExecutable` — and never read the `cp` line's *source*, so the chain was broken in the middle. Mutation confirmed it: `cp ./bin/emod ./bin/emod.app/Contents/MacOS/emod-desktop` bundles the CLI binary under the desktop binary's name with every subtest green, and deleting `deps: build:desktop` leaves the task bundling whatever `./bin` happens to hold. Two assertions that each pin one end to a third value do not compose into a chain. Pin every hop, and for a task that consumes another task's output pin the dependency too. The same shape caught the codesign step, whose assertion named neither its target nor its position, so a signature retargeted at the executable or moved above the copies it seals both stayed green.
- Apply when: guarding a build recipe that renames or copies an artefact through more than one step, or asserting that a step happened without asserting what it acted on

## PIPESTATUS is a bash-ism, and an empty clerk_exit refuses the receipt
- Type: constraint
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: The suite step's documented capture, `<cmd> 2>&1 | tee log; echo "clerk_exit=${PIPESTATUS[0]}" >> log`, writes a bare `clerk_exit=` under this session's zsh — the array is `$pipestatus` and it is 1-indexed — and `clerk receipt` then refuses, correctly, because nothing behind the claim says the suite passed. The whole `task test` run (~3 minutes) is paid twice. Drop the pipe instead: `mise exec -- task test >| log 2>&1; echo "clerk_exit=$?" >> log` makes `$?` the task's own status in either shell, and `>|` is already required here because noclobber refuses a plain `>` onto a path that exists.
- Apply when: capturing a suite run for clerk receipt, or copying any ${PIPESTATUS[n]} idiom into this session

## git stash pop on a clean tree pops somebody else's stash
- Type: constraint
- Recorded: 2026-09-08
- Observed: us-007-install-and-run-a-packaged-app-on-macos
- Learning: `git stash -u` saves nothing when the tree is already clean and exits 0 with "No local changes to save", so a later `git stash pop` in the same command targets whatever entry was already at `stash@{0}` — which in this repo is another session's `autostash`, since every worktree of one repo shares a stash stack. The pop conflicted in `tasks/learnings.md` and left `UU` in the index; only the conflict saved it, because a clean pop would have silently applied another run's work and then dropped the entry. Never pair `stash`/`stash pop` around a temporary checkout: use `git worktree add --detach <sha>` and build there instead. Two riders on that. A throwaway worktree cannot build `cmd/emod` or run the `test:unit` set until `internal/frontend/generated/` exists — `internal/frontend/embed.go` has `//go:embed generated/*` and those artefacts are gitignored — so `go test -tags unit` fails 4 packages with `pattern generated/*: no matching files found` in any fresh clone or detached worktree; measured at the base commit as well, so it is a property of the repo rather than of a branch, and CI only escapes it because `task build` (which deps on `build:wasm`) runs before `task test:unit`. Copy the directory in from the main checkout, or run `task build:wasm` first. And a before/after byte comparison must assert each render *succeeded*: comparing two CLI usage errors reports IDENTICAL and proves nothing, which is exactly what a wrong flag name produced here.
- Apply when: rendering or building at a second commit to compare against the current one, writing any command that stashes, or running a Go suite in a fresh worktree

## An OS-initiated open arrives before the page exists, so the shell holds it and the page takes it
- Type: pattern
- Recorded: 2026-09-09
- Observed: task 2 — us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: events.Common.ApplicationOpenedWithFile fires on a launch the system started to open a file, which is before the webview has loaded and before platform.desktop.js has subscribed — window.EmitEvent then reaches nobody, and ExecJS's pendingJS queue may replay it later, so the same request can arrive twice or not at all. The shape that works is desktop.OpenRequests: the shell Holds the path and emits a bare nudge carrying no data, and the page Takes it at initialState and again on the event. Nothing records whether a page is listening, because Cmd+R reloads the page while the shell lives for the whole process, so such a record is wrong in exactly the window where the file is lost. A Take that answers nothing must claim no gesture number, or it supersedes the take holding the file.
- Apply when: adding any entry point the operating system drives in cmd/emod-desktop — an open-with, a URL scheme, a service — or wondering why a file double-clicked on a cold launch never appears

## A prose guard's tokens must be unique to the paragraph it guards
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 6 — us-004-view-automation-specs
- Learning: Asserting README tokens over the whole file is not enough once a second paragraph uses the same words: a guard requiring Save, Discard and Cancel passed with the double-click paragraph deleted, because the drop paragraph already named all three, and 'double-click' matched inside 'double-clickable'. Extract the paragraph first — captureIn over a regexp anchored on its opening — and assert the tokens inside that. Check uniqueness with grep -c before choosing a token, and prefer one read out of the code it describes (the button labels come from UNSAVED_EDIT_OUTCOMES) so a rename on either side reddens. Inside the paragraph, a token can still name two items: the data paragraph of emod ai specs says 'its description' for the slice and for each declaration of another slice, so require.Contains passed with either one deleted. Choose a token for each item that occurs once, and assert strings.Count equal to 1. A token also cannot see the polarity of its sentence: in us-004-view-automation-specs the token 'the view that an automation reads' came from a sentence that says what a call does not send, and the guard passed with the sentence turned to say that the call sends it. Assert such a sentence with its negation in the token, for example 'it holds no declaration of the view'.
- Apply when: writing or reviewing a guard over README or docs prose, especially in a section that already documents a similar behaviour, a paragraph that lists items of the same kind, or a sentence that says what a call does not send
## openNamedBy calls its namer before attaching the catch, so a synchronous throw escapes
- Type: constraint
- Recorded: 2026-09-09
- Observed: task 2 — us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: internal/frontend/desktop/platform.desktop.js's openNamedBy is name().catch(...), so name() runs before the handler exists: throwing inside it leaves the caller instead of reaching the viewer as an {error} envelope, and under vitest the rejection surfaces as the listener's own failure. Return Promise.reject(err) instead. Every existing caller happens to return a promise, which is why this only appears when a new caller reports a failure it already holds.
- Apply when: adding a caller of openNamedBy that reports an error it already has, rather than one it discovers inside a promise chain

## A criterion phrased as a category needs a guard that reads every route, not the two you thought of
- Type: convention
- Recorded: 2026-09-09
- Observed: task 1 — us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: US-008 states 'the association does not take .json files away from other applications' as a category, and the breakdown turned it into two mechanisms — LSHandlerRank Alternate on the document type, and the exported type tagging only emod. UTImportedTypeDeclarations is a third route that neither assertion reads, so a plist growing one would claim .json with both still green; it was found at match-request, not by any audit lens. The guard that matches the criterion walks the whole decoded plist and requires every public.filename-extension tag it finds anywhere to be exactly the extensions the app owns.
- Apply when: decomposing a criterion that forbids an outcome rather than naming a mechanism — 'does not take X away', 'never affects Y' — or reviewing a guard that enumerates the ways it knows about

## recent-files.json is the cheap oracle for what the desktop window actually rendered
- Type: convention
- Recorded: 2026-09-09
- Observed: task 2 — us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: screencapture and osascript are both refused from this harness, so nothing can look at the desktop window — but the viewer records a file into the recent list only inside renderPanelSource's resolved branch, from the same object it assigns to store.currentFile. So the list appearing on disk proves the model parsed, rendered and became the save target, for any entry point, with no probe and no build beyond the packaged app. Back up ~/Library/Application Support/emod/recent-files.json first and restore it after: it is the user's real list. To close the save-target claim properly, a probe.js that edits the panel and calls Events.Emit('file:save-requested') round-trips through Go and writes the file, so the bytes on disk are the assertion.
- Apply when: verifying that a desktop entry point rendered a model or set the save target, or planning the verification of any cmd/emod-desktop story

## clerk audit run must not be piped, and its review fan-out needs about two gigabytes free
- Type: constraint
- Recorded: 2026-09-09
- Observed: us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: Piping clerk audit run into head kills the round: progress goes to stderr, so a 2>&1 | head closes the pipe and the next write raises BrokenPipeError out of the renderer, and the runner dies mid-review leaving its agents orphaned — they then hold the memory that OOM-kills the next attempt. That cascade cost 63 minutes across three dead rounds here. Redirect to a file and read the file. The review phase also spawns eight agents at roughly 265 MB each, so check vm_stat first on a loaded machine. But the larger cost was the waiting, not the deaths: the deaths took 2m20 and the remaining hour went on a Monitor whose emitted line carried free memory, so nearly every 20-second poll became a notification and a turn — and the backgrounded run already notifies on exit, so no monitor was needed at all.
- Apply when: launching or resuming clerk audit run, diagnosing a round that reports zero reviews, or deciding how to wait for any long background command
## An OS-integration task is high certainty when the OS can be read back, whatever the repo has never done
- Type: convention
- Recorded: 2026-09-09
- Observed: task 1 — us-008-open-a-model-by-double-clicking-it-in-the-file-manager
- Learning: US-008's task 1 was planned LOW on the grounds that no declaration in this repo had ever reached LaunchServices, and it landed first try with a clean lint — as did every other task in the story. What retired the risk was not precedent but a reader: mdls -name kMDItemContentType, lsregister -u/-f and a scratchpad CGO probe over NSWorkspace give a before-and-after on the real database, so each plist key could be measured rather than guessed, and LSHandlerRank Alternate was confirmed to leave the .json default alone instead of being hoped about. This sharpens the existing rule that certainty tracks whether the mechanism is decided: for work whose behaviour lives in the OS, the mechanism counts as decided once you can name the command that reads the outcome back. Plan the read, then assess.
- Apply when: assessing certainty for a task that declares something to the operating system — a file association, a URL scheme, a service registration — or deciding whether a repo having never done it before is itself a reason to pause

## A host failure claims a render number without drawing, so a render that stands down on a moved number drops the user's edits
- Type: constraint
- Recorded: 2026-09-11
- Observed: task 4 — us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: reportHostFailure (viewer.js) runs latestRender++ to stop an older render painting over its reason, and draws nothing. A timer-started revalidation that skipped whenever latestRender had moved, and a render whose answer was dropped as overtaken, both left typed text unchecked after a refused drop, an unreadable or empty file, or a failed open; three audit rounds found three such windows (during the pause, during the revalidation's parse, during a Render click's parse). What holds: skip only text the pipeline already answered for (checkedSource), and have any non-opening render that is overtaken revalidate once rendersSettled() resolves.
- Apply when: adding a render the user did not start in internal/frontend (a timer, a watcher, a revalidation), or deciding what a render overtaken by a later claim should do

## A timer the viewer arms outlives the vitest test that armed it
- Type: pattern
- Recorded: 2026-09-11
- Observed: task 4 — us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: viewer.test.js drives every test through a fresh init() against one shared platform mock, so a debounced setTimeout left pending by a test that typed into the panel fired in the next test, calling parseEmod and consuming answers that test had queued; it showed as a failure only in the full-file run. The suite now wraps globalThis.setTimeout to record handles and clears them in afterEach; fake timers are no answer because flush() and the platform's dynamic import lean on the real event loop.
- Apply when: adding any setTimeout-driven behaviour to internal/frontend/static, or a viewer test that passes alone and fails in the full file

## An e2e-viewer test must open the data panel before filling the source, and type emod comments with #
- Type: convention
- Recorded: 2026-09-11
- Observed: us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: Since US-009 the collapsed data panel hides its body (display:none) rather than sliding off, so Playwright's fill on #source-input times out with 'element is not visible' after any render has collapsed it; click #data-panel-header first. And emod comments start with #: a test that types a // line puts a lexer error in the source and the stale mark never clears.
- Apply when: writing an e2e-viewer test that edits the source panel after a render, or typing text into it to exercise revalidation

## clerk land read integrate as off despite --integrate in the request, then refused a second land
- Type: constraint
- Recorded: 2026-11-02
- Observed: us-013-external-file-changes
- Learning: Bare clerk land reads only the repo's integrate setting: in us-009 and again in us-013, facts.flags said integrate true with source request, land answered integrate_source default, archived the breakdown and moved the run to learn, after which land refused to run again. Run clerk land --integrate whenever facts.flags.integrate is true; once it has slipped, fast-forward by hand (git switch main; git merge --ff-only <branch>) and then git branch -d <branch>, which is what clerk step asks for before learn.
- Apply when: landing an implement run whose request carries --integrate, or any run whose facts.flags.integrate is true
## clerk fixup replay squashes fixup! commits but leaves amend! rewords in place
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 6
- Learning: A git commit --fixup=reword:<sha> made to correct a task commit's message survives clerk fixup replay, which reports nothing to replay. On git 2.44 or later, git rebase --autosquash <base> folds it with no -i, which this harness refuses; the tree hash stays the same, so the suite receipt still stands. Write the reword message with GIT_EDITOR='/bin/cp -f <file>' and a first line 'amend! <subject>'.
- Apply when: rewording a task commit's message on a run branch after audit fixups made it inaccurate
## Claude Code's low-memory guard stops a background audit run; a nohup-detached runner survives it
- Type: constraint
- Recorded: 2026-09-11
- Observed: us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: Round 1 launched with run_in_background was stopped mid-review with 'the system is running low on memory' (a Claude Code decision, not the OS); a bare clerk audit run resumed only the unfinished agents. Detached with nohup … & disown, later rounds survived the same pressure while the lightweight until-loop waiting on pgrep 'clerk-audit ru[n]' was itself stopped once and had to be re-armed. When the account's session limit hits mid-round, refuters fail with 'no usable reply', a resumed run goes straight to report, and those findings arrive marked NOT EXECUTED.
- Apply when: launching or waiting on clerk audit run on a machine running other Claude sessions, or reading a round whose refuters failed on the session limit

## A render nobody asked for is low certainty for the audit, not the build
- Type: convention
- Recorded: 2026-09-11
- Observed: task 4 — us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: US-009's timer-driven revalidation was assessed low certainty and went green first try with a clean lint, then each of three audit rounds upheld a medium runtime defect in its ordering against opens, saves and host failures. The assessment named the right risk and the wrong place for it: plan such a task for two or three audit rounds and enumerate every claim a render can lose to (open, Render click, host failure, save) before building, rather than pausing its build.
- Apply when: assessing certainty, gears or the audit budget for a task that adds a render not started by a user gesture in internal/frontend

## A desktop story's change to internal/frontend ships to the web viewer too, and the user reads 'keeps working exactly as today' as nothing stops working
- Type: convention
- Recorded: 2026-09-11
- Observed: us-009-edit-source-in-the-app-and-see-diagnostics-as-you-type
- Learning: US-009 asked for the desktop app's source panel to revalidate as you type; the frontend is one copy, so the web viewer and emod diagram --serve changed with it (live revalidation, Render keeping a stale diagram, a restacked bottom dock), against the story goal that the web viewer keep 'working exactly as they do today'. At match-request the user chose all three distributions, citing the non-goal that canvas features stay available everywhere. Decide the distribution explicitly in the breakdown and put the goal tension to the user there, not at landing.
- Apply when: decomposing a user-stories/emod-desktop.md story whose behaviour lands in internal/frontend/static

## Chromium reveals a focused textarea's caret only vertically, and WebKit not at all
- Type: constraint
- Recorded: 2026-10-21
- Observed: task 3 — diagnostic-source-jump
- Learning: After focus() and setSelectionRange() on a textarea, Chromium scrolls to the caret's line (it reveals the cached selection on focus) but never sideways, and WebKit, the desktop app's engine, scrolls in neither direction; SourcePanel.scrollToCaret sets scrollTop and scrollLeft itself for that reason. The e2e config runs Chromium only, so a caret-scroll test passes there with the scroll code deleted unless it first moves the panel's scroll and selection away from the target; run the spec once under Playwright's WebKit too (npx playwright install webkit, and a temporary config that spreads playwright.config.js with a devices['Desktop Safari'] project).
- Apply when: moving or revealing a caret in the source panel, or writing an e2e test in e2e-viewer that asserts something is scrolled into view

## The source panel does not wrap, and anything level with its lines reads shared CSS variables and re-syncs on resize
- Type: constraint
- Recorded: 2026-10-21
- Observed: task 2 — diagnostic-source-jump
- Learning: #source-input is wrap=off with white-space: pre, so a line's place follows from its number: the gutter places each entry from --source-line-height, --source-padding and --source-border on #source-area, minus --source-scroll copied from the textarea's scrollTop. A textarea under the collapsed data panel reports scrollTop 0 and the browser restores its scroll on show with no scroll event, so source-panel.js also re-syncs from a ResizeObserver; without it the entries sat 6300px off their lines. Built this way the gutter was routine although the breakdown called it low certainty, and gutterOffsetFrom in e2e-viewer/tests/source-panel.spec.js is the alignment check to copy.
- Apply when: changing the source panel's font, padding, line height or wrapping, or adding a layer level with its lines, such as US-012's highlighting

## A criterion about what the user sees in colour needs a computed-style assertion, not an attribute one
- Type: recurring-finding
- Recorded: 2026-10-21
- Observed: task 2 — diagnostic-source-jump
- Learning: US-010's criterion 'visually distinguishing error, warning, and info severities' was planned and tested through a data-severity attribute, which stays green when the CSS rule that colours it breaks; match-request had to add an e2e check that each gutter entry's computed colour equals its severity pill's and that the two severities differ. When a breakdown turns a visual criterion into a class or attribute assertion, give the same task a real-browser getComputedStyle assertion.
- Apply when: decomposing or closing a criterion that says something in the viewer is shown, coloured or told apart visually

## Diagnostic columns count grapheme clusters, except a flow entry's, which counts bytes
- Type: constraint
- Recorded: 2026-10-21
- Observed: task 3 — diagnostic-source-jump
- Learning: internal/lexer is gone: positions come from HCL, whose columns count grapheme clusters from 1 (an accent with a combining mark, or a ZWJ emoji, is one column), except a flow entry's name column, which internal/parser/parser.go takes from strings.Index, a byte index. A JavaScript caret offset counts UTF-16 units, so the viewer converts a column with Intl.Segmenter (offsetOf in static/source-panel.js), built when it is used because a browser without it would otherwise fail to load the module.
- Apply when: turning a diagnostic's line and column into a position in text (the viewer, the LSP, an editor), or fixing the flow-entry column in internal/parser

## HCL answers an unfinished value as unknown with no error, so every parser reader checks IsKnown
- Type: constraint
- Recorded: 2026-11-01
- Observed: task 1 — source-syntax-highlighting
- Learning: For an unfinished header or attribute (emod = -, description = "a ${}"), Value(nil) answers an unknown value and no diagnostic, and once one unfinished interpolation puts HCL in recovery, later payload values reach internal/parser the same way. AsString, AsBigFloat and True panic on it, which stopped emod lsp, the pipeline and the source panel's tokenize; the version, text, source and literal readers now reject !value.IsKnown() with their usual message.
- Apply when: adding or changing code in internal/parser that evaluates an HCL expression with Value(nil) and reads the result

## Fuzz Go code the source panel runs on every keystroke, and keep the failing input
- Type: pattern
- Recorded: 2026-11-01
- Observed: task 1 — source-syntax-highlighting
- Learning: A short go test -fuzz of lsp.GetTokens seeded with examples/*.emod, asserting no panic and ordered non-empty tokens, found two defects that the tests and three audit rounds missed: the emod = - parser panic and a bare label (context A{}) that put a construct colour on the next token. A failure can take minutes to find again, so copy testdata/fuzz/<Fuzz>/ out before removing the probe file.
- Apply when: adding or changing Go code that the viewer runs on unfinished source as it is typed: tokenize, parse, revalidate

## A Playwright fill of the largest example fires 657 input events
- Type: constraint
- Recorded: 2026-11-01
- Observed: task 4 — source-syntax-highlighting
- Learning: Filling examples/all_patterns.emod into #source-input with Playwright fires one input event per line. Work that the panel's input or source:changed event sends to the WebAssembly worker must keep one request open and ask for the newest text when it settles: one tokenize request per event queued about 12 s of work ahead of the parse, and every e2e test that fills the largest example hung on Parsing.
- Apply when: adding work to the source panel's input or source:changed event that calls the Go core, or diagnosing an e2e test that stays on Parsing after a fill

## Check a layer drawn level with the source panel by comparing screenshots, not Range rects
- Type: convention
- Recorded: 2026-11-01
- Observed: task 3 — source-syntax-highlighting
- Learning: WebKit rounds Range.getBoundingClientRect to whole pixels, so a canvas-measured place misses by more than 1 px there even when the layer is exact. drawnOffset in e2e-viewer/tests/source-panel.spec.js screenshots the panel once with only the textarea's text and once with only the drawn text, decodes both through a canvas in the page, and requires a best shift of at most 1 px with at most 15% of dark pixels differing, because Chromium places a coloured span a fraction of a pixel off. Hide a layer with a transparent colour, not visibility: WebKit draws a colour emoji in transparent text.
- Apply when: verifying that anything drawn under or over the source panel lines up with its text, in Chromium or WebKit

## Playwright's WebKit matches forced-colors without forcing colours
- Type: constraint
- Recorded: 2026-11-01
- Observed: source-syntax-highlighting
- Learning: Under page.emulateMedia({ forcedColors: 'active' }) WebKit matches the media query but keeps author colours, so a textarea whose text is color: transparent stays invisible; the forced-colors rule in viewer.html hides the source colours and sets the textarea's colour to CanvasText, and only WebKit fails without the second part.
- Apply when: writing CSS or a browser test for forced-colours mode in the viewer

## Moving colours across an edit of the source panel is routine with a common start and end
- Type: convention
- Recorded: 2026-11-01
- Observed: task 5 — source-syntax-highlighting
- Learning: Keeping ranges on the panel's text while it is typed needs only the common prefix and suffix of the old and new text: a range wholly outside the edited stretch moves by the change in length, a range the edit falls strictly inside grows over it, and any other is dropped. Bound the common end by the common start, or a typed character that repeats its neighbour moves a range off its characters. US-012 planned this low certainty and it built clean in one attempt.
- Apply when: assessing certainty for a task that keeps colours, marks or other ranges on the source panel's text while it is edited

## A seam operation that follows ec9a239 stays routine; a design check's rename refuses the next clerk finish
- Type: recurring-finding
- Recorded: 2026-11-01
- Observed: task 2 — source-syntax-highlighting
- Learning: US-012's tokenizeEmod task was planned high certainty and was: its two refusals were clerk finish's design gate, which reads every type on the branch, flagging types that a design check had renamed in task 1 (semanticName to semanticDecl). Record the new name with clerk design note before the next finish, and point its design check at the earlier one.
- Apply when: fixing a design-check finding that renames or merges a type while later tasks are still open, or assessing certainty for a task that adds a platform seam operation

## Audit renames that cross task commits fold into the tip, named in its message
- Type: recurring-finding
- Recorded: 2026-11-01
- Observed: task 4 — source-syntax-highlighting
- Learning: A seam operation's tests share internal/pipeline/pipeline_test.go across tasks (the entry point, then the key guard), and the frontend tasks share viewer.test.js and e2e-viewer/tests/source-panel.spec.js, so clerk fixup mark could not pick a commit, and a fold split between two tasks conflicted in replay. Folding such renames into the tip kept every commit building; the run verifier then asks the tip message to name the earlier tasks' code it changes.
- Apply when: folding audit fixes on a branch whose tasks share test files, or drawing task boundaries for a story that adds a seam operation and its viewer caller

## An editor colours emod with its own HCL grammar plus emod lsp's semantic tokens
- Type: constraint
- Recorded: 2026-11-01
- Observed: task 1 — source-syntax-highlighting
- Learning: Since commit 79a28f8 the repo has no grammar of its own. lsp.GetTokens gives the viewer an editor's categories: for HCL it follows nvim-treesitter's queries/hcl/highlights.scm at 692b051 (a top-level block type is keyword, a nested one is type), and for a declared construct's quoted name the lsp.type.<type> from GetSemanticTokens' own walk. Anything in the viewer that must colour like an editor reads categories from it rather than restating them.
- Apply when: planning or building anything in the viewer or the desktop app that must colour emod source as an editor does

## A stat-polled file watch trusts a size-and-time match only a coarse time step away from the write, on both sides
- Type: pattern
- Recorded: 2026-11-02
- Observed: task 1 — us-013-external-file-changes
- Learning: internal/desktop.OpenFileWatch polls the open file's path once a second and compares identity, size and modification time with the last report; that is cheaper and wider than fsnotify, whose kqueue backend holds one descriptor per file in a watched directory and which sees nothing on network mounts. The comparison is only sound with git's racy-clean rule: a match proves nothing while the report that recorded it came less than coarsestTimeStep (2 s, FAT) from the modification time, before or after it, and two audit rounds each found a same-size write lost on one side of that window. Missing needs two checks in a row, for editors that rename the original away before writing.
- Apply when: planning or changing anything in cmd/emod-desktop or internal/desktop that watches a file on disk, or comparing os.FileInfo values to decide whether a file was written

## A watch leaf whose fixture was written just now passes without the behaviour it names
- Type: recurring-finding
- Recorded: 2026-11-02
- Observed: task 1 — us-013-external-file-changes
- Learning: Under the racy-clean rule a file written by the test is inside the coarse time step, so the next check reports a change whether or not the code under test saw a write, and four OpenFileWatch leaves passed with their behaviour removed until the audit's mutants showed it. Write fixtures with writeOldFile (modification time an hour back) wherever a later check must stay quiet, and set times explicitly with setModTime where the leaf is about the step itself.
- Apply when: writing or reviewing a leaf in internal/desktop/open_file_watch_test.go, or any test of code that compares modification times

## An in-place redraw closes the field editor unless it reads it before and restores it after
- Type: constraint
- Recorded: 2026-11-02
- Observed: task 3 — us-013-external-file-changes
- Learning: renderDiagram's before-render hook hides #detail-panel, so any redrawInPlace that does not wrap itself in UI.readFieldEditor and UI.restoreFieldEditor drops the field editor the user is typing in, with its unblurred text and unnamed rows; a reload from disk did exactly that until round two. renderPanelSource's in-place branch and writeAppliedSource both wrap it now; a new in-place redraw must too.
- Apply when: adding a redraw of the diagram in internal/frontend/static/viewer.js that keeps the model rather than opening one

## A question raised from the guard queue can still lose the open file to a save already in flight
- Type: recurring-finding
- Recorded: 2026-11-02
- Observed: task 4 — us-013-external-file-changes
- Learning: The keep-or-reload question takes a turn on guardQueue and queues later saves behind its answer, which reads as nothing being able to replace store.currentFile while it is on screen; but a Save As that started during the change's read is already past saveQueue and adopts its new file while the question is up, so an answer acting on the captured file reverted that adoption. Every act that follows a question must re-check store.currentFile against the file it asked about.
- Apply when: adding a question the viewer asks the user and then acts on, or claiming that nothing can change the open file while something waits

## A CGO probe can answer an NSAlert by its button titles, but must cancel an NSSavePanel through the panel
- Type: convention
- Recorded: 2026-11-02
- Observed: task 5 — us-013-external-file-changes
- Learning: Dialogs.Question shows an NSAlert whose NSButtons are in the app's own view tree, so a probe_darwin.go goroutine can find them by title under [NSApp windows] and their attachedSheet and call performClick:; Return is bound to the IsDefault button and Escape only to a button that has IsCancel alone. An NSSavePanel draws its buttons in another process, so a search for 'Cancel' finds nothing and the panel holds the viewer's save queue open; find the window that isKindOfClass NSSavePanel and call [panel cancel:nil].
- Apply when: verifying a desktop flow that raises a native question or a save or open panel, with a probe in cmd/emod-desktop

## An audit test in a file no task commit touched still folds, by git and not by clerk fixup
- Type: convention
- Recorded: 2026-11-06
- Observed: llm-foundation
- Learning: clerk fixup mark refuses a file that no commit in base..HEAD touches ('untouched'), and it cannot stage a deleted file at all ('pathspec did not match'). In both cases stage the change by hand (git add, or git rm for a deletion) and commit it as 'fixup! <task subject>'; GIT_SEQUENCE_EDITOR=: git rebase -i --autosquash <base> folds it all the same. Split such a file's additions into one fixup per task first. The same rebase with an exec git commit --amend -F <file> line after a task's pick rewrites a message an audit fold made untrue.
- Apply when: folding audit fixes when clerk fixup mark answers untouched or cannot stage a deletion, or a fold leaves a task's commit message describing code it no longer has
## On Linux ~/.config/emod is the desktop app's folder, so a CLI config file lives inside it
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 9 — llm-foundation
- Learning: emod-desktop keeps recent-files.json in os.UserConfigDir()/emod, which on Linux without XDG_CONFIG_HOME is ~/.config/emod, so a file at that path cannot exist there and reading it fails with 'is a directory'. The AI settings therefore live at ~/.config/emod/config (config.Load); the story text 'an ~/.config/emod file' was wrong for Linux.
- Apply when: planning or adding any file the CLI reads or writes under ~/.config, or a story that names ~/.config/emod as a file

## The repair loop replays blank answers, so every llm.Model adapter must send blank content as non-blank text
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 8 — llm-foundation
- Learning: repair.Generate sends the model's answer back as an assistant turn as it is, and an answer can be empty. The Anthropic Messages API rejects an empty or whitespace-only text block, so bedrock.toMessageParams sends '(empty)' in its place; a new adapter, such as the proposed OpenAI-compatible one, needs the same guard in its own wire format.
- Apply when: adding or changing an llm.Model adapter, or changing what repair.Generate replays to the model

## emod ai runs end to end offline through --ai-endpoint pointed at an httptest server
- Type: pattern
- Recorded: 2026-11-06
- Observed: task 10 — llm-foundation
- Learning: bedrockGateway in internal/cli/ai_test.go is an httptest server that answers Messages API calls. With EMOD_AI_ENDPOINT or --ai-endpoint set to its URL and fake AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY, the real Bedrock Mantle adapter signs with SigV4 and calls it over plain http, so the flags, config, adapter, repair loop and output all run with no network, and each request body and Authorization header is recorded for assertions.
- Apply when: testing an AI command or feature through the CLI, or tempted to check adapter wiring with a live call

## Tests that pin the wording or layout of a prompt are raised as change detectors
- Type: recurring-finding
- Recorded: 2026-11-06
- Observed: task 8 — llm-foundation
- Learning: Three audit rounds raised tests that matched the repair feedback's sentences, then its line layout, then the smoke prompt's literal names. Assert what reaches the model instead: each diagnostic.String() is in the feedback, and the user turn names none of the example names read from the system prompt; accept the mutants on the wording itself with that reason.
- Apply when: writing a test for text that a model reads: a system prompt, a user prompt, or repair feedback

## task build:wasm cannot show that the WASM build excludes the provider SDK
- Type: constraint
- Recorded: 2026-11-06
- Observed: mcp-check-draft
- Learning: The Anthropic Go SDK compiles for GOOS=js GOARCH=wasm, so a green build:wasm says nothing about what the WASM binary links. The import walk with go/build is in internal/test (ImportsReachedFrom, RequireNoneWithPrefix, PackagesImporting), and each package keeps the guard of its own boundary: internal/llm/isolation_test.go for the AI packages and the provider SDK, internal/mcp/isolation_test.go for the MCP server and the MCP SDK. Add a new boundary as a guard in the package that owns it, and prove it with a probe file that adds the forbidden import.
- Apply when: planning or checking a criterion that a build or package stays free of a dependency

## emod reports AI usage in tokens, with no price
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 7 — llm-foundation
- Learning: On 2026-11-06 the user removed the price estimate from emod ai for simplicity, and internal/llm/cost is gone, after the bedrock-cost tool's table turned out to price every Opus model at the old 15/75 rate. The two cost criteria of US-008 stay unticked on purpose.
- Apply when: planning a story or task that reports what an AI run costs, or reading US-008 in user-stories/ai/00-llm-foundation.md

## A criterion that needs the user's cloud credentials cannot be closed by a run
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 10 — llm-foundation
- Learning: US-010's 'makes one real round-trip' needs the user's AWS credentials and spends money, so the run could only prove it offline through a local gateway and left the criterion unticked. Write such a check in the breakdown as a manual step for the user, with the exact command, not as a criterion that a task closes.
- Apply when: decomposing a story whose criterion needs a live call to Bedrock or another paid or credentialed service

## Another session's uncommitted edits in an in-place checkout: stash only their paths, pop after landing
- Type: pattern
- Recorded: 2026-11-06
- Observed: llm-foundation
- Learning: With --in-place, other sessions edit the same checkout, and their uncommitted files make clerk audit round, fixup replay and land refuse. Coordinate through ListAgents and SendMessage until that session says its files are final, then run git stash push -u -- <their paths>, note the stash SHA, land, and pop that SHA; never stash while its agents still write.
- Apply when: a run finds files it did not write dirty in the tree mid-run, especially in an in-place run

## A diagnostic record has `rule` only when a rule name goes with it
- Type: constraint
- Recorded: 2026-11-06
- Observed: mcp-check-draft
- Learning: The records of `emod validate --format json`, `emod lint --format json` and `emod_check` are one type, `diagnostic.Record`, and its `rule` key is omitempty: parse errors and most validator errors have no `rule` key. A story criterion that lists `rule` as a field of every record contradicts a criterion that asks for the same records as the CLI; US-001 of user-stories/mcp-server.md had both until AC2 was reworded.
- Apply when: writing or decomposing a story that returns diagnostics as JSON records (an MCP tool, an export, a new --format json), or asserting the keys of such a record

## An MCP tool over the go-sdk typed AddTool is routine, not low certainty
- Type: convention
- Recorded: 2026-11-07
- Observed: mcp-diagram
- Learning: internal/mcp/server.go registers a tool with sdk.AddTool over an input struct and an output struct: the SDK infers the input schema (a field without omitempty is required), returns a schema failure such as a missing argument as an isError result, puts the output in structuredContent and writes the same JSON, with sorted keys, into the text block. A pointer field, which tells an absent input from an empty one, infers the type ["null","string"], so emod_check gives AddTool its own jsonschema.Schema (sourceSchema) with plain string types and additionalProperties false. An enum with a default in a hand-made input schema (formatSchema for format, diagramSchema for style) is checked and filled by the SDK before the handler runs, so an unknown value gets an isError result that lists the values, and the handler needs no fallback; its parse error for a bad value is unreachable. The SDK writes that text block with json.Marshal, which escapes < > and & as \u003c, so a tool whose text holds them (a rule description, a slice name) returns its own text block through Server.jsonResult, which turns the escape off; the SDK keeps given content and still fills structuredContent. A tool that stops on a parse error (emod_slices_list) has Out any, returns parseDiagnostics or its own result through Server.structuredResult, and sets OutputSchema to oneOf[its result, parseDiagnostics](), because with Out any the SDK advertises and checks no output schema. For a resource, the SDK fills an empty URI and MIMEType of each ResourceContents from the request and the Resource, so a handler sets only Text. internal/mcp/server_test.go drives the server through an sdk client over io.Pipe (connect, connectAt with a root, callTool). Keep the output an object for hosts on older protocol versions, and pass ServerOptions with an empty Capabilities, because nil options advertise logging; AddResource still adds the resources capability.
- Apply when: assessing certainty for a task that adds a tool, a resource or a prompt to internal/mcp, or writing its tests

## clerk mutants runs only the unit tests, so a CLI entry needs a unit leaf beside its integration test
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 3 — mcp-check-draft
- Learning: A command entry in internal/cli/app.go that only the integration test in cmd/emod reaches leaves its Name, Usage and Action mutants alive, because clerk mutants runs the unit-tagged tests. internal/cli/mcp_test.go kills them with a help-line regexp and one stdio exchange with os.Stdin and os.Stdout swapped for pipes, under a context deadline so that a missing server fails in seconds instead of timing out.
- Apply when: adding or changing a command in internal/cli/app.go, especially a long-running stdio command, or planning the tests of a CLI task

## emod mcp answers nothing to a pipe that closes stdin before the replies
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 3 — mcp-check-draft
- Learning: When stdin ends, the go-sdk server returns at once and drops the replies it has not written, so `printf '<requests>' | emod mcp` prints nothing even for a valid initialize. A host keeps stdin open, so this is not a defect: a smoke test must hold stdin open until the replies arrive, as `(printf ...; sleep 1) | emod mcp` or sdk.CommandTransport does.
- Apply when: smoke-testing emod mcp from a shell, or debugging an MCP exchange that returns no output

## cmd/emod/main_test.go builds emod once and drives it as an MCP host
- Type: pattern
- Recorded: 2026-11-06
- Observed: task 3 — mcp-check-draft
- Learning: The integration test in cmd/emod/main_test.go builds the binary from the working tree in TestMain, starts `emod mcp` through sdk.CommandTransport with no EMOD_AI_* variable, no provider key and an empty HOME, and compares each tool result with what the same binary prints for the CLI command. task test:integration runs with -count=1, so a changed binary cannot keep a cached pass.
- Apply when: adding an end-to-end check of emod mcp or of any emod command as a spawned process, such as the path and --root tests of US-002

## Read a caller's path under a root through os.Root, and match the root by file identity
- Type: recurring-finding
- Recorded: 2026-11-06
- Observed: task 1 — mcp-check-file
- Learning: A containment check on path text failed three audit rounds in internal/mcp/root.go: it leaked which files exist behind a link to outside, cleaned `..` before links, blocked on a named pipe, read files of any size, and refused `/` as a root, `<root>//x` and a root spelled in another letter case. internal/mcp/root.go now reads through os.Root (one relative name, no cleaning), opens with O_NONBLOCK and refuses a file that is not regular or is over 1 MiB, and maps an absolute path to the root by os.SameFile of its longest prefix. os.Root follows only relative links and keeps its escape error unexported (text "path escapes from parent"). Plan such a task as low certainty, and put each of these cases in its criteria.
- Apply when: decomposing or building any tool or command that reads, or writes, a path that a caller gives under a directory: the later MCP tools, the --allow-write mode, an import or export by path

## t.TempDir is under a link on macOS and under none on Linux CI, so a link leaf makes its own link
- Type: constraint
- Recorded: 2026-11-06
- Observed: task 1 — mcp-check-file
- Learning: On macOS t.TempDir() is under /var, a link to /private/var; CI runs the tests on ubuntu-latest, where it is under no link. A leaf that depends on that link passes for the wrong reason on one platform: in internal/mcp/root_test.go, the only pin of link resolution was the macOS /var link until round 3 added leaves that make their own link with os.Symlink. A path that compares with a root must also be built in the same spelling as the root, or the leaf tests another branch.
- Apply when: writing a test about symbolic links, path aliases or path containment, or reading a test that passes on macOS and must also prove something on Linux CI

## A guard that parses Go source reads the whole package, not the files that hold the code today
- Type: constraint
- Recorded: 2026-11-07
- Observed: mcp-lint-rules
- Learning: The rule-name guard in internal/linter/descriptions_test.go parses each non-test .go file of internal/linter and internal/validator, not linter.go and validator.go by name: the audit of mcp-lint-rules showed that a guard over named files stays green when a new rule lands in a new file. It also fails when code other than the four helpers (info, warning, errorEntry, orphanDiagnostics) sets RuleName, and when a helper has no call, so a rename cannot empty it.
- Apply when: writing a test that parses Go source with go/parser to collect names, calls or literals, or adding a lint rule in a new file of internal/linter or a rule name in internal/validator

## Text under examples/ or docs/ reaches the binary only through the Go package beside it
- Type: constraint
- Recorded: 2026-11-07
- Observed: mcp-grammar
- Learning: //go:embed takes only paths under the folder of its package, so internal/mcp cannot embed ../../examples. examples/example.go embeds the three valid examples (examples.All()) and docs/dsl_reference.go embeds docs/dsl-reference.md (docs.DSLReference), as internal/cue/embed.go embeds schema.cue. A file that another package needs at run time from an installed binary goes into one of these packages, or into a new package in its own folder, never into a read from the disk, which works in the tests only because the repository is on disk.
- Apply when: serving or printing the text of a file under examples/, docs/ or another folder outside internal/ from emod at run time: an MCP resource or prompt, a CLI command, the LSP, or the desktop app

## Moving private code out of internal/cli is not a pure move: clerk mutants owes it the tests it never had
- Type: recurring-finding
- Recorded: 2026-11-07
- Observed: task 1 — mcp-slices
- Learning: clerk mutants mutates each changed line, and a moved function is all changed lines, so a task that lifts private CLI code into a shared package owes a test for each branch the old CLI tests never reached. In US-005 the move of detectPattern and keyElementsForPattern left 42 mutants alive and 23 not covered against the unchanged CLI suite; the task needed a table of slice fixtures in internal/ast, two exact-output CLI leaves, and the removal of checks that the pattern already made true.
- Apply when: assessing certainty or planning the tests of a task that moves or lifts code between packages, especially out of internal/cli for the MCP server

## oracle.Check lints the model that the parser recovers, so parse diagnostics are not what emod validate prints
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 2 — mcp-slices
- Learning: oracle.RunParsed runs the validator and the linter on the best-effort model also when parsing failed, so for a source that does not parse emod validate --format json can add findings such as orphan-command to the parse errors. A command that stops at the parse step (slices list, glossary, fmt, slices arrange) prints only oracle.Parse diagnostics; a parity test of an MCP tool against it must compare with that command's own stderr, and a fixture must have a validator finding in its recovered part, or both lists look the same.
- Apply when: building or testing an MCP tool or CLI command that returns the parse diagnostics of a source that does not parse, or choosing the reference output of a parity test

## The JSON export fails on a payload number that a JSON number cannot hold, also for a model that the check calls clean
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4 — us-006-specs-json
- Learning: export.ExportJSON writes a spec payload number through json.Number, and canonicalNumber trims leading zeros only from the digits before '.', 'e' or 'E', so it does not trim zeros after a minus sign. The parser keeps a number expression as written, so a payload such as guests = -007 or guests = 1 + 2 gives zero diagnostics and still makes emod export --format json and emod_export fail with: cannot parse "-007" as JSON number. So the error branch after ExportJSONDiagnostics is reachable from a real source and needs a test, not an accepted mutant; internal/mcp/server_test.go has the leaf. canonicalNumber keeps 0e5 as 0e5 (us-006-specs-json). export.ExportSpecJSON of a suggested spec cannot reach the error, because an answer number is JSON number text, so internal/cli accepts the mutants of that branch.
- Apply when: accepting a mutant on an error branch after an internal/export call as unreachable, or working on number literals in spec payloads, canonicalNumber or the JSON and CUE exports
## task test runs no gofmt, so run gofmt -l on the files of a task before clerk finish
- Type: convention
- Recorded: 2026-11-07
- Observed: task 2 — mcp-export
- Learning: The suite of task test builds and tests but does not check formatting, and clerk finish lints the staged set for guideline rules, not for gofmt, so a mis-indented line from a scripted edit reached a commit in US-006 and only the commit agent saw it. Run mise exec -- gofmt -l on the changed Go files before clerk finish. internal/linter/descriptions.go and internal/lsp/transport.go are not gofmt-clean on main, from before the MCP work, so a whole-tree gofmt -l lists them too.
- Apply when: finishing a task that changes Go files, especially after a scripted or sed edit of a Go file

## A parity test of an MCP tool against the CLI cannot see a defect in the code that both call
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 2 — mcp-diagram
- Learning: When an MCP tool and its CLI command call one shared function, such as diagram.Export, ast.SliceRecords or the export functions, the binary parity leaves in cmd/emod/main_test.go compare two callers of that function and stay green when it is wrong: in US-007 a swap of the mermaid renderer in diagram.Export failed TestFormat, TestServer and the CLI tests, and no parity leaf. So a lifted or shared function needs its own tests of each case in its package, and the parity leaves only prove that the tool passes its input on as the CLI does.
- Apply when: planning the tests of an MCP tool whose CLI command shares code with it, or lifting code from internal/cli into a shared package and choosing what proves it right

## The audit shares 2000 lines of precedents, and the MCP server files spend them
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 1 — MCP fmt
- Learning: clerk audit gives the lenses at most 2000 lines of the files under patterns_to_follow, in total. At the base of US-008, internal/mcp/server.go and internal/mcp/server_test.go held about 1970 lines, so the audit held back cmd/emod/main_test.go and site/content/docs/mcp.md, and no lens compared the parity group or the docs section with its precedent.
- Apply when: writing patterns_to_follow for a task in internal/mcp or cmd/emod, or reading held_back in an audit round of an MCP tool

## A backward reference that stays after the arrange is one the arrange cannot fix, not one no order can fix
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 1 — MCP arrange
- Learning: internal/arrange moves only view slices and leaves out each reference into another container. So an item of arrange.Report.Backward is a reference between two slices that do not move, or one of a view that has no slot that turns all its references forward; another order of the process slices often fixes it. The story of US-009 and internal/cli/slices_arrange_test.go say 'no order can fix'; this run copied that wording into the tool description, a commit message and a test name, and the audit refuted the test name.
- Apply when: writing a description, a docs page, an acceptance criterion or a test name about the backward references of emod slices arrange or emod_slices_arrange

## The two all_patterns.emod fixtures start the same and arrange differently
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 2 — MCP arrange
- Learning: examples/all_patterns.emod (362 lines) and internal/parser/testdata/all_patterns.emod (147 lines) begin with the same comment and model name, but their slices differ: emod slices arrange reports 3 -> 2 backward references for the first and 2 -> 1 for the second. In US-009 the docs example quoted the start of one and the counts of the other, and no test reads site/content/docs, so only the audit found it.
- Apply when: quoting the output of a tool or command for a fixture in site/content/docs or README.md, or naming an all_patterns fixture in a test or a guard

## The go-sdk runs the tool calls of one session in parallel, so a tool that writes needs a lock
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 1 — MCP write
- Learning: go-sdk v1.8.0 dispatches each request except initialize with jsonrpc2.Async (mcp/server.go:2000-2005), so two tool calls of one session run at the same time. In US-010 two write calls passed the old-text check of Root.Replace together and left NUL bytes or lost one write, and a read in parallel with a write got the new start and the old end of a file. internal/mcp/root.go now holds a *sync.RWMutex that all copies of a Root share: Read takes RLock across the open and the copy, and Replace takes Lock across the compare and the write.
- Apply when: adding a tool, a resource or a handler in internal/mcp that writes a file or changes state that another call reads

## A leaf that says emod_fmt or emod_slices_arrange did not write needs a fixture that the tool changes
- Type: recurring-finding
- Recorded: 2026-11-07
- Observed: task 2 — MCP write
- Learning: Both tools write only when their text differs from the source, so a refusal leaf that ends with 'the file does not change' passes with the gate removed when the tool would leave the fixture as it is; the audit of US-010 raised three such leaves. cleanSource and lendingSource(borrowSlice, returnSlice, borrowedCopiesSlice) are canonical; unformattedSource and examples/error_diagnostics_test.emod are not formatted but are arranged; examples/all_patterns.emod is formatted but not arranged; unformattedLendingSource() in internal/mcp/server_test.go changes for both tools. The shape is the one of 'A leaf that pairs the feature with something independently satisfying the same rule cannot see the feature'.
- Apply when: writing a leaf of emod_fmt or emod_slices_arrange, or of a later tool that writes, whose assertion is that a file did not change

## Claude Code asks a person to approve the servers of a project .mcp.json, so claude mcp list cannot check a new entry
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 1 — MCP hosts
- Learning: claude mcp list shows a new server of the .mcp.json of the repository as 'Pending approval (run claude to approve)' until a person approves it, and the approval writes to the settings of that person, so a run must not give it. To check the entry with no approval, run claude -p --mcp-config .mcp.json --strict-mcp-config --allowedTools mcp__emod__emod_check with a short prompt; in US-011 it gave {"diagnostics":[]}. The emod on the PATH of a machine can also be an older release with no mcp command, so put a fresh build first on PATH for the check.
- Apply when: checking or changing the .mcp.json of the repository, or writing a criterion that Claude Code starts a server from a project file

## The MCP Inspector CLI takes the server command before -- and its own options after it
- Type: pattern
- Recorded: 2026-11-07
- Observed: task 2 — MCP hosts
- Learning: scripts/mcp-inspector.sh runs npx --yes @modelcontextprotocol/inspector@2.14.0 --cli <emod> mcp --root <dir> -- --method tools/list. With the server command first, everything before -- goes to the server as it is, and everything after it is for the Inspector, so a server flag such as --root cannot reach the Inspector. tools/call takes --tool-name and --tool-args-json '<object>' (no key=value coercion), resources/read takes --uri, and an isError result makes the Inspector exit with code 5. The Inspector also prints schema portability warnings, 8 of them for the output schemas of emod, which are not errors.
- Apply when: changing scripts/mcp-inspector.sh, adding a tool or a resource that task check:mcp must call, or reading its output

## A test that compares the text of a Go standard-library error depends on the Go version
- Type: constraint
- Recorded: 2026-11-07
- Observed: task 1 — MCP export
- Learning: mise.toml pins Go 1.27.3 and go.mod says go 1.25.5. The emod_export leaf for the payload number -007 required the encoding/json text 'cannot parse "-007" as JSON number', which Go 1.27 gives; Go 1.25 gives 'json: invalid number literal "-007"', so the leaf failed in a golang:1.25 container. The leaf now requires only the value, '"-007"'. Assert the part of an error that emod writes, or the value that it names, not the words of the standard library.
- Apply when: asserting on an error that wraps an error of the Go standard library (encoding/json, os, io/fs, strconv), or running the tests with a Go version other than the one of mise.toml

## A lane-diagram name is not an identity: key per-element lookups by the declaring slice
- Type: constraint
- Recorded: 2026-11-17
- Observed: task 7 — distance-copies
- Learning: Slice names repeat (the validator accepts one name in two contexts), and nameToBox in internal/diagram/svg.go holds every box under its bare name, of every kind and slice, with the last box drawn winning. A lookup keyed by slice name sent an arrow to a slice far away, and an external system named like its translation gave an arrow from a box to itself that panicked in the router (index out of range in lanePositions). Key a per-element lookup by diagram.DeclaredElement, which holds the *ast.Slice, and give a box that one owner fronts a map of its own, as externalBoxes does.
- Apply when: adding a box kind or an arrow end to internal/diagram/svg.go, or keying anything in the SVG or the diagram export by a slice name or a bare element name

## clerk mutants leaves diagram-export mutants alive that the importer round trip kills
- Type: constraint
- Recorded: 2026-11-17
- Observed: task 4 — distance-copies
- Learning: clerk mutants runs only the tests of the changed callers, and for internal/export/diagram.go that set leaves out internal/importer. Its TestApplyDiagram ('leaves a model that declares two of every kind as it was written') kills loop mutants of the diagram builder that the run reports as lived. Before you write a new export test for a lived builder mutant, apply the mutant by hand and run go test -tags unit ./internal/importer/; when it fails there, accept the row with that evidence.
- Apply when: closing a lived clerk mutants row in internal/export/diagram.go

## clerk mutants stops at its 10 minute limit on a change across several internal/diagram files
- Type: constraint
- Recorded: 2026-11-17
- Observed: distance-copies
- Learning: A run over the Go files of a lane-diagram story (svg.go, layout.go, router.go, element_copies.go, lane_positions.go and export/diagram.go) holds about 1175 mutants and stops at 10 minutes with no verdict for the rest. The kept run then stays complete:false through later --since-last-run runs, and clerk audit accept refuses until the key 'incomplete run <time>' is accepted with a reason. Run clerk mutants --since-last-run after each task and after each round of fixes, so that each run reads only the files that changed and finishes.
- Apply when: planning or running the mutation step for a change to several internal/diagram files

## Write in the criterion which reading of a per-arrow layout rule the task builds
- Type: convention
- Recorded: 2026-11-17
- Observed: task 6 — distance-copies
- Learning: The distance-copies request said 'give each arrow its own horizontal y in the space between lanes'. The breakdown kept those words, the router built 'two legs that overlap get different y', and the criterion stayed unticked until an audit finding and a question at match-request; the user chose the narrower reading, because no two lines touch and each gap stays only as tall as its overlapping legs need. The literal reading grows a gap by 6 px for each leg in it. Write the reading and its cost in the criterion when the breakdown is written, and put the choice to the user at the plan gate.
- Apply when: decomposing a request that states a layout outcome for each arrow, box or label (its own y, its own column, no overlap) in the lane SVG or the viewer

## Note an IsZero that encoding/json calls when the type is added, not when the last task trips over it
- Type: convention
- Recorded: 2026-11-18
- Observed: task 2 — us-001-trigger-reads-many-views
- Learning: clerk finish checks exported names that nothing outside the package calls only at the last task of a breakdown. jsonDiagramReads.IsZero, which encoding/json calls for the omitzero tag, came from task 2 and refused the documentation task at the end. Write clerk design note IsZero with the reason in the task that adds a method the standard library calls by name (IsZero, MarshalJSON, UnmarshalJSON, String).
- Apply when: adding a JSON value type with omitzero or a custom marshaller in internal/export or internal/importer

## Two views with one name share one diagram node for their subscription edges, so an ApplyDiagram edit can name an event the drawn view does not subscribe to
- Type: constraint
- Recorded: 2026-11-18
- Observed: us-002-trigger-box-per-slice
- Learning: The diagram document keys the view end of a subscription edge by the view name (viewIDs in internal/export/diagram.go), so the edges of two same-named views end at the last one, and diagramEdit.drawnFrom maps that id to a view that does not list the event. The at >= 0 guard in repoint.reserve is reached only that way: trigger nodes and the command end of trigger_command are keyed by slice since US-002. The test 'moving an arrow onto a list that does not name its old end saves the new name without an error' (internal/importer/diagram_edit_test.go) holds the guard; when the view end is keyed by slice too, the guard turns dead and the test must change with it.
- Apply when: removing or adding a guard in internal/importer/diagram_edit.go, accepting a mutant there as unreachable, or keying a diagram node or an edge end by a bare name

## A text edit anchored on a func line puts the new function under the doc comment of the next one
- Type: recurring-finding
- Recorded: 2026-11-18
- Observed: us-002-trigger-box-per-slice
- Learning: Three times in the screens work a new function was inserted by replacing 'func <Next>(' with the new function plus that line, which left the doc comment of <Next> above the new function: convertPositions under convertPosition's comment, triggerIDsOf under copiedEndIDs's and svgArrowEnds under svgConnections's. The commit agent caught each one. Anchor the insertion on the doc comment of the next function, or insert after the closing brace of the previous one.
- Apply when: adding a Go function with a scripted or string-replace edit next to an existing function that has a doc comment

## A criterion that says no arrow joins X to a Y of another slice covers same-named Ys, and svgArrowEnds can test it
- Type: convention
- Recorded: 2026-11-18
- Observed: us-002-trigger-box-per-slice
- Learning: US-002's breakdown left the command end of a trigger's arrow keyed by name because svgConnections reads boxes by label and cannot tell two SubmitCart boxes apart; the request read found that emod validate accepts one command name in two slices, so the story's words 'No arrow joins a trigger to a command of another slice' failed. svgArrowEnds in internal/diagram/svg_test.go gives both end boxes of each arrow with their rects, and the diagram document test can read node parents, so both writers can be tested for a same-named end.
- Apply when: decomposing a story whose criterion forbids an arrow between slices, or testing which of two same-named boxes an SVG arrow ends at

## A keyword retired surface by surface leaves tests that feed the AST the field, and the last task deletes them
- Type: pattern
- Recorded: 2026-11-18
- Observed: us-003-retire-actor
- Learning: US-003 retired actor in seven steps: each surface stopped reading Model.Actors and Trigger.Actor while the AST still had them (diagrams, glossary, LSP, exports), then a sweep removed actor from every model, then the diagram document, importer and viewer, and last the parser rejected it and the AST fields went. The surface steps proved each surface with a test that put an actor in the AST and asserted it was not shown. When the fields went, those tests lost their input and became duplicates with names that no longer held; the last task deleted seven of them and renamed the rest. Plan that deletion into the task that removes the field.
- Apply when: decomposing a story that retires or renames a DSL keyword or an AST field in steps, such as US-004 retiring trigger for screen and shows

## A sweep that removes lines from shared fixtures moves the line numbers that tests assert below them
- Type: pattern
- Recorded: 2026-11-18
- Observed: us-003-retire-actor
- Learning: Removing the actor block and attribute lines from internal/test/fixtures.go, examples/ and inline test models broke about 40 tests in internal/cli, internal/query, internal/oracle, internal/mcp and internal/export that assert a line number. Three scripted fixes handled them: for a failing require.Equal on text, replace the expected literal with the actual one when the two differ only in digits and spacing and the literal occurs once in the test file; for require.JSONEq and struct Line: fields, find the removed line in the old model constant with git show HEAD:<file> and subtract one from every line number above it, inside the failing test's block only. Check each result with the suite; never replace a literal that differs in more than numbers.
- Apply when: sweeping a keyword, an attribute or a block out of examples/, internal/test/fixtures.go or inline test models, as US-004 does for trigger

## cue vet prints the temp folder, which carries the test name, so a key check can match the path
- Type: recurring-finding
- Recorded: 2026-11-18
- Observed: us-003-retire-actor
- Learning: vetAgainstModel in internal/cue/embed_test.go writes into t.TempDir(), and cue vet prints that path in each error. The folder is named after the test, so require.Contains(output, "actors") in a test named for actors, or "name" in one named for a missing name, passed on the path alone. Assert the cue error text instead: '<key>: field not allowed' for a key the schema refuses, '<key>: incomplete value' for a missing one.
- Apply when: writing a schema test in internal/cue/embed_test.go that asserts which key cue vet names

## The audit cannot build the web bundle, so run the e2e-viewer suite yourself for a change to its tests
- Type: constraint
- Recorded: 2026-11-18
- Observed: us-003-retire-actor
- Learning: The US-003 audit could not run npm ci or task build:web, so the Playwright e2e-viewer suite and the vitest suites got no verdict there, and a Go package that embeds the frontend failed with 'pattern generated/*: no matching files found'. One e2e assertion (a colour count of 7 after a row was removed) could not pass, and only a lens reading the diff saw it. Run task test:e2e:viewer before you accept an audit of a change that edits e2e-viewer tests, samples or the static frontend.
- Apply when: accepting the audit of a change that touches e2e-viewer/ or internal/frontend/static

## Two connect.spec.js tests can time out under the full e2e-viewer run and pass alone
- Type: constraint
- Recorded: 2026-11-18
- Observed: us-003-retire-actor
- Learning: In the US-003 run, 'connects a command to an event and records the flow' and 'does nothing when the drag ends on empty canvas' in e2e-viewer/tests/connect.spec.js failed once with a 5 s wait for a page function (the page showed no model) while 94 others passed; npx playwright test tests/connect.spec.js passed all 17, and the next full run passed all 96. Run the file alone before you treat such a failure as caused by the change.
- Apply when: reading a failure of e2e-viewer/tests/connect.spec.js after task test:e2e:viewer

## A construct split into a declaration and its appearances loses its description in the viewer
- Type: recurring-finding
- Recorded: 2026-11-18
- Observed: task 6 — US-004 declare a screen one time and show it in many slices
- Learning: When a construct moves its prose to a top-level declaration (screen) and each slice keeps only an appearance (shows), the viewer draws the appearance node and never the declaration node, so the box mark, the tooltip and the detail panel lose the description with no failing test. The exporter must copy the declaration's description onto each appearance node, as the SVG already did for each screen box.
- Apply when: splitting a construct into a declaration and per-slice uses, or adding a node type to the diagram document that the viewer does not draw

## An event flow node from another name space needs a prefix in its ID
- Type: convention
- Recorded: 2026-11-18
- Observed: task 2 — US-004 declare a screen one time and show it in many slices
- Learning: CollapseEventFlow keys commands, events and automations by their bare names and keeps the first node for each ID, so an origin whose name can repeat one of them (a screen) must carry a prefix in its ID, as an invariant carries its context. Without it, an automation or a command of the same name merges into that node and its hops are drawn from it.
- Apply when: adding a node kind or an origin to internal/diagram/eventflow.go

## After a range deletion of tests, list the removed t.Run names
- Type: pattern
- Recorded: 2026-11-18
- Observed: task 8 — US-004 declare a screen one time and show it in many slices
- Learning: A retirement task that deletes old tests by cutting from one t.Run to another can take a group of another task's tests that sits between them; the US-004 trigger removal deleted the five diagram-document tests of screens and shows blocks this way, and only the run verifier saw it. After the cut, run git diff | rg '^-\s+t\.Run' and check that each removed name is about the retired construct.
- Apply when: removing the tests of a retired construct or field from a large test file

## Removing an AST field that every package reads is not a high-certainty task because a keyword retirement was
- Type: recurring-finding
- Recorded: 2026-11-18
- Observed: task 9 — US-004 declare a screen one time and show it in many slices
- Learning: US-004 planned the removal of ast.Trigger as high certainty from the US-003 actor precedent, but actor had few readers and trigger had readers in fifteen packages and a shared test kit, so converting the tests was most of the task and it took the most attempts. Set the certainty of a removal from the number of packages and test kits that read the field, and name the test conversion as work of its own in the task.
- Apply when: decomposing a story whose last task removes an AST type or field that the diagram, query, lsp, linter or export packages read

## clerk mutants runs only the changed package's tests and takes one --id per call
- Type: constraint
- Recorded: 2026-11-18
- Observed: task 9 — US-004 declare a screen one time and show it in many slices
- Learning: A mutant in internal/export that only the importer's tests kill reports LIVED, and clerk audit accept refuses while it is open; pin the exporter's output in export_test itself. A repeated --id runs only the last key, so rerun each key in its own call.
- Apply when: closing lived mutants before clerk finish or clerk audit accept, especially in the exporter or another package whose behaviour a consumer package tests

## Packages that embed internal/frontend do not build until task build:wasm runs
- Type: constraint
- Recorded: 2026-11-19
- Observed: us-005-find-screen-appearances
- Learning: internal/frontend/embed.go embeds generated/*, which git ignores, so on a checkout without it 'go test ./internal/cli' reports '[setup failed]' with 'pattern generated/*: no matching files found' before any test runs. Run 'mise exec -- task build:wasm' once; it is not a defect of the change under test.
- Apply when: running the tests of internal/cli or another package that imports internal/frontend in a fresh checkout, or reading a [setup failed] line from go test

## query.Declarations holds screens, which have no context, aggregate or slice
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 1 — us-005-find-screen-appearances
- Learning: A screen is declared at the top level, so its query.Declaration and its query.NameReferences carry empty Context, Aggregate and Slice. NameReferences.Context is omitempty, and the text of emod references leaves out the place of a block that has none; a new consumer that prints or groups by the place must do the same, or it prints an empty scope for each screen.
- Apply when: consuming query.Declarations, query.References or query.NameReferences in a new surface (an MCP tool, the glossary, a CLI listing), or grouping declared names by context

## A walk over nested lists needs two items at each level in the same fixture
- Type: pattern
- Recorded: 2026-11-19
- Observed: task 1 — us-005-find-screen-appearances
- Learning: query.NameSites walks slices, then the shows blocks of each slice, then their entries. To kill a mutant that stops after the first slice, the run moved one of two shows blocks into a second slice, and the audit then found that no slice held two shows blocks, so a stop after the first shows block lived. Add the second parent beside the existing items; do not move an item into it.
- Apply when: adding a fixture or a test to kill a loop mutant in a walk of nested lists, such as query.NameSites, query.Declarations or a validator walk over slices and their blocks

## The editor resolves names through internal/query; a new name kind is three edits there and one in internal/lsp
- Type: pattern
- Recorded: 2026-11-19
- Observed: task 1 — us-005-find-screen-appearances
- Learning: GetDefinition loops over query.NameSites against query.NewDeclaredNames, and GetReferences uses the same two plus referenceTargetKinds (internal/lsp/references.go). A new declared kind needs a query.Declarations entry, a map in NewDeclaredNames (a missing map is a nil-map write), and its sites in NameSites; go-to-definition then needs no code, and find-references needs the kind in referenceTargetKinds. The agreement test in internal/query/references_test.go asks query.References and lsp.GetReferences about every declaration of every example, so all of it lands in one commit. Hover (declaredConstructs in internal/lsp/model.go) and semantic tokens still walk the AST themselves.
- Apply when: adding a construct that the editor must resolve by name, or a new entry that names a declared construct, to internal/query or internal/lsp

## A viewer test started from INITIAL_DATA cannot see a diagram edit, so its no-edit assertion cannot fail
- Type: recurring-finding
- Recorded: 2026-11-19
- Observed: task 2 — us-006-highlight-screen-appearances
- Learning: startViewer with globalThis.INITIAL_DATA = { diagram } never parses a source, so drawnSource stays null and countDiagramEdit (internal/frontend/static/viewer.js) drops every diagram:edited and fields:edited before platform.applyDiagram; the source panel stays empty. A test that asserts a gesture sends no edit must open the model as a file: set parseResult, call deliverFile and await flush, as openBilling and openEditable in viewer.test.js do. Check it by making the gesture emit diagram:edited and watching the test fail.
- Apply when: writing a viewer.test.js leaf that asserts a gesture sends no edit or leaves the source panel unchanged, or reviewing one that starts from INITIAL_DATA

## store.nodes keeps a moved slice's children in place, so the order of nodes is not the canvas order
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 2 — us-006-highlight-screen-appearances
- Learning: Model.moveSlice swaps the slice nodes in store.nodes and leaves their children where they are, so a list of shows, commands or other children in store.nodes order goes out of canvas order after a slice move. Sort by the index of the parent slice among the slice nodes, as Model.appearancesOf does. The exporter writes the slices of each aggregate before the direct slices of a context, which is the order layout.js draws them in.
- Apply when: listing or ordering nodes of one type in internal/frontend/static by where they sit on the canvas, such as a panel list of appearances or of the slices that hold a construct

## descriptions.go and transport.go are not gofmt-clean, so gofmt -w on them rewrites lines no task owns
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 2 — us-007-screen-image-path
- Learning: internal/linter/descriptions.go (the ruleDescriptions map, in two alignment groups) and internal/lsp/transport.go differ from gofmt output on main. Running gofmt -w on descriptions.go to add one rule realigned 22 unrelated lines. Add the new entry by hand, aligned with the neighbours of its group, and run gofmt -l only on the files the task creates.
- Apply when: adding a rule description to internal/linter/descriptions.go, or running gofmt -w over internal/linter or internal/lsp

## A new lint rule bumps the rule count that cmd/emod's MCP test pins, which only test:integration runs
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 2 — us-007-screen-image-path
- Learning: cmd/emod/main_test.go 'read rules' reads the emod://rules resource and asserts require.Len(t, listed.Rules, N). The descriptions guard in internal/linter keeps the map and the reported rules in step, but nothing ties N to them, and the test has the integration build tag, so task test:unit stays green and the miss shows only in task test:integration.
- Apply when: adding a rule name to internal/linter or internal/validator, or a description to ruleDescriptions

## Only emod lint and emod validate run the rules that read the disk
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 2 — us-007-screen-image-path
- Learning: linter.LintFile and oracle.CheckFile add the rules that need the location of the .emod file (screen/missing-image-asset) to Lint and Check; only internal/cli/lint.go and validate.go call them. emod export, emod diagram, the LSP, the MCP emod_check tool, the web viewer and the desktop app run Lint, so a model that fails emod validate on such a rule still exports, draws and passes emod_check, and the emod_check description and site/content/docs/mcp.md say so. A new disk rule goes in LintFile, and its description names the surfaces that skip it.
- Apply when: adding a lint rule that reads the file system, or changing which entry point a CLI command, the LSP or an MCP tool calls in internal/oracle

## ImportDiagram cannot give a full model back byte for byte; a byte-for-byte save receipt uses ApplyDiagram or a source the diagram carries whole
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 4 — us-007-screen-image-path
- Learning: The diagram document carries no model comment, context mode, decides_on, tags or invariants, so formatter.Format(ImportDiagram(doc)) of a shared fixture such as ScreenImageLibraryLending drops them. ApplyDiagram edits the parsed model and keeps them, which is what the applied helper of diagram_edit_test.go checks. A criterion that asks ImportDiagram for the source byte for byte needs a small canonical source of screens, contexts, aggregates and slices only.
- Apply when: writing an acceptance criterion or a test that a viewer save gives the source back byte for byte, in internal/importer

## The parser keeps an empty name for each unlabelled block and non-name entry, so a rule that joins names must skip the empty name on both sides
- Type: recurring-finding
- Recorded: 2026-11-19
- Observed: task 1 — us-009-screen-never-shown
- Learning: The linter runs on the partial model of a source that does not parse. parser.hclReader keeps command {} and screen {} with Name "", gives a shows block with no screen entry Screen "", and appends "" for each list entry that is not a name (command = [1, X]). A map keyed by name then joins unrelated empty names. It happened twice in a row: bed (US-008) counted an empty command entry because an unlabelled command block declared "", and screen/never-shown (US-009) put the empty name of an unlabelled screen into its own declared set, so a shows block with no screen stopped silencing the rule. Both times the fix was applied to one side only. Skip "" in every map that a rule builds from names (the declared set of the construct itself included) and where it reads them, and test with the real parser output of a broken model: an unlabelled declaration beside an empty reference.
- Apply when: writing or fixing a lint or validator rule that groups or matches constructs by name, such as a map from screen to commands, a set of declared names, or a set of shown or read names
## A rule that counts the names a block references counts only declared names
- Type: pattern
- Recorded: 2026-11-19
- Observed: task 1 — us-008-bed-rule
- Learning: A misspelled reference is the validator's error ('command "X" does not exist'). A lint rule that counts the names of shows commands, reads or similar entries must count only the names that the model declares, or the misspelling adds a second, false lint warning on top of the error. bed builds a set of declared command names first; view/never-read goes silent while a reads entry is unresolved. Each test model must then declare the names it counts.
- Apply when: adding a lint rule that counts or thresholds the names that shows blocks, automations or translations reference

## A one-task story can skip the decompose agent; its hand-written design file needs a reason
- Type: convention
- Recorded: 2026-11-19
- Observed: us-008-bed-rule
- Learning: clerk step done decompose binds a breakdown that is written by hand: tasks/<slug>.md, tasks/<slug>.json with story, story_id, tasks_file, tasks (n, done, title, language, testable, certainty, blast_radius, patterns_to_follow, depends_on, affected_files) and design_file, and tasks/<slug>.design.yaml. A design file of design: none is refused unless it also has a reason: line. US-008 (one lint rule) bound this way in a few minutes, where the decompose agent took 10 to 18 minutes on the other stories of the feature.
- Apply when: starting an implement run for a story that is one slice, such as one lint rule or one panel row

## A never-used rule copies view/never-read except its empty-set silence
- Type: pattern
- Recorded: 2026-11-19
- Observed: task 1 — us-009-screen-never-shown
- Learning: view/never-read returns nothing when the model states no reads at all, because such a model has not adopted the concept. screen/never-shown must not copy that guard: a declared screen is the adoption, and a model with screens and no shows block is the main case the rule exists for. Its test therefore needs a model with a screen and no shows block at all, or a copied guard passes every leaf. It does copy the other guard: silence while a reference names an undeclared construct, which the validator reports.
- Apply when: adding a lint rule that reports a declared construct that nothing references, such as a never-shown, never-issued or never-read rule

## docs/dsl-reference.md states which constructs each surface covers in more than one bullet, so a change to one set owes a search of the file
- Type: constraint
- Recorded: 2026-11-19
- Observed: task 1 — us-010-screens-in-glossary
- Learning: Section 10 (Descriptions) lists which constructs accept a description, which ones the diagrams draw, and which ones 'define no term' and stay out of the glossary. US-010 added screens to the glossary and wrote a new sentence in the screen section, but the older bullet still listed screen among the constructs with no term, so the reference contradicted itself until the audit found it. When a story moves a construct into or out of a surface (the glossary, a diagram, an export), search docs/dsl-reference.md for each list that names the construct, and pin the changed bullet with a test in docs/dsl_reference_test.go.
- Apply when: changing which constructs the glossary, a diagram format or an export covers, or adding a sentence about a construct's surfaces to docs/dsl-reference.md

## An audit verifier can leave scratch models in /tmp, so read the gaps of each round for files to delete
- Type: convention
- Recorded: 2026-11-19
- Observed: us-010-screens-in-glossary
- Learning: In US-008 and US-010 a verifier that reproduced a finding wrote models to a folder under /tmp (/tmp/bed-audit-scratch, /tmp/gl-audit) and said so only in coverage_gaps; git status of the checkout stayed clean. After each round, read coverage_gaps for files a verifier says it left, look at them, and delete the ones that the round made.
- Apply when: recording an audit round with clerk audit round, or cleaning up after audit-implement

## A clean fixup replay can still leave a task commit red when a two-file guard folds before its partner
- Type: recurring-finding
- Recorded: 2026-12-02
- Observed: us-001-settings-dialog
- Learning: In us-001-settings-dialog the audit tightened TestServiceWireKeys (it reads ai_service.go and ai-settings.js) and the fix folded into task 4, while the dialog code it requires folded into the tip, so task 4 failed its own guard although every replay was clean. Fold a guard that reads two files into the commit where both files hold the new shape, and after the replay run the changed packages at each commit: git worktree add --detach a scratch tree, copy internal/frontend/generated, symlink internal/frontend/node_modules, then go test -tags unit and npx vitest run per commit.
- Apply when: folding audit fixes that change a guard reading more than one file (binding_names_test.go, event_names_test.go, frontend_assembly_test.go), or any fold that splits one fix over two task commits

## mise exec under a scratch HOME installs every mise tool into that HOME
- Type: constraint
- Recorded: 2026-12-02
- Observed: us-001-settings-dialog
- Learning: Running mise exec -- go run ./cmd/emod with HOME set to a scratch folder made mise install all 47 tools of the global config into it (5.2 GB, a read-only Go module cache that needs chmod -R u+w to delete). Build the binary with the normal HOME, then run only the binary with the scratch HOME.
- Apply when: checking emod ai status, emod-desktop or any CLI against a scratch ~/.config/emod/config or other HOME-relative file

## A CGO probe can photograph the page through WKWebView's own snapshot, with no screen-recording permission
- Type: convention
- Recorded: 2026-12-02
- Observed: us-001-settings-dialog
- Learning: screencapture needs a permission this harness does not have, but WKWebView takeSnapshotWithConfiguration:completionHandler: on the web view found under [NSApp windows] contentView writes a PNG of the page from inside the app; crop it with sips -c to the element rect that the probe reads with getBoundingClientRect and look at it once. Together with ExecJS and a probe:… event read back by app.Event.On, it checks a dialog's values, focus and keys in the real webview.
- Apply when: looking at a dialog, panel or other UI of the desktop app in the built webview, or closing a UI criterion that a jsdom suite cannot see

## An overlay over the viewer must stop keys at the document in the capture phase and keep the focus
- Type: pattern
- Recorded: 2026-12-02
- Observed: us-001-settings-dialog
- Learning: ui.js listens for keydown on document: Escape hides the detail panel and Backspace deletes the selected node whenever the target is not a text field. A keydown listener on the overlay's own element misses every key once the focus leaves it (a click on the backdrop, a Tab past the last control), so the AI settings dialog adds a capture-phase keydown listener on document that stops propagation and closes on Escape, plus a capture-phase focusin listener that pulls the focus back, and removes both on close.
- Apply when: adding a dialog, panel or popover to internal/frontend that takes keys or claims to be modal, in the desktop module or in static/

## Plan a desktop service's tagged wire types in design.yaml, and a JS module under functions
- Type: convention
- Recorded: 2026-12-02
- Observed: us-001-settings-dialog
- Learning: clerk finish refused task 2 for the unplanned types setting and settings (the JSON-tagged answer of AIService, which the wire-key guard reads from ai_service.go) and task 5 for the planned type settingsDialog that the JS module ai-settings.js cannot declare; each refusal cost a design note and a design-check agent. A service answer in internal/desktop needs its own unexported tagged types beside the service (as openedFile and savedFile), and a frontend module is a set of functions with one exported object.
- Apply when: writing design.yaml for a story that adds a service to internal/desktop or a module to internal/frontend

## A failure after the working file exists is reachable two ways: a darwin ACL on the rename, RLIMIT_FSIZE on the write
- Type: pattern
- Recorded: 2026-12-02
- Observed: task 2 — us-001-settings-save
- Learning: A darwin deny-delete ACL ('/bin/chmod +a "$USER deny delete"') fails the rename, darwin only. A lowered RLIMIT_FSIZE fails the write of the working file part way with EFBIG on darwin and Linux, because the Go runtime ignores SIGXFSZ; it must run in a child test process (TestMain checks an environment variable, the leaf runs os.Args[0]), because in the test process the limit also stops go test writing testlog.txt ('file too large') in a cached run, while -count=1 hides it. internal/llm/config/write_unix_test.go has both shapes.
- Apply when: testing the cleanup or the error arm of a write through a working file and a rename, or about to accept a mutant on such an arm as untestable

## clerk mutants runs the tests in the package folder, so a mutant that loses a path join writes files there
- Type: constraint
- Recorded: 2026-12-02
- Observed: task 2 — us-001-settings-save
- Learning: A mutant that drops the join of a relative path resolves it against the working directory of the test, which is the real package folder, and the write lands there: one left internal/llm/config/other as an untracked file. A leaf that resolves relative paths calls t.Chdir(t.TempDir()) to a scratch folder that is not the folder of the link, so the stray write lands in a temp folder and the leaf can still fail.
- Apply when: writing a test of code that resolves a relative path, a link or a working-directory-relative name, or finding an untracked file in a package folder after clerk mutants

## A relative link resolved by hand joins its folder's real path, and a link-to-link leaf puts its hops at different depths
- Type: recurring-finding
- Recorded: 2026-12-02
- Observed: task 2 — us-001-settings-save
- Learning: filepath.Join cleans '..' by text, so joining a relative link to the text of its folder lands on another file when a folder above the link is itself a link; join it to filepath.EvalSymlinks of the folder of the link (config.resolveLinks). A leaf for a chain of relative links must put the hops at different depths, or a hop resolved against the wrong folder reaches the same file and the leaf cannot fail; two audit rounds raised these. desktop.resolveLinks joins by text for a link that names no file.
- Apply when: following symbolic links by hand, such as a write that renames over the file that a link names, or writing a leaf about a chain of links

## A criterion about the next call of a consumer that a later deliverable adds is guarded in that deliverable
- Type: convention
- Recorded: 2026-12-02
- Observed: us-001-settings-save
- Learning: US-001 says 'the next AI call of the app uses them with no restart', but in settings-save the desktop app makes no AI call: the first is Check in settings-check. settings-save could only guard that AIService.Settings answers the saved values from the same service, a proxy. Plan the guard of such a clause onto the deliverable that adds the consumer, and name the proxy in the earlier one.
- Apply when: decomposing a story into deliverables when a criterion names a call, a reader or a consumer that a later deliverable builds, or closing such a criterion before that consumer exists

## A probe module reports what it saw in the built app by writing JSON through FileService.Write
- Type: pattern
- Recorded: 2026-12-02
- Observed: task 5 — us-001-settings-save
- Learning: A temporary probe.js in cmd/emod-desktop/frontend/static, loaded from index.html, can emit a shell event (ai:settings-requested), drive the dialog, read files through FileService.Read and write its findings with FileService.Write to a scratch path, so the check needs no CGO, no screenshot and no console. Build with task build:desktop, then add the probe and go build -tags production to another binary; run it with a scratch HOME and remove the probe after.
- Apply when: checking a dialog, a save or another frontend flow of the desktop app in the built webview, where a jsdom suite with stub bindings cannot see the real binding round trip

## A Wails v3 bound method whose first parameter is context.Context gets the context of the call, and its JS binding leaves it out
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 4 — us-006-cancel-ai-call
- Learning: AIService.CheckSettings(ctx, request) generates CheckSettings(request) in cmd/emod-desktop/frontend/bindings/github.com/hpcsc/emod/internal/desktop/aiservice.js (read after task build:desktop), so the page calls it with the request alone, and the context ends when the page calls cancel() on the CancellablePromise that the binding answers. platform.desktop.js calls each such method only through cancelOnAbort(call, signal), which TestCancellableCalls enforces, and bindings-stub.js answers it through cancellableCall, whose cancel() records ['CancelCall', name]. In us-006-cancel-ai-call the built app closed the held provider request within 7 ms of a Cancel, so a task that cancels such a call is routine.
- Apply when: adding a bound method to a service in internal/desktop that waits on a model or on the network, or rating the certainty of a task that cancels one from the page
## testing/synctest pins a deadline and a cancel of a model call with no real clock
- Type: pattern
- Recorded: 2026-12-02
- Observed: task 4
- Learning: Run the call inside synctest.Test with llm.NewUnresponsive(), which waits on ctx.Done(). With no deadline the bubble panics 'deadlock: all goroutines in bubble are blocked', so the test fails at once; with a deadline, time.Since(start) equals it exactly, which pins its length and not only the error text. For a cancel, start the call in a goroutine, call synctest.Wait(), cancel, then read the answer. Call t.Setenv and configFileInHome outside the bubble.
- Apply when: testing a timeout or a cancel of a model call, or of another call that waits on a context

## AIService hides the API key in the connection that NewAIService wraps, so a new model-calling method gets it for free
- Type: convention
- Recorded: 2026-12-02
- Observed: task 4
- Learning: NewAIService wraps the connect it gets: each llm.Model it returns is an apiKeyHidingModel that replaces the API key with [API key] in the text and the errors of Generate, and a connection error gets the same rule (apiKey.hideIn). A new method calls s.connect and hides nothing by hand. Two limits were decided in tasks/us-001-ai-provider-settings/decisions.md entry 11: a key shorter than 8 characters stays in the text, because a local server takes a placeholder such as ollama, and a masked form that a provider writes, such as sk-proj-****WXYZ, reaches the page.
- Apply when: adding Edit, Ask, Review or another model-calling method to desktop.AIService, or when a design check or an audit raises an echo of the API key

## A design-check fix that adds or renames a type records a new note, and each note gets its own design check
- Type: recurring-finding
- Recorded: 2026-12-02
- Observed: this run
- Learning: In us-001-settings-check two departures from the plan (the wire types status and check) became seven design checks: the fix for check added modelWithoutAPIKey, the check of that renamed it, and the check of the rename split out apiKey and renamed again. Each check cost one agent of about 80k tokens. Settle the type and its name before you record the note: answer a finding inside the existing types where one can hold the rule, and read naming.md and section 8 of go/architecture-principles.md before you name a new type.
- Apply when: answering a design-check finding with a new type or a rename

## Audit refuters run in a copy with no internal/frontend/node_modules and no internal/frontend/generated
- Type: constraint
- Recorded: 2026-12-02
- Observed: this run
- Learning: In each of the three rounds of us-001-settings-check the refuters could not run vitest, because npm ci needed an approval that nobody gave, and could not build internal/frontend, internal/pipeline, internal/viewer or cmd/emod, which embed generated/*. So each JS finding and gap rested on a static read, and the rounds repeated the gap. Run the JS check of a finding yourself, with vitest and an injected defect, before you act on it or report it as reproduced.
- Apply when: reading audit findings or coverage_gaps about the JS in internal/frontend, or about a package that embeds internal/frontend/generated

## This machine has no Ollama, so a stand-in OpenAI chat server on port 11434 checks the desktop Check
- Type: constraint
- Recorded: 2026-12-02
- Observed: task 5
- Learning: ollama is not installed and nothing listens on 11434. A python3 http.server of about 30 lines answered POST /v1/chat/completions for the model llama3.1 with choices and usage, answered 404 {"error":{"message":"model \"x\" not found, try pulling it first"}} for other models, and logged the path, the model and the Authorization header. With a probe module in the built app, it showed both answers, the tokens, the error and the key that Check sent. Run it with /usr/bin/python3 -I from the scratchpad, and stop it after the probe.
- Apply when: a task's verification names a local Ollama server or another OpenAI-compatible endpoint

## An accepted Save closes the AI settings dialog, so a criterion about what the dialog shows after a save holds only at the next open
- Type: constraint
- Recorded: 2026-12-02
- Observed: task 3
- Learning: The settings-save deliverable made an accepted Save close the dialog. Task 3 of settings-check asked that the dialog show the source of the API key after each save, which can only mean the next open: the dialog asks AIService.Status at each open, and the test opens it again after a save.
- Apply when: decomposing a story that adds to the AI settings dialog, or writing a criterion about what the dialog shows after Save

## go-keyring's MockInit replaces one package variable for the whole test binary
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 2,4 — us-002-stored-api-key
- Learning: keyring.MockInit and keyring.MockInitWithError swap the provider of github.com/zalando/go-keyring for every test of the binary, and keyring.Set into the mock stays there after the leaf ends. internal/desktop calls MockInit once in TestMain (main_test.go), so a leaf that puts keys in the mock must reset it after itself, as the osCredentialStore helper of ai_service_test.go does with t.Cleanup(keyring.MockInit); a leaf of internal/llm/config calls MockInit first. A Go package has one TestMain, so a second one in internal/desktop does not build.
- Apply when: writing a test that calls keyring.Set, keyring.MockInit or keyring.MockInitWithError, such as the Save and Clear leaves of the api-key-field deliverable, or adding a TestMain to internal/desktop

## Each AIService method reads the home directory, so every internal/desktop leaf that calls one sets HOME
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 2 — us-002-stored-api-key
- Learning: Status, SaveSettings and CheckSettings of desktop.AIService read ~/.config/emod/config and ~/.config/emod/credentials.json of the HOME of the process at each call. A leaf that does not call configFileInHome or t.Setenv("HOME", ...) reads the files of the developer, and its answer depends on them: the audit of us-002-stored-api-key found the two synctest deadline leaves of TestAIService/check without a HOME. Set HOME on the outer t, before synctest.Test.
- Apply when: adding a leaf to internal/desktop/ai_service_test.go, especially one inside synctest.Test or one that only checks a deadline or a cancel

## A message that tells the user where to put the API key names only the places that the key store of the call reads
- Type: convention
- Recorded: 2026-12-10
- Observed: task 2 — us-002-stored-api-key
- Learning: With EMOD_AI_KEY_STORE=file the key store never opens the OS credential store, so a message that advises the OS credential store sends the user to a place that emod then ignores, and the user gets the same refusal again. config.RequireAPIKey takes the KeyStore and asks KeyStore.places, which gives 'in the OS credential store or in <path>' or only 'in <path>'; the audit raised the fixed text as a medium runtime finding.
- Apply when: writing an error or a hint about a missing, refused, saved or cleared API key in internal/llm/config, internal/desktop or internal/cli, such as the Save and Clear messages of the api-key-field deliverable

## The run that lands second moves a parallel story's new steps into the private owner of a shared rule
- Type: pattern
- Recorded: 2026-12-10
- Observed: task 4 — us-003-ai-panel
- Learning: ai-panel moved the rule of AIService.Status into one private method so that the AI menu reads the same 'configured' as the page, while stored-api-key added a key store and a key-source step to Status in parallel. The rebase had to move those steps into the private owner (currentStatus) and add a menu test for each new refusal (EMOD_AI_KEY_STORE refused, a credentials file that does not parse); keeping the old owner would have shown Show AI Panel while Status answered an error.
- Apply when: rebasing a deliverable onto another story that changed a service method whose rule this branch gives a second reader (a menu, a shell collaborator, a guard), or planning two parallel deliverables that both change internal/desktop/ai_service.go

## A commit message on a run branch names other commits by subject, never by SHA
- Type: convention
- Recorded: 2026-12-10
- Observed: us-003-ai-panel
- Learning: clerk fixup replay answers a conflicted fold with target and conflicts_with as SHAs, and a run copied them into the message of the fix it kept as its own commit; the next replay and the land rebase rewrote every one of them, so the message named commits that no ref reaches. Name the commits by subject, and state the conflict as a fact.
- Apply when: writing the message of an audit fix that clerk fixup could not fold, or any commit message on a branch that a later fold or the land rebase rewrites

## Test the before-mount path of a frontend module with module-level state through vi.resetModules
- Type: convention
- Recorded: 2026-12-10
- Observed: task 5 — us-003-ai-panel
- Learning: ai-panel.js keeps its mounted panel in a module-level variable, and every earlier test in platform.desktop.test.js leaves one set, so the suite stayed green while an accepted Save threw on a page with no panel. A test that imports a new copy with vi.resetModules (stubs included) sees the null state; putting it in the existing test file keeps it foldable, where a new file is refused by clerk fixup as new work.
- Apply when: adding a desktop or viewer module that keeps state at module level (a mounted panel, an open dialog), or writing a vitest leaf for what the module does before its mount or init

## A probe module drives a CGO probe through custom events, so snapshots and native clicks happen in the page state they need
- Type: pattern
- Recorded: 2026-12-10
- Observed: task 5 — us-003-ai-panel
- Learning: In a temporary probe_darwin.go, an init goroutine waits one second and registers application.Get().Event.On('probe:snap'|'probe:menu'|'probe:click', ...), and probe.js calls Events.Emit('probe:menu', 'after-save') at the moment the page is in the state to check. The CGO side then runs InvokeSync to photograph the WKWebView, dump [NSApp mainMenu] with the hidden state of each item, or performActionForItemAtIndex on a native item, with no guessed sleeps between the two probes.
- Apply when: checking in the built desktop app a flow that crosses the page and the native menu (an item that shows after a Save, a menu click that opens a panel), or timing a CGO probe against the state of the page

## An AI endpoint with no scheme has no host, and the configuration still accepts it
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 5 — us-003-panel-header
- Learning: url.Parse reads localhost:11434/v1 as the scheme localhost, so config.Config.Host answers an empty host, while config.ResolveSettings and a Save in the settings dialog accept the endpoint and no call can reach a server with it. The panel-header breakdown said that the header shows what AIService.Status answers, and only the match-request step found the panel saying 'sends the model source to .'; the orchestrator chose a panel text for an empty host and left the refusal in the configuration as a follow-up.
- Apply when: planning or building a surface or a criterion that names the host of the AI endpoint (the AI panel, the first AI call that sends the model source, emod ai status), or a story that checks EMOD_AI_ENDPOINT

## viewer.html styles every header element as the dark top bar
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 5 — us-003-panel-header
- Learning: internal/frontend/static/viewer.html has a bare type rule, header { background: #2c3e50; color: #fff; display: flex; padding: 12px 24px; ... }, for the bar at the top of the page, so a <header> element inside a panel or a dialog of the page gets the look of that bar. The AI panel keeps its header in a div with the class ai-panel-header for that reason.
- Apply when: adding a header, a title block or another sectioning element to a panel, a dialog or a popover in internal/frontend, in the desktop modules or in static/

## In this repo endpoint names the configured AI URL and statement names the text of an invariant
- Type: convention
- Recorded: 2026-12-10
- Observed: task 3,5 — us-003-panel-header
- Learning: The design check and the final audit pass each raised a UI name that reused a word another package owns: endpoint (config.Config.Endpoint, EMOD_AI_ENDPOINT, the Endpoint field of the settings dialog) for the provider · model · host line of the AI panel, and statement (ast.Invariant.Statement, the statement field of the export) for the line that says where the model source goes. The panel names them providerModelHost and whereModelSourceGoes.
- Apply when: naming an element, a function, a CSS class or a test group in internal/frontend/desktop, or writing the words list of a design.yaml for an AI story

## Wails runs each binding call of a desktop service on its own goroutine, so two bindings that write one file need one lock
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 3 — us-002-api-key-field
- Learning: AIService.SaveSettings and ClearAPIKey both read, change and write ~/.config/emod/credentials.json, and the dialog can start a Clear while a Save runs, so the audit reproduced a lost update. One lock (a chan struct{} of capacity 1, not a sync.Mutex, so that synctest sees a waiting writer as blocked) holds the whole body, the menu update included; the test holds the first call in a fake AIMenu that waits on a channel and asserts the file in both orders, a clear while a save runs and a save while a clear runs, because one order alone does not catch a writer that skips the lock.
- Apply when: adding a second binding to a service in internal/desktop that writes a file or a store that another binding writes, or testing such a lock

## task test runs npm ci in a worktree with no task fingerprint, so a node_modules linked to the main checkout must move aside first
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 6 — us-002-api-key-field
- Learning: test:viewer depends on test:viewer:deps, which runs npm ci when .task holds no checksum of package-lock.json, as in a fresh worktree; npm ci removes node_modules, and through a symlink to the main checkout that can reach the main checkout's packages. Link node_modules only for a direct npx vitest run, and move the link aside to the scratchpad before task test, so that npm ci installs a real node_modules in the worktree.
- Apply when: linking internal/frontend/node_modules into a worktree or a scratch copy to run vitest, and then running task test, task test:viewer or the suite step of a run

## A move between the two parts of the key store reads the credentials file directly, never through Key
- Type: pattern
- Recorded: 2026-12-10
- Observed: task 2 — us-002-api-key-field
- Learning: KeyStore.Key prefers the OS credential store, so a move written as Save(Key()) writes the old key of the OS credential store again and deletes a newer copy that the credentials file held; and a move written through Save rewrites the file when the OS credential store still fails. KeyStore.moveIntoOSCredentialStore reads the copy of the file, calls keyring.Set itself, and removes the copy only after Set succeeds; two audit rounds each found one of these defects.
- Apply when: writing a move, a migration or a cleanup between the OS credential store and ~/.config/emod/credentials.json, or any store that a reader layers over another

## A desktop task that adds a source or a write of an AI setting changes internal/llm/config too, so plan config.go into it
- Type: convention
- Recorded: 2026-12-10
- Observed: task 2 — us-002-api-key-field
- Learning: The api-key-field breakdown listed only internal/desktop files for the typed key, the key source and Clear, but the design check moved each rule into config, because the order of the sources and the name of a key belong to it: Settings.TypedKey for ResolveSettings, SaveAPIKey, APIKeySource, APIKeyVariable and ClearAPIKey. AIService only calls them. The deliverable grew from 11 files to 16, past the orchestrator's re-cut line of 15.
- Apply when: decomposing a story that adds a field, a source, a save or a clear of an AI setting to the desktop settings dialog or to desktop.AIService, or counting the files of such a deliverable

## oracle.Check calls an empty source clean, so code that checks a repair outcome again must handle an answer with no source
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: task 5 — desktop-ai-panel US-004 edit-service
- Learning: repair.Generate fails an attempt whose answer holds no emod source with its own error, but oracle.Check reports nothing for an empty source. edit.Propose first took Added from a second oracle.Check, which dropped that error, and then took Removed from it, which named every finding of the baseline as removed; two audit rounds raised the two halves. Read the judged diagnostics from Outcome.Diagnostics, and compare against the baseline only when the last answer holds a source.
- Apply when: building an AI feature on repair.Generate that reports the diagnostics of the last answer, such as review, spec suggestions or a model from a conversation, or checking Outcome.Source again with oracle.Check

## repair owns the answer format: read the source with Outcome.Source and the notes with Outcome.Notes()
- Type: convention
- Recorded: 2026-12-10
- Observed: task 2,5 — desktop-ai-panel US-004 edit-service
- Learning: One private fencedBlock in internal/llm/repair cuts an answer into the text before the first fenced block, the source and the text after it; Outcome.Source and Outcome.Notes() both read that cut, and the last answer is unexported. The final audit pass and a design check raised edit's own copy of the cut, because the two copies can split one answer at different places.
- Apply when: an AI feature needs the text of a model answer outside its fenced block, or changes how repair.sourceOf finds the source

## clerk finish refuses an unplanned private type as a design change, not only an exported one
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 3 — desktop-ai-panel US-004 edit-service
- Learning: Task 3 of us-004-edit-service declared the private struct line in internal/textdiff, and clerk finish refused it as design-unplanned-type although the build step calls a private helper the run's own decision. Either plan a private type in design.yaml, record a clerk design note, or use a plain value; here each diff line became a string whose first byte is its kind.
- Apply when: a task adds a small private struct to hold intermediate values, or writing design.yaml for a task with an algorithm

## clerk design note records on every call, so a reply filtered to the wrong keys invites a duplicate note
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: desktop-ai-panel US-004 edit-service
- Learning: clerk design note answers {recorded, note}, not {ok, name}; a jq filter on ok and name printed null, the note was called again, and the run had D1 and D2 for one change. clerk design has no verb to remove a note, and each note needs its own design check, which cost a second reviewer agent.
- Apply when: recording a design change with clerk design note, especially when the reply is piped through jq

## A 'nothing throws with no panel mounted' criterion has no test for a desktop module whose state lives inside mount
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: task 1 — us-004-instruction-proposal
- Learning: The instruction-proposal breakdown put 'with no panel mounted, nothing that the chat adds throws' on the chat task, from the vi.resetModules learning about ai-panel.js. AIChat keeps all its state in the closure of mount and has no entry point before it, and its Send chain catches every throw, so the leaf written for the criterion could not fail and the audit removed it. Put a before-mount criterion only on an exported function that a caller can reach before mount.
- Apply when: decomposing a task that adds or changes a module in internal/frontend/desktop, such as the chat, and writing a criterion about what happens with no panel mounted or after the panel left the page

## A built-app check of AIService.Edit opens the model with file:open-recent-requested and answers with notes and a fenced block that passes validate and lint
- Type: pattern
- Recorded: 2026-12-10
- Observed: us-004-attempt-progress
- Learning: A probe module emits Events.Emit('file:open-recent-requested', path) to open a model with its file name, because RecentFiles.Open reads any model path; setting the source textarea leaves store.currentFile null. The stand-in OpenAI server answers /v1/chat/completions with the notes, then a fenced hcl block of the whole model, checked first with emod validate and emod lint, so the repair loop converges on attempt 1; a key-leak check must search for a key string that no scratch path of the probe holds. To see the attempt lines while a call runs, the stand-in answers the first request (2 messages: system and user) with a source that adds a finding, and sleeps 2 s before it answers a later one (4 messages) with a clean source; the probe samples the chat every 100 ms while 'The model is working' still shows.
- Apply when: checking the AI panel's Edit, Accept, Try Again or the progress of attempts in the built desktop app with a probe module and a stand-in OpenAI server
## The viewer draws a screen only as shows boxes in slices, so a selected node is never of type screen
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 2 — us-004-change-list
- Learning: internal/export/diagram.go writes a node of type screen, but no module in internal/frontend/static draws that type: the viewer shows a screen only as a shows box in each slice that shows it, labelled with the screen name. A feature that turns the selected node into a model element must map the type shows, or every selected screen falls through as an unknown kind; edit.Focus.scope maps it to the contexts of the slices that show the screen, plus the screen.
- Apply when: turning a selected or clicked diagram node into a model element by its type and label, such as the focus of an AI call, a filter or a search, or listing in a breakdown the node types that a user can select

## vitest reports an unhandled rejection as Errors with every test passed, and npm test exits 1
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: task 6 — us-004-change-list
- Learning: When the Edit answer gained changes, the small stub answers of ai-chat.test.js made the chat throw after their leaves ended: vitest printed 'Tests 1440 passed' and 'Errors 9 errors' and exited 1, so a check that reads only the Tests line looked green and the suite step failed. Read the Errors line too, and give every stub answer the new field.
- Apply when: adding a field to an answer of a desktop service that a module in internal/frontend/desktop reads, or reading the output of task test:viewer

## A leaf that a prompt leaves out a sentence compares the lines of the two user turns
- Type: pattern
- Recorded: 2026-12-10
- Observed: task 3 — us-004-change-list
- Learning: To test that a request with no focus adds nothing to the user turn without pinning wording, check that each line of the turn without the option is also a line of the turn with it. A count of a name that the source also holds cannot fail: the audit of us-004-change-list kept a mutant alive that wrote an empty focus sentence for no focus.
- Apply when: writing a leaf that a user prompt or a system prompt leaves out a sentence when an option of the request is off

## A criterion that quotes a display from a proposal counts its example with the rule of the task that makes the data
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: task 6 — us-004-change-list
- Learning: The change-list breakdown took 'two changes' for the worked example from the proposal's display, which folds the children of a new slice into its line, while its own Task 1 lists the slice, its command and its event apart. The leaf passed only with a fixture that the service never answers, and two audit rounds raised it.
- Apply when: writing an acceptance criterion that quotes an example display or a worked example from docs/proposals, for a list whose items another task of the same breakdown defines

## A probe module selects a node through its context menu and proves on the screen with elementFromPoint
- Type: pattern
- Recorded: 2026-12-10
- Observed: task 6 — us-004-change-list
- Learning: In the built app a probe finds the block by its class (event-block, command-block, shows-block; there is no evt class), dispatches contextmenu on it and clicks .ctx-menu-item[data-action=open-field-editor] to open the detail panel. For each element to check it calls scrollIntoView, then checks that the rect lies inside window.innerWidth and innerHeight and that document.elementFromPoint at its centre is the element, which settles 'on the screen' with no CGO snapshot.
- Apply when: checking in the built desktop app a flow that needs a selected node, or closing a criterion that something shows on the screen in the open AI panel

## renderPanelSource(text) puts the previous text back when the host refuses the parse and no diagram is on screen
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 1 — desktop-ai-panel/US-004 proposal-accept
- Learning: A render that hands renderPanelSource a text restores the panel's previous text when the host rejects the parse and store.nodes is empty, so an AI Accept that rendered its source that way lost the accepted text, and the audit upheld it as a medium runtime defect. To render a text that arrives from outside the panel as Render does, write it into store.dom.sourceInput first and call renderPanelSource() with no text, as startRender in viewer.js does.
- Apply when: adding an entry point in internal/frontend/static/viewer.js that puts a text into the source panel and renders it: an accepted AI change, a paste, an import, a template

## A rule about the open file must say what a save does, because a save moves store.currentFile with no bus event of an open
- Type: recurring-finding
- Recorded: 2026-12-10
- Observed: task 5 — desktop-ai-panel/US-004 proposal-accept
- Learning: A first save of pasted source and a Save As replace store.currentFile with a new path, and model:updated fires for an open and for every redraw in place alike, so only model:saved { store, previousFile } tells a save from an open. The proposal-accept breakdown said a proposal goes out of date when another file opens, compared the path, and missed saves: the audit upheld a medium runtime defect where a Save As turned Accept off.
- Apply when: decomposing or building a feature in internal/frontend that remembers the open file and compares it later (a proposal, a pending action, a cache keyed by file), or writing a criterion such as 'out of date when another file opens'

## clerk land --integrate aborts on a rebase conflict, so the deliverable that lands second rebases onto main itself
- Type: constraint
- Recorded: 2026-12-10
- Observed: desktop-ai-panel/US-004 proposal-accept
- Learning: When a parallel deliverable that changed the same file lands first, clerk land --integrate stops on the conflict and leaves the branch as it was. The second run runs git rebase main, resolves each conflict inside the task commit whose change conflicts so that both deliverables' changes stay, runs task test and records a receipt, then follows clerk step: the audit acceptance and the match against the request are bound to the old code tree and need the run to record them again before clerk land succeeds.
- Apply when: landing a deliverable of /deliver-story or /deliver-feature in trunk mode after a parallel deliverable that changed one of its files landed first, as change-list and proposal-accept both changed internal/frontend/desktop/ai-chat.js

## Plan a shell event subscription in the same task as its first visible effect
- Type: convention
- Recorded: 2026-12-10
- Observed: task 3 — us-004-attempt-progress
- Learning: The attempt-progress breakdown put the ai:progress subscription in platform.desktop.js in one task and the line it shows in the next. So the first task shipped an empty AIChat showAttempt and a platform leaf that stubbed AIPanel.showAttempt with vi.spyOn, and the next task replaced that leaf with one that reads the line on the screen. A subscription task that ends at a module boundary has nothing a caller sees, so its test can only stub the next module.
- Apply when: decomposing a story that adds a shell event in cmd/emod-desktop and its handling in internal/frontend/desktop, or splitting platform.desktop.js wiring from the panel or chat that shows the result

## TestServiceWireKeys reads any local named proposal, change, report, status or usage in a desktop module as a field of the service answer
- Type: constraint
- Recorded: 2026-12-10
- Observed: task 4 — us-005-undo-ai-change
- Learning: TestServiceWireKeys (internal/desktop/binding_names_test.go) scans ai-chat.js for `\bproposal`, `\bchange` and `\breport` followed by a field, and ai-panel.js for `\bstatus` and `\busage`, and requires each field to be a JSON key that ai_service.go writes. In us-005-undo-ai-change a loop variable named `proposal` over the accepted proposals read `proposal.file`, and the suite went red after the fold with 'ai-chat.js reads a field of the proposal that ai_service.go does not write'; renaming it `acceptedProposal` fixed it, because the regex needs a word boundary before the name.
- Apply when: naming a variable, a parameter or a loop variable in internal/frontend/desktop/ai-chat.js, ai-panel.js, ai-settings.js or platform.desktop.js that holds something other than the service answer the guard reads under that name

## A probe module types into the source panel with the native value setter and an input event, not execCommand
- Type: convention
- Recorded: 2026-12-10
- Observed: task 5 — us-005-undo-ai-change
- Learning: In the built desktop app, document.execCommand('insertText') on the focused source panel returned false and changed nothing while the window was not in front, so a probe step meant to turn AI ▸ Undo AI Change off by a typed key read the menu in the wrong state. Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(sourceInput, text) followed by sourceInput.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data })) does what a key does to the page: a native write that bypasses the script-write hook of source-panel.js, then the input event that the viewer and the source panel follow.
- Apply when: writing a probe module for the built desktop app that simulates a typed edit in the source panel, or reading a probe result after a step that types

## A task that adds a test group for a feature that an earlier task already tests puts both groups under one umbrella with shared fixtures
- Type: convention
- Recorded: 2026-12-10
- Observed: task 5 — us-005-undo-ai-change
- Learning: In us-005-undo-ai-change task 4 added a fresh-module group 'telling the shell whether Undo can go back' to platform.desktop.test.js and task 5 added 'the shell asking for an Undo' beside it; each defined the same vi.resetModules beforeEach, the same Status and Edit answers and the same writeSourcePanel, mountPage, sendAndAccept and told helpers. The final audit pass raised it, and the fix was one describe('Undo AI Change') that owns the fixtures once, with the two groups nested under it.
- Apply when: decomposing a story where two tasks each add frontend or Go tests for one feature to the same test file, or building the second such task

## An httptest handler sees a client cancel only after it reads the request body
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 1 — us-006-cancel-ai-call
- Learning: net/http starts the background read that ends r.Context() on a closed connection only when the handler has read the request body to its end. A scratch program showed it: a handler that read the body saw the cancel at once, and one that did not saw nothing in 2 s. The held-request gateway of internal/llm/provider/provider_test.go reads the body first for this reason.
- Apply when: writing an httptest gateway or a stand-in server in Go that holds a request until the client cancels it, or a test that waits on r.Context().Done()

## A built-app check of a Cancel holds marked requests at the stand-in server and logs when the client closes each one
- Type: pattern
- Recorded: 2026-12-11
- Observed: task 4 — us-006-cancel-ai-call
- Learning: A python3 ThreadingHTTPServer on port 11434 reads the body, holds only a request whose body holds a marker (HOLD-REQUEST in the instruction, or in the Model and Cheap model fields of the settings dialog for Check), and sees the close with select on the connection and recv(1, MSG_PEEK) == b''. It logs a timestamp for each arrival and each close, and the probe module records Date.now() / 1000 at each Cancel, so the two logs line up. An unmarked request gets an answer with the source of the request in a fenced hcl block, so the proposal adds no finding.
- Apply when: checking in the built desktop app that a Cancel, an Escape or a close of a dialog ends the request at the provider

## A label that the AI guide quotes in two sections needs sectionOf in TestAIGuide
- Type: convention
- Recorded: 2026-12-11
- Observed: task 5 — us-006-cancel-ai-call
- Learning: TestAIGuide first matched each label against the whole of site/content/docs/ai.md, so a quote of Cancel in 'Set up AI in the desktop app' satisfied the row for the Cancel of the AI panel, and the audit found that the row could not fail for its own section. sectionOf(t, guide, heading, nextHeading) cuts the guide at its headings, and the rows for Cancel read only their own section.
- Apply when: adding a label to TestAIGuide that another section of site/content/docs/ai.md quotes too, such as a button name of the AI panel that the settings dialog also has

## A selection in the viewer is selectedNodeId, which a click makes with the field editor shut
- Type: convention
- Recorded: 2026-12-11
- Observed: task 3 — us-004-selection-highlight
- Learning: store.interaction.selectedNodeId is the one selection: a left click on a block or a copy (UI.selectNode, which maps a copy to its original), the field editor (context menu 'Open field editor') and the bus event node:select all set it. The field editor is open only while #detail-panel shows, and Delete, Backspace, the tooltip and the save of a field key on that node (fieldEditorNode in ui.js), never on selectedNodeId alone. In viewer.test.js, fireMouse(blockFor(id), 'click') selects with the editor shut, and openFieldEditorFor(id) opens the editor.
- Apply when: writing a viewer.test.js leaf that selects a node, adding a reader of the selection in internal/frontend (a key, a tooltip, the AI panel focus), or a story criterion that says the user selects something in the viewer

## In viewer.test.js #dp-content is not inside #detail-panel, so a focus check of the field editor must read dpContent
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 3 — us-004-selection-highlight
- Learning: createRequiredElements in internal/frontend/tests/viewer.test.js puts #dp-content beside #detail-panel, while viewer.html nests it inside. A check written as detailPanel.contains(document.activeElement) works in the browser and is false in every vitest leaf, so a leaf that focuses a field and clicks sees the guard do nothing; read store.dom.dpContent, as readFieldEditor and fieldEditorHoldsFocus in ui.js do.
- Apply when: guarding a gesture in internal/frontend/static on a field of the field editor that holds the focus, or writing a viewer.test.js leaf that focuses a field of the field editor

## The document mouseup clears interaction.pan before the click that ends a pan, and jsdom sends no such click
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 3 — us-004-selection-highlight
- Learning: interaction.js clears store.interaction.pan on the document mouseup, and the browser sends the click after it, so a click handler that returns on interaction.pan never sees a pan: before US-004 a pan on the empty canvas closed the field editor, and a click selection was cleared the same way. ui.js now ignores a click that ends DRAG_THRESHOLD or more from where the press on the canvas started. jsdom sends no click after a mouseup, so only a Playwright leaf, or a vitest leaf that fires the click itself at the release point, shows the order. Chrome sends no click after a block drag, because commitDrag redraws and replaces the pressed block.
- Apply when: adding behaviour to a click on the canvas in internal/frontend/static/ui.js, or testing a gesture that ends a pan or a drag

## A change that gives a new state the shared hl highlight must list every caller of clearHighlights
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: task 2 — us-004-selection-highlight
- Learning: US-004 made each selection own the hl highlight, and the close button of the diagnostics panel and a click on a diagnostic of a stale diagram still called clearHighlights, so they stripped the highlight of a selection and left its dim; the audit found it, not the breakdown. The highlight has many owners (the diagnostics panel, a context or aggregate label, an arrow click, the appearances of a screen, the selection), and each clear must leave the others' highlight alone; ui.js uses clearHighlightsUnlessSelected for the diagnostics.
- Apply when: decomposing or building a story that adds an owner of the hl highlight or of dims-arrows in internal/frontend/static, such as the chain highlight of model-queries US-005

## A lookup of a node by name finds nodes the visibility tree hides; drawn means a layout position
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 5 — us-004-selection-highlight
- Learning: store.nodes and store.nodeById hold the nodes that the visibility tree hides, and only store.layoutPositions lacks them. Model.nodeNamed (the lookup behind node:select) counts an element as drawn when its original or a copy has a layout position (Model.drawnIdOf), and node:select centres on that drawn node; a lookup that skips this selects a hidden node, which dims every block and moves nothing.
- Apply when: finding a node in internal/frontend by its kind and name or by any key from outside the canvas (the AI panel, a search, a deep link), or centring the canvas on such a node

## Check the emod diagram --serve page from a scratch main that calls viewer.ServeViewer, since the CLI opens the default browser
- Type: pattern
- Recorded: 2026-12-11
- Observed: task 3 — us-004-selection-highlight
- Learning: RunDiagramServe in internal/cli/diagram.go serves on a random port, prints no address, and opens the default browser of the machine. To drive the served page with Playwright, put a scratch main inside the module that runs oracle.Run, export.ExportDiagramJSONDiagnostics and viewer.ServeViewer(0, json) and prints the address, run it in the background, and point a node script under e2e-viewer at the address; move the scratch files out of the repo afterwards, because .scratches is not gitignored here.
- Apply when: checking a viewer change in the page that emod diagram --serve serves, such as a story criterion that names --serve beside the web viewer and the desktop app

## A criterion that an answer equals what an emod command prints must cover a source that does not parse
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: task 2 — us-007-ask-service
- Learning: The page sends the text of the source panel, which can fail to parse, and every file-taking emod command refuses such a source with its parse errors (parseModelFile in internal/cli/parse.go), while oracle.Parse still recovers a partial model. The US-007 ask-service breakdown said facts are what emod references and emod trace print and left this case out, so its first build gave query answers of the recovered model and audit round 1 raised it; the fix gives the parse errors, one on each line, as each fact.
- Apply when: decomposing a story whose criterion says that an AI call, an MCP tool or a desktop service answers the same as emod references, emod trace or another file-taking command, for a source that the page or a caller sends

## A form that the prompt asks a model to write is read back with spaces allowed around its parts
- Type: convention
- Recorded: 2026-12-11
- Observed: task 3 — us-007-ask-service
- Learning: internal/ai/ask cuts citations of the form [[kind:Name]] out of a model answer; audit round 1 reproduced that [[event: RoomHeld]], with one space, marked a declared element not in the model. The pattern now allows spaces and tabs around the kind and the name, and a name starts with no space and holds no newline or bracket; the prompt writes the form and the cut reads it from the same constants.
- Apply when: writing code in internal/ai or internal/llm that reads back a marker, a tag, a citation or another inline form that a system prompt asks the model to write

## A NotContains of an API key fragment over an answer that holds a t.TempDir path fails by chance
- Type: constraint
- Recorded: 2026-12-11
- Observed: us-007-ask-service
- Learning: The leaf of TestAIService/clear/refusals for a credentials file that does not parse requires that the answer holds no 4417, but the answer names the credentials file under t.TempDir, whose random folder name can hold 4417; on 2026-12-11 the folder was ...cr3023441715 and task test failed with no change to that code, then passed on the next run. A failure of that leaf alone is this chance, not a regression.
- Apply when: reading a failure of a NotContains of 4417 or another short key fragment in internal/desktop/ai_service_test.go, or writing a leaf that an answer which names a file under t.TempDir hides the API key

## clerk mutants with the base of the run shows caller gaps that the runs of each task never showed
- Type: constraint
- Recorded: 2026-12-11
- Observed: us-007-ask-service
- Learning: Each task's clerk mutants compares with the commit before it, so a package that one task writes and a later task calls from another package (internal/ai/ask, then AIService.Ask in internal/desktop) shows no caller gap until the audit step runs clerk mutants --base <the base of the run>; it then listed five lines of internal/ai/ask that the tests of internal/desktop do not run. Close each one with clerk mutants accept <file>:<function> and a reason that names the leaf of the package's own tests that runs the line, when the caller passes the value through with no branch of its own.
- Apply when: running clerk mutants --base <the base of the run> at the audit step of a run where an early task adds a package and a later task wires it into a caller in another package

## WKWebView skips an a href on Tab, so a name that the desktop page must reach by Tab is a button that looks like a link
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 2 — us-007-ask-mode
- Learning: The desktop app runs in WKWebView, where tabFocusesLinks is off by default and the repo does not turn it on, so Tab never moves to an <a href>; it reaches buttons and form controls when the macOS keyboard navigation setting is on. The ask mode of us-007 first made each answer name an <a href="#">, a jsdom leaf passed on tabIndex 0 (jsdom gives that to every a[href]), and audit round 2 raised it; a <button type="button"> styled as a link (inline, no border, background or padding, link colour, underline) is reached by the rule of Send, and the built app showed it in line with the text.
- Apply when: adding a clickable name, a link or another control to internal/frontend/desktop or a panel of the desktop app that a keyboard user must reach with Tab, or writing a jsdom leaf that claims a control is in the tab order

## A TestAIGuide row whose source text is a bare word can match an identifier and never fail
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: task 5 — us-007-ask-mode
- Learning: TestAIGuide checks a label with strings.Contains over the whole source file, so a row {inChat: "Cancel"} passes for ai-chat.js through the identifier focusCancelAfter even after the button text changes; audit round 1 of us-007-ask-mode found it in the gaps. Write the label as the source writes the string, with its quotes ("'Cancel'", "'Ask'"), and inject a rename of the label to see the row fail.
- Apply when: adding a row to TestAIGuide in internal/desktop/ai_guide_test.go, or any guard that finds a UI label in a JS source file with strings.Contains

## A built-app check of AIService.Ask answers with [[kind:Name]] citations and compares the fenced facts of the user turn with emod references
- Type: pattern
- Recorded: 2026-12-11
- Observed: task 4 — us-007-ask-mode
- Learning: The stand-in OpenAI server answers a question with text that cites elements as [[event:RoomHeld]], [[invariant:OneOutstandingHoldPerRoom]] and a name the model does not declare, so the chat shows links, a link that the diagram cannot select, and the mark (not in the model). The user turn holds each fact as compact JSON in a fenced block after a heading such as 'What references the event RoomHeld (emod references --kind event):'; parse that block and compare it with json.load of 'emod references <file> RoomHeld --format json', which is what proved the facts in us-007-ask-mode.
- Apply when: checking AIService.Ask, or a later AI feature that sends the facts of emod references or emod trace, in the built desktop app with a probe module and a stand-in OpenAI server

## A leaf that a prompt names each item of a list checks the item at the start of a line
- Type: convention
- Recorded: 2026-12-12
- Observed: task 5 — us-003-generator-draft
- Learning: In internal/ai/generate a \b-bounded require.Regexp for each topic could not fail, because a fixed sentence of the prompt also holds the word, so the leaf matches (?m)^\W*<item>\b. That pattern is still too loose for a text with a fenced example: in prompt/dsl-summary.md it matched the indented code line "source = external(...)" and kept passing with the section of source removed. For such a text, require a heading or a list marker: (?m)^(#+|-)[ \t]+`?<item>\b.
- Apply when: writing a test that a system prompt, a user prompt or an embedded prompt file names each value of a set (topics, kinds, rule names, constructs) at the start of a line, especially when the text also holds a fenced example
## A rule description is prompt text, so it writes DSL syntax as the parser reads it
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 2 — us-011-dcb-brief
- Learning: Each description in internal/linter/descriptions.go reaches the model through grounding.Text() and dcb.SystemPrompt, right after the DCB brief, and the user through emod lint --explain. The description of spec/given-outside-boundary wrote tag(key = field) and and/or/not, which the parser rejects, so the DCB prompt taught two syntaxes for one term. internal/ai/dcb/prompt_test.go now fails on a tag term that is not tag(key, field), and TestLintExplain in internal/cli/lint_test.go pins phrases of that description and fails only in the full suite.
- Apply when: editing a rule description in internal/linter/descriptions.go, or any text that an AI prompt of internal/ai quotes, when it writes a construct of the emod language

## An option of an AI request that changes only the prompt is guarded at the prompt, not by check leaves at each layer
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: task 3 — us-011-dcb-brief
- Learning: The breakdown of us-011-dcb-brief gave the conversion flag a leaf that a clean conversion converges, a leaf that a baseline finding is not added, and a service leaf that an added record names aggregate-in-dcb-mode. The audit raised all three as repeats: ConvertToDCB changes only the system prompt, and the proposal leaves of TestPropose already pin convergence and the baseline match. Plan the criteria of such an option on what it changes (the system prompt, its refusal), and show the findings of the check at one layer.
- Apply when: decomposing a story that adds an option to edit.Request, AIService.Edit or another AI request that changes the prompt but not the check or the repair loop

## An example in a prompt text is the model to copy, so it shows what the text teaches
- Type: convention
- Recorded: 2026-12-11
- Observed: task 1 — us-011-dcb-brief
- Learning: The audit raised the only example of the DCB brief, a cut of examples/dcb_model.emod, because it declares no invariant but gives a command a decides_on, against the brief's own rule. The fix kept the cut for its form and added a worked conversion with two invariants, specs and ||, which oracle.Check and an emod fmt equality guard. Neither examples/dcb_model.emod nor the Reading Room model of docs/dsl-reference.md section 4, which joins two invariants about two entities with &&, is a worked example of choosing a DCB boundary.
- Apply when: choosing or writing an example for a system prompt, a brief or a guide in internal/ai, especially one about DCB boundaries, or citing examples/dcb_model.emod or the Reading Room model as a model of a boundary

## A per-slice list over a model-wide lint rule needs two scopes: the items a finding joins, and the slice that owes it an item
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: spec/no-rejection-path matches a command by name across the model, so the spec of a gap in one slice closes the finding of a same-named command in another slice or context. The spec-gaps breakdown used one model-wide rule for both questions, and round 1 of the audit raised it as medium: the story wants a finding to join every gap whose spec closes it, and still to belong to a gap of its own slice.
- Apply when: decomposing a story that turns the findings of a lint rule into a per-slice list (gaps, suggestions, a panel row per slice), when the rule matches constructs by name across the model

## model.AllSlices allocates and sorts on each call, so a per-element linter predicate must not call it
- Type: constraint
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: Model.AllSlices and Context.SliceRefs build a new list and sort it by position on each call. linter.NoRejectionPath called AllSlices once for each command that Lint visits, and Lint took 1.0 ms instead of 0.11 ms at 200 commands; a walk over context.Slices and aggregate.Slices with no sort brought it to 0.13 ms.
- Apply when: exporting a predicate for one element from internal/linter, or calling AllSlices or SliceRefs inside a loop over commands, events or specs

## A new library fixture owes internal/test/models.go its Model function, and its written form a leaf of TestFormatHCL
- Type: convention
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: Each *LibraryLending constant has a <Name>Model(t) in internal/test/models.go, and the audit raised test.SpecGapLibraryLending for parsing by hand. A leaf that the fixture is in the form that emod fmt writes belongs in TestFormatHCL of internal/formatter, not in TestCheck of internal/oracle. Put both in the task that adds the fixture: clerk fixup mark refuses models.go and formatter_test.go later, because no commit of the run touches them.
- Apply when: adding a constant to internal/test/fixtures.go, or writing a criterion that formatter.Format gives a fixture back byte for byte

## A result type that holds a slice with its context and its aggregate embeds ast.SliceRef
- Type: convention
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: specs.Gap first held a field Slice of type ast.SliceRef, so callers wrote gap.Slice.Slice, and the final pass of the audit raised it under one word for one concept. Embedding ast.SliceRef lets a caller read gap.Slice, gap.Context and gap.Aggregate.
- Apply when: adding a type that carries an ast.SliceRef, such as a gap, a suggestion result or a panel row for a slice

## clerk mutants leaves a mutant of the Lint walk alive that only TestCheck in internal/oracle kills
- Type: constraint
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: For internal/linter/linter.go, clerk mutants runs the tests of internal/linter and not those of internal/oracle or internal/specs. A break in the context or invariant loop of checkInvariantNeverExercised lived, while the leaf 'names every invariant a model of lending declares without a rejection' of TestCheck failed when the same fault was put in by hand.
- Apply when: closing a LIVED row of clerk mutants in internal/linter/linter.go, or removing linter leaves that an audit calls duplicates of oracle leaves

## Audit fixes in one file that several tasks share fold by hunk group, one --onto at a time
- Type: pattern
- Recorded: 2026-12-11
- Observed: us-002-spec-gaps
- Learning: Tasks 2 to 6 of spec-gaps all changed internal/specs/gaps.go and gaps_test.go. The fold worked when each intermediate file was the committed file plus the hunks of the tasks marked so far (git diff -U0, applied from the bottom up), marked with clerk fixup mark --onto the task's commit, and the files outside the fold were set aside in /tmp and not stashed before clerk fixup replay.
- Apply when: folding audit fixes with clerk fixup when one file holds work of several tasks, or when clerk fixup mark refuses because several commits touch a file

## A call that the AI panel starts from outside the panel must move the focus to Cancel, or Escape does not stop it
- Type: recurring-finding
- Recorded: 2026-12-11
- Observed: task 3,4 — us-011-dcb-conversion
- Learning: Send, Try Again and Run again move the focus to Cancel through focusCancelAfter in internal/frontend/desktop/ai-chat.js, and the Escape listener sits on the panel. Convert to DCB, started from the context menu of the viewer, left the focus on the document body after the menu closed, so an Escape right after the click did not stop the call (audit round 1 of us-011-dcb-conversion); convertToDCB now focuses Cancel after it starts the call, and the leaf presses Escape on document.activeElement.
- Apply when: adding an entry point that starts an AI call from outside the AI panel (a menu item of the viewer, a native menu item, a key), such as Suggest specs for a slice, or writing the Escape leaf for such an entry point

## An AI call that a menu item binds to one model element checks that the element still qualifies at each send, Try Again and Run again included
- Type: convention
- Recorded: 2026-12-11
- Observed: task 3,4 — us-011-dcb-conversion
- Learning: The breakdown of us-011-dcb-conversion said that Try Again and Run again send the conversion of the same context again, whatever the diagram holds then. The audit raised that Run again after an edit or after another file opened sends a paid call for a context that is gone or already in mode dcb, and a design check raised that the chat checked the rule only on a resend while the menu checked it on the first send. The chat now checks AIChat.canConvertToDCB against store.nodeById on each send and shows a notice under Send when it refuses.
- Apply when: decomposing or building an AI action that a menu item starts for one model element (convert a context, suggest specs for a slice): write in the breakdown what the first send, Try Again and Run again do when the element no longer qualifies, and which module owns that rule

## In internal/frontend, context menu and ctx name the right-click menu, and apply names a built-in menu action
- Type: constraint
- Recorded: 2026-12-11
- Observed: task 2,4 — us-011-dcb-conversion
- Learning: showContextMenu, interaction.ctxMenu, CtxActions and .ctx-menu-item name the right-click menu of any target, and CtxActions.apply runs a built-in item, so contextMenuItems for the items of a DSL context and appliesTo for the predicate of an item were raised by the final audit pass and by three design checks of us-011-dcb-conversion. The items that a module outside the viewer adds are added items: addItemForContexts, store.addedItemsForContexts, addedItemsOfMenu, runAddedItem, offeredFor.
- Apply when: naming anything about the right-click menu of the viewer, or about the menu of a context or an aggregate, in internal/frontend/static or internal/frontend/desktop, or writing the words list of a design.yaml for such a task

## A desktop module that reads or writes a new field of the page store, or a new key of an answer, also changes the hand-built stores of ai-panel.test.js and platform.desktop.test.js
- Type: convention
- Recorded: 2026-12-12
- Observed: task 4 — desktop-ai-panel/US-008 finding-marks
- Learning: ai-chat.test.js, ai-panel.test.js and platform.desktop.test.js each build their own hotelStore and their own stub answers, and the panel and the platform mount the real chat, the real panel and AIFindings. In us-004-change-list a chat that read store.interaction failed both other suites; in us-011-dcb-conversion AIPanel.mount wrote store.addedItemsForContexts, a field of createStore, and platform.desktop.test.js needed it too; in us-008-finding-marks AIFindings called UI.setAddedMarks, which reads store.addedMarks and store.dom.svg, a field that the hand-built stores never had. A field that a UI function called from a desktop module reads counts too. When no task lists the file, clerk fixup mark refuses it as untouched and the fix needs a hand-made fixup! commit.
- Apply when: decomposing or building a task that makes internal/frontend/desktop/ai-chat.js, ai-panel.js or ai-findings.js read or write a field of the page store, call a UI function that reads one (store.dom.svg included), or read a new key of an AIService answer; list platform.desktop.test.js and ai-panel.test.js in its files
## slices.SortFunc is stable for 12 items or fewer, so a test that a sort keeps the order of equal items needs 13 or more
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 3 — us-001-semantic-review
- Learning: slices.SortFunc runs an insertion sort, which keeps the order of equal items, on a slice of 12 items or fewer, so the leaf of us-001-semantic-review that sorted 3 findings at one position passed with SortStableFunc changed to SortFunc, and the audit raised it as a test that cannot fail. With 16 findings at one position and one finding that sorts before them, SortFunc reorders them and the leaf fails.
- Apply when: writing or reviewing a test that a sort keeps the order of equal items (slices.SortStableFunc, sort.SliceStable, sort.Stable), or closing a mutant that swaps a stable sort for an unstable one

## A folded test that calls a helper of a later task replays clean and leaves its target commit uncompilable
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 3 — us-001-semantic-review
- Learning: In us-001-semantic-review an audit fix rewrote a leaf of task 3 with the test helpers findingText, answerOf and summaries, which task 4 added to the same test file. clerk fixup replay folded it with no conflict, because no hunk touched the lines of the helpers, and the task 3 commit then failed to compile. Write a fix for an earlier task with only the names that exist at its commit, and after each replay run the package tests at each task commit in a detached scratch worktree.
- Apply when: folding an audit fix into an earlier task commit when the fix uses a test helper, a fixture, a constant or a type that a later task added, or reading a clean clerk fixup replay as proof that each task commit builds

## internal/ai/review and internal/ai/edit each walk every declaration of a model, so a third consumer lifts one walk into internal/query
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 2 — us-001-semantic-review
- Learning: The private declarations of internal/ai/review/element.go and the private elements of internal/ai/edit/changes.go walk the same ten kinds, both homes of a slice, the event of a translation and both homes of an invariant, each with its context, aggregate and slice. The final pass of the audit of us-001-semantic-review raised the copy, and the boundaries of its breakdown kept internal/ai/edit and internal/query unchanged. query.Kind has no aggregate, slice or spec kind, so the lift also adds those kinds to internal/query.
- Apply when: decomposing a story that finds or lists every declaration of a model with its context, aggregate and slice, such as the mark of a review finding on the diagram or the move of a finding in the LSP, or adding a kind or a home of a declaration to the DSL

## A prompt criterion of a story can contradict the worked example of the same story; read each one against the worked draft when planning
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 6
- Learning: US-003 asked the draft prompt for 'a translation for each external system', but the worked draft of docs/proposals/ai/04-model-from-conversation.md, which the story says passes, gives the mail provider an event with source = external(...) and no translation. In docs/dsl-reference.md a translation is the outbound integration, and an inbound system is an external event. The run found the conflict only at match-request and had to ask the orchestrator; the answer kept the outbound reading. Check each house rule of a prompt against the worked example of its story before the breakdown is written, and state the reading in the task.
- Apply when: decomposing a story of internal/ai whose criteria list rules for a system prompt (house rules, what the draft holds) and that also cites a worked example draft

## A whole model that must pass the check with no diagnostic needs a field beyond the ID on each event
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5
- Learning: clickbait-event reports an event whose only field is an ID, such as bookingId, so an example in prompt/dsl-summary.md failed oracle.Check until each event got a field of the domain (amount, confirmedAt). emod fmt also writes a slice's command before its view and aligns 'command -> event:    ', so a fenced block that must equal formatter.Format follows that layout.
- Apply when: writing an emod example for a prompt file, a brief or a fixture that a test requires to pass oracle.Check with no diagnostic and to equal formatter.Format

## An emod string is an HCL string, so a double quote, a line break and a template sequence round-trip through escapes
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4 — us-002-spec-suggestions
- Learning: The parser reads a string literal through HCL, which decodes \", \n, \\ and $${, and formatter.quotedTokens writes a value with hclwrite.TokensForValue, so a name or a payload string with a double quote, a line break, a backslash, ${x} or %{y} formats and parses back unchanged; the leaf on writable strings in internal/ai/suggest/suggest_test.go checks it. Still write strings through hclwrite and never with %q, which writes Go escapes such as \x that HCL does not read and leaves ${ unescaped.
- Apply when: emitting emod source text from Go (the formatter, codegen, LSP edits, an AI answer turned into AST), choosing hazard characters for a round-trip test, or deciding which strings an answer or a criterion may hold

## A render that refuses what the check already reports leaves no answer that closes some gaps and not others
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 4 — us-002-spec-suggestions
- Learning: The spec-suggestions breakdown had its render refuse an answer that gives a gap no spec, while Task 3 and Task 6 needed such an answer to reach the check (its open finding in the diagnostics, 1 closed in the progress line); with both, every valid answer closes all gaps or is refused. The run sent a gap with no spec to the check instead and recorded the decision.
- Apply when: decomposing an AI feature whose answer passes a render or parse step that can refuse it and then the check, when a criterion or a progress count reports the part of an answer that the check accepts

## A provider gets the keys of a request schema sorted, because schema.Output keeps the schema as a map
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 3 — us-002-spec-suggestions
- Learning: schema.Parse decodes llm.GenerateRequest.Schema into a map[string]any and both adapters send Output.Document(), so the order of properties that a feature writes (for example with jsonschema.Schema.PropertyOrder) never reaches Anthropic or OpenAI. A design check showed that the jsonschema-go builder the run added for that order bought nothing, and the run went back to plain maps.
- Apply when: building a JSON Schema for llm.GenerateRequest.Schema, choosing a schema builder, or relying on the order of properties to guide the order in which a model writes an answer

## A request schema built from Go maps writes an empty list as null unless the code makes the list
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 3 — us-002-spec-suggestions
- Learning: slices.Sorted(maps.Keys(m)) of an empty map and a nil []any both marshal as null, so an element with no fields got "required": null and a gap with no boundary event got "anyOf": null; JSON Schema needs arrays there and OpenAI strict mode sends the schema as is. Build such lists with slices.AppendSeq(make([]T, 0, n), …), and give an array that can take nothing "items": false.
- Apply when: building a JSON Schema in Go for a structured answer, especially enums, required lists and anyOf over model elements that can be empty

## A new package must not take a name that another internal package owns, even when the proposal names both
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 3 — us-002-spec-suggestions
- Learning: The plan approved internal/ai/specs beside internal/specs because docs/proposals/ai/05-spec-suggestions.md names both; two design checks and the final audit pass raised it under naming.md section 1, and the run renamed it to internal/ai/suggest (suggest.Specs) in its last commits, after the next deliverable had planned against the old name.
- Apply when: decomposing a story or a deliverable that adds a Go package, especially one whose name a proposal gives, or reviewing a plan that accepts two packages with one name

## A task that adds a function whose signature returns an error owns what that error does
- Type: convention
- Recorded: 2026-12-12
- Observed: task 1 — us-002-spec-suggestions
- Learning: The spec-suggestions breakdown put repair.WithAssemble(func(answer string) (string, error)) in Task 1 and the behaviour of the error of assemble in Task 2, but the Task 1 code had to handle the error to compile, so the branch and its leaf landed in Task 1 and a Task 2 criterion was met before Task 2 began.
- Apply when: decomposing a story that adds an option, a callback or a function whose signature returns an error, when a later task describes what that error does

## A fresh worktree has no internal/frontend/generated, so task test fails in setup until task build:wasm runs
- Type: constraint
- Recorded: 2026-12-12
- Observed: us-002-confidence-threshold
- Learning: internal/frontend/embed.go embeds generated/*, which git ignores, so in a new worktree task test:unit reports [setup failed] for cmd/emod, internal/cli, internal/frontend, internal/pipeline and internal/viewer with 'pattern generated/*: no matching files found', and no test of the run is at fault. task build:wasm writes the folder (emod.wasm and wasm_exec.js), and the suite then passes.
- Apply when: running the suite step of a run in a new worktree, or reading [setup failed] for packages that import internal/frontend

## Two tasks whose criteria use the same example on one path give one leaf that the other subsumes
- Type: convention
- Recorded: 2026-12-12
- Observed: task 1,2 — us-002-confidence-threshold
- Learning: In us-002-confidence-threshold the criterion of Task 1 (with no option, 0.70 stays and 0.69 drops) and the criterion of Task 2 (findings at 0.69, 0.5, 0.7 and 0.9 give two findings and the count 2) ran the same inputs with no option, so the Task 2 leaf failed for every reason that the Task 1 leaf did, and audit round 1 raised the Task 1 leaf as a redundant test. When a later task adds a number or a field about a filter that an earlier criterion tests with an example, write in the later criterion that it extends the leaf of the earlier one, or give it inputs away from the earlier boundary.
- Apply when: decomposing a story where a later task reports a count, a field or a total about the same filter or check that an earlier task's criterion tests with an example value

## A design.yaml words list that leaves out the verb of the main action lets the code take the verb of the story title
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 1 — us-002-confidence-threshold
- Learning: The title of semantic-model-review/US-002 says 'Leave out' and its criteria say 'drops'. The words list of the planned design named the count (below threshold) and not the verb, so the method became leaveOutBelowThreshold while the tests and the design said drop, and the final-pass guidelines lens raised two words for one concept. Later tasks had changed both lines that held the name, so clerk fixup could not fold the rename into Task 1; a loop over each commit (git read-tree -u --reset <commit>, the same perl substitution, git commit -C <commit>) rebuilt the three commits.
- Apply when: writing the words list of a design.yaml for a story whose title and criteria use different verbs for one action, or naming the function or method that does the main action of a story

## A float range check refuses NaN only when it is written as inside the range
- Type: pattern
- Recorded: 2026-12-12
- Observed: task 3 — us-002-confidence-threshold
- Learning: internal/ai/review/option.go checkThreshold returns nil when 'threshold >= 0 && threshold <= 1' and an error otherwise, which refuses NaN and both infinities. A check that gives the error when 'threshold < 0 || threshold > 1' lets NaN through, because each comparison with NaN is false; no mutant operator makes that form, so a proposed mutant (clerk mutants --proposals) showed that the NaN leaf kills it. Task 3 of us-002-confidence-threshold was rated medium for want of this precedent and went green on the first try.
- Apply when: refusing a float64 option, setting or input outside a range, or rating the certainty of a task that does

## The DSL reference calls each then shape of a spec an outcome, so text about event outcomes must not say a rejection spec has none
- Type: convention
- Recorded: 2026-12-12
- Observed: task 2 — us-001-outcome-rule
- Learning: docs/dsl-reference.md uses 'outcome' for each then shape of a spec: the event list is the success outcome, rejected(...) is the failure outcome, and view(...) and command(...) are a view outcome and a command outcome. The first description of spec/outcome-without-spec said that a rejection, view or command spec 'states no outcome'. The final audit pass raised it, because emod lint --explain then disagreed with the reference that sends the reader to it. The description now says that such a spec 'names no event, so it does not stop the finding'.
- Apply when: writing a rule description, a prompt text, a gap kind, a message or a test name about the outcome of a command or of an event entry, such as the outcome gap of spec-suggestions US-003 in internal/specs

## A task that ends at the call of an AI feature already sends the user's data, so its blast radius is the send's
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 1 — us-002-ai-specs-command
- Learning: The ai-specs-command breakdown rated the task that adds emod ai specs 'up to the call of suggest.Specs' low blast radius ('makes no model call'), and rated the next task high because it 'makes the command send the source'. The call in the first task already sent the slice source with the API key to the provider; the next task only printed lines. Rate the task that first calls a model-calling function (suggest.Specs, edit.Propose, repair.Generate) with the blast radius of the send, whatever the output tasks after it add.
- Apply when: assessing the blast radius of the tasks of a CLI command or a desktop entry point that calls an AI feature, when the call and its output land in different tasks

## provider.Connect gives each adapter the effort of the configuration as its default, so a request on the wire cannot show that a caller passed cfg.Effort
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4 — us-002-ai-specs-command
- Learning: provider.Connect sets the DefaultEffort of the anthropic and openai adapters from cfg.Effort, and each adapter sends that default when a request has llm.EffortUnset. In emod ai specs, a change of cfg.Effort to llm.EffortUnset in the call of suggest.Specs left every gateway leaf on the effort green. A leaf through a stand-in gateway pins the effort that reaches the provider; to pin the argument that a caller passes, read the Effort of the requests of llm.Fake.
- Apply when: writing a test that the effort of a flag or of the configuration reaches a model call, or judging whether a gateway leaf guards the effort argument of an AI feature

## The Anthropic SDK retries a 500 from a stand-in gateway, so a gateway with no answer queued receives three requests
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 3 — us-002-ai-specs-command
- Learning: apiGateway in internal/cli/ai_test.go answers HTTP 500 when its queue is empty, and the anthropic SDK retries the 500, so one failing call records three bodies and takes about 1.3 s. A leaf of a model call that fails counts the requests through llm.Fake and ErrNoMoreResponses, or asserts only the exit code through the gateway.
- Apply when: writing a test of a model call that fails through apiGateway or another httptest server in front of the anthropic adapter

## A paragraph on the data that leaves the machine must be written from the builder of the request, not from the story's list
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 5 — us-002-ai-specs-command
- Learning: The story listed what emod ai specs sends, and the paragraph written from that list left out that the user turn copies each declaration from another slice whole, as the file writes it, with its description and comments, and names the context and the aggregate; audit round 1 raised it as a wrong privacy claim. Read the functions that build the request (userTurn, systemPrompt and schemaOf in internal/ai/suggest) and list what each one copies from the file, including the path in each lint finding.
- Apply when: writing or reviewing the paragraph of a feature in 'Data that leaves your machine' of site/content/docs/ai.md, or a story criterion that lists what a call sends

## jsdom moves the focus into a hidden AI panel, so a leaf on document.activeElement cannot see a call started before the panel opens
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5 — us-008-review-run
- Learning: AIPanel.review must call setOpen(true) before the chat starts the review, because the chat focuses Cancel at the start and WebKit gives no focus to a control in a hidden panel, so Escape then does not stop the call. In us-008-review-run the swapped order passed every leaf, because jsdom focused Cancel inside the hidden aside; a focusin listener on the panel that records isOpen() at the moment the focus moves is the leaf that fails on it.
- Apply when: adding an entry point that opens the AI panel and starts a call in one step (a native menu item such as AI ▸ Review Model, a context menu item, Send to AI panel of a finding, New Model from Description), or writing the focus and Escape leaves for one

## clerk mutants gives no verdict on any file of a change that touches internal/frontend JS, Go files included
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5 — us-008-review-run
- Learning: The vitest project in internal/frontend has no @vitest/coverage-v8 or @vitest/coverage-istanbul, so clerk mutants exits 2 as soon as a JS file of internal/frontend is in the change, and clerk finish and clerk audit accept then pass with mutants 'not checked' for the Go files of the same change too. In us-008-review-run task 5 (cmd/emod-desktop/ai_menu.go with ai-panel.js) and the final --since-last-run (pipeline.ReportedFilename) got no mutant; each Go gate there was proved only by a hand mutation.
- Apply when: building a desktop task or an audit fix that changes a Go file and a JS file of internal/frontend together, or reading a clerk finish or clerk audit accept reply that says mutants not checked; run clerk mutants while only the Go change is in the tree, or prove each Go gate by hand

## The lane SVG of emod diagram names no slice
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5 — us-009-draft-service
- Learning: diagram.ExportSVG writes text for the four lanes, each context and the name of each command, view and event, and no slice name: only the Mermaid and ASCII exporters write slice names. The draft-service breakdown of US-009 planned two criteria on slice names in the SVG of a draft; the audit raised them, and the orchestrator chose to reword them to the element names and to the x of a moved view against the event that it subscribes to.
- Apply when: writing an acceptance criterion or a test that the SVG of emod diagram, or an AI answer or a desktop view that carries it, names a slice or orders boxes by the name of a slice

## Draft.Rules keeps the order of the draft as the model wrote it, which arrange.Model can change
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4 — us-009-draft-service
- Learning: generate.DraftModel reads the rule comments from the parse of the raw draft, in the order of its slices. arrange.Model can move a view slice and the rule comment above it later in the text, so after the arrange the rules list and the arranged source can disagree on order; another order needs the rule pattern, which is private to internal/ai/generate.
- Apply when: building a surface that arranges or formats a generated draft and also shows Draft.Rules or Draft.Assumptions, such as emod ai generate or the draft view of the desktop AI panel, or writing a criterion on the order of the rules of a draft

## oracle.Parse gives a blank source no diagnostic, and diagram.ExportSVG draws its empty lanes
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5 — us-009-draft-service
- Learning: A parse of an empty or blank source reports nothing, and diagram.ExportSVG of that model returns an SVG of the empty lanes, so code that draws the source of an AI answer must check for a blank source itself. In US-009 draft-service the mutant that removed that check in svgOf failed the leaf for a draft whose last answer holds no source. Compare oracle.Check, which also calls an empty source clean.
- Apply when: drawing, exporting or formatting a source that an AI answer holds and that can be empty, such as the svg of a draft or a preview of an edit

## Two stories that add AIService methods conflict at each anchor, and git cuts the hunks through the function bodies
- Type: pattern
- Recorded: 2026-12-12
- Observed: us-009-draft-service
- Learning: When two deliverables each add a bound method, its request decoder, its helpers, its wire types and a test group to internal/desktop/ai_service.go and ai_service_test.go, both insert after the same anchors (after Ask, askRequestIn, answerPartsOf, the type answer). git then reports a both-added conflict at each anchor, and moves the shared closing lines (return string(b) and the brace) out of the hunk. The right resolution is the side of main, then those shared closing lines, then the side of the branch; taking one side drops a method of the other story, and a union leaves a function with no closing brace. In US-009 draft-service after US-008 review-run, this covered every hunk but the import line and the const block.
- Apply when: rebasing a deliverable onto another story that added a method, its types or its test group to internal/desktop/ai_service.go or ai_service_test.go, or reading a conflict hunk there that starts inside one function and ends inside another

## A design-check agent needs the prompt text in its prompt, and the commits that hold the change after a fold
- Type: constraint
- Recorded: 2026-12-12
- Observed: us-003-outcome-specs
- Learning: clerk design prompt names the last commit of the branch, but after clerk fixup replay the design change sits in the commit of its first reader; and the Agent tool sends a prompt verbatim, so a $(cat <file>) in it reaches the agent unexpanded. In us-003-outcome-specs the first design-check agent got the literal $(cat ...) and the wrong commit, and needed a second message.
- Apply when: spawning the semantic-reviewer of a design check, the run-verifier, or any agent whose prompt clerk printed to a file, especially after a fix was folded into an earlier commit

## Each gap kind maps to a form of then through specs.Kind.ThenForm, and four readers in internal/ai/suggest switch on the form
- Type: pattern
- Recorded: 2026-12-12
- Observed: task 4 — us-004-view-automation-specs
- Learning: Kind.ThenForm answers RejectedForm, EventsForm, ViewForm or CommandForm, and an empty form for a kind that it does not map; answerSpec.thenFor and thenOf switch on it, and systemPrompt and thenSchema check it with sliceGaps.asksFor. The when of a spec has its own owner, specs.Gap.When (the Command of the gap, else its OnEvent, else no when), and whenSchema, answerSpec.whenFor and whenOf read it. A new form needs a constant, a case in Kind.ThenForm and a case or check in each of the four readers; a new source of the when changes only Gap.When. A bool method was replaced in a design check of us-003-outcome-specs, because each kind that it did not name fell into the rejection branch of every reader; the design check of us-004-view-automation-specs found schemaOf still building the when choices from Gap.Command and Gap.OnEvent after the rule moved to Gap.When.
- Apply when: adding a gap kind to internal/specs, a then form or a source of the when to the spec suggestions of internal/ai/suggest, or moving a rule about the shape of a spec onto specs.Gap
## A list of model variants in a test needs one parse for each variant when a helper edits the model in place
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 2 — us-003-outcome-specs
- Learning: withOnlyRejectionSpecs and withoutRejectionSpecs in internal/specs/gaps_test.go delete specs from the *ast.Model that they get. Fixture entries that shared one oracle.Parse made the entry 'as it is' read the edited model, so the agreement leaf never checked the fixtures as written, and audit round 1 of us-003-outcome-specs raised it. Give each variant its own parse with a read() closure, or a copy as test.WithoutSpecs makes.
- Apply when: building a list of model variants in a test with a helper that edits an *ast.Model in place, such as repositoryModels in internal/specs/gaps_test.go

## The validator resolves the names of a flow entry across the model, so a list that resolves them in one context leaves findings of a valid model without an item
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 5 — spec-suggestions US-003 command-specs
- Learning: The story of us-003-outcome-specs asked for a gap for each finding of spec/outcome-without-spec, and the breakdown resolved the command and the event of each entry in the context of the slice, as rejection gaps do. The audit raised a model that validates, with findings for entries that only another context declares, and no gap for them; the run declined it and stated the limit in the AI guide. us-003-command-specs then gave first specs to commands that no spec exercises, and such an entry made the slice unable to converge: the first spec of the command made the lint report the entry, no answer could name its event, and every attempt failed until the check also accepted the finding of each entry with no gap. A breakdown that narrows 'each finding' this way must say so in the criterion and in the docs from the start, and a check that accepts a fixed list of findings must ask, for each entry with no item, whether an answer can close its finding.
- Apply when: decomposing a story whose criterion says that each finding of a lint rule gets a gap, a suggestion or a row, when the item resolves the names of the finding in one context, or a convergence check that accepts a fixed list of the findings that an answer causes
## A save does not parse again, so after a Save As the nodes and the rows of the parse keep the old file name
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4,5 — us-008-review-findings
- Learning: viewer.js writeModel moves store.currentFile on a save and emits model:saved, but sends no parse, so store.nodes keep position.filename and the diagnostics of the parse keep the file name of the last parse until the next change of the text. In us-008-review-findings a rename of the AI rows to the new file on a Save As made handleDiagnosticClick find no node, and three audit rounds raised the same cause on three paths; the fix matches an added diagnostic to its node by the line alone and leaves the rows on the name of the last parse.
- Apply when: building anything in internal/frontend that puts a file name on an entry and later matches it against store.nodes (added diagnostics, marks on nodes, a selection by place), or that renames something on model:saved; also when decomposing finding-marks or another surface that follows a Save As

## Every AIService request reader that takes a source refuses an empty one
- Type: convention
- Recorded: 2026-12-12
- Observed: task 2 — us-008-review-findings
- Learning: editRequestIn, askRequestIn, reviewRequestIn and moveRequestIn answer the error envelope for a source that strings.TrimSpace makes empty, because oracle.Parse gives a blank source no diagnostic and an empty model would otherwise answer as if every element were gone. The first build of MoveFindings accepted it, so a select-all and delete in the source panel dropped every finding; audit round 1 raised it.
- Apply when: adding a method to desktop.AIService whose request carries the text of the source panel, or writing the criteria of such a method in a breakdown

## A clerk audit run --dry-run with placeholder --brief and --request gives them to the real round that follows
- Type: constraint
- Recorded: 2026-12-12
- Observed: us-008-review-findings
- Learning: In us-008-review-findings a dry run with --brief x --request y before the final pass printed 'no agent was spawned; record a phase to advance', and the lenses of the real run that followed reported that the brief and the request were the placeholders x and y, so no lens judged the branch against the request. The reports and audit.json do not keep the brief, so the only sign is a coverage gap.
- Apply when: checking with --dry-run whether clerk audit run will start a round or a final pass; pass the real --brief and --request to the dry run too

## A BREAK_AT_END mutant of a loop whose body continues for most items needs two items that reach the end of the body
- Type: pattern
- Recorded: 2026-12-12
- Observed: task 5 — spec-suggestions US-003 command-specs
- Learning: clerk mutants puts BREAK_AT_END after the last statement of a loop body, so an item that leaves through an earlier continue never runs the break. In us-003-command-specs two such rows lived in sliceGaps.findingsOfFirstSpecs although each fixture had two or more commands and entries: the commands of other slices and the entries with a gap all continued first. The row died only with a fixture that has two items reaching the end of the body, such as a gap command followed by a second command in the same slice.
- Apply when: closing a LIVED BREAK_AT_END row of clerk mutants in a loop that continues early for some items, or writing the fixture for a filter loop that appends only the items it keeps

## A write that must not overwrite an edit made after the read goes through inplace.Replace
- Type: convention
- Recorded: 2026-12-12
- Observed: task 3 — us-005-apply-suggestions
- Learning: internal/inplace.Replace(file, old, new) reads the open file up to len(old)+1 bytes, returns inplace.ErrChanged when it does not hold the text that was read, then writes the new text from offset 0 and truncates, so the file keeps its mode and hard links and a symbolic link stays a link. mcp.Root.Replace and the write of emod ai specs --apply (replaceFile in internal/cli/ai_specs.go) both call it and map ErrChanged to their own message. The us-005 plan made a private copy in internal/cli to avoid touching internal/mcp; the design lens of the audit's final pass raised the two copies as one rule in two places (they already differed in the read limit), and the audit rule makes that finding win over the approved plan.
- Apply when: planning or building a write of a model file that a person can edit while the command or the app runs: the Accept of suggestions in the desktop app (desktop-ai-panel/US-010), another --apply flag, or an MCP tool that writes

## A task that changes what emod ai specs prints owns the example and the prose of the order in ## Suggest specs
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 4 — us-005-apply-suggestions
- Learning: TestAISpecs/docs compares each line that the worked example prints with the text example of the section ## Suggest specs in site/content/docs/ai.md, so a task that changes the output fails the suite until it also changes that example. The us-005 breakdown put every docs change in its last task: the task that moved the token line above the count had to change the example outside its file list, and the two sentences that describe the order of the output landed one task later, so the commit of the output change left a guide that contradicts its own example.
- Apply when: decomposing a story that changes the text output of emod ai specs, or of another command whose docs example a leaf compares with the real output

## clerk mutants calls a line that only a child-process leaf runs NOT COVERED, though the leaf kills it
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 3 — us-005-apply-suggestions
- Learning: TestAISpecsOnUnix in internal/cli/ai_specs_unix_test.go runs emod ai specs --apply in a child process of the test binary under RLIMIT_FSIZE 0, as internal/llm/config/write_unix_test.go does. The coverage of the parent process does not see the child, so clerk mutants lists the write-error arm of replaceFile as NOT COVERED, although the leaf fails when that arm is removed. Inject the mutant by hand, run the leaf, restore from a copy, and accept the row with the leaf named. The TestMain of package cli_test now lives in that file, so a later child-process leaf in internal/cli extends it instead of adding a second TestMain.
- Apply when: reading a NOT COVERED row of clerk mutants in internal/cli or internal/llm/config, or adding a test in internal/cli that needs a child process (a resource limit, a signal, an exit)

## A payload number of an answer is the JSON number text, exponent forms included, and an int field accepts 0e5
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 5 — us-006-specs-json
- Learning: internal/ai/suggest/answer.go payloadField keeps the raw text of a JSON number of the answer as the literal (0e5, 1E5, -0), and an answer that gives 0e5 for an int field converges, so formatter.Format writes amount = 0e5. The breakdown of us-006 called a number of an answer harmless because it comes from valid JSON; export.canonicalNumber still turned 0e5 into e5 and made the JSON output of emod ai specs fail, which the audit reproduced.
- Apply when: planning or building a writer of the number text of a suggested spec or of a parsed payload (an export, a desktop card, a diagram label), or calling a branch unreachable because the input is valid JSON

## The leaves of a new flag go into the operation groups of the command's umbrella, not into one group for the feature
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 1 — us-006-specs-json
- Learning: The us-006 plan put every leaf of emod ai specs --format into one group json in its own file, to keep the shared test file free of conflicts; the guidelines lens of the final audit pass raised it, and the refusal of a format, the --help line and the exit-code row moved to the groups format, help and docs of TestAISpecs, where their siblings are. Only the leaves of the new output itself stay in the feature group.
- Apply when: decomposing or building a story that adds a flag or an output format to a command whose umbrella test already has help, docs or flag groups

## A criterion that puts every test finding above the threshold leaves the order of a later filter unguarded
- Type: recurring-finding
- Recorded: 2026-12-12
- Observed: task 1 — semantic-model-review/US-003
- Learning: The breakdown of us-003-lint-repeats gave every finding of its leaves the confidence 0.9 so that no leaf depended on the threshold, and so no leaf could see the drop of a repeat move before options.dropBelowThreshold: BelowThreshold then stops counting a repeat below the threshold, and TestReview passed with that mutant. The audit raised it; the guard is one leaf with a repeat at 0.5 and one whole-report require.Equal that expects BelowThreshold 1.
- Apply when: decomposing or building a filter of internal/ai/review (or any pipeline that counts what one step drops) that runs after the confidence threshold, or writing a criterion that fixes the confidence of every test finding

## Each key of relatedLintRules needs a leaf where the closest unrelated lint rule is at its finding and the finding stays
- Type: pattern
- Recorded: 2026-12-12
- Observed: task 1,2 — semantic-model-review/US-003
- Learning: The criterion 'a finding stays when lint reports only an unrelated rule on the same element' had leaves for ai/missing-event and ai/command-overloaded, but none for ai/hollow-event, so adding clickbait-event to its list in internal/ai/review/repeats.go passed TestReview. The fix added the event OrderConfirmed with one ID field to testdata/orders.emod and a leaf in which an ai/hollow-event finding on it stays.
- Apply when: adding a key to relatedLintRules in internal/ai/review/repeats.go, such as ai/dcb-tag-without-concern with dcb/orphan-tag-key, or planning the leaves of any relation table from one rule set to another

## A match of a declaration position on the line alone equals a match on the line and the column
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 1 — semantic-model-review/US-003
- Learning: The parser refuses a second declaration on the line of a block ('argument definition required' after an opening brace, 'missing newline after block definition' after a closing one), and the review returns a ParseError for such a source, so a join of a lint finding to a review finding at the name of a declaration cannot tell the line alone from the line and the column. clerk mutants keeps the line-only mutant of withoutLintRepeats alive, and the run accepted it with this reason.
- Apply when: joining two diagnostics or findings by the position of a declaration name (internal/ai/review, the finding marks of the desktop, the LSP), or closing a LIVED mutant that drops the column from such a match

## A layer drawn over the diagram outside the render sits after #viewport-group, follows its transform and joins the stale rule
- Type: constraint
- Recorded: 2026-12-12
- Observed: task 3 — desktop-ai-panel/US-008 finding-marks
- Learning: A slice drag lifts the blocks and the arrows of the slice to the end of #viewport-group, and a drop with no reorder (revertSliceDrag) puts neither back and renders nothing, so a layer appended inside the group ends under the blocks until the next render. In us-008-finding-marks the added marks moved to a sibling after the group that copies its transform on viewport:changed, and then needed their own selector in the #diagram-canvas.stale rule of viewer.html, which dims only #viewport-group.
- Apply when: drawing anything over the diagram in internal/frontend/static that Renderer.buildSVG does not draw (marks, overlays, a highlight layer), or changing the slice drag in interaction.js or the stale rule in viewer.html

## A viewer reaction to a bus event is wired in viewer.js, so its task lists viewer.js and a viewer.test.js leaf
- Type: convention
- Recorded: 2026-12-12
- Observed: task 3 — desktop-ai-panel/US-008 finding-marks
- Learning: The JS development workflow puts each event subscription in the entry point, and the final-pass guidelines lens of us-008-finding-marks raised a diagram:rendered subscription that the breakdown had planned inside ui.js. The wiring moved to viewer.js with a leaf in viewer.test.js (the leaf takes the store from the platform.mountAIPanel mock); no task listed either file, so clerk fixup mark refused them as untouched and the fix needed a hand-made fixup! commit.
- Apply when: decomposing or building a task in internal/frontend/static that redraws, recomputes or reacts on a bus event (diagram:rendered, viewport:changed, model:updated); list viewer.js and viewer.test.js in its files

## clerk mutants stops on a range that changes internal/frontend JS, because the vitest project has no coverage provider
- Type: constraint
- Recorded: 2026-12-12
- Observed: desktop-ai-panel/US-008 finding-marks
- Learning: clerk mutants with --base or --since-last-run reads every changed file, and a changed .js file under internal/frontend stops it with 'the vitest project in internal/frontend has no @vitest/coverage-v8', so the Go lines of the same range get no run and clerk audit accept refuses. In us-008-finding-marks the JS fixes went into a fixup! commit first, and a plain clerk mutants against HEAD then read only the uncommitted Go changes.
- Apply when: running clerk mutants after audit fixes on a branch that changes both Go and internal/frontend JS, or closing the mutants check of clerk audit accept on such a branch
