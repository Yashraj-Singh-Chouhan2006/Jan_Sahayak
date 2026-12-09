/**
 * Universal Multi-Signal Form Understanding Engine (Phase 3)
 * Extracts normalized semantic field descriptors from any HTML / Angular Material / React SPA form
 * by combining DOM document-order traversal, HTML labels, validation attributes, hierarchy, options,
 * and Playwright Accessibility Tree group prompts.
 */

const HUMAN_BARRIER_PATTERNS = [
  { type: "CAPTCHA", re: /\bcaptcha\b|capcha|security\s*code|verification\s*code|enter\s*captcha/i },
  { type: "AADHAAR_EKYC", re: /\benter\s*aadhaar|\baadhaar\s*(no|number|uid|card)\b|\baadhar\s*(no|number)\b|\buidai\b|\bekyc\b|\be-kyc\b|\btxtsrch\b|\btxtuid\b/i },
  { type: "PAN_VERIFICATION", re: /\bpan\s*(card|number|no|verification)\b/i },
  { type: "MOBILE_OTP", re: /\bmobile\s*otp\b|\benter\s*otp\b|\bsend\s*otp\b|\bget\s*otp\b|\botp\b/i },
  { type: "EMAIL_OTP", re: /\bemail\s*otp\b/i },
  { type: "E_SIGNATURE", re: /\be-?sign\b|digital\s*signature|dsc\b/i },
  { type: "CONSENT_DECLARATION", re: /self[\s_-]*declaration|i\s*hereby\s*(declare|consent)|privacy\s*policy.*terms|consent|undertaking/i },
  { type: "FINAL_SUBMIT", re: /^(final\s*)?submit(\s+application|\s+registration|\s+form)?$/i },
];

export function detectHumanBarrier(text = "", elementType = "") {
  const lowType = String(elementType || "").toLowerCase();
  if (lowType === "password") return "PASSWORD_AUTH";
  if (lowType === "submit" || lowType === "image") return "FINAL_SUBMIT";
  // "Aadhaar linked mobile number" asks for mobile phone, NOT raw Aadhaar UID
  const isMobileLinkedPhone = /\bmobile\s*(no|number)\b/i.test(text) && !/\botp\b/i.test(text);
  for (const b of HUMAN_BARRIER_PATTERNS) {
    if (b.type === "AADHAAR_EKYC" && isMobileLinkedPhone) continue;
    if (b.re.test(text)) return b.type;
  }
  return "";
}

export function classifyFieldDomain(descriptor = "", controlType = "") {
  const d = String(descriptor || "").toLowerCase();
  if (detectHumanBarrier(d, controlType)) return "human_gate";
  if (/upload|document|certificate|passbook|photo|khatoni|ror\b|attachment|\bfile\b/.test(d) || controlType === "file") {
    return "document";
  }
  if (/aadhaar|aadhar|pan\b|voter|ration\s*card|passport|samagra|udyam|gst|kin\b|farmer\s*id|cov\b/.test(d)) {
    return "identity";
  }
  if (/khasra|survey|land\s*area|hectare|acre|crop|kcc|fisheries|agri|irrigation|storage|soil|fertilizer/.test(d)) {
    return "agricultural";
  }
  if (/business|enterprise|mudra|tarun|startup|incorporation|edp|class\s*8|constitution|proprietorship|manufacturing|trading|vendor|split|reconstruction|pmegp|purpose\s*for\s*your\s*loan/.test(d)) {
    return "business";
  }
  if (/bank|ifsc|account\s*no|account\s*number|project\s*cost|own\s*source|own\s*contribution|loan\s*amount|income|inr|salary|turnover|fee|credit/.test(d)) {
    return "financial";
  }
  if (/state\b|district|sub[\s_-]*district|tehsil|taluk|block|village|pin\s*code|pincode|address|urban|rural|hilly|north\s*east|tribal|location|locality/.test(d)) {
    return "address";
  }
  if (/gender|social\s*category|caste|dob|date\s*of\s*birth|birth\s*date|age\b|marital|ex-serviceman|handicapped|nationality|father|mother|spouse|guardian/.test(d)) {
    return "personal";
  }
  if (/applicant|name\b|mobile|phone|email|contact/.test(d)) {
    return "applicant";
  }
  return "personal";
}

/**
 * Parses Playwright `locator.ariaSnapshot()` YAML lines to extract Accessibility-Tree prompts
 * in exact document order per ARIA role (`textbox`, `combobox`, `checkbox`, `radiogroup`).
 */
