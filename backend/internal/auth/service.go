package auth

import (
	"booking-system/internal/notification"
	"booking-system/internal/user"
	"booking-system/pkg/auth"
	"booking-system/pkg/db"
	"booking-system/pkg/email"
	"booking-system/pkg/geoip"
	"booking-system/pkg/rdb"
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrRefreshExpired     = errors.New("refresh token has expired or is revoked")
	ErrBadToken           = errors.New("jwt could not be issued")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrWrongPassword      = errors.New("current password is incorrect")
	ErrResetTokenInvalid  = errors.New("reset token is unknown, expired or used")
	ErrVerifyTokenInvalid = errors.New("verification token is unknown, expired, used or for an old address")
	ErrEmailNotVerified   = errors.New("email is not verified")
	ErrUpcomingBookings   = errors.New("user has upcoming bookings")
)

// PruneTokens deletes expired reset and verification tokens and long-expired refresh tokens at startup and then daily until ctx is cancelled.
// Running at startup means a deploy more often than daily can't stop it ever running. The Redis lock means one instance
// prunes per day; if Redis is down every instance prunes, which is safe since the delete is idempotent.
func PruneTokens(ctx context.Context) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		// The TTL is shorter than the interval so it has expired by the next tick, and is never released, so other instances skip this day.
		if ok, err := rdb.AcquireLock(ctx, "tokens:prune", 23*time.Hour); err != nil || ok {
			if err := dbPruneTokens(); err != nil {
				log.Printf("token prune: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ForgotPasswordService queues a password reset email if a user has this email. The notification consumer makes the token
// when it sends the email. Takes a context and email; returns nil for an unknown email too, or the database error.
func ForgotPasswordService(ctx context.Context, email string) error {
	u, err := dbGetUserPasswordHashFromEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return notification.SendPasswordResetNotification(ctx, u.UserID)
}

// ResetPasswordService uses up a reset token, then saves the new password and revokes every refresh token, in one transaction.
// Takes a context and request; returns ErrResetTokenInvalid if the token is unknown, expired or used, or the database error.
func ResetPasswordService(ctx context.Context, req ResetPasswordRequest) error {
	return pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		userID, err := dbUseResetToken(ctx, tx, auth.HashToken(req.Token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrResetTokenInvalid
		}
		if err != nil {
			return err
		}
		// Hashed after the token check, so a bad token doesn't cost an argon2 run.
		hashed, err := auth.HashPassword(ctx, req.NewPassword)
		if err != nil {
			return err
		}
		return dbSetPasswordAndRevokeTokens(ctx, tx, userID, hashed)
	})
}

// dummyHash is what login checks the password against when the email has no stored hash, so it does the same argon2
// work as a wrong password. Built from HashPassword on first use, so it always matches the real cost settings.
// Background never ends, so HashPassword waits for a slot and can't fail, and a failure is never cached.
var dummyHash = sync.OnceValue(func() string {
	h, _ := auth.HashPassword(context.Background(), rand.Text())
	return h
})

// checkPassword fetches the user and checks their password, for changes that need it. Takes a context, user ID and
// password; returns the user, ErrWrongPassword (also for an account with no password), or the lookup or hash error.
func checkPassword(ctx context.Context, userID, password string) (user.User, error) {
	u, err := user.GetUserService(ctx, userID)
	if err != nil {
		return u, err
	}
	if u.HashedPassword == nil {
		return u, ErrWrongPassword
	}
	err = auth.VerifyPassword(ctx, password, *u.HashedPassword)
	if errors.Is(err, auth.ErrPasswordMismatch) {
		return u, ErrWrongPassword
	}
	return u, err
}

// ChangeEmailService checks the current password, then saves the new address as pending and queues a link to it, in one
// transaction. The email only changes, and the old address is told, once the link is opened (see VerifyEmailService), so
// a mistyped address can't lock the user out. Without the password and the notice, a stolen session could move the
// account, and its password resets, to another inbox unnoticed. Takes a context, the signed-in user and request; returns
// the user with the pending email set, ErrWrongPassword, user.ErrEmailTaken, or the database error.
func ChangeEmailService(ctx context.Context, u *auth.UserInfo, req ChangeEmailRequest) (user.User, error) {
	if _, err := checkPassword(ctx, u.UserID, req.CurrentPassword); err != nil {
		return user.User{}, err
	}
	var updated user.User
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		var err error
		if updated, err = dbSetPendingEmail(ctx, tx, u.UserID, req.Email); err != nil {
			return err
		}
		return notification.SendEmailVerificationNotification(ctx, tx, u.UserID, req.Email)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrEmailTaken
	}
	return updated, err
}

// DeleteAccountService checks the password, then deletes the user, with their past bookings and sessions. Upcoming
// bookings must be cancelled first, so none is lost without its refund. Takes a context, the signed-in user and the
// password; returns ErrWrongPassword, ErrUpcomingBookings, or the database error.
func DeleteAccountService(ctx context.Context, u *auth.UserInfo, password string) error {
	if _, err := checkPassword(ctx, u.UserID, password); err != nil {
		return err
	}
	deleted, err := dbDeleteUserWithoutUpcoming(ctx, u.UserID)
	if err == nil && !deleted {
		return ErrUpcomingBookings
	}
	return err
}

// ChangePasswordService checks the current password, saves the new one, revokes all the user's refresh tokens
// and issues fresh tokens for this client, in one transaction. Takes the request context, signed-in user, request and client;
// returns (tokens, nil) for setAuthCookies, ErrWrongPassword, or the error that rolled the transaction back.
func ChangePasswordService(ctx context.Context, u *auth.UserInfo, req ChangePasswordRequest, client clientInfo) (authTokens, error) {
	current, err := checkPassword(ctx, u.UserID, req.CurrentPassword)
	if err != nil {
		return authTokens{}, err
	}
	// Hashed before the transaction, so waiting for an argon2 slot doesn't hold a database connection.
	hashed, err := auth.HashPassword(ctx, req.NewPassword)
	if err != nil {
		return authTokens{}, err
	}

	var tokens authTokens
	err = pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		if err := dbSetPasswordAndRevokeTokens(ctx, tx, u.UserID, hashed); err != nil {
			return err
		}
		tokens, err = issueUserTokens(ctx, tx, u.UserID, current.UserRole, client)
		return err
	})
	return tokens, err
}

