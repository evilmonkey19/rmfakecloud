import React, { useEffect, useRef, useState } from "react";
import { useHistory, useLocation } from "react-router-dom";

import { useAuthState } from "../../common/useAuthContext";
import { loginUser } from "../../common/actions";
import apiService from "../../services/api.service";

import styles from "./Login.module.scss";

function PairIllustration() {
  // Original line illustration: a paper tablet and a display connected by
  // short verification rays.
  const rays = (cx, cy, inner, outer, angles) =>
    angles.map((angle) => {
      const rad = (angle * Math.PI) / 180;
      return (
        <line
          key={`${cx}-${cy}-${angle}`}
          x1={cx + Math.cos(rad) * inner}
          y1={cy + Math.sin(rad) * inner}
          x2={cx + Math.cos(rad) * outer}
          y2={cy + Math.sin(rad) * outer}
        />
      );
    });

  return (
    <svg
      viewBox="0 0 392 280"
      role="img"
      aria-label="A paper tablet and a computer display"
      focusable="false"
    >
      {/* display */}
      <rect x="92" y="6" width="294" height="182" rx="2" />
      <path d="M198 188v46" />
      <path d="M244 188v46" />
      <rect x="184" y="234" width="102" height="16" rx="1" />
      {/* tablet */}
      <rect className="device-fill" x="6" y="84" width="128" height="190" rx="7" />
      <path className="spine" d="M18 84h-5a7 7 0 0 0-7 7v176a7 7 0 0 0 7 7h5z" />
      {/* own verification motif */}
      {rays(248, 100, 28, 44, [0, 45, 90, 135, 180, 225, 270, 315])}
      {rays(70, 180, 22, 35, [0, 60, 120, 180, 240, 300])}
      <circle cx="248" cy="100" r="3" className="dot" />
      <circle cx="70" cy="180" r="2.6" className="dot" />
    </svg>
  );
}

export default function Login() {
  const history = useHistory();
  const location = useLocation();
  const [mode, setMode] = useState("start");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [localError, setLocalError] = useState("");
  const [info, setInfo] = useState(null);
  const usernameRef = useRef(null);

  const { state, dispatch } = useAuthState();
  const { errorMessage, loading } = state;

  useEffect(() => {
    let active = true;
    apiService
      .getServerInfo()
      .then((data) => {
        if (active) setInfo(data);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    if (mode !== "form") return undefined;
    setLocalError("");
    const timer = window.setTimeout(() => usernameRef.current?.focus(), 0);
    return () => window.clearTimeout(timer);
  }, [mode]);

  const openForm = () => {
    setLocalError("");
    setMode("form");
  };

  const handleLogin = async (event) => {
    event.preventDefault();
    if (loading) return;
    if (!username.trim() || !password) {
      setLocalError("Enter your email and password.");
      return;
    }
    setLocalError("");
    const user = await loginUser(dispatch, {
      email: username.trim(),
      password,
    });
    if (user) {
      const from = location.state && location.state.from;
      const destination =
        from && from.pathname && !from.pathname.startsWith("/login")
          ? from.pathname + (from.search || "")
          : "/";
      history.replace(destination);
    }
  };

  const displayError = localError || errorMessage;
  const host = window.location.host;

  const errorBox = displayError ? (
    <div role="alert" className={styles.error}>
      {displayError}
    </div>
  ) : null;

  const loginForm = (hidden) => (
    <form className={styles.form} onSubmit={handleLogin} autoComplete="on">
      <label className={styles.label} htmlFor={hidden ? undefined : "username"}>
        Email
      </label>
      <input
        ref={hidden ? undefined : usernameRef}
        id={hidden ? undefined : "username"}
        name="username"
        type="text"
        className={styles.input}
        value={username}
        onChange={(event) => setUsername(event.target.value)}
        disabled={loading}
        autoComplete="username"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck="false"
        inputMode="email"
        tabIndex={hidden ? -1 : undefined}
      />

      <label className={styles.label} htmlFor={hidden ? undefined : "password"}>
        Password
      </label>
      <input
        id={hidden ? undefined : "password"}
        name="password"
        type="password"
        className={styles.input}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        disabled={loading}
        autoComplete="current-password"
        tabIndex={hidden ? -1 : undefined}
      />

      <button
        type="submit"
        className={styles.submit}
        disabled={loading}
        tabIndex={hidden ? -1 : undefined}
      >
        {loading ? "Logging in…" : "Log in"}
      </button>
    </form>
  );

  return (
    <div className={styles.page}>
      {mode === "start" ? (
        <div className={styles.start}>
          <div className={styles.startInner}>
            <div className={styles.illustration}>
              <PairIllustration />
            </div>
            <h1 className={styles.title}>Working across devices</h1>
            <p className={styles.body}>
              To pair your paper tablet with the app, make sure it&apos;s
              connected to Wi-Fi. Log in and get a verification code at{" "}
              {host}.
            </p>
            <div className={styles.action}>
              <button
                type="button"
                className={styles.primaryButton}
                onClick={openForm}
              >
                Log in
              </button>
            </div>
          </div>
        </div>
      ) : (
        <main className={styles.formView}>
          <div className={styles.formCard}>
            <button
              type="button"
              className={styles.backButton}
              onClick={() => setMode("start")}
            >
              <span aria-hidden="true">&#8592;</span> Back
            </button>
            <h1 className={styles.formTitle}>Log in</h1>
            {info && info.firstUser && (
              <p className={styles.firstUser}>
                This server has no accounts yet. The first log in creates the
                administrator account.
              </p>
            )}
            {errorBox}
            {loginForm(false)}
          </div>
        </main>
      )}

      {/* Keeps existing automation that fills /login directly working while the
          start screen is shown. Hidden from users, keyboard and screen readers. */}
      {mode === "start" && (
        <div className={styles.hiddenForm} aria-hidden="true">
          {loginForm(true)}
        </div>
      )}
    </div>
  );
}
