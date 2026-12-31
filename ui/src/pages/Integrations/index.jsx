import { useCallback, useEffect, useState } from "react";
import { toast } from "react-toastify";
import apiService from "../../services/api.service";
import IntegrationModal, { PROVIDERS, providerLabel } from "./IntegrationModal";
import ExploreModal from "./ExploreModal";
import styles from "../Settings.module.scss";

const STORAGE_PROVIDERS = new Set(["webdav", "ftp", "dropbox", "localfs"]);

export default function Integrations() {
  const [integrations, setIntegrations] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [dialog, setDialog] = useState(null);
  const [browse, setBrowse] = useState(null);
  const [rowTests, setRowTests] = useState({});

  const load = useCallback(async () => {
    setLoadError("");
    try {
      const data = await apiService.listintegration();
      setIntegrations(Array.isArray(data) ? data : []);
    } catch (error) {
      setLoadError(error.message || String(error));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const openAdd = (providerId) => {
    setDialog({ mode: "create", provider: providerId });
  };

  const openEdit = (integration) => {
    setDialog({ mode: "edit", integration });
  };

  const handleSaved = (action) => {
    const savedName = dialog?.integration?.Name || dialog?.formName || "Integration";
    setDialog(null);
    setBrowse(null);
    if (action === "removed") toast.success("Integration removed");
    else if (action === "created") toast.success("Integration added");
    else toast.success(`Updated ${savedName}`);
    load();
  };

  async function testSaved(integration) {
    setRowTests((prev) => ({ ...prev, [integration.ID]: { state: "testing" } }));
    const started = performance.now();
    try {
      const result = await apiService.testIntegration(integration);
      const ms = result?.latencyMs ?? Math.round(performance.now() - started);
      setRowTests((prev) => ({
        ...prev,
        [integration.ID]: { state: "ok", message: `Connected (${ms} ms)` },
      }));
    } catch (error) {
      setRowTests((prev) => ({
        ...prev,
        [integration.ID]: {
          state: "fail",
          message: `Connection failed: ${error.message || error}`,
        },
      }));
    }
  }

  return (
    <section className={styles.page}>
      <div className={styles.pageHeader}>
        <div>
          <h1 className={styles.title}>Integrations</h1>
          <p className={styles.subtitle}>
            Connect cloud storage, calendars, and messaging services to browse, import, and
            export files from your reMarkable.
          </p>
        </div>
        <div className={styles.headerActions}>
          <button
            type="button"
            className={styles.primaryButton}
            onClick={() => openAdd(null)}
          >
            Add integration
          </button>
        </div>
      </div>

      <div className={styles.section}>
        <h2 className={styles.sectionTitle}>Connected</h2>
        {loading ? (
          <div className={`${styles.card} ${styles.loadingBox}`} role="status">
            Loading integrations…
          </div>
        ) : loadError ? (
          <div className={styles.errorAlert} role="alert">
            <div>Could not load integrations: {loadError}</div>
            <button
              type="button"
              className={`${styles.secondaryButton} ${styles.smallButton}`}
              style={{ marginTop: 10 }}
              onClick={load}
            >
              Retry
            </button>
          </div>
        ) : integrations.length === 0 ? (
          <div className={styles.empty}>No integrations yet. Add one below.</div>
        ) : (
          <div className={`${styles.card} ${styles.list}`}>
            {integrations.map((integration) => {
              const test = rowTests[integration.ID];
              return (
                <div className={styles.row} key={integration.ID} data-integration-id={integration.ID}>
                  <div className={styles.rowMain}>
                    <div className={styles.rowTitle}>{integration.Name}</div>
                    <div className={styles.rowMeta}>
                      {providerLabel(integration.Provider)}
                      {integration.Address ? ` · ${integration.Address}` : ""}
                      {integration.Path ? ` · ${integration.Path}` : ""}
                      {integration.Endpoint ? ` · ${integration.Endpoint}` : ""}
                    </div>
                    {test ? (
                      <div
                        className={`${styles.rowActionLine} ${
                          test.state === "ok"
                            ? styles.testStatusOk
                            : test.state === "fail"
                            ? styles.testStatusFail
                            : ""
                        }`}
                        role="status"
                      >
                        {test.state === "testing" ? "Testing connection…" : test.message}
                      </div>
                    ) : null}
                  </div>
                  <div className={styles.rowActions}>
                    {STORAGE_PROVIDERS.has(integration.Provider) ? (
                      <button
                        type="button"
                        className={`${styles.secondaryButton} ${styles.smallButton}`}
                        onClick={() => setBrowse(integration)}
                      >
                        Browse
                      </button>
                    ) : null}
                    <button
                      type="button"
                      className={`${styles.secondaryButton} ${styles.smallButton}`}
                      onClick={() => testSaved(integration)}
                      disabled={test?.state === "testing"}
                    >
                      Test
                    </button>
                    <button
                      type="button"
                      className={`${styles.secondaryButton} ${styles.smallButton}`}
                      onClick={() => openEdit(integration)}
                    >
                      Edit
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      <div className={styles.section}>
        <h2 className={styles.sectionTitle}>Available integrations</h2>
        <div className={styles.providerGrid}>
          {PROVIDERS.map((provider) => (
            <div className={styles.providerCard} key={provider.id}>
              <div className={styles.providerName}>{provider.label}</div>
              <div className={styles.providerDesc}>{provider.description}</div>
              <button
                type="button"
                className={`${styles.secondaryButton} ${styles.smallButton}`}
                onClick={() => openAdd(provider.id)}
                aria-label={`Add ${provider.label}`}
              >
                Add
              </button>
            </div>
          ))}
        </div>
      </div>

      {dialog ? (
        <IntegrationModal
          mode={dialog.mode}
          integration={dialog.integration}
          initialProvider={dialog.provider}
          onClose={() => setDialog(null)}
          onSaved={handleSaved}
        />
      ) : null}

      {browse ? (
        <ExploreModal integration={browse} onClose={() => setBrowse(null)} />
      ) : null}
    </section>
  );
}
