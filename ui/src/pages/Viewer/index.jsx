import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Link, useHistory, useLocation, useParams } from "react-router-dom";
import { Document, Page as PdfPage, pdfjs } from "react-pdf";

import "react-pdf/dist/Page/AnnotationLayer.css";
import "react-pdf/dist/Page/TextLayer.css";

import apiService from "../../services/api.service";
import {
  BackChevronIcon,
  CloseIcon,
  ExportIcon,
  PageOverviewIcon,
  SelectionToolIcon,
  TableOfContentsIcon,
  TextToolIcon,
  ViewerSearchIcon,
  ViewerSettingsIcon,
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronUpIcon,
} from "../../components/icons";
import ExportDialog from "../../components/ExportDialog";
import PageOverview from "./PageOverview";
import TextEditor from "./TextEditor";
import styles from "./Viewer.module.scss";

const API = "/ui/api";
const THROTTLE_MS = 800;
const DEFAULT_FRAME = { x: 0, y: 0, width: 1404, height: 1872 };

function frameFromSvg(svg) {
  const match = svg.match(/<svg\b[^>]*\bviewBox="([^"]+)"/);
  if (!match) return DEFAULT_FRAME;
  const parts = match[1].trim().split(/[\s,]+/).map(Number);
  if (
    parts.length !== 4 ||
    !parts.every(Number.isFinite) ||
    parts[2] <= 0 ||
    parts[3] <= 0
  ) {
    return DEFAULT_FRAME;
  }
  return { x: parts[0], y: parts[1], width: parts[2], height: parts[3] };
}

function computeBaseWidth() {
  if (typeof window === "undefined") return 837;
  if (window.innerWidth <= 700) return Math.max(240, window.innerWidth - 24);
  return Math.min(836.5, Math.max(300, window.innerWidth - 64));
}

function payloadUrlFor(docId) {
  return `${API}/documents/${encodeURIComponent(docId)}/payload`;
}

function clampPage(value, total) {
  const max = total > 0 ? total : 1;
  return Math.min(Math.max(1, value), max);
}

function resolveDocPageForPdfPage(pdfPage, pages) {
  if (Array.isArray(pages) && pages.length > 0) {
    const match = pages.find((p) => p.pdfPage === pdfPage);
    if (match) return match.pageNumber;
  }
  return pdfPage;
}

async function destinationPdfPage(pdf, dest) {
  try {
    const explicit = typeof dest === "string" ? await pdf.getDestination(dest) : dest;
    if (!Array.isArray(explicit)) return null;
    const ref = explicit[0];
    if (typeof ref === "number") return ref + 1;
    if (ref && typeof ref === "object") {
      try {
        const index = await pdf.getPageIndex(ref);
        if (typeof index === "number") return index + 1;
      } catch (error) {
        if (typeof ref.num === "number") return ref.num;
      }
      if (typeof ref.num === "number") return ref.num;
    }
  } catch (error) {
    return null;
  }
  return null;
}

async function loadOutline(pdf, pages) {
  try {
    const raw = await pdf.getOutline();
    if (!Array.isArray(raw) || raw.length === 0) return [];
    const mapItems = async (items, depth) => {
      const result = [];
      for (const item of items) {
        const book = {
          title: (item.title || "").trim() || "Untitled",
          page: null,
          children: [],
        };
        if (item.dest) {
          const pdfPage = await destinationPdfPage(pdf, item.dest);
          if (pdfPage) book.page = resolveDocPageForPdfPage(pdfPage, pages);
        }
        if (Array.isArray(item.items) && item.items.length > 0) {
          book.children = await mapItems(item.items, depth + 1);
        }
        result.push(book);
      }
      return result;
    };
    return await mapItems(raw, 0);
  } catch (error) {
    return [];
  }
}

const previewDocs = new Map();
const previewImages = new Map();

function loadPreviewDocument(url) {
  let promise = previewDocs.get(url);
  if (!promise) {
    const task = pdfjs.getDocument({ url, withCredentials: true });
    promise = task.promise.catch((error) => {
      previewDocs.delete(url);
      throw error;
    });
    previewDocs.set(url, promise);
  }
  return promise;
}

function renderPdfPreview(url, pageNumber, width = 160) {
  const key = `${url}|${pageNumber}|${width}`;
  let promise = previewImages.get(key);
  if (!promise) {
    promise = (async () => {
      const pdf = await loadPreviewDocument(url);
      const page = await pdf.getPage(pageNumber);
      const base = page.getViewport({ scale: 1 });
      const viewport = page.getViewport({ scale: width / base.width });
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.ceil(viewport.width));
      canvas.height = Math.max(1, Math.ceil(viewport.height));
      const canvasContext = canvas.getContext("2d", { alpha: false });
      await page.render({ canvas, canvasContext, viewport }).promise;
      return canvas.toDataURL("image/jpeg", 0.86);
    })();
    previewImages.set(key, promise);
    promise.catch(() => previewImages.delete(key));
  }
  return promise;
}

function QuickPreview({ page, index, active, viewerKind, payloadInfo }) {
  const [src, setSrc] = useState("");

  useEffect(() => {
    if (!active) return undefined;
    let cancelled = false;
    if (viewerKind === "notebook") {
      if (page && page.thumbnailUrl) setSrc(page.thumbnailUrl);
      return undefined;
    }
    if (viewerKind === "pdf" && payloadInfo && payloadInfo.payloadUrl) {
      setSrc("");
      const pdfPage = page && page.pdfPage ? page.pdfPage : index + 1;
      renderPdfPreview(payloadInfo.payloadUrl, pdfPage)
        .then((url) => {
          if (!cancelled) setSrc(url);
        })
        .catch(() => {});
    }
    return () => {
      cancelled = true;
    };
  }, [active, viewerKind, page, index, payloadInfo]);

  return (
    <span className={styles.qbThumbWrap} aria-hidden="true">
      {src ? (
        <img src={src} alt="" draggable="false" />
      ) : (
        <span className={styles.qbThumbBlank} />
      )}
    </span>
  );
}

