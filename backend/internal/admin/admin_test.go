package admin

import (
	"booking-system/pkg/auth"
	"booking-system/pkg/db"
	"booking-system/pkg/middleware"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestShowings checks films and showings can be added and changed, that a screen can't be double-booked, that showings
// must be in the future and within the cinema's hours, that a showing with bookings (or a film with showings) can't be
// changed, that cancelling a booked showing deletes its bookings and emails their buyers, and checking in at the door.
// Needs DATABASE_URL. Handlers commit, so the rows are deleted after.
func TestShowings(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()

	call := func(h http.HandlerFunc, method, id string, body any) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/", strings.NewReader(string(b)))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r)
		var res struct{ Data created }
		json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res.Data.ID
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}

	// The cinema keeps UTC, so the times below are its local times too. Open 8:00 to 23:59 daily.
	cinema := one(`INSERT INTO cinemas (name, address, city, state, country, postal_code, lat, lng, time_zone)
		VALUES ('Admin test', '1 Test St', 'Melbourne', 'VIC', 'AU', '3000', -37.81, 144.96, 'UTC') RETURNING cinema_id`)
	room := one(`INSERT INTO rooms (cinema_id, name, capacity) VALUES ($1, 'Admin test screen', 1) RETURNING room_id`, cinema)
	format := one(`INSERT INTO event_formats (name, base_price_cents) VALUES ('Admin test', 1500) RETURNING format_id`)
	user := one(`INSERT INTO users (first_name, last_name, email) VALUES ('A', 'A', 'a@admin.test') RETURNING user_id`)
	status, movie := call(CreateMovie, http.MethodPost, "", movieRequest{Title: "Admin test", Genre: "Drama", RuntimeMinutes: 90, Rating: "M"})
	if status != http.StatusCreated {
		t.Fatalf("create movie = %d", status)
	}
	t.Cleanup(func() {
		db.Pool.Exec(ctx, `DELETE FROM outbox WHERE key = $1`, user)
		db.Pool.Exec(ctx, `DELETE FROM users WHERE user_id = $1`, user)
		db.Pool.Exec(ctx, `DELETE FROM events WHERE room_id = $1`, room)
		db.Pool.Exec(ctx, `DELETE FROM rooms WHERE room_id = $1`, room)
		db.Pool.Exec(ctx, `DELETE FROM cinemas WHERE cinema_id = $1`, cinema) // and its hours
		db.Pool.Exec(ctx, `DELETE FROM movies WHERE movie_id = $1`, movie)
		db.Pool.Exec(ctx, `DELETE FROM event_formats WHERE format_id = $1`, format)
	})
	tomorrow := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	if _, err := db.Pool.Exec(ctx, `INSERT INTO cinema_hours (cinema_id, weekday, opens, closes)
		SELECT $1, d, '08:00', '23:59' FROM generate_series(0, 6) AS d`, cinema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO cinema_hour_exceptions (cinema_id, day, note) VALUES ($1, $2, 'Closed for a test')`,
		cinema, tomorrow.Add(24*time.Hour).Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}

	at := tomorrow.Add(12 * time.Hour)
	showing := func(start time.Time) eventRequest {
		return eventRequest{MovieID: movie, RoomID: room, StartsAt: start, FormatID: format}
	}
	if status, _ := call(CreateEvent, http.MethodPost, "", showing(at)); status != http.StatusConflict {
		t.Fatalf("showing in a format the screen hasn't got = %d, want 409", status)
	}
	if status, _ := call(SetRoomFormats, http.MethodPut, room, roomFormatsRequest{[]string{format}}); status != http.StatusOK {
		t.Fatalf("give the screen its format = %d, want 200", status)
	}
	status, first := call(CreateEvent, http.MethodPost, "", showing(at))
	if status != http.StatusCreated {
		t.Fatalf("create showing = %d", status)
	}
	if status, _ := call(CreateEvent, http.MethodPost, "", showing(at.Add(89*time.Minute))); status != http.StatusConflict {
		t.Fatalf("showing during another = %d, want 409", status)
	}
	if status, _ := call(CreateEvent, http.MethodPost, "", showing(at.Add(-89*time.Minute))); status != http.StatusConflict {
		t.Fatalf("showing running into another = %d, want 409", status)
	}
	status, second := call(CreateEvent, http.MethodPost, "", showing(at.Add(90*time.Minute)))
	if status != http.StatusCreated {
		t.Fatalf("showing straight after another = %d, want 201", status)
	}
	if status, _ := call(CreateEvent, http.MethodPost, "", showing(time.Now().Add(-time.Hour))); status != http.StatusBadRequest {
		t.Fatalf("showing in the past = %d, want 400", status)
	}
	for name, start := range map[string]time.Time{
		"before opening":     tomorrow.Add(7 * time.Hour),
		"past closing":       tomorrow.Add(23 * time.Hour),
		"on a day it's shut": at.Add(24 * time.Hour),
	} {
		if status, _ := call(CreateEvent, http.MethodPost, "", showing(start)); status != http.StatusConflict {
			t.Fatalf("showing %s = %d, want 409", name, status)
		}
	}
	bad := showing(at.Add(48 * time.Hour))
	bad.RoomID = movie // a UUID, but not a room's
	if status, _ := call(CreateEvent, http.MethodPost, "", bad); status != http.StatusBadRequest {
		t.Fatalf("showing in an unknown room = %d, want 400", status)
	}
	if status, _ := call(UpdateEvent, http.MethodPut, first, showing(at.Add(-2*time.Hour))); status != http.StatusOK {
		t.Fatalf("move showing earlier = %d, want 200", status)
	}
	if status, _ := call(UpdateEvent, http.MethodPut, first, showing(at.Add(time.Hour))); status != http.StatusConflict {
		t.Fatalf("move showing onto another = %d, want 409", status)
	}

	// The showings run 10:00 and 13:30. 220 minutes would run the first into the second, so neither staff nor the TMDB
	// filler can set it; 100 minutes fits.
	film := movieRequest{Title: "Admin test", Genre: "Drama", RuntimeMinutes: 220, Rating: "M"}
	if status, _ := call(UpdateMovie, http.MethodPut, movie, film); status != http.StatusConflict {
		t.Fatalf("lengthen film into its next showing = %d, want 409", status)
	}
	if set, err := SetRuntime(ctx, movie, 220); set || err != nil {
		t.Fatalf("SetRuntime into the next showing = %v, %v; want false", set, err)
	}
	if set, err := SetRuntime(ctx, movie, 100); !set || err != nil {
		t.Fatalf("SetRuntime that fits = %v, %v; want true", set, err)
	}
	film.RuntimeMinutes = 90
	if status, _ := call(UpdateMovie, http.MethodPut, movie, film); status != http.StatusOK {
		t.Fatalf("shorten film = %d, want 200", status)
	}

	seat := one(`INSERT INTO seats (room_id, row_label, seat_number, col) VALUES ($1, 'A', 1, 1) RETURNING seat_id`, room)
	booking := one(`INSERT INTO bookings (event_id, user_id) VALUES ($1, $2) RETURNING booking_id`, first, user)
	if _, err := db.Pool.Exec(ctx, `INSERT INTO booking_seats (booking_id, event_id, room_id, seat_id, ticket_type, price_cents)
		VALUES ($1, $2, $3, $4, 'Child', 1500)`, booking, first, room, seat); err != nil {
		t.Fatal(err)
	}
	if status, _ := call(UpdateEvent, http.MethodPut, first, showing(at.Add(-3*time.Hour))); status != http.StatusConflict {
		t.Fatalf("change booked showing = %d, want 409", status)
	}
	if status, _ := call(DeleteMovie, http.MethodDelete, movie, nil); status != http.StatusConflict {
		t.Fatalf("delete film with showings = %d, want 409", status)
	}
	if status, _ := call(DeleteFormat, http.MethodDelete, format, nil); status != http.StatusConflict {
		t.Fatalf("delete format with showings = %d, want 409", status)
	}
	if status, _ := call(DeleteEvent, http.MethodDelete, second, nil); status != http.StatusOK {
		t.Fatalf("delete unbooked showing = %d, want 200", status)
	}
	if status, _ := call(DeleteEvent, http.MethodDelete, second, nil); status != http.StatusNotFound {
		t.Fatalf("delete it again = %d, want 404", status)
	}

	movies, err := dbListMovies(ctx, db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range movies {
		if m.MovieID == movie && (len(m.Showings) != 1 || m.Showings[0].EventID != first ||
			m.Showings[0].Room != "Admin test · Admin test screen" || m.Showings[0].TimeZone != "UTC") {
			t.Fatalf("listed showings = %+v, want just the booked one", m.Showings)
		}
	}

	// At the door: found by its ref in any case, checked in once.
	ref := strings.ToLower(booking[len(booking)-8:])
	found, err := dbFindBookings(ctx, db.Pool, strings.ToUpper(ref))
	if err != nil || len(found) != 1 || found[0].BookingID != booking || found[0].Name != "A A" ||
		found[0].Seats[0] != "A1" || found[0].Tickets != "1 Child" || found[0].CheckedInAt != nil {
		t.Fatalf("find by ref = %+v, %v; want the booking, not checked in", found, err)
	}
	if status, _ := call(CheckIn, http.MethodPost, booking, nil); status != http.StatusOK {
		t.Fatalf("check in = %d, want 200", status)
	}
	if status, _ := call(CheckIn, http.MethodPost, booking, nil); status != http.StatusConflict {
		t.Fatalf("check in again = %d, want 409", status)
	}
	if status, _ := call(CheckIn, http.MethodPost, movie, nil); status != http.StatusNotFound {
		t.Fatalf("check in unknown booking = %d, want 404", status)
	}

	// Cancelling the booked showing deletes its booking (unpaid, so there's no refund) and queues the email.
	if status, _ := call(DeleteEvent, http.MethodDelete, first, nil); status != http.StatusOK {
		t.Fatalf("cancel booked showing = %d, want 200", status)
	}
	var bookings, emails int
	db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM bookings WHERE booking_id = $1),
		(SELECT count(*) FROM outbox WHERE key = $2 AND payload->>'type' = 'showingCancelled')`, booking, user).Scan(&bookings, &emails)
	if bookings != 0 || emails != 1 {
		t.Fatalf("after cancelling: %d bookings, %d emails queued; want 0 and 1", bookings, emails)
	}
}

