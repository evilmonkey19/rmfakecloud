import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import {
  CheckIcon,
  ChevronLeftIcon,
  ChevronWideIcon,
  FolderFilledIcon,
  StarFilledIcon,
} from "../../components/icons";
import {
  SORT_OPTIONS,
  useLibrary,
} from "../../library/store";
import { DropOverlay, useImport } from "../../library/import";
import Thumbnail from "./Thumbnail";
import styles from "./Library.module.scss";

const FILTERS = {
  notebooks: {
    title: "Notebooks",
    emptyTitle: "No notebooks yet",
    emptyHint: "Create a notebook or import one to see it here.",
    match: (entry) => entry.type === "notebook",
  },
  pdfs: {
    title: "PDFs",
    emptyTitle: "No PDFs yet",
    emptyHint: "Import a PDF to see it here.",
    match: (entry) => entry.type === "pdf",
  },
  ebooks: {
    title: "Ebooks",
    emptyTitle: "No ebooks yet",
    emptyHint: "Import an EPUB to see it here.",
    match: (entry) => entry.type === "epub",
  },
  favorites: {
    title: "Favorites",
    emptyTitle: "No favorites yet",
    emptyHint: "Star a notebook, PDF, ebook or folder to find it quickly.",
    match: (entry) => entry.pinned,
  },
};

const TYPE_ORDER = { folder: 0, notebook: 1, pdf: 2, epub: 3 };

function compareEntries(a, b, sort) {
  const nameCompare = () =>
    a.name.localeCompare(b.name, undefined, { sensitivity: "base" }) ||
    a.id.localeCompare(b.id);
  let result = 0;
  switch (sort.field) {
    case "name": {
      const cmp = nameCompare();
      return sort.direction === "asc" ? cmp : -cmp;
    }
    case "size":
      result = (a.size || 0) - (b.size || 0);
      break;
    case "type":
      result =
        (TYPE_ORDER[a.type] ?? 9) - (TYPE_ORDER[b.type] ?? 9);
      break;
    case "created":
      result = (a.created || 0) - (b.created || 0);
      break;
    case "modified":
      result = (a.modified || 0) - (b.modified || 0);
      break;
    case "opened":
    default:
      result = (a.opened || 0) - (b.opened || 0);
      break;
  }
  if (result === 0) return nameCompare();
  return sort.direction === "asc" ? result : -result;
}

function isTrashed(entry) {
  return Boolean(entry.trashed) || entry.parent === "trash";
}

function metaText(entry) {
  if (entry.type === "notebook") {
    const count = entry.pageCount || 0;
    return `${count} ${count === 1 ? "page" : "pages"}`;
  }
  if (entry.type === "pdf") {
    const total = entry.pageCount || 0;
    const current = Math.min(Math.max((entry.lastOpenedPage || 0) + 1, 1), Math.max(total, 1));
    return `Page ${current} of ${total}`;
  }
  if (entry.type === "epub") {
    const total = entry.pageCount || 0;
    const read = total > 0 ? Math.floor((((entry.lastOpenedPage || 0) + 1) / total) * 100) : 0;
    return `${Math.min(100, Math.max(0, read))}% Read`;
  }
  return "";
}

function FolderTile({ entry }) {
  const importState = useImport();
  const dropActive = importState?.dropFolderId === entry.id;
  return (
    <Link
      to={`/folder/${encodeURIComponent(entry.id)}`}
      className={`${styles.folderTile}${dropActive ? ` ${styles.folderTileDrop}` : ""}`}
      data-id={entry.id}
      data-type="folder"
      data-name={entry.name}
      data-drop-folder={entry.id}
    >
      <FolderFilledIcon className={styles.folderIcon} width={22} height={22} />
      <span className={styles.folderName}>{entry.name}</span>
      {entry.pinned && (
        <StarFilledIcon
          className={styles.folderStar}
          width={19}
          height={19}
          aria-label="Favorite"
        />
      )}
    </Link>
  );
}

function DocumentCard({ entry }) {
  const meta = metaText(entry);
  return (
    <Link
      to={`/doc/${encodeURIComponent(entry.id)}`}
      className={styles.card}
      data-id={entry.id}
      data-type={entry.type}
      data-name={entry.name}
    >
      <Thumbnail entry={entry} />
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
        <div className={styles.cardMeta}>{meta}</div>
      </div>
    </Link>
  );
}