// issueUserTokens mints an access + refresh token and saves the refresh row through q (Pool or Tx) tagged with the client's
// IP, user agent and device. The device is client.deviceID, or a new random ID if that is empty.
// Takes the request context, querier, user ID, role and client; returns (tokens, err), with ErrBadToken if signing fails.
// It doesn't set cookies: the handler passes the tokens to setAuthCookies once the row is committed.
func issueUserTokens(ctx context.Context, q db.Querier, userID string, userRole string, client clientInfo) (authTokens, error) {
	deviceID := client.deviceID
	if deviceID == "" {
		deviceID = rand.Text()
	}

	access, refresh, refreshExp, err := auth.MintTokens(userID, userRole)
	if err != nil {
		return authTokens{}, ErrBadToken
	}

	deviceHash, refreshHash := auth.HashToken(deviceID), auth.HashToken(refresh)
	row := RefreshTokenRow{TokenHash: refreshHash, UserID: userID, UserRole: userRole, ExpiresAt: refreshExp, IsRevoked: false, UserAgent: &client.userAgent, IPAddress: &client.ip, DeviceHash: &deviceHash}
	if _, err := dbInsertRefreshToken(ctx, q, row); err != nil {
		return authTokens{}, err
	}
	return authTokens{access: access, refresh: refresh, deviceID: deviceID}, nil
}

// reuseGrace is how long after a refresh token is rotated it can be sent again without counting as stolen: two tabs that
// refresh at once both send it, and the second loses.
const reuseGrace = 30 * time.Second

// RotateRefreshTokenService revokes a refresh token and issues a new access + refresh pair in one transaction, so each token works once.
// A token sent again over reuseGrace after it was rotated means someone else has a copy, so every session the user has is
// revoked, the thief's included. Takes the request context, raw refresh token and client; returns (tokens, nil) for
// setAuthCookies, ErrRefreshExpired if the token is unknown, expired or already used, or the database error. Any error
// rolls back, leaving the old token as it was.
func RotateRefreshTokenService(ctx context.Context, refreshToken string, client clientInfo) (authTokens, error) {
	hash := auth.HashToken(refreshToken)
	var tokens authTokens
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		old, err := dbRevokeRefreshToken(ctx, tx, hash, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRefreshExpired
		}
		if err != nil {
			return err
		}

		tokens, err = issueUserTokens(ctx, tx, old.UserID, old.UserRole, client)
		return err
	})
	// Outside the transaction, which ErrRefreshExpired rolls back.
	if errors.Is(err, ErrRefreshExpired) {
		if userID, rerr := dbRevokeIfReused(ctx, db.Pool, hash, time.Now().Add(-reuseGrace)); rerr != nil {
			log.Printf("refresh token reuse check: %v", rerr)
		} else if userID != "" {
			log.Printf("refresh token reused for user %s: revoked all their sessions", userID)
		}
	}
	return tokens, err
}

