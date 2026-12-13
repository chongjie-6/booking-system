import { useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { api, ApiError, type User } from "@/lib/api";
import type { Entry } from "@/lib/routes";
import { Auth } from "@/components/auth/Auth";
import { useBack } from "@/hooks/back";
import { useCardForm, useHold, useSecondsLeft } from "@/hooks/checkout";
import { useUser } from "@/hooks/user";
import { money, ticketSummary, totalCents, type ChosenSeat, type Showtime } from "@/lib/data";
import { LegalLink } from "@/components/Legal";
import { Still, TmdbCredit } from "@/components/Poster";
import { Steps } from "@/components/Steps";
import { Ticket } from "@/components/Ticket";

// The hold timer warns this long before the seats are released. WCAG 2.2.1 asks for at least 20 seconds.
const HOLD_WARNING_SECONDS = 120;

export default function Checkout({ showtime, seats }: { showtime: Showtime; seats: ChosenSeat[] }) {
  const { user, isSignedOut } = useUser();
  const navigate = useNavigate();
  const back = useBack();
  const onBack = () => back(`/sessions/${showtime.id}`);
  // Past the tickets page, back to the seat map, which drops the seats someone else took.
  const pushed = (useLocation().state as Entry | null)?.pushed;
  const toSeats = () => (pushed ? navigate(-2) : navigate(`/sessions/${showtime.id}`));
  const [error, setError] = useState<Error | null>(null);
  const [busy, setBusy] = useState(false);
  const { heldUntil, holdAgain } = useHold(user, showtime.id, seats, setError);
  // startError is kept apart from error, so a hold that succeeds afterwards doesn't clear it.
  const { box, card, amount, error: startError, restart } = useCardForm(user, showtime.id, seats);
  // Until what Stripe will charge is known, the seats' prices from the seat map.
  const price = amount ?? totalCents(seats);
  // Paid, but the booking didn't come back. Stripe's webhook makes it, so it shows up in the account soon.
  const [paid, setPaid] = useState(false);
  const shown = error ?? startError;
  const status = shown instanceof ApiError ? shown.status : 0;

  async function pay(u: User) {
    if (!card) return;
    setBusy(true);
    setError(null);
    const result = await card.stripe.confirmPayment({ elements: card.elements, redirect: "if_required" });
    if (result.error) {
      setError(new Error(result.error.message ?? "Your payment didn't go through. Please try again."));
      setBusy(false);
      return;
    }
    try {
      const { ref } = await api.post<{ ref: string }>(`/events/${showtime.id}/bookings`, { paymentIntentID: result.paymentIntent.id });
      const booking = { ref, name: u.firstName, email: u.email, showtime, seats, tickets: ticketSummary(seats), totalCents: price };
      navigate(`/bookings/${ref}`, { replace: true, state: { booking } });
    } catch (err) {
      // 409 and 404 mean the booking couldn't be made and the payment was refunded; anything else, it's still coming.
      const s = err instanceof ApiError ? err.status : 0;
      if (s === 409 || s === 404) setError(err as Error);
      else setPaid(true);
      setBusy(false);
    }
  }

  function retry(u: User) {
    if (startError) restart();
    else pay(u);
  }

  return (
    <main>
      <button className="back" onClick={onBack} disabled={busy}>
        Change tickets
      </button>
      <Steps at={2} disabled={busy} />
      <h1 tabIndex={-1}>Confirm your booking</h1>
      <div className="checkout">
        {user && paid ? (
          <div className="fields">
            <p role="status">
              Your payment went through. We're finishing your booking and will
              email your tickets to {user.email}.
            </p>
            <Link className="link" to="/account">
              See your bookings
            </Link>
          </div>
        ) : user ? (
          <div className="fields">
            <p>
              Booking as {user.firstName} {user.lastName}. We'll send your
              tickets to {user.email}.
            </p>
            <div className="card" ref={box} />
            <p className="rule">
              Cancel from your account up to an hour before the session for a
              full refund. By paying you agree to our{" "}
              <LegalLink to="/terms">terms</LegalLink>.
            </p>
            {amount !== undefined && amount !== totalCents(seats) && (
              <p className="hint" role="status">
                Prices changed since you chose your seats, so the total is now {money.format(amount / 100)}.
              </p>
            )}
            {!card && !shown && (
              <p className="none" role="status">
                Loading the card form…
              </p>
            )}
            {heldUntil && status !== 409 && status !== 404 && (
              <HoldTimer until={heldUntil} onExtend={holdAgain} />
            )}
            {shown && (
              <p className="error" role="alert">
                {shown.message}
              </p>
            )}
            {status === 409 ? (
              <button className="primary" onClick={toSeats}>
                Choose other seats
              </button>
            ) : status === 404 ? (
              <button className="primary" onClick={() => navigate("/")}>
                Choose another session
              </button>
            ) : (
              <button
                className="primary"
                onClick={() => (shown ? retry(user) : pay(user))}
                disabled={busy || (!card && !shown)}
              >
                {busy ? "Paying…" : shown ? "Try again" : `Pay ${money.format(price / 100)}`}
              </button>
            )}
          </div>
        ) : isSignedOut ? (
          <Auth />
        ) : (
          <p className="none" role="status">
            Loading…
          </p>
        )}
        <div>
          <Still path={showtime.movie.backdropPath} />
          <Ticket showtime={showtime} seats={seats} tickets={ticketSummary(seats)} totalCents={price} />
        </div>
      </div>
      {showtime.movie.backdropPath && <TmdbCredit />}
    </main>
  );
}

// Counts down the seat hold. Only the warning is a live region, so screen readers hear it once, not every second.
function HoldTimer({
  until,
  onExtend,
}: {
  until: number;
  onExtend: () => void;
}) {
  const left = useSecondsLeft(until);
  const clock = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;

  return (
    <div className={left <= HOLD_WARNING_SECONDS ? "hold warn" : "hold"}>
      <p>
        {left ? (
          <>
            Seats held for <strong>{clock}</strong>
          </>
        ) : (
          "Your seats are no longer held."
        )}
      </p>
      {left <= HOLD_WARNING_SECONDS && (
        <>
          <p role="alert">
            {left
              ? "Your seats will be released soon."
              : "Someone else could book them now."}
          </p>
          <button className="link" onClick={onExtend}>
            {left ? "I need more time" : "Hold my seats again"}
          </button>
        </>
      )}
    </div>
  );
}
