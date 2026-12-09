import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { chromium } from "playwright-core";
import {
  runUniversalAutomation,
  consultAIMonitorSupervisor,
  executeSearchBoxAction,
  executeClickableAction,
} from "./universalAgent.mjs";
import { inspectUniversalForm } from "./formUnderstanding.mjs";
import { resolveSchemeConfig } from "./schemeConfigs.mjs";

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
export async function launchEphemeralBrowser({ headless = false, slowMo = 0 } = {}) {
  const preferred = process.env.JANSAHAYAK_BROWSER_CHANNEL;
  const channels = preferred ? [preferred, "chrome", "msedge"] : ["chrome", "msedge"];
  let lastErr = null;

  for (const channel of channels) {
    try {
      return await chromium.launch({
        channel,
        headless,
        slowMo,
        args: ["--no-first-run", "--disable-extensions", "--start-maximized", "--disable-blink-features=AutomationControlled"],
      });
    } catch (err) {
      lastErr = err;
    }
  }
  try {
    return await chromium.launch({ headless, slowMo });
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

async function ensureAgentCursor(page) {
  try {
    await page.evaluate(() => {
      if (document.getElementById("jansahayak-cursor")) return;
      const cur = document.createElement("div");
      cur.id = "jansahayak-cursor";
      cur.style.cssText =
        "position:fixed;left:40px;top:40px;z-index:2147483647;pointer-events:none;transition:left 0.45s cubic-bezier(0.22,1,0.36,1),top 0.45s cubic-bezier(0.22,1,0.36,1),transform 0.15s ease;filter:drop-shadow(0 3px 6px rgba(0,0,0,0.45));";
      cur.innerHTML =
        '<svg width="30" height="30" viewBox="0 0 24 24" fill="none"><path d="M4 2L20 11.5L12.5 13.8L9.5 21L4 2Z" fill="#e86c1f" stroke="#ffffff" stroke-width="1.8" stroke-linejoin="round"/></svg>';
      document.body.appendChild(cur);
    });
  } catch {}
}

async function moveCursorToLocator(page, locator, isClick = false) {
  try {
    await ensureAgentCursor(page);
    const box = await locator.boundingBox();
    if (!box) return;
    const tx = Math.round(box.x + box.width / 2);
    const ty = Math.round(box.y + box.height / 2);
    await page.evaluate(
      ({ x, y, click }) => {
        const cur = document.getElementById("jansahayak-cursor");
        if (!cur) return;
        cur.style.left = `${x}px`;
        cur.style.top = `${y}px`;
        if (click) {
          setTimeout(() => {
            cur.style.transform = "scale(0.82)";
            const ripple = document.createElement("div");
            ripple.style.cssText = `position:fixed;left:${x - 16}px;top:${y - 16}px;width:32px;height:32px;border-radius:50%;border:3px solid #e86c1f;z-index:2147483646;pointer-events:none;opacity:0.9;transition:transform 0.4s ease,opacity 0.4s ease;`;
            document.body.appendChild(ripple);
            requestAnimationFrame(() => {
              ripple.style.transform = "scale(2.1)";
              ripple.style.opacity = "0";
            });
            setTimeout(() => {
              cur.style.transform = "scale(1)";
              ripple.remove();
            }, 380);
          }, 420);
        }
      },
      { x: tx, y: ty, click: isClick }
    );
    await page.waitForTimeout(isClick ? 850 : 500);
  } catch {}
}

async function showAgentHUD(page, message) {
  try {
    await page.evaluate((msg) => {
      let hud = document.getElementById("jansahayak-live-hud");
      if (!hud) {
        hud = document.createElement("div");
        hud.id = "jansahayak-live-hud";
        hud.style.cssText =
          "position:fixed;bottom:20px;right:20px;z-index:2147483647;background:#0f294a;color:#fff;padding:12px 18px;border-radius:14px;font-family:system-ui,sans-serif;font-size:14px;font-weight:600;box-shadow:0 10px 30px rgba(0,0,0,0.3);border:2px solid #e86c1f;max-width:360px;";
        document.body.appendChild(hud);
      }
      hud.textContent = "🤖 JanSahayak: " + msg;
    }, message);
  } catch {}
}

async function highlightElement(locator, color = "#e86c1f") {
  try {
    await locator.scrollIntoViewIfNeeded();
    await locator.evaluate((el, c) => {
      el.style.outline = `3px solid ${c}`;
      el.style.outlineOffset = "2px";
      el.style.transition = "outline 0.2s ease";
    }, color);
  } catch {}
}

async function typeVisibly(page, locator, text, delayMs = 75) {
  await highlightElement(locator, "#e86c1f");
  await moveCursorToLocator(page, locator, true);
  await locator.click({ timeout: 6000, force: true }).catch(() => {});
  await locator.fill("").catch(() => {});
  await locator.pressSequentially(text, { delay: delayMs });
  await page.waitForTimeout(350);
}

async function clickVisibly(page, locator) {
  await highlightElement(locator, "#0d9488");
  await moveCursorToLocator(page, locator, true);
  await Promise.all([
    page.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {}),
    locator.click({ timeout: 6000, force: true }).catch(() => {}),
  ]);
  await page.waitForTimeout(1200);
  await ensureAgentCursor(page);
}

export async function isErrorOr404Page(page, resp) {
  if (resp && resp.status() >= 400) return true;
  try {
    const info = await page.evaluate(() => {
      const title = (document.title || "").toLowerCase();
      const body = (document.body?.innerText || "").slice(0, 2500).toLowerCase();
      return { url: location.href.toLowerCase(), title, body };
    });
    if (/\/errorpages\/|filenotfound|chrome-error:\/\/|about:blank/i.test(info.url)) return true;
    const re =
      /\b404\b|file or directory not found|page not found|page is not available|errorpage|not found|this page doesn.?t exist|cannot be found|the url you requested has been blocked|access denied|service unavailable|under maintenance|something went wrong/i;
    return re.test(info.title) || (info.body.length < 2500 && re.test(info.body));
  } catch {
    return true;
  }
}

function decodeSearchHref(rawHref = "") {
  try {
    if (rawHref.includes("uddg=")) {
      const u = new URL(rawHref, "https://duckduckgo.com");
      const target = u.searchParams.get("uddg");
      if (target) return decodeURIComponent(target);
    }
    const ruMatch = rawHref.match(/\/RU=([^/]+)/i);
    if (ruMatch && ruMatch[1]) {
      return decodeURIComponent(ruMatch[1]);
    }
  } catch {}
  return rawHref;
}

export async function searchAndOpenWorkingPortal(context, page, plan, badUrl = "") {
  let curPage = page;
  const schemeQuery = (plan?.scheme_name_en || plan?.scheme_slug || "").trim();
  if (!schemeQuery) return { ok: false, page: curPage };

  const rankCandidates = (items = []) => {
    const cleanBad = String(badUrl || "").toLowerCase().replace(/\/+$/, "");
    const seen = new Set();
    const scored = [];
    for (const item of items) {
      const url = decodeSearchHref(item.href || "").trim();
      if (!url.startsWith("http") || seen.has(url)) continue;
      if (/\.(pdf|docx?|xlsx?|zip|jpg|png)(\?|$)/i.test(url)) continue;
      if (/facebook\.com|twitter\.com|x\.com|youtube\.com|instagram\.com|linkedin\.com|wikipedia\.org/i.test(url)) continue;
      seen.add(url);

      let score = 0;
      const lowUrl = url.toLowerCase();
      const lowTxt = (item.text || "").toLowerCase();
      if (cleanBad && lowUrl.replace(/\/+$/, "") === cleanBad) score -= 200;
      if (/^https?:\/\/(www\.)?myscheme\.gov\.in\/?$/i.test(lowUrl)) score -= 120;
      if (/^https?:\/\/(www\.)?myscheme\.gov\.in\/schemes\//i.test(lowUrl)) score += 85;
      if (/\.gov\.in|\.nic\.in/i.test(lowUrl)) score += 60;
      if (/apply|regist|login|public\/|checkeligibility|otrapplication|self|beneficiary|status/i.test(lowUrl + " " + lowTxt)) score += 35;
      if (/\/portal\/portal\/?$|https?:\/\/[^/]+\/?$/i.test(lowUrl)) score -= 15;
      if (/faq|guidelines|pdf|brochure|manual/i.test(lowUrl + " " + lowTxt)) score -= 20;
      scored.push({ url, text: item.text || "", score });
    }
    return scored.sort((a, b) => b.score - a.score);
  };

  const tryOpenCandidateList = async (candidates, sourceLabel) => {
    for (const cand of candidates.slice(0, 4)) {
      try {
        await showAgentHUD(curPage, `${sourceLabel}: Trying ${new URL(cand.url).hostname}...`);
        const resp = await curPage.goto(cand.url, { waitUntil: "commit", timeout: 18000 }).catch(() => null);
        if (!resp) continue;
        await curPage.waitForLoadState("domcontentloaded", { timeout: 12000 }).catch(() => {});
        await curPage.waitForTimeout(800);
        if (!(await isErrorOr404Page(curPage, resp))) {
          await ensureAgentCursor(curPage);
          await showAgentHUD(curPage, `Opened working portal: ${new URL(curPage.url()).hostname}`);
          return true;
        }
      } catch {}
    }
    return false;
  };

  // 1. DuckDuckGo HTML / Lite + Yahoo Search (server-rendered HTML fallback)
  for (const engine of [
    { label: "Search (DDG HTML)", home: "https://html.duckduckgo.com/html/", inputSel: 'input[name="q"]', resSel: "a.result__a, a.result__url" },
    { label: "Search (DDG Lite)", home: "https://lite.duckduckgo.com/lite/", inputSel: 'input[name="q"]', resSel: "a.result-link" },
    { label: "Search (Yahoo)", home: "https://search.yahoo.com/", inputSel: 'input[name="p"], input[type="search"]', resSel: "#web ol.searchCenterMiddle h3 a, #web li a[href^='http']" },
  ]) {
    try {
      const query = `${schemeQuery} apply online official portal gov.in`;
      await showAgentHUD(curPage, `Searching working official portal via ${engine.label}...`);
      const r = await curPage.goto(engine.home, { waitUntil: "domcontentloaded", timeout: 14000 }).catch(() => null);
      if (!r || r.status() >= 400) continue;
      const box = curPage.locator(engine.inputSel).first();
      if ((await box.count()) > 0 && (await box.isVisible().catch(() => false))) {
        await typeVisibly(curPage, box, query, 30);
        await box.press("Enter");
        await curPage.locator(engine.resSel).first().waitFor({ timeout: 10000 }).catch(() => {});
        await curPage.waitForTimeout(600);
      }
      let rawResults = await curPage
        .locator(engine.resSel)
        .evaluateAll((els) => els.slice(0, 12).map((a) => ({ text: (a.innerText || "").trim(), href: a.getAttribute("href") || a.href || "" })))
        .catch(() => []);
      if (rawResults.length === 0) {
        const directQueryUrl = `${engine.home}?q=${encodeURIComponent(query)}`;
        await curPage.goto(directQueryUrl, { waitUntil: "domcontentloaded", timeout: 14000 }).catch(() => null);
        await curPage.locator(engine.resSel).first().waitFor({ timeout: 8000 }).catch(() => {});
        rawResults = await curPage
          .locator(engine.resSel)
          .evaluateAll((els) => els.slice(0, 12).map((a) => ({ text: (a.innerText || "").trim(), href: a.getAttribute("href") || a.href || "" })))
          .catch(() => []);
      }
      const ranked = rankCandidates(rawResults);
      if (ranked.length > 0 && (await tryOpenCandidateList(ranked, engine.label))) {
        return { ok: true, page: curPage, usedSearch: engine.label };
      }
    } catch (err) {
      console.warn(`[JanSahayak Search] ${engine.label} warning:`, err?.message || err);
    }
  }

  // 2. Fallback: MyScheme search (uses exact header query input, ignoring facet-* sidebar filters)
  try {
    const cleanQuery = schemeQuery.replace(/\s*\([^)]*\)\s*/g, " ").replace(/\s+/g, " ").trim();
    await showAgentHUD(curPage, `Fallback search on MyScheme for "${cleanQuery}"...`);
    const r = await curPage.goto("https://www.myscheme.gov.in/search", { waitUntil: "commit", timeout: 22000 }).catch(() => null);
    await curPage.waitForLoadState("domcontentloaded", { timeout: 14000 }).catch(() => {});
    if (r && r.status() < 400) {
      await curPage.locator('input[name="query"], input[placeholder="Search"]').first().waitFor({ timeout: 9000 }).catch(() => {});
      const searchBox = curPage.locator('input[name="query"]:visible, input[placeholder="Search"]:visible, input[type="search"]:visible').first();
      if ((await searchBox.count()) > 0 && (await searchBox.isVisible().catch(() => false))) {
        await typeVisibly(curPage, searchBox, cleanQuery || schemeQuery);
        await searchBox.press("Enter");
        await curPage.locator('a[href*="/schemes/"]').first().waitFor({ timeout: 9000 }).catch(() => {});
        await curPage.waitForTimeout(1200);
        const rawLinks = await curPage
          .locator('a[href*="/schemes/"]')
          .evaluateAll((els) => els.slice(0, 10).map((a) => ({ text: (a.innerText || "").trim(), href: a.href })))
          .catch(() => []);
        const ranked = rankCandidates(rawLinks);
        if (ranked.length > 0 && (await tryOpenCandidateList(ranked, "MyScheme"))) {
          return { ok: true, page: curPage, usedSearch: "MyScheme" };
        }
      }
    }
  } catch (err) {
    console.warn("[JanSahayak Companion] MyScheme search fallback failed:", err?.message || err);
  }
  return { ok: false, page: curPage };
}

export async function advanceToFormPage(context, page, plan, cfg = null) {
  let curPage = page;
  const schemeName = (plan?.scheme_name_en || cfg?.schemeNameEn || plan?.scheme_slug || "").trim();
  const apiBase = process.env.JANSAHAYAK_API_BASE || "";
  const preferredCtas = cfg?.navigationEntry?.landingCtas || cfg?.navigationEntry?.homeCardKeywords || [];
  const navHistory = [];
  const searchedUrls = new Set();

  // Dismiss benign site cookie banners (never touches application/Aadhaar consent checkboxes!)
  try {
    const cookieBtn = curPage.locator('button:visible, a:visible').filter({ hasText: /^accept all cookies$|^accept cookies$|^got it$/i }).first();
    if ((await cookieBtn.count()) > 0) {
      await cookieBtn.click({ timeout: 2500 }).catch(() => {});
      await curPage.waitForTimeout(400);
    }
  } catch {}

  for (let hop = 0; hop < 4; hop++) {
    try {
      await ensureAgentCursor(curPage);
      const snapshot = await curPage.evaluate((prefList) => {
        const isVis = (el) => {
          if (!el || el.disabled || el.type === "hidden") return false;
          const st = window.getComputedStyle(el);
          return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
        };
        const formControls = Array.from(document.querySelectorAll("input, select, textarea, mat-select, mat-radio-group, [role='radiogroup']")).filter((el) => {
          if (el.disabled || el.type === "hidden" || el.type === "search" || el.type === "button" || el.type === "submit" || el.type === "image") return false;
          const sig = `${el.id || ""} ${el.name || ""} ${el.getAttribute("placeholder") || ""}`.toLowerCase();
          if (/^query$|facet-|\bmainsearch\b|site-search|search\s*-\s*keyword|^search here$|^type here|^ddllanguage$/i.test(sig) || el.id === "kval" || /^lang/i.test(sig)) {
            return false;
          }
          if (isVis(el)) return true;
          if (el.type === "radio" && el.id) {
            const lbl = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
            if (lbl && isVis(lbl)) return true;
          }
          return false;
        });

        const clickables = Array.from(document.querySelectorAll('a, button, [role="button"]'));
        const candidates = [];
        clickables.forEach((el, idx) => {
          const vis = isVis(el);
          const href = el.getAttribute("href") || "";
          const rawText = el.innerText || el.textContent || el.getAttribute("aria-label") || "";
          const txt = rawText.replace(/\s+/g, " ").trim();
          const hasNavHref = el.tagName === "A" && href && href !== "#" && !href.startsWith("javascript:");
          // Include hidden <a href="..."> only inside collapsed dropdown menus when it carries a clear target path!
          if (!vis && !hasNavHref) return;
          if (!txt || txt.length < 2 || txt.length > 95) return;
          if (/\.pdf(\?|$)|faq|contact\s*us|twitter|facebook|youtube|disclaimer|privacy\s*policy|grievances|rti|csc|mis\s*login|udyamimitra|admin\s*login|msme\s*login|dfs\s*login|state\/\s*ut\s*login|sidbi|mopr|gram\s*pradhan|ulb|dpa|slbc|india\s*post|visit\s*umang/i.test(txt + " " + href)) return;
          el.setAttribute("data-js-idx", String(idx));
          let score = 0;
          const low = (txt + " " + href).toLowerCase();
          for (const pref of prefList || []) {
            if (pref && low.includes(pref.toLowerCase())) score += 45;
          }
          if (/applicant.*login|beneficiary.*login|common registration|apply\s*now|apply\s*online|new\s*registration|self\s*registration|check\s*eligibility|know\s*your\s*ration|register\s*yourself|login-page|frmpublicgetmyrcdetails/i.test(low)) {
            score += 35;
          } else if (/apply|register|enroll|beneficiary|farmer\s*corner|citizen|login/i.test(low)) {
            score += 12;
          }
          if (/myscheme\.gov\.in/i.test(location.href) && (txt.toLowerCase() === "sign in" || txt.toLowerCase() === "login")) {
            score -= 50;
          }
          if (href === "#" || href.startsWith("javascript:")) score -= 10;
          if (vis) score += 5;
          candidates.push({ index: idx, tag: el.tagName.toLowerCase(), text: txt, href, vis, score });
        });
        candidates.sort((a, b) => b.score - a.score);
        return {
          current_url: location.href,
          page_title: document.title || "",
          form_inputs_count: formControls.length,
          top_candidates: candidates.slice(0, 30),
        };
      }, preferredCtas);

      // Already on an interactive form/eligibility/gate route!
      if (snapshot.form_inputs_count >= 1) {
        return curPage;
      }

      // If no high-confidence CTA is directly scored (or on MyScheme homepage/search directory), consult Multimodal Gemini AI Supervisor first!
      const topScore = snapshot.top_candidates[0]?.score || 0;
      if (apiBase && (topScore < 40 || /myscheme\.gov\.in\/?$|myscheme\.gov\.in\/search/i.test(snapshot.current_url))) {
        const formSnap = await inspectUniversalForm(curPage, context, { inspectCustomDropdowns: false }).catch(() => null);
        if (formSnap) {
          const dec = await consultAIMonitorSupervisor({
            page: curPage,
            schemeIdentifier: plan?.scheme_slug || schemeName,
            sessionPlan: plan || {},
            formSnapshot: formSnap,
            passNumber: hop + 1,
            history: navHistory,
            apiBase,
          });
          if (dec?.mode === "SEARCH" && dec.search_index >= 0 && !searchedUrls.has(snapshot.current_url)) {
            searchedUrls.add(snapshot.current_url);
            navHistory.push(`SEARCH:${snapshot.current_url}`);
            await showAgentHUD(curPage, dec.user_message || `Searching "${dec.search_query}"...`);
            const ok = await executeSearchBoxAction(curPage, dec.search_index, dec.search_query);
            if (ok) continue;
          }
          if (dec?.mode === "NAVIGATE" && dec.click_index >= 0) {
            navHistory.push(`NAV:${snapshot.current_url}->${dec.click_index}`);
            await showAgentHUD(curPage, dec.user_message || "Opening scheme page...");
            const res = await executeClickableAction(curPage, context, dec.click_index);
            if (res.clicked) {
              curPage = res.page;
              continue;
            }
          }
          if (dec?.mode === "SCROLL_DOWN") {
            navHistory.push(`SCROLL:${snapshot.current_url}`);
            await curPage.evaluate(() => window.scrollBy({ top: 480, behavior: "smooth" })).catch(() => {});
            await curPage.waitForTimeout(700);
            continue;
          }
        }
      }

      const bestCand = snapshot.top_candidates[0]?.score > 0 ? snapshot.top_candidates[0] : null;
      let bestIdx = bestCand ? bestCand.index : -1;
      let bestHref = bestCand?.href || "";
      let bestVis = Boolean(bestCand?.vis);
      let reason = bestCand?.text || "";

      if (bestIdx < 0 && apiBase) {
        try {
          const resp = await fetch(`${apiBase}/api/v1/portal/next-action`, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              scheme_name: schemeName,
              current_url: snapshot.current_url,
              page_title: snapshot.page_title,
              form_inputs_count: snapshot.form_inputs_count,
              elements: snapshot.top_candidates,
            }),
          });
          if (resp.ok) {
            const dec = await resp.json();
            if (dec.action === "click" && dec.element_index >= 0) {
              bestIdx = dec.element_index;
              const matched = snapshot.top_candidates.find((c) => c.index === bestIdx);
              bestHref = matched?.href || "";
              bestVis = matched ? Boolean(matched.vis) : true;
              reason = dec.reason || "Navigating to portal application form";
            }
          }
        } catch {}
      }

      if (bestIdx >= 0) {
        if (!bestVis && bestHref && bestHref !== "#" && !bestHref.startsWith("javascript:")) {
          const nextUrl = new URL(bestHref, curPage.url()).href;
          await showAgentHUD(curPage, `Opening "${reason}"...`);
          await curPage.goto(nextUrl, { waitUntil: "commit", timeout: 22000 }).catch(() => {});
          await curPage.waitForLoadState("domcontentloaded", { timeout: 12000 }).catch(() => {});
          await curPage.waitForTimeout(1200);
          continue;
        }
        const target = curPage.locator(`[data-js-idx="${bestIdx}"]`).first();
        if ((await target.count()) > 0 && (await target.isVisible().catch(() => false))) {
          await showAgentHUD(curPage, `Opening "${reason}"...`);
          await highlightElement(target, "#0d9488");
          await moveCursorToLocator(curPage, target, true);
          const popupPromise = context.waitForEvent("page", { timeout: 4500 }).catch(() => null);
          await target.click({ timeout: 6000, force: true }).catch(() => {});
          const popup = await popupPromise;
          if (popup) {
            await popup.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
            curPage = popup;
          } else {
            await curPage.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
            await curPage.waitForTimeout(1400);
          }
          continue;
        }
      }
      break;
    } catch (err) {
      console.warn("[JanSahayak Portal Nav] hop warning:", err?.message || err);
      break;
    }
  }
  return curPage;
}

