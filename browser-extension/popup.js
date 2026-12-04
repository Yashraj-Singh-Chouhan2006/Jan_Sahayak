// JanSahayak MV3 Popup Script — consumes citizen-authorized ephemeral session handoff cleanly (no manual JSON paste required).
const stageCard = document.getElementById("stageCard");
const sessionCard = document.getElementById("sessionCard");
const planInput = document.getElementById("planInput");
const fillBtn = document.getElementById("fillBtn");
const scanAckBtn = document.getElementById("scanAckBtn");
const clearBtn = document.getElementById("clearBtn");
const allowOverwriteChk = document.getElementById("allowOverwriteChk");
const output = document.getElementById("output");

let loadedPlan = null;

async function ensureContentScriptAndSend(message) {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab?.id) throw new Error("No active browser tab detected.");
  await chrome.scripting.executeScript({
    target: { tabId: tab.id },
    files: ["content.js"],
  });
  return chrome.tabs.sendMessage(tab.id, message);
}

async function initPopup() {
  try {
    const resp = await chrome.runtime.sendMessage({ type: "JANSAHAYAK_GET_PLAN" });
    if (resp?.ok && resp.plan) {
      loadedPlan = resp.plan;
      const safeCount = (loadedPlan.populated_fields || []).filter(
        (f) => !f.human_gate && f.input_type !== "human_only" && f.value
      ).length;
      sessionCard.innerHTML = `<strong>Session Ready:</strong> ${loadedPlan.scheme_slug} (${safeCount} safe fields prepared from JanSahayak)`;
      fillBtn.disabled = false;
    } else {
      sessionCard.textContent = "No active JanSahayak handoff in RAM. Click 'Assist on Official Portal' in JanSahayak (or paste JSON below).";
    }
  } catch {
    sessionCard.textContent = "Session memory unavailable.";
  }

  try {
    const inspect = await ensureContentScriptAndSend({ type: "JANSAHAYAK_INSPECT_PAGE" });
    if (inspect?.stage) {
      const supported = Boolean(inspect.stage.is_registration_page);
      const simBadge = inspect.stage.is_local_simulation
        ? `<div style="color:#991b1b;font-weight:700;font-size:11px;margin-top:2px;">⚠️ LOCAL SIMULATION — NOT GOVERNMENT PORTAL</div>`
        : "";
      const expBadge = inspect.stage.session_expired
        ? `<div style="color:#b91c1c;font-weight:700;font-size:11px;margin-top:2px;">SESSION EXPIRED — Autofill Disabled</div>`
        : "";
      stageCard.innerHTML = `<strong>Page:</strong> ${inspect.stage.stage_label}<br/><span style="color:${supported ? "#15803d" : "#b91c1c"};font-size:11px;">${
        supported
          ? inspect.stage.is_pmkisan
            ? "Verified Official PM-KISAN Registration Page"
            : inspect.stage.is_local_simulation
              ? "Local PM-KISAN Stage 2 Simulation Harness"
              : "Controlled Local Portal Tab"
          : "Unsupported page — open https://pmkisan.gov.in/RegistrationFormupdated.aspx or local Stage 2 simulation"
      }</span>${simBadge}${expBadge}`;
      if (!supported || inspect.stage.session_expired) {
        fillBtn.disabled = true;
        output.textContent = inspect.stage.session_expired
          ? "SESSION_EXPIRED detected on portal. Reset or re-authenticate before autofilling."
          : "Navigate to https://pmkisan.gov.in/RegistrationFormupdated.aspx or local Stage 2 simulation.";
      }
    }
  } catch (err) {
    fillBtn.disabled = true;
    stageCard.innerHTML = `<strong>Unsupported Website / Restricted Tab</strong><br/><span style="color:#b91c1c;font-size:11px;">JanSahayak Co-Pilot only activates on https://pmkisan.gov.in/RegistrationFormupdated.aspx.</span>`;
    output.textContent = `Extension restricted on this tab: ${err.message || err}`;
  }
}

planInput.addEventListener("input", () => {
  fillBtn.disabled = !loadedPlan && !planInput.value.trim();
});

fillBtn.addEventListener("click", async () => {
  try {
    let plan = loadedPlan;
    const manualRaw = planInput.value.trim();
    if (manualRaw) {
      plan = JSON.parse(manualRaw);
      await chrome.runtime.sendMessage({ type: "JANSAHAYAK_SET_PLAN", plan });
      loadedPlan = plan;
    }
    if (!plan) {
      output.textContent = "Prepare an application in JanSahayak first.";
      return;
    }
    output.textContent = "Authorizing and populating non-sensitive verified controls...";
    const res = await ensureContentScriptAndSend({
      type: "JANSAHAYAK_FILL",
      plan,
      allow_overwrite: Boolean(allowOverwriteChk?.checked),
    });
    output.textContent = JSON.stringify(res, null, 2);
  } catch (err) {
    output.textContent = `Error: ${err.message || err}`;
  }
});

scanAckBtn.addEventListener("click", async () => {
  try {
    output.textContent = "Scanning visible confirmation page...";
    const res = await ensureContentScriptAndSend({ type: "JANSAHAYAK_SCAN_ACK" });
    output.textContent = JSON.stringify(res, null, 2);
  } catch (err) {
    output.textContent = `Error: ${err.message || err}`;
  }
});

clearBtn.addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ type: "JANSAHAYAK_CLEAR_PLAN" });
  loadedPlan = null;
  planInput.value = "";
  fillBtn.disabled = true;
  sessionCard.textContent = "Session cleared from ephemeral memory.";
  output.textContent = "Cleared.";
});

void initPopup();
