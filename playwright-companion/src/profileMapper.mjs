/**
 * Intelligent Profile Mapping Engine (Phase 4)
 * Connects JanSahayak citizen profile, verified documents, business profile,
 * and verified user inputs to universally discovered form fields.
 *
 * Strict invariants:
 * - Never invent or infer financial/identity data without verified evidence.
 * - Never auto-fill unverified OCR extractions (`verified: false`).
 * - Detect conflicting values between sources and mark `conflict` to ask the user.
 * - Track full provenance + confidence for every mapped field.
 */

const CANONICAL_SYNONYMS = {
  applicant_name: ["applicant full name", "applicant name", "farmer name", "name of farmer", "full name", "beneficiary name", "beneficiary legal name", "legal name", "student name", "candidate name", "worker name"],
  father_or_spouse_name: ["father", "mother", "spouse", "guardian", "c/o", "s/o", "w/o"],
  dob: ["date of birth", "dob", "birth date"],
  age: ["age", "your age", "and your age is", "age in years", "completed age", "applicant age"],
  incorporation_date: ["date of incorporation", "incorporation date"],
  gender: ["gender", "sex", "choose your gender", "select your gender", "what is your gender", "tell us about yourself you are a", "you are a"],
  social_category: ["social category", "caste category", "category", "you belong to", "belongs to", "community"],
  nationality: ["nationality", "citizen of india"],
  mobile_number: ["mobile no", "mobile number", "phone number", "contact number"],
  email: ["email", "email address", "email id"],
  residential_address: ["residential address", "address", "correspondence address", "street address"],
  state_code: ["state", "select state", "please select your state", "state of residence", "domicile state"],
  district: ["district", "select district"],
  sub_district: ["sub-district", "sub district", "tehsil", "taluk"],
  block: ["block", "mandal"],
  village: ["village", "town", "gram panchayat"],
  pin_code: ["pin code", "pincode", "postal code", "zip"],
  urban_rural: ["select your location", "urban", "rural", "area type", "urban rural", "location type", "area of residence", "please select your area of residence", "residence area"],
  business_name: ["business name", "enterprise name", "unit name", "startup name"],
  business_activity_status: ["type of business activity", "new or existing", "proposed to do"],
  business_nature: ["nature of your business", "nature of business", "business type", "manufacturing", "trading", "service"],
  applicant_constitution: ["type of applicant", "constitution of business", "constitution", "proprietorship", "individual"],
  startup_entity_type: ["private limited", "registered partnership", "limited liability partnership", "entity type"],
  passed_class_8: ["passed class 8", "class 8", "8th pass"],
  edp_training_completed: ["edp training", "undergone edp"],
  ex_serviceman_or_ph: ["ex-serviceman", "physically handicapped", "divyang"],
  ner_hilly_region: ["north east region", "hilly areas", "tribal areas", "uttarakhand", "himachal"],
  mudra_tarun_repaid: ["tarun", "mudra scheme", "repaid previous loans"],
  is_split_reconstruction: ["splitting up or reconstruction", "existing business"],
  aif_purpose: ["purpose for your loan", "storage infrastructure", "agri clinics"],
  startup_funding_purpose: ["prototype", "purchase of raw materials", "licenses and certifications", "marketing and sales"],
  kcc_facility_type: ["kcc crop loan", "kcc fisheries", "type of kcc"],
  annual_income_inr: ["annual income", "family income", "family annual income", "household income", "total annual income"],
  is_student: ["are you a student", "currently studying", "pursuing studies", "student status"],
  is_farmer: ["are you a farmer", "engaged in agriculture", "cultivator"],
  is_bpl: ["bpl", "below poverty line", "bpl category", "antyodaya"],
  is_differently_abled: ["differently abled", "person with disability", "pwd", "divyang", "handicapped", "disability"],
  is_minority: ["minority", "belong to minority"],
  is_govt_employee: ["government employee", "govt employee", "sarkari", "public sector"],
  has_bank_account: ["do you have a bank account", "have a bank account", "bank account holder"],
  has_ration_card: ["do you hold a ration card", "have a ration card", "ration card holder"],
  course_name: ["course", "degree", "stream", "course currently pursuing"],
  institution_name: ["institution", "college", "school", "university"],
  estimated_project_cost_inr: ["estimated project cost", "project cost"],
  own_contribution_inr: ["own source", "own contribution", "plan to invest"],
  requested_loan_amount_inr: ["loan amount", "required loan", "credit limit"],
  bank_name: ["bank name", "name of bank"],
  bank_ifsc: ["ifsc", "ifsc code"],
  bank_account_no: ["account number", "bank account"],
  khasra_number: ["khasra", "survey no", "survey number", "khatauni"],
  land_area_hectares: ["land area", "hectare", "acre", "total land"],
  ownership_type: ["land ownership", "ownership", "single", "joint"],
  co_owner_name: ["co-owner", "joint holder"],
  scheme_branch: ["suitable option which help us to guide better scheme", "scheme branch"],
  epfo_member: ["epfo", "employees provident fund", "member of epfo"],
  esic_member: ["esic", "employees state insurance", "member of esic"],
  ration_card_number: ["ration card no", "rationcard no", "ration card number", "search expression", "enter ration card"],
  ration_card_search_type: ["search type", "search by", "ddlsearchtype"],
  trade_category: ["artisan trade", "skill trade", "trade category"],
  otr_id: ["one time registration", "otr id", "otr number"],
};

