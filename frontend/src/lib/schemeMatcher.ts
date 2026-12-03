import type { CitizenDocument, CitizenSummary } from "@/types/api";

export interface MySchemeRecord {
  name: string;
  slug: string;
  level: string;
  authority: string;
  mode: string;
  tags: string;
  desc: string;
  benefits: string;
  eligibility: string;
  docs: string;
  url: string;
  myschemeUrl: string;
}

export interface VaultDocSpec {
  id: string;
  hi: string;
  en: string;
  requiredFor: string;
  optional?: boolean;
}

export interface UploadedDoc {
  id: string;
  docId?: string;
  fileName: string;
  fileType: string;
  source: "camera" | "gallery" | "pdf" | "backend" | "demo";
  uploadedAt: string;
  verified?: boolean;
  ocrStatus?: string;
  imageQuality?: string;
  extractedData?: Record<string, unknown>;
}

export interface CitizenProfile {
  phone: string;
  name: string;
  age: string;
  dob: string;
  gender: "male" | "female" | "other";
  state: string;
  income: string;
  category: "General" | "OBC" | "SC" | "ST";
  marks10: string;
  marks12: string;
  village: string;
  bankAccount: string;
  khasraNumber?: string;
  landArea?: string;
  samagraId?: string;
  rationCardNo?: string;
  maskedAadhaar?: string;
}

export const VAULT_DOCS: VaultDocSpec[] = [
  { id: "aadhaar", hi: "आधार कार्ड", en: "Aadhaar Card", requiredFor: "Identity & e-KYC", optional: false },
  { id: "bank_passbook", hi: "बैंक पासबुक", en: "Bank Passbook", requiredFor: "Direct Benefit Transfer (DBT)", optional: false },
  { id: "income_certificate", hi: "आय प्रमाण पत्र", en: "Income Certificate", requiredFor: "Subsidy & Scholarship", optional: true },
  { id: "caste_certificate", hi: "जाति प्रमाण पत्र", en: "Caste Certificate (if applicable)", requiredFor: "SC/ST/OBC Schemes", optional: true },
  { id: "ration_card", hi: "राशन कार्ड", en: "Ration Card", requiredFor: "Ayushman & Food Schemes", optional: true },
  { id: "samagra_id", hi: "समग्र आईडी", en: "Samagra ID / Family ID", requiredFor: "State Welfare Portals", optional: true },
  { id: "land_record", hi: "खतौनी / भूमि रिकॉर्ड", en: "Land Record (Khatauni 7-12)", requiredFor: "PM-KISAN & Farmer Schemes", optional: true },
  { id: "pan", hi: "पैन कार्ड", en: "PAN Card", requiredFor: "PM Mudra / MSME Loan / Tax", optional: true },
  { id: "domicile_certificate", hi: "मूल निवास प्रमाण पत्र", en: "Domicile Certificate", requiredFor: "State Domicile Schemes", optional: true },
  { id: "marksheet_10", hi: "10वीं मार्कशीट", en: "10th Marksheet", requiredFor: "DOB & Scholarship", optional: true },
  { id: "marksheet_12", hi: "12वीं मार्कशीट", en: "12th Marksheet", requiredFor: "Higher Education", optional: true },
  { id: "birth_certificate", hi: "जन्म प्रमाण पत्र", en: "Birth Certificate", requiredFor: "Age Verification", optional: true },
  { id: "photo", hi: "पासपोर्ट साइज फोटो", en: "Passport Size Photo", requiredFor: "All Applications", optional: true },
];

const DOC_ALIAS_MAP: Record<string, string> = {
  caste: "caste_certificate",
  income: "income_certificate",
  ration: "ration_card",
  samagra: "samagra_id",
  passbook: "bank_passbook",
  land: "land_record",
  domicile: "domicile_certificate",
  marksheet10: "marksheet_10",
  marksheet12: "marksheet_12",
  birth: "birth_certificate",
};

