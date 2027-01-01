import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "react-toastify";

import apiService from "../../services/api.service";
import Dialog, { ConfirmDialog } from "../../components/Dialog";
import Thumbnail from "../Library/Thumbnail";
import {
  CheckIcon,
  CloseIcon,
  DuplicateIcon,
  EbookIcon,
  ExportIcon,
  MoveIcon,
  NotebookIcon,
  PdfIcon,
  PlusIcon,
  TagIcon,
  TrashIcon,
} from "../../components/icons";
import styles from "./PageOverview.module.scss";

const TEMPLATES = ["Blank", "Lined", "Grid", "Dot grid", "Cornell"];

function TagChoice({ label, checked, mixed, onToggle }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={mixed ? "mixed" : checked}
      className={styles.tagOption}
      onClick={onToggle}
    >
      <span
        className={`${styles.tagCheck}${checked || mixed ? ` ${styles.tagCheckOn}` : ""}`}
        aria-hidden="true"
      >
        {checked && <CheckIcon width={14} height={14} />}
        {!checked && mixed && <span className={styles.mixedDash} />}
      </span>
      <span className={styles.tagOptionName}>{label}</span>
    </button>
  );
}

function PageTagDialog({ open, pages, selectedIds, onClose, onSubmit }) {
  const [add, setAdd] = useState(() => new Set());
  const [remove, setRemove] = useState(() => new Set());
  const [extraTags, setExtraTags] = useState([]);
  const [newTag, setNewTag] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setAdd(new Set());
    setRemove(new Set());
    setExtraTags([]);
    setNewTag("");
    setBusy(false);
  }, [open, selectedIds]);

  const selectedPages = useMemo(
    () => pages.filter((page) => selectedIds.includes(page.id)),
    [pages, selectedIds]
  );

  const allTags = useMemo(() => {
    const names = new Set();
    for (const page of pages) {
      for (const tag of page.tags || []) names.add(tag);
    }
    for (const tag of extraTags) names.add(tag);
    return Array.from(names).sort((a, b) => a.localeCompare(b));
  }, [pages, extraTags]);

  const everyHas = (tag) =>
    selectedPages.length > 0 &&
    selectedPages.every((page) => (page.tags || []).includes(tag));

  const toggle = (tag) => {
    if (everyHas(tag)) {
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
    if (everyHas(tag)) {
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
    if (busy || (add.size === 0 && remove.size === 0)) return;
    setBusy(true);
    try {
      const ok = await onSubmit(Array.from(add), Array.from(remove));
      if (ok) onClose();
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
      <p className={styles.dialogHint}>
        {selectedIds.length === 1
          ? "Tags for the selected page."
          : `Tags for ${selectedIds.length} selected pages.`}
      </p>
      <form className={styles.tagAddForm} onSubmit={addTypedTag}>
        <label className={styles.fieldLabel} htmlFor="page-tag-new-name">
          Add a tag
        </label>
        <div className={styles.tagAddRow}>
          <input
            id="page-tag-new-name"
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
          const any = selectedPages.some((page) => (page.tags || []).includes(tag));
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
            <TagChoice
              key={tag}
              label={tag}
              checked={checked}
              mixed={mixed}
              onToggle={() => toggle(tag)}
            />
          );
        })}
      </div>
    </Dialog>
  );
}

