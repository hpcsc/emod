package test

import (
	"fmt"

	"github.com/hpcsc/emod/internal/ast"
)

// BillingPayments is the smallest model that still carries a command, an event
// and the flow joining them. Tests that need "a model the pipeline accepts"
// without caring what is in it share this one rather than each transcribing
// their own; HotelReservation below is the fixture for anything that does care.
const BillingPayments = `emod = 1

model "Billing" {
}

context "Payments" {
  aggregate "Payment" {
    slice "Take Payment" {
      command "TakePayment" {
        fields {
          amount = required(int)
        }
      }

      event "PaymentTaken" {
        fields {
          amount = required(int)
        }
      }

      flow = <<-FLOW
        command -> event:    TakePayment -> PaymentTaken
      FLOW
    }
  }
}
`

// HotelReservation exercises all four slice patterns — command, view,
// automation and translation — and is valid input for every stage of the
// pipeline. Packages that need "a realistic model" share this one so a change
// to the language is reflected in a single place.
const HotelReservation = `emod = 1

# Hotel Reservation System
model "Hotel Reservation" {
}

screen "ReservationForm" {
}

context "Reservations" {
  aggregate "Reservation" {
    slice "Make Reservation" {
      shows {
        screen  = ReservationForm
        reads   = ReservationsView
        command = MakeReservation
      }

      command "MakeReservation" {
        fields {
          guestId  = required(string)
          roomType = required(string)
          checkIn  = required(date)
          checkOut = required(date)
        }
      }

      event "ReservationMade" {
        fields {
          reservationId = required(string)
          guestId       = required(string)
          roomType      = required(string)
          checkIn       = required(date)
          checkOut      = required(date)
          status        = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    MakeReservation -> ReservationMade
      FLOW
    }

    slice "View Reservations" {
      view "ReservationsView" {
        subscribes = [ReservationMade]

        fields {
          reservationId = required(string)
          guestId       = required(string)
          status        = required(string)
        }
      }
    }

    slice "Auto Confirm Reservation" {
      command "ConfirmReservation" {
        fields {
          reservationId = required(string)
        }
      }

      automation "AutoConfirm" {
        on      = ReservationMade
        reads   = ReservationsView
        command = ConfirmReservation
      }

      flow = <<-FLOW
        command -> event:    ConfirmReservation -> ReservationMade
      FLOW
    }

    slice "Import External Booking" {
      command "ImportBooking" {
        fields {
          bookingRef = required(string)
        }
      }

      translation "BookingImport" {
        external_system = "Booking.com API"
        reads           = ReservationsView
        command         = ImportBooking

        event "BookingImported" {
          fields {
            bookingId  = required(string)
            hotelName  = required(string)
            bookingRef = required(string)
          }
        }
      }

      flow = <<-FLOW
        command -> event:    ImportBooking -> BookingImported
      FLOW
    }
  }
}
`

// DescribedHotelReservation mirrors HotelReservation and adds a description to
// every construct that accepts one, so packages that carry descriptions through
// the pipeline share one model.
const DescribedHotelReservation = `emod = 1

# Hotel Reservation System
model "Hotel Reservation" {
  description = "How the hotel takes, confirms and imports room bookings"
}

screen "ReservationForm" {
  description = "The booking form on the public site"
}

context "Reservations" {
  description = "Everything the hotel knows about a stay before the guest arrives"

  aggregate "Reservation" {
    description = "One guest holding one room over one date range"

    slice "Make Reservation" {
      description = "A guest books a room from the public site"

      shows {
        screen  = ReservationForm
        reads   = ReservationsView
        command = MakeReservation
      }

      command "MakeReservation" {
        description = "Ask the hotel to hold a room for a date range, 10% deposit taken up front"

        fields {
          guestId  = required(string)
          roomType = required(string)
          checkIn  = required(date)
          checkOut = required(date)
        }
      }

      event "ReservationMade" {
        description = "A room is held for a guest"

        fields {
          reservationId = required(string)
          guestId       = required(string)
          roomType      = required(string)
          checkIn       = required(date)
          checkOut      = required(date)
          status        = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    MakeReservation -> ReservationMade
      FLOW
    }

    slice "View Reservations" {
      description = "A guest reviews the stays they have booked"

      view "ReservationsView" {
        description = "Every reservation with the stage it has reached"
        subscribes  = [ReservationMade]

        fields {
          reservationId = required(string)
          guestId       = required(string)
          status        = required(string)
        }
      }
    }

    slice "Auto Confirm Reservation" {
      description = "The hotel confirms a held room without a clerk touching it"

      command "ConfirmReservation" {
        description = "Turn a held room into a confirmed stay"

        fields {
          reservationId = required(string)
        }
      }

      automation "AutoConfirm" {
        description = "Confirms every reservation the moment it is made"
        on          = ReservationMade
        reads       = ReservationsView
        command     = ConfirmReservation
      }

      flow = <<-FLOW
        command -> event:    ConfirmReservation -> ReservationMade
      FLOW
    }

    slice "Import External Booking" {
      description = "A booking made on a partner site becomes a reservation here"

      command "ImportBooking" {
        description = "Record a booking taken by a partner site"

        fields {
          bookingRef = required(string)
        }
      }

      translation "BookingImport" {
        description     = "Restates a partner webhook in the hotel's own language"
        external_system = "Booking.com API"
        reads           = ReservationsView
        command         = ImportBooking

        event "BookingImported" {
          description = "A partner site reported a booking"

          fields {
            bookingId  = required(string)
            hotelName  = required(string)
            bookingRef = required(string)
          }
        }
      }

      flow = <<-FLOW
        command -> event:    ImportBooking -> BookingImported
      FLOW
    }
  }
}
`

// KeywordFieldSearchCatalog names its fields after DSL keywords, so packages
// that must keep keywords usable as identifiers share one model. Fields
// carrying no modifier sit mid-block ahead of a further field on purpose: give
// every field a modifier and nothing here would catch the two running together
// onto one line.
const KeywordFieldSearchCatalog = `emod = 1

# Saved searches over a catalogue of emod models
model "Model Search Catalog" {
}

screen "SearchBuilder" {
}

context "Discovery" {
  aggregate "Saved Search" {
    slice "Define Saved Search" {
      shows {
        screen  = SearchBuilder
        reads   = SavedSearchesView
        command = DefineSavedSearch
      }

      command "DefineSavedSearch" {
        fields {
          model       = required(string)
          source      = required(string)
          where       = required(string)
          and         = string
          not         = string
          fields      = required(string)
          description = optional(string)
        }
      }

      event "SavedSearchDefined" {
        fields {
          searchId    = required(string)
          model       = required(string)
          source      = required(string)
          where       = required(string)
          events      = required(string)
          tag         = required(string)
          emod        = string
          description = required(string)
          definedAt   = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    DefineSavedSearch -> SavedSearchDefined
      FLOW
    }

    slice "Browse Saved Searches" {
      view "SavedSearchesView" {
        subscribes = [SavedSearchDefined]

        fields {
          searchId    = required(string)
          description = required(string)
          tag         = required(string)
          model       = string
          where       = required(string)
          matches     = required(int)
        }
      }
    }

    slice "Auto Share Saved Search" {
      command "ShareSavedSearch" {
        fields {
          searchId = required(string)
          tag      = required(string)
        }
      }

      automation "AutoShare" {
        on      = SavedSearchDefined
        reads   = SavedSearchesView
        command = ShareSavedSearch
      }

      flow = <<-FLOW
        command -> event:    ShareSavedSearch -> SavedSearchDefined
      FLOW
    }

    slice "Import Vendor Search" {
      command "ImportVendorSearch" {
        fields {
          source = required(string)
        }
      }

      translation "VendorSearchImport" {
        external_system = "Metabase API"
        reads           = SavedSearchesView
        command         = ImportVendorSearch

        event "VendorSearchImported" {
          fields {
            vendorSearchId = required(string)
            source         = required(string)
            emod           = required(string)
            where          = required(string)
            tag            = string
            model          = required(string)
          }
        }
      }

      flow = <<-FLOW
        command -> event:    ImportVendorSearch -> VendorSearchImported
      FLOW
    }
  }
}
`

// InvariantLibraryLending declares invariants in both homes the language gives
// them — on an aggregate, and directly on a DCB-mode context, which has no
// aggregate to hold them — so packages that carry invariants through the
// pipeline share one model. Each block puts an invariant ahead of a later
// entry on purpose: write them all last and nothing here would catch a
// declaration running on into what follows it. Its shows block reads
// MemberLoansView, the view its own Review Member Loans slice declares, so that
// view has a reader and the fixture stays clean under view/never-read.
const InvariantLibraryLending = `emod = 1

# Lending a library's copies, and seating its readers
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan      = "A loan covers exactly one copy of one title"
      FiveCopiesPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk  = "A desk seats at most one reader at any moment"
    OneDeskPerReader  = "A reader holds at most one desk for the length of a session"
    DeskFreeAtClosing = "No desk stays claimed past the closing hour"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }
}
`

