import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";

import apiservice from "../services/api.service";
import styles from "./Placeholder.module.scss";

const FILTER_TITLES = {
  notebooks: "Notebooks",
  pdfs: "PDFs",
  ebooks: "Ebooks",
  favorites: "Favorites",
};

export function Placeholder({ title, message = "This view is coming soon." }) {
  return (
    <section className={styles.page}>
      <h1 className="rm-page-title">{title}</h1>
      <p className={styles.message}>{message}</p>
    </section>
  );
}

export function FilterPlaceholder() {
  const { filter } = useParams();
  return <Placeholder title={FILTER_TITLES[filter] || "My files"} />;
}

export function TagsPlaceholder() {
  return <Placeholder title="Tags" />;
}

export function TrashPlaceholder() {
  return <Placeholder title="Trash" />;
}

export function SearchPlaceholder() {
  return <Placeholder title="Search" />;
}

function findEntry(entries, id) {
  for (const entry of entries || []) {
    if (entry.id === id) return entry;
    if (entry.children) {
      const found = findEntry(entry.children, id);
      if (found) return found;
    }
  }
  return null;
}

export function EntryPlaceholder({ kind }) {
  const { id } = useParams();
  const [name, setName] = useState("");
  const fallback = kind === "folder" ? "Folder" : "Document";

  useEffect(() => {
    let alive = true;
    setName("");
    apiservice
      .listDocument()
      .then((tree) => {
        if (!alive) return;
        const found =
          findEntry(tree?.Entries, id) || findEntry(tree?.Trash, id) || null;
        if (found?.name) setName(found.name);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [id]);

  return <Placeholder title={name || fallback} />;
}
