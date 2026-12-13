import { useState } from "react";
import { useLocation, useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api, releasing } from "@/lib/api";
import type { Entry } from "@/lib/routes";
import { useBack } from "@/hooks/back";
import { Poster, TmdbCredit } from "@/components/Poster";
import { Steps } from "@/components/Steps";
import {
  MAX_SEATS,
  formatDay,
  formatRuntime,
  formatTime,
  money,
  retype,
  seatLabel,
  total,
  typesFor,
  type ChosenSeat,
  type Seat,
  type Showtime,
  type TicketType,
} from "@/lib/data";

export default function SeatPicker({ showtime }: { showtime: Showtime }) {
  const location = useLocation();
  const navigate = useNavigate();
  const back = useBack();
  const onBack = () => back("/");
  // Fetched afresh on each visit, as other people are booking too. Leaving cancels it, so coming back never gets an
  // answer from while the user's own seats were held.
  const { isPending, data, refetch } = useQuery({
    queryKey: [`/events/${showtime.id}/seats`],
    queryFn: async ({ signal }) => {
      await releasing;
      const [all, ticketTypes] = await Promise.all([
        api.get<Seat[]>(`/events/${showtime.id}/seats`, signal),
        api.get<TicketType[]>("/ticket-types", signal),
      ]);
      return { all, ticketTypes };
    },
    gcTime: 0,
    staleTime: Infinity,
  });
  const { all } = data ?? {};
  const ticketTypes = typesFor(showtime.movie.rating, data?.ticketTypes ?? []);
  const taken = new Set(all?.filter((s) => s.taken).map((s) => s.seatID));
  // The chosen seats live in this page's history entry, so refresh, and Back from checkout, return with them.
  const entry = location.state as Entry | null;
  const seats = retype((entry?.seats ?? []).filter((s) => !taken.has(s.seatID)), ticketTypes);
  // The seats the user arrived with, e.g. coming back from checkout, and which of those someone else has taken since.
  const [arrivedWith] = useState(entry?.seats ?? []);
  const lost = arrivedWith.filter((s) => taken.has(s.seatID));
  const atMax = seats.length >= MAX_SEATS;
  const types = new Set(all?.map((s) => s.type));
  const priceOf = (type: Seat["type"]) =>
    money.format((all?.find((s) => s.type === type)?.priceCents ?? 0) / 100);
  const soldOut = !!all?.length && all.every((s) => s.taken);

  // The API sends seats ordered by row then number. Each row runs from seat 1 to the screen's highest number, with a gap
  // wherever a number has no seat (an aisle, say), so the columns line up.
  const rows: Seat[][] = [];
  for (const seat of all ?? []) {
    if (rows.at(-1)?.[0].row === seat.row) rows.at(-1)!.push(seat);
    else rows.push([seat]);
  }
  const width = Math.max(0, ...(all ?? []).map((s) => s.number));
  const places = (row: Seat[]) => Array.from({ length: width }, (_, i) => row.find((s) => s.number === i + 1));

  function toggle(seat: Seat) {
    const selected = seats.some((s) => s.seatID === seat.seatID);
    if (!selected && atMax) return;
    const next = selected
      ? seats.filter((s) => s.seatID !== seat.seatID)
      : [...seats, { ...seat, ticket: ticketTypes[0] }].sort(
          (a, b) => a.row.localeCompare(b.row) || a.number - b.number,
        );
    choose(next);
  }

  const choose = (next: ChosenSeat[]) =>
    navigate(location, { replace: true, state: { ...entry, seats: next } });

  return (
    <>
      <main>
        <button className="back" onClick={onBack}>
          Back to films
        </button>
        <Steps at={0} />
        <header className="session-head">
          <Poster movie={showtime.movie} />
          <div>
            <h1 tabIndex={-1}>{showtime.movie.title}</h1>
            <p className="meta">
              <span>
                {formatDay(showtime.start, showtime.timeZone)}, {formatTime(showtime.start, showtime.timeZone)}
              </span>
              <span>{formatRuntime(showtime.movie.runtimeMinutes)}</span>
              <span>
                {showtime.cinema} · {showtime.room}
              </span>
              <span>{showtime.format}</span>
            </p>
          </div>
        </header>

        {isPending && (
          <p className="none" role="status">
            Loading seats…
          </p>
        )}
        {!isPending && !all && (
          <p className="error" role="alert">
            Couldn't load the seats.{" "}
            <button className="link" onClick={() => refetch()}>
              Try again
            </button>
          </p>
        )}
        {lost.length > 0 && (
          <p className="hint" role="status">
            Someone else just took {lost.map(seatLabel).join(", ")}, so{" "}
            {lost.length === 1 ? "it's" : "they're"} no longer in your
            selection.
          </p>
        )}
        {soldOut && (
          <p className="none">
            This session is sold out.{" "}
            <button className="link" onClick={onBack}>
              Choose another session
            </button>
          </p>
        )}

        <div className="auditorium">
          <div className="screen" aria-hidden="true" />
          <div className="seats" role="group" aria-label="Seats">
            {rows.map((row) => (
              <div className="row" key={row[0].row}>
                <span className="row-label" aria-hidden="true">
                  {row[0].row}
                </span>
                {places(row).map((seat, i) => {
                  if (!seat) return <span key={i} className="seat-gap" />;
                  const isTaken = seat.taken;
                  const selected = seats.some((s) => s.seatID === seat.seatID);
                  return (
                    <button
                      key={seat.seatID}
                      className="seat"
                      data-type={seat.type}
                      disabled={isTaken}
                      aria-pressed={selected}
                      aria-label={`Row ${seat.row}, seat ${seat.number}${seat.type === "standard" ? "" : `, ${seat.type}`}${isTaken ? ", taken" : `, ${money.format(seat.priceCents / 100)}`}`}
                      onClick={() => toggle(seat)}
                    >
                      {selected
                        ? seat.number
                        : seat.type === "wheelchair" && "♿︎"}
                    </button>
                  );
                })}
                <span className="row-label" aria-hidden="true">
                  {row[0].row}
                </span>
              </div>
            ))}
          </div>
        </div>

        {all && (
          <ul className="legend">
            <li>
              <span className="swatch" /> Available, {priceOf("standard")}
            </li>
            <li>
              <span className="swatch selected" /> Your seats
            </li>
            <li>
              <span className="swatch taken" /> Taken
            </li>
            {types.has("wheelchair") && (
              <li>
                <span className="swatch" data-type="wheelchair">
                  ♿&#xFE0E;
                </span>{" "}
                Wheelchair space
              </li>
            )}
            {types.has("companion") && (
              <li>
                <span className="swatch" data-type="companion" /> Companion seat
              </li>
            )}
            {types.has("premium") && (
              <li>
                <span className="swatch" data-type="premium" /> Premium,{" "}
                {priceOf("premium")}
              </li>
            )}
          </ul>
        )}

        <footer className="tray">
          <div aria-live="polite">
            <p>
              {seats.length
                ? `${seats.length} ${seats.length === 1 ? "seat" : "seats"}: ${seats.map(seatLabel).join(", ")}`
                : `Choose up to ${MAX_SEATS} seats.`}
            </p>
            {atMax && (
              <p className="hint">
                That's the most seats one booking can hold.
              </p>
            )}
          </div>
          <strong className="total">{total(seats)}</strong>
          <button
            className="primary"
            disabled={!seats.length}
            onClick={() =>
              navigate(`/sessions/${showtime.id}/tickets`, {
                state: { pushed: true, seats },
              })
            }
          >
            Continue
          </button>
        </footer>
      </main>
      {showtime.movie.posterPath && <TmdbCredit />}
    </>
  );
}
