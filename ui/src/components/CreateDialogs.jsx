import { useEffect, useRef, useState } from "react";

import Dialog from "./Dialog";
import styles from "./CreateDialogs.module.scss";

export function NewNotebookDialog({ open = true, defaultName, onClose, onCreate }) {
  const [name, setName] = useState(defaultName || "Notebook");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef(null);

  useEffect(() => {
    const focusId = window.setTimeout(() => {
      inputRef.current?.focus();
      inputRef.current?.select();
    }, 20);
    return () => window.clearTimeout(focusId);
  }, []);

  const submit = async (event) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    setError("");
    try {
      await onCreate(trimmed);
      onClose?.();
    } catch (err) {
      setError(err?.message || "Could not create notebook");
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      title="New notebook"
      onClose={busy ? () => {} : onClose}
      width={440}
      footer={
        <>
          <button
            type="button"
            className={styles.cancel}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="new-notebook-form"
            className={styles.primary}
            disabled={!name.trim() || busy}
          >
            Create
          </button>
        </>
      }
    >
      <form id="new-notebook-form" className={styles.form} onSubmit={submit}>
        <label className={styles.label} htmlFor="new-notebook-name">
          Notebook name
        </label>
        <input
          id="new-notebook-name"
          ref={inputRef}
          data-autofocus
          className={styles.input}
          type="text"
          value={name}
          onChange={(event) => setName(event.target.value)}
          autoComplete="off"
          disabled={busy}
        />
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  );
}

export function NewFolderDialog({
  open = true,
  defaultName,
  existingTags,
  onClose,
  onCreate,
}) {
  const [name, setName] = useState(defaultName || "New folder");
  const [available, setAvailable] = useState(() =>
    Array.from(new Set(existingTags || [])).sort((a, b) => a.localeCompare(b))
  );
  const [selected, setSelected] = useState(() => new Set());
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef(null);

  useEffect(() => {
    const focusId = window.setTimeout(() => {
      inputRef.current?.focus();
      inputRef.current?.select();
    }, 20);
    return () => window.clearTimeout(focusId);
  }, []);

  const toggleTag = (tag) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(tag)) next.delete(tag);
      else next.add(tag);
      return next;
    });
  };

  const addTag = () => {
    const trimmed = draft.trim();
    if (!trimmed) return;
    const existing = available.find(
      (tag) => tag.toLowerCase() === trimmed.toLowerCase()
    );
    const tag = existing || trimmed;
    if (!existing) setAvailable((prev) => [...prev, tag]);
    setSelected((prev) => {
      const next = new Set(prev);
      next.add(tag);
      return next;
    });
    setDraft("");
  };

  const submit = async (event) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    setError("");
    try {
      await onCreate(trimmed, Array.from(selected));
      onClose?.();
    } catch (err) {
      setError(err?.message || "Could not create folder");
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      title="New folder"
      onClose={busy ? () => {} : onClose}
      width={480}
      footer={
        <>
          <button
            type="button"
            className={styles.cancel}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="new-folder-form"
            className={styles.primary}
            disabled={!name.trim() || busy}
          >
            Create
          </button>
        </>
      }
    >
      <form id="new-folder-form" className={styles.form} onSubmit={submit}>
        <label className={styles.label} htmlFor="new-folder-name">
          Folder name
        </label>
        <input
          id="new-folder-name"
          ref={inputRef}
          data-autofocus
          className={styles.input}
          type="text"
          value={name}
          onChange={(event) => setName(event.target.value)}
          autoComplete="off"
          disabled={busy}
        />
        <div className={styles.tagsSection}>
          <div id="new-folder-tags-label" className={styles.label}>
            Tags
          </div>
          <p className={styles.hint}>
            Select existing tags or add a new one for this folder.
          </p>
          {available.length > 0 && (
            <div
              className={styles.tagList}
              role="group"
              aria-labelledby="new-folder-tags-label"
            >
              {available.map((tag) => {
                const isSelected = selected.has(tag);
                return (
                  <button
                    key={tag}
                    type="button"
                    className={`${styles.tagChip}${
                      isSelected ? ` ${styles.tagSelected}` : ""
                    }`}
                    aria-pressed={isSelected}
                    onClick={() => toggleTag(tag)}
                    disabled={busy}
                  >
                    <span>{tag}</span>
                    {isSelected && (
                      <span className={styles.tagCheck} aria-hidden="true">
                        ✓
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          )}
          <div className={styles.tagAddRow}>
            <input
              id="new-folder-tag"
              className={styles.tagInput}
              type="text"
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === ",") {
                  event.preventDefault();
                  addTag();
                }
              }}
              placeholder="Add a tag"
              aria-label="New tag"
              autoComplete="off"
              disabled={busy}
            />
            <button
              type="button"
              className={styles.addTagButton}
              onClick={addTag}
              disabled={!draft.trim() || busy}
            >
              Add tag
            </button>
          </div>
        </div>
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  );
}
