package booking

import (
	"booking-system/pkg/db"
	"booking-system/pkg/rdb"
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

// holdTTL is how long chosen seats stay held while the user checks out.
const holdTTL = 10 * time.Minute

// holdScript holds every seat in KEYS[2..] for user ARGV[1] for ARGV[2] ms, or none of them if another user holds one.
// KEYS[1] is the set of the user's held seat keys: a new hold releases the seats they held before, so one account holds
// at most one checkout's seats and can't make showings look sold out. Their own holds are refreshed. Returns 1 on a
// clash, else 0.
// ponytail: it touches the seat keys in the set without naming them in KEYS, which one Redis allows; Redis Cluster
// would need the user's keys in one hash slot.
var holdScript = redis.NewScript(`
for i = 2, #KEYS do
	local h = redis.call('GET', KEYS[i])
	if h and h ~= ARGV[1] then return 1 end
end
for _, k in ipairs(redis.call('SMEMBERS', KEYS[1])) do
	if redis.call('GET', k) == ARGV[1] then redis.call('DEL', k) end
end
redis.call('DEL', KEYS[1])
for i = 2, #KEYS do
	redis.call('SET', KEYS[i], ARGV[1], 'PX', ARGV[2])
	redis.call('SADD', KEYS[1], KEYS[i])
end
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return 0`)

// releaseScript deletes the holds in KEYS[2..] that user ARGV[1] owns, leaving other users' holds alone, and takes them
// out of the user's set, KEYS[1].
var releaseScript = redis.NewScript(`
for i = 2, #KEYS do
	if redis.call('GET', KEYS[i]) == ARGV[1] then redis.call('DEL', KEYS[i]) end
	redis.call('SREM', KEYS[1], KEYS[i])
end
return 0`)

// userHoldKeys returns the Redis key of the set of the user's held seat keys, followed by the seats' keys.
func userHoldKeys(userID, eventID string, seatIDs []string) []string {
	return append([]string{"holds:" + userID}, holdKeys(eventID, seatIDs)...)
}

// holdKeys returns the Redis key of each seat's hold for the showing, in seatIDs order.
func holdKeys(eventID string, seatIDs []string) []string {
	keys := make([]string, len(seatIDs))
	for i, s := range seatIDs {
		keys[i] = "hold:" + eventID + ":" + s
	}
	return keys
}

// hold holds the seats for userID, or returns errSeatsTaken if another user holds one. If Redis is down it logs and
// returns nil: booking carries on without holds and booking_seats' unique key stops double sales (see the README).
func hold(ctx context.Context, eventID, userID string, seatIDs []string) error {
	clash, err := holdScript.Run(ctx, rdb.Client, userHoldKeys(userID, eventID, seatIDs), userID, holdTTL.Milliseconds()).Int()
	if err != nil {
		log.Printf("seat hold skipped: %v", err)
		return nil
	}
	if clash == 1 {
		return errSeatsTaken
	}
	return nil
}

// release drops userID's holds on the seats. A Redis error is ignored, since the holds expire on their own.
func release(ctx context.Context, eventID, userID string, seatIDs []string) {
	releaseScript.Run(ctx, rdb.Client, userHoldKeys(userID, eventID, seatIDs), userID)
}

// Holders returns which user holds each seat for the showing ("" for none), in seatIDs order, or nil if Redis is down.
func Holders(ctx context.Context, eventID string, seatIDs []string) []string {
	if len(seatIDs) == 0 {
		return nil
	}
	vals, err := rdb.Client.MGet(ctx, holdKeys(eventID, seatIDs)...).Result()
	if err != nil {
		return nil
	}
	holders := make([]string, len(vals))
	for i, v := range vals {
		holders[i], _ = v.(string)
	}
	return holders
}

// ticketPrice is what a seat sells for: its format's price at the cinema (its own, cfp, or else the usual one) plus its
// seat type's surcharge, less its ticket type's discount, but never under Stripe's smallest charge, 50 cents. The
// frontend's ticketCents matches it. A const, so what's charged and what's booked can't differ.
const ticketPrice = `GREATEST(50, COALESCE(cfp.price_cents, f.base_price_cents) + sts.surcharge_cents - COALESCE(tt.discount_cents, 0))`

// dbFreeSeats counts the seats in seatIDs that are in the showing's room and not booked yet, with the room and what they
// cost together at the ticket types in typeIDs, which are in the same order (nil for full price). An 18+ rating is
// matched however staff wrote it ("R18+", "R 18+"), as the frontend's adultsOnly does. Returns pgx.ErrNoRows if there's
// no showing with that ID still to start.
func dbFreeSeats(ctx context.Context, q db.Querier, eventID string, seatIDs, typeIDs []string) (freeSeats, error) {
	rows, _ := q.Query(ctx, `
	SELECT e.room_id, sum(`+ticketPrice+`) AS total_cents,
	count(s.seat_id) FILTER (WHERE bs.seat_id IS NULL) AS free, count(tt.ticket_type_id) AS typed,
	count(*) FILTER (WHERE tt.under_18 AND m.rating ~ '18\s*\+') AS underage
	FROM events e
	JOIN movies m ON m.movie_id = e.movie_id
	JOIN event_formats f USING (format_id)
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	LEFT JOIN cinema_format_prices cfp ON cfp.cinema_id = c.cinema_id AND cfp.format_id = f.format_id
	CROSS JOIN unnest(@seat_ids::uuid[], @type_ids::uuid[]) AS t (seat_id, ticket_type_id)
	LEFT JOIN seats s ON s.room_id = e.room_id AND s.seat_id = t.seat_id
	LEFT JOIN seat_type_surcharges sts ON sts.seat_type = s.seat_type
	LEFT JOIN ticket_types tt ON tt.ticket_type_id = t.ticket_type_id
	LEFT JOIN booking_seats bs ON bs.event_id = e.event_id AND bs.seat_id = s.seat_id
	WHERE e.event_id = @event_id AND e.starts_at > now()
	GROUP BY e.room_id
	`, pgx.NamedArgs{"event_id": eventID, "seat_ids": seatIDs, "type_ids": typeIDs})
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[freeSeats])
}

