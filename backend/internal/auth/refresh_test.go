package auth

import (
	"booking-system/pkg/auth"
	"booking-system/pkg/db"
	"context"
	"os"
	"testing"
	"time"
)

// TestRefreshReuse checks that a rotated refresh token sent again after the grace revokes every session the user has,
// while one sent within the grace (two tabs refreshing at once) or one revoked by signing out revokes nothing more.
// Runs only when DATABASE_URL is set; everything happens in a transaction that's rolled back.
func TestRefreshReuse(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db.Connect(ctx)
	db.Migrate()
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	var userID string
	if err := tx.QueryRow(ctx, `INSERT INTO users (first_name, last_name, email) VALUES ('R', 'R', 'r@refresh.test') RETURNING user_id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	token := func(raw string) string {
		t.Helper()
		row := RefreshTokenRow{TokenHash: auth.HashToken(raw), UserID: userID, ExpiresAt: time.Now().Add(time.Hour)}
		if _, err := dbInsertRefreshToken(ctx, tx, row); err != nil {
			t.Fatal(err)
		}
		return row.TokenHash
	}
	rotated, other, signedOut := token("rotated"), token("other"), token("signed out")
	if _, err := dbRevokeRefreshToken(ctx, tx, rotated, true); err != nil {
		t.Fatal(err)
	}
	if _, err := dbRevokeRefreshToken(ctx, tx, signedOut, false); err != nil {
		t.Fatal(err)
	}
	reused := func(hash string, cutoff time.Time) string {
		t.Helper()
		id, err := dbRevokeIfReused(ctx, tx, hash, cutoff)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	otherLive := func() bool {
		t.Helper()
		var revoked bool
		if err := tx.QueryRow(ctx, `SELECT is_revoked FROM refresh_tokens WHERE token_hash = $1`, other).Scan(&revoked); err != nil {
			t.Fatal(err)
		}
		return !revoked
	}

	if id := reused(rotated, time.Now().Add(-reuseGrace)); id != "" || !otherLive() {
		t.Fatalf("rotated token within the grace: reused = %q, other session live = %v; want neither touched", id, otherLive())
	}
	later := time.Now().Add(time.Hour) // as if the grace has passed
	if id := reused(signedOut, later); id != "" || !otherLive() {
		t.Fatalf("signed-out token: reused = %q, other session live = %v; want neither touched", id, otherLive())
	}
	if id := reused(rotated, later); id != userID || otherLive() {
		t.Fatalf("rotated token after the grace: reused = %q, other session live = %v; want the user, and it revoked", id, otherLive())
	}
}
