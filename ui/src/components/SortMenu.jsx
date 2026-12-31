import { useEffect, useRef, useState } from "react";

import { CheckIcon, ChevronWideIcon } from "./icons";
import { SORT_OPTIONS, useLibrary } from "../library/store";
import styles from "./SortMenu.module.scss";

export default function SortMenu() {
  const {
    sort,
    setSortField,
    setSortDirection,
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
