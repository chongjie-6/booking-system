import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Auth } from "@/components/auth/Auth";
import { Field } from "@/components/Field";
import { Status } from "@/components/Status";
import { useDelete, useForm } from "@/hooks/form";
import { useScanner } from "@/hooks/scanner";
import { useUser } from "@/hooks/user";
import { Venues } from "@/app/admin/venues";
import {
  formatDay,
  formatTime,
  fromWallTime,
  money,
  wallTime,
  type AdminCinema,
  type AdminMovie,
  type AdminShowing,
  type DoorBooking,
  type Format,
  type Room,
  type StaffMember,
  type Surcharge,
  type TicketType,
} from "@/lib/data";
import { useTitle } from "@/hooks/title";

// Staff check bookings in at the door; manage films, showings, formats, seat surcharges and ticket types; set up
// cinemas, their hours, screens and seats; and choose who else is staff.
export default function Admin() {
  const { user, isSignedOut, isLoading, isError, refetch } = useUser();
  useTitle("Admin");
  const isAdmin = user?.userRole === "admin";

  return (
    <main className="admin">
      <h1 tabIndex={-1}>Admin</h1>
      {isLoading ? (
        <p className="none" role="status">
          Loading…
        </p>
      ) : isError ? (
        <p className="error" role="alert">
          Couldn't reach the server.{" "}
          <button className="link" onClick={() => refetch()}>
            Try again
          </button>
        </p>
      ) : isSignedOut ? (
        <Auth />
      ) : isAdmin ? (
        <Manage />
      ) : (
        <p className="none">This page is for cinema staff.</p>
      )}
    </main>
  );
}

function Manage() {
  const me = useUser().user!.userID;
  const client = useQueryClient();
  // Keyed by user, like the bookings, so one admin's view never shows for another signing in on this tab.
  const { isPending, data, refetch } = useQuery({
    queryKey: ["admin", me],
    queryFn: () =>
      Promise.all([
        api.get<AdminMovie[]>("/admin/movies"),
        api.get<Room[]>("/admin/rooms"),
        api.get<Format[]>("/admin/formats"),
        api.get<Surcharge[]>("/admin/surcharges"),
        api.get<TicketType[]>("/ticket-types"),
        api.get<AdminCinema[]>("/admin/cinemas"),
        api.get<StaffMember[]>("/admin/staff"),
      ]).then(([movies, rooms, formats, surcharges, ticketTypes, cinemas, staff]) => ({
        movies,
        rooms,
        formats,
        surcharges,
        ticketTypes,
        cinemas,
        staff,
      })),
  });

  function saved() {
    refetch();
    // An edit can move a film between now showing and coming soon, so both public listings load afresh.
    client.invalidateQueries({ queryKey: ["/movies"] });
    client.invalidateQueries({ queryKey: ["/movies/coming-soon"] });
  }

  if (isPending)
    return (
      <p className="none" role="status">
        Loading…
      </p>
    );
  if (!data)
    return (
      <p className="error" role="alert">
        Couldn't load the admin data.{" "}
        <button className="link" onClick={() => refetch()}>
          Try again
        </button>
      </p>
    );

  return (
    <>
      <section>
        <h2>Check in</h2>
        <CheckIn />
      </section>
      <section>
        <h2>Add a film</h2>
        <MovieForm onSaved={saved} />
      </section>
      <section>
        <h2>Films</h2>
        {data.movies.length ? (
          data.movies.map((m) => (
            <Film
              key={m.movieID}
              movie={m}
              rooms={data.rooms}
              formats={data.formats}
              onSaved={saved}
            />
          ))
        ) : (
          <p className="none">No films yet.</p>
        )}
      </section>
      <section>
        <h2>Formats and prices</h2>
        <p className="rule">
          A seat costs its showing's format price plus its seat type's
          surcharge, less its ticket type's discount. Bookings keep what they paid.
        </p>
        <ul className="showings">
          {data.formats.map((f) => (
            <FormatItem key={f.formatID} format={f} onSaved={saved} />
          ))}
        </ul>
        <h3>Add a format</h3>
        <FormatForm onSaved={saved} />
      </section>
      <section>
        <h2>Seat surcharges</h2>
        <SurchargeForm surcharges={data.surcharges} onSaved={saved} />
      </section>
      <section>
        <h2>Ticket types</h2>
        <p className="rule">
          Customers pick one for each seat. Seats start on the one with the
          smallest discount.
        </p>
        <ul className="showings">
          {data.ticketTypes.map((t) => (
            <TicketTypeItem key={t.ticketTypeID} type={t} onSaved={saved} />
          ))}
        </ul>
        <h3>Add a ticket type</h3>
        <TicketTypeForm onSaved={saved} />
      </section>
      <section>
        <h2>Cinemas</h2>
        <Venues cinemas={data.cinemas} onSaved={saved} />
      </section>
      <section>
        <h2>Staff</h2>
        <Staff staff={data.staff} onSaved={saved} />
      </section>
    </>
  );
}

