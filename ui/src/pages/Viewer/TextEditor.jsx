import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import styles from "./TextEditor.module.scss";

const API = "/ui/api";
const pendingPageSaves = new Map();
const PAGE_W = 1404;
const DEFAULT_FRAME = { x: 0, y: 0, width: PAGE_W, height: 1872 };
const TEXT_OFFSET_X = 103;
const TEXT_OFFSET_Y = 37;
const TEXT_BASELINE_NUDGE = 2.4;

const BODY_BASELINE = 28.5;
const HEADING_BASELINE = 50.5;

const STYLE_ITEMS = [
  { label: "Title", code: 2, match: (s) => s === 2 },
  { label: "Subheading", code: 3, match: (s) => s === 3 },
  { label: "Body", code: 1, match: (s) => s === 1 || s === 0 },
  { label: "Bulleted list", code: 4, match: (s) => s === 4 || s === 5 },
  { label: "Check list", code: 6, match: (s) => s === 6 || s === 7 },
];

function cloneModel(paras) {
  return paras.map((p) => ({
    style: Number(p.style) || 1,
    runs: (p.runs || []).map((r) => ({
      text: r.text || "",
      bold: !!r.bold,
      italic: !!r.italic,
    })),
  }));
}

function normalizeParagraphs(paras) {
  const list = Array.isArray(paras) && paras.length > 0 ? paras : [{ style: 1, runs: [] }];
  return cloneModel(list);
}

function paragraphText(p) {
  return (p.runs || []).map((r) => r.text || "").join("");
}

function makeParagraphDiv(p, index) {
  const div = document.createElement("div");
  div.className = styles.paragraph;
  div.dataset.para = String(index);
  div.dataset.style = String(Number(p.style) || 1);
  const runs = (p.runs || []).filter((r) => r && r.text);
  if (runs.length === 0) {
    const br = document.createElement("br");
    div.appendChild(br);
    return div;
  }
  for (const run of runs) {
    const span = document.createElement("span");
    if (run.bold) span.dataset.bold = "true";
    if (run.italic) span.dataset.italic = "true";
    span.textContent = run.text;
    div.appendChild(span);
  }
  return div;
}

function renderModelTo(flow, paras) {
  if (!flow) return;
  flow.replaceChildren();
  const frag = document.createDocumentFragment();
  paras.forEach((p, i) => frag.appendChild(makeParagraphDiv(p, i)));
  flow.appendChild(frag);
}

function appendRun(runs, text, bold, italic) {
  if (!text) return;
  const last = runs[runs.length - 1];
  if (last && last.bold === bold && last.italic === italic) {
    last.text += text;
  } else {
    runs.push({ text, bold, italic });
  }
}

function walkExtract(node, bold, italic, runs) {
  for (const child of node.childNodes) {
    if (child.nodeType === Node.TEXT_NODE) {
      const text = (child.nodeValue || "").replace(/\u200b/g, "");
      appendRun(runs, text, bold, italic);
      continue;
    }
    if (child.nodeType !== Node.ELEMENT_NODE) continue;
    const tag = child.tagName;
    if (tag === "BR") continue;
    let b = bold;
    let i = italic;
    if (child.dataset) {
      if (child.dataset.bold === "true") b = true;
      if (child.dataset.italic === "true") i = true;
    }
    if (tag === "B" || tag === "STRONG") b = true;
    if (tag === "I" || tag === "EM") i = true;
    if (child.style) {
      const fw = child.style.fontWeight;
      if (fw) {
        if (fw === "bold" || fw === "bolder" || parseInt(fw, 10) >= 600) b = true;
        else if (fw === "normal" || parseInt(fw, 10) <= 400) b = bold && !child.dataset?.bold;
      }
      if (child.style.fontStyle === "italic") i = true;
      else if (child.style.fontStyle === "normal") i = italic && !child.dataset?.italic;
    }
    walkExtract(child, b, i, runs);
  }
}

function extractModel(flow) {
  if (!flow) return [{ style: 1, runs: [] }];
  const out = [];
  for (const child of flow.childNodes) {
    let para = null;
    if (child.nodeType === Node.ELEMENT_NODE && child.dataset && child.dataset.para != null) {
      para = child;
    } else if (child.nodeType === Node.TEXT_NODE && (child.nodeValue || "").trim() !== "") {
      // Stray text created by a browser deletion across paragraphs; keep it.
      const div = document.createElement("div");
      div.dataset.style = "1";
      div.appendChild(child.cloneNode(true));
      para = div;
      out.push({
        style: 1,
        runs: [{ text: child.nodeValue, bold: false, italic: false }],
      });
      continue;
    }
    if (!para) continue;
    const runs = [];
    walkExtract(para, false, false, runs);
    out.push({
      style: Number(para.dataset.style) || 1,
      runs: runs.filter((r) => r.text !== ""),
    });
  }
  if (out.length === 0) return [{ style: 1, runs: [] }];
  return out;
}

function closestPara(node, flow) {
  let el = node;
  if (el && el.nodeType === Node.TEXT_NODE) el = el.parentNode;
  if (!el || !flow || !flow.contains(el)) return null;
  if (el.nodeType !== Node.ELEMENT_NODE) return null;
  return el.closest ? el.closest("[data-para]") : null;
}

function offsetInPara(para, node, offset) {
  try {
    const range = document.createRange();
    range.selectNodeContents(para);
    range.setEnd(node, offset);
    return range.toString().length;
  } catch (err) {
    return 0;
  }
}

