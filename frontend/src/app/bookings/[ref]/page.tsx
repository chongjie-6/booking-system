import { useQuery } from "@tanstack/react-query";
import { Link, useLocation, useParams } from "react-router";
import { api, ApiError } from "@/lib/api";
import { Still, TmdbCredit } from "@/components/Poster";
import { Steps } from "@/components/Steps";
import { Ticket } from "@/components/Ticket";
import { ticketShowtime, type UserBooking } from "@/lib/data";
import { useTitle } from "@/hooks/title";
import { useUser } from "@/hooks/user";
import type { Entry } from "@/lib/routes";

// Straight after booking, this tab's history holds the booking. Opened from a link, it's fetched. History outlives
// signing out, so either way it only shows to the person who booked.
export default function Done() {
  const { ref = "" } = useParams();
  const { user, isSignedOut } = useUser();
  const made = (useLocation().state as Entry | null)?.booking;
  const booking = made && made.email === user?.email ? made : undefined;
  const { data: fetched, error } = useQuery({
    queryKey: [`/bookings/${ref}`, user?.userID],
    queryFn: () => api.get<UserBooking>(`/bookings/${encodeURIComponent(ref)}`),
    enabled: !!user && !booking,
  });
  const still = booking ? booking.showtime.movie.backdropPath : fetched?.backdropPath;
  const missing = isSignedOut || (error instanceof ApiError && error.status === 404);
  useTitle(missing ? "Booking not found" : "Booking confirmed");

  if (missing)
    return (
      <main>
        <h1 tabIndex={-1}>Booking not found</h1>
        <p className="none">
          If it's yours, sign in to the account you booked with.{" "}
          <Link className="link" to="/">
            See what's showing
          </Link>
        </p>
      </main>
    );

  return (
    <main className="done">
      <Steps at={3} />
      <h1 tabIndex={-1}>Booking confirmed</h1>
      {booking ? (
        <>
          <p>
            {booking.name}, your tickets are on their way to {booking.email}.
            Show the code on your ticket, or reference {booking.ref}, at the door.
          </p>
          <Still path={booking.showtime.movie.backdropPath} />
          <Ticket
            showtime={booking.showtime}
            seats={booking.seats}
            tickets={booking.tickets}
            totalCents={booking.totalCents}
            bookingRef={booking.ref}
          />
        </>
      ) : fetched ? (
        <>
          <p>
            Your tickets were emailed to you. Show the code on your ticket, or reference {fetched.ref}, at the door.
          </p>
          <Still path={fetched.backdropPath} />
          <Ticket
            showtime={ticketShowtime(fetched)}
            seats={fetched.seats}
            tickets={fetched.tickets}
            totalCents={fetched.totalCents}
            bookingRef={fetched.ref}
          />
        </>
      ) : error ? (
        <p>
          Your tickets were emailed to you. Show reference {ref} at the door.
        </p>
      ) : (
        <p className="none" role="status">
          Loading your booking…
        </p>
      )}
      <div className="next">
        <Link className="primary" to="/">
          Book another film
        </Link>
        <Link className="secondary" to="/account">
          See all your bookings
        </Link>
      </div>
      {still && <TmdbCredit />}
    </main>
  );
}
