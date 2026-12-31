import { useEffect, useId, useMemo, useRef, useState } from "react";

import { useLibrary } from "../library/store";
import Dialog from "./Dialog";
import styles from "./TagDialog.module.scss";

const keyOf = (list) =>
  (list || [])
    .map((tag) => String(tag).trim())
    .filter(Boolean)
    .sort((a, b) => a.localeCompare(b))
    .join("\u0000");

const sortTags = (list) =>
  Array.from(new Set(list.map((tag) => String(tag).trim()).filter(Boolean))).sort(
    (a, b) => a.localeCompare(b)
  );

export default function TagDialog({
  open = true,
  title = "Tags",
  selectedTags,
  existingTags,
  onClose,
  onSave,
  ids,
  onSubmit,
}) {
  const library = useLibrary();
  const libraryMode = Array.isArray(ids) && typeof onSubmit === "function";
  const formId = `tag-dialog-form-${useId()}`;
  const inputId = `tag-dialog-new-${useId()}`;
  const inputRef = useRef(null);

  const selectedEntries = useMemo(
    () =>
      libraryMode
        ? (ids || []).map((id) => library.byId.get(id)).filter(Boolean)
        : [],
    [libraryMode, ids, library.byId]
  );

  const commonTags = useMemo(() => {
    if (!libraryMode) {
      return sortTags((selectedTags || []).filter(Boolean));
    }
    if (!selectedEntries.length) return [];
    return sortTags(
      (selectedEntries[0].tags || []).filter((tag) =>
        selectedEntries.every((entry) => (entry.tags || []).includes(tag))
      )
    );
  }, [libraryMode, selectedTags, selectedEntries]);

  const commonKey = useMemo(() => keyOf(commonTags), [commonTags]);

  const knownTags = useMemo(() => {
    if (!libraryMode) return sortTags(existingTags || []);
    const names = [];
    for (const entry of library.entries || []) names.push(...(entry.tags || []));
    for (const page of library.pages || []) names.push(...(page.tags || []));
    names.push(...commonTags);
    return sortTags(names);
  }, [libraryMode, existingTags, library.entries, library.pages, commonTags]);

  const knownKey = useMemo(() => keyOf(knownTags), [knownTags]);

  const [available, setAvailable] = useState(knownTags);
  const [selected, setSelected] = useState(() => new Set(commonTags));
  const [adding, setAdding] = useState(false);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setAvailable(sortTags([...knownTags, ...commonTags]));
    setSelected(new Set(commonTags));
    setAdding(false);
    setDraft("");
    setBusy(false);
    setError("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, commonKey, knownKey]);

  useEffect(() => {
    if (!adding) return undefined;
    const focusId = window.setTimeout(() => inputRef.current?.focus(), 20);
    return () => window.clearTimeout(focusId);
  }, [adding]);

  const sortedAvailable = useMemo(() => sortTags(available), [available]);

  const mixedTags = useMemo(() => {
    if (!libraryMode) return new Set();
    const mixed = new Set();
    for (const entry of selectedEntries) {
      for (const tag of entry.tags || []) {
        if (!commonTags.includes(tag)) mixed.add(tag);
      }
    }
    return mixed;
  }, [libraryMode, selectedEntries, commonTags]);

  const toggle = (tag) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(tag)) next.delete(tag);
      else next.add(tag);
      return next;
    });
  };

  const createTag = () => {
    const trimmed = draft.trim();
    if (!trimmed || busy) return;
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
    setAdding(false);
  };

  const submit = async (event) => {
    event?.preventDefault();
    if (busy) return;
    if (libraryMode) {
      if (!ids?.length) {
        onClose?.();
        return;
      }
      const add = Array.from(selected).filter((tag) => !commonTags.includes(tag));
      const remove = commonTags.filter((tag) => !selected.has(tag));
      if (add.length === 0 && remove.length === 0) {
        onClose?.();
        return;
      }
      setBusy(true);
      setError("");
      try {
        const ok = await onSubmit(ids, add, remove);
        if (ok !== false) onClose?.();
      } catch (err) {
        setError(err?.message || "Could not update tags");
      } finally {
        setBusy(false);
      }
      return;
    }
    setBusy(true);
    setError("");
    try {
      const tags = sortTags(Array.from(selected));
      await onSave?.(tags);
      onClose?.();
    } catch (err) {
      setError(err?.message || "Could not update tags");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      title={title}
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
            form={formId}
            className={styles.primary}
            disabled={busy}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <form id={formId} className={styles.form} onSubmit={submit}>
        {sortedAvailable.length > 0 && (
          <div className={styles.tagList} role="group" aria-label="Tags">
            {sortedAvailable.map((tag) => {
              const isSelected = selected.has(tag);
              const isMixed = !isSelected && mixedTags.has(tag);
              return (
                <button
                  key={tag}
                  type="button"
                  className={`${styles.tagChip}${
                    isSelected ? ` ${styles.tagSelected}` : ""
                  }`}
                  aria-pressed={isSelected}
                  title={isMixed ? "Some items have this tag" : undefined}
                  onClick={() => toggle(tag)}
                  disabled={busy}
                >
                  <span>{tag}</span>
                  {isSelected && (
                    <span className={styles.tagCheck} aria-hidden="true">
                      ✓
                    </span>
                  )}
                  {isMixed && (
                    <span className={styles.tagCheck} aria-hidden="true">
                      –
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        )}
        <div className={styles.newTagRow}>
          <input
            ref={inputRef}
            id={inputId}
            className={styles.input}
            type="text"
            value={draft}
            data-autofocus
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                createTag();
              }
            }}
            placeholder="Tag name"
            aria-label={adding ? "New tag" : "Add a tag"}
            autoComplete="off"
            disabled={busy}
          />
          <button
            type="button"
            className={styles.createButton}
            onClick={createTag}
            disabled={!draft.trim() || busy}
          >
            {adding ? "Create" : "Add"}
          </button>
          {!adding && (
            <button
              type="button"
              className={styles.newTagButton}
              onClick={() => setAdding(true)}
              disabled={busy}
            >
              + New tag
            </button>
          )}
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
