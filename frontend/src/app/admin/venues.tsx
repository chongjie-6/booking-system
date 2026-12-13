import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Field } from "@/components/Field";
import { Status } from "@/components/Status";
import { useDelete, useForm } from "@/hooks/form";
import {
  formatClock,
  formatDay,
  type AdminCinema,
  type CinemaRoom,
  type HoursException,
  type RoomSeat,
} from "@/lib/data";

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
// Rows are single letters, as the server makes them for a new screen.
const ROWS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";
// What clicking a place in the seat editor makes it. "none" leaves a gap on the seat map, e.g. for an aisle.
const KINDS = {
  standard: "Standard seat",
  premium: "Premium seat",
  wheelchair: "Wheelchair space",
  companion: "Companion seat",
  none: "No seat (a gap or aisle)",
};
type Kind = keyof typeof KINDS;

// Staff set up cinemas here: where each is, its clock and surcharge, its hours, and its screens and their seats.
export function Venues({ cinemas, onSaved }: { cinemas: AdminCinema[]; onSaved: () => void }) {
  return (
    <>
      <datalist id="time-zones">
        {Intl.supportedValuesOf("timeZone").map((z) => (
          <option key={z} value={z} />
        ))}
      </datalist>
      {cinemas.map((c) => (
        <CinemaItem key={c.cinemaID} cinema={c} onSaved={onSaved} />
      ))}
      <h3>Add a cinema</h3>
      <CinemaForm onSaved={onSaved} />
    </>
  );
}

function CinemaItem({ cinema, onSaved }: { cinema: AdminCinema; onSaved: () => void }) {
  const remove = useDelete(`/admin/cinemas/${cinema.cinemaID}`, `Delete ${cinema.name}?`, onSaved);
  const n = cinema.rooms.length;

  return (
    <details className="admin-film">
      <summary>
        <strong>{cinema.name}</strong> {cinema.state} · {n} screen{n === 1 ? "" : "s"}
        {!cinema.hours.length && " · no opening hours yet"}
      </summary>
      <div className="admin-film-body">
        <CinemaForm cinema={cinema} onSaved={onSaved} />
        <div className="row-actions">
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            Delete cinema
          </button>
          <Status error={remove.error} notice="" />
        </div>
        <h3>Opening hours</h3>
        <HoursForm cinema={cinema} onSaved={onSaved} />
        <h3>Holidays and special hours</h3>
        {cinema.exceptions.length > 0 && (
          <ul className="showings">
            {cinema.exceptions.map((x) => (
              <ExceptionItem key={x.day} cinemaID={cinema.cinemaID} exception={x} onSaved={onSaved} />
            ))}
          </ul>
        )}
        <ExceptionForm cinemaID={cinema.cinemaID} onSaved={onSaved} />
        <h3>Screens</h3>
        {n > 0 && (
          <ul className="showings">
            {cinema.rooms.map((r) => (
              <RoomItem key={r.roomID} room={r} onSaved={onSaved} />
            ))}
          </ul>
        )}
        <RoomForm cinemaID={cinema.cinemaID} onSaved={onSaved} />
      </div>
    </details>
  );
}

