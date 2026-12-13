package admin

import "time"

// movieRequest is a film to add or replace. A new or changed TMDBID refetches its poster, trailer, synopsis and runtime.
type movieRequest struct {
	Title          string `json:"title" validate:"required,max=200"`
	Genre          string `json:"genre" validate:"required,max=100"`
	RuntimeMinutes int    `json:"runtimeMinutes" validate:"required,min=1,max=600"`
	Rating         string `json:"rating" validate:"required,max=10"`
	Synopsis       string `json:"synopsis" validate:"max=2000"`
	TMDBID         *int   `json:"tmdbID" validate:"omitempty,min=1"`
	Featured       bool   `json:"featured"`
}

// eventRequest is a showing to add or replace. Its seats' price comes from the format.
type eventRequest struct {
	MovieID  string    `json:"movieID" validate:"required,uuid"`
	RoomID   string    `json:"roomID" validate:"required,uuid"`
	StartsAt time.Time `json:"startsAt" validate:"required"`
	FormatID string    `json:"formatID" validate:"required,uuid"`
}

// formatRequest is a showing format to add or replace. Stripe's smallest charge in AUD is 50 cents.
type formatRequest struct {
	Name           string `json:"name" validate:"required,max=50"`
	BasePriceCents int    `json:"basePriceCents" validate:"min=50,max=100000"`
}

// ticketTypeRequest is a ticket type to add or replace. Note says who can have one, e.g. "under 15"; Under18 types
// aren't sold for 18+ films.
type ticketTypeRequest struct {
	Name          string `json:"name" validate:"required,max=50"`
	Note          string `json:"note" validate:"max=100"`
	DiscountCents int    `json:"discountCents" validate:"min=0,max=100000"`
	Under18       bool   `json:"under18"`
}

// priceRequest is what a cinema charges for a format. Stripe's smallest charge in AUD is 50 cents.
type priceRequest struct {
	PriceCents int `json:"priceCents" validate:"min=50,max=100000"`
}

// surchargeRequest is what a seat type adds to the format's price.
type surchargeRequest struct {
	SurchargeCents int `json:"surchargeCents" validate:"min=0,max=100000"`
}

// created is the ID of a new film, showing, format or ticket type.
type created struct {
	ID string `json:"id"`
}

// Movie is a film as staff see it, with every upcoming showing.
type Movie struct {
	MovieID        string    `db:"movie_id" json:"movieID"`
	Title          string    `db:"title" json:"title"`
	Genre          string    `db:"genre" json:"genre"`
	RuntimeMinutes int       `db:"runtime_minutes" json:"runtimeMinutes"`
	Rating         string    `db:"rating" json:"rating"`
	Synopsis       string    `db:"synopsis" json:"synopsis"`
	TMDBID         *int      `db:"tmdb_id" json:"tmdbID"`
	Featured       bool      `db:"featured" json:"featured"`
	Showings       []Showing `db:"showings" json:"showings"`
}

// Showing is an upcoming showing. Booked is how many seats are sold; a showing with any can't be changed, only cancelled.
// TimeZone is its cinema's, which its time is shown and edited on.
type Showing struct {
	EventID  string    `json:"eventID"`
	StartsAt time.Time `json:"startsAt"`
	FormatID string    `json:"formatID"`
	Format   string    `json:"format"`
	RoomID   string    `json:"roomID"`
	Room     string    `json:"room"`
	TimeZone string    `json:"timeZone"`
	Booked   int       `json:"booked"`
}

// DoorBooking is a booking as staff see it at the door: whose it is, what for, and whether it's been checked in.
type DoorBooking struct {
	BookingID   string     `db:"booking_id" json:"bookingID"`
	Ref         string     `db:"ref" json:"ref"`
	Name        string     `db:"name" json:"name"`
	Title       string     `db:"title" json:"title"`
	StartsAt    time.Time  `db:"starts_at" json:"startsAt"`
	TimeZone    string     `db:"time_zone" json:"timeZone"`
	Room        string     `db:"room" json:"room"`       // with its cinema, e.g. "Mildura · Screen 4"
	Seats       []string   `db:"seats" json:"seats"`     // e.g. "C4"
	Tickets     string     `db:"tickets" json:"tickets"` // by type, e.g. "2 Adult, 1 Child"
	CheckedInAt *time.Time `db:"checked_in_at" json:"checkedInAt"`
}

// Format is a kind of showing, e.g. "IMAX", with what a standard seat at one costs. A BuiltIn one can be repriced but
// not renamed or deleted.
type Format struct {
	FormatID       string `db:"format_id" json:"formatID"`
	Name           string `db:"name" json:"name"`
	BasePriceCents int    `db:"base_price_cents" json:"basePriceCents"`
	BuiltIn        bool   `db:"built_in" json:"builtIn"`
}

// Surcharge is what a seat type, e.g. "premium", adds to the price of a seat at any showing.
type Surcharge struct {
	SeatType       string `db:"seat_type" json:"seatType"`
	SurchargeCents int    `db:"surcharge_cents" json:"surchargeCents"`
}

// Room is a screen showings can be put in. TimeZone is its cinema's, which showings there are scheduled on.
type Room struct {
	RoomID   string `db:"room_id" json:"roomID"`
	Name     string `db:"name" json:"name"`
	Capacity int    `db:"capacity" json:"capacity"`
	TimeZone string `db:"time_zone" json:"timeZone"`
}

