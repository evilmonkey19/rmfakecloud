import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useLocation } from "react-router-dom";

import { FolderFilledIcon } from "../../components/icons";
import Thumbnail from "../Library/Thumbnail";
import apiService from "../../services/api.service";
import styles from "./Search.module.scss";

function metaText(entry) {
  if (entry.type === "notebook") {
    const count = entry.pageCount || 0;
    return `${count} ${count === 1 ? "page" : "pages"}`;
  }
  if (entry.type === "pdf") {
    const total = entry.pageCount || 0;
    const current = Math.min(
      Math.max((entry.lastOpenedPage || 0) + 1, 1),
      Math.max(total, 1)
    );
    return `Page ${current} of ${total}`;
  }
  if (entry.type === "epub") {
    const total = entry.pageCount || 0;
    const read =
      total > 0
        ? Math.floor((((entry.lastOpenedPage || 0) + 1) / total) * 100)
        : 0;
    return `${Math.min(100, Math.max(0, read))}% Read`;
  }
  return "";
}

function NameResult({ entry }) {
  if (entry.type === "folder") {
    return (
      <Link
        to={`/folder/${encodeURIComponent(entry.id)}`}
        className={styles.folderTile}
        data-id={entry.id}
        data-type="folder"
        data-name={entry.name}
      >
        <FolderFilledIcon className={styles.folderIcon} width={22} height={22} />
        <span className={styles.folderName}>{entry.name}</span>
      </Link>
    );
  }
  return (
    <Link
      to={`/doc/${encodeURIComponent(entry.id)}`}
      className={styles.card}
      data-id={entry.id}
      data-type={entry.type}
      data-name={entry.name}
      data-result-kind={entry.kind}
    >
      <div className={styles.thumbWrap}>
        <Thumbnail entry={entry} />
      </div>
      <div className={styles.caption}>
        <div className={styles.cardName}>{entry.name}</div>
        <div className={styles.cardMeta}>{metaText(entry)}</div>
        {entry.kind === "tag" && entry.tag && (
          <div className={styles.tagNote}>Tag: {entry.tag}</div>
        )}
      </div>
    </Link>
  );
}

function ContentResult({ item }) {
  return (
    <Link
      to={`/doc/${encodeURIComponent(item.id)}?page=${item.page || 1}`}
      className={styles.contentRow}
      data-id={item.id}
      data-page={item.page || 1}
      data-result-kind="content"
    >
      <span className={styles.contentHead}>
        <span className={styles.contentDoc}>{item.name}</span>
        <span className={styles.contentPage}>Page {item.page || 1}</span>
      </span>
      <p className={styles.snippet}>
        {item.before}
        <mark>{item.match}</mark>
        {item.after}
      </p>
    </Link>
  );
}

export default function SearchPage() {
  const location = useLocation();
  const query = useMemo(() => {
    const params = new URLSearchParams(location.search);
    return (params.get("q") || "").trim();
  }, [location.search]);
  const [data, setData] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  const aliveRef = useRef(true);

  useEffect(() => {
    aliveRef.current = true;
    return () => {
      aliveRef.current = false;
    };
  }, []);

  useEffect(() => {
    const onSync = () => setRevision((value) => value + 1);
    window.addEventListener("rm-sync", onSync);
    return () => window.removeEventListener("rm-sync", onSync);
  }, []);

  useEffect(() => {
    let cancelled = false;
    setError("");
    if (!query) {
      setData(null);
      setLoading(false);
      return undefined;
    }
    setLoading(true);
    const timer = window.setTimeout(async () => {
      for (let attempt = 0; attempt < 12 && !cancelled; attempt += 1) {
        try {
          const result = await apiService.search(query);
          if (cancelled) return;
          setData(result);
          setError("");
          if (!result.pending) break;
          await new Promise((resolve) => window.setTimeout(resolve, 200));
        } catch (err) {
          if (!cancelled) {
            setError(err?.message || "Could not search");
            setLoading(false);
          }
          return;
        }
      }
      if (!cancelled) setLoading(false);
    }, 90);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [query, revision]);

  const results = data?.results || [];
  const named = results.filter((item) => item.kind !== "content");
  const content = results.filter((item) => item.kind === "content");
  const folders = named.filter((item) => item.type === "folder");
  const docs = named.filter((item) => item.type !== "folder");
  const hasResult = named.length > 0 || content.length > 0;

  return (
    <section className={styles.page} aria-label="Search results" data-testid="search-page">
      <h1 className={styles.title}>{query ? "Search results" : "Search"}</h1>
      {!query && (
        <p className={styles.empty}>
          Search folders, notebooks, PDFs and ebooks by name or find words in
          your documents.
        </p>
      )}
      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}
      {query && ((loading && !data) || (!loading && data && data.pending > 0)) && (
        <div className={styles.status} role="status" aria-live="polite">
          {loading && !data ? "Searching…" : "Searching more documents…"}
        </div>
      )}
      {docs.length > 0 && (
        <div className={styles.grid} data-testid="search-grid">
          {docs.map((entry) => (
            <NameResult key={`${entry.id}-${entry.kind}-${entry.tag || ""}`} entry={entry} />
          ))}
        </div>
      )}
      {folders.length > 0 && (
        <div
          className={`${styles.folderGrid}${docs.length > 0 ? ` ${styles.folderGridAfter}` : ""}`}
          data-testid="search-folders"
        >
          {folders.map((entry) => (
            <NameResult key={`${entry.id}-${entry.kind}-${entry.tag || ""}`} entry={entry} />
          ))}
        </div>
      )}
      {content.length > 0 && (
        <>
          <h2 className={styles.sectionTitle}>In documents</h2>
          <div className={styles.contentList} data-testid="search-content">
            {content.map((item, index) => (
              <ContentResult key={`${item.id}-${item.page}-${index}`} item={item} />
            ))}
          </div>
        </>
      )}
      {query && !loading && data && data.pending === 0 && !hasResult && (
        <p className={styles.empty}>No results found for “{query}”.</p>
      )}
    </section>
  );
}
