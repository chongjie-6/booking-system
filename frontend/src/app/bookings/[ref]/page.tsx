import { useQuery } from "@tanstack/react-query";
import { Link, useLocation, useParams } from "react-router";
import { api, loaded } from "@/lib/api";
import { Steps } from "@/components/Steps";
import { Ticket } from "@/components/Ticket";
import { ticketShowtime, type UserBooking } from "@/lib/data";
import { useTitle } from "@/hooks/title";
import type { Entry } from "@/lib/routes";

// Straight after booking, this tab's history holds the booking. Opened from a link, it's fetched; signed out, it can't be.
export default function Done() {
  const { ref = "" } = useParams();
  const booking = (useLocation().state as Entry | null)?.booking;
  // undefined while loading, null if it couldn't be fetched
  const fetched = loaded(
    useQuery({
      queryKey: [`/bookings/${ref}`],
      queryFn: () => api.get<UserBooking>(`/bookings/${encodeURIComponent(ref)}`),
      enabled: !booking,
    }),
  );
  useTitle("Booking confirmed");

  return (
    <main className="done">
      <Steps at={2} />
      <h1 tabIndex={-1}>Booking confirmed</h1>
      {booking ? (
        <>
          <p>
            {booking.name}, your tickets are on their way to {booking.email}.
            Show reference {booking.ref} at the door.
          </p>
          <Ticket
            showtime={booking.showtime}
            seats={booking.seats}
            totalCents={booking.totalCents}
            bookingRef={booking.ref}
          />
        </>
      ) : fetched ? (
        <>
          <p>Your tickets were emailed to you. Show reference {fetched.ref} at the door.</p>
          <Ticket showtime={ticketShowtime(fetched)} seats={fetched.seats} totalCents={fetched.totalCents} bookingRef={fetched.ref} />
        </>
      ) : fetched === null ? (
        <p>
          Your tickets were emailed to you. Show reference {ref} at the door.
        </p>
      ) : (
        <p className="none" role="status">
          Loading your booking…
        </p>
      )}
      <Link className="primary" to="/">
        Book another film
      </Link>
      <Link className="link" to="/account">
        See all your bookings
      </Link>
    </main>
  );
}
