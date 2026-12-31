import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import { useLibrary } from "../library/store";
import { useOrganize } from "../library/organize";
import {
  DuplicateIcon,
  EditIcon,
  ExportIcon,
  FavoriteIcon,
  MoveIcon,
  StarFilledIcon,
  TagIcon,
  TrashIcon,
} from "./icons";
import styles from "./Organize.module.scss";

export default function ContextMenu({ position, onClose }) {
  const { selectedIds, byId } = useLibrary();
  const organize = useOrganize();
  const menuRef = useRef(null);
  const [coords, setCoords] = useState({ left: position.x, top: position.y });

  const items = useMemo(
    () => selectedIds.map((id) => byId.get(id)).filter(Boolean),
    [selectedIds, byId]
  );
  const count = items.length || selectedIds.length;
  const single = count === 1;
  const menuLabel =
    single && items[0]
      ? `Item actions: Options for ${items[0].name}`
      : "Item actions";
  const allPinned = items.length > 0 && items.every((entry) => entry.pinned);

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    const margin = 8;
    const left = Math.max(
      margin,
      Math.min(position.x, window.innerWidth - rect.width - margin)
    );
    const top = Math.max(
      margin,
      Math.min(position.y, window.innerHeight - rect.height - margin)
    );
    setCoords({ left, top });
  }, [position.x, position.y]);

  useEffect(() => {
    const menu = menuRef.current;
    const first = menu?.querySelector('[role="menuitem"]:not(:disabled)');
    first?.focus();

    const onPointerDown = (event) => {
      if (menu && !menu.contains(event.target)) onClose();
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        onClose();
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
    const onViewportChange = () => onClose();
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", onViewportChange);
    window.addEventListener("scroll", onViewportChange, true);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("resize", onViewportChange);
      window.removeEventListener("scroll", onViewportChange, true);
    };
  }, [onClose]);

  const run = (action) => {
    onClose();
    action();
  };

  const entries = [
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
      disabled: true,
      title: "Export is not available yet",
    },
    {
      key: "trash",
      label: "Move to trash",
      icon: <TrashIcon width={18} height={18} />,
      destructive: true,
      onClick: () => organize.trashItems(selectedIds),
    },
  ];

  return (
    <div
      ref={menuRef}
      className={styles.contextMenu}
      role="menu"
      aria-label={menuLabel}
      style={{ left: coords.left, top: coords.top }}
      onContextMenu={(event) => event.preventDefault()}
    >
      {entries.map((item, index) => (
        <div key={item.key}>
          {item.key === "trash" && <div className={styles.menuDivider} role="separator" />}
          <button
            type="button"
            role="menuitem"
            className={`${styles.contextItem}${
              item.destructive ? ` ${styles.contextDanger}` : ""
            }`}
            disabled={item.disabled}
            title={item.title}
            onClick={() => run(item.onClick)}
          >
            <span className={styles.contextIcon} aria-hidden="true">
              {item.icon}
            </span>
            <span>{item.label}</span>
          </button>
        </div>
      ))}
    </div>
  );
}
