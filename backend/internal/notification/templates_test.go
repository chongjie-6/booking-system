package notification

import (
	"strings"
	"testing"
)

// TestBookingConfirmedEmail checks the confirmation email shows the tickets, with the reference both as text and as the
// QR code staff scan, which loads from the site.
func TestBookingConfirmedEmail(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "https://lantern.test")
	var b strings.Builder
	data := newTicketData("Ada", "3F9A01BC", ticket{Title: "Toy Story", Seats: "C4, C5", Tickets: "1 Adult, 1 Child", TotalCents: 2650})
	if err := templates.ExecuteTemplate(&b, "booking_confirmed.html", data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`src="https://lantern.test/bookings/3F9A01BC/qr"`, ">3F9A01BC<", "C4, C5", "1 Adult, 1 Child", "$26.50"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("email has no %s", want)
		}
	}
}
