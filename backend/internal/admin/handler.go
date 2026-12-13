package admin

import (
	"booking-system/internal/booking"
	"booking-system/pkg/db"
	"booking-system/pkg/middleware"
	"booking-system/pkg/response"
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ListMovies returns every film with its upcoming showings. Takes the request; responds 200 with []Movie, or 500.
func ListMovies(w http.ResponseWriter, r *http.Request) {
	movies, err := dbListMovies(r.Context(), db.Pool)
	if err != nil {
		log.Printf("admin list movies: %v", err)
		response.Error(w, err)
		return
	}
	response.Ok(w, movies, nil)
}

// ListRooms returns every screen. Takes the request; responds 200 with []Room, or 500.
func ListRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := dbListRooms(r.Context(), db.Pool)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, rooms, nil)
}

// ListFormats returns every showing format with its price. Takes the request; responds 200 with []Format, or 500.
func ListFormats(w http.ResponseWriter, r *http.Request) {
	formats, err := dbListFormats(r.Context(), db.Pool)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, formats, nil)
}

// CreateFormat adds a showing format. Takes a formatRequest body; responds 201 with its ID, or 400, 409 name taken, 500.
func CreateFormat(w http.ResponseWriter, r *http.Request) {
	saveFormat(w, r, "")
}

// UpdateFormat renames or reprices a format; a built-in one can only be repriced. Its showings charge the new price from
// then on; bookings keep what they paid. Takes the format ID in the path and a formatRequest body; responds 200, or 400,
// 404, 409 name taken or a built-in one renamed, 500.
func UpdateFormat(w http.ResponseWriter, r *http.Request) {
	saveFormat(w, r, r.PathValue("id"))
}