function writeInitialOrSyncStatus(statusPath, url, message = "") {
  if (!statusPath) return;
  try {
    let payload = {
      state: "DISCOVERING",
      portal_url: url || "",
      human_action_message: message || `Opening ${url || "official portal"}...`,
    };
    if (fs.existsSync(statusPath)) {
      const existing = JSON.parse(fs.readFileSync(statusPath, "utf8"));
      if (existing && typeof existing === "object") {
        payload = {
          ...existing,
          portal_url: url || existing.portal_url || "",
        };
        if (message) {
          payload.human_action_message = message;
        }
      }
    }
    const tmp = statusPath + ".tmp";
    fs.writeFileSync(tmp, JSON.stringify(payload, null, 2));
    fs.renameSync(tmp, statusPath);
  } catch {}
}

export async function navigateUniversalPortal(context, page, plan, cfg = null, options = {}) {
  let curPage = page;
  const statusPath = options?.statusPath || "";
  const candidateUrl = (plan?.application_url || cfg?.navigationEntry?.schemePageUrl || cfg?.officialPortalUrl || plan?.official_portal_url || "").trim();
  const isMySchemePlaceholder = /^https?:\/\/(www\.)?myscheme\.gov\.in\/?$/i.test(candidateUrl);

  if (candidateUrl && !isMySchemePlaceholder) {
    try {
      await showAgentHUD(curPage, `Opening ${new URL(candidateUrl).hostname}...`);
    } catch {}
    writeInitialOrSyncStatus(statusPath, candidateUrl, `Opening ${candidateUrl}...`);
    const resp = await curPage.goto(candidateUrl, { waitUntil: "commit", timeout: 28000 }).catch(() => null);
    if (resp) {
      await curPage.waitForLoadState("domcontentloaded", { timeout: 14000 }).catch(() => {});
      await curPage.waitForTimeout(1200);
    }
    const curUrl = curPage.url();
    const validHttp = /^https?:\/\//i.test(curUrl) && !/chrome-error:\/\/|about:blank/i.test(curUrl);
    if ((resp || validHttp) && !(await isErrorOr404Page(curPage, resp))) {
      writeInitialOrSyncStatus(statusPath, curUrl);
      curPage = await advanceToFormPage(context, curPage, plan, cfg);
      writeInitialOrSyncStatus(statusPath, curPage.url());
      return { page: curPage, usedSearchFallback: false };
    }
    await showAgentHUD(curPage, "Dataset link broken/404! Auto-searching working official portal...");
  }

  const searched = await searchAndOpenWorkingPortal(context, curPage, plan, candidateUrl);
  curPage = searched.page;
  if (searched.ok) {
    writeInitialOrSyncStatus(statusPath, curPage.url());
    curPage = await advanceToFormPage(context, curPage, plan, cfg);
    writeInitialOrSyncStatus(statusPath, curPage.url());
    return { page: curPage, usedSearchFallback: true };
  }

  // Last resort if search engine blocked/failed AND plan carries a dedicated `/schemes/<slug>` MyScheme URL
  const mySchemeUrl = (plan?.myscheme_url || "").trim();
  if (mySchemeUrl && /myscheme\.gov\.in\/schemes\//i.test(mySchemeUrl) && mySchemeUrl !== candidateUrl) {
    const mr = await curPage.goto(mySchemeUrl, { waitUntil: "commit", timeout: 22000 }).catch(() => null);
    await curPage.waitForLoadState("domcontentloaded", { timeout: 12000 }).catch(() => {});
    if (mr && !(await isErrorOr404Page(curPage, mr))) {
      curPage = await advanceToFormPage(context, curPage, plan, cfg);
      writeInitialOrSyncStatus(statusPath, curPage.url());
      return { page: curPage, usedSearchFallback: true };
    }
  }
  return { page: curPage, usedSearchFallback: searched.ok };
}

