package booking

import (
	"booking-system/pkg/auth"
	"booking-system/pkg/rdb"
	"booking-system/pkg/stripe"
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

// TestCheckoutHolds checks holds through the endpoints checkout calls: while one user holds a seat nobody else can hold
// or pay for it, giving it back lets the next person have it, and booking clears the hold. Needs DATABASE_URL and
// REDIS_ADDRESS.
func TestCheckoutHolds(t *testing.T) {
	connectRedis(t, os.Getenv("REDIS_ADDRESS"))
	v := newVenue(t)
	ctx, event := context.Background(), v.event(3*time.Hour)
	t.Cleanup(func() {
		rdb.Client.Del(ctx, append(holdKeys(event, v.seats), "holds:"+v.alice, "holds:"+v.bob)...)
	})

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(key)
	t.Setenv("JWT_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})))
	t.Setenv("STRIPE_SECRET_KEY", "sk_test")
	fake := &fakeStripe{intents: map[string]stripe.PaymentIntent{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	stripe.API = srv.URL

	mux := http.NewServeMux()
	Routes(mux)
	call := func(userID, method, path string, body any) int {
		t.Helper()
		token, err := auth.NewAccessToken(userID, "user")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/events/"+event+path, strings.NewReader(string(b)))
		r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	ids := func(seatIDs ...string) seatsRequest { return seatsRequest{SeatIDs: seatIDs} }
	want := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("%s = %d, want %d", what, got, want)
		}
	}

	want("alice holds A1 and A2", call(v.alice, "PUT", "/hold", ids(v.seats[0], v.seats[1])), http.StatusOK)
	want("bob holds A2 and A3", call(v.bob, "PUT", "/hold", ids(v.seats[1], v.seats[2])), http.StatusConflict)
	want("bob pays for A2", call(v.bob, "POST", "/payment", payRequest{[]ticketRequest{{v.seats[1], v.full}}}), http.StatusConflict)
	if len(fake.intents) != 0 {
		t.Fatalf("started payments %v for a seat someone else holds", fake.intents)
	}
	want("alice pays for A1 and A2", call(v.alice, "POST", "/payment", payRequest{[]ticketRequest{{v.seats[0], v.full}, {v.seats[1], v.child}}}), http.StatusOK)

	if pi := fake.intents["pi_new_0"]; pi.Amount != 2500 { // $15 full and $10 child
		t.Fatalf("payment = %+v, want 2500 cents", pi)
	}

	want("bob releases alice's A2", call(v.bob, "DELETE", "/hold", ids(v.seats[1])), http.StatusOK)
	want("bob holds A2 after that", call(v.bob, "PUT", "/hold", ids(v.seats[1])), http.StatusConflict)
	want("alice releases A2", call(v.alice, "DELETE", "/hold", ids(v.seats[1])), http.StatusOK)
	want("bob holds A2 once it's free", call(v.bob, "PUT", "/hold", ids(v.seats[1])), http.StatusOK)

	fake.intents["pi_hold"] = stripe.PaymentIntent{ID: "pi_hold", Amount: 1500, Status: "succeeded", Metadata: map[string]string{
		"event_id": event, "user_id": v.bob, "seat_ids": v.seats[1], "ticket_type_ids": v.full,
	}}
	if _, err := confirm(ctx, "pi_hold", event, v.bob); err != nil {
		t.Fatalf("bob books A2 = %v", err)
	}
	if h := Holders(ctx, event, v.seats); !slices.Equal(h, []string{v.alice, "", ""}) {
		t.Fatalf("Holders once bob has booked = %q, want alice's A1 only", h)
	}
	want("alice holds A2 once it's sold", call(v.alice, "PUT", "/hold", ids(v.seats[1])), http.StatusConflict)
}
