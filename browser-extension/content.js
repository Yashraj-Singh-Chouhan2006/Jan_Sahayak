// JanSahayak Portal Co-Pilot Content Script (Active Portal Tab)
// Supports real live https://pmkisan.gov.in/RegistrationFormupdated.aspx DOM structure & ASP.NET WebForms postbacks.
// NEVER fills, reads, logs, or transmits Aadhaar, CAPTCHA, OTP, Biometrics, or Consent checkboxes, and NEVER auto-submits.
(() => {
  if (window.__jansahayakInjected) return;
  window.__jansahayakInjected = true;
  document.documentElement.dataset.jansahayakExt = "0.3.0";

  const HUMAN_GATE_RE =
    /aadhaar|aadhar|captcha|capcha|otp|one[\s_-]*time|biometric|fingerprint|esign|consent|declaration|undertaking|submit|sendotp|txtsrch/i;

  const BLOCKED_DOM_IDS = new Set([
    "txtsrch",
    "contentplaceholder1_txtcaptcha",
    "contentplaceholder1_btnsendotp",
    "contentplaceholder1_refreshcaptch",
    "contentplaceholder1_show_password1",
    "chkdeclaration",
    "contentplaceholder1_chkdeclarationgiven",
  ]);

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

  let activeSessionPlan = null;

  function markPotentialUserEdit(ev) {
    const el = ev?.target;
    if (!el || !(el instanceof HTMLElement)) return;
    if (!["INPUT", "SELECT", "TEXTAREA"].includes(el.tagName)) return;
    if (el.closest("#jansahayak-copilot-widget")) return;
    if (el.dataset.jsApplying === "true") return;
    if (el.dataset.jsFilledValue !== undefined && el.value === el.dataset.jsFilledValue && el.type !== "radio") {
      return;
    }
    el.dataset.jsUserEdited = "true";
  }
  document.addEventListener("input", markPotentialUserEdit, true);
  document.addEventListener("change", markPotentialUserEdit, true);

  function normalizeText(s) {
    return String(s || "")
      .toLowerCase()
      .replace(/[*_:()[\]/.]/g, " ")
      .replace(/\s+/g, " ")
      .trim();
  }

  function isVisible(el) {
    if (!el || el.disabled || el.type === "hidden") return false;
    const st = window.getComputedStyle(el);
    return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
  }

  function getAccessibleLabelText(el) {
    if (el.labels && el.labels.length > 0) {
      return Array.from(el.labels)
        .map((l) => l.innerText || l.textContent)
        .join(" ");
    }
    if (el.id) {
      const explicit = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
      if (explicit) return explicit.innerText || explicit.textContent || "";
    }
    const wrapLabel = el.closest("label");
    if (wrapLabel) return wrapLabel.innerText || wrapLabel.textContent || "";
    const aria = el.getAttribute("aria-label") || el.getAttribute("placeholder") || "";
    if (aria) return aria;

    // ASP.NET Bootstrap pattern on pmkisan.gov.in/RegistrationFormupdated.aspx:
    // <div class="form-group"><label>Enter Mobile No : </label><input ...></div>
    const formGroup = el.closest(".form-group, .col-12, td, .field, .row, [role='group'], .question-box, fieldset");
    if (formGroup) {
      const labels = Array.from(formGroup.querySelectorAll("label, mat-label, .control-label, b, strong, legend, h4, p"))
        .filter((lbl) => !lbl.contains(el) && !el.contains(lbl) && !lbl.closest("mat-radio-group, [role='radiogroup']") && lbl.innerText && lbl.innerText.trim().length > 2 && lbl.innerText.trim().length < 180);
      if (labels.length >= 1) {
        return labels[0].innerText || labels[0].textContent || "";
      }
    }
    // Walk up Angular Material group containers when label sits above wrapper
    let cur = el;
    for (let d = 0; d < 6 && cur; d++) {
      cur = cur.parentElement;
      if (!cur) break;
      if (cur.getAttribute?.("role") === "group") {
        const directTexts = Array.from(cur.childNodes)
          .filter((n) => n.nodeType === 1 && !n.contains(el) && !["INPUT", "SELECT", "BUTTON", "MAT-RADIO-GROUP", "MAT-SELECT"].includes(n.tagName))
          .map((n) => (n.innerText || "").trim())
          .filter((t) => t.length > 2 && t !== "INR");
        if (directTexts.length > 0) return directTexts.join(" ");
      }
    }
    const td = el.closest("td");
    if (td && td.previousElementSibling) {
      return td.previousElementSibling.innerText || td.previousElementSibling.textContent || "";
    }
    // Angular / Material / JanSamarth question hierarchy fallback
    const roleGrp = el.closest('[role="group"], [role="region"], mat-radio-group, fieldset');
    if (roleGrp) {
      const lblNode = roleGrp.querySelector("h3, h4, h5, p, legend, mat-label");
      if (lblNode && !lblNode.contains(el)) return lblNode.innerText || lblNode.textContent || "";
    }
    let curNode = el;
    for (let d = 0; d < 6 && curNode; d++) {
      curNode = curNode.parentElement;
      if (!curNode) break;
      const prev = curNode.previousElementSibling;
      if (prev && !prev.querySelector("input, select, mat-select") && prev.innerText && prev.innerText.trim().length < 180) {
        return prev.innerText;
      }
    }
    return "";
  }

  function isHumanGateElement(el) {
    if (!el) return true;
    const idLow = String(el.id || "").toLowerCase();
    if (BLOCKED_DOM_IDS.has(idLow)) return true;
    const type = normalizeText(el.type);
    if (type === "password" || type === "submit" || type === "image") return true;
    const descriptor = normalizeText(
      [
        el.id,
        el.name,
        el.getAttribute("aria-label"),
        el.getAttribute("placeholder"),
        getAccessibleLabelText(el),
      ]
        .join(" ")
        .replace(/as per\s+aadhaa?r/gi, "")
    );
    return HUMAN_GATE_RE.test(descriptor);
  }

  function detectRegistrationStage() {
    const href = window.location.href;
    const isPMKisanHost = /pmkisan\.gov\.in/i.test(href);
    const isJanSamarthHost = /jansamarth\.in/i.test(href);
    const isJanSamarthSim = /^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?\/jansamarth-sim/i.test(href);
    const isLocalSimulation =
      /^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?\/(pmkisan-stage2-sim|jansamarth-sim)/i.test(href) &&
      Boolean(document.getElementById("stage2FormContainer") || document.getElementById("acknowledgementBox") || document.getElementById("janSamarthSimRoot"));

    if (isJanSamarthHost || isJanSamarthSim) {
      if (/\/login\b|\/register\b/i.test(href)) {
        return {
          is_pmkisan: false,
          is_jansamarth: isJanSamarthHost,
          is_local_simulation: isJanSamarthSim,
          is_registration_page: true,
          session_expired: false,
          stage: "auth_gate",
          stage_label: "JanSamarth Login / OTP / Captcha Gate (Manual Only)",
          has_webforms: false,
        };
      }
      return {
        is_pmkisan: false,
        is_jansamarth: isJanSamarthHost,
        is_local_simulation: isJanSamarthSim,
        is_registration_page: true,
        session_expired: false,
        stage: "eligibility_assessment",
        stage_label: isJanSamarthSim
          ? "LOCAL SIMULATION — JanSamarth Adaptive Multi-Scheme Form"
          : "JanSamarth Official Multi-Scheme Portal",
        has_webforms: false,
      };
    }

    const isRegistrationUrl =
      /RegistrationFormupdated\.aspx|RegistrationForm\.aspx|RegistrationFormNew\.aspx/i.test(href) ||
      isLocalSimulation ||
      (/^http:\/\/127\.0\.0\.1:\d+\/?$/i.test(href) && Boolean(document.getElementById("stage1")));

    const sessionErrEl = document.getElementById("ContentPlaceHolder1_lblSessionError");
    const isSessionExpired =
      document.getElementById("stage2FormContainer")?.getAttribute("data-session-expired") === "true" ||
      Boolean(sessionErrEl && !sessionErrEl.classList.contains("hidden") && /session_expired|expired/i.test(sessionErrEl.textContent || ""));

    const hasAadhaarInput = Boolean(document.querySelector("#txtsrch, input[name='ctl00$ContentPlaceHolder1$txtsrch']"));
    const hasMobileInput = Boolean(document.querySelector("#ContentPlaceHolder1_txtMobileNo, input[name='ctl00$ContentPlaceHolder1$txtMobileNo']"));
    const hasSendOtp = Boolean(document.querySelector("#ContentPlaceHolder1_btnSendOTP, input[name='ctl00$ContentPlaceHolder1$btnSendOTP']"));
    const hasWebForms = Boolean(document.querySelector('input[name="__VIEWSTATE"], #ContentPlaceHolder1_Panel1'));

    const ackInfo = scanAcknowledgement();
    if (isRegistrationUrl && ackInfo.detected_external_ref) {
      return {
        is_pmkisan: isPMKisanHost,
        is_local_simulation: isLocalSimulation,
        is_registration_page: true,
        session_expired: false,
        stage: "stage3_acknowledgement",
        stage_label: isLocalSimulation
          ? "LOCAL SIMULATION — Stage 3 Simulated Acknowledgement"
          : "Stage 3: Official Acknowledgement",
        has_webforms: hasWebForms,
        detected_external_ref: ackInfo.detected_external_ref,
      };
    }

    if (isRegistrationUrl && (hasAadhaarInput || hasMobileInput || hasSendOtp) && isVisible(document.querySelector("#txtsrch, #ContentPlaceHolder1_txtMobileNo"))) {
      return {
        is_pmkisan: isPMKisanHost,
        is_local_simulation: false,
        is_registration_page: true,
        session_expired: false,
        stage: "step1_initial_gate",
        stage_label: "Stage 1: Aadhaar / Mobile / State / CAPTCHA / OTP Gate",
        has_webforms: hasWebForms,
      };
    }

    const stage2Controls = Array.from(document.querySelectorAll("input, select"))
      .filter((el) => isVisible(el) && /district|block|village|ifsc|khasra|account|farmer/i.test(`${el.id} ${el.name} ${getAccessibleLabelText(el)}`));
    if (isRegistrationUrl && (isLocalSimulation || stage2Controls.length > 0)) {
      return {
        is_pmkisan: isPMKisanHost,
        is_local_simulation: isLocalSimulation,
        is_registration_page: true,
        session_expired: isSessionExpired,
        stage: "step2_post_otp_form",
        stage_label: isLocalSimulation
          ? "LOCAL SIMULATION — Stage 2 Post-OTP Farmer, Bank & Land Form"
          : "Stage 2: Post-OTP Farmer, Bank & Land Details",
        has_webforms: hasWebForms,
      };
    }

    return {
      is_pmkisan: isPMKisanHost,
      is_local_simulation: false,
      is_registration_page: false,
      session_expired: false,
      stage: "unsupported_page",
      stage_label: isPMKisanHost
        ? "Unsupported PM-KISAN Page (Open New Farmer Registration: RegistrationFormupdated.aspx)"
        : "Unsupported Page (Navigate to https://pmkisan.gov.in/RegistrationFormupdated.aspx)",
      has_webforms: hasWebForms,
    };
  }

  function findControlForField(field) {
    // 1. Prefer verified DOM selectors first (checking visibility strictly)
    if (Array.isArray(field.verified_dom_selectors)) {
      for (const sel of field.verified_dom_selectors) {
        try {
          const el = document.querySelector(sel);
          if (el && isVisible(el)) return { el, matchedBy: `verified_selector:${sel}` };
        } catch {
          // ignore malformed selector
        }
      }
    }

    // 2. Fallback to exact/substring accessible label matching on visible controls (including custom Angular mat-select/mat-radio-group)
    const hints = (field.portal_label_hints || []).map(normalizeText).filter(Boolean);
    const controls = Array.from(document.querySelectorAll("input, select, textarea, mat-select, [role='combobox'], mat-radio-group, [role='radiogroup']")).filter(
      (el) => isVisible(el) && el.type !== "submit" && el.type !== "button"
    );

    for (const hint of hints) {
      const exact = controls.find((el) => {
        const lbl = normalizeText(getAccessibleLabelText(el));
        const nameId = normalizeText(`${el.id} ${el.name}`);
        return lbl === hint || nameId === hint;
      });
      if (exact) return { el: exact, matchedBy: `accessible_label_exact:${hint}` };
    }

    for (const hint of hints) {
      const partial = controls.find((el) => {
        const lbl = normalizeText(getAccessibleLabelText(el));
        const nameId = normalizeText(`${el.id} ${el.name}`);
        return (
          lbl.includes(hint) ||
          nameId.includes(hint.replace(/\s+/g, "_")) ||
          nameId.includes(hint.replace(/\s+/g, ""))
        );
      });
      if (partial) return { el: partial, matchedBy: `accessible_label_partial:${hint}` };
    }
    return null;
  }

  function normalizeFieldValueForDOM(field, el) {
    let val = field.value;
    if (field.internal_field === "mobile_number") {
      const digits = String(val || "").replace(/\D/g, "");
      return digits.length >= 10 ? digits.slice(-10) : digits;
    }
    if (field.internal_field === "state_code" || (el.tagName === "SELECT" && STATE_CODE_MAP[String(val || "").toUpperCase().trim()])) {
      const code = String(val || "").toUpperCase().trim();
      if (STATE_CODE_MAP[code]) return STATE_CODE_MAP[code];
    }
    return String(val ?? "");
  }

  function shouldPreserveUserEdit(el, allowOverwrite) {
    if (allowOverwrite) return false;
    if (el.type === "radio") {
      const group = document.querySelectorAll(`input[type="radio"][name="${CSS.escape(el.name)}"]`);
      return Array.from(group).some((r) => r.checked && r.dataset.jsUserEdited === "true");
    }
    if (el.tagName === "MAT-SELECT" || el.tagName === "MAT-RADIO-GROUP" || el.getAttribute("role") === "combobox" || el.getAttribute("role") === "radiogroup") {
      return el.dataset.jsUserEdited === "true";
    }
    if (el.dataset.jsUserEdited === "true") {
      if (el.tagName === "SELECT") return el.value !== "" && el.value !== "0";
      return (el.value || "").trim() !== "";
    }
    // Also protect non-empty manual text/date/number pre-entered before attachment
    if (el.tagName !== "SELECT" && el.type !== "checkbox" && (el.value || "").trim() !== "" && el.dataset.jsFilledValue === undefined) {
      return true;
    }
    return false;
  }

  function setControlValueSafely(el, strVal, options = {}) {
    const allowOverwrite = Boolean(options.allowOverwrite);
    if (shouldPreserveUserEdit(el, allowOverwrite)) {
      return { ok: false, skippedUserEdited: true, reason: "Existing user-entered value preserved" };
    }

    if (el.tagName === "SELECT") {
      const want = normalizeText(strVal);
      const opt = Array.from(el.options).find(
        (o) =>
          o.value !== "0" &&
          o.value !== "" &&
          (normalizeText(o.value) === want || normalizeText(o.textContent) === want || normalizeText(o.textContent).includes(want))
      );
      if (!opt) return { ok: false, reason: `Dropdown option "${strVal}" not loaded` };
      if (el.value === opt.value) {
        el.dataset.jsFilledValue = opt.value;
        delete el.dataset.jsUserEdited;
        return { ok: true, unchanged: true, selectedText: (opt.textContent || "").trim(), selectedValue: opt.value };
      }
      el.dataset.jsApplying = "true";
      el.value = opt.value;
      el.dataset.jsFilledValue = opt.value;
      delete el.dataset.jsUserEdited;
      el.dispatchEvent(new Event("change", { bubbles: true }));
      el.dispatchEvent(new Event("blur", { bubbles: true }));
      delete el.dataset.jsApplying;
      return { ok: true, selectedText: (opt.textContent || "").trim(), selectedValue: opt.value };
    }

    if (el.tagName === "MAT-SELECT" || el.getAttribute("role") === "combobox") {
      el.click();
      const opts = Array.from(document.querySelectorAll(".cdk-overlay-pane mat-option, [role='listbox'] [role='option']"));
      const want = normalizeText(strVal);
      const match = opts.find((o) => normalizeText(o.textContent).includes(want));
      if (!match) {
        document.body.click();
        return { ok: false, reason: `Custom dropdown option "${strVal}" not found` };
      }
      el.dataset.jsApplying = "true";
      match.click();
      el.dataset.jsFilledValue = (match.textContent || "").trim();
      delete el.dataset.jsUserEdited;
      delete el.dataset.jsApplying;
      return { ok: true, selectedText: (match.textContent || "").trim() };
    }

    if (el.tagName === "MAT-RADIO-GROUP" || el.getAttribute("role") === "radiogroup") {
      const want = normalizeText(strVal);
      const radios = Array.from(el.querySelectorAll("mat-radio-button, [role='radio'], input[type='radio']"));
      const match = radios.find((r) => {
        const lbl = r.tagName === "INPUT" ? `${r.value} ${getAccessibleLabelText(r)}` : (r.innerText || r.textContent);
        return normalizeText(lbl).includes(want);
      });
      if (!match) return { ok: false, reason: `Radio group option "${strVal}" not found` };
      if (match.tagName === "INPUT") {
        const group = document.querySelectorAll(`input[type="radio"][name="${CSS.escape(match.name)}"]`);
        match.dataset.jsApplying = "true";
        match.checked = true;
        match.dataset.jsFilledValue = match.value;
        for (const sib of group) delete sib.dataset.jsUserEdited;
        match.dispatchEvent(new Event("change", { bubbles: true }));
        delete match.dataset.jsApplying;
        return { ok: true, selectedText: match.value };
      }
      match.click();
      return { ok: true, selectedText: (match.innerText || "").trim() };
    }

    if (el.type === "radio") {
      const group = document.querySelectorAll(`input[type="radio"][name="${CSS.escape(el.name)}"]`);
      const want = normalizeText(strVal);
      for (const r of group) {
        const rText = normalizeText(`${r.value} ${getAccessibleLabelText(r)}`);
        if (rText.includes(want)) {
          r.dataset.jsApplying = "true";
          r.checked = true;
          r.dataset.jsFilledValue = r.value;
          for (const sib of group) delete sib.dataset.jsUserEdited;
          r.dispatchEvent(new Event("change", { bubbles: true }));
          delete r.dataset.jsApplying;
          return { ok: true };
        }
      }
      return { ok: false, reason: `Radio option "${strVal}" not found` };
    }

    el.dataset.jsApplying = "true";
    el.focus();
    el.value = strVal;
    el.dataset.jsFilledValue = el.value;
    delete el.dataset.jsUserEdited;
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    el.dispatchEvent(new Event("blur", { bubbles: true }));
    delete el.dataset.jsApplying;
    return { ok: true };
  }

  function getSelectSignature(selectEl) {
    return Array.from(selectEl?.options || [])
      .map((o) => `${o.value}:${o.textContent}`)
      .join("|");
  }

  function waitForDependentOptions(selectEl, prevSig, timeoutMs = 2500) {
    return new Promise((resolve) => {
      if (!selectEl) {
        resolve(false);
        return;
      }
      const readyNow = () => selectEl.options.length > 1 && getSelectSignature(selectEl) !== prevSig;
      if (readyNow()) {
        resolve(true);
        return;
      }
      const timer = setTimeout(() => {
        obs.disconnect();
        resolve(selectEl.options.length > 1);
      }, timeoutMs);
      const obs = new MutationObserver(() => {
        if (readyNow()) {
          clearTimeout(timer);
          obs.disconnect();
          resolve(true);
        }
      });
      obs.observe(selectEl, { childList: true, subtree: true });
    });
  }

  function highlightHumanGates() {
    const gatesFound = [];
    const controls = Array.from(document.querySelectorAll("input, select, button"));
    for (const el of controls) {
      if (!isVisible(el)) continue;
      if (isHumanGateElement(el)) {
        el.style.outline = "2px dashed #d97706";
        el.title = "JanSahayak paused: citizen must complete this control manually.";
        gatesFound.push({
          id: el.id || "",
          label: getAccessibleLabelText(el) || el.getAttribute("placeholder") || el.value || el.name || el.id,
          type: el.type || el.tagName.toLowerCase(),
        });
      }
    }
    return gatesFound;
  }

  function readPortalValidationMessages() {
    const msgs = [];
    const candidates = document.querySelectorAll(
      '#ContentPlaceHolder1_lbl_Msg, #ContentPlaceHolder1_lblErrormsg, #ContentPlaceHolder1_lblSessionError, [aria-invalid="true"], .error, .field-error, [data-validation-error="true"]'
    );
    for (const el of candidates) {
      if (el.classList?.contains("hidden")) continue;
      const txt = (el.innerText || el.textContent || "").trim();
      if (txt) msgs.push(txt);
    }
    return Array.from(new Set(msgs));
  }

  async function fillPlan(plan, options = {}) {
    const stageInfo = detectRegistrationStage();
    if (!stageInfo.is_registration_page) {
      return {
        error: "UNSUPPORTED_PAGE",
        message: stageInfo.stage_label,
        portal_url: window.location.href,
        detected_stage: stageInfo.stage,
        populated: [],
      };
    }
    if (stageInfo.session_expired) {
      const expiredReport = {
        error: "SESSION_EXPIRED",
        message: "Portal session expired. Re-authenticate or reset simulation before autofilling.",
        portal_url: window.location.href,
        detected_stage: stageInfo.stage,
        detected_stage_label: stageInfo.stage_label,
        is_local_simulation: Boolean(stageInfo.is_local_simulation),
        populated: [],
        skipped_human_gates: [],
        skipped_user_edited: [],
        missing_citizen_values: [],
        not_visible_on_current_stage: [],
        validation_errors: readPortalValidationMessages(),
        human_gates_highlighted: [],
        stopped_for_human_review: true,
      };
      updateOverlayStatus(plan, expiredReport);
      return expiredReport;
    }

    const report = {
      portal_url: window.location.href,
      detected_stage: stageInfo.stage,
      detected_stage_label: stageInfo.stage_label,
      is_local_simulation: Boolean(stageInfo.is_local_simulation),
      populated: [],
      skipped_human_gates: [],
      skipped_user_edited: [],
      missing_citizen_values: [],
      not_visible_on_current_stage: [],
      validation_errors: [],
      human_gates_highlighted: [],
      stopped_for_human_review: true,
    };

    const fields = Array.isArray(plan?.populated_fields) ? plan.populated_fields : [];
    const ordered = [...fields.filter((f) => !f.depends_on), ...fields.filter((f) => Boolean(f.depends_on))];

    for (const field of ordered) {
      if (field.human_gate || field.input_type === "human_only") {
        report.skipped_human_gates.push({
          field: field.internal_field,
          gate: field.human_gate || "HUMAN_ONLY",
          portal_step: field.portal_step,
        });
        continue;
      }

      if (field.value === undefined || field.value === null || String(field.value).trim() === "") {
        if (!field.portal_step || field.portal_step === stageInfo.stage) {
          report.missing_citizen_values.push(field.internal_field);
        }
        continue;
      }

      const found = findControlForField(field);
      if (!found) {
        report.not_visible_on_current_stage.push({
          field: field.internal_field,
          portal_step: field.portal_step,
          reason: "Control not rendered in active registration stage",
        });
        continue;
      }

      const { el, matchedBy } = found;
      if (isHumanGateElement(el)) {
        el.style.outline = "2px dashed #d97706";
        report.skipped_human_gates.push({
          field: field.internal_field,
          gate: "DOM_GUARD_BLOCKED",
          portal_step: field.portal_step,
        });
        continue;
      }

      let depControl = null;
      let prevDepSig = "";
      if (el.tagName === "SELECT") {
        const depField = ordered.find((c) => c.depends_on === field.internal_field);
        depControl = depField ? findControlForField(depField) : null;
        if (depControl?.el?.tagName === "SELECT") {
          prevDepSig = getSelectSignature(depControl.el);
        }
      }

      const formattedVal = normalizeFieldValueForDOM(field, el);
      const setRes = setControlValueSafely(el, formattedVal, { allowOverwrite: Boolean(options.allowOverwrite) });
      if (!setRes.ok) {
        if (setRes.skippedUserEdited) {
          report.skipped_user_edited.push({
            field: field.internal_field,
            reason: setRes.reason,
          });
        } else {
          report.not_visible_on_current_stage.push({
            field: field.internal_field,
            reason: setRes.reason,
          });
        }
        continue;
      }

      el.style.outline = "2px solid #16a34a";
      report.populated.push({
        field: field.internal_field,
        matched_by: matchedBy,
        selected_text: setRes.selectedText || undefined,
      });

      if (options.stepDelayMs > 0) {
        try {
          el.scrollIntoView({ behavior: "smooth", block: "center" });
        } catch {
          // ignore scroll failures in headless/restricted frames
        }
        const stBox = document.getElementById("js-cp-status");
        if (stBox) {
          stBox.innerHTML = `<div style="color:#0369a1;font-weight:700;">⏳ Filling (${report.populated.length}): ${field.internal_field}...</div>`;
        }
        await new Promise((r) => setTimeout(r, Number(options.stepDelayMs) || 110));
      }

      // Wait for cascading dependent dropdowns in Stage 2 (District -> Sub-District -> Block -> Village)
      if (!setRes.unchanged && depControl?.el?.tagName === "SELECT") {
        await waitForDependentOptions(depControl.el, prevDepSig, 2000);
      }
    }

    report.human_gates_highlighted = highlightHumanGates();
    report.validation_errors = readPortalValidationMessages();
    updateOverlayStatus(plan, report);
    console.info(
      `[JanSahayak Co-Pilot] Fill completed stage=${report.detected_stage} populated=${report.populated.map((p) => p.field).join(",") || "none"} skipped_user=${report.skipped_user_edited.length} manual_gates=${report.human_gates_highlighted.length}`
    );
    return report;
  }

  function scanAcknowledgement() {
    const bodyText = document.body?.innerText || "";
    const match = bodyText.match(
      /(?:registration|acknowledgement|reference|farmer\s*id)\s*(?:no\.?|number|id)\s*[:#-]?\s*([A-Z0-9/_-]{5,32})/i
    );
    return {
      portal_url: window.location.href,
      detected_external_ref: match ? match[1] : "",
      snippet: match ? match[0].slice(0, 180) : "",
    };
  }

  function renderFloatingCoPilotWidget(plan) {
    const stageInfo = detectRegistrationStage();
    if (!stageInfo.is_registration_page || !plan) return;

    let host = document.getElementById("jansahayak-copilot-widget");
    if (!host) {
      host = document.createElement("div");
      host.id = "jansahayak-copilot-widget";
      host.style.cssText =
        "position:fixed;bottom:16px;right:16px;z-index:2147483647;width:330px;background:#ffffff;border:2px solid #1b65a6;border-radius:12px;padding:12px;font-family:system-ui,-apple-system,sans-serif;font-size:12px;color:#0f172a;box-shadow:0 10px 28px rgba(0,0,0,0.22);";
      document.body.appendChild(host);
    }

    const fillableCount = (plan.populated_fields || []).filter(
      (f) => !f.human_gate && f.input_type !== "human_only" && f.value !== null && f.value !== undefined && f.value !== ""
    ).length;
    const isDemoWalkthrough = stageInfo.is_local_simulation && /[?&]demo=1\b/i.test(window.location.search);
    const simBadge = stageInfo.is_local_simulation
      ? `<div style="background:#fee2e2;border:1px solid #dc2626;border-radius:6px;padding:4px 7px;margin-bottom:6px;font-size:10.5px;font-weight:800;color:#991b1b;">⚠️ LOCAL SIMULATION — NOT GOVERNMENT PORTAL</div>`
      : "";
    const manualHint =
      stageInfo.stage === "step2_post_otp_form"
        ? "Manual Required: <strong>Document Upload, Self-Declaration &amp; Final Submit</strong> stay strictly in your hands."
        : "Manual Required: <strong>Aadhaar No, CAPTCHA, Get OTP &amp; Consent</strong> stay strictly in your hands.";
    const animateRow = stageInfo.is_local_simulation
      ? `<label style="display:flex;align-items:center;gap:6px;font-size:11px;color:#334155;margin-bottom:6px;cursor:pointer;">
           <input id="js-cp-animate" type="checkbox" ${isDemoWalkthrough ? "checked" : ""} />
           <span>Step-by-step visual walkthrough (demo mode)</span>
         </label>`
      : "";

    host.innerHTML = `
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:6px;">
        <strong style="font-size:13px;color:#1b65a6;">🛡️ JanSahayak Co-Pilot</strong>
        <button id="js-cp-close" type="button" style="border:none;background:transparent;cursor:pointer;font-size:13px;color:#64748b;">✕</button>
      </div>
      ${simBadge}
      <div style="background:#f1f5f9;border-radius:6px;padding:6px 8px;margin-bottom:6px;font-size:11px;">
        <div><strong>Detected:</strong> ${stageInfo.stage_label}</div>
        <div style="color:#475569;">${fillableCount} safe citizen field(s) prepared • RAM-only ephemeral state</div>
      </div>
      <div style="background:#fff7ed;border:1px solid #fdba74;border-radius:6px;padding:6px 8px;margin-bottom:6px;font-size:11px;color:#9a3412;">
        ${manualHint}
      </div>
      ${animateRow}
      <label style="display:flex;align-items:center;gap:6px;font-size:11px;color:#334155;margin-bottom:6px;cursor:pointer;">
        <input id="js-cp-overwrite" type="checkbox" />
        <span>Allow overwriting user-edited fields</span>
      </label>
      <div id="js-cp-status" style="font-size:11px;color:#334155;margin-bottom:8px;"></div>
      <div style="display:flex;gap:6px;">
        <button id="js-cp-fill" type="button" style="flex:1;padding:7px 10px;border:none;border-radius:7px;background:#16a34a;color:#fff;font-weight:700;font-size:12px;cursor:pointer;">
          ${isDemoWalkthrough ? "▶ Authorize &amp; Watch Autofill" : "Authorize &amp; Fill"}
        </button>
        <button id="js-cp-clear" type="button" style="padding:7px 10px;border:none;border-radius:7px;background:#e2e8f0;color:#1e293b;font-weight:600;font-size:11px;cursor:pointer;">
          Clear
        </button>
      </div>
    `;

    host.querySelector("#js-cp-close")?.addEventListener("click", () => host.remove());
    host.querySelector("#js-cp-fill")?.addEventListener("click", async () => {
      const allowOverwrite = Boolean(host.querySelector("#js-cp-overwrite")?.checked);
      const stepDelayMs = host.querySelector("#js-cp-animate")?.checked ? 110 : 0;
      await fillPlan(activeSessionPlan, { allowOverwrite, stepDelayMs });
    });
    host.querySelector("#js-cp-clear")?.addEventListener("click", () => {
      activeSessionPlan = null;
      chrome.runtime?.sendMessage?.({ type: "JANSAHAYAK_CLEAR_PLAN" });
      host.remove();
    });
  }

  function updateOverlayStatus(_plan, report) {
    const box = document.getElementById("js-cp-status");
    if (!box) return;
    if (report.error === "SESSION_EXPIRED") {
      box.innerHTML = `<div style="color:#b91c1c;font-weight:800;">⛔ ${report.error}: ${report.message}</div>`;
      return;
    }
    const filledNames = report.populated.map((p) => p.field).join(", ") || "None on current stage";
    const missingNames = (report.missing_citizen_values || []).join(", ");
    const preservedNames = (report.skipped_user_edited || []).map((s) => s.field).join(", ");
    const errText = (report.validation_errors || []).join(" | ");
    box.innerHTML =
      `<div style="color:#15803d;font-weight:700;">✔ Populated (${report.populated.length}): ${filledNames}</div>` +
      (preservedNames ? `<div style="color:#0369a1;">🔒 Preserved manual edits: ${preservedNames}</div>` : "") +
      (missingNames ? `<div style="color:#b45309;">⚠ Missing in profile: ${missingNames}</div>` : "") +
      (errText ? `<div style="color:#b91c1c;font-weight:700;">❌ Portal Validation: ${errText}</div>` : "") +
      `<div style="color:#b45309;">⏸ Manual gates highlighted in amber (${report.human_gates_highlighted.length})</div>`;
  }

  // Re-render Co-Pilot bar gracefully after ASP.NET WebForms UpdatePanel partial postbacks (e.g. post-OTP Stage 2)
  function watchForWebFormsTransitions() {
    const main = document.getElementById("MainContent") || document.body;
    if (!main) return;
    const initial = detectRegistrationStage();
    let lastStage = initial.stage;
    let lastExpired = initial.session_expired;
    const observer = new MutationObserver(() => {
      const next = detectRegistrationStage();
      if (next.stage !== lastStage || next.session_expired !== lastExpired) {
        lastStage = next.stage;
        lastExpired = next.session_expired;
        if (activeSessionPlan) renderFloatingCoPilotWidget(activeSessionPlan);
      }
    });
    observer.observe(main, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["data-session-expired", "class"],
    });
  }

  chrome.runtime?.onMessage?.addListener((msg, _sender, sendResponse) => {
    if (msg?.type === "JANSAHAYAK_INSPECT_PAGE") {
      sendResponse({
        stage: detectRegistrationStage(),
        validation_errors: readPortalValidationMessages(),
        human_gates: highlightHumanGates(),
      });
      return false;
    }
    if (msg?.type === "JANSAHAYAK_FILL") {
      if (msg.plan) activeSessionPlan = msg.plan;
      fillPlan(msg.plan || activeSessionPlan, { allowOverwrite: Boolean(msg.allow_overwrite) }).then(sendResponse);
      return true;
    }
    if (msg?.type === "JANSAHAYAK_SCAN_ACK") {
      sendResponse(scanAcknowledgement());
      return false;
    }
    if (msg?.type === "JANSAHAYAK_PLAN_UPDATED") {
      activeSessionPlan = msg.plan || null;
      if (activeSessionPlan && detectRegistrationStage().is_registration_page) {
        renderFloatingCoPilotWidget(activeSessionPlan);
        highlightHumanGates();
      } else {
        document.getElementById("jansahayak-copilot-widget")?.remove();
      }
      sendResponse({ ok: true });
      return false;
    }
    return false;
  });

  // Auto-load citizen-authorized session plan from ephemeral MV3 background storage when opening PM-KISAN
  const stage = detectRegistrationStage();
  console.info(`[JanSahayak Co-Pilot] Attached to ${window.location.hostname} stage=${stage.stage} regPage=${stage.is_registration_page}`);
  if (stage.is_registration_page) {
    chrome.runtime?.sendMessage?.({ type: "JANSAHAYAK_GET_PLAN" }, (resp) => {
      if (resp?.ok && resp.plan) {
        activeSessionPlan = resp.plan;
        renderFloatingCoPilotWidget(activeSessionPlan);
        highlightHumanGates();
      }
    });
    watchForWebFormsTransitions();
  }
})();
