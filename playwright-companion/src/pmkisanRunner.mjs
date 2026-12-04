import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright-core";

const HUMAN_GATE_RE = /aadhaar|aadhar|captcha|capcha|otp|one[\s_-]*time|biometric|fingerprint|esign|consent|declaration|undertaking|sendotp|txtsrch/i;

const STATE_CODE_MAP = {
  AN: "ANDAMAN AND NICOBAR ISLANDS",
  AP: "ANDHRA PRADESH",
  AR: "ARUNACHAL PRADESH",
  AS: "ASSAM",
  BR: "BIHAR",
  CH: "CHANDIGARH",
  CG: "CHHATTISGARH",
  CT: "CHHATTISGARH",
  DL: "DELHI",
  GA: "GOA",
  GJ: "GUJARAT",
  HR: "HARYANA",
  HP: "HIMACHAL PRADESH",
  JK: "JAMMU AND KASHMIR",
  JH: "JHARKHAND",
  KA: "KARNATAKA",
  KL: "KERALA",
  LA: "LADAKH",
  LD: "LAKSHADWEEP",
  MP: "MADHYA PRADESH",
  MH: "MAHARASHTRA",
  MN: "MANIPUR",
  ML: "MEGHALAYA",
  MZ: "MIZORAM",
  NL: "NAGALAND",
  OD: "ODISHA",
  OR: "ODISHA",
  PY: "PUDUCHERRY",
  PB: "PUNJAB",
  RJ: "RAJASTHAN",
  SK: "SIKKIM",
  TN: "TAMIL NADU",
  TG: "TELANGANA",
  TS: "TELANGANA",
  DN: "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
  DD: "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
  DH: "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
  TR: "TRIPURA",
  UP: "UTTAR PRADESH",
  UK: "UTTARAKHAND",
  UT: "UTTARAKHAND",
  WB: "WEST BENGAL",
};

