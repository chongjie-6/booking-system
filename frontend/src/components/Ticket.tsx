import { formatDay, formatTime, money, seatLabel, type SeatPlace, type TicketShowtime } from "@/lib/data";

export function Ticket({
  showtime,
  seats,
  tickets,
  totalCents,
  bookingRef,
}: {
  showtime: TicketShowtime;
  seats: SeatPlace[];
  tickets: string;
  totalCents: number;
  bookingRef?: string;
}) {
  return (
    <article className="ticket" aria-label="Ticket">
      <div className="ticket-main">
        <p className="house">Lantern Picture House</p>
        <h2>{showtime.movie.title}</h2>
        <dl>
          <dt>When</dt>
          <dd>
            {formatDay(showtime.start, showtime.timeZone)}, {formatTime(showtime.start, showtime.timeZone)}
          </dd>
          <dt>Where</dt>
          <dd>
            {showtime.cinema} · {showtime.room}
          </dd>
          <dt>Seats</dt>
          <dd>{seats.map(seatLabel).join(", ")}</dd>
          <dt>Tickets</dt>
          <dd>{tickets}</dd>
          <dt>Total</dt>
          <dd>{money.format(totalCents / 100)}</dd>
        </dl>
      </div>
      <div className="stub">
        <span>Admit</span>
        <strong>{seats.length}</strong>
        {bookingRef && (
          <>
            <span>Ref</span>
            <b className="ref">{bookingRef}</b>
            <img className="qr" src={`/bookings/${bookingRef}/qr`} alt="QR code to scan at the door" loading="lazy" />
          </>
        )}
      </div>
    </article>
  );
}
