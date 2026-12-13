package admin

import (
	"booking-system/pkg/db"
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// dbListMovies fetches every film, by title, with its upcoming showings soonest first and how many seats each has sold.
// Takes a context and querier; returns the films or the database error.
func dbListMovies(ctx context.Context, q db.Querier) ([]Movie, error) {
	rows, _ := q.Query(ctx, `
	SELECT m.movie_id, m.title, m.genre, m.runtime_minutes, m.rating, m.synopsis, m.tmdb_id, m.featured,
	COALESCE(json_agg(json_build_object(
		'eventID', e.event_id, 'startsAt', e.starts_at, 'formatID', e.format_id, 'format', f.name,
		'roomID', e.room_id, 'room', c.name || ' · ' || r.name, 'timeZone', c.time_zone,
		'booked', (SELECT count(*) FROM booking_seats bs WHERE bs.event_id = e.event_id)
	) ORDER BY e.starts_at) FILTER (WHERE e.event_id IS NOT NULL), '[]') AS showings
	FROM movies m
	LEFT JOIN events e ON e.movie_id = m.movie_id AND e.starts_at > now()
	LEFT JOIN event_formats f ON f.format_id = e.format_id
	LEFT JOIN rooms r ON r.room_id = e.room_id
	LEFT JOIN cinemas c ON c.cinema_id = r.cinema_id
	GROUP BY m.movie_id
	ORDER BY m.title
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Movie])
}

// dbListRooms fetches every screen, named with its cinema, by cinema then name, with the cinema's time zone. Takes a
// context and querier; returns the rooms or the database error.
func dbListRooms(ctx context.Context, q db.Querier) ([]Room, error) {
	rows, _ := q.Query(ctx, `
	SELECT r.room_id, c.name || ' · ' || r.name AS name, r.capacity, c.time_zone
	FROM rooms r JOIN cinemas c USING (cinema_id) ORDER BY c.name, r.name
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Room])
}

// dbListFormats fetches every showing format, cheapest first. Takes a context and querier; returns the formats or the
// database error.
func dbListFormats(ctx context.Context, q db.Querier) ([]Format, error) {
	rows, _ := q.Query(ctx, `SELECT format_id, name, base_price_cents, built_in FROM event_formats ORDER BY base_price_cents, name`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Format])
}

// dbSaveFormat inserts a format (formatID "") or replaces one. Takes a context, querier, format ID and request; returns
// the format's ID, pgx.ErrNoRows if there's no such format, or the database error (23505 if the name is taken, P0001
// for renaming a built-in one).
func dbSaveFormat(ctx context.Context, q db.Querier, formatID string, f formatRequest) (string, error) {
	sql := `INSERT INTO event_formats (name, base_price_cents) VALUES (@name, @price) RETURNING format_id`
	if formatID != "" {
		sql = `UPDATE event_formats SET name = @name, base_price_cents = @price WHERE format_id = @format_id RETURNING format_id`
	}
	rows, _ := q.Query(ctx, sql, pgx.NamedArgs{"format_id": formatID, "name": f.Name, "price": f.BasePriceCents})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
}

// dbSaveTicketType inserts a ticket type (typeID "") or replaces one. Takes a context, querier, its ID and request;
// returns its ID, pgx.ErrNoRows if there's no such type, or the database error (23505 if the name is taken).
func dbSaveTicketType(ctx context.Context, q db.Querier, typeID string, t ticketTypeRequest) (string, error) {
	sql := `INSERT INTO ticket_types (name, note, discount_cents, under_18) VALUES (@name, @note, @discount, @under_18)
	RETURNING ticket_type_id`
	if typeID != "" {
		sql = `UPDATE ticket_types SET name = @name, note = @note, discount_cents = @discount, under_18 = @under_18
		WHERE ticket_type_id = @id RETURNING ticket_type_id`
	}
	args := pgx.NamedArgs{"id": typeID, "name": t.Name, "note": t.Note, "discount": t.DiscountCents, "under_18": t.Under18}
	rows, _ := q.Query(ctx, sql, args)
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
}

// dbDeleteTicketType deletes a ticket type unless it's the only one. Takes a context, querier and its ID; returns
// whether it was deleted, pgx.ErrNoRows if there's no such type, or the database error.
func dbDeleteTicketType(ctx context.Context, q db.Querier, typeID string) (bool, error) {
	rows, _ := q.Query(ctx, `
	WITH gone AS (
		DELETE FROM ticket_types WHERE ticket_type_id = @id AND EXISTS (SELECT 1 FROM ticket_types WHERE ticket_type_id <> @id)
		RETURNING 1
	)
	SELECT EXISTS (SELECT 1 FROM gone) FROM ticket_types WHERE ticket_type_id = @id
	`, pgx.NamedArgs{"id": typeID})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
}

