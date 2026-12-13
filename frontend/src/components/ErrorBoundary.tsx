import { Component, type ReactNode } from "react";
import { useTitle } from "@/hooks/title";

// Shows the crash screen in place of the app when rendering throws. React has no hook for this, so it's a class, and it
// logs the error to the console itself.
export class ErrorBoundary extends Component<{ children: ReactNode }, { crashed: boolean }> {
  state = { crashed: false };

  static getDerivedStateFromError() {
    return { crashed: true };
  }

  render() {
    return this.state.crashed ? <CrashScreen /> : this.props.children;
  }
}

// Its links load the page afresh rather than through the router, since the app's own state may be what's broken.
function CrashScreen() {
  useTitle("Something went wrong");
  return (
    <main className="crash">
      <h1 tabIndex={-1}>Something went wrong</h1>
      <p role="alert">
        This page stopped working, and it's our fault, not yours. If you'd just paid, check{" "}
        <a className="link" href="/account">
          your account
        </a>{" "}
        before booking again: your tickets may already be there.
      </p>
      <div className="next">
        <button className="primary" onClick={() => location.reload()}>
          Reload the page
        </button>
        <a className="secondary" href="/">
          See what's showing
        </a>
      </div>
    </main>
  );
}
