import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useHistory, useLocation } from "react-router-dom";
import { toast } from "react-toastify";

import apiService from "../services/api.service";
import UndoToast from "../components/UndoToast";
import MoveDialog from "../components/MoveDialog";
import RenameDialog from "../components/RenameDialog";
import TagDialog from "../components/TagDialog";
import ExportDialog from "../components/ExportDialog";
import { useLibrary } from "./store";

const OrganizeContext = createContext(null);

export function OrganizeProvider({ children }) {
  const library = useLibrary();
  const { byId, deselect, reload } = library;
  const history = useHistory();
  const location = useLocation();

  const [moveIds, setMoveIds] = useState(null);
  const [renameId, setRenameId] = useState(null);
  const [tagIds, setTagIds] = useState(null);
  const [exportEntry, setExportEntry] = useState(null);

  const [draggingIds, setDraggingIds] = useState([]);
  const [dropOverId, setDropOverId] = useState(null);
  const hoverRef = useRef(null);
  const lastOverRef = useRef(new Map());

  const cancelHover = useCallback(() => {
    if (hoverRef.current) {
      window.clearTimeout(hoverRef.current.timer);
      hoverRef.current = null;
    }
  }, []);

  useEffect(() => () => cancelHover(), [cancelHover]);

  useEffect(() => {
    const reset = () => {
      cancelHover();
      setDraggingIds([]);
      setDropOverId(null);
    };
    window.addEventListener("dragend", reset);
    window.addEventListener("drop", reset);
    return () => {
      window.removeEventListener("dragend", reset);
      window.removeEventListener("drop", reset);
    };
  }, [cancelHover]);

  const endDrag = useCallback(() => {
    cancelHover();
    setDraggingIds([]);
    setDropOverId(null);
  }, [cancelHover]);

  const restoreMove = useCallback(
    async (ids, parents) => {
      const groups = new Map();
      for (const id of ids) {
        const parent = parents.get(id) || "";
        if (!groups.has(parent)) groups.set(parent, []);
        groups.get(parent).push(id);
      }
      try {
        for (const [parent, groupIds] of groups) {
          await apiService.moveDocuments(groupIds, parent);
        }
        await reload();
        toast.success("Move undone");
      } catch (error) {
        toast.error(`Could not undo move: ${error.message || error}`);
      }
    },
    [reload]
  );

  const moveItems = useCallback(
    async (ids, parentId, options = {}) => {
      const items = (ids || []).map((id) => byId.get(id)).filter(Boolean);
      if (!items.length) return false;
      const actual = items.filter((entry) => (entry.parent || "") !== parentId);
      if (!actual.length) {
        if (options.clear !== false) deselect(items.map((entry) => entry.id));
        return true;
      }
      const parents = new Map(actual.map((entry) => [entry.id, entry.parent || ""]));
      const targetName =
        parentId === "trash"
          ? "Trash"
          : parentId
            ? byId.get(parentId)?.name || "folder"
            : "My files";
      try {
        await apiService.moveDocuments(
          actual.map((entry) => entry.id),
          parentId
        );
        await reload();
        if (options.clear !== false) deselect(actual.map((entry) => entry.id));
        if (options.showUndo !== false) {
          const message =
            actual.length === 1
              ? `Moved \u201c${actual[0].name}\u201d to ${targetName}`
              : `Moved ${actual.length} items to ${targetName}`;
          let toastId;
          toastId = toast(
            <UndoToast
              message={message}
              onUndo={() => {
                toast.dismiss(toastId);
                restoreMove(actual.map((entry) => entry.id), parents);
              }}
            />,
            { autoClose: 8000, closeOnClick: false, draggable: false, toastId: "organize-undo" }
          );
        }
        return true;
      } catch (error) {
        toast.error(`Could not move: ${error.message || error}`);
        return false;
      }
    },
    [byId, deselect, reload, restoreMove]
  );

  const trashItems = useCallback(
    (ids) => moveItems(ids, "trash"),
    [moveItems]
  );

  const toggleFavorite = useCallback(
    async (ids) => {
      const items = (ids || []).map((id) => byId.get(id)).filter(Boolean);
      if (!items.length) return false;
      const pinned = !items.every((entry) => entry.pinned);
      try {
        await apiService.favoriteDocuments(
          items.map((entry) => entry.id),
          pinned
        );
        await reload();
        if (items.length === 1) {
          toast.success(pinned ? "Added to Favorites" : "Removed from Favorites");
        } else {
          toast.success(
            pinned
              ? `${items.length} items added to Favorites`
              : `${items.length} items removed from Favorites`
          );
        }
        return true;
      } catch (error) {
        toast.error(`Could not update favorites: ${error.message || error}`);
        return false;
      }
    },
    [byId, reload]
  );

  const renameItem = useCallback(
    async (id, name) => {
      const entry = byId.get(id);
      if (!entry) return false;
      try {
        await apiService.updateDocument({
          documentId: id,
          name,
          parentId: entry.parent || "",
        });
        await reload();
        deselect([id]);
        toast.success("Renamed");
        return true;
      } catch (error) {
        throw new Error(error.message || "Could not rename");
      }
    },
    [byId, deselect, reload]
  );

  const duplicateItems = useCallback(
    async (ids) => {
      if (!ids?.length) return false;
      try {
        await apiService.duplicateDocuments(ids);
        await reload();
        deselect(ids);
        toast.success(
          ids.length === 1 ? "Duplicated" : `Duplicated ${ids.length} items`
        );
        return true;
      } catch (error) {
        toast.error(`Could not duplicate: ${error.message || error}`);
        return false;
      }
    },
    [deselect, reload]
  );

  const tagItems = useCallback(
    async (ids, add, remove) => {
      if (!ids?.length) return false;
      try {
        await apiService.tagDocuments(ids, add, remove);
        await reload();
        toast.success("Tags updated");
        return true;
      } catch (error) {
        throw new Error(error.message || "Could not update tags");
      }
    },
    [reload]
  );

  const openRename = useCallback((id) => setRenameId(id), []);
  const openMove = useCallback((ids) => setMoveIds(ids), []);
  const openTag = useCallback((ids) => setTagIds(ids), []);
  const openExport = useCallback((entry) => setExportEntry(entry), []);

  const beginDrag = useCallback(
    (ids) => {
      cancelHover();
      setDraggingIds(ids);
      setDropOverId(null);
    },
    [cancelHover]
  );

  const hoverFolder = useCallback(
    (folderId) => {
      if (!draggingIds.length) return;
      if (draggingIds.includes(folderId)) return;
      if (location.pathname === `/folder/${encodeURIComponent(folderId)}`) return;
      if (hoverRef.current?.id === folderId) return;
      cancelHover();
      const timer = window.setTimeout(() => {
        hoverRef.current = null;
        history.push(`/folder/${encodeURIComponent(folderId)}`);
      }, 650);
      hoverRef.current = { id: folderId, timer };
    },
    [draggingIds, history, location.pathname, cancelHover]
  );

  const dropProps = useCallback(
    (folderId, { openOnHover = false } = {}) => {
      const onOver = (event) => {
        if (!draggingIds.length) return;
        event.preventDefault();
        if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
        lastOverRef.current.set(folderId, Date.now());
        setDropOverId((prev) => (prev === folderId ? prev : folderId));
        if (openOnHover) hoverFolder(folderId);
      };
      return {
      onDragEnter: onOver,
      onDragOver: onOver,
      onDragLeave: (event) => {
        if (event.currentTarget.contains(event.relatedTarget)) return;
        window.setTimeout(() => {
          const last = lastOverRef.current.get(folderId) || 0;
          if (Date.now() - last <= 140) return;
          setDropOverId((prev) => (prev === folderId ? null : prev));
          if (openOnHover && hoverRef.current?.id === folderId) cancelHover();
        }, 150);
      },
      onDrop: (event) => {
        if (!draggingIds.length) return;
        event.preventDefault();
        event.stopPropagation();
        const ids = draggingIds;
        endDrag();
        moveItems(ids, folderId);
      },
      };
    },
    [draggingIds, dropOverId, endDrag, hoverFolder, moveItems, cancelHover]
  );

  const value = useMemo(
    () => ({
      ...library,
      openRename,
      openMove,
      openTag,
      openExport,
      moveItems,
      trashItems,
      toggleFavorite,
      renameItem,
      duplicateItems,
      tagItems,
      beginDrag,
      endDrag,
      hoverFolder,
      cancelHover,
      dropProps,
      draggingIds,
      dropOverId,
      isDragging: draggingIds.length > 0,
    }),
    [
      library,
      openRename,
      openMove,
      openTag,
      openExport,
      moveItems,
      trashItems,
      toggleFavorite,
      renameItem,
      duplicateItems,
      tagItems,
      beginDrag,
      endDrag,
      hoverFolder,
      cancelHover,
      dropProps,
      draggingIds,
      dropOverId,
    ]
  );

  return (
    <OrganizeContext.Provider value={value}>
      {children}
      {moveIds ? (
        <MoveDialog
          key={moveIds.join(",")}
          open
          ids={moveIds}
          onClose={() => setMoveIds(null)}
          onSubmit={moveItems}
        />
      ) : null}
      {renameId && byId.get(renameId) ? (
        <RenameDialog
          key={renameId}
          open
          entry={byId.get(renameId)}
          onClose={() => setRenameId(null)}
          onSubmit={renameItem}
        />
      ) : null}
      {tagIds ? (
        <TagDialog
          key={tagIds.join(",")}
          open
          ids={tagIds}
          onClose={() => setTagIds(null)}
          onSubmit={tagItems}
        />
      ) : null}
      {exportEntry ? (
        <ExportDialog
          key={exportEntry.id}
          open
          entry={exportEntry}
          onClose={() => setExportEntry(null)}
        />
      ) : null}
    </OrganizeContext.Provider>
  );
}

export function useOrganize() {
  const context = useContext(OrganizeContext);
  if (!context) {
    throw new Error("useOrganize must be used within an OrganizeProvider");
  }
  return context;
}
