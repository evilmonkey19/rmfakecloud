import { useEffect, useRef, useState } from "react";
import { useHistory, useLocation } from "react-router-dom";

import constants from "../common/constants";
import styles from "./ScreenShareInvite.module.scss";

export default function ScreenShareInvite() {
  const history = useHistory();
  const location = useLocation();
  const [invite, setInvite] = useState(null);
  const [dismissedRoom, setDismissedRoom] = useState("");
  const acceptRef = useRef(null);
  const onScreenSharePage = location.pathname === "/screenshare";

  useEffect(() => {
    if (onScreenSharePage) {
      setInvite(null);
      return undefined;
    }
    let cancelled = false;
    const poll = async () => {
      try {
        const response = await fetch(`${constants.ROOT_URL}/screenshare/active`);
        if (!response.ok) return;
        const data = await response.json();
        if (cancelled) return;
        if (data && data.active && data.roomId) {
          if (data.roomId === dismissedRoom) return;
          setInvite((previous) =>
            previous && previous.roomId === data.roomId
              ? previous
              : { roomId: data.roomId, clients: data.clients || [] }
          );
        } else {
          setInvite(null);
        }
      } catch {
        // Offline or between sessions; try again on the next tick.
      }
    };
    poll();
    const timer = window.setInterval(poll, 1000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [onScreenSharePage, dismissedRoom]);

  useEffect(() => {
    if (!invite) return undefined;
    const focusTimer = window.setTimeout(() => acceptRef.current?.focus(), 50);
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        setDismissedRoom(invite.roomId);
        setInvite(null);
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => {
      window.clearTimeout(focusTimer);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [invite]);

  if (!invite) return null;

  const accept = () => {
    const { roomId } = invite;
    setInvite(null);
    history.push(`/screenshare?accept=${encodeURIComponent(roomId)}`);
  };

  const decline = () => {
    setDismissedRoom(invite.roomId);
    setInvite(null);
  };

  return (
    <div
      className={styles.invite}
      role="dialog"
      aria-modal="false"
      aria-labelledby="screenshare-invite-title"
      aria-describedby="screenshare-invite-text"
    >
      <div className={styles.icon} aria-hidden="true">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <rect x="3" y="4" width="18" height="13" rx="1.8" />
          <path d="M8 21h8M12 17v4" />
        </svg>
      </div>
      <div className={styles.body}>
        <h2 id="screenshare-invite-title" className={styles.title}>
          Screen Share invitation
        </h2>
        <p id="screenshare-invite-text" className={styles.text}>
          Your paper tablet wants to share a document with this computer.
        </p>
        <div className={styles.actions}>
          <button type="button" className={styles.decline} onClick={decline}>
            Decline
          </button>
          <button ref={acceptRef} type="button" className={styles.accept} onClick={accept}>
            Accept
          </button>
        </div>
      </div>
    </div>
  );
}