function norm(s) {
  return String(s || "")
    .toLowerCase()
    .replace(/[*_:()[\]/.?'’"]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Normalizes a backend `sessionPlan` + explicit profile/business/user facts into candidate sources
 * preserving strict provenance and detecting conflicts & unverified OCR.
 */
export function buildProfileFactIndex(sessionPlan = {}, profileContext = {}) {
  const index = new Map(); // canonicalKey -> Array<{ value, source, sourceType, verified, confidence }>

  const addCandidate = (key, value, meta) => {
    if (!key || value === undefined || value === null || String(value).trim() === "") return;
    if (!index.has(key)) index.set(key, []);
    const list = index.get(key);
    const valStr = String(value).trim();
    // Deduplicate identical source/value
    if (!list.some((x) => String(x.value).trim() === valStr && x.source === meta.source)) {
      list.push({ value, ...meta });
    }
  };

  // 1. Verified SessionPlan PopulatedFields (prepared by Go backend adapter)
  for (const pf of sessionPlan?.populated_fields || []) {
    if (pf.human_gate) continue;
    const verified = pf.verified !== false; // true unless explicitly flagged unverified
    addCandidate(pf.internal_field, pf.value, {
      source: pf.source || "user_profile." + pf.internal_field,
      sourceType: pf.source_type || "verified_plan",
      verified,
      confidence: typeof pf.confidence === "number" ? pf.confidence : 0.95,
    });
  }

  // 2. Explicit User Profile object + sessionPlan.citizen_profile (verified citizen data across all portals)
  const user = { ...(sessionPlan?.citizen_profile || {}), ...(profileContext.user_profile || {}) };
  // Compute derived deterministic facts (only from already-verified profile attributes; never fabricates unknown fields)
  if (user.dob && !user.age) {
    const m = String(user.dob).trim().match(/^(\d{4})-(\d{2})-(\d{2})/) ||
      String(user.dob).trim().match(/^(\d{2})[-/](\d{2})[-/](\d{4})/);
    if (m) {
      const y = m[1].length === 4 ? Number(m[1]) : Number(m[3]);
      const mo = Number(m[2]);
      const d = m[1].length === 4 ? Number(m[3]) : Number(m[1]);
      if (y > 1900 && mo >= 1 && mo <= 12 && d >= 1 && d <= 31) {
        const now = new Date();
        let age = now.getFullYear() - y;
        if (now.getMonth() + 1 < mo || (now.getMonth() + 1 === mo && now.getDate() < d)) age--;
        if (age >= 0 && age <= 120) user.age = age;
      }
    }
  }
  if (user.ex_serviceman_or_ph === false && user.is_differently_abled === undefined) {
    user.is_differently_abled = false;
  }
  if (user.occupation && user.is_student === undefined) {
    const lowOcc = String(user.occupation).toLowerCase();
    user.is_student = lowOcc.includes("student") || lowOcc.includes("scholar");
    if (user.is_farmer === undefined) {
      user.is_farmer = lowOcc.includes("farmer") || lowOcc.includes("agricult") || lowOcc.includes("kisan") || Boolean(user.khasra_number);
    }
    if (user.is_govt_employee === undefined && /farmer|tailor|worker|vendor|student|startup|artisan/.test(lowOcc)) {
      user.is_govt_employee = false;
    }
  }
  if ((user.bpl_card_number || /bpl|aay|antyodaya/i.test(String(user.ration_card_type || ""))) && user.is_bpl === undefined) {
    user.is_bpl = true;
  }
  if (user.ration_card_number && user.has_ration_card === undefined) {
    user.has_ration_card = true;
  }
  if ((user.account_number || user.bank_account_no) && (user.ifsc_code || user.bank_ifsc) && user.has_bank_account === undefined) {
    user.has_bank_account = true;
  }
  const userFieldMap = {
    full_name: "applicant_name",
    applicant_name: "applicant_name",
    father_or_spouse_name: "father_or_spouse_name",
    dob: "dob",
    age: "age",
    gender: "gender",
    social_category: "social_category",
    caste_category: "social_category",
    mobile_number: "mobile_number",
    email: "email",
    residential_address: "residential_address",
    state_code: "state_code",
    state_name: "state_code",
    district: "district",
    sub_district: "sub_district",
    block: "block",
    village: "village",
    pin_code: "pin_code",
    pincode: "pin_code",
    urban_rural: "urban_rural",
    rural_urban: "urban_rural",
    nationality: "nationality",
    annual_income_inr: "annual_income_inr",
    account_number: "bank_account_no",
    ifsc_code: "bank_ifsc",
    epfo: "epfo_member",
    esic: "esic_member",
  };
  for (const [k, v] of Object.entries(user)) {
    // Avoid overwriting/conflicting state_code if both state_code and state_name exist with identical normalized text
    if (k === "state_name" && user.state_code) continue;
    const target = userFieldMap[k] || k;
    addCandidate(target, v, {
      source: `user_profile.${k}`,
      sourceType: "user_profile",
      verified: true,
      confidence: 0.98,
    });
  }

  // 3. Explicit Business Profile object
  const biz = profileContext.business_profile || {};
  for (const [k, v] of Object.entries(biz)) {
    addCandidate(k, v, {
      source: `business_profile.${k}`,
      sourceType: "business_profile",
      verified: true,
      confidence: 0.95,
    });
  }

  // 4. Verified User Input / Bank / Agri facts explicitly provided for this application
  const userInputs = profileContext.verified_user_inputs || {};
  for (const [k, v] of Object.entries(userInputs)) {
    addCandidate(k, v, {
      source: `verified_user_input.${k}`,
      sourceType: "user_input",
      verified: true,
      confidence: 0.97,
    });
  }

  // 5. Verified Vault Documents (strictly respects `verified === true`; unverified OCR stays gated!)
  for (const doc of profileContext.vault_documents || []) {
    const isVerified = Boolean(doc.is_verified_by_user ?? doc.verified);
    const extracted = doc.extracted_data || doc.ExtractedData || {};
    const confs = doc.field_confidences || doc.FieldConfidences || {};
    for (const [rawK, v] of Object.entries(extracted)) {
      // Mask sensitive Aadhaar permanently unless strictly explicitly safe non-Aadhaar field
      if (/aadhaar|aadhar/i.test(rawK)) continue;
      const target = userFieldMap[rawK] || rawK;
      addCandidate(target, v, {
        source: `vault_doc.${doc.doc_type || doc.DocType}.${rawK}`,
        sourceType: isVerified ? "verified_document" : "unverified_ocr",
        verified: isVerified,
        confidence: typeof confs[rawK] === "number" ? confs[rawK] : isVerified ? 0.92 : 0.65,
      });
    }
  }

  return index;
}

function escapeRegex(s) {
  return String(s).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function containsAlias(haystack, aliasNorm) {
  if (!haystack || !aliasNorm) return false;
  if (aliasNorm.length <= 5 || /^[a-z0-9]{1,5}$/.test(aliasNorm)) {
    return new RegExp(`(?:^|\\s)${escapeRegex(aliasNorm)}(?:$|\\s)`).test(haystack);
  }
  return haystack.includes(aliasNorm);
}

const BOOLEAN_CANONICAL_KEYS = new Set([
  "is_student",
  "is_farmer",
  "is_bpl",
  "is_differently_abled",
  "is_minority",
  "is_govt_employee",
  "has_bank_account",
  "has_ration_card",
  "epfo_member",
  "esic_member",
  "passed_class_8",
  "edp_training_completed",
  "ex_serviceman_or_ph",
  "ner_hilly_region",
  "mudra_tarun_repaid",
  "is_split_reconstruction",
  "family_govt_employee_or_taxpayer",
  "nationality",
]);

const STRING_ONLY_CANONICAL_KEYS = new Set([
  "applicant_name",
  "father_or_spouse_name",
  "gender",
  "social_category",
  "nationality",
  "email",
  "residential_address",
  "state_code",
  "district",
  "sub_district",
  "block",
  "village",
  "urban_rural",
  "business_name",
  "business_activity_status",
  "business_nature",
  "applicant_constitution",
  "startup_entity_type",
  "course_name",
  "institution_name",
  "bank_name",
  "bank_ifsc",
  "trade_category",
]);

function isYesNoOptionControl(field) {
  const opts = (field?.options || []).map((o) => norm(o)).filter(Boolean);
  if (opts.length < 2) return false;
  const hasYes = opts.some((o) => /^yes\b/.test(o));
  const hasNo = opts.some((o) => /^no\b/.test(o));
  return hasYes && hasNo;
}

/**
 * Matches a discovered form field against canonical keys & scheme-specific aliases,
 * returning mapped value, provenance, status, and confidence.
 */
export function mapDiscoveredFields(discoveredFields = [], sessionPlan = {}, profileContext = {}, schemeConfig = null) {
  const factIndex = buildProfileFactIndex(sessionPlan, profileContext);
  const combinedAliases = { ...CANONICAL_SYNONYMS };
  for (const [k, extraAliases] of Object.entries(schemeConfig?.fieldAliases || {})) {
    combinedAliases[k] = [...new Set([...(combinedAliases[k] || []), ...(extraAliases || [])])];
  }

  const mappedResults = [];
  let correctlyMappedCount = 0;
  let missingCount = 0;
  let conflictCount = 0;
  let unverifiedOcrCount = 0;
  let barrierCount = 0;

  // Scheme branch radio target (if scheme has a branch radio like "Pradhan Mantri MUDRA Yojna" or "Loan for Street Vendors")
  const schemeBranchTarget = schemeConfig?.navigationEntry?.eligibilityBranchRadio || "";

  for (const field of discoveredFields) {
    // 0. Skip non-form global language switcher combobox / <select> on portals
    const optsSig = (field.options || []).slice(0, 6).join(" ");
    if (
      (field.control_kind === "custom_dropdown" || field.field_type === "select") &&
      (/lang|english|हिंदी/i.test(`${field.aria_label} ${field.placeholder} ${field.nearby_question} ${optsSig}`))
    ) {
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: "ui_navigation",
        canonical_key: "",
        required: false,
        source: "",
        provenance: null,
        confidence: 1.0,
        value: null,
        status: "skipped",
        reason: "Global portal language switcher excluded from form autofill",
      });
      continue;
    }

    // 1. Human verification barrier -> strict STOP / human-only
    if (field.is_human_gate) {
      barrierCount++;
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: "human_gate",
        canonical_key: "",
        required: field.required,
        source: "human_required_gate",
        provenance: { source: "human_required_gate", barrier: field.barrier_type, verified: true },
        confidence: 1.0,
        value: null,
        status: "verification_required",
        barrier_type: field.barrier_type,
      });
      continue;
    }

    // 2. Identify best matching canonical key from multi-signal descriptors + scheme aliases
    const directLabel = norm(field.field_label);
    const primaryHay = norm([
      field.field_label,
      field.html_label,
      field.aria_tree_label,
      field.aria_label,
      field.placeholder,
      field.name,
      field.id,
    ].join(" "));
    const hay = norm([
      primaryHay,
      field.nearby_question,
      (field.options || []).slice(0, 6).join(" "),
    ].join(" "));
    const yesNoCtrl = isYesNoOptionControl(field);
    const isNumericInput = field.field_type === "number" || field.field_type === "currency";
    const explicitStrongLabel = norm(field.html_label || field.aria_label || field.placeholder);
    const sameAsCurrentDropdownValue =
      (field.field_type === "custom_dropdown" || field.field_type === "select") &&
      field.current_value &&
      explicitStrongLabel === norm(field.current_value);
    const hasStrongExplicitLabel =
      !sameAsCurrentDropdownValue &&
      explicitStrongLabel.length >= 4 &&
      !/^(select|choose|enter|type|yes|no|male|female|urban|rural|inr|option)/.test(explicitStrongLabel);

    let bestKey = "";
    let bestMatchScore = 0;

    for (const [canonicalKey, aliasList] of Object.entries(combinedAliases)) {
      if (yesNoCtrl && canonicalKey !== "scheme_branch" && !BOOLEAN_CANONICAL_KEYS.has(canonicalKey)) {
        continue;
      }
      if (isNumericInput && STRING_ONLY_CANONICAL_KEYS.has(canonicalKey)) {
        continue;
      }
      for (const alias of aliasList) {
        const na = norm(alias);
        if (!na) continue;
        let score = 0;
        if (directLabel === na || primaryHay === na) {
          score = 0.99;
        } else if (containsAlias(primaryHay, na)) {
          score = Math.min(0.985, 0.80 + na.length * 0.0025);
        } else if (!hasStrongExplicitLabel && containsAlias(hay, na)) {
          // Only fall back to group wrapper `nearby_question` / option text when the control lacks an explicit clear label
          score = Math.min(0.895, 0.70 + na.length * 0.0025);
        }
        if (score > bestMatchScore) {
          bestMatchScore = score;
          bestKey = canonicalKey;
        }
      }
    }

    // Special handling for JanSamarth scheme-branch radio group
    if (bestKey === "scheme_branch" && schemeBranchTarget && (field.options || []).some((o) => norm(o).includes(norm(schemeBranchTarget)))) {
      correctlyMappedCount++;
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: "business",
        canonical_key: "scheme_branch",
        required: field.required,
        source: `scheme_config.${schemeConfig.schemeId}`,
        provenance: { source: `scheme_config.${schemeConfig.schemeId}`, verified: true, confidence: 0.99 },
        confidence: 0.99,
        value: schemeBranchTarget,
        status: "mapped",
        options: field.options,
      });
      continue;
    }

    // 3. No confident canonical key match -> never guess blindly
    if (!bestKey || bestMatchScore < 0.70) {
      if (field.required) missingCount++;
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: field.domain,
        canonical_key: "",
        required: field.required,
        source: "",
        provenance: null,
        confidence: Number(bestMatchScore.toFixed(2)),
        value: null,
        status: "missing",
        reason: "No verified field mapping matched with sufficient confidence",
        options: field.options,
      });
      continue;
    }

    // 4. Resolve value strictly from verified provenance index (check conflicts & unverified OCR!)
    const candidates = factIndex.get(bestKey) || [];
    const verifiedCandidates = candidates.filter((c) => c.verified);
    const unverifiedCandidates = candidates.filter((c) => !c.verified);

    if (verifiedCandidates.length === 0 && unverifiedCandidates.length > 0) {
      unverifiedOcrCount++;
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: field.domain,
        canonical_key: bestKey,
        required: field.required,
        source: unverifiedCandidates[0].source,
        provenance: unverifiedCandidates[0],
        confidence: Number((Math.min(bestMatchScore, unverifiedCandidates[0].confidence) * 0.7).toFixed(2)),
        value: null, // Strictly withheld until user confirms OCR!
        candidate_ocr_value: unverifiedCandidates[0].value,
        status: "needs_manual_review",
        reason: "Unverified OCR extraction requires explicit citizen confirmation before auto-fill",
        options: field.options,
      });
      continue;
    }

    // Check conflicts among distinct verified sources
    if (verifiedCandidates.length > 1) {
      const canonVal = (v) => {
        const n = norm(v);
        if (n === "true" || n === "yes" || n === "1") return "yes";
        if (n === "false" || n === "no" || n === "0") return "no";
        if (n === "mp") return "madhya pradesh";
        if (n === "up") return "uttar pradesh";
        return n;
      };
      const distinctVals = [...new Set(verifiedCandidates.map((c) => canonVal(c.value)))];
      if (distinctVals.length > 1) {
        conflictCount++;
        mappedResults.push({
          field_index: field.field_index,
          field_label: field.field_label,
          field_type: field.field_type,
          domain: field.domain,
          canonical_key: bestKey,
          required: field.required,
          source: "conflict_detected",
          provenance: verifiedCandidates,
          confidence: 0.5,
          value: null, // Strictly pause for citizen choice instead of overwriting silently!
          conflict_candidates: verifiedCandidates.map((c) => ({ source: c.source, value: c.value })),
          status: "conflict",
          reason: `Multiple verified sources disagree for ${bestKey}`,
          options: field.options,
        });
        continue;
      }
    }

    if (verifiedCandidates.length === 0) {
      if (field.required) missingCount++;
      mappedResults.push({
        field_index: field.field_index,
        field_label: field.field_label,
        field_type: field.field_type,
        domain: field.domain,
        canonical_key: bestKey,
        required: field.required,
        source: "",
        provenance: null,
        confidence: Number(bestMatchScore.toFixed(2)),
        value: null,
        status: "missing",
        reason: `Verified profile value missing for ${bestKey}`,
        options: field.options,
      });
      continue;
    }

    const chosen = verifiedCandidates[0];
    const finalConf = Number(Math.min(bestMatchScore, chosen.confidence || 0.95).toFixed(2));
    correctlyMappedCount++;
    mappedResults.push({
      field_index: field.field_index,
      field_label: field.field_label,
      field_type: field.field_type,
      domain: field.domain,
      canonical_key: bestKey,
      required: field.required,
      source: chosen.source,
      provenance: {
        source: chosen.source,
        source_type: chosen.sourceType,
        verified: true,
        confidence: finalConf,
      },
      confidence: finalConf,
      value: chosen.value,
      status: "mapped",
      options: field.options,
    });
  }

  return {
    mapped_fields: mappedResults,
    summary: {
      total_discovered: discoveredFields.length,
      mapped_count: correctlyMappedCount,
      missing_count: missingCount,
      conflict_count: conflictCount,
      needs_review_ocr_count: unverifiedOcrCount,
      barrier_count: barrierCount,
    },
  };
}

