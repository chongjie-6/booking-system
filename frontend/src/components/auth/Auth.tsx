import { useState } from "react";
import { ForgotPassword } from "@/components/auth/ForgotPassword";
import { Login } from "@/components/auth/Login";
import { Register } from "@/components/auth/Register";
import { ResetPassword } from "@/components/auth/ResetPassword";
import { VerifyEmail } from "@/components/auth/VerifyEmail";

type AuthMode = "login" | "register" | "forgot" | "reset" | "verify";

// Shows one sign-in form at a time and moves between them, keeping the typed email. token comes from the emailed link.
export function Auth({
  mode: startMode = "login",
  token,
  onSignedIn,
}: {
  mode?: AuthMode;
  token?: string;
  onSignedIn?: () => void;
}) {
  const [mode, setMode] = useState(startMode);
  const [email, setEmail] = useState("");
  const [notice, setNotice] = useState("");

  function backToLogin(notice = "") {
    setNotice(notice);
    setMode("login");
  }

  switch (mode) {
    case "login":
      return (
        <Login
          email={email}
          setEmail={setEmail}
          notice={notice}
          onSignedIn={onSignedIn}
          onForgot={() => setMode("forgot")}
          onRegister={() => setMode("register")}
        />
      );
    case "register":
      return <Register email={email} setEmail={setEmail} onBack={backToLogin} />;
    case "forgot":
      return <ForgotPassword email={email} setEmail={setEmail} onBack={backToLogin} />;
    case "reset":
      return <ResetPassword token={token} onBack={backToLogin} />;
    case "verify":
      return <VerifyEmail token={token} onSignedIn={onSignedIn} onBack={backToLogin} />;
  }
}
