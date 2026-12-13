import { useLocation, useNavigate, useParams } from "react-router";
import type { Entry } from "@/lib/routes";

const STEPS = ["Seats", "Tickets", "Payment", "Confirmed"];

// Where the user is in booking, so they know what comes next. Until it's booked, an earlier step goes back to its page.
export function Steps({ at, disabled }: { at: number; disabled?: boolean }) {
  const navigate = useNavigate();
  const { eventID } = useParams();
  const pushed = (useLocation().state as Entry | null)?.pushed;

  return (
    <ol className="steps" aria-label="Booking progress">
      {STEPS.map((s, i) => (
        <li key={s} aria-current={i === at ? "step" : undefined}>
          {i < at && eventID ? (
            <button
              className="link"
              disabled={disabled}
              onClick={() => (pushed ? navigate(i - at) : navigate(`/sessions/${eventID}`))}
            >
              {s}
            </button>
          ) : (
            s
          )}
        </li>
      ))}
    </ol>
  );
}
