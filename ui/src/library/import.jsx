import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useLocation } from "react-router-dom";

import constants from "../common/constants";
import styles from "./Import.module.scss";

const ImportContext = createContext(null);
let nextImportId = 1;

export function useImport() {
  return useContext(ImportContext);
}

function folderFromPath(pathname) {
  const match = /^\/folder\/([^/]+)/.exec(pathname || "");
  if (!match) return "";
  try {
    return decodeURIComponent(match[1]);
  } catch (error) {
    return match[1];
  }
}

function hasFiles(event) {
  const types = event.dataTransfer && event.dataTransfer.types;
  if (!types) return false;
  for (let i = 0; i < types.length; i += 1) {
    if (types[i] === "Files") return true;
  }
  return false;
}

function folderUnderPointer(event) {
  const target = event.target;
  if (target && typeof target.closest === "function") {
    const direct = target.closest("[data-drop-folder]");
    if (direct) return direct.getAttribute("data-drop-folder") || "";
  }
  if (typeof document.elementFromPoint === "function") {
    const under = document.elementFromPoint(event.clientX || 0, event.clientY || 0);
    if (under && typeof under.closest === "function") {
      const found = under.closest("[data-drop-folder]");
      if (found) return found.getAttribute("data-drop-folder") || "";
    }
  }
  return "";
}

function statusLabel(item) {
  switch (item.status) {
    case "uploading":
      return item.progress > 0 ? `${item.progress}%` : "Uploading";
    case "done":
      return "Done";
    case "conflict":
      return "Already exists";
    case "cancelled":
      return "Cancelled";
    case "error":
      if (item.code === "unsupported") return "Unsupported file type";
      if (item.code === "too_large") return "File is too large";
      return "Import failed";
    default:
      return "Waiting";
  }
}

function errorMessage(item) {
  if (item.status !== "error" && item.status !== "conflict") return "";
  if (item.status === "conflict") {
    return item.existingName
      ? `"${item.existingName}" already exists in this folder.`
      : "A file with this name already exists in this folder.";
  }
  if (item.code === "unsupported") {
    return "PDF, EPUB, JPG, PNG and rmdoc files are supported.";
  }
  if (item.code === "too_large") {
    return "The file exceeds the maximum import size.";
  }
  return item.error || "The file could not be imported.";
}

