import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useHistory, useLocation, useParams } from "react-router-dom";

import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronUpIcon,
  CloseIcon,
  SearchIcon,
} from "../../components/icons";
import PageView from "../../components/PageView";
import { useLibrary } from "../../library/store";
import apiService from "../../services/api.service";
import styles from "./Document.module.scss";

function readPage(search) {
  const params = new URLSearchParams(search);
  const n = parseInt(params.get("page") || "1", 10);
  return Number.isFinite(n) && n > 0 ? n : 1;
}

export default function DocumentPage() {
  const { id } = useParams();
  const location = useLocation();
  const history = useHistory();
  const { byId, loading: libraryLoading } = useLibrary();
  const entry = byId.get(id);
  const page = readPage(location.search);

  const [pagesMeta, setPagesMeta] = useState(null);
  const [loadError, setLoadError] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [searchData, setSearchData] = useState(null);
  const [searchPending, setSearchPending] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const searchInputRef = useRef(null);
  const lastQueryRef = useRef("");

  useEffect(() => {
    let cancelled = false;
    setPagesMeta(null);
    setLoadError("");
    if (libraryLoading) return undefined;
    if (!entry) return undefined;
    apiService
      .documentPages(id)
      .then((data) => {
        if (!cancelled) setPagesMeta(data);
      })
      .catch((err) => {
        if (!cancelled) setLoadError(err?.message || "Could not load document");
      });
    return () => {
      cancelled = true;
    };
  }, [id, entry, libraryLoading]);

  const goToPage = useCallback(
    (next) => {
      const target = Math.max(1, next);
      if (target === page) return;
      history.replace({
        pathname: `/doc/${encodeURIComponent(id)}`,
        search: `?page=${target}`,
      });
    },
    [history, id, page]
  );

  useEffect(() => {
    const openSearch = () => {
      setSearchOpen(true);
      window.setTimeout(() => {
        searchInputRef.current?.focus();
        searchInputRef.current?.select();
      }, 0);
    };
    window.addEventListener("rm-doc-search-open", openSearch);
    return () => window.removeEventListener("rm-doc-search-open", openSearch);
  }, []);

  useEffect(() => {
    if (!searchOpen) return undefined;
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        setSearchOpen(false);
        setQuery("");
        setSearchData(null);
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [searchOpen]);

  const trimmedQuery = query.trim();

  useEffect(() => {
    let cancelled = false;
    if (!searchOpen || !trimmedQuery) {
      setSearchData(null);
      setSearchPending(false);
      lastQueryRef.current = "";
      return undefined;
    }
    setSearchPending(true);
    lastQueryRef.current = "";
    const timer = window.setTimeout(async () => {
      for (let attempt = 0; attempt < 12 && !cancelled; attempt += 1) {
        try {
          const data = await apiService.searchDocument(id, trimmedQuery);
          if (cancelled) return;
          setSearchData(data);
          if (!data.pending) break;
          await new Promise((resolve) => window.setTimeout(resolve, 200));
        } catch (err) {
          if (!cancelled) {
            setSearchData({ matches: [], pages: [], pending: 0, matchCount: 0 });
          }
          break;
        }
      }
      if (!cancelled) setSearchPending(false);
    }, 120);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [id, searchOpen, trimmedQuery]);

  const matches = searchData?.matches || [];
  const searchPages = searchData?.pages || [];

  useEffect(() => {
    if (!trimmedQuery || searchPending || !searchData) return;
    if (matches.length === 0) {
      setActiveIndex(0);
      lastQueryRef.current = trimmedQuery;
      return;
    }
    if (lastQueryRef.current === trimmedQuery) return;
    lastQueryRef.current = trimmedQuery;
    const onCurrent = matches.findIndex((m) => m.page === page);
    const index = onCurrent >= 0 ? onCurrent : 0;
    setActiveIndex(index);
    const target = matches[index]?.page;
    if (target && target !== page) goToPage(target);
  }, [trimmedQuery, searchPending, searchData, matches, page, goToPage]);

  const totalMatches = matches.length;

  const stepMatch = useCallback(
    (delta) => {
      if (totalMatches === 0) return;
      const next = (activeIndex + delta + totalMatches) % totalMatches;
      setActiveIndex(next);
      const target = matches[next]?.page;
      if (target) goToPage(target);
    },
    [activeIndex, goToPage, matches, totalMatches]
  );

  const pageResult = useMemo(
    () => searchPages.find((item) => item.page === page),
    [searchPages, page]
  );
  const marks = pageResult?.marks || [];

  const pageCount = pagesMeta?.pageCount || 0;
  const name = entry?.name || "Document";

  useEffect(() => {
    if (!searchOpen) return;
    const onKeyDown = (event) => {
      if ((event.key === "Enter" || event.key === "n") && totalMatches > 0) {
        if (event.target === searchInputRef.current || event.key === "Enter") {
          event.preventDefault();
          stepMatch(event.shiftKey ? -1 : 1);
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [searchOpen, stepMatch, totalMatches]);

  const countLabel = !trimmedQuery
    ? ""
    : searchPending && !searchData
      ? "Searching…"
      : totalMatches > 0
        ? `${activeIndex + 1} of ${totalMatches}`
        : searchPending
          ? "Searching…"
          : "No results";

  return (
    <section className={styles.page} aria-label={name} data-testid="document-page">
      <header className={styles.header}>
        <div className={styles.titleBlock}>
          <Link to="/" className={styles.backLink} aria-label="Back to My files">
            <ChevronLeftIcon width={20} height={20} />
          </Link>
          <h1 className={styles.title}>{name}</h1>
        </div>
        {pageCount > 0 && (
          <div className={styles.pager}>
            <button
              type="button"
              className={styles.pagerButton}
              aria-label="Previous page"
              disabled={page <= 1}
              onClick={() => goToPage(page - 1)}
            >
              <ChevronLeftIcon width={20} height={20} />
            </button>
            <span className={styles.pageCount}>
              {Math.min(page, pageCount)} / {pageCount}
            </span>
            <button
              type="button"
              className={styles.pagerButton}
              aria-label="Next page"
              disabled={page >= pageCount}
              onClick={() => goToPage(page + 1)}
            >
              <ChevronRightIcon width={20} height={20} />
            </button>
          </div>
        )}
      </header>

      {searchOpen && (
        <div className={styles.searchPanel} role="search">
          <SearchIcon size={20} />
          <input
            ref={searchInputRef}
            className={styles.searchField}
            type="search"
            aria-label="Search in document"
            placeholder="Search in document"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                stepMatch(event.shiftKey ? -1 : 1);
              }
            }}
            autoComplete="off"
          />
          {countLabel && (
            <span className={styles.searchCount} role="status" aria-live="polite">
              {countLabel}
            </span>
          )}
          <button
            type="button"
            className={styles.iconButton}
            aria-label="Previous match"
            disabled={totalMatches === 0}
            onClick={() => stepMatch(-1)}
          >
            <ChevronUpIcon width={20} height={20} />
          </button>
          <button
            type="button"
            className={styles.iconButton}
            aria-label="Next match"
            disabled={totalMatches === 0}
            onClick={() => stepMatch(1)}
          >
            <ChevronDownIcon width={20} height={20} />
          </button>
          <button
            type="button"
            className={styles.iconButton}
            aria-label="Close document search"
            onClick={() => {
              setSearchOpen(false);
              setQuery("");
              setSearchData(null);
            }}
          >
            <CloseIcon width={20} height={20} />
          </button>
        </div>
      )}

      {loadError ? (
        <div className={styles.error} role="alert">
          {loadError}
        </div>
      ) : libraryLoading && !entry ? (
        <div className={styles.error} role="status">
          Loading…
        </div>
      ) : !entry ? (
        <div className={styles.error} role="status">
          This document could not be found.
        </div>
      ) : (
        <div className={styles.canvasWrap}>
          <PageView
            doc={id}
            page={page}
            width="100%"
            searchQuery={searchOpen ? trimmedQuery : ""}
            searchMarks={marks}
          />
        </div>
      )}
    </section>
  );
}