export function toCanonicalDocType(raw: string): string {
  const key = raw.trim().toLowerCase();
  return DOC_ALIAS_MAP[key] || key;
}

export function docLabelForType(docType: string, isHi: boolean): string {
  const canon = toCanonicalDocType(docType);
  const found = VAULT_DOCS.find((d) => d.id === canon);
  if (!found) return canon;
  return isHi ? found.hi : found.en;
}

const STATE_NAME_TO_CODE: Record<string, string> = {
  "madhya pradesh": "MP",
  "uttar pradesh": "UP",
  "maharashtra": "MH",
  "rajasthan": "RJ",
  "bihar": "BR",
  "gujarat": "GJ",
  "karnataka": "KA",
  "tamil nadu": "TN",
  "telangana": "TS",
  "andhra pradesh": "AP",
  "west bengal": "WB",
  "kerala": "KL",
  "odisha": "OD",
  "punjab": "PB",
  "haryana": "HR",
  "chhattisgarh": "CG",
  "jharkhand": "JH",
  "assam": "AS",
  "delhi": "DL",
  "all": "ALL",
};

const STATE_CODE_TO_NAME: Record<string, string> = Object.fromEntries(
  Object.entries(STATE_NAME_TO_CODE).map(([name, code]) => [
    code,
    name.replace(/\b\w/g, (c) => c.toUpperCase()),
  ])
);

export function normalizeStateCode(input: string): string {
  const cleaned = input.trim();
  if (!cleaned) return "MP";
  if (/^[A-Za-z]{2,3}$/.test(cleaned)) return cleaned.toUpperCase();
  return STATE_NAME_TO_CODE[cleaned.toLowerCase()] || cleaned.slice(0, 2).toUpperCase();
}

export function formatStateDisplay(codeOrName: string): string {
  const upper = codeOrName.trim().toUpperCase();
  return STATE_CODE_TO_NAME[upper] || codeOrName;
}

function calcAgeFromDOB(dob: string): string {
  if (!dob) return "";
  const yr = Number(dob.slice(0, 4));
  if (!yr || yr < 1900 || yr > 2026) return "";
  return String(2026 - yr);
}

export function citizenSummaryToProfile(
  citizen: CitizenSummary,
  docs: CitizenDocument[] = []
): CitizenProfile {
  const pd = (citizen.profile_data || {}) as Record<string, unknown>;
  const str = (key: string): string => {
    const val = pd[key];
    if (val === undefined || val === null) return "";
    return String(val).trim();
  };

  const dob = str("dob") || "1995-05-14";
  const ageVal = str("age") || calcAgeFromDOB(dob) || "30";
  const rawGender = (str("gender") || "male").toLowerCase();
  const gender: CitizenProfile["gender"] =
    rawGender.includes("female") || rawGender.includes("mahila")
      ? "female"
      : rawGender.includes("other")
        ? "other"
        : "male";

  const rawCat = (str("caste_category") || str("category") || "OBC").toUpperCase();
  const category: CitizenProfile["category"] =
    rawCat === "SC" || rawCat === "ST" || rawCat === "OBC" ? rawCat : "General";

  const acct = str("account_number");
  const ifsc = str("ifsc_code");
  const bankName = str("bank_name");
  let bankDisplay = str("bank_account");
  if (!bankDisplay && (acct || bankName || ifsc)) {
    bankDisplay = [acct, bankName, ifsc].filter(Boolean).join(" • ");
  }

  let marks10 = str("marks_10_pct");
  let marks12 = str("marks_12_pct");
  for (const d of docs) {
    const ed = d.extracted_data || {};
    if (!marks10 && ed.marks_10_pct) marks10 = String(ed.marks_10_pct);
    if (!marks12 && ed.marks_12_pct) marks12 = String(ed.marks_12_pct);
  }

  return {
    phone: citizen.phone || str("phone") || "",
    name: citizen.full_name || str("full_name") || "",
    age: ageVal,
    dob,
    gender,
    state: str("state_name") || formatStateDisplay(citizen.state_code || "MP"),
    income: str("annual_income_inr") || "120000",
    category,
    marks10: marks10 || "78",
    marks12: marks12 || "82",
    village: citizen.district || str("district") || "",
    bankAccount: bankDisplay || "",
    khasraNumber: str("khasra_number"),
    landArea: str("land_area_hectares"),
    samagraId: str("samagra_id"),
    rationCardNo: str("ration_card_number"),
    maskedAadhaar: str("masked_id_number"),
  };
}

