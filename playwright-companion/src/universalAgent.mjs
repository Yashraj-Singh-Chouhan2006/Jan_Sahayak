/**
 * Universal Scheme-Aware Browser Agent (Phases 5, 6, 7, 8 + Multimodal AI Supervision)
 *
 * State Machine:
 * DISCOVERING -> IDENTIFYING_SCHEME -> INSPECTING_FORM -> MAPPING_FIELDS ->
 * FILLING_FORM -> VERIFYING_FIELDS -> WAITING_FOR_USER / AUTHENTICATION_REQUIRED / COMPLETED / FAILED
 */

import fs from "node:fs";
import { inspectUniversalForm } from "./formUnderstanding.mjs";
import {
  buildProfileFactIndex,
  mapDiscoveredFields,
  mergeAIMonitorMappings,
} from "./profileMapper.mjs";
import { resolveSchemeConfig } from "./schemeConfigs.mjs";

export const AGENT_STATES = {
  DISCOVERING: "DISCOVERING",
  IDENTIFYING_SCHEME: "IDENTIFYING_SCHEME",
  INSPECTING_FORM: "INSPECTING_FORM",
  MAPPING_FIELDS: "MAPPING_FIELDS",
  FILLING_FORM: "FILLING_FORM",
  VERIFYING_FIELDS: "VERIFYING_FIELDS",
  WAITING_FOR_USER: "WAITING_FOR_USER",
  AUTHENTICATION_REQUIRED: "AUTHENTICATION_REQUIRED",
  COMPLETED: "COMPLETED",
  FAILED: "FAILED",
};

const INDIAN_STATE_ABBR_TO_NAME = {
  AN: "Andaman and Nicobar Islands",
  AP: "Andhra Pradesh",
  AR: "Arunachal Pradesh",
  AS: "Assam",
  BR: "Bihar",
  CH: "Chandigarh",
  CG: "Chhattisgarh",
  CT: "Chhattisgarh",
  DL: "Delhi",
  GA: "Goa",
  GJ: "Gujarat",
  HR: "Haryana",
  HP: "Himachal Pradesh",
  JK: "Jammu and Kashmir",
  JH: "Jharkhand",
  KA: "Karnataka",
  KL: "Kerala",
  LA: "Ladakh",
  LD: "Lakshadweep",
  MP: "Madhya Pradesh",
  MH: "Maharashtra",
  MN: "Manipur",
  ML: "Meghalaya",
  MZ: "Mizoram",
  NL: "Nagaland",
  OD: "Odisha",
  OR: "Odisha",
  PY: "Puducherry",
  PB: "Punjab",
  RJ: "Rajasthan",
  SK: "Sikkim",
  TN: "Tamil Nadu",
  TG: "Telangana",
  TS: "Telangana",
  DN: "Dadra and Nagar Haveli and Daman and Diu",
  DD: "Dadra and Nagar Haveli and Daman and Diu",
  DH: "Dadra and Nagar Haveli and Daman and Diu",
  TR: "Tripura",
  UP: "Uttar Pradesh",
  UK: "Uttarakhand",
  UT: "Uttarakhand",
  WB: "West Bengal",
};

const STATE_NAME_TO_ABBR = Object.entries(INDIAN_STATE_ABBR_TO_NAME).reduce((acc, [code, name]) => {
  const k = name.toLowerCase();
  if (!acc[k]) acc[k] = [];
  acc[k].push(code.toLowerCase());
  return acc;
}, {});

