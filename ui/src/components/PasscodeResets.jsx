import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { toast } from "react-toastify";

import apiservice from "../services/api.service";
import { useAuthState } from "../common/useAuthContext";
import styles from "./PasscodeResets.module.scss";

const PasscodeResetsContext = createContext({
  resets: [],
  error: "",
  approve: () => {},
  dismiss: () => {},
  busyId: null,
});

export function usePasscodeResets() {
  return useContext(PasscodeResetsContext);
}

export function PasscodeResetsProvider({ children }) {
  const { state: { user } } = useAuthState();
  const [resets, setResets] = useState([]);
  const [error, setError] = useState("");
  const [busyId, setBusyId] = useState(null);

  const load = useCallback(async () => {
    if (!user) {
      setResets([]);
      return;
    }
    try {
      const list = await apiservice.listPasscodeResets();
      setResets(list || []);
      setError("");
    } catch (e) {
      setError(e && e.message ? e.message : String(e));
    }
  }, [user]);

  useEffect(() => {
    if (!user) {
      setResets([]);
      setError("");
      return undefined;
    }
    load();
    const id = setInterval(load, 5000);
    return () => clearInterval(id);
  }, [user, load]);

  const approve = useCallback(async (uuid) => {
    setBusyId(uuid);
    try {
      await apiservice.approvePasscodeReset(uuid);
      setResets((items) => items.filter((r) => r.RequestID !== uuid));
      toast.success("Passcode reset approved");
    } catch (e) {
      toast.error(`Could not approve reset: ${e.message || e}`);
    } finally {
      setBusyId(null);
    }
  }, []);

  const dismiss = useCallback(async (uuid) => {
    setBusyId(uuid);
    try {
      await apiservice.dismissPasscodeReset(uuid);
      setResets((items) => items.filter((r) => r.RequestID !== uuid));
      toast.success("Passcode reset dismissed");
    } catch (e) {
      toast.error(`Could not dismiss reset: ${e.message || e}`);
    } finally {
      setBusyId(null);
    }
  }, []);

  return (
    <PasscodeResetsContext.Provider value={{ resets, error, approve, dismiss, busyId }}>
      {children}
    </PasscodeResetsContext.Provider>
  );
}

function LockIcon() {
  return (
    <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false">
      <rect x="5" y="10.5" width="14" height="10" rx="2" fill="none" stroke="currentColor" strokeWidth="1.7" />
      <path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
      <circle cx="12" cy="15.5" r="1.3" fill="currentColor" />
    </svg>
  );
}

export default function PasscodeResets() {
  const { resets, error, approve, dismiss, busyId } = usePasscodeResets();

  if (error && resets.length === 0) {
    return (
      <div className={styles.error} role="alert">
        {error}
      </div>
    );
  }
  if (resets.length === 0) {
    return null;
  }

  return (
    <section className={styles.list} aria-label="Passcode reset requests">
      {resets.map((r) => (
        <div className={styles.banner} key={r.RequestID}>
          <span className={styles.icon} aria-hidden="true">
            <LockIcon />
          </span>
          <div className={styles.copy}>
            <div className={styles.heading}>Passcode reset requested</div>
            <p className={styles.detail}>
              <strong>{r.DeviceName || "reMarkable"}</strong> wants to reset its
              passcode. Approve only if you started this on your tablet.
            </p>
            <div className={styles.meta}>
              {r.DeviceID} &middot; {new Date(r.Created).toLocaleString()}
            </div>
          </div>
          <div className={styles.actions}>
            <button
              type="button"
              className={styles.dismiss}
              onClick={() => dismiss(r.RequestID)}
              disabled={busyId === r.RequestID}
            >
              Dismiss
            </button>
            <button
              type="button"
              className={styles.approve}
              onClick={() => approve(r.RequestID)}
              disabled={busyId === r.RequestID}
            >
              Approve
            </button>
          </div>
        </div>
      ))}
    </section>
  );
}
