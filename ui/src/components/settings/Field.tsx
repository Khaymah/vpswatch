import { useId, type ReactNode } from "react";
import { getLang, isolateLatin, t } from "../../i18n";

const plain = (s: string | null | undefined): string => (s ? (getLang() === "ar" ? isolateLatin(s) : s) : "");

export interface ControlProps {
  id: string;
  "aria-describedby": string | undefined;
  "aria-invalid": true | undefined;
}

interface FieldProps {
  label: string;
  help?: string;
  def?: string;
  error?: string | null;
  className?: string;
  children: (p: ControlProps) => ReactNode;
}

export function Field({ label, help, def, error, className, children }: FieldProps) {
  const id = useId();
  const hint = help || def ? `${id}-hint` : undefined;
  const err = error ? `${id}-err` : undefined;
  const describedBy = [hint, err].filter(Boolean).join(" ") || undefined;
  return (
    <div className={`field ${className ?? ""}`}>
      <label className="field-label" htmlFor={id}>
        {label}
      </label>
      {children({ id, "aria-describedby": describedBy, "aria-invalid": error ? true : undefined })}
      {hint && (
        <span id={hint} className="field-help">
          {plain(help)}
          {help && def ? " " : ""}
          {def && <span className="field-default">{t("settings.default", { v: def })}</span>}
        </span>
      )}
      {err && (
        <span id={err} className="field-error" role="alert" dir="auto">
          {plain(error)}
        </span>
      )}
    </div>
  );
}

export function Check({ checked, onChange, children, disabled }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode; disabled?: boolean }) {
  return (
    <label className="check">
      <input type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span>{children}</span>
    </label>
  );
}
