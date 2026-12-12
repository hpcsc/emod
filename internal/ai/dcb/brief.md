# The DCB brief

In mode `dcb`, a context has no aggregate to give it consistency boundaries. Each event declares the entities
that it concerns as `tags`, and each command declares the events that it reads before it decides as
`decides_on`. This brief tells you how to write tags and `decides_on` clauses, how to choose the boundary of a
command, and how to convert a context to mode `dcb`. Where the check of emod judges a point, the brief names
its rule in parentheses, for example (rule `dcb/untagged-event`).

## The mode of a context

The `mode` of a context is a bare word, for example `mode = dcb`.

- In mode `aggregate`, the default, each slice sits in an `aggregate` block, and the `invariants` block sits on
  the aggregate that keeps those rules. Tags, `decides_on` and a slice directly under the context are findings
  in this mode (rule `dcb-in-aggregate-mode`).
- In mode `dcb`, each slice sits directly under the context, and the `invariants` block sits on the context. An
  `aggregate` block is a finding in this mode (rule `aggregate-in-dcb-mode`).
- Mode `mixed` accepts aggregates and slices directly under the context.
- In mode `dcb` and in mode `mixed`, the rules whose names start with `dcb/` judge the tags and the
  `decides_on` clauses.

## The tags of an event

```
event "<Name>" {
  tags {
    <key> = <field>
  }

  fields { ... }
}
```

- `<key>` is the tag key. `<field>` is a field that the event declares, written with no quotes. The tag gives
  the event the value of that field under the key.
- In mode `dcb` and in mode `mixed`, each event declares at least one tag (rule `dcb/untagged-event`).
- A tag key names a concern that a decision routes on: an entity, such as `customer` or `desk`, or a
  relationship between entities. A tag key is not a label for a value. Do not write a key such as `premium` or
  `active` for one value of a field.
- A tag key that no `decides_on` reads is a finding (rule `dcb/orphan-tag-key`). Add a key to an event only
  when a decision routes on it.

## The decides_on of a command

```
command "<Name>" {
  decides_on {
    events = [<Event>, <Event>]
    where  = <predicate>
  }

  fields { ... }
}
```

- `events` lists the event types that the command reads before it decides.
- `where` is an HCL expression of `tag(<key>, <field>)` terms, joined with `&&`, `||` and `!`, and grouped
  with parentheses, for example `(tag(desk, deskId) || tag(reader, memberId)) && tag(library, libraryId)`.
- In the term `tag(<key>, <field>)`, the first argument is a tag key and the second argument is a field name.
  At least one event in `events` must declare the tag key in its `tags` block, and at least one event in
  `events` must declare the field. The term reads the events whose tag `<key>` holds the value of `<field>`
  that the decision is about. A spec gives that value in the payload of its `when`.
- A `decides_on` with no `where`, or with more than five event types in `events`, reads too much (rule
  `dcb/query-too-broad`).
- When each `decides_on` of a context routes on the same one tag key, the tags do not show the different
  concerns of the decisions (rule `dcb/single-tag-everywhere`). Route each decision on the key of the concern
  that its invariants are about.
- A command that protects no invariant reads nothing before it decides, and needs no `decides_on`.

## The boundary of a command

The `decides_on` of a command is its consistency boundary. The correct boundary is the smallest set of event
types and the narrowest predicate that still lets the command check each invariant that it protects.

1. Find the invariants that the command protects. A spec whose `when` names the command and whose `then` is
   `rejected(<Invariant>)` names one. A flow entry `command -> rejected: <Command> -> <Invariant>` names one
   too.
2. For each invariant, find the event types that hold the facts that the invariant needs. Put only those types
   in `events`.
3. For each invariant, find the entity that it is about, and route on the tag key of that entity.
4. `&&` reads the events that carry both values. `||` reads the events that carry either value. Two invariants
   about two entities need `||`. For example, "a desk seats at most one reader" and "a reader holds at most one
   desk" need `tag(desk, deskId) || tag(reader, memberId)`: with `&&`, the command does not see a claim of the
   same desk by another reader.
5. Keep the `given` of each spec inside the boundary of its `when` command. Each `given` event must be one of
   the `events` of that `decides_on`. Where the predicate requires a tag term, alone or joined with `&&`, a
   `given` event must not hold a value for the tagged field that is different from the value in the `when`
   (rule `spec/given-outside-boundary`). The check reads the `given` event through the field that its `tags`
   block binds to the key, and the `when` through the field that the term names.

