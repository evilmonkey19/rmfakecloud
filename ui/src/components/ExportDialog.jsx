import { useEffect, useMemo, useRef, useState } from "react";
import { pdfjs } from "react-pdf";

import Dialog from "./Dialog";
import apiService from "../services/api.service";
import {
  cancelExportJob,
  downloadBlob,
  downloadOriginalFile,
  downloadRmDocFile,
  fetchExportJobFile,
  fetchExportPage,
  fetchExportSvgText,
  getExportJob,
  makeZip,
  startPdfExportJob,
} from "../services/export.service";
import styles from "./Export.module.scss";

const FORMATS = [
  {
    id: "pdf",
    label: "Export as PDF",
    hint: "Keeps the original layout, text and links.",
  },
  {
    id: "png",
    label: "Export as PNG",
    hint: "One image file per page.",
  },
  {
    id: "svg",
    label: "Export as SVG",
    hint: "One vector file per page.",
  },
];

function safeBaseName(name) {
  return (
    String(name || "document")
      .replace(/[\\/:*?"<>|\u0000-\u001f]/g, "_")
      .trim() || "document"
  );
}

function abortError() {
  try {
    return new DOMException("Export cancelled", "AbortError");
  } catch (err) {
    const e = new Error("Export cancelled");
    e.name = "AbortError";
    return e;
  }
}

function extractSvgBody(svgText) {
  const match = /<svg[^>]*>([\s\S]*)<\/svg>\s*$/i.exec(svgText || "");
  return match ? match[1] : svgText || "";
}

function loadImage(src) {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("Could not render the page image"));
    img.src = src;
  });
}

function canvasToBlob(canvas) {
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error("Could not create the PNG image"));
    }, "image/png");
  });
}

async function renderPdfPageCanvas(pdf, pdfPageNumber, targetWidth) {
  const page = await pdf.getPage(pdfPageNumber);
  const base = page.getViewport({ scale: 1 });
  const scale = targetWidth / base.width;
  const viewport = page.getViewport({ scale });
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(viewport.width));
  canvas.height = Math.max(1, Math.round(viewport.height));
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  await page.render({ canvasContext: ctx, viewport }).promise;
  return canvas;
}

