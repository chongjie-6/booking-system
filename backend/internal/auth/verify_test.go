package auth

import (
	"booking-system/pkg/auth"
	"booking-system/pkg/db"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TestVerifyEmail checks a verification link only works unexpired, once (opening one signs in, and retires the user's
// other links), and for the user's unverified email or the address they're changing to. A change leaves the sign-in
// email alone until its link is opened, a newer change replaces an older one, and an address another account has is
// refused when asked for and when the link is opened.
// Runs only when DATABASE_URL is set; everything happens in a transaction that's rolled back.
func TestVerifyEmail(t *testing.T) {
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

	newUser := func(email string) string {
		t.Helper()
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO users (first_name, last_name, email) VALUES ('V', 'V', $1) RETURNING user_id`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	userID := newUser("a@verify.test")
	newUser("taken@verify.test")
	token := func(raw, email string, expires time.Duration) string {
		t.Helper()
		if _, err := tx.Exec(ctx, `INSERT INTO email_verification_tokens (token_hash, user_id, email, expires_at) VALUES ($1, $2, $3, $4)`,
			auth.HashToken(raw), userID, email, time.Now().Add(expires)); err != nil {
			t.Fatal(err)
		}
		return auth.HashToken(raw)
	}
	use := func(hash string) (verifiedUser, bool) {
		t.Helper()
		v, err := dbUseVerificationToken(ctx, tx, hash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return v, err == nil && v.userID == userID
	}
	state := func() (email string, verified bool, pending *string) {
		t.Helper()
		if err := tx.QueryRow(ctx, `SELECT email, email_verified, pending_email FROM users WHERE user_id = $1`, userID).Scan(&email, &verified, &pending); err != nil {
			t.Fatal(err)
		}
		return
	}
	changeTo := func(email string) error {
		t.Helper()
		_, err := dbSetPendingEmail(ctx, tx, userID, email)
		return err
	}

	if _, verified, _ := state(); verified {
		t.Fatal("a new account starts verified")
	}
	expired := token("expired", "a@verify.test", -time.Minute)
	first, second := token("first", "a@verify.test", time.Hour), token("second", "a@verify.test", time.Hour)
	if _, ok := use(auth.HashToken("unknown")); ok {
		t.Fatal("an unknown token verified the email")
	}
	if _, ok := use(expired); ok {
		t.Fatal("an expired token verified the email")
	}
	if _, ok := use(first); !ok {
		t.Fatal("a valid token didn't verify the email")
	}
	if _, verified, _ := state(); !verified {
		t.Fatal("using a valid token left the email unverified")
	}
	if _, ok := use(first); ok {
		t.Fatal("a link worked twice; each signs in, so it must work once")
	}
	if _, ok := use(second); ok {
		t.Fatal("another link worked after one was used")
	}
	if _, ok := use(token("late", "a@verify.test", time.Hour)); ok {
		t.Fatal("a link to an already verified email signed in")
	}

	if err := changeTo("TAKEN@verify.test"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("asking for another account's email = %v, want pgx.ErrNoRows", err)
	}
	if err := changeTo("typo@verify.test"); err != nil {
		t.Fatal(err)
	}
	typo := token("typo", "typo@verify.test", time.Hour)
	if err := changeTo("b@verify.test"); err != nil {
		t.Fatal(err)
	}
	if email, verified, pending := state(); email != "a@verify.test" || !verified || pending == nil || *pending != "b@verify.test" {
		t.Fatalf("after asking for a change, state = %s, %v, %v; want the old email still verified, b@ pending", email, verified, pending)
	}
	if _, ok := use(typo); ok {
		t.Fatal("a link to a replaced pending address worked")
	}
	if v, ok := use(token("b", "b@verify.test", time.Hour)); !ok || v.oldEmail != "a@verify.test" || v.email != "b@verify.test" {
		t.Fatalf("the pending address's link = %+v, %v; want a change from a@ to b@", v, ok)
	}
	if email, verified, pending := state(); email != "b@verify.test" || !verified || pending != nil {
		t.Fatalf("after the link, state = %s, %v, %v; want b@ verified, nothing pending", email, verified, pending)
	}

	// Last, since the unique violation aborts the transaction.
	if err := changeTo("late@verify.test"); err != nil {
		t.Fatal(err)
	}
	late := token("late-taken", "late@verify.test", time.Hour)
	newUser("late@verify.test")
	_, err = dbUseVerificationToken(ctx, tx, late)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "users_email_key" {
		t.Fatalf("a link to an address another account took since = %v, want a users_email_key violation", err)
	}
}
