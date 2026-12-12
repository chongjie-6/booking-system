import { useState } from "react";
import { Link } from "react-router";
import { UserRound } from "lucide-react";
import { api } from "@/lib/api";
import { useUser } from "@/hooks/user";
import { Auth } from "@/components/auth/Auth";
import { Drawer } from "@/components/Drawer";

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

export function Header() {
  const { user, isSignedOut, setUser } = useUser();
  const [signOutFailed, setSignOutFailed] = useState(false);
  const [signingIn, setSigningIn] = useState(!!linkMode);
  const [drawerOpens, setDrawerOpens] = useState(0);

  function signOut() {
    setSignOutFailed(false);
    api.post("/auth/logout").then(
      () => setUser(null),
      () => setSignOutFailed(true),
    );
  }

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
          isSignedOut && (
            <button
              className="link signin"
              onClick={() => {
                setDrawerOpens((n) => n + 1);
                setSigningIn(true);
              }}
            >
              <UserRound size={20} aria-hidden="true" />
              Sign in
            </button>
          )
        )}
      </header>

      {/* A verification link also opens for someone signed in, e.g. after changing their email. */}
      {(isSignedOut || linkMode === "verify") && (
        <Drawer open={signingIn} onClose={() => setSigningIn(false)}>
          <Auth
            key={drawerOpens}
            mode={(drawerOpens === 0 && linkMode) || "login"}
            token={linkToken}
            onSignedIn={() => setSigningIn(false)}
          />
        </Drawer>
      )}
    </>
  );
}
