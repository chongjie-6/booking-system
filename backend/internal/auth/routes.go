package auth

import (
	"booking-system/pkg/middleware"
	"booking-system/pkg/rdb"
	"net/http"
	"time"
)

// Routes mounts the /auth endpoints (ping, refresh, login, logout, register, email change and verification, password
// change and reset, account deletion). Takes the mux; returns nothing. Call after rdb.Connect, since the stricter limiter needs its client.
func Routes(r *http.ServeMux) {
	// Login (which resends verification links), sign-up and reset emails also get 5 tries per IP, refilled one a minute: enough for typos, too slow for
	// password guessing, flooding someone's inbox, or testing which emails have accounts (sign-up says when one does).
	// The key prefix gives each route its own bucket, apart from the app-wide one.
	strict := middleware.NewTokenBucket(middleware.TokenBucketConfig{Client: rdb.Client, Capacity: 5, RefillRate: 1, RefillInterval: time.Minute})
	limit := func(name string, h http.HandlerFunc) http.Handler {
		return middleware.RateLimiterMiddleware(strict, func(r *http.Request) string { return name + ":" + middleware.ClientIP(r) }, h)
	}

	r.HandleFunc("GET /auth/ping", Ping)

	r.HandleFunc("POST /auth/refresh", RefreshToken)
	r.Handle("POST /auth/login", limit("login", Login))
	r.HandleFunc("POST /auth/logout", Logout)
	r.Handle("POST /auth/register", limit("register", Register))
	r.HandleFunc("POST /auth/email", middleware.Auth(ChangeEmail))
	r.HandleFunc("POST /auth/email/verify", VerifyEmail)
	r.HandleFunc("POST /auth/password", middleware.Auth(ChangePassword))
	r.HandleFunc("DELETE /auth/account", middleware.Auth(DeleteAccount))
	r.Handle("POST /auth/password/forgot", limit("forgot", ForgotPassword))
	r.HandleFunc("POST /auth/password/reset", ResetPassword)
}
