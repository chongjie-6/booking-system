package middleware

import "net/http"

// SecurityHeaders sets the security headers an API response needs on every response: nothing in it may run, load or be
// framed, and browsers mustn't guess its type. The page's own headers, like its CSP, are set by the frontend's nginx,
// which serves it. Wraps next; returns the wrapped handler.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}
