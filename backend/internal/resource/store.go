package resource

import (
	"booking-system/pkg/db"
	"context"

	"github.com/jackc/pgx/v5"
)

// movieQuery selects movies with their upcoming showings, soonest first; callers add the WHERE, GROUP BY and ORDER BY.
const movieQuery = `
	SELECT m.movie_id, m.title, m.genre, m.runtime_minutes, m.rating, m.synopsis, m.featured,
	COALESCE(m.poster_path, '') AS poster_path, COALESCE(m.backdrop_path, '') AS backdrop_path,
	COALESCE(m.trailer_key, '') AS trailer_key,
	json_agg(json_build_object(
		'eventID', e.event_id, 'startsAt', e.starts_at, 'format', f.name, 'room', r.name,
		'cinemaID', c.cinema_id, 'cinema', c.name, 'timeZone', c.time_zone
	) ORDER BY e.starts_at) AS showings
	FROM movies m
	JOIN events e USING (movie_id)
	JOIN event_formats f USING (format_id)
	JOIN rooms r USING (room_id)
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	`

// dbListMovies fetches every movie that's now showing (it has a showing in the next 3 days), with its showings for the
// next 8 days: the frontend books a week ahead, and the extra day covers a cinema whose clock is behind the viewer's.
// Takes a context; returns the movies (featured first, then by title) or the database error.
func dbListMovies(ctx context.Context) ([]Movie, error) {
	rows, _ := db.Pool.Query(ctx, movieQuery+`
	WHERE e.starts_at > now() AND e.starts_at < now() + interval '8 days'
	GROUP BY m.movie_id
	HAVING min(e.starts_at) < now() + interval '3 days'
	ORDER BY m.featured DESC, m.title
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Movie])
}

// dbComingSoon fetches the movies with showings, none of them in the next 3 days, so the first one is the opening.
// Takes a context; returns the movies (soonest opening first) with all their showings, or the database error.
func dbComingSoon(ctx context.Context) ([]Movie, error) {
	rows, _ := db.Pool.Query(ctx, movieQuery+`
	WHERE e.starts_at > now()
	GROUP BY m.movie_id
	HAVING min(e.starts_at) >= now() + interval '3 days'
	ORDER BY min(e.starts_at), m.title
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Movie])
}

// dbListCinemas fetches every cinema with its hours today, on its own clock. Takes a context; returns them by name, or
// the database error.
func dbListCinemas(ctx context.Context) ([]Cinema, error) {
	rows, _ := db.Pool.Query(ctx, `
	SELECT c.cinema_id, c.name, c.address, c.city, c.state, c.lat, c.lng, c.time_zone,
	to_char(h.opens, 'HH24:MI') AS opens, to_char(h.closes, 'HH24:MI') AS closes, COALESCE(h.note, '') AS note
	FROM cinemas c
	LEFT JOIN LATERAL cinema_hours_on(c.cinema_id, (now() AT TIME ZONE c.time_zone)::date) AS h ON true
	ORDER BY c.name
	`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Cinema])
}

// dbListSeats fetches every seat in a showing's room with its price, marking the ones already booked for that showing.
// Takes a context and event ID; returns the seats by row then number, or none if the showing doesn't exist.
func dbListSeats(ctx context.Context, eventID string) ([]Seat, error) {
	rows, _ := db.Pool.Query(ctx, `
	SELECT s.seat_id, s.row_label, s.seat_number, s.col, s.seat_type,
	COALESCE(cfp.price_cents, f.base_price_cents) + sts.surcharge_cents AS price_cents, bs.seat_id IS NOT NULL AS taken
	FROM events e
	JOIN event_formats f USING (format_id)
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	LEFT JOIN cinema_format_prices cfp ON cfp.cinema_id = c.cinema_id AND cfp.format_id = f.format_id
	JOIN seats s ON s.room_id = e.room_id
	JOIN seat_type_surcharges sts USING (seat_type)
	LEFT JOIN booking_seats bs ON bs.event_id = e.event_id AND bs.seat_id = s.seat_id
	WHERE e.event_id = @event_id
	ORDER BY s.row_label, s.seat_number
	`, pgx.NamedArgs{"event_id": eventID})
	return pgx.CollectRows(rows, pgx.RowToStructByName[Seat])
}

// dbListTicketTypes fetches every ticket type, smallest discount first, so full price leads. Takes a context; returns
// them or the database error.
func dbListTicketTypes(ctx context.Context) ([]TicketType, error) {
	rows, _ := db.Pool.Query(ctx, `SELECT ticket_type_id, name, note, discount_cents, under_18 FROM ticket_types ORDER BY discount_cents, name`)
	return pgx.CollectRows(rows, pgx.RowToStructByName[TicketType])
}

// dbUnfetchedMovies finds movies with a TMDB ID whose details haven't been fetched yet. Takes a context;
// returns their TMDB IDs keyed by movie ID, or the database error.
func dbUnfetchedMovies(ctx context.Context) (map[string]int, error) {
	rows, _ := db.Pool.Query(ctx, `SELECT movie_id, tmdb_id FROM movies WHERE tmdb_id IS NOT NULL AND trailer_key IS NULL`)
	ids := map[string]int{}
	var movieID string
	var tmdbID int
	_, err := pgx.ForEachRow(rows, []any{&movieID, &tmdbID}, func() error {
		ids[movieID] = tmdbID
		return nil
	})
	return ids, err
}

// dbSetTMDB saves a movie's TMDB details, keeping the seeded synopsis where TMDB has none. The runtime is set apart, by
// admin.SetRuntime, since it can make showings clash. Takes a context, the movie ID and the details; returns the
// database error.
func dbSetTMDB(ctx context.Context, movieID string, m tmdbMovie) error {
	_, err := db.Pool.Exec(ctx, `
	UPDATE movies SET
		synopsis = COALESCE(NULLIF(@overview::text, ''), synopsis),
		poster_path = @poster,
		backdrop_path = @backdrop,
		trailer_key = @trailer
	WHERE movie_id = @movie_id
	`, pgx.NamedArgs{
		"overview": m.Overview, "poster": m.PosterPath,
		"backdrop": m.BackdropPath, "trailer": m.TrailerKey, "movie_id": movieID,
	})
	return err
}