async function clickApplyIfLandingPage(context, page, plan) {
  let curPage = page;
  const schemeName = (plan?.scheme_name_en || plan?.scheme_slug || "").trim();
  const apiBase = process.env.JANSAHAYAK_API_BASE || "http://127.0.0.1:8080";

  for (let step = 0; step < 3; step++) {
    try {
      await ensureAgentCursor(curPage);
      await showAgentHUD(curPage, "Scanning page & auto-scrolling...");
      await curPage.evaluate(() => window.scrollBy({ top: 320, behavior: "smooth" })).catch(() => {});
      await curPage.waitForTimeout(900);

      const snapshot = await curPage.evaluate(() => {
        const isVis = (el) => {
          const st = window.getComputedStyle(el);
          return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
        };
        const inputs = Array.from(document.querySelectorAll("input, select, textarea")).filter((el) => {
          if (el.disabled || el.type === "hidden" || el.type === "search" || el.type === "submit" || el.type === "button") return false;
          const ph = (el.getAttribute("placeholder") || "").toLowerCase();
          return !ph.includes("search") && isVis(el);
        });
        const inputHints = inputs
          .map((el) => (el.getAttribute("placeholder") || el.getAttribute("name") || el.id || "").trim())
          .filter(Boolean)
          .slice(0, 12);
        const clickables = Array.from(document.querySelectorAll('a, button, [role="button"], [onclick], [class*="btn" i]')).filter(isVis);
        const prioRe = /apply|enroll|enrol|register|registration|corner|guest|online|proceed|beneficiary|sign\s*up|आवेदन|पंजीकरण|नामांकन/i;
        const prioritized = [];
        const regular = [];
        clickables.forEach((el, idx) => {
          const txt = (el.innerText || el.textContent || el.getAttribute("aria-label") || "").replace(/\s+/g, " ").trim();
          const href = el.getAttribute("href") || "";
          if (txt.length >= 2 && txt.length <= 80) {
            el.setAttribute("data-js-idx", String(idx));
            const item = { index: idx, tag: el.tagName.toLowerCase(), text: txt, href };
            if (prioRe.test(txt) || prioRe.test(href)) {
              prioritized.push(item);
            } else {
              regular.push(item);
            }
          }
        });
        return {
          current_url: window.location.href,
          page_title: document.title || "",
          form_inputs_count: inputs.length,
          input_hints: inputHints,
          elements: [...prioritized, ...regular].slice(0, 40),
        };
      });

      let decision = { action: "scroll_down", element_index: -1, reason: "" };
      try {
        const resp = await fetch(`${apiBase}/api/v1/portal/next-action`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ scheme_name: schemeName, ...snapshot }),
        });
        if (resp.ok) {
          decision = await resp.json();
        }
      } catch {}

      if (decision.action === "fill_form") {
        return curPage;
      }
      if (decision.action === "click" && typeof decision.element_index === "number" && decision.element_index >= 0) {
        const candidate = curPage.locator(`[data-js-idx="${decision.element_index}"]`).first();
        if ((await candidate.count()) > 0 && (await candidate.isVisible().catch(() => false))) {
          await showAgentHUD(curPage, decision.reason || "Clicking Apply / Registration...");
          await highlightElement(candidate, "#0d9488");
          await moveCursorToLocator(curPage, candidate, true);

          const popupPromise = context.waitForEvent("page", { timeout: 5000 }).catch(() => null);
          await candidate.click({ timeout: 6000, force: true }).catch(() => {});
          const popup = await popupPromise;
          if (popup) {
            await popup.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
            curPage = popup;
            await ensureAgentCursor(curPage);
            await showAgentHUD(curPage, "Portal tab opened! Inspecting...");
            continue;
          }
          await curPage.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
          await curPage.waitForTimeout(1400);
          continue;
        }
      }
      if (decision.action === "scroll_down") {
        await curPage.evaluate(() => window.scrollBy({ top: 450, behavior: "smooth" })).catch(() => {});
        await curPage.waitForTimeout(1000);
        continue;
      }
      break;
    } catch (err) {
      console.warn("[JanSahayak Companion] AI portal navigation step warning:", err?.message || err);
      break;
    }
  }
  return curPage;
}