// cinemaRequest is a cinema to add or replace. Changing TimeZone keeps showings at the same instant, so their local
// times move; Postgres rejects a zone it doesn't know.
type cinemaRequest struct {
	Name       string  `json:"name" validate:"required,max=100"`
	Address    string  `json:"address" validate:"required,max=200"`
	City       string  `json:"city" validate:"required,max=100"`
	State      string  `json:"state" validate:"required,max=50"`
	Country    string  `json:"country" validate:"len=2,alpha,uppercase"`
	PostalCode string  `json:"postalCode" validate:"max=20"`
	Lat        float64 `json:"lat" validate:"min=-90,max=90"`
	Lng        float64 `json:"lng" validate:"min=-180,max=180"`
	TimeZone   string  `json:"timeZone" validate:"required,max=64"`
}

// hoursRequest is a cinema's whole week; a weekday left out is closed.
type hoursRequest struct {
	Hours []DayHours `json:"hours" validate:"max=7,dive"`
}

// exceptionRequest is a cinema's hours on one date. Opens and Closes both nil means closed all day.
type exceptionRequest struct {
	Opens  *string `json:"opens" validate:"omitempty,datetime=15:04"`
	Closes *string `json:"closes" validate:"omitempty,datetime=15:04"`
	Note   string  `json:"note" validate:"max=100"`
}

// roomRequest is a new screen: a grid of Rows rows (A, B, ...) of SeatsPerRow standard seats, shaped after with seatsRequest.
type roomRequest struct {
	CinemaID    string `json:"cinemaID" validate:"required,uuid"`
	Name        string `json:"name" validate:"required,max=50"`
	Rows        int    `json:"rows" validate:"min=1,max=26"`
	SeatsPerRow int    `json:"seatsPerRow" validate:"min=1,max=40"`
}

// roomFormatsRequest is every format a screen can show.
type roomFormatsRequest struct {
	FormatIDs []string `json:"formatIDs" validate:"required,max=50,dive,uuid"`
}

// nameRequest renames a screen.
type nameRequest struct {
	Name string `json:"name" validate:"required,max=50"`
}

// seatsRequest is a screen's whole seat layout. A column missing from a row has no seat, which leaves a gap on the seat
// map, e.g. an aisle. The server numbers the seats.
type seatsRequest struct {
	Seats []seatRequest `json:"seats" validate:"required,min=1,max=1040,dive"`
}

type seatRequest struct {
	Row  string `json:"row" validate:"required,max=3,alpha,uppercase"`
	Col  int    `json:"col" validate:"min=1,max=99"`
	Type string `json:"type" validate:"oneof=standard wheelchair companion premium"`
}

// staffRequest names the account to make staff.
type staffRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// Cinema is a cinema as staff set it up: where it is, its clock, its weekly hours, its exceptions from today on, its
// screens, and its own format prices.
type Cinema struct {
	CinemaID   string       `db:"cinema_id" json:"cinemaID"`
	Name       string       `db:"name" json:"name"`
	Address    string       `db:"address" json:"address"`
	City       string       `db:"city" json:"city"`
	State      string       `db:"state" json:"state"`
	Country    string       `db:"country" json:"country"`
	PostalCode string       `db:"postal_code" json:"postalCode"`
	Lat        float64      `db:"lat" json:"lat"`
	Lng        float64      `db:"lng" json:"lng"`
	TimeZone   string       `db:"time_zone" json:"timeZone"`
	Hours      []DayHours   `db:"hours" json:"hours"`
	Exceptions []Exception  `db:"exceptions" json:"exceptions"`
	Rooms      []CinemaRoom `db:"rooms" json:"rooms"`
	Prices     []Price      `db:"prices" json:"prices"`
}

// Price is what a cinema charges for a format in place of its usual price.
type Price struct {
	FormatID   string `json:"formatID"`
	PriceCents int    `json:"priceCents"`
}

// DayHours is when a cinema opens on a weekday (0 = Sunday), as "HH:MM" on its clock. Closes at or before Opens means
// after midnight.
type DayHours struct {
	Weekday int    `json:"weekday" validate:"min=0,max=6"`
	Opens   string `json:"opens" validate:"datetime=15:04"`
	Closes  string `json:"closes" validate:"datetime=15:04"`
}

// Exception is a date's hours in place of the weekly ones, e.g. closed (nil Opens and Closes) on Christmas Day.
type Exception struct {
	Day    string  `json:"day"` // YYYY-MM-DD
	Opens  *string `json:"opens"`
	Closes *string `json:"closes"`
	Note   string  `json:"note"`
}

// CinemaRoom is one of a cinema's screens. Capacity is its seat count; FormatIDs are the formats it can show.
type CinemaRoom struct {
	RoomID    string   `json:"roomID"`
	Name      string   `json:"name"`
	Capacity  int      `json:"capacity"`
	FormatIDs []string `json:"formatIDs"`
}

// RoomSeat is a seat in a screen's layout, drawn in column Col. Sold means a booking has ever had it, so it can't be removed.
type RoomSeat struct {
	Row    string `db:"row_label" json:"row"`
	Number int    `db:"seat_number" json:"number"`
	Col    int    `db:"col" json:"col"`
	Type   string `db:"seat_type" json:"type"`
	Sold   bool   `db:"sold" json:"sold"`
}

// StaffMember is an account with the admin role.
type StaffMember struct {
	UserID string `db:"user_id" json:"userID"`
	Name   string `db:"name" json:"name"`
	Email  string `db:"email" json:"email"`
}
