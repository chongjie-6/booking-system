import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Drawer } from "@/components/Drawer";
import { Field } from "@/components/Field";
import { Status } from "@/components/Status";
import { useDelete, useForm } from "@/hooks/form";
import {
  formatClock,
  formatDay,
  type AdminCinema,
  type CinemaRoom,
  type Format,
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
// Every time zone, grouped by region, e.g. Australia, as there are hundreds.
const ZONES = Intl.supportedValuesOf("timeZone");
const REGIONS = [...new Set(ZONES.map((z) => z.split("/")[0]))];

// A cinema's screens, each with its seats to edit, and a form to add another. The whole width, for the seat map.
function Screens({ cinema, formats, onSaved }: { cinema: AdminCinema; formats: Format[]; onSaved: () => void }) {
  const [adding, setAdding] = useState(false);

  return (
    <section className="admin-row">
      <div className="admin-top">
        <h2>Screens</h2>
        <button className="secondary" onClick={() => setAdding(true)}>
          Add a screen
        </button>
      </div>
      <Drawer className="modal" open={adding} onClose={() => setAdding(false)}>
        <h2>Add a screen</h2>
        <RoomForm cinemaID={cinema.cinemaID} onSaved={onSaved} />
      </Drawer>
      {cinema.rooms.length ? (
        <ul className="showings">
          {cinema.rooms.map((r) => (
            <RoomItem key={r.roomID} room={r} formats={formats} onSaved={onSaved} />
          ))}
        </ul>
      ) : (
        <p className="none">No screens yet. Add one to start scheduling showings here.</p>
      )}
    </section>
  );
}

// Staff set up a cinema here: where it is, its clock, its hours, and its screens and their seats.
export function CinemaSetup({ cinema, formats, onSaved }: { cinema: AdminCinema; formats: Format[]; onSaved: () => void }) {
  const remove = useDelete(`/admin/cinemas/${cinema.cinemaID}`, `Delete ${cinema.name}?`, onSaved);

  return (
    <div className="admin-grid">
      <div className="admin-stack">
        <section>
          <h2>Opening hours</h2>
          <HoursForm cinema={cinema} onSaved={onSaved} />
        </section>
        <section>
          <h2>Holidays and special hours</h2>
          {cinema.exceptions.length > 0 && (
            <ul className="showings">
              {cinema.exceptions.map((x) => (
                <ExceptionItem key={x.day} cinemaID={cinema.cinemaID} exception={x} onSaved={onSaved} />
              ))}
            </ul>
          )}
          <ExceptionForm cinemaID={cinema.cinemaID} onSaved={onSaved} />
        </section>
      </div>
      <section>
        <h2>Cinema details</h2>
        <CinemaForm cinema={cinema} onSaved={onSaved} />
        <div className="row-actions">
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            Delete cinema
          </button>
          <Status error={remove.error} notice="" />
        </div>
      </section>
      <Screens cinema={cinema} formats={formats} onSaved={onSaved} />
    </div>
  );
}

export function CinemaForm({ cinema, onSaved }: { cinema?: AdminCinema; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});
  const zone = cinema?.timeZone ?? Intl.DateTimeFormat().resolvedOptions().timeZone;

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
            timeZone: f.timeZone,
          };
          if (cinema) await api.put(`/admin/cinemas/${cinema.cinemaID}`, body);
          else {
            await api.post("/admin/cinemas", body);
            form.reset();
          }
          onSaved();
          return cinema ? "Cinema saved." : `${body.name} added. Choose it to give it opening hours and screens.`;
        });
      }}
    >
      <div className="pair">
        <Field label="Name" name="name" required pattern=".*\S.*" maxLength={100} defaultValue={cinema?.name} />
        <label className="float">
          <span>Time zone</span>
          <select name="timeZone" required defaultValue={zone}>
            {/* A saved zone this browser doesn't list, e.g. an old name for one, stays choosable. */}
            {!ZONES.includes(zone) && <option>{zone}</option>}
            {REGIONS.map((r) => (
              <optgroup key={r} label={r}>
                {ZONES.filter((z) => z.split("/")[0] === r).map((z) => (
                  <option key={z}>{z}</option>
                ))}
              </optgroup>
            ))}
          </select>
        </label>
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
      className="fields hours"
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

