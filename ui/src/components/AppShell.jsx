import { useEffect, useMemo, useRef, useState } from "react";
import { Link, NavLink, useHistory, useLocation } from "react-router-dom";
import { toast } from "react-toastify";

import ScreenShareInvite from "./ScreenShareInvite";
import SelectionBar from "./SelectionBar";
import { useOrganize } from "../library/organize";
import { NewFolderDialog, NewNotebookDialog } from "./CreateDialogs";
import { ConfirmDialog } from "./Dialog";
import { ImportPanel, useImport } from "../library/import";

import apiService from "../services/api.service";
import { useLibrary } from "../library/store";
import { logout } from "../common/actions";
import { useAuthState } from "../common/useAuthContext";
import { usePasscodeResets } from "./PasscodeResets";
import {
  ChevronDownIcon,
  CloseIcon,
  EbookIcon,
  EmptyTrashIcon,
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

function nextEntryName(base, entries, parentId, type) {
  const taken = new Set(
    (entries || [])
      .filter(
        (entry) =>
          !entry.trashed &&
          entry.parent !== "trash" &&
          (entry.parent || "") === parentId &&
          entry.type === type
      )
      .map((entry) => String(entry.name || "").toLowerCase())
  );
  if (!taken.has(base.toLowerCase())) return base;
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${base} ${index}`;
    if (!taken.has(candidate.toLowerCase())) return candidate;
  }
  return base;
}

function SearchBar() {
  const history = useHistory();
  const location = useLocation();
  const params = new URLSearchParams(location.search);
  const q = params.get("q") || "";
  const [value, setValue] = useState(q);
  const inputRef = useRef(null);

  useEffect(() => {
    setValue(q);
  }, [q]);

  useEffect(() => {
    const focus = (select) => {
      inputRef.current?.focus();
      if (select) inputRef.current?.select();
    };
    const timer = window.setTimeout(() => focus(false), 0);
    const onFocus = () => focus(true);
    window.addEventListener("rm-search-focus", onFocus);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("rm-search-focus", onFocus);
    };
  }, []);

  const update = (next) => {
    setValue(next);
    const nextParams = new URLSearchParams(location.search);
    if (next) nextParams.set("q", next);
    else nextParams.delete("q");
    const search = nextParams.toString();
    history.replace({
      pathname: "/search",
      search: search ? `?${search}` : "",
      state: location.state,
    });
  };

  const close = () => {
    const from =
      location.state && typeof location.state.from === "string"
        ? location.state.from
        : "/";
    history.push(from);
  };

  return (
    <header className={styles.searchBar} role="search">
      <input
        ref={inputRef}
        className={styles.searchInput}
        type="search"
        aria-label="Search"
        autoFocus
        placeholder="Search"
        value={value}
        onChange={(event) => update(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            close();
          }
        }}
        autoComplete="off"
        spellCheck="false"
      />
      <button
        type="button"
        className={styles.searchClose}
        aria-label="Close search"
        onClick={close}
      >
        <CloseIcon size={30} />
      </button>
    </header>
  );
}

function TopBar({ onMenu, menuOpen, onNavigate }) {
  const history = useHistory();
  const location = useLocation();
  const { entries } = useLibrary();
  const fileInputRef = useRef(null);
  const [notebookDialogOpen, setNotebookDialogOpen] = useState(false);
  const [folderDialogOpen, setFolderDialogOpen] = useState(false);
  const [emptyDialogOpen, setEmptyDialogOpen] = useState(false);
  const [emptyBusy, setEmptyBusy] = useState(false);
  const [quickBusy, setQuickBusy] = useState(false);
  const isTrash = location.pathname === "/trash";
  const importState = useImport();
  const dragging = Boolean(importState?.dragging);
  const enqueue = importState?.enqueue;
  const activeFolder = importState?.activeFolder || "";

  let parentId = "";
  const folderMatch = location.pathname.match(/^\/folder\/([^/]+)/);
  if (folderMatch) {
    try {
      parentId = decodeURIComponent(folderMatch[1]);
    } catch (error) {
      parentId = folderMatch[1];
    }
  }

  const existingTags = useMemo(() => {
    const tags = new Set();
    for (const entry of entries || []) {
      if (entry.trashed || entry.parent === "trash") continue;
      for (const tag of entry.tags || []) {
        if (tag) tags.add(tag);
      }
    }
    return Array.from(tags);
  }, [entries]);

  const defaultNotebookName = nextEntryName("Notebook", entries, parentId, "notebook");
  const defaultFolderName = nextEntryName("New folder", entries, parentId, "folder");

  const handleImport = (event) => {
    const files = Array.from(event.target.files || []);
    event.target.value = "";
    if (!files.length || !enqueue) return;
    enqueue(files, activeFolder);
  };

  const handleCreateNotebook = async (name) => {
    const created = await apiService.createNotebook({ name, parentId });
    window.dispatchEvent(new CustomEvent("rm-library-changed"));
    toast.success(`Created ${name}`);
    history.push(`/doc/${encodeURIComponent(created.id)}?page=1`);
  };

  const handleCreateFolder = async (name, tags) => {
    await apiService.createFolder({ name, parentId, tags });
    window.dispatchEvent(new CustomEvent("rm-library-changed"));
    toast.success(`Created ${name}`);
  };

  const handleEmptyTrash = async () => {
    if (emptyBusy) return;
    setEmptyBusy(true);
    try {
      await apiService.emptyTrash();
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      toast.success("Trash emptied");
      setEmptyDialogOpen(false);
    } catch (error) {
      toast.error(`Could not empty Trash: ${error.message || error}`);
    } finally {
      setEmptyBusy(false);
    }
  };

  const handleQuickSheet = async () => {
    if (quickBusy) return;
    setQuickBusy(true);
    try {
      const result = await apiService.createQuickSheet();
      window.dispatchEvent(new CustomEvent("rm-library-changed"));
      history.push(
        `/doc/${encodeURIComponent(result.id)}?page=${result.page || 1}`
      );
    } catch (error) {
      toast.error(`Could not create quick sheet: ${error.message || error}`);
    } finally {
      setQuickBusy(false);
    }
  };

  if (location.pathname.startsWith("/search")) {
    return <SearchBar />;
  }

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

      {dragging ? (
        <div className={styles.dropHeaderText}>Drop file to upload to reMarkable</div>
      ) : isTrash ? null : (
        <div className={styles.topActions}>
          <button
            type="button"
            className={styles.topAction}
            aria-label="Notebook"
            onClick={() => setNotebookDialogOpen(true)}
          >
            <NotebookPlusIcon />
            <span className={styles.actionLabel}>Notebook</span>
          </button>
          <button
            type="button"
            className={styles.topAction}
            aria-label="Folder"
            onClick={() => setFolderDialogOpen(true)}
          >
            <FolderPlusIcon />
            <span className={styles.actionLabel}>Folder</span>
          </button>
          <button
            type="button"
            className={styles.topAction}
            aria-label="Quick sheets"
            onClick={handleQuickSheet}
            disabled={quickBusy}
          >
            <QuickSheetsIcon />
            <span className={styles.actionLabel}>Quick sheets</span>
          </button>
          <button
            type="button"
            className={styles.topAction}
            aria-label="Import"
            onClick={() => fileInputRef.current?.click()}
          >
            <ImportIcon />
            <span className={styles.actionLabel}>Import</span>
          </button>
        </div>
      )}
      <input
        ref={fileInputRef}
        type="file"
        multiple
        accept=".pdf,.epub,.rmdoc,.zip,.jpg,.jpeg,.png,application/pdf,application/epub+zip,image/jpeg,image/png"
        onChange={handleImport}
        className={styles.fileInput}
        aria-label="Import files"
        tabIndex={-1}
      />

      {!dragging && (
        <div className={styles.topAccount}>
          {isTrash && (
            <button
              type="button"
              className={`${styles.topAction} ${styles.topActionTrash}`}
              aria-label="Empty Trash"
              onClick={() => setEmptyDialogOpen(true)}
              disabled={emptyBusy}
            >
              <EmptyTrashIcon />
              <span className={styles.actionLabel}>Empty Trash</span>
            </button>
          )}
          <AccountMenu onNavigate={onNavigate} variant="top" />
        </div>
      )}

      <button
        type="button"
        className={styles.searchButton}
        aria-label="Search"
        onClick={() => {
          if (location.pathname.startsWith("/doc/")) {
            window.dispatchEvent(new CustomEvent("rm-doc-search-open"));
            return;
          }
          history.push({
            pathname: "/search",
            state: { from: location.pathname + location.search },
          });
        }}
      >
        <SearchIcon size={24} />
      </button>

      {notebookDialogOpen && (
        <NewNotebookDialog
          defaultName={defaultNotebookName}
          onClose={() => setNotebookDialogOpen(false)}
          onCreate={handleCreateNotebook}
        />
      )}
      {folderDialogOpen && (
        <NewFolderDialog
          defaultName={defaultFolderName}
          existingTags={existingTags}
          onClose={() => setFolderDialogOpen(false)}
          onCreate={handleCreateFolder}
        />
      )}
      <ConfirmDialog
        open={emptyDialogOpen}
        title="Empty Trash"
        message="Permanently delete all items in Trash? This can't be undone."
        confirmLabel="Empty Trash"
        cancelLabel="Cancel"
        busy={emptyBusy}
        onConfirm={handleEmptyTrash}
        onCancel={() => {
          if (!emptyBusy) setEmptyDialogOpen(false);
        }}
      />
    </header>
  );
}

export default function AppShell({ children }) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const location = useLocation();
  const { selectedIds } = useLibrary();
  const { dropProps, dropOverId } = useOrganize();
  const history = useHistory();
  const closeDrawer = () => setDrawerOpen(false);
  const selectionActive = selectedIds.length > 0;
  const myFilesDropProps = dropProps("");
  const myFilesDrop = dropOverId === "";
  const isSearch = location.pathname.startsWith("/search");
  const isDocument = location.pathname.startsWith("/doc/");

  useEffect(() => {
    setDrawerOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    const onKeyDown = (event) => {
      const target = event.target;
      const typing =
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable);
      const modifier = event.metaKey || event.ctrlKey;
      if (modifier && !event.altKey && (event.key === "f" || event.key === "F")) {
        event.preventDefault();
        if (isDocument) {
          window.dispatchEvent(new CustomEvent("rm-doc-search-open"));
        } else if (isSearch) {
          window.dispatchEvent(new CustomEvent("rm-search-focus"));
        } else {
          history.push({
            pathname: "/search",
            state: { from: location.pathname + location.search },
          });
        }
        return;
      }
      if (event.key === "/" && !typing && !modifier && !event.altKey) {
        event.preventDefault();
        if (isDocument) {
          window.dispatchEvent(new CustomEvent("rm-doc-search-open"));
        } else if (isSearch) {
          window.dispatchEvent(new CustomEvent("rm-search-focus"));
        } else {
          history.push({
            pathname: "/search",
            state: { from: location.pathname + location.search },
          });
        }
        return;
      }
      if (event.key === "Escape" && isSearch) {
        const from =
          location.state && typeof location.state.from === "string"
            ? location.state.from
            : "/";
        history.push(from);
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [history, isDocument, isSearch, location.pathname, location.search, location.state]);

  useEffect(() => {
    if (!drawerOpen) return undefined;
    const onKeyDown = (event) => {
      if (event.key === "Escape") setDrawerOpen(false);
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [drawerOpen]);

  return (
    <div className={`${styles.shell}${selectionActive ? ` ${styles.shellSelecting}` : ""}`}>
      {selectionActive && <SelectionBar />}
      <div className={styles.shellBody}>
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
            }${myFilesDrop ? ` ${styles.navRowDrop}` : ""}`}
            onClick={closeDrawer}
            {...myFilesDropProps}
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
        {!selectionActive && (
          <TopBar onMenu={() => setDrawerOpen((value) => !value)} menuOpen={drawerOpen} onNavigate={closeDrawer} />
        )}
        <main
          id="main-content"
          className={`${styles.content}${isSearch ? ` ${styles.contentSearch}` : ""}`}
        >
          {children}
        </main>
      </div>
      </div>
      <ImportPanel />
      <ScreenShareInvite />
    </div>
  );
}
