import { useCallback, useEffect, useState } from "react";
import { toast } from "react-toastify";
import apiService from "../../services/api.service";
import { useAuthState } from "../../common/useAuthContext";
import { formatDate } from "../../common/date";
import { ConfirmDialog } from "../../components/Dialog";
import UserDialog from "./UserDialog";
import styles from "../Settings.module.scss";

function initials(id) {
  return String(id || "?").slice(0, 2).toUpperCase();
}

export default function Admin() {
  const { state: { user } } = useAuthState();
  const currentId = user.UserID || user.Email || "";
  const [users, setUsers] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [dialog, setDialog] = useState(null);
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");

  const load = useCallback(async () => {
    setLoadError("");
    try {
      const data = await apiService.listUsers();
      setUsers(Array.isArray(data) ? data : []);
    } catch (error) {
      setLoadError(error.message || String(error));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  function handleSaved(action, userId) {
    setDialog(null);
    toast.success(action === "created" ? `User ${userId} created` : "User updated");
    load();
  }

  async function confirmDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    setDeleteError("");
    try {
      await apiService.deleteuser(deleteTarget.userid);
      toast.success(`User ${deleteTarget.userid} deleted`);
      setDeleteTarget(null);
      load();
    } catch (error) {
      setDeleteError(error.message || String(error));
    } finally {
      setDeleting(false);
    }
  }

  return (
    <section className={styles.page}>
      <div className={styles.pageHeader}>
        <div>
          <h1 className={styles.title}>Users</h1>
          <p className={styles.subtitle}>
            Manage the accounts that can sign in to this reMarkable cloud.
          </p>
        </div>
        <div className={styles.headerActions}>
          <button
            type="button"
            className={styles.primaryButton}
            onClick={() => setDialog({ mode: "create" })}
          >
            Add user
          </button>
        </div>
      </div>

      <div className={styles.section}>
        {loading ? (
          <div className={`${styles.card} ${styles.loadingBox}`} role="status">
            Loading users…
          </div>
        ) : loadError ? (
          <div className={styles.errorAlert} role="alert">
            <div>Could not load users: {loadError}</div>
            <button
              type="button"
              className={`${styles.secondaryButton} ${styles.smallButton}`}
              style={{ marginTop: 10 }}
              onClick={load}
            >
              Retry
            </button>
          </div>
        ) : users.length === 0 ? (
          <div className={styles.empty}>No users</div>
        ) : (
          <div className={`${styles.card} ${styles.list}`}>
            {users.map((u) => {
              const isSelf = u.userid === currentId;
              return (
                <div className={styles.row} key={u.userid} data-userid={u.userid}>
                  <div className={styles.userCell}>
                    <span className={styles.avatar} aria-hidden="true">
                      {initials(u.userid)}
                    </span>
                  </div>
                  <div className={styles.rowMain}>
                    <div className={styles.rowTitle}>
                      {u.userid}
                      {isSelf ? <span className={styles.badge}>You</span> : null}
                      <span className={styles.badge}>{u.isAdmin ? "Admin" : "User"}</span>
                    </div>
                    <div className={styles.rowMeta}>
                      {u.email} · Created {formatDate(u.CreatedAt)}
                    </div>
                  </div>
                  <div className={styles.rowActions}>
                    <button
                      type="button"
                      className={`${styles.secondaryButton} ${styles.smallButton}`}
                      onClick={() => setDialog({ mode: "edit", user: u })}
                    >
                      Edit
                    </button>
                    {isSelf ? null : (
                      <button
                        type="button"
                        className={`${styles.dangerTextButton} ${styles.smallButton}`}
                        onClick={() => {
                          setDeleteError("");
                          setDeleteTarget(u);
                        }}
                      >
                        Delete
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {dialog ? (
        <UserDialog
          mode={dialog.mode}
          user={dialog.user}
          onClose={() => setDialog(null)}
          onSaved={handleSaved}
        />
      ) : null}

      {deleteTarget ? (
        <ConfirmDialog
          open
          title="Delete user?"
          message={
            deleteError
              ? `Could not delete ${deleteTarget.userid}: ${deleteError}`
              : `Delete user “${deleteTarget.userid}”? Their account and files will be removed.`
          }
          confirmLabel="Delete user"
          onConfirm={confirmDelete}
          onCancel={() => {
            setDeleteError("");
            setDeleteTarget(null);
          }}
          busy={deleting}
        />
      ) : null}
    </section>
  );
}
