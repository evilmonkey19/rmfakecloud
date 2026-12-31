import styles from "./Organize.module.scss";

export default function UndoToast({ message, onUndo }) {
  return (
    <div className={styles.undoToast}>
      <span className={styles.undoMessage}>{message}</span>
      <button type="button" className={styles.undoButton} onClick={onUndo}>
        Undo
      </button>
    </div>
  );
}
