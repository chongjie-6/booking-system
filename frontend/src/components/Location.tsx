import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import {
  Navigate,
  matchPath,
  useLocation,
  useNavigationType,
} from "react-router";
import { releaseHold } from "@/lib/api";
import { useUser } from "@/hooks/user";
import type { Entry } from "@/lib/routes";

// Handles moving between pages: releases abandoned holds, moves focus, and keeps Back off a confirmation's seat map.
export function Location({ children }: { children: ReactNode }) {
  const { user } = useUser();
  const location = useLocation();
  const navigationType = useNavigationType();
  const [shown, setShown] = useState(location);
  const [leftDone, setLeftDone] = useState(false);
  const previous = useRef(location);

  // Back from a confirmation goes to the films, not to a seat map where the user's seats are now booked.
  if (shown !== location) {
    setShown(location);
    setLeftDone(
      navigationType === "POP" && shown.pathname.startsWith("/bookings/"),
    );
  }

  // A layout effect, so a hold is released before the seat map's own effect asks which seats are taken.
  useLayoutEffect(() => {
    const from = previous.current;
    previous.current = location;
    if (from.pathname === location.pathname) return;

    // Leaving checkout any way but by booking releases the holds, so other people can take the seats straight away.
    const checkout = matchPath("/sessions/:eventID/checkout", from.pathname);
    const held = (from.state as Entry | null)?.seats;
    if (checkout && held && user && !location.pathname.startsWith("/bookings/"))
      releaseHold(
        checkout.params.eventID!,
        held.map((s) => s.seatID),
      );

    // Move focus to the new heading so screen readers announce it.
    window.scrollTo(0, 0);
    document
      .querySelector<HTMLElement>("main h1")
      ?.focus({ preventScroll: true });
  }, [location, user]);

  return leftDone ? <Navigate to="/" replace /> : children;
}
