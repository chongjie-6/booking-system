package auth

import (
	"booking-system/internal/user"
	"booking-system/pkg/db"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// dbSetPasswordAndRevokeTokens saves a new password hash and revokes every live refresh token the user has.
// Takes a context, a Pool or Tx, the user ID and new hash; returns the database error, if any.
func dbSetPasswordAndRevokeTokens(ctx context.Context, q db.Querier, userID string, hash string) error {
	args := pgx.NamedArgs{"user_id": userID, "hash": hash}
	if _, err := q.Exec(ctx, `UPDATE users SET hashed_password = @hash WHERE user_id = @user_id`, args); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE refresh_tokens SET is_revoked = true WHERE user_id = @user_id AND is_revoked = false`, args)
	return err
}

// dbSetPendingEmail saves the address a user wants to change to, replacing any earlier one, unless another account has it.
// Takes a context, a Pool or Tx, the user ID and address; returns the updated user, pgx.ErrNoRows if the address is
// taken, or the database error.
func dbSetPendingEmail(ctx context.Context, q db.Querier, userID, email string) (user.User, error) {
	rows, _ := q.Query(ctx, `
	UPDATE users SET pending_email = @email
	WHERE user_id = @user_id
	AND NOT EXISTS (SELECT 1 FROM users WHERE lower(email) = lower(@email) AND user_id <> @user_id)
	RETURNING *
	`, pgx.NamedArgs{"user_id": userID, "email": email})
	return pgx.CollectOneRow(rows, pgx.RowToStructByName[user.User])
}

// dbDeleteUserWithoutUpcoming deletes a user, and through ON DELETE CASCADE their bookings and tokens, unless they have
// a booking for a showing still to start. Takes a context and user ID; returns whether they were deleted, or the database error.
func dbDeleteUserWithoutUpcoming(ctx context.Context, userID string) (bool, error) {
	tag, err := db.Pool.Exec(ctx, `
	DELETE FROM users u WHERE u.user_id = @user_id AND NOT EXISTS (
		SELECT 1 FROM bookings b JOIN events e USING (event_id) WHERE b.user_id = u.user_id AND e.starts_at > now()
	)
	`, pgx.NamedArgs{"user_id": userID})
	return tag.RowsAffected() == 1, err
}

// dbUseResetToken deletes an unexpired reset token, then the user's other reset tokens, so each emailed link works once
// and a reset retires every older link. Takes a context, a Tx and the token hash; returns the user ID, or pgx.ErrNoRows
// if the token is unknown, expired or used. The DELETE locks the row, so a concurrent reuse matches nothing.
// Expired tokens that are never used are deleted by PruneTokens.
func dbUseResetToken(ctx context.Context, tx pgx.Tx, tokenHash string) (string, error) {
	var userID string
	err := tx.QueryRow(ctx, `
	DELETE FROM password_reset_tokens
	WHERE token_hash = @token_hash AND expires_at > now()
	RETURNING user_id
	`, pgx.NamedArgs{"token_hash": tokenHash}).Scan(&userID)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `DELETE FROM password_reset_tokens WHERE user_id = @user_id`, pgx.NamedArgs{"user_id": userID})
	return userID, err
}

// dbUseVerificationToken deletes an unexpired verification token and, if it was sent to the user's unverified email or
// their pending email (the addresses the consumer sends links to), makes that address their verified email, clears the
// pending one and deletes the user's other verification tokens. Opening a link signs the user in, so each works once.
// Takes a context, a Tx and the token hash; returns the user with the old and new email, pgx.ErrNoRows if the token is
// unknown, expired, used, or for an address that's verified or the user no longer wants, or the database error (23505 on
// users_email_key if another account took the address since it was asked for).
// The DELETE locks the row, so a concurrent reuse matches nothing. Expired tokens that are never used are deleted by PruneTokens.
func dbUseVerificationToken(ctx context.Context, tx pgx.Tx, tokenHash string) (verifiedUser, error) {
	var v verifiedUser
	err := tx.QueryRow(ctx, `
	WITH t AS (
		DELETE FROM email_verification_tokens
		WHERE token_hash = @token_hash AND expires_at > now()
		RETURNING user_id, email
	)
	UPDATE users u SET email = t.email, email_verified = true, pending_email = NULL
	FROM t
	WHERE u.user_id = t.user_id
	AND (lower(t.email) = lower(u.pending_email) OR (lower(t.email) = lower(u.email) AND NOT u.email_verified))
	RETURNING u.user_id, u.user_role, old.email, new.email
	`, pgx.NamedArgs{"token_hash": tokenHash}).Scan(&v.userID, &v.userRole, &v.oldEmail, &v.email)
	if err != nil {
		return v, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM email_verification_tokens WHERE user_id = @user_id`, pgx.NamedArgs{"user_id": v.userID})
	return v, err
}