async function runAutonomousBrainLoop(context, page, plan) {
  let curPage = page;
  const schemeName = (plan?.scheme_name_en || plan?.scheme_slug || "").trim();
  const apiBase = process.env.JANSAHAYAK_API_BASE || "http://127.0.0.1:8080";
  const formData = {};
  for (const f of plan?.populated_fields || []) {
    if (!f.human_gate && f.value !== undefined && f.value !== null && f.value !== "") {
      formData[f.internal_field] = f.value;
    }
  }

  for (let step = 1; step <= 7; step++) {
    try {
      await ensureAgentCursor(curPage);
      await showAgentHUD(curPage, `Brain Step ${step}: Observing page...`);

      const snapshot = await curPage.evaluate(() => {
        const isVis = (el) => {
          const st = window.getComputedStyle(el);
          return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
        };
        const labelFor = (el) => {
          if (el.labels && el.labels.length > 0) {
            return Array.from(el.labels).map((l) => l.innerText || l.textContent).join(" ");
          }
          const aria = el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.name || el.id || "";
          const fg = el.closest(".form-group, .col-12, td, .field, .row, div");
          const lbl = fg?.querySelector("label");
          return ((lbl?.innerText || "") + " " + aria).replace(/\s+/g, " ").trim();
        };

        const rawInputs = Array.from(document.querySelectorAll("input, select, textarea")).filter((el) => {
          if (el.disabled || el.type === "hidden" || el.type === "submit" || el.type === "button") return false;
          return isVis(el);
        });
        const inputs = rawInputs.map((el, idx) => {
          el.setAttribute("data-js-inp", String(idx));
          const opts =
            el.tagName.toLowerCase() === "select"
              ? Array.from(el.options).map((o) => (o.text || "").trim()).filter(Boolean).slice(0, 20)
              : undefined;
          return {
            index: idx,
            tag: el.tagName.toLowerCase(),
            type: el.type || "text",
            label: labelFor(el).slice(0, 80),
            current_value: (el.value || "").trim(),
            options: opts,
          };
        });

        const clickables = Array.from(document.querySelectorAll('a, button, [role="button"], [onclick], [class*="btn" i]')).filter(isVis);
        const prioRe = /apply|enroll|enrol|register|registration|corner|guest|online|proceed|beneficiary|sign\s*up|आवेदन|पंजीकरण|नामांकन/i;
        const prioritized = [];
        const regular = [];
        clickables.forEach((el, idx) => {
          const txt = (el.innerText || el.textContent || el.getAttribute("aria-label") || "").replace(/\s+/g, " ").trim();
          const href = el.getAttribute("href") || "";
          if (txt.length >= 2 && txt.length <= 80) {
            el.setAttribute("data-js-idx", String(idx));
            const item = { index: idx, tag: el.tagName.toLowerCase(), text: txt, href };
            if (prioRe.test(txt) || prioRe.test(href)) prioritized.push(item);
            else regular.push(item);
          }
        });

        return {
          current_url: window.location.href,
          page_title: document.title || "",
          inputs: inputs.slice(0, 25),
          clickables: [...prioritized, ...regular].slice(0, 30),
        };
      });

      let decision = { action: "pause_for_human", reason: "Ready for review" };
      try {
        const resp = await fetch(`${apiBase}/api/v1/portal/agent-step`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            scheme_name: schemeName,
            step_number: step,
            form_data: formData,
            ...snapshot,
          }),
        });
        if (resp.ok) {
          decision = await resp.json();
        }
      } catch {}

      await showAgentHUD(curPage, decision.reason || decision.action || "Thinking...");
      console.log(`[JanSahayak Brain] step=${step} url=${snapshot.current_url} inputs=${snapshot.inputs.length} action=${decision.action} idx=${decision.element_index ?? -1} reason=${decision.reason || ""}`);

      if (decision.action === "fill_fields" && Array.isArray(decision.fields) && decision.fields.length > 0) {
        for (const f of decision.fields) {
          const inp = curPage.locator(`[data-js-inp="${f.index}"]`).first();
          if ((await inp.count()) === 0 || !(await inp.isVisible().catch(() => false))) continue;
          const tag = await inp.evaluate((el) => el.tagName.toLowerCase()).catch(() => "input");
          if (tag === "select") {
            await highlightElement(inp, "#0d9488");
            await moveCursorToLocator(curPage, inp, true);
            await inp.selectOption({ label: String(f.value) }).catch(async () => {
              await inp.selectOption(String(f.value)).catch(() => {});
            });
          } else {
            await typeVisibly(curPage, inp, String(f.value));
          }
        }
        continue;
      }

      if (decision.action === "click" && typeof decision.element_index === "number" && decision.element_index >= 0) {
        const btn = curPage.locator(`[data-js-idx="${decision.element_index}"]`).first();
        if ((await btn.count()) > 0 && (await btn.isVisible().catch(() => false))) {
          await highlightElement(btn, "#0d9488");
          await moveCursorToLocator(curPage, btn, true);
          const popupPromise = context.waitForEvent("page", { timeout: 5000 }).catch(() => null);
          await btn.click({ timeout: 6000, force: true }).catch(() => {});
          const popup = await popupPromise;
          if (popup) {
            await popup.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
            curPage = popup;
            await ensureAgentCursor(curPage);
          } else {
            await curPage.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
            await curPage.waitForTimeout(1400);
          }
          continue;
        }
      }

      if (decision.action === "scroll_down") {
        await curPage.evaluate(() => window.scrollBy({ top: 450, behavior: "smooth" })).catch(() => {});
        await curPage.waitForTimeout(1000);
        continue;
      }

      break;
    } catch (err) {
      console.warn("[JanSahayak Companion] Brain step warning:", err?.message || err);
      break;
    }
  }

  await showAgentHUD(curPage, "Ready! Complete OTP / CAPTCHA / Final Submit.");
  return curPage;
}

