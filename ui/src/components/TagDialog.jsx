import { useEffect, useMemo, useState } from "react";

import { useLibrary } from "../library/store";
import Dialog from "./Dialog";
import { CheckIcon } from "./icons";
import styles from "./Organize.module.scss";

function TagOption({ label, checked, mixed, onToggle }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={mixed ? "mixed" : checked}
      className={styles.tagOption}
      onClick={onToggle}
    >
      <span
        className={`${styles.tagCheck}${
          checked || mixed ? ` ${styles.tagCheckOn}` : ""
        }`}
        aria-hidden="true"
      >
        {checked && <CheckIcon width={14} height={14} />}
        {!checked && mixed && <span className={styles.mixedDash} />}
      </span>
      <span className={styles.tagName}>{label}</span>
    </button>
  );
}

export default function TagDialog({ open, ids, onClose, onSubmit }) {
  const { entries, byId } = useLibrary();
  const [add, setAdd] = useState(() => new Set());
  const [remove, setRemove] = useState(() => new Set());
  const [extraTags, setExtraTags] = useState([]);
  const [newTag, setNewTag] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setAdd(new Set());
    setRemove(new Set());
    setExtraTags([]);
    setNewTag("");
    setBusy(false);
    setError("");
  }, [open, ids]);

  const selectedEntries = useMemo(
    () => (ids || []).map((id) => byId.get(id)).filter(Boolean),
    [ids, byId]
  );

  const allTags = useMemo(() => {
    const names = new Set();
    for (const entry of entries) {
      for (const tag of entry.tags || []) names.add(tag);
    }
    for (const tag of extraTags) names.add(tag);
    return Array.from(names).sort((a, b) => a.localeCompare(b));
  }, [entries, extraTags]);

  const everyHas = (tag) =>
    selectedEntries.length > 0 &&
    selectedEntries.every((entry) => (entry.tags || []).includes(tag));

  const toggle = (tag) => {
    const all = everyHas(tag);
    if (all) {
      setRemove((prev) => {
        const next = new Set(prev);
        if (next.has(tag)) next.delete(tag);
        else next.add(tag);
        return next;
      });
      setAdd((prev) => {
        if (!prev.has(tag)) return prev;
        const next = new Set(prev);
        next.delete(tag);
        return next;
      });
    } else {
      setAdd((prev) => {
        const next = new Set(prev);
        if (next.has(tag)) next.delete(tag);
        else next.add(tag);
        return next;
      });
      setRemove((prev) => {
        if (!prev.has(tag)) return prev;
        const next = new Set(prev);
        next.delete(tag);
        return next;
      });
    }
  };

  const addTypedTag = (event) => {
    event.preventDefault();
    const tag = newTag.trim();
    if (!tag) return;
    if (!allTags.includes(tag)) setExtraTags((prev) => [...prev, tag]);
    const all = everyHas(tag);
    if (all) {
      setRemove((prev) => {
        const next = new Set(prev);
        next.delete(tag);
        return next;
      });
    } else {
      setAdd((prev) => new Set(prev).add(tag));
      setRemove((prev) => {
        if (!prev.has(tag)) return prev;
        const next = new Set(prev);
        next.delete(tag);
        return next;
      });
    }
    setNewTag("");
  };

  const submit = async () => {
    if (!ids?.length || busy) return;
    if (add.size === 0 && remove.size === 0) {
      onClose();
      return;
    }
    setBusy(true);
    setError("");
    try {
      const ok = await onSubmit(ids, Array.from(add), Array.from(remove));
      if (ok) onClose();
    } catch (err) {
      setError(err?.message || "Could not update tags");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      title="Tag"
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
            disabled={busy || (add.size === 0 && remove.size === 0)}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <form className={styles.tagAddForm} onSubmit={addTypedTag}>
        <label className={styles.fieldLabel} htmlFor="tag-new-name">
          Add a tag
        </label>
        <div className={styles.tagAddRow}>
          <input
            id="tag-new-name"
            className={styles.textInput}
            type="text"
            value={newTag}
            data-autofocus
            onChange={(event) => setNewTag(event.target.value)}
            autoComplete="off"
          />
          <button
            type="submit"
            className={styles.smallPrimary}
            disabled={!newTag.trim()}
          >
            Add
          </button>
        </div>
      </form>
      <div className={styles.tagList} role="group" aria-label="Tags">
        {allTags.length === 0 && (
          <p className={styles.tagEmpty}>No tags yet. Type a name to create one.</p>
        )}
        {allTags.map((tag) => {
          const all = everyHas(tag);
          const any = selectedEntries.some((entry) => (entry.tags || []).includes(tag));
          let checked = all;
          let mixed = false;
          if (all) {
            checked = !remove.has(tag);
          } else if (any) {
            mixed = !add.has(tag);
            checked = add.has(tag);
          } else {
            checked = add.has(tag);
          }
          return (
            <TagOption
              key={tag}
              label={tag}
              checked={checked}
              mixed={mixed}
              onToggle={() => toggle(tag)}
            />
          );
        })}
      </div>
      {error && (
        <p className={styles.dialogError} role="alert">
          {error}
        </p>
      )}
    </Dialog>
  );
}
