import type { ReactNode } from "react";
import { Link } from "react-router";
import { BUSINESS, LEGAL_UPDATED } from "@/lib/business";
import { useTitle } from "@/hooks/title";

// The layout the privacy policy and terms share, ending with who to contact.
export function LegalPage({ title, children }: { title: string; children: ReactNode }) {
  useTitle(title);
  return (
    <main className="legal">
      <h1 tabIndex={-1}>{title}</h1>
      <p className="rule">Last updated {LEGAL_UPDATED}</p>
      {children}
      <h2>Contact us</h2>
      <p>
        {BUSINESS.legalName}, ABN {BUSINESS.abn}
        <br />
        {BUSINESS.address}
        <br />
        <a className="link" href={`mailto:${BUSINESS.email}`}>
          {BUSINESS.email}
        </a>
      </p>
    </main>
  );
}

// A link out of a form to a legal page. It opens a new tab, so a half-filled form or the seats held at checkout aren't lost.
export function LegalLink({ to, children }: { to: "/terms" | "/privacy"; children: ReactNode }) {
  return (
    <a className="link" href={to} target="_blank">
      {children}
    </a>
  );
}

export function SiteFooter() {
  return (
    <footer className="site-foot">
      <span>{BUSINESS.name}</span>
      <nav aria-label="Legal">
        <Link className="link" to="/privacy">
          Privacy
        </Link>
        <Link className="link" to="/terms">
          Terms
        </Link>
      </nav>
    </footer>
  );
}
