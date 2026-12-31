import { useLibrary } from "../library/store";
import { useOrganize } from "../library/organize";
import {
  DuplicateIcon,
  EditIcon,
  ExportIcon,
  FavoriteIcon,
  MoveIcon,
  StarFilledIcon,
  TagIcon,
  TrashIcon,
} from "./icons";
import styles from "./Organize.module.scss";

function BarAction({ label, icon, onClick, disabled, title }) {
  return (
    <button
      type="button"
      className={styles.barAction}
      onClick={onClick}
      disabled={disabled}
      title={title}
      aria-label={label}
    >
      <span className={styles.barIcon} aria-hidden="true">
        {icon}
      </span>
      <span className={styles.barLabel}>{label}</span>
    </button>
  );
}

export default function SelectionBar() {
  const { selectedIds, byId, clearSelection } = useLibrary();
  const organize = useOrganize();
  const items = selectedIds.map((id) => byId.get(id)).filter(Boolean);
  const count = items.length || selectedIds.length;
  if (!count) return null;
  const allPinned = items.length > 0 && items.every((entry) => entry.pinned);
  const single = count === 1;
  const singleDoc = single && items[0] && items[0].type !== "folder";
  const favoriteLabel = allPinned ? "Remove from Favorites" : "Favorite";

  return (
    <header className={styles.selectionBar} role="toolbar" aria-label="Selection actions">
      <div className={styles.selectionStart}>
        <button type="button" className={styles.closeButton} onClick={clearSelection}>
          Close
        </button>
        <span className={styles.selectionCount} aria-live="polite">
          {count} selected
        </span>
      </div>
      <div className={styles.selectionActions}>
        <BarAction
          label={favoriteLabel}
          icon={
            allPinned ? (
              <StarFilledIcon width={24} height={24} />
            ) : (
              <FavoriteIcon width={24} height={24} />
            )
          }
          onClick={() => organize.toggleFavorite(selectedIds)}
        />
        <BarAction
          label="Rename"
          icon={<EditIcon width={24} height={24} />}
          disabled={!single}
          title={!single ? "Select one item to rename" : undefined}
          onClick={() => single && organize.openRename(selectedIds[0])}
        />
        <BarAction
          label="Move"
          icon={<MoveIcon width={24} height={24} />}
          onClick={() => organize.openMove(selectedIds)}
        />
        <BarAction
          label="Duplicate"
          icon={<DuplicateIcon width={24} height={24} />}
          onClick={() => organize.duplicateItems(selectedIds)}
        />
        <BarAction
          label="Tag"
          icon={<TagIcon width={24} height={24} />}
          onClick={() => organize.openTag(selectedIds)}
        />
        <BarAction
          label="Export"
          icon={<ExportIcon width={24} height={24} />}
          disabled={!singleDoc}
          title={!singleDoc ? "Select one document to export" : undefined}
          onClick={() => singleDoc && organize.openExport(items[0])}
        />
        <span className={styles.actionDivider} aria-hidden="true" />
        <BarAction
          label="Move to trash"
          icon={<TrashIcon width={24} height={24} />}
          onClick={() => organize.trashItems(selectedIds)}
        />
      </div>
    </header>
  );
}