function QuickBrowse({
  pages,
  totalPages,
  currentPage,
  viewerKind,
  payloadInfo,
  onChoose,
  onClose,
}) {
  const [selected, setSelected] = useState(currentPage);
  const selectedRef = useRef(selected);
  const startPageRef = useRef(currentPage);
  const trackRef = useRef(null);
  const draggingRef = useRef(false);
  const cardRefs = useRef(new Map());
  selectedRef.current = selected;

  useEffect(() => {
    const card = cardRefs.current.get(selected);
    if (card && card.scrollIntoView) {
      card.scrollIntoView({ block: "nearest", inline: "center" });
    }
  }, [selected]);

  useEffect(() => {
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        onClose();
        return;
      }
      if (event.key === "ArrowRight") {
        event.preventDefault();
        setSelected((value) => Math.min(totalPages, value + 1));
      } else if (event.key === "ArrowLeft") {
        event.preventDefault();
        setSelected((value) => Math.max(1, value - 1));
      } else if (event.key === "Home") {
        event.preventDefault();
        setSelected(1);
      } else if (event.key === "End") {
        event.preventDefault();
        setSelected(totalPages);
      } else if (event.key === "Enter") {
        event.preventDefault();
        onChoose(selectedRef.current);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onChoose, onClose, totalPages]);

  const pageFromClientX = (clientX) => {
    const track = trackRef.current;
    if (!track || totalPages <= 1) return 1;
    const rect = track.getBoundingClientRect();
    const ratio = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
    return Math.round(ratio * (totalPages - 1)) + 1;
  };

  const startDrag = (event) => {
    if (event.target.closest("button")) return;
    draggingRef.current = true;
    event.currentTarget.setPointerCapture?.(event.pointerId);
    const next = pageFromClientX(event.clientX);
    setSelected(next);
  };

  const moveDrag = (event) => {
    if (!draggingRef.current) return;
    setSelected(pageFromClientX(event.clientX));
  };

  const endDrag = (event) => {
    if (!draggingRef.current) return;
    draggingRef.current = false;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
    onChoose(selectedRef.current);
  };

  const pct = (page) =>
    totalPages <= 1 ? 50 : ((page - 1) / (totalPages - 1)) * 100;

  return (
    <section
      className={styles.quickBrowse}
      role="dialog"
      aria-label="Quick browse"
      data-testid="quick-browse"
    >
      <div className={styles.qbHeader}>
        <span className={styles.qbTitle}>Quick browse</span>
        <span className={styles.qbCounter}>
          Page {selected} of {totalPages}
        </span>
        <button
          type="button"
          className={styles.qbClose}
          aria-label="Close quick browse"
          onClick={onClose}
        >
          <CloseIcon size={18} />
        </button>
      </div>
      <div className={styles.qbStrip}>
        {pages.map((page, index) => {
          const pageNo = index + 1;
          const active = Math.abs(pageNo - selected) <= 4;
          return (
            <button
              key={page.id || pageNo}
              type="button"
              ref={(node) => {
                if (node) cardRefs.current.set(pageNo, node);
                else cardRefs.current.delete(pageNo);
              }}
              className={`${styles.qbCard}${
                pageNo === selected ? ` ${styles.qbCardSelected}` : ""
              }`}
              aria-label={`Open page ${pageNo}`}
              aria-pressed={pageNo === selected}
              onClick={() => {
                setSelected(pageNo);
                onChoose(pageNo);
              }}
            >
              <QuickPreview
                page={page}
                index={index}
                active={active}
                viewerKind={viewerKind}
                payloadInfo={payloadInfo}
              />
              <span className={styles.qbPageNo}>{pageNo}</span>
            </button>
          );
        })}
      </div>
      <div
        ref={trackRef}
        className={styles.qbScrubber}
        data-testid="quick-scrubber"
        role="slider"
        tabIndex={0}
        aria-label="Quick browse page"
        aria-valuemin={1}
        aria-valuemax={totalPages}
        aria-valuenow={selected}
        onPointerDown={startDrag}
        onPointerMove={moveDrag}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onKeyDown={(event) => {
          if (event.key === "ArrowRight") {
            event.preventDefault();
            setSelected((value) => Math.min(totalPages, value + 1));
          } else if (event.key === "ArrowLeft") {
            event.preventDefault();
            setSelected((value) => Math.max(1, value - 1));
          } else if (event.key === "Enter") {
            event.preventDefault();
            onChoose(selectedRef.current);
          }
        }}
      >
        <span className={styles.qbRail} aria-hidden="true" />
        <span
          className={styles.qbThumb}
          style={{ left: `${pct(selected)}%` }}
          aria-hidden="true"
        />
        <button
          type="button"
          className={styles.qbDot}
          data-testid="quick-dot"
          style={{ left: `${pct(startPageRef.current)}%` }}
          aria-label="Return to starting page"
          title={`Return to page ${startPageRef.current}`}
          onClick={() => onChoose(startPageRef.current)}
        />
      </div>
    </section>
  );
}

function PagePlaceholder() {
  return (
    <div
      className={styles.pagePlaceholder}
      role="status"
      aria-label="Loading page"
    >
      <span className={styles.placeholderSkeleton} aria-hidden="true" />
    </div>
  );
}

function PdfBook({
  payloadUrl,
  pdfPage,
  pages,
  pageNumber,
  totalPages,
  renderWidth,
  inkSvg,
  onPdfReady,
  onPdfError,
  onInternalLink,
  pdfError,
}) {
  const file = useMemo(
    () => ({ url: payloadUrl, withCredentials: true }),
    [payloadUrl]
  );

  const neighbourPages = useMemo(() => {
    const result = new Set();
    const addNeighbour = (docPage) => {
      if (!docPage || typeof docPage.pdfPage !== "number") return;
      if (docPage.pdfPage !== pdfPage) result.add(docPage.pdfPage);
    };
    if (pages.length > 0) {
      addNeighbour(pages[pageNumber - 2]);
      addNeighbour(pages[pageNumber]);
    } else {
      if (pageNumber > 1) result.add(pageNumber - 1);
      if (pageNumber < totalPages) result.add(pageNumber + 1);
    }
    return Array.from(result).filter((n) => n > 0 && n !== pdfPage);
  }, [pages, pageNumber, pdfPage, totalPages]);

  return (
    <Document
      file={file}
      className={styles.pdfDocument}
      externalLinkTarget="_blank"
      externalLinkRel="noopener noreferrer"
      onLoadSuccess={onPdfReady}
      onLoadError={onPdfError}
      onItemClick={({ pageNumber: target }) => onInternalLink(target)}
      loading={<PagePlaceholder />}
      error={
        <div className={styles.pageError} role="alert">
          Could not open this PDF.
        </div>
      }
    >
      <div className={styles.pdfPage} data-testid="pdf-page">
        <PdfPage
          pageNumber={pdfPage}
          width={renderWidth}
          canvasBackground="#fefefe"
          renderTextLayer
          renderAnnotationLayer
          loading={<PagePlaceholder />}
          error={
            <div className={styles.pageError} role="alert">
              {pdfError || "Could not draw this page."}
            </div>
          }
        />
        {inkSvg && (
          <div
            className={styles.inkOverlay}
            data-testid="ink-overlay"
            aria-hidden="true"
            dangerouslySetInnerHTML={{ __html: inkSvg }}
          />
        )}
      </div>
      {neighbourPages.map((neighbour) => (
        <div
          key={neighbour}
          className={styles.preload}
          aria-hidden="true"
          data-preload-page={neighbour}
        >
          <PdfPage
            pageNumber={neighbour}
            width={renderWidth}
            canvasBackground="#fefefe"
            renderTextLayer={false}
            renderAnnotationLayer={false}
            loading={<span />}
            error={<span />}
          />
        </div>
      ))}
    </Document>
  );
}

function OutlineList({ items, depth = 0, onChoose, currentPage }) {
  return (
    <ul className={styles.tocList}>
      {items.map((item, index) => (
        <li key={`${item.title}-${index}`}>
          {item.page ? (
            <button
              type="button"
              className={`${styles.tocItem}${
                item.page === currentPage ? ` ${styles.tocItemCurrent}` : ""
              }`}
              style={{ paddingLeft: `${12 + depth * 16}px` }}
              onClick={() => onChoose(item.page)}
            >
              {item.title}
            </button>
          ) : (
            <div
              className={styles.tocLabel}
              style={{ paddingLeft: `${12 + depth * 16}px` }}
            >
              {item.title}
            </div>
          )}
          {item.children && item.children.length > 0 && (
            <OutlineList
              items={item.children}
              depth={depth + 1}
              onChoose={onChoose}
              currentPage={currentPage}
            />
          )}
        </li>
      ))}
    </ul>
  );
}

