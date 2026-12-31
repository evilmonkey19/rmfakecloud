import { useCallback, useEffect, useState } from "react";
import Dialog from "../../components/Dialog";
import apiService from "../../services/api.service";
import styles from "../Settings.module.scss";

function formatSize(bytes) {
  if (bytes == null || Number.isNaN(Number(bytes))) return "";
  const value = Number(bytes);
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
  if (value < 1024 * 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`;
  return `${(value / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

function formatDate(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleDateString();
}

function FolderIcon() {
  return (
    <svg className={styles.entryIcon} width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M3 7a1.5 1.5 0 0 1 1.5-1.5h5l2 2h8A1.5 1.5 0 0 1 21 9v8.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z" />
    </svg>
  );
}

function FileIcon() {
  return (
    <svg className={styles.entryIcon} width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M6 3h8l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z" />
      <path d="M14 3v4h4" />
    </svg>
  );
}

export default function ExploreModal({ integration, onClose }) {
  const [trail, setTrail] = useState([{ id: "root", name: "Root" }]);
  const [folder, setFolder] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(
    async (folderId) => {
      setLoading(true);
      setError("");
      try {
        const data = await apiService.exploreIntegration(
          integration.ID,
          folderId === "root" ? "" : folderId
        );
        setFolder(data);
      } catch (e) {
        setFolder(null);
        setError(e.message || String(e));
      } finally {
        setLoading(false);
      }
    },
    [integration.ID]
  );

  useEffect(() => {
    load("root");
  }, [load]);

  const current = trail[trail.length - 1];

  function openFolder(sub) {
    const id = sub.ID || sub.id;
    const name = sub.Name || sub.name || "Folder";
    const next = [...trail, { id, name }];
    setTrail(next);
    load(id);
  }

  function goToCrumb(index) {
    const next = trail.slice(0, index + 1);
    setTrail(next);
    load(next[next.length - 1].id);
  }

  const folders = folder?.SubFolders || folder?.subFolders || [];
  const files = folder?.Files || folder?.files || [];

  return (
    <Dialog
      open
      title={`Browse ${integration.Name}`}
      onClose={onClose}
      width={720}
      footer={
        <button type="button" className={styles.secondaryButton} onClick={onClose}>
          Close
        </button>
      }
    >
      <nav className={styles.breadcrumbs} aria-label="Folder path">
        {trail.map((item, index) => (
          <span key={`${item.id}-${index}`} style={{ display: "inline-flex", alignItems: "center" }}>
            {index > 0 ? <span className={styles.crumbSeparator}>/</span> : null}
            {index === trail.length - 1 ? (
              <span className={styles.crumbCurrent} aria-current="location">
                {item.name}
              </span>
            ) : (
              <button
                type="button"
                className={styles.crumbButton}
                onClick={() => goToCrumb(index)}
              >
                {item.name}
              </button>
            )}
          </span>
        ))}
      </nav>

      {loading ? (
        <div className={styles.loadingBox} role="status">
          Loading files…
        </div>
      ) : error ? (
        <div className={styles.errorAlert} role="alert">
          <div>Could not load files: {error}</div>
          <button
            type="button"
            className={`${styles.secondaryButton} ${styles.smallButton}`}
            style={{ marginTop: 10 }}
            onClick={() => load(current.id)}
          >
            Retry
          </button>
        </div>
      ) : folders.length === 0 && files.length === 0 ? (
        <div className={styles.empty}>This folder is empty.</div>
      ) : (
        <div className={styles.browseList}>
          {folders.map((sub) => (
            <div className={styles.browseItem} key={sub.ID || sub.id || sub.Name}>
              <div className={styles.browseMain}>
                <FolderIcon />
                <button
                  type="button"
                  className={styles.folderButton}
                  onClick={() => openFolder(sub)}
                >
                  {sub.Name || sub.name}
                </button>
              </div>
              <span className={styles.browseMeta}>Folder</span>
            </div>
          ))}
          {files.map((file) => {
            const fileId = file.ID || file.id || file.FileID;
            const ext = file.FileExtension || file.fileExtension || "";
            const name = file.Name || file.name || "Untitled";
            const fullName = ext && !name.toLowerCase().endsWith(`.${ext.toLowerCase()}`) ? `${name}.${ext}` : name;
            const size = formatSize(file.Size ?? file.size);
            const date = formatDate(file.DateChanged || file.dateChanged);
            const href = apiService.integrationDownloadUrl(integration.ID, fileId);
            return (
              <div className={styles.browseItem} key={fileId || fullName}>
                <div className={styles.browseMain}>
                  <FileIcon />
                  <span className={styles.browseName} title={fullName}>
                    {fullName}
                  </span>
                </div>
                <span className={styles.browseMeta}>
                  {[size, date].filter(Boolean).join(" · ")}
                </span>
                <a
                  className={`${styles.secondaryButton} ${styles.smallButton}`}
                  href={href}
                  download={fullName}
                  aria-label={`Download ${fullName}`}
                >
                  Download
                </a>
              </div>
            );
          })}
        </div>
      )}
    </Dialog>
  );
}