// DeleteFormat deletes a format no showing uses, unless it's built in. Takes the format ID in the path; responds 200, or
// 404, 409 in use or built in, 500.
func DeleteFormat(w http.ResponseWriter, r *http.Request) {
	found, err := dbExecOne(r.Context(), db.Pool, `DELETE FROM event_formats WHERE format_id = $1`, r.PathValue("id"))
	switch {
	case code(err) == "P0001": // the keep_built_in_format trigger
		err = errBuiltInFormat
	case code(err) == "23503": // events still reference it
		err = errFormatInUse
	case code(err) == "22P02" || err == nil && !found:
		err = errNoFormat
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// CreateTicketType adds a ticket type. Takes a ticketTypeRequest body; responds 201 with its ID, or 400, 409 name taken, 500.
func CreateTicketType(w http.ResponseWriter, r *http.Request) {
	saveTicketType(w, r, "")
}

// UpdateTicketType renames or reprices a ticket type; bookings keep the name and price they were sold at. Takes its ID in
// the path and a ticketTypeRequest body; responds 200, or 400, 404, 409 name taken, 500.
func UpdateTicketType(w http.ResponseWriter, r *http.Request) {
	saveTicketType(w, r, r.PathValue("id"))
}

// DeleteTicketType stops selling a ticket type; bookings keep its name. Takes its ID in the path; responds 200, or 404,
// 409 it's the only one left, 500.
func DeleteTicketType(w http.ResponseWriter, r *http.Request) {
	deleted, err := dbDeleteTicketType(r.Context(), db.Pool, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		err = errNoTicketType
	} else if err == nil && !deleted {
		err = errLastTicket
	}
	done(w, err)
}

// ListSurcharges returns what each seat type adds to a seat's price. Takes the request; responds 200 with []Surcharge, or 500.
func ListSurcharges(w http.ResponseWriter, r *http.Request) {
	surcharges, err := dbListSurcharges(r.Context(), db.Pool)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, surcharges, nil)
}

// UpdateSurcharge sets what a seat type adds to a seat's price; bookings keep what they paid. Takes the seat type in the
// path and a surchargeRequest body; responds 200, or 400, 404 no such seat type, 500.
func UpdateSurcharge(w http.ResponseWriter, r *http.Request) {
	var req surchargeRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	found, err := dbSetSurcharge(r.Context(), db.Pool, r.PathValue("type"), req.SurchargeCents)
	if err == nil && !found {
		err = errNoSeatType
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// CreateMovie adds a film. Takes a movieRequest body; responds 201 with its ID, or 400, 409 TMDB ID in use, 500.
func CreateMovie(w http.ResponseWriter, r *http.Request) {
	saveMovie(w, r, "")
}

// UpdateMovie replaces a film's details. Takes the film ID in the path and a movieRequest body; responds 200, or 400,
// 404, 409 TMDB ID in use or a new runtime its upcoming showings no longer fit, 500.
func UpdateMovie(w http.ResponseWriter, r *http.Request) {
	saveMovie(w, r, r.PathValue("id"))
}

// DeleteMovie deletes a film with no showings. Takes the film ID in the path; responds 200, or 404, 409 has showings, 500.
func DeleteMovie(w http.ResponseWriter, r *http.Request) {
	found, err := dbExecOne(r.Context(), db.Pool, `DELETE FROM movies WHERE movie_id = $1`, r.PathValue("id"))
	if code(err) == "23503" { // events still reference it
		err = errHasShowings
	} else if code(err) == "22P02" || err == nil && !found {
		err = errNoMovie
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// CreateEvent adds a showing. Takes an eventRequest body; responds 201 with its ID, or 400 bad body, start in the past or
// unknown film, screen or format, 409 the screen is busy or can't show that format, or the cinema closed then, 500.
func CreateEvent(w http.ResponseWriter, r *http.Request) {
	saveEvent(w, r, "")
}

// UpdateEvent replaces a showing that has no bookings. Takes the event ID in the path and an eventRequest body;
// responds 200, or 400 as for CreateEvent, 404, 409 has bookings or as for CreateEvent, 500.
func UpdateEvent(w http.ResponseWriter, r *http.Request) {
	saveEvent(w, r, r.PathValue("id"))
}

// DeleteEvent cancels a showing: each of its bookings is refunded, its buyer emailed, and deleted, then the showing is.
// Takes the event ID in the path; responds 200, or 404, 502 a refund failed (the showing stays, with the bookings not
// yet refunded, and deleting it again finishes the job), 500.
func DeleteEvent(w http.ResponseWriter, r *http.Request) {
	// Not cut short if staff leave the page: a booking Stripe has refunded must still be deleted.
	ctx, eventID := context.WithoutCancel(r.Context()), r.PathValue("id")
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		// The lock holds off new bookings while the existing ones are refunded, each in its own transaction.
		booked, err := lockEvent(ctx, tx, eventID)
		if err != nil {
			return err
		}
		if booked {
			if err := booking.CancelShowing(ctx, eventID); err != nil {
				if _, ok := errors.AsType[*response.AppError](err); ok {
					return errRefundsFailed
				}
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM events WHERE event_id = $1`, eventID)
		return err
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// FindBookings looks up bookings by the ref a customer shows at the door, among showings that haven't finished. Refs are
// unique within a showing, so there's rarely more than one. Takes ?ref=; responds 200 with []DoorBooking, or 500.
func FindBookings(w http.ResponseWriter, r *http.Request) {
	bs, err := dbFindBookings(r.Context(), db.Pool, strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("ref"))))
	if err != nil {
		log.Printf("admin find bookings: %v", err)
		response.Error(w, err)
		return
	}
	response.Ok(w, bs, nil)
}

// CheckIn marks a booking checked in at the door. Takes the booking ID in the path; responds 200, or 404, 409 already
// checked in, 500.
func CheckIn(w http.ResponseWriter, r *http.Request) {
	now, err := dbCheckIn(r.Context(), db.Pool, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		err = errNoBooking
	} else if err == nil && !now {
		err = errCheckedIn
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// saveMovie inserts (movieID "") or replaces a film from the request body and responds as CreateMovie or UpdateMovie.
// A new runtime moves when the film's showings end, so it's refused if one would then clash (see fitsSchedule).
func saveMovie(w http.ResponseWriter, r *http.Request, movieID string) {
	var req movieRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	ctx := r.Context()
	var id string
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		if err := dbLockSchedule(ctx, tx); err != nil {
			return err
		}
		var changed bool
		var err error
		if id, changed, err = dbSaveMovie(ctx, tx, movieID, req); err != nil || !changed {
			return err
		}
		return filmFits(ctx, tx, id)
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "movies_tmdb_id_key" {
		err = errTMDBIDInUse
	} else if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		err = errNoMovie
	}
	respond(w, movieID, id, err)
}

// saveFormat inserts (formatID "") or replaces a format from the request body and responds as CreateFormat or UpdateFormat.
func saveFormat(w http.ResponseWriter, r *http.Request, formatID string) {
	var req formatRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	id, err := dbSaveFormat(r.Context(), db.Pool, formatID, req)
	switch {
	case code(err) == "P0001": // the keep_built_in_format trigger
		err = errBuiltInName
	case code(err) == "23505": // event_formats_name_key
		err = errFormatName
	case errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02":
		err = errNoFormat
	}
	respond(w, formatID, id, err)
}

// saveTicketType inserts (typeID "") or replaces a ticket type from the request body and responds as CreateTicketType or
// UpdateTicketType.
func saveTicketType(w http.ResponseWriter, r *http.Request, typeID string) {
	var req ticketTypeRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	id, err := dbSaveTicketType(r.Context(), db.Pool, typeID, req)
	if code(err) == "23505" { // ticket_types_name_key
		err = errTicketName
	} else if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		err = errNoTicketType
	}
	respond(w, typeID, id, err)
}

// saveEvent inserts (eventID "") or replaces a showing from the request body and responds as CreateEvent or UpdateEvent.
func saveEvent(w http.ResponseWriter, r *http.Request, eventID string) {
	var req eventRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if !req.StartsAt.After(time.Now()) {
		response.Error(w, errPast)
		return
	}
	ctx := r.Context()
	var id string
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		if err := dbLockSchedule(ctx, tx); err != nil {
			return err
		}
		if eventID != "" {
			booked, err := lockEvent(ctx, tx, eventID)
			if err != nil {
				return err
			}
			if booked {
				return errHasBookings
			}
		}
		var err error
		if id, err = dbSaveEvent(ctx, tx, eventID, req); err != nil {
			return err
		}
		// Checked on the saved row, so an unknown film or screen fails as such first.
		ok, err := dbScreenShowsFormat(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errWrongFormat
		}
		return fitsSchedule(ctx, tx, []string{id})
	})
	if code(err) == "23503" { // no such film, room or format
		err = errBadRef
	}
	respond(w, eventID, id, err)
}

// fitsSchedule checks that each of the saved showings fits: no other showing on its screen overlaps it, and it runs
// within its cinema's hours. Call it holding dbLockSchedule. Takes a context, transaction and the showings' IDs; returns
// errOverlap, errClosed, or the database error.
func fitsSchedule(ctx context.Context, tx pgx.Tx, eventIDs []string) error {
	overlaps, err := dbOverlaps(ctx, tx, eventIDs)
	if err != nil {
		return err
	}
	if overlaps {
		return errOverlap
	}
	open, err := dbWithinHours(ctx, tx, eventIDs)
	if err == nil && !open {
		err = errClosed
	}
	return err
}

// filmFits checks that each upcoming showing of a film still fits at the runtime saved for it. Call it holding
// dbLockSchedule. Takes a context, transaction and film ID; returns errRuntimeClash or the database error.
func filmFits(ctx context.Context, tx pgx.Tx, movieID string) error {
	ids, err := dbUpcomingShowings(ctx, tx, movieID)
	if err != nil {
		return err
	}
	err = fitsSchedule(ctx, tx, ids)
	if errors.Is(err, errOverlap) || errors.Is(err, errClosed) {
		return errRuntimeClash
	}
	return err
}

// SetRuntime sets a film's runtime unless that would make one of its upcoming showings overlap another or run past
// closing, for resource.FillFromTMDB. Takes a context, film ID and minutes; returns whether the film now has that
// runtime, or the database error.
func SetRuntime(ctx context.Context, movieID string, minutes int) (bool, error) {
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		if err := dbLockSchedule(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE movies SET runtime_minutes = $2 WHERE movie_id = $1 AND runtime_minutes <> $2`, movieID, minutes)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return filmFits(ctx, tx, movieID)
	})
	if errors.Is(err, errRuntimeClash) {
		return false, nil
	}
	return err == nil, err
}

// lockEvent locks a showing until the transaction ends, which also holds off new bookings for it. Returns whether it has
// bookings, errNoEvent, or the database error.
func lockEvent(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	booked, err := dbLockEvent(ctx, tx, eventID)
	if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		return false, errNoEvent
	}
	return booked, err
}

// respond sends err, or 201 with the new ID when nothing was being replaced (oldID ""), else 200.
func respond(w http.ResponseWriter, oldID, newID string, err error) {
	if err == nil && oldID == "" {
		response.Created(w, created{newID})
		return
	}
	done(w, err)
}

// done sends err, or 200.
func done(w http.ResponseWriter, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, nil, nil)
}

// code returns err's Postgres error code, or "" if it isn't a Postgres error.
func code(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

// ListCinemas returns every cinema with its weekly hours, exceptions from today on, and screens. Takes the request;
// responds 200 with []Cinema, or 500.
func ListCinemas(w http.ResponseWriter, r *http.Request) {
	cinemas, err := dbListCinemas(r.Context(), db.Pool)
	if err != nil {
		log.Printf("admin list cinemas: %v", err)
		response.Error(w, err)
		return
	}
	response.Ok(w, cinemas, nil)
}

// CreateCinema adds a cinema, which is closed until it has hours. Takes a cinemaRequest body; responds 201 with its ID,
// or 400 bad body or unknown time zone, 409 name taken, 500.
func CreateCinema(w http.ResponseWriter, r *http.Request) {
	saveCinema(w, r, "")
}

// UpdateCinema replaces a cinema's details. Takes the cinema ID in the path and a cinemaRequest body; responds 200, or
// 400 as for CreateCinema, 404, 409 name taken, 500.
func UpdateCinema(w http.ResponseWriter, r *http.Request) {
	saveCinema(w, r, r.PathValue("id"))
}

// saveCinema inserts (cinemaID "") or replaces a cinema from the request body and responds as CreateCinema or UpdateCinema.
func saveCinema(w http.ResponseWriter, r *http.Request, cinemaID string) {
	var req cinemaRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	id, err := dbSaveCinema(r.Context(), db.Pool, cinemaID, req)
	switch {
	case code(err) == "23505": // cinemas_name_key
		err = errCinemaName
	case code(err) == "22023": // the time zone CHECK: time zone not recognized
		err = errTimeZone
	case errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02":
		err = errNoCinema
	}
	respond(w, cinemaID, id, err)
}

// DeleteCinema deletes a cinema with no screens, and its hours. Takes the cinema ID in the path; responds 200, or 404,
// 409 has screens, 500.
func DeleteCinema(w http.ResponseWriter, r *http.Request) {
	found, err := dbExecOne(r.Context(), db.Pool, `DELETE FROM cinemas WHERE cinema_id = $1`, r.PathValue("id"))
	if code(err) == "23503" { // rooms still reference it
		err = errHasScreens
	} else if code(err) == "22P02" || err == nil && !found {
		err = errNoCinema
	}
	done(w, err)
}

// SetHours replaces a cinema's weekly opening hours; a weekday left out is closed. Showings already scheduled stay.
// Takes the cinema ID in the path and an hoursRequest body; responds 200, or 400 bad body, a weekday twice or opening
// and closing at once, 404, 500.
func SetHours(w http.ResponseWriter, r *http.Request) {
	var req hoursRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	ctx, cinemaID := r.Context(), r.PathValue("id")
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error { return dbSetHours(ctx, tx, cinemaID, req.Hours) })
	switch {
	case errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02":
		err = errNoCinema
	case code(err) == "23505":
		err = errDayTwice
	case code(err) == "23514":
		err = errSameTime
	}
	done(w, err)
}

// SetException sets a cinema's hours on one date in place of its weekly ones, e.g. closed on Christmas Day. Takes the
// cinema ID and the date (YYYY-MM-DD, on the cinema's clock) in the path and an exceptionRequest body; responds 200, or
// 400 bad body or date, or opening and closing at once, 404, 500.
func SetException(w http.ResponseWriter, r *http.Request) {
	var req exceptionRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	day, err := time.Parse(time.DateOnly, r.PathValue("day"))
	if err != nil {
		err = errBadDay
	} else if (req.Opens == nil) != (req.Closes == nil) {
		err = errHalfHours
	} else {
		err = dbSetException(r.Context(), db.Pool, r.PathValue("id"), day, req)
	}
	switch code(err) {
	case "23503", "22P02":
		err = errNoCinema
	case "23514":
		err = errSameTime
	}
	done(w, err)
}

// DeleteException drops a date's special hours, so the weekly ones apply again. Takes the cinema ID and date in the
// path; responds 200, or 404, 500.
func DeleteException(w http.ResponseWriter, r *http.Request) {
	var found bool
	var err error
	if day, bad := time.Parse(time.DateOnly, r.PathValue("day")); bad == nil {
		found, err = dbExecOne(r.Context(), db.Pool, `DELETE FROM cinema_hour_exceptions WHERE cinema_id = $1 AND day = $2`,
			r.PathValue("id"), day.Format(time.DateOnly))
	}
	if err == nil && !found || code(err) == "22P02" {
		err = errNoException
	}
	done(w, err)
}

// SetPrice sets what a cinema charges for a format in place of its usual price; bookings keep what they paid. Takes the
// cinema and format IDs in the path and a priceRequest body; responds 200, or 400, 404, 500.
func SetPrice(w http.ResponseWriter, r *http.Request) {
	var req priceRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	_, err := db.Pool.Exec(r.Context(), `
	INSERT INTO cinema_format_prices (cinema_id, format_id, price_cents) VALUES ($1, $2, $3)
	ON CONFLICT (cinema_id, format_id) DO UPDATE SET price_cents = EXCLUDED.price_cents
	`, r.PathValue("id"), r.PathValue("format"), req.PriceCents)
	if code(err) == "23503" || code(err) == "22P02" {
		err = errNoPriceFor
	}
	done(w, err)
}

// DeletePrice puts a cinema back on a format's usual price. Takes the cinema and format IDs in the path; responds 200,
// or 404, 500.
func DeletePrice(w http.ResponseWriter, r *http.Request) {
	found, err := dbExecOne(r.Context(), db.Pool, `DELETE FROM cinema_format_prices WHERE cinema_id = $1 AND format_id = $2`,
		r.PathValue("id"), r.PathValue("format"))
	if code(err) == "22P02" || err == nil && !found {
		err = errUsualPrice
	}
	done(w, err)
}

// CreateRoom adds a screen to a cinema as a grid of standard seats, rows A, B, ... of seats 1, 2, ...; SetSeats shapes
// it. Takes a roomRequest body; responds 201 with its ID, or 400 bad body or unknown cinema, 409 name taken there, 500.
func CreateRoom(w http.ResponseWriter, r *http.Request) {
	var req roomRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	id, err := dbCreateRoom(r.Context(), db.Pool, req)
	switch code(err) {
	case "23505":
		err = errRoomName
	case "23503":
		err = errBadCinema
	}
	respond(w, "", id, err)
}

// RenameRoom renames a screen. Takes the room ID in the path and a nameRequest body; responds 200, or 400, 404,
// 409 name taken at its cinema, 500.
func RenameRoom(w http.ResponseWriter, r *http.Request) {
	var req nameRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	found, err := dbExecOne(r.Context(), db.Pool, `UPDATE rooms SET name = $2 WHERE room_id = $1`, r.PathValue("id"), req.Name)
	if code(err) == "23505" {
		err = errRoomName
	} else if code(err) == "22P02" || err == nil && !found {
		err = errNoRoom
	}
	done(w, err)
}

// DeleteRoom deletes a screen that has never had a showing, with its seats. Takes the room ID in the path; responds
// 200, or 404, 409 it has had showings, 500.
func DeleteRoom(w http.ResponseWriter, r *http.Request) {
	found, err := dbExecOne(r.Context(), db.Pool, `DELETE FROM rooms WHERE room_id = $1`, r.PathValue("id"))
	if code(err) == "23503" { // showings, past or upcoming, reference it
		err = errRoomUsed
	} else if code(err) == "22P02" || err == nil && !found {
		err = errNoRoom
	}
	done(w, err)
}

// ListSeats returns a screen's seat layout, saying which seats have been sold and so can't be removed. Takes the room
// ID in the path; responds 200 with []RoomSeat, or 404, 500.
func ListSeats(w http.ResponseWriter, r *http.Request) {
	seats, err := dbListRoomSeats(r.Context(), db.Pool, r.PathValue("id"))
	if code(err) == "22P02" || err == nil && len(seats) == 0 { // a screen always has a seat
		err = errNoRoom
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, seats, nil)
}

// SetSeats makes a screen's seats match a layout, numbered from the left of each row past any aisles. Types price future
// bookings only, and a row can't lose a sold seat. Takes the room ID in the path and a seatsRequest body; responds 200,
// or 400 bad body or a seat twice, 404, 409 a sold seat removed, 500.
func SetSeats(w http.ResponseWriter, r *http.Request) {
	var req seatsRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	type place struct {
		row string
		col int
	}
	seen := map[place]bool{}
	for _, s := range req.Seats {
		p := place{s.Row, s.Col}
		if seen[p] {
			response.Error(w, errSeatTwice)
			return
		}
		seen[p] = true
	}
	ctx, roomID := r.Context(), r.PathValue("id")
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error { return dbSetSeats(ctx, tx, roomID, req.Seats) })
	if errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02" {
		err = errNoRoom
	} else if code(err) == "23503" { // booking_seats still references it
		err = errSeatSold
	}
	done(w, err)
}

