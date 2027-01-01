import constants from "./constants";

const RETRY_INITIAL_MS = 1000;
const RETRY_MAX_MS = 60000;
const BURST_WINDOW_MS = 1000;

export function startLiveSync() {
  let source = null;
  let retryTimer = null;
  let retryDelay = RETRY_INITIAL_MS;
  let disconnected = false;
  let stopped = false;

  let burstTimer = null;
  let changedAgain = false;
  const emitSync = () => {
    if (burstTimer !== null) {
      changedAgain = true;
      return;
    }
    window.dispatchEvent(new Event("rm-sync"));
    // Coalesce bursts into one immediate and one trailing event.
    burstTimer = window.setTimeout(() => {
      burstTimer = null;
      if (!changedAgain) return;
      changedAgain = false;
      emitSync();
    }, BURST_WINDOW_MS);
  };

  const connect = () => {
    if (stopped) return;
    const current = new EventSource(`${constants.ROOT_URL}/events`);
    source = current;

    current.addEventListener("open", () => {
      if (stopped || source !== current) return;
      retryDelay = RETRY_INITIAL_MS;
      if (!disconnected) return;
      disconnected = false;
      emitSync();
    });
    current.addEventListener("sync", () => {
      if (stopped || source !== current) return;
      emitSync();
    });
    current.addEventListener("error", () => {
      if (stopped || source !== current) return;
      current.close();
      source = null;
      disconnected = true;
      // EventSource stops for good on 502 or 401, so retry ourselves with backoff.
      retryTimer = window.setTimeout(() => {
        retryTimer = null;
        connect();
      }, retryDelay);
      retryDelay = Math.min(retryDelay * 2, RETRY_MAX_MS);
    });
  };
  connect();

  return () => {
    stopped = true;
    if (source) source.close();
    if (retryTimer !== null) window.clearTimeout(retryTimer);
    if (burstTimer !== null) window.clearTimeout(burstTimer);
  };
}