function AddPageDialog({
  open,
  pages,
  docType,
  defaultAnchorId,
  busy,
  onClose,
  onSubmit,
}) {
  const [anchorId, setAnchorId] = useState(defaultAnchorId || "");
  const [position, setPosition] = useState("after");
  const [mode, setMode] = useState("blank");
  const [template, setTemplate] = useState("Blank");

  useEffect(() => {
    if (!open) return;
    const valid = pages.some((page) => page.id === defaultAnchorId);
    setAnchorId(valid ? defaultAnchorId : pages[0]?.id || "");
    setPosition("after");
    setMode("blank");
    setTemplate("Blank");
  }, [open, pages, defaultAnchorId]);

  const anchorIndex = pages.findIndex((page) => page.id === anchorId);
  const anchorNumber = anchorIndex >= 0 ? pages[anchorIndex].pageNumber : 1;
  const isPdfLike = docType === "pdf" || docType === "epub";

  const submit = () => {
    if (!anchorId || busy) return;
    onSubmit({
      beforePageId: position === "before" ? anchorId : "",
      afterPageId: position === "after" ? anchorId : "",
      mode,
      sourcePageId: mode === "copy" ? anchorId : "",
      template,
    });
  };

  return (
    <Dialog
      open={open}
      title="Add page"
      onClose={busy ? () => {} : onClose}
      width={460}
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
            disabled={busy || !anchorId}
          >
            {busy ? "Adding…" : "Add page"}
          </button>
        </>
      }
    >
      <fieldset className={styles.fieldset}>
        <legend className={styles.legend}>Position</legend>
        <div className={styles.radioRow}>
          <label className={styles.radioLabel}>
            <input
              type="radio"
              name="add-page-position"
              value="before"
              checked={position === "before"}
              onChange={() => setPosition("before")}
            />
            <span>Before</span>
          </label>
          <label className={styles.radioLabel}>
            <input
              type="radio"
              name="add-page-position"
              value="after"
              checked={position === "after"}
              onChange={() => setPosition("after")}
            />
            <span>After</span>
          </label>
          <label className={styles.selectLabel} htmlFor="add-page-anchor">
            <span className={styles.srOnly}>Page</span>
            <select
              id="add-page-anchor"
              className={styles.select}
              value={anchorId}
              onChange={(event) => setAnchorId(event.target.value)}
            >
              {pages.map((page) => (
                <option key={page.id} value={page.id}>
                  Page {page.pageNumber}
                </option>
              ))}
            </select>
          </label>
        </div>
      </fieldset>

      <fieldset className={styles.fieldset}>
        <legend className={styles.legend}>Page</legend>
        <div className={styles.radioColumn}>
          <label className={styles.radioLabel}>
            <input
              type="radio"
              name="add-page-mode"
              value="blank"
              checked={mode === "blank"}
              onChange={() => setMode("blank")}
            />
            <span>Blank page</span>
          </label>
          <label className={styles.radioLabel}>
            <input
              type="radio"
              name="add-page-mode"
              value="copy"
              checked={mode === "copy"}
              onChange={() => setMode("copy")}
            />
            <span>Copy page {anchorNumber}</span>
          </label>
        </div>
        {mode === "blank" ? (
          <label className={styles.blockLabel} htmlFor="add-page-template">
            <span className={styles.fieldLabel}>Template</span>
            <select
              id="add-page-template"
              className={styles.select}
              value={template}
              onChange={(event) => setTemplate(event.target.value)}
            >
              {TEMPLATES.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <p className={styles.dialogHint}>
            Copies the handwriting and template of page {anchorNumber}.
          </p>
        )}
        {isPdfLike && (
          <p className={styles.dialogHint}>
            Pages added to a PDF or ebook are note pages without a PDF background.
          </p>
        )}
      </fieldset>
    </Dialog>
  );
}

