import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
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
        args: ["--no-first-run", "--disable-extensions", "--start-maximized"],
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

async function typeVisibly(page, locator, text) {
  await highlightElement(locator, "#e86c1f");
  await moveCursorToLocator(page, locator, true);
  await locator.click({ timeout: 6000, force: true }).catch(() => {});
  await locator.fill("").catch(() => {});
  await locator.pressSequentially(text, { delay: 105 });
  await page.waitForTimeout(500);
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

async function isErrorOr404Page(page, resp) {
  if (resp && resp.status() >= 400) return true;
  try {
    const info = await page.evaluate(() => {
      const title = (document.title || "").toLowerCase();
      const body = (document.body?.innerText || "").slice(0, 1200).toLowerCase();
      return { title, body };
    });
    const re = /\b404\b|page not found|not found|this page doesn.?t exist|cannot be found|something went wrong/i;
    return re.test(info.title) || (info.body.length < 1800 && re.test(info.body));
  } catch {
    return false;
  }
}

async function navigateToWorkingPortal(page, plan) {
  const schemeQuery = (plan.scheme_name_en || plan.scheme_slug || "").trim();
  const isLocalTest =
    plan.application_url &&
    (plan.application_url.startsWith("http://127.0.0.1") || plan.application_url.startsWith("http://localhost"));

  // Only open direct URL directly for local test/sim servers; for real govt schemes,
  // ALWAYS start directly with visible Search -> Live Typing -> Visible Link Click!
  if (isLocalTest) {
    try {
      const resp = await page.goto(plan.application_url, { waitUntil: "domcontentloaded", timeout: 22000 });
      if (!(await isErrorOr404Page(page, resp))) return true;
    } catch {}
  }

  // 1. Start on DuckDuckGo Search (no "I'm not a robot" CAPTCHA) -> live typing -> real .gov.in link click!
  if (schemeQuery) {
    const pickAndClickSearchResults = async (resultLocator, label) => {
      await page.evaluate(() => window.scrollBy({ top: 240, behavior: "smooth" })).catch(() => {});
      await page.waitForTimeout(700);
      const count = Math.min(await resultLocator.count(), 8);
      const govIndices = [];
      const otherIndices = [];
      for (let i = 0; i < count; i++) {
        const href = (await resultLocator.nth(i).getAttribute("href").catch(() => "")) || "";
        if (!href.startsWith("http")) continue;
        if (/\.gov\.in|\.nic\.in|myscheme\.gov\.in/i.test(href)) {
          govIndices.push(i);
        } else {
          otherIndices.push(i);
        }
      }
      const ordered = [...govIndices, ...otherIndices].slice(0, 4);
      for (const idx of ordered) {
        const rLink = resultLocator.nth(idx);
        await showAgentHUD(page, `Clicking ${label} official link...`);
        await clickVisibly(page, rLink);
        if (!(await isErrorOr404Page(page, null))) {
          await showAgentHUD(page, "Official portal opened! Inspecting page...");
          return true;
        }
        await page.goBack({ waitUntil: "domcontentloaded" }).catch(() => {});
        await page.waitForTimeout(1000);
      }
      return false;
    };

    try {
      await showAgentHUD(page, "Opening Search...");
      await page.goto("https://duckduckgo.com/", { waitUntil: "domcontentloaded", timeout: 22000 });
      await page.waitForTimeout(900);
      const query = `${schemeQuery} official government portal apply india`;
      await showAgentHUD(page, `Typing "${schemeQuery}" in Search...`);
      const ddgBox = page.locator('input[name="q"], input[type="search"], input[type="text"]').first();
      if ((await ddgBox.count()) > 0 && (await ddgBox.isVisible().catch(() => false))) {
        await typeVisibly(page, ddgBox, query);
        await ddgBox.press("Enter");
        await page.waitForTimeout(2500);
      }
      const resultLinks = page.locator('a[data-testid="result-title-a"], a.result__a, article h2 a');
      if (await pickAndClickSearchResults(resultLinks, "Search")) return true;
    } catch (err) {
      console.warn("[JanSahayak Companion] Web search flow failed:", err?.message || err);
    }

    // 2. Fallback: MyScheme Search
    try {
      await page.goto("https://www.myscheme.gov.in/search", { waitUntil: "domcontentloaded", timeout: 22000 });
      await page.waitForTimeout(2000);
      await showAgentHUD(page, `Typing "${schemeQuery}" in MyScheme search...`);
      const searchBox = page.locator('input[type="search"], input[placeholder*="Search" i], input[placeholder*="Enter" i], input[type="text"]').first();
      if ((await searchBox.count()) > 0 && (await searchBox.isVisible().catch(() => false))) {
        await typeVisibly(page, searchBox, schemeQuery);
        await searchBox.press("Enter");
        await page.waitForTimeout(2500);

        const links = page.locator('a[href*="/schemes/"]');
        if (await pickAndClickSearchResults(links, "MyScheme")) return true;
      }
    } catch (err) {
      console.warn("[JanSahayak Companion] MyScheme search fallback failed:", err?.message || err);
    }
  }
  return false;
}

async function clickApplyIfLandingPage(context, page, plan) {
  let curPage = page;
  const schemeName = (plan?.scheme_name_en || plan?.scheme_slug || "").trim();
  const apiBase = process.env.JANSAHAYAK_API_BASE || "http://localhost:8081";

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
  const apiBase = process.env.JANSAHAYAK_API_BASE || "http://localhost:8081";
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

// CLI mode: `node src/pmkisanRunner.mjs <sessionPlan.json> [liveFrame.jpg] [controlEvents.jsonl]`
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const planPath = process.argv[2];
  const liveFramePath = process.argv[3] || "";
  const controlPath = process.argv[4] || "";
  if (!planPath) {
    console.error("Usage: node src/pmkisanRunner.mjs <session-plan.json> [liveFrame.jpg] [controlEvents.jsonl]");
    process.exit(1);
  }
  const plan = JSON.parse(fs.readFileSync(planPath, "utf8"));
  const browser = await launchEphemeralBrowser({ headless: true, slowMo: 60 });
  const context = await browser.newContext({ acceptDownloads: false, viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();

  let activePage = page;
  let frameTimer = null;
  let capturing = false;
  if (liveFramePath) {
    frameTimer = setInterval(async () => {
      if (capturing) return;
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
              if (ev.type === "scroll") {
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
              }
            } catch {}
          }
        }
      } catch {}
      handlingCtrl = false;
    }, 120);
  }

  console.log("[JanSahayak Companion] Opening official portal in visible ephemeral browser:", plan.application_url);
  console.log("[JanSahayak Companion] STOP rules active: CAPTCHA, OTP, Aadhaar, Consent & Submit are strictly manual.");

  await navigateToWorkingPortal(activePage, plan);
  activePage = await runAutonomousBrainLoop(context, activePage, plan);

  const waitForUserOrClose = (msg) =>
    new Promise((resolve) => {
      console.log(msg);
      if (process.stdin.isTTY) {
        process.stdin.once("data", resolve);
      } else {
        browser.on("disconnected", resolve);
        activePage.on("close", resolve);
      }
    });

  const res = await runAssistSession({
    page: activePage,
    sessionPlan: plan,
    onStage1HumanGate: async () => {
      await waitForUserOrClose("[JanSahayak Companion] Paused at Stage 1 Gate. Complete Aadhaar/CAPTCHA/OTP in browser...");
    },
    onFinalHumanReview: async () => {
      await waitForUserOrClose("[JanSahayak Companion] READY_FOR_FINAL_REVIEW. Inspect all fields and Submit manually in browser.");
      return { approved: true };
    },
  });

  if (frameTimer) clearInterval(frameTimer);
  if (controlTimer) clearInterval(controlTimer);
  console.log(JSON.stringify(res, null, 2));
  await browser.close();
}