export function profileToBackendPatch(profile: CitizenProfile, lang: string) {
  const stateCode = normalizeStateCode(profile.state);
  const incomeNum = Number(String(profile.income || "").replace(/[^\d.]/g, ""));
  const profileData: Record<string, unknown> = {
    full_name: profile.name.trim(),
    dob: profile.dob.trim(),
    age: profile.age.trim(),
    gender: profile.gender === "female" ? "Female" : profile.gender === "other" ? "Other" : "Male",
    state_code: stateCode,
    state_name: profile.state.trim(),
    district: profile.village.trim(),
    caste_category: profile.category,
    marks_10_pct: profile.marks10.trim(),
    marks_12_pct: profile.marks12.trim(),
    bank_account: profile.bankAccount.trim(),
  };

  if (Number.isFinite(incomeNum) && incomeNum > 0) {
    profileData.annual_income_inr = incomeNum;
  }
  if (profile.bankAccount.trim()) {
    const acctMatch = profile.bankAccount.match(/(\d{6,18})/);
    const ifscMatch = profile.bankAccount.toUpperCase().match(/\b([A-Z]{4}0[A-Z0-9]{6})\b/);
    if (acctMatch) profileData.account_number = acctMatch[1];
    if (ifscMatch) profileData.ifsc_code = ifscMatch[1];
    if (!profileData.bank_name) {
      profileData.bank_name = profile.bankAccount.trim();
    }
  }
  if (profile.khasraNumber) profileData.khasra_number = profile.khasraNumber;
  if (profile.landArea) profileData.land_area_hectares = Number(profile.landArea) || profile.landArea;
  if (profile.samagraId) profileData.samagra_id = profile.samagraId;
  if (profile.rationCardNo) profileData.ration_card_number = profile.rationCardNo;
  if (profile.maskedAadhaar) profileData.masked_id_number = profile.maskedAadhaar;

  return {
    full_name: profile.name.trim(),
    phone: profile.phone.trim() || undefined,
    state_code: stateCode,
    district: profile.village.trim(),
    preferred_lang: lang === "en" ? "en-IN" : lang.includes("-") ? lang : "hi-IN",
    profile_data: profileData,
  };
}

export function docsArrayToUploadedMap(docs: CitizenDocument[]): Record<string, UploadedDoc> {
  const out: Record<string, UploadedDoc> = {};
  for (const d of docs) {
    const canon = toCanonicalDocType(d.doc_type);
    const existing = out[canon];
    if (!existing || (d.is_verified_by_user && !existing.verified)) {
      out[canon] = {
        id: canon,
        docId: d.id,
        fileName: d.original_filename,
        fileType: d.mime_type,
        source: "backend",
        uploadedAt: d.created_at ? new Date(d.created_at).toLocaleTimeString() : "Saved",
        verified: d.is_verified_by_user,
        ocrStatus: d.ocr_status,
        imageQuality: d.image_quality,
        extractedData: d.extracted_data,
      };
    }
  }
  return out;
}

