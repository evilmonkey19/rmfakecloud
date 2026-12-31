import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { toast } from "react-toastify";

import Dialog, { ConfirmDialog } from "../../components/Dialog";
import ContextMenu from "../../components/ContextMenu";
import SortMenu from "../../components/SortMenu";
import TagDialog from "../../components/TagDialog";
import { FolderFilledIcon, StarFilledIcon } from "../../components/icons";
import { useLibrary } from "../../library/store";
import { compareEntries, isTrashed, metaText } from "../../library/format";
import apiService from "../../services/api.service";
import Thumbnail from "../Library/Thumbnail";
import styles from "./Tags.module.scss";

function matchesTags(tags, selected) {
  if (!selected.length) return true;
  const set = new Set(tags || []);
  return selected.every((tag) => set.has(tag));
}

function comparePages(a, b, sort) {
  let result = 0;
  switch (sort.field) {
    case "name":
      result =
        a.docName.localeCompare(b.docName, undefined, { sensitivity: "base" }) ||
        a.pageNumber - b.pageNumber;
      break;
    case "type":
      result =
        String(a.docType).localeCompare(String(b.docType)) ||
        a.docName.localeCompare(b.docName, undefined, { sensitivity: "base" }) ||
        a.pageNumber - b.pageNumber;
      break;
    case "opened":
      result = (a.opened || 0) - (b.opened || 0);
      break;
    case "size":
    case "created":
    case "modified":
      result = (a.opened || 0) - (b.opened || 0);
      break;
    default:
      result = (a.opened || 0) - (b.opened || 0);
      break;
  }
  if (result === 0) {
    result =
      a.docName.localeCompare(b.docName, undefined, { sensitivity: "base" }) ||
      a.pageNumber - b.pageNumber;
  }
  return sort.direction === "asc" ? result : -result;
}

function OverlayTags({ tags }) {
  if (!tags || !tags.length) return null;
  return (
    <div className={styles.overlayTags}>
      {tags.map((tag) => (
        <span key={tag} className={styles.overlayTag} title={tag} data-tag={tag}>
          {tag}
        </span>
      ))}
    </div>
  );
}

function TagCard({ entry, onContextMenu }) {
  if (entry.type === "folder") {
    return (
      <Link
        to={`/folder/${encodeURIComponent(entry.id)}`}
        className={styles.card}
        data-testid="tag-card"
        data-id={entry.id}
        data-type="folder"
        data-name={entry.name}
        onContextMenu={(event) => onContextMenu?.(entry, event)}
      >
        <div className={`${styles.thumb} ${styles.folderThumb}`}>
          <FolderFilledIcon className={styles.folderIcon} width={54} height={54} />
          <OverlayTags tags={entry.tags} />
        </div>
        <div className={styles.caption}>
          <div className={styles.cardTitleRow}>
            <span className={styles.cardName}>{entry.name}</span>
            {entry.pinned && (
              <StarFilledIcon
                className={styles.cardStar}
                width={19}
                height={19}
                aria-label="Favorite"
              />
            )}
          </div>
          <div className={styles.cardMeta}>Folder</div>
        </div>
      </Link>
    );
  }
  return (
    <Link
      to={`/doc/${encodeURIComponent(entry.id)}`}
      className={styles.card}
      data-testid="tag-card"
      data-id={entry.id}
      data-type={entry.type}
      data-name={entry.name}
      onContextMenu={(event) => onContextMenu?.(entry, event)}
    >
      <div className={styles.thumbWrap}>
        <Thumbnail entry={entry} />
        <OverlayTags tags={entry.tags} />
      </div>
      <div className={styles.caption}>
        <div
          className={`${styles.cardTitleRow}${
            entry.pinned ? ` ${styles.cardTitlePinned}` : ""
          }`}
        >
          <span className={styles.cardName}>{entry.name}</span>
          {entry.pinned && (
            <StarFilledIcon
              className={styles.cardStar}
              width={19}
              height={19}
              aria-label="Favorite"
            />
          )}
        </div>
        <div className={styles.cardMeta}>{metaText(entry)}</div>
      </div>
    </Link>
  );
}

