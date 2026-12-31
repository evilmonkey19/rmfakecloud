import JSZip from "jszip";

const API = "/ui/api";

async function responseError(res) {
  let message = res.statusText || `HTTP ${res.status}`;
  try {
    const contentType = res.headers.get("content-type") || "";
    if (contentType.includes("application/json")) {
      const body = await res.json();
      if (body && body.error) message = body.error;
    } else {
      const text = await res.text();
      if (text) message = text;
    }
  } catch (err) {
    // keep status fallback
  }
  const error = new Error(message);
  error.status = res.status;
  return error;
}

export function filenameFromDisposition(header, fallback) {
  if (!header) return fallback;
  const utf = /filename\*=UTF-8''([^;]+)/i.exec(header);
  if (utf) {
    try {
      return decodeURIComponent(utf[1].trim());
    } catch (err) {
      // ignore malformed header
    }
  }
  const quoted = /filename="([^"]+)"/i.exec(header);
  if (quoted) return quoted[1];
  const plain = /filename=([^;]+)/i.exec(header);
  if (plain) return plain[1].trim();
  return fallback;
}

function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.style.display = "none";
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 30000);
}

export async function fetchExportPage(id, { format, page, ink = false, signal } = {}) {
  const params = new URLSearchParams({ format, from: String(page), to: String(page) });
  if (ink) params.set("ink", "1");
  const res = await fetch(
    `${API}/documents/${encodeURIComponent(id)}/export?${params.toString()}`,
    { credentials: "same-origin", signal }
  );
  if (!res.ok) throw await responseError(res);
  return {
    blob: await res.blob(),
    contentType: res.headers.get("content-type") || "",
    filename: filenameFromDisposition(res.headers.get("content-disposition"), ""),
  };
}

export async function fetchExportSvgText(id, { page, ink = false, signal } = {}) {
  const params = new URLSearchParams({ format: "svg", from: String(page), to: String(page) });
  if (ink) params.set("ink", "1");
  const res = await fetch(
    `${API}/documents/${encodeURIComponent(id)}/export?${params.toString()}`,
    { credentials: "same-origin", signal }
  );
  if (!res.ok) throw await responseError(res);
  return res.text();
}

export async function downloadOriginalFile(entry) {
  const res = await fetch(
    `${API}/documents/${encodeURIComponent(entry.id)}/export?format=original`,
    { credentials: "same-origin" }
  );
  if (!res.ok) throw await responseError(res);
  const blob = await res.blob();
  const ext = entry.type === "epub" ? "epub" : "pdf";
  const fallback = `${entry.name}.${ext}`;
  const filename = filenameFromDisposition(res.headers.get("content-disposition"), fallback);
  downloadBlob(blob, filename);
  return { filename, size: blob.size };
}

export async function downloadRmDocFile(entry) {
  const res = await fetch(
    `${API}/documents/${encodeURIComponent(entry.id)}/export?format=rmdoc`,
    { credentials: "same-origin" }
  );
  if (!res.ok) throw await responseError(res);
  const blob = await res.blob();
  const filename = filenameFromDisposition(
    res.headers.get("content-disposition"),
    `${entry.name}.rmdoc`
  );
  downloadBlob(blob, filename);
  return { filename, size: blob.size };
}

export async function startPdfExportJob(id, { from, to }) {
  const params = new URLSearchParams({ format: "pdf", from: String(from), to: String(to) });
  const res = await fetch(
    `${API}/documents/${encodeURIComponent(id)}/export/jobs?${params.toString()}`,
    { method: "POST", credentials: "same-origin" }
  );
  if (!res.ok) throw await responseError(res);
  return res.json();
}

export async function getExportJob(id) {
  const res = await fetch(`${API}/export/jobs/${encodeURIComponent(id)}`, {
    credentials: "same-origin",
  });
  if (!res.ok) throw await responseError(res);
  return res.json();
}

export async function cancelExportJob(id) {
  await fetch(`${API}/export/jobs/${encodeURIComponent(id)}`, {
    method: "DELETE",
    credentials: "same-origin",
  }).catch(() => {});
}

export async function fetchExportJobFile(id) {
  const res = await fetch(`${API}/export/jobs/${encodeURIComponent(id)}/file`, {
    credentials: "same-origin",
  });
  if (!res.ok) throw await responseError(res);
  const blob = await res.blob();
  const filename = filenameFromDisposition(res.headers.get("content-disposition"), "");
  return { blob, filename };
}

export async function makeZip(files) {
  const zip = new JSZip();
  files.forEach((file) => zip.file(file.name, file.blob));
  return zip.generateAsync({ type: "blob", compression: "DEFLATE" });
}

export { downloadBlob };
