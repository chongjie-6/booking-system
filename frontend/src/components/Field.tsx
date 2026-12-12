import { useState, type InputHTMLAttributes } from "react";
import { Eye, EyeOff } from "lucide-react";

// The label sits inside the input like a placeholder, then shrinks above the text once the input has focus or a value.
export function Field({
  label,
  type,
  ...props
}: { label: string } & InputHTMLAttributes<HTMLInputElement>) {
  const [shown, setShown] = useState(false);
  const password = type === "password";
  return (
    <label className="float">
      <span>{label}</span>
      <input {...props} type={password && shown ? "text" : type} placeholder=" " />
      {password && (
        <button
          type="button"
          className="link"
          aria-label={shown ? "Hide password" : "Show password"}
          onClick={() => setShown(!shown)}
        >
          {shown ? <EyeOff size={20} aria-hidden="true" /> : <Eye size={20} aria-hidden="true" />}
        </button>
      )}
    </label>
  );
}
