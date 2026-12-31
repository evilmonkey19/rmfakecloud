import { useEffect, useRef, useState } from "react";
import { pdfjs } from "react-pdf";

import styles from "./Library.module.scss";

const API = "/ui/api";
const PDF_THUMB_WIDTH = 480;
const pdfDocs = new Map();
const pdfThumbs = new Map();

function thumbUrl(entry, page, pageId) {
  const version = entry.thumbnailVersion
    ? `&v=${encodeURIComponent(entry.thumbnailVersion)}`
    : "";
  const pageParam = pageId ? encodeURIComponent(pageId) : page;
  return `${API}/documents/${encodeURIComponent(entry.id)}/thumbnail?page=${pageParam}${version}`;
}

function loadPdfDocument(url) {
  let promise = pdfDocs.get(url);
  if (!promise) {
    const task = pdfjs.getDocument({ url, withCredentials: true });
    promise = task.promise.catch((error) => {
      pdfDocs.delete(url);
      throw error;
    });
    pdfDocs.set(url, promise);
  }
  return promise;
}

// Render a PDF page once into an image. Loading is deliberately not cancelled
// when a card unmounts (sorting/filtering), so pdf.js never aborts a worker.
function renderPdfPage(url, pageNumber) {
  const key = `${url}|${pageNumber}`;
  let promise = pdfThumbs.get(key);
  if (!promise) {
    promise = (async () => {
      const doc = await loadPdfDocument(url);
      const page = await doc.getPage(pageNumber);
      const base = page.getViewport({ scale: 1 });
      const viewport = page.getViewport({ scale: PDF_THUMB_WIDTH / base.width });
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.ceil(viewport.width));
      canvas.height = Math.max(1, Math.ceil(viewport.height));
      const canvasContext = canvas.getContext("2d", { alpha: false });
      const task = page.render({ canvas, canvasContext, viewport });
      await task.promise;
      const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.93));
      if (blob) return URL.createObjectURL(blob);
      return canvas.toDataURL("image/jpeg", 0.93);
    })();
    pdfThumbs.set(key, promise);
    promise.catch(() => pdfThumbs.delete(key));
  }
  return promise;
}

export default function Thumbnail({ entry, page, pageId = "" }) {
  const { type, lastOpenedPage = 0, pageCount = 0 } = entry;
  const isNotebook = type === "notebook";
  const requestedPage = page
    ? Math.max(1, Number(page))
    : type === "pdf"
      ? Math.min(Math.max(lastOpenedPage + 1, 1), Math.max(pageCount, 1))
      : 1;
  const [info, setInfo] = useState(null);
  const [failed, setFailed] = useState(false);
  const [inkSvg, setInkSvg] = useState("");
  const [imgSrc, setImgSrc] = useState("");
  const wrapRef = useRef(null);

  useEffect(() => {
    setInfo(null);
    setFailed(false);
    setInkSvg("");
    setImgSrc("");
    if (isNotebook) return undefined;
    let cancelled = false;
    fetch(thumbUrl(entry, requestedPage, pageId), { credentials: "same-origin" })
      .then(async (response) => {
        if (!response.ok) throw new Error("thumbnail unavailable");
        return response.json();
      })
      .then((data) => {
        if (!cancelled) setInfo(data);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [entry.id, type, requestedPage, isNotebook, entry.thumbnailVersion, pageId]);

  useEffect(() => {
    if (!info || !info.hasInk || !info.inkUrl) return undefined;
    let cancelled = false;
    fetch(info.inkUrl, { credentials: "same-origin" })
      .then((response) => (response.ok ? response.text() : ""))
      .then((svg) => {
        if (!cancelled) setInkSvg(svg);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [info]);

  useEffect(() => {
    if (!info || info.kind !== "pdf" || !info.payloadUrl) return undefined;
    let cancelled = false;
    renderPdfPage(info.payloadUrl, info.pdfPage || requestedPage || 1)
      .then((src) => {
        if (!cancelled) setImgSrc(src);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [info, requestedPage]);

  if (isNotebook) {
    if (failed) {
      return (
        <div ref={wrapRef} className={`${styles.thumb} ${styles.thumbBlank}`} aria-hidden="true" />
      );
    }
    return (
      <div ref={wrapRef} className={styles.thumb}>
        <img
          src={thumbUrl(entry, requestedPage, pageId)}
          alt=""
          draggable="false"
          loading="lazy"
          onError={() => setFailed(true)}
        />
      </div>
    );
  }

  const isNote = info && info.kind === "note";
  return (
    <div ref={wrapRef} className={styles.thumb} aria-hidden="true">
      {imgSrc && <img src={imgSrc} alt="" draggable="false" />}
      {(!imgSrc || isNote) && <div className={styles.thumbBlank} />}
      {(imgSrc || isNote) && inkSvg && (
        <div
          className={styles.thumbInk}
          dangerouslySetInnerHTML={{ __html: inkSvg }}
        />
      )}
    </div>
  );
}