function Film({
  movie,
  rooms,
  formats,
  onSaved,
}: {
  movie: AdminMovie;
  rooms: Room[];
  formats: Format[];
  onSaved: () => void;
}) {
  const remove = useDelete(
    `/admin/movies/${movie.movieID}`,
    `Delete ${movie.title}?`,
    onSaved,
  );
  const n = movie.showings.length;

  return (
    <details className="admin-film">
      <summary>
        <strong>{movie.title}</strong> {movie.rating} · {n} upcoming showing
        {n === 1 ? "" : "s"}
        {movie.featured && " · featured"}
      </summary>
      <div className="admin-film-body">
        <MovieForm movie={movie} onSaved={onSaved} />
        <div className="row-actions">
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            Delete film
          </button>
          <Status error={remove.error} notice="" />
        </div>
        <h3>Upcoming showings</h3>
        {n ? (
          <ul className="showings">
            {movie.showings.map((s) => (
              <Showing
                key={s.eventID}
                movieID={movie.movieID}
                showing={s}
                rooms={rooms}
                formats={formats}
                onSaved={onSaved}
              />
            ))}
          </ul>
        ) : (
          <p className="none">None.</p>
        )}
        <h3>Add a showing</h3>
        <ShowingForm
          movieID={movie.movieID}
          rooms={rooms}
          formats={formats}
          onSaved={onSaved}
        />
      </div>
    </details>
  );
}

function Showing({
  movieID,
  showing,
  rooms,
  formats,
  onSaved,
}: {
  movieID: string;
  showing: AdminShowing;
  rooms: Room[];
  formats: Format[];
  onSaved: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const start = new Date(showing.startsAt);
  const when = `${formatDay(start, showing.timeZone)}, ${formatTime(start, showing.timeZone)}`;
  const n = showing.booked;
  const remove = useDelete(
    `/admin/events/${showing.eventID}`,
    n
      ? `Cancel the ${when} showing? Its ${n} sold seat${n === 1 ? "" : "s"} will be refunded and their buyers emailed.`
      : `Delete the ${when} showing?`,
    onSaved,
  );

  return (
    <li>
      <p>
        {when} · {showing.room} · {showing.format} · {n} seat
        {n === 1 ? "" : "s"} sold
      </p>
      {n ? (
        <div className="row-actions">
          <p className="rule">Sold seats lock its time and screen.</p>
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            {remove.busy ? "Refunding…" : "Cancel showing"}
          </button>
          <Status error={remove.error} notice="" />
        </div>
      ) : (
        <div className="row-actions">
          <button
            className="link"
            onClick={() => setEditing(!editing)}
            aria-expanded={editing}
          >
            {editing ? "Stop editing" : "Edit"}
          </button>
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            Delete
          </button>
          <Status error={remove.error} notice="" />
        </div>
      )}
      {editing && (
        <ShowingForm
          movieID={movieID}
          showing={showing}
          rooms={rooms}
          formats={formats}
          onSaved={onSaved}
        />
      )}
    </li>
  );
}

function MovieForm({
  movie,
  onSaved,
}: {
  movie?: AdminMovie;
  onSaved: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const body = {
            title: f.title.trim(),
            genre: f.genre.trim(),
            runtimeMinutes: Number(f.runtimeMinutes),
            rating: f.rating.trim(),
            synopsis: f.synopsis.trim(),
            tmdbID: f.tmdbID ? Number(f.tmdbID) : null,
            featured: f.featured === "on",
          };
          if (movie) await api.put(`/admin/movies/${movie.movieID}`, body);
          else {
            await api.post("/admin/movies", body);
            form.reset();
          }
          onSaved();
          return movie ? "Film saved." : `${body.title} added.`;
        });
      }}
    >
      <div className="pair">
        <Field
          label="Title"
          name="title"
          required
          pattern=".*\S.*"
          maxLength={200}
          defaultValue={movie?.title}
        />
        <Field
          label="Genre"
          name="genre"
          required
          pattern=".*\S.*"
          maxLength={100}
          defaultValue={movie?.genre}
        />
      </div>
      <div className="pair">
        <Field
          label="Runtime (minutes)"
          name="runtimeMinutes"
          type="number"
          required
          min={1}
          max={600}
          defaultValue={movie?.runtimeMinutes}
        />
        <Field
          label="Rating, e.g. M"
          name="rating"
          required
          pattern=".*\S.*"
          maxLength={10}
          defaultValue={movie?.rating}
        />
      </div>
      <div>
        <Field
          label="TMDB ID (optional)"
          name="tmdbID"
          type="number"
          min={1}
          defaultValue={movie?.tmdbID ?? undefined}
        />
        <p className="rule">
          With a TMDB ID, the poster, trailer, synopsis and runtime come from
          TMDB within a minute.
        </p>
      </div>
      <label className="plain">
        <span>Synopsis</span>
        <textarea
          name="synopsis"
          rows={3}
          maxLength={2000}
          defaultValue={movie?.synopsis}
        />
      </label>
      <label className="check">
        <input
          type="checkbox"
          name="featured"
          defaultChecked={movie?.featured}
        />{" "}
        Feature in the home page banner
      </label>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : movie ? "Save film" : "Add film"}
      </button>
    </form>
  );
}

