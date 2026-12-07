import { useState } from "react";
import {
  Link,
  Navigate,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type User } from "@/lib/api";
import { Auth } from "@/components/Auth";
import { Drawer } from "@/components/Drawer";
import { Location } from "@/components/Location";
import { Session } from "@/components/Session";
import Checkout from "@/app/sessions/[eventID]/checkout/page";
import Done from "@/app/bookings/[ref]/page";
import Home from "@/app/page";
import Films from "@/app/movies/page";
import Account from "@/app/account/page";
import Admin from "@/app/admin/page";
import SeatPicker from "@/app/sessions/[eventID]/page";
import Sessions from "@/app/sessions/page";
import type { Entry } from "@/lib/routes";

// Reset and verification emails link to /#reset=<token> and /#verify=<token>. Read the token once, then drop it from
// the address bar and history.
const hash = new URLSearchParams(location.hash.slice(1));
const linkMode = hash.has("verify")
  ? "verify"
  : hash.has("reset")
    ? "reset"
    : undefined;
const linkToken = linkMode && hash.get(linkMode)!;
if (linkMode)
  history.replaceState(null, "", location.pathname + location.search);

export default function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const entry = location.state as Entry | null;
  const [signingIn, setSigningIn] = useState(!!linkMode);
  const [drawerOpens, setDrawerOpens] = useState(0);
  const client = useQueryClient();
  const userQuery = useQuery<User | null>({
    queryKey: ["/user"],
    queryFn: () => api.get<User>("/user"),
  });
  const user = userQuery.isError ? null : userQuery.data;
  const setUser = (u: User | null) => client.setQueryData(["/user"], u);
  const [signOutFailed, setSignOutFailed] = useState(false);

  function back(fallback: string) {
    if (entry?.pushed) navigate(-1);
    else navigate(fallback);
  }

  function signOut() {
    setSignOutFailed(false);
    api.post("/auth/logout").then(
      () => setUser(null),
      () => setSignOutFailed(true),
    );
  }

  const chosen = entry?.seats ?? [];

  return (
    <>
      <header className="masthead">
        <Link className="wordmark" to="/">
          Lantern
        </Link>
        {user ? (
          <div className="account">
            {signOutFailed && (
              <span className="error" role="alert">
                Couldn't sign you out. Try again.
              </span>
            )}
            {user.userRole === "admin" && (
              <Link className="link" to="/admin">
                Admin
              </Link>
            )}
            <Link className="link" to="/account">
              {user.firstName}
            </Link>
            <button className="link" onClick={signOut}>
              Sign out
            </button>
          </div>
        ) : (
          user === null && (
            <button
              className="link signin"
              onClick={() => {
                setDrawerOpens((n) => n + 1);
                setSigningIn(true);
              }}
            >
              <svg
                width="20"
                height="20"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                aria-hidden="true"
              >
                <circle cx="12" cy="8" r="4" />
                <path d="M4 21a8 8 0 0 1 16 0" />
              </svg>
              Sign in
            </button>
          )
        )}
      </header>

      {/* A verification link also opens for someone signed in, e.g. after changing their email. */}
      {(user === null || linkMode === "verify") && (
        <Drawer open={signingIn} onClose={() => setSigningIn(false)}>
          {/* Remounted on each open so it starts on sign in; not on close, so it doesn't change mid slide-out.
              Only the first open, from the emailed link, starts on the link's form. */}
          <Auth
            key={drawerOpens}
            mode={(drawerOpens === 0 && linkMode) || "login"}
            token={linkToken}
            onSignedIn={(u) => {
              setUser(u);
              setSigningIn(false);
            }}
          />
        </Drawer>
      )}

      <Location user={user}>
        <Routes>
          <Route path="/" element={<Home />} />
          {["/movies", "/movies/:movie"].map((path) => (
            <Route key={path} path={path} element={<Films />} />
          ))}
          <Route path="/sessions" element={<Sessions />} />
          <Route
            path="/sessions/:eventID"
            element={
              <Session title="Choose seats">
                {(showtime) => (
                  <SeatPicker
                    showtime={showtime}
                    onBack={() => back("/")}
                    onContinue={(seats) =>
                      navigate(`/sessions/${showtime.id}/checkout`, {
                        state: { pushed: true, seats },
                      })
                    }
                  />
                )}
              </Session>
            }
          />
          <Route
            path="/sessions/:eventID/checkout"
            element={
              // Checkout opened from a bookmark has no seats chosen yet.
              chosen.length ? (
                <Session title="Checkout">
                  {(showtime) => (
                    <Checkout
                      showtime={showtime}
                      seats={chosen}
                      user={user}
                      onSignedIn={setUser}
                      onBack={() => back(`/sessions/${showtime.id}`)}
                      onFilms={() => navigate("/")}
                      onBooked={(u, ref, totalCents) => {
                        const booking = {
                          ref,
                          name: u.firstName,
                          email: u.email,
                          showtime,
                          seats: chosen,
                          totalCents,
                        };
                        navigate(`/bookings/${ref}`, {
                          replace: true,
                          state: { booking },
                        });
                      }}
                    />
                  )}
                </Session>
              ) : (
                <Navigate to=".." relative="path" replace />
              )
            }
          />
          <Route
            path="/account"
            element={
              <Account
                user={user}
                onSignedIn={setUser}
                onUpdated={setUser}
                onDeleted={() => {
                  setUser(null);
                  navigate("/");
                }}
              />
            }
          />
          <Route
            path="/admin"
            element={<Admin user={user} onSignedIn={setUser} />}
          />
          <Route path="/bookings/:ref" element={<Done />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Location>
    </>
  );
}
