// JanSahayak MV3 Service Worker — holds sanitized session plan strictly in ephemeral RAM (chrome.storage.session).
// Zero cookies, passwords, OTPs, or raw Aadhaar numbers are ever stored, logged, or persisted to disk.

const SESSION_KEY = "jansahayak_active_portal_plan";
const SENSITIVE_FIELD_RE = /aadhaar|aadhar|captcha|capcha|otp|consent|declaration|password|cookie|token|secret/i;

function sanitizePlan(rawPlan) {
  if (!rawPlan || typeof rawPlan !== "object") return null;
  const fields = Array.isArray(rawPlan.populated_fields) ? rawPlan.populated_fields : [];
  const cleanFields = fields.map((f) => {
    const isHuman =
      Boolean(f.human_gate) ||
      f.input_type === "human_only" ||
      SENSITIVE_FIELD_RE.test(String(f.internal_field || ""));
    const isBankAccount = f.internal_field === "bank_account_no";
    let safeValue = isHuman ? null : f.value ?? null;
    if (!isBankAccount && typeof safeValue === "string" && /\b\d{12}\b/.test(safeValue)) {
      safeValue = null;
    }
    return {
      internal_field: String(f.internal_field || ""),
      value: safeValue,
      portal_label_hints: Array.isArray(f.portal_label_hints) ? f.portal_label_hints : [],
      verified_dom_selectors: Array.isArray(f.verified_dom_selectors) ? f.verified_dom_selectors : [],
      input_type: String(f.input_type || "text"),
      depends_on: f.depends_on ? String(f.depends_on) : "",
      human_gate: isHuman ? String(f.human_gate || "HUMAN_REQUIRED") : "",
      portal_step: String(f.portal_step || ""),
    };
  });

  return {
    application_id: String(rawPlan.application_id || ""),
    scheme_slug: String(rawPlan.scheme_slug || ""),
    integration_method: String(rawPlan.integration_method || ""),
    official_portal_url: String(rawPlan.official_portal_url || ""),
    application_url: String(rawPlan.application_url || ""),
    populated_fields: cleanFields,
    human_required_gates: Array.isArray(rawPlan.human_required_gates) ? rawPlan.human_required_gates : [],
    authorized_at: new Date().toISOString(),
  };
}

async function notifyOpenPortalTabs(plan) {
  try {
    const tabs = await chrome.tabs.query({
      url: ["https://pmkisan.gov.in/*", "http://127.0.0.1/*", "http://localhost/*"],
    });
    for (const tab of tabs) {
      if (tab.id) {
        chrome.tabs.sendMessage(tab.id, { type: "JANSAHAYAK_PLAN_UPDATED", plan }).catch(() => {});
      }
    }
  } catch {
    // Ignore tab query errors on closed windows
  }
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  const senderUrl = sender?.tab?.url || sender?.url || "";
  if (sender?.id !== chrome.runtime.id) {
    sendResponse({ ok: false, error: "Untrusted sender" });
    return false;
  }

  if (msg?.type === "JANSAHAYAK_SET_PLAN") {
    const clean = sanitizePlan(msg.plan);
    if (!clean) {
      sendResponse({ ok: false, error: "Invalid session plan" });
      return false;
    }
    chrome.storage.session
      .set({ [SESSION_KEY]: clean })
      .then(async () => {
        console.info(`[JanSahayak SW] Stored sanitized session plan scheme=${clean.scheme_slug} app=${clean.application_id}`);
        await notifyOpenPortalTabs(clean);
        sendResponse({ ok: true, application_id: clean.application_id });
      })
      .catch((err) => {
        console.error("[JanSahayak SW] Failed to store session plan:", err?.message || err);
        sendResponse({ ok: false, error: String(err) });
      });
    return true;
  }

  if (msg?.type === "JANSAHAYAK_GET_PLAN") {
    const extBase = chrome.runtime.getURL("");
    const allowedOrigin =
      !sender?.tab ||
      senderUrl.startsWith(extBase) ||
      /^https:\/\/pmkisan\.gov\.in\//i.test(senderUrl) ||
      /^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?\//i.test(senderUrl);
    if (!allowedOrigin) {
      sendResponse({ ok: false, plan: null });
      return false;
    }
    chrome.storage.session
      .get([SESSION_KEY])
      .then((data) => sendResponse({ ok: true, plan: data?.[SESSION_KEY] || null }))
      .catch(() => sendResponse({ ok: false, plan: null }));
    return true;
  }

  if (msg?.type === "JANSAHAYAK_CLEAR_PLAN") {
    chrome.storage.session
      .remove([SESSION_KEY])
      .then(async () => {
        console.info("[JanSahayak SW] Cleared session plan from ephemeral RAM");
        await notifyOpenPortalTabs(null);
        sendResponse({ ok: true });
      })
      .catch(() => sendResponse({ ok: false }));
    return true;
  }

  return false;
});