// SpecLibraryLending states the scenarios its slices must satisfy in both homes
// a slice has — nested in an aggregate, and directly on a DCB-mode context —
// and with both outcomes a spec's then accepts, so packages that carry specs
// through the pipeline share one model. A spec block sits mid-block ahead of a
// further entry on purpose, and one spec omits its given history entirely:
// write them all last and nothing here would catch a block running on into what
// follows it. Its shows block reads MemberLoansView, the view its own Review Member
// Loans slice declares, so that view has a reader and the fixture stays clean
// under view/never-read.
const SpecLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the scenarios each slice must satisfy
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy of one title"
    }

    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "borrows a copy the member before returned" {
        given = [CopyBorrowed, CopyReturned]
        when  = BorrowCopy
        then  = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "returns a copy the member holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = [CopyReturned]
      }

      spec "refuses to return a copy the member no longer holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }

    spec "refuses a desk another reader is seated at" {
      given = [DeskClaimed]
      when  = ClaimDesk
      then  = rejected(OneReaderPerDesk)
    }
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW

    spec "frees the desk its reader is seated at" {
      given = [DeskClaimed]
      when  = ReleaseDesk
      then  = [DeskReleased]
    }

    spec "refuses to free a desk already empty" {
      given = [DeskClaimed]
      when  = ReleaseDesk
      then  = rejected(OneReaderPerDesk)
    }
  }
}
`

// RejectionLibraryLending states rejection edges on the timeline in both homes a
// slice has — nested in an aggregate, and directly on a DCB-mode context — so
// packages that carry the entry through their own pipeline share one model. Four
// things about its shape are load-bearing. "Borrow Copy" writes its rejection
// entry ahead of a further command -> event: entry, because a rejection written
// only as a block's last entry cannot catch one running on into what follows it.
// "Release Desk" states a flow block and no rejection at all, so a walk assuming
// every flow block has one reads back wrong. And "Borrow Copy" and "Return Copy"
// reject the same invariant from two different slices, which is what a badge map
// keyed by the invariant's name alone collapses into one box. And its shows
// block reads MemberLoansView, the view its own "Review Member Loans" slice declares,
// so that view has a reader and the fixture stays clean under view/never-read.
const RejectionLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the rejections each command can meet
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy of one title"
    }

    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed]
        when  = BorrowCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
        command -> rejected: ReturnCopy -> OneCopyPerLoan
      FLOW

      spec "returns a copy the member holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = [CopyReturned]
      }

      spec "refuses to return a copy the member no longer holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }

    spec "refuses a desk another reader is seated at" {
      given = [DeskClaimed]
      when  = ClaimDesk
      then  = rejected(OneReaderPerDesk)
    }
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW

    spec "frees the desk its reader is seated at" {
      given = [DeskClaimed]
      when  = ReleaseDesk
      then  = [DeskReleased]
    }

    spec "refuses to free a desk already empty" {
      given = [DeskClaimed]
      when  = ReleaseDesk
      then  = rejected(OneReaderPerDesk)
    }
  }
}
`

// SpecGapLibraryLending is a lending model whose slice "Borrow a Copy" lacks the
// rejection specs of its two rejection entries and the spec of its second
// outcome. Its slice "Reserve a Copy" reports nothing, and declares
// CopyReserved, an event that a given of "Borrow a Copy" can name.
const SpecGapLibraryLending = `emod = 1

# Lending a library's copies, with the rejection specs that a slice lacks
model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneLoanPerCopy     = "A copy is on loan to at most one member at one time"
      FiveLoansPerMember = "A member holds at most five copies at one time"
    }

    slice "Borrow a Copy" {
      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "ReservationCollected" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> event:    BorrowCopy -> ReservationCollected
        command -> rejected: BorrowCopy -> OneLoanPerCopy
        command -> rejected: BorrowCopy -> FiveLoansPerMember
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })
        then = [CopyBorrowed({ memberId = "M-1042", copyId = "C-93204", dueOn = "2026-12-04" })]
      }
    }

    slice "Reserve a Copy" {
      command "ReserveCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyReserved" {
        fields {
          reservationId = required(uuid)
          memberId      = required(string)
          copyId        = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ReserveCopy -> CopyReserved
        command -> rejected: ReserveCopy -> FiveLoansPerMember
      FLOW

      spec "reserves a copy on loan to another member" {
        given = [CopyBorrowed]
        when  = ReserveCopy
        then  = [CopyReserved]
      }

      spec "refuses a reservation to a member who holds five copies" {
        given = [CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed, CopyBorrowed]
        when  = ReserveCopy
        then  = rejected(FiveLoansPerMember)
      }
    }
  }
}
`

// SlicePatternLibraryLending states a spec for each slice pattern in both homes
// a slice has — nested in an aggregate, and declared directly on a DCB-mode
// context — and with every outcome a spec's then accepts, so packages that walk
// or strip specs share one model. The view, command and no-when outcomes only
// this fixture has sit in the aggregate home; the DCB home carries command and
// translation specs so both homes read back short against the transcriptions.
// Its "Borrow Copy" shows block is there for one reason: it reads MemberLoansView,
// so that view has a reader and the fixture stays clean under view/never-read.
const SlicePatternLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with a spec for every slice pattern
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy of one title"
    }

    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy
        then = [CopyBorrowed]
      }

      spec "refuses a copy already on loan" {
        when = BorrowCopy
        then = rejected(OneCopyPerLoan)
      }

      spec "borrows a copy the member before returned" {
        given = [CopyBorrowed, CopyReturned]
        when  = BorrowCopy
        then  = [CopyBorrowed]
      }
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }

      spec "lists the loans a member holds" {
        then = view(MemberLoansView)
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
      FLOW

      spec "reminds a member when a copy becomes due" {
        when = CopyBorrowed
        then = command(RemindMember)
      }

      spec "sanctions a member's loan" {
        when = RemindMember
        then = [MemberReminded]
      }

      spec "refuses to remind a member with no overdue loans" {
        given = [MemberReminded]
        when  = RemindMember
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Sweep Overdue Loans" {
      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      automation "RecallOverdueCopy" {
        every   = "15m"
        reads   = OverdueLoansView
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RecallCopy -> CopyRecalled
      FLOW

      spec "recalls copies that are overdue" {
        then = command(RecallCopy)
      }

      spec "calls in a copy before its due date" {
        when = RecallCopy
        then = [CopyRecalled]
      }

      spec "refuses to recall a copy already returned" {
        given = [CopyReturned]
        when  = RecallCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "returns a loaned copy to the library" {
        when = ReturnCopy
        then = [CopyReturned]
      }

      spec "refuses to return a copy already returned" {
        given = [CopyReturned]
        when  = ReturnCopy
        then  = rejected(OneCopyPerLoan)
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed]

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk
      then = [DeskClaimed]
    }

    spec "refuses a desk another reader is seated at" {
      given = [DeskClaimed]
      when  = ClaimDesk
      then  = rejected(OneReaderPerDesk)
    }
  }

  slice "Import External Desk Booking" {
    command "ImportExternalDeskBooking" {
      fields {
        externalRef = required(string)
        deskId      = required(string)
        memberId    = required(string)
      }
    }

    translation "ExternalDeskBookingImport" {
      external_system = "Room Booking API"
      reads           = DeskOccupancyView
      command         = ImportExternalDeskBooking

      event "ExternalDeskBookingImported" {
        tags {
          desk   = deskId
          reader = memberId
        }

        fields {
          externalRef = required(string)
          deskId      = required(string)
          memberId    = required(string)
          importedAt  = required(timestamp)
        }
      }
    }

    spec "imports a desk booking from an external system" {
      given = [DeskClaimed]
      when  = ImportExternalDeskBooking
      then  = [ExternalDeskBookingImported]
    }

    spec "refuses to import a booking for an occupied desk" {
      given = [DeskClaimed]
      when  = ImportExternalDeskBooking
      then  = rejected(OneReaderPerDesk)
    }
  }
}
`

// AutomationReadsLibraryLending names the view its automations read in both
// homes a slice has — nested in an aggregate, and declared directly on a
// DCB-mode context — and one of them reads a view another context declares, so
// packages that carry an automation's reads through the pipeline share one
// model. One automation leaves its reads out ahead of a further automation on
// purpose: write the omission last and nothing here would catch an automation
// running on into what follows it.
const AutomationReadsLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the views its automations consult
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }

      automation "RecallOverdueCopy" {
        on      = CopyBorrowed
        reads   = MemberLoansView
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskReleased]

      fields {
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }
  }

  slice "Close Reading Room" {
    automation "FreeDeskAtClosing" {
      on      = DeskClaimed
      reads   = DeskOccupancyView
      command = ReleaseDesk
    }

    automation "RemindReaderOfLoans" {
      on      = DeskReleased
      reads   = MemberLoansView
      command = RemindMember
    }
  }
}
`

// AppearanceReadsLibraryLending names the view its shows blocks and its
// automations read in both homes a slice has — nested in an aggregate, and
// declared directly on a DCB-mode context — and every view named is one the model itself declares, one
// of them from another slice and one from another context, so packages that
// resolve a reads entry to the view it opens on share one model. A shows block
// and an automation each leave their reads out ahead of further declarations on
// purpose: write the omission last and nothing here would catch a declaration
// running on into what follows it.
const AppearanceReadsLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the views its screens open on
model "Library Lending" {
}

screen "LendingDesk" {
}

screen "ReturnsCounter" {
}

screen "OverdueReport" {
}

screen "DeskKiosk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }

    slice "Return Copy" {
      shows {
        screen  = ReturnsCounter
        command = ReturnCopy
      }

      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW
    }

    slice "Chase Overdue Copy" {
      shows {
        screen = OverdueReport
        reads  = DeskOccupancyView
      }

      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        command = RemindMember
      }

      automation "RecallOverdueCopy" {
        on      = CopyBorrowed
        reads   = MemberLoansView
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    shows {
      screen  = DeskKiosk
      reads   = DeskOccupancyView
      command = ClaimDesk
    }

    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskReleased]

      fields {
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }
  }

  slice "Close Reading Room" {
    automation "FreeDeskAtClosing" {
      on      = DeskClaimed
      reads   = DeskOccupancyView
      command = ReleaseDesk
    }

    automation "RemindReaderOfLoans" {
      on      = DeskReleased
      reads   = MemberLoansView
      command = RemindMember
    }
  }
}
`

// AutomationScheduleLibraryLending runs automations on a schedule in both homes
// a slice has — nested in an aggregate, and declared directly on a DCB-mode
// context — stating a duration in one automation and a cron expression in
// another within each home, beside automations that name an activation event
// instead, so packages that carry a schedule through the pipeline share one
// model. An automation stating an event and no schedule sits mid-block ahead of
// a further automation on purpose: write the omission last and nothing here
// would catch an automation running on into what follows it.
const AutomationScheduleLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the cadences its automations run on
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindMemberEachMorning" {
        every   = "0 9 * * *"
        reads   = MemberLoansView
        command = RemindMember
      }

      automation "RecallOnSecondReminder" {
        on      = MemberReminded
        command = RecallCopy
      }

      automation "SweepOverdueLoans" {
        every   = "15m"
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskReleased]

      fields {
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }
  }

  slice "Close Reading Room" {
    automation "CloseDesksAtNight" {
      every   = "0 22 * * *"
      reads   = DeskOccupancyView
      command = ReleaseDesk
    }

    automation "RemindReaderOfLoans" {
      on      = DeskReleased
      reads   = MemberLoansView
      command = RemindMember
    }

    automation "SweepIdleDesks" {
      every   = "45m"
      command = ReleaseDesk
    }
  }
}
`

