import React, { useCallback, useEffect, useRef, useState } from "react";
import { useHistory } from "react-router-dom";

import apiservice from "../../services/api.service";
import styles from "./Connect.module.scss";

function groupCode(code) {
  return code.toUpperCase().replace(/(.{4})(?=.)/, "$1 ");
}

function formatRemaining(ms) {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${minutes}:${String(seconds).padStart(2, "0")}`;
}

function BackIcon() {
  return (
    <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false">
      <path
        d="M14.5 5.5L8 12l6.5 6.5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function CopyIcon() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false">
      <rect x="9" y="9" width="11" height="11" rx="1.5" fill="none" stroke="currentColor" strokeWidth="1.7" />
      <path d="M5 15V5.5A1.5 1.5 0 0 1 6.5 4H15" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
    </svg>
  );
}

export default function Connect() {
  const history = useHistory();
  const [code, setCode] = useState("");
  const [expiresAt, setExpiresAt] = useState(null);
  const [now, setNow] = useState(() => Date.now());
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState(false);
  const copiedTimer = useRef(null);

  const loadCode = useCallback(async () => {
    setLoading(true);
    setError("");
    setCopied(false);
    try {
      const data = await apiservice.getConnectCode();
      setCode(data.code || "");
      const expires = new Date(data.expiresAt).getTime();
      setExpiresAt(Number.isFinite(expires) ? expires : null);
      setNow(Date.now());
    } catch (err) {
      setError(err.message || "Unable to generate a new code. Try again.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCode();
  }, [loadCode]);

  useEffect(() => {
    if (expiresAt === null) return undefined;
    const id = window.setInterval(() => setNow(Date.now()), 250);
    return () => window.clearInterval(id);
  }, [expiresAt]);

  useEffect(
    () => () => {
      if (copiedTimer.current) window.clearTimeout(copiedTimer.current);
    },
    []
  );

  const remaining = expiresAt === null ? null : expiresAt - now;
  const expired = remaining !== null && remaining <= 0;

  const copyCode = async () => {
    if (!code || expired) return;
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(code);
      } else {
        const area = document.createElement("textarea");
        area.value = code;
        area.setAttribute("readonly", "true");
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.appendChild(area);
        area.select();
        document.execCommand("copy");
        document.body.removeChild(area);
      }
      setCopied(true);
      if (copiedTimer.current) window.clearTimeout(copiedTimer.current);
      copiedTimer.current = window.setTimeout(() => setCopied(false), 2200);
    } catch {
      setError("Couldn't copy automatically. Select the code and copy it.");
    }
  };

  const goBack = () => {
    if (history.length > 1) history.goBack();
    else history.push("/");
  };

  let statusText = "";
  if (loading) statusText = "Generating code…";
  else if (error) statusText = error;
  else if (expired) statusText = "This code has expired. Get a new code to continue.";
  else if (remaining !== null) statusText = `Code expires in ${formatRemaining(remaining)}`;

  return (
    <main className={styles.page}>
      <button
        type="button"
        className={styles.backButton}
        onClick={goBack}
        aria-label="Back"
      >
        <BackIcon />
      </button>

      <div className={styles.content}>
        <h1 className={styles.title}>Connect a device</h1>
        <p className={styles.lead}>
          Enter this one-time code on your reMarkable tablet or app to connect
          it to your account.
        </p>

        <div
          className={`${styles.codeBox}${expired ? ` ${styles.codeBoxExpired}` : ""}`}
          aria-label={code ? `Verification code ${groupCode(code).replace(" ", ", ")}` : "Verification code"}
          aria-live="polite"
        >
          {loading && !code ? (
            <span className={styles.codePlaceholder}>•••• ••••</span>
          ) : code ? (
            <span className={styles.code}>{groupCode(code)}</span>
          ) : (
            <span className={styles.codePlaceholder}>No code</span>
          )}
        </div>

        <p
          className={`${styles.meta}${expired ? ` ${styles.metaExpired}` : ""}`}
          role={error || expired ? "alert" : "status"}
        >
          {statusText}
        </p>

        <button
          type="button"
          className={styles.copyButton}
          onClick={copyCode}
          disabled={loading || !code || expired}
        >
          <CopyIcon />
          <span>{copied ? "Copied" : "Copy code"}</span>
        </button>

        <button
          type="button"
          className={styles.newCode}
          onClick={loadCode}
          disabled={loading}
        >
          {loading ? "Getting a new code…" : "Get a new code"}
        </button>

        <section className={styles.steps} aria-label="How to enter the code">
          <div className={styles.stepGroup}>
            <h2>On your paper tablet</h2>
            <ol>
              <li>On your tablet, open Settings &gt; Account &gt; Connect.</li>
              <li>Enter the verification code shown above.</li>
              <li>Confirm to connect the tablet to this account.</li>
            </ol>
          </div>
          <div className={styles.stepGroup}>
            <h2>On the desktop and mobile apps</h2>
            <ol>
              <li>Open the reMarkable desktop or mobile app and choose Log in.</li>
              <li>Enter the verification code shown above in the app.</li>
              <li>If the app opens a browser, sign in and copy the code shown there.</li>
            </ol>
          </div>
          <p className={styles.note}>
            Each code works once and expires after five minutes. Generate a new
            one whenever you need to connect another device.
          </p>
        </section>
      </div>
    </main>
  );
}