// dbExecOne runs a statement that changes or deletes one row. Takes a context, querier, the statement and its arguments;
// returns whether it touched a row, or the database error (e.g. 23503 for a delete other rows still refer to).
func dbExecOne(ctx context.Context, q db.Querier, sql string, args ...any) (bool, error) {
	tag, err := q.Exec(ctx, sql, args...)
	return tag.RowsAffected() == 1, err
}

// dbListSurcharges fetches what each seat type adds to a seat's price, in seat_type order. Takes a context and querier;
// returns the surcharges or the database error.
func dbListSurcharges(ctx context.Context, q db.Querier) ([]Surcharge, error) {
	rows, _ := q.Query(ctx, `SELECT seat_type, surcharge_cents FROM seat_type_surcharges ORDER BY seat_type`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Surcharge])
}

// dbSetSurcharge sets what a seat type adds to a seat's price. Takes a context, querier, seat type and cents; returns
// whether the seat type exists, or the database error.
func dbSetSurcharge(ctx context.Context, q db.Querier, seatType string, cents int) (bool, error) {
	// Compared as text, so an unknown type is "not found" rather than an invalid enum value.
	tag, err := q.Exec(ctx, `UPDATE seat_type_surcharges SET surcharge_cents = $2 WHERE seat_type::text = $1`, seatType, cents)
	return tag.RowsAffected() == 1, err
}

// dbSaveMovie inserts a film (movieID "") or replaces one. A changed TMDB ID clears the fetched details, so
// resource.FillFromTMDB fetches them again. Takes a transaction, film ID and request; returns the film's ID and whether
// its runtime changed (always true for a new film), pgx.ErrNoRows if there's no such film, or the database error (23505
// on movies_tmdb_id_key if the TMDB ID is taken).
func dbSaveMovie(ctx context.Context, tx pgx.Tx, movieID string, m movieRequest) (string, bool, error) {
	sql := `
	INSERT INTO movies (title, genre, runtime_minutes, rating, synopsis, tmdb_id, featured)
	VALUES (@title, @genre, @runtime, @rating, @synopsis, @tmdb_id, @featured)
	RETURNING movie_id, true`
	if movieID != "" {
		sql = `
		UPDATE movies SET title = @title, genre = @genre, runtime_minutes = @runtime, rating = @rating,
		synopsis = @synopsis, featured = @featured, tmdb_id = @tmdb_id,
		poster_path = CASE WHEN tmdb_id IS DISTINCT FROM @tmdb_id THEN NULL ELSE poster_path END,
		backdrop_path = CASE WHEN tmdb_id IS DISTINCT FROM @tmdb_id THEN NULL ELSE backdrop_path END,
		trailer_key = CASE WHEN tmdb_id IS DISTINCT FROM @tmdb_id THEN NULL ELSE trailer_key END
		WHERE movie_id = @movie_id
		RETURNING movie_id, old.runtime_minutes <> new.runtime_minutes`
	}
	var id string
	var runtimeChanged bool
	err := tx.QueryRow(ctx, sql, pgx.NamedArgs{
		"movie_id": movieID, "title": m.Title, "genre": m.Genre, "runtime": m.RuntimeMinutes, "rating": m.Rating,
		"synopsis": m.Synopsis, "tmdb_id": m.TMDBID, "featured": m.Featured,
	}).Scan(&id, &runtimeChanged)
	return id, runtimeChanged, err
}

