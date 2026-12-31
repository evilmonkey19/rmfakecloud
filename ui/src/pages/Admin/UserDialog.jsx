import { useState } from "react";
import Dialog from "../../components/Dialog";
import apiService from "../../services/api.service";
import styles from "../Settings.module.scss";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const USERID_RE = /^[a-zA-Z0-9.@_-]+$/;

export default function UserDialog({ mode, user, onClose, onSaved }) {
  const editing = mode === "edit" && Boolean(user);
  const [form, setForm] = useState({
    userid: user?.userid || "",
    email: user?.email || "",
    password: "",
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
    if (!editing) {
      const id = form.userid.trim();
      if (!id) next.userid = "User ID is required.";
      else if (!USERID_RE.test(id))
        next.userid = "Use only letters, numbers, and . @ _ -";
    }
    const email = form.email.trim();
    if (!email) next.email = "Email is required.";
    else if (!EMAIL_RE.test(email)) next.email = "Enter a valid email address.";
    if (!editing && !form.password) next.password = "Password is required.";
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
      if (editing) {
        await apiService.updateuser({
          userid: user.userid,
          email: form.email.trim(),
          newpassword: form.password,
        });
      } else {
        await apiService.createuser({
          userid: form.userid.trim(),
          email: form.email.trim(),
          newpassword: form.password,
        });
      }
      onSaved?.(editing ? "updated" : "created", form.userid.trim());
    } catch (error) {
      setServerError(error.message || String(error));
      setBusy(false);
    }
  }

  return (
    <Dialog
      open
      title={editing ? `Edit ${user.userid}` : "New user"}
      onClose={busy ? () => {} : onClose}
      width={460}
      footer={
        <>
          <button
            type="button"
            className={styles.ghostButton}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="user-form"
            className={styles.primaryButton}
            disabled={busy}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <form id="user-form" className={styles.form} onSubmit={handleSubmit} autoComplete="off" noValidate>
        {serverError ? (
          <div className={styles.errorAlert} role="alert">
            {serverError}
          </div>
        ) : null}

        <div className={styles.field}>
          <label className={styles.label} htmlFor="user-userid">
            User ID
          </label>
          <input
            id="user-userid"
            data-autofocus={editing ? undefined : "true"}
            className={styles.input}
            name="userid"
            type="text"
            value={form.userid}
            onChange={handleChange}
            disabled={editing}
            autoComplete="off"
            aria-invalid={Boolean(errors.userid)}
            aria-describedby={errors.userid ? "user-userid-error" : undefined}
          />
          {errors.userid ? (
            <span id="user-userid-error" className={styles.fieldError} role="alert">
              {errors.userid}
            </span>
          ) : null}
        </div>

        <div className={styles.field}>
          <label className={styles.label} htmlFor="user-email">
            Email
          </label>
          <input
            id="user-email"
            data-autofocus={editing ? "true" : undefined}
            className={styles.input}
            name="email"
            type="email"
            value={form.email}
            onChange={handleChange}
            autoComplete="off"
            aria-invalid={Boolean(errors.email)}
            aria-describedby={errors.email ? "user-email-error" : undefined}
          />
          {errors.email ? (
            <span id="user-email-error" className={styles.fieldError} role="alert">
              {errors.email}
            </span>
          ) : null}
        </div>

        <div className={styles.field}>
          <label className={styles.label} htmlFor="user-password">
            {editing ? "New password" : "Password"}
          </label>
          <input
            id="user-password"
            className={styles.input}
            name="password"
            type="password"
            value={form.password}
            onChange={handleChange}
            autoComplete="new-password"
            placeholder={editing ? "Leave blank to keep current password" : ""}
            aria-invalid={Boolean(errors.password)}
            aria-describedby={errors.password ? "user-password-error" : undefined}
          />
          {errors.password ? (
            <span id="user-password-error" className={styles.fieldError} role="alert">
              {errors.password}
            </span>
          ) : editing ? (
            <span className={styles.hint}>Leave blank to keep the current password.</span>
          ) : null}
        </div>
      </form>
    </Dialog>
  );
}