export async function getPageDomSignature(pg) {
  try {
    return await pg.evaluate(() => {
      const ctrls = Array.from(
        document.querySelectorAll("input:not([type='hidden']):not([type='search']):not([type='button']):not([type='submit']), select, textarea, mat-select, mat-radio-group, [role='radiogroup']")
      ).filter((e) => {
        if (e.disabled) return false;
        if (e.closest("#jansahayak-copilot-widget")) return false;
        const sig = `${e.id || ""} ${e.name || ""} ${e.getAttribute("placeholder") || ""}`.toLowerCase();
        if (/^query$|facet-|\bmainsearch\b|site-search|search\s*-\s*keyword|^search here$|^type here|^ddllanguage$/i.test(sig) || e.id === "kval" || /^lang/i.test(sig)) {
          return false;
        }
        const st = getComputedStyle(e);
        if (st.display !== "none" && st.visibility !== "hidden" && e.getClientRects().length > 0) return true;
        if (e.type === "radio" && e.id) {
          const lbl = document.querySelector(`label[for="${CSS.escape(e.id)}"]`);
          if (lbl && lbl.getClientRects().length > 0) return true;
        }
        return false;
      });
      const ids = ctrls.map((e, i) => e.id || e.name || e.getAttribute("formcontrolname") || `${e.tagName}:${e.type || ""}:${i}`);
      return `${location.href}::${ids.length}::${ids.join("|")}`;
    });
  } catch {
    return "";
  }
}