function ShowingForm({
  movieID,
  showing,
  rooms,
  formats,
  onSaved,
}: {
  movieID: string;
  showing?: AdminShowing;
  rooms: Room[];
  formats: Format[];
  onSaved: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          // The time is on the cinema's clock, wherever the staff member is.
          const room = rooms.find((r) => r.roomID === f.roomID)!;
          const body = {
            movieID,
            roomID: f.roomID,
            startsAt: fromWallTime(f.startsAt, room.timeZone).toISOString(),
            formatID: f.formatID,
          };
          if (showing) await api.put(`/admin/events/${showing.eventID}`, body);
          else {
            await api.post("/admin/events", body);
            form.reset();
          }
          onSaved();
          return showing ? "Showing saved." : "Showing added.";
        });
      }}
    >
      <div className="pair">
        <label className="plain">
          <span>Screen</span>
          <select name="roomID" required defaultValue={showing?.roomID ?? ""}>
            <option value="" disabled>
              Choose a screen
            </option>
            {rooms.map((r) => (
              <option key={r.roomID} value={r.roomID}>
                {r.name} ({r.capacity} seats)
              </option>
            ))}
          </select>
        </label>
        <label className="plain">
          <span>Starts (cinema's local time)</span>
          <input
            type="datetime-local"
            name="startsAt"
            required
            defaultValue={
              showing && wallTime(new Date(showing.startsAt), showing.timeZone)
            }
          />
        </label>
      </div>
      <label className="plain">
        <span>Format</span>
        <select name="formatID" required defaultValue={showing?.formatID ?? ""}>
          <option value="" disabled>
            Choose a format
          </option>
          {formats.map((f) => (
            <option key={f.formatID} value={f.formatID}>
              {f.name} ({money.format(f.basePriceCents / 100)} a seat)
            </option>
          ))}
        </select>
      </label>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : showing ? "Save showing" : "Add showing"}
      </button>
    </form>
  );
}

function FormatItem({
  format,
  onSaved,
}: {
  format: Format;
  onSaved: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const remove = useDelete(
    `/admin/formats/${format.formatID}`,
    `Delete the ${format.name} format?`,
    onSaved,
  );

  return (
    <li>
      <p>
        {format.name} · {money.format(format.basePriceCents / 100)} a seat
      </p>
      <div className="row-actions">
        <button
          className="link"
          onClick={() => setEditing(!editing)}
          aria-expanded={editing}
        >
          {editing ? "Stop editing" : "Edit"}
        </button>
        <button className="link" onClick={remove.run} disabled={remove.busy}>
          Delete
        </button>
        <Status error={remove.error} notice="" />
      </div>
      {editing && <FormatForm format={format} onSaved={onSaved} />}
    </li>
  );
}

function FormatForm({
  format,
  onSaved,
}: {
  format?: Format;
  onSaved: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const body = {
            name: f.name.trim(),
            basePriceCents: Math.round(Number(f.price) * 100),
          };
          if (format) await api.put(`/admin/formats/${format.formatID}`, body);
          else {
            await api.post("/admin/formats", body);
            form.reset();
          }
          onSaved();
          return format ? "Format saved." : `${body.name} added.`;
        });
      }}
    >
      <div className="pair">
        <Field
          label="Name, e.g. IMAX"
          name="name"
          required
          pattern=".*\S.*"
          maxLength={50}
          defaultValue={format?.name}
        />
        <Field
          label="Price per seat ($)"
          name="price"
          type="number"
          required
          min={0.5}
          max={1000}
          step={0.01}
          defaultValue={format && (format.basePriceCents / 100).toFixed(2)}
        />
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : format ? "Save format" : "Add format"}
      </button>
    </form>
  );
}