function PageCard({ page, onContextMenu }) {
  const entry = {
    id: page.docId,
    type: page.docType,
    pageCount: page.pageCount,
    lastOpenedPage: page.pageNumber - 1,
    thumbnailVersion: page.thumbnailVersion,
  };
  return (
    <Link
      to={`/doc/${encodeURIComponent(page.docId)}?page=${page.pageNumber}`}
      className={styles.card}
      data-testid="tag-page-card"
      data-doc-id={page.docId}
      data-page-id={page.pageId}
      data-page-number={page.pageNumber}
      data-name={page.docName}
      onContextMenu={(event) => onContextMenu?.(page, event)}
    >
      <div className={styles.thumbWrap}>
        <Thumbnail entry={entry} page={page.pageNumber} />
        <OverlayTags tags={page.tags} />
      </div>
      <div className={styles.caption}>
        <div className={`${styles.cardTitleRow}${page.pinned ? ` ${styles.cardTitlePinned}` : ""}`}>
          <span className={styles.cardName}>{page.docName}</span>
          {page.pinned && (
            <StarFilledIcon
              className={styles.cardStar}
              width={19}
              height={19}
              aria-label="Favorite"
            />
          )}
        </div>
        <div className={styles.cardMeta}>
          Page {page.pageNumber} of {page.pageCount}
        </div>
      </div>
    </Link>
  );
}