// AutomationDelayLibraryLending fires automations after an elapsed delay in
// both homes a slice has — nested in an aggregate, and declared directly on a
// DCB-mode context — stating a different duration in each, beside an automation
// that activates immediately and one that runs on a schedule, so packages that
// carry a delay through the pipeline share one model and can read all three
// timing shapes out of it. Every automation reads a view, which keeps
// automation/missing-todo-list quiet and the model in oracle's clean-input
// group; the part deliberately omitted is the delay alone. The automation
// stating an activation event and no delay sits mid-block ahead of a further
// automation on purpose: write the omission last and nothing here would catch an
// activation line running on into what follows it.
const AutomationDelayLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the delays its automations fire after
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindAfterGracePeriod" {
        on      = CopyBorrowed
        after   = "72h"
        reads   = MemberLoansView
        command = RemindMember
      }

      automation "RecallOnSecondReminder" {
        on      = MemberReminded
        reads   = MemberLoansView
        command = RecallCopy
      }

      automation "SweepOverdueLoans" {
        every   = "15m"
        reads   = MemberLoansView
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskReleased]

      fields {
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }
  }

  slice "Close Reading Room" {
    automation "ReleaseDeskLeftClaimed" {
      on      = DeskClaimed
      after   = "30m"
      reads   = DeskOccupancyView
      command = ReleaseDesk
    }

    automation "RemindReaderOfLoans" {
      on      = DeskReleased
      reads   = MemberLoansView
      command = RemindMember
    }

    automation "CloseDesksAtNight" {
      every   = "0 22 * * *"
      reads   = DeskOccupancyView
      command = ReleaseDesk
    }
  }
}
`

// PayloadLibraryLending states example values on the scenarios its slices must
// satisfy, in both homes a slice has — nested in an aggregate, and directly on a
// DCB-mode context — so packages that carry payloads through the pipeline share
// one model. Four things about its shape are load-bearing. A payload-carrying
// element is written ahead of a names-only one in the same list, and a
// payload-carrying spec ahead of a further slice entry, because an entry running
// on into what follows it is only caught when something follows it. Its fields
// span every type a payload literal is checked against plus one domain type, so
// no type is left witnessed by nothing. Two specs state no payload at all, which
// is what proves a names-only spec stays valid. And no value it states is a
// construct name, a field name or a bare small integer, so a whole-document
// search for one cannot match a position, an id or another construct.
//
// Its "Reading Room" context declares on each DCB command the fields that
// command's decides_on predicates tag, which is what lets a payload state a
// tagged field on both sides of a spec. ClaimDesk tags
// one field and ReleaseDesk two joined by "and", so both predicate shapes have a
// checked-in witness; each is exercised by a spec whose given and when payloads
// state the tagged field with the same value, so a value-level boundary check
// reads agreement here rather than silence. The other two specs omit the tagged
// field from one side each — from the when in "seats a reader at a desk its last
// reader released", from the given in "refuses to free a desk already empty" —
// and both omissions sit mid-payload, ahead of a further field, because a part
// left out at the end runs into nothing.
const PayloadLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with example values on the scenarios each slice must satisfy
model "Library Lending" {
}

context "Lending" {
  aggregate "Loan" {
    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy of one title"
    }

    slice "Borrow Copy" {
      command "BorrowCopy" {
        fields {
          memberId  = required(string)
          copyId    = required(string)
          dueOn     = required(date)
          shelfMark = ShelfMark
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId          = required(uuid)
          memberId        = required(string)
          copyId          = required(string)
          dueOn           = required(date)
          borrowedAt      = required(timestamp)
          catalogueNumber = int
          lateFee         = decimal
          expedited       = bool
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-40817", copyId = "C-93204", dueOn = "2024-07-19", shelfMark = "AURELIA" })
        then = [CopyBorrowed({ loanId = "7c9e6679-7425-40de-944b-e07fc1f90ae7", borrowedAt = "2024-07-05T14:32:00Z", catalogueNumber = 4821, lateFee = 12.50, expedited = true })]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed({ copyId = "C-93204", expedited = false }), CopyReturned]
        when  = BorrowCopy({ copyId = "C-93204" })
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(uuid)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(uuid)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "returns a copy the member holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = [CopyReturned]
      }

      spec "refuses to return a copy the member no longer holds" {
        given = [CopyBorrowed]
        when  = ReturnCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(uuid)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }
  }
}

context "Reading Room" {
  mode = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId      = required(string)
        deskId        = required(string)
        preferredZone = string
      }

      decides_on {
        events = [DeskClaimed, DeskReleased]
        where  = tag(desk, deskId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(uuid)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
        quietZone = bool
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW

    spec "seats a reader at a desk its last reader released" {
      given = [DeskReleased({ deskId = "D-5817", releasedAt = "2024-07-05T08:50:00Z" })]
      when  = ClaimDesk({ memberId = "M-40817", preferredZone = "north gallery" })
      then  = [DeskClaimed({ sessionId = "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", claimedAt = "2024-07-05T09:15:00Z", quietZone = true })]
    }

    spec "refuses a desk another reader is seated at" {
      given = [DeskClaimed({ deskId = "D-5817", quietZone = false })]
      when  = ClaimDesk({ memberId = "M-63204", deskId = "D-5817" })
      then  = rejected(OneReaderPerDesk)
    }
  }

  slice "Release Desk" {
    command "ReleaseDesk" {
      fields {
        sessionId = required(uuid)
        deskId    = required(string)
        memberId  = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskReleased" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(uuid)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
        seatedFor  = decimal
      }
    }

    flow = <<-FLOW
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW

    spec "frees the desk its reader is seated at" {
      given = [DeskClaimed({ deskId = "D-5817", memberId = "M-40817", quietZone = false })]
      when  = ReleaseDesk({ sessionId = "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", deskId = "D-5817", memberId = "M-40817" })
      then  = [DeskReleased({ releasedAt = "2024-07-05T11:40:00Z", seatedFor = 145.25 })]
    }

    spec "refuses to free a desk already empty" {
      given = [DeskClaimed({ sessionId = "3f21c8a7-6d94-4b02-9e15-7c8a3d5f2b64", claimedAt = "2024-07-04T16:05:00Z", quietZone = true })]
      when  = ReleaseDesk({ sessionId = "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", deskId = "D-5817", memberId = "M-40817" })
      then  = rejected(OneReaderPerDesk)
    }
  }
}
`

// WireTypeLibraryLending binds a wire type to its events in both homes a slice
// has — nested in an aggregate, and declared directly on a DCB-mode context —
// and on the event a translation nests, so packages that carry a wire type
// through the pipeline share one model. Three things about its shape are
// load-bearing. MemberReminded states no wire type and is written ahead of a
// further event in the same slice, because an event running on into what
// follows it is only caught when something follows it. Every wire type it
// states is distinct and reads as reverse-DNS kebab-case, so the fixture stays
// clean under both the uniqueness error and the wire/type-format lint rule. And
// its "Borrow Copy" shows block is there for one reason: it reads MemberLoansView,
// so that view has a reader and the fixture stays clean under view/never-read.
const WireTypeLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the wire types its events bind
model "Library Lending" {
}