function norm(s) {
  return String(s || "")
    .toLowerCase()
    .replace(/[*_:()[\]/.?]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

function escapeReg(s) {
  return String(s).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function hasWordMatch(haystack, needle) {
  if (!haystack || !needle) return false;
  return new RegExp(`(?:^|\\s)${escapeReg(needle)}(?:$|\\s)`).test(haystack);
}

function normalizeValueForControl(value, control) {
  if (value === undefined || value === null) return "";
  if (typeof value === "boolean") {
    if (["radio", "select", "custom_dropdown"].includes(control.field_type)) {
      return value ? "Yes" : "No";
    }
    return value ? "true" : "false";
  }
  const str = String(value).trim();
  if (control.field_type === "date" && control.type === "date" && /^\d{2}[-/]\d{2}[-/]\d{4}$/.test(str)) {
    const [d, m, y] = str.split(/[-/]/);
    return `${y}-${m}-${d}`;
  }
  if (control.field_type === "currency" || control.field_type === "number") {
    return str.replace(/[^\d.]/g, "") || str;
  }
  if (control.field_type === "tel") {
    const digits = str.replace(/\D/g, "");
    return digits.length >= 10 ? digits.slice(-10) : digits;
  }
  return str;
}

export function findBestOption(options = [], desired = "") {
  const validOpts = (options || []).filter((o) => {
    const t = String(o || "").trim();
    return t && !/^(-+|--\s*select.*|select\s*(option|state|district|one)?|choose.*)$/i.test(t);
  });
  const target = norm(desired);
  if (!target || validOpts.length === 0) return "";

  const exact = validOpts.find((o) => norm(o) === target);
  if (exact) return exact;

  // Guard strictly against numeric substring collisions ("46" matching "4" or "6", etc.)
  if (/^\d+(?:\.\d+)?$/.test(target)) {
    const targetNum = Number(target);
    const numLeadMatch = validOpts.find((o) => {
      const no = norm(o);
      return no === target || new RegExp(`^${escapeReg(target)}(?:\\s+(?:yr|yrs|year|years))?$`).test(no);
    });
    if (numLeadMatch) return numLeadMatch;

    const rangeMatch = validOpts.find((o) => {
      const m = String(o).match(/(\d{1,3})\s*(?:-|to|–)\s*(\d{1,3})/i);
      if (!m) return false;
      const lo = Number(m[1]);
      const hi = Number(m[2]);
      return targetNum >= lo && targetNum <= hi;
    });
    return rangeMatch || "";
  }

  // Indian state code <-> full name expansion ("MP" <-> "Madhya Pradesh")
  const upperCode = String(desired || "").trim().toUpperCase();
  if (INDIAN_STATE_ABBR_TO_NAME[upperCode]) {
    const fullState = norm(INDIAN_STATE_ABBR_TO_NAME[upperCode]);
    const stExact = validOpts.find((o) => norm(o) === fullState || norm(o).includes(fullState));
    if (stExact) return stExact;
  }
  const abbrsForFull = STATE_NAME_TO_ABBR[target];
  if (abbrsForFull) {
    const abbrMatch = validOpts.find((o) => abbrsForFull.includes(norm(o)));
    if (abbrMatch) return abbrMatch;
  }

  // Social category semantic synonyms
  const expandedTargets = [target];
  if (target === "obc" || target === "other backward class") {
    expandedTargets.push("other backward class", "obc", "other backward");
  } else if (target === "sc" || target === "scheduled caste") {
    expandedTargets.push("scheduled caste", "sc");
  } else if (target === "st" || target === "scheduled tribe") {
    expandedTargets.push("scheduled tribe", "st");
  } else if (target === "general" || target === "gen" || target === "ur" || target === "unreserved") {
    expandedTargets.push("general", "unreserved", "ur");
  } else if (target === "ews" || target.includes("economically weaker")) {
    expandedTargets.push("economically weaker section", "ews");
  } else if (target === "dnt" || target.includes("nomadic")) {
    expandedTargets.push("de-notified", "nomadic", "dnt");
  }

  for (const cand of expandedTargets) {
    const wordHit = validOpts.find((o) => hasWordMatch(norm(o), cand));
    if (wordHit) return wordHit;
  }

  // Avoid loose substring matching on short tokens ("male" in "female", "no" in "nominee", "sc" in "school")
  if (target.length <= 5) {
    return validOpts.find((o) => {
      const no = norm(o);
      return no === target || hasWordMatch(no, target);
    }) || "";
  }

  const starts = validOpts.find((o) => norm(o).startsWith(target) || target.startsWith(norm(o)));
  if (starts) return starts;
  const incl = validOpts.find((o) => norm(o).includes(target) || target.includes(norm(o)));
  if (incl) return incl;
  return "";
}

async function fillAndVerifyControl(page, control, desiredRaw, allowOverwrite = false) {
  if (control.user_edited && !allowOverwrite) {
    return { status: "needs_manual_review", reason: "Preserved citizen manual edit in browser" };
  }
  const desired = normalizeValueForControl(desiredRaw, control);
  if (!desired) return { status: "missing", reason: "Empty mapped value" };

  await page.evaluate(() => { window.__jsAgentProgrammaticFill = true; }).catch(() => {});
  try {
    // 1. Clickable Button Option Group (modern React / Tailwind card Yes/No, Urban/Rural, Gender options)
    if (control.control_kind === "button_option_group") {
      const targetText = findBestOption(control.options || [], desired);
      if (!targetText) {
        return {
          status: "validation_failed",
          reason: `Option "${desired}" not present among choices: ${(control.options || []).join(", ")}`,
        };
      }
      if (norm(control.current_value) === norm(targetText)) {
        return { status: "filled", actual_value: targetText, triggered_conditional: false };
      }
      const grpBtns = page.locator(`[data-js-uopt-group="${control.field_index}"]`);
      const cnt = await grpBtns.count();
      for (let i = 0; i < cnt; i++) {
        const btn = grpBtns.nth(i);
        const optVal =
          (await btn.getAttribute("data-js-uopt-val").catch(() => "")) ||
          (await btn.innerText().catch(() => ""));
        if (findBestOption([optVal], targetText)) {
          await btn.scrollIntoViewIfNeeded().catch(() => {});
          const beforeSnap = await btn
            .evaluate((el) => `${el.className}|${el.getAttribute("aria-pressed")}|${el.getAttribute("aria-checked")}`)
            .catch(() => "");
          await btn.click({ timeout: 4000 });
          await page.waitForTimeout(450);
          const check = await btn
            .evaluate((el, prev) => {
              const now = `${el.className}|${el.getAttribute("aria-pressed")}|${el.getAttribute("aria-checked")}`;
              const explicitFalse = el.getAttribute("aria-pressed") === "false" && prev.includes("true");
              const pressed =
                el.getAttribute("aria-pressed") === "true" ||
                el.getAttribute("aria-checked") === "true" ||
                /\b(active|selected|checked|bg-green|bg-primary|border-green)\b/i.test(el.className || "");
              return { pressed, changed: now !== prev, explicitFalse };
            }, beforeSnap)
            .catch(() => ({ pressed: true, changed: true, explicitFalse: false }));
          if (!check.explicitFalse) {
            return {
              status: "filled",
              actual_value: optVal.trim() || targetText,
              triggered_conditional: true,
            };
          }
          return { status: "validation_failed", reason: `Button option "${optVal}" did not activate on click` };
        }
      }
      return { status: "validation_failed", reason: `Button option "${targetText}" not clickable` };
    }

    // 2. Radio Group (native / Tailwind sr-only OR Angular Material mat-radio-group)
    if (control.control_kind === "radio_group" || control.control_kind === "native_radio_group") {
      const targetText = findBestOption(control.options || [], desired);
      if (!targetText) {
        return {
          status: "validation_failed",
          reason: `Option "${desired}" not present among choices: ${(control.options || []).join(", ")}`,
        };
      }
      if (norm(control.current_value) === norm(targetText)) {
        return { status: "filled", actual_value: targetText, triggered_conditional: false };
      }

      if (control.control_kind === "radio_group") {
        const grp = page.locator(`[data-js-uifield="${control.field_index}"]`).first();
        const optBtn = grp.locator("mat-radio-button, [role='radio']").filter({ hasText: targetText }).first();
        await optBtn.scrollIntoViewIfNeeded().catch(() => {});
        await optBtn.click({ timeout: 4000 });
        await page.waitForTimeout(450);
        const verified = await optBtn.evaluate((el) =>
          el.getAttribute("aria-checked") === "true" ||
          el.classList.contains("mat-mdc-radio-checked") ||
          Boolean(el.querySelector("input:checked"))
        ).catch(() => false);
        return verified
          ? { status: "filled", actual_value: targetText, triggered_conditional: true }
          : { status: "validation_failed", reason: "Radio selection could not be verified after click" };
      } else {
        const radios = page.locator(`input[data-js-uradio-group="${control.field_index}"]`);
        const count = await radios.count();
        for (let i = 0; i < count; i++) {
          const r = radios.nth(i);
          const meta = await r.evaluate((el) => {
            let explicit = null;
            if (el.id) explicit = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
            const parentLbl = el.closest("label");
            const txt = explicit?.innerText || parentLbl?.innerText || el.parentElement?.innerText || el.value || "";
            return {
              label: txt.replace(/\s+/g, " ").trim(),
              elId: el.id || "",
            };
          });
          if (findBestOption([meta.label], targetText)) {
            let clicked = false;
            // For Tailwind `peer sr-only` radios (MyScheme), click the visible paired <label> first so React/Next handlers fire cleanly
            if (meta.elId) {
              const lblLoc = page.locator(`label[for="${meta.elId}"]`).first();
              if ((await lblLoc.count()) > 0 && (await lblLoc.isVisible().catch(() => false))) {
                await lblLoc.scrollIntoViewIfNeeded().catch(() => {});
                await lblLoc.click({ timeout: 4000 }).catch(() => {});
                await page.waitForTimeout(350);
                clicked = true;
              }
            }
            if (!(await r.isChecked().catch(() => false))) {
              const parentLbl = r.locator("xpath=ancestor::label[1]");
              if (!clicked && (await parentLbl.count()) > 0 && (await parentLbl.isVisible().catch(() => false))) {
                await parentLbl.click({ timeout: 4000 }).catch(() => {});
                await page.waitForTimeout(350);
              }
              if (!(await r.isChecked().catch(() => false))) {
                await r.check({ force: true }).catch(() => {});
                await page.waitForTimeout(350);
              }
            }
            const checked = await r.isChecked().catch(() => false);
            return checked
              ? { status: "filled", actual_value: targetText, triggered_conditional: true }
              : { status: "validation_failed", reason: "Native radio failed post-check verification" };
          }
        }
        return { status: "validation_failed", reason: `Native radio option "${targetText}" not clickable` };
      }
    }

    const loc = page.locator(`[data-js-uifield="${control.field_index}"]`).first();
    if ((await loc.count()) === 0 || !(await loc.isVisible().catch(() => false))) {
      return { status: "validation_failed", reason: "Control no longer visible in DOM; re-inspection needed" };
    }
    await loc.scrollIntoViewIfNeeded().catch(() => {});

    // 3. Custom Dropdown (mat-select, ng-select, [role='combobox'])
    if (control.control_kind === "custom_dropdown") {
      const isAlreadyOpen = (await loc.getAttribute("aria-expanded").catch(() => "")) === "true";
      if (!isAlreadyOpen) {
        await loc.click({ timeout: 4000 });
        await page.waitForTimeout(350);
      }
      const opts = await page.evaluate(() =>
        Array.from(document.querySelectorAll(".cdk-overlay-pane mat-option, [role='listbox']:not(.step-hidden) [role='option'], .ng-dropdown-panel .ng-option"))
          .filter((o) => {
            const s = getComputedStyle(o);
            return s.display !== "none" && s.visibility !== "hidden" && o.getClientRects().length > 0;
          })
          .map((o) => (o.innerText || "").replace(/\s+/g, " ").trim())
          .filter(Boolean)
      );
      const matchedOpt = findBestOption(opts, desired);
      if (!matchedOpt) {
        await page.keyboard.press("Escape").catch(() => {});
        if ((await loc.getAttribute("aria-expanded").catch(() => "")) === "true") {
          await loc.click().catch(() => {});
        }
        return {
          status: "validation_failed",
          reason: `Dropdown option "${desired}" not found in [${opts.slice(0, 8).join(", ")}]`,
        };
      }
      const optionLoc = page
        .locator(".cdk-overlay-pane mat-option:visible, [role='listbox']:visible [role='option']:visible, .ng-dropdown-panel .ng-option:visible")
        .filter({ hasText: matchedOpt })
        .first();
      await optionLoc.click({ timeout: 4000 });
      await page.waitForTimeout(450);
      const selectedNow = (await loc.innerText().catch(() => "")).replace(/▾/g, "").replace(/\s+/g, " ").trim();
      const verified = Boolean(selectedNow) && (norm(selectedNow).includes(norm(matchedOpt)) || Boolean(findBestOption([selectedNow], matchedOpt)));
      return verified
        ? { status: "filled", actual_value: selectedNow, triggered_conditional: true }
        : { status: "validation_failed", reason: `Custom dropdown verification failed: expected "${matchedOpt}" but DOM shows "${selectedNow}"`, actual_value: selectedNow };
    }

    // 4. Native <select>
    if (control.field_type === "select") {
      const liveOpts = await loc.evaluate((el) =>
        Array.from(el.options).map((o) => (o.text || "").replace(/\s+/g, " ").trim()).filter(Boolean)
      ).catch(() => control.options || []);
      const opts = liveOpts.length > 0 ? liveOpts : (control.options || []);
      const matched = findBestOption(opts, desired);
      if (!matched) {
        return {
          status: "validation_failed",
          reason: `Select option "${desired}" not in available options`,
        };
      }
      if (norm(control.current_value) === norm(matched)) {
        return { status: "filled", actual_value: control.current_value, triggered_conditional: false };
      }
      await loc.selectOption({ label: matched }).catch(async () => {
        await loc.selectOption(matched);
      });
      await page.waitForTimeout(450);
      const actualLabel = await loc.evaluate((el) => el.options[el.selectedIndex]?.text?.trim() || el.value);
      return findBestOption([actualLabel], matched) || norm(actualLabel).includes(norm(matched))
        ? { status: "filled", actual_value: actualLabel, triggered_conditional: true }
        : { status: "validation_failed", reason: `Select verified "${actualLabel}" instead of "${matched}"` };
    }

    // 5. Checkbox (only non-barrier safe flags)
    if (control.field_type === "checkbox") {
      const wantCheck = desired === "true" || desired === "yes" || desired === "1";
      if (control.control_kind === "custom_checkbox") {
        const isChecked = await loc.evaluate((el) => el.classList.contains("mat-mdc-checkbox-checked") || Boolean(el.querySelector("input:checked")));
        if (isChecked !== wantCheck) await loc.click();
        return { status: "filled", actual_value: wantCheck ? "true" : "false" };
      } else {
        if (wantCheck) await loc.check();
        else await loc.uncheck();
        const checked = await loc.isChecked();
        return checked === wantCheck
          ? { status: "filled", actual_value: String(checked) }
          : { status: "validation_failed", reason: "Checkbox verification failed" };
      }
    }

    // 6. Text / Number / Currency / Date / Email / Tel / Textarea
    if (control.field_type === "currency" || control.field_type === "number") {
      await loc.click({ timeout: 3000 }).catch(() => {});
      await loc.press("Control+A").catch(() => {});
      await loc.press("Backspace").catch(() => {});
      const leftover = await loc.inputValue().catch(() => "");
      if (leftover) await loc.fill("");
      await loc.pressSequentially(desired, { delay: 25 });
      await loc.press("Tab").catch(async () => {
        await loc.evaluate((el) => {
          el.dispatchEvent(new Event("change", { bubbles: true }));
          el.blur();
        });
      });
    } else {
      await loc.fill("");
      await loc.fill(desired);
      await loc.evaluate((el) => {
        el.dispatchEvent(new Event("input", { bubbles: true }));
        el.dispatchEvent(new Event("change", { bubbles: true }));
        el.dispatchEvent(new Event("blur", { bubbles: true }));
      });
    }
    await page.waitForTimeout(200);

    const readBack = await loc.inputValue().catch(() => "");
    const cleanExpected = norm(desired).replace(/\s/g, "");
    const cleanActual = norm(readBack).replace(/[\s,]/g, "");
    const isErr = await loc.evaluate((el) => {
      const invalidAttr = el.getAttribute("aria-invalid") === "true";
      const container = el.closest("mat-form-field, .form-group, .mb-3");
      const errNode = container?.querySelector("mat-error, .invalid-feedback, .text-danger");
      const hasVisibleErr = errNode && getComputedStyle(errNode).display !== "none" && (errNode.innerText || "").trim().length > 2;
      return invalidAttr || Boolean(hasVisibleErr);
    }).catch(() => false);

    if (isErr) {
      return { status: "validation_failed", reason: `Portal rejected value "${readBack}" with validation error`, actual_value: readBack };
    }
    if (!readBack && desired) {
      return { status: "validation_failed", reason: "Field remained empty after fill interaction" };
    }
    if (cleanActual !== cleanExpected && !cleanActual.includes(cleanExpected)) {
      return { status: "validation_failed", reason: `Expected "${desired}" but DOM contains "${readBack}"`, actual_value: readBack };
    }
    return { status: "filled", actual_value: readBack };
  } catch (err) {
    return { status: "validation_failed", reason: err?.message || String(err) };
  } finally {
    await page.evaluate(() => { window.__jsAgentProgrammaticFill = false; }).catch(() => {});
  }
}

function buildCleanCitizenPayload(sessionPlan = {}, profileContext = {}) {
  const factIndex = buildProfileFactIndex(sessionPlan, profileContext);
  const out = {};
  for (const [k, candidates] of factIndex.entries()) {
    if (/aadhaar|aadhar|otp|password/i.test(k)) continue;
    const verified = (candidates || []).filter((c) => c.verified);
    if (verified.length === 1) {
      out[k] = verified[0].value;
    } else if (verified.length > 1) {
      const distinct = [...new Set(verified.map((c) => norm(c.value)))];
      if (distinct.length === 1) out[k] = verified[0].value;
    }
  }
  const rawState = String(out.state_code || "").trim().toUpperCase();
  if (INDIAN_STATE_ABBR_TO_NAME[rawState] && !out.state_name) {
    out.state_name = INDIAN_STATE_ABBR_TO_NAME[rawState];
    out.state_abbr = rawState;
  }
  return out;
}

/**
 * Sends a compressed live screenshot + DOM controls + verified profile to JanSahayak's
 * `/api/v1/portal/ai-monitor` endpoint (powered by Gemini Vision when configured, with smart fallback).
 */
export async function consultAIMonitorSupervisor({
  page,
  schemeIdentifier = "",
  sessionPlan = {},
  formSnapshot = {},
  profileContext = {},
  passNumber = 1,
  history = [],
  apiBase = process.env.JANSAHAYAK_API_BASE || "",
} = {}) {
  const base = String(apiBase || "").trim().replace(/\/+$/, "");
  if (!base || sessionPlan?.ai_monitor_disabled) {
    return null;
  }

  let screenshotBase64 = "";
  try {
    const buf = await page.screenshot({ type: "jpeg", quality: 55, timeout: 4000 }).catch(() => null);
    if (buf) screenshotBase64 = buf.toString("base64");
  } catch {}

  const payload = {
    scheme_slug: sessionPlan?.scheme_slug || String(schemeIdentifier || ""),
    scheme_name: sessionPlan?.scheme_name_en || String(schemeIdentifier || ""),
    official_url: sessionPlan?.official_portal_url || "",
    myscheme_url: sessionPlan?.myscheme_url || "",
    current_url: formSnapshot.url || page.url() || "",
    page_title: formSnapshot.title || "",
    page_kind: formSnapshot.page_kind || "",
    step_number: passNumber,
    screenshot_base64: screenshotBase64,
    text_sample: (formSnapshot.text_sample || "").slice(0, 1500),
    citizen_profile: buildCleanCitizenPayload(sessionPlan, profileContext),
    controls: (formSnapshot.fields || []).slice(0, 45).map((f) => ({
      index: f.field_index,
      tag: f.tag || "",
      control_kind: f.control_kind || "",
      type: f.field_type || "text",
      category: f.domain || "",
      label: f.field_label || "",
      description: f.description || "",
      placeholder: f.placeholder || "",
      name: f.name || "",
      id: f.id || "",
      current_value: f.current_value || "",
      options: (f.options || []).slice(0, 50),
      required: Boolean(f.required),
      is_human_gate: Boolean(f.is_human_gate),
      human_gate_type: f.barrier_type || "",
      user_edited: Boolean(f.user_edited),
    })),
    search_boxes: (formSnapshot.search_boxes || []).slice(0, 10),
    clickables: (formSnapshot.clickables || []).slice(0, 55),
    history: (history || []).slice(-12),
  };

  try {
    const resp = await fetch(`${base}/api/v1/portal/ai-monitor`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(12000),
    });
    if (!resp.ok) return null;
    const dec = await resp.json();
    return dec && typeof dec === "object" ? dec : null;
  } catch {
    return null;
  }
}

export async function executeSearchBoxAction(page, searchBoxIndex, query) {
  const cleanQ = String(query || "").trim();
  if (!cleanQ) return false;
  let target = page.locator(`[data-js-usearch="${searchBoxIndex}"]`).first();
  if ((await target.count()) === 0) {
    target = page.locator('input[name="query"]:visible, input[placeholder="Search"]:visible, input[type="search"]:visible, input[placeholder*="Search" i]:visible').first();
  }
  if ((await target.count()) === 0) return false;

  await target.scrollIntoViewIfNeeded().catch(() => {});
  const tag = await target.evaluate((el) => el.tagName.toLowerCase()).catch(() => "");
  if (tag !== "input") {
    await target.click({ timeout: 5000 }).catch(() => {});
    await page.waitForTimeout(500);
    // On MyScheme homepage, clicking header trigger opens /search or focuses `input[name="query"]`
    const revealedInput = page.locator('input[name="query"]:visible, input[placeholder="Search"]:visible, input[type="search"]:visible, input[placeholder*="Search" i]:visible').first();
    await revealedInput.waitFor({ state: "visible", timeout: 4500 }).catch(() => {});
    if ((await revealedInput.count()) > 0 && (await revealedInput.isVisible().catch(() => false))) {
      target = revealedInput;
    } else {
      return false;
    }
  }

  await target.click({ timeout: 4000 }).catch(() => {});
  await target.fill("").catch(() => {});
  await target.pressSequentially(cleanQ, { delay: 30 }).catch(async () => {
    await target.fill(cleanQ);
  });
  await page.waitForTimeout(250);
  await Promise.all([
    page.waitForURL((u) => !u.toString().endsWith("/"), { timeout: 6000 }).catch(() => {}),
    target.press("Enter"),
  ]);
  await page.locator('a[href*="/schemes/"]:visible').first().waitFor({ timeout: 6500 }).catch(() => {});
  await page.waitForTimeout(900);
  return true;
}

export async function executeClickableAction(page, ctx, clickIndex) {
  const btn = page.locator(`[data-js-navidx="${clickIndex}"]`).first();
  if ((await btn.count()) === 0 || !(await btn.isVisible().catch(() => false))) {
    return { clicked: false, page };
  }
  await btn.scrollIntoViewIfNeeded().catch(() => {});
  const popupPromise = ctx ? ctx.waitForEvent("page", { timeout: 4500 }).catch(() => null) : Promise.resolve(null);
  await btn.click({ timeout: 6000 }).catch(async () => {
    await btn.click({ force: true, timeout: 4000 }).catch(() => {});
  });
  const popup = await popupPromise;
  let activePage = page;
  if (popup) {
    await popup.waitForLoadState("domcontentloaded", { timeout: 14000 }).catch(() => {});
    activePage = popup;
  } else {
    await activePage.waitForLoadState("domcontentloaded", { timeout: 10000 }).catch(() => {});
    await activePage.waitForTimeout(1000);
  }
  return { clicked: true, page: activePage };
}

function heuristicStandaloneNavDecision(formSnapshot, schemeIdentifier, sessionPlan, searchedUrls) {
  const url = formSnapshot.url || "";
  const slug = String(sessionPlan?.scheme_slug || schemeIdentifier || "").toLowerCase();
  const titleWords = String(sessionPlan?.scheme_name_en || schemeIdentifier || "")
    .toLowerCase()
    .replace(/[-_]+/g, " ")
    .split(/\s+/)
    .filter((w) => w.length >= 4 && !/scheme|yojana|portal|government|india/.test(w));

  const clickables = formSnapshot.clickables || [];
  let best = null;
  let bestScore = 0;
  for (const cl of clickables) {
    const lt = (cl.text || "").toLowerCase();
    const lh = (cl.href || "").toLowerCase();
    if (/faq|contact|privacy|twitter|facebook|youtube|visit umang|sign out|logout/.test(lt)) continue;
    let sc = 0;
    if (slug && lh.includes(`/schemes/${slug}`)) sc += 110;
    if (lh.includes("/schemes/") && titleWords.some((w) => lt.includes(w) || lh.includes(w))) sc += 65;
    if (/apply\s*now|apply\s*online|proceed\s*to\s*apply|new\s*registration|applicant\s*login|new\s*farmer\s*registration/.test(lt)) sc += 52;
    else if (/find\s*schemes\s*for\s*you|check\s*eligibility/.test(lt)) sc += 35;
    if (/myscheme\.gov\.in/i.test(url) && (lt === "sign in" || lt === "login")) sc -= 50;
    if (sc > bestScore) {
      bestScore = sc;
      best = cl;
    }
  }
  if (best && bestScore >= 55) {
    return { mode: "NAVIGATE", click_index: best.index, reason: `Navigating via "${best.text}"` };
  }
  if ((formSnapshot.search_boxes || []).length > 0 && !searchedUrls.has(url)) {
    const query = String(sessionPlan?.scheme_name_en || schemeIdentifier || "").replace(/[-_]+/g, " ").trim();
    if (query) {
      return { mode: "SEARCH", search_index: formSnapshot.search_boxes[0].index, search_query: query };
    }
  }
  if (best && bestScore >= 35) {
    return { mode: "NAVIGATE", click_index: best.index, reason: `Navigating via "${best.text}"` };
  }
  return null;
}

/**
 * Navigates JanSamarth from `/home` or `/government-of-india-schemes` to the selected scheme's journey.
 */
export async function navigateJanSamarthSchemeJourney(page, schemeConfig, transition) {
  if (!schemeConfig || schemeConfig.portalFamily !== "jansamarth") return;
  const keywords = schemeConfig.navigationEntry?.homeCardKeywords || [];
  const urlNow = page.url();

  if (!urlNow.includes("jansamarth.in")) {
    return;
  }

  if (!/checkEligibility|\/login|\/register/i.test(urlNow)) {
    transition(AGENT_STATES.IDENTIFYING_SCHEME, `Locating "${schemeConfig.schemeNameEn}" journey on JanSamarth`);
    const schemePageUrl = schemeConfig.navigationEntry?.schemePageUrl;
    if (schemePageUrl && urlNow !== schemePageUrl) {
      await page.goto(schemePageUrl, { waitUntil: "domcontentloaded", timeout: 30000 }).catch(() => {});
    }
    await page.waitForSelector("a[href*='checkEligibility'], button:has-text('Check Eligibility')", { timeout: 15000 }).catch(() => {});
    await page.waitForTimeout(800);

    const closeModal = page.locator('button:has-text("Close"), button:has-text("Proceed"), .btn-close').first();
    if (await closeModal.isVisible().catch(() => false)) {
      await closeModal.click().catch(() => {});
      await page.waitForTimeout(400);
    }

    const findMatchingHref = async () =>
      page.evaluate((kws) => {
        const links = Array.from(document.querySelectorAll("a[href*='checkEligibility']"));
        for (const kw of kws) {
          const lowKw = kw.toLowerCase();
          for (const a of links) {
            let cur = a;
            for (let depth = 0; depth < 7 && cur; depth++) {
              cur = cur.parentElement;
              if (!cur) break;
              const txt = (cur.innerText || "").toLowerCase();
              if (txt.includes(lowKw)) {
                return a.getAttribute("href");
              }
            }
          }
        }
        return links[0]?.getAttribute("href") || "";
      }, keywords);

    const targetHref = await findMatchingHref();
    if (targetHref) {
      const fullUrl = targetHref.startsWith("http") ? targetHref : `https://www.jansamarth.in${targetHref}`;
      await page.goto(fullUrl, { waitUntil: "domcontentloaded", timeout: 30000 });
      await page.waitForSelector("mat-radio-button, mat-form-field input, input:not([type='hidden'])", { timeout: 15000 }).catch(() => {});
      await page.waitForTimeout(1200);
    } else {
      const checkBtn = page.locator("a:has-text('Check Eligibility'), button:has-text('Check Eligibility')").first();
      if (await checkBtn.isVisible().catch(() => false)) {
        await checkBtn.click();
        await page.waitForSelector("mat-radio-button, mat-form-field input, input:not([type='hidden'])", { timeout: 15000 }).catch(() => {});
        await page.waitForTimeout(1200);
      }
    }
  }
}

/**
 * Runs the end-to-end adaptive multi-step automation loop on the open Playwright `page`.
 */
function isControlAlreadySatisfied(control, desiredRaw) {
  if (!control) return false;
  const cur = String(control.current_value || "").trim();
  if (!cur) return false;
  const desired = normalizeValueForControl(desiredRaw, control);
  if (!desired) return true;
  if (norm(cur) === norm(desired)) return true;

  if (
    ["radio", "select", "custom_dropdown"].includes(control.field_type) ||
    ["radio_group", "native_radio_group", "button_option_group", "custom_dropdown"].includes(control.control_kind)
  ) {
    const targetOpt = findBestOption(control.options || [], desired);
    if (targetOpt && norm(cur) === norm(targetOpt)) return true;
    if (findBestOption([cur], desired)) return true;
  }

  if (control.field_type === "number" || control.field_type === "currency") {
    const curClean = cur.replace(/[^0-9.-]/g, "");
    const desClean = String(desired).replace(/[^0-9.-]/g, "");
    if (curClean && desClean && Number(curClean) === Number(desClean)) return true;
  }

  if (control.field_type === "checkbox") {
    const wantCheck = norm(desired) === "true" || norm(desired) === "yes" || norm(desired) === "1";
    const isChecked = norm(cur) === "true" || norm(cur) === "yes" || norm(cur) === "1";
    return wantCheck === isChecked;
  }

  return false;
}

export async function runUniversalAutomation({
  page,
  ctx = null,
  schemeIdentifier,
  sessionPlan = {},
  profileContext = {},
  statusPath = "",
  allowMultiStepAdvance = false,
  allowOverwrite = false,
  inspectCustomDropdowns = true,
  skipNavigation = false,
  allowAIMonitor = true,
  apiBase = process.env.JANSAHAYAK_API_BASE || "",
  maxPasses = 12,
}) {
  const startTime = Date.now();
  const stateHistory = [];
  let currentState = AGENT_STATES.DISCOVERING;
  let activePage = page;

  const telemetry = {
    state: currentState,
    scheme_id: schemeIdentifier,
    scheme_name: "",
    portal_url: "",
    page_title: "",
    ai_provider: "",
    state_history: stateHistory,
    steps: [],
    fields: [],
    missing_fields: [],
    validation_errors: [],
    barriers_encountered: [],
    recovery_attempts: 0,
    metrics: {
      total_fields_detected: 0,
      eligible_to_fill: 0,
      mapped_fields: 0,
      filled_verified_fields: 0,
      incorrect_mappings: 0,
      field_detection_accuracy: null,
      mapping_accuracy: null,
      fill_success_rate: null,
    },
    human_action_message: "",
    duration_ms: 0,
  };

  const emitStatus = () => {
    telemetry.duration_ms = Date.now() - startTime;
    if (statusPath) {
      try {
        const tmp = statusPath + ".tmp";
        fs.writeFileSync(tmp, JSON.stringify(telemetry, null, 2));
        fs.renameSync(tmp, statusPath);
      } catch {}
    }
  };

  const transition = (nextState, message = "") => {
    currentState = nextState;
    telemetry.state = nextState;
    stateHistory.push({ state: nextState, message, timestamp: new Date().toISOString() });
    if (message) telemetry.human_action_message = message;
    emitStatus();
  };

  try {
    transition(AGENT_STATES.DISCOVERING, "Inspecting active browser URL & readiness");
    await activePage.waitForLoadState("domcontentloaded", { timeout: 15000 }).catch(() => {});
    telemetry.portal_url = activePage.url();
    emitStatus();

    const schemeConfig = resolveSchemeConfig(schemeIdentifier || sessionPlan?.scheme_slug || sessionPlan?.scheme_name_en);
    telemetry.scheme_id = schemeConfig?.schemeId || schemeIdentifier;
    telemetry.scheme_name = schemeConfig?.schemeNameEn || sessionPlan?.scheme_name_en || schemeIdentifier;

    transition(AGENT_STATES.IDENTIFYING_SCHEME, `Preparing configuration for ${telemetry.scheme_name}`);
    if (!skipNavigation) {
      await navigateJanSamarthSchemeJourney(activePage, schemeConfig, transition);
      telemetry.portal_url = activePage.url();
    }

    const installEditWatcher = async (pg) => {
      await pg.evaluate(() => {
        if (window.__jsUserEditWatcherInstalled) return;
        window.__jsUserEditWatcherInstalled = true;
        const mark = (e) => {
          if (window.__jsAgentProgrammaticFill || !e?.isTrusted) return;
          const el = e.target?.closest?.("input, select, textarea, mat-radio-group, mat-select, [role='radiogroup'], [role='combobox']");
          if (!el) return;
          const cur = ("value" in el ? String(el.value || "").trim() : "1");
          if (cur === "") delete el.dataset.jsUserEdited;
          else el.dataset.jsUserEdited = "true";
        };
        document.addEventListener("input", mark, true);
        document.addEventListener("change", mark, true);
      }).catch(() => {});
    };
    await installEditWatcher(activePage);

    const processedFieldsByKey = new Map();
    const aiHistory = [];
    const searchedUrls = new Set();
    let pass = 0;
    let navHops = 0;
    let stepAdvances = 0;
    let aiUnavailable = false;
    let lastAIUserMessage = "";
    const allowSearchNavigation = !skipNavigation;
    const allowWizardAutoAdvance = Boolean(allowMultiStepAdvance || !skipNavigation);

    while (pass < maxPasses) {
      pass++;
      transition(AGENT_STATES.INSPECTING_FORM, `Inspecting DOM & Accessibility Tree (Pass ${pass})`);
      let formSnapshot = await inspectUniversalForm(activePage, ctx, { inspectCustomDropdowns });
      const getNonLangControls = (snap) =>
        (snap?.fields || []).filter(
          (f) => !((f.control_kind === "custom_dropdown" || f.field_type === "select") && /lang|english|हिंदी/i.test(`${f.aria_label} ${f.placeholder} ${f.nearby_question} ${(f.options || []).slice(0, 6).join(" ")}`))
        );

      if (pass === 1 && getNonLangControls(formSnapshot).length === 0) {
        await activePage.waitForSelector("mat-radio-button, mat-form-field input, input:not([type='hidden']):not([type='search']), textarea, form select", { timeout: 5500 }).catch(() => {});
        await activePage.waitForTimeout(700);
        formSnapshot = await inspectUniversalForm(activePage, ctx, { inspectCustomDropdowns });
      }

      telemetry.portal_url = formSnapshot.url;
      telemetry.page_title = formSnapshot.title;
      emitStatus();

      for (const b of formSnapshot.barriers_detected || []) {
        if (!telemetry.barriers_encountered.includes(b)) telemetry.barriers_encountered.push(b);
      }

      const nonLangControls = getNonLangControls(formSnapshot);
      const isAuthGatePage =
        /\/login\b|\/register\b/i.test(formSnapshot.url) &&
        nonLangControls.length > 0 &&
        nonLangControls.every((f) => f.is_human_gate || /email|mobile|captcha|otp/i.test(f.field_label));
      if (isAuthGatePage) {
        telemetry.barriers_encountered = [...new Set([...telemetry.barriers_encountered, "AUTHENTICATION_REQUIRED", ...formSnapshot.barriers_detected])];
      }

      let aiDecision = null;
      if (allowAIMonitor && !aiUnavailable && apiBase) {
        aiDecision = await consultAIMonitorSupervisor({
          page: activePage,
          schemeIdentifier,
          sessionPlan,
          formSnapshot,
          profileContext,
          passNumber: pass,
          history: aiHistory,
          apiBase,
        });
        if (!aiDecision) {
          aiUnavailable = true;
        } else {
          if (aiDecision.ai_provider) telemetry.ai_provider = aiDecision.ai_provider;
          if (aiDecision.user_message) lastAIUserMessage = aiDecision.user_message;
          telemetry.steps.push({
            pass,
            url: formSnapshot.url,
            mode: aiDecision.mode,
            ai_provider: aiDecision.ai_provider || "",
            summary: aiDecision.page_summary || "",
          });
        }
      }

      // If no fillable non-language form controls exist yet on a landing/search/scheme page, actively navigate/search!
      if (nonLangControls.length === 0) {
        if (allowSearchNavigation && navHops < 4) {
          const dec =
            aiDecision ||
            heuristicStandaloneNavDecision(formSnapshot, schemeIdentifier, sessionPlan, searchedUrls);
          if (dec?.mode === "SEARCH" && dec.search_index >= 0 && !searchedUrls.has(formSnapshot.url)) {
            searchedUrls.add(formSnapshot.url);
            aiHistory.push(`SEARCH:${formSnapshot.url}`);
            transition(AGENT_STATES.DISCOVERING, dec.user_message || `Searching portal for "${dec.search_query}"`);
            const okSearch = await executeSearchBoxAction(activePage, dec.search_index, dec.search_query);
            if (okSearch) {
              navHops++;
              await installEditWatcher(activePage);
              continue;
            }
          }
          if (dec?.mode === "NAVIGATE" && dec.click_index >= 0) {
            aiHistory.push(`NAV:${formSnapshot.url}->${dec.click_index}`);
            transition(AGENT_STATES.IDENTIFYING_SCHEME, dec.user_message || dec.reason || "Navigating to scheme form...");
            const navRes = await executeClickableAction(activePage, ctx, dec.click_index);
            if (navRes.clicked) {
              activePage = navRes.page;
              navHops++;
              await installEditWatcher(activePage);
              continue;
            }
          }
          if (dec?.mode === "SCROLL_DOWN") {
            aiHistory.push(`SCROLL:${formSnapshot.url}`);
            await activePage.evaluate(() => window.scrollBy({ top: 480, behavior: "smooth" })).catch(() => {});
            await activePage.waitForTimeout(700);
            navHops++;
            continue;
          }
        }
        break;
      }

      transition(AGENT_STATES.MAPPING_FIELDS, `Mapping ${formSnapshot.fields.length} discovered controls to verified JanSahayak profile`);
      const mapping = mapDiscoveredFields(formSnapshot.fields, sessionPlan, profileContext, schemeConfig);
      if (aiDecision && Array.isArray(aiDecision.fills) && aiDecision.fills.length > 0) {
        mergeAIMonitorMappings(mapping, aiDecision, formSnapshot.fields);
      }

      const actionable = [];
      let unfilledGatesCount = 0;
      for (const m of mapping.mapped_fields) {
        const rawCtrl = formSnapshot.fields.find((f) => f.field_index === m.field_index);
        if (m.status === "verification_required") {
          if (m.barrier_type && !telemetry.barriers_encountered.includes(m.barrier_type)) {
            telemetry.barriers_encountered.push(m.barrier_type);
          }
          if (!rawCtrl?.current_value) unfilledGatesCount++;
          processedFieldsByKey.set(`${pass}:${m.field_index}:${m.field_label}`, { ...m, display_status: "Verification required" });
          continue;
        }
        if (m.status === "skipped") continue;

        if (m.status === "mapped" && !isControlAlreadySatisfied(rawCtrl, m.value)) {
          actionable.push({ mapped: m, control: rawCtrl });
        } else if (m.status === "mapped" && rawCtrl?.current_value) {
          processedFieldsByKey.set(`${pass}:${m.field_index}:${m.field_label}`, { ...m, status: "filled", display_status: "Successfully filled", actual_value: rawCtrl.current_value });
        } else if (m.status === "conflict") {
          processedFieldsByKey.set(`${pass}:${m.field_index}:${m.field_label}`, { ...m, display_status: "Awaiting user input" });
        } else if (m.status === "needs_manual_review") {
          processedFieldsByKey.set(`${pass}:${m.field_index}:${m.field_label}`, { ...m, display_status: "Needs manual review" });
        } else {
          processedFieldsByKey.set(`${pass}:${m.field_index}:${m.field_label}`, { ...m, display_status: "Information missing" });
        }
      }

      // Fill mapped controls ordered so parent dependencies execute before child cascades
      let anyConditionalTriggered = false;
      let pageFilledCount = 0;
      if (actionable.length > 0) {
        transition(AGENT_STATES.FILLING_FORM, `Auto-filling ${actionable.length} mapped field(s)`);
        const depRank = (k) => {
          if (k === "scheme_branch" || k === "kcc_facility_type") return 0;
          if (k === "state_code") return 1;
          if (k === "district" || k === "ownership_type") return 2;
          if (k === "sub_district") return 3;
          if (k === "block") return 4;
          return 10;
        };
        actionable.sort((a, b) => depRank(a.mapped.canonical_key) - depRank(b.mapped.canonical_key));

        for (const item of actionable) {
          let res = await fillAndVerifyControl(activePage, item.control, item.mapped.value, allowOverwrite);
          if (res.status === "validation_failed" && /no longer visible/i.test(res.reason || "")) {
            telemetry.recovery_attempts++;
            const freshSnap = await inspectUniversalForm(activePage, ctx, { inspectCustomDropdowns: false });
            const freshCtrl = freshSnap.fields.find((nf) => norm(nf.field_label) === norm(item.control.field_label));
            if (freshCtrl) {
              res = await fillAndVerifyControl(activePage, freshCtrl, item.mapped.value, allowOverwrite);
            }
          }

          transition(AGENT_STATES.VERIFYING_FIELDS, `Verified "${item.mapped.field_label}": ${res.status}`);
          if (res.status === "filled") {
            pageFilledCount++;
            if (res.triggered_conditional) anyConditionalTriggered = true;
          }

          const displayStatus =
            res.status === "filled"
              ? "Successfully filled"
              : res.status === "needs_manual_review"
                ? "Needs manual review"
                : "Validation failed";
          processedFieldsByKey.set(`${pass}:${item.mapped.field_index}:${item.mapped.field_label}`, {
            ...item.mapped,
            status: res.status,
            display_status: displayStatus,
            actual_value: res.actual_value ?? null,
            error_reason: res.reason || "",
          });

          if (item.mapped.canonical_key === "scheme_branch" || item.mapped.canonical_key === "kcc_facility_type") {
            await activePage.waitForFunction(
              () => document.querySelectorAll("mat-radio-group, [role='radiogroup'], mat-select, [role='combobox'], input:not([type='radio'])").length > 3,
              null,
              { timeout: 7000 }
            ).catch(() => {});
            await activePage.waitForTimeout(500);
            break;
          }
        }
      }

      // Check post-fill validation errors directly from live DOM
      const postErrors = await activePage.evaluate(() =>
        Array.from(document.querySelectorAll("mat-error, .invalid-feedback, .error, [role='alert']"))
          .filter((el) => getComputedStyle(el).display !== "none" && el.getClientRects().length > 0)
          .map((el) => (el.innerText || "").replace(/\s+/g, " ").trim())
          .filter((t) => t.length > 2)
      ).catch(() => []);
      telemetry.validation_errors = [...new Set([...telemetry.validation_errors, ...postErrors])];

      if (anyConditionalTriggered && pageFilledCount > 0) {
        await activePage.waitForTimeout(550);
        continue; // Re-inspect newly revealed conditional controls or cascading dropdown options in next pass!
      }

      // Safe Multi-Step Wizard Progression (ONLY when ZERO unfilled human gates & ZERO blocking errors exist)
      const missingCountOnPage = mapping.mapped_fields.filter((m) => m.status === "missing" && m.required).length;
      const safeToAdvance =
        unfilledGatesCount === 0 &&
        telemetry.validation_errors.length === 0 &&
        missingCountOnPage === 0 &&
        stepAdvances < 5;

      if (safeToAdvance) {
        const aiNextIdx = aiDecision?.next_step_index ?? -1;
        if (allowWizardAutoAdvance && aiNextIdx >= 0) {
          aiHistory.push(`NEXT:${formSnapshot.url}->${aiNextIdx}`);
          const navRes = await executeClickableAction(activePage, ctx, aiNextIdx);
          if (navRes.clicked) {
            activePage = navRes.page;
            stepAdvances++;
            await installEditWatcher(activePage);
            continue;
          }
        } else if (allowMultiStepAdvance) {
          const nextBtn = activePage.locator("button:visible, input[type='button']:visible").filter({
            hasText: /^(next|save\s*&\s*next|continue|proceed)$/i,
          }).first();
          if ((await nextBtn.count()) > 0 && !(await nextBtn.isDisabled().catch(() => true))) {
            await nextBtn.click();
            await activePage.waitForTimeout(800);
            stepAdvances++;
            continue;
          }
        }
      }

      break;
    }

    // Deduplicate latest status per field_label/index cleanly for report
    const latestByLabel = new Map();
    for (const item of processedFieldsByKey.values()) {
      const k = `${item.field_label}|${item.field_type}`;
      const prev = latestByLabel.get(k);
      if (!prev || item.status === "filled" || prev.status === "missing") {
        latestByLabel.set(k, item);
      }
    }
    const finalFields = Array.from(latestByLabel.values());
    telemetry.fields = finalFields;
    telemetry.missing_fields = finalFields.filter((f) => f.status === "missing").map((f) => f.canonical_key || f.field_label);

    // Honest Metrics Calculation (never report 1.0 success on 0 detected fields!)
    const totalDetected = finalFields.length;
    const mappedFields = finalFields.filter((f) => f.canonical_key || f.status === "mapped" || f.status === "filled").length;
    const eligibleToFill = finalFields.filter((f) => f.status === "filled" || f.status === "validation_failed").length;
    const filledVerified = finalFields.filter((f) => f.status === "filled").length;

    telemetry.metrics = {
      total_fields_detected: totalDetected,
      mapped_fields: mappedFields,
      eligible_to_fill: eligibleToFill,
      filled_verified_fields: filledVerified,
      missing_count: telemetry.missing_fields.length,
      validation_error_count: telemetry.validation_errors.length,
      fill_success_rate:
        eligibleToFill > 0 ? Number((filledVerified / eligibleToFill).toFixed(4)) : totalDetected === 0 ? 0 : null,
    };

    const authRequired =
      telemetry.barriers_encountered.includes("AUTHENTICATION_REQUIRED") ||
      telemetry.barriers_encountered.includes("LOGIN_REQUIRED") ||
      /\/login\b|\/register\b/i.test(telemetry.portal_url || "");

    if (authRequired) {
      transition(
        AGENT_STATES.AUTHENTICATION_REQUIRED,
        `Authentication / verification gate reached (${telemetry.barriers_encountered.join(", ") || "LOGIN_REQUIRED"}). Citizen must sign in manually.`
      );
    } else if (totalDetected === 0) {
      const honestMsg =
        lastAIUserMessage && !/submitted form|all eligible fields filled/i.test(lastAIUserMessage)
          ? lastAIUserMessage
          : "No auto-fillable application form fields detected on this screen yet. Open the scheme's Apply / Eligibility page and click Re-Scan & Fill.";
      transition(AGENT_STATES.WAITING_FOR_USER, honestMsg);
    } else if (telemetry.barriers_encountered.length > 0 || finalFields.some((f) => f.status === "missing" || f.status === "conflict" || f.status === "needs_manual_review")) {
      transition(
        AGENT_STATES.WAITING_FOR_USER,
        telemetry.barriers_encountered.length > 0
          ? `Filled ${filledVerified} field(s) and stopped safely at human verification gate(s): ${telemetry.barriers_encountered.join(", ")}. Complete manual verification/review before proceeding.`
          : `Filled ${filledVerified} field(s) from verified profile. Supply missing details or review highlighted inputs before continuing.`
      );
    } else if (filledVerified > 0) {
      transition(AGENT_STATES.WAITING_FOR_USER, `All ${filledVerified} eligible field(s) filled and verified. Review & submit manually on the portal.`);
    } else {
      transition(
        AGENT_STATES.WAITING_FOR_USER,
        lastAIUserMessage || "Portal controls inspected; manual review needed before proceeding."
      );
    }
  } catch (err) {
    transition(AGENT_STATES.FAILED, err?.message || String(err));
  }

  return telemetry;
}
