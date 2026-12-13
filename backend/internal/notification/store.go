package notification

import (
	"booking-system/pkg/db"
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// dbInsertResetToken saves a password reset token's hash. Takes a context, the hash, user ID and expiry; returns the database error, if any.
func dbInsertResetToken(ctx context.Context, tokenHash string, userID string, expiresAt time.Time) error {
	_, err := db.Pool.Exec(ctx, `
	INSERT INTO password_reset_tokens (token_hash, user_id, expires_at)
	VALUES (@token_hash, @user_id, @expires_at)
	`, pgx.NamedArgs{"token_hash": tokenHash, "user_id": userID, "expires_at": expiresAt})
	return err
}

// dbInsertVerificationToken saves an email verification token's hash with the address it's sent to. Takes a context, the
// hash, user ID, email and expiry; returns the database error, if any.
func dbInsertVerificationToken(ctx context.Context, tokenHash, userID, email string, expiresAt time.Time) error {
	_, err := db.Pool.Exec(ctx, `
	INSERT INTO email_verification_tokens (token_hash, user_id, email, expires_at)
	VALUES (@token_hash, @user_id, @email, @expires_at)
	`, pgx.NamedArgs{"token_hash": tokenHash, "user_id": userID, "email": email, "expires_at": expiresAt})
	return err
}

// ticket is what a booking's emails show. When is on the cinema's clock, e.g. "Tue 18 Nov, 7:00 pm".
type ticket struct {
	Title      string
	When       string
	Where      string // e.g. "Melbourne Central · Screen 3"
	Format     string // e.g. "IMAX"
	Seats      string // e.g. "C4, C5"
	Tickets    string // by type, e.g. "1 Adult, 1 Child"
	TotalCents int
}

// dbGetTicket fetches a booking's film, time, cinema and screen, format, seats, tickets and total. Takes a context,
// querier and booking ID; returns the ticket or the database error.
func dbGetTicket(ctx context.Context, q db.Querier, bookingID string) (ticket, error) {
	rows, _ := q.Query(ctx, `
	SELECT m.title,
	to_char(e.starts_at AT TIME ZONE c.time_zone, 'Dy FMDD Mon, FMHH12:MI am'),
	c.name || ' · ' || r.name,
	f.name,
	string_agg(s.row_label || s.seat_number, ', ' ORDER BY s.row_label, s.seat_number),
	booking_tickets(b.booking_id),
	sum(bs.price_cents)
	FROM bookings b
	JOIN events e ON e.event_id = b.event_id
	JOIN movies m ON m.movie_id = e.movie_id
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	JOIN event_formats f ON f.format_id = e.format_id
	JOIN booking_seats bs ON bs.booking_id = b.booking_id
	JOIN seats s ON s.seat_id = bs.seat_id
	WHERE b.booking_id = @booking_id
	GROUP BY b.booking_id, m.title, e.starts_at, c.cinema_id, r.name, f.name
	`, pgx.NamedArgs{"booking_id": bookingID})
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ticket])
}
