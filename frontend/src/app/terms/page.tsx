import { Link } from "react-router";
import { LegalPage } from "@/components/Legal";
import { BUSINESS } from "@/lib/business";
import { MAX_SEATS } from "@/lib/data";

// Describes how booking works, so change it along with the hold time, the cancellation cut-off or what's refunded.
export default function Terms() {
  return (
    <LegalPage title="Terms">
      <p>
        These terms cover booking with {BUSINESS.name}, which is run by{" "}
        {BUSINESS.legalName}. By making an account or a booking, you agree to
        them.
      </p>

      <h2>Booking</h2>
      <ul>
        <li>You need an account to book, and can book up to {MAX_SEATS} seats at a time.</li>
        <li>
          We hold your seats for 10 minutes while you pay. They're yours once your
          payment goes through and we give you a booking reference.
        </li>
        <li>
          If we take your payment but can't give you the seats, for example
          because someone else booked them first, we refund you in full.
        </li>
      </ul>

      <h2>Prices</h2>
      <p>
        Prices are in Australian dollars. They depend on the cinema, the format,
        the seat and who it's for, and can change until you pay. The total at
        checkout is what we charge.
      </p>

      <h2>If you cancel</h2>
      <p>
        You can cancel a booking from your account up to an hour before the
        session starts, for a full refund to the card you paid with. It usually
        takes 5 to 10 days to arrive. After that we don't refund a change of
        mind.
      </p>

      <h2>If we cancel</h2>
      <p>If we cancel your session, we refund you in full and email you.</p>

      <h2>At the cinema</h2>
      <ul>
        <li>
          Show the code on your ticket, or your booking reference, at the door.
          Each booking is let in once.
        </li>
        <li>
          Bring proof if you booked a reduced-price ticket, such as a student or
          concession card. Without it, you may need to pay the difference.
        </li>
        <li>
          By law, anyone under 15 needs a parent or guardian with them for an MA
          15+ film, and nobody under 18 can see an R 18+ film, so we don't sell
          child tickets for them. We may ask for ID.
        </li>
      </ul>

      <h2>Your account</h2>
      <p>
        Keep your password to yourself, and tell us if you think someone else has
        used your account. Our{" "}
        <Link className="link" to="/privacy">
          privacy policy
        </Link>{" "}
        says what we do with your information.
      </p>

      <h2>Your rights</h2>
      <p>
        Nothing in these terms takes away your rights under the Australian
        Consumer Law.
      </p>
    </LegalPage>
  );
}
