import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router";
import { api, loaded, type User } from "@/lib/api";
import { Auth, Field } from "@/components/Auth";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";
import { useUser } from "@/hooks/user";
import { Ticket } from "@/components/Ticket";
import { canCancel, splitBookings, ticketShowtime, type UserBooking } from "@/lib/data";
import { useTitle } from "@/hooks/title";

export default function Account() {
  const { user, setUser } = useUser();
  const navigate = useNavigate();
  useTitle("Your account");

  return (
    <main className="account-page">
      <h1 tabIndex={-1}>Your account</h1>
      {user ? (
        <>
          <Bookings userID={user.userID} />
          <div className="settings">
            <Details key={user.userID} user={user} onUpdated={setUser} />
            <Email user={user} onUpdated={setUser} />
            <Password />
            <DeleteAccount
              onDeleted={() => {
                setUser(null);
                navigate("/");
              }}
            />
          </div>
        </>
      ) : user === null ? (
        <section>
          <p>Sign in to see your bookings and change your details.</p>
          <Auth />
        </section>
      ) : (
        <p className="none" role="status">
          Loading…
        </p>
      )}
    </main>
  );
}

// Keyed by user, so someone signing in after someone else on this tab never sees the other's bookings.
function Bookings({ userID }: { userID: string }) {
  const query = useQuery({
    queryKey: ["/bookings", userID],
    queryFn: async () => (await api.get<UserBooking[] | null>("/bookings")) ?? [],
  });
  const list = loaded(query);
  const [cancelling, setCancelling] = useState("");
  const [cancelError, setCancelError] = useState("");
  const [cancelled, setCancelled] = useState("");

  if (list === undefined)
    return (
      <p className="none" role="status">
        Loading your bookings…
      </p>
    );
  if (list === null)
    return (
      <p className="error" role="alert">
        Couldn't load your bookings.{" "}
        <button className="link" onClick={() => query.refetch()}>
          Try again
        </button>
      </p>
    );

  // now is when they loaded, which decides what's upcoming and what can still be cancelled.
  const now = query.dataUpdatedAt;
  const { upcoming, past } = splitBookings(list, now);

  async function cancel(b: UserBooking) {
    if (!confirm(`Cancel your booking for ${b.title}? Your seats will be freed and you'll get a full refund.`)) return;
    setCancelling(b.bookingID);
    setCancelError("");
    setCancelled("");
    try {
      await api.del(`/bookings/${b.bookingID}`);
      setCancelled(`Your booking for ${b.title} is cancelled. The refund takes 5 to 10 days to reach your card.`);
      query.refetch();
    } catch (err) {
      setCancelError((err as Error).message);
    } finally {
      setCancelling("");
    }
  }

  return (
    <>
      <section>
        <h2>Upcoming</h2>
        <Status error={cancelError} notice={cancelled} />
        {upcoming.length ? (
          <BookingList bookings={upcoming} now={now} cancelling={cancelling} onCancel={cancel} />
        ) : (
          <p className="none">
            No upcoming bookings.{" "}
            <Link className="link" to="/">
              See what's showing
            </Link>
          </p>
        )}
      </section>
      {past.length > 0 && (
        <section>
          <h2>Past</h2>
          <BookingList bookings={past} now={now} past />
        </section>
      )}
    </>
  );
}

