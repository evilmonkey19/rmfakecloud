import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useHistory, useLocation, useParams } from "react-router-dom";

import {
  CheckIcon,
  ChevronLeftIcon,
  ChevronWideIcon,
  FolderFilledIcon,
  MoreIcon,
  StarFilledIcon,
} from "../../components/icons";
import ContextMenu from "../../components/ContextMenu";
import { SORT_OPTIONS, useLibrary } from "../../library/store";
import { useOrganize } from "../../library/organize";
import { DropOverlay, useImport } from "../../library/import";
import ItemMenu from "../../components/ItemMenu";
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

export function compareEntries(a, b, sort) {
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

export function metaText(entry) {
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

function menuItemsFor(entry, { trashMode, actions }) {
  if (trashMode) {
    return [
      { label: "Restore", onSelect: () => actions?.onRestore?.(entry) },
      {
        label: "Delete permanently",
        danger: true,
        onSelect: () => actions?.onDelete?.(entry),
      },
    ];
  }
  return [
    { label: "Move to trash", onSelect: () => actions?.onTrash?.(entry) },
  ];
}

function ItemCheckbox({ entry, selected, onToggle }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={selected}
      aria-label={`${selected ? "Deselect" : "Select"} ${entry.name}`}
      className={`${styles.checkbox}${selected ? ` ${styles.checkboxOn}` : ""}`}
      onClick={(event) => {
        event.preventDefault();
        event.stopPropagation();
        onToggle(entry.id);
      }}
      onMouseDown={(event) => event.stopPropagation()}
      onDragStart={(event) => event.preventDefault()}
    >
      {selected && <CheckIcon width={15} height={15} strokeWidth={2.6} />}
    </button>
  );
}

function MoreButton({ entry, onMore, className = "" }) {
  return (
    <button
      type="button"
      className={`${styles.moreButton}${className ? ` ${className}` : ""}`}
      aria-label={`Options for ${entry.name}`}
      title="Options"
      onClick={(event) => onMore(event, entry)}
      onMouseDown={(event) => event.stopPropagation()}
      onDragStart={(event) => event.preventDefault()}
    >
      <MoreIcon width={18} height={18} />
    </button>
  );
}

export function FolderTile({
  entry,
  trashMode = false,
  actions,
  selected,
  onToggle,
  onItemClick,
  onContextMenu,
  onMore,
  onDragStart,
  onDragEnd,
  organize,
}) {
  const importState = useImport();
  if (trashMode) {
    return (
      <div className={styles.itemWithMenu}>
        <div
          className={styles.folderTile}
          data-id={entry.id}
          data-type="folder"
          data-name={entry.name}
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
        </div>
        <ItemMenu
          className={`${styles.itemMenuSlot} ${styles.folderMenuSlot}`}
          label={`Options for ${entry.name}`}
          items={menuItemsFor(entry, { trashMode, actions })}
        />
      </div>
    );
  }
  const importDrop = importState?.dropFolderId === entry.id;
  const drop = organize.dropProps(entry.id, { openOnHover: true });
  const dropActive = organize.dropOverId === entry.id;
  const dragging = organize.draggingIds.includes(entry.id);
  return (
    <Link
      to={`/folder/${encodeURIComponent(entry.id)}`}
      className={`${styles.folderTile}${selected ? ` ${styles.folderTileSelected}` : ""}${
        dropActive ? ` ${styles.dropTarget}` : ""
      }${importDrop ? ` ${styles.folderTileDrop}` : ""}${
        dragging ? ` ${styles.dragging}` : ""
      }`}
      data-id={entry.id}
      data-item-id={entry.id}
      data-type="folder"
      data-name={entry.name}
      data-drop-folder={entry.id}
      aria-label={entry.name}
      draggable
      onClick={(event) => onItemClick(event, entry)}
      onContextMenu={(event) => onContextMenu(event, entry)}
      onDragStart={(event) => onDragStart(event, entry)}
      onDragEnd={onDragEnd}
      {...drop}
    >
      <ItemCheckbox entry={entry} selected={selected} onToggle={onToggle} />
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
      <MoreButton entry={entry} onMore={onMore} />
    </Link>
  );
}

export function DocumentCard({
  entry,
  trashMode = false,
  actions,
  selected,
  onToggle,
  onItemClick,
  onContextMenu,
  onMore,
  onDragStart,
  onDragEnd,
}) {
  const meta = metaText(entry);
  const location = useLocation();
  if (trashMode) {
    return (
      <div className={styles.itemWithMenu}>
        <div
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
        </div>
        <ItemMenu
          className={`${styles.itemMenuSlot} ${styles.cardMenuSlot}`}
          label={`Options for ${entry.name}`}
          items={menuItemsFor(entry, { trashMode, actions })}
        />
      </div>
    );
  }
  return (
    <Link
      to={{
        pathname: `/doc/${encodeURIComponent(entry.id)}`,
        state: { from: `${location.pathname}${location.search}` },
      }}
      className={`${styles.card}${selected ? ` ${styles.cardSelected}` : ""}${
        entry._dragging ? ` ${styles.dragging}` : ""
      }`}
      data-id={entry.id}
      data-item-id={entry.id}
      data-type={entry.type}
      data-name={entry.name}
      aria-label={entry.name}
      draggable
      onClick={(event) => onItemClick(event, entry)}
      onContextMenu={(event) => onContextMenu(event, entry)}
      onDragStart={(event) => onDragStart(event, entry)}
      onDragEnd={onDragEnd}
    >
      <div className={styles.cardMedia}>
        <Thumbnail entry={entry} />
        <ItemCheckbox entry={entry} selected={selected} onToggle={onToggle} />
        <MoreButton entry={entry} onMore={onMore} />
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
        <div className={styles.cardMeta}>{meta}</div>
      </div>
    </Link>
  );
}

export function ListRow({
  entry,
  kind,
  trashMode = false,
  actions,
  selected,
  onToggle,
  onItemClick,
  onContextMenu,
  onMore,
  onDragStart,
  onDragEnd,
  organize,
}) {
  const importState = useImport();
  const location = useLocation();
  const isFolder = kind === "folder";
  if (trashMode) {
    return (
      <div className={styles.itemWithMenu}>
        <div
          className={styles.listRow}
          data-id={entry.id}
          data-type={isFolder ? "folder" : entry.type}
          data-name={entry.name}
        >
          {isFolder ? (
            <span className={`${styles.listThumb} ${styles.listThumbFolder}`}>
              <FolderFilledIcon className={styles.listFolderIcon} width={26} height={26} />
            </span>
          ) : (
            <span className={styles.listThumb}>
              <Thumbnail entry={entry} />
            </span>
          )}
          <span className={styles.listName}>{entry.name}</span>
          {!isFolder && <span className={styles.listMeta}>{metaText(entry)}</span>}
          {entry.pinned && (
            <StarFilledIcon className={styles.listStar} width={18} height={18} aria-label="Favorite" />
          )}
        </div>
        <ItemMenu
          className={`${styles.itemMenuSlot} ${styles.listMenuSlot}`}
          label={`Options for ${entry.name}`}
          items={menuItemsFor(entry, { trashMode, actions })}
        />
      </div>
    );
  }
  const importDrop = isFolder && importState?.dropFolderId === entry.id;
  const drop = isFolder ? organize.dropProps(entry.id, { openOnHover: true }) : {};
  const dropActive = isFolder && organize.dropOverId === entry.id;
  return (
    <Link
      to={
        isFolder
          ? `/folder/${encodeURIComponent(entry.id)}`
          : {
              pathname: `/doc/${encodeURIComponent(entry.id)}`,
              state: { from: `${location.pathname}${location.search}` },
            }
      }
      className={`${styles.listRow}${selected ? ` ${styles.listRowSelected}` : ""}${
        dropActive ? ` ${styles.dropTarget}` : ""
      }${importDrop ? ` ${styles.listRowDrop}` : ""}${
        organize.draggingIds.includes(entry.id) ? ` ${styles.dragging}` : ""
      }`}
      data-id={entry.id}
      data-item-id={entry.id}
      data-type={isFolder ? "folder" : entry.type}
      data-name={entry.name}
      data-drop-folder={isFolder ? entry.id : undefined}
      aria-label={entry.name}
      draggable
      onClick={(event) => onItemClick(event, entry)}
      onContextMenu={(event) => onContextMenu(event, entry)}
      onDragStart={(event) => onDragStart(event, entry)}
      onDragEnd={onDragEnd}
      {...drop}
    >
      <ItemCheckbox entry={entry} selected={selected} onToggle={onToggle} />
      {isFolder ? (
        <span className={`${styles.listThumb} ${styles.listThumbFolder}`}>
          <FolderFilledIcon className={styles.listFolderIcon} width={26} height={26} />
        </span>
      ) : (
        <span className={styles.listThumb}>
          <Thumbnail entry={entry} />
        </span>
      )}
      <span className={styles.listName}>{entry.name}</span>
      {!isFolder && <span className={styles.listMeta}>{metaText(entry)}</span>}
      {entry.pinned && (
        <StarFilledIcon className={styles.listStar} width={18} height={18} aria-label="Favorite" />
      )}
      <MoreButton entry={entry} onMore={onMore} />
    </Link>
  );
}

function sortLabel(option, variant) {
  if (variant === "trash" && option.id === "opened") return "Last updated";
  return option.label;
}

export function SortMenu({ variant } = {}) {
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
    <div
      className={`${styles.sortWrap}${variant === "trash" ? ` ${styles.sortWrapTrash}` : ""}`}
      ref={rootRef}
    >
      {variant === "trash" && <span className={styles.sortEyebrow}>Sort by</span>}
      <button
        type="button"
        ref={buttonRef}
        className={styles.sortButton}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Sort and view"
        onClick={() => setOpen((value) => !value)}
      >
        <span>{sortLabel(current, variant)}</span>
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
              <span>{sortLabel(option, variant)}</span>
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

function Breadcrumb({ folder, byId, organize }) {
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
  const dropClass = (id) =>
    `${styles.crumbLink}${organize.dropOverId === id ? ` ${styles.crumbDrop}` : ""}`;
  return (
    <nav className={styles.breadcrumb} aria-label="Breadcrumb">
      <Link to="/" className={dropClass("")} {...organize.dropProps("")}>
        My files
      </Link>
      {chain.map((item) => (
        <span key={item.id} className={styles.crumb}>
          <span className={styles.crumbSep} aria-hidden="true">
            /
          </span>
          <Link
            to={`/folder/${encodeURIComponent(item.id)}`}
            className={dropClass(item.id)}
            {...organize.dropProps(item.id)}
          >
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
  const organize = useOrganize();
  const importState = useImport();
  const dragging = Boolean(importState?.dragging);
  const {
    entries,
    byId,
    loading,
    error,
    sort,
    view,
    selection,
    selectedIds,
    toggleSelection,
    clearSelection,
    selectAll,
  } = library;
  const params = useParams();
  const history = useHistory();
  const location = useLocation();

  useEffect(() => {
    try {
      window.sessionStorage.setItem(
        "rm.library.path",
        `${location.pathname}${location.search}`
      );
    } catch (err) {
      // storage unavailable
    }
  }, [location.pathname, location.search]);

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
    const folderAvailable = Boolean(
      folder && folder.type === "folder" && !isTrashed(folder)
    );
    if (folderAvailable) {
      title = folder.name;
      listEntries = entries.filter(
        (entry) => (entry.parent || "") === folder.id && !isTrashed(entry)
      );
      emptyTitle = "This folder is empty";
      emptyHint = "Move a file here or create something new.";
    } else {
      folderMissing = !loading && (!folder || isTrashed(folder));
      title = folderAvailable ? folder.name : "Folder";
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
  const renderedEntries = useMemo(
    () => [...folders, ...documents],
    [folders, documents]
  );
  const orderedIds = useMemo(
    () => renderedEntries.map((entry) => entry.id),
    [renderedEntries]
  );
  const allSelected =
    orderedIds.length > 0 && orderedIds.every((id) => selection.has(id));
  const someSelected = orderedIds.some((id) => selection.has(id));
  const selecting = selection.size > 0;

  const sectionRef = useRef(null);
  const anchorRef = useRef(null);
  const [menu, setMenu] = useState(null);
  const closeMenu = useCallback(() => setMenu(null), []);

  // A selection belongs to the list it was made in. Keep it while a drag
  // hovers into a folder, otherwise clear it when navigating or unmounting.
  useEffect(() => {
    if (organize.isDragging) return;
    clearSelection();
    setMenu(null);
    anchorRef.current = null;
  }, [folderId, filterKey, mode, organize.isDragging, clearSelection]);

  useEffect(
    () => () => {
      clearSelection();
    },
    [clearSelection]
  );

  useEffect(() => {
    const onKeyDown = (event) => {
      if (event.defaultPrevented || event.key !== "Escape") return;
      if (document.querySelector('[role="dialog"], [role="menu"]')) return;
      if (!selectedIds.length) return;
      event.preventDefault();
      clearSelection();
      anchorRef.current = null;
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [selectedIds.length, clearSelection]);

  const toggleItem = useCallback(
    (id) => {
      toggleSelection(id);
      anchorRef.current = id;
    },
    [toggleSelection]
  );

  const handleItemClick = (event, entry) => {
    if (event.defaultPrevented) return;
    const id = entry.id;
    if (event.metaKey || event.ctrlKey) {
      event.preventDefault();
      toggleSelection(id);
      anchorRef.current = id;
      return;
    }
    if (event.shiftKey) {
      event.preventDefault();
      const order = orderedIds;
      const anchor =
        anchorRef.current && order.includes(anchorRef.current) ? anchorRef.current : id;
      const from = order.indexOf(anchor);
      const to = order.indexOf(id);
      if (from >= 0 && to >= 0) {
        const start = Math.min(from, to);
        const end = Math.max(from, to);
        selectAll(order.slice(start, end + 1));
        if (!anchorRef.current) anchorRef.current = id;
      }
      return;
    }
    if (selection.size > 1 || (selection.size === 1 && !selection.has(id))) {
      event.preventDefault();
      toggleSelection(id);
      anchorRef.current = id;
      return;
    }
    if (selection.size === 1 && selection.has(id)) {
      clearSelection();
      anchorRef.current = id;
      return;
    }
    anchorRef.current = id;
  };

  const ensureMenuSelection = (entry) => {
    if (!selection.has(entry.id)) {
      selectAll([entry.id]);
      anchorRef.current = entry.id;
    }
  };

  const handleContextMenu = (event, entry) => {
    event.preventDefault();
    ensureMenuSelection(entry);
    setMenu({ x: event.clientX, y: event.clientY });
  };

  const handleMore = (event, entry) => {
    event.preventDefault();
    event.stopPropagation();
    ensureMenuSelection(entry);
    const rect = event.currentTarget.getBoundingClientRect();
    setMenu({ x: rect.right, y: rect.bottom + 4 });
  };

  const handleDragStart = (event, entry) => {
    const ids = selection.has(entry.id) ? selectedIds : [entry.id];
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("application/x-rm-ids", JSON.stringify(ids));
      event.dataTransfer.setData(
        "text/plain",
        ids.length === 1 ? entry.name : `${ids.length} items`
      );
    }
    organize.beginDrag(ids);
  };

  const handleDragEnd = () => organize.endDrag();

  const openMenuForItem = (id, x, y) => {
    const entry = byId.get(id);
    if (!entry) return;
    ensureMenuSelection(entry);
    setMenu({ x, y });
  };

  const moveFocus = (event) => {
    const target = event.target;
    const activeItem = target?.closest?.("[data-item-id]");
    const list = Array.from(sectionRef.current?.querySelectorAll("[data-item-id]") || []);
    if (!list.length) return;
    let nextEl = null;
    if (!activeItem) {
      nextEl = list[0];
    } else if (event.key === "Home") {
      nextEl = list[0];
    } else if (event.key === "End") {
      nextEl = list[list.length - 1];
    } else {
      const rect = activeItem.getBoundingClientRect();
      const dir = {
        ArrowLeft: [-1, 0],
        ArrowRight: [1, 0],
        ArrowUp: [0, -1],
        ArrowDown: [0, 1],
      }[event.key];
      let best = null;
      let bestScore = Infinity;
      for (const el of list) {
        if (el === activeItem) continue;
        const r = el.getBoundingClientRect();
        const dx = r.left + r.width / 2 - (rect.left + rect.width / 2);
        const dy = r.top + r.height / 2 - (rect.top + rect.height / 2);
        const primary = dir[0] !== 0 ? dx * dir[0] : dy * dir[1];
        if (primary <= 4) continue;
        const perpendicular = dir[0] !== 0 ? Math.abs(dy) : Math.abs(dx);
        const score = primary + perpendicular * 2;
        if (score < bestScore) {
          bestScore = score;
          best = el;
        }
      }
      if (!best) {
        const idx = list.indexOf(activeItem);
        if (dir[0] === 1 || dir[1] === 1) best = list[Math.min(list.length - 1, idx + 1)];
        else if (dir[0] === -1 || dir[1] === -1) best = list[Math.max(0, idx - 1)];
      }
      nextEl = best;
    }
    if (nextEl) {
      event.preventDefault();
      nextEl.focus();
      nextEl.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  };

  const handleKeyDown = (event) => {
    const target = event.target;
    const tag = target?.tagName;
    if (target?.closest?.('[role="dialog"], [role="menu"]')) return;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target?.isContentEditable) {
      return;
    }
    const activeItem = target?.closest?.("[data-item-id]");
    const key = event.key;

    if (key === "Escape") {
      if (menu) {
        setMenu(null);
        event.preventDefault();
        return;
      }
      if (selectedIds.length) {
        event.preventDefault();
        clearSelection();
        anchorRef.current = null;
      }
      return;
    }
    if (key === "ContextMenu" || (event.shiftKey && key === "F10")) {
      if (activeItem) {
        event.preventDefault();
        const rect = activeItem.getBoundingClientRect();
        openMenuForItem(activeItem.dataset.itemId, rect.left + 24, rect.bottom + 4);
      }
      return;
    }
    if (key === " " || event.code === "Space") {
      if (activeItem && !target.closest("button") && !target.closest("input")) {
        event.preventDefault();
        const id = activeItem.dataset.itemId;
        toggleSelection(id);
        anchorRef.current = id;
      }
      return;
    }
    if (key === "Enter") {
      if (activeItem && target.matches?.("a[data-item-id]")) {
        event.preventDefault();
        const href = target.getAttribute("href");
        clearSelection();
        if (href) history.push(href);
      }
      return;
    }
    if (key === "F2") {
      if (selectedIds.length === 1) {
        event.preventDefault();
        organize.openRename(selectedIds[0]);
      } else if (selectedIds.length === 0 && activeItem) {
        event.preventDefault();
        organize.openRename(activeItem.dataset.itemId);
      }
      return;
    }
    if (key === "Delete") {
      if (selectedIds.length) {
        event.preventDefault();
        organize.trashItems(selectedIds);
      } else if (activeItem) {
        event.preventDefault();
        organize.trashItems([activeItem.dataset.itemId]);
      }
      return;
    }
    if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(key)) {
      if (!activeItem && target !== sectionRef.current) return;
      moveFocus(event);
    }
  };

  const toggleSelectAll = () => {
    if (allSelected) {
      clearSelection();
      anchorRef.current = null;
    } else {
      selectAll(orderedIds);
      anchorRef.current = orderedIds[0] || null;
    }
  };

  const itemProps = (entry) => ({
    entry,
    selected: selection.has(entry.id),
    onToggle: toggleItem,
    onItemClick: handleItemClick,
    onContextMenu: handleContextMenu,
    onMore: handleMore,
    onDragStart: handleDragStart,
    onDragEnd: handleDragEnd,
    organize,
  });

  return (
    <section
      ref={sectionRef}
      tabIndex={-1}
      className={`${styles.page}${selecting ? ` ${styles.selecting}` : ""}`}
      data-view={view}
      aria-label={title}
      onKeyDown={handleKeyDown}
    >
      <header className={styles.header}>
        <div className={styles.titleBlock}>
          {mode === "folder" && (
            <Breadcrumb folder={folder} byId={byId} organize={organize} />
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
        <div className={styles.headerActions}>
          {hasItems && (
            <button
              type="button"
              role="checkbox"
              aria-checked={allSelected ? "true" : someSelected ? "mixed" : "false"}
              aria-label="Select all"
              className={styles.selectAllButton}
              onClick={toggleSelectAll}
            >
              <span
                className={`${styles.selectAllBox}${
                  allSelected || someSelected ? ` ${styles.selectAllBoxOn}` : ""
                }`}
                aria-hidden="true"
              >
                {allSelected && <CheckIcon width={14} height={14} strokeWidth={2.6} />}
                {someSelected && !allSelected && <span className={styles.selectAllDash} />}
              </span>
              <span className={styles.selectAllLabel}>Select all</span>
            </button>
          )}
          <SortMenu />
        </div>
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
                <FolderTile key={entry.id} {...itemProps(entry)} />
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
                    <FolderTile key={entry.id} {...itemProps(entry)} />
                  ) : (
                    <DocumentCard
                      key={entry.id}
                      {...itemProps(entry)}
                      entry={{ ...entry, _dragging: organize.draggingIds.includes(entry.id) }}
                    />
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
              <ListRow key={entry.id} {...itemProps(entry)} kind="folder" />
            ))}
            {documents.map((entry) =>
              entry.type === "folder" ? (
                <ListRow key={entry.id} {...itemProps(entry)} kind="folder" />
              ) : (
                <ListRow key={entry.id} {...itemProps(entry)} kind="doc" />
              )
            )}
          </div>
          <DropOverlay />
        </div>
      )}

      {menu && <ContextMenu position={menu} onClose={closeMenu} />}
    </section>
  );
}
