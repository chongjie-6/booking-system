import { Link } from "react-router";
import { LegalPage } from "@/components/Legal";
import { BUSINESS } from "@/lib/business";

// Describes what the code does, so change it along with what's stored, sent to other companies or kept in the browser.
export default function Privacy() {
  return (
    <LegalPage title="Privacy policy">
      <p>
        {BUSINESS.legalName} runs {BUSINESS.name}. This page says what we
        collect when you use this site, why, and who else sees it.
      </p>

      <h2>What we keep</h2>
      <ul>
        <li>
          <strong>Your account:</strong> your name, your email address, and your
          password in a scrambled form that nobody can read, including us.
        </li>
        <li>
          <strong>Your bookings:</strong> the session, your seats, the type of
          each ticket (such as child or concession), what you paid, and when you
          were checked in at the door.
        </li>
        <li>
          <strong>Your sign-ins:</strong> the IP address, the browser, and a code
          that recognises that browser next time. We use these to email you when
          someone signs in from somewhere new. Each record is deleted within 6
          weeks.
        </li>
        <li>
          <strong>Server logs:</strong> the IP address, time and page of each
          request, to keep the site running and secure.
        </li>
      </ul>

      <h2>What we don't keep</h2>
      <ul>
        <li>
          <strong>Your card details</strong> go straight to Stripe. We never see
          the full number.
        </li>
        <li>
          <strong>Your location</strong> stays in your browser. If you choose “Use
          my location”, it only sorts our cinemas by distance.
        </li>
      </ul>
      <p>We don't run advertising or analytics on this site.</p>

      <h2>Who else sees it</h2>
      <ul>
        <li>
          <strong>Stripe</strong> takes payments and refunds. It gets your card
          details, the amount, and codes for your account, session, seats and
          ticket types. Its code runs on our pages and looks for signs of fraud.
        </li>
        <li>
          <strong>Resend</strong> delivers our emails, so it gets your name, email
          address and what the email says, such as your tickets.
        </li>
        <li>
          <strong>Google Fonts, TMDB and YouTube</strong> supply our fonts, film
          pictures and trailers. Your browser loads these from them directly, so
          they see your IP address.
        </li>
      </ul>
      <p>
        These companies may store information outside Australia. We don't sell
        your information to anyone.
      </p>

      <h2>Cookies</h2>
      <p>
        We set three cookies, all for signing in: two keep you signed in, for 15
        minutes and 7 days at a time, and one recognises your browser for a year.
        Your browser also remembers the cinemas you last chose. Stripe sets its
        own cookies to spot fraud, and YouTube may store information when a
        trailer plays.
      </p>

      <h2>Your choices</h2>
      <p>
        You can change your name and email, cancel bookings and delete your
        account on{" "}
        <Link className="link" to="/account">
          your account page
        </Link>
        . Deleting it removes your details, bookings and sign-in records straight
        away. Copies in our email queue go within two weeks, and Stripe keeps its
        own payment records.
      </p>
      <p>
        To see or correct what we hold about you, or to complain about how we've
        handled it, email us. If you're not happy with our answer, you can
        complain to the{" "}
        <a className="link" href="https://www.oaic.gov.au/privacy/privacy-complaints">
          Office of the Australian Information Commissioner
        </a>
        .
      </p>
    </LegalPage>
  );
}
