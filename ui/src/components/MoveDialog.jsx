import { useEffect, useMemo, useRef, useState } from "react";
import { toast } from "react-toastify";

import apiService from "../services/api.service";
import { useLibrary } from "../library/store";
import Dialog from "./Dialog";
import {
  ChevronDownIcon,
  ChevronRightIcon,
  FolderFilledIcon,
  FolderPlusIcon,
  MyFilesIcon,
} from "./icons";
import styles from "./Organize.module.scss";

function FolderNode({
  folder,
  depth,
  childrenByParent,
  invalidIds,
  destination,
  onChoose,
  collapsed,
  toggleCollapse,
}) {
  const children = childrenByParent.get(folder.id) || [];
  const hasChildren = children.length > 0;
  const collapsedNow = collapsed.has(folder.id);
  const invalid = invalidIds.has(folder.id);
  const selected = destination === folder.id;
  return (
    <div role="treeitem" aria-expanded={hasChildren ? !collapsedNow : undefined} aria-selected={selected}>
      <div
        className={`${styles.treeRow}${selected ? ` ${styles.treeRowSelected}` : ""}${
          invalid ? ` ${styles.treeRowDisabled}` : ""
        }`}
        style={{ paddingLeft: 6 + depth * 20 }}
      >
        {hasChildren ? (
          <button
            type="button"
            className={styles.treeToggle}
            aria-label={`${collapsedNow ? "Expand" : "Collapse"} ${folder.name}`}
            onClick={() => toggleCollapse(folder.id)}
          >
            {collapsedNow ? (
              <ChevronRightIcon width={16} height={16} />
            ) : (
              <ChevronDownIcon width={16} height={16} />
            )}
          </button>
        ) : (
          <span className={styles.treeToggleSpacer} aria-hidden="true" />
        )}
        <button
          type="button"
          className={styles.treeButton}
          disabled={invalid}
          aria-current={selected ? "true" : undefined}
          title={invalid ? "A folder cannot be moved into itself" : undefined}
          onClick={() => onChoose(folder.id)}
        >
          <FolderFilledIcon width={20} height={20} />
          <span className={styles.treeName}>{folder.name}</span>
        </button>
      </div>
      {hasChildren && !collapsedNow && (
        <div role="group">
          {children.map((child) => (
            <FolderNode
              key={child.id}
              folder={child}
              depth={depth + 1}
              childrenByParent={childrenByParent}
              invalidIds={invalidIds}
              destination={destination}
              onChoose={onChoose}
              collapsed={collapsed}
              toggleCollapse={toggleCollapse}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export default function MoveDialog({ open, ids, onClose, onSubmit }) {
  const { entries, byId, reload } = useLibrary();
  const [destination, setDestination] = useState(null);
  const [collapsed, setCollapsed] = useState(() => new Set());
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState("");
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState("");
  const [busy, setBusy] = useState(false);
  const inputRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    setDestination(null);
    setCollapsed(new Set());
    setNewFolderOpen(false);
    setNewFolderName("");
    setCreateError("");
    setBusy(false);
    setCreating(false);
  }, [open, ids]);

  useEffect(() => {
    if (!newFolderOpen) return;
    const timer = window.setTimeout(() => inputRef.current?.focus(), 0);
    return () => window.clearTimeout(timer);
  }, [newFolderOpen]);

  const folders = useMemo(
    () => entries.filter((entry) => entry.type === "folder" && !entry.trashed),
    [entries]
  );

  const folderById = useMemo(() => {
    const map = new Map();
    for (const folder of folders) map.set(folder.id, folder);
    return map;
  }, [folders]);

  const childrenByParent = useMemo(() => {
    const map = new Map();
    for (const folder of folders) {
      const parent =
        folder.parent && folder.parent !== "trash" && folderById.has(folder.parent)
          ? folder.parent
          : "";
      if (!map.has(parent)) map.set(parent, []);
      map.get(parent).push(folder);
    }
    for (const list of map.values()) {
      list.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
    }
    return map;
  }, [folders, folderById]);

  const invalidIds = useMemo(() => {
    const result = new Set();
    const collect = (folderId) => {
      result.add(folderId);
      for (const child of childrenByParent.get(folderId) || []) collect(child.id);
    };
    for (const id of ids || []) {
      const entry = byId.get(id);
      if (entry && entry.type === "folder") collect(entry.id);
    }
    return result;
  }, [ids, byId, childrenByParent]);

  const toggleCollapse = (id) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const createFolder = async (event) => {
    event.preventDefault();
    const name = newFolderName.trim();
    if (!name || creating) return;
    setCreating(true);
    setCreateError("");
    try {
      const created = await apiService.createFolder({
        name,
        parentId: destination || "",
      });
      await reload();
      const createdId = created?.ID || created?.id;
      if (createdId) setDestination(createdId);
      setNewFolderName("");
      setNewFolderOpen(false);
    } catch (error) {
      const message = error?.message || "Could not create folder";
      setCreateError(message);
      toast.error(message);
    } finally {
      setCreating(false);
    }
  };

  const submit = async () => {
    if (!destination && destination !== "") return;
    if (!ids?.length || busy) return;
    setBusy(true);
    try {
      const ok = await onSubmit(ids, destination);
      if (ok) onClose();
    } finally {
      setBusy(false);
    }
  };

  const rootFolders = childrenByParent.get("") || [];
  const destinationName =
    destination === "" ? "My files" : folderById.get(destination)?.name || "the selected folder";

  return (
    <Dialog
      open={open}
      title="Move"
      onClose={busy ? () => {} : onClose}
      width={500}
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
            disabled={busy || destination === null}
          >
            {busy ? "Moving…" : "Move"}
          </button>
        </>
      }
    >
      <div className={styles.moveToolbar}>
        <span className={styles.moveHint}>Choose a folder</span>
        <button
          type="button"
          className={styles.linkButton}
          onClick={() => {
            setNewFolderOpen((value) => !value);
            setCreateError("");
          }}
        >
          <FolderPlusIcon width={20} height={20} />
          New folder
        </button>
      </div>
      {newFolderOpen && (
        <form className={styles.newFolderForm} onSubmit={createFolder}>
          <label className="sr-only" htmlFor="move-new-folder-name">
            New folder name
          </label>
          <input
            id="move-new-folder-name"
            ref={inputRef}
            className={styles.textInput}
            type="text"
            value={newFolderName}
            onChange={(event) => setNewFolderName(event.target.value)}
            placeholder="Folder name"
            autoComplete="off"
          />
          <button
            type="submit"
            className={styles.smallPrimary}
            disabled={!newFolderName.trim() || creating}
          >
            {creating ? "Creating…" : "Create"}
          </button>
        </form>
      )}
      {createError && (
        <div className={styles.dialogError} role="alert">
          {createError}
        </div>
      )}
      <div className={styles.tree} role="tree" aria-label="Folders">
        <div role="treeitem" aria-selected={destination === ""}>
          <div
            className={`${styles.treeRow}${destination === "" ? ` ${styles.treeRowSelected}` : ""}`}
            style={{ paddingLeft: 6 }}
          >
            <span className={styles.treeToggleSpacer} aria-hidden="true" />
            <button
              type="button"
              className={styles.treeButton}
              onClick={() => setDestination("")}
            >
              <MyFilesIcon width={20} height={20} />
              <span className={styles.treeName}>My files</span>
            </button>
          </div>
        </div>
        {rootFolders.map((folder) => (
          <FolderNode
            key={folder.id}
            folder={folder}
            depth={1}
            childrenByParent={childrenByParent}
            invalidIds={invalidIds}
            destination={destination}
            onChoose={setDestination}
            collapsed={collapsed}
            toggleCollapse={toggleCollapse}
          />
        ))}
      </div>
      {newFolderOpen && (
        <p className={styles.moveFootnote}>
          New folder will be created in {destinationName}.
        </p>
      )}
    </Dialog>
  );
}
