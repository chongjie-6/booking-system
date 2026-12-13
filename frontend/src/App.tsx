import { Navigate, Route, Routes, useLocation } from "react-router";
import { Header } from "@/components/Header";
import { SiteFooter } from "@/components/Legal";
import { Location } from "@/components/Location";
import { Session } from "@/components/Session";
import Checkout from "@/app/sessions/[eventID]/checkout/page";
import Done from "@/app/bookings/[ref]/page";
import Home from "@/app/page";
import Films from "@/app/movies/page";
import ComingSoon from "@/app/movies/coming-soon/page";
import Account from "@/app/account/page";
import Admin from "@/app/admin/page";
import SeatPicker from "@/app/sessions/[eventID]/page";
import Tickets from "@/app/sessions/[eventID]/tickets/page";
import Sessions from "@/app/sessions/page";
import Privacy from "@/app/privacy/page";
import Terms from "@/app/terms/page";
import type { Entry } from "@/lib/routes";

export default function App() {
  const chosen = (useLocation().state as Entry | null)?.seats ?? [];

  return (
    <>
      <Header />
      <Location>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/movies" element={<Films />} />
          <Route path="/movies/coming-soon" element={<ComingSoon />} />
          <Route path="/movies/:movie" element={<Films />} />
          <Route path="/sessions" element={<Sessions />} />
          <Route
            path="/sessions/:eventID"
            element={
              <Session title="Choose seats">
                {(showtime) => <SeatPicker showtime={showtime} />}
              </Session>
            }
          />
          <Route
            path="/sessions/:eventID/tickets"
            element={
              chosen.length ? (
                <Session title="Choose tickets">
                  {(showtime) => <Tickets showtime={showtime} seats={chosen} />}
                </Session>
              ) : (
                <Navigate to=".." relative="path" replace />
              )
            }
          />
          <Route
            path="/sessions/:eventID/checkout"
            element={
              chosen.length ? (
                <Session title="Checkout">
                  {(showtime) => (
                    <Checkout showtime={showtime} seats={chosen} />
                  )}
                </Session>
              ) : (
                <Navigate to=".." relative="path" replace />
              )
            }
          />
          <Route path="/account" element={<Account />} />
          <Route path="/admin/:cinemaID?/:area?" element={<Admin />} />
          <Route path="/bookings/:ref" element={<Done />} />
          <Route path="/privacy" element={<Privacy />} />
          <Route path="/terms" element={<Terms />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Location>
      <SiteFooter />
    </>
  );
}
