package resource

import "net/http"

// Routes mounts the public catalog endpoints: cinemas, movies with their showings, and each showing's seats. Takes the mux; returns nothing.
func Routes(r *http.ServeMux) {
	r.HandleFunc("GET /cinemas", ListCinemas)
	r.HandleFunc("GET /movies", ListMovies)
	r.HandleFunc("GET /movies/coming-soon", ComingSoon)
	r.HandleFunc("GET /events/{id}/seats", ListSeats)
}