function RoomItem({ room, formats, onSaved }: { room: CinemaRoom; formats: Format[]; onSaved: () => void }) {
  // The seat editor loads its seats only once it's opened.
  const [open, setOpen] = useState(false);
  const remove = useDelete(`/admin/rooms/${room.roomID}`, `Delete ${room.name} and its seats?`, onSaved);
  const shows = formats.filter((f) => room.formatIDs.includes(f.formatID)).map((f) => f.name);

  return (
    <li>
      <details onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary>
          <strong>{room.name}</strong> · {room.capacity} seats · {shows.join(", ") || "no formats yet"}
        </summary>
        {open && (
          <div className="admin-film-body">
            <RoomFormats room={room} formats={formats} onSaved={onSaved} />
            <SeatEditor room={room} onSaved={onSaved} />
            <div className="row-actions">
              <button className="secondary danger" onClick={remove.run} disabled={remove.busy}>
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

// The formats a screen can show, e.g. a 3D screen shows 3D and Standard. One its upcoming showings use can't be taken off.
function RoomFormats({ room, formats, onSaved }: { room: CinemaRoom; formats: Format[]; onSaved: () => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async () => {
          await api.put(`/admin/rooms/${room.roomID}/formats`, { formatIDs: new FormData(form).getAll("formatIDs") });
          onSaved();
          return "Formats saved.";
        });
      }}
    >
      <div className="pair" role="group" aria-label="Formats this screen can show">
        {formats.map((f) => (
          <label className="check" key={f.formatID}>
            <input type="checkbox" name="formatIDs" value={f.formatID} defaultChecked={room.formatIDs.includes(f.formatID)} />{" "}
            {f.name}
          </label>
        ))}
      </div>
      <Status error={error} notice={notice} />
      <button className="secondary" disabled={busy}>
        {busy ? "Saving…" : "Save formats"}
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
          return `${name} added with standard seats. Open it to choose its formats and place wheelchair spaces, premium seats and aisles.`;
        });
      }}
    >
      <div className="pair">
        <Field label="Name, e.g. Screen 1" name="name" required pattern=".*\S.*" maxLength={50} />
        <Field label="Rows" name="rows" type="number" required min={1} max={26} defaultValue={8} />
        <Field label="Seats per row" name="seatsPerRow" type="number" required min={1} max={40} defaultValue={14} />
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Adding…" : "Add screen"}
      </button>
    </form>
  );
}

// Loads a screen's seats to edit, with its name, afresh each time it's opened.
export function SeatEditor({ room, onSaved }: { room: CinemaRoom; onSaved: () => void }) {
  const { isPending, data: seats, refetch } = useQuery({
    queryKey: [`/admin/rooms/${room.roomID}/seats`],
    queryFn: () => api.get<RoomSeat[]>(`/admin/rooms/${room.roomID}/seats`),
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
  return <SeatForm room={room} seats={seats} onSaved={onSaved} />;
}

// The grid the seats fill: its size, and each place's kind by row and column, e.g. "A-1". A place with no entry is a
// standard seat, so growing the grid adds seats, and shrinking it then growing it back brings back what was there.
function layout(seats: RoomSeat[]) {
  const size = {
    rows: Math.max(0, ...seats.map((s) => ROWS.indexOf(s.row) + 1)),
    cols: Math.max(0, ...seats.map((s) => s.col)),
  };
  const kinds = new Map<string, Kind>();
  // Places in the grid without a seat are gaps.
  for (const row of ROWS.slice(0, size.rows)) for (let n = 1; n <= size.cols; n++) kinds.set(`${row}-${n}`, "none");
  for (const s of seats) kinds.set(`${s.row}-${s.col}`, s.type);
  return { size, kinds };
}

// A screen's name, and its seats as a grid of places to click; each click makes the place the chosen kind. Rows and
// places per row grow or shrink the grid. Saving sends what changed, the seats for the server to number; cancelling
// goes back to what was last saved.
function SeatForm({ room, seats, onSaved }: { room: CinemaRoom; seats: RoomSeat[]; onSaved: () => void }) {
  // Every edit makes a new draft, so it's changed until it's saved or cancelled.
  const [saved, setSaved] = useState(() => ({ name: room.name, ...layout(seats) }));
  const [draft, setDraft] = useState(saved);
  const { size, kinds } = draft;
  const changed = draft !== saved;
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

  const resize = (change: Partial<typeof size>) => setDraft({ ...draft, size: { ...size, ...change } });
  const paint = (...places: string[]) =>
    setDraft({ ...draft, kinds: new Map([...kinds, ...places.map((p) => [p, brush] as const)]) });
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
          const next = { ...draft, name: draft.name.trim() };
          // The name and the seats are saved separately, so a name that saves stays saved if the seats then fail.
          if (next.name !== saved.name) {
            await api.put(`/admin/rooms/${room.roomID}`, { name: next.name });
            setSaved({ ...saved, name: next.name });
          }
          const seatsChanged = next.size !== saved.size || next.kinds !== saved.kinds;
          const seats = rows.flatMap((row) =>
            places(row).flatMap((p, i) => {
              const kind = kindAt(p);
              return kind === "none" ? [] : [{ row, col: i + 1, type: kind }];
            }),
          );
          if (seatsChanged) await api.put(`/admin/rooms/${room.roomID}/seats`, { seats });
          setSaved(next);
          setDraft(next);
          onSaved();
          return seatsChanged
            ? `Changes saved: ${seats.length} seats in all. Price changes apply to bookings from now on.`
            : "Changes saved.";
        })
      }
    >
      <Field
        label="Name"
        name="name"
        required
        pattern=".*\S.*"
        maxLength={50}
        value={draft.name}
        onChange={(e) => setDraft({ ...draft, name: e.target.value })}
      />
      <div className="pair">
        <label className="plain">
          <span>Rows</span>
          <input type="number" min={1} max={26} value={size.rows} onChange={(e) => resize({ rows: clamp(e.target.value, 26) })} />
        </label>
        <label className="plain">
          <span>Places per row</span>
          <input type="number" min={1} max={40} value={size.cols} onChange={(e) => resize({ cols: clamp(e.target.value, 40) })} />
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
      {/* What was saved stops showing once there are new changes. */}
      <Status error={error} notice={changed ? "" : notice} />
      <div className="row-actions">
        <button className="primary" disabled={!changed || busy}>
          {busy ? "Saving…" : "Save changes"}
        </button>
        <button type="button" className="secondary" disabled={!changed || busy} onClick={() => setDraft(saved)}>
          Cancel changes
        </button>
      </div>
    </form>
  );
}
