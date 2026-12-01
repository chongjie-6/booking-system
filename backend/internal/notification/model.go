package notification

// event is a message on the notifications topic. Type picks the notification; the other fields are its details.
type event struct {
	Type      string  `json:"type"`
	UserID    string  `json:"userID"`
	IP        string  `json:"ip"`
	UserAgent string  `json:"userAgent"`
	BookingID string  `json:"bookingID"`
	Ref       string  `json:"ref"`
	Ticket    *ticket `json:"ticket,omitempty"` // showingCancelled: the booking, which is deleted by the time the email goes
}
