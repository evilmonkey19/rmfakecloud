import { useState } from "react";
import { toast } from "react-toastify";
import styles from "../Settings.module.scss";
import apiservice from "../../services/api.service";
import { useAuthState } from "../../common/useAuthContext";
import PasswordField from "./PasswordField";
import { logout } from "../../common/actions";

export default function ResetPassword() {
  const { state: { user }, dispatch } = useAuthState();
  const userId = user.UserID || user.Email;

  const [form, setForm] = useState({
    currentPassword: "",
    newPassword: "",
    confirmNewPassword: "",
  });
  const [errors, setErrors] = useState({});
  const [serverError, setServerError] = useState("");
  const [busy, setBusy] = useState(false);

  function handleChange({ target }) {
    setForm((prev) => ({ ...prev, [target.name]: target.value }));
    setErrors((prev) => {
      if (!prev[target.name] && !prev.form) return prev;
      const next = { ...prev };
      delete next[target.name];
      delete next.form;
      return next;
    });
    setServerError("");
  }

  function validate() {
    const next = {};
    if (!form.currentPassword) next.currentPassword = "Current password is required.";
    if (!form.newPassword) next.newPassword = "New password is required.";
    if (!form.confirmNewPassword) next.confirmNewPassword = "Confirm your new password.";
    else if (form.confirmNewPassword !== form.newPassword)
      next.confirmNewPassword = "Passwords do not match.";
    return next;
  }

  async function handleSubmit(event) {
    event.preventDefault();
    const nextErrors = validate();
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;

    setBusy(true);
    setServerError("");
    try {
      const response = await apiservice.resetPassword({
        userid: userId,
        currentPassword: form.currentPassword,
        newPassword: form.newPassword,
        confirmNewPassword: form.confirmNewPassword,
      });
      if (response.ok) {
        toast.success("Password changed");
        await logout(dispatch);
        return;
      }
      let message = `Could not change password (HTTP ${response.status})`;
      try {
        const data = await response.json();
        if (data?.error) message = data.error;
      } catch (e) {
        // keep status message
      }
      setServerError(message);
    } catch (error) {
      setServerError(error.message || String(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={styles.section} aria-labelledby="reset-password-heading">
      <h2 id="reset-password-heading" className={styles.sectionTitle}>
        Reset password
      </h2>
      <div className={`${styles.card} ${styles.sectionCard}`}>
        <form className={styles.form} onSubmit={handleSubmit} autoComplete="off">
          {serverError ? (
            <div className={styles.errorAlert} role="alert">
              {serverError}
            </div>
          ) : null}

          <div className={styles.field}>
            <label className={styles.label} htmlFor="current-password">
              Current password
            </label>
            <input
              id="current-password"
              className={styles.input}
              name="currentPassword"
              type="password"
              autoComplete="current-password"
              placeholder="Current password"
              value={form.currentPassword}
              onChange={handleChange}
              aria-invalid={Boolean(errors.currentPassword)}
              aria-describedby={errors.currentPassword ? "current-password-error" : undefined}
            />
            {errors.currentPassword ? (
              <span id="current-password-error" className={styles.fieldError} role="alert">
                {errors.currentPassword}
              </span>
            ) : null}
          </div>

          <div className={styles.field}>
            <label className={styles.label} htmlFor="new-password">
              New password
            </label>
            <PasswordField
              id="new-password"
              name="newPassword"
              placeholder="New password"
              value={form.newPassword}
              onChange={handleChange}
              ariaInvalid={Boolean(errors.newPassword)}
              ariaDescribedBy={errors.newPassword ? "new-password-error" : undefined}
            />
            {errors.newPassword ? (
              <span id="new-password-error" className={styles.fieldError} role="alert">
                {errors.newPassword}
              </span>
            ) : null}
          </div>

          <div className={styles.field}>
            <label className={styles.label} htmlFor="confirm-password">
              Confirm new password
            </label>
            <PasswordField
              id="confirm-password"
              name="confirmNewPassword"
              placeholder="Confirm new password"
              value={form.confirmNewPassword}
              onChange={handleChange}
              ariaInvalid={Boolean(errors.confirmNewPassword)}
              ariaDescribedBy={errors.confirmNewPassword ? "confirm-password-error" : undefined}
            />
            {errors.confirmNewPassword ? (
              <span id="confirm-password-error" className={styles.fieldError} role="alert">
                {errors.confirmNewPassword}
              </span>
            ) : null}
          </div>

          <div className={styles.formActions}>
            <button type="submit" className={styles.primaryButton} disabled={busy}>
              {busy ? "Saving…" : "Change password"}
            </button>
          </div>
        </form>
      </div>
    </section>
  );
}