// dbCreateBooking inserts a booking and its seats, each with its ticket type's name and its price now; typeIDs is in
// seatIDs' order, and paymentIntentID is "" for none. Returns the booking's ID, or the database error: a 23505 on
// booking_seats if a seat was sold meanwhile, or on bookings_payment_intent_id_key if the payment is already booked.
func dbCreateBooking(ctx context.Context, tx pgx.Tx, eventID, roomID, userID string, seatIDs, typeIDs []string, paymentIntentID string) (string, error) {
	var bookingID string
	err := tx.QueryRow(ctx, `
	INSERT INTO bookings (event_id, user_id, payment_intent_id) VALUES (@event_id, @user_id, NULLIF(@payment_intent_id, ''))
	RETURNING booking_id
	`, pgx.NamedArgs{"event_id": eventID, "user_id": userID, "payment_intent_id": paymentIntentID}).Scan(&bookingID)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `
	INSERT INTO booking_seats (booking_id, event_id, room_id, seat_id, ticket_type, price_cents)
	SELECT @booking_id, @event_id, @room_id, s.seat_id, tt.name, `+ticketPrice+`
	FROM events e
	JOIN event_formats f USING (format_id)
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	LEFT JOIN cinema_format_prices cfp ON cfp.cinema_id = c.cinema_id AND cfp.format_id = f.format_id
	CROSS JOIN unnest(@seat_ids::uuid[], @type_ids::uuid[]) AS t (seat_id, ticket_type_id)
	JOIN seats s ON s.seat_id = t.seat_id
	JOIN seat_type_surcharges sts USING (seat_type)
	-- Outer, so a type deleted since it was checked breaks ticket_type's NOT NULL rather than dropping the seat.
	LEFT JOIN ticket_types tt ON tt.ticket_type_id = t.ticket_type_id
	WHERE e.event_id = @event_id
	`, pgx.NamedArgs{"booking_id": bookingID, "event_id": eventID, "room_id": roomID, "seat_ids": seatIDs, "type_ids": typeIDs})
	return bookingID, err
}