export function ImportProvider({ children }) {
  const location = useLocation();
  const activeFolder = useMemo(
    () => folderFromPath(location.pathname),
    [location.pathname]
  );
  const activeFolderRef = useRef(activeFolder);
  activeFolderRef.current = activeFolder;

  const [items, setItems] = useState([]);
  const itemsRef = useRef(items);
  const xhrRefs = useRef(new Map());
  const [panelOpen, setPanelOpen] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [dropFolderId, setDropFolderId] = useState("");
  const draggingRef = useRef(false);
  const dragDepth = useRef(0);
  const dropFolderRef = useRef("");

  const setItemsSafe = useCallback((updater) => {
    setItems((prev) => {
      const next = typeof updater === "function" ? updater(prev) : updater;
      itemsRef.current = next;
      return next;
    });
  }, []);

  const updateItem = useCallback(
    (id, patch) => {
      setItemsSafe((prev) =>
        prev.map((item) => {
          if (item.id !== id) return item;
          const changes = typeof patch === "function" ? patch(item) : patch;
          return { ...item, ...changes };
        })
      );
    },
    [setItemsSafe]
  );

  const uploadItem = useCallback(
    (item, conflict) => {
      const existing = xhrRefs.current.get(item.id);
      if (existing) {
        try {
          existing.abort();
        } catch (error) {
          // Ignore abort errors from a finished request.
        }
      }
      updateItem(item.id, {
        status: "uploading",
        progress: 0,
        error: null,
        code: null,
        conflict: conflict || null,
        existingName: null,
        docId: null,
      });
      const xhr = new XMLHttpRequest();
      xhrRefs.current.set(item.id, xhr);
      const form = new FormData();
      form.append("parent", item.parent || "root");
      if (conflict) form.append("conflict", conflict);
      form.append("file", item.file, item.file.name);
      xhr.open("POST", `${constants.ROOT_URL}/documents/upload`);
      xhr.withCredentials = true;
      xhr.upload.onprogress = (event) => {
        if (!event.lengthComputable) return;
        const progress = Math.min(100, Math.round((event.loaded / event.total) * 100));
        updateItem(item.id, { progress });
      };
      xhr.onload = () => {
        if (xhrRefs.current.get(item.id) === xhr) xhrRefs.current.delete(item.id);
        let body = null;
        try {
          body = xhr.responseText ? JSON.parse(xhr.responseText) : null;
        } catch (error) {
          body = null;
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          updateItem(item.id, { status: "done", progress: 100, error: null, code: null });
          window.dispatchEvent(new CustomEvent("rm-library-changed"));
          return;
        }
        if (xhr.status === 409) {
          updateItem(item.id, {
            status: "conflict",
            progress: 0,
            code: "exists",
            docId: body?.docId || null,
            existingName: body?.name || "",
            error: body?.error || "A file with this name already exists",
          });
          return;
        }
        updateItem(item.id, {
          status: "error",
          progress: 0,
          code: body?.code || "error",
          error: body?.error || `Import failed (${xhr.status})`,
        });
      };
      xhr.onerror = () => {
        if (xhrRefs.current.get(item.id) === xhr) xhrRefs.current.delete(item.id);
        updateItem(item.id, {
          status: "error",
          progress: 0,
          code: "network",
          error: "Could not reach the server. Check your connection and try again.",
        });
      };
      xhr.onabort = () => {
        if (xhrRefs.current.get(item.id) === xhr) xhrRefs.current.delete(item.id);
        updateItem(item.id, { status: "cancelled", progress: 0, error: null, code: null });
      };
      xhr.send(form);
    },
    [updateItem]
  );

  const enqueue = useCallback(
    (files, parent = "") => {
      const list = Array.from(files || []);
      if (!list.length) return;
      const newItems = list.map((file) => ({
        id: nextImportId++,
        file,
        name: file.name,
        parent: parent || "",
        status: "queued",
        progress: 0,
        error: null,
        code: null,
        conflict: null,
        existingName: "",
        docId: null,
      }));
      setItemsSafe((prev) => [...prev, ...newItems]);
      setPanelOpen(true);
      newItems.forEach((item) => uploadItem(item, null));
    },
    [setItemsSafe, uploadItem]
  );

  const cancelItem = useCallback(
    (id) => {
      const xhr = xhrRefs.current.get(id);
      if (xhr) {
        try {
          xhr.abort();
        } catch (error) {
          // Ignore already finished requests.
        }
        xhrRefs.current.delete(id);
      }
      updateItem(id, (item) =>
        item.status === "uploading" || item.status === "queued"
          ? { status: "cancelled", progress: 0 }
          : {}
      );
    },
    [updateItem]
  );

  const retryItem = useCallback(
    (id) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item) return;
      uploadItem(item, item.conflict || null);
    },
    [uploadItem]
  );

  const resolveConflict = useCallback(
    (id, mode) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item) return;
      uploadItem(item, mode);
    },
    [uploadItem]
  );

  const closePanel = useCallback(() => {
    const active = itemsRef.current.some((item) => item.status === "uploading");
    if (active) return;
    setItemsSafe([]);
    setPanelOpen(false);
  }, [setItemsSafe]);

  useEffect(() => {
    if (!items.length) return undefined;
    const allDone = items.every((item) => item.status === "done");
    if (!allDone) return undefined;
    const timer = window.setTimeout(() => {
      setItemsSafe([]);
      setPanelOpen(false);
    }, 4500);
    return () => window.clearTimeout(timer);
  }, [items, setItemsSafe]);

  useEffect(() => {
    const clearDrag = () => {
      dragDepth.current = 0;
      draggingRef.current = false;
      dropFolderRef.current = "";
      setDragging(false);
      setDropFolderId("");
    };
    const onEnter = (event) => {
      if (!hasFiles(event)) return;
      event.preventDefault();
      dragDepth.current += 1;
      if (!draggingRef.current) {
        draggingRef.current = true;
        setDragging(true);
      }
      const folder = folderUnderPointer(event);
      if (folder !== dropFolderRef.current) {
        dropFolderRef.current = folder;
        setDropFolderId(folder);
      }
    };
    const onOver = (event) => {
      if (!hasFiles(event)) return;
      event.preventDefault();
      if (event.dataTransfer) event.dataTransfer.dropEffect = "copy";
      if (!draggingRef.current) {
        draggingRef.current = true;
        setDragging(true);
      }
      const folder = folderUnderPointer(event);
      if (folder !== dropFolderRef.current) {
        dropFolderRef.current = folder;
        setDropFolderId(folder);
      }
    };
    const onLeave = (event) => {
      if (!hasFiles(event)) return;
      dragDepth.current = Math.max(0, dragDepth.current - 1);
      if (dragDepth.current === 0 || event.relatedTarget === null) {
        clearDrag();
      }
    };
    const onDrop = (event) => {
      if (!hasFiles(event)) return;
      event.preventDefault();
      const files = event.dataTransfer ? Array.from(event.dataTransfer.files || []) : [];
      const folder = folderUnderPointer(event) || activeFolderRef.current;
      clearDrag();
      if (files.length) enqueue(files, folder);
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape" && draggingRef.current) {
        event.preventDefault();
        clearDrag();
      }
    };
    const onDragEnd = () => {
      if (draggingRef.current) clearDrag();
    };
    window.addEventListener("dragenter", onEnter);
    window.addEventListener("dragover", onOver);
    window.addEventListener("dragleave", onLeave);
    window.addEventListener("drop", onDrop);
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("dragend", onDragEnd);
    return () => {
      window.removeEventListener("dragenter", onEnter);
      window.removeEventListener("dragover", onOver);
      window.removeEventListener("dragleave", onLeave);
      window.removeEventListener("drop", onDrop);
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("dragend", onDragEnd);
    };
  }, [enqueue]);

  useEffect(
    () => () => {
      xhrRefs.current.forEach((xhr) => {
        try {
          xhr.abort();
        } catch (error) {
          // Ignore cleanup abort errors.
        }
      });
      xhrRefs.current.clear();
    },
    []
  );

  const value = useMemo(
    () => ({
      items,
      panelOpen,
      dragging,
      dropFolderId,
      activeFolder,
      enqueue,
      cancelItem,
      retryItem,
      resolveConflict,
      closePanel,
    }),
    [
      items,
      panelOpen,
      dragging,
      dropFolderId,
      activeFolder,
      enqueue,
      cancelItem,
      retryItem,
      resolveConflict,
      closePanel,
    ]
  );

  return <ImportContext.Provider value={value}>{children}</ImportContext.Provider>;
}

