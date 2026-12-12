import { api, type User } from "@/lib/api";
import { Status } from "@/components/Status";
import { useForm } from "@/hooks/form";
import { useUser } from "@/hooks/user";

// Waits for a click rather than verifying on load, so a mail scanner that opens links can't use the token up.
export function VerifyEmail({
  token,
  onSignedIn,
  onBack,
}: {
  token?: string;
  onSignedIn?: () => void;
  onBack: () => void;
}) {
  const { setUser } = useUser();
  const { busy, error, notice, run } = useForm({});

  return (
    <form
      className="fields"
      onSubmit={(e) =>
        run(e, async () => {
          await api.post("/auth/email/verify", { token });
          setUser(await api.get<User>("/user"));
          onSignedIn?.();
          return "";
        })
      }
    >
      <h2 tabIndex={-1}>Verify your email</h2>
      <Status error={error} notice={notice} />
      <button className="primary" disabled={busy}>
        {busy ? "Please wait…" : "Verify and sign in"}
      </button>
      <p>
        <button type="button" className="link" onClick={() => onBack()}>
          Back to sign in
        </button>
      </p>
    </form>
  );
}