// SetRoomFormats sets every format a screen can show. Takes the room ID in the path and a roomFormatsRequest body;
// responds 200, or 400 bad body or unknown format, 404, 409 an upcoming showing there is in a format left out, 500.
func SetRoomFormats(w http.ResponseWriter, r *http.Request) {
	var req roomFormatsRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	ctx, roomID := r.Context(), r.PathValue("id")
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		if err := dbLockSchedule(ctx, tx); err != nil {
			return err
		}
		needed, err := dbSetRoomFormats(ctx, tx, roomID, req.FormatIDs)
		if err == nil && needed {
			err = errFormatNeeded
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || code(err) == "22P02":
		err = errNoRoom
	case code(err) == "23503":
		err = errBadFormat
	}
	done(w, err)
}

// ListStaff returns every staff member. Takes the request; responds 200 with []StaffMember, or 500.
func ListStaff(w http.ResponseWriter, r *http.Request) {
	staff, err := dbListStaff(r.Context(), db.Pool)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Ok(w, staff, nil)
}

// AddStaff makes the account with a staffRequest body's email staff. They get the role at their next sign in or token
// refresh, within 15 minutes. Takes the request; responds 200, or 400, 404 no such account, 500.
func AddStaff(w http.ResponseWriter, r *http.Request) {
	var req staffRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	found, err := dbExecOne(r.Context(), db.Pool, `UPDATE users SET user_role = 'admin' WHERE lower(email) = lower($1)`, req.Email)
	if err == nil && !found {
		err = errNoAccount
	}
	done(w, err)
}

// RemoveStaff makes a staff member an ordinary user, within 15 minutes as for AddStaff. Staff can't remove themselves,
// so there's always someone left to manage the site. Takes the user ID in the path; responds 200, or 404 not staff,
// 409 themselves, 500.
func RemoveStaff(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if userID == middleware.User(r).UserID {
		response.Error(w, errRemoveSelf)
		return
	}
	found, err := dbExecOne(r.Context(), db.Pool, `UPDATE users SET user_role = 'user' WHERE user_id = $1 AND user_role = 'admin'`, userID)
	if code(err) == "22P02" || err == nil && !found {
		err = errNotStaff
	}
	done(w, err)
}