const HINDI_KEYWORD_MAP: Record<string, string[]> = {
  "किसान": ["farmer", "agriculture", "kisan", "crop", "farming", "land"],
  "खेती": ["farmer", "agriculture", "crop", "irrigation", "soil"],
  "महिला": ["women", "woman", "female", "girl", "widow", "maternity", "ladli"],
  "बेटी": ["girl", "daughter", "women", "scholarship", "marriage"],
  "छात्र": ["student", "scholarship", "education", "merit", "college", "school"],
  "पढ़ाई": ["student", "scholarship", "education", "tuition", "fellowship"],
  "छात्रवृत्ति": ["scholarship", "student", "education", "merit"],
  "स्वास्थ्य": ["health", "medical", "hospital", "insurance", "treatment"],
  "इलाज": ["health", "medical", "hospital", "ayushman", "treatment"],
  "बीमा": ["insurance", "health", "life", "accident", "crop"],
  "घर": ["housing", "awas", "home", "house", "shelter"],
  "आवास": ["housing", "awas", "home", "house"],
  "लोन": ["loan", "credit", "mudra", "business", "entrepreneur", "subsidy"],
  "व्यापार": ["business", "entrepreneur", "msme", "startup", "loan"],
  "रोजगार": ["employment", "skill", "training", "job", "unemployed", "youth"],
  "नौकरी": ["employment", "job", "skill", "training", "youth"],
  "पेंशन": ["pension", "senior", "old age", "widow", "disability"],
  "बुजुर्ग": ["senior", "old age", "pension", "elderly"],
  "मजदूर": ["worker", "labour", "labor", "construction", "unorganised"],
  "राशन": ["ration", "food", "grain", "bpl"],
};

export function expandSituationKeywords(situation: string, extraAnswers: string[]): string[] {
  const raw = `${situation} ${extraAnswers.join(" ")}`.toLowerCase();
  const tokens = raw
    .replace(/[^\p{L}\p{N}\s]/gu, " ")
    .split(/\s+/)
    .filter((t) => t.length > 1);

  const expanded = new Set<string>(tokens);
  for (const [hiWord, enWords] of Object.entries(HINDI_KEYWORD_MAP)) {
    if (raw.includes(hiWord)) {
      enWords.forEach((w) => expanded.add(w));
    }
  }
  return Array.from(expanded);
}

export function rankSchemes(
  schemes: MySchemeRecord[],
  situation: string,
  extraAnswers: string[],
  profile: CitizenProfile,
  limit = 12
): MySchemeRecord[] {
  const keywords = expandSituationKeywords(situation, extraAnswers);
  const stateLower = profile.state.toLowerCase();
  const catLower = profile.category.toLowerCase();

  const scored = schemes.map((s) => {
    const haystack = `${s.name} ${s.tags} ${s.desc} ${s.benefits} ${s.eligibility} ${s.authority}`.toLowerCase();
    let score = 0;

    for (const kw of keywords) {
      if (s.name.toLowerCase().includes(kw)) score += 6;
      if (s.tags.toLowerCase().includes(kw)) score += 5;
      if (haystack.includes(kw)) score += 2;
    }

    if (s.level.toLowerCase().includes("central")) score += 2;
    if (stateLower && s.authority.toLowerCase().includes(stateLower)) score += 5;
    if (catLower !== "general" && haystack.includes(catLower)) score += 2;
    if (profile.gender === "female" && (haystack.includes("women") || haystack.includes("female") || haystack.includes("girl"))) {
      score += 3;
    }

    return { scheme: s, score };
  });

  scored.sort((a, b) => b.score - a.score);
  return scored.slice(0, limit).map((x) => x.scheme);
}