function TicketTypeItem({
  type,
  onSaved,
}: {
  type: TicketType;
  onSaved: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const remove = useDelete(
    `/admin/ticket-types/${type.ticketTypeID}`,
    `Delete the ${type.name} ticket type?`,
    onSaved,
  );

  return (
    <li>
      <p>
        {type.name}
        {type.note && ` (${type.note})`} ·{" "}
        {type.discountCents ? `${money.format(type.discountCents / 100)} off` : "full price"}
        {type.under18 && " · not for 18+ films"}
      </p>
      <div className="row-actions">
        <button
          className="link"
          onClick={() => setEditing(!editing)}
          aria-expanded={editing}
        >
          {editing ? "Stop editing" : "Edit"}
        </button>
        <button className="link" onClick={remove.run} disabled={remove.busy}>
          Delete
        </button>
        <Status error={remove.error} notice="" />
      </div>
      {editing && <TicketTypeForm type={type} onSaved={onSaved} />}
    </li>
  );
}

function TicketTypeForm({
  type,
  onSaved,
}: {
  type?: TicketType;
  onSaved: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          const body = {
            name: f.name.trim(),
            note: f.note.trim(),
            discountCents: Math.round(Number(f.discount) * 100),
            under18: f.under18 === "on",
          };
          if (type) await api.put(`/admin/ticket-types/${type.ticketTypeID}`, body);
          else {
            await api.post("/admin/ticket-types", body);
            form.reset();
          }
          onSaved();
          return type ? "Ticket type saved." : `${body.name} added.`;
        });
      }}
    >
      <div className="pair">
        <Field
          label="Name, e.g. Child"
          name="name"
          required
          pattern=".*\S.*"
          maxLength={50}
          defaultValue={type?.name}
        />
        <Field
          label="Dollars off"
          name="discount"
          type="number"
          required
          min={0}
          max={1000}
          step={0.01}
          defaultValue={type && (type.discountCents / 100).toFixed(2)}
        />
      </div>
      <Field
        label="Who can have one, e.g. under 15"
        name="note"
        maxLength={100}
        defaultValue={type?.note}
      />
      <label className="check">
        <input type="checkbox" name="under18" defaultChecked={type?.under18} />
        For under-18s, so not sold for 18+ films
      </label>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : type ? "Save ticket type" : "Add ticket type"}
      </button>
    </form>
  );
}

// One form for every seat type's surcharge; saving sends each of them.
function SurchargeForm({
  surcharges,
  onSaved,
}: {
  surcharges: Surcharge[];
  onSaved: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          await Promise.all(
            surcharges.map((s) =>
              api.put(`/admin/surcharges/${s.seatType}`, {
                surchargeCents: Math.round(Number(f[s.seatType]) * 100),
              }),
            ),
          );
          onSaved();
          return "Surcharges saved.";
        })
      }
    >
      <p className="rule">
        Added to the format's price for each seat of that type.
      </p>
      <div className="pair">
        {surcharges.map((s) => (
          <Field
            key={s.seatType}
            label={`${s.seatType[0].toUpperCase()}${s.seatType.slice(1)} seats (+$)`}
            name={s.seatType}
            type="number"
            required
            min={0}
            max={1000}
            step={0.01}
            defaultValue={(s.surchargeCents / 100).toFixed(2)}
          />
        ))}
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Save surcharges"}
      </button>
    </form>
  );
}

// Lists who can use this page, and lets staff add or remove others (but not themselves, so someone always can).
function Staff({
  staff,
  onSaved,
}: {
  staff: StaffMember[];
  onSaved: () => void;
}) {
  const me = useUser().user!.userID;
  const { busy, error, notice, run } = useForm({});

  return (
    <>
      <p className="rule">
        A change reaches someone's session within 15 minutes.
      </p>
      <ul className="showings">
        {staff.map((s) => (
          <StaffItem
            key={s.userID}
            member={s}
            me={s.userID === me}
            onSaved={onSaved}
          />
        ))}
      </ul>
      <form
        className="fields"
        onSubmit={(e) => {
          const form = e.currentTarget;
          run(e, async (f) => {
            const email = f.email.trim();
            await api.put("/admin/staff", { email });
            form.reset();
            onSaved();
            return `${email} is now staff.`;
          });
        }}
      >
        <Field
          label="Email of an account to make staff"
          name="email"
          type="email"
          required
        />
        <Status error={error} notice={notice} />
        <button className="secondary" disabled={busy}>
          {busy ? "Adding…" : "Make staff"}
        </button>
      </form>
    </>
  );
}