// RevokeRefreshTokenService revokes a refresh token. Takes the request context and raw token;
// returns nil if it was revoked or was already invalid, so logout can be repeated safely.
func RevokeRefreshTokenService(ctx context.Context, refreshToken string) error {
	_, err := dbRevokeRefreshToken(ctx, db.Pool, auth.HashToken(refreshToken), false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// LoginUserService checks the email and password, then issues tokens. If the device is new to the user, or the IP is
// on a network and in a country they haven't used (see isKnownIP), it also sends a suspicious-activity notification in the background.
// Takes the request context, LoginRequest and client; returns (tokens, nil) for setAuthCookies, ErrInvalidCredentials for an unknown
// email, an account with no password, or a wrong password, ErrEmailNotVerified once the password checks out but the email
// doesn't, or the database error.
func LoginUserService(ctx context.Context, loginRequest LoginRequest, client clientInfo) (authTokens, error) {
	u, err := dbGetUserPasswordHashFromEmail(ctx, loginRequest.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return authTokens{}, err
	}

	// Unknown emails and accounts with no password still run argon2 (against dummyHash),
	// so response time doesn't reveal which emails are registered.
	hash := dummyHash()
	if u.HashedPassword != nil {
		hash = *u.HashedPassword
	}
	err = auth.VerifyPassword(ctx, loginRequest.Password, hash)
	if u.HashedPassword == nil || errors.Is(err, auth.ErrPasswordMismatch) {
		return authTokens{}, ErrInvalidCredentials
	}
	if err != nil {
		return authTokens{}, err
	}

	// Without email there's no way to verify, so the check waits until email is set up. Each blocked sign-in sends a fresh
	// link, which stands in for a resend button: only someone with the password can ask, and the login limiter caps it.
	if !u.EmailVerified && email.Enabled() {
		if err := SendVerificationEmailService(ctx, u.UserID, loginRequest.Email); err != nil {
			return authTokens{}, err
		}
		return authTokens{}, ErrEmailNotVerified
	}

	// Alert the user when they log in from a device or network they haven't used before.
	// A new device alerts anyway, so the IP history is only checked for a known one.
	known := false
	if client.deviceID != "" {
		if known, err = dbHasDevice(ctx, u.UserID, auth.HashToken(client.deviceID)); err != nil {
			return authTokens{}, err
		}
	}
	if known {
		if known, err = isKnownIP(ctx, u.UserID, client.ip); err != nil {
			return authTokens{}, err
		}
	}

	// Alert before issuing tokens: the password was correct, so warn the user even if the session insert fails.
	if !known {
		notification.SendSuspiciousActivityNotification(ctx, u.UserID, client.ip, client.userAgent)
	}

	tokens, err := issueUserTokens(ctx, db.Pool, u.UserID, u.UserRole, client)
	if err != nil {
		return authTokens{}, err
	}
	return tokens, nil
}

// SendVerificationEmailService queues a link to verify the user's email. The notification consumer makes the token when
// it sends the email, and sends nothing if the email is verified by then. Takes a context, user ID and their email;
// returns the insert error.
func SendVerificationEmailService(ctx context.Context, userID, address string) error {
	return notification.SendEmailVerificationNotification(ctx, db.Pool, userID, address)
}

// VerifyEmailService uses up an emailed link's token, makes its address the user's verified email, tells the old address
// if that changed it, and signs the user in, in one transaction. Takes a context, the raw token and client; returns
// (tokens, nil) for setAuthCookies, ErrVerifyTokenInvalid if the token is unknown, expired, used or for an address the
// user no longer has or wants, user.ErrEmailTaken if another account took a pending address first, or the database error.
func VerifyEmailService(ctx context.Context, token string, client clientInfo) (authTokens, error) {
	var tokens authTokens
	err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		v, err := dbUseVerificationToken(ctx, tx, auth.HashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrVerifyTokenInvalid
		}
		if err != nil {
			return err
		}
		if !strings.EqualFold(v.oldEmail, v.email) {
			if err := notification.SendEmailChangedNotification(ctx, tx, v.userID, v.oldEmail); err != nil {
				return err
			}
		}
		tokens, err = issueUserTokens(ctx, tx, v.userID, v.userRole, client)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "users_email_key" {
		return authTokens{}, user.ErrEmailTaken
	}
	return tokens, err
}

// isKnownIP reports whether the user has been issued a token before on a nearby network or from the same country. Takes a context, user ID and IP; returns (known, err).
func isKnownIP(ctx context.Context, userID string, ip string) (bool, error) {
	seen, err := dbGetSeenIPs(ctx, userID)
	if err != nil {
		return false, err
	}
	return onSeenNetwork(ip, seen) || inSeenCountry(ip, seen, geoip.Country), nil
}

// inSeenCountry reports whether ip is in the same country as any seen IP. Takes the IP, the seen IPs, and a lookup
// that returns an ISO country code; an unknown country ("") never matches, so private IPs fall back to onSeenNetwork.
func inSeenCountry(ip string, seen []string, country func(netip.Addr) string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	want := country(addr.Unmap())
	if want == "" {
		return false
	}
	for _, s := range seen {
		if a, err := netip.ParseAddr(s); err == nil && country(a.Unmap()) == want {
			return true
		}
	}
	return false
}

// onSeenNetwork reports whether ip shares a /24 (IPv4) or /48 (IPv6) with any seen IP,
// so a new address on the same home or office network still counts as known. An unparseable ip matches nothing.
func onSeenNetwork(ip string, seen []string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	network, _ := addr.Prefix(bits)
	for _, s := range seen {
		if a, err := netip.ParseAddr(s); err == nil && network.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}