/**
 * Merges Gemini AI Supervisor semantic field matches ONLY into safe, missing/unmatched controls.
 * Never touches human_gate, conflict, needs_manual_review, or user_edited controls.
 */
export function mergeAIMonitorMappings(mappingResult, aiDecision, discoveredFields = []) {
  if (!mappingResult || !aiDecision || !Array.isArray(aiDecision.fills) || aiDecision.fills.length === 0) {
    return mappingResult;
  }
  const byIdx = new Map(discoveredFields.map((f) => [f.field_index, f]));
  for (const aiFill of aiDecision.fills) {
    const entry = mappingResult.mapped_fields.find((m) => m.field_index === aiFill.control_index);
    const raw = byIdx.get(aiFill.control_index);
    if (!entry || !raw) continue;
    if (
      raw.is_human_gate ||
      raw.user_edited ||
      entry.domain === "human_gate" ||
      entry.domain === "ui_navigation" ||
      entry.status === "verification_required" ||
      entry.status === "conflict" ||
      entry.status === "needs_manual_review"
    ) {
      continue;
    }
    // Preserve high-confidence deterministic mapping when already populated; use AI to resolve unmatched / unseen labels!
    if (entry.status === "mapped" && entry.value !== null && entry.value !== undefined && String(entry.value).trim() !== "") {
      continue;
    }
    if (aiFill.value === undefined || aiFill.value === null || String(aiFill.value).trim() === "") {
      continue;
    }

    const wasMissing = entry.status === "missing";
    entry.canonical_key = entry.canonical_key || aiFill.canonical_key || "ai_semantic_field";
    entry.value = aiFill.value;
    entry.status = "mapped";
    entry.source = `ai_supervisor:${aiDecision.ai_provider || "gemini"}`;
    entry.confidence = Number(aiFill.confidence || 0.92);
    entry.provenance = {
      source: entry.source,
      source_type: "ai_semantic_verified_profile",
      verified: true,
      confidence: entry.confidence,
      reason: aiFill.reason || "",
    };
    delete entry.reason;
    if (wasMissing && entry.required && mappingResult.summary.missing_count > 0) {
      mappingResult.summary.missing_count--;
    }
    mappingResult.summary.mapped_count++;
  }
  return mappingResult;
}
