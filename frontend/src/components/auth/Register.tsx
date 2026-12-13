import { api, type User } from "@/lib/api";
import { Field } from "@/components/Field";
import { LegalLink } from "@/components/Legal";
import { NewPasswordField } from "@/components/auth/NewPasswordField";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";

export function Register({
  email,
  setEmail,
  onBack,
}: {
  email: string;
  setEmail: (email: string) => void;
  onBack: (notice?: string) => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          const user = await api.post<User>("/auth/register", f);
          onBack(`We've sent a link to ${user.email}. Open it to finish signing up.`);
          return "";
        })
      }
    >
      <h2 tabIndex={-1}>Create an account</h2>
      <div className="pair">
        <Field label="First name" name="firstName" required autoComplete="given-name" />
        <Field label="Last name" name="lastName" required autoComplete="family-name" />
      </div>
      <div className="group">
        <Field
          label="Email"
          name="email"
          type="email"
          required
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <NewPasswordField label="Password" name="password" />
      </div>
      <p className="rule">
        By creating an account you agree to our <LegalLink to="/terms">terms</LegalLink>. Our{" "}
        <LegalLink to="/privacy">privacy policy</LegalLink> says what we do with your details.
      </p>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Please wait…" : "Create account"}
      </button>
      <p>
        <button type="button" className="link" onClick={() => onBack()}>
          Back to sign in
        </button>
      </p>
    </form>
  );
}
