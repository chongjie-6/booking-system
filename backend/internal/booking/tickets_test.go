package booking

import (
	"booking-system/pkg/db"
	"booking-system/pkg/rdb"
	"booking-system/pkg/stripe"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestTicketTypes checks each seat is charged and booked at its own ticket type, that a booking keeps the types and
// prices it was made at, that 18+ films sell no tickets for under-18s, and that a payment is refunded when its type has
// gone or got dearer since. Needs DATABASE_URL.
func TestTicketTypes(t *testing.T) {
	ctx := context.Background()
	t.Setenv("REDIS_ADDRESS", "127.0.0.1:1") // holds are skipped
	rdb.Connect(ctx)
	v := newVenue(t)
	event := v.event(3 * time.Hour)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test")
	fake := &fakeStripe{intents: map[string]stripe.PaymentIntent{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	stripe.API = srv.URL

	paid := func(id string, amount int, seats, types []string) {
		fake.intents[id] = stripe.PaymentIntent{ID: id, Amount: amount, Status: "succeeded", Metadata: map[string]string{
			"event_id": event, "user_id": v.alice, "seat_ids": strings.Join(seats, ","), "ticket_type_ids": strings.Join(types, ","),
		}}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	// A seat's type goes by its place in the list, so A2 is the child's whichever order the seats are in.
	paid("pi_family", 2500, []string{v.seats[1], v.seats[0]}, []string{v.child, v.full})
	b, err := confirm(ctx, "pi_family", event, v.alice)
	if err != nil {
		t.Fatalf("book a full and a child ticket = %v", err)
	}
	var full, child int
	db.Pool.QueryRow(ctx, `SELECT (SELECT price_cents FROM booking_seats WHERE booking_id = $1 AND seat_id = $2 AND ticket_type = 'Full test'),
		(SELECT price_cents FROM booking_seats WHERE booking_id = $1 AND seat_id = $3 AND ticket_type = 'Child test')`,
		b.BookingID, v.seats[0], v.seats[1]).Scan(&full, &child)
	if full != 1500 || child != 1000 {
		t.Fatalf("A1 full at %d and A2 child at %d, want 1500 and 1000", full, child)
	}

	// Nobody under 18 may see an 18+ film, however staff write its rating, so it sells no tickets meant for them.
	rate := func(rating string) {
		exec(`UPDATE movies SET rating = $1 WHERE movie_id = (SELECT movie_id FROM events WHERE event_id = $2)`, rating, event)
	}
	for _, rating := range []string{"R18+", "R 18+", "X18+"} {
		rate(rating)
		if _, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.child}); !errors.Is(err, errAdultsOnly) {
			t.Fatalf("a child's ticket for an %s film = %v, want errAdultsOnly", rating, err)
		}
		if _, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.full}); err != nil {
			t.Fatalf("a full ticket for an %s film = %v", rating, err)
		}
	}
	// Paid for before the film was rated 18+, so it can't be booked.
	paid("pi_r18", 1000, v.seats[2:], []string{v.child})
	if _, err := confirm(ctx, "pi_r18", event, v.alice); err == nil || !strings.Contains(err.Error(), "refunded") {
		t.Fatalf("book a child's ticket for an R 18+ film = %v, want a refund", err)
	}
	// Under-15s can see an MA 15+ film with a parent, so it still sells them tickets.
	rate("MA15+")
	if _, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.child}); err != nil {
		t.Fatalf("a child's ticket for an MA15+ film = %v", err)
	}
	rate("M")

	// The cinema's own price for the format replaces its usual one.
	exec(`INSERT INTO cinema_format_prices (cinema_id, format_id, price_cents)
		SELECT r.cinema_id, e.format_id, 2000 FROM events e JOIN rooms r USING (room_id) WHERE e.event_id = $1`, event)
	if f, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.full}); err != nil || f.TotalCents != 2000 {
		t.Fatalf("a full ticket at the cinema's own price = %+v, %v; want 2000", f, err)
	}
	exec(`DELETE FROM cinema_format_prices WHERE format_id = (SELECT format_id FROM events WHERE event_id = $1)`, event)

	// Renaming, repricing or deleting a type leaves bookings as they were sold.
	exec(`UPDATE ticket_types SET name = 'Renamed test', discount_cents = 900 WHERE ticket_type_id = $1`, v.child)
	got, err := dbListUserBookings(ctx, db.Pool, v.alice, b.Ref)
	if err != nil || len(got) != 1 || got[0].Tickets != "1 Full test, 1 Child test" || got[0].TotalCents != 2500 {
		t.Fatalf("booking after its type changed = %+v, %v; want 1 Full test, 1 Child test for 2500", got, err)
	}

	paid("pi_old_price", 1000, v.seats[2:], []string{v.child})
	if _, err := confirm(ctx, "pi_old_price", event, v.alice); err == nil || !strings.Contains(err.Error(), "price") {
		t.Fatalf("book at the type's old price = %v, want a price-changed refund", err)
	}

	// A discount bigger than the seat's price still charges Stripe's 50-cent minimum.
	exec(`UPDATE ticket_types SET discount_cents = 99900 WHERE ticket_type_id = $1`, v.child)
	if f, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.child}); err != nil || f.TotalCents != 50 {
		t.Fatalf("a huge discount = %+v, %v; want 50 cents", f, err)
	}

	exec(`DELETE FROM ticket_types WHERE ticket_type_id = $1`, v.child)
	if _, err := checkSeats(ctx, db.Pool, event, v.seats[2:], []string{v.child}); !errors.Is(err, errNoTicketType) {
		t.Fatalf("a deleted type = %v, want errNoTicketType", err)
	}
	paid("pi_gone", 1000, v.seats[2:], []string{v.child})
	if _, err := confirm(ctx, "pi_gone", event, v.alice); err == nil || !strings.Contains(err.Error(), "refunded") {
		t.Fatalf("book with a deleted type = %v, want a refund", err)
	}
	if got := strings.Join(fake.refunded, ","); got != "pi_r18,pi_old_price,pi_gone" {
		t.Fatalf("refunded %s, want pi_r18, pi_old_price and pi_gone", got)
	}
}

// TestPayRequestValidation checks a payment names a ticket type for every seat, and no seat twice.
func TestPayRequestValidation(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "sk_test")
	const a, b = "0199d1c0-0000-7000-8000-00000000000a", "0199d1c0-0000-7000-8000-00000000000b"
	for name, body := range map[string]string{
		"no tickets":      `{"tickets":[]}`,
		"no ticket type":  `{"tickets":[{"seatID":"` + a + `"}]}`,
		"same seat twice": `{"tickets":[{"seatID":"` + a + `","ticketTypeID":"` + b + `"},{"seatID":"` + a + `","ticketTypeID":"` + a + `"}]}`,
	} {
		w := httptest.NewRecorder()
		Pay(w, httptest.NewRequest(http.MethodPost, "/events/e/payment", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, w.Code)
		}
	}
}
