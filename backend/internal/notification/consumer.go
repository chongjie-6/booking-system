package notification

import (
	"booking-system/pkg/email"
	"booking-system/pkg/mq"
	"context"
)

// Consume sends the notification for each event on the notifications topic until ctx is cancelled.
// Run it in its own goroutine and wait for it before exiting. Takes the shutdown context; returns nothing.
func Consume(ctx context.Context) {
	handlers := map[string]mq.Handler{
		suspiciousActivity: sendSuspiciousActivityEmail,
		passwordReset:      sendPasswordResetEmail,
		bookingConfirmed:   sendBookingConfirmedEmail,
		showingCancelled:   sendShowingCancelledEmail,
		emailChanged:       sendEmailChangedEmail,
		emailVerification:  sendEmailVerificationEmail,
	}
	// Without email there's nothing to send, so events are dropped rather than retried into the dead-letter topic, and no
	// reset or verification tokens are made for links that never go out. They're still read, so they don't all go out once email is set up.
	if !email.Enabled() {
		for t := range handlers {
			handlers[t] = func(context.Context, string, []byte) error { return nil }
		}
	}
	mq.Consume(ctx, "notification", mq.NotificationsTopic, handlers)
}
