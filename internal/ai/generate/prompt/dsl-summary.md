# The emod language

An emod file describes an event model in HCL. This summary tells you how to write each construct of a draft.
Where the check of emod judges a point, the summary names its rule in parentheses, for example
(rule `view/never-read`).

## Syntax

- A construct is a block: a keyword, a quoted name, and a body in braces. What the construct carries is an
  attribute: a name, `=`, and a value.
- A reference to another construct is an unquoted name, for example `reads = FreeRoomsView`. A list of
  references is in brackets, for example `subscribes = [RoomBooked, PaymentTaken]`. The check resolves each
  reference.
- A comment starts with `#`. `emod fmt` writes each comment back above the construct that it was written
  above.
- A file opens with the version attribute `emod = 1`, before `model`.

## The structure of a model

### `model`

The root of the model, with the name of the system. A file has exactly one. Its body carries a `description`
and nothing else, and an empty body is allowed.

### `screen`

A place where a person reads views and issues commands. A model declares each screen one time, at the top
level, and each slice that uses the screen shows it with a `shows` block. The name of a screen is a bare name,
such as `BookingPage`, because a `shows` block names the screen with an unquoted reference.

- A screen that no `shows` block names is a finding (rule `screen/never-shown`).
- A screen whose `shows` blocks issue 3 or more distinct commands across the model is a finding (rule `bed`).

### `context`

A bounded context, which groups aggregates. A model contains at least one context. In the default mode,
`aggregate`, each slice lives inside an `aggregate` block.

### `aggregate`

A consistency boundary inside a context, which groups slices.

### `slice`

One use case. Each command, event, view, automation and translation lives inside a slice, and each slice holds
at least one of them. Four slice patterns tell which blocks appear together in a slice.

## The four slice patterns

A `shows` block is where a person at a screen starts the command chain. An `automation` is where the system
starts the automation chain itself. Neither stands in for the other, and a slice that needs both declares
both.

### `command`

The command pattern: an action of a person or of a system sends a command that produces an event.

```
slice "<name>" {
  shows {
    screen  = <ScreenName>
    reads   = <ViewName>
    command = <CommandName>
  }

  command "<CommandName>" {
    fields { ... }
  }

  event "<EventName>" {
    fields { ... }
  }

  flow = <<-FLOW
    command -> event: <CommandName> -> <EventName>
  FLOW
}
```

The `flow` connects the command to the event. The `shows` block is optional: a slice can declare a command
with no screen.

### `shows`

- `screen` names one screen that a top-level `screen` declares.
- `reads` names the view that the screen shows, or a list of views, for example `reads = [CartView,
  DiscountView]`.
- `command` names the command that a person issues at the screen, or a list of commands. A `shows` block with
  no `command` issues no command.
- A slice that a person reaches from more than one screen has one `shows` block for each screen.

### `view`

The view pattern: a read model that projects the events that it subscribes to.

```
slice "<name>" {
  view "<ViewName>" {
    subscribes = [<EventName>, <EventName>]
    fields { ... }
  }
}
```

- `subscribes` names events that the model declares anywhere, in any slice of any context.
- A view that no `reads` in the model names is a finding (rule `view/never-read`). A `shows` block reads a
  view for its screen, or a processor reads a view as its todo list.

### `automation`

The automation pattern: a processor wakes on an event, or on a schedule, reads its outstanding work and issues
a command, also to another context.

```
slice "<name>" {
  automation "<Name>" {
    on      = <EventName>
    reads   = <ViewName>
    command = <CommandName>

    target {
      context = <ContextName>
    }
  }
}
```

- `on` names the event that wakes the processor. `every = "<expr>"` wakes it on a schedule in place of an
  event, a Go duration such as `"5m"` or a five-field cron expression. An automation states exactly one of
  `on` and `every`.
- `after = "<duration>"`, beside `on`, issues the command a Go duration after each event, such as `"24h"`.
- `reads` names the todo list: the view that holds the work that the processor has left to do. An automation
  with no `reads` is a finding (rule `automation/missing-todo-list`).
- `command` names the command that the automation issues. It is required.
- `target` names the context that handles the command. The event that records that work is declared there
  too, so the `reads` view subscribes across the boundary of the context.

### `translation`

The translation pattern: an integration with an external system reads a view, issues a command, and produces
an event.

```
slice "<name>" {
  command "<CommandName>" {
    fields { ... }
  }

  translation "<Name>" {
    external_system = "<name>"
    reads           = <ViewName>
    command         = <CommandName>

    event "<EventName>" {
      fields { ... }
    }
  }
}
```

