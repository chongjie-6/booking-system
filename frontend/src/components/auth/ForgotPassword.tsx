import { api } from "@/lib/api";
import { Field } from "@/components/Field";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";

// Emails a link that opens ResetPassword.
export function ForgotPassword({
  email,
  setEmail,
  onBack,
}: {
  email: string;
  setEmail: (email: string) => void;
  onBack: () => void;
}) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          await api.post("/auth/password/forgot", { email: f.email });
          return "If that email has an account, we've sent it a link to reset the password.";
        })
      }
    >
      <h2 tabIndex={-1}>Reset your password</h2>
      <Field
        label="Email"
        name="email"
        type="email"
        required
        autoComplete="email"
        value={email}
        onChange={(e) => setEmail(e.target.value)}
      />
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Please wait…" : "Email me a link"}
      </button>
      <p>
        <button type="button" className="link" onClick={() => onBack()}>
          Back to sign in
        </button>
      </p>
    </form>
  );
}