function selectionOffsets(flow) {
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0 || !flow) return null;
  const range = sel.getRangeAt(0);
  const sp = closestPara(range.startContainer, flow);
  const ep = closestPara(range.endContainer, flow);
  if (!sp || !ep) return null;
  return {
    startPara: Number(sp.dataset.para),
    startOff: offsetInPara(sp, range.startContainer, range.startOffset),
    endPara: Number(ep.dataset.para),
    endOff: offsetInPara(ep, range.endContainer, range.endOffset),
    collapsed: range.collapsed,
  };
}

function positionInPara(para, offset) {
  const walker = document.createTreeWalker(para, NodeFilter.SHOW_TEXT);
  let remaining = Math.max(0, offset);
  let node = walker.nextNode();
  let last = null;
  while (node) {
    const len = (node.nodeValue || "").length;
    if (remaining <= len) return [node, remaining];
    remaining -= len;
    last = node;
    node = walker.nextNode();
  }
  if (last) return [last, (last.nodeValue || "").length];
  return [para, 0];
}

function restoreSelection(flow, info) {
  if (!flow || !info) return;
  const paras = flow.querySelectorAll("[data-para]");
  if (paras.length === 0) return;
  const clampIdx = (i) => Math.min(Math.max(0, i), paras.length - 1);
  const sp = paras[clampIdx(info.startPara)];
  const ep = paras[clampIdx(info.endPara)];
  if (!sp || !ep) return;
  const [sn, so] = positionInPara(sp, info.startOff);
  const [en, eo] = positionInPara(ep, info.endOff);
  const range = document.createRange();
  try {
    range.setStart(sn, so);
    range.setEnd(en, eo);
  } catch (err) {
    return;
  }
  const sel = window.getSelection();
  if (!sel) return;
  sel.removeAllRanges();
  sel.addRange(range);
  flow.focus({ preventScroll: true });
}

function matchingParagraphIndex(previousParas, paras, targetIndex) {
  const text = paragraphText(previousParas[targetIndex] || { runs: [] });
  let best = -1;
  for (let i = 0; i < paras.length; i++) {
    if (paragraphText(paras[i]) !== text) continue;
    if (best < 0 || Math.abs(i - targetIndex) < Math.abs(best - targetIndex)) best = i;
  }
  if (best >= 0) return best;
  return Math.min(Math.max(0, targetIndex), paras.length - 1);
}

function replaceRangeInModel(paras, start, end, replacement) {
  // Replacement text may contain newlines; it becomes new paragraphs.
  const lines = String(replacement).replace(/\r\n?/g, "\n").split("\n");
  const startP = paras[start.startPara] || { style: 1, runs: [] };
  const endP = paras[end.endPara] || startP;
  const sliceRuns = (p, from, to) => {
    const out = [];
    let pos = 0;
    for (const r of p.runs || []) {
      const text = r.text || "";
      const rs = pos;
      const re = pos + text.length;
      const a = Math.max(from, rs);
      const b = Math.min(to, re);
      if (b > a) {
        out.push({
          text: text.slice(a - rs, b - rs),
          bold: !!r.bold,
          italic: !!r.italic,
        });
      }
      pos = re;
    }
    return out;
  };
  const before = sliceRuns(startP, 0, start.startOff);
  const after = end.endPara === start.startPara
    ? sliceRuns(startP, end.endOff, paragraphText(startP).length)
    : sliceRuns(endP, end.endOff, paragraphText(endP).length);
  const middle = start.endPara === start.startPara
    ? sliceRuns(startP, start.startOff, end.endOff)
    : [];
  void middle;

  const makeRuns = (text, template) => {
    if (!text) return [];
    const styleRun = (template && template.runs && template.runs[0]) || {};
    return [{ text, bold: !!styleRun.bold, italic: !!styleRun.italic }];
  };

  const result = [];
  for (let i = 0; i < start.startPara; i++) result.push(cloneModel([paras[i]])[0]);

  const firstRuns = before.concat(makeRuns(lines[0], startP));
  if (lines.length === 1) {
    result.push({
      style: startP.style,
      runs: firstRuns.concat(after),
    });
  } else {
    result.push({ style: startP.style, runs: firstRuns });
    for (let i = 1; i < lines.length - 1; i++) {
      const style = startP.style === 4 || startP.style === 5
        ? startP.style
        : startP.style === 6 || startP.style === 7
          ? 6
          : 1;
      result.push({ style, runs: makeRuns(lines[i], startP) });
    }
    const lastStyle = startP.style === 4 || startP.style === 5
      ? startP.style
      : startP.style === 6 || startP.style === 7
        ? 6
        : 1;
    result.push({
      style: lastStyle,
      runs: makeRuns(lines[lines.length - 1], startP).concat(after),
    });
  }
  for (let i = end.endPara + 1; i < paras.length; i++) {
    result.push(cloneModel([paras[i]])[0]);
  }
  return result;
}