function CloudUploadIcon({ className }) {
  return (
    <svg
      className={className}
      viewBox="0 0 72 72"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d="M22 54h-3.5C10 54 4 48.3 4 40.8 4 33.8 9.2 28.2 16 27.3 18.5 18 26.7 11 36.7 11c11.6 0 21 9.2 21.1 20.8C64 33.4 68 38.5 68 44.2 68 50 63.6 54 57 54h-5" />
      <path d="M36 33v24M28 41l8-8 8 8" />
    </svg>
  );
}

export function DropOverlay() {
  const ctx = useImport();
  const dragging = Boolean(ctx?.dragging);
  const anchorRef = useRef(null);
  const [box, setBox] = useState(null);

  useLayoutEffect(() => {
    if (!dragging) {
      setBox(null);
      return undefined;
    }
    const measure = () => {
      const el = anchorRef.current;
      const parent = el && el.parentElement;
      if (!parent) return;
      const rect = parent.getBoundingClientRect();
      const top = Math.max(rect.top, 76);
      setBox({ left: rect.left, top, width: rect.width });
    };
    measure();
    window.addEventListener("resize", measure);
    window.addEventListener("scroll", measure, true);
    return () => {
      window.removeEventListener("resize", measure);
      window.removeEventListener("scroll", measure, true);
    };
  }, [dragging]);

  if (!dragging) return null;
  const style = box
    ? { left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px` }
    : undefined;
  return (
    <div
      ref={anchorRef}
      className={styles.overlay}
      style={style}
      data-testid="drop-overlay"
      role="region"
      aria-label="Drop files to upload"
    >
      <CloudUploadIcon className={styles.overlayIcon} />
      <p className={styles.overlayTitle}>Drop file to upload to reMarkable</p>
      <p className={styles.overlaySubtitle}>
        PDF, ePUB, JPG, PNG and rmdoc files are supported
      </p>
      <p className={styles.overlayCancel}>
        Press esc or drag files out of window to cancel
      </p>
    </div>
  );
}

export function ImportPanel() {
  const ctx = useImport();
  if (!ctx || !ctx.panelOpen || !ctx.items.length) return null;
  const { items, cancelItem, retryItem, resolveConflict, closePanel } = ctx;
  const uploading = items.some((item) => item.status === "uploading");
  const doneCount = items.filter((item) => item.status === "done").length;
  return (
    <section className={styles.panel} role="region" aria-label="Import">
      <header className={styles.panelHead}>
        <div>
          <div className={styles.panelTitle}>Import</div>
          <div className={styles.panelSub}>
            {uploading
              ? `${doneCount} of ${items.length} done`
              : `${items.length} ${items.length === 1 ? "file" : "files"}`}
          </div>
        </div>
        <button
          type="button"
          className={styles.panelClose}
          onClick={closePanel}
          disabled={uploading}
          aria-label="Close import panel"
          title={uploading ? "Wait for the import to finish" : "Close"}
        >
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </header>
      <ul className={styles.list} aria-live="polite">
        {items.map((item) => {
          const isUploading = item.status === "uploading";
          const message = errorMessage(item);
          return (
            <li
              key={item.id}
              className={styles.item}
              data-import-item=""
              data-name={item.name}
              data-status={item.status}
            >
              <div className={styles.itemHead}>
                <span className={styles.itemName} title={item.name}>
                  {item.name}
                </span>
                <span
                  className={`${styles.itemStatus} ${styles[`status_${item.status}`] || ""}`}
                >
                  {item.status === "done" && (
                    <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M5 12.5l4.2 4.2L19 7" />
                    </svg>
                  )}
                  {statusLabel(item)}
                </span>
              </div>
              {isUploading && (
                <div
                  className={styles.progress}
                  role="progressbar"
                  aria-label={`Uploading ${item.name}`}
                  aria-valuemin="0"
                  aria-valuemax="100"
                  aria-valuenow={item.progress}
                >
                  <div
                    className={styles.progressFill}
                    style={{ width: `${Math.max(4, item.progress)}%` }}
                  />
                </div>
              )}
              {message && (
                <p className={styles.itemMessage} role="alert">
                  {message}
                </p>
              )}
              {(isUploading ||
                item.status === "cancelled" ||
                item.status === "error" ||
                item.status === "conflict") && (
                <div className={styles.itemActions}>
                  {isUploading && (
                    <button
                      type="button"
                      className={styles.rowButton}
                      onClick={() => cancelItem(item.id)}
                    >
                      Cancel
                    </button>
                  )}
                  {item.status === "conflict" && (
                    <>
                      <button
                        type="button"
                        className={styles.rowButton}
                        onClick={() => resolveConflict(item.id, "keep")}
                      >
                        Keep both
                      </button>
                      <button
                        type="button"
                        className={styles.rowButtonPrimary}
                        onClick={() => resolveConflict(item.id, "replace")}
                      >
                        Replace
                      </button>
                    </>
                  )}
                  {(item.status === "error" || item.status === "cancelled") && (
                    <button
                      type="button"
                      className={styles.rowButton}
                      onClick={() => retryItem(item.id)}
                    >
                      Retry
                    </button>
                  )}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
