import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { loadStripe, type Stripe, type StripeElements, type StripePaymentElement } from "@stripe/stripe-js";
import { api, type User } from "@/lib/api";
import type { ChosenSeat } from "@/lib/data";

type Payment = { clientSecret: string; publishableKey: string; amountCents: number };

// Stripe.js loads from Stripe on first use, and only once.
let stripeJS: Promise<Stripe | null> | undefined;

// Stripe's card form is an iframe, so it gets the site's colours and font this way rather than from the stylesheet.
const appearance = {
  theme: "night" as const,
  variables: {
    colorPrimary: "#ff6b2c",
    colorBackground: "#1f1f22",
    colorText: "#ecebe8",
    colorDanger: "#f59aa6",
    fontFamily: "Inter Tight, system-ui, sans-serif",
    borderRadius: "2px",
  },
};
const fonts = [{ cssSrc: "https://fonts.googleapis.com/css2?family=Inter+Tight:wght@400;600&display=swap" }];

// Holds the seats while the user checks out, once they're signed in. holdAgain holds them afresh, e.g. when the user
// asks for more time. Holding them clears the error; failing to sets it.
export function useHold(
  user: User | null | undefined,
  eventID: string,
  seats: ChosenSeat[],
  setError: Dispatch<SetStateAction<Error | null>>,
) {
  const [heldUntil, setHeldUntil] = useState<number>();
  const [holds, setHolds] = useState(0);

  useEffect(() => {
    if (!user) return;
    const seatIDs = seats.map((s) => s.seatID);
    api.put<{ holdSeconds: number }>(`/events/${eventID}/hold`, { seatIDs }).then((r) => {
      setHeldUntil(Date.now() + r.holdSeconds * 1000);
      setError(null);
    }, setError);
  }, [user, eventID, seats, holds, setError]);

  return { heldUntil, holdAgain: () => setHolds((h) => h + 1) };
}

// Starts a payment for the seats once the user is signed in, and shows Stripe's card form for it in box. amount is what
// Stripe will charge, from the server. restart starts again after a failure.
export function useCardForm(user: User | null | undefined, eventID: string, seats: ChosenSeat[]) {
  const box = useRef<HTMLDivElement>(null);
  const [card, setCard] = useState<{ stripe: Stripe; elements: StripeElements }>();
  const [amount, setAmount] = useState<number>();
  const [error, setError] = useState<Error | null>(null);
  const [starts, setStarts] = useState(0);

  useEffect(() => {
    if (!user) return;
    let gone = false;
    let element: StripePaymentElement | undefined;
    const tickets = seats.map((s) => ({ seatID: s.seatID, ticketTypeID: s.ticket.ticketTypeID }));
    api
      .post<Payment>(`/events/${eventID}/payment`, { tickets })
      .then(async (p) => {
        if (!gone) setAmount(p.amountCents);
        const stripe = await (stripeJS ??= loadStripe(p.publishableKey));
        if (!stripe) throw new Error("Couldn't load the card form. Check your connection and try again.");
        if (gone || !box.current) return;
        const elements = stripe.elements({ clientSecret: p.clientSecret, appearance, fonts });
        element = elements.create("payment");
        element.mount(box.current);
        setCard({ stripe, elements });
      })
      .catch((err) => {
        stripeJS = undefined; // so a retry loads Stripe.js again if that's what failed
        if (!gone) setError(err);
      });
    return () => {
      gone = true;
      element?.destroy();
      setCard(undefined);
    };
  }, [user, eventID, seats, starts]);

  function restart() {
    setError(null);
    setStarts((n) => n + 1);
  }

  return { box, card, amount, error, restart };
}

// The whole seconds left until a time, counting down to 0.
export function useSecondsLeft(until: number) {
  const [now, setNow] = useState(Date.now);

  // Tick just after each second boundary of `until`, so the clock never skips or repeats a second.
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    const schedule = () => {
      const ms = (((until - Date.now()) % 1000) + 1000) % 1000;
      timer = setTimeout(() => {
        const t = Date.now();
        setNow(t);
        if (t < until) schedule();
      }, ms + 20);
    };
    schedule();
    return () => clearTimeout(timer);
  }, [until]);

  return Math.max(0, Math.ceil((until - now) / 1000));
}