screen "LendingDesk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      event "CopyBorrowed" {
        type = "com.library.lending.copy-borrowed"

        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
          dueOn    = required(date)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(string)
          memberId = required(string)
          dueOn    = required(date)
        }
      }
    }

    slice "Chase Overdue Copy" {
      command "RemindMember" {
        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        type = "com.library.lending.copy-recalled"

        fields {
          loanId     = required(string)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = OverdueLoansView
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(string)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        type = "com.library.lending.copy-returned"

        fields {
          loanId     = required(string)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed, DeskReleased]

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }
  }

  slice "Claim Desk" {
    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    command "ReleaseDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskReleased]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskClaimed" {
      type = "com.library.reading-room.desk-claimed"

      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(string)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
      }
    }

    event "DeskReleased" {
      type = "com.library.reading-room.desk-released"

      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId  = required(string)
        deskId     = required(string)
        memberId   = required(string)
        releasedAt = required(timestamp)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> event:    ReleaseDesk -> DeskReleased
    FLOW
  }

  slice "Import External Desk Booking" {
    command "ImportExternalDeskBooking" {
      fields {
        externalRef = required(string)
        deskId      = required(string)
        memberId    = required(string)
      }

      decides_on {
        events = [ExternalDeskBookingImported]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    translation "ExternalDeskBookingImport" {
      external_system = "Room Booking API"
      reads           = DeskOccupancyView
      command         = ImportExternalDeskBooking

      event "ExternalDeskBookingImported" {
        type = "com.library.reading-room.external-desk-booking-imported"

        tags {
          desk   = deskId
          reader = memberId
        }

        fields {
          externalRef = required(string)
          deskId      = required(string)
          memberId    = required(string)
          importedAt  = required(timestamp)
        }
      }
    }
  }
}
`

// EveryConstructLibraryLending gathers into one model every construct the
// formatter writes, so the writers can be shown to compose rather than each
// proving its own construct alone: a description on each kind of construct
// that takes one, an invariant on an aggregate and on a DCB context, specs in
// both slice homes covering all four then shapes, example payloads on given,
// when and then, a flow block mixing both entry kinds, wire types, an event
// sourced externally, an automation naming a target context, and an automation
// firing after an elapsed delay.
//
// Four things about its shape are load-bearing. Each optional part is omitted
// at least once mid-block — LoanOpened states no wire type and no description
// ahead of further slice entries, RecallOverdueCopy states no delay, the
// "sanctions a member's loan" spec states no payload — because a part left out
// at the end has nothing to run into. Its payloads come in both sizes, one
// short enough to stay on the reference's line and one long enough to wrap. The
// "Lending" context declares no invariant of its own: a rejection inside an
// aggregate slice must name an invariant that aggregate declares, so a
// context-level invariant is reachable only where slices hang off the context
// directly, which is the DCB half. And it keeps two lint rules quiet: its shows
// block reads MemberLoansView so that view has a reader (view/never-read), and
// the spec that borrows a copy names both events that BorrowCopy produces
// (spec/outcome-without-spec).
//
// What it deliberately leaves to other fixtures, so a reader does not take it
// for a whole-language witness: a context in aggregate or mixed mode (it states
// the default and dcb), and an or or not predicate (its one decides_on joins
// with and).
const EveryConstructLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, stating every construct the formatter writes
model "Library Lending" {
  description = "How the library lends its copies and seats its readers"
}

screen "LendingDesk" {
  description = "The counter a member borrows from"
}

context "Lending" {
  description = "Everything the library knows about who holds which copy"

  aggregate "Loan" {
    description = "One member holding one copy over one date range"

    invariants {
      OneCopyPerLoan = "A loan covers exactly one copy of one title"
    }

    slice "Borrow Copy" {
      description = "A member takes a copy off the shelf"

      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        description = "Ask the library to lend a copy"

        fields {
          memberId  = required(string)
          copyId    = required(string)
          shelfMark = optional(string)
          dueOn     = required(date)
        }
      }

      event "CopyBorrowed" {
        description = "A copy left the shelf with a member"
        type        = "com.library.lending.copy-borrowed"

        fields {
          loanId     = required(uuid)
          memberId   = required(string)
          copyId     = required(string)
          dueOn      = required(date)
          borrowedAt = required(timestamp)
          expedited  = bool
        }
      }

      event "LoanOpened" {
        fields {
          loanId   = required(uuid)
          memberId = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
        command -> event:    BorrowCopy -> LoanOpened
        command -> rejected: BorrowCopy -> OneCopyPerLoan
      FLOW

      spec "borrows a copy no one holds" {
        when = BorrowCopy({ memberId = "M-40817", copyId = "C-93204", dueOn = "2024-07-19", shelfMark = "AURELIA" })
        then = [CopyBorrowed({ loanId = "7c9e6679-7425-40de-944b-e07fc1f90ae7", borrowedAt = "2024-07-05T14:32:00Z", expedited = true }), LoanOpened]
      }

      spec "refuses a copy already on loan" {
        given = [CopyBorrowed({ copyId = "C-93204" })]
        when  = BorrowCopy({ copyId = "C-93204" })
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Review Member Loans" {
      description = "What a member currently holds"

      view "MemberLoansView" {
        description = "Every open loan, by member"
        subscribes  = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(uuid)
          memberId = required(string)
          dueOn    = required(date)
        }
      }

      spec "lists the loans a member holds" {
        then = view(MemberLoansView)
      }
    }

    slice "Chase Overdue Copy" {
      description = "Nudging a member whose copy is late"

      command "RemindMember" {
        description = "Ask the library to remind a member"

        fields {
          loanId   = required(uuid)
          memberId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(uuid)
          memberId   = required(string)
          remindedAt = required(timestamp)
        }
      }

      view "OverdueLoansView" {
        subscribes = [CopyBorrowed, CopyReturned]

        fields {
          loanId   = required(uuid)
          memberId = required(string)
        }
      }

      automation "RemindOnDueDate" {
        description = "Waits out the grace period, then nudges"
        on          = CopyBorrowed
        after       = "72h"
        reads       = OverdueLoansView
        command     = RemindMember

        target {
          context = Lending
        }
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
      FLOW

      spec "reminds a member when a copy becomes due" {
        when = CopyBorrowed
        then = command(RemindMember)
      }

      spec "sanctions a member's loan" {
        when = RemindMember
        then = [MemberReminded]
      }

      spec "refuses to remind a member with no overdue loans" {
        given = [MemberReminded]
        when  = RemindMember
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Sweep Overdue Loans" {
      command "RecallCopy" {
        fields {
          loanId = required(uuid)
          copyId = required(string)
        }
      }

      event "CopyRecalled" {
        description = "The library called a copy back in"
        type        = "com.library.lending.copy-recalled"

        fields {
          loanId     = required(uuid)
          copyId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RecallOverdueCopy" {
        every   = "15m"
        reads   = OverdueLoansView
        command = RecallCopy
      }

      flow = <<-FLOW
        command -> event:    RecallCopy -> CopyRecalled
      FLOW

      spec "recalls copies that are overdue" {
        then = command(RecallCopy)
      }

      spec "calls in a copy before its due date" {
        when = RecallCopy
        then = [CopyRecalled]
      }

      spec "refuses to recall a copy already returned" {
        given = [CopyReturned]
        when  = RecallCopy
        then  = rejected(OneCopyPerLoan)
      }
    }

    slice "Return Copy" {
      command "ReturnCopy" {
        fields {
          loanId = required(uuid)
          copyId = required(string)
        }
      }

      event "CopyReturned" {
        type = "com.library.lending.copy-returned"

        fields {
          loanId     = required(uuid)
          copyId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
      FLOW

      spec "returns a loaned copy to the library" {
        when = ReturnCopy
        then = [CopyReturned]
      }

      spec "refuses to return a copy already returned" {
        given = [CopyReturned]
        when  = ReturnCopy
        then  = rejected(OneCopyPerLoan)
      }
    }
  }
}

context "Reading Room" {
  description = "Who is sitting where, and for how long"
  mode        = dcb

  invariants {
    OneReaderPerDesk = "A desk seats at most one reader at any moment"
  }

  slice "Desk Occupancy" {
    view "DeskOccupancyView" {
      description = "Which desks are taken"
      subscribes  = [DeskClaimed]

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }
  }

  slice "Claim Desk" {
    description = "A reader takes a seat"

    command "ClaimDesk" {
      fields {
        memberId      = required(string)
        deskId        = required(string)
        preferredZone = string
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskClaimed" {
      description = "A reader sat down"
      type        = "com.library.reading-room.desk-claimed"

      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        sessionId = required(uuid)
        deskId    = required(string)
        memberId  = required(string)
        claimedAt = required(timestamp)
        quietZone = bool
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
      command -> rejected: ClaimDesk -> OneReaderPerDesk
    FLOW

    spec "seats a reader at a free desk" {
      when = ClaimDesk({ memberId = "M-40817", preferredZone = "north gallery" })
      then = [DeskClaimed({ sessionId = "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", claimedAt = "2024-07-05T09:15:00Z", quietZone = true })]
    }

    spec "refuses a desk another reader is seated at" {
      given = [DeskClaimed({ deskId = "D-5817", quietZone = false })]
      when  = ClaimDesk({ memberId = "M-63204", deskId = "D-5817" })
      then  = rejected(OneReaderPerDesk)
    }
  }

  slice "Import External Desk Booking" {
    description = "A booking made outside the library's own system"

    command "ImportExternalDeskBooking" {
      fields {
        externalRef = required(string)
        deskId      = required(string)
        memberId    = required(string)
      }
    }

    translation "ExternalDeskBookingImport" {
      description     = "Turns a room-booking record into a desk claim"
      external_system = "Room Booking API"
      reads           = DeskOccupancyView
      command         = ImportExternalDeskBooking

      event "ExternalDeskBookingImported" {
        type   = "com.library.reading-room.external-desk-booking-imported"
        source = external("Room Booking API")

        tags {
          desk   = deskId
          reader = memberId
        }

        fields {
          externalRef = required(string)
          deskId      = required(string)
          memberId    = required(string)
          importedAt  = required(timestamp)
        }
      }
    }

    spec "imports a desk booking from an external system" {
      given = [DeskClaimed]
      when  = ImportExternalDeskBooking
      then  = [ExternalDeskBookingImported]
    }

    spec "refuses to import a booking for an occupied desk" {
      given = [DeskClaimed]
      when  = ImportExternalDeskBooking
      then  = rejected(OneReaderPerDesk)
    }
  }
}
`

// SubscribedEventsHotelStays has views that subscribe to events two or more
// slices away, which the drawn diagrams copy, and to an event in the slice next
// to theirs, which they do not. StayHistoryView, under an aggregate, and
// CleaningPlanView, in a DCB context, each subscribe to one event next to them,
// and StayHistoryView's events include one a translation nests. OccupancyView
// subscribes to three events, each two or more slices away.
const SubscribedEventsHotelStays = `emod = 1

# A hotel stay, whose history reads every step a stay takes
model "Hotel Stays" {
}

context "Stays" {
  aggregate "Stay" {
    slice "Reserve Room" {
      command "ReserveRoom" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      event "RoomReserved" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ReserveRoom -> RoomReserved
      FLOW
    }

    slice "Check In" {
      command "CheckIn" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      event "GuestCheckedIn" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    CheckIn -> GuestCheckedIn
      FLOW
    }

    slice "Import Breakfast Orders" {
      command "RecordBreakfast" {
        fields {
          stayId = required(string)
          dish   = required(string)
        }
      }

      translation "BreakfastImporter" {
        external_system = "Kitchen POS"
        command         = RecordBreakfast

        event "BreakfastOrdered" {
          fields {
            stayId = required(string)
            dish   = required(string)
          }
        }
      }
    }

    slice "Check Out" {
      command "CheckOut" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      event "GuestCheckedOut" {
        fields {
          stayId     = required(string)
          roomNumber = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    CheckOut -> GuestCheckedOut
      FLOW
    }

    slice "See Stay History" {
      view "StayHistoryView" {
        subscribes = [RoomReserved, GuestCheckedIn, BreakfastOrdered, GuestCheckedOut]

        fields {
          stayId = required(string)
        }
      }
    }

    slice "See Occupancy" {
      view "OccupancyView" {
        subscribes = [RoomReserved, GuestCheckedIn, GuestCheckedOut]

        fields {
          roomNumber = required(string)
        }
      }
    }
  }
}

context "Housekeeping" {
  mode = dcb

  slice "Clean Room" {
    command "CleanRoom" {
      fields {
        roomNumber = required(string)
        cleanedBy  = required(string)
      }

      decides_on {
        events = [RoomCleaned]
        where  = tag(room, roomNumber)
      }
    }

    event "RoomCleaned" {
      tags {
        room = roomNumber
      }

      fields {
        roomNumber = required(string)
        cleanedBy  = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    CleanRoom -> RoomCleaned
    FLOW
  }

  slice "Plan Cleaning" {
    view "CleaningPlanView" {
      subscribes = [RoomReserved, GuestCheckedIn, GuestCheckedOut, RoomCleaned]

      fields {
        roomNumber = required(string)
      }
    }
  }
}
`

// SpecLibraryLendingSpecNames transcribes the name of every scenario
// SpecLibraryLending states, both slice homes together and in declaration order,
// so a walk or a strip that reaches only one of the homes reads back short
// against it.
var SpecLibraryLendingSpecNames = []string{
	"borrows a copy no one holds",
	"borrows a copy the member before returned",
	"refuses a copy already on loan",
	"returns a copy the member holds",
	"refuses to return a copy the member no longer holds",
	"seats a reader at a free desk",
	"refuses a desk another reader is seated at",
	"frees the desk its reader is seated at",
	"refuses to free a desk already empty",
}

// SpecPayload names the spec and the reference a payload is written on beside
// the values it states. The reference alone cannot tell two payloads apart when
// two specs write one on the same event, which PayloadLibraryLending
// deliberately does.
type SpecPayload struct {
	SpecName  string
	Reference string
	Values    []PayloadValue
}

// PayloadValue is one field of a payload as its author wrote it: the source text
// of the literal, never a decoded number, so 12.50 is told from 12.5.
type PayloadValue struct {
	Field string
	Value string
	Kind  ast.LiteralKind
}

// PayloadLibraryLendingPayloads transcribes every payload PayloadLibraryLending
// states, filed under the reference stating it, both slice homes together and in
// the order a spec's given, when and then are walked, so a strip or a walk that
// reaches only one of the homes reads back short against it.
var PayloadLibraryLendingPayloads = []SpecPayload{
	{
		SpecName:  "borrows a copy no one holds",
		Reference: "BorrowCopy",
		Values: []PayloadValue{
			{Field: "memberId", Value: "M-40817", Kind: ast.StringLiteral},
			{Field: "copyId", Value: "C-93204", Kind: ast.StringLiteral},
			{Field: "dueOn", Value: "2024-07-19", Kind: ast.StringLiteral},
			{Field: "shelfMark", Value: "AURELIA", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "borrows a copy no one holds",
		Reference: "CopyBorrowed",
		Values: []PayloadValue{
			{Field: "loanId", Value: "7c9e6679-7425-40de-944b-e07fc1f90ae7", Kind: ast.StringLiteral},
			{Field: "borrowedAt", Value: "2024-07-05T14:32:00Z", Kind: ast.StringLiteral},
			{Field: "catalogueNumber", Value: "4821", Kind: ast.IntegerLiteral},
			{Field: "lateFee", Value: "12.50", Kind: ast.DecimalLiteral},
			{Field: "expedited", Value: "true", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "refuses a copy already on loan",
		Reference: "CopyBorrowed",
		Values: []PayloadValue{
			{Field: "copyId", Value: "C-93204", Kind: ast.StringLiteral},
			{Field: "expedited", Value: "false", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "refuses a copy already on loan",
		Reference: "BorrowCopy",
		Values: []PayloadValue{
			{Field: "copyId", Value: "C-93204", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "seats a reader at a desk its last reader released",
		Reference: "DeskReleased",
		Values: []PayloadValue{
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
			{Field: "releasedAt", Value: "2024-07-05T08:50:00Z", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "seats a reader at a desk its last reader released",
		Reference: "ClaimDesk",
		Values: []PayloadValue{
			{Field: "memberId", Value: "M-40817", Kind: ast.StringLiteral},
			{Field: "preferredZone", Value: "north gallery", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "seats a reader at a desk its last reader released",
		Reference: "DeskClaimed",
		Values: []PayloadValue{
			{Field: "sessionId", Value: "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", Kind: ast.StringLiteral},
			{Field: "claimedAt", Value: "2024-07-05T09:15:00Z", Kind: ast.StringLiteral},
			{Field: "quietZone", Value: "true", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "refuses a desk another reader is seated at",
		Reference: "DeskClaimed",
		Values: []PayloadValue{
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
			{Field: "quietZone", Value: "false", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "refuses a desk another reader is seated at",
		Reference: "ClaimDesk",
		Values: []PayloadValue{
			{Field: "memberId", Value: "M-63204", Kind: ast.StringLiteral},
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "frees the desk its reader is seated at",
		Reference: "DeskClaimed",
		Values: []PayloadValue{
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
			{Field: "memberId", Value: "M-40817", Kind: ast.StringLiteral},
			{Field: "quietZone", Value: "false", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "frees the desk its reader is seated at",
		Reference: "ReleaseDesk",
		Values: []PayloadValue{
			{Field: "sessionId", Value: "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", Kind: ast.StringLiteral},
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
			{Field: "memberId", Value: "M-40817", Kind: ast.StringLiteral},
		},
	},
	{
		SpecName:  "frees the desk its reader is seated at",
		Reference: "DeskReleased",
		Values: []PayloadValue{
			{Field: "releasedAt", Value: "2024-07-05T11:40:00Z", Kind: ast.StringLiteral},
			{Field: "seatedFor", Value: "145.25", Kind: ast.DecimalLiteral},
		},
	},
	{
		SpecName:  "refuses to free a desk already empty",
		Reference: "DeskClaimed",
		Values: []PayloadValue{
			{Field: "sessionId", Value: "3f21c8a7-6d94-4b02-9e15-7c8a3d5f2b64", Kind: ast.StringLiteral},
			{Field: "claimedAt", Value: "2024-07-04T16:05:00Z", Kind: ast.StringLiteral},
			{Field: "quietZone", Value: "true", Kind: ast.BooleanLiteral},
		},
	},
	{
		SpecName:  "refuses to free a desk already empty",
		Reference: "ReleaseDesk",
		Values: []PayloadValue{
			{Field: "sessionId", Value: "b6f4a3d2-91c8-4e57-8f10-2d6a5c7e9b31", Kind: ast.StringLiteral},
			{Field: "deskId", Value: "D-5817", Kind: ast.StringLiteral},
			{Field: "memberId", Value: "M-40817", Kind: ast.StringLiteral},
		},
	},
}

// RejectionEdge names both halves of a rejection edge. A transcription of the
// invariant alone cannot tell two edges apart when two slices reject the same
// one, which RejectionLibraryLending deliberately does.
type RejectionEdge struct {
	CommandName   string
	InvariantName string
}

// RejectionLibraryLendingRejections transcribes every rejection edge
// RejectionLibraryLending states, both slice homes together and in declaration
// order, so a walk or a strip that reaches only one of the homes reads back short
// against it.
var RejectionLibraryLendingRejections = []RejectionEdge{
	{CommandName: "BorrowCopy", InvariantName: "OneCopyPerLoan"},
	{CommandName: "ReturnCopy", InvariantName: "OneCopyPerLoan"},
	{CommandName: "ClaimDesk", InvariantName: "OneReaderPerDesk"},
}

// SlicePatternLibraryLendingSpecNames transcribes the name of every scenario
// SlicePatternLibraryLending states, both slice homes together and in
// declaration order, so a walk or a strip that reaches only one of the homes
// reads back short against it.
var SlicePatternLibraryLendingSpecNames = []string{
	"borrows a copy no one holds",
	"refuses a copy already on loan",
	"borrows a copy the member before returned",
	"lists the loans a member holds",
	"reminds a member when a copy becomes due",
	"sanctions a member's loan",
	"refuses to remind a member with no overdue loans",
	"recalls copies that are overdue",
	"calls in a copy before its due date",
	"refuses to recall a copy already returned",
	"returns a loaned copy to the library",
	"refuses to return a copy already returned",
	"seats a reader at a free desk",
	"refuses a desk another reader is seated at",
	"imports a desk booking from an external system",
	"refuses to import a booking for an occupied desk",
}

// SlicePatternLibraryLendingOutcomeKinds transcribes the outcome kind of every
// scenario SlicePatternLibraryLending states, both slice homes together and in
// declaration order, so a walk or a strip that collapses one outcome kind into
// another reads back short against it.
var SlicePatternLibraryLendingOutcomeKinds = []string{
	"events",
	"rejection",
	"events",
	"view",
	"command",
	"events",
	"rejection",
	"command",
	"events",
	"rejection",
	"events",
	"rejection",
	"events",
	"rejection",
	"events",
	"rejection",
}

// AutomationReadsLibraryLendingViewNames transcribes the view every automation
// of AutomationReadsLibraryLending reads, both slice homes together and in
// declaration order, so a walk or a strip that reaches only one of the homes
// reads back short against it. The automation that reads no view contributes
// nothing, so the list is shorter than the automation count.
var AutomationReadsLibraryLendingViewNames = []string{
	"MemberLoansView",
	"DeskOccupancyView",
	"MemberLoansView",
}

// AutomationReadsLibraryLendingActivationEvents transcribes the event every
// automation of AutomationReadsLibraryLending activates on, both slice homes
// together and in declaration order, so a walk or a rewrite that drops one reads
// back short against it. Every automation names one, so the list is as long as
// the automation count and longer than the views above.
var AutomationReadsLibraryLendingActivationEvents = []string{
	"CopyBorrowed",
	"CopyBorrowed",
	"DeskClaimed",
	"DeskReleased",
}

// ScreenLibraryLending declares its screens at the top level and shows them
// from slices in both slice homes: one screen in two slices with different reads
// and commands, a slice with two shows blocks of two screens, a shows block with
// no command between two that have one, a shows block with no reads, a command
// list of two, a described screen, and a slice where an automation issues one
// command beside a shows block that issues another.
const ScreenLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the screens its people work at
model "Library Lending" {
}

# The terminal a librarian lends and takes back copies at
screen "LendingDesk" {
  description = "The terminal a librarian lends and takes back copies at"
}

screen "OverdueReport" {
}

screen "DeskKiosk" {
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }
    }

    slice "Return Copy" {
      shows {
        screen  = LendingDesk
        command = [ReturnCopy, RenewLoan]
      }

      command "ReturnCopy" {
        fields {
          loanId = required(string)
        }
      }

      command "RenewLoan" {
        fields {
          loanId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      event "LoanRenewed" {
        fields {
          loanId    = required(string)
          renewedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
        command -> event:    RenewLoan -> LoanRenewed
      FLOW
    }

    slice "Chase Overdue Copy" {
      shows {
        screen  = OverdueReport
        reads   = [MemberLoansView, DeskOccupancyView]
        command = RecallCopy
      }

      shows {
        screen = DeskKiosk
        reads  = DeskOccupancyView
      }

      command "RemindMember" {
        fields {
          loanId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = MemberLoansView
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    shows {
      screen  = DeskKiosk
      reads   = DeskOccupancyView
      command = ClaimDesk
    }

    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed]

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }
  }
}
`

// ScreenImageLibraryLending is ScreenLibraryLending with the path of a mockup on
// two of its screens. The screen with no image sits between the two that have
// one, the last screen has an image and no description, and one path starts
// with ./ and the other with .., so a reader or a writer that drops either case
// reads back short. No path names a file in the repository.
const ScreenImageLibraryLending = `emod = 1

# Lending a library's copies and seating its readers, with the screens its people work at and their mockups
model "Library Lending" {
}

# The terminal a librarian lends and takes back copies at
screen "LendingDesk" {
  description = "The terminal a librarian lends and takes back copies at"
  image       = "./wireframes/lending-desk.png"
}

screen "OverdueReport" {
}

screen "DeskKiosk" {
  image = "../mockups/desk-kiosk.png"
}

context "Lending" {
  aggregate "Loan" {
    slice "Borrow Copy" {
      shows {
        screen  = LendingDesk
        reads   = MemberLoansView
        command = BorrowCopy
      }

      command "BorrowCopy" {
        fields {
          memberId = required(string)
          copyId   = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          loanId   = required(string)
          memberId = required(string)
          copyId   = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    slice "Review Member Loans" {
      view "MemberLoansView" {
        subscribes = [CopyBorrowed]

        fields {
          loanId   = required(string)
          memberId = required(string)
        }
      }
    }

    slice "Return Copy" {
      shows {
        screen  = LendingDesk
        command = [ReturnCopy, RenewLoan]
      }

      command "ReturnCopy" {
        fields {
          loanId = required(string)
        }
      }

      command "RenewLoan" {
        fields {
          loanId = required(string)
        }
      }

      event "CopyReturned" {
        fields {
          loanId     = required(string)
          returnedAt = required(timestamp)
        }
      }

      event "LoanRenewed" {
        fields {
          loanId    = required(string)
          renewedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ReturnCopy -> CopyReturned
        command -> event:    RenewLoan -> LoanRenewed
      FLOW
    }

    slice "Chase Overdue Copy" {
      shows {
        screen  = OverdueReport
        reads   = [MemberLoansView, DeskOccupancyView]
        command = RecallCopy
      }

      shows {
        screen = DeskKiosk
        reads  = DeskOccupancyView
      }

      command "RemindMember" {
        fields {
          loanId = required(string)
        }
      }

      command "RecallCopy" {
        fields {
          loanId = required(string)
        }
      }

      event "MemberReminded" {
        fields {
          loanId     = required(string)
          remindedAt = required(timestamp)
        }
      }

      event "CopyRecalled" {
        fields {
          loanId     = required(string)
          recalledAt = required(timestamp)
        }
      }

      automation "RemindOnDueDate" {
        on      = CopyBorrowed
        reads   = MemberLoansView
        command = RemindMember
      }

      flow = <<-FLOW
        command -> event:    RemindMember -> MemberReminded
        command -> event:    RecallCopy -> CopyRecalled
      FLOW
    }
  }
}

context "Reading Room" {
  mode = dcb

  slice "Claim Desk" {
    shows {
      screen  = DeskKiosk
      reads   = DeskOccupancyView
      command = ClaimDesk
    }

    command "ClaimDesk" {
      fields {
        memberId = required(string)
        deskId   = required(string)
      }

      decides_on {
        events = [DeskClaimed]
        where  = tag(desk, deskId) && tag(reader, memberId)
      }
    }

    event "DeskClaimed" {
      tags {
        desk   = deskId
        reader = memberId
      }

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    ClaimDesk -> DeskClaimed
    FLOW
  }

  slice "Browse Desk Occupancy" {
    view "DeskOccupancyView" {
      subscribes = [DeskClaimed]

      fields {
        deskId   = required(string)
        memberId = required(string)
      }
    }
  }
}
`

// ScreenImageLibraryLendingImages transcribes the image each screen of
// ScreenImageLibraryLending states, in declaration order. The screen with no
// image contributes nothing.
var ScreenImageLibraryLendingImages = []string{
	"./wireframes/lending-desk.png",
	"../mockups/desk-kiosk.png",
}

// ScreenLibraryLendingAppearanceReads transcribes the views each shows block of
// ScreenLibraryLending reads, both slice homes together and in declaration order.
var ScreenLibraryLendingAppearanceReads = []string{
	"MemberLoansView",
	"MemberLoansView",
	"DeskOccupancyView",
	"DeskOccupancyView",
	"DeskOccupancyView",
}

// ScreenLibraryLendingAppearanceCommands transcribes the commands each shows
// block of ScreenLibraryLending issues, both slice homes together and in
// declaration order.
var ScreenLibraryLendingAppearanceCommands = []string{
	"BorrowCopy",
	"ReturnCopy",
	"RenewLoan",
	"RecallCopy",
	"ClaimDesk",
}

// AppearanceReadsLibraryLendingAppearanceViewNames transcribes the view every
// shows block of AppearanceReadsLibraryLending reads, both slice homes together
// and in declaration order, so a walk or a strip that reaches only one of the homes reads back
// short against it. The shows block that reads no view contributes nothing, and
// neither does a slice that shows no screen, so the list is shorter than either
// count.
var AppearanceReadsLibraryLendingAppearanceViewNames = []string{
	"MemberLoansView",
	"DeskOccupancyView",
	"DeskOccupancyView",
}

// AppearanceReadsLibraryLendingAutomationViewNames transcribes the view every
// automation of AppearanceReadsLibraryLending reads, both slice homes together
// and in declaration order, so the same fixture answers for both constructs that
// name a view they read and a strip reaching the wrong one reads back short.
var AppearanceReadsLibraryLendingAutomationViewNames = []string{
	"MemberLoansView",
	"DeskOccupancyView",
	"MemberLoansView",
}

// AutomationScheduleLibraryLendingSchedules transcribes the cadence every
// automation of AutomationScheduleLibraryLending runs on, both slice homes
// together and in declaration order, so a walk or a rewrite that reaches only
// one of the homes reads back short against it. The automations naming an
// activation event instead contribute nothing, so the list is shorter than the
// automation count.
var AutomationScheduleLibraryLendingSchedules = []string{
	"0 9 * * *",
	"15m",
	"0 22 * * *",
	"45m",
}

// AutomationScheduleLibraryLendingActivationEvents transcribes the event the
// automations of AutomationScheduleLibraryLending that state one activate on,
// both slice homes together and in declaration order, so the same fixture is
// read back for both forms an automation has of stating when it runs.
var AutomationScheduleLibraryLendingActivationEvents = []string{
	"MemberReminded",
	"DeskReleased",
}

// AutomationDelayLibraryLendingDelays transcribes the delay every automation of
// AutomationDelayLibraryLending fires after, both slice homes together and in
// declaration order, so a walk or a strip that reaches only one of the homes
// reads back short against it. The automations that activate immediately and the
// one that runs on a schedule contribute nothing, so the list is shorter than the
// automation count.
var AutomationDelayLibraryLendingDelays = []string{
	"72h",
	"30m",
}

// WireTypeLibraryLendingWireTypes transcribes the wire type every event of
// WireTypeLibraryLending binds, both slice homes together and in declaration
// order, so a walk or a strip that reaches only one of the homes — or that
// misses the event a translation nests — reads back short against it. The event
// stating no wire type contributes nothing, so the list counts what the model
// binds rather than how many events it declares.
var WireTypeLibraryLendingWireTypes = []string{
	"com.library.lending.copy-borrowed",
	"com.library.lending.copy-recalled",
	"com.library.lending.copy-returned",
	"com.library.reading-room.desk-claimed",
	"com.library.reading-room.desk-released",
	"com.library.reading-room.external-desk-booking-imported",
}

// DescribedHotelReservationDescriptions transcribes the description
// DescribedHotelReservation states for every construct declared under its model,
// filed under the name that construct carries, with the event a translation
// nests filed under the translation's own name followed by "event". The model's
// own description is left out: it belongs to the model rather than to a
// construct the model declares.
var DescribedHotelReservationDescriptions = map[string]string{
	"Reservations":             "Everything the hotel knows about a stay before the guest arrives",
	"Reservation":              "One guest holding one room over one date range",
	"Make Reservation":         "A guest books a room from the public site",
	"ReservationForm":          "The booking form on the public site",
	"MakeReservation":          "Ask the hotel to hold a room for a date range, 10% deposit taken up front",
	"ReservationMade":          "A room is held for a guest",
	"View Reservations":        "A guest reviews the stays they have booked",
	"ReservationsView":         "Every reservation with the stage it has reached",
	"Auto Confirm Reservation": "The hotel confirms a held room without a clerk touching it",
	"ConfirmReservation":       "Turn a held room into a confirmed stay",
	"AutoConfirm":              "Confirms every reservation the moment it is made",
	"Import External Booking":  "A booking made on a partner site becomes a reservation here",
	"ImportBooking":            "Record a booking taken by a partner site",
	"BookingImport":            "Restates a partner webhook in the hotel's own language",
	"BookingImport event":      "A partner site reported a booking",
}

// WithOrdinaryFieldNames renames every field of model in place so that no name
// spells a DSL keyword, giving KeywordFieldSearchCatalog a twin that differs
// from it in nothing but the naming of its fields. Renaming the parsed model
// rather than its source keeps every recorded position identical, so a
// comparison between the two answers only the naming question.
func WithOrdinaryFieldNames(model *ast.Model) *ast.Model {
	if model == nil {
		return nil
	}
	for i, field := range declaredFields(model) {
		field.Name = fmt.Sprintf("attribute%d", i+1)
	}
	return model
}

// WithoutSpecs returns a copy of model whose slices state no spec, in both homes
// a slice has — nested in an aggregate and declared directly on a context. The
// original keeps every spec it was written with, so a caller comparing the two
// is not comparing a model with itself.
func WithoutSpecs(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Specs = nil
	})
}

// WithoutSpecPayloads returns a copy of model whose spec references state no
// example payload, in both homes a slice has — nested in an aggregate and
// declared directly on a context. Every spec keeps its name, its references and
// its outcome; only the payloads go. The original keeps every payload it was
// written with, so a caller comparing the two is not comparing a model with
// itself, which is why each spec and each element it holds is copied rather than
// edited where it sits.
func WithoutSpecPayloads(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Specs = editedCopies(s.Specs, func(spec *ast.Spec) {
			spec.Given = editedCopies(spec.Given, clearPayload)
			spec.When = editedCopy(spec.When, clearPayload)
			if events, ok := spec.Then.(*ast.ThenEvents); ok {
				spec.Then = &ast.ThenEvents{Events: editedCopies(events.Events, clearPayload)}
			}
		})
	})
}

func clearPayload(element *ast.SpecElement) {
	element.Payload = nil
}

// WithoutRejections returns a copy of model whose slices state no rejection edge,
// in both homes a slice has — nested in an aggregate and declared directly on a
// context. The original keeps every edge it was written with, so a caller
// comparing the two is not comparing a model with itself. Flows, specs and
// invariants are left alone: only the rejection edge is the subject of the
// comparison, and a slice whose flow block held nothing else keeps that block.
func WithoutRejections(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Rejections = nil
	})
}

// WithoutAutomationReads returns a copy of model whose automations name no view
// they read, in both homes a slice has — nested in an aggregate and declared
// directly on a context. The original keeps every view it was written reading,
// so a caller comparing the two is not comparing a model with itself. What a
// shows block and a translation read is left alone: only an automation's reads is
// the subject of the comparison.
func WithoutAutomationReads(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Automations = editedCopies(s.Automations, func(auto *ast.Automation) {
			auto.Reads = ""
			auto.ReadsPos = ast.Position{}
		})
	})
}

// WithoutAutomationDelays returns a copy of model whose automations fire after
// no delay, in both homes a slice has — nested in an aggregate and declared
// directly on a context. The original keeps every delay it was written stating,
// so a caller comparing the two is not comparing a model with itself. Which
// event or schedule each automation activates on is left alone: only the delay
// is the subject of the comparison, and stripping it leaves a model the parser
// still accepts.
func WithoutAutomationDelays(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Automations = editedCopies(s.Automations, func(auto *ast.Automation) {
			auto.After = ""
			auto.AfterPos = ast.Position{}
		})
	})
}

// WithoutAppearanceReads returns a copy of model whose shows blocks read no view,
// in both slice homes. What each shows block issues is left alone.
func WithoutAppearanceReads(model *ast.Model) *ast.Model {
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Appearances = editedCopies(s.Appearances, func(appearance *ast.Appearance) {
			appearance.Reads = nil
			appearance.ReadsPos = nil
		})
	})
}

// WithoutWireTypes returns a copy of model whose events bind no wire type, in
// both homes a slice has — nested in an aggregate and declared directly on a
// context — and on the event a translation nests. The original keeps every wire
// type it was written binding, so a caller comparing the two is not comparing a
// model with itself.
func WithoutWireTypes(model *ast.Model) *ast.Model {
	clear := func(event *ast.Event) {
		event.WireType = ""
		event.WireTypePos = ast.Position{}
	}
	return copyWithEditedSlices(model, func(s *ast.Slice) {
		s.Events = editedCopies(s.Events, clear)
		s.Translations = editedCopies(s.Translations, func(translation *ast.Translation) {
			translation.Event = editedCopy(translation.Event, clear)
		})
	})
}

// WithoutScreenImages returns a copy of model whose screens state no image. The
// original keeps each image it was written with.
func WithoutScreenImages(model *ast.Model) *ast.Model {
	if model == nil {
		return nil
	}
	copied := *model
	copied.Screens = editedCopies(model.Screens, func(screen *ast.Screen) {
		screen.Image = ""
		screen.ImagePos = ast.Position{}
	})
	return &copied
}

// DeclaredScreenImages names the image each screen of model states, in
// declaration order. A screen with no image contributes nothing.
func DeclaredScreenImages(model *ast.Model) []string {
	var images []string
	for _, screen := range model.Screens {
		if screen.Image != "" {
			images = append(images, screen.Image)
		}
	}
	return images
}

// copyWithEditedSlices hands edit a copy of every slice in both homes — nested in
// an aggregate and declared directly on a context. A copied slice still points at
// the original's commands, events, views and automations, so an edit reaching
// inside one of those has to copy it too or it writes through to the model this
// was called with.
func copyWithEditedSlices(model *ast.Model, edit func(*ast.Slice)) *ast.Model {
	if model == nil {
		return nil
	}
	copied := *model
	copied.Contexts = editedCopies(model.Contexts, func(ctx *ast.Context) {
		ctx.Slices = editedCopies(ctx.Slices, edit)
		ctx.Aggregates = editedCopies(ctx.Aggregates, func(agg *ast.Aggregate) {
			agg.Slices = editedCopies(agg.Slices, edit)
		})
	})
	return &copied
}

// editedCopies applies edit to a copy of every item and leaves a nil list nil
// rather than preallocating an empty one: an empty list differs from the original
// all by itself, which is enough to satisfy a caller's "the twin differs" guard
// with nothing edited at all.
func editedCopies[T any](items []*T, edit func(*T)) []*T {
	var copies []*T
	for _, item := range items {
		copies = append(copies, editedCopy(item, edit))
	}
	return copies
}

// editedCopy edits a copy rather than the item it was handed, because a slice
// holds each construct as a pointer into the model the caller passed: clearing
// one where it sits leaves the twin and the original reading alike.
func editedCopy[T any](item *T, edit func(*T)) *T {
	if item == nil {
		return nil
	}
	edited := *item
	edit(&edited)
	return &edited
}

// DeclaredSpecNames names every spec model states, both slice homes together and
// in declaration order, so a caller pairing it with a transcribed list reads back
// short when a strip or a walk reaches only one of the homes.
func DeclaredSpecNames(model *ast.Model) []string {
	var names []string
	for _, s := range declaredSlices(model) {
		for _, spec := range s.Specs {
			names = append(names, spec.Name)
		}
	}
	return names
}

// DeclaredSpecPayloads names every payload model states, filed under the
// reference stating it, both slice homes together and in the order a spec's
// given, when and then are walked. A reference stating no payload contributes
// nothing, so a caller pairing this with a transcribed list is comparing stated
// payloads rather than counting references.
func DeclaredSpecPayloads(model *ast.Model) []SpecPayload {
	var payloads []SpecPayload
	appendStated := func(specName string, element *ast.SpecElement) {
		if element == nil || len(element.Payload) == 0 {
			return
		}
		stated := SpecPayload{SpecName: specName, Reference: element.Name}
		for _, field := range element.Payload {
			stated.Values = append(stated.Values, PayloadValue{
				Field: field.Name,
				Value: field.Value,
				Kind:  field.Kind,
			})
		}
		payloads = append(payloads, stated)
	}

	for _, s := range declaredSlices(model) {
		for _, spec := range s.Specs {
			for _, given := range spec.Given {
				appendStated(spec.Name, given)
			}
			appendStated(spec.Name, spec.When)
			if events, ok := spec.Then.(*ast.ThenEvents); ok {
				for _, event := range events.Events {
					appendStated(spec.Name, event)
				}
			}
		}
	}
	return payloads
}

// DeclaredRejections names every rejection edge model states, both slice homes
// together and in declaration order, so a caller pairing it with a transcribed
// list reads back short when a strip or a walk reaches only one of the homes.
func DeclaredRejections(model *ast.Model) []RejectionEdge {
	var edges []RejectionEdge
	for _, s := range declaredSlices(model) {
		for _, rejection := range s.Rejections {
			edges = append(edges, RejectionEdge{
				CommandName:   rejection.CommandName,
				InvariantName: rejection.InvariantName,
			})
		}
	}
	return edges
}

// DeclaredDescriptions files the description every construct of model states
// under the name that construct carries, both slice homes together, with the
// event a translation nests filed under the translation's own name followed by
// "event", so a caller pairing it with a transcribed map reads back short when a
// walk reaches only one of the homes. The model's own description is left out,
// so the map holds constructs only.
func DeclaredDescriptions(model *ast.Model) map[string]string {
	described := make(map[string]string)
	describe := func(name, description string) {
		if description != "" {
			described[name] = description
		}
	}

	for _, screen := range model.Screens {
		describe(screen.Name, screen.Description)
	}
	for _, ctx := range model.Contexts {
		describe(ctx.Name, ctx.Description)
		for _, agg := range ctx.Aggregates {
			describe(agg.Name, agg.Description)
		}
	}
	for _, s := range declaredSlices(model) {
		describe(s.Name, s.Description)
		for _, cmd := range s.Commands {
			describe(cmd.Name, cmd.Description)
		}
		for _, evt := range s.Events {
			describe(evt.Name, evt.Description)
		}
		for _, v := range s.Views {
			describe(v.Name, v.Description)
		}
		for _, auto := range s.Automations {
			describe(auto.Name, auto.Description)
		}
		for _, tr := range s.Translations {
			describe(tr.Name, tr.Description)
			if tr.Event != nil {
				describe(tr.Name+" event", tr.Event.Description)
			}
		}
	}

	return described
}

// DeclaredSpecOutcomeKinds names the outcome kind of every spec model states,
// both slice homes together and in declaration order, so a caller pairing it
// with a transcribed list reads back short when a strip or a walk collapses one
// outcome kind into another.
func DeclaredSpecOutcomeKinds(model *ast.Model) []string {
	var kinds []string
	for _, s := range declaredSlices(model) {
		for _, spec := range s.Specs {
			kinds = append(kinds, specOutcomeKind(spec.Then))
		}
	}
	return kinds
}

func specOutcomeKind(then ast.ThenClause) string {
	switch then.(type) {
	case *ast.ThenEvents:
		return "events"
	case *ast.ThenRejected:
		return "rejection"
	case *ast.ThenView:
		return "view"
	case *ast.ThenCommand:
		return "command"
	default:
		return fmt.Sprintf("%T", then)
	}
}

// DeclaredAutomationReads names the view every automation of model reads, both
// slice homes together and in declaration order, so a caller pairing it with a
// transcribed list reads back short when a strip or a walk reaches only one of
// the homes.
func DeclaredAutomationReads(model *ast.Model) []string {
	return declaredAutomationEntries(model, func(auto *ast.Automation) string { return auto.Reads })
}

// DeclaredAppearanceReads names the views every shows block of model reads, both
// slice homes together and in declaration order.
func DeclaredAppearanceReads(model *ast.Model) []string {
	var reads []string
	for _, s := range declaredSlices(model) {
		for _, appearance := range s.Appearances {
			reads = append(reads, appearance.Reads...)
		}
	}
	return reads
}

// DeclaredAppearanceCommands names the commands every shows block of model
// issues, both slice homes together and in declaration order.
func DeclaredAppearanceCommands(model *ast.Model) []string {
	var commands []string
	for _, s := range declaredSlices(model) {
		for _, appearance := range s.Appearances {
			commands = append(commands, appearance.Commands...)
		}
	}
	return commands
}

// DeclaredActivationEvents names the event every automation of model activates
// on, both slice homes together and in declaration order, so a caller pairing it
// with a transcribed list reads back short when an entry goes missing or a walk
// reaches only one of the homes.
func DeclaredActivationEvents(model *ast.Model) []string {
	return declaredAutomationEntries(model, func(auto *ast.Automation) string { return auto.OnEvent })
}

// DeclaredSchedules names the cadence every automation of model runs on, both
// slice homes together and in declaration order, so a caller pairing it with a
// transcribed list reads back short when an entry goes missing or a walk reaches
// only one of the homes.
func DeclaredSchedules(model *ast.Model) []string {
	return declaredAutomationEntries(model, func(auto *ast.Automation) string { return auto.Schedule })
}

// DeclaredDelays names the delay every automation of model fires after, both
// slice homes together and in declaration order, so a caller pairing it with a
// transcribed list reads back short when an entry goes missing or a walk reaches
// only one of the homes. An automation stating no delay contributes nothing, so
// the list counts what the model states rather than how many automations it
// declares.
func DeclaredDelays(model *ast.Model) []string {
	return declaredAutomationEntries(model, func(auto *ast.Automation) string { return auto.After })
}

// DeclaredWireTypes names the wire type every event of model binds, both slice
// homes together and in declaration order, with the event a translation nests
// read after the slice's own events, so a caller pairing it with a transcribed
// list reads back short when a strip or a walk reaches only one of the homes or
// skips a translation. An event binding no wire type contributes nothing, so the
// list counts what the model binds rather than how many events it declares.
func DeclaredWireTypes(model *ast.Model) []string {
	var wireTypes []string
	for _, s := range declaredSlices(model) {
		for _, event := range s.Events {
			if event.WireType != "" {
				wireTypes = append(wireTypes, event.WireType)
			}
		}
		for _, translation := range s.Translations {
			if translation.Event != nil && translation.Event.WireType != "" {
				wireTypes = append(wireTypes, translation.Event.WireType)
			}
		}
	}
	return wireTypes
}

// declaredAutomationEntries leaves out the automations stating no entry, so a
// list read back against a transcribed one counts what the model says rather
// than how many automations it declares.
func declaredAutomationEntries(model *ast.Model, entry func(*ast.Automation) string) []string {
	var entries []string
	for _, s := range declaredSlices(model) {
		for _, auto := range s.Automations {
			if stated := entry(auto); stated != "" {
				entries = append(entries, stated)
			}
		}
	}
	return entries
}

func declaredSlices(model *ast.Model) []*ast.Slice {
	var slices []*ast.Slice
	for _, ctx := range model.Contexts {
		for _, agg := range ctx.Aggregates {
			slices = append(slices, agg.Slices...)
		}
		slices = append(slices, ctx.Slices...)
	}
	return slices
}

func declaredFields(model *ast.Model) []*ast.Field {
	return fieldsOfSlices(declaredSlices(model))
}

func fieldsOfSlices(slices []*ast.Slice) []*ast.Field {
	var fields []*ast.Field
	for _, s := range slices {
		for _, cmd := range s.Commands {
			fields = append(fields, cmd.Fields...)
		}
		for _, evt := range s.Events {
			fields = append(fields, evt.Fields...)
		}
		for _, v := range s.Views {
			fields = append(fields, v.Fields...)
		}
		for _, tr := range s.Translations {
			if tr.Event != nil {
				fields = append(fields, tr.Event.Fields...)
			}
		}
	}
	return fields
}

// Unparseable starts with a keyword the language does not define, so the lexer
// and parser report on line 1.
const Unparseable = `foobar {
}
`
