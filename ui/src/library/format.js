const TYPE_ORDER = { folder: 0, notebook: 1, pdf: 2, epub: 3 };

export function compareEntries(a, b, sort) {
  const nameCompare = () =>
    a.name.localeCompare(b.name, undefined, { sensitivity: "base" }) ||
    a.id.localeCompare(b.id);
  let result = 0;
  switch (sort.field) {
    case "name":
      return sort.direction === "asc" ? nameCompare() : -nameCompare();
    case "size":
      result = (a.size || 0) - (b.size || 0);
      break;
    case "type":
      result = (TYPE_ORDER[a.type] ?? 9) - (TYPE_ORDER[b.type] ?? 9);
      break;
    case "created":
      result = (a.created || 0) - (b.created || 0);
      break;
    case "modified":
      result = (a.modified || 0) - (b.modified || 0);
      break;
    case "opened":
    default:
      result = (a.opened || 0) - (b.opened || 0);
      break;
  }
  if (result === 0) return nameCompare();
  return sort.direction === "asc" ? result : -result;
}

export function metaText(entry) {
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
  if (entry.type === "folder") return "Folder";
  return "";
}

export function isTrashed(entry) {
  return Boolean(entry.trashed) || entry.parent === "trash";
}
