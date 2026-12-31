import { useEffect, useRef, useState } from "react";
import { Link, NavLink, useHistory, useLocation } from "react-router-dom";
import { toast } from "react-toastify";

import ScreenShareInvite from "./ScreenShareInvite";

import apiService from "../services/api.service";
import { logout } from "../common/actions";
import { useAuthState } from "../common/useAuthContext";
import { usePasscodeResets } from "./PasscodeResets";
import {
  ChevronDownIcon,
  CloseIcon,
  EbookIcon,
  FavoriteIcon,
  FolderPlusIcon,
  ImportIcon,
  MenuIcon,
  MyFilesIcon,
  NotebookIcon,
  NotebookPlusIcon,
  PdfIcon,
  QuickSheetsIcon,
  SearchIcon,
  TagIcon,
  TrashIcon,
} from "./icons";
import styles from "./AppShell.module.scss";

function myFilesActive(pathname) {
  return (
    pathname === "/" ||
    pathname.startsWith("/folder/") ||
    pathname.startsWith("/doc/") ||
    pathname.startsWith("/documents")
  );
}

function AccountMenu({ onNavigate, variant }) {
  const { state, dispatch } = useAuthState();
  const { resets } = usePasscodeResets();
  const history = useHistory();
  const [open, setOpen] = useState(false);
  const [compact, setCompact] = useState(
    () => typeof window !== "undefined" && window.matchMedia("(max-width: 700px)").matches
  );
  const rootRef = useRef(null);
  const buttonRef = useRef(null);
  const user = state.user;
  const pendingResets = resets.length;
  const resetAnnouncement =
    pendingResets === 1
      ? "1 passcode reset request"
      : `${pendingResets} passcode reset requests`;
  const isAdmin = Boolean(user && user.Roles && user.Roles.includes("Admin"));
  const userId = (user && (user.UserID || user.Email)) || "";
  const initials = String(userId).slice(0, 2).toUpperCase() || "?";

  useEffect(() => {
    const media = window.matchMedia("(max-width: 700px)");
    const update = () => setCompact(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event) => {
      if (rootRef.current && !rootRef.current.contains(event.target)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const go = () => {
    setOpen(false);
    onNavigate?.();
  };

  const handleLogout = async () => {
    setOpen(false);
    onNavigate?.();
    await logout(dispatch);
    history.push("/login");
  };

  return (
    <div
      className={`${styles.account}${variant === "top" ? ` ${styles.accountTop}` : ""}`}
      ref={rootRef}
    >
      <button
        type="button"
        ref={buttonRef}
        className={styles.accountButton}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={
          pendingResets > 0
            ? `Account menu, ${resetAnnouncement}`
            : compact
              ? "Account"
              : "Account menu"
        }
        onClick={() => setOpen((value) => !value)}
      >
        <span className={styles.avatarWrap} aria-hidden="true">
          <span className={styles.avatar}>{initials}</span>
          {pendingResets > 0 && (
            <span className={styles.badge}>{pendingResets}</span>
          )}
        </span>
        <span className={styles.accountName}>{userId}</span>
        <ChevronDownIcon size={18} />
      </button>
      <span className={styles.srOnly} role="status" aria-live="polite">
        {pendingResets > 0 ? resetAnnouncement : ""}
      </span>
      {open && (
        <div className={styles.accountMenu} role="menu" aria-label="Account">
          {pendingResets > 0 && (
            <div className={styles.menuNotice}>
              <span className={styles.noticeDot} aria-hidden="true" />
              {resetAnnouncement}
            </div>
          )}
          <Link className={styles.menuItem} role="menuitem" to="/screenshare" onClick={go}>
            Screen Share
          </Link>
          <Link className={styles.menuItem} role="menuitem" to="/connect" onClick={go}>
            Connect a device
          </Link>
          <Link className={styles.menuItem} role="menuitem" to="/integrations" onClick={go}>
            Integrations
          </Link>
          <Link className={styles.menuItem} role="menuitem" to="/profile" onClick={go}>
            Profile
          </Link>
          {isAdmin && (
            <Link className={styles.menuItem} role="menuitem" to="/admin" onClick={go}>
              Admin
            </Link>
          )}
          <div className={styles.menuDivider} role="separator" />
          <button
            type="button"
            className={styles.menuItem}
            role="menuitem"
            onClick={handleLogout}
          >
            Log out
          </button>
        </div>
      )}
    </div>
  );
}

function NewFolderDialog({ open, onClose }) {
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const inputRef = useRef(null);

  useEffect(() => {
    if (!open) return undefined;
    const onKeyDown = (event) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKeyDown);
    const focusId = window.setTimeout(() => inputRef.current?.focus(), 0);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
      window.clearTimeout(focusId);
    };
  }, [open, onClose]);

  useEffect(() => {
    if (!open) {
      setName("");
      setBusy(false);
    }
  }, [open]);

  if (!open) return null;

  const submit = async (event) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    try {
      await apiService.createFolder({ name: trimmed, parentId: "" });
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success(`Created ${trimmed}`);
      onClose();
    } catch (error) {
      toast.error(`Could not create folder: ${error.message || error}`);
      setBusy(false);
    }
  };

  return (
    <div
      className={styles.dialogOverlay}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        className={styles.dialog}
        role="dialog"
        aria-modal="true"
        aria-labelledby="new-folder-title"
      >
        <h2 id="new-folder-title" className={styles.dialogTitle}>
          New folder
        </h2>
        <form onSubmit={submit}>
          <label className={styles.dialogLabel} htmlFor="new-folder-name">
            Folder name
          </label>
          <input
            id="new-folder-name"
            ref={inputRef}
            className={styles.textInput}
            type="text"
            value={name}
            onChange={(event) => setName(event.target.value)}
            autoComplete="off"
          />
          <div className={styles.dialogActions}>
            <button type="button" className={styles.textButton} onClick={onClose}>
              Cancel
            </button>
            <button
              type="submit"
              className={styles.primaryButton}
              disabled={!name.trim() || busy}
            >
              Create
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

function TopBar({ onMenu, menuOpen, onNavigate }) {
  const history = useHistory();
  const fileInputRef = useRef(null);
  const [folderDialogOpen, setFolderDialogOpen] = useState(false);
  const [uploading, setUploading] = useState(false);

  const handleImport = async (event) => {
    const files = Array.from(event.target.files || []);
    event.target.value = "";
    if (!files.length) return;
    setUploading(true);
    try {
      await apiService.upload("root", files);
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success(files.length === 1 ? `Imported ${files[0].name}` : `Imported ${files.length} files`);
    } catch (error) {
      if (error.status === 409 && error.docId) {
        if (window.confirm(`${error.message}\n\nOverwrite?`)) {
          try {
            await apiService.deleteDocument(error.docId);
            await apiService.upload("root", files);
            window.dispatchEvent(new CustomEvent("rm-library-changed"));
          } catch (retryError) {
            toast.error(`Import failed: ${retryError.message || retryError}`);
          }
        }
      } else {
        toast.error(`Import failed: ${error.message || error}`);
      }
    } finally {
      setUploading(false);
    }
  };

  return (
    <header className={styles.topBar}>
      <button
        type="button"
        className={styles.menuButton}
        aria-label="Menu"
        aria-expanded={menuOpen}
        aria-controls="app-sidebar"
        onClick={onMenu}
      >
        <MenuIcon size={24} />
      </button>

      <div className={styles.topActions}>
        <button type="button" className={styles.topAction} disabled>
          <NotebookPlusIcon />
          <span className={styles.actionLabel}>Notebook</span>
        </button>
        <button
          type="button"
          className={styles.topAction}
          onClick={() => setFolderDialogOpen(true)}
        >
          <FolderPlusIcon />
          <span className={styles.actionLabel}>Folder</span>
        </button>
        <button type="button" className={styles.topAction} disabled>
          <QuickSheetsIcon />
          <span className={styles.actionLabel}>Quick sheets</span>
        </button>
        <button
          type="button"
          className={styles.topAction}
          onClick={() => fileInputRef.current?.click()}
          disabled={uploading}
        >
          <ImportIcon />
          <span className={styles.actionLabel}>Import</span>
        </button>
        <input
          ref={fileInputRef}
          type="file"
          multiple
          accept=".pdf,.epub,.rmdoc,.zip,application/pdf,application/epub+zip"
          onChange={handleImport}
          className={styles.fileInput}
          aria-label="Import files"
          tabIndex={-1}
        />
      </div>

      <div className={styles.topAccount}>
        <AccountMenu onNavigate={onNavigate} variant="top" />
      </div>

      <button
        type="button"
        className={styles.searchButton}
        aria-label="Search"
        onClick={() => history.push("/search")}
      >
        <SearchIcon size={24} />
      </button>

      <NewFolderDialog
        open={folderDialogOpen}
        onClose={() => setFolderDialogOpen(false)}
      />
    </header>
  );
}

export default function AppShell({ children }) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const location = useLocation();
  const closeDrawer = () => setDrawerOpen(false);

  useEffect(() => {
    setDrawerOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!drawerOpen) return undefined;
    const onKeyDown = (event) => {
      if (event.key === "Escape") setDrawerOpen(false);
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [drawerOpen]);

  return (
    <div className={styles.shell}>
      <aside
        id="app-sidebar"
        className={`${styles.sidebar}${drawerOpen ? ` ${styles.sidebarOpen}` : ""}`}
        aria-label="Main navigation"
      >
        <div className={styles.sidebarHead}>
          <Link
            to="/"
            className={`${styles.navRow} ${styles.primaryRow}${
              myFilesActive(location.pathname) ? ` ${styles.navRowActive}` : ""
            }`}
            onClick={closeDrawer}
          >
            <MyFilesIcon size={24} />
            <span className={styles.navLabelStrong}>My files</span>
          </Link>
          <button
            type="button"
            className={styles.drawerClose}
            aria-label="Close menu"
            onClick={closeDrawer}
          >
            <CloseIcon />
          </button>
        </div>

        <div className={styles.filterLabel}>Filter by</div>

        <nav className={styles.filterNav} aria-label="Filter by">
          <NavLink
            to="/filter/notebooks"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <NotebookIcon size={24} />
            <span>Notebooks</span>
          </NavLink>
          <NavLink
            to="/filter/pdfs"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <PdfIcon size={24} />
            <span>PDFs</span>
          </NavLink>
          <NavLink
            to="/filter/ebooks"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <EbookIcon size={24} />
            <span>Ebooks</span>
          </NavLink>
          <NavLink
            to="/filter/favorites"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <FavoriteIcon size={24} />
            <span>Favorites</span>
          </NavLink>
          <NavLink
            to="/tags"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <TagIcon size={24} />
            <span>Tags</span>
          </NavLink>
        </nav>

        <div className={styles.sidebarBottom}>
          <NavLink
            to="/trash"
            className={styles.navRow}
            activeClassName={styles.navRowActive}
            onClick={closeDrawer}
          >
            <TrashIcon size={24} />
            <span>Trash</span>
          </NavLink>
        </div>
      </aside>

      {drawerOpen && (
        <div
          className={styles.drawerOverlay}
          aria-hidden="true"
          onClick={closeDrawer}
        />
      )}

      <div className={styles.main}>
        <TopBar onMenu={() => setDrawerOpen((value) => !value)} menuOpen={drawerOpen} onNavigate={closeDrawer} />
        <main id="main-content" className={styles.content}>
          {children}
        </main>
      </div>
      <ScreenShareInvite />
    </div>
  );
}
