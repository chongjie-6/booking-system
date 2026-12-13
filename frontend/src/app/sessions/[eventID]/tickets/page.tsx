import { useLocation, useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Entry } from "@/lib/routes";
import { useBack } from "@/hooks/back";
import { Steps } from "@/components/Steps";
import {
  formatDay,
  formatTime,
  money,
  seatLabel,
  ticketCents,
  ticketSummary,
  total,
  typesFor,
  type ChosenSeat,
  type Showtime,
  type TicketType,
} from "@/lib/data";

// How many of each ticket type. Which seat gets which doesn't matter: a type takes the same off any seat's price.
export default function Tickets({ showtime, seats }: { showtime: Showtime; seats: ChosenSeat[] }) {
  const location = useLocation();
  const navigate = useNavigate();
  const back = useBack();
  const { isPending, data, refetch } = useQuery({
    queryKey: ["/ticket-types"],
    queryFn: ({ signal }) => api.get<TicketType[]>("/ticket-types", signal),
  });
  const types = typesFor(showtime.movie.rating, data ?? []);
  const entry = location.state as Entry;
  const counts = entry.counts ?? {};
  const count = (t: TicketType) => counts[t.ticketTypeID] ?? 0;
  const change = (t: TicketType, by: number) =>
    navigate(location, { replace: true, state: { ...entry, counts: { ...counts, [t.ticketTypeID]: count(t) + by } } });
  // The seats take the tickets in order. Only types still sold count, so one deleted since frees its seats.
  const tickets = types.flatMap((t) => Array<TicketType>(count(t)).fill(t));
  const booked = seats.slice(0, tickets.length).map((s, i) => ({ ...s, ticket: tickets[i] }));
  const left = seats.length - booked.length;

  // Seats can differ in price, e.g. premium ones, so a type's price can be a range.
  function price(t: TicketType) {
    const cents = seats.map((s) => ticketCents(s, t));
    const [low, high] = [Math.min(...cents), Math.max(...cents)].map((c) => money.format(c / 100));
    return low === high ? low : `${low} to ${high}`;
  }

  return (
    <main>
      <button className="back" onClick={() => back(`/sessions/${showtime.id}`)}>
        Change seats
      </button>
      <Steps at={1} />
      <h1 tabIndex={-1}>Who's coming?</h1>
      <p className="meta">
        <span>{showtime.movie.title}</span>
        <span>
          {formatDay(showtime.start, showtime.timeZone)}, {formatTime(showtime.start, showtime.timeZone)}
        </span>
        <span>
          {showtime.cinema} · {showtime.room}
        </span>
      </p>

      {isPending && (
        <p className="none" role="status">
          Loading tickets…
        </p>
      )}
      {!isPending && !data && (
        <p className="error" role="alert">
          Couldn't load the tickets.{" "}
          <button className="link" onClick={() => refetch()}>
            Try again
          </button>
        </p>
      )}

      {data && (
        <section className="tickets">
          <ul className="ticket-types">
            {types.map((t) => (
              <li key={t.ticketTypeID}>
                <span>
                  <strong>{t.name}</strong>
                  {t.note && <span className="rule">{t.note}</span>}
                </span>
                <span className="price">{price(t)}</span>
                <span className="count">
                  <button
                    className="secondary"
                    aria-label={`One fewer ${t.name}`}
                    disabled={!count(t)}
                    onClick={() => change(t, -1)}
                  >
                    −
                  </button>
                  <output>{count(t)}</output>
                  <button
                    className="secondary"
                    aria-label={`One more ${t.name}`}
                    disabled={!left}
                    onClick={() => change(t, 1)}
                  >
                    +
                  </button>
                </span>
              </li>
            ))}
          </ul>
          {types.length < data.length && (
            <p className="rule">This film is {showtime.movie.rating}, so there are no tickets for under-18s.</p>
          )}
          <p className="rule">Bring proof of age or concession. We check it at the door.</p>
        </section>
      )}

      <footer className="tray">
        <div aria-live="polite">
          <p>
            {seats.length} {seats.length === 1 ? "seat" : "seats"}: {seats.map(seatLabel).join(", ")}
          </p>
          {booked.length > 0 && <p>{ticketSummary(booked)}</p>}
          {left > 0 && (
            <p className="hint">
              {left} {left === 1 ? "seat still needs a ticket" : "seats still need tickets"}.
            </p>
          )}
        </div>
        <strong className="total">{total(booked)}</strong>
        <button
          className="primary"
          disabled={left > 0}
          onClick={() => navigate(`/sessions/${showtime.id}/checkout`, { state: { pushed: true, seats: booked } })}
        >
          Continue to checkout
        </button>
      </footer>
    </main>
  );
}
