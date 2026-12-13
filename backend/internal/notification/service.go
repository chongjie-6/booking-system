package notification

import (
	"booking-system/internal/outbox"
	"booking-system/internal/user"
	"booking-system/pkg/auth"
	"booking-system/pkg/db"
	"booking-system/pkg/email"
	"booking-system/pkg/mq"
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"os"
	"strings"
	"time"
)

const (
	suspiciousActivity = "suspiciousActivity"
	passwordReset      = "passwordReset"
	bookingConfirmed   = "bookingConfirmed"
	showingCancelled   = "showingCancelled"
	emailChanged       = "emailChanged"
	emailVerification  = "emailVerification"
)

// resetTTL is how long a password reset link works, counted from when the email is sent.
const resetTTL = time.Hour

// verifyTTL is how long an email verification link works, counted from when the email is sent.
const verifyTTL = 24 * time.Hour

// templateFS holds the email bodies, embedded in the binary so the templates folder isn't needed at runtime.
//
//go:embed templates/*.html
var templateFS embed.FS

// templates are the parsed email bodies, looked up by file name. Parsed once at startup; a broken template panics here, not mid-send.
// html/template escapes every value, so attacker-controlled input like the user agent can't inject markup or links into the email.
var templates = template.Must(template.ParseFS(templateFS, "templates/*.html"))

// SendSuspiciousActivityNotification saves an alert event to the outbox for Debezium to send to Kafka.
// Logs and drops it if the insert fails, so a database error never fails the login.
func SendSuspiciousActivityNotification(ctx context.Context, userID string, ip string, userAgent string) {
	e := event{Type: suspiciousActivity, UserID: userID, IP: ip, UserAgent: userAgent}
	if err := outbox.Enqueue(ctx, db.Pool, mq.NotificationsTopic, userID, e); err != nil {
		log.Printf("suspicious activity notification for %s: %v", userID, err)
	}
}

// SendPasswordResetNotification saves a password reset event to the outbox for Debezium to send to Kafka.
// Takes a context and user ID; returns the insert error, if any.
func SendPasswordResetNotification(ctx context.Context, userID string) error {
	return outbox.Enqueue(ctx, db.Pool, mq.NotificationsTopic, userID, event{Type: passwordReset, UserID: userID})
}

// SendBookingConfirmedNotification saves a booking confirmation event to the outbox. Pass the booking's transaction so the
// email is only sent if the booking commits. Takes a context, querier, user ID, booking ID and its reference; returns the insert error.
func SendBookingConfirmedNotification(ctx context.Context, q db.Querier, userID, bookingID, ref string) error {
	return outbox.Enqueue(ctx, q, mq.NotificationsTopic, userID, event{Type: bookingConfirmed, UserID: userID, BookingID: bookingID, Ref: ref})
}

// SendShowingCancelledNotification saves a showing-cancelled event, carrying the booking's ticket, to the outbox. Pass
// the transaction that deletes the booking, before the delete, since the email goes out after the booking is gone.
// Takes a context, querier, user ID, booking ID and its reference; returns the lookup or insert error.
func SendShowingCancelledNotification(ctx context.Context, q db.Querier, userID, bookingID, ref string) error {
	t, err := dbGetTicket(ctx, q, bookingID)
	if err != nil {
		return err
	}
	return outbox.Enqueue(ctx, q, mq.NotificationsTopic, userID, event{Type: showingCancelled, UserID: userID, BookingID: bookingID, Ref: ref, Ticket: &t})
}

// SendEmailChangedNotification saves an event to tell the old address that the account's email changed. Pass the
// transaction that changes it. Takes a context, querier, user ID and the old address; returns the insert error.
func SendEmailChangedNotification(ctx context.Context, q db.Querier, userID, oldEmail string) error {
	return outbox.Enqueue(ctx, q, mq.NotificationsTopic, userID, event{Type: emailChanged, UserID: userID, Email: oldEmail})
}

// SendEmailVerificationNotification saves an event to send a verification link to the user's email, or the pending
// email they're changing to. Pass the transaction that sets it, so the email is only sent if it commits. Takes a
// context, querier, user ID and the address; returns the insert error.
func SendEmailVerificationNotification(ctx context.Context, q db.Querier, userID, address string) error {
	return outbox.Enqueue(ctx, q, mq.NotificationsTopic, userID, event{Type: emailVerification, UserID: userID, Email: address})
}

// ticketData is what the booking emails' templates show.
type ticketData struct {
	FirstName, Ref string
	ticket
	Total string
	QR    string // the URL of the ref's QR code
}

func newTicketData(firstName, ref string, t ticket) ticketData {
	total := fmt.Sprintf("$%d.%02d", t.TotalCents/100, t.TotalCents%100)
	return ticketData{firstName, ref, t, total, os.Getenv("ALLOWED_ORIGINS") + "/bookings/" + ref + "/qr"}
}