function norm(s) {
  return String(s || "")
    .toLowerCase()
    .replace(/[*_:()[\]]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Resolves system Chrome or Edge without storing any persistent user profile, cookies, or credentials.
 */
export async function launchEphemeralBrowser({ headless = false } = {}) {
  const preferred = process.env.JANSAHAYAK_BROWSER_CHANNEL;
  const channels = preferred ? [preferred, "msedge", "chrome"] : ["msedge", "chrome"];
  let lastErr = null;

  for (const channel of channels) {
    try {
      return await chromium.launch({
        channel,
        headless,
        args: ["--no-first-run", "--disable-extensions"],
      });
    } catch (err) {
      lastErr = err;
    }
  }
  try {
    return await chromium.launch({ headless });
  } catch (err) {
    throw lastErr || err;
  }
}

/**
 * Inspects visible inputs in the active Playwright Page and attempts label/selector matching
 * ONLY for safe, non-human-gate fields.
 */
export async function fillVisibleSafeFields(
  page,
  fields,
  state = { populated: [], skippedHumanGates: [], skippedUserEdited: [], missingControls: [] },
  options = { allowOverwrite: false }
) {
  if (!Array.isArray(state.skippedUserEdited)) state.skippedUserEdited = [];
  for (const field of fields) {
    if (field.human_gate || field.value === undefined || field.value === null || field.value === "") {
      if (!state.skippedHumanGates.includes(field.internal_field)) {
        state.skippedHumanGates.push(field.internal_field);
      }
      continue;
    }

    const hints = Array.isArray(field.portal_label_hints) ? field.portal_label_hints : [];
    const selectors = Array.isArray(field.verified_dom_selectors) ? field.verified_dom_selectors : [];

    // Locate input/select/textarea cleanly inside page using verified selector first, then accessible label matching.
    const result = await page.evaluate(
      ({ fieldName, val, hintsList, verifiedSelectors, humanGateSource, stateMap, allowOverwrite }) => {
        if (document.getElementById("stage2FormContainer")?.getAttribute("data-session-expired") === "true") {
          return { status: "session_expired", field: fieldName };
        }
        const humanRe = new RegExp(humanGateSource, "i");
        if (fieldName === "mobile_number") {
          const digits = String(val || "").replace(/\D/g, "");
          if (digits.length >= 10) val = digits.slice(-10);
        }
        const upperVal = String(val || "").toUpperCase().trim();
        if ((fieldName === "state_code" || stateMap[upperVal]) && stateMap[upperVal]) {
          val = stateMap[upperVal];
        }
        const normTxt = (t) =>
          String(t || "")
            .toLowerCase()
            .replace(/[*_:()[\]/.]/g, " ")
            .replace(/\s+/g, " ")
            .trim();

        const labelFor = (el) => {
          if (el.labels && el.labels.length > 0) {
            return Array.from(el.labels)
              .map((l) => l.innerText || l.textContent)
              .join(" ");
          }
          if (el.id) {
            const explicit = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
            if (explicit) return explicit.innerText || explicit.textContent || "";
          }
          const parentLbl = el.closest("label");
          if (parentLbl) return parentLbl.innerText || parentLbl.textContent || "";
          const aria = el.getAttribute("aria-label") || el.getAttribute("placeholder") || "";
          if (aria) return aria;
          // ASP.NET WebForms Bootstrap sibling label inside .form-group (no `for=` attr on live pmkisan.gov.in)
          const fg = el.closest(".form-group, .col-12, td, .field, .row");
          if (fg) {
            const lbls = Array.from(fg.querySelectorAll("label, .control-label, b, strong")).filter((l) => !l.contains(el));
            if (lbls.length === 1) return lbls[0].innerText || lbls[0].textContent || "";
          }
          return "";
        };

        let target = null;
        for (const sel of verifiedSelectors) {
          const found = document.querySelector(sel);
          if (found) {
            target = found;
            break;
          }
        }

        if (!target) {
          const isVisible = (el) => {
            if (el.disabled || el.type === "hidden" || el.type === "submit" || el.type === "button") return false;
            const st = window.getComputedStyle(el);
            return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
          };
          const controls = Array.from(document.querySelectorAll("input, select, textarea")).filter(isVisible);
          const cleanHints = hintsList.map(normTxt).filter(Boolean);
          // Exact accessible label match first (prevents e.g. "District" from matching "Sub-District")
          for (const hint of cleanHints) {
            target = controls.find((el) => {
              const lbl = normTxt(labelFor(el));
              const attr = normTxt(`${el.id} ${el.name}`);
              return lbl === hint || attr === hint;
            });
            if (target) break;
          }
          if (!target) {
            for (const hint of cleanHints) {
              target = controls.find((el) => {
                const lbl = normTxt(labelFor(el));
                const attr = normTxt(`${el.id} ${el.name}`);
                return lbl.includes(hint) || attr.includes(hint.replace(/\s+/g, "_")) || attr.includes(hint.replace(/\s+/g, ""));
              });
              if (target) break;
            }
          }
        }

        if (!target) {
          return { status: "not_visible", field: fieldName };
        }

        // Security check: refuse to populate any field whose DOM label or type looks like Aadhaar/CAPTCHA/OTP/Consent
        const domDescriptor = normTxt(`${target.id} ${target.name} ${labelFor(target)} ${target.type}`);
        if (target.type === "password" || target.type === "submit" || humanRe.test(domDescriptor)) {
          return { status: "blocked_human_gate", field: fieldName };
        }

        if (!allowOverwrite && target.tagName !== "SELECT" && target.type !== "radio" && target.type !== "checkbox" && target.value.trim() !== "") {
          return { status: "skipped_user_edited", field: fieldName };
        }

        const want = String(val);
        if (target.tagName === "SELECT") {
          const wantNorm = normTxt(want);
          const opt = Array.from(target.options).find(
            (o) => o.value !== "0" && o.value !== "" && (normTxt(o.value) === wantNorm || normTxt(o.textContent) === wantNorm || normTxt(o.textContent).includes(wantNorm))
          );
          if (!opt) {
            return { status: "option_not_loaded", field: fieldName, want };
          }
          if (target.value !== opt.value) {
            target.value = opt.value;
            target.dispatchEvent(new Event("change", { bubbles: true }));
            target.dispatchEvent(new Event("blur", { bubbles: true }));
          }
          return { status: "filled_select", field: fieldName };
        }

        if (target.type === "radio") {
          const radios = document.querySelectorAll(`input[type="radio"][name="${CSS.escape(target.name)}"]`);
          if (!allowOverwrite && Array.from(radios).some((r) => r.checked)) {
            return { status: "skipped_user_edited", field: fieldName };
          }
          const wantNorm = normTxt(want);
          for (const r of radios) {
            const rDesc = normTxt(`${r.value} ${labelFor(r)}`);
            if (rDesc.includes(wantNorm)) {
              r.checked = true;
              r.dispatchEvent(new Event("change", { bubbles: true }));
              return { status: "filled_radio", field: fieldName };
            }
          }
          return { status: "radio_option_missing", field: fieldName };
        }

        target.focus();
        target.value = want;
        target.dispatchEvent(new Event("input", { bubbles: true }));
        target.dispatchEvent(new Event("change", { bubbles: true }));
        target.dispatchEvent(new Event("blur", { bubbles: true }));
        return { status: "filled", field: fieldName };
      },
      {
        fieldName: field.internal_field,
        val: field.value,
        hintsList: hints,
        verifiedSelectors: selectors,
        humanGateSource: HUMAN_GATE_RE.source,
        stateMap: STATE_CODE_MAP,
        allowOverwrite: Boolean(options?.allowOverwrite),
      }
    );

    if (result.status === "session_expired") {
      state.portalState = "SESSION_EXPIRED";
      return state;
    }
    if (result.status === "skipped_user_edited") {
      if (!state.skippedUserEdited.includes(field.internal_field)) {
        state.skippedUserEdited.push(field.internal_field);
      }
    } else if (result.status === "blocked_human_gate") {
      if (!state.skippedHumanGates.includes(field.internal_field)) {
        state.skippedHumanGates.push(field.internal_field);
      }
    } else if (result.status.startsWith("filled")) {
      if (!state.populated.includes(field.internal_field)) {
        state.populated.push(field.internal_field);
      }
      if (result.status === "filled_select") {
        // Give cascading dependent dropdowns (District / Sub-District / Block / Village) time to update.
        await page.waitForTimeout(250);
      }
    } else {
      state.missingControls.push(result);
    }
  }
  return state;
}

/**
 * Inspects visible human gates and portal validation errors without interacting with blocked controls.
 */
export async function inspectPortalGatesAndErrors(page) {
  return page.evaluate((humanGateSource) => {
    const humanRe = new RegExp(humanGateSource, "i");
    const gates = [];
    for (const el of document.querySelectorAll("input, select, button")) {
      if (el.type === "hidden") continue;
      const lbl = el.labels?.[0]?.innerText || el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.id || el.name || "";
      if (humanRe.test(lbl) || humanRe.test(el.id) || humanRe.test(el.name)) {
        gates.push({
          tag: el.tagName.toLowerCase(),
          type: el.type || "",
          id: el.id || "",
          name: el.name || "",
          label: lbl.trim(),
        });
      }
    }
    const validationErrors = [];
    for (const errEl of document.querySelectorAll(
      '#ContentPlaceHolder1_lblErrormsg, #ContentPlaceHolder1_lblSessionError, [aria-invalid="true"], .validation-error, .field-error, [data-validation-error="true"]'
    )) {
      if (errEl.classList?.contains("hidden")) continue;
      const txt = (errEl.innerText || errEl.textContent || "").trim();
      if (txt) validationErrors.push(txt);
    }
    return { gates, validationErrors };
  }, HUMAN_GATE_RE.source);
}

/**
 * Orchestrates user-controlled multi-stage browser assistance for PM-KISAN or guided portals.
 * Never submits forms on its own, never bypasses CAPTCHA/OTP/Aadhaar/Consent, and never persists cookies.
 */
export async function runAssistSession({
  page,
  sessionPlan,
  targetUrl,
  allowOverwrite = false,
  fileUploads = {},
  onStage1HumanGate,
  onFinalHumanReview,
  onAfterHumanSubmit,
}) {
  if (!sessionPlan || !Array.isArray(sessionPlan.populated_fields)) {
    throw new Error("Invalid sessionPlan: missing populated_fields");
  }
  const dest = targetUrl || sessionPlan.application_url || sessionPlan.official_portal_url;
  if (!dest) {
    throw new Error("Target portal URL is required");
  }

  await page.goto(dest, { waitUntil: "domcontentloaded" });

  const telemetry = {
    portalState: "PORTAL_OPENED",
    populated: [],
    skippedHumanGates: [],
    skippedUserEdited: [],
    missingControls: [],
    uploadedDocuments: [],
    validationErrors: [],
    externalRef: "",
    acknowledgementText: "",
    portalUrl: "",
    statusVerificationSource: "",
  };

  // Abort cleanly if session is already expired on the page
  const expiredBeforeStart = await page.evaluate(
    () => document.getElementById("stage2FormContainer")?.getAttribute("data-session-expired") === "true"
  );
  if (expiredBeforeStart) {
    const errInspect = await inspectPortalGatesAndErrors(page);
    telemetry.portalState = "SESSION_EXPIRED";
    telemetry.validationErrors.push(...errInspect.validationErrors);
    return telemetry;
  }

  // Stage 1: Fill non-sensitive Stage 1 fields (e.g., Mobile, State dropdown)
  const stage1Fields = sessionPlan.populated_fields.filter((f) => f.portal_step === "stage_1_otp_gate" || f.portal_step === "step1_initial_gate");
  await fillVisibleSafeFields(page, stage1Fields, telemetry, { allowOverwrite });

  const stage1Inspection = await inspectPortalGatesAndErrors(page);
  telemetry.validationErrors.push(...stage1Inspection.validationErrors);

  // HARD STOP at Stage 1 Gate ONLY when Stage 1 auth controls (Aadhaar / CAPTCHA / OTP) are actually rendered
  const stage1AuthGates = stage1Inspection.gates.filter((g) => /aadhaar|aadhar|captcha|capcha|otp|txtsrch/i.test(`${g.id} ${g.name} ${g.label}`));
  if (stage1AuthGates.length > 0) {
    telemetry.portalState = "AWAITING_USER_ACTION";
    if (typeof onStage1HumanGate === "function") {
      await onStage1HumanGate({ page, gates: stage1AuthGates, telemetry });
    }
  }

  // Stage 2: Main registration form fields & cascading dropdowns (ordered carefully so parent dropdowns run first)
  const stage2Fields = sessionPlan.populated_fields.filter((f) => f.portal_step !== "stage_1_otp_gate" && f.portal_step !== "step1_initial_gate");
  // Pass 1 fills top-level dropdowns/fields; Pass 2 fills dependent child dropdowns after cascade resolves.
  const independentFields = stage2Fields.filter((f) => !f.depends_on);
  const dependentFields = stage2Fields.filter((f) => Boolean(f.depends_on));

  await fillVisibleSafeFields(page, independentFields, telemetry, { allowOverwrite });
  telemetry.missingControls = []; // reset before dependent cascade pass
  await fillVisibleSafeFields(page, dependentFields, telemetry, { allowOverwrite });

  if (telemetry.portalState === "SESSION_EXPIRED") {
    return telemetry;
  }

  // Conditional document uploads if provided by citizen locally via file inputs
  for (const [docKey, filePath] of Object.entries(fileUploads || {})) {
    if (!filePath || !fs.existsSync(filePath)) continue;
    const selector = `input[type="file"][name*="${docKey}" i], input[type="file"][id*="${docKey}" i]`;
    const fileInput = page.locator(selector).first();
    if ((await fileInput.count()) > 0) {
      await fileInput.setInputFiles(filePath);
      telemetry.uploadedDocuments.push({ docKey, filename: path.basename(filePath) });
    }
  }

  const stage2Inspection = await inspectPortalGatesAndErrors(page);
  telemetry.validationErrors = stage2Inspection.validationErrors;

  if (telemetry.validationErrors.length > 0) {
    telemetry.portalState = "FAILED";
    return telemetry;
  }

  // HARD PAUSE BEFORE FINAL SUBMIT: Require explicit citizen review + self-declaration + citizen click
  telemetry.portalState = "READY_FOR_FINAL_REVIEW";
  const finalApproval =
    typeof onFinalHumanReview === "function"
      ? await onFinalHumanReview({ page, telemetry, humanGates: stage2Inspection.gates })
      : { approved: false };

  if (!finalApproval?.approved) {
    telemetry.portalState = "AWAITING_USER_ACTION";
    return telemetry;
  }

  if (typeof onAfterHumanSubmit === "function") {
    await onAfterHumanSubmit({ page, telemetry });
  }

  // Extract acknowledgement ONLY if page shows post-submit confirmation content
  const ack = await page.evaluate(() => {
    const ackNode = document.querySelector("[data-acknowledgement], #acknowledgementBox, .acknowledgement");
    const txt = ackNode ? ackNode.innerText : document.body?.innerText || "";
    const m = txt.match(/(?:Registration|Acknowledgement|Reference)\s*(?:No\.?|ID|Number)\s*[:#-]?\s*([A-Z0-9/_-]{5,32})/i);
    return {
      href: window.location.href,
      text: (txt || "").trim().slice(0, 500),
      ref: m ? m[1] : "",
    };
  });

  if (ack.ref && !ack.ref.toUpperCase().startsWith("JS-")) {
    const isSimulatedRef = ack.ref.toUpperCase().startsWith("SIMULATED-");
    telemetry.portalState = isSimulatedRef ? "SIMULATED_SUBMITTED" : "SUBMITTED";
    telemetry.externalRef = ack.ref;
    telemetry.acknowledgementText = ack.text;
    telemetry.portalUrl = ack.href;
    telemetry.statusVerificationSource = isSimulatedRef
      ? "local_simulation_acknowledgement"
      : "official_portal_acknowledgement";
  }

  return telemetry;
}

// CLI mode: `node src/pmkisanRunner.mjs <sessionPlan.json>` launches visible Chrome/Edge with zero persistent storage.
if (import.meta.url === `file://${process.argv[1]?.replace(/\\/g, "/")}`) {
  const planPath = process.argv[2];
  if (!planPath) {
    console.error("Usage: node src/pmkisanRunner.mjs <session-plan.json>");
    process.exit(1);
  }
  const plan = JSON.parse(fs.readFileSync(planPath, "utf8"));
  const browser = await launchEphemeralBrowser({ headless: false });
  const context = await browser.newContext({ acceptDownloads: false }); // zero persisted cookies/storageState
  const page = await context.newPage();

  console.log("[JanSahayak Companion] Opening official portal in visible ephemeral browser:", plan.application_url);
  console.log("[JanSahayak Companion] STOP rules active: CAPTCHA, OTP, Aadhaar, Consent & Submit are strictly manual.");

  const res = await runAssistSession({
    page,
    sessionPlan: plan,
    onStage1HumanGate: async () => {
      console.log("[JanSahayak Companion] Paused at Stage 1 Gate. Complete Aadhaar/CAPTCHA/OTP in browser, then press Enter in terminal when Stage 2 appears...");
      await new Promise((resolve) => process.stdin.once("data", resolve));
    },
    onFinalHumanReview: async () => {
      console.log("[JanSahayak Companion] READY_FOR_FINAL_REVIEW. Inspect all fields, check Self-Declaration, and Submit manually in browser. Press Enter after completion (or Ctrl+C to abort)...");
      await new Promise((resolve) => process.stdin.once("data", resolve));
      return { approved: true };
    },
  });

  console.log(JSON.stringify(res, null, 2));
  await browser.close();
}
