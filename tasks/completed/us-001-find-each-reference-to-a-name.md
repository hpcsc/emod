# Task Breakdown: Find each reference to a name

## Contents

1. Task 1: Resolve the names of a model in one package
2. Task 2: Add `emod references`

## Story Reference

`user-stories/model-queries.md`, US-001 "Find each reference to a name" (story ID `model-queries/US-001`).
Goals G1, G3 and G6 of `docs/proposals/model-queries-proposal.md`.

The story went onto main as two commits, with no implement run: `7eef0f6` for Task 1 and `fdbe82b` for Task 2.
This record lists the two commits as the tasks of the story.

The screens feature replaced `trigger` with `screen` and `shows` after these commits. Therefore the output names
a screen where the story names a trigger, and `--kind` also takes `screen`.

## Tasks

### Task 1: Resolve the names of a model in one package

**Behavior:** `internal/query` resolves the commands, the events, the views and the invariants of a model.
Go-to-definition, find-references and completion in the editor call it. The event that a translation declares is a
declared event, as it is for `emod validate`.

**Commit:** `7eef0f6` Resolve the names of a model in one package

**Acceptance Criteria:**

- [x] Find-references and go-to-definition in the editor also resolve the event that a translation declares,
      because `emod validate` accepts a reference to it. For each other name, the editor returns the same places
      as before this story.

**Affected Files/Modules:**

- `internal/query/names.go` — the name resolution
- `internal/lsp/model.go`, `internal/lsp/definition.go`, `internal/lsp/references.go`, `internal/lsp/hover.go`,
  `internal/lsp/completer.go` — the editor calls the package
- `internal/lsp/hover_test.go` — the event of a translation hovers and navigates
- `docs/architecture.md`

**Verification:** `go test ./internal/lsp/...` passes, with the test "a translation's own event hovers and
navigates like an event of the slice".

**Depends on:** None

### Task 2: Add `emod references`

**Behavior:** `emod references <file> <name>` prints the declaration of a name, then each reference to it in a
group for its role. `--kind` picks one kind, and `--format json` gives the same answer to a script.

**Commit:** `fdbe82b` Add emod references

**Acceptance Criteria:**

- [x] `emod references <file> <name>` prints the declaration of the name, then each reference in a group for its
      role. The declaration shows the kind, the context and aggregate, the slice and the line. Each reference
      shows its line, its DSL keyword, the other element, and the slice or the spec.
- [x] The groups for each kind of name are the groups that the story lists for an event, a command, a view and an
      invariant.
- [x] An invariant name that two scopes declare shows one time for each scope. Each scope lists only the
      references that resolve to it.
- [x] A name that the model declares as two kinds shows one time for each kind, and `--kind` shows only one kind.
      A name that the model does not declare exits with code 1 and lists the declared names that are closest to
      it. A file that does not parse stops with its parse diagnostics.
- [x] Each place that find-references in the editor returns for the name is in the output. The output also shows
      the links that name no reference: the screen that issues a command, the translation that produces an
      event, and the events that build a view.
- [x] `--format json` gives the same declarations and references as the text output.
- [x] The README documents `emod references`, with an example from `examples/all_patterns.emod`.

**Affected Files/Modules:**

- `internal/query/references.go`, `internal/query/closest.go` — the references and the closest names
- `internal/cli/references.go`, `internal/cli/app.go` — the command
- `internal/query/references_test.go`, `internal/cli/references_test.go`
- `README.md`, `site/content/docs/diagrams.md`, `docs/architecture.md`

**Verification:** `go test ./internal/query/... ./internal/cli/...` passes. `emod references
examples/all_patterns.emod` gives the groups of the story for `RoomReserved`, `ReserveRoom`,
`PendingConfirmationsView` and `RoomNotDoubleBooked`.

**Depends on:** Task 1

## Summary

- **Total tasks:** 2, both on main.
- **Story criteria:** criterion 6 of US-001 is in Task 1. Each other criterion is in Task 2.
