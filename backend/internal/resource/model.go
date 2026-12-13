package resource

import "time"

// Movie is a film with its upcoming showings, soonest first.
type Movie struct {
	MovieID        string    `db:"movie_id" json:"movieID"`
	Title          string    `db:"title" json:"title"`
	Genre          string    `db:"genre" json:"genre"`
	RuntimeMinutes int       `db:"runtime_minutes" json:"runtimeMinutes"`
	Rating         string    `db:"rating" json:"rating"`
	Synopsis       string    `db:"synopsis" json:"synopsis"`
	Featured       bool      `db:"featured" json:"featured"`          // pinned to the top of the listing
	PosterPath     string    `db:"poster_path" json:"posterPath"`     // TMDB poster, e.g. /abc.jpg; "" until fetched or if there is none
	BackdropPath   string    `db:"backdrop_path" json:"backdropPath"` // TMDB wide still, like PosterPath
	TrailerKey     string    `db:"trailer_key" json:"trailerKey"`     // YouTube video key; "" until fetched or if there is none
	Showings       []Showing `db:"showings" json:"showings"`
}

// Showing is one screening of a movie (an events row). Format is e.g. "IMAX"; Room is the room's name, e.g. "Screen 1";
// CinemaID and Cinema are the site the room is in, for searching sessions by cinema; TimeZone is the clock its time is
// shown on, e.g. "Australia/Perth".
type Showing struct {
	EventID  string    `json:"eventID"`
	StartsAt time.Time `json:"startsAt"`
	Format   string    `json:"format"`
	Room     string    `json:"room"`
	CinemaID string    `json:"cinemaID"`
	Cinema   string    `json:"cinema"`
	TimeZone string    `json:"timeZone"`
}

// Cinema is one site, e.g. "Melbourne Central", with its street address and WGS84 position, for sorting by distance,
// and its hours today on its own clock: Opens and Closes as "HH:MM", nil when it's closed today; Note says why, if a
// holiday changes them (e.g. "Christmas Day").
type Cinema struct {
	CinemaID string  `db:"cinema_id" json:"cinemaID"`
	Name     string  `db:"name" json:"name"`
	Address  string  `db:"address" json:"address"`
	City     string  `db:"city" json:"city"`
	State    string  `db:"state" json:"state"`
	Lat      float64 `db:"lat" json:"lat"`
	Lng      float64 `db:"lng" json:"lng"`
	TimeZone string  `db:"time_zone" json:"timeZone"`
	Opens    *string `db:"opens" json:"opens"`
	Closes   *string `db:"closes" json:"closes"`
	Note     string  `db:"note" json:"note"`
}

// TicketType is what a seat can be sold as, e.g. "Child", with what that takes off the seat's price. Note says who can
// have one, e.g. "under 15"; "" when anyone can. Under18 types aren't sold for 18+ films.
type TicketType struct {
	TicketTypeID  string `db:"ticket_type_id" json:"ticketTypeID"`
	Name          string `db:"name" json:"name"`
	Note          string `db:"note" json:"note"`
	DiscountCents int    `db:"discount_cents" json:"discountCents"`
	Under18       bool   `db:"under_18" json:"under18"`
}

// Seat is one seat in a showing's room. PriceCents is the format's price at its cinema plus the seat type's surcharge,
// before any ticket type's discount. Taken means it's already booked for that showing. Col is where it's drawn: the
// column, counting gaps such as aisles.
type Seat struct {
	SeatID     string `db:"seat_id" json:"seatID"`
	Row        string `db:"row_label" json:"row"`
	Number     int    `db:"seat_number" json:"number"`
	Col        int    `db:"col" json:"col"`
	Type       string `db:"seat_type" json:"type"`
	PriceCents int    `db:"price_cents" json:"priceCents"`
	Taken      bool   `db:"taken" json:"taken"`
}