function BookingList({
  bookings,
  now,
  past,
  cancelling,
  onCancel,
}: {
  bookings: UserBooking[];
  now: number;
  past?: boolean;
  cancelling?: string;
  onCancel?: (b: UserBooking) => void;
}) {
  return (
    <ul className={past ? "bookings past" : "bookings"}>
      {bookings.map((b) => (
        <li key={b.bookingID}>
          <Ticket showtime={ticketShowtime(b)} seats={b.seats} totalCents={b.totalCents} bookingRef={b.ref} />
          {onCancel && canCancel(b, now) && (
            <button className="link" onClick={() => onCancel(b)} disabled={!!cancelling}>
              {cancelling === b.bookingID ? "Cancelling…" : `Cancel booking ${b.ref}`}
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

function Details({ user, onUpdated }: { user: User; onUpdated: (u: User) => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          const body = { firstName: f.firstName.trim(), lastName: f.lastName.trim() };
          onUpdated(await api.patch<User>("/user", body));
          return "Details saved.";
        })
      }
    >
      <h2>Your details</h2>
      <div className="pair">
        <Field label="First name" name="firstName" required pattern=".*\S.*" defaultValue={user.firstName} autoComplete="given-name" />
        <Field label="Last name" name="lastName" required pattern=".*\S.*" defaultValue={user.lastName} autoComplete="family-name" />
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Save details"}
      </button>
    </form>
  );
}

// Changing the email needs the password and only happens once a link sent to the new address is opened, so a typo can't
// lock the user out. The old address is told then, so a stolen session can't quietly take the account.
function Email({ user, onUpdated }: { user: User; onUpdated: (u: User) => void }) {
  const { busy, error, notice, run } = useForm({
    403: "Your current password is wrong.",
    409: "That email is already used by another account.",
  });
  // Shown until the link is opened, after a reload too.
  const pending = user.pendingEmail
    ? `We've sent a link to ${user.pendingEmail}. Your email changes when you open it; until then, sign in with ${user.email}.`
    : "";

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const password = e.currentTarget.elements.namedItem("currentPassword") as HTMLInputElement;
        run(e, async (f) => {
          if (f.email.trim().toLowerCase() === user.email.toLowerCase()) return "That's already your email.";
          onUpdated(await api.post<User>("/auth/email", { email: f.email.trim(), currentPassword: f.currentPassword }));
          password.value = "";
          return "";
        });
      }}
    >
      <h2>Email</h2>
      <div className="group">
        <Field label="Email" name="email" type="email" required defaultValue={user.email} autoComplete="email" />
        <Field label="Current password" name="currentPassword" type="password" required autoComplete="current-password" />
      </div>
      <Status error={error} notice={notice || pending} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Change email"}
      </button>
    </form>
  );
}

function Password() {
  const { busy, error, notice, run } = useForm({ 403: "Your current password is wrong." });
  const ruleId = useId();

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        const form = e.currentTarget;
        run(e, async (f) => {
          await api.post("/auth/password", { currentPassword: f.currentPassword, newPassword: f.newPassword });
          form.reset();
          return "Password changed. Every other device has been signed out.";
        });
      }}
    >
      <h2>Change password</h2>
      <div className="group">
        <Field label="Current password" name="currentPassword" type="password" required autoComplete="current-password" />
        <div>
          <Field
            label="New password"
            name="newPassword"
            type="password"
            required
            minLength={8}
            maxLength={72}
            autoComplete="new-password"
            aria-describedby={ruleId}
          />
          <p className="rule" id={ruleId}>
            At least 8 characters.
          </p>
        </div>
      </div>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Change password"}
      </button>
    </form>
  );
}

function DeleteAccount({ onDeleted }: { onDeleted: () => void }) {
  const { busy, error, notice, run } = useForm({ 403: "Your password is wrong." });

  return (
    <form
      className="fields"
      onSubmit={(e) => {
        if (!confirm("Delete your account and its booking history? This can't be undone.")) return e.preventDefault();
        run(e, async (f) => {
          await api.del("/auth/account", { password: f.password });
          onDeleted();
          return "";
        });
      }}
    >
      <h2>Delete account</h2>
      <p className="rule">Your details and past bookings are deleted. Cancel any upcoming bookings first.</p>
      <Field label="Password" name="password" type="password" required autoComplete="current-password" />
      <Status error={error} notice={notice} />
      <button className="secondary" disabled={busy}>
        {busy ? "Deleting…" : "Delete account"}
      </button>
    </form>
  );
}