function ListRow({ entry, kind }) {
  const importState = useImport();
  if (kind === "folder") {
    const dropActive = importState?.dropFolderId === entry.id;
    return (
      <Link
        to={`/folder/${encodeURIComponent(entry.id)}`}
        className={`${styles.listRow}${dropActive ? ` ${styles.listRowDrop}` : ""}`}
        data-id={entry.id}
        data-type="folder"
        data-name={entry.name}
        data-drop-folder={entry.id}
      >
        <span className={`${styles.listThumb} ${styles.listThumbFolder}`}>
          <FolderFilledIcon className={styles.listFolderIcon} width={26} height={26} />
        </span>
        <span className={styles.listName}>{entry.name}</span>
        {entry.pinned && (
          <StarFilledIcon className={styles.listStar} width={18} height={18} aria-label="Favorite" />
        )}
      </Link>
    );
  }
  return (
    <Link
      to={`/doc/${encodeURIComponent(entry.id)}`}
      className={styles.listRow}
      data-id={entry.id}
      data-type={entry.type}
      data-name={entry.name}
    >
      <span className={styles.listThumb}>
        <Thumbnail entry={entry} />
      </span>
      <span className={styles.listName}>{entry.name}</span>
      <span className={styles.listMeta}>{metaText(entry)}</span>
      {entry.pinned && (
        <StarFilledIcon className={styles.listStar} width={18} height={18} aria-label="Favorite" />
      )}
    </Link>
  );
}

