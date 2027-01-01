import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import apiService from "../services/api.service";

const SORT_KEY = "rm.library.sort";
const VIEW_KEY = "rm.library.view";

export const SORT_OPTIONS = [
  { id: "opened", label: "Last opened" },
  { id: "modified", label: "Last modified" },
  { id: "created", label: "Date created" },
  { id: "name", label: "Alphabetical" },
  { id: "size", label: "File size" },
  { id: "type", label: "File type" },
];

export const DEFAULT_SORT = { field: "opened", direction: "desc" };

function defaultDirection(field) {
  return field === "name" || field === "type" ? "asc" : "desc";
}

function readSort() {
  try {
    const raw = window.localStorage.getItem(SORT_KEY);
    if (!raw) return DEFAULT_SORT;
    const parsed = JSON.parse(raw);
    if (
      parsed &&
      SORT_OPTIONS.some((opt) => opt.id === parsed.field) &&
      (parsed.direction === "asc" || parsed.direction === "desc")
    ) {
      return { field: parsed.field, direction: parsed.direction };
    }
  } catch (error) {
    // Ignore unavailable or corrupt storage and use the default.
  }
  return DEFAULT_SORT;
}

function readView() {
  try {
    const value = window.localStorage.getItem(VIEW_KEY);
    if (value === "grid" || value === "list") return value;
  } catch (error) {
    // Ignore unavailable storage.
  }
  return "grid";
}

const LibraryContext = createContext(null);

export function LibraryProvider({ children }) {
  const [entries, setEntries] = useState([]);
  const [pages, setPages] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [sort, setSort] = useState(readSort);
  const [view, setView] = useState(readView);
  const [selection, setSelection] = useState(() => new Set());
  const [search, setSearch] = useState("");
  const [activeTags, setActiveTags] = useState([]);
  const [revision, setRevision] = useState(0);
  const requestRef = useRef(0);
  const aliveRef = useRef(true);

  const reload = useCallback(async () => {
    const requestId = requestRef.current + 1;
    requestRef.current = requestId;
    try {
      const data = await apiService.library();
      if (!aliveRef.current || requestId !== requestRef.current) return;
      const list = Array.isArray(data?.entries) ? data.entries : [];
      const activeIds = new Set(
        list
          .filter((entry) => !entry.trashed && entry.parent !== "trash")
          .map((entry) => entry.id)
      );
      setEntries(list);
      setSelection((prev) => {
        const next = new Set([...prev].filter((id) => activeIds.has(id)));
        return next.size === prev.size ? prev : next;
      });
      setPages(Array.isArray(data?.pages) ? data.pages : []);
      setError(null);
    } catch (err) {
      if (!aliveRef.current || requestId !== requestRef.current) return;
      setError(err?.message || "Could not load library");
    } finally {
      if (aliveRef.current && requestId === requestRef.current) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    aliveRef.current = true;
    reload();
    const onChanged = () => {
      setRevision((value) => value + 1);
    };
    window.addEventListener("rm-library-changed", onChanged);
    return () => {
      aliveRef.current = false;
      window.removeEventListener("rm-library-changed", onChanged);
    };
  }, [reload]);

  useEffect(() => {
    if (revision === 0) return;
    reload();
  }, [revision, reload]);

  useEffect(() => {
    window.addEventListener("rm-sync", reload);
    return () => window.removeEventListener("rm-sync", reload);
  }, [reload]);

  useEffect(() => {
    try {
      window.localStorage.setItem(SORT_KEY, JSON.stringify(sort));
    } catch (error) {
      // Ignore unavailable storage.
    }
  }, [sort]);

  useEffect(() => {
    try {
      window.localStorage.setItem(VIEW_KEY, view);
    } catch (error) {
      // Ignore unavailable storage.
    }
  }, [view]);

  const byId = useMemo(() => {
    const map = new Map();
    for (const entry of entries) map.set(entry.id, entry);
    return map;
  }, [entries]);

  const setSortField = useCallback((field) => {
    setSort({ field, direction: defaultDirection(field) });
  }, []);

  const setSortDirection = useCallback((direction) => {
    setSort((prev) => ({ ...prev, direction }));
  }, []);

  const setSorting = useCallback((next) => {
    if (!next || !next.field) return;
    setSort({
      field: next.field,
      direction:
        next.direction === "asc" || next.direction === "desc"
          ? next.direction
          : defaultDirection(next.field),
    });
  }, []);

  const select = useCallback((id, additive = false) => {
    setSelection((prev) => {
      const next = additive ? new Set(prev) : new Set();
      if (additive && next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const toggleSelection = useCallback((id) => {
    setSelection((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const clearSelection = useCallback(() => {
    setSelection(new Set());
  }, []);

  const deselect = useCallback((ids) => {
    if (!ids?.length) return;
    setSelection((prev) => {
      if (!prev.size) return prev;
      const next = new Set(prev);
      let changed = false;
      for (const id of ids) {
        if (next.delete(id)) changed = true;
      }
      return changed ? next : prev;
    });
  }, []);

  const selectAll = useCallback((ids) => {
    setSelection(new Set(ids));
  }, []);

  const selectedIds = useMemo(() => Array.from(selection), [selection]);

  const value = useMemo(
    () => ({
      entries,
      pages,
      byId,
      loading,
      error,
      reload,
      sort,
      setSortField,
      setSortDirection,
      setSorting,
      view,
      setView,
      selection,
      selectedIds,
      select,
      toggleSelection,
      clearSelection,
      deselect,
      selectAll,
      search,
      setSearch,
      activeTags,
      setActiveTags,
    }),
    [
      entries,
      pages,
      byId,
      loading,
      error,
      reload,
      sort,
      setSortField,
      setSortDirection,
      setSorting,
      view,
      selection,
      selectedIds,
      select,
      toggleSelection,
      clearSelection,
      deselect,
      selectAll,
      search,
      activeTags,
    ]
  );

  return (
    <LibraryContext.Provider value={value}>{children}</LibraryContext.Provider>
  );
}

export function useLibrary() {
  const context = useContext(LibraryContext);
  if (!context) {
    throw new Error("useLibrary must be used within a LibraryProvider");
  }
  return context;
}