function MovePositionDialog({
  open,
  pages,
  selectedIds,
  busy,
  onClose,
  onSubmit,
}) {
  const [position, setPosition] = useState(() => {
    const first = pages.find((page) => selectedIds.includes(page.id));
    return String(first ? first.pageNumber : 1);
  });
  const [error, setError] = useState("");

  const submit = (event) => {
    event.preventDefault();
    const value = parseInt(position, 10);
    if (!Number.isFinite(value) || value < 1 || value > pages.length) {
      setError(`Enter a position between 1 and ${pages.length}.`);
      return;
    }
    onSubmit(value - 1);
  };

  return (
    <Dialog
      open={open}
      title="Move pages"
      onClose={busy ? () => {} : onClose}
      width={420}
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
            type="submit"
            form="page-move-position-form"
            className={styles.footerPrimary}
            disabled={busy}
          >
            {busy ? "Moving…" : "Move"}
          </button>
        </>
      }
    >
      <form id="page-move-position-form" onSubmit={submit}>
        <label className={styles.fieldLabel} htmlFor="page-move-position">
          Position
        </label>
        <input
          id="page-move-position"
          className={styles.textInput}
          data-autofocus
          type="number"
          min="1"
          max={pages.length}
          value={position}
          onChange={(event) => setPosition(event.target.value)}
        />
        <p className={styles.dialogHint}>
          Move {selectedIds.length} selected{" "}
          {selectedIds.length === 1 ? "page" : "pages"} to this position in the
          document.
        </p>
        {error && (
          <p className={styles.dialogError} role="alert">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  );
}

function TransferDialog({
  open,
  mode,
  docId,
  busy,
  onClose,
  onSubmit,
}) {
  const [entries, setEntries] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [target, setTarget] = useState("");
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (!open) return undefined;
    let cancelled = false;
    setLoading(true);
    setError("");
    setTarget("");
    setQuery("");
    apiService
      .library()
      .then((data) => {
        if (cancelled) return;
        const list = Array.isArray(data?.entries) ? data.entries : [];
        const docs = list
          .filter(
            (entry) =>
              entry.type !== "folder" &&
              !entry.trashed &&
              entry.parent !== "trash" &&
              entry.id !== docId
          )
          .sort((a, b) =>
            a.name.localeCompare(b.name, undefined, { sensitivity: "base" })
          );
        setEntries(docs);
      })
      .catch((err) => {
        if (!cancelled) setError(err?.message || "Could not load documents");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, docId]);

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return entries;
    return entries.filter((entry) => entry.name.toLowerCase().includes(q));
  }, [entries, query]);

  const title = mode === "move" ? "Move pages to notebook" : "Copy pages to notebook";
  const actionLabel = mode === "move" ? "Move" : "Copy";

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
            className={styles.footerCancel}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="button"
            className={styles.footerPrimary}
            onClick={() => target && onSubmit(target)}
            disabled={busy || !target}
          >
            {busy ? "Working…" : actionLabel}
          </button>
        </>
      }
    >
      <p className={styles.dialogHint}>
        {mode === "move"
          ? "The pages are removed from this document and added to the chosen document."
          : "A copy of the pages is added to the chosen document."}
      </p>
      <label className={styles.fieldLabel} htmlFor="page-transfer-search">
        Search documents
      </label>
      <input
        id="page-transfer-search"
        className={styles.textInput}
        data-autofocus
        type="text"
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        autoComplete="off"
      />
      {loading && <p className={styles.dialogHint}>Loading…</p>}
      {error && (
        <p className={styles.dialogError} role="alert">
          {error}
        </p>
      )}
      <div className={styles.docList} role="radiogroup" aria-label="Documents">
        {!loading && visible.length === 0 && (
          <p className={styles.tagEmpty}>No matching documents.</p>
        )}
        {visible.map((entry) => {
          const Icon =
            entry.type === "pdf"
              ? PdfIcon
              : entry.type === "epub"
                ? EbookIcon
                : NotebookIcon;
          const checked = target === entry.id;
          return (
            <button
              key={entry.id}
              type="button"
              role="radio"
              aria-checked={checked}
              className={`${styles.docOption}${checked ? ` ${styles.docOptionOn}` : ""}`}
              onClick={() => setTarget(entry.id)}
            >
              <Icon width={20} height={20} />
              <span className={styles.docOptionName}>{entry.name}</span>
              <span className={styles.docOptionMeta}>
                {entry.pageCount} {entry.pageCount === 1 ? "page" : "pages"}
              </span>
            </button>
          );
        })}
      </div>
    </Dialog>
  );
}