// dbLockSchedule takes the lock that every change to when showings run holds until its transaction ends: adding or
// moving a showing, and changing a film's runtime. Each checks for clashes and then writes, so two at once could each
// pass their check and clash with the other; one at a time, each check sees the other's write.
// ponytail: one lock for every screen, fine at the pace staff edit; lock per room if scheduling gets busy.
func dbLockSchedule(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('schedule'))`)
	return err
}

// dbUpcomingShowings lists the IDs of a film's showings that haven't started. Takes a context, querier and film ID;
// returns the IDs or the database error.
func dbUpcomingShowings(ctx context.Context, q db.Querier, movieID string) ([]string, error) {
	rows, _ := q.Query(ctx, `SELECT event_id FROM events WHERE movie_id = $1 AND starts_at > now()`, movieID)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// dbLockEvent locks a showing until the transaction ends, which also holds off new bookings for it (their foreign keys
// wait on the lock). Takes the transaction and event ID; returns whether it has bookings, pgx.ErrNoRows if there's no
// such showing, or the database error.
func dbLockEvent(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM events WHERE event_id = $1 FOR UPDATE`, eventID); err != nil {
		return false, err
	}
	// A separate statement, so it sees bookings that committed while it waited for the lock.
	var exists, booked bool
	err := tx.QueryRow(ctx, `
	SELECT EXISTS (SELECT 1 FROM events WHERE event_id = $1), EXISTS (SELECT 1 FROM bookings WHERE event_id = $1)
	`, eventID).Scan(&exists, &booked)
	if err == nil && !exists {
		err = pgx.ErrNoRows
	}
	return booked, err
}

// dbOverlaps reports whether any of the saved showings overlaps another showing on its screen, at each film's runtime.
// Takes a context, querier and the showings' IDs; returns whether one does, or the database error.
func dbOverlaps(ctx context.Context, q db.Querier, eventIDs []string) (bool, error) {
	rows, _ := q.Query(ctx, `
	SELECT EXISTS (
		SELECT 1
		FROM events e JOIN movies m ON m.movie_id = e.movie_id
		JOIN events o ON o.room_id = e.room_id AND o.event_id <> e.event_id
		JOIN movies om ON om.movie_id = o.movie_id
		WHERE e.event_id = ANY(@event_ids::uuid[])
		AND o.starts_at < e.starts_at + make_interval(mins => m.runtime_minutes)
		AND e.starts_at < o.starts_at + make_interval(mins => om.runtime_minutes)
	)
	`, pgx.NamedArgs{"event_ids": eventIDs})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
}

// dbWithinHours reports whether every one of the saved showings runs entirely within its cinema's opening hours, on the
// cinema's clock: inside the hours of the day it starts, or of the day before when those run past midnight. Takes a
// context, querier and the showings' IDs; returns whether they all fit, or the database error.
func dbWithinHours(ctx context.Context, q db.Querier, eventIDs []string) (bool, error) {
	rows, _ := q.Query(ctx, `
	SELECT NOT EXISTS (
		SELECT 1
		FROM events e
		JOIN movies m USING (movie_id)
		JOIN rooms r ON r.room_id = e.room_id
		JOIN cinemas c ON c.cinema_id = r.cinema_id
		CROSS JOIN LATERAL (SELECT e.starts_at AT TIME ZONE c.time_zone AS starts) s
		WHERE e.event_id = ANY(@event_ids::uuid[]) AND NOT EXISTS (
			SELECT 1
			FROM unnest(ARRAY[s.starts::date - 1, s.starts::date]) AS d (day)
			CROSS JOIN LATERAL cinema_hours_on(c.cinema_id, d.day) AS h
			WHERE h.opens IS NOT NULL
			AND s.starts >= d.day + h.opens
			AND s.starts + make_interval(mins => m.runtime_minutes)
				<= d.day + h.closes + CASE WHEN h.closes <= h.opens THEN interval '1 day' ELSE interval '0' END
		)
	)
	`, pgx.NamedArgs{"event_ids": eventIDs})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
}

// dbFindBookings fetches the bookings with a ref whose showings haven't finished, soonest first, as staff see them at the
// door. Takes a context, querier and the upper-case ref; returns the bookings or the database error.
func dbFindBookings(ctx context.Context, q db.Querier, ref string) ([]DoorBooking, error) {
	rows, _ := q.Query(ctx, `
	SELECT b.booking_id, upper(right(b.booking_id::text, 8)) AS ref, u.first_name || ' ' || u.last_name AS name, m.title,
	e.starts_at, c.time_zone, c.name || ' · ' || r.name AS room,
	array_agg(s.row_label || s.seat_number ORDER BY s.row_label, s.seat_number) AS seats,
	booking_tickets(b.booking_id) AS tickets, b.checked_in_at
	FROM bookings b
	JOIN users u ON u.user_id = b.user_id
	JOIN events e ON e.event_id = b.event_id
	JOIN movies m ON m.movie_id = e.movie_id
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	JOIN booking_seats bs ON bs.booking_id = b.booking_id
	JOIN seats s ON s.seat_id = bs.seat_id
	WHERE upper(right(b.booking_id::text, 8)) = @ref AND e.starts_at + make_interval(mins => m.runtime_minutes) > now()
	GROUP BY b.booking_id, u.user_id, e.event_id, m.movie_id, c.cinema_id, r.room_id
	ORDER BY e.starts_at
	`, pgx.NamedArgs{"ref": ref})
	return pgx.CollectRows(rows, pgx.RowToStructByName[DoorBooking])
}

