import { api, type User } from "@/lib/api";
import { Field } from "@/components/Field";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";
import { useUser } from "@/hooks/user";

// notice is shown until the first attempt to sign in, e.g. that a password was just changed.
export function Login({
  email,
  setEmail,
  notice,
  onSignedIn,
  onForgot,
  onRegister,
}: {
  email: string;
  setEmail: (email: string) => void;
  notice: string;
  onSignedIn?: () => void;
  onForgot: () => void;
  onRegister: () => void;
}) {
  const { setUser } = useUser();
  const { busy, error, run } = useForm({ 401: "Wrong email or password." });

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          await api.post("/auth/login", { email: f.email, password: f.password });
          setUser(await api.get<User>("/user"));
          onSignedIn?.();
          return "";
        })
      }
    >
      <h2 tabIndex={-1}>Sign in</h2>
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
        <Field label="Password" name="password" type="password" required autoComplete="current-password" />
      </div>
      <Status error={error} notice={busy || error ? "" : notice} />
      <div className="actions">
        <button className="primary" disabled={busy}>
          {busy ? "Please wait…" : "Sign in"}
        </button>
        <button type="button" className="secondary" onClick={onForgot}>
          Forgot your password?
        </button>
      </div>
      <div className="switch">
        <button type="button" className="secondary" onClick={onRegister}>
          Create an account
        </button>
      </div>
    </form>
  );
}
