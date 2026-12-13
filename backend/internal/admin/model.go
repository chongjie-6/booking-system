package admin

import (
	"booking-system/pkg/response"
	"net/http"
)

var (
	// Shown to staff as is, so they're full sentences.
	errNoMovie       = response.NewError(http.StatusNotFound, "That film doesn't exist.")
	errNoEvent       = response.NewError(http.StatusNotFound, "That showing doesn't exist.")
	errBadRef        = response.NewError(http.StatusBadRequest, "That film, screen or format doesn't exist.")
	errPast          = response.NewError(http.StatusBadRequest, "Showings must start in the future.")
	errHasBookings   = response.NewError(http.StatusConflict, "This showing has bookings, so it can't be changed. Delete it to cancel it and refund them.")
	errClosed        = response.NewError(http.StatusConflict, "That cinema is closed then, or the film would run past closing time.")
	errRefundsFailed = response.NewError(http.StatusBadGateway, "Some bookings couldn't be refunded just now, so the showing is still on. Try again; those already refunded stay cancelled.")
	errNoBooking     = response.NewError(http.StatusNotFound, "That booking doesn't exist.")
	errCheckedIn     = response.NewError(http.StatusConflict, "That booking is already checked in.")
	errHasShowings   = response.NewError(http.StatusConflict, "This film still has showings. Delete them first.")
	errOverlap       = response.NewError(http.StatusConflict, "That screen is showing another film then.")
	errRuntimeClash  = response.NewError(http.StatusConflict, "At that runtime, some of this film's showings would run into the next one or past closing. Move or delete them first.")
	errTMDBIDInUse   = response.NewError(http.StatusConflict, "Another film already has that TMDB ID.")
	errNoFormat      = response.NewError(http.StatusNotFound, "That format doesn't exist.")
	errFormatInUse   = response.NewError(http.StatusConflict, "Showings use this format, so it can't be deleted.")
	errFormatName    = response.NewError(http.StatusConflict, "Another format already has that name.")
	errNoTicketType  = response.NewError(http.StatusNotFound, "That ticket type doesn't exist.")
	errTicketName    = response.NewError(http.StatusConflict, "Another ticket type already has that name.")
	errLastTicket    = response.NewError(http.StatusConflict, "This is the only ticket type left, and every seat is sold as one. Add another first.")
	errNoSeatType    = response.NewError(http.StatusNotFound, "That seat type doesn't exist.")

	errNoCinema    = response.NewError(http.StatusNotFound, "That cinema doesn't exist.")
	errBadCinema   = response.NewError(http.StatusBadRequest, "That cinema doesn't exist.")
	errCinemaName  = response.NewError(http.StatusConflict, "Another cinema already has that name.")
	errTimeZone    = response.NewError(http.StatusBadRequest, "That time zone isn't known. Choose one from the list, like Australia/Perth.")
	errHasScreens  = response.NewError(http.StatusConflict, "This cinema still has screens. Delete them first.")
	errDayTwice    = response.NewError(http.StatusBadRequest, "Each day can only have one set of hours.")
	errSameTime    = response.NewError(http.StatusBadRequest, "A cinema can't open and close at the same time.")
	errHalfHours   = response.NewError(http.StatusBadRequest, "Give both an opening and a closing time, or neither to close all day.")
	errBadDay      = response.NewError(http.StatusBadRequest, "That isn't a date.")
	errNoException = response.NewError(http.StatusNotFound, "There are no special hours for that day.")
	errNoRoom      = response.NewError(http.StatusNotFound, "That screen doesn't exist.")
	errRoomName    = response.NewError(http.StatusConflict, "That cinema already has a screen with that name.")
	errRoomUsed    = response.NewError(http.StatusConflict, "This screen has had showings, so it can't be deleted.")
	errSeatSold    = response.NewError(http.StatusConflict, "Seats are numbered from the left, so a row can't have fewer seats than its highest sold seat number. Add seats back, or set up a new screen.")
	errSeatTwice   = response.NewError(http.StatusBadRequest, "A seat is in the layout twice.")
	errNoAccount   = response.NewError(http.StatusNotFound, "There's no account with that email.")
	errNotStaff    = response.NewError(http.StatusNotFound, "That person isn't staff.")
	errRemoveSelf  = response.NewError(http.StatusConflict, "You can't remove yourself from staff. Ask another staff member to.")
)
