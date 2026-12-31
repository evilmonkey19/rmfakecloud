import { useEffect, useRef, useState } from "react";
import { Document, Page as PdfPage } from "react-pdf";
import "./PageView.css";

const API = "/ui/api";

export default function PageView({
  doc,
  page = 1,
  width = "100%",
  className = "",
  searchQuery = "",
  searchMarks = [],
}) {
  const docId = typeof doc === "string" ? doc : doc?.id;
  const pageNumber = Number(page) || 1;
  const containerRef = useRef(null);
  const [visible, setVisible] = useState(false);
  const [containerWidth, setContainerWidth] = useState(0);
  const [state, setState] = useState({ status: "idle" });
  const [svgMarks, setSvgMarks] = useState([]);

  useEffect(() => {
    if (!docId) return;
    const el = containerRef.current;
    if (!el) return;
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setVisible(true);
          io.disconnect();
        }
      },
      { rootMargin: "300px" }
    );
    io.observe(el);
    return () => io.disconnect();
  }, [docId]);

  useEffect(() => {
    if (!visible || !docId) return;
    const el = containerRef.current;
    if (!el) return;
    const update = () => {
      const w = el.clientWidth;
      if (w > 0) setContainerWidth(w);
    };
    update();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [visible, docId]);

  useEffect(() => {
    if (!visible || !docId) return;
    let cancelled = false;
    setState({ status: "loading" });
    (async () => {
      try {
        const r = await fetch(`${API}/documents/${encodeURIComponent(docId)}/pages`);
        if (!r.ok) throw new Error("Could not load document");
        const meta = await r.json();
        const pages = meta.pages || [];
        let p = pages.find((x) => x.pageNumber === pageNumber);
        if (!p && pageNumber >= 1 && pageNumber <= pages.length) {
          p = pages[pageNumber - 1];
        }
        if (!p) throw new Error("Page not found");
        if (meta.fileType === "notebook") {
          const sr = await fetch(p.svgUrl);
          if (!sr.ok) throw new Error("Could not load page");
          const svg = await sr.text();
          if (!cancelled) {
            setState({ status: "ready", kind: "svg", svg, page: p, meta });
          }
        } else {
          const tr = await fetch(
            `${API}/documents/${encodeURIComponent(docId)}/thumbnail?page=${pageNumber}`
          );
          if (!tr.ok) throw new Error("Could not load page");
          const info = await tr.json();
          if (info.kind === "epub") {
            if (!cancelled) {
              setState({ status: "ready", kind: "epub", page: p, meta, info });
            }
            return;
          }
          let svg = "";
          if (info.hasInk && info.inkUrl) {
            const sr = await fetch(info.inkUrl);
            if (sr.ok) svg = await sr.text();
          }
          if (!cancelled) {
            setState({
              status: "ready",
              kind: "pdf",
              svg,
              page: p,
              meta,
              info,
            });
          }
        }
      } catch (err) {
        if (!cancelled) {
          setState({
            status: "error",
            error: err && err.message ? err.message : "Could not load page",
          });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [visible, docId, pageNumber]);

  useEffect(() => {
    const root = containerRef.current;
    if (!root) return undefined;
    const query = (searchQuery || "").trim();
    if (!query || state.status !== "ready" || state.kind !== "svg") {
      setSvgMarks([]);
      return undefined;
    }
    const fold = (value) =>
      String(value || "")
        .normalize("NFD")
        .replace(/[\u0300-\u036f]/g, "")
        .toLowerCase();
    const wanted = fold(query);
    let frame = 0;
    let timer = 0;
    const compute = () => {
      const svg = root.querySelector(".pageview-svg svg");
      if (!svg) {
        setSvgMarks([]);
        return;
      }
      const base = root.getBoundingClientRect();
      const rects = [];
      svg.querySelectorAll("text").forEach((node) => {
        if (!fold(node.textContent || "").includes(wanted)) return;
        const box = node.getBoundingClientRect();
        if (box.width <= 0 || box.height <= 0) return;
        rects.push({
          x: box.left - base.left,
          y: box.top - base.top,
          w: box.width,
          h: box.height,
        });
      });
      setSvgMarks(rects);
    };
    const schedule = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(compute);
    };
    schedule();
    timer = window.setTimeout(compute, 120);
    window.addEventListener("resize", schedule);
    return () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(timer);
      window.removeEventListener("resize", schedule);
    };
  }, [state, searchQuery, pageNumber]);

  const style = {
    width: typeof width === "number" ? `${width}px` : width,
  };
  const numericWidth = typeof width === "number" ? width : containerWidth || 600;

  return (
    <div
      ref={containerRef}
      className={`pageview ${className}`}
      style={style}
      data-doc-id={docId}
      data-page={pageNumber}
    >
      {(state.status === "idle" || state.status === "loading") && (
        <div className="pageview-placeholder" aria-label="Loading page" />
      )}
      {state.status === "error" && (
        <div className="pageview-error" role="alert">
          {state.error}
        </div>
      )}
      {state.status === "ready" && state.kind === "svg" && (
        <div
          className="pageview-svg"
          dangerouslySetInnerHTML={{ __html: state.svg }}
        />
      )}
      {state.status === "ready" && state.kind === "pdf" && (
        <div className="pageview-pdf">
          <Document
            file={{
              url: state.info?.payloadUrl || `${API}/documents/${encodeURIComponent(docId)}/payload`,
              withCredentials: true,
            }}
            loading={<div className="pageview-placeholder" />}
            error={
              <div className="pageview-error" role="alert">
                Could not load PDF
              </div>
            }
          >
            <PdfPage
              pageNumber={state.info?.pdfPage || state.page.pdfPage || 1}
              width={numericWidth}
              renderAnnotationLayer={false}
              renderTextLayer={false}
            />
          </Document>
          {state.svg && (
            <div
              className="pageview-overlay pageview-svg"
              dangerouslySetInnerHTML={{ __html: state.svg }}
            />
          )}
        </div>
      )}
      {state.status === "ready" && state.kind === "epub" && (
        <div className="pageview-error">
          <a href={state.info?.payloadUrl || `${API}/documents/${encodeURIComponent(docId)}/payload`}>
            Download EPUB
          </a>
        </div>
      )}
      {state.status === "ready" && state.kind === "svg" &&
        svgMarks.map((mark, index) => (
          <span
            key={`${index}-${Math.round(mark.x)}-${Math.round(mark.y)}`}
            className="pageview-search-mark"
            data-search-mark="true"
            style={{
              left: `${mark.x}px`,
              top: `${mark.y}px`,
              width: `${mark.w}px`,
              height: `${mark.h}px`,
            }}
          />
        ))}
      {state.status === "ready" && state.kind === "pdf" &&
        (searchMarks || []).map((mark, index) => (
          <span
            key={`pdf-${index}`}
            className="pageview-search-mark"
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
  );
}