function CinemaForm({ cinema, onSaved }: { cinema?: AdminCinema; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const body = {
            name: f.name.trim(),
            address: f.address.trim(),
            city: f.city.trim(),
            state: f.state.trim(),
            postalCode: f.postalCode.trim(),
            country: f.country.trim().toUpperCase(),
            lat: Number(f.lat),
            lng: Number(f.lng),
            timeZone: f.timeZone.trim(),
            surchargeCents: Math.round(Number(f.surcharge) * 100),
          };
          if (cinema) await api.put(`/admin/cinemas/${cinema.cinemaID}`, body);
          else {
            await api.post("/admin/cinemas", body);
            form.reset();
          }
          onSaved();
          return cinema ? "Cinema saved." : `${body.name} added. Open it to give it opening hours and screens.`;
        });
      }}
    >
      <div className="pair">
        <Field label="Name" name="name" required pattern=".*\S.*" maxLength={100} defaultValue={cinema?.name} />
        <Field
          label="Time zone, e.g. Australia/Perth"
          name="timeZone"
          list="time-zones"
          required
          defaultValue={cinema?.timeZone ?? Intl.DateTimeFormat().resolvedOptions().timeZone}
        />
      </div>
      <Field label="Street address" name="address" required pattern=".*\S.*" maxLength={200} defaultValue={cinema?.address} />
      <div className="pair">
        <Field label="City" name="city" required pattern=".*\S.*" maxLength={100} defaultValue={cinema?.city} />
        <Field label="State, e.g. VIC" name="state" required pattern=".*\S.*" maxLength={50} defaultValue={cinema?.state} />
        <Field label="Postcode" name="postalCode" maxLength={20} defaultValue={cinema?.postalCode} />
        <Field label="Country code" name="country" required pattern="[A-Za-z]{2}" defaultValue={cinema?.country ?? "AU"} />
      </div>
      <div className="pair">
        <Field label="Latitude" name="lat" type="number" required min={-90} max={90} step="any" defaultValue={cinema?.lat} />
        <Field label="Longitude" name="lng" type="number" required min={-180} max={180} step="any" defaultValue={cinema?.lng} />
        <Field
          label="Surcharge per seat ($)"
          name="surcharge"
          type="number"
          required
          min={0}
          max={1000}
          step={0.01}
          defaultValue={((cinema?.surchargeCents ?? 0) / 100).toFixed(2)}
        />
      </div>
      <p className="rule">
        Customers see cinemas sorted by distance from the latitude and longitude. Changing the time zone keeps showings
        at the same moment, so their local times move.
      </p>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : cinema ? "Save cinema" : "Add cinema"}
      </button>
    </form>
  );
}

function HoursForm({ cinema, onSaved }: { cinema: AdminCinema; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          const hours = WEEKDAYS.flatMap((_, d) =>
            f[`open${d}`] ? [{ weekday: d, opens: f[`opens${d}`], closes: f[`closes${d}`] }] : [],
          );
          await api.put(`/admin/cinemas/${cinema.cinemaID}/hours`, { hours });
          onSaved();
          return "Hours saved. Showings already scheduled stay as they are.";
        })
      }
    >
      <p className="rule">
        On the cinema's clock ({cinema.timeZone}). Nothing can be scheduled on a day that isn't ticked. A closing time
        before the opening time means after midnight.
      </p>
      {WEEKDAYS.map((day, d) => {
        const h = cinema.hours.find((h) => h.weekday === d);
        return (
          <div className="pair" key={d}>
            <label className="check">
              <input type="checkbox" name={`open${d}`} defaultChecked={!!h} /> Open {day}
            </label>
            <label className="plain">
              <span>Opens</span>
              <input type="time" name={`opens${d}`} required aria-label={`${day} opens`} defaultValue={h?.opens ?? "09:30"} />
            </label>
            <label className="plain">
              <span>Closes</span>
              <input type="time" name={`closes${d}`} required aria-label={`${day} closes`} defaultValue={h?.closes ?? "23:00"} />
            </label>
          </div>
        );
      })}
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Save hours"}
      </button>
    </form>
  );
}

function ExceptionItem({
  cinemaID,
  exception: x,
  onSaved,
}: {
  cinemaID: string;
  exception: HoursException;
  onSaved: () => void;
}) {
  const day = formatDay(new Date(`${x.day}T00:00`));
  const remove = useDelete(`/admin/cinemas/${cinemaID}/exceptions/${x.day}`, `Go back to the usual hours on ${day}?`, onSaved);

  return (
    <li>
      <p>
        {day}: {x.opens && x.closes ? `${formatClock(x.opens)} to ${formatClock(x.closes)}` : "closed"}
        {x.note && ` · ${x.note}`}
      </p>
      <div className="row-actions">
        <button className="link" onClick={remove.run} disabled={remove.busy}>
          Use the usual hours
        </button>
        <Status error={remove.error} notice="" />
      </div>
    </li>
  );
}

function ExceptionForm({ cinemaID, onSaved }: { cinemaID: string; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});
  const [closed, setClosed] = useState(true);

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const note = f.note.trim();
          await api.put(
            `/admin/cinemas/${cinemaID}/exceptions/${f.day}`,
            closed ? { opens: null, closes: null, note } : { opens: f.opens, closes: f.closes, note },
          );
          form.reset();
          setClosed(true);
          onSaved();
          return "Special hours saved.";
        });
      }}
    >
      <div className="pair">
        <label className="plain">
          <span>Date</span>
          <input type="date" name="day" required />
        </label>
        <Field label="Note for customers, e.g. Christmas Day" name="note" maxLength={100} />
      </div>
      <label className="check">
        <input type="checkbox" checked={closed} onChange={(e) => setClosed(e.target.checked)} /> Closed all day
      </label>
      {!closed && (
        <div className="pair">
          <label className="plain">
            <span>Opens</span>
            <input type="time" name="opens" required />
          </label>
          <label className="plain">
            <span>Closes</span>
            <input type="time" name="closes" required />
          </label>
        </div>
      )}
      <Status error={error} notice={notice} />
      <button className="secondary" disabled={busy}>
        {busy ? "Saving…" : "Save special hours"}
      </button>
    </form>
  );
}

