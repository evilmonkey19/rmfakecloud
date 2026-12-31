import { useMemo, useState } from "react";
import Dialog, { ConfirmDialog } from "../../components/Dialog";
import apiService from "../../services/api.service";
import styles from "../Settings.module.scss";

export const PROVIDERS = [
  {
    id: "webdav",
    label: "WebDAV",
    description: "Browse and download files from a WebDAV server.",
  },
  {
    id: "dropbox",
    label: "Dropbox",
    description: "Connect a Dropbox account with an access token.",
  },
  {
    id: "ftp",
    label: "FTP",
    description: "Browse files on an FTP or FTPS server.",
  },
  {
    id: "localfs",
    label: "Directory in file system",
    description: "Share a directory on the server (added through .userprofile).",
  },
  {
    id: "webhook",
    label: "Messaging webhook",
    description: "Send the current page to a messaging webhook.",
  },
  {
    id: "ics",
    label: "ICS Calendar",
    description: "Show events from an ICS calendar on your reMarkable.",
  },
];

export function providerLabel(id) {
  return PROVIDERS.find((p) => p.id === id)?.label || id || "Unknown";
}

function isHttpUrl(value) {
  try {
    const url = new URL(value);
    return (url.protocol === "http:" || url.protocol === "https:") && Boolean(url.host);
  } catch (e) {
    return false;
  }
}

function initialForm(integration, initialProvider) {
  return {
    name: integration?.Name || "",
    provider: integration?.Provider || initialProvider || "webdav",
    username: integration?.Username || "",
    password: "",
    address: integration?.Address || "",
    activetransfers: Boolean(integration?.ActiveTransfers),
    insecure: Boolean(integration?.Insecure),
    accesstoken: "",
    path: integration?.Path || "",
    endpoint: integration?.Endpoint || "",
  };
}

