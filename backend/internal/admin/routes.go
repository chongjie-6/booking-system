package admin

import (
	"booking-system/pkg/middleware"
	"net/http"
)

// Routes mounts the staff endpoints for managing films, showings, formats, ticket types and seat surcharges; cinemas,
// their hours, format prices, screens, and the screens' seats and formats; who is staff; and checking bookings in at
// the door. All need an admin's access token. Takes the mux; returns nothing.
func Routes(r *http.ServeMux) {
	r.HandleFunc("GET /admin/movies", middleware.Admin(ListMovies))
	r.HandleFunc("POST /admin/movies", middleware.Admin(CreateMovie))
	r.HandleFunc("PUT /admin/movies/{id}", middleware.Admin(UpdateMovie))
	r.HandleFunc("DELETE /admin/movies/{id}", middleware.Admin(DeleteMovie))
	r.HandleFunc("GET /admin/rooms", middleware.Admin(ListRooms))
	r.HandleFunc("GET /admin/formats", middleware.Admin(ListFormats))
	r.HandleFunc("POST /admin/formats", middleware.Admin(CreateFormat))
	r.HandleFunc("PUT /admin/formats/{id}", middleware.Admin(UpdateFormat))
	r.HandleFunc("DELETE /admin/formats/{id}", middleware.Admin(DeleteFormat))
	r.HandleFunc("POST /admin/ticket-types", middleware.Admin(CreateTicketType))
	r.HandleFunc("PUT /admin/ticket-types/{id}", middleware.Admin(UpdateTicketType))
	r.HandleFunc("DELETE /admin/ticket-types/{id}", middleware.Admin(DeleteTicketType))
	r.HandleFunc("GET /admin/surcharges", middleware.Admin(ListSurcharges))
	r.HandleFunc("PUT /admin/surcharges/{type}", middleware.Admin(UpdateSurcharge))
	r.HandleFunc("POST /admin/events", middleware.Admin(CreateEvent))
	r.HandleFunc("PUT /admin/events/{id}", middleware.Admin(UpdateEvent))
	r.HandleFunc("DELETE /admin/events/{id}", middleware.Admin(DeleteEvent))
	r.HandleFunc("GET /admin/cinemas", middleware.Admin(ListCinemas))
	r.HandleFunc("POST /admin/cinemas", middleware.Admin(CreateCinema))
	r.HandleFunc("PUT /admin/cinemas/{id}", middleware.Admin(UpdateCinema))
	r.HandleFunc("DELETE /admin/cinemas/{id}", middleware.Admin(DeleteCinema))
	r.HandleFunc("PUT /admin/cinemas/{id}/hours", middleware.Admin(SetHours))
	r.HandleFunc("PUT /admin/cinemas/{id}/exceptions/{day}", middleware.Admin(SetException))
	r.HandleFunc("DELETE /admin/cinemas/{id}/exceptions/{day}", middleware.Admin(DeleteException))
	r.HandleFunc("PUT /admin/cinemas/{id}/prices/{format}", middleware.Admin(SetPrice))
	r.HandleFunc("DELETE /admin/cinemas/{id}/prices/{format}", middleware.Admin(DeletePrice))
	r.HandleFunc("POST /admin/rooms", middleware.Admin(CreateRoom))
	r.HandleFunc("PUT /admin/rooms/{id}", middleware.Admin(RenameRoom))
	r.HandleFunc("DELETE /admin/rooms/{id}", middleware.Admin(DeleteRoom))
	r.HandleFunc("GET /admin/rooms/{id}/seats", middleware.Admin(ListSeats))
	r.HandleFunc("PUT /admin/rooms/{id}/seats", middleware.Admin(SetSeats))
	r.HandleFunc("PUT /admin/rooms/{id}/formats", middleware.Admin(SetRoomFormats))
	r.HandleFunc("GET /admin/staff", middleware.Admin(ListStaff))
	r.HandleFunc("PUT /admin/staff", middleware.Admin(AddStaff))
	r.HandleFunc("DELETE /admin/staff/{id}", middleware.Admin(RemoveStaff))
	r.HandleFunc("GET /admin/bookings", middleware.Admin(FindBookings))
	r.HandleFunc("POST /admin/bookings/{id}/check-in", middleware.Admin(CheckIn))
}