// dbPruneTokens deletes expired reset and verification tokens, which no link can use any more, and refresh tokens that
// expired over 30 days ago, so no table grows forever. Refresh tokens are kept a month past expiry because dbGetSeenIPs and
// dbHasDevice read them: a user back within a month of their last session still counts as a known IP and device.
func dbPruneTokens() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := db.Pool.Exec(ctx, `DELETE FROM password_reset_tokens WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := db.Pool.Exec(ctx, `DELETE FROM email_verification_tokens WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := db.Pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < now() - interval '30 days'`)
	return err
}

// dbRevokeRefreshToken revokes a still-valid refresh token, marking it rotated if it's being swapped for a new one (see
// dbRevokeIfReused). Takes a context, a Pool or Tx, the token hash and whether it's rotated; returns the old row, or
// pgx.ErrNoRows if it was unknown, expired or already used. The UPDATE locks the row, so a concurrent reuse matches nothing.
func dbRevokeRefreshToken(ctx context.Context, q db.Querier, tokenHash string, rotated bool) (RefreshTokenRow, error) {
	rows, _ := q.Query(ctx, `
	WITH rt AS (
		UPDATE refresh_tokens
		SET is_revoked = true, rotated_at = CASE WHEN @rotated THEN now() END
		WHERE token_hash = @token_hash AND is_revoked = false AND expires_at > now()
		RETURNING token_hash, user_id, expires_at, is_revoked, ip_address, user_agent, device_hash
	)
	SELECT
	rt.token_hash, rt.user_id, u.user_role, rt.expires_at, rt.is_revoked, rt.ip_address, rt.user_agent, rt.device_hash
	FROM rt
	JOIN users u ON u.user_id = rt.user_id
	`, pgx.NamedArgs{
		"token_hash": tokenHash,
		"rotated":    rotated,
	})
	return pgx.CollectOneRow(rows, pgx.RowToStructByName[RefreshTokenRow])
}

// dbRevokeIfReused revokes every live refresh token of the user a token belongs to, if that token was rotated before
// cutoff: sent again after it was swapped for a new one, someone else has a copy. Takes a context, a Pool or Tx, the
// token hash and the cutoff; returns the user's ID, "" if the token wasn't reused, or the database error.
func dbRevokeIfReused(ctx context.Context, q db.Querier, tokenHash string, cutoff time.Time) (string, error) {
	rows, _ := q.Query(ctx, `
	WITH reused AS (
		SELECT user_id FROM refresh_tokens WHERE token_hash = @token_hash AND rotated_at < @cutoff
	), revoked AS (
		UPDATE refresh_tokens rt SET is_revoked = true FROM reused WHERE rt.user_id = reused.user_id AND NOT rt.is_revoked
	)
	SELECT user_id FROM reused
	`, pgx.NamedArgs{"token_hash": tokenHash, "cutoff": cutoff})
	userID, err := pgx.CollectOneRow(rows, pgx.RowTo[string])
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

// dbInsertRefreshToken saves a new refresh token row. Takes a context, a Pool or Tx, and the row;
// returns the saved row (with the user's role) or the database error.
func dbInsertRefreshToken(ctx context.Context, q db.Querier, refreshToken RefreshTokenRow) (RefreshTokenRow, error) {
	rows, _ := q.Query(ctx, `
	WITH rt AS (
		INSERT INTO
		refresh_tokens(user_id, token_hash, expires_at, is_revoked, ip_address, user_agent, device_hash)
		VALUES (@user_id, @token_hash, @expires_at, @is_revoked, @ip_address, @user_agent, @device_hash)
		RETURNING token_hash, user_id, expires_at, is_revoked, ip_address, user_agent, device_hash
	)
	SELECT
	rt.token_hash, rt.user_id, u.user_role, rt.expires_at, rt.is_revoked, rt.ip_address, rt.user_agent, rt.device_hash
	FROM rt
	JOIN users u ON u.user_id = rt.user_id
	`, pgx.NamedArgs{
		"user_id":     refreshToken.UserID,
		"token_hash":  refreshToken.TokenHash,
		"expires_at":  refreshToken.ExpiresAt,
		"is_revoked":  refreshToken.IsRevoked,
		"ip_address":  refreshToken.IPAddress,
		"user_agent":  refreshToken.UserAgent,
		"device_hash": refreshToken.DeviceHash,
	})
	return pgx.CollectOneRow(rows, pgx.RowToStructByName[RefreshTokenRow])
}

// dbGetUserPasswordHashFromEmail fetches a user's ID, role, password hash and whether their email is verified, by email,
// ignoring case. Takes a context and email; returns a User with only those fields set, a nil hash if no password is set,
// or pgx.ErrNoRows if no user has that email.
func dbGetUserPasswordHashFromEmail(ctx context.Context, email string) (user.User, error) {
	rows, _ := db.Pool.Query(ctx, `
	SELECT
	user_id, user_role, hashed_password, email_verified
	FROM users
	WHERE lower(email) = lower(@email)
	`, pgx.NamedArgs{
		"email": email,
	})
	return pgx.CollectOneRow(rows, pgx.RowToStructByNameLax[user.User])
}

// dbGetSeenIPs lists every distinct IP the user has been issued a refresh token from.
// Takes a context and user ID; returns the IPs, or the database error.
func dbGetSeenIPs(ctx context.Context, userID string) ([]string, error) {
	rows, _ := db.Pool.Query(ctx, `
	SELECT DISTINCT ip_address
	FROM refresh_tokens
	WHERE user_id = @user_id AND ip_address IS NOT NULL
	`, pgx.NamedArgs{
		"user_id": userID,
	})
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// dbHasDevice reports whether the device has been issued a refresh token.
// Takes a context, user ID and device hash (HashToken of the device_id cookie); returns whether it was seen, or the database error.
func dbHasDevice(ctx context.Context, userID string, deviceHash string) (bool, error) {
	var seen bool
	err := db.Pool.QueryRow(ctx, `
	SELECT EXISTS (
		SELECT 1 FROM refresh_tokens
		WHERE user_id = @user_id AND device_hash = @device_hash
	)
	`, pgx.NamedArgs{
		"user_id":     userID,
		"device_hash": deviceHash,
	}).Scan(&seen)
	return seen, err
}
