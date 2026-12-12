import { useLayoutEffect, useRef } from "react";
import { matchPath, useLocation } from "react-router";
import { releaseHold } from "@/lib/api";
import type { Entry } from "@/lib/routes";
import { useUser } from "@/hooks/user";

// On each move to another page, however it's made, releases a hold left behind and moves focus to the new heading.
export function usePageChange() {
  const { user } = useUser();
  const location = useLocation();
  const previous = useRef(location);

  // A layout effect, so a hold is released before the seat map asks which seats are taken.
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
}