export default function ExportDialog({
  open,
  entry,
  page = 0,
  pageCount,
  onClose,
}) {
  const total = Math.max(
    0,
    Number(pageCount) || Number(entry?.pageCount) || 0
  );
  const currentPage = page > 0 ? page : 1;
  const [format, setFormat] = useState("pdf");
  const [rangeMode, setRangeMode] = useState(page > 0 ? "current" : "all");
  const [fromPage, setFromPage] = useState(1);
  const [toPage, setToPage] = useState(total || 1);
  const [destination, setDestination] = useState("zip");
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [sourceBusy, setSourceBusy] = useState("");

  const cancelledRef = useRef(false);
  const abortRef = useRef(null);
  const jobRef = useRef(null);
  const pdfTaskRef = useRef(null);
  const pdfDocRef = useRef(null);
  const aliveRef = useRef(true);

  const supportsDirectory =
    typeof window !== "undefined" && typeof window.showDirectoryPicker === "function";

  useEffect(() => {
    aliveRef.current = true;
    return () => {
      aliveRef.current = false;
      cancelledRef.current = true;
      abortRef.current?.abort();
      if (jobRef.current) {
        cancelExportJob(jobRef.current).catch(() => {});
        jobRef.current = null;
      }
      try {
        pdfDocRef.current?.cleanup?.();
        pdfTaskRef.current?.destroy?.();
      } catch (err) {
        // ignore cleanup failures
      }
    };
  }, []);

  useEffect(() => {
    if (!open) {
      cancelledRef.current = true;
      abortRef.current?.abort();
      if (jobRef.current) {
        cancelExportJob(jobRef.current).catch(() => {});
        jobRef.current = null;
      }
      return;
    }
    cancelledRef.current = false;
    abortRef.current = null;
    jobRef.current = null;
    setFormat("pdf");
    setRangeMode(page > 0 ? "current" : "all");
    setFromPage(1);
    setToPage(total || 1);
    setDestination("zip");
    setBusy(false);
    setSourceBusy("");
    setProgress(null);
    setError("");
    setNotice("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, entry?.id]);

  const selectedCount = useMemo(() => {
    if (rangeMode === "current") return 1;
    if (rangeMode === "range") {
      const f = parseInt(fromPage, 10);
      const t = parseInt(toPage, 10);
      if (!Number.isFinite(f) || !Number.isFinite(t) || t < f) return 1;
      return t - f + 1;
    }
    return Math.max(1, total || 1);
  }, [rangeMode, fromPage, toPage, total]);

  if (!open || !entry) return null;

  const isImageFormat = format === "png" || format === "svg";
  const showDestination =
    isImageFormat && supportsDirectory && selectedCount > 1;
  const canOriginal = entry.type === "pdf" || entry.type === "epub";
  const originalLabel =
    entry.type === "epub" ? "Download original EPUB" : "Download original PDF";

  const resolveRange = () => {
    if (rangeMode === "current") {
      const n = total > 0 ? Math.min(Math.max(1, currentPage), total) : currentPage;
      return { from: n, to: n };
    }
    if (rangeMode === "range") {
      const f = parseInt(fromPage, 10);
      const t = parseInt(toPage, 10);
      if (!Number.isFinite(f) || !Number.isFinite(t)) {
        throw new Error("Enter a page number for both ends of the range.");
      }
      if (total > 0 && (f < 1 || t > total)) {
        throw new Error(`Enter pages between 1 and ${total}.`);
      }
      if (f < 1 || t < 1) {
        throw new Error("Page numbers start at 1.");
      }
      if (f > t) {
        throw new Error("The first page must not be after the last page.");
      }
      return { from: f, to: t };
    }
    if (total <= 0) throw new Error("This document has no pages to export.");
    return { from: 1, to: total };
  };

  const updateProgress = (done, count, label) => {
    if (!aliveRef.current) return;
    setProgress({ done, total: count, label });
  };

  const ensurePdf = async (payloadUrl) => {
    if (pdfDocRef.current) return pdfDocRef.current;
    pdfTaskRef.current = pdfjs.getDocument({
      url: payloadUrl,
      withCredentials: true,
    });
    pdfDocRef.current = await pdfTaskRef.current.promise;
    return pdfDocRef.current;
  };

  const loadPagesInfo = async () => {
    try {
      return await apiService.documentPages(entry.id);
    } catch (err) {
      return { fileType: entry.type, pages: [] };
    }
  };

  const buildPdfBackgroundSvg = async ({ pdf, info, pageNumber, signal }) => {
    const pageInfo =
      Array.isArray(info.pages) && info.pages[pageNumber - 1]
        ? info.pages[pageNumber - 1]
        : null;
    const pdfPageNumber = pageInfo?.pdfPage || pageNumber;
    const canvas = await renderPdfPageCanvas(pdf, pdfPageNumber, 1404);
    const inkSvg = await fetchExportSvgText(entry.id, {
      page: pageNumber,
      ink: true,
      signal,
    });
    const inner = extractSvgBody(inkSvg);
    const w = canvas.width;
    const h = canvas.height;
    const bg = canvas.toDataURL("image/png");
    return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}"><image x="0" y="0" width="${w}" height="${h}" href="${bg}"/><svg x="0" y="0" width="${w}" height="${h}" viewBox="0 0 1404 1872" preserveAspectRatio="none">${inner}</svg></svg>`;
  };

  const handleSourceDownload = async (kind) => {
    if (busy || sourceBusy) return;
    setError("");
    setNotice("");
    setSourceBusy(kind);
    try {
      if (kind === "rmdoc") {
        await downloadRmDocFile(entry);
      } else {
        await downloadOriginalFile(entry);
      }
      if (aliveRef.current) onClose?.();
    } catch (err) {
      if (aliveRef.current) {
        setError(err?.message || "Could not download the file.");
      }
    } finally {
      if (aliveRef.current) setSourceBusy("");
    }
  };

  const cancelActive = async () => {
    cancelledRef.current = true;
    abortRef.current?.abort();
    const jobId = jobRef.current;
    if (jobId) {
      await cancelExportJob(jobId);
      jobRef.current = null;
    }
    if (pdfDocRef.current) {
      try {
        pdfDocRef.current.cleanup?.();
      } catch (err) {
        // ignore
      }
      pdfDocRef.current = null;
    }
    if (pdfTaskRef.current) {
      try {
        pdfTaskRef.current.destroy?.();
      } catch (err) {
        // ignore
      }
      pdfTaskRef.current = null;
    }
  };

  const handleCancelButton = () => {
    if (busy) {
      cancelActive();
    } else {
      onClose?.();
    }
  };

  const handleDialogClose = () => {
    if (busy) cancelActive();
    onClose?.();
  };

  const runPdfExport = async (range) => {
    const job = await startPdfExportJob(entry.id, range);
    jobRef.current = job.id;
    if (!aliveRef.current) {
      cancelExportJob(job.id).catch(() => {});
      return;
    }
    updateProgress(
      job.done || 0,
      job.total || range.to - range.from + 1,
      `Creating PDF… page ${job.done || 0} of ${job.total || range.to - range.from + 1}`
    );
    let status = job;
    while (!cancelledRef.current) {
      status = await getExportJob(job.id);
      if (!aliveRef.current) return;
      updateProgress(
        status.done || 0,
        status.total || job.total || 1,
        `Creating PDF… page ${status.done || 0} of ${status.total || job.total || 1}`
      );
      if (status.state === "done") break;
      if (status.state === "error") {
        throw new Error(status.error || "Could not create the PDF.");
      }
      if (status.state === "cancelled") {
        throw abortError();
      }
      await new Promise((resolve) => window.setTimeout(resolve, 180));
    }
    if (cancelledRef.current) throw abortError();
    const file = await fetchExportJobFile(job.id);
    jobRef.current = null;
    if (!aliveRef.current) return;
    downloadBlob(
      file.blob,
      file.filename || status.fileName || `${safeBaseName(entry.name)}.pdf`
    );
    if (aliveRef.current) onClose?.();
  };

  const runImageExport = async (range, directoryHandle) => {
    const info = await loadPagesInfo();
    const fileType = String(info?.fileType || "").toLowerCase();
    const isPdf = entry.type === "pdf" || fileType === "pdf";
    const pdf = isPdf
      ? await ensurePdf(`/ui/api/documents/${encodeURIComponent(entry.id)}/payload`)
      : null;
    const count = range.to - range.from + 1;
    const base = safeBaseName(entry.name);
    const files = [];
    try {
      for (let pageNumber = range.from; pageNumber <= range.to; pageNumber += 1) {
        if (cancelledRef.current) throw abortError();
        updateProgress(
          pageNumber - range.from,
          count,
          `Exporting page ${pageNumber} of ${total || range.to}…`
        );
        let blob;
        if (isPdf) {
          if (format === "png") {
            const canvas = await renderPdfPageCanvas(pdf, info?.pages?.[pageNumber - 1]?.pdfPage || pageNumber, 1404);
            const inkRes = await fetchExportPage(entry.id, {
              format: "png",
              page: pageNumber,
              ink: true,
              signal: abortRef.current?.signal,
            });
            const inkUrl = URL.createObjectURL(inkRes.blob);
            try {
              const img = await loadImage(inkUrl);
              const ctx = canvas.getContext("2d");
              ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
            } finally {
              URL.revokeObjectURL(inkUrl);
            }
            blob = await canvasToBlob(canvas);
          } else {
            const svgText = await buildPdfBackgroundSvg({
              pdf,
              info,
              pageNumber,
              signal: abortRef.current?.signal,
            });
            blob = new Blob([svgText], { type: "image/svg+xml" });
          }
        } else {
          const res = await fetchExportPage(entry.id, {
            format,
            page: pageNumber,
            ink: false,
            signal: abortRef.current?.signal,
          });
          blob = res.blob;
        }
        if (cancelledRef.current) throw abortError();
        const filename = `${base} - page ${pageNumber}.${format}`;
        if (directoryHandle) {
          const handle = await directoryHandle.getFileHandle(filename, {
            create: true,
          });
          const writable = await handle.createWritable();
          await writable.write(blob);
          await writable.close();
        } else {
          files.push({ name: filename, blob });
        }
        updateProgress(
          pageNumber - range.from + 1,
          count,
          `Exporting page ${pageNumber} of ${total || range.to}…`
        );
      }
      if (cancelledRef.current) throw abortError();
      if (directoryHandle) {
        if (aliveRef.current) onClose?.();
        return;
      }
      if (files.length === 1) {
        downloadBlob(files[0].blob, `${base}.${format}`);
        if (aliveRef.current) onClose?.();
        return;
      }
      updateProgress(count, count, "Creating .zip…");
      const zipBlob = await makeZip(files);
      if (cancelledRef.current) throw abortError();
      downloadBlob(zipBlob, `${base}.zip`);
      if (aliveRef.current) onClose?.();
    } finally {
      if (pdfDocRef.current) {
        try {
          pdfDocRef.current.cleanup?.();
        } catch (err) {
          // ignore
        }
        pdfDocRef.current = null;
      }
      if (pdfTaskRef.current) {
        try {
          pdfTaskRef.current.destroy?.();
        } catch (err) {
          // ignore
        }
        pdfTaskRef.current = null;
      }
    }
  };

  const handleExport = async () => {
    if (busy || sourceBusy) return;
    setError("");
    setNotice("");
    let range;
    try {
      range = resolveRange();
    } catch (err) {
      setError(err.message || "Choose pages to export.");
      return;
    }
    let directoryHandle = null;
    if (showDestination && destination === "folder") {
      try {
        directoryHandle = await window.showDirectoryPicker({ mode: "readwrite" });
      } catch (err) {
        if (err && (err.name === "AbortError" || err.name === "NotAllowedError")) {
          return;
        }
        setError("Could not open the chosen folder.");
        return;
      }
    }
    cancelledRef.current = false;
    abortRef.current = new AbortController();
    setBusy(true);
    setProgress({
      done: 0,
      total: range.to - range.from + 1,
      label: format === "pdf" ? "Preparing PDF…" : `Preparing page ${range.from}…`,
    });
    try {
      if (format === "pdf") {
        await runPdfExport(range);
      } else {
        await runImageExport(range, directoryHandle);
      }
    } catch (err) {
      if (err && (err.name === "AbortError" || cancelledRef.current)) {
        if (aliveRef.current && open) {
          setBusy(false);
          setProgress(null);
          setNotice("Export cancelled");
        }
        return;
      }
      if (jobRef.current) {
        cancelExportJob(jobRef.current).catch(() => {});
        jobRef.current = null;
      }
      if (aliveRef.current && open) {
        setBusy(false);
        setProgress(null);
        setError(err?.message || "Could not export this document.");
      }
    }
  };

  const percent =
    progress && progress.total > 0
      ? Math.min(100, Math.round((progress.done / progress.total) * 100))
      : 0;

  return (
    <Dialog
      open={open}
      title="Export"
      onClose={handleDialogClose}
      width={560}
      footer={
        <>
          <button
            type="button"
            className={styles.footerCancel}
            onClick={handleCancelButton}
          >
            Cancel
          </button>
          <button
            type="button"
            className={styles.footerPrimary}
            onClick={handleExport}
            disabled={busy || Boolean(sourceBusy)}
          >
            {busy ? "Exporting…" : "Export"}
          </button>
        </>
      }
    >
      <div className={styles.documentName}>{entry.name}</div>

      <div className={styles.section}>
        <h3 className={styles.sectionTitle}>Format</h3>
        <div className={styles.formatGrid} role="radiogroup" aria-label="Format">
          {FORMATS.map((item) => (
            <div
              key={item.id}
              className={`${styles.formatCell}${
                format === item.id ? ` ${styles.formatCellActive}` : ""
              }`}
            >
              <label className={styles.formatOption}>
                <input
                  type="radio"
                  name="export-format"
                  value={item.id}
                  checked={format === item.id}
                  disabled={busy}
                  onChange={() => {
                    setFormat(item.id);
                    setError("");
                    setNotice("");
                  }}
                  aria-describedby={`export-format-hint-${item.id}`}
                />
                <span>{item.label}</span>
              </label>
              <p
                id={`export-format-hint-${item.id}`}
                className={styles.optionHint}
              >
                {item.hint}
              </p>
            </div>
          ))}
        </div>
      </div>

      <fieldset className={styles.fieldset} disabled={busy}>
        <legend className={styles.sectionTitle}>Pages</legend>
        <label className={styles.radioRow}>
          <input
            type="radio"
            name="export-pages"
            value="all"
            checked={rangeMode === "all"}
            onChange={() => setRangeMode("all")}
          />
          <span>Whole document</span>
          <span className={styles.radioMeta}>
            {total > 0 ? `${total} ${total === 1 ? "page" : "pages"}` : ""}
          </span>
        </label>
        {page > 0 && (
          <label className={styles.radioRow}>
            <input
              type="radio"
              name="export-pages"
              value="current"
              checked={rangeMode === "current"}
              onChange={() => setRangeMode("current")}
            />
            <span>Current page</span>
            <span className={styles.radioMeta}>
              Page {currentPage}
              {total > 0 ? ` of ${total}` : ""}
            </span>
          </label>
        )}
        <label className={styles.radioRow}>
          <input
            type="radio"
            name="export-pages"
            value="range"
            checked={rangeMode === "range"}
            onChange={() => setRangeMode("range")}
          />
          <span>Page range</span>
        </label>
        <div className={styles.rangeRow}>
          <label className={styles.rangeField}>
            <span>From page</span>
            <input
              type="number"
              min="1"
              max={total || undefined}
              value={fromPage}
              disabled={busy || rangeMode !== "range"}
              onChange={(event) => setFromPage(event.target.value)}
            />
          </label>
          <label className={styles.rangeField}>
            <span>To page</span>
            <input
              type="number"
              min="1"
              max={total || undefined}
              value={toPage}
              disabled={busy || rangeMode !== "range"}
              onChange={(event) => setToPage(event.target.value)}
            />
          </label>
        </div>
      </fieldset>

      {showDestination && (
        <fieldset className={styles.fieldset} disabled={busy}>
          <legend className={styles.sectionTitle}>Destination</legend>
          <label className={styles.radioRow}>
            <input
              type="radio"
              name="export-destination"
              value="zip"
              checked={destination === "zip"}
              onChange={() => setDestination("zip")}
            />
            <span>Download one .zip file</span>
          </label>
          <label className={styles.radioRow}>
            <input
              type="radio"
              name="export-destination"
              value="folder"
              checked={destination === "folder"}
              onChange={() => setDestination("folder")}
            />
            <span>Save pages to a folder</span>
          </label>
          <p className={styles.optionHint}>
            You will choose the folder after clicking Export.
          </p>
        </fieldset>
      )}

      {busy && (
        <div className={styles.progressBlock} role="status" aria-live="polite">
          <div className={styles.progressHeader}>
            <span>{progress?.label || "Preparing export…"}</span>
            <span>{percent}%</span>
          </div>
          <div
            className={styles.progressTrack}
            role="progressbar"
            aria-label="Export progress"
            aria-valuemin={0}
            aria-valuemax={progress?.total || 1}
            aria-valuenow={progress?.done || 0}
          >
            <div
              className={styles.progressFill}
              style={{ width: `${Math.max(percent, 4)}%` }}
            />
          </div>
        </div>
      )}

      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}
      {notice && !error && !busy && (
        <div className={styles.notice} role="status">
          {notice}
        </div>
      )}

      <div className={styles.sourceSection}>
        <h3 className={styles.sectionTitle}>Source file</h3>
        <div className={styles.sourceActions}>
          {canOriginal && (
            <button
              type="button"
              className={styles.secondaryButton}
              disabled={busy || Boolean(sourceBusy)}
              onClick={() => handleSourceDownload("original")}
            >
              {sourceBusy === "original" ? "Preparing…" : originalLabel}
            </button>
          )}
          <button
            type="button"
            className={styles.secondaryButton}
            disabled={busy || Boolean(sourceBusy)}
            onClick={() => handleSourceDownload("rmdoc")}
          >
            {sourceBusy === "rmdoc" ? "Preparing…" : "Download .rmdoc"}
          </button>
        </div>
      </div>
    </Dialog>
  );
}