function parseSigParts(sig = "") {
  const parts = String(sig || "").split("::");
  return {
    url: parts[0] || "",
    count: Number(parts[1] || 0),
    ids: parts[2] || "",
  };
}

export async function runContinuousStageWatchStep({
  page,
  ctx,
  schemeIdentifier,
  readLatestPlan,
  statusPath = "",
  lastSig = "",
  refillRequested = false,
  hudFn = showAgentHUD,
}) {
  const curSig = await getPageDomSignature(page);
  const prevParts = parseSigParts(lastSig);
  const curParts = parseSigParts(curSig);
  const urlChanged = Boolean(curParts.url && prevParts.url && curParts.url !== prevParts.url);
  const controlsChanged = Boolean(curSig && lastSig && curSig !== lastSig && (curParts.count > 0 || urlChanged));

  if (urlChanged) {
    writeInitialOrSyncStatus(statusPath, curParts.url);
  }
  if (!refillRequested && !controlsChanged) {
    return { triggered: false, lastSig: curSig || lastSig, telemetry: null };
  }
  // Never flash noisy refill banner when switching between 0-control pages unless user explicitly clicked Re-Scan & Fill!
  if (!refillRequested && curParts.count === 0) {
    return { triggered: false, lastSig: curSig || lastSig, telemetry: null };
  }

  await page.waitForTimeout(450).catch(() => {});
  const latestPlan = typeof readLatestPlan === "function" ? readLatestPlan() : readLatestPlan;
  if (typeof hudFn === "function") {
    await hudFn(page, refillRequested ? "Re-applying updated citizen details..." : "Detected stage change — continuing autofill...");
  }
  const telemetry = await runUniversalAutomation({
    page,
    ctx,
    schemeIdentifier: latestPlan?.scheme_slug || latestPlan?.scheme_name_en || schemeIdentifier,
    sessionPlan: latestPlan || {},
    statusPath,
    skipNavigation: curParts.count > 0 || !refillRequested,
    allowMultiStepAdvance: false,
    inspectCustomDropdowns: true,
  });
  if (typeof hudFn === "function") {
    await hudFn(page, telemetry.human_action_message || "Ready for verification / next stage.");
  }
  const updatedSig = await getPageDomSignature(page);
  return { triggered: true, lastSig: updatedSig || curSig || lastSig, telemetry };
}