`external_system`, `reads`, `command` and the nested `event` are required.

## The parts of a slice

### `flow`

What a command leads to, as a heredoc:

```
flow = <<-FLOW
  command -> event: <CommandName> -> <EventName>
FLOW
```

- One `flow` holds any number of entries.
- An automation and a translation need no `flow`: the `on` event or the `every` schedule of an automation
  connects it to its command, and the nested event of a translation connects its command to that event.
- A failure that the business cares about, such as a declined payment, is an event, in a `command -> event:`
  entry.

### `fields`

The structured data of a command, an event or a view. Each field is one attribute: a name, and the type that
it carries.

```
fields {
  <name> = required(<type>)
  <name> = optional(<type>)
}
```

- A type is any identifier. The check knows seven of them: `string`, `date`, `timestamp`, `uuid`, `int`,
  `decimal` and `bool`. Any other type, such as `RoomID`, is a domain type.
- A bare type and `required(<type>)` say the same thing.
- Each word of the language can be a field name.

### `source`

An event that comes from a system outside the model says so with `source = external("<Provider Name>")`.

### `type`

An event can bind the wire type that a consumer outside the model routes by, with `type = "<wire type>"`. The
value is a string, and two events cannot bind the same wire type. A wire type that does not read as
reverse-DNS kebab-case is a finding (rule `wire/type-format`).

### `description`

Prose that tells what a construct is for, written as `description = "<text>"`. A `model`, a `screen`, a
`context`, an `aggregate`, a `slice`, a `command`, an `event`, a `view`, an `automation` and a `translation`
take one, and so does the `event` inside a `translation`. A `shows` block takes none. No rule of the check
reads a description, and `emod fmt` writes it on the first line of the body.

## An example

This model passes the check with no finding. It shows each of the four slice patterns.

```emod
emod = 1

model "Room Booking" {
  description = "Guests book rooms, and a payment provider takes each payment."
}

screen "BookingPage" {
  description = "The page where a guest books a room."
}

context "Bookings" {
  aggregate "Booking" {
    slice "Show Free Rooms" {
      description = "A guest sees the rooms that are free."

      view "FreeRoomsView" {
        subscribes = [RoomBooked]

        fields {
          roomId = required(string)
        }
      }
    }

    slice "Book Room" {
      description = "A guest books a free room."

      shows {
        screen  = BookingPage
        reads   = FreeRoomsView
        command = BookRoom
      }

      command "BookRoom" {
        fields {
          roomId  = required(string)
          guestId = required(string)
        }
      }

      event "RoomBooked" {
        type = "com.hotel.bookings.room-booked"

        fields {
          bookingId = required(string)
          roomId    = required(string)
          guestId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BookRoom -> RoomBooked
      FLOW
    }

    slice "Charge Guest" {
      description = "The system asks the payment provider to charge the guest for each booking."

      command "ChargeGuest" {
        fields {
          bookingId = required(string)
        }
      }

      view "BookingsToChargeView" {
        subscribes = [RoomBooked, GuestChargeRequested]

        fields {
          bookingId = required(string)
        }
      }

      translation "PaymentGateway" {
        external_system = "Payment Provider"
        reads           = BookingsToChargeView
        command         = ChargeGuest

        event "GuestChargeRequested" {
          fields {
            bookingId = required(string)
            amount    = required(decimal)
          }
        }
      }
    }

    slice "Receive Payment" {
      description = "The payment provider reports that it took a payment."

      event "PaymentTaken" {
        source = external("Payment Provider")

        fields {
          bookingId = required(string)
          amount    = required(decimal)
        }
      }
    }

    slice "Bookings to Confirm" {
      description = "The system confirms each booking that the guest paid for."

      view "BookingsToConfirmView" {
        subscribes = [PaymentTaken, BookingConfirmed]

        fields {
          bookingId = required(string)
        }
      }

      automation "BookingConfirmer" {
        on      = PaymentTaken
        reads   = BookingsToConfirmView
        command = ConfirmBooking
      }
    }

    slice "Confirm Booking" {
      description = "The system records that a paid booking is confirmed."

      command "ConfirmBooking" {
        fields {
          bookingId = required(string)
        }
      }

      event "BookingConfirmed" {
        fields {
          bookingId   = required(string)
          confirmedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ConfirmBooking -> BookingConfirmed
      FLOW
    }
  }
}
```
