import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { toast } from "react-toastify";

import { useLibrary } from "../library/store";
import { useOrganize } from "../library/organize";
import {
  DuplicateIcon,
  EditIcon,
  DownloadIcon,
  ExportIcon,
  FavoriteIcon,
  MoveIcon,
  StarFilledIcon,
  TagIcon,
  TrashIcon,
} from "./icons";
import organizeStyles from "./Organize.module.scss";
import styles from "./ContextMenu.module.scss";
import { downloadOriginalFile, downloadRmDocFile } from "../services/export.service";

export default function ContextMenu({ position, x, y, items, onClose, label }) {
  const library = useLibrary();
  const organize = useOrganize();
  const menuRef = useRef(null);
  const generic = Array.isArray(items);
  const startX = generic ? x : position?.x ?? 0;
  const startY = generic ? y : position?.y ?? 0;
  const [coords, setCoords] = useState({ left: startX, top: startY });

  const selectedItems = useMemo(() => {
    if (generic) return [];
    return library.selectedIds
      .map((id) => library.byId.get(id))
      .filter(Boolean);
  }, [generic, library.selectedIds, library.byId]);

  const selectedIds = library.selectedIds;

  const defaultEntries = useMemo(() => {
    if (generic) return [];
    const count = selectedItems.length || selectedIds.length;
    const single = count === 1;
    const allPinned =
      selectedItems.length > 0 && selectedItems.every((entry) => entry.pinned);
    const target = single ? selectedItems[0] : null;
    const isDoc = Boolean(target && target.type !== "folder");
    const canOriginal = Boolean(
      target && (target.type === "pdf" || target.type === "epub")
    );
    return [
      {
        key: "favorite",
        label: allPinned ? "Remove from Favorites" : "Favorite",
        icon: allPinned ? (
          <StarFilledIcon width={18} height={18} />
        ) : (
          <FavoriteIcon width={18} height={18} />
        ),
        onClick: () => organize.toggleFavorite(selectedIds),
      },
      {
        key: "rename",
        label: "Rename",
        icon: <EditIcon width={18} height={18} />,
        disabled: !single,
        onClick: () => organize.openRename(selectedIds[0]),
      },
      {
        key: "move",
        label: "Move",
        icon: <MoveIcon width={18} height={18} />,
        onClick: () => organize.openMove(selectedIds),
      },
      {
        key: "duplicate",
        label: "Duplicate",
        icon: <DuplicateIcon width={18} height={18} />,
        onClick: () => organize.duplicateItems(selectedIds),
      },
      {
        key: "tag",
        label: "Tag",
        icon: <TagIcon width={18} height={18} />,
        onClick: () => organize.openTag(selectedIds),
      },
      {
        key: "export",
        label: "Export",
        icon: <ExportIcon width={18} height={18} />,
        disabled: !isDoc,
        title: !isDoc ? "Select one document to export" : undefined,
        onClick: () => organize.openExport(target),
      },
      ...(canOriginal
        ? [
            {
              key: "original",
              label: "Download original",
              icon: <DownloadIcon width={18} height={18} />,
              onClick: () => {
                downloadOriginalFile(target).catch((error) => {
                  toast.error(
                    error.message || "Could not download the original file"
                  );
                });
              },
            },
          ]
        : []),
      ...(isDoc
        ? [
            {
              key: "rmdoc",
              label: "Download .rmdoc",
              icon: <DownloadIcon width={18} height={18} />,
              onClick: () => {
                downloadRmDocFile(target).catch((error) => {
                  toast.error(error.message || "Could not download the .rmdoc");
                });
              },
            },
          ]
        : []),
      {
        key: "trash",
        label: "Move to trash",
        icon: <TrashIcon width={18} height={18} />,
        destructive: true,
        onClick: () => organize.trashItems(selectedIds),
      },
    ];
  }, [generic, organize, selectedIds, selectedItems]);

  const menuLabel = useMemo(() => {
    if (generic) return label || "Context menu";
    const count = selectedItems.length || selectedIds.length;
    return count === 1 && selectedItems[0]
      ? `Item actions: Options for ${selectedItems[0].name}`
      : "Item actions";
  }, [generic, label, selectedIds.length, selectedItems]);

  const entryCount = generic ? items.length : defaultEntries.length;

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    const margin = 8;
    const left = Math.max(
      margin,
      Math.min(startX, window.innerWidth - rect.width - margin)
    );
    const top = Math.max(
      margin,
      Math.min(startY, window.innerHeight - rect.height - margin)
    );
    setCoords({ left, top });
  }, [startX, startY, entryCount]);

  useEffect(() => {
    const menu = menuRef.current;
    const focusId = window.setTimeout(() => {
      const first = menu?.querySelector('[role="menuitem"]:not(:disabled)');
      first?.focus?.();
    }, 0);
    const onPointerDown = (event) => {
      if (menu && !menu.contains(event.target)) onClose?.();
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        onClose?.();
        return;
      }
      if (!menu) return;
      const entries = Array.from(
        menu.querySelectorAll('[role="menuitem"]:not(:disabled)')
      );
      if (!entries.length) return;
      const index = entries.indexOf(document.activeElement);
      if (event.key === "ArrowDown") {
        event.preventDefault();
        entries[(index + 1 + entries.length) % entries.length].focus();
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        entries[(index - 1 + entries.length) % entries.length].focus();
      } else if (event.key === "Home") {
        event.preventDefault();
        entries[0].focus();
      } else if (event.key === "End") {
        event.preventDefault();
        entries[entries.length - 1].focus();
      }
    };
    const onViewportChange = () => onClose?.();
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", onViewportChange);
    // Selecting an item opens the selection bar, which changes the page
    // layout and can emit a scroll event right after the menu mounts. Arm the
    // close-on-scroll listener once that layout shift has settled.
    const scrollArm = window.setTimeout(() => {
      window.addEventListener("scroll", onViewportChange, true);
    }, 180);
    return () => {
      window.clearTimeout(scrollArm);
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("resize", onViewportChange);
      window.removeEventListener("scroll", onViewportChange, true);
      window.clearTimeout(focusId);
    };
  }, [onClose]);

  if (generic) {
    return (
      <div
        ref={menuRef}
        className={styles.menu}
        role="menu"
        aria-label={menuLabel}
        style={{ left: coords.left, top: coords.top }}
        onContextMenu={(event) => event.preventDefault()}
      >
        {items.map((item) => (
          <button
            key={item.id || item.label}
            type="button"
            role="menuitem"
            className={`${styles.item}${item.danger ? ` ${styles.danger}` : ""}`}
            disabled={item.disabled}
            title={item.title}
            onClick={() => {
              onClose?.();
              item.onSelect?.();
            }}
          >
            {item.label}
          </button>
        ))}
      </div>
    );
  }

  const run = (action) => {
    onClose?.();
    action();
  };

  return (
    <div
      ref={menuRef}
      className={organizeStyles.contextMenu}
      role="menu"
      aria-label={menuLabel}
      style={{ left: coords.left, top: coords.top }}
      onContextMenu={(event) => event.preventDefault()}
    >
      {defaultEntries.map((item) => (
        <div key={item.key}>
          {item.key === "trash" && (
            <div className={organizeStyles.menuDivider} role="separator" />
          )}
          <button
            type="button"
            role="menuitem"
            className={`${organizeStyles.contextItem}${
              item.destructive ? ` ${organizeStyles.contextDanger}` : ""
            }`}
            disabled={item.disabled}
            title={item.title}
            onClick={() => run(item.onClick)}
          >
            <span className={organizeStyles.contextIcon} aria-hidden="true">
              {item.icon}
            </span>
            <span>{item.label}</span>
          </button>
        </div>
      ))}
    </div>
  );
}
