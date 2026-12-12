import { api } from "@/lib/api";
import { NewPasswordField } from "@/components/auth/NewPasswordField";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";

// Opened from the link ForgotPassword emails, which carries the token.
export function ResetPassword({ token, onBack }: { token?: string; onBack: (notice?: string) => void }) {
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async (f) => {
          await api.post("/auth/password/reset", { token, newPassword: f.newPassword });
          onBack("Password changed. Sign in with your new password.");
          return "";
        })
      }
    >
      <h2 tabIndex={-1}>Choose a new password</h2>
      <NewPasswordField label="New password" name="newPassword" />
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Please wait…" : "Save password"}
      </button>
      <p>
        <button type="button" className="link" onClick={() => onBack()}>
          Back to sign in
        </button>
      </p>
    </form>
  );
}