function RenameTagDialog({ tag, existingTags, onClose, onSaved }) {
  const [name, setName] = useState(tag);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (event) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    if (trimmed === tag) {
      onClose();
      return;
    }
    setBusy(true);
    setError("");
    try {
      await apiService.renameTag(tag, trimmed);
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success("Tag renamed");
      onSaved?.(tag, trimmed);
      onClose();
    } catch (err) {
      setError(err?.message || "Could not rename tag");
      setBusy(false);
    }
  };

  return (
    <Dialog
      open
      title="Rename tag"
      onClose={busy ? () => {} : onClose}
      width={420}
      footer={
        <>
          <button
            type="button"
            className={styles.dialogCancel}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="rename-tag-form"
            className={styles.dialogPrimary}
            disabled={!name.trim() || busy}
          >
            Save
          </button>
        </>
      }
    >
      <form id="rename-tag-form" className={styles.dialogForm} onSubmit={submit}>
        <label className={styles.dialogLabel} htmlFor="rename-tag-input">
          Tag name
        </label>
        <input
          id="rename-tag-input"
          data-autofocus
          className={styles.dialogInput}
          type="text"
          value={name}
          onChange={(event) => setName(event.target.value)}
          autoComplete="off"
          disabled={busy}
        />
        {existingTags.includes(name.trim()) && name.trim() !== tag && (
          <p className={styles.dialogHint}>
            A tag with this name already exists. Its items will be merged.
          </p>
        )}
        {error && (
          <p className={styles.dialogError} role="alert">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  );
}

export default function TagsPage() {
  const { entries, pages, loading, error, sort } = useLibrary();
  const [tab, setTab] = useState("all");
  const [selectedTags, setSelectedTags] = useState([]);
  const [contextMenu, setContextMenu] = useState(null);
  const [renameTarget, setRenameTarget] = useState(null);
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [tagTarget, setTagTarget] = useState(null);

  const allTags = useMemo(() => {
    const set = new Set();
    for (const entry of entries || []) {
      if (isTrashed(entry)) continue;
      for (const tag of entry.tags || []) if (tag) set.add(tag);
    }
    for (const page of pages || []) {
      if (page.trashed) continue;
      for (const tag of page.tags || []) if (tag) set.add(tag);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [entries, pages]);

  useEffect(() => {
    setSelectedTags((prev) => prev.filter((tag) => allTags.includes(tag)));
  }, [allTags]);

  const activeTags = useMemo(
    () => selectedTags.filter((tag) => allTags.includes(tag)),
    [selectedTags, allTags]
  );

  const pageTagsByDoc = useMemo(() => {
    const map = new Map();
    for (const page of pages || []) {
      if (page.trashed) continue;
      let set = map.get(page.docId);
      if (!set) {
        set = new Set();
        map.set(page.docId, set);
      }
      for (const tag of page.tags || []) if (tag) set.add(tag);
    }
    return map;
  }, [pages]);

  const taggedDocs = useMemo(
    () =>
      (entries || []).filter((entry) => {
        if (isTrashed(entry)) return false;
        const effective = new Set([
          ...(entry.tags || []),
          ...(pageTagsByDoc.get(entry.id) || []),
        ]);
        return effective.size > 0 && matchesTags(effective, activeTags);
      }),
    [entries, pageTagsByDoc, activeTags]
  );

  const taggedPages = useMemo(
    () =>
      (pages || []).filter(
        (page) =>
          !page.trashed &&
          matchesTags(page.tags, activeTags)
      ),
    [pages, activeTags]
  );

  const sortedDocs = useMemo(
    () => [...taggedDocs].sort((a, b) => compareEntries(a, b, sort)),
    [taggedDocs, sort]
  );
  const sortedPages = useMemo(
    () => [...taggedPages].sort((a, b) => comparePages(a, b, sort)),
    [taggedPages, sort]
  );

  const toggleTag = (tag) => {
    setSelectedTags((prev) =>
      prev.includes(tag) ? prev.filter((item) => item !== tag) : [...prev, tag]
    );
  };

  const openChipMenu = (tag, x, y) => {
    setContextMenu({
      kind: "chip",
      tag,
      x,
      y,
    });
  };

  const openItemMenu = (kind, item, event) => {
    event.preventDefault();
    event.stopPropagation();
    setContextMenu({
      kind,
      item,
      x: event.clientX,
      y: event.clientY,
    });
  };

  const saveTagTarget = async (tags) => {
    if (!tagTarget) return;
    if (tagTarget.kind === "page") {
      await apiService.setPageTags(tagTarget.item.docId, tagTarget.item.pageId, tags);
    } else {
      await apiService.setDocumentTags(tagTarget.item.id, tags);
    }
    window.dispatchEvent(new CustomEvent("rm-library-changed"));
    toast.success("Tags updated");
  };

  const confirmDelete = async () => {
    if (!deleteTarget || deleteBusy) return;
    setDeleteBusy(true);
    try {
      await apiService.deleteTag(deleteTarget);
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      setSelectedTags((prev) => prev.filter((tag) => tag !== deleteTarget));
      toast.success("Tag deleted");
      setDeleteTarget(null);
    } catch (err) {
      toast.error(`Could not delete tag: ${err?.message || err}`);
    } finally {
      setDeleteBusy(false);
    }
  };

  const showDocs = tab === "all" || tab === "documents";
  const showPages = tab === "pages";
  const docsToShow = showDocs ? sortedDocs : [];
  const pagesToShow = showPages ? sortedPages : [];
  const hasItems = docsToShow.length > 0 || pagesToShow.length > 0;

  const menuItems = contextMenu
    ? contextMenu.kind === "chip"
      ? [
          {
            id: "rename",
            label: "Rename",
            onSelect: () => setRenameTarget(contextMenu.tag),
          },
          {
            id: "delete",
            label: "Delete",
            danger: true,
            onSelect: () => setDeleteTarget(contextMenu.tag),
          },
        ]
      : [
          {
            id: "tag",
            label: "Tag",
            onSelect: () =>
              setTagTarget({
                kind: contextMenu.kind,
                item: contextMenu.item,
              }),
          },
        ]
    : [];

  const targetTags =
    tagTarget?.kind === "page"
      ? tagTarget.item.tags || []
      : tagTarget?.item?.tags || [];

  return (
    <section className={styles.page} aria-label="Tags">
      <header className={styles.header}>
        <div className={styles.titleBlock}>
          <h1 className={styles.title}>Tags</h1>
        </div>
        <SortMenu />
      </header>

      <div className={styles.tabs} role="tablist" aria-label="Tag content">
        <button
          type="button"
          role="tab"
          aria-selected={tab === "all"}
          className={`${styles.tab}${tab === "all" ? ` ${styles.tabActive}` : ""}`}
          onClick={() => setTab("all")}
        >
          All
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "pages"}
          className={`${styles.tab}${tab === "pages" ? ` ${styles.tabActive}` : ""}`}
          onClick={() => setTab("pages")}
        >
          Pages ({sortedPages.length})
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "documents"}
          className={`${styles.tab}${tab === "documents" ? ` ${styles.tabActive}` : ""}`}
          onClick={() => setTab("documents")}
        >
          Documents ({sortedDocs.length})
        </button>
      </div>

      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}

      {allTags.length > 0 && (
        <div className={styles.chips} role="group" aria-label="Tags">
          {allTags.map((tag) => {
            const active = activeTags.includes(tag);
            return (
              <span
                key={tag}
                className={styles.chipWrap}
                onContextMenu={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openChipMenu(tag, event.clientX, event.clientY);
                }}
              >
                <button
                  type="button"
                  className={`${styles.chip}${active ? ` ${styles.chipActive}` : ""}`}
                  aria-pressed={active}
                  data-tag={tag}
                  onClick={() => toggleTag(tag)}
                >
                  {tag}
                </button>
                <button
                  type="button"
                  className={styles.chipMenuButton}
                  aria-label={`Actions for tag ${tag}`}
                  aria-haspopup="menu"
                  onClick={(event) => {
                    event.stopPropagation();
                    const rect = event.currentTarget.getBoundingClientRect();
                    openChipMenu(tag, rect.left, rect.bottom + 4);
                  }}
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                    <circle cx="12" cy="5" r="1.8" />
                    <circle cx="12" cy="12" r="1.8" />
                    <circle cx="12" cy="19" r="1.8" />
                  </svg>
                </button>
              </span>
            );
          })}
        </div>
      )}

      {!hasItems && !error && (
        <div className={styles.empty} role="status">
          {loading ? (
            <p className={styles.emptyHint}>Loading…</p>
          ) : (
            <>
              <p className={styles.emptyTitle}>
                {activeTags.length > 0
                  ? "No items match these tags"
                  : tab === "pages"
                    ? "No tagged pages yet"
                    : "No tagged documents yet"}
              </p>
              <p className={styles.emptyHint}>
                {activeTags.length > 0
                  ? "Try selecting fewer tags."
                  : "Add tags to documents, folders or pages to find them here."}
              </p>
            </>
          )}
        </div>
      )}

      {hasItems && (
        <div className={styles.gridArea}>
          {docsToShow.length > 0 && (
            <div className={styles.docGrid} data-testid="tag-doc-grid">
              {docsToShow.map((entry) => (
                <TagCard
                  key={entry.id}
                  entry={entry}
                  onContextMenu={(item, event) => openItemMenu("doc", item, event)}
                />
              ))}
            </div>
          )}
          {pagesToShow.length > 0 && (
            <div
              className={`${styles.docGrid}${
                docsToShow.length > 0 ? ` ${styles.pageGridSpaced}` : ""
              }`}
              data-testid="tag-page-grid"
            >
              {pagesToShow.map((page) => (
                <PageCard
                  key={`${page.docId}-${page.pageId}`}
                  page={page}
                  onContextMenu={(item, event) => openItemMenu("page", item, event)}
                />
              ))}
            </div>
          )}
        </div>
      )}

      {contextMenu && (
        <ContextMenu
          x={contextMenu.x}
          y={contextMenu.y}
          items={menuItems}
          onClose={() => setContextMenu(null)}
          label={
            contextMenu.kind === "chip"
              ? `Actions for ${contextMenu.tag}`
              : "Item actions"
          }
        />
      )}

      {renameTarget && (
        <RenameTagDialog
          tag={renameTarget}
          existingTags={allTags}
          onClose={() => setRenameTarget(null)}
          onSaved={(oldName, newName) =>
            setSelectedTags((prev) =>
              prev.map((tag) => (tag === oldName ? newName : tag))
            )
          }
        />
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="Delete tag?"
        message={`Delete “${deleteTarget || ""}”? It will be removed from all documents and pages.`}
        confirmLabel="Yes, delete tag"
        cancelLabel="Cancel"
        busy={deleteBusy}
        onConfirm={confirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />

      {tagTarget && (
        <TagDialog
          open
          title="Tags"
          selectedTags={targetTags}
          existingTags={allTags}
          onClose={() => setTagTarget(null)}
          onSave={saveTagTarget}
        />
      )}
    </section>
  );
}
