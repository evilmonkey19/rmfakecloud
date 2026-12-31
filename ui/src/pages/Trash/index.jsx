import { useMemo } from "react";
import { toast } from "react-toastify";

import {
  compareEntries,
  DocumentCard,
  FolderTile,
  ListRow,
  SortMenu,
} from "../Library";
import { useLibrary } from "../../library/store";
import apiService from "../../services/api.service";
import styles from "../Library/Library.module.scss";

export default function TrashPage() {
  const { entries, loading, error, sort, view } = useLibrary();
  const trashEntries = useMemo(
    () => entries.filter((entry) => entry.parent === "trash"),
    [entries]
  );
  const effectiveSort = useMemo(
    () => (sort.field === "opened" ? { ...sort, field: "modified" } : sort),
    [sort]
  );
  const sorted = useMemo(
    () => [...trashEntries].sort((a, b) => compareEntries(a, b, effectiveSort)),
    [trashEntries, effectiveSort]
  );
  const folders = useMemo(
    () => sorted.filter((entry) => entry.type === "folder"),
    [sorted]
  );
  const documents = useMemo(
    () => sorted.filter((entry) => entry.type !== "folder"),
    [sorted]
  );
  const hasItems = folders.length > 0 || documents.length > 0;

  const handleRestore = async (entry) => {
    try {
      await apiService.restoreDocument(entry.id);
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success(`Restored ${entry.name}`);
    } catch (err) {
      toast.error(`Could not restore: ${err?.message || err}`);
    }
  };

  const handleDelete = async (entry) => {
    try {
      await apiService.deleteDocument(entry.id);
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success(`Deleted ${entry.name}`);
    } catch (err) {
      toast.error(`Could not delete: ${err?.message || err}`);
    }
  };

  const actions = { onRestore: handleRestore, onDelete: handleDelete };

  return (
    <section className={styles.page} data-view={view} aria-label="Trash">
      <header className={styles.header}>
        <div className={styles.titleBlock}>
          <div className={styles.titleRow}>
            <h1 className={styles.title}>Trash</h1>
          </div>
        </div>
        <SortMenu variant="trash" />
      </header>

      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}

      {!hasItems && !error && (
        <div className={styles.empty} role="status">
          {loading ? (
            <p className={styles.emptyHint}>Loading…</p>
          ) : (
            <>
              <p className={styles.emptyTitle}>Trash is empty</p>
              <p className={styles.emptyHint}>
                Items you move to Trash will appear here.
              </p>
            </>
          )}
        </div>
      )}

      {hasItems && view === "grid" && (
        <div className={styles.gridArea}>
          {folders.length > 0 && (
            <div className={styles.folderGrid} data-testid="folder-grid">
              {folders.map((entry) => (
                <FolderTile
                  key={entry.id}
                  entry={entry}
                  trashMode
                  actions={actions}
                />
              ))}
            </div>
          )}
          {documents.length > 0 && (
            <div className={styles.docGrid} data-testid="doc-grid">
              {documents.map((entry) => (
                <DocumentCard
                  key={entry.id}
                  entry={entry}
                  trashMode
                  actions={actions}
                />
              ))}
            </div>
          )}
        </div>
      )}

      {hasItems && view === "list" && (
        <div className={styles.list} data-testid="file-list">
          {folders.map((entry) => (
            <ListRow
              key={entry.id}
              entry={entry}
              kind="folder"
              trashMode
              actions={actions}
            />
          ))}
          {documents.map((entry) => (
            <ListRow
              key={entry.id}
              entry={entry}
              kind="doc"
              trashMode
              actions={actions}
            />
          ))}
        </div>
      )}
    </section>
  );
}
