package booking

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestQR checks a booking reference's QR code is a PNG anyone can load, since email apps fetch it without signing in, and
// that the endpoint makes codes for nothing but references.
func TestQR(t *testing.T) {
	mux := http.NewServeMux()
	Routes(mux)
	get := func(ref string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bookings/"+ref+"/qr", nil))
		return w
	}

	w := get("3F9A01BC")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET = %d %s, want a PNG", w.Code, w.Header().Get("Content-Type"))
	}
	img, err := png.Decode(w.Body)
	if err != nil || img.Bounds().Dx() != img.Bounds().Dy() || img.Bounds().Dx() < 200 {
		t.Fatalf("image = %v, %v; want a square big enough to print", img, err)
	}
	for _, ref := range []string{"3F9A01B", "3F9A01BC0", "3F9A01BG", "evil.com"} {
		if w := get(ref); w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", ref, w.Code)
		}
	}
}