// TestFormatsAndSurcharges checks formats can be added, renamed, repriced and deleted (built-in ones only repriced), that
// names are unique and prices at least Stripe's 50 cents, and that a seat type's surcharge can be set. Needs
// DATABASE_URL. Handlers commit, so the formats are deleted and the surcharge put back after.
func TestFormatsAndSurcharges(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()

	call := func(h http.HandlerFunc, method, key, id string, body any) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/", strings.NewReader(string(b)))
		r.SetPathValue(key, id)
		w := httptest.NewRecorder()
		h(w, r)
		var res struct{ Data created }
		json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res.Data.ID
	}

	status, id := call(CreateFormat, http.MethodPost, "id", "", formatRequest{Name: "Admin test format", BasePriceCents: 1500})
	if status != http.StatusCreated {
		t.Fatalf("create format = %d", status)
	}
	t.Cleanup(func() { db.Pool.Exec(ctx, `DELETE FROM event_formats WHERE format_id = $1`, id) })
	if status, _ := call(CreateFormat, http.MethodPost, "id", "", formatRequest{Name: "Admin test format", BasePriceCents: 1500}); status != http.StatusConflict {
		t.Fatalf("duplicate name = %d, want 409", status)
	}
	if status, _ := call(CreateFormat, http.MethodPost, "id", "", formatRequest{Name: "Too cheap", BasePriceCents: 49}); status != http.StatusBadRequest {
		t.Fatalf("price under 50 cents = %d, want 400", status)
	}
	if status, _ := call(UpdateFormat, http.MethodPut, "id", id, formatRequest{Name: "Admin test format 2", BasePriceCents: 1800}); status != http.StatusOK {
		t.Fatalf("update format = %d, want 200", status)
	}
	if status, _ := call(UpdateFormat, http.MethodPut, "id", "not-a-uuid", formatRequest{Name: "X", BasePriceCents: 1800}); status != http.StatusNotFound {
		t.Fatalf("update unknown format = %d, want 404", status)
	}
	formats, err := dbListFormats(ctx, db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range formats {
		found = found || f == Format{id, "Admin test format 2", 1800, false}
	}
	if !found {
		t.Fatalf("formats = %+v, want the updated one", formats)
	}
	if status, _ := call(DeleteFormat, http.MethodDelete, "id", id, nil); status != http.StatusOK {
		t.Fatalf("delete unused format = %d, want 200", status)
	}
	if status, _ := call(DeleteFormat, http.MethodDelete, "id", id, nil); status != http.StatusNotFound {
		t.Fatalf("delete it again = %d, want 404", status)
	}

	var builtIn string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO event_formats (name, base_price_cents, built_in) VALUES ('Admin test built-in', 1500, true)
		RETURNING format_id`).Scan(&builtIn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // the trigger only lets it go once it isn't built in
		db.Pool.Exec(ctx, `UPDATE event_formats SET built_in = false WHERE format_id = $1`, builtIn)
		db.Pool.Exec(ctx, `DELETE FROM event_formats WHERE format_id = $1`, builtIn)
	})
	if status, _ := call(UpdateFormat, http.MethodPut, "id", builtIn, formatRequest{Name: "Admin test built-in", BasePriceCents: 1900}); status != http.StatusOK {
		t.Fatalf("reprice a built-in format = %d, want 200", status)
	}
	if status, _ := call(UpdateFormat, http.MethodPut, "id", builtIn, formatRequest{Name: "Renamed", BasePriceCents: 1900}); status != http.StatusConflict {
		t.Fatalf("rename a built-in format = %d, want 409", status)
	}
	if status, _ := call(DeleteFormat, http.MethodDelete, "id", builtIn, nil); status != http.StatusConflict {
		t.Fatalf("delete a built-in format = %d, want 409", status)
	}

	var was int
	if err := db.Pool.QueryRow(ctx, `SELECT surcharge_cents FROM seat_type_surcharges WHERE seat_type = 'companion'`).Scan(&was); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Pool.Exec(ctx, `UPDATE seat_type_surcharges SET surcharge_cents = $1 WHERE seat_type = 'companion'`, was)
	})
	if status, _ := call(UpdateSurcharge, http.MethodPut, "type", "companion", surchargeRequest{SurchargeCents: was + 1}); status != http.StatusOK {
		t.Fatalf("set surcharge = %d, want 200", status)
	}
	surcharges, err := dbListSurcharges(ctx, db.Pool)
	if err != nil || len(surcharges) == 0 || surcharges[0].SeatType != "standard" {
		t.Fatalf("surcharges = %+v, %v; want them in seat_type order", surcharges, err)
	}
	for _, s := range surcharges {
		if s.SeatType == "companion" && s.SurchargeCents != was+1 {
			t.Fatalf("companion surcharge = %d, want %d", s.SurchargeCents, was+1)
		}
	}
	if status, _ := call(UpdateSurcharge, http.MethodPut, "type", "balcony", surchargeRequest{SurchargeCents: 100}); status != http.StatusNotFound {
		t.Fatalf("unknown seat type = %d, want 404", status)
	}
	if status, _ := call(UpdateSurcharge, http.MethodPut, "type", "companion", surchargeRequest{SurchargeCents: -1}); status != http.StatusBadRequest {
		t.Fatalf("negative surcharge = %d, want 400", status)
	}
}

// TestTicketTypes checks staff can add, change and delete ticket types, that names are unique and discounts aren't
// negative, and that the last one can't be deleted, since every ticket needs one. Needs DATABASE_URL.
func TestTicketTypes(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()
	call := func(h http.HandlerFunc, method, id string, body any) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/", strings.NewReader(string(b)))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r)
		var res struct{ Data created }
		json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res.Data.ID
	}
	want := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("%s = %d, want %d", what, got, want)
		}
	}
	child := ticketTypeRequest{Name: "Admin test child", Note: "under 15", DiscountCents: 500, Under18: true}

	status, id := call(CreateTicketType, http.MethodPost, "", child)
	want("create", status, http.StatusCreated)
	t.Cleanup(func() { db.Pool.Exec(ctx, `DELETE FROM ticket_types WHERE name LIKE 'Admin test %'`) })
	status, _ = call(CreateTicketType, http.MethodPost, "", child)
	want("duplicate name", status, http.StatusConflict)
	status, _ = call(CreateTicketType, http.MethodPost, "", ticketTypeRequest{Name: "Admin test dearer", DiscountCents: -1})
	want("negative discount", status, http.StatusBadRequest)
	child.DiscountCents = 600
	status, _ = call(UpdateTicketType, http.MethodPut, id, child)
	want("update", status, http.StatusOK)
	status, _ = call(UpdateTicketType, http.MethodPut, "not-a-uuid", child)
	want("update an unknown type", status, http.StatusNotFound)

	var got ticketTypeRequest
	db.Pool.QueryRow(ctx, `SELECT name, note, discount_cents, under_18 FROM ticket_types WHERE ticket_type_id = $1`, id).
		Scan(&got.Name, &got.Note, &got.DiscountCents, &got.Under18)
	if got != child {
		t.Fatalf("after updating = %+v, want %+v", got, child)
	}

	status, _ = call(DeleteTicketType, http.MethodDelete, id, nil)
	want("delete", status, http.StatusOK)
	status, _ = call(DeleteTicketType, http.MethodDelete, id, nil)
	want("delete it again", status, http.StatusNotFound)

	// In a transaction that's rolled back, since other tests and the app need the rest.
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var last string
	if err := tx.QueryRow(ctx, `WITH gone AS (DELETE FROM ticket_types WHERE name <> 'Adult')
		SELECT ticket_type_id FROM ticket_types WHERE name = 'Adult'`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if deleted, err := dbDeleteTicketType(ctx, tx, last); err != nil || deleted {
		t.Fatalf("delete the last type = %t, %v; want it kept", deleted, err)
	}
}

// TestVenues checks staff can set up a cinema (with a known time zone and a unique name), its weekly and holiday hours,
// a screen made as a grid and then reshaped (but never losing a sold seat), and who is staff (but not remove themselves).
// Needs DATABASE_URL. Handlers commit, so the rows are deleted after.
func TestVenues(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(key)
	t.Setenv("JWT_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})))

	// call runs h as the signed-in admin me, with the path values in pairs (name, value). It returns the status and any new ID.
	var me string
	call := func(h http.HandlerFunc, method string, body any, path ...string) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/", strings.NewReader(string(b)))
		for i := 0; i < len(path); i += 2 {
			r.SetPathValue(path[i], path[i+1])
		}
		token, _ := auth.NewAccessToken(me, "admin")
		r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()
		middleware.Admin(h)(w, r)
		var res struct{ Data created }
		json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res.Data.ID
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	me = one(`INSERT INTO users (first_name, last_name, email, user_role) VALUES ('Me', 'Admin', 'me@venues.test', 'admin') RETURNING user_id`)
	other := one(`INSERT INTO users (first_name, last_name, email) VALUES ('Other', 'User', 'other@venues.test') RETURNING user_id`)
	var cinema, room string
	t.Cleanup(func() {
		db.Pool.Exec(ctx, `DELETE FROM events WHERE room_id = $1`, room) // and the booking
		db.Pool.Exec(ctx, `DELETE FROM movies WHERE title = 'Venues test'`)
		db.Pool.Exec(ctx, `DELETE FROM event_formats WHERE name = 'Venues test'`)
		db.Pool.Exec(ctx, `DELETE FROM rooms WHERE cinema_id = $1`, cinema)
		db.Pool.Exec(ctx, `DELETE FROM cinemas WHERE name LIKE 'Venues test%'`)
		db.Pool.Exec(ctx, `DELETE FROM users WHERE email LIKE '%@venues.test'`)
	})

	site := cinemaRequest{Name: "Venues test", Address: "1 Test St", City: "Perth", State: "WA", Country: "AU",
		PostalCode: "6000", Lat: -31.95, Lng: 115.86, TimeZone: "Mars/Olympus_Mons"}
	if status, _ := call(CreateCinema, http.MethodPost, site); status != http.StatusBadRequest {
		t.Fatalf("cinema in an unknown time zone = %d, want 400", status)
	}
	site.TimeZone = "Australia/Perth"
	status, cinema := call(CreateCinema, http.MethodPost, site)
	if status != http.StatusCreated {
		t.Fatalf("create cinema = %d", status)
	}
	if status, _ := call(CreateCinema, http.MethodPost, site); status != http.StatusConflict {
		t.Fatalf("cinema with a taken name = %d, want 409", status)
	}
	site.City = "Fremantle"
	if status, _ := call(UpdateCinema, http.MethodPut, site, "id", cinema); status != http.StatusOK {
		t.Fatalf("update cinema = %d, want 200", status)
	}
	if status, _ := call(UpdateCinema, http.MethodPut, site, "id", me); status != http.StatusNotFound {
		t.Fatalf("update unknown cinema = %d, want 404", status)
	}

	week := hoursRequest{Hours: []DayHours{{0, "10:00", "22:00"}, {5, "09:30", "01:00"}}}
	if status, _ := call(SetHours, http.MethodPut, week, "id", cinema); status != http.StatusOK {
		t.Fatalf("set hours = %d, want 200", status)
	}
	for name, bad := range map[string]hoursRequest{
		"a day twice":           {Hours: []DayHours{{1, "09:00", "17:00"}, {1, "10:00", "18:00"}}},
		"opening as it closes":  {Hours: []DayHours{{1, "09:00", "09:00"}}},
		"a time that isn't one": {Hours: []DayHours{{1, "9am", "17:00"}}},
	} {
		if status, _ := call(SetHours, http.MethodPut, bad, "id", cinema); status != http.StatusBadRequest {
			t.Fatalf("hours with %s = %d, want 400", name, status)
		}
	}
	if status, _ := call(SetHours, http.MethodPut, week, "id", me); status != http.StatusNotFound {
		t.Fatalf("hours for unknown cinema = %d, want 404", status)
	}
	christmas := time.Now().AddDate(1, 0, 0).Format("2006") + "-12-25"
	if status, _ := call(SetException, http.MethodPut, exceptionRequest{Note: "Christmas Day"}, "id", cinema, "day", christmas); status != http.StatusOK {
		t.Fatalf("close on Christmas = %d, want 200", status)
	}
	opens := "10:00"
	if status, _ := call(SetException, http.MethodPut, exceptionRequest{Opens: &opens}, "id", cinema, "day", christmas); status != http.StatusBadRequest {
		t.Fatalf("exception with only an opening time = %d, want 400", status)
	}
	if status, _ := call(SetException, http.MethodPut, exceptionRequest{}, "id", cinema, "day", "25 Dec"); status != http.StatusBadRequest {
		t.Fatalf("exception on a non-date = %d, want 400", status)
	}

	status, room = call(CreateRoom, http.MethodPost, roomRequest{CinemaID: cinema, Name: "Screen 1", Rows: 3, SeatsPerRow: 4})
	if status != http.StatusCreated {
		t.Fatalf("create screen = %d", status)
	}
	if status, _ := call(CreateRoom, http.MethodPost, roomRequest{CinemaID: cinema, Name: "Screen 1", Rows: 1, SeatsPerRow: 1}); status != http.StatusConflict {
		t.Fatalf("screen with a taken name = %d, want 409", status)
	}
	if status, _ := call(CreateRoom, http.MethodPost, roomRequest{CinemaID: me, Name: "Screen 9", Rows: 1, SeatsPerRow: 1}); status != http.StatusBadRequest {
		t.Fatalf("screen at an unknown cinema = %d, want 400", status)
	}
	cinemas, err := dbListCinemas(ctx, db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	var got Cinema
	for _, c := range cinemas {
		if c.CinemaID == cinema {
			got = c
		}
	}
	if got.City != "Fremantle" || len(got.Hours) != 2 || got.Hours[1] != (DayHours{5, "09:30", "01:00"}) ||
		len(got.Exceptions) != 1 || got.Exceptions[0].Day != christmas || got.Exceptions[0].Opens != nil ||
		len(got.Rooms) != 1 || got.Rooms[0].Capacity != 12 {
		t.Fatalf("listed cinema = %+v", got)
	}

	// Sell B2, then reshape: A1 becomes a wheelchair space, B2 premium, C4 goes and D1 is new.
	seat := one(`SELECT seat_id FROM seats WHERE room_id = $1 AND row_label = 'B' AND seat_number = 2`, room)
	movie := one(`INSERT INTO movies (title, genre, runtime_minutes, rating) VALUES ('Venues test', 'Drama', 90, 'M') RETURNING movie_id`)
	format := one(`INSERT INTO event_formats (name, base_price_cents) VALUES ('Venues test', 1500) RETURNING format_id`)
	event := one(`INSERT INTO events (starts_at, room_id, movie_id, format_id) VALUES (now() + interval '1 day', $1, $2, $3) RETURNING event_id`, room, movie, format)
	booking := one(`INSERT INTO bookings (event_id, user_id) VALUES ($1, $2) RETURNING booking_id`, event, other)
	if _, err := db.Pool.Exec(ctx, `INSERT INTO booking_seats (booking_id, event_id, room_id, seat_id, ticket_type, price_cents) VALUES ($1, $2, $3, $4, 'Adult', 1500)`,
		booking, event, room, seat); err != nil {
		t.Fatal(err)
	}
	// The showing's format isn't one of the new screen's yet, so it can't be left out of them.
	if status, _ := call(SetRoomFormats, http.MethodPut, roomFormatsRequest{[]string{}}, "id", room); status != http.StatusConflict {
		t.Fatalf("leave out an upcoming showing's format = %d, want 409", status)
	}
	if status, _ := call(SetRoomFormats, http.MethodPut, roomFormatsRequest{[]string{format, movie}}, "id", room); status != http.StatusBadRequest {
		t.Fatalf("an unknown format = %d, want 400", status)
	}
	if status, _ := call(SetRoomFormats, http.MethodPut, roomFormatsRequest{[]string{format}}, "id", me); status != http.StatusNotFound {
		t.Fatalf("formats for an unknown screen = %d, want 404", status)
	}
	if status, _ := call(SetRoomFormats, http.MethodPut, roomFormatsRequest{[]string{format}}, "id", room); status != http.StatusOK {
		t.Fatalf("set formats = %d, want 200", status)
	}
	if cinemas, err = dbListCinemas(ctx, db.Pool); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(cinemas, func(c Cinema) bool { return c.CinemaID == cinema }); !slices.Equal(cinemas[i].Rooms[0].FormatIDs, []string{format}) {
		t.Fatalf("listed screen formats = %v, want [%s]", cinemas[i].Rooms[0].FormatIDs, format)
	}

	// The cinema charges its own price for the format, then goes back to the usual one.
	for _, cents := range []int{2000, 2100} {
		if status, _ := call(SetPrice, http.MethodPut, priceRequest{cents}, "id", cinema, "format", format); status != http.StatusOK {
			t.Fatalf("set the cinema's price to %d = %d, want 200", cents, status)
		}
	}
	if status, _ := call(SetPrice, http.MethodPut, priceRequest{49}, "id", cinema, "format", format); status != http.StatusBadRequest {
		t.Fatalf("a price under 50 cents = %d, want 400", status)
	}
	if status, _ := call(SetPrice, http.MethodPut, priceRequest{2000}, "id", cinema, "format", movie); status != http.StatusNotFound {
		t.Fatalf("price an unknown format = %d, want 404", status)
	}
	if cinemas, err = dbListCinemas(ctx, db.Pool); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(cinemas, func(c Cinema) bool { return c.CinemaID == cinema }); !slices.Equal(cinemas[i].Prices, []Price{{format, 2100}}) {
		t.Fatalf("listed prices = %+v, want %s at 2100", cinemas[i].Prices, format)
	}
	if status, _ := call(DeletePrice, http.MethodDelete, nil, "id", cinema, "format", format); status != http.StatusOK {
		t.Fatalf("go back to the usual price = %d, want 200", status)
	}
	if status, _ := call(DeletePrice, http.MethodDelete, nil, "id", cinema, "format", format); status != http.StatusNotFound {
		t.Fatalf("go back again = %d, want 404", status)
	}

	var layout []seatRequest
	for _, row := range []string{"A", "B", "C"} {
		for n := 1; n <= 4; n++ {
			layout = append(layout, seatRequest{row, n, "standard"})
		}
	}
	layout[0].Type, layout[5].Type = "wheelchair", "premium"
	reshaped := append(slices.Clone(layout[:11]), seatRequest{"D", 1, "standard"})
	if status, _ := call(SetSeats, http.MethodPut, seatsRequest{reshaped}, "id", room); status != http.StatusOK {
		t.Fatalf("reshape seats = %d, want 200", status)
	}
	seats, err := dbListRoomSeats(ctx, db.Pool, room)
	if err != nil || len(seats) != 12 || seats[0] != (RoomSeat{"A", 1, 1, "wheelchair", false}) ||
		seats[5] != (RoomSeat{"B", 2, 2, "premium", true}) || seats[10] != (RoomSeat{"C", 3, 3, "standard", false}) ||
		seats[11] != (RoomSeat{"D", 1, 1, "standard", false}) {
		t.Fatalf("seats after reshaping = %+v, %v", seats, err)
	}
	// An aisle after B1, with a fifth column so row B keeps four seats: the sold B2 moves along and keeps its number.
	// Sent back to front, as the server numbers by column, not by order.
	aisle := slices.Concat(reshaped[:5], []seatRequest{{"B", 3, "premium"}, {"B", 4, "standard"}, {"B", 5, "standard"}}, reshaped[8:])
	backward := slices.Clone(aisle)
	slices.Reverse(backward)
	if status, _ := call(SetSeats, http.MethodPut, seatsRequest{backward}, "id", room); status != http.StatusOK {
		t.Fatalf("add an aisle = %d, want 200", status)
	}
	seats, err = dbListRoomSeats(ctx, db.Pool, room)
	if err != nil || len(seats) != 12 || seats[4] != (RoomSeat{"B", 1, 1, "standard", false}) ||
		seats[5] != (RoomSeat{"B", 2, 3, "premium", true}) || seats[7] != (RoomSeat{"B", 4, 5, "standard", false}) {
		t.Fatalf("seats after an aisle = %+v, %v", seats, err)
	}
	// Leaving row B one seat removes B2.
	if status, _ := call(SetSeats, http.MethodPut, seatsRequest{slices.Concat(aisle[:5], aisle[8:])}, "id", room); status != http.StatusConflict {
		t.Fatalf("remove the sold seat = %d, want 409", status)
	}
	if status, _ := call(SetSeats, http.MethodPut, seatsRequest{append(slices.Clone(reshaped), reshaped[0])}, "id", room); status != http.StatusBadRequest {
		t.Fatalf("a seat twice = %d, want 400", status)
	}
	if status, _ := call(RenameRoom, http.MethodPut, nameRequest{"Screen 2"}, "id", room); status != http.StatusOK {
		t.Fatalf("rename screen = %d, want 200", status)
	}
	if status, _ := call(DeleteRoom, http.MethodDelete, nil, "id", room); status != http.StatusConflict {
		t.Fatalf("delete screen that has had showings = %d, want 409", status)
	}
	if status, _ := call(DeleteCinema, http.MethodDelete, nil, "id", cinema); status != http.StatusConflict {
		t.Fatalf("delete cinema with screens = %d, want 409", status)
	}
	if status, _ := call(DeleteException, http.MethodDelete, nil, "id", cinema, "day", christmas); status != http.StatusOK {
		t.Fatalf("drop Christmas hours = %d, want 200", status)
	}
	if status, _ := call(DeleteException, http.MethodDelete, nil, "id", cinema, "day", christmas); status != http.StatusNotFound {
		t.Fatalf("drop them again = %d, want 404", status)
	}

	if status, _ := call(AddStaff, http.MethodPut, staffRequest{"OTHER@venues.test"}); status != http.StatusOK {
		t.Fatalf("make staff by email in any case = %d, want 200", status)
	}
	if status, _ := call(AddStaff, http.MethodPut, staffRequest{"nobody@venues.test"}); status != http.StatusNotFound {
		t.Fatalf("make unknown email staff = %d, want 404", status)
	}
	staff, err := dbListStaff(ctx, db.Pool)
	if err != nil || !slices.ContainsFunc(staff, func(s StaffMember) bool { return s.UserID == other && s.Name == "Other User" }) {
		t.Fatalf("staff = %+v, %v; want Other User", staff, err)
	}
	if status, _ := call(RemoveStaff, http.MethodDelete, nil, "id", me); status != http.StatusConflict {
		t.Fatalf("remove myself = %d, want 409", status)
	}
	if status, _ := call(RemoveStaff, http.MethodDelete, nil, "id", other); status != http.StatusOK {
		t.Fatalf("remove other = %d, want 200", status)
	}
	if status, _ := call(RemoveStaff, http.MethodDelete, nil, "id", other); status != http.StatusNotFound {
		t.Fatalf("remove them again = %d, want 404", status)
	}
}