// dbCheckIn marks a booking checked in, once. Takes a context, querier and booking ID; returns whether it was checked in
// now (false: it already was), pgx.ErrNoRows if there's no such booking, or the database error.
func dbCheckIn(ctx context.Context, q db.Querier, bookingID string) (bool, error) {
	rows, _ := q.Query(ctx, `
	WITH done AS (
		UPDATE bookings SET checked_in_at = now() WHERE booking_id = @booking_id AND checked_in_at IS NULL RETURNING 1
	)
	SELECT EXISTS (SELECT 1 FROM done) FROM bookings WHERE booking_id = @booking_id
	`, pgx.NamedArgs{"booking_id": bookingID})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
}

// dbSaveEvent inserts a showing (eventID "") or replaces one. Takes a context, querier, event ID and request; returns the
// showing's ID, or the database error (23503 if the film, room or format doesn't exist).
func dbSaveEvent(ctx context.Context, q db.Querier, eventID string, e eventRequest) (string, error) {
	sql := `
	INSERT INTO events (movie_id, room_id, starts_at, format_id) VALUES (@movie_id, @room_id, @starts_at, @format_id)
	RETURNING event_id`
	if eventID != "" {
		sql = `
		UPDATE events SET movie_id = @movie_id, room_id = @room_id, starts_at = @starts_at, format_id = @format_id
		WHERE event_id = @event_id
		RETURNING event_id`
	}
	rows, _ := q.Query(ctx, sql, pgx.NamedArgs{
		"event_id": eventID, "movie_id": e.MovieID, "room_id": e.RoomID, "starts_at": e.StartsAt, "format_id": e.FormatID,
	})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
}

// dbScreenShowsFormat reports whether a saved showing's screen can show its format. Takes a context, querier and event
// ID; returns whether it can, or the database error.
func dbScreenShowsFormat(ctx context.Context, q db.Querier, eventID string) (bool, error) {
	rows, _ := q.Query(ctx, `
	SELECT EXISTS (SELECT 1 FROM events JOIN room_formats USING (room_id, format_id) WHERE event_id = $1)
	`, eventID)
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
}

