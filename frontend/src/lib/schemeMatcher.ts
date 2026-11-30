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
}

export interface UploadedDoc {
  id: string;
  fileName: string;
  fileType: string;
  source: "camera" | "gallery" | "pdf" | "demo";
  uploadedAt: string;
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
}

export const VAULT_DOCS: VaultDocSpec[] = [
  { id: "aadhaar", hi: "आधार कार्ड", en: "Aadhaar Card", requiredFor: "Identity & e-KYC" },
  { id: "pan", hi: "पैन कार्ड", en: "PAN Card", requiredFor: "Bank / Loan / Tax" },
  { id: "caste", hi: "जाति प्रमाण पत्र", en: "Caste Certificate", requiredFor: "SC/ST/OBC Schemes" },
  { id: "income", hi: "आय प्रमाण पत्र", en: "Income Certificate", requiredFor: "Subsidy & Scholarship" },
  { id: "ration", hi: "राशन कार्ड", en: "Ration Card", requiredFor: "Family & Food Schemes" },
  { id: "samagra", hi: "समग्र आईडी", en: "Samagra ID", requiredFor: "State Welfare Portal" },
  { id: "passbook", hi: "बैंक पासबुक", en: "Bank Passbook", requiredFor: "Direct Benefit Transfer" },
  { id: "photo", hi: "पासपोर्ट साइज फोटो", en: "Passport Size Photo", requiredFor: "All Applications" },
  { id: "marksheet10", hi: "10वीं मार्कशीट", en: "10th Marksheet", requiredFor: "DOB & Scholarship" },
  { id: "marksheet12", hi: "12वीं मार्कशीट", en: "12th Marksheet", requiredFor: "Higher Education" },
  { id: "birth", hi: "जन्म प्रमाण पत्र", en: "Birth Certificate", requiredFor: "Age Verification" },
];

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