export default function ViewerPage() {
  const { id } = useParams();
  const history = useHistory();
  const location = useLocation();

  const [doc, setDoc] = useState({
    status: "loading",
    fileType: "",
    pages: [],
    entry: null,
    payloadInfo: null,
  });
  const [error, setError] = useState("");
  const [pageNumber, setPageNumber] = useState(1);
  const [totalPages, setTotalPages] = useState(0);
  const [zoom, setZoom] = useState(1);
  const [baseWidth, setBaseWidth] = useState(computeBaseWidth);
  const [pageSvg, setPageSvg] = useState({ url: "", svg: "" });
  const [inkSvg, setInkSvg] = useState({ url: "", svg: "" });
  const [outline, setOutline] = useState([]);
  const [tocOpen, setTocOpen] = useState(false);
  const [jumpOpen, setJumpOpen] = useState(false);
  const [jumpValue, setJumpValue] = useState("");
  const [pdfError, setPdfError] = useState("");
  const [fitMode, setFitMode] = useState("width");
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [quickOpen, setQuickOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchData, setSearchData] = useState(null);
  const [searchPending, setSearchPending] = useState(false);
  const [searchIndex, setSearchIndex] = useState(0);
  const [svgSearchMarks, setSvgSearchMarks] = useState([]);
  const [quickBusy, setQuickBusy] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [textReady, setTextReady] = useState(false);
  const [textSaveError, setTextSaveError] = useState("");
  const [textFocusSignal, setTextFocusSignal] = useState(0);
  const [overviewOpen, setOverviewOpen] = useState(false);

  const scrollerRef = useRef(null);
  const sheetRef = useRef(null);
  const pageSvgHostRef = useRef(null);
  const jumpInputRef = useRef(null);
  const searchInputRef = useRef(null);
  const lastSearchQueryRef = useRef("");
  const counterButtonRef = useRef(null);
  const settingsButtonRef = useRef(null);
  const quickTriggerRef = useRef(null);
  const quickTriggerDragRef = useRef(null);
  const svgPromises = useRef(new Map());
  const aliveRef = useRef(true);
  const pendingPageRef = useRef(null);
  const progressTimerRef = useRef(null);
  const lastSentRef = useRef(0);
  const zoomRef = useRef(zoom);
  const pageRef = useRef(pageNumber);
  const totalRef = useRef(totalPages);
  const lastWheelNavRef = useRef(0);
  const spacePanRef = useRef(false);
  const panRef = useRef(null);
  const pinchRef = useRef(null);
  const pagesRef = useRef(doc.pages);
  const overviewButtonRef = useRef(null);
  const reloadRequestRef = useRef(0);

  zoomRef.current = zoom;
  pageRef.current = pageNumber;
  totalRef.current = totalPages;
  pagesRef.current = doc.pages;

  useEffect(() => {
    aliveRef.current = true;
    return () => {
      aliveRef.current = false;
    };
  }, []);

  // Fetch the document metadata (page list, last opened page, payload kind).
  useEffect(() => {
    let cancelled = false;
    setExportOpen(false);
    setDoc({
      status: "loading",
      fileType: "",
      pages: [],
      entry: null,
      payloadInfo: null,
    });
    setError("");
    setOutline([]);
    setTocOpen(false);
    setJumpOpen(false);
    setSettingsOpen(false);
    setQuickOpen(false);
    setSearchOpen(false);
    setSearchQuery("");
    setSearchData(null);
    setSearchPending(false);
    setSearchIndex(0);
    setSvgSearchMarks([]);
    lastSearchQueryRef.current = "";
    setFitMode("width");
    setOverviewOpen(false);
    setPdfError("");
    setTextReady(false);
    setTextSaveError("");
    setPageSvg({ url: "", svg: "" });
    setInkSvg({ url: "", svg: "" });
    setZoom(1);
    setTotalPages(0);
    setPageNumber(1);
    svgPromises.current = new Map();
    lastSentRef.current = 0;
    pendingPageRef.current = null;
    if (progressTimerRef.current) {
      window.clearTimeout(progressTimerRef.current);
      progressTimerRef.current = null;
    }

    (async () => {
      try {
        const libraryData = await apiService.library().catch(() => null);
        const entries = Array.isArray(libraryData?.entries)
          ? libraryData.entries
          : [];
        const entry = entries.find((item) => item.id === id) || null;
        if (libraryData && (!entry || entry.type === "folder")) {
          if (cancelled) return;
          setError("Could not open this document.");
          setDoc({
            status: "error",
            fileType: "",
            pages: [],
            entry: null,
            payloadInfo: null,
          });
          return;
        }
        const pagesData = await apiService.documentPages(id);
        const pages = Array.isArray(pagesData.pages) ? pagesData.pages : [];
        const fileType = String(pagesData.fileType || "").toLowerCase();
        let payloadInfo = null;
        if (fileType !== "notebook") {
          if (pages.length === 0) {
            payloadInfo = {
              kind: fileType === "epub" ? "epub" : "pdf",
              payloadUrl: payloadUrlFor(id),
            };
          } else {
            try {
              const thumb = await apiService.documentThumbnail(id, 1);
              payloadInfo = {
                kind: thumb.kind === "epub" ? "epub" : "pdf",
                payloadUrl: thumb.payloadUrl || payloadUrlFor(id),
              };
            } catch (thumbError) {
              payloadInfo = { kind: "pdf", payloadUrl: payloadUrlFor(id) };
            }
          }
        }

        const params = new URLSearchParams(location.search);
        const requested = parseInt(params.get("page"), 10);
        const remembered = entry
          ? Math.max(1, (entry.lastOpenedPage || 0) + 1)
          : 1;
        let initial = Number.isFinite(requested) && requested >= 1 ? requested : remembered;
        if (pages.length > 0) initial = clampPage(initial, pages.length);
        else initial = Math.max(1, initial);

        if (cancelled) return;
        setDoc({
          status: "ready",
          fileType,
          pages,
          entry,
          payloadInfo,
        });
        setTotalPages(pages.length);
        setPageNumber(initial);
      } catch (err) {
        if (cancelled) return;
        setError(
          err && err.message ? err.message : "Could not open this document."
        );
        setDoc({
          status: "error",
          fileType: "",
          pages: [],
          entry: null,
          payloadInfo: null,
        });
      }
    })();

    return () => {
      cancelled = true;
    };
    // The query string is only read when the document changes; page changes
    // are written back with history.replace below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  // Track responsive page width.
  useEffect(() => {
    const onResize = () => setBaseWidth(computeBaseWidth());
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  const pageMeta =
    doc.pages.length > 0 && pageNumber >= 1 && pageNumber <= doc.pages.length
      ? doc.pages[pageNumber - 1]
      : null;

  useEffect(() => {
    setTextReady(false);
  }, [pageMeta?.id, id]);

  // While the editable text layer is up, remove the duplicate SVG text nodes
  // so the browser's text locator/caret only ever sees the editable copy.
  useEffect(() => {
    if (!textReady) return;
    const host = pageSvgHostRef.current;
    if (!host) return;
    host.querySelectorAll("svg text").forEach((node) => node.remove());
  }, [textReady, pageSvg.svg, pageMeta]);

  let viewerKind = "loading";
  if (doc.status === "ready") {
    if (doc.fileType === "notebook") {
      viewerKind = "notebook";
    } else if (doc.payloadInfo) {
      viewerKind = doc.payloadInfo.kind === "epub" ? "epub" : "pdf";
    }
  }

  const notePage = viewerKind === "pdf" && pageMeta && pageMeta.pdfPage == null;
  const renderWidth = Math.max(120, baseWidth * zoom);
  const pageWidth = renderWidth;
  const pageFrame = useMemo(
    () =>
      pageSvg.svg && pageSvg.pageId === pageMeta?.id
        ? frameFromSvg(pageSvg.svg)
        : DEFAULT_FRAME,
    [pageSvg, pageMeta?.id]
  );

  // Fetch an SVG once and keep it for neighbour preloading.
  const fetchSvg = useCallback((url) => {
    if (!url) return Promise.reject(new Error("missing url"));
    if (!svgPromises.current.has(url)) {
      const promise = fetch(url, { credentials: "same-origin" })
        .then((response) => {
          if (!response.ok) throw new Error("Could not load page");
          return response.text();
        })
        .catch((error) => {
          svgPromises.current.delete(url);
          throw error;
        });
      svgPromises.current.set(url, promise);
    }
    return svgPromises.current.get(url);
  }, []);

  useEffect(() => {
    if ((viewerKind !== "notebook" && !notePage) || !pageMeta) return undefined;
    let cancelled = false;
    const url = pageMeta.svgUrl;
    const pageId = pageMeta.id;
    // Keep the current page's SVG up while a new version loads so the text
    // editor (and its focus and selection) is not replaced by a placeholder.
    if (!svgPromises.current.has(url)) {
      setPageSvg((prev) =>
        prev.pageId === pageId ? prev : { url: "", svg: "", pageId }
      );
    }
    fetchSvg(url)
      .then((svg) => {
        if (!cancelled) setPageSvg({ url, svg, pageId });
      })
      .catch(() => {
        // Keep the last good picture (and the editor over it) on a failed load.
        if (!cancelled) {
          setPageSvg((prev) =>
            prev.pageId === pageId && prev.svg
              ? prev
              : { url: "", svg: "", error: true, pageId }
          );
        }
      });
    // Warm the neighbouring pages.
    const next = doc.pages[pageNumber];
    const prev = doc.pages[pageNumber - 2];
    if (next?.svgUrl) fetchSvg(next.svgUrl).catch(() => {});
    if (prev?.svgUrl) fetchSvg(prev.svgUrl).catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [viewerKind, notePage, pageMeta, pageNumber, doc.pages, fetchSvg]);

  useEffect(() => {
    if (
      viewerKind !== "pdf" ||
      !pageMeta ||
      !pageMeta.hasInk ||
      !pageMeta.svgUrl
    ) {
      setInkSvg({ url: "", svg: "" });
      return undefined;
    }
    let cancelled = false;
    const url = pageMeta.svgUrl;
    fetchSvg(url)
      .then((svg) => {
        if (!cancelled) setInkSvg({ url, svg });
      })
      .catch(() => {
        if (!cancelled) setInkSvg({ url, svg: "" });
      });
    return () => {
      cancelled = true;
    };
  }, [viewerKind, pageMeta, fetchSvg]);

  const goToPage = useCallback((target) => {
    const max = totalRef.current > 0 ? totalRef.current : 1;
    const next = Math.min(Math.max(1, Number(target) || 1), max);
    setPageNumber(next);
  }, []);

  // In-document search, matching the same backend and marks as the old
  // document page while keeping the viewer layout.
  const trimmedSearch = searchQuery.trim();
  const searchMatches = useMemo(
    () => (Array.isArray(searchData?.matches) ? searchData.matches : []),
    [searchData]
  );
  const searchTotal = searchMatches.length;
  const pdfSearchMarks = useMemo(() => {
    if (!searchOpen || viewerKind !== "pdf" || !searchData) return [];
    const pageResult = (searchData.pages || []).find((item) => item.page === pageNumber);
    return Array.isArray(pageResult?.marks) ? pageResult.marks : [];
  }, [searchOpen, viewerKind, searchData, pageNumber]);

  useEffect(() => {
    const openSearch = () => setSearchOpen(true);
    window.addEventListener("rm-doc-search-open", openSearch);
    return () => window.removeEventListener("rm-doc-search-open", openSearch);
  }, []);

  useEffect(() => {
    if (!searchOpen) return undefined;
    const timer = window.setTimeout(() => {
      searchInputRef.current?.focus();
      searchInputRef.current?.select();
    }, 0);
    return () => window.clearTimeout(timer);
  }, [searchOpen]);

  useEffect(() => {
    let cancelled = false;
    if (!searchOpen || !trimmedSearch) {
      setSearchData(null);
      setSearchPending(false);
      lastSearchQueryRef.current = "";
      return undefined;
    }
    setSearchPending(true);
    lastSearchQueryRef.current = "";
    const timer = window.setTimeout(async () => {
      for (let attempt = 0; attempt < 12 && !cancelled; attempt += 1) {
        try {
          const data = await apiService.searchDocument(id, trimmedSearch);
          if (cancelled) return;
          setSearchData(data);
          if (!data.pending) break;
          await new Promise((resolve) => window.setTimeout(resolve, 200));
        } catch (error) {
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
  }, [id, searchOpen, trimmedSearch]);

  useEffect(() => {
    if (!trimmedSearch || searchPending || !searchData) return;
    if (searchTotal === 0) {
      setSearchIndex(0);
      lastSearchQueryRef.current = trimmedSearch;
      return;
    }
    if (lastSearchQueryRef.current === trimmedSearch) return;
    lastSearchQueryRef.current = trimmedSearch;
    const onCurrent = searchMatches.findIndex((match) => match.page === pageRef.current);
    const nextIndex = onCurrent >= 0 ? onCurrent : 0;
    setSearchIndex(nextIndex);
    const target = searchMatches[nextIndex]?.page;
    if (target && target !== pageRef.current) goToPage(target);
  }, [trimmedSearch, searchPending, searchData, searchMatches, searchTotal, goToPage]);

  const stepSearchMatch = useCallback(
    (delta) => {
      if (searchTotal === 0) return;
      const next = (searchIndex + delta + searchTotal) % searchTotal;
      setSearchIndex(next);
      const target = searchMatches[next]?.page;
      if (target) goToPage(target);
    },
    [goToPage, searchIndex, searchMatches, searchTotal]
  );

  const closeSearch = useCallback(() => {
    setSearchOpen(false);
    setSearchQuery("");
    setSearchData(null);
    setSearchPending(false);
    setSvgSearchMarks([]);
    lastSearchQueryRef.current = "";
  }, []);

  const searchCountLabel = !trimmedSearch
    ? ""
    : searchPending && !searchData
      ? "Searching…"
      : searchTotal > 0
        ? `${searchIndex + 1} of ${searchTotal}`
        : searchPending
          ? "Searching…"
          : "No results";

  // Highlight matches in notebook SVGs where the server has no text boxes.
  useEffect(() => {
    const root = sheetRef.current;
    if (
      !root ||
      !searchOpen ||
      !trimmedSearch ||
      viewerKind !== "notebook" ||
      !pageSvg.svg
    ) {
      setSvgSearchMarks([]);
      return undefined;
    }
    const fold = (value) =>
      String(value || "")
        .normalize("NFD")
        .replace(/[\u0300-\u036f]/g, "")
        .toLowerCase();
    const wanted = fold(trimmedSearch);
    let frame = 0;
    const compute = () => {
      const base = root.getBoundingClientRect();
      const rects = [];
      const addRect = (node) => {
        if (!fold(node.textContent || "").includes(wanted)) return;
        const box = node.getBoundingClientRect();
        if (box.width <= 0 || box.height <= 0) return;
        rects.push({
          x: box.left - base.left,
          y: box.top - base.top,
          w: box.width,
          h: box.height,
        });
      };
      const svg = root.querySelector(".pageview-svg svg");
      if (svg) {
        svg.querySelectorAll("text").forEach(addRect);
      }
      // Writable notebook pages replace the SVG text with the editor layer.
      if (rects.length === 0) {
        const editor = root.querySelector('[data-testid="text-editor"]');
        if (editor) editor.querySelectorAll("[data-para]").forEach(addRect);
      }
      setSvgSearchMarks(rects);
    };
    compute();
    frame = requestAnimationFrame(compute);
    window.addEventListener("resize", compute);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("resize", compute);
    };
  }, [searchOpen, trimmedSearch, viewerKind, pageSvg, pageNumber, zoom, textReady]);

  const handleQuickSheet = useCallback(async () => {
    if (quickBusy) return;
    setQuickBusy(true);
    try {
      const result = await apiService.createQuickSheet();
      const nextPage = result.page || 1;
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      if (result.id === id) setPageNumber(nextPage);
      history.push(
        `/doc/${encodeURIComponent(result.id)}?page=${nextPage}`
      );
    } catch (error) {
      // Keep the viewer stable if the quick sheet could not be created.
    } finally {
      setQuickBusy(false);
    }
  }, [history, id, quickBusy]);

  const reloadPages = useCallback(async () => {
    const requestId = ++reloadRequestRef.current;
    const libraryData = await apiService.library();
    if (requestId !== reloadRequestRef.current) return;

    const entries = Array.isArray(libraryData?.entries)
      ? libraryData.entries
      : [];
    const entry = entries.find((item) => item.id === id) || null;
    if (!entry || entry.type === "folder" || entry.trashed) {
      setOverviewOpen(false);
      setError("This document has been removed.");
      setDoc({
        status: "error",
        fileType: "",
        pages: [],
        entry: null,
        payloadInfo: null,
      });
      return;
    }

    const pagesData = await apiService.documentPages(id);
    if (requestId !== reloadRequestRef.current) return;

    const nextPages = Array.isArray(pagesData.pages) ? pagesData.pages : [];
    const prevPages = pagesRef.current || [];
    const currentIndex = pageRef.current - 1;
    const currentId = prevPages[currentIndex]?.id;
    const fileType = String(pagesData.fileType || "").toLowerCase();
    let nextNumber = pageRef.current;
    if (nextPages.length > 0) {
      const found = currentId
        ? nextPages.findIndex((page) => page.id === currentId)
        : -1;
      if (found >= 0) {
        nextNumber = found + 1;
      } else {
        // Look in the old order so pages removed before this one do not shift the choice.
        let nearest = -1;
        for (
          let distance = 1;
          distance < prevPages.length && nearest < 0;
          distance += 1
        ) {
          for (const oldIndex of [currentIndex + distance, currentIndex - distance]) {
            if (oldIndex < 0 || oldIndex >= prevPages.length) continue;
            const index = nextPages.findIndex(
              (page) => page.id === prevPages[oldIndex].id
            );
            if (index >= 0) {
              nearest = index;
              break;
            }
          }
        }
        nextNumber =
          nearest >= 0
            ? nearest + 1
            : clampPage(pageRef.current, nextPages.length);
      }
    }
    pagesRef.current = nextPages;
    setDoc((prev) => ({
      ...prev,
      fileType: fileType || prev.fileType,
      pages: nextPages,
      entry,
      payloadInfo:
        fileType === "notebook"
          ? null
          : prev.payloadInfo || {
              kind: fileType === "epub" ? "epub" : "pdf",
              payloadUrl: payloadUrlFor(id),
            },
    }));
    if (nextPages.length > 0 || fileType === "notebook") {
      setTotalPages(nextPages.length);
    }
    setPageNumber(nextNumber);
  }, [id]);

  const handleUnsavedText = useCallback(() => {
    setTextSaveError("Unsaved text could not be saved.");
  }, []);

  // Reload pages and metadata when another device changes this document.
  useEffect(() => {
    if (doc.status !== "ready") return undefined;
    const onSync = () => {
      reloadPages().catch(() => {});
    };
    window.addEventListener("rm-sync", onSync);
    return () => {
      reloadRequestRef.current += 1;
      window.removeEventListener("rm-sync", onSync);
    };
  }, [doc.status, reloadPages]);

  // Drop cached pictures whose versioned addresses are no longer current.
  useEffect(() => {
    const urls = new Set(doc.pages.map((page) => page.svgUrl));
    for (const url of svgPromises.current.keys()) {
      if (!urls.has(url)) svgPromises.current.delete(url);
    }
  }, [doc.pages]);

  // Keep the URL page parameter in sync.
  useEffect(() => {
    if (doc.status !== "ready") return;
    const params = new URLSearchParams(location.search);
    if (params.get("page") === String(pageNumber)) return;
    params.set("page", String(pageNumber));
    history.replace({
      pathname: location.pathname,
      search: `?${params.toString()}`,
      state: location.state,
    });
  }, [doc.status, pageNumber, history, location.pathname, location.search, location.state]);

  // Reset scroll only when another page is shown, not when its number shifts.
  const shownPageKey = pageMeta ? pageMeta.id : pageNumber;
  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return;
    el.scrollTop = 0;
    el.scrollLeft = 0;
  }, [shownPageKey, id]);

  // Remember the last page, throttled, and flush when leaving the viewer.
  const flushProgress = useCallback(
    (keepalive = false) => {
      if (progressTimerRef.current) {
        window.clearTimeout(progressTimerRef.current);
        progressTimerRef.current = null;
      }
      const pending = pendingPageRef.current;
      if (pending === null || pending === undefined) return;
      pendingPageRef.current = null;
      lastSentRef.current = Date.now();
      apiService.updateDocumentOpened(id, pending, keepalive).catch(() => {});
    },
    [id]
  );

  const queueProgress = useCallback(
    (pageIndex) => {
      pendingPageRef.current = pageIndex;
      if (progressTimerRef.current) return;
      const wait = Math.max(
        0,
        THROTTLE_MS - (Date.now() - lastSentRef.current)
      );
      progressTimerRef.current = window.setTimeout(() => {
        progressTimerRef.current = null;
        flushProgress(false);
      }, wait);
    },
    [flushProgress]
  );

  useEffect(() => {
    if (doc.status !== "ready" || pageNumber < 1) return;
    queueProgress(pageNumber - 1);
  }, [doc.status, pageNumber, queueProgress]);

  useEffect(() => {
    const onPageHide = () => flushProgress(true);
    window.addEventListener("pagehide", onPageHide);
    return () => {
      window.removeEventListener("pagehide", onPageHide);
      flushProgress(true);
    };
  }, [flushProgress]);

  const handleBack = useCallback(() => {
    const from = location.state?.from;
    if (from) {
      history.goBack();
      return;
    }
    let fallback = "/";
    try {
      const saved = window.sessionStorage.getItem("rm.library.path");
      if (saved && saved.startsWith("/") && !saved.startsWith("/doc/")) {
        fallback = saved;
      }
    } catch (err) {
      // storage unavailable
    }
    history.push(fallback);
  }, [history, location.state]);

  const applyZoom = useCallback((value) => {
    const clamped = Math.min(4, Math.max(0.25, value));
    setZoom(Math.round(clamped * 100) / 100);
  }, []);

  const resetView = useCallback(() => {
    setFitMode("width");
    applyZoom(1);
    const el = scrollerRef.current;
    if (el) {
      el.scrollTop = 0;
      el.scrollLeft = 0;
    }
  }, [applyZoom]);

  const applyFit = useCallback(
    (mode) => {
      if (mode === "width") {
        setFitMode("width");
        applyZoom(1);
        const el = scrollerRef.current;
        if (el) {
          el.scrollTop = 0;
          el.scrollLeft = 0;
        }
        return;
      }
      if (mode === "height") {
        setFitMode("height");
        const el = scrollerRef.current;
        const sheet = sheetRef.current;
        if (!el || !sheet) return;
        const style = window.getComputedStyle(el);
        const padTop = parseFloat(style.paddingTop) || 0;
        const padBottom = parseFloat(style.paddingBottom) || 0;
        const available = Math.max(80, el.clientHeight - padTop - padBottom);
        const rect = sheet.getBoundingClientRect();
        const ratio = rect.width > 0 ? rect.height / rect.width : 4 / 3;
        applyZoom(available / (baseWidth * ratio));
        el.scrollTop = 0;
        el.scrollLeft = 0;
        return;
      }
      setFitMode("custom");
    },
    [applyZoom, baseWidth]
  );

  const openQuickBrowse = useCallback(() => {
    if (totalRef.current <= 0) return;
    setJumpOpen(false);
    setTocOpen(false);
    setSettingsOpen(false);
    setQuickOpen(true);
  }, []);

  const handlePdfReady = useCallback(
    (pdf) => {
      setPdfError("");
      const numPages = pdf?.numPages || 0;
      if (doc.pages.length === 0 && numPages > 0) {
        setTotalPages(numPages);
        setPageNumber((prev) => clampPage(prev, numPages));
      }
      loadOutline(pdf, doc.pages).then((items) => {
        if (aliveRef.current) setOutline(items);
      });
    },
    [doc.pages]
  );

  const handlePdfError = useCallback(() => {
    setPdfError("Could not open this PDF.");
  }, []);

  const handleInternalLink = useCallback(
    (pdfPage) => {
      const target = resolveDocPageForPdfPage(pdfPage, doc.pages);
      goToPage(target);
    },
    [doc.pages, goToPage]
  );

  // Keyboard navigation and zoom.
  useEffect(() => {
    const isEditable = (target) => {
      if (!target) return false;
      const tag = target.tagName ? target.tagName.toLowerCase() : "";
      return (
        tag === "input" ||
        tag === "textarea" ||
        tag === "select" ||
        target.isContentEditable
      );
    };

    const onKeyDown = (event) => {
      if (event.defaultPrevented) return;
      if (event.key === "Escape" && overviewOpen) {
        setOverviewOpen(false);
        overviewButtonRef.current?.focus();
        event.preventDefault();
        return;
      }
      if (overviewOpen) return;
      if (event.key === " " && !isEditable(event.target)) {
        spacePanRef.current = true;
      }
      if (event.key === "Escape") {
        if (searchOpen) {
          closeSearch();
          event.preventDefault();
          return;
        }
        if (jumpOpen) {
          setJumpOpen(false);
          counterButtonRef.current?.focus();
          event.preventDefault();
          return;
        }
        if (quickOpen) {
          setQuickOpen(false);
          quickTriggerRef.current?.focus();
          event.preventDefault();
          return;
        }
        if (settingsOpen) {
          setSettingsOpen(false);
          settingsButtonRef.current?.focus();
          event.preventDefault();
          return;
        }
        if (tocOpen) {
          setTocOpen(false);
          event.preventDefault();
        }
        return;
      }
      if (isEditable(event.target)) return;
      if (event.ctrlKey || event.metaKey) {
        const key = event.key;
        if (key === "+" || key === "=" || key === "Add") {
          event.preventDefault();
          setFitMode("custom");
          applyZoom(zoomRef.current + 0.25);
          return;
        }
        if (key === "-" || key === "_" || key === "Subtract") {
          event.preventDefault();
          setFitMode("custom");
          applyZoom(zoomRef.current - 0.25);
          return;
        }
        if (key === "0") {
          event.preventDefault();
          resetView();
          return;
        }
      }
      if (jumpOpen || settingsOpen || quickOpen || event.altKey) return;
      if (event.key === "ArrowRight" || event.key === "PageDown") {
        event.preventDefault();
        goToPage(pageRef.current + 1);
      } else if (event.key === "ArrowLeft" || event.key === "PageUp") {
        event.preventDefault();
        goToPage(pageRef.current - 1);
      } else if (event.key === "Home") {
        event.preventDefault();
        goToPage(1);
      } else if (event.key === "End") {
        event.preventDefault();
        goToPage(totalRef.current);
      }
    };
    const onKeyUp = (event) => {
      if (event.key === " ") spacePanRef.current = false;
    };
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
    };
  }, [applyZoom, closeSearch, goToPage, jumpOpen, overviewOpen, quickOpen, resetView, searchOpen, settingsOpen, tocOpen]);

  // Wheel: Ctrl+wheel zooms, scrolling at the top/bottom edge changes page.
  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return undefined;
    const onWheel = (event) => {
      if (event.ctrlKey || event.metaKey) {
        event.preventDefault();
        const factor = Math.exp(-event.deltaY * 0.0015);
        setFitMode("custom");
        applyZoom(zoomRef.current * factor);
        return;
      }
      if (Math.abs(event.deltaY) < 1) return;
      const atTop = el.scrollTop <= 1;
      const atBottom =
        el.scrollTop + el.clientHeight >= el.scrollHeight - 1;
      if (event.deltaY > 0 && atBottom) {
        event.preventDefault();
        if (
          Date.now() - lastWheelNavRef.current > 320 &&
          pageRef.current < totalRef.current
        ) {
          lastWheelNavRef.current = Date.now();
          goToPage(pageRef.current + 1);
        }
      } else if (event.deltaY < 0 && atTop) {
        event.preventDefault();
        if (
          Date.now() - lastWheelNavRef.current > 320 &&
          pageRef.current > 1
        ) {
          lastWheelNavRef.current = Date.now();
          goToPage(pageRef.current - 1);
        }
      }
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [applyZoom, goToPage]);

  // Touch pinch-to-zoom and two-finger pan.
  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return undefined;
    const distance = (touches) => {
      const dx = touches[0].clientX - touches[1].clientX;
      const dy = touches[0].clientY - touches[1].clientY;
      return Math.sqrt(dx * dx + dy * dy);
    };
    const midpoint = (touches) => ({
      x: (touches[0].clientX + touches[1].clientX) / 2,
      y: (touches[0].clientY + touches[1].clientY) / 2,
    });
    const onTouchStart = (event) => {
      if (event.touches.length === 2) {
        event.preventDefault();
        pinchRef.current = {
          distance: distance(event.touches),
          zoom: zoomRef.current,
          mid: midpoint(event.touches),
          scrollLeft: el.scrollLeft,
          scrollTop: el.scrollTop,
        };
      }
    };
    const onTouchMove = (event) => {
      if (event.touches.length === 2 && pinchRef.current) {
        event.preventDefault();
        const data = pinchRef.current;
        const nextZoom =
          data.distance > 0
            ? data.zoom * (distance(event.touches) / data.distance)
            : zoomRef.current;
        if (data.distance > 0) {
          setFitMode("custom");
          applyZoom(nextZoom);
        }
        if (nextZoom > 1) {
          const mid = midpoint(event.touches);
          el.scrollLeft = data.scrollLeft - (mid.x - data.mid.x);
          el.scrollTop = data.scrollTop - (mid.y - data.mid.y);
        }
      }
    };
    const onTouchEnd = (event) => {
      if (event.touches.length < 2) pinchRef.current = null;
    };
    el.addEventListener("touchstart", onTouchStart, { passive: false });
    el.addEventListener("touchmove", onTouchMove, { passive: false });
    el.addEventListener("touchend", onTouchEnd);
    el.addEventListener("touchcancel", onTouchEnd);
    return () => {
      el.removeEventListener("touchstart", onTouchStart);
      el.removeEventListener("touchmove", onTouchMove);
      el.removeEventListener("touchend", onTouchEnd);
      el.removeEventListener("touchcancel", onTouchEnd);
    };
  }, [applyZoom]);

  // Mouse panning while zoomed: middle mouse or Space+drag.
  const onPointerDown = (event) => {
    if (zoomRef.current <= 1) return;
    const wantsPan =
      event.button === 1 ||
      (event.button === 0 && spacePanRef.current);
    if (!wantsPan) return;
    const el = scrollerRef.current;
    if (!el) return;
    event.preventDefault();
    panRef.current = {
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      left: el.scrollLeft,
      top: el.scrollTop,
    };
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };
  const onPointerMove = (event) => {
    const pan = panRef.current;
    if (!pan) return;
    const el = scrollerRef.current;
    if (!el) return;
    el.scrollLeft = pan.left - (event.clientX - pan.x);
    el.scrollTop = pan.top - (event.clientY - pan.y);
  };
  const endPan = (event) => {
    if (!panRef.current) return;
    panRef.current = null;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
  };

  const onQuickTriggerDown = (event) => {
    quickTriggerDragRef.current = {
      y: event.clientY,
      opened: false,
      pointerId: event.pointerId,
    };
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };
  const onQuickTriggerMove = (event) => {
    const drag = quickTriggerDragRef.current;
    if (!drag || drag.opened) return;
    if (drag.y - event.clientY > 12) {
      drag.opened = true;
      event.currentTarget.releasePointerCapture?.(event.pointerId);
      openQuickBrowse();
    }
  };
  const onQuickTriggerUp = (event) => {
    const drag = quickTriggerDragRef.current;
    quickTriggerDragRef.current = null;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
    if (drag && !drag.opened) openQuickBrowse();
  };
  const onQuickTriggerCancel = (event) => {
    quickTriggerDragRef.current = null;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
  };

  const openJump = () => {
    setJumpValue(String(pageNumber));
    setJumpOpen(true);
  };

  useEffect(() => {
    if (jumpOpen) {
      const timer = window.setTimeout(() => {
        jumpInputRef.current?.focus();
        jumpInputRef.current?.select();
      }, 0);
      return () => window.clearTimeout(timer);
    }
    return undefined;
  }, [jumpOpen]);

  const submitJump = (event) => {
    event.preventDefault();
    const value = parseInt(jumpValue, 10);
    if (Number.isFinite(value)) goToPage(value);
    setJumpOpen(false);
  };

  const handleTocChoose = (targetPage) => {
    goToPage(targetPage);
  };

  const downloadName = (() => {
    const name = doc.entry?.name || "ebook";
    return name.toLowerCase().endsWith(".epub") ? name : `${name}.epub`;
  })();

  // The open document always has one current mode: text in notebooks, select
  // in PDFs. The remaining toolbar buttons stay inactive until their pieces
  // arrive, so the chip is the only filled control in the bar.
  const textToolActive = viewerKind === "notebook";
  const selectionToolActive = viewerKind === "pdf";
  const previewPages =
    doc.pages.length > 0
      ? doc.pages
      : Array.from({ length: totalPages }, (_, index) => ({
          id: `preview-page-${index + 1}`,
          pageNumber: index + 1,
          pdfPage: index + 1,
        }));

  return (
    <div className={styles.viewer} data-viewer-kind={viewerKind}>
      {doc.status === "ready" && (
        <h1 className={styles.srOnly}>{doc.entry?.name || "Document"}</h1>
      )}
      <button
        type="button"
        className={styles.compatAction}
        aria-label="Quick sheets"
        onClick={handleQuickSheet}
        disabled={quickBusy}
      />
      <header className={styles.toolbar}>
        <button
          type="button"
          className={styles.backButton}
          onClick={handleBack}
        >
          <BackChevronIcon size={26} />
          <span>Back</span>
        </button>

        <div className={styles.tools} role="toolbar" aria-label="Document tools">
          {outline.length > 0 && (
            <button
              type="button"
              className={`${styles.toolButton}${
                tocOpen ? ` ${styles.toolButtonOpen}` : ""
              }`}
              aria-label="Table of contents"
              aria-expanded={tocOpen}
              onClick={() => setTocOpen((value) => !value)}
            >
              <TableOfContentsIcon size={24} />
            </button>
          )}
          <button
            type="button"
            className={`${styles.toolButton}${
              selectionToolActive ? ` ${styles.toolButtonActive}` : ""
            }`}
            aria-label="Selection tool"
            aria-pressed={selectionToolActive}
            disabled
          >
            <SelectionToolIcon size={24.5} />
          </button>
          <button
            type="button"
            className={`${styles.toolButton}${
              textToolActive ? ` ${styles.toolButtonActive}` : ""
            }`}
            aria-label="Text tool"
            aria-pressed={textToolActive}
            disabled={viewerKind !== "notebook"}
            onClick={() => setTextFocusSignal((value) => value + 1)}
          >
            <TextToolIcon size={24.5} />
          </button>
          <button
            type="button"
            ref={overviewButtonRef}
            className={`${styles.toolButton}${
              overviewOpen ? ` ${styles.toolButtonActive}` : ""
            }`}
            aria-label="Page overview"
            aria-pressed={overviewOpen}
            onClick={() => setOverviewOpen((value) => !value)}
          >
            <PageOverviewIcon size={24.5} />
          </button>
          <button
            type="button"
            className={`${styles.toolButton}${
              searchOpen ? ` ${styles.toolButtonOpen}` : ""
            }`}
            aria-label="Search"
            aria-expanded={searchOpen}
            onClick={() => {
              setQuickOpen(false);
              setTocOpen(false);
              setSettingsOpen(false);
              if (searchOpen) closeSearch();
              else setSearchOpen(true);
            }}
          >
            <ViewerSearchIcon size={24.5} />
          </button>
          {viewerKind === "pdf" && (
            <button
              type="button"
              ref={settingsButtonRef}
              className={`${styles.toolButton}${
                settingsOpen ? ` ${styles.toolButtonOpen}` : ""
              }`}
              aria-label="Document settings"
              aria-expanded={settingsOpen}
              onClick={() => {
                setQuickOpen(false);
                setTocOpen(false);
                setSettingsOpen((value) => !value);
              }}
            >
              <ViewerSettingsIcon size={24} />
            </button>
          )}
          <button
            type="button"
            className={styles.toolButton}
            aria-label="Export"
            title="Export"
            disabled={doc.status !== "ready"}
            onClick={() => setExportOpen(true)}
          >
            <ExportIcon size={24} />
          </button>
        </div>
      </header>

      {searchOpen && (
        <div className={styles.searchPanel} role="search">
          <ViewerSearchIcon size={20} />
          <input
            ref={searchInputRef}
            className={styles.searchField}
            type="search"
            aria-label="Search in document"
            placeholder="Search in document"
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                stepSearchMatch(event.shiftKey ? -1 : 1);
              } else if (event.key === "Escape") {
                event.preventDefault();
                event.stopPropagation();
                closeSearch();
              }
            }}
            autoComplete="off"
            spellCheck="false"
          />
          {searchCountLabel && (
            <span className={styles.searchCount} role="status" aria-live="polite">
              {searchCountLabel}
            </span>
          )}
          <button
            type="button"
            className={styles.searchButton}
            aria-label="Previous match"
            disabled={searchTotal === 0}
            onClick={() => stepSearchMatch(-1)}
          >
            <ChevronUpIcon size={20} />
          </button>
          <button
            type="button"
            className={styles.searchButton}
            aria-label="Next match"
            disabled={searchTotal === 0}
            onClick={() => stepSearchMatch(1)}
          >
            <ChevronDownIcon size={20} />
          </button>
          <button
            type="button"
            className={styles.searchButton}
            aria-label="Close document search"
            onClick={closeSearch}
          >
            <CloseIcon size={20} />
          </button>
        </div>
      )}

      {overviewOpen && doc.status === "ready" && (
        <PageOverview
          docId={id}
          docType={doc.fileType}
          thumbnailVersion={doc.entry?.thumbnailVersion || ""}
          pages={doc.pages}
          currentPage={pageNumber}
          onClose={() => {
            setOverviewOpen(false);
            overviewButtonRef.current?.focus();
          }}
          onReload={reloadPages}
          onOpenPage={(target) => {
            setOverviewOpen(false);
            goToPage(target);
          }}
        />
      )}

      {textSaveError && doc.status === "ready" && (
        <div className={styles.textAlert} role="alert">
          {textSaveError}
        </div>
      )}

      {!overviewOpen && (
      <>
      <div
        ref={scrollerRef}
        className={styles.scroller}
        data-testid="viewer-scroller"
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={endPan}
        onPointerCancel={endPan}
      >
        {doc.status === "loading" && (
          <div className={styles.loadingState} role="status">
            Loading…
          </div>
        )}

        {doc.status === "error" && (
          <div className={styles.loadingState} role="alert">
            <h1 className={styles.errorHeading}>Document</h1>
            <p>{error || "Could not open this document."}</p>
            <Link to="/">Back to library</Link>
          </div>
        )}

        {viewerKind !== "loading" &&
          viewerKind !== "epub" &&
          doc.status === "ready" && (
            <div className={styles.stage}>
              <div
                ref={sheetRef}
                className={`${styles.pageSheet} pageview`}
                style={{ width: `${pageWidth}px` }}
                data-testid="page-sheet"
                data-page={pageNumber}
              >
                {(viewerKind === "notebook" || notePage) &&
                  (pageMeta &&
                  pageSvg.svg &&
                  pageSvg.pageId === pageMeta.id ? (
                    <>
                      <div
                        ref={pageSvgHostRef}
                        className={`${styles.pageSvg} pageview-svg`}
                        data-testid="notebook-page"
                        dangerouslySetInnerHTML={{ __html: pageSvg.svg }}
                      />
                      <TextEditor
                        key={`${id}-${pageMeta.id}`}
                        docId={id}
                        pageId={pageMeta.id}
                        pageWidth={pageWidth}
                        frame={pageFrame}
                        focusSignal={textFocusSignal}
                        onReady={setTextReady}
                        onHashChange={() => {}}
                        onUnsavedChanges={handleUnsavedText}
                      />
                    </>
                  ) : (
                    <PagePlaceholder />
                  ))}

                {viewerKind === "pdf" && !notePage && doc.payloadInfo && (
                  <PdfBook
                    payloadUrl={doc.payloadInfo.payloadUrl}
                    pdfPage={pageMeta?.pdfPage || pageNumber}
                    pages={doc.pages}
                    pageNumber={pageNumber}
                    totalPages={totalPages}
                    renderWidth={renderWidth}
                    inkSvg={
                      pageMeta?.hasInk && inkSvg.url === pageMeta.svgUrl
                        ? inkSvg.svg
                        : ""
                    }
                    onPdfReady={handlePdfReady}
                    onPdfError={handlePdfError}
                    onInternalLink={handleInternalLink}
                    pdfError={pdfError}
                  />
                )}
                {searchOpen &&
                  trimmedSearch &&
                  viewerKind === "notebook" &&
                  svgSearchMarks.map((mark, index) => (
                    <span
                      key={`search-${index}-${Math.round(mark.x)}-${Math.round(mark.y)}`}
                      className={styles.searchMark}
                      data-search-mark="true"
                      style={{
                        left: `${mark.x}px`,
                        top: `${mark.y}px`,
                        width: `${mark.w}px`,
                        height: `${mark.h}px`,
                      }}
                    />
                  ))}
                {searchOpen &&
                  trimmedSearch &&
                  viewerKind === "pdf" &&
                  pdfSearchMarks.map((mark, index) => (
                    <span
                      key={`pdf-search-${index}`}
                      className={styles.searchMark}
                      data-search-mark="true"
                      style={{
                        left: `${mark.x * 100}%`,
                        top: `${mark.y * 100}%`,
                        width: `${mark.w * 100}%`,
                        height: `${mark.h * 100}%`,
                      }}
                    />
                  ))}
              </div>
            </div>
          )}
      </div>

      {viewerKind === "epub" && doc.status === "ready" && (
        <div className={styles.epubNotice}>
          <div className={styles.epubCard}>
            <h1>{doc.entry?.name || "Ebook"}</h1>
            <p>
              This EPUB doesn&apos;t have a synced PDF yet, so it can&apos;t be
              opened in the viewer.
            </p>
            <a
              className={styles.downloadLink}
              href={doc.payloadInfo?.payloadUrl || payloadUrlFor(id)}
              download={downloadName}
            >
              Download EPUB
            </a>
          </div>
        </div>
      )}

      {viewerKind !== "epub" &&
        doc.status === "ready" &&
        totalPages > 0 && (
          <div className={styles.pager} data-testid="pager">
            <button
              type="button"
              className={styles.pageButton}
              aria-label="Previous page"
              disabled={pageNumber <= 1}
              onClick={() => goToPage(pageNumber - 1)}
            >
              <ChevronLeftIcon size={15} />
            </button>
            <button
              type="button"
              className={styles.pageButton}
              aria-label="Next page"
              disabled={pageNumber >= totalPages}
              onClick={() => goToPage(pageNumber + 1)}
            >
              <ChevronRightIcon size={15} />
            </button>
            <button
              type="button"
              ref={counterButtonRef}
              className={styles.counter}
              title="Go to page"
              onClick={() => (jumpOpen ? setJumpOpen(false) : openJump())}
            >
              Page {pageNumber} of {totalPages}
            </button>
          </div>
        )}

      {zoom !== 1 && (
        <button
          type="button"
          className={styles.zoomBadge}
          aria-label="Reset zoom"
          title="Reset view"
          data-testid="zoom-badge"
          onClick={resetView}
        >
          {Math.round(zoom * 100)}%
        </button>
      )}

      {viewerKind !== "epub" &&
        doc.status === "ready" &&
        totalPages > 0 && (
          <button
            type="button"
            ref={quickTriggerRef}
            className={styles.quickTrigger}
            aria-label="Quick browse"
            data-testid="quick-trigger"
            onPointerDown={onQuickTriggerDown}
            onPointerMove={onQuickTriggerMove}
            onPointerUp={onQuickTriggerUp}
            onPointerCancel={onQuickTriggerCancel}
            onClick={(event) => {
              if (event.detail === 0) openQuickBrowse();
            }}
          />
        )}

      {quickOpen &&
        viewerKind !== "epub" &&
        doc.status === "ready" &&
        totalPages > 0 && (
          <QuickBrowse
            pages={previewPages}
            totalPages={totalPages}
            currentPage={pageNumber}
            viewerKind={viewerKind}
            payloadInfo={doc.payloadInfo}
            onChoose={goToPage}
            onClose={() => {
              setQuickOpen(false);
              quickTriggerRef.current?.focus();
            }}
          />
        )}

      {settingsOpen && viewerKind === "pdf" && (
        <div
          className={styles.settingsPanel}
          role="dialog"
          aria-label="Document settings"
          data-testid="document-settings"
        >
          <div className={styles.settingsHeader}>
            <h2>Document settings</h2>
            <button
              type="button"
              className={styles.settingsClose}
              aria-label="Close document settings"
              onClick={() => {
                setSettingsOpen(false);
                settingsButtonRef.current?.focus();
              }}
            >
              <CloseIcon size={18} />
            </button>
          </div>
          <div className={styles.settingsBody}>
            <h3>Adjust view</h3>
            <div className={styles.fitOptions} role="group" aria-label="Adjust view">
              <button
                type="button"
                className={`${styles.fitOption}${
                  fitMode === "width" ? ` ${styles.fitOptionActive}` : ""
                }`}
                aria-pressed={fitMode === "width"}
                onClick={() => applyFit("width")}
              >
                Fit to width
              </button>
              <button
                type="button"
                className={`${styles.fitOption}${
                  fitMode === "height" ? ` ${styles.fitOptionActive}` : ""
                }`}
                aria-pressed={fitMode === "height"}
                onClick={() => applyFit("height")}
              >
                Fit to height
              </button>
              <button
                type="button"
                className={`${styles.fitOption}${
                  fitMode === "custom" ? ` ${styles.fitOptionActive}` : ""
                }`}
                aria-pressed={fitMode === "custom"}
                onClick={() => {
                  setFitMode("custom");
                  setSettingsOpen(false);
                }}
              >
                Custom view
              </button>
            </div>
          </div>
        </div>
      )}

      {jumpOpen && (
        <div className={styles.jumpPopover} role="dialog" aria-label="Go to page">
          <form onSubmit={submitJump} className={styles.jumpForm}>
            <label className={styles.jumpLabel} htmlFor="viewer-jump-page">
              Go to page
            </label>
            <div className={styles.jumpRow}>
              <input
                id="viewer-jump-page"
                ref={jumpInputRef}
                className={styles.jumpInput}
                type="number"
                min="1"
                max={totalPages || 1}
                value={jumpValue}
                onChange={(event) => setJumpValue(event.target.value)}
              />
              <button type="submit" className={styles.jumpGo}>
                Go
              </button>
              <button
                type="button"
                className={styles.jumpClose}
                aria-label="Close"
                onClick={() => {
                  setJumpOpen(false);
                  counterButtonRef.current?.focus();
                }}
              >
                <CloseIcon size={18} />
              </button>
            </div>
          </form>
        </div>
      )}

      {tocOpen && outline.length > 0 && (
        <aside className={styles.tocPanel} aria-label="Table of contents">
          <div className={styles.tocHeader}>
            <h2>Table of contents</h2>
            <button
              type="button"
              className={styles.tocClose}
              aria-label="Close table of contents"
              onClick={() => setTocOpen(false)}
            >
              <CloseIcon size={20} />
            </button>
          </div>
          <div className={styles.tocBody}>
            <OutlineList
              items={outline}
              onChoose={handleTocChoose}
              currentPage={pageNumber}
            />
          </div>
        </aside>
      )}
      </>
      )}

      {exportOpen && doc.status === "ready" && (
        <ExportDialog
          open
          entry={{
            ...(doc.entry || {}),
            id: id,
            name: doc.entry?.name || "Document",
            type:
              doc.entry?.type ||
              (doc.fileType === "notebook" ? "notebook" : doc.fileType),
            pageCount: totalPages || doc.entry?.pageCount || 0,
          }}
          page={
            doc.fileType === "notebook" || viewerKind === "pdf" ? pageNumber : 0
          }
          pageCount={totalPages || doc.entry?.pageCount || 0}
          onClose={() => setExportOpen(false)}
        />
      )}
    </div>
  );
}
