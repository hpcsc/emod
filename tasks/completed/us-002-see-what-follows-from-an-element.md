# Task Breakdown: See what follows from an element

## Contents

1. Task 1: Add `emod trace`

## Story Reference

`user-stories/model-queries.md`, US-002 "See what follows from an element" (story ID `model-queries/US-002`).
Goals G2 and G6 of `docs/proposals/model-queries-proposal.md`. It depends on US-001.

The story went onto main as one commit, with no implement run: `bff7781`. This record lists that commit as the
task of the story.

The screens feature replaced `trigger` with `screen` and `shows` after this commit. Therefore the tree has a
screen where the story names a trigger.

## Tasks

### Task 1: Add `emod trace`

**Behavior:** `emod trace <file> <from>` lists each element that follows from an element as a tree, in
breadth-first order. `--upstream` lists what leads to the element, `--no-views` leaves out the `subscribes` and
`reads` edges, and `--format json` gives the same tree.

**Commit:** `bff7781` Add emod trace

**Acceptance Criteria:**

- [x] `emod trace <file> <from>` lists each element that follows from `<from>` as a tree, in breadth-first order.
      Each element shows one time, under the first element that reaches it.
- [x] Each step shows the edge label, the element, its kind, its context, its slice and its line. An `on` step
      shows the delay of `after`, and a step into another context says so. The tree from `ReserveRoom` lists the
      invariant `RoomNotDoubleBooked` with the label `rejected`.
- [x] `--upstream` walks the edges backward. The tree to `ConfirmationEmailSent` includes
      `SendConfirmationEmail`, `ConfirmationEmailReactor` and `RoomReserved`.
- [x] By default, the tree from `RoomReserved` reaches `UnconfirmedReservationExpirer` through the view that it
      reads. With `--no-views`, the tree holds no view and does not reach `UnconfirmedReservationExpirer`.
- [x] A name that matches two kinds exits with code 1 and lists the kinds, and `--kind` picks one. A name that the
      model does not declare exits with code 1 and lists the closest declared names. A file that does not parse
      stops with its parse diagnostics.
- [x] `--format json` gives the same tree. Each step has its label, the element, its kind, its context, its
      slice, its line, and the element that reaches it.
- [x] The README documents `emod trace <file> <from>`, `--upstream` and `--no-views`, with an example.

**Affected Files/Modules:**

- `internal/query/trace.go` — the walk
- `internal/cli/trace.go`, `internal/cli/app.go` — the command
- `internal/query/trace_test.go`, `internal/cli/trace_test.go`
- `README.md`, `site/content/docs/diagrams.md`, `docs/architecture.md`

**Verification:** `go test ./internal/query/... ./internal/cli/...` passes. `emod trace examples/all_patterns.emod`
gives the trees of the story from `ReserveRoom` and `RoomReserved`, and to `ConfirmationEmailSent` with
`--upstream`.

**Depends on:** None

## Summary

- **Total tasks:** 1, on main.
- **Story criteria:** each criterion of US-002 is in Task 1.
