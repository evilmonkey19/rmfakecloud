import { useState } from "react";
import styles from "../Settings.module.scss";

export default function PasswordField({
  id,
  name,
  value,
  onChange,
  placeholder,
  autoComplete = "new-password",
  ariaInvalid,
  ariaDescribedBy,
}) {
  const [visible, setVisible] = useState(false);

  return (
    <div className={styles.inputWithButton}>
      <input
        id={id}
        className={styles.input}
        name={name}
        type={visible ? "text" : "password"}
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        autoComplete={autoComplete}
        aria-invalid={ariaInvalid}
        aria-describedby={ariaDescribedBy}
      />
      <button
        type="button"
        className={styles.toggleButton}
        aria-label={visible ? "Hide password" : "Show password"}
        aria-pressed={visible}
        onClick={() => setVisible((v) => !v)}
      >
        {visible ? "Hide" : "Show"}
      </button>
    </div>
  );
}