// sendBookingConfirmedEmail emails the user their tickets: film, time, cinema and screen, format, seats, total and
// reference. Takes a context and the event's JSON; returns the decode, lookup, template or send error.
func sendBookingConfirmedEmail(ctx context.Context, eventID string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	t, err := dbGetTicket(ctx, db.Pool, e.BookingID)
	if err != nil {
		return err
	}
	var body strings.Builder
	if err := templates.ExecuteTemplate(&body, "booking_confirmed.html", newTicketData(u.FirstName, e.Ref, t)); err != nil {
		return err
	}
	return email.Send(ctx, eventID, u.Email, "Your tickets for "+t.Title, body.String())
}

// sendShowingCancelledEmail tells the user staff cancelled their showing and refunded them, from the ticket in the event.
// Takes a context and the event's JSON; returns the decode, user lookup, template or send error.
func sendShowingCancelledEmail(ctx context.Context, eventID string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	if e.Ticket == nil {
		return fmt.Errorf("showing cancelled event for %s has no ticket", e.BookingID)
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	var body strings.Builder
	if err := templates.ExecuteTemplate(&body, "showing_cancelled.html", newTicketData(u.FirstName, e.Ref, *e.Ticket)); err != nil {
		return err
	}
	return email.Send(ctx, eventID, u.Email, "Your session of "+e.Ticket.Title+" is cancelled", body.String())
}

// sendEmailChangedEmail tells the old address that the account now uses another, so a hijacked account doesn't go
// unnoticed. Takes a context and the event's JSON; returns the decode, user lookup, template or send error.
func sendEmailChangedEmail(ctx context.Context, eventID string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	var body strings.Builder
	data := struct{ FirstName, NewEmail string }{u.FirstName, u.Email}
	if err := templates.ExecuteTemplate(&body, "email_changed.html", data); err != nil {
		return err
	}
	return email.Send(ctx, eventID, e.Email, "Your email address was changed", body.String())
}

// sendPasswordResetEmail makes a reset token and emails the user a link to the frontend with it.
// The token is made here rather than when the event is queued, so the raw token never sits in the outbox or Kafka.
// A retry makes another token; any of them works until one is used. Takes a context and the event's JSON;
// returns the decode, user lookup, insert, template or send error.
func sendPasswordResetEmail(ctx context.Context, _ string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	token := rand.Text()
	if err := dbInsertResetToken(ctx, auth.HashToken(token), u.UserID, time.Now().Add(resetTTL)); err != nil {
		return err
	}
	// ALLOWED_ORIGINS is the one frontend origin. The token goes in the fragment, which browsers never send to a server.
	data := struct{ FirstName, Link string }{u.FirstName, os.Getenv("ALLOWED_ORIGINS") + "/#reset=" + token}
	var body strings.Builder
	if err := templates.ExecuteTemplate(&body, "password_reset.html", data); err != nil {
		return err
	}
	// No idempotency key: a retry's new token changes the body, which Resend refuses under a reused key. A repeat
	// email only means a second link that also works.
	return email.Send(ctx, "", u.Email, "Reset your password", body.String())
}

// sendEmailVerificationEmail makes a verification token and emails a link to the frontend with it to the event's address.
// Like the reset token, it's made here so the raw token never sits in the outbox or Kafka, and a retry makes another.
// Takes a context and the event's JSON; returns the decode, user lookup, insert, template or send error.
func sendEmailVerificationEmail(ctx context.Context, _ string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	// Send only to the user's unverified email or their pending one, as the user now has it; a link to anything else
	// couldn't be used, e.g. once a link opened since this was queued verified it, or a newer change replaced it.
	var to string
	switch {
	case strings.EqualFold(e.Email, u.Email) && !u.EmailVerified:
		to = u.Email
	case u.PendingEmail != nil && strings.EqualFold(e.Email, *u.PendingEmail):
		to = *u.PendingEmail
	default:
		return nil
	}
	token := rand.Text()
	if err := dbInsertVerificationToken(ctx, auth.HashToken(token), u.UserID, to, time.Now().Add(verifyTTL)); err != nil {
		return err
	}
	// The token goes in the fragment, like the reset link's, so it never reaches a server log.
	data := struct{ FirstName, Link string }{u.FirstName, os.Getenv("ALLOWED_ORIGINS") + "/#verify=" + token}
	var body strings.Builder
	if err := templates.ExecuteTemplate(&body, "email_verification.html", data); err != nil {
		return err
	}
	// No idempotency key, as for the reset email: each retry's token changes the body.
	return email.Send(ctx, "", to, "Verify your email address", body.String())
}

// sendSuspiciousActivityEmail emails the user about a login from a new device or network.
// Takes a context and the event's JSON; returns the decode, user lookup or send error.
func sendSuspiciousActivityEmail(ctx context.Context, eventID string, b []byte) error {
	var e event
	if err := json.Unmarshal(b, &e); err != nil {
		return err
	}
	u, err := user.GetUserService(ctx, e.UserID)
	if err != nil {
		return err
	}
	var body strings.Builder
	data := struct{ FirstName, IP, Device string }{u.FirstName, e.IP, e.UserAgent}
	if err := templates.ExecuteTemplate(&body, "suspicious_activity.html", data); err != nil {
		return err
	}
	return email.Send(ctx, eventID, u.Email, "New login to your account", body.String())
}