function RoomItem({ room, onSaved }: { room: CinemaRoom; onSaved: () => void }) {
  // The seat editor loads its seats only once it's opened.
  const [open, setOpen] = useState(false);
  const remove = useDelete(`/admin/rooms/${room.roomID}`, `Delete ${room.name} and its seats?`, onSaved);

  return (
    <li>
      <details onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary>
          <strong>{room.name}</strong> · {room.capacity} seats
        </summary>
        {open && (
          <div className="admin-film-body">
            <RoomName room={room} onSaved={onSaved} />
            <SeatEditor roomID={room.roomID} onSaved={onSaved} />
            <div className="row-actions">
              <button className="link" onClick={remove.run} disabled={remove.busy}>
                Delete screen
              </button>
              <Status error={remove.error} notice="" />
            </div>
          </div>
        )}
      </details>
    </li>
  );
}

function RoomName({ room, onSaved }: { room: CinemaRoom; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          await api.put(`/admin/rooms/${room.roomID}`, { name: f.name.trim() });
          onSaved();
          return "Name saved.";
        })
      }
    >
      <Field label="Name" name="name" required pattern=".*\S.*" maxLength={50} defaultValue={room.name} />
      <Status error={error} notice={notice} />
      <button className="secondary" disabled={busy}>
        {busy ? "Saving…" : "Save name"}
      </button>
    </form>
  );
}

function RoomForm({ cinemaID, onSaved }: { cinemaID: string; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const name = f.name.trim();
          await api.post("/admin/rooms", { cinemaID, name, rows: Number(f.rows), seatsPerRow: Number(f.seatsPerRow) });
          form.reset();
          onSaved();
          return `${name} added with standard seats. Open it to place wheelchair spaces, premium seats and aisles.`;
        });
      }}
    >
      <div className="pair">
        <Field label="New screen, e.g. Screen 1" name="name" required pattern=".*\S.*" maxLength={50} />
        <Field label="Rows" name="rows" type="number" required min={1} max={26} defaultValue={8} />
        <Field label="Seats per row" name="seatsPerRow" type="number" required min={1} max={40} defaultValue={14} />
      </div>
      <Status error={error} notice={notice} />
      <button className="secondary" disabled={busy}>
        {busy ? "Adding…" : "Add screen"}
      </button>
    </form>
  );
}

// Loads a screen's seats to edit, afresh each time it's opened.
export function SeatEditor({ roomID, onSaved }: { roomID: string; onSaved: () => void }) {
  const { isPending, data: seats, refetch } = useQuery({
    queryKey: [`/admin/rooms/${roomID}/seats`],
    queryFn: () => api.get<RoomSeat[]>(`/admin/rooms/${roomID}/seats`),
    gcTime: 0,
  });

  if (isPending)
    return (
      <p className="none" role="status">
        Loading seats…
      </p>
    );
  if (!seats)
    return (
      <p className="error" role="alert">
        Couldn't load the seats.{" "}
        <button className="link" onClick={() => refetch()}>
          Try again
        </button>
      </p>
    );
  return <SeatForm roomID={roomID} seats={seats} onSaved={onSaved} />;
}