export default function IntegrationModal({
  integration,
  initialProvider,
  mode = "create",
  onClose,
  onSaved,
}) {
  const editing = mode === "edit" && Boolean(integration);
  const [form, setForm] = useState(() => initialForm(integration, initialProvider));
  const [errors, setErrors] = useState({});
  const [submitError, setSubmitError] = useState("");
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState(null);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [removing, setRemoving] = useState(false);

  const label = useMemo(() => providerLabel(form.provider), [form.provider]);
  const hasStoredPassword = Boolean(integration?.HasPassword);
  const hasStoredToken = Boolean(integration?.HasAccesstoken);

  function updateForm(field, value) {
    setForm((prev) => ({ ...prev, [field]: value }));
    setErrors((prev) => {
      if (!prev[field] && !prev.form) return prev;
      const next = { ...prev };
      delete next[field];
      delete next.form;
      return next;
    });
    setSubmitError("");
    setTestResult(null);
  }

  function handleChange(event) {
    const { name, value, type, checked } = event.target;
    if (name === "provider") {
      setForm((prev) => ({
        ...initialForm(null, value),
        name: prev.name,
        provider: value,
      }));
      setErrors({});
      setSubmitError("");
      setTestResult(null);
      return;
    }
    updateForm(name, type === "checkbox" ? checked : value);
  }

  function validate(requireName) {
    const next = {};
    if (requireName && !form.name.trim()) {
      next.name = "Name is required.";
    }
    switch (form.provider) {
      case "webdav":
        if (!form.address.trim()) next.address = "Address is required.";
        else if (!isHttpUrl(form.address.trim()))
          next.address = "Enter a valid URL, for example https://cloud.example.com/dav/.";
        break;
      case "ftp":
        if (!form.address.trim()) next.address = "Address is required.";
        break;
      case "ics":
        if (!form.address.trim()) next.address = "ICS URL is required.";
        else if (!isHttpUrl(form.address.trim()))
          next.address = "Enter a valid URL, for example https://example.com/calendar.ics.";
        break;
      case "webhook":
        if (!form.endpoint.trim()) next.endpoint = "Endpoint is required.";
        else if (!isHttpUrl(form.endpoint.trim()))
          next.endpoint = "Enter a valid URL, for example https://example.com/webhook.";
        break;
      case "dropbox":
        if (!form.accesstoken.trim() && !(editing && hasStoredToken)) {
          next.accesstoken = "Access token is required.";
        }
        break;
      case "localfs":
        if (!form.path.trim()) next.path = "Path is required.";
        break;
      default:
        next.provider = "Select a provider.";
    }
    return next;
  }

  function buildPayload(includeId = false) {
    const payload = {
      name: form.name.trim(),
      provider: form.provider,
      username: form.provider === "webdav" || form.provider === "ftp" ? form.username : "",
      password: form.provider === "webdav" || form.provider === "ftp" ? form.password : "",
      address:
        form.provider === "webdav" || form.provider === "ftp" || form.provider === "ics"
          ? form.address.trim()
          : "",
      activetransfers: form.provider === "ftp" ? Boolean(form.activetransfers) : false,
      insecure:
        form.provider === "webdav" || form.provider === "ics" ? Boolean(form.insecure) : false,
      accesstoken: form.provider === "dropbox" ? form.accesstoken : "",
      path: form.provider === "localfs" ? form.path.trim() : "",
      endpoint: form.provider === "webhook" ? form.endpoint.trim() : "",
    };
    if (includeId && integration?.ID) payload.id = integration.ID;
    return payload;
  }

  async function handleTest() {
    const nextErrors = validate(false);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setTesting(true);
    setTestResult(null);
    const started = performance.now();
    try {
      const result = await apiService.testIntegration(buildPayload(true));
      const ms = result?.latencyMs ?? Math.round(performance.now() - started);
      setTestResult({ ok: true, message: `Connection successful (${ms} ms)` });
    } catch (error) {
      setTestResult({
        ok: false,
        message: `Connection failed: ${error.message || error}`,
      });
    } finally {
      setTesting(false);
    }
  }

  async function handleSubmit(event) {
    event.preventDefault();
    const nextErrors = validate(true);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setSaving(true);
    setSubmitError("");
    try {
      if (editing) {
        await apiService.updateintegration(buildPayload(true));
      } else {
        await apiService.createintegration(buildPayload(false));
      }
      onSaved?.(editing ? "saved" : "created");
    } catch (error) {
      setSubmitError(error.message || String(error));
      setSaving(false);
    }
  }

  async function handleRemove() {
    setRemoving(true);
    setSubmitError("");
    try {
      await apiService.deleteintegration(integration.ID);
      onSaved?.("removed");
    } catch (error) {
      setRemoving(false);
      setConfirmRemove(false);
      setSubmitError(error.message || String(error));
    }
  }

  if (confirmRemove) {
    return (
      <ConfirmDialog
        open
        title="Remove integration?"
        message={`Remove “${integration?.Name}”? You can add the account again later if needed.`}
        confirmLabel="Remove"
        onConfirm={handleRemove}
        onCancel={() => setConfirmRemove(false)}
        busy={removing}
      />
    );
  }

  const isLocalfs = form.provider === "localfs";
  const title = editing ? `Edit ${integration?.Name}` : initialProvider ? `Add ${label}` : "Add integration";

  return (
    <Dialog
      open
      title={title}
      onClose={saving || removing ? () => {} : onClose}
      width={520}
      footer={
        <>
          {editing ? (
            <button
              type="button"
              className={`${styles.dangerTextButton} ${styles.smallButton}`}
              style={{ marginRight: "auto" }}
              onClick={() => setConfirmRemove(true)}
              disabled={saving || testing}
            >
              Remove
            </button>
          ) : null}
          <button
            type="button"
            className={styles.ghostButton}
            onClick={onClose}
            disabled={saving || removing}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="integration-form"
            className={styles.primaryButton}
            disabled={saving || testing}
          >
            {saving ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <form id="integration-form" className={styles.form} onSubmit={handleSubmit} autoComplete="off">
        {submitError ? (
          isLocalfs ? (
            <div className={styles.notice} role="alert">
              <strong>Manual configuration required</strong>
              <pre className={styles.noticeCode}>{submitError}</pre>
            </div>
          ) : (
            <div className={styles.errorAlert} role="alert">
              {submitError}
            </div>
          )
        ) : null}

        <div className={styles.field}>
          <label className={styles.label} htmlFor="integration-name">
            Name
          </label>
          <input
            id="integration-name"
            data-autofocus
            className={styles.input}
            name="name"
            type="text"
            placeholder="Work or Personal"
            value={form.name}
            onChange={handleChange}
            aria-invalid={Boolean(errors.name)}
            aria-describedby={errors.name ? "integration-name-error" : undefined}
          />
          {errors.name ? (
            <span id="integration-name-error" className={styles.fieldError} role="alert">
              {errors.name}
            </span>
          ) : null}
        </div>

        <div className={styles.field}>
          <label className={styles.label} htmlFor="integration-provider">
            Provider
          </label>
          <select
            id="integration-provider"
            className={styles.select}
            name="provider"
            value={form.provider}
            onChange={handleChange}
          >
            {PROVIDERS.map((provider) => (
              <option key={provider.id} value={provider.id}>
                {provider.label}
              </option>
            ))}
          </select>
          {errors.provider ? (
            <span className={styles.fieldError} role="alert">
              {errors.provider}
            </span>
          ) : null}
        </div>

        {(form.provider === "webdav" || form.provider === "ftp") && (
          <div className={styles.field}>
            <label className={styles.label} htmlFor="integration-address">
              Address
            </label>
            <input
              id="integration-address"
              className={styles.input}
              name="address"
              type="text"
              placeholder={form.provider === "ftp" ? "ftp://files.example.com" : "https://cloud.example.com/dav/"}
              value={form.address}
              onChange={handleChange}
              aria-invalid={Boolean(errors.address)}
              aria-describedby={errors.address ? "integration-address-error" : undefined}
            />
            {errors.address ? (
              <span id="integration-address-error" className={styles.fieldError} role="alert">
                {errors.address}
              </span>
            ) : null}
          </div>
        )}

        {(form.provider === "webdav" || form.provider === "ftp") && (
          <>
            <div className={styles.field}>
              <label className={styles.label} htmlFor="integration-username">
                Username
              </label>
              <input
                id="integration-username"
                className={styles.input}
                name="username"
                type="text"
                autoComplete="off"
                value={form.username}
                onChange={handleChange}
              />
            </div>
            <div className={styles.field}>
              <label className={styles.label} htmlFor="integration-password">
                Password
              </label>
              <input
                id="integration-password"
                className={styles.input}
                name="password"
                type="password"
                autoComplete="new-password"
                placeholder={
                  editing && hasStoredPassword ? "Leave blank to keep current password" : ""
                }
                value={form.password}
                onChange={handleChange}
              />
              {editing && hasStoredPassword ? (
                <span className={styles.hint}>A password is saved. Type a new one to replace it.</span>
              ) : null}
            </div>
          </>
        )}

        {form.provider === "ftp" && (
          <label className={styles.checkboxLabel}>
            <input
              className={styles.checkbox}
              type="checkbox"
              name="activetransfers"
              checked={form.activetransfers}
              onChange={handleChange}
            />
            Use active transfers
          </label>
        )}

        {form.provider === "ics" && (
          <div className={styles.field}>
            <label className={styles.label} htmlFor="integration-address">
              ICS URL
            </label>
            <input
              id="integration-address"
              className={styles.input}
              name="address"
              type="text"
              placeholder="https://example.com/calendar.ics"
              value={form.address}
              onChange={handleChange}
              aria-invalid={Boolean(errors.address)}
              aria-describedby={errors.address ? "integration-address-error" : undefined}
            />
            {errors.address ? (
              <span id="integration-address-error" className={styles.fieldError} role="alert">
                {errors.address}
              </span>
            ) : null}
          </div>
        )}

        {(form.provider === "webdav" || form.provider === "ics") && (
          <label className={styles.checkboxLabel}>
            <input
              className={styles.checkbox}
              type="checkbox"
              name="insecure"
              checked={form.insecure}
              onChange={handleChange}
            />
            Ignore TLS certificate errors
          </label>
        )}

        {form.provider === "dropbox" && (
          <div className={styles.field}>
            <label className={styles.label} htmlFor="integration-token">
              Access token
            </label>
            <input
              id="integration-token"
              className={styles.input}
              name="accesstoken"
              type="password"
              autoComplete="new-password"
              placeholder={
                editing && hasStoredToken ? "Leave blank to keep current access token" : ""
              }
              value={form.accesstoken}
              onChange={handleChange}
              aria-invalid={Boolean(errors.accesstoken)}
              aria-describedby={errors.accesstoken ? "integration-token-error" : undefined}
            />
            {errors.accesstoken ? (
              <span id="integration-token-error" className={styles.fieldError} role="alert">
                {errors.accesstoken}
              </span>
            ) : null}
            {editing && hasStoredToken ? (
              <span className={styles.hint}>An access token is saved. Type a new one to replace it.</span>
            ) : null}
          </div>
        )}

        {form.provider === "localfs" && (
          <>
            <div className={styles.notice}>
              Directory in file system integrations are configured manually in your{" "}
              <code>.userprofile</code> file for security reasons. You can test the path here;
              saving shows the YAML block to add.
            </div>
            <div className={styles.field}>
              <label className={styles.label} htmlFor="integration-path">
                Path
              </label>
              <input
                id="integration-path"
                className={styles.input}
                name="path"
                type="text"
                placeholder="/srv/files"
                value={form.path}
                onChange={handleChange}
                aria-invalid={Boolean(errors.path)}
                aria-describedby={errors.path ? "integration-path-error" : undefined}
              />
              {errors.path ? (
                <span id="integration-path-error" className={styles.fieldError} role="alert">
                  {errors.path}
                </span>
              ) : null}
            </div>
          </>
        )}

        {form.provider === "webhook" && (
          <div className={styles.field}>
            <label className={styles.label} htmlFor="integration-endpoint">
              Endpoint
            </label>
            <input
              id="integration-endpoint"
              className={styles.input}
              name="endpoint"
              type="text"
              placeholder="https://automation.example.com/webhook/0123-456789-abc"
              value={form.endpoint}
              onChange={handleChange}
              aria-invalid={Boolean(errors.endpoint)}
              aria-describedby={errors.endpoint ? "integration-endpoint-error" : undefined}
            />
            {errors.endpoint ? (
              <span id="integration-endpoint-error" className={styles.fieldError} role="alert">
                {errors.endpoint}
              </span>
            ) : null}
          </div>
        )}

        <div className={styles.formActions}>
          <button
            type="button"
            className={`${styles.secondaryButton} ${styles.smallButton}`}
            onClick={handleTest}
            disabled={testing || saving}
          >
            {testing ? "Testing…" : "Test connection"}
          </button>
          {testResult ? (
            <div
              role="status"
              className={`${styles.testStatus} ${
                testResult.ok ? styles.testStatusOk : styles.testStatusFail
              }`}
            >
              {testResult.message}
            </div>
          ) : null}
        </div>
      </form>
    </Dialog>
  );
}
