import { useEffect, useRef, useState } from "react";

import { MoreIcon } from "./icons";
import styles from "./ItemMenu.module.scss";

export default function ItemMenu({ label, items, className = "" }) {
  const [open, setOpen] = useState(false);
  const [position, setPosition] = useState(null);
  const rootRef = useRef(null);
  const buttonRef = useRef(null);

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event) => {
      if (rootRef.current && !rootRef.current.contains(event.target)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.stopPropagation();
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    const close = () => setOpen(false);
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", close);
    window.addEventListener("scroll", close, true);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("resize", close);
      window.removeEventListener("scroll", close, true);
    };
  }, [open]);

  const toggle = () => {
    if (open) {
      setOpen(false);
      return;
    }
    const rect = buttonRef.current?.getBoundingClientRect();
    if (rect) {
      const width = 200;
      const height = items.length * 42 + 12;
      let left = Math.min(rect.right - width, window.innerWidth - width - 8);
      left = Math.max(8, left);
      let top = rect.bottom + 4;
      if (top + height > window.innerHeight - 8) {
        top = Math.max(8, rect.top - height - 4);
      }
      setPosition({ top, left });
    }
    setOpen(true);
  };

  return (
    <div
      className={`${styles.wrap}${className ? ` ${className}` : ""}`}
      ref={rootRef}
      data-item-menu-wrap=""
    >
      <button
        type="button"
        ref={buttonRef}
        data-item-menu=""
        className={styles.trigger}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={(event) => {
          event.stopPropagation();
          toggle();
        }}
      >
        <MoreIcon width={20} height={20} />
      </button>
      {open && (
        <div
          className={styles.menu}
          role="menu"
          aria-label={label}
          style={position ? { top: position.top, left: position.left } : undefined}
        >
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              className={`${styles.menuItem}${item.danger ? ` ${styles.danger}` : ""}`}
              onClick={(event) => {
                event.stopPropagation();
                setOpen(false);
                item.onSelect?.();
              }}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