// A screen's seats as a grid of places to click; each click makes the place the chosen kind. Rows and places per row
// grow or shrink the grid, and saving sends the seats inside it, which the server numbers.
function SeatForm({ roomID, seats, onSaved }: { roomID: string; seats: RoomSeat[]; onSaved: () => void }) {
  const [size, setSize] = useState({
    rows: Math.max(0, ...seats.map((s) => ROWS.indexOf(s.row) + 1)),
    cols: Math.max(0, ...seats.map((s) => s.col)),
  });
  // Each place's kind, by row and column, e.g. "A-1". A place with no entry is a standard seat, so growing the grid adds
  // seats, and shrinking it then growing it back brings back what was there.
  const [kinds, setKinds] = useState(() => {
    // Places in the grid without a seat are gaps.
    const saved = new Map<string, Kind>();
    for (const row of ROWS.slice(0, size.rows)) for (let n = 1; n <= size.cols; n++) saved.set(`${row}-${n}`, "none");
    for (const s of seats) saved.set(`${s.row}-${s.col}`, s.type);
    return saved;
  });
  // By number, which a sold seat keeps when an aisle moves it along.
  const sold = new Set(seats.filter((s) => s.sold).map((s) => `${s.row}${s.number}`));
  const [brush, setBrush] = useState<Kind>("premium");
  const { busy, error, notice, run } = useForm({});
  const rows = [...ROWS.slice(0, size.rows)];
  const places = (row: string) => Array.from({ length: size.cols }, (_, i) => `${row}-${i + 1}`);
  const kindAt = (place: string) => kinds.get(place) ?? "standard";
  // As the server numbers them: from the left of each row, skipping gaps.
  const numbers = new Map(rows.flatMap((row) => places(row).filter((p) => kindAt(p) !== "none").map((p, i) => [p, i + 1] as const)));
  const clamp = (value: string, max: number) => Math.min(max, Math.max(1, Math.trunc(Number(value)) || 1));

  const paint = (...places: string[]) => setKinds(new Map([...kinds, ...places.map((p) => [p, brush] as const)]));
  // A seat type changes a whole row or column's seats and keeps its aisles, unless it's all aisle, which it fills.
  function paintLine(line: string[]) {
    const seated = line.filter((p) => kindAt(p) !== "none");
    paint(...(brush === "none" || !seated.length ? line : seated));
  }

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async () => {
          const seats = rows.flatMap((row) =>
            places(row).flatMap((p, i) => {
              const kind = kindAt(p);
              return kind === "none" ? [] : [{ row, col: i + 1, type: kind }];
            }),
          );
          await api.put(`/admin/rooms/${roomID}/seats`, { seats });
          onSaved();
          return `Seats saved: ${seats.length} in all. Price changes apply to bookings from now on.`;
        })
      }
    >
      <div className="pair">
        <label className="plain">
          <span>Rows</span>
          <input type="number" min={1} max={26} value={size.rows} onChange={(e) => setSize({ ...size, rows: clamp(e.target.value, 26) })} />
        </label>
        <label className="plain">
          <span>Places per row</span>
          <input type="number" min={1} max={40} value={size.cols} onChange={(e) => setSize({ ...size, cols: clamp(e.target.value, 40) })} />
        </label>
        <label className="plain">
          <span>Clicking a place makes it</span>
          <select value={brush} onChange={(e) => setBrush(e.target.value as Kind)}>
            {Object.entries(KINDS).map(([kind, name]) => (
              <option key={kind} value={kind}>
                {name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <p className="rule">
        Click ↓ or a row letter to change all of it: No seat runs an aisle through it. Seats are numbered from the left
        of each row, skipping aisles.
      </p>
      <div className="auditorium">
        <div className="screen" aria-hidden="true" />
        <div className="seats" role="group" aria-label="Seat layout">
          <div className="row">
            <span className="row-label" />
            {Array.from({ length: size.cols }, (_, i) => i + 1).map((n) => (
              <button
                key={n}
                type="button"
                className="paint"
                aria-label={`All of column ${n}`}
                onClick={() => paintLine(rows.map((row) => `${row}-${n}`))}
              >
                ↓
              </button>
            ))}
            <span className="row-label" />
          </div>
          {rows.map((row) => (
            <div className="row" key={row}>
              <button type="button" className="row-label paint" aria-label={`All of row ${row}`} onClick={() => paintLine(places(row))}>
                {row}
              </button>
              {places(row).map((p, i) => {
                const kind = kindAt(p);
                const number = numbers.get(p);
                return (
                  <button
                    key={p}
                    type="button"
                    className={kind === "none" ? "seat empty" : "seat"}
                    data-type={kind === "none" ? undefined : kind}
                    aria-label={
                      number
                        ? `${row}${number}: ${KINDS[kind]}${sold.has(`${row}${number}`) ? ", sold" : ""}`
                        : `${row}, column ${i + 1}: ${KINDS[kind]}`
                    }
                    onClick={() => paint(p)}
                  >
                    {kind === "wheelchair" ? "♿︎" : number}
                  </button>
                );
              })}
              <span className="row-label" aria-hidden="true">
                {row}
              </span>
            </div>
          ))}
        </div>
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Save seats"}
      </button>
    </form>
  );
}