function StaffItem({
  member,
  me,
  onSaved,
}: {
  member: StaffMember;
  me: boolean;
  onSaved: () => void;
}) {
  const remove = useDelete(
    `/admin/staff/${member.userID}`,
    `Remove ${member.name} from staff?`,
    onSaved,
  );

  return (
    <li>
      <p>
        <strong>{member.name}</strong> · {member.email}
        {me && " · you"}
      </p>
      {!me && (
        <div className="row-actions">
          <button className="link" onClick={remove.run} disabled={remove.busy}>
            Remove from staff
          </button>
          <Status error={remove.error} notice="" />
        </div>
      )}
    </li>
  );
}

// Finds bookings by the reference a customer shows at the door, scanned or typed, and checks them in.
function CheckIn() {
  const [ref, setRef] = useState("");
  const [scanning, setScanning] = useState(false);
  // The booking just checked in here, so it doesn't look like one that was used before.
  const [done, setDone] = useState("");
  const [busy, setBusy] = useState(false);
  const [checkError, setCheckError] = useState("");
  const {
    data: found,
    error,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ["/admin/bookings", ref],
    queryFn: () => api.get<DoorBooking[]>(`/admin/bookings?ref=${encodeURIComponent(ref)}`),
    enabled: !!ref,
    gcTime: 0,
  });

  function look(text: string) {
    const r = text.trim().toUpperCase();
    setDone("");
    setCheckError("");
    if (r === ref) refetch();
    else setRef(r);
  }

  async function checkIn(b: DoorBooking) {
    setBusy(true);
    setCheckError("");
    try {
      await api.post(`/admin/bookings/${b.bookingID}/check-in`);
      setDone(b.bookingID);
    } catch (err) {
      setCheckError((err as Error).message);
      refetch();
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div>
        <button className="primary" onClick={() => setScanning(!scanning)}>
          {scanning ? "Stop scanning" : "Scan tickets"}
        </button>
      </div>
      {scanning && <Scanner onCode={look} />}
      {found && !found.length && (
        <p className="none" role="status">
          No booking with that reference for a showing that's still on.
        </p>
      )}
      {found && found.length > 0 && (
        <ul className="showings">
          {found.map((b) => {
            const start = new Date(b.startsAt);
            const checkedIn = b.checkedInAt && formatTime(new Date(b.checkedInAt), b.timeZone);
            return (
              <li key={b.bookingID}>
                <p>
                  <strong>{b.name}</strong> · {b.title} ·{" "}
                  {formatDay(start, b.timeZone)},{" "}
                  {formatTime(start, b.timeZone)} · {b.room} · Seats{" "}
                  {b.seats.join(", ")} · {b.tickets}
                </p>
                {done === b.bookingID ? (
                  <p role="status">Checked in.</p>
                ) : checkedIn ? (
                  <p className="error" role="alert">
                    Already checked in at {checkedIn}. These tickets have been used.
                  </p>
                ) : (
                  <div className="row-actions">
                    <button className="primary" onClick={() => checkIn(b)} disabled={busy}>
                      Check in {b.seats.length}{" "}
                      {b.seats.length === 1 ? "person" : "people"}
                    </button>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <Status error={checkError || (error?.message ?? "")} notice="" />
      <form
        className="fields"
        onSubmit={(e) => {
          e.preventDefault();
          look(String(new FormData(e.currentTarget).get("ref")));
        }}
      >
        <Field
          label="Booking reference"
          name="ref"
          required
          pattern="\s*[0-9A-Fa-f]{8}\s*"
          title="8 letters and digits, e.g. 3F9A01BC"
        />
        <button className="secondary" disabled={isFetching}>
          {isFetching ? "Finding…" : "Find booking"}
        </button>
      </form>
    </>
  );
}

function Scanner({ onCode }: { onCode: (text: string) => void }) {
  const { ref, error } = useScanner(onCode);

  return error ? (
    <p className="error" role="alert">
      {error}
    </p>
  ) : (
    <video className="scanner" ref={ref} aria-label="Camera. Point it at a ticket's QR code." />
  );
}