// CLI mode: `node src/pmkisanRunner.mjs <sessionPlan.json> [liveFrame.jpg] [controlEvents.jsonl] [status.json]`
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const planPath = process.argv[2];
  const liveFramePath = process.argv[3] || "";
  const controlPath = process.argv[4] || "";
  const statusPath = process.argv[5] || "";
  if (!planPath) {
    console.error("Usage: node src/pmkisanRunner.mjs <session-plan.json> [liveFrame.jpg] [controlEvents.jsonl] [status.json]");
    process.exit(1);
  }
  let currentPlan = JSON.parse(fs.readFileSync(planPath, "utf8"));
  const headlessMode = process.env.JANSAHAYAK_HEADLESS === "1";
  console.log(`[JanSahayak Runner] stage=INIT node=${process.version} headless=${headlessMode} scheme=${currentPlan.scheme_slug} url=${currentPlan.application_url}`);
  const browser = await launchEphemeralBrowser({ headless: headlessMode, slowMo: headlessMode ? 0 : 40 });
  const context = await browser.newContext({
    acceptDownloads: false,
    viewport: { width: 1280, height: 800 },
    userAgent:
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
    locale: "en-IN",
  });
  await context.addInitScript(() => {
    Object.defineProperty(navigator, "webdriver", { get: () => undefined });
  });
  let activePage = await context.newPage();

  // Promote newly opened popup portal tabs automatically so multi-tab govt portals keep automating
  context.on("page", async (newTab) => {
    try {
      await newTab.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
      if (!newTab.isClosed()) {
        activePage = newTab;
      }
    } catch {}
  });

  let frameTimer = null;
  let capturing = false;
  if (liveFramePath) {
    frameTimer = setInterval(async () => {
      if (capturing || !activePage || activePage.isClosed()) return;
      capturing = true;
      try {
        await ensureAgentCursor(activePage);
        const tmpImg = liveFramePath + ".tmp";
        await activePage.screenshot({ path: tmpImg, type: "jpeg", quality: 75 });
        fs.renameSync(tmpImg, liveFramePath);
      } catch {}
      capturing = false;
    }, 200);
  }

  let controlTimer = null;
  let ctrlOffset = 0;
  let handlingCtrl = false;
  let refillRequested = false;
  let watcherPaused = false;
  if (controlPath) {
    controlTimer = setInterval(async () => {
      if (handlingCtrl || !fs.existsSync(controlPath)) return;
      handlingCtrl = true;
      try {
        const raw = fs.readFileSync(controlPath, "utf8");
        if (raw.length > ctrlOffset) {
          const chunk = raw.slice(ctrlOffset);
          ctrlOffset = raw.length;
          const lines = chunk.split(/\r?\n/).filter((l) => l.trim().length > 0);
          for (const line of lines) {
            try {
              const ev = JSON.parse(line);
              if (ev.type === "refill") {
                refillRequested = true;
              } else if (ev.type === "pause") {
                watcherPaused = true;
                writeInitialOrSyncStatus(statusPath, activePage?.url?.() || "", "Automation paused by user.");
              } else if (ev.type === "resume") {
                watcherPaused = false;
                refillRequested = true;
                writeInitialOrSyncStatus(statusPath, activePage?.url?.() || "", "Automation resumed by user.");
              } else if (ev.type === "close") {
                browserClosed = true;
                if (frameTimer) clearInterval(frameTimer);
                browser.close().catch(() => {});
              } else if (ev.type === "scroll") {
                const dy = Number(ev.delta_y || 0);
                await activePage.mouse.wheel(0, dy);
              } else if (ev.type === "click") {
                const cx = Number(ev.x || 0);
                const cy = Number(ev.y || 0);
                await ensureAgentCursor(activePage);
                await activePage.evaluate(({ x, y }) => {
                  const cur = document.getElementById("jansahayak-cursor");
                  if (cur) {
                    cur.style.left = `${x}px`;
                    cur.style.top = `${y}px`;
                  }
                }, { x: cx, y: cy });
                await activePage.mouse.click(cx, cy);
              } else if (ev.type === "text" && ev.text) {
                await activePage.keyboard.type(String(ev.text), { delay: 30 });
              } else if (ev.type === "key" && ev.key) {
                await activePage.keyboard.press(String(ev.key));
              }
            } catch {}
          }
        }
      } catch {}
      handlingCtrl = false;
    }, 120);
  }

  const readLatestPlan = () => {
    try {
      if (fs.existsSync(planPath)) {
        currentPlan = JSON.parse(fs.readFileSync(planPath, "utf8"));
      }
    } catch {}
    return currentPlan;
  };

  const cfg = resolveSchemeConfig(currentPlan.scheme_slug || currentPlan.scheme_name_en);
  const isLocalStageSim =
    currentPlan.application_url &&
    (currentPlan.application_url.startsWith("http://127.0.0.1") || currentPlan.application_url.startsWith("http://localhost")) &&
    /pmkisan-stage2/i.test(currentPlan.application_url);

  let browserClosed = false;
  browser.on("disconnected", () => {
    browserClosed = true;
  });

  if (isLocalStageSim) {
    const res = await runAssistSession({
      page: activePage,
      sessionPlan: currentPlan,
      onStage1HumanGate: async () => {
        console.log("[JanSahayak Companion] Paused at Stage 1 Gate in local Stage 2 sim.");
      },
      onFinalHumanReview: async () => {
        while (!browserClosed && browser.isConnected() && !activePage.isClosed()) {
          await activePage.waitForTimeout(1000).catch(() => {});
        }
        return { approved: false };
      },
    });
    console.log(JSON.stringify(res, null, 2));
  } else {
    const isJanSamarth = currentPlan.portal_family === "jansamarth" || cfg?.portalFamily === "jansamarth" || /jansamarth/i.test(currentPlan.application_url || "");
    if (isJanSamarth) {
      const startUrl = currentPlan.application_url || cfg?.officialPortalUrl || "https://www.jansamarth.in/home";
      console.log("[JanSahayak Universal Agent] Opening JanSamarth portal:", startUrl, "scheme:", currentPlan.scheme_slug);
      writeInitialOrSyncStatus(statusPath, startUrl, `Opening ${startUrl}...`);
      const r = await activePage.goto(startUrl, { waitUntil: "commit", timeout: 28000 }).catch(() => null);
      if (r) {
        await activePage.waitForLoadState("domcontentloaded", { timeout: 14000 }).catch(() => {});
      }
      if (!r || (await isErrorOr404Page(activePage, r))) {
        const navRes = await navigateUniversalPortal(context, activePage, currentPlan, cfg, { statusPath });
        activePage = navRes.page;
      }
    } else {
      console.log("[JanSahayak Universal Agent] Navigating to live portal:", currentPlan.application_url, "scheme:", currentPlan.scheme_slug);
      const navRes = await navigateUniversalPortal(context, activePage, currentPlan, cfg, { statusPath });
      activePage = navRes.page;
    }

    await ensureAgentCursor(activePage);
    await showAgentHUD(activePage, `Discovering ${cfg?.schemeNameEn || currentPlan.scheme_slug}...`);

    const telemetry = await runUniversalAutomation({
      page: activePage,
      ctx: context,
      schemeIdentifier: currentPlan.scheme_slug || currentPlan.scheme_name_en,
      sessionPlan: readLatestPlan(),
      statusPath,
      allowMultiStepAdvance: false,
      inspectCustomDropdowns: true,
    });
    await showAgentHUD(activePage, telemetry.human_action_message || "Review fields and complete verification in browser.");
    console.log(JSON.stringify({ mode: "universal_portal", scheme: currentPlan.scheme_slug, telemetry }, null, 2));

    // Continuous Stage & Hot-Refill Watcher Loop: never stops dead across steps or after manual missing-field input!
    let lastSig = await getPageDomSignature(activePage);
    while (!browserClosed && browser.isConnected()) {
      await activePage.waitForTimeout(1000).catch(() => {});
      if (browserClosed || !browser.isConnected() || activePage.isClosed()) break;
      if (watcherPaused) continue;
      const hadRefill = refillRequested;
      refillRequested = false;
      const stepRes = await runContinuousStageWatchStep({
        page: activePage,
        ctx: context,
        schemeIdentifier: currentPlan.scheme_slug || currentPlan.scheme_name_en,
        readLatestPlan,
        statusPath,
        lastSig,
        refillRequested: hadRefill,
      });
      lastSig = stepRes.lastSig;
    }
  }

  if (frameTimer) clearInterval(frameTimer);
  if (controlTimer) clearInterval(controlTimer);
  writeInitialOrSyncStatus(statusPath, activePage?.url?.() || "", "Browser session closed.");
  await browser.close().catch(() => {});
}
