package booking

import (
	"booking-system/pkg/db"
	"context"
	"os"
	"testing"
	"time"
)

// venue is two users and a three-seat screen to book: seats A1 to A3 at $15 each, at showings of an M film made by event.
// full and child are ticket types, "Full test" at that price and "Child test" at $5 off, for under-18s.
type venue struct {
	alice, bob  string
	full, child string
	seats       []string
	event       func(startsIn time.Duration) string
}

// newVenue commits a venue, since the code under test opens its own transactions, and deletes it after the test. Skips
// the test unless DATABASE_URL is set.
func newVenue(t *testing.T) venue {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	alice := one(`INSERT INTO users (first_name, last_name, email) VALUES ('A', 'A', 'alice@pay.test') RETURNING user_id`)
	bob := one(`INSERT INTO users (first_name, last_name, email) VALUES ('B', 'B', 'bob@pay.test') RETURNING user_id`)
	movie := one(`INSERT INTO movies (title, genre, runtime_minutes, rating) VALUES ('Pay test', 'Drama', 90, 'M') RETURNING movie_id`)
	room := one(`WITH c AS (INSERT INTO cinemas (name, address, city, state, country, postal_code, lat, lng, time_zone)
		VALUES ('Pay test', '1 Test St', 'Melbourne', 'VIC', 'AU', '3000', -37.81, 144.96, 'Australia/Melbourne') RETURNING cinema_id)
		INSERT INTO rooms (cinema_id, name, capacity) SELECT cinema_id, 'Pay test screen', 3 FROM c RETURNING room_id`)
	format := one(`INSERT INTO event_formats (name, base_price_cents) VALUES ('Pay test', 1500) RETURNING format_id`)
	full := one(`INSERT INTO ticket_types (name, note, discount_cents) VALUES ('Full test', '', 0) RETURNING ticket_type_id`)
	child := one(`INSERT INTO ticket_types (name, note, discount_cents, under_18) VALUES ('Child test', 'Under 15', 500, true) RETURNING ticket_type_id`)
	t.Cleanup(func() {
		db.Pool.Exec(ctx, `DELETE FROM ticket_types WHERE ticket_type_id = ANY($1::uuid[])`, []string{full, child})
		db.Pool.Exec(ctx, `DELETE FROM outbox WHERE key = ANY($1::text[])`, []string{alice, bob})
		db.Pool.Exec(ctx, `DELETE FROM users WHERE user_id = ANY($1::uuid[])`, []string{alice, bob}) // and their bookings
		db.Pool.Exec(ctx, `DELETE FROM events WHERE room_id = $1`, room)
		db.Pool.Exec(ctx, `DELETE FROM rooms WHERE room_id = $1`, room)
		db.Pool.Exec(ctx, `DELETE FROM cinemas WHERE name = 'Pay test'`)
		db.Pool.Exec(ctx, `DELETE FROM movies WHERE movie_id = $1`, movie)
		db.Pool.Exec(ctx, `DELETE FROM event_formats WHERE format_id = $1`, format)
	})
	var seats []string
	for _, n := range []int{1, 2, 3} {
		seats = append(seats, one(`INSERT INTO seats (room_id, row_label, seat_number, col) VALUES ($1, 'A', $2, $2) RETURNING seat_id`, room, n))
	}
	return venue{alice, bob, full, child, seats, func(startsIn time.Duration) string {
		return one(`INSERT INTO events (starts_at, room_id, movie_id, format_id) VALUES ($1, $2, $3, $4) RETURNING event_id`,
			time.Now().Add(startsIn), room, movie, format)
	}}
}