## Convert a context to mode dcb

A conversion changes one context, and leaves each other context as it is.

1. Write `mode = dcb` on the context. Move each slice out of its aggregate to sit directly under the context,
   and remove each `aggregate` block.
2. Move the invariants of each aggregate into one `invariants` block on the context, at the top of the context
   after its `description`. Keep the name and the statement of each invariant. When two aggregates declare the
   same name, give one of them a new name, and change each spec and each flow entry that names it.
3. Give each event tags for the entities that its invariants concern.
4. Give each command a `decides_on` that reads the events that its invariants need, as "The boundary of a
   command" says.
5. Keep each spec, with its `given`, its `when` and its `then`.

## Examples

This model passes the check. It shows the form of tags and of a `decides_on` clause: each event tags the
customer and the order type, and the command `AuthorizePayment` reads the orders of one customer and one order
type. The model declares no invariant, so it does not show how to choose a boundary.

```emod
emod = 1

model "Order Management" {
}

context "Fulfillment" {
  mode = dcb

  slice "Place Order" {
    command "PlaceOrder" {
      fields {
        customerId = required(string)
        orderType  = required(string)
        total      = required(int)
      }
    }

    event "OrderPlaced" {
      tags {
        entity   = customerId
        category = orderType
      }

      fields {
        orderId    = required(string)
        customerId = required(string)
        orderType  = required(string)
        total      = required(int)
        placedAt   = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    PlaceOrder -> OrderPlaced
    FLOW
  }

  slice "Authorize Payment" {
    command "AuthorizePayment" {
      fields {
        paymentId = required(string)
        authCode  = required(string)
      }

      decides_on {
        events = [OrderPlaced]
        where  = tag(entity, customerId) && tag(category, orderType)
      }
    }

    event "PaymentAuthorized" {
      tags {
        entity   = customerId
        category = orderType
      }

      fields {
        paymentId  = required(string)
        orderId    = required(string)
        customerId = required(string)
        orderType  = required(string)
        authCode   = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    AuthorizePayment -> PaymentAuthorized
    FLOW
  }
}
```

This model is the context "Lending" after a conversion to mode `dcb`, and it passes the check. Before the
conversion, the aggregate "Loan" held the slice and the two invariants. Each invariant is about one entity, a
copy or a member, so the event tags both entities. The command `BorrowCopy` protects both invariants, so it
reads the loans of the copy or of the member, with `||`. Each spec stays. The `when` of each rejection spec
gives the value of the field that its invariant routes on, and the spec that lends a copy gives both values.

```emod
emod = 1

model "Library" {
}

context "Lending" {
  mode = dcb

  invariants {
    OneLoanPerCopy   = "A copy is on at most one loan at a time"
    OneLoanPerMember = "A member holds at most one loan at a time"
  }

  slice "Borrow a Copy" {
    command "BorrowCopy" {
      fields {
        copyId   = required(string)
        memberId = required(string)
      }

      decides_on {
        events = [CopyBorrowed]
        where  = tag(copy, copyId) || tag(member, memberId)
      }
    }

    event "CopyBorrowed" {
      tags {
        copy   = copyId
        member = memberId
      }

      fields {
        loanId   = required(string)
        copyId   = required(string)
        memberId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    BorrowCopy -> CopyBorrowed
      command -> rejected: BorrowCopy -> OneLoanPerCopy
      command -> rejected: BorrowCopy -> OneLoanPerMember
    FLOW

    spec "lends a copy that is on no loan" {
      when = BorrowCopy({ copyId = "C-1", memberId = "M-7" })
      then = [CopyBorrowed({ loanId = "L-1", copyId = "C-1", memberId = "M-7" })]
    }

    spec "refuses a copy on loan" {
      given = [CopyBorrowed({ copyId = "C-1" })]
      when  = BorrowCopy({ copyId = "C-1" })
      then  = rejected(OneLoanPerCopy)
    }

    spec "refuses a member with a loan" {
      given = [CopyBorrowed({ memberId = "M-7" })]
      when  = BorrowCopy({ memberId = "M-7" })
      then  = rejected(OneLoanPerMember)
    }
  }
}
```