export function parseAriaFormPrompts(ariaYaml = "") {
  const prompts = { textbox: [], spinbutton: [], combobox: [], checkbox: [], radiogroup: [] };
  if (!ariaYaml) return prompts;
  const lines = ariaYaml.split(/\r?\n/);
  let currentGroupTexts = [];
  let inGroupIndent = -1;

  for (const rawLine of lines) {
    const indent = rawLine.search(/\S/);
    if (indent < 0) continue;
    const trimmed = rawLine.trim().replace(/^-\s*/, "");

    if (/^group:?/i.test(trimmed)) {
      currentGroupTexts = [];
      inGroupIndent = indent;
      continue;
    }
    if (inGroupIndent >= 0 && indent <= inGroupIndent && !trimmed.startsWith("group")) {
      currentGroupTexts = [];
      inGroupIndent = -1;
    }

    const textMatch = trimmed.match(/^text:\s*"?(.+?)"?$/i);
    if (textMatch) {
      const txt = textMatch[1].trim();
      if (txt && txt !== "INR" && txt !== "₹ 0" && txt.length > 2) {
        currentGroupTexts.push(txt);
      }
      continue;
    }

    const combinedPrompt = currentGroupTexts.join(" ").trim();
    if (/^textbox\b/i.test(trimmed)) {
      const inlineName = trimmed.match(/^textbox\s+"([^"]+)"/i)?.[1] || "";
      prompts.textbox.push(inlineName || combinedPrompt);
    } else if (/^spinbutton\b/i.test(trimmed)) {
      const inlineName = trimmed.match(/^spinbutton\s+"([^"]+)"/i)?.[1] || "";
      prompts.spinbutton.push(inlineName || combinedPrompt);
    } else if (/^combobox\b/i.test(trimmed)) {
      const inlineName = trimmed.match(/^combobox\s+"([^"]+)"/i)?.[1] || "";
      prompts.combobox.push(inlineName || combinedPrompt);
    } else if (/^checkbox\b/i.test(trimmed)) {
      const inlineName = trimmed.match(/^checkbox\s+"([^"]+)"/i)?.[1] || "";
      prompts.checkbox.push(inlineName || combinedPrompt);
    } else if (/^radiogroup\b/i.test(trimmed)) {
      const inlineName = trimmed.match(/^radiogroup\s+"([^"]+)"/i)?.[1] || "";
      const prompt = combinedPrompt || (inlineName && inlineName !== "Select an option" ? inlineName : "");
      prompts.radiogroup.push(prompt);
    }
  }
  return prompts;
}

/**
 * Inspects visible DOM controls (in exact document order matching Accessibility Tree)
 * plus Accessibility Tree and returns normalized field models.
 */