export default function TextEditor({
  docId,
  pageId,
  pageWidth,
  frame = DEFAULT_FRAME,
  focusSignal = 0,
  onReady,
  onHashChange,
  onUnsavedChanges,
}) {
  const rootRef = useRef(null);
  const pageRef = useRef(null);
  const flowRef = useRef(null);
  const modelRef = useRef([{ style: 1, runs: [] }]);
  const layoutRef = useRef({ posX: -468, posY: 234, width: 936 });
  const hashRef = useRef("");
  const editableRef = useRef(false);
  const activeRef = useRef(-1);
  const historyRef = useRef([]);
  const historyIndexRef = useRef(-1);
  const lastHistoryKindRef = useRef("");
  const lastHistoryTimeRef = useRef(0);
  const versionRef = useRef(0);
  const dirtyRef = useRef(false);
  const savingRef = useRef(false);
  const saveTimerRef = useRef(null);
  const conflictRef = useRef(false);
  const closingRef = useRef(false);
  const unsavedNotifiedRef = useRef(false);
  const firstLoadDoneRef = useRef(false);
  const refreshAfterLoadRef = useRef(false);
  const refreshNowRef = useRef(null);
  const onHashChangeRef = useRef(onHashChange);
  const onUnsavedRef = useRef(onUnsavedChanges);
  const selectionRef = useRef(null);

  onHashChangeRef.current = onHashChange;
  onUnsavedRef.current = onUnsavedChanges;

  const [loaded, setLoaded] = useState(null);
  const [activeIdx, setActiveIdx] = useState(-1);
  const [menuOpen, setMenuOpen] = useState(false);
  const [handlePos, setHandlePos] = useState({ left: 0, top: 0 });
  const [status, setStatus] = useState("idle");
  const [saveError, setSaveError] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [conflictMessage, setConflictMessage] = useState("");
  const [caret, setCaret] = useState(null);

  const scale = pageWidth / frame.width;
  const flowLeft = PAGE_W / 2 + layoutRef.current.posX + TEXT_OFFSET_X;
  const flowTop = layoutRef.current.posY + TEXT_OFFSET_Y + TEXT_BASELINE_NUDGE;
  const flowWidth = layoutRef.current.width || 936;

  const updateCaret = useCallback(() => {
    const flow = flowRef.current;
    const page = pageRef.current;
    if (!flow || !page || document.activeElement !== flow) {
      setCaret(null);
      return;
    }
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0 || !sel.isCollapsed) {
      setCaret(null);
      return;
    }
    const range = sel.getRangeAt(0);
    if (!flow.contains(range.startContainer)) {
      setCaret(null);
      return;
    }
    const rect = range.getBoundingClientRect();
    const pageRect = page.getBoundingClientRect();
    if (!rect || pageRect.width <= 0 || scale <= 0) {
      setCaret(null);
      return;
    }
    const left = (rect.left - pageRect.left) / scale;
    const top = (rect.top - pageRect.top) / scale;
    const height = Math.max(12, (rect.height || 0) / scale);
    setCaret((prev) => {
      if (
        prev &&
        Math.abs(prev.left - left) < 0.25 &&
        Math.abs(prev.top - top) < 0.25 &&
        Math.abs(prev.height - height) < 0.25
      ) {
        return prev;
      }
      return { left, top, height };
    });
  }, [scale]);

  const updateCaretSoon = useCallback(() => {
    window.requestAnimationFrame(() => updateCaret());
  }, [updateCaret]);

  const updateHandle = useCallback(() => {
    const idx = activeRef.current;
    const flow = flowRef.current;
    const root = rootRef.current;
    if (!flow || !root || idx < 0) return;
    const para = flow.querySelector(`[data-para="${idx}"]`);
    if (!para) return;
    const er = root.getBoundingClientRect();
    const pr = para.getBoundingClientRect();
    const fr = flow.getBoundingClientRect();
    if (er.width <= 0) return;
    const style = Number(para.dataset.style) || 1;
    const baseline = style === 2 ? 48.1 : BODY_BASELINE;
    const centerY = pr.top - er.top + baseline * scale - 4.425;
    const iconLeft = fr.left - er.left - 53.825;
    setHandlePos({
      left: Math.max(2, iconLeft - 8),
      top: Math.max(0, centerY - 16),
    });
  }, [scale]);

  const updateHandleSoon = useCallback(() => {
    window.requestAnimationFrame(() => updateHandle());
  }, [updateHandle]);

  const syncActiveFromSelection = useCallback(() => {
    const flow = flowRef.current;
    if (!flow) return;
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0) return;
    const node = sel.anchorNode;
    const para = closestPara(node, flow);
    if (!para) return;
    const idx = Number(para.dataset.para);
    if (!Number.isFinite(idx)) return;
    if (idx !== activeRef.current) {
      activeRef.current = idx;
      setActiveIdx(idx);
    }
    updateHandleSoon();
    updateCaretSoon();
  }, [updateHandleSoon, updateCaretSoon]);

  const recordHistory = useCallback((kind, snapshot) => {
    const now = window.performance ? window.performance.now() : Date.now();
    const hist = historyRef.current;
    let idx = historyIndexRef.current;
    const coalesce =
      kind === "type" &&
      lastHistoryKindRef.current === "type" &&
      now - lastHistoryTimeRef.current < 700 &&
      idx === hist.length - 1 &&
      idx >= 0;
    if (coalesce) {
      hist[idx] = snapshot;
    } else {
      if (idx < hist.length - 1) hist.splice(idx + 1);
      hist.push(snapshot);
      historyIndexRef.current = hist.length - 1;
    }
    lastHistoryKindRef.current = kind;
    lastHistoryTimeRef.current = now;
  }, []);

  const doSave = useCallback(async (closing = false) => {
    if (closing) closingRef.current = true;
    if (saveTimerRef.current) {
      window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    const pageKey = `${docId}:${pageId}`;
    if (savingRef.current) {
      await pendingPageSaves.get(pageKey);
      return;
    }
    if (!dirtyRef.current) return;
    savingRef.current = true;
    const task = (async () => {
      try {
        while (dirtyRef.current && !conflictRef.current) {
          const sentVersion = versionRef.current;
          const sentParas = cloneModel(modelRef.current);
          setStatus("saving");
          setSaveError("");
          try {
            const response = await fetch(
              `${API}/documents/${encodeURIComponent(docId)}/pages/${encodeURIComponent(pageId)}/text`,
              {
                method: "PUT",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                  expectedHash: hashRef.current || "",
                  paragraphs: sentParas,
                }),
              }
            );
            if (response.status === 409) {
              const body = await response.json().catch(() => ({}));
              conflictRef.current = true;
              setStatus("error");
              setConflictMessage(
                body.error ||
                  "This page has changed on the server. Reload to see the latest version."
              );
              if (!closingRef.current) setDialogOpen(true);
              break;
            }
            if (!response.ok) {
              const body = await response.json().catch(() => ({}));
              setStatus("error");
              setSaveError(body.error || "Could not save text.");
              break;
            }
            const body = await response.json();
            if (body && body.hash) {
              hashRef.current = body.hash;
              if (onHashChangeRef.current) onHashChangeRef.current(body.hash);
            }
            if (versionRef.current === sentVersion) {
              dirtyRef.current = false;
              setStatus("saved");
            }
          } catch (err) {
            setStatus("error");
            setSaveError("Could not save text. Check your connection.");
            break;
          }
        }
      } finally {
        savingRef.current = false;
        if (
          closingRef.current &&
          (dirtyRef.current || conflictRef.current) &&
          !unsavedNotifiedRef.current
        ) {
          unsavedNotifiedRef.current = true;
          const unsavedText = modelRef.current.map(paragraphText).join("\n");
          if (onUnsavedRef.current) onUnsavedRef.current(unsavedText);
        }
      }
    })();
    pendingPageSaves.set(pageKey, task);
    try {
      await task;
    } finally {
      if (pendingPageSaves.get(pageKey) === task) pendingPageSaves.delete(pageKey);
    }
  }, [docId, pageId]);

  const scheduleSave = useCallback(
    (delay = 600) => {
      if (saveTimerRef.current) window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = window.setTimeout(() => {
        saveTimerRef.current = null;
        doSave();
      }, delay);
    },
    [doSave]
  );

  const noteModelChange = useCallback(
    (kind, record = true) => {
      if (record) recordHistory(kind, cloneModel(modelRef.current));
      dirtyRef.current = true;
      versionRef.current += 1;
      setStatus("saving");
      setSaveError("");
      updateHandleSoon();
      if (conflictRef.current) {
        setDialogOpen(true);
        return;
      }
      scheduleSave(600);
    },
    [recordHistory, scheduleSave, updateHandleSoon]
  );

  const commitModel = useCallback(
    (kind) => {
      const flow = flowRef.current;
      if (!flow) return false;
      const next = extractModel(flow);
      if (JSON.stringify(next) === JSON.stringify(modelRef.current)) return false;
      modelRef.current = next;
      noteModelChange(kind, true);
      return true;
    },
    [noteModelChange]
  );

  const applyLoadedText = useCallback(
    (body, preserveSelection = false) => {
      const flow = flowRef.current;
      const previousParas = modelRef.current;
      const selection =
        preserveSelection && flow && document.activeElement === flow
          ? selectionOffsets(flow)
          : null;
      const paras = normalizeParagraphs(body.paragraphs);
      hashRef.current = body.hash || "";
      editableRef.current = !!body.editable;
      layoutRef.current = {
        posX: typeof body.posX === "number" ? body.posX : -468,
        posY: typeof body.posY === "number" ? body.posY : 234,
        width: typeof body.width === "number" && body.width > 0 ? body.width : 936,
      };
      modelRef.current = paras;
      historyRef.current = [cloneModel(paras)];
      historyIndexRef.current = 0;
      lastHistoryKindRef.current = "";
      conflictRef.current = false;
      dirtyRef.current = false;
      versionRef.current += 1;
      setStatus("idle");
      setSaveError("");

      if (preserveSelection && flow) {
        renderModelTo(flow, paras);
        if (selection) {
          const startPara = matchingParagraphIndex(
            previousParas,
            paras,
            selection.startPara
          );
          const endPara =
            selection.endPara === selection.startPara
              ? startPara
              : matchingParagraphIndex(
                  previousParas,
                  paras,
                  selection.endPara
                );
          restoreSelection(flow, { ...selection, startPara, endPara });
          syncActiveFromSelection();
        }
        updateHandleSoon();
        updateCaretSoon();
      } else {
        activeRef.current = -1;
        setActiveIdx(-1);
        setMenuOpen(false);
        setDialogOpen(false);
        setLoaded({ editable: editableRef.current, rev: Date.now() });
      }
      if (editableRef.current && onHashChangeRef.current && body.hash) {
        onHashChangeRef.current(body.hash);
      }
    },
    [syncActiveFromSelection, updateHandleSoon, updateCaretSoon]
  );

  const loadText = useCallback(async () => {
    try {
      const response = await fetch(
        `${API}/documents/${encodeURIComponent(docId)}/pages/${encodeURIComponent(pageId)}/text`,
        { cache: "no-store" }
      );
      if (!response.ok) {
        setLoaded({ editable: false });
        return;
      }
      applyLoadedText(await response.json());
    } catch (err) {
      setLoaded({ editable: false });
    }
  }, [docId, pageId, applyLoadedText]);

  // Load text when the page changes.
  useEffect(() => {
    let cancelled = false;
    closingRef.current = false;
    unsavedNotifiedRef.current = false;
    dirtyRef.current = false;
    firstLoadDoneRef.current = false;
    refreshAfterLoadRef.current = false;
    setLoaded(null);
    setStatus("idle");
    if (onReady) onReady(false);
    (async () => {
      try {
        const pendingSave = pendingPageSaves.get(`${docId}:${pageId}`);
        if (pendingSave) await pendingSave;
        if (cancelled) return;
        const response = await fetch(
          `${API}/documents/${encodeURIComponent(docId)}/pages/${encodeURIComponent(pageId)}/text`,
          { cache: "no-store" }
        );
        if (!response.ok) {
          if (!cancelled) setLoaded({ editable: false, rev: Date.now() });
          return;
        }
        const body = await response.json();
        if (!cancelled) applyLoadedText(body);
      } catch (err) {
        if (!cancelled) setLoaded({ editable: false, rev: Date.now() });
      } finally {
        if (!cancelled) {
          firstLoadDoneRef.current = true;
          if (refreshAfterLoadRef.current) {
            refreshAfterLoadRef.current = false;
            if (refreshNowRef.current) refreshNowRef.current();
          }
        }
      }
    })();
    return () => {
      cancelled = true;
      closingRef.current = true;
      if (saveTimerRef.current) {
        window.clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      if (dirtyRef.current || savingRef.current) doSave(true);
      if (onReady) onReady(false);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [docId, pageId, doSave]);

  // Show edits from another device only when nothing local is waiting to save.
  useEffect(() => {
    let cancelled = false;
    let latestRequest = 0;
    const hasUnsavedText = () =>
      dirtyRef.current ||
      savingRef.current ||
      saveTimerRef.current !== null ||
      conflictRef.current;

    const onSync = async () => {
      if (!firstLoadDoneRef.current) {
        refreshAfterLoadRef.current = true;
        return;
      }
      if (hasUnsavedText()) return;
      const request = ++latestRequest;
      const editVersion = versionRef.current;
      const isStale = () =>
        cancelled ||
        request !== latestRequest ||
        versionRef.current !== editVersion ||
        hasUnsavedText();
      try {
        const response = await fetch(
          `${API}/documents/${encodeURIComponent(docId)}/pages/${encodeURIComponent(pageId)}/text`,
          { cache: "no-store" }
        );
        if (!response.ok || isStale()) return;
        const body = await response.json();
        if (isStale() || !body.editable) return;
        if ((body.hash || "") === hashRef.current) return;
        applyLoadedText(body, true);
      } catch (err) {
        // Keep the current text when the refresh itself cannot be loaded.
      }
    };

    refreshNowRef.current = onSync;
    window.addEventListener("rm-sync", onSync);
    return () => {
      cancelled = true;
      refreshNowRef.current = null;
      window.removeEventListener("rm-sync", onSync);
    };
  }, [docId, pageId, applyLoadedText]);

  // Render the loaded model into the contenteditable flow.
  useLayoutEffect(() => {
    if (!loaded || !loaded.editable) {
      if (onReady) onReady(false);
      return;
    }
    if (flowRef.current) {
      renderModelTo(flowRef.current, modelRef.current);
      setActiveIdx(-1);
      activeRef.current = -1;
      setMenuOpen(false);
      if (onReady) onReady(true);
      updateHandle();
      updateCaretSoon();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loaded]);

  useEffect(() => {
    if (activeIdx >= 0) updateHandle();
  }, [activeIdx, pageWidth, menuOpen, status, updateHandle]);

  useEffect(() => {
    const onResize = () => {
      updateHandleSoon();
      updateCaretSoon();
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [updateHandleSoon, updateCaretSoon]);

  useEffect(() => {
    if (activeIdx >= 0) updateCaretSoon();
  }, [activeIdx, pageWidth, loaded, updateCaretSoon]);

  useEffect(() => {
    const onSel = () => syncActiveFromSelection();
    document.addEventListener("selectionchange", onSel);
    return () => document.removeEventListener("selectionchange", onSel);
  }, [syncActiveFromSelection]);

  // Focus request from the toolbar T button.
  useEffect(() => {
    if (!focusSignal || !flowRef.current || !editableRef.current) return;
    const flow = flowRef.current;
    const paras = flow.querySelectorAll("[data-para]");
    if (paras.length === 0) return;
    let idx = activeRef.current;
    if (idx < 0) idx = paras.length - 1;
    idx = Math.min(idx, paras.length - 1);
    const p = paras[idx];
    const offset = paragraphText(modelRef.current[idx] || { runs: [] }).length;
    activeRef.current = idx;
    setActiveIdx(idx);
    restoreSelection(flow, {
      startPara: idx,
      startOff: offset,
      endPara: idx,
      endOff: offset,
    });
    updateHandleSoon();
  }, [focusSignal, updateHandleSoon]);

  // Escape closes dialogs/menus.
  useEffect(() => {
    const onKey = (event) => {
      if (event.key !== "Escape") return;
      if (dialogOpen) {
        setDialogOpen(false);
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      if (menuOpen) {
        setMenuOpen(false);
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [dialogOpen, menuOpen]);

  // Close the style menu on outside pointer down.
  useEffect(() => {
    if (!menuOpen) return undefined;
    const onDown = (event) => {
      const target = event.target;
      if (target && target.closest && target.closest('[data-text-style-ui="true"]')) return;
      setMenuOpen(false);
    };
    document.addEventListener("mousedown", onDown, true);
    return () => document.removeEventListener("mousedown", onDown, true);
  }, [menuOpen]);

  const applyHistory = useCallback(
    (nextIndex) => {
      const hist = historyRef.current;
      if (nextIndex < 0 || nextIndex >= hist.length) return;
      historyIndexRef.current = nextIndex;
      const paras = cloneModel(hist[nextIndex]);
      modelRef.current = paras;
      renderModelTo(flowRef.current, paras);
      const active = Math.min(Math.max(0, activeRef.current), paras.length - 1);
      const off = paragraphText(paras[active] || { runs: [] }).length;
      restoreSelection(flowRef.current, {
        startPara: active,
        startOff: off,
        endPara: active,
        endOff: off,
      });
      lastHistoryKindRef.current = "";
      noteModelChange("history", false);
      updateHandleSoon();
    },
    [noteModelChange, updateHandleSoon]
  );

  const handleKeyDown = (event) => {
    const flow = flowRef.current;
    if (!flow) return;
    const mod = event.ctrlKey || event.metaKey;
    const key = event.key;

    if (mod && !event.altKey && (key === "z" || key === "Z")) {
      event.preventDefault();
      if (event.shiftKey) {
        applyHistory(historyIndexRef.current + 1);
      } else {
        applyHistory(historyIndexRef.current - 1);
      }
      return;
    }
    if (mod && !event.altKey && (key === "y" || key === "Y")) {
      event.preventDefault();
      applyHistory(historyIndexRef.current + 1);
      return;
    }
    if (mod && !event.altKey && (key === "b" || key === "B" || key === "i" || key === "I")) {
      event.preventDefault();
      const command = key.toLowerCase() === "b" ? "bold" : "italic";
      try {
        document.execCommand(command, false, null);
      } catch (err) {
        // ignore unsupported command
      }
      window.requestAnimationFrame(() => {
        commitModel("format");
        syncActiveFromSelection();
      });
      return;
    }
    if (event.key === "Tab") {
      event.preventDefault();
      const info = selectionOffsets(flow);
      if (!info) return;
      const paras = flow.querySelectorAll("[data-para]");
      const changed = [];
      const start = Math.min(info.startPara, info.endPara);
      const end = Math.max(info.startPara, info.endPara);
      for (let i = start; i <= end; i++) {
        const p = paras[i];
        if (!p) continue;
        const cur = Number(p.dataset.style) || 1;
        let next = cur;
        if (!event.shiftKey) {
          if (cur === 4) next = 5;
        } else {
          if (cur === 5) next = 4;
          else if (cur === 4) next = 1;
        }
        if (next !== cur) {
          p.dataset.style = String(next);
          changed.push(true);
        }
      }
      if (changed.length) {
        commitModel("style");
        updateHandleSoon();
      }
      return;
    }
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      const info = selectionOffsets(flow);
      if (!info) return;
      const paras = flow.querySelectorAll("[data-para]");
      if (info.startPara !== info.endPara || !info.collapsed) {
        const replaced = replaceRangeInModel(
          modelRef.current,
          { startPara: info.startPara, startOff: info.startOff },
          { endPara: info.endPara, endOff: info.endOff },
          "\n"
        );
        modelRef.current = replaced;
        renderModelTo(flow, replaced);
        const target = info.startPara + 1;
        restoreSelection(flow, {
          startPara: target,
          startOff: 0,
          endPara: target,
          endOff: 0,
        });
        noteModelChange("structure", true);
        syncActiveFromSelection();
        return;
      }
      const idx = info.startPara;
      const p = paras[idx];
      if (!p) return;
      const style = Number(p.dataset.style) || 1;
      const text = paragraphText(modelRef.current[idx] || { runs: [] });
      if (text.length === 0 && (style === 4 || style === 5 || style === 6 || style === 7)) {
        p.dataset.style = "1";
        commitModel("style");
        updateHandleSoon();
        return;
      }
      const currentModel = modelRef.current;
      const paraModel = currentModel[idx] || { style, runs: [] };
      const sliceRuns = (runs, from, to) => {
        const out = [];
        let pos = 0;
        for (const r of runs) {
          const t = r.text || "";
          const a = Math.max(from, pos);
          const b = Math.min(to, pos + t.length);
          if (b > a) {
            out.push({
              text: t.slice(a - pos, b - pos),
              bold: !!r.bold,
              italic: !!r.italic,
            });
          }
          pos += t.length;
        }
        return out;
      };
      const before = sliceRuns(paraModel.runs, 0, info.startOff);
      const after = sliceRuns(paraModel.runs, info.startOff, text.length);
      let newStyle = 1;
      if (style === 4 || style === 5) newStyle = style;
      else if (style === 6 || style === 7) newStyle = 6;
      const nextModel = currentModel.slice(0, idx);
      nextModel.push({ style: paraModel.style, runs: before });
      nextModel.push({ style: newStyle, runs: after });
      for (let i = idx + 1; i < currentModel.length; i++) {
        nextModel.push(cloneModel([currentModel[i]])[0]);
      }
      modelRef.current = nextModel;
      renderModelTo(flow, nextModel);
      restoreSelection(flow, {
        startPara: idx + 1,
        startOff: 0,
        endPara: idx + 1,
        endOff: 0,
      });
      noteModelChange("structure", true);
      syncActiveFromSelection();
      return;
    }
    if (event.key === "Backspace") {
      const info = selectionOffsets(flow);
      if (!info || !info.collapsed || info.startOff !== 0) return;
      const paras = flow.querySelectorAll("[data-para]");
      const p = paras[info.startPara];
      if (!p) return;
      const style = Number(p.dataset.style) || 1;
      const text = paragraphText(modelRef.current[info.startPara] || { runs: [] });
      if (info.startPara === 0) {
        if (style !== 1 && text.length === 0) {
          event.preventDefault();
          p.dataset.style = "1";
          commitModel("style");
        }
        return;
      }
      if (text.length === 0 && (style === 4 || style === 5 || style === 6 || style === 7 || style === 2 || style === 3)) {
        event.preventDefault();
        p.dataset.style = "1";
        commitModel("style");
        return;
      }
      event.preventDefault();
      const prev = paras[info.startPara - 1];
      if (!prev) return;
      const prevIdx = info.startPara - 1;
      const prevLen = paragraphText(modelRef.current[prevIdx] || { runs: [] }).length;
      const prevModel = modelRef.current[prevIdx];
      const curModel = modelRef.current[info.startPara];
      const merged = {
        style: prevModel.style,
        runs: (prevModel.runs || []).concat(curModel.runs || []),
      };
      const nextModel = modelRef.current.slice(0, prevIdx);
      nextModel.push(merged);
      for (let i = info.startPara + 1; i < modelRef.current.length; i++) {
        nextModel.push(cloneModel([modelRef.current[i]])[0]);
      }
      modelRef.current = nextModel;
      renderModelTo(flow, nextModel);
      activeRef.current = prevIdx;
      setActiveIdx(prevIdx);
      restoreSelection(flow, {
        startPara: prevIdx,
        startOff: prevLen,
        endPara: prevIdx,
        endOff: prevLen,
      });
      noteModelChange("structure", true);
      updateHandleSoon();
      return;
    }
    if (event.key === "Delete") {
      const info = selectionOffsets(flow);
      if (!info || !info.collapsed) return;
      const idx = info.startPara;
      const text = paragraphText(modelRef.current[idx] || { runs: [] });
      if (info.startOff !== text.length) return;
      if (idx >= modelRef.current.length - 1) return;
      event.preventDefault();
      const cur = modelRef.current[idx];
      const next = modelRef.current[idx + 1];
      const merged = {
        style: cur.style,
        runs: (cur.runs || []).concat(next.runs || []),
      };
      const nextModel = modelRef.current.slice(0, idx);
      nextModel.push(merged);
      for (let i = idx + 2; i < modelRef.current.length; i++) {
        nextModel.push(cloneModel([modelRef.current[i]])[0]);
      }
      modelRef.current = nextModel;
      renderModelTo(flow, nextModel);
      restoreSelection(flow, {
        startPara: idx,
        startOff: text.length,
        endPara: idx,
        endOff: text.length,
      });
      noteModelChange("structure", true);
      updateHandleSoon();
    }
  };

  const handlePaste = (event) => {
    const text = event.clipboardData
      ? event.clipboardData.getData("text/plain")
      : "";
    event.preventDefault();
    if (!text) return;
    const flow = flowRef.current;
    if (!flow) return;
    const info = selectionOffsets(flow);
    if (!info) return;
    const nextModel = replaceRangeInModel(
      modelRef.current,
      { startPara: info.startPara, startOff: info.startOff },
      { endPara: info.endPara, endOff: info.endOff },
      text
    );
    modelRef.current = nextModel;
    renderModelTo(flow, nextModel);
    const lines = text.replace(/\r\n?/g, "\n").split("\n");
    const target = info.startPara + lines.length - 1;
    const caretOff =
      lines.length === 1
        ? info.startOff + lines[0].length
        : lines[lines.length - 1].length;
    restoreSelection(flow, {
      startPara: target,
      startOff: caretOff,
      endPara: target,
      endOff: caretOff,
    });
    noteModelChange("paste", true);
    syncActiveFromSelection();
    updateHandleSoon();
  };

  const handleInput = () => {
    commitModel("type");
    syncActiveFromSelection();
    updateHandleSoon();
  };

  const handleClick = (event) => {
    const flow = flowRef.current;
    if (!flow) return;
    const target = event.target;
    const para = target && target.closest ? target.closest("[data-para]") : null;
    if (para) {
      const style = Number(para.dataset.style) || 1;
      if (style === 6 || style === 7) {
        const rect = para.getBoundingClientRect();
        const pageX = (event.clientX - rect.left) / scale;
        if (pageX >= 0 && pageX < 34) {
          event.preventDefault();
          para.dataset.style = style === 6 ? "7" : "6";
          activeRef.current = Number(para.dataset.para);
          setActiveIdx(activeRef.current);
          commitModel("style");
          updateHandleSoon();
          return;
        }
      }
    }
    window.requestAnimationFrame(() => syncActiveFromSelection());
  };

  const openStyleMenu = (event) => {
    event.preventDefault();
    event.stopPropagation();
    selectionRef.current = selectionOffsets(flowRef.current);
    if (activeRef.current < 0) {
      const flow = flowRef.current;
      const paras = flow ? flow.querySelectorAll("[data-para]") : [];
      if (paras.length > 0) {
        activeRef.current = 0;
        setActiveIdx(0);
      }
    }
    setMenuOpen((v) => !v);
  };

  const activeStyle = (() => {
    if (!flowRef.current || activeRef.current < 0) return 1;
    const p = flowRef.current.querySelector(`[data-para="${activeRef.current}"]`);
    return p ? Number(p.dataset.style) || 1 : 1;
  })();

  const applyStyle = (code) => {
    const flow = flowRef.current;
    if (!flow) return;
    const info = selectionRef.current || selectionOffsets(flow);
    const paras = flow.querySelectorAll("[data-para]");
    if (paras.length === 0) return;
    let start = activeRef.current;
    let end = activeRef.current;
    if (info) {
      start = Math.min(info.startPara, info.endPara);
      end = Math.max(info.startPara, info.endPara);
    }
    if (start < 0) start = 0;
    for (let i = start; i <= end && i < paras.length; i++) {
      const p = paras[i];
      const cur = Number(p.dataset.style) || 1;
      let next = code;
      if (code === 6 && (cur === 6 || cur === 7)) next = cur;
      if (code === 4 && (cur === 4 || cur === 5)) next = cur === 5 ? 4 : cur;
      p.dataset.style = String(next);
    }
    setMenuOpen(false);
    commitModel("style");
    const target = activeRef.current >= 0 ? activeRef.current : 0;
    if (info) {
      restoreSelection(flow, info);
      activeRef.current = target;
      setActiveIdx(target);
    } else {
      flow.focus({ preventScroll: true });
    }
    updateHandleSoon();
  };

  const reloadConflict = async () => {
    await loadText();
  };

  if (!loaded || !loaded.editable) {
    return dialogOpen ? (
      <div className={styles.backdrop} role="presentation">
        <div className={styles.dialog} role="alertdialog" aria-modal="true" aria-labelledby="page-conflict-title">
          <h2 id="page-conflict-title">This page changed</h2>
          <p>
            This page has changed on the server since you started editing.
            Reload it to see the latest version.
          </p>
          <div className={styles.dialogActions}>
            <button type="button" className={styles.dialogButton} onClick={() => setDialogOpen(false)}>
              Cancel
            </button>
            <button
              type="button"
              className={`${styles.dialogButton} ${styles.dialogPrimary}`}
              onClick={reloadConflict}
            >
              Reload
            </button>
          </div>
        </div>
      </div>
    ) : null;
  }

  const menuTop = Math.max(4, Math.min(handlePos.top - 6, frame.height * scale - 236));
  const menuLeft = Math.max(4, Math.min(handlePos.left - 188, pageWidth - 204));

  return (
    <div className={styles.editor} ref={rootRef} data-testid="text-editor">
      <div
        ref={pageRef}
        className={styles.page}
        style={{
          transform: `scale(${scale}) translate(${-frame.x}px, ${-frame.y}px)`,
        }}
      >
        <div
          ref={flowRef}
          className={styles.flow}
          contentEditable={!conflictRef.current}
          suppressContentEditableWarning
          spellCheck={false}
          role="textbox"
          aria-multiline="true"
          aria-label="Page text"
          style={{
            left: `${flowLeft}px`,
            top: `${flowTop}px`,
            width: `${flowWidth}px`,
          }}
          onInput={handleInput}
          onKeyDown={handleKeyDown}
          onPaste={handlePaste}
          onClick={handleClick}
          onFocus={() => syncActiveFromSelection()}
          onBlur={() => {
            setCaret(null);
            if (!menuOpen) updateHandle();
          }}
        />
        {caret && (
          <span
            className={styles.caret}
            aria-hidden="true"
            style={{
              left: `${caret.left}px`,
              top: `${caret.top}px`,
              height: `${caret.height}px`,
            }}
          />
        )}
      </div>

      {activeIdx >= 0 && (
        <button
          type="button"
          className={styles.handle}
          data-text-style-ui="true"
          aria-label="Text style"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          title="Text style"
          style={{ left: `${handlePos.left}px`, top: `${handlePos.top}px` }}
          onMouseDown={(event) => event.preventDefault()}
          onClick={openStyleMenu}
        >
          <svg width="17" height="17" viewBox="0 0 26 26" aria-hidden="true" focusable="false">
            <g fill="none" stroke="currentColor" strokeWidth="3.1" strokeLinecap="round">
              <path d="M2.5 4h21" />
              <path d="M2.5 13h21" />
              <path d="M2.5 22h1.2" />
              <path d="M8.5 22h15" />
            </g>
          </svg>
        </button>
      )}

      {menuOpen && activeIdx >= 0 && (
        <div
          className={styles.styleMenu}
          role="menu"
          aria-label="Text style"
          data-text-style-ui="true"
          style={{ left: `${menuLeft}px`, top: `${menuTop}px` }}
        >
          {STYLE_ITEMS.map((item) => {
            const checked = item.match(activeStyle);
            return (
              <button
                key={item.label}
                type="button"
                role="menuitemradio"
                aria-checked={checked}
                className={styles.styleItem}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => applyStyle(item.code)}
              >
                <span>{item.label}</span>
                {checked && (
                  <svg
                    className={styles.styleCheck}
                    width="14"
                    height="14"
                    viewBox="0 0 16 16"
                    aria-hidden="true"
                    focusable="false"
                  >
                    <path
                      d="M2.5 8.5l3.5 3.5 7.5-8"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                )}
              </button>
            );
          })}
        </div>
      )}

      {(status === "saving" || status === "saved" || status === "error") && (
        <div
          className={`${styles.status}${status === "error" ? ` ${styles.statusError}` : ""}`}
          role="status"
          aria-live="polite"
        >
          {status === "saving"
            ? "Saving…"
            : status === "saved"
              ? "Saved"
              : saveError || "Could not save text."}
        </div>
      )}

      {dialogOpen && (
        <div className={styles.backdrop} role="presentation">
          <div
            className={styles.dialog}
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="page-conflict-title"
            aria-describedby="page-conflict-desc"
          >
            <h2 id="page-conflict-title">This page changed</h2>
            <p id="page-conflict-desc">
              {conflictMessage ||
                "This page has changed on the server since you started editing. Reload it to see the latest version."}
            </p>
            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogButton}
                onClick={() => setDialogOpen(false)}
              >
                Cancel
              </button>
              <button
                type="button"
                className={`${styles.dialogButton} ${styles.dialogPrimary}`}
                onClick={reloadConflict}
              >
                Reload
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