export default function PageOverview({
  docId,
  docType,
  thumbnailVersion,
  pages,
  currentPage,
  onClose,
  onReload,
  onOpenPage,
}) {
  const [selected, setSelected] = useState(() => new Set());
  const selectionChangesRef = useRef(0);
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState(null);
  const [dragIds, setDragIds] = useState([]);
  const [dropTarget, setDropTarget] = useState(null);
  const dragRef = useRef([]);
  const gridRef = useRef(null);

  useEffect(() => {
    setSelected((prev) => {
      if (!prev.size) return prev;
      const valid = new Set(pages.map((page) => page.id));
      const next = new Set();
      let changed = false;
      for (const id of prev) {
        if (valid.has(id)) next.add(id);
        else changed = true;
      }
      return changed ? next : prev;
    });
  }, [pages]);

  useEffect(() => {
    dragRef.current = dragIds;
  }, [dragIds]);

  const selectedIds = useMemo(
    () => pages.filter((page) => selected.has(page.id)).map((page) => page.id),
    [pages, selected]
  );
  const allSelected = pages.length > 0 && selectedIds.length === pages.length;

  const toggle = useCallback((id) => {
    selectionChangesRef.current += 1;
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const toggleAll = () => {
    selectionChangesRef.current += 1;
    if (allSelected) setSelected(new Set());
    else setSelected(new Set(pages.map((page) => page.id)));
  };

  const clearSelection = () => setSelected(new Set());

  const runChange = useCallback(
    async (action, successMessage, { keepSelection = false } = {}) => {
      if (busy) return false;
      const selectionChanges = selectionChangesRef.current;
      setBusy(true);
      try {
        await action();
        await onReload();
        if (!keepSelection && selectionChanges === selectionChangesRef.current) {
          clearSelection();
        }
        if (successMessage) toast.success(successMessage);
        return true;
      } catch (error) {
        toast.error(error?.message || "Could not update pages");
        return false;
      } finally {
        setBusy(false);
      }
    },
    [busy, onReload]
  );

  const anchorForAdd =
    selectedIds.length === 1
      ? selectedIds[0]
      : selectedIds.length > 1
        ? selectedIds[0]
        : pages.find((page) => page.pageNumber === currentPage)?.id ||
          pages[0]?.id ||
          "";

  const addPage = async (payload) => {
    const ok = await runChange(
      () => apiService.addDocumentPages(docId, payload),
      "Page added"
    );
    if (ok) setDialog(null);
  };

  const duplicatePages = () =>
    runChange(
      () => apiService.duplicateDocumentPages(docId, selectedIds),
      `Duplicated ${selectedIds.length} ${selectedIds.length === 1 ? "page" : "pages"}`
    );

  const deletePages = async () => {
    const count = selectedIds.length;
    const ok = await runChange(
      () => apiService.deleteDocumentPages(docId, selectedIds),
      `Deleted ${count} ${count === 1 ? "page" : "pages"}`
    );
    if (ok) setDialog(null);
  };

  const movePages = useCallback(
    (ids, placement, message = "Pages moved") =>
      runChange(
        () => apiService.moveDocumentPages(docId, { pageIds: ids, ...placement }),
        message
      ),
    [docId, runChange]
  );

  const submitMovePosition = async (index) => {
    const ok = await movePages(selectedIds, { index }, "Pages moved");
    if (ok) setDialog(null);
  };

  const submitTags = async (add, remove) => {
    const ok = await runChange(
      () =>
        apiService.tagDocumentPages(docId, {
          pageIds: selectedIds,
          add,
          remove,
        }),
      "Tags updated",
      { keepSelection: true }
    );
    return ok;
  };

  const submitTransfer = async (targetDocId) => {
    const mode = dialog === "transfer-move" ? "move" : "copy";
    const count = selectedIds.length;
    let targetName = "";
    try {
      const data = await apiService.library();
      const found = (data?.entries || []).find((entry) => entry.id === targetDocId);
      if (found) targetName = found.name;
    } catch (error) {
      // The operation still reports its own result.
    }
    const ok = await runChange(
      () =>
        apiService.transferDocumentPages(docId, {
          pageIds: selectedIds,
          targetDocId,
          mode,
          afterPageId: "",
        }),
      `${
        mode === "move" ? "Moved" : "Copied"
      } ${count} ${count === 1 ? "page" : "pages"}${
        targetName ? ` to “${targetName}”` : ""
      }`
    );
    if (ok) setDialog(null);
  };

  const exportSelected = async () => {
    if (busy || selectedIds.length === 0) return;
    setBusy(true);
    try {
      const result = await apiService.exportDocumentPages(
        docId,
        selectedIds,
        "rmdoc"
      );
      if (result?.blob) {
        const url = URL.createObjectURL(result.blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = result.filename || "pages.rmdoc";
        document.body.appendChild(link);
        link.click();
        link.remove();
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      }
      toast.success(
        `Exported ${selectedIds.length} ${selectedIds.length === 1 ? "page" : "pages"}`
      );
    } catch (error) {
      toast.error(error?.message || "Could not export pages");
    } finally {
      setBusy(false);
    }
  };

  const onCardDragStart = (event, page) => {
    const ids = selected.has(page.id) ? selectedIds : [page.id];
    dragRef.current = ids;
    setDragIds(ids);
    setDropTarget(null);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", ids.join(","));
    }
  };

  const onCardDragOver = (event, page) => {
    const ids = dragRef.current;
    if (!ids.length || ids.includes(page.id)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    const rect = event.currentTarget.getBoundingClientRect();
    const side = event.clientX < rect.left + rect.width / 2 ? "before" : "after";
    setDropTarget((prev) =>
      prev && prev.id === page.id && prev.side === side
        ? prev
        : { id: page.id, side }
    );
  };

  const onCardDrop = (event, page) => {
    const ids = dragRef.current;
    if (!ids.length || ids.includes(page.id)) {
      setDragIds([]);
      dragRef.current = [];
      setDropTarget(null);
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const rect = event.currentTarget.getBoundingClientRect();
    const side =
      dropTarget && dropTarget.id === page.id
        ? dropTarget.side
        : event.clientX < rect.left + rect.width / 2
          ? "before"
          : "after";
    setDragIds([]);
    dragRef.current = [];
    setDropTarget(null);
    const placement =
      side === "before" ? { beforePageId: page.id } : { afterPageId: page.id };
    movePages(ids, placement);
  };

  const endDrag = () => {
    setDragIds([]);
    dragRef.current = [];
    setDropTarget(null);
  };

  const gridEntry = (page) => ({
    id: docId,
    type: docType === "pdf" || docType === "epub" ? docType : "notebook",
    pageCount: pages.length,
    lastOpenedPage: Math.max(0, page.pageNumber - 1),
    thumbnailVersion: thumbnailVersion || "",
  });

  return (
    <div className={styles.overview} data-testid="page-overview">
      <div className={styles.actionBar} role="toolbar" aria-label="Page actions">
        <div className={styles.barStart}>
          <button
            type="button"
            className={styles.closeButton}
            onClick={onClose}
            aria-label="Close page overview"
          >
            <CloseIcon width={20} height={20} />
            <span>Close</span>
          </button>
          <span className={styles.selectionCount} aria-live="polite">
            {selectedIds.length > 0
              ? `${selectedIds.length} selected`
              : `${pages.length} ${pages.length === 1 ? "page" : "pages"}`}
          </span>
        </div>
        <div className={styles.actions}>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Add page"
            title="Add page"
            disabled={busy || pages.length === 0}
            onClick={() => setDialog("add")}
          >
            <span className={styles.barIcon}>
              <PlusIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Add page</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Select all"
            aria-pressed={allSelected}
            title="Select all"
            disabled={busy || pages.length === 0}
            onClick={toggleAll}
          >
            <span className={styles.barIcon}>
              <span
                className={`${styles.selectAllBox}${
                  allSelected ? ` ${styles.selectAllBoxOn}` : ""
                }`}
              >
                {allSelected && <CheckIcon width={18} height={18} />}
              </span>
            </span>
            <span className={styles.barLabel}>
              {allSelected ? "Clear all" : "Select all"}
            </span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Move"
            title="Move to position"
            disabled={busy || selectedIds.length === 0}
            onClick={() => setDialog("move")}
          >
            <span className={styles.barIcon}>
              <MoveIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Move</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Duplicate"
            title="Duplicate"
            disabled={busy || selectedIds.length === 0}
            onClick={duplicatePages}
          >
            <span className={styles.barIcon}>
              <DuplicateIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Duplicate</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Tag"
            title="Tag"
            disabled={busy || selectedIds.length === 0}
            onClick={() => setDialog("tag")}
          >
            <span className={styles.barIcon}>
              <TagIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Tag</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Export selected"
            title="Export selected"
            disabled={busy || selectedIds.length === 0}
            onClick={exportSelected}
          >
            <span className={styles.barIcon}>
              <ExportIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Export</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Move to notebook"
            title="Move to another notebook"
            disabled={busy || selectedIds.length === 0}
            onClick={() => setDialog("transfer-move")}
          >
            <span className={styles.barIcon}>
              <MoveIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Move to notebook</span>
          </button>
          <button
            type="button"
            className={styles.barAction}
            aria-label="Copy to notebook"
            title="Copy to another notebook"
            disabled={busy || selectedIds.length === 0}
            onClick={() => setDialog("transfer-copy")}
          >
            <span className={styles.barIcon}>
              <DuplicateIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Copy to notebook</span>
          </button>
          <button
            type="button"
            className={`${styles.barAction} ${styles.barDanger}`}
            aria-label="Delete"
            title="Delete permanently"
            disabled={busy || selectedIds.length === 0}
            onClick={() => setDialog("delete")}
          >
            <span className={styles.barIcon}>
              <TrashIcon width={28} height={28} />
            </span>
            <span className={styles.barLabel}>Delete</span>
          </button>
        </div>
      </div>

      <div className={styles.gridScroll} ref={gridRef}>
        <div
          className={styles.grid}
          role="group"
          aria-label="Pages"
          aria-busy={busy}
        >
          {pages.map((page) => {
            const isSelected = selected.has(page.id);
            const isCurrent = page.pageNumber === currentPage;
            const tags = page.tags || [];
            const dragging = dragIds.includes(page.id);
            const drop = dropTarget && dropTarget.id === page.id ? dropTarget.side : "";
            return (
              <button
                key={page.id}
                type="button"
                role="checkbox"
                aria-checked={isSelected}
                aria-current={isCurrent ? "page" : undefined}
                aria-label={`Page ${page.pageNumber}${
                  isCurrent ? ", current page" : ""
                }${tags.length ? `, tagged ${tags.join(", ")}` : ""}`}
                className={`${styles.card}${
                  isSelected ? ` ${styles.cardSelected}` : ""
                }${isCurrent ? ` ${styles.cardCurrent}` : ""}${
                  dragging ? ` ${styles.cardDragging}` : ""
                }${drop === "before" ? ` ${styles.dropBefore}` : ""}${
                  drop === "after" ? ` ${styles.dropAfter}` : ""
                }`}
                data-testid="page-card"
                data-page-id={page.id}
                data-page-number={page.pageNumber}
                draggable
                onClick={() => toggle(page.id)}
                onDoubleClick={() => onOpenPage(page.pageNumber)}
                onDragStart={(event) => onCardDragStart(event, page)}
                onDragOver={(event) => onCardDragOver(event, page)}
                onDragLeave={(event) => {
                  if (event.currentTarget.contains(event.relatedTarget)) return;
                  setDropTarget((prev) =>
                    prev && prev.id === page.id ? null : prev
                  );
                }}
                onDrop={(event) => onCardDrop(event, page)}
                onDragEnd={endDrag}
              >
                <div className={styles.thumbWrap}>
                  <Thumbnail
                    entry={gridEntry(page)}
                    page={page.pageNumber}
                    pageId={page.id}
                  />
                  <span
                    className={`${styles.check}${
                      isSelected ? ` ${styles.checkOn}` : ""
                    }`}
                    aria-hidden="true"
                  >
                    {isSelected && (
                      <CheckIcon width={16} height={16} strokeWidth={2.6} />
                    )}
                  </span>
                  {tags.length > 0 && (
                    <span
                      className={styles.tagMark}
                      title={`Tags: ${tags.join(", ")}`}
                      aria-label={`Tagged: ${tags.join(", ")}`}
                    >
                      <TagIcon width={15} height={15} />
                    </span>
                  )}
                </div>
                <div className={styles.cardFooter}>
                  <span className={styles.pageNumber}>{page.pageNumber}</span>
                  {isCurrent && (
                    <span className={styles.currentLabel}>Current page</span>
                  )}
                  {tags.length > 0 && (
                    <span className={styles.tagNames} title={tags.join(", ")}>
                      {tags.join(", ")}
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      </div>

      {dialog === "delete" && (
        <ConfirmDialog
          open
          title="Delete pages"
          message={`Delete ${selectedIds.length} ${
            selectedIds.length === 1 ? "page" : "pages"
          }? ${
            selectedIds.length === 1 ? "This page is" : "These pages are"
          } permanently deleted. Pages do not go to Trash and cannot be restored.`}
          confirmLabel="Delete"
          onCancel={() => setDialog(null)}
          onConfirm={deletePages}
          busy={busy}
        />
      )}
      {dialog === "add" && (
        <AddPageDialog
          open
          pages={pages}
          docType={docType}
          defaultAnchorId={anchorForAdd}
          busy={busy}
          onClose={() => setDialog(null)}
          onSubmit={addPage}
        />
      )}
      {dialog === "move" && (
        <MovePositionDialog
          open
          pages={pages}
          selectedIds={selectedIds}
          busy={busy}
          onClose={() => setDialog(null)}
          onSubmit={submitMovePosition}
        />
      )}
      {dialog === "tag" && (
        <PageTagDialog
          open
          pages={pages}
          selectedIds={selectedIds}
          onClose={() => setDialog(null)}
          onSubmit={submitTags}
        />
      )}
      {(dialog === "transfer-move" || dialog === "transfer-copy") && (
        <TransferDialog
          open
          mode={dialog === "transfer-move" ? "move" : "copy"}
          docId={docId}
          busy={busy}
          onClose={() => setDialog(null)}
          onSubmit={submitTransfer}
        />
      )}
    </div>
  );
}
