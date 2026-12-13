package booking

import "time"

// seatsRequest names the seats to hold or release for the showing in the path. 10 matches the frontend's MAX_SEATS.
type seatsRequest struct {
	SeatIDs []string `json:"seatIDs" validate:"required,min=1,max=10,unique,dive,uuid"`
}

// payRequest names the tickets to pay for at the showing in the path: each seat, and the ticket type it's sold as.
type payRequest struct {
	Tickets []ticketRequest `json:"tickets" validate:"required,min=1,max=10,unique=SeatID,dive"`
}

type ticketRequest struct {
	SeatID       string `json:"seatID" validate:"required,uuid"`
	TicketTypeID string `json:"ticketTypeID" validate:"required,uuid"`
}

// bookRequest names the Stripe payment to book seats with; the seats and ticket types come from the payment's metadata.
type bookRequest struct {
	PaymentIntentID string `json:"paymentIntentID" validate:"required,startswith=pi_,max=255"`
}

// paymentResponse is what the checkout page needs to show Stripe's card form and take the payment.
type paymentResponse struct {
	ClientSecret   string `json:"clientSecret"`
	PublishableKey string `json:"publishableKey"`
	AmountCents    int    `json:"amountCents"`
}

// holdResponse is how long the seats stay held. A duration rather than a time, so the client's clock doesn't matter.
type holdResponse struct {
	HoldSeconds int `json:"holdSeconds"`
}

// Booking is a confirmed booking. Ref is the short code shown on the ticket and in the email.
type Booking struct {
	BookingID string `json:"bookingID"`
	Ref       string `json:"ref"`
}

// freeSeats is how many of the asked-for seats a showing can still sell, with the showing's room, what the tickets cost
// together (see ticketPrice), how many were given a ticket type that exists, and how many of those are for under-18s
// while the film is 18+.
type freeSeats struct {
	RoomID     string `db:"room_id"`
	TotalCents int    `db:"total_cents"`
	Free       int    `db:"free"`
	Typed      int    `db:"typed"`
	Underage   int    `db:"underage"`
}

// lockedBooking is a booking being cancelled: its payment (nil if it was made before payments) and whether the
// showing is still far enough off to cancel.
type lockedBooking struct {
	PaymentIntentID *string `db:"payment_intent_id"`
	Cancellable     bool    `db:"cancellable"`
}

// UserBooking is one of the signed-in user's bookings (GET /bookings), with what its ticket shows.
type UserBooking struct {
	BookingID    string       `db:"booking_id" json:"bookingID"`
	Ref          string       `db:"ref" json:"ref"`
	EventID      string       `db:"event_id" json:"eventID"`
	Title        string       `db:"title" json:"title"`
	BackdropPath string       `db:"backdrop_path" json:"backdropPath"` // TMDB image path, "" when there's none
	StartsAt     time.Time    `db:"starts_at" json:"startsAt"`
	Cinema       string       `db:"cinema" json:"cinema"`
	TimeZone     string       `db:"time_zone" json:"timeZone"` // the cinema's, which its times are shown in
	Room         string       `db:"room" json:"room"`
	TotalCents   int          `db:"total_cents" json:"totalCents"` // what the seats sold for
	Seats        []bookedSeat `db:"seats" json:"seats"`
	Tickets      string       `db:"tickets" json:"tickets"` // by type, e.g. "2 Adult, 1 Child"
}

// bookedSeat is a seat on a UserBooking, e.g. row "C", number 4.
type bookedSeat struct {
	Row    string `json:"row"`
	Number int    `json:"number"`
}
