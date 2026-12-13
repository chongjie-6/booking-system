package resource

import (
	"booking-system/pkg/db"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

// TestListTicketTypes checks customers are offered every ticket type, saying which are for under-18s, smallest discount first, as the seat page starts
// each seat on the first. Needs DATABASE_URL.
func TestListTicketTypes(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()
	t.Cleanup(func() { db.Pool.Exec(ctx, `DELETE FROM ticket_types WHERE name LIKE 'Resource test %'`) })
	if _, err := db.Pool.Exec(ctx, `INSERT INTO ticket_types (name, note, discount_cents, under_18)
		VALUES ('Resource test cheap', 'under 15', 90000, true), ('Resource test full', '', 0, false)`); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	Routes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ticket-types", nil))
	var body struct {
		Data []struct {
			TicketTypeID, Name, Note string
			DiscountCents            int
			Under18                  bool
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK {
		t.Fatalf("GET /ticket-types = %d %s", w.Code, w.Body)
	}
	at := map[string]int{}
	for i, tt := range body.Data {
		if tt.TicketTypeID == "" {
			t.Errorf("%s has no ID", tt.Name)
		}
		at[tt.Name] = i
	}
	cheap, ok := at["Resource test cheap"]
	if !ok || body.Data[cheap].Note != "under 15" || body.Data[cheap].DiscountCents != 90000 || !body.Data[cheap].Under18 {
		t.Fatalf("listed %+v, want the cheap type with its note, discount, and that it's for under-18s", body.Data)
	}
	var discounts []int
	for _, tt := range body.Data {
		discounts = append(discounts, tt.DiscountCents)
	}
	if !slices.IsSorted(discounts) {
		t.Fatalf("discounts %v, want the smallest first", discounts)
	}
}