// dbBookingByPayment finds the booking a Stripe payment made. Takes a context, querier and intent ID;
// returns the Booking, or pgx.ErrNoRows if the payment hasn't been booked.
func dbBookingByPayment(ctx context.Context, q db.Querier, paymentIntentID string) (Booking, error) {
	rows, _ := q.Query(ctx, `
	SELECT booking_id, upper(right(booking_id::text, 8)) AS ref FROM bookings WHERE payment_intent_id = @payment_intent_id
	`, pgx.NamedArgs{"payment_intent_id": paymentIntentID})
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Booking])
}

// dbDeleteBookingByPayment deletes the booking a payment made, if there is one, which frees its seats. Takes a context,
// querier and intent ID; returns the database error.
func dbDeleteBookingByPayment(ctx context.Context, q db.Querier, paymentIntentID string) error {
	_, err := q.Exec(ctx, `DELETE FROM bookings WHERE payment_intent_id = $1`, paymentIntentID)
	return err
}

// dbLockBooking locks one of the user's bookings for cancelling, until the transaction ends. Takes the transaction,
// booking ID, user ID, and the latest start time that can't be cancelled any more; returns the booking's payment and
// whether its showing starts after cutoff, or pgx.ErrNoRows if the user has no such booking.
func dbLockBooking(ctx context.Context, tx pgx.Tx, bookingID, userID string, cutoff time.Time) (lockedBooking, error) {
	rows, _ := tx.Query(ctx, `
	SELECT b.payment_intent_id, e.starts_at > @cutoff AS cancellable
	FROM bookings b JOIN events e ON e.event_id = b.event_id
	WHERE b.booking_id = @booking_id AND b.user_id = @user_id
	FOR UPDATE OF b
	`, pgx.NamedArgs{"booking_id": bookingID, "user_id": userID, "cutoff": cutoff})
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[lockedBooking])
}

// dbListUserBookings fetches the user's bookings, latest showing first, each with its film, cinema, screen, total paid
// and seats. Ref is worked out as in refOf. Takes a context, querier, user ID and a ref to fetch just that booking ("" for
// all); returns the bookings or the database error.
func dbListUserBookings(ctx context.Context, q db.Querier, userID, ref string) ([]UserBooking, error) {
	rows, _ := q.Query(ctx, `
	SELECT b.booking_id, upper(right(b.booking_id::text, 8)) AS ref, e.event_id, m.title,
	COALESCE(m.backdrop_path, '') AS backdrop_path, e.starts_at,
	c.name AS cinema, c.time_zone, r.name AS room, sum(bs.price_cents) AS total_cents,
	json_agg(json_build_object('row', s.row_label, 'number', s.seat_number) ORDER BY s.row_label, s.seat_number) AS seats,
	booking_tickets(b.booking_id) AS tickets
	FROM bookings b
	JOIN events e ON e.event_id = b.event_id
	JOIN movies m ON m.movie_id = e.movie_id
	JOIN rooms r ON r.room_id = e.room_id
	JOIN cinemas c ON c.cinema_id = r.cinema_id
	JOIN booking_seats bs ON bs.booking_id = b.booking_id
	JOIN seats s ON s.seat_id = bs.seat_id
	WHERE b.user_id = @user_id AND (@ref = '' OR upper(right(b.booking_id::text, 8)) = @ref)
	GROUP BY b.booking_id, e.event_id, m.movie_id, c.cinema_id, r.room_id
	ORDER BY e.starts_at DESC, b.booking_id DESC
	`, pgx.NamedArgs{"user_id": userID, "ref": ref})
	return pgx.CollectRows(rows, pgx.RowToStructByName[UserBooking])
}
