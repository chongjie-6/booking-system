import { useState, type ReactNode } from "react";
import { Navigate, useLocation, useNavigationType } from "react-router";
import { usePageChange } from "@/hooks/page";

// Handles moving between pages: releases abandoned holds, moves focus, and keeps Back off a confirmation's seat map.
export function Location({ children }: { children: ReactNode }) {
  const location = useLocation();
  const navigationType = useNavigationType();
  const [shown, setShown] = useState(location);
  const [leftDone, setLeftDone] = useState(false);
  usePageChange();

  // Back from a confirmation goes to the films, not to a seat map where the user's seats are now booked.
  if (shown !== location) {
    setShown(location);
    setLeftDone(
      navigationType === "POP" && shown.pathname.startsWith("/bookings/"),
    );
  }

  return leftDone ? <Navigate to="/" replace /> : children;
}