// dbListCinemas fetches every cinema, by name, with its weekly hours, its exceptions from today on (on its clock), its
// screens by name, and its own format prices. Takes a context and querier; returns the cinemas or the database error.
func dbListCinemas(ctx context.Context, q db.Querier) ([]Cinema, error) {
	rows, _ := q.Query(ctx, `
	SELECT c.cinema_id, c.name, c.address, c.city, c.state, c.country, c.postal_code, c.lat, c.lng,
	c.time_zone,
	COALESCE((
		SELECT json_agg(json_build_object(
			'weekday', h.weekday, 'opens', to_char(h.opens, 'HH24:MI'), 'closes', to_char(h.closes, 'HH24:MI')
		) ORDER BY h.weekday)
		FROM cinema_hours h WHERE h.cinema_id = c.cinema_id
	), '[]') AS hours,
	COALESCE((
		SELECT json_agg(json_build_object(
			'day', x.day, 'opens', to_char(x.opens, 'HH24:MI'), 'closes', to_char(x.closes, 'HH24:MI'), 'note', x.note
		) ORDER BY x.day)
		FROM cinema_hour_exceptions x WHERE x.cinema_id = c.cinema_id AND x.day >= (now() AT TIME ZONE c.time_zone)::date
	), '[]') AS exceptions,
	COALESCE((
		SELECT json_agg(json_build_object('roomID', r.room_id, 'name', r.name, 'capacity', r.capacity,
			'formatIDs', ARRAY(SELECT format_id FROM room_formats rf WHERE rf.room_id = r.room_id)
		) ORDER BY r.name)
		FROM rooms r WHERE r.cinema_id = c.cinema_id
	), '[]') AS rooms,
	COALESCE((
		SELECT json_agg(json_build_object('formatID', p.format_id, 'priceCents', p.price_cents))
		FROM cinema_format_prices p WHERE p.cinema_id = c.cinema_id
	), '[]') AS prices
	FROM cinemas c
	ORDER BY c.name
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Cinema])
}

// dbSaveCinema inserts a cinema (cinemaID "") or replaces one. Takes a context, querier, cinema ID and request; returns
// the cinema's ID, pgx.ErrNoRows if there's no such cinema, or the database error (23505 if the name is taken, 22023 for
// an unknown time zone).
func dbSaveCinema(ctx context.Context, q db.Querier, cinemaID string, c cinemaRequest) (string, error) {
	sql := `
	INSERT INTO cinemas (name, address, city, state, country, postal_code, lat, lng, time_zone)
	VALUES (@name, @address, @city, @state, @country, @postal_code, @lat, @lng, @time_zone)
	RETURNING cinema_id`
	if cinemaID != "" {
		sql = `
		UPDATE cinemas SET name = @name, address = @address, city = @city, state = @state,
		country = @country, postal_code = @postal_code, lat = @lat, lng = @lng, time_zone = @time_zone
		WHERE cinema_id = @cinema_id
		RETURNING cinema_id`
	}
	rows, _ := q.Query(ctx, sql, pgx.NamedArgs{
		"cinema_id": cinemaID, "name": c.Name, "address": c.Address, "city": c.City,
		"state": c.State, "country": c.Country, "postal_code": c.PostalCode, "lat": c.Lat, "lng": c.Lng, "time_zone": c.TimeZone,
	})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
}

// dbSetHours replaces a cinema's weekly hours. Takes the transaction, cinema ID and hours; returns pgx.ErrNoRows if
// there's no such cinema, or the database error (23505 for a weekday twice, 23514 for opening and closing at once).
func dbSetHours(ctx context.Context, tx pgx.Tx, cinemaID string, hours []DayHours) error {
	if err := tx.QueryRow(ctx, `SELECT cinema_id FROM cinemas WHERE cinema_id = $1 FOR UPDATE`, cinemaID).Scan(&cinemaID); err != nil {
		return err
	}
	weekdays, opens, closes := make([]int, len(hours)), make([]string, len(hours)), make([]string, len(hours))
	for i, h := range hours {
		weekdays[i], opens[i], closes[i] = h.Weekday, h.Opens, h.Closes
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cinema_hours WHERE cinema_id = $1`, cinemaID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
	INSERT INTO cinema_hours (cinema_id, weekday, opens, closes)
	SELECT @cinema_id, d, o, c FROM unnest(@weekdays::smallint[], @opens::time[], @closes::time[]) AS h (d, o, c)
	`, pgx.NamedArgs{"cinema_id": cinemaID, "weekdays": weekdays, "opens": opens, "closes": closes})
	return err
}

// dbSetException sets a cinema's hours on one date (nil opens and closes: closed). Takes a context, querier, cinema ID,
// date and request; returns the database error (23503 if there's no such cinema, 23514 for opening and closing at once).
func dbSetException(ctx context.Context, q db.Querier, cinemaID string, day time.Time, x exceptionRequest) error {
	_, err := q.Exec(ctx, `
	INSERT INTO cinema_hour_exceptions (cinema_id, day, opens, closes, note) VALUES (@cinema_id, @day, @opens, @closes, @note)
	ON CONFLICT (cinema_id, day) DO UPDATE SET opens = EXCLUDED.opens, closes = EXCLUDED.closes, note = EXCLUDED.note
	`, pgx.NamedArgs{"cinema_id": cinemaID, "day": day.Format(time.DateOnly), "opens": x.Opens, "closes": x.Closes, "note": x.Note})
	return err
}

// dbCreateRoom adds a screen with a grid of standard seats, rows A, B, ... of seats 1, 2, .... Takes a context, querier
// and request; returns the screen's ID, or the database error (23503 if there's no such cinema, 23505 if the name is taken there).
func dbCreateRoom(ctx context.Context, q db.Querier, r roomRequest) (string, error) {
	rows, _ := q.Query(ctx, `
	WITH r AS (
		INSERT INTO rooms (cinema_id, name, capacity) VALUES (@cinema_id, @name, @rows::int * @per_row::int) RETURNING room_id
	), s AS (
		INSERT INTO seats (room_id, row_label, seat_number, col)
		SELECT r.room_id, chr(64 + i), n, n FROM r, generate_series(1, @rows) AS i, generate_series(1, @per_row) AS n
	)
	SELECT room_id FROM r
	`, pgx.NamedArgs{"cinema_id": r.CinemaID, "name": r.Name, "rows": r.Rows, "per_row": r.SeatsPerRow})
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
}

// dbListRoomSeats fetches a screen's seats by row then number, each saying whether a booking has ever had it. Takes a
// context, querier and room ID; returns the seats (none if there's no such screen) or the database error.
func dbListRoomSeats(ctx context.Context, q db.Querier, roomID string) ([]RoomSeat, error) {
	rows, _ := q.Query(ctx, `
	SELECT s.row_label, s.seat_number, s.col, s.seat_type,
	EXISTS (SELECT 1 FROM booking_seats bs WHERE bs.seat_id = s.seat_id AND bs.room_id = s.room_id) AS sold
	FROM seats s
	WHERE s.room_id = $1
	ORDER BY s.row_label, s.seat_number
	`, roomID)
	return pgx.CollectRows(rows, pgx.RowToStructByName[RoomSeat])
}

// dbSetSeats makes a screen's seats match a layout, numbering each row from 1 at the left, skipping gaps. A seat is its
// row and number, so an aisle can move it along and it keeps its bookings. Takes the transaction, room ID and seats;
// returns pgx.ErrNoRows if there's no such screen, or the database error (23503 if a removed seat has been sold).
func dbSetSeats(ctx context.Context, tx pgx.Tx, roomID string, seats []seatRequest) error {
	if err := tx.QueryRow(ctx, `SELECT room_id FROM rooms WHERE room_id = $1 FOR UPDATE`, roomID).Scan(&roomID); err != nil {
		return err
	}
	slices.SortFunc(seats, func(a, b seatRequest) int { return cmp.Or(strings.Compare(a.Row, b.Row), a.Col-b.Col) })
	labels, numbers, cols, types := make([]string, len(seats)), make([]int, len(seats)), make([]int, len(seats)), make([]string, len(seats))
	for i, s := range seats {
		labels[i], numbers[i], cols[i], types[i] = s.Row, 1, s.Col, s.Type
		if i > 0 && s.Row == seats[i-1].Row {
			numbers[i] = numbers[i-1] + 1
		}
	}
	args := pgx.NamedArgs{"room_id": roomID, "rows": labels, "numbers": numbers, "cols": cols, "types": types}
	if _, err := tx.Exec(ctx, `
	DELETE FROM seats s
	WHERE s.room_id = @room_id AND (s.row_label, s.seat_number) NOT IN (SELECT * FROM unnest(@rows::text[], @numbers::int[]))
	`, args); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
	INSERT INTO seats (room_id, row_label, seat_number, col, seat_type)
	SELECT @room_id, r, n, c, t::seat_type FROM unnest(@rows::text[], @numbers::int[], @cols::int[], @types::text[]) AS x (r, n, c, t)
	ON CONFLICT (room_id, row_label, seat_number) DO UPDATE SET col = EXCLUDED.col, seat_type = EXCLUDED.seat_type
	`, args); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE rooms SET capacity = (SELECT count(*) FROM seats WHERE room_id = @room_id) WHERE room_id = @room_id`, args)
	return err
}

// dbSetRoomFormats makes a screen's formats exactly formatIDs (not nil), unless an upcoming showing there is in one left
// out. Call it holding dbLockSchedule. Takes the transaction, room ID and format IDs; returns whether a showing stopped
// it, pgx.ErrNoRows if there's no such screen, or the database error (23503 for an unknown format).
func dbSetRoomFormats(ctx context.Context, tx pgx.Tx, roomID string, formatIDs []string) (bool, error) {
	args := pgx.NamedArgs{"room_id": roomID, "format_ids": formatIDs}
	var needed bool
	err := tx.QueryRow(ctx, `
	SELECT EXISTS (
		SELECT 1 FROM events e WHERE e.room_id = r.room_id AND e.starts_at > now() AND e.format_id <> ALL(@format_ids::uuid[])
	)
	FROM rooms r WHERE r.room_id = @room_id
	`, args).Scan(&needed)
	if err != nil || needed {
		return needed, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM room_formats WHERE room_id = @room_id AND format_id <> ALL(@format_ids::uuid[])`, args); err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `
	INSERT INTO room_formats (room_id, format_id) SELECT @room_id, unnest(@format_ids::uuid[]) ON CONFLICT DO NOTHING
	`, args)
	return false, err
}

// dbListStaff fetches every account with the admin role, by name. Takes a context and querier; returns them or the
// database error.
func dbListStaff(ctx context.Context, q db.Querier) ([]StaffMember, error) {
	rows, _ := q.Query(ctx, `
	SELECT user_id, first_name || ' ' || last_name AS name, email FROM users WHERE user_role = 'admin'
	ORDER BY first_name, last_name
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[StaffMember])
}