function SortMenu() {
  const {
    sort,
    setSortField,
    setSortDirection,
    setSorting,
    view,
    setView,
  } = useLibrary();
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);
  const buttonRef = useRef(null);
  const current = SORT_OPTIONS.find((option) => option.id === sort.field) || SORT_OPTIONS[0];

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event) => {
      if (rootRef.current && !rootRef.current.contains(event.target)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const choose = (action) => {
    action();
    setOpen(false);
  };

  return (
    <div className={styles.sortWrap} ref={rootRef}>
      <button
        type="button"
        ref={buttonRef}
        className={styles.sortButton}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Sort and view"
        onClick={() => setOpen((value) => !value)}
      >
        <span>{current.label}</span>
        <ChevronWideIcon width={26} height={26} />
      </button>
      {open && (
        <div className={styles.menu} role="menu" aria-label="Sort and view">
          <div className={styles.menuLabel}>Sort by</div>
          {SORT_OPTIONS.map((option) => (
            <button
              key={option.id}
              type="button"
              role="menuitemradio"
              aria-checked={sort.field === option.id}
              className={styles.menuItem}
              onClick={() => choose(() => setSortField(option.id))}
            >
              <span>{option.label}</span>
              <span className={styles.menuCheck} aria-hidden="true">
                {sort.field === option.id && <CheckIcon width={16} height={16} />}
              </span>
            </button>
          ))}
          <div className={styles.menuDivider} role="separator" />
          <button
            type="button"
            role="menuitemradio"
            aria-checked={sort.direction === "asc"}
            className={styles.menuItem}
            onClick={() => choose(() => setSortDirection("asc"))}
          >
            <span>Ascending</span>
            <span className={styles.menuCheck} aria-hidden="true">
              {sort.direction === "asc" && <CheckIcon width={16} height={16} />}
            </span>
          </button>
          <button
            type="button"
            role="menuitemradio"
            aria-checked={sort.direction === "desc"}
            className={styles.menuItem}
            onClick={() => choose(() => setSortDirection("desc"))}
          >
            <span>Descending</span>
            <span className={styles.menuCheck} aria-hidden="true">
              {sort.direction === "desc" && <CheckIcon width={16} height={16} />}
            </span>
          </button>
          <div className={styles.menuDivider} role="separator" />
          <div className={styles.menuLabel}>View</div>
          <button
            type="button"
            role="menuitemradio"
            aria-checked={view === "grid"}
            className={styles.menuItem}
            onClick={() => choose(() => setView("grid"))}
          >
            <span>Grid view</span>
            <span className={styles.menuCheck} aria-hidden="true">
              {view === "grid" && <CheckIcon width={16} height={16} />}
            </span>
          </button>
          <button
            type="button"
            role="menuitemradio"
            aria-checked={view === "list"}
            className={styles.menuItem}
            onClick={() => choose(() => setView("list"))}
          >
            <span>List view</span>
            <span className={styles.menuCheck} aria-hidden="true">
              {view === "list" && <CheckIcon width={16} height={16} />}
            </span>
          </button>
        </div>
      )}
    </div>
  );
}

function Breadcrumb({ folder, byId }) {
  const chain = [];
  const seen = new Set();
  let parentId = folder?.parent;
  while (parentId && parentId !== "trash" && !seen.has(parentId)) {
    seen.add(parentId);
    const parent = byId.get(parentId);
    if (!parent || parent.type !== "folder") break;
    chain.unshift(parent);
    parentId = parent.parent;
  }
  return (
    <nav className={styles.breadcrumb} aria-label="Breadcrumb">
      <Link to="/" className={styles.crumbLink}>
        My files
      </Link>
      {chain.map((item) => (
        <span key={item.id} className={styles.crumb}>
          <span className={styles.crumbSep} aria-hidden="true">
            /
          </span>
          <Link to={`/folder/${encodeURIComponent(item.id)}`} className={styles.crumbLink}>
            {item.name}
          </Link>
        </span>
      ))}
      {folder && (
        <span className={styles.crumb}>
          <span className={styles.crumbSep} aria-hidden="true">
            /
          </span>
          <span className={styles.crumbCurrent} aria-current="page">
            {folder.name}
          </span>
        </span>
      )}
    </nav>
  );
}

export default function LibraryPage({ mode = "root" }) {
  const library = useLibrary();
  const importState = useImport();
  const dragging = Boolean(importState?.dragging);
  const { entries, byId, loading, error, sort, view } = library;
  const params = useParams();

  const folderId = mode === "folder" ? params.id : null;
  const folder = folderId ? byId.get(folderId) : null;
  const filterKey = mode === "filter" ? params.filter : null;
  const filter = filterKey ? FILTERS[filterKey] : null;

  let title = "My files";
  let listEntries = [];
  let isFlat = false;
  let emptyTitle = "No files yet";
  let emptyHint = "Create a notebook, create a folder or import a file to get started.";
  let folderMissing = false;

  if (mode === "folder") {
    if (folder && folder.type === "folder") {
      title = folder.name;
      listEntries = entries.filter(
        (entry) => (entry.parent || "") === folder.id && !isTrashed(entry)
      );
      emptyTitle = "This folder is empty";
      emptyHint = "Move a file here or create something new.";
    } else {
      folderMissing = !loading && !folder;
      title = folder ? folder.name : "Folder";
      listEntries = [];
      emptyTitle = folderMissing ? "Folder not found" : "This folder is empty";
      emptyHint = folderMissing
        ? "The folder may have been moved or deleted."
        : "Move a file here or create something new.";
    }
  } else if (mode === "filter") {
    title = filter ? filter.title : "My files";
    if (filter) {
      listEntries = entries.filter((entry) => !isTrashed(entry) && filter.match(entry));
      isFlat = true;
      emptyTitle = filter.emptyTitle;
      emptyHint = filter.emptyHint;
    }
  } else {
    title = "My files";
    listEntries = entries.filter(
      (entry) => (entry.parent || "") === "" && !isTrashed(entry)
    );
  }

  const sorted = useMemo(() => {
    return [...listEntries].sort((a, b) => compareEntries(a, b, sort));
  }, [listEntries, sort]);

  const folders = useMemo(
    () => (isFlat ? [] : sorted.filter((entry) => entry.type === "folder")),
    [isFlat, sorted]
  );
  const documents = useMemo(
    () => (isFlat ? sorted : sorted.filter((entry) => entry.type !== "folder")),
    [isFlat, sorted]
  );
  const hasItems = folders.length > 0 || documents.length > 0;

  return (
    <section className={styles.page} data-view={view} aria-label={title}>
      <header className={styles.header}>
        <div className={styles.titleBlock}>
          {mode === "folder" && (
            <Breadcrumb folder={folder} byId={byId} />
          )}
          <div className={styles.titleRow}>
            {mode === "folder" && (
              <Link
                to={folder?.parent ? `/folder/${encodeURIComponent(folder.parent)}` : "/"}
                className={styles.backLink}
                aria-label="Back"
              >
                <ChevronLeftIcon width={20} height={20} />
              </Link>
            )}
            <h1 className={styles.title}>{title}</h1>
          </div>
        </div>
        <SortMenu />
      </header>

      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}

      {!hasItems && !error && (
        <div
          className={`${styles.dropBody}${dragging ? ` ${styles.dropBodyDragging}` : ""}`}
        >
          <div className={styles.empty} role="status">
            {loading ? (
              <p className={styles.emptyHint}>Loading…</p>
            ) : (
              <>
                <p className={styles.emptyTitle}>{emptyTitle}</p>
                <p className={styles.emptyHint}>{emptyHint}</p>
              </>
            )}
          </div>
          <DropOverlay />
        </div>
      )}

      {hasItems && view === "grid" && (
        <div className={styles.gridArea}>
          {folders.length > 0 && (
            <div className={styles.folderGrid} data-testid="folder-grid">
              {folders.map((entry) => (
                <FolderTile key={entry.id} entry={entry} />
              ))}
            </div>
          )}
          <div
            className={`${styles.dropBody}${dragging ? ` ${styles.dropBodyDragging}` : ""}`}
          >
            {documents.length > 0 && (
              <div className={styles.docGrid} data-testid="doc-grid">
                {documents.map((entry) =>
                  entry.type === "folder" ? (
                    <FolderTile key={entry.id} entry={entry} />
                  ) : (
                    <DocumentCard key={entry.id} entry={entry} />
                  )
                )}
              </div>
            )}
            <DropOverlay />
          </div>
        </div>
      )}

      {hasItems && view === "list" && (
        <div
          className={`${styles.dropBody}${dragging ? ` ${styles.dropBodyDragging}` : ""}`}
        >
          <div className={styles.list} data-testid="file-list">
            {folders.map((entry) => (
              <ListRow key={entry.id} entry={entry} kind="folder" />
            ))}
            {documents.map((entry) =>
              entry.type === "folder" ? (
                <ListRow key={entry.id} entry={entry} kind="folder" />
              ) : (
                <ListRow key={entry.id} entry={entry} kind="doc" />
              )
            )}
          </div>
          <DropOverlay />
        </div>
      )}

    </section>
  );
}
