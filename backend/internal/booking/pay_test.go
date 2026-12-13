package booking

import (
	"booking-system/pkg/db"
	"booking-system/pkg/rdb"
	"booking-system/pkg/response"
	"booking-system/pkg/stripe"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStripe keeps payment intents: it makes unpaid ones from POST /payment_intents, serves them, and records POST
// /refunds, marking the intent refunded.
type fakeStripe struct {
	mu       sync.Mutex
	intents  map[string]stripe.PaymentIntent
	refunded []string
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/payment_intents":
		r.ParseForm()
		amount, _ := strconv.Atoi(r.PostForm.Get("amount"))
		pi := stripe.PaymentIntent{ID: fmt.Sprintf("pi_new_%d", len(f.intents)), Amount: amount, Status: "requires_payment_method", Metadata: map[string]string{}}
		for k, v := range r.PostForm {
			if name, ok := strings.CutPrefix(k, "metadata["); ok {
				pi.Metadata[strings.TrimSuffix(name, "]")] = v[0]
			}
		}
		f.intents[pi.ID] = pi
		json.NewEncoder(w).Encode(pi)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/payment_intents/"):
		pi, ok := f.intents[strings.TrimPrefix(r.URL.Path, "/payment_intents/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"code":"resource_missing"}}`))
			return
		}
		json.NewEncoder(w).Encode(pi)
	case r.Method == http.MethodPost && r.URL.Path == "/refunds":
		id := r.FormValue("payment_intent")
		pi := f.intents[id]
		pi.LatestCharge = &struct {
			AmountRefunded int `json:"amount_refunded"`
		}{pi.Amount}
		f.intents[id] = pi
		f.refunded = append(f.refunded, id)
		w.Write([]byte(`{}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// TestPayAndCancel checks booking from a payment: it's idempotent (also when the page and the webhook race), checks
// whose payment it is, ignores payments it didn't start, refunds when the seats are gone or the price is wrong, never
// books a refunded payment, and that cancelling refunds and frees the seats only for the owner, up to an hour before the
// showing, as does a full refund in Stripe's dashboard. Needs DATABASE_URL. The booking code commits, so rows are
// deleted after.
func TestPayAndCancel(t *testing.T) {
	ctx := context.Background()
	t.Setenv("REDIS_ADDRESS", "127.0.0.1:1") // holds are skipped
	rdb.Connect(ctx)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test")
	fake := &fakeStripe{intents: map[string]stripe.PaymentIntent{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	stripe.API = srv.URL

	v := newVenue(t)
	alice, bob, seats, event := v.alice, v.bob, v.seats, v.event
	later, soon := event(3*time.Hour), event(30*time.Minute)
	pay := func(id, eventID, userID string, amount int, seatIDs ...string) {
		types := strings.Join(slices.Repeat([]string{v.full}, len(seatIDs)), ",")
		fake.intents[id] = stripe.PaymentIntent{ID: id, Amount: amount, Status: "succeeded", Metadata: map[string]string{
			"event_id": eventID, "user_id": userID, "seat_ids": strings.Join(seatIDs, ","), "ticket_type_ids": types,
		}}
	}
	status := func(err error) int {
		if e, ok := errors.AsType[*response.AppError](err); ok {
			return e.Status
		}
		return 0
	}

	pay("pi_ok", later, alice, 3000, seats[0], seats[1])
	b, err := confirm(ctx, "pi_ok", later, alice)
	if err != nil {
		t.Fatalf("confirm = %v", err)
	}
	if again, err := confirm(ctx, "pi_ok", "", ""); err != nil || again != b {
		t.Fatalf("webhook after page = %+v, %v; want the same booking %+v", again, err, b)
	}
	// The webhook racing the page: it checked for a booking just before the page's committed, so it finds its own
	// seats taken. That must come back as the booking, not as a clash that refunds it.
	if again, err := book(ctx, later, alice, seats[:2], []string{v.full, v.full}, fake.intents["pi_ok"]); err != nil || again != b {
		t.Fatalf("book after the other path booked it = %+v, %v; want the same booking %+v", again, err, b)
	}
	// A payment this app didn't start, e.g. one taken in Stripe's dashboard, is neither booked nor refunded.
	fake.intents["pi_foreign"] = stripe.PaymentIntent{ID: "pi_foreign", Amount: 500, Status: "succeeded"}
	if _, err := confirm(ctx, "pi_foreign", "", ""); !errors.Is(err, errNoPayment) {
		t.Fatalf("webhook for a foreign payment = %v, want errNoPayment", err)
	}
	if got, _ := dbListUserBookings(ctx, db.Pool, alice, b.Ref); len(got) != 1 || got[0].BookingID != b.BookingID {
		t.Fatalf("lookup by ref %s = %+v", b.Ref, got)
	}
	if _, err := confirm(ctx, "pi_ok", later, bob); !errors.Is(err, errNoPayment) {
		t.Fatalf("confirm someone else's payment = %v, want errNoPayment", err)
	}
	if _, err := confirm(ctx, "pi_missing", later, alice); !errors.Is(err, errNoPayment) {
		t.Fatalf("confirm unknown payment = %v, want errNoPayment", err)
	}

	pay("pi_pending", later, bob, 1500, seats[2])
	p := fake.intents["pi_pending"]
	p.Status = "requires_payment_method"
	fake.intents["pi_pending"] = p
	if _, err := confirm(ctx, "pi_pending", later, bob); !errors.Is(err, errNotPaid) {
		t.Fatalf("confirm unpaid = %v, want errNotPaid", err)
	}

	pay("pi_clash", later, bob, 3000, seats[1], seats[2])
	if _, err := confirm(ctx, "pi_clash", later, bob); status(err) != http.StatusConflict || !strings.Contains(err.Error(), "refunded") {
		t.Fatalf("confirm taken seat = %v, want a 409 that says it's refunded", err)
	}
	if _, err := confirm(ctx, "pi_clash", "", ""); !errors.Is(err, errRefunded) {
		t.Fatalf("webhook retry of a refunded payment = %v, want errRefunded", err)
	}

	pay("pi_cheap", later, bob, 100, seats[2])
	if _, err := confirm(ctx, "pi_cheap", later, bob); status(err) != http.StatusConflict {
		t.Fatalf("confirm wrong amount = %v, want 409", err)
	}
	// Paid across the deploy that added ticket types, so its metadata names none. It must not be left charged but unbooked.
	pay("pi_untyped", later, bob, 1500, seats[2])
	delete(fake.intents["pi_untyped"].Metadata, "ticket_type_ids")
	if _, err := confirm(ctx, "pi_untyped", "", ""); err == nil || !strings.Contains(err.Error(), "refunded") {
		t.Fatalf("confirm without ticket types = %v, want it refunded", err)
	}
	if want := []string{"pi_clash", "pi_cheap", "pi_untyped"}; strings.Join(fake.refunded, ",") != strings.Join(want, ",") {
		t.Fatalf("refunded %v, want %v", fake.refunded, want)
	}

	if err := cancel(ctx, b.BookingID, bob); !errors.Is(err, errNoBooking) {
		t.Fatalf("cancel someone else's = %v, want errNoBooking", err)
	}
	if err := cancel(ctx, "not-a-uuid", alice); !errors.Is(err, errNoBooking) {
		t.Fatalf("cancel bad ID = %v, want errNoBooking", err)
	}
	if err := cancel(ctx, b.BookingID, alice); err != nil {
		t.Fatalf("cancel = %v", err)
	}
	if fake.refunded[len(fake.refunded)-1] != "pi_ok" {
		t.Fatalf("cancel didn't refund pi_ok: %v", fake.refunded)
	}
	if f, err := checkSeats(ctx, db.Pool, later, seats[:2], nil); err != nil || f.Free != 2 {
		t.Fatalf("seats after cancel = %+v, %v; want both free", f, err)
	}
	if _, err := confirm(ctx, "pi_ok", "", ""); !errors.Is(err, errRefunded) {
		t.Fatalf("webhook redelivered after cancel = %v, want errRefunded", err)
	}

	pay("pi_soon", soon, alice, 1500, seats[0])
	s, err := confirm(ctx, "pi_soon", soon, alice)
	if err != nil {
		t.Fatalf("confirm soon = %v", err)
	}
	if err := cancel(ctx, s.BookingID, alice); !errors.Is(err, errTooLate) {
		t.Fatalf("cancel within the hour = %v, want errTooLate", err)
	}

	// Refunded in full in Stripe's dashboard: the webhook deletes the booking, freeing its seat. A partial refund doesn't.
	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_test")
	webhook := func(body string) int {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte("whsec_test"))
		mac.Write([]byte(ts + "." + body))
		r := httptest.NewRequest(http.MethodPost, "/payments/webhook", strings.NewReader(body))
		r.Header.Set("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		Webhook(w, r)
		return w.Code
	}
	refunded := func(full bool) string {
		return fmt.Sprintf(`{"type":"charge.refunded","data":{"object":{"id":"ch_1","payment_intent":"pi_soon","refunded":%t}}}`, full)
	}
	if code := webhook(refunded(false)); code != http.StatusOK {
		t.Fatalf("partial refund webhook = %d", code)
	}
	if f, _ := checkSeats(ctx, db.Pool, soon, seats[:1], nil); f.Free != 0 {
		t.Fatalf("seat after a partial refund is free; want it still booked")
	}
	if code := webhook(refunded(true)); code != http.StatusOK {
		t.Fatalf("full refund webhook = %d", code)
	}
	if f, err := checkSeats(ctx, db.Pool, soon, seats[:1], nil); err != nil || f.Free != 1 {
		t.Fatalf("seat after a full refund = %+v, %v; want it free", f, err)
	}
}