const FIELD_LABELS: Record<string, { hi: string; en: string }> = {
  applicant_name: { hi: "आवेदक का पूरा नाम", en: "Applicant Full Name" },
  full_name: { hi: "पूरा नाम", en: "Full Name" },
  dob: { hi: "जन्म तिथि", en: "Date of Birth" },
  age: { hi: "आयु (वर्ष)", en: "Age (Years)" },
  gender: { hi: "लिंग", en: "Gender" },
  aadhaar_masked: { hi: "आधार नंबर (मास्क्ड)", en: "Aadhaar Number (Masked)" },
  masked_id_number: { hi: "आधार नंबर", en: "Aadhaar Number" },
  state_code: { hi: "राज्य", en: "State" },
  district: { hi: "जिला", en: "District" },
  bank_name: { hi: "बैंक का नाम", en: "Bank Name" },
  bank_account_no: { hi: "बैंक खाता संख्या", en: "Bank Account Number" },
  account_number: { hi: "खाता संख्या", en: "Account Number" },
  bank_ifsc: { hi: "IFSC कोड", en: "IFSC Code" },
  ifsc_code: { hi: "IFSC कोड", en: "IFSC Code" },
  annual_income_inr: { hi: "वार्षिक पारिवारिक आय (₹)", en: "Annual Family Income (₹)" },
  caste_category: { hi: "वर्ग / जाति", en: "Caste Category" },
  ration_card_number: { hi: "राशन कार्ड नंबर", en: "Ration Card Number" },
  samagra_id: { hi: "समग्र आईडी", en: "Samagra ID" },
  khasra_number: { hi: "खसरा / भूमि नंबर", en: "Khasra / Survey Number" },
  land_area_hectares: { hi: "कृषि भूमि (हेक्टेयर)", en: "Cultivable Land (Hectares)" },
  pan_number: { hi: "पैन कार्ड नंबर", en: "PAN Number" },
  marks_10_pct: { hi: "10वीं के अंक (%)", en: "10th Marks (%)" },
  marks_12_pct: { hi: "12वीं के अंक (%)", en: "12th Marks (%)" },
  family_govt_employee_or_taxpayer: {
    hi: "क्या परिवार में कोई सरकारी नौकरी (ग्रुप D छोड़कर) या इनकम टैक्स दाता है?",
    en: "Any permanent Govt Employee (excl. Group D) or Income Tax Payer in family?",
  },
  owns_four_wheeler_or_excess_land: {
    hi: "क्या परिवार के पास चार पहिया वाहन (ट्रैक्टर छोड़कर) या 5 एकड़ से अधिक भूमि है?",
    en: "Does family own a 4-wheeler (excl. tractor) or >5 acres of land?",
  },
  marital_status: { hi: "वैवाहिक स्थिति", en: "Marital Status" },
  family_member_count: { hi: "परिवार के कुल सदस्य", en: "Total Family Members" },
  business_activity: { hi: "व्यवसाय / गतिविधि", en: "Business Activity" },
  requested_loan_amount_inr: { hi: "अपेक्षित लोन राशि (₹)", en: "Requested Loan Amount (₹)" },
  has_existing_loan_default: { hi: "क्या कोई पुराना बैंक लोन डिफ़ॉल्ट है?", en: "Any existing defaulted bank loan?" },
  current_housing_kutcha_or_houseless: { hi: "क्या वर्तमान घर कच्चा है या आप बेघर हैं?", en: "Currently living in kutcha house or houseless?" },
};

export function humanizeFieldKey(key: string, isHi: boolean): string {
  const mapped = FIELD_LABELS[key];
  if (mapped) return isHi ? mapped.hi : mapped.en;
  return key
    .replace(/_/g, " ")
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

export function isBooleanFieldKey(key: string): boolean {
  return (
    key === "family_govt_employee_or_taxpayer" ||
    key === "owns_four_wheeler_or_excess_land" ||
    key === "has_existing_loan_default" ||
    key === "current_housing_kutcha_or_houseless" ||
    key.startsWith("is_") ||
    key.startsWith("has_")
  );
}

export function humanizeProvenance(source: string, isHi: boolean): string {
  if (source.startsWith("vault:")) {
    const dt = source.slice(6);
    const label = docLabelForType(dt, isHi);
    return isHi ? `${label} से` : `From ${label}`;
  }
  if (source === "citizen_profile" || source === "manual_profile_edit") {
    return isHi ? "प्रोफ़ाइल से" : "From Profile";
  }
  if (source === "conversation_answer") {
    return isHi ? "आपकी बातचीत से" : "From Voice Reply";
  }
  if (source === "manual_preview_edit") {
    return isHi ? "संपादित" : "Edited";
  }
  return source;
}
