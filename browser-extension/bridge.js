// JanSahayak Web App Bridge (runs only on JanSahayak frontend origins).
// Relays explicit citizen-consented portal session plans to ephemeral MV3 session memory cleanly,
// eliminating manual JSON copy-paste while blocking untrusted origins.
(() => {
  const announceReady = () => {
    window.postMessage(
      { type: "JANSAHAYAK_EXTENSION_READY", version: "0.3.0" },
      window.location.origin
    );
  };

  window.addEventListener("message", (event) => {
    if (event.source !== window || event.origin !== window.location.origin) return;
    const data = event.data;
    if (!data || typeof data !== "object") return;

    if (data.type === "JANSAHAYAK_PROBE_EXTENSION") {
      announceReady();
      return;
    }

    if (data.type === "JANSAHAYAK_HANDOFF_PLAN" && data.plan) {
      chrome.runtime.sendMessage({ type: "JANSAHAYAK_SET_PLAN", plan: data.plan }, (resp) => {
        window.postMessage(
          {
            type: "JANSAHAYAK_HANDOFF_ACK",
            ok: Boolean(resp?.ok),
            application_id: resp?.application_id || "",
            error: resp?.error || "",
          },
          window.location.origin
        );
      });
      return;
    }

    if (data.type === "JANSAHAYAK_CLEAR_PLAN") {
      chrome.runtime.sendMessage({ type: "JANSAHAYAK_CLEAR_PLAN" }, () => {
        window.postMessage({ type: "JANSAHAYAK_PLAN_CLEARED", ok: true }, window.location.origin);
      });
    }
  });

  announceReady();
})();
