import { useId } from "react";
import { Field } from "@/components/Field";

// A field for choosing a password, with the length rule shown under it.
export function NewPasswordField({ label, name }: { label: string; name: string }) {
  const ruleId = useId();
  return (
    <div>
      <Field
        label={label}
        name={name}
        type="password"
        required
        minLength={8}
        maxLength={72}
        autoComplete="new-password"
        aria-describedby={ruleId}
      />
      <p className="rule" id={ruleId}>
        At least 8 characters.
      </p>
    </div>
  );
}