export async function inspectUniversalForm(page, ctx = null, options = { inspectCustomDropdowns: false }) {
  const ariaYaml = await page.locator("form, main, body").first().ariaSnapshot({ timeout: 5000 }).catch(() => "");
  const ariaPrompts = parseAriaFormPrompts(ariaYaml);

  let axInteractiveCount = 0;
  if (ctx) {
    try {
      const cdp = await ctx.newCDPSession(page);
      const ax = await cdp.send("Accessibility.getFullAXTree");
      axInteractiveCount = (ax?.nodes || []).filter((n) =>
        ["textbox", "combobox", "radio", "checkbox", "listbox"].includes(n?.role?.value)
      ).length;
      await cdp.detach().catch(() => {});
    } catch {}
  }

  const rawDom = await page.evaluate(() => {
    const clean = (s) => String(s || "").replace(/\s+/g, " ").trim();
    const isVis = (el) => {
      if (!el || el.disabled || el.getAttribute("aria-disabled") === "true" || el.type === "hidden") return false;
      const st = window.getComputedStyle(el);
      return st.display !== "none" && st.visibility !== "hidden" && el.getClientRects().length > 0;
    };

    const countDistinctFieldsIn = (root) => {
      if (!root) return 0;
      const seenNames = new Set();
      let count = 0;
      for (const f of root.querySelectorAll("input:not([type='hidden']):not([type='search']):not([type='button']):not([type='submit']), select, textarea, mat-select, [role='combobox']")) {
        if (f.disabled || f.closest("#jansahayak-copilot-widget")) continue;
        const ph = (f.getAttribute("placeholder") || "").trim().toLowerCase();
        const nm = (f.getAttribute("name") || "").trim();
        if (nm === "query" || /^facet-/i.test(f.id || "") || /^(search|search schemes?)$/i.test(ph)) continue;
        if (f.type === "radio") {
          const rk = nm ? `r:${nm}` : `r:${count}`;
          if (!seenNames.has(rk)) {
            seenNames.add(rk);
            count++;
          }
        } else {
          count++;
        }
      }
      return count;
    };

    const extractGroupQuestion = (el) => {
      const isRadio = el.tagName === "INPUT" && (el.type || "").toLowerCase() === "radio";
      const isOptionLabelNode = (node) => {
        if (!node || node.nodeType !== 1) return false;
        if (node.tagName === "LABEL") {
          const fAttr = node.getAttribute("for");
          if (isRadio) return true; // Option label inside radio wrapper is never the question prompt
          if (fAttr && fAttr !== el.id) return true; // Belongs to a different input
        }
        if (isRadio && node.getAttribute("role") === "radio") return true;
        return false;
      };
      const grp = el.closest('[role="group"], [role="region"], fieldset, .form-group, .q-group, .eligibility-question, .question-box, td');
      if (grp && !["FORM", "BODY", "MAIN", "HTML"].includes(grp.tagName) && countDistinctFieldsIn(grp) <= 1) {
        const cloneParts = [];
        for (const node of grp.querySelectorAll("h1,h2,h3,h4,h5,h6,legend,label,mat-label,p,span,.q-title,.question,.mat-card-title")) {
          if (el.contains(node) || node.contains(el)) continue;
          if (isOptionLabelNode(node)) continue;
          if (node.closest("mat-radio-group, [role='radiogroup'], select, mat-select, [role='listbox'], button")) continue;
          if (node.querySelector("input, select, textarea, mat-select, button")) continue;
          const t = clean(node.innerText || node.textContent);
          if (t.length > 2 && t.length < 220 && t !== "INR" && t !== "years" && t !== "Years") cloneParts.push(t);
        }
        if (cloneParts.length > 0) return [...new Set(cloneParts)].join(" ");
      }
      let cur = el;
      for (let depth = 0; depth < 6 && cur; depth++) {
        cur = cur.parentElement;
        if (!cur || ["FORM", "BODY", "MAIN", "HTML"].includes(cur.tagName)) break;
        const fieldCount = countDistinctFieldsIn(cur);
        if (fieldCount > 1) break;
        const texts = [];
        for (const n of cur.childNodes) {
          if (n.nodeType === 3) {
            const txt = clean(n.textContent);
            if (txt.length > 2 && txt.length < 220 && txt !== "INR" && txt !== "years" && txt !== "Years") texts.push(txt);
          } else if (n.nodeType === 1 && !n.contains(el) && !isOptionLabelNode(n) && !["INPUT", "SELECT", "TEXTAREA", "BUTTON", "MAT-RADIO-GROUP", "MAT-SELECT"].includes(n.tagName)) {
            if (n.querySelector("input, select, textarea, mat-select, mat-radio-group, [role='radiogroup'], button")) continue;
            if (Array.from(n.querySelectorAll("label")).some((l) => isOptionLabelNode(l))) continue;
            const txt = clean(n.innerText || n.textContent);
            if (txt.length > 2 && txt.length < 220 && txt !== "INR" && txt !== "years" && txt !== "Years") texts.push(txt);
          }
        }
        if (texts.length > 0) return texts.slice(0, 3).join(" ");
        const prev = cur.previousElementSibling;
        if (prev && !prev.querySelector("input, select, mat-select, mat-radio-group, button")) {
          const pt = clean(prev.innerText || prev.textContent);
          if (pt.length > 2 && pt.length < 220 && pt !== "INR") return pt;
        }
      }
      return "";
    };

    const findExplicitLabel = (el) => {
      if (el.labels && el.labels.length > 0) {
        return Array.from(el.labels).map((l) => clean(l.innerText || l.textContent)).join(" ");
      }
      if (el.id) {
        const lbl = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
        if (lbl) return clean(lbl.innerText || lbl.textContent);
      }
      const labelledBy = el.getAttribute("aria-labelledby");
      if (labelledBy && !/mat-select-value/i.test(labelledBy)) {
        const ref = document.getElementById(labelledBy);
        if (ref && !el.contains(ref)) return clean(ref.innerText || ref.textContent);
      }
      const wrap = el.closest("label");
      if (wrap) return clean(wrap.innerText || wrap.textContent);
      const matLbl = el.closest("mat-form-field, .mat-mdc-form-field")?.querySelector("mat-label, label, .mat-mdc-floating-label");
      if (matLbl) return clean(matLbl.innerText || matLbl.textContent);
      const td = el.closest("td");
      if (td && td.previousElementSibling) {
        return clean(td.previousElementSibling.innerText || td.previousElementSibling.textContent);
      }
      return "";
    };

    const discoverErrors = [];
    document.querySelectorAll("mat-error, .error, .invalid-feedback, .text-danger, [role='alert'], .alert-danger").forEach((er) => {
      if (isVis(er)) {
        const t = clean(er.innerText || er.textContent);
        if (t.length > 2) discoverErrors.push(t);
      }
    });

    const fields = [];
    const seenEl = new Set();
    let formControlSeq = 0;

    // Clear stale indices from previous steps/routes before indexing currently visible controls!
    document.querySelectorAll("[data-js-uifield]").forEach((e) => e.removeAttribute("data-js-uifield"));
    document.querySelectorAll("[data-js-uradio-group]").forEach((e) => e.removeAttribute("data-js-uradio-group"));
    document.querySelectorAll("[data-js-uopt-group]").forEach((e) => e.removeAttribute("data-js-uopt-group"));
    document.querySelectorAll("[data-js-uopt-val]").forEach((e) => e.removeAttribute("data-js-uopt-val"));
    document.querySelectorAll("[data-js-usearch]").forEach((e) => e.removeAttribute("data-js-usearch"));
    document.querySelectorAll("[data-js-navidx]").forEach((e) => e.removeAttribute("data-js-navidx"));

    // Traverse ALL interactive controls in exact DOM document order!
    const orderedSelector = "mat-radio-group, [role='radiogroup'], mat-select, ng-select, [role='combobox'], select, input, textarea, mat-checkbox";
    const candidates = Array.from(document.querySelectorAll(orderedSelector));

    for (const el of candidates) {
      if (seenEl.has(el)) continue;
      if (el.closest("#jansahayak-copilot-widget")) continue;

      const tagLow = el.tagName.toLowerCase();
      const roleLow = (el.getAttribute("role") || "").toLowerCase();
      const typeLow = (el.type || "").toLowerCase();

      const isRadioWithVisLabel =
        tagLow === "input" &&
        typeLow === "radio" &&
        el.id &&
        (() => {
          const lbl = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
          return Boolean(lbl && isVis(lbl));
        })();
      if (!isVis(el) && !isRadioWithVisLabel) continue;

      // Skip inner elements already governed by an outer custom widget
      if (tagLow !== "mat-radio-group" && roleLow !== "radiogroup" && typeLow === "radio" && el.closest("mat-radio-group, [role='radiogroup']")) {
        continue;
      }
      if (tagLow === "input" && typeLow === "checkbox" && el.closest("mat-checkbox")) continue;
      if (typeLow === "button" || typeLow === "search") continue;
      // Ignore header/site global search bars & facet filter inputs (MyScheme name="query", #facet-*, NFSA #txtMainSearch, eShram #site-search-input, Maandhan #kval)
      const phTrim = (el.getAttribute("placeholder") || "").trim();
      const nameTrim = (el.getAttribute("name") || "").trim();
      const searchHint = `${el.id || ""} ${nameTrim} ${phTrim}`.toLowerCase();
      if (
        tagLow === "input" &&
        (nameTrim.toLowerCase() === "query" ||
          /^facet-/i.test(el.id || "") ||
          /^(search|search\s+schemes?|enter\s+scheme\s+name.*)$/i.test(phTrim) ||
          /\bmainsearch\b|site-search|search\s*-\s*keyword|^search here$|^type here/i.test(searchHint) ||
          el.id === "kval" ||
          (el.closest("header, nav") && /search/i.test(searchHint)))
      ) {
        continue;
      }

      // 1. Radio Group (mat-radio-group / [role="radiogroup"] / standalone native radio group)
      if (tagLow === "mat-radio-group" || roleLow === "radiogroup") {
        seenEl.add(el);
        const customRadios = Array.from(el.querySelectorAll("mat-radio-button, [role='radio']"));
        const nativeRadios = customRadios.length === 0 ? Array.from(el.querySelectorAll("input[type='radio']")) : [];
        el.querySelectorAll("mat-radio-button, [role='radio'], input[type='radio']").forEach((r) => seenEl.add(r));
        const radios = customRadios.length > 0 ? customRadios : nativeRadios;
        const hasNativeInput = customRadios.length === 0 && nativeRadios.length > 0;
        const opts = radios.map((r) => {
          const text = r.tagName === "INPUT"
            ? clean(findExplicitLabel(r) || r.parentElement?.innerText || r.value)
            : clean(r.innerText || r.getAttribute("aria-label") || "");
          const checked = r.tagName === "INPUT"
            ? r.checked
            : (r.getAttribute("aria-checked") === "true" || r.classList.contains("mat-mdc-radio-checked") || Boolean(r.querySelector("input:checked")));
          return { text, checked };
        }).filter((o) => o.text);
        if (opts.length === 0) continue;

        const idx = formControlSeq++;
        if (hasNativeInput) {
          nativeRadios.forEach((r) => r.setAttribute("data-js-uradio-group", String(idx)));
        } else {
          el.setAttribute("data-js-uifield", String(idx));
        }

        const qAria = clean(el.getAttribute("aria-label"));
        const qHierarchy = extractGroupQuestion(el);
        fields.push({
          field_index: idx,
          control_kind: hasNativeInput ? "native_radio_group" : "radio_group",
          field_type: "radio",
          tag: tagLow,
          id: el.id || "",
          name: el.getAttribute("name") || "",
          html_label: qAria && qAria !== "Select an option" ? qAria : "",
          nearby_question: qHierarchy,
          aria_label: qAria,
          placeholder: "",
          description: "",
          required: el.getAttribute("aria-required") === "true" || opts.length > 0,
          options: opts.map((o) => o.text),
          current_value: opts.find((o) => o.checked)?.text || "",
          user_edited: el.dataset.jsUserEdited === "true",
        });
        continue;
      }

      // Standalone native radio group (also handles Tailwind sr-only input paired with visible <label>)
      if (typeLow === "radio") {
        const grpName = el.name;
        const isRadioVisible = (r) => {
          if (r.disabled || r.getAttribute("aria-disabled") === "true") return false;
          if (isVis(r)) return true;
          if (r.id) {
            const lbl = document.querySelector(`label[for="${CSS.escape(r.id)}"]`);
            if (lbl && isVis(lbl)) return true;
          }
          return false;
        };
        const sibs = grpName
          ? Array.from(document.querySelectorAll(`input[type="radio"][name="${CSS.escape(grpName)}"]`)).filter(isRadioVisible)
          : [el];
        sibs.forEach((s) => seenEl.add(s));
        const idx = formControlSeq++;
        const opts = sibs.map((r) => {
          r.setAttribute("data-js-uradio-group", String(idx));
          return { text: clean(findExplicitLabel(r) || r.parentElement?.innerText || r.value), checked: r.checked };
        });
        fields.push({
          field_index: idx,
          control_kind: "native_radio_group",
          field_type: "radio",
          tag: "input",
          id: el.id || "",
          name: grpName || "",
          html_label: extractGroupQuestion(el),
          nearby_question: extractGroupQuestion(el),
          aria_label: "",
          placeholder: "",
          description: "",
          required: sibs.some((r) => r.required),
          options: opts.map((o) => o.text),
          current_value: opts.find((o) => o.checked)?.text || "",
          user_edited: sibs.some((r) => r.dataset.jsUserEdited === "true"),
        });
        continue;
      }

      // 2. Custom Dropdown (mat-select, ng-select, [role='combobox'] non-input)
      if ((tagLow === "mat-select" || tagLow === "ng-select" || roleLow === "combobox") && tagLow !== "input" && tagLow !== "select") {
        seenEl.add(el);
        const idx = formControlSeq++;
        el.setAttribute("data-js-uifield", String(idx));
        const explicitLbl = findExplicitLabel(el);
        const hierarchyQ = extractGroupQuestion(el);
        const valText = clean(el.innerText || el.textContent).replace(/▾$/, "").trim();
        fields.push({
          field_index: idx,
          control_kind: "custom_dropdown",
          field_type: "custom_dropdown",
          tag: tagLow,
          id: el.id || "",
          name: el.getAttribute("name") || el.getAttribute("formcontrolname") || "",
          html_label: explicitLbl,
          nearby_question: hierarchyQ,
          aria_label: clean(el.getAttribute("aria-label")),
          placeholder: clean(el.getAttribute("placeholder")),
          description: clean(el.closest("mat-form-field")?.querySelector("mat-hint")?.innerText),
          required: el.getAttribute("aria-required") === "true" || el.hasAttribute("required") || /\*/.test(hierarchyQ + " " + explicitLbl),
          options: [],
          current_value: /^(select|--|choose|lang)/i.test(valText) ? "" : valText,
          user_edited: el.dataset.jsUserEdited === "true",
        });
        continue;
      }

      // 3. Native inputs, native <select>, <textarea>, mat-checkbox
      seenEl.add(el);
      const idx = formControlSeq++;
      el.setAttribute("data-js-uifield", String(idx));

      const explicitLbl = findExplicitLabel(el);
      const hierarchyQ = extractGroupQuestion(el);
      let fieldType = tagLow === "select" ? "select" : tagLow === "textarea" ? "textarea" : (typeLow || "text");
      if (tagLow === "mat-checkbox" || typeLow === "checkbox") fieldType = "checkbox";
      if (el.hasAttribute("appcurrencyinputdirective") || el.classList.contains("numberInput")) {
        fieldType = "currency";
      }

      const opts =
        tagLow === "select"
          ? Array.from(el.options).map((o) => clean(o.text)).filter((t) => t && !/^(-+|--\s*select.*|select\s*(option|state|district|one)?|choose.*)$/i.test(t))
          : undefined;
      let curVal = clean(el.value);
      if (fieldType === "checkbox") {
        curVal = el.checked || el.classList.contains("mat-mdc-checkbox-checked") || Boolean(el.querySelector("input:checked")) ? "true" : "";
      }
      const container = el.closest("mat-form-field, .form-group, .q-group, .mb-3, .col-md-6, .col-12") || el.parentElement;
      const desc = clean(container?.querySelector("mat-hint, small, .form-text, mat-error, .invalid-feedback")?.innerText);

      fields.push({
        field_index: idx,
        control_kind: tagLow === "mat-checkbox" ? "custom_checkbox" : tagLow,
        field_type: fieldType,
        tag: tagLow,
        id: el.id || "",
        name: el.getAttribute("name") || el.getAttribute("formcontrolname") || "",
        html_label: explicitLbl,
        nearby_question: hierarchyQ,
        aria_label: clean(el.getAttribute("aria-label")),
        placeholder: clean(el.getAttribute("placeholder")),
        description: desc,
        required: el.required || el.getAttribute("aria-required") === "true" || /\*/.test(explicitLbl + " " + hierarchyQ),
        validation: {
          min: el.getAttribute("min") || "",
          max: el.getAttribute("max") || "",
          minlength: el.getAttribute("minlength") || "",
          maxlength: el.getAttribute("maxlength") || "",
          pattern: el.getAttribute("pattern") || "",
          invalid: el.getAttribute("aria-invalid") === "true" || (el.classList.contains("ng-invalid") && el.classList.contains("ng-touched")),
        },
        options: opts,
        current_value: curVal,
        user_edited: el.dataset.jsUserEdited === "true",
      });
    }

    // 4. Clickable Button-Card Option Groups (e.g. modern React/Next/Judge forms with Yes/No, Urban/Rural, Male/Female button pairs)
    for (const container of document.querySelectorAll("div, fieldset, section")) {
      if (!isVis(container) || container.closest("header, nav, footer, #jansahayak-copilot-widget")) continue;
      if (container.querySelector("mat-radio-group, [role='radiogroup'], input[type='radio'], select, table")) continue;
      const btns = Array.from(container.children).filter(
        (ch) => isVis(ch) && (ch.tagName === "BUTTON" || ch.getAttribute("role") === "button") && !ch.closest("form button[type='submit']") && ch.type !== "submit"
      );
      if (btns.length < 2 || btns.length > 6 || btns.some((b) => seenEl.has(b))) continue;
      const btnTexts = btns.map((b) => clean(b.innerText || b.getAttribute("aria-label")));
      if (btnTexts.some((t) => !t || t.length > 42)) continue;
      if (btnTexts.some((t) => /^(next|back|previous|submit|reset|cancel|login|sign in|search|apply)$/i.test(t))) continue;

      const qText = extractGroupQuestion(container) || clean(container.previousElementSibling?.innerText);
      const joinedOpts = btnTexts.map((t) => t.toLowerCase()).join("|");
      const looksLikeOptionSet =
        /\byes\b.*\bno\b|\bno\b.*\byes\b|\bmale\b.*\bfemale\b|\burban\b.*\brural\b|\bobc\b.*\bsc\b/i.test(joinedOpts) ||
        (/\?|\*|are you|whether|select your|you belong|your gender/i.test(qText) && qText.length > 4);
      if (!looksLikeOptionSet) continue;

      const idx = formControlSeq++;
      btns.forEach((b, i) => {
        seenEl.add(b);
        b.setAttribute("data-js-uopt-group", String(idx));
        b.setAttribute("data-js-uopt-val", btnTexts[i]);
      });
      const selectedBtn = btns.find(
        (b) => b.getAttribute("aria-pressed") === "true" || b.getAttribute("aria-checked") === "true" || /\b(active|selected|checked|bg-green|bg-primary|border-green)\b/i.test(b.className || "")
      );
      const curBtnVal = selectedBtn ? clean(selectedBtn.innerText) : "";
      fields.push({
        field_index: idx,
        control_kind: "button_option_group",
        field_type: "radio",
        tag: "button",
        id: container.id || "",
        name: "",
        html_label: qText,
        nearby_question: qText,
        aria_label: "",
        placeholder: "",
        description: "",
        required: /\*/.test(qText) || btnTexts.length >= 2,
        options: btnTexts,
        current_value: curBtnVal,
        user_edited: btns.some((b) => b.dataset.jsUserEdited === "true"),
      });
    }

    // 5. Discover Search Boxes & Trigger Buttons (for homepage search on portals like myscheme.gov.in)
    const search_boxes = [];
    let sSeq = 0;
    const seenSearch = new Set();
    for (const el of document.querySelectorAll('input[name="query"], input[type="search"], input[placeholder*="Search" i], button, [role="button"]')) {
      if (!isVis(el) || el.closest("#jansahayak-copilot-widget") || seenSearch.has(el)) continue;
      if (el.id && /facet-/i.test(el.id)) continue; // Ignore MyScheme sidebar filter facet inputs
      const tagLow = el.tagName.toLowerCase();
      const ph = clean(el.getAttribute("placeholder"));
      const txt = clean(el.innerText || el.getAttribute("aria-label"));
      const nameAttr = clean(el.getAttribute("name"));
      const idAttr = clean(el.id);
      const isTrigger = tagLow !== "input" && /enter scheme name to search|search scheme|search\.\.\./i.test(txt + " " + ph);
      const isInput = tagLow === "input" && (el.type === "search" || nameAttr === "query" || /search scheme|search\b/i.test(ph + " " + txt + " " + idAttr));
      if (!isTrigger && !isInput) continue;
      seenSearch.add(el);
      const sIdx = sSeq++;
      el.setAttribute("data-js-usearch", String(sIdx));
      search_boxes.push({
        index: sIdx,
        tag: tagLow,
        placeholder: ph,
        label: txt || ph || nameAttr || "Search",
        name: nameAttr,
        id: idAttr,
        is_trigger: isTrigger,
      });
    }

    // 6. Discover Clickables (Navigation CTAs, Scheme Result Links, Next/Continue buttons)
    const visibleText = clean(document.body?.innerText || "").slice(0, 3000);
    const clickables = [];
    const buttons = [];
    let navSeq = 0;
    for (const b of document.querySelectorAll("button, a[href], [role='button'], input[type='submit'], input[type='button']")) {
      if (!isVis(b) || b.closest("#jansahayak-copilot-widget")) continue;
      const text = clean(b.innerText || b.value || b.getAttribute("aria-label"));
      const href = b.getAttribute("href") || "";
      const disabled = b.disabled || b.getAttribute("aria-disabled") === "true" || b.classList.contains("disabled");
      if (!text && !href) continue;
      buttons.push({ text, href, disabled });
      if (!disabled && text.length >= 2 && text.length <= 120 && navSeq < 55) {
        const cIdx = navSeq++;
        b.setAttribute("data-js-navidx", String(cIdx));
        clickables.push({
          index: cIdx,
          tag: b.tagName.toLowerCase(),
          role: b.getAttribute("role") || "",
          text,
          href,
          id: b.id || "",
        });
      }
    }

    return {
      url: location.href,
      title: document.title,
      fields,
      validation_errors: discoverErrors,
      buttons: buttons.slice(0, 60),
      clickables,
      search_boxes: search_boxes.slice(0, 10),
      text_sample: visibleText,
    };
  });

  // Correlate Playwright Accessibility Tree group prompts sequentially onto DOM controls in document order!
  let tbIdx = 0;
  let sbIdx = 0;
  let cbIdx = 0;
  let chkIdx = 0;
  let rgIdx = 0;

  const enrichedFields = rawDom.fields.map((f) => {
    let ariaTreeLabel = "";
    if (f.field_type === "radio") {
      ariaTreeLabel = ariaPrompts.radiogroup[rgIdx++] || "";
    } else if (f.field_type === "custom_dropdown" || f.field_type === "select") {
      ariaTreeLabel = ariaPrompts.combobox[cbIdx++] || "";
    } else if (f.field_type === "checkbox") {
      ariaTreeLabel = ariaPrompts.checkbox[chkIdx++] || "";
    } else if (f.field_type === "number") {
      ariaTreeLabel = ariaPrompts.spinbutton[sbIdx++] || "";
    } else if (["text", "currency", "email", "tel", "textarea"].includes(f.field_type)) {
      ariaTreeLabel = ariaPrompts.textbox[tbIdx++] || "";
    }

    const isSameAsCurrentDropdownVal = (s) =>
      (f.field_type === "custom_dropdown" || f.field_type === "select") &&
      f.current_value &&
      String(s || "").trim().toLowerCase() === String(f.current_value).trim().toLowerCase();
    const effectiveHtmlLabel = isSameAsCurrentDropdownVal(f.html_label) ? "" : f.html_label;
    const effectiveAriaLabel = isSameAsCurrentDropdownVal(ariaTreeLabel) ? "" : ariaTreeLabel;
    const effectiveDomAriaLabel = isSameAsCurrentDropdownVal(f.aria_label) ? "" : f.aria_label;
    const candidates = [
      effectiveHtmlLabel,
      effectiveAriaLabel,
      effectiveDomAriaLabel,
      f.nearby_question,
      f.placeholder,
      f.name,
      f.id,
      f.html_label,
      ariaTreeLabel,
    ]
      .map((s) => String(s || "").trim())
      .filter((s) => s && s !== "INR" && s !== "Select an option");
    const bestLabel = candidates[0] || f.id || f.name || `field_${f.field_index}`;

    const combinedSignal = [bestLabel, f.html_label, ariaTreeLabel, f.nearby_question, f.placeholder, f.name, f.id, (f.options || []).join(" ")].join(" ");
    const directSignal = [f.html_label, ariaTreeLabel, f.aria_label, f.placeholder, f.name, f.id].filter(Boolean).join(" ").trim();
    // Only use container/sibling nearby_question for barrier detection if the control lacks an explicit/ARIA direct label!
    const barrierSource = directSignal || combinedSignal;
    const barrierType = detectHumanBarrier(barrierSource, f.field_type);
    const domain = classifyFieldDomain(directSignal || combinedSignal, f.field_type);

    return {
      ...f,
      aria_tree_label: ariaTreeLabel,
      field_label: bestLabel,
      domain,
      is_human_gate: Boolean(barrierType),
      barrier_type: barrierType,
      combined_signal: combinedSignal.toLowerCase(),
    };
  });

  // Safely inspect custom dropdown options live without leaving any overlay open
  if (options.inspectCustomDropdowns) {
    for (const f of enrichedFields) {
      if (f.control_kind !== "custom_dropdown") continue;
      if (/lang|english|हिंदी/i.test(f.field_label + " " + f.current_value)) continue;
      const dd = page.locator(`[data-js-uifield="${f.field_index}"]`).first();
      if (await dd.isVisible().catch(() => false)) {
        const wasOpen = (await dd.getAttribute("aria-expanded").catch(() => "")) === "true";
        if (!wasOpen) {
          await dd.click().catch(() => {});
          await page.waitForTimeout(300);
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
        f.options = opts.slice(0, 40);
        // Close cleanly via Escape or re-clicking if still aria-expanded="true"
        await page.keyboard.press("Escape").catch(() => {});
        await page.waitForTimeout(120);
        if ((await dd.getAttribute("aria-expanded").catch(() => "")) === "true") {
          await dd.click().catch(() => {});
          await page.waitForTimeout(120);
        }
      }
    }
  }

  const barriers = [];
  if (/\/login\b|\/register\b/i.test(rawDom.url)) barriers.push("AUTHENTICATION_REQUIRED");
  for (const f of enrichedFields) {
    if (f.barrier_type && !barriers.includes(f.barrier_type)) barriers.push(f.barrier_type);
  }
  if (/enter\s*captcha|otp|aadhaar|e-kyc|login\s*to\s*apply/i.test(rawDom.text_sample)) {
    if (/captcha/i.test(rawDom.text_sample) && !barriers.includes("CAPTCHA")) barriers.push("CAPTCHA");
    if (/\botp\b/i.test(rawDom.text_sample) && !barriers.includes("MOBILE_OTP")) barriers.push("MOBILE_OTP");
  }

  let pageKind = "application_form";
  const lowUrl = (rawDom.url || "").toLowerCase();
  const nonLangFields = enrichedFields.filter(
    (f) => !((f.control_kind === "custom_dropdown" || f.field_type === "select") && /lang|english|हिंदी/i.test(`${f.aria_label} ${f.placeholder} ${f.nearby_question} ${(f.options || []).slice(0, 6).join(" ")}`))
  );
  if (/\/login\b|\/register\b|otrapplication/i.test(lowUrl)) {
    pageKind = "login_or_otp_gate";
  } else if (/myscheme\.gov\.in\/find-scheme/i.test(lowUrl) || /checkeligibility/i.test(lowUrl)) {
    pageKind = "eligibility_wizard";
  } else if (/myscheme\.gov\.in\/search/i.test(lowUrl)) {
    pageKind = "search_results";
  } else if (/myscheme\.gov\.in\/schemes\//i.test(lowUrl)) {
    pageKind = "scheme_detail";
  } else if (nonLangFields.length === 0) {
    pageKind = "homepage";
  }

  return {
    url: rawDom.url,
    title: rawDom.title,
    page_kind: pageKind,
    ax_interactive_nodes: axInteractiveCount,
    total_fields_detected: enrichedFields.length,
    fields: enrichedFields,
    validation_errors: rawDom.validation_errors,
    barriers_detected: barriers,
    buttons: rawDom.buttons,
    clickables: rawDom.clickables || [],
    search_boxes: rawDom.search_boxes || [],
    text_sample: rawDom.text_sample,
  };
}
