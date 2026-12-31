import { useEffect, useRef, useState } from "react";

import Dialog from "./Dialog";
import styles from "./Organize.module.scss";

export default function RenameDialog({ open, entry, onClose, onSubmit }) {
  const [name, setName] = useState(() => entry?.name || "");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const inputRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    setName(entry?.name || "");
    setError("");
    setBusy(false);
  }, [open, entry]);

  useEffect(() => {
    if (!open) return;
    const timer = window.setTimeout(() => {
      inputRef.current?.focus();
      inputRef.current?.select();
    }, 0);
    return () => window.clearTimeout(timer);
  }, [open]);

  const submit = async (event) => {
    event?.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("Enter a name");
      return;
    }
    if (busy || !entry) return;
    setBusy(true);
    setError("");
    try {
      const ok = await onSubmit(entry.id, trimmed);
      if (ok) onClose();
    } catch (err) {
      setError(err?.message || "Could not rename");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      title="Rename"
      onClose={busy ? () => {} : onClose}
      width={440}
      footer={
        <>
          <button
            type="button"
            className={styles.footerCancel}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="button"
            className={styles.footerPrimary}
            onClick={submit}
            disabled={busy || !name.trim()}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <form onSubmit={submit}>
        <label className={styles.fieldLabel} htmlFor="rename-name">
          Name
        </label>
        <input
          id="rename-name"
          ref={inputRef}
          className={styles.textInput}
          type="text"
          value={name}
          data-autofocus
          onChange={(event) => setName(event.target.value)}
          autoComplete="off"
        />
        {error && (
          <p className={styles.dialogError} role="alert">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  );
}
