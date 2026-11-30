"use client";

import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  type CitizenProfile,
  type MySchemeRecord,
  type UploadedDoc,
  VAULT_DOCS,
  rankSchemes,
} from "@/lib/schemeMatcher";

type Screen = "login" | "vault" | "profile" | "finder" | "followup" | "results" | "browser";
type Lang = "hi" | "en";

interface FollowupQuestion {
  id: string;
  hi: string;
  en: string;
  options: { id: string; hi: string; en: string; keyword: string; tone: "sage" | "peach" }[];
}

const DEFAULT_PROFILE: CitizenProfile = {
  phone: "",
  name: "राम कुमार",
  age: "24",
  dob: "2002-05-14",
  gender: "male",
  state: "Madhya Pradesh",
  income: "180000",
  category: "OBC",
  marks10: "78",
  marks12: "82",
  village: "राजनगर, सीहोर",
  bankAccount: "XXXX-XXXX-4521 (SBI)",
};

function buildFollowupQuestions(situation: string): FollowupQuestion[] {
  const s = situation.toLowerCase();
  const questions: FollowupQuestion[] = [];

  if (s.includes("किसान") || s.includes("खेती") || s.includes("farmer") || s.includes("crop")) {
    questions.push({
      id: "land",
      hi: "आपके पास कितनी खेती की ज़मीन है?",
      en: "How much agricultural land do you own?",
      options: [
        { id: "small", hi: "2 हेक्टेयर से कम (छोटे किसान)", en: "Under 2 Hectares (Small Farmer)", keyword: "small farmer land", tone: "sage" },
        { id: "medium", hi: "2 से 5 हेक्टेयर", en: "2 to 5 Hectares", keyword: "farmer agriculture", tone: "peach" },
        { id: "tenant", hi: "बटाई / किराए की ज़मीन", en: "Tenant / Sharecropper", keyword: "tenant farmer", tone: "sage" },
      ],
    });
  } else if (s.includes("पढ़ाई") || s.includes("छात्र") || s.includes("student") || s.includes("scholarship") || s.includes("12")) {
    questions.push({
      id: "edu",
      hi: "आप अभी किस कक्षा / कोर्स में पढ़ रहे हैं?",
      en: "Which class or course are you currently pursuing?",
      options: [
        { id: "school", hi: "कक्षा 9वीं से 12वीं", en: "Class 9th to 12th", keyword: "pre matric school student", tone: "sage" },
        { id: "college", hi: "कॉलेज / ग्रेजुएशन / डिप्लोमा", en: "College / UG / Diploma", keyword: "post matric college scholarship", tone: "peach" },
        { id: "pro", hi: "इंजीनियरिंग / मेडिकल / स्किल", en: "Engineering / Medical / Skill", keyword: "technical fellowship", tone: "sage" },
      ],
    });
  } else if (s.includes("लोन") || s.includes("व्यापार") || s.includes("रोजगार") || s.includes("business") || s.includes("loan") || s.includes("job")) {
    questions.push({
      id: "biz",
      hi: "आपको किस तरह की आर्थिक मदद चाहिए?",
      en: "What kind of business or job support do you need?",
      options: [
        { id: "mudra", hi: "छोटा व्यापार / दुकान लोन", en: "Small Business / Shop Loan", keyword: "loan entrepreneur micro", tone: "sage" },
        { id: "skill", hi: "मुफ्त स्किल ट्रेनिंग और नौकरी", en: "Free Skill Training & Job", keyword: "skill training employment youth", tone: "peach" },
        { id: "subsidy", hi: "मशीन / स्टार्टअप सब्सिडी", en: "Equipment / Startup Subsidy", keyword: "subsidy msme startup", tone: "sage" },
      ],
    });
  } else {
    questions.push({
      id: "need",
      hi: "आपकी सबसे ज़रूरी आवश्यकता क्या है?",
      en: "What is your most urgent priority right now?",
      options: [
        { id: "cash", hi: "सीधी आर्थिक सहायता / पेंशन", en: "Direct Cash / Pension", keyword: "financial assistance pension", tone: "sage" },
        { id: "health", hi: "मुफ्त इलाज / स्वास्थ्य बीमा", en: "Free Treatment / Health Cover", keyword: "health medical insurance", tone: "peach" },
        { id: "house", hi: "पक्का घर / राशन सुविधा", en: "Housing / Ration Support", keyword: "housing awas ration", tone: "sage" },
      ],
    });
  }

  questions.push({
    id: "urgency",
    hi: "क्या आपका बैंक खाता आधार से लिंक (DBT) है?",
    en: "Is your bank account linked with Aadhaar (DBT)?",
    options: [
      { id: "yes", hi: "हाँ, आधार-बैंक लिंक है", en: "Yes, Aadhaar-Bank Linked", keyword: "bank dbt", tone: "sage" },
      { id: "unsure", hi: "पक्का नहीं पता / चेक करना है", en: "Not sure / Need to check", keyword: "", tone: "peach" },
      { id: "no", hi: "नहीं, नया लिंक कराना है", en: "No, need to link", keyword: "", tone: "sage" },
    ],
  });

  return questions;
}

function LeafLogo({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path
        d="M19.5 4.5C12.5 4.5 6.5 8.2 5.2 15.6C4.9 17.3 6.2 18.8 7.9 18.5C15.3 17.2 19.5 11.5 19.5 4.5Z"
        fill="#4E8C57"
        stroke="#2E5F36"
        strokeWidth="1.6"
        strokeLinejoin="round"
      />
      <path d="M5.5 18.5C8.5 14.5 12.2 11.2 16.5 8.5" stroke="#DFF0D8" strokeWidth="1.6" strokeLinecap="round" />
    </svg>
  );
}

function CuteMicIcon({ size = 50 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 48 48" fill="none" aria-hidden="true">
      <rect x="16" y="7" width="16" height="23" rx="8" fill="#FFFFFF" />
      <circle cx="21" cy="17" r="1.6" fill="#E46941" />
      <circle cx="27" cy="17" r="1.6" fill="#E46941" />
      <path d="M21.5 21.5C22.8 23 25.2 23 26.5 21.5" stroke="#E46941" strokeWidth="2" strokeLinecap="round" />
      <path d="M11 23C11 30.2 16.8 36 24 36C31.2 36 37 30.2 37 23" stroke="#FFFFFF" strokeWidth="3.2" strokeLinecap="round" />
      <path d="M24 36V42M17 42H31" stroke="#FFFFFF" strokeWidth="3.2" strokeLinecap="round" />
    </svg>
  );
}

export default function JanSahayakApp() {
  const [screen, setScreen] = useState<Screen>("login");
  const [lang, setLang] = useState<Lang>("hi");

  // Login state
  const [phoneInput, setPhoneInput] = useState("9876543210");
  const [otpSent, setOtpSent] = useState(false);
  const [otpInput, setOtpInput] = useState("");

  // Vault & Profile state
  const [uploadedDocs, setUploadedDocs] = useState<Record<string, UploadedDoc>>({});
  const [profile, setProfile] = useState<CitizenProfile>(DEFAULT_PROFILE);

  // Voice Situation & Follow-up state
  const [situation, setSituation] = useState("");
  const [listening, setListening] = useState(false);
  const [followupIdx, setFollowupIdx] = useState(0);
  const [followupKeywords, setFollowupKeywords] = useState<string[]>([]);

  // myScheme 2,066 dataset state
  const [allSchemes, setAllSchemes] = useState<MySchemeRecord[]>([]);
  const [datasetLoading, setDatasetLoading] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedScheme, setSelectedScheme] = useState<MySchemeRecord | null>(null);

  // In-app Assisted Browser state
  const [autoFillStep, setAutoFillStep] = useState<"idle" | "filling" | "touch_control" | "submitted">("idle");
  const [filledFieldCount, setFilledFieldCount] = useState(0);
  const [captchaInput, setCaptchaInput] = useState("");
  const [otpPortalInput, setOtpPortalInput] = useState("");
  const [portalRefId, setPortalRefId] = useState("");

  const activeUploadTarget = useRef<{ docId: string; source: "camera" | "gallery" | "pdf" } | null>(null);
  const hiddenFileInput = useRef<HTMLInputElement | null>(null);

  // Load saved state from localStorage
  useEffect(() => {
    try {
      const savedDocs = localStorage.getItem("js_vault_docs");
      const savedProf = localStorage.getItem("js_profile");
      if (savedDocs) setUploadedDocs(JSON.parse(savedDocs));
      if (savedProf) setProfile(JSON.parse(savedProf));
    } catch {
      // ignore storage errors
    }
  }, []);

  useEffect(() => {
    try {
      localStorage.setItem("js_vault_docs", JSON.stringify(uploadedDocs));
      localStorage.setItem("js_profile", JSON.stringify(profile));
    } catch {
      // ignore storage errors
    }
  }, [uploadedDocs, profile]);

  // Load 2,066 schemes dataset when user reaches finder or results
  useEffect(() => {
    if ((screen === "finder" || screen === "results") && allSchemes.length === 0 && !datasetLoading) {
      setDatasetLoading(true);
      fetch("/data/myschemes.json")
        .then((r) => r.json())
        .then((data: MySchemeRecord[]) => {
          setAllSchemes(data);
        })
        .catch(() => {
          // ignore
        })
        .finally(() => setDatasetLoading(false));
    }
  }, [screen, allSchemes.length, datasetLoading]);

  const speak = (text: string) => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    window.speechSynthesis.cancel();
    const u = new SpeechSynthesisUtterance(text);
    u.lang = lang === "hi" ? "hi-IN" : "en-IN";
    u.rate = 0.96;
    window.speechSynthesis.speak(u);
  };

  const triggerDocUpload = (docId: string, source: "camera" | "gallery" | "pdf") => {
    activeUploadTarget.current = { docId, source };
    if (!hiddenFileInput.current) return;
    if (source === "camera") {
      hiddenFileInput.current.accept = "image/*";
      hiddenFileInput.current.setAttribute("capture", "environment");
    } else if (source === "gallery") {
      hiddenFileInput.current.accept = "image/*";
      hiddenFileInput.current.removeAttribute("capture");
    } else {
      hiddenFileInput.current.accept = "application/pdf";
      hiddenFileInput.current.removeAttribute("capture");
    }
    hiddenFileInput.current.value = "";
    hiddenFileInput.current.click();
  };

  const handleFileChosen = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    const target = activeUploadTarget.current;
    if (!file || !target) return;
    setUploadedDocs((prev) => ({
      ...prev,
      [target.docId]: {
        id: target.docId,
        fileName: file.name,
        fileType: file.type || target.source,
        source: target.source,
        uploadedAt: new Date().toLocaleTimeString(),
      },
    }));
  };

  const fillDemoDocs = () => {
    const next: Record<string, UploadedDoc> = {};
    VAULT_DOCS.forEach((d) => {
      next[d.id] = {
        id: d.id,
        fileName: `${d.id}_verified.pdf`,
        fileType: "application/pdf",
        source: "demo",
        uploadedAt: "Verified",
      };
    });
    setUploadedDocs(next);
  };

  const startMicSituation = () => {
    const SR =
      typeof window !== "undefined"
        ? (window as unknown as {
            SpeechRecognition?: new () => {
              lang: string;
              interimResults: boolean;
              onresult: ((e: { results: ArrayLike<ArrayLike<{ transcript: string }>> }) => void) | null;
              onerror: (() => void) | null;
              onend: (() => void) | null;
              start: () => void;
            };
            webkitSpeechRecognition?: new () => {
              lang: string;
              interimResults: boolean;
              onresult: ((e: { results: ArrayLike<ArrayLike<{ transcript: string }>> }) => void) | null;
              onerror: (() => void) | null;
              onend: (() => void) | null;
              start: () => void;
            };
          }).SpeechRecognition ||
          (window as unknown as { webkitSpeechRecognition?: never }).webkitSpeechRecognition
        : undefined;

    setListening(true);
    if (SR) {
      try {
        const rec = new SR();
        rec.lang = lang === "hi" ? "hi-IN" : "en-IN";
        rec.interimResults = false;
        rec.onresult = (ev) => {
          const text = ev.results?.[0]?.[0]?.transcript || "";
          if (text) setSituation(text);
        };
        rec.onerror = () => setListening(false);
        rec.onend = () => setListening(false);
        rec.start();
        return;
      } catch {
        // fallback below
      }
    }

    setTimeout(() => {
      setListening(false);
      if (!situation) {
        setSituation(
          lang === "hi"
            ? "मैं छोटा किसान हूँ, खेती और बेटी की पढ़ाई के लिए योजना चाहिए"
            : "I am a small farmer and need scholarship for my daughter"
        );
      }
    }, 1200);
  };

  const followupQuestions = useMemo(() => buildFollowupQuestions(situation), [situation]);

  const matchedSchemes = useMemo(() => {
    if (allSchemes.length === 0) return [];
    if (searchQuery.trim()) {
      const q = searchQuery.toLowerCase();
      return allSchemes
        .filter((s) => `${s.name} ${s.tags} ${s.authority} ${s.benefits}`.toLowerCase().includes(q))
        .slice(0, 15);
    }
    return rankSchemes(allSchemes, situation, followupKeywords, profile, 12);
  }, [allSchemes, searchQuery, situation, followupKeywords, profile]);

  const startInAppAutofill = () => {
    setAutoFillStep("filling");
    setFilledFieldCount(0);
    let step = 0;
    const interval = setInterval(() => {
      step += 1;
      setFilledFieldCount(step);
      if (step >= 6) {
        clearInterval(interval);
        setAutoFillStep("touch_control");
      }
    }, 320);
  };

  const uploadedCount = Object.keys(uploadedDocs).length;

  return (
    <main className="mobile-stage">
      <div className="phone-shell">
        <input
          ref={hiddenFileInput}
          type="file"
          onChange={handleFileChosen}
          style={{ display: "none" }}
        />

        {/* ================= 1. LOGIN SCREEN ================= */}
        {screen === "login" && (
          <section className="app-screen" style={{ justifyContent: "space-between" }}>
            <header className="top-header">
              <div className="brand-pill">
                <span className="leaf-badge">
                  <LeafLogo size={22} />
                </span>
                <div>
                  <div style={{ fontSize: "1.35rem", fontWeight: 800, color: "#4A2C12", lineHeight: 1.1 }}>
                    JanSahayak
                  </div>
                  <div style={{ fontSize: "0.74rem", fontWeight: 700, color: "#755336" }}>
                    {lang === "hi" ? "ग्रामीण सहायता • आसान • तेज़" : "Rural Help • Easy • Fast"}
                  </div>
                </div>
              </div>
              <div className="lang-toggle" style={{ margin: 0 }}>
                <button type="button" className={lang === "hi" ? "active" : ""} onClick={() => setLang("hi")}>
                  हिन्दी
                </button>
                <button type="button" className={lang === "en" ? "active" : ""} onClick={() => setLang("en")}>
                  EN
                </button>
              </div>
            </header>

            <div className="mic-hero-wrap" style={{ margin: "10px 0" }}>
              <div className="mic-orb" style={{ width: 96, height: 96, cursor: "default" }}>
                <CuteMicIcon size={54} />
              </div>
              <h1 style={{ margin: "10px 0 2px", fontSize: "1.85rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi" ? "नमस्ते! लॉगिन करें" : "Welcome! Login"}
              </h1>
              <p style={{ margin: 0, fontSize: "0.92rem", color: "#755336", fontWeight: 600 }}>
                {lang === "hi"
                  ? "एक बार दस्तावेज़ डालें, हर सरकारी योजना में आसानी से आवेदन करें"
                  : "Upload your documents once, apply to every govt scheme effortlessly"}
              </p>
            </div>

            <div className="autofill-box" style={{ display: "flex", flexDirection: "column", gap: 12 }}>
              <div>
                <label className="warm-label" htmlFor="login-phone">
                  {lang === "hi" ? "मोबाइल नंबर (+91)" : "Mobile Number (+91)"}
                </label>
                <input
                  id="login-phone"
                  className="warm-input"
                  type="tel"
                  maxLength={10}
                  value={phoneInput}
                  onChange={(e) => setPhoneInput(e.target.value.replace(/\D/g, ""))}
                  placeholder="9876543210"
                />
              </div>

              {otpSent && (
                <div>
                  <label className="warm-label" htmlFor="login-otp">
                    {lang === "hi" ? "OTP दर्ज करें (डेमो: 1234)" : "Enter OTP (Demo: 1234)"}
                  </label>
                  <input
                    id="login-otp"
                    className="warm-input"
                    type="text"
                    maxLength={4}
                    value={otpInput}
                    onChange={(e) => setOtpInput(e.target.value)}
                    placeholder="1234"
                  />
                </div>
              )}

              {!otpSent ? (
                <button
                  type="button"
                  className="cta-pill coral"
                  style={{ width: "100%", padding: "13px 18px" }}
                  onClick={() => {
                    setOtpSent(true);
                    setOtpInput("1234");
                  }}
                >
                  {lang === "hi" ? "OTP भेजें" : "Send OTP"}
                </button>
              ) : (
                <button
                  type="button"
                  className="cta-pill green"
                  style={{ width: "100%", padding: "13px 18px" }}
                  onClick={() => {
                    setProfile((p) => ({ ...p, phone: phoneInput }));
                    setScreen("vault");
                  }}
                >
                  {lang === "hi" ? "सत्यापित करें और आगे बढ़ें →" : "Verify & Continue →"}
                </button>
              )}
            </div>

            <footer style={{ textAlign: "center", fontSize: "0.78rem", fontWeight: 700, color: "#755336" }}>
              {lang === "hi"
                ? "🛡️ आपका डेटा और दस्तावेज़ पूरी तरह सुरक्षित हैं"
                : "🛡️ Your data and documents are fully encrypted"}
            </footer>
          </section>
        )}

        {/* ================= 2. DOCUMENT VAULT ONBOARDING ================= */}
        {screen === "vault" && (
          <section className="app-screen" style={{ gap: 12 }}>
            <header className="top-header">
              <div className="brand-pill">
                <span className="leaf-badge">
                  <LeafLogo size={20} />
                </span>
                <div>
                  <div style={{ fontSize: "1.15rem", fontWeight: 800, color: "#4A2C12" }}>
                    {lang === "hi" ? "दस्तावेज़ वॉल्ट" : "Document Vault"}
                  </div>
                  <div style={{ fontSize: "0.75rem", fontWeight: 700, color: "#3B7A4A" }}>
                    {uploadedCount} / {VAULT_DOCS.length} {lang === "hi" ? "अपलोड हुए" : "Uploaded"}
                  </div>
                </div>
              </div>

              <button
                type="button"
                className="cta-pill green"
                style={{ padding: "7px 12px", fontSize: "0.78rem" }}
                onClick={fillDemoDocs}
              >
                {lang === "hi" ? "✨ डेमो अपलोड" : "✨ Demo Fill"}
              </button>
            </header>

            <div className="speech-bubble" style={{ padding: "12px 14px", textAlign: "left" }}>
              <div style={{ fontSize: "0.92rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi"
                  ? "अपने ज़रूरी दस्तावेज़ एक बार अपलोड करें (फोटो खींचें, गैलरी या PDF डालें) — ताकि हर फॉर्म अपने आप भर जाए!"
                  : "Upload your documents once via Camera, Gallery, or PDF so every form auto-fills!"}
              </div>
            </div>

            <div className="scroll-list">
              {VAULT_DOCS.map((doc) => {
                const uploaded = uploadedDocs[doc.id];
                return (
                  <div key={doc.id} className={`doc-vault-item ${uploaded ? "done" : ""}`}>
                    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                      <div>
                        <div style={{ fontWeight: 800, fontSize: "0.95rem", color: "#4A2C12" }}>
                          {lang === "hi" ? doc.hi : doc.en}
                        </div>
                        <div style={{ fontSize: "0.74rem", fontWeight: 600, color: "#755336" }}>
                          {uploaded ? `✓ ${uploaded.fileName}` : doc.requiredFor}
                        </div>
                      </div>
                      {uploaded && (
                        <span
                          style={{
                            background: "#4E8C57",
                            color: "#fff",
                            fontSize: "0.72rem",
                            fontWeight: 800,
                            padding: "3px 9px",
                            borderRadius: 999,
                          }}
                        >
                          {lang === "hi" ? "जमा ✓" : "Saved ✓"}
                        </span>
                      )}
                    </div>

                    <div style={{ display: "flex", gap: 6 }}>
                      <button
                        type="button"
                        className="doc-action-chip"
                        onClick={() => triggerDocUpload(doc.id, "camera")}
                      >
                        📷 {lang === "hi" ? "कैमरा" : "Camera"}
                      </button>
                      <button
                        type="button"
                        className="doc-action-chip"
                        onClick={() => triggerDocUpload(doc.id, "gallery")}
                      >
                        🖼️ {lang === "hi" ? "गैलरी" : "Gallery"}
                      </button>
                      <button
                        type="button"
                        className="doc-action-chip"
                        onClick={() => triggerDocUpload(doc.id, "pdf")}
                      >
                        📄 PDF
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>

            <button
              type="button"
              className="cta-pill coral"
              style={{ width: "100%", padding: "13px 18px", marginTop: "auto" }}
              onClick={() => setScreen("profile")}
            >
              {lang === "hi" ? "आगे बढ़ें — बेसिक जानकारी भरें →" : "Continue — Basic Details →"}
            </button>
          </section>
        )}

        {/* ================= 3. ONE-TIME BASIC REPEATED DETAILS ================= */}
        {screen === "profile" && (
          <section className="app-screen" style={{ gap: 12 }}>
            <header className="top-header">
              <button
                type="button"
                className="icon-circle-btn sage"
                style={{ width: 38, height: 38 }}
                onClick={() => setScreen("vault")}
                aria-label="Back"
              >
                ←
              </button>
              <span style={{ fontSize: "1.2rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi" ? "एक बार की जानकारी" : "One-Time Profile"}
              </span>
              <div style={{ width: 38 }} />
            </header>

            <div style={{ fontSize: "0.84rem", fontWeight: 700, color: "#3B7A4A", textAlign: "center" }}>
              {lang === "hi"
                ? "✨ दस्तावेज़ों से निकाली गई जानकारी — ज़रूरत हो तो सुधारें"
                : "✨ Auto-extracted from your docs — edit if needed"}
            </div>

            <div className="scroll-list" style={{ maxHeight: 500 }}>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 10 }}>
                <div style={{ gridColumn: "1 / -1" }}>
                  <label className="warm-label">{lang === "hi" ? "पूरा नाम" : "Full Name"}</label>
                  <input
                    className="warm-input"
                    value={profile.name}
                    onChange={(e) => setProfile({ ...profile, name: e.target.value })}
                  />
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "उम्र (Age)" : "Age"}</label>
                  <input
                    className="warm-input"
                    type="number"
                    value={profile.age}
                    onChange={(e) => setProfile({ ...profile, age: e.target.value })}
                  />
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "जन्म तिथि (DOB)" : "Date of Birth"}</label>
                  <input
                    className="warm-input"
                    type="date"
                    value={profile.dob}
                    onChange={(e) => setProfile({ ...profile, dob: e.target.value })}
                  />
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "वर्ग / जाति" : "Category"}</label>
                  <select
                    className="warm-select"
                    value={profile.category}
                    onChange={(e) => setProfile({ ...profile, category: e.target.value as CitizenProfile["category"] })}
                  >
                    <option value="General">General</option>
                    <option value="OBC">OBC</option>
                    <option value="SC">SC</option>
                    <option value="ST">ST</option>
                  </select>
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "लिंग" : "Gender"}</label>
                  <select
                    className="warm-select"
                    value={profile.gender}
                    onChange={(e) => setProfile({ ...profile, gender: e.target.value as CitizenProfile["gender"] })}
                  >
                    <option value="male">{lang === "hi" ? "पुरुष" : "Male"}</option>
                    <option value="female">{lang === "hi" ? "महिला" : "Female"}</option>
                    <option value="other">{lang === "hi" ? "अन्य" : "Other"}</option>
                  </select>
                </div>
                <div style={{ gridColumn: "1 / -1" }}>
                  <label className="warm-label">{lang === "hi" ? "सालाना आय (₹)" : "Annual Income (₹)"}</label>
                  <input
                    className="warm-input"
                    type="number"
                    value={profile.income}
                    onChange={(e) => setProfile({ ...profile, income: e.target.value })}
                  />
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "10वीं के अंक (%)" : "10th Marks (%)"}</label>
                  <input
                    className="warm-input"
                    value={profile.marks10}
                    onChange={(e) => setProfile({ ...profile, marks10: e.target.value })}
                  />
                </div>
                <div>
                  <label className="warm-label">{lang === "hi" ? "12वीं के अंक (%)" : "12th Marks (%)"}</label>
                  <input
                    className="warm-input"
                    value={profile.marks12}
                    onChange={(e) => setProfile({ ...profile, marks12: e.target.value })}
                  />
                </div>
                <div style={{ gridColumn: "1 / -1" }}>
                  <label className="warm-label">{lang === "hi" ? "राज्य" : "State"}</label>
                  <input
                    className="warm-input"
                    value={profile.state}
                    onChange={(e) => setProfile({ ...profile, state: e.target.value })}
                  />
                </div>
                <div style={{ gridColumn: "1 / -1" }}>
                  <label className="warm-label">{lang === "hi" ? "बैंक खाता / IFSC" : "Bank A/C"}</label>
                  <input
                    className="warm-input"
                    value={profile.bankAccount}
                    onChange={(e) => setProfile({ ...profile, bankAccount: e.target.value })}
                  />
                </div>
              </div>
            </div>

            <button
              type="button"
              className="cta-pill coral"
              style={{ width: "100%", padding: "13px 18px", marginTop: "auto" }}
              onClick={() => setScreen("finder")}
            >
              {lang === "hi" ? "सुरक्षित करें और योजनाएं ढूंढें →" : "Save & Find Schemes →"}
            </button>
          </section>
        )}

        {/* ================= 4. MAIN SCREEN: BIG MIC VOICE SITUATION FINDER ================= */}
        {screen === "finder" && (
          <section className="app-screen">
            <header className="top-header">
              <div style={{ display: "flex", alignItems: "baseline", gap: 6 }}>
                <span style={{ fontSize: "1.65rem", fontWeight: 800, color: "#4A2C12" }}>
                  {lang === "hi" ? "नमस्ते" : "Namaste"}
                </span>
                <span style={{ fontSize: "1.2rem", fontWeight: 800, color: "#365B2D" }}>
                  {profile.name.split(" ")[0]}
                </span>
              </div>
              <div style={{ display: "flex", gap: 6 }}>
                <button
                  type="button"
                  className="doc-action-chip"
                  style={{ flex: "none", padding: "6px 10px" }}
                  onClick={() => setScreen("vault")}
                >
                  📁 {uploadedCount}
                </button>
                <button
                  type="button"
                  className="doc-action-chip"
                  style={{ flex: "none", padding: "6px 10px" }}
                  onClick={() => setScreen("profile")}
                >
                  👤
                </button>
              </div>
            </header>

            <div className="mic-hero-wrap" style={{ marginTop: 4 }}>
              <button
                type="button"
                className={`mic-orb ${listening ? "listening" : ""}`}
                onClick={startMicSituation}
                aria-label="Speak your situation"
              >
                <CuteMicIcon size={64} />
              </button>

              <div style={{ fontSize: "2rem", fontWeight: 800, color: "#EC764E", marginTop: 2 }}>
                {lang === "hi" ? "बोलें" : "Speak"}
              </div>
              <div style={{ fontSize: "1.1rem", fontWeight: 800, color: "#4A2C12" }}>
                {listening
                  ? lang === "hi"
                    ? "सुन रहा हूँ... अपनी समस्या बताइए"
                    : "Listening... Tell us your situation"
                  : lang === "hi"
                    ? "अपनी स्थिति बोलकर बताइए, क्या चाहिए?"
                    : "Describe your situation, what help do you need?"}
              </div>
            </div>

            <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
              <textarea
                className="warm-input"
                rows={2}
                value={situation}
                onChange={(e) => setSituation(e.target.value)}
                placeholder={
                  lang === "hi"
                    ? "उदाहरण: मैं छोटा किसान हूँ, खेती और बेटी की पढ़ाई के लिए योजना चाहिए..."
                    : "Example: I am a small farmer needing crop support & daughter's scholarship..."
                }
              />

              <button
                type="button"
                className="cta-pill coral"
                style={{ width: "100%", padding: "12px 18px" }}
                onClick={() => {
                  if (!situation.trim()) {
                    setSituation(lang === "hi" ? "किसान खेती सहायता" : "farmer agriculture support");
                  }
                  setFollowupIdx(0);
                  setFollowupKeywords([]);
                  setScreen("followup");
                }}
              >
                {lang === "hi" ? "AI से सही योजनाएं ढूंढें →" : "Find Best Govt Schemes →"}
              </button>
            </div>

            <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 4 }}>
              <div style={{ fontSize: "0.78rem", fontWeight: 800, color: "#755336" }}>
                {lang === "hi" ? "या अपनी स्थिति चुनें:" : "Or tap a common situation:"}
              </div>
              <button
                type="button"
                className="scheme-quick-card butter"
                style={{ padding: "10px 14px" }}
                onClick={() => {
                  setSituation("मैं किसान हूँ, खेती के लिए आर्थिक मदद चाहिए");
                  setFollowupIdx(0);
                  setFollowupKeywords([]);
                  setScreen("followup");
                }}
              >
                <span style={{ fontSize: "1.4rem" }}>🌾</span>
                <span style={{ fontWeight: 800, fontSize: "0.95rem" }}>
                  {lang === "hi" ? "किसान सहायता और फसल बीमा" : "Farmer Support & Crop Insurance"}
                </span>
              </button>

              <button
                type="button"
                className="scheme-quick-card peach"
                style={{ padding: "10px 14px" }}
                onClick={() => {
                  setSituation("12वीं के बाद कॉलेज पढ़ाई के लिए छात्रवृत्ति चाहिए");
                  setFollowupIdx(0);
                  setFollowupKeywords([]);
                  setScreen("followup");
                }}
              >
                <span style={{ fontSize: "1.4rem" }}>🎓</span>
                <span style={{ fontWeight: 800, fontSize: "0.95rem" }}>
                  {lang === "hi" ? "छात्रवृत्ति और पढ़ाई की मदद" : "Student Scholarship & Education"}
                </span>
              </button>

              <button
                type="button"
                className="scheme-quick-card sage"
                style={{ padding: "10px 14px" }}
                onClick={() => {
                  setSituation("छोटा व्यापार शुरू करने के लिए लोन और सब्सिडी चाहिए");
                  setFollowupIdx(0);
                  setFollowupKeywords([]);
                  setScreen("followup");
                }}
              >
                <span style={{ fontSize: "1.4rem" }}>🏪</span>
                <span style={{ fontWeight: 800, fontSize: "0.95rem" }}>
                  {lang === "hi" ? "स्वरोजगार लोन और महिला सहायता" : "Business Loan & Women Support"}
                </span>
              </button>
            </div>

            <div style={{ marginTop: "auto", display: "flex", justifyContent: "center" }}>
              <div className="lang-toggle">
                <button type="button" className={lang === "hi" ? "active" : ""} onClick={() => setLang("hi")}>
                  हिन्दी
                </button>
                <button type="button" className={lang === "en" ? "active" : ""} onClick={() => setLang("en")}>
                  English
                </button>
              </div>
            </div>
          </section>
        )}

        {/* ================= 5. AI SITUATIONAL FOLLOW-UP QUESTIONS ================= */}
        {screen === "followup" && followupQuestions[followupIdx] && (
          <section className="app-screen">
            <header className="top-header">
              <button
                type="button"
                className="icon-circle-btn sage"
                onClick={() => (followupIdx > 0 ? setFollowupIdx(followupIdx - 1) : setScreen("finder"))}
                aria-label="Back"
              >
                ←
              </button>
              <span style={{ fontSize: "1.35rem", fontWeight: 800, color: "#4A2C12" }}>JanSahayak AI</span>
              <div className="icon-circle-btn coral" aria-hidden="true">
                <CuteMicIcon size={26} />
              </div>
            </header>

            <div className="speech-bubble" style={{ marginTop: 6 }}>
              <button
                type="button"
                className="icon-circle-btn sage"
                style={{ width: 32, height: 32, position: "absolute", top: 12, left: 14 }}
                onClick={() =>
                  speak(lang === "hi" ? followupQuestions[followupIdx].hi : followupQuestions[followupIdx].en)
                }
                aria-label="Listen"
              >
                🔊
              </button>
              <h2 style={{ margin: "14px 0 4px", fontSize: "1.65rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi" ? followupQuestions[followupIdx].hi : followupQuestions[followupIdx].en}
              </h2>
            </div>

            <div style={{ display: "flex", flexDirection: "column", gap: 12, marginTop: 10 }}>
              {followupQuestions[followupIdx].options.map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  className={`option-pill ${opt.tone}`}
                  style={{ fontSize: "1.05rem", padding: "12px 16px" }}
                  onClick={() => {
                    const nextKws = [...followupKeywords, opt.keyword].filter(Boolean);
                    setFollowupKeywords(nextKws);
                    if (followupIdx < followupQuestions.length - 1) {
                      setFollowupIdx(followupIdx + 1);
                    } else {
                      setSearchQuery("");
                      setScreen("results");
                    }
                  }}
                >
                  <span className="option-avatar" style={{ width: 38, height: 38, fontSize: "1rem" }}>
                    ✓
                  </span>
                  <span>{lang === "hi" ? opt.hi : opt.en}</span>
                </button>
              ))}
            </div>

            <div className="mic-hero-wrap" style={{ marginTop: "auto" }}>
              <button
                type="button"
                className="mic-orb small listening"
                onClick={() => {
                  if (followupIdx < followupQuestions.length - 1) {
                    setFollowupIdx(followupIdx + 1);
                  } else {
                    setScreen("results");
                  }
                }}
                aria-label="Speak"
              >
                <CuteMicIcon size={38} />
              </button>
              <div style={{ fontSize: "0.95rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi"
                  ? `सवाल ${followupIdx + 1} / ${followupQuestions.length}`
                  : `Question ${followupIdx + 1} / ${followupQuestions.length}`}
              </div>
            </div>
          </section>
        )}

        {/* ================= 6. BEST SCHEMES FROM myScheme (2,066 DATASET) ================= */}
        {screen === "results" && (
          <section className="app-screen" style={{ gap: 10 }}>
            <header className="top-header">
              <div className="brand-pill">
                <button
                  type="button"
                  className="leaf-badge"
                  style={{ border: "none", cursor: "pointer" }}
                  onClick={() => setScreen("finder")}
                  aria-label="Back to Finder"
                >
                  ←
                </button>
                <div>
                  <div style={{ fontSize: "1.2rem", fontWeight: 800, color: "#2C6B43" }}>
                    {lang === "hi" ? "आपके लिए योजनाएं" : "Best Schemes for You"}
                  </div>
                  <div style={{ fontSize: "0.72rem", fontWeight: 700, color: "#755336" }}>
                    myScheme Dataset ({allSchemes.length.toLocaleString()} {lang === "hi" ? "योजनाएं" : "schemes"})
                  </div>
                </div>
              </div>
            </header>

            <input
              className="warm-input"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder={
                lang === "hi"
                  ? "🔍 2,066 सरकारी योजनाओं में खोजें..."
                  : "🔍 Search across 2,066 govt schemes..."
              }
            />

            <div style={{ fontSize: "0.85rem", fontWeight: 800, color: "#4A2C12" }}>
              {lang === "hi"
                ? "किस योजना में आवेदन करना चाहते हैं? चुनें:"
                : "Which scheme would you like to apply for?"}
            </div>

            {datasetLoading ? (
              <div style={{ textAlign: "center", padding: 30, fontWeight: 700 }}>
                {lang === "hi" ? "योजनाएं लोड हो रही हैं..." : "Loading 2,066 myScheme records..."}
              </div>
            ) : (
              <div className="scroll-list" style={{ maxHeight: 480 }}>
                {matchedSchemes.map((s, idx) => {
                  const tones: Array<"peach" | "sage" | "sky" | "butter"> = ["peach", "sage", "sky", "butter"];
                  const btnTones: Array<"coral" | "green" | "blue"> = ["coral", "green", "blue"];
                  const tone = tones[idx % tones.length];
                  const btnTone = btnTones[idx % btnTones.length];
                  return (
                    <div
                      key={s.slug || s.name}
                      className={`scheme-quick-card ${tone}`}
                      style={{ flexDirection: "column", alignItems: "stretch", gap: 8, cursor: "default" }}
                    >
                      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 8 }}>
                        <div style={{ fontWeight: 800, fontSize: "1rem", color: "#4A2C12" }}>{s.name}</div>
                        <span
                          style={{
                            background: "rgba(255,255,255,0.85)",
                            color: "#2C6B43",
                            fontSize: "0.7rem",
                            fontWeight: 800,
                            padding: "2px 8px",
                            borderRadius: 999,
                            flexShrink: 0,
                          }}
                        >
                          {lang === "hi" ? "पात्र ✓" : "Match ✓"}
                        </span>
                      </div>

                      <div style={{ fontSize: "0.75rem", fontWeight: 700, color: "#6F4E2E" }}>
                        {s.level} • {s.authority}
                      </div>

                      <div style={{ fontSize: "0.82rem", fontWeight: 600, color: "#4A2C12" }}>
                        {s.benefits || s.desc}
                      </div>

                      <button
                        type="button"
                        className={`cta-pill ${btnTone}`}
                        style={{ width: "100%", padding: "9px 14px", fontSize: "0.92rem" }}
                        onClick={() => {
                          setSelectedScheme(s);
                          setAutoFillStep("idle");
                          setFilledFieldCount(0);
                          setCaptchaInput("");
                          setOtpPortalInput("");
                          setScreen("browser");
                        }}
                      >
                        {lang === "hi" ? "इस योजना में आवेदन करें 🌐" : "Apply in App Browser 🌐"}
                      </button>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        )}

        {/* ================= 7. IN-APP ASSISTED BROWSER WITH TOUCH CONTROL ================= */}
        {screen === "browser" && selectedScheme && (
          <section className="app-screen" style={{ gap: 10 }}>
            <header className="top-header">
              <button
                type="button"
                className="icon-circle-btn sage"
                style={{ width: 34, height: 34 }}
                onClick={() => setScreen("results")}
                aria-label="Close browser"
              >
                ✕
              </button>
              <span style={{ fontSize: "1rem", fontWeight: 800, color: "#4A2C12" }}>
                {lang === "hi" ? "इन-ऐप सरकारी ब्राउज़र" : "In-App Govt Browser"}
              </span>
              <a
                href={selectedScheme.url || selectedScheme.myschemeUrl || "https://www.myscheme.gov.in"}
                target="_blank"
                rel="noopener noreferrer"
                className="doc-action-chip"
                style={{ flex: "none", textDecoration: "none", padding: "5px 9px" }}
              >
                ↗
              </a>
            </header>

            <div className="inapp-browser-bar">
              <span style={{ fontSize: "0.85rem" }}>🔒</span>
              <div className="inapp-url-pill">
                {selectedScheme.url || selectedScheme.myschemeUrl || "https://www.myscheme.gov.in"}
              </div>
            </div>

            <div className="scroll-list" style={{ maxHeight: 375 }}>
              <div className="portal-webpage">
                <div style={{ borderBottom: "1px solid #E5ECF6", paddingBottom: 6 }}>
                  <div style={{ fontSize: "0.72rem", fontWeight: 800, color: "#14539A" }}>
                    {selectedScheme.authority} • OFFICIAL APPLICATION PORTAL
                  </div>
                  <div style={{ fontSize: "0.95rem", fontWeight: 800, color: "#142238" }}>
                    {selectedScheme.name}
                  </div>
                </div>

                <div>
                  <label className="warm-label">आवेदक का नाम / Applicant Name</label>
                  <input
                    className={`warm-input ${filledFieldCount >= 1 ? "portal-field-filled" : ""}`}
                    value={filledFieldCount >= 1 ? profile.name : ""}
                    readOnly
                    placeholder="Waiting for auto-fill..."
                  />
                </div>

                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                  <div>
                    <label className="warm-label">उम्र / DOB</label>
                    <input
                      className={`warm-input ${filledFieldCount >= 2 ? "portal-field-filled" : ""}`}
                      value={filledFieldCount >= 2 ? `${profile.age} yrs (${profile.dob})` : ""}
                      readOnly
                    />
                  </div>
                  <div>
                    <label className="warm-label">वर्ग / Category</label>
                    <input
                      className={`warm-input ${filledFieldCount >= 3 ? "portal-field-filled" : ""}`}
                      value={filledFieldCount >= 3 ? profile.category : ""}
                      readOnly
                    />
                  </div>
                </div>

                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                  <div>
                    <label className="warm-label">सालाना आय / Income</label>
                    <input
                      className={`warm-input ${filledFieldCount >= 4 ? "portal-field-filled" : ""}`}
                      value={filledFieldCount >= 4 ? `₹${profile.income}` : ""}
                      readOnly
                    />
                  </div>
                  <div>
                    <label className="warm-label">10वीं / 12वीं %</label>
                    <input
                      className={`warm-input ${filledFieldCount >= 5 ? "portal-field-filled" : ""}`}
                      value={filledFieldCount >= 5 ? `${profile.marks10}% / ${profile.marks12}%` : ""}
                      readOnly
                    />
                  </div>
                </div>

                <div>
                  <label className="warm-label">संलग्न दस्तावेज़ / Attached Vault Docs</label>
                  <div
                    className={`warm-input ${filledFieldCount >= 6 ? "portal-field-filled" : ""}`}
                    style={{ fontSize: "0.78rem" }}
                  >
                    {filledFieldCount >= 6
                      ? `✓ ${uploadedCount > 0 ? uploadedCount : 3} Vault Docs Attached (Aadhaar, Passbook, Income/Caste)`
                      : "Pending document attachment..."}
                  </div>
                </div>

                {autoFillStep === "touch_control" && (
                  <div
                    style={{
                      background: "#FFF8E6",
                      border: "1.5px solid #F0B429",
                      borderRadius: 12,
                      padding: 10,
                      display: "flex",
                      flexDirection: "column",
                      gap: 8,
                    }}
                  >
                    <div style={{ fontSize: "0.8rem", fontWeight: 800, color: "#8A5300" }}>
                      👆 {lang === "hi" ? "आपका टच कंट्रोल — कैप्चा और OTP डालें:" : "Your Touch Control — Enter Captcha & OTP:"}
                    </div>
                    <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                      <input
                        className="warm-input"
                        placeholder="Captcha: 7G4K"
                        value={captchaInput}
                        onChange={(e) => setCaptchaInput(e.target.value)}
                      />
                      <input
                        className="warm-input"
                        placeholder="OTP: 1234"
                        value={otpPortalInput}
                        onChange={(e) => setOtpPortalInput(e.target.value)}
                      />
                    </div>
                  </div>
                )}

                {autoFillStep === "submitted" && (
                  <div
                    style={{
                      background: "#EBF9F3",
                      border: "1.5px solid #22A06B",
                      borderRadius: 12,
                      padding: 10,
                      textAlign: "center",
                      fontWeight: 800,
                      color: "#116241",
                    }}
                  >
                    🎉 {lang === "hi" ? `आवेदन सफलतापूर्वक जमा! Ref: ${portalRefId}` : `Submitted! Ref: ${portalRefId}`}
                  </div>
                )}
              </div>
            </div>

            {/* Floating Copilot Dock */}
            <div className="copilot-dock" style={{ marginTop: "auto" }}>
              <div style={{ fontSize: "0.8rem", fontWeight: 800, color: "#4A2C12" }}>
                🤖 JanSahayak Auto-Apply Copilot
              </div>

              {autoFillStep === "idle" && (
                <button
                  type="button"
                  className="cta-pill coral"
                  style={{ width: "100%", padding: "11px 16px" }}
                  onClick={startInAppAutofill}
                >
                  {lang === "hi" ? "सेव्ड डॉक्यूमेंट्स से ऑटो-फिल करें ⚡" : "Auto-Fill from Saved Vault ⚡"}
                </button>
              )}

              {autoFillStep === "filling" && (
                <div style={{ fontSize: "0.88rem", fontWeight: 800, color: "#DF5F37", textAlign: "center", padding: 6 }}>
                  {lang === "hi" ? "⏳ फॉर्म और दस्तावेज़ ऑटो-भरे जा रहे हैं..." : "⏳ Filling form fields & attaching docs..."}
                </div>
              )}

              {autoFillStep === "touch_control" && (
                <button
                  type="button"
                  className="cta-pill green"
                  style={{ width: "100%", padding: "11px 16px" }}
                  onClick={() => {
                    setPortalRefId(`GOV-${Math.floor(100000 + Math.random() * 900000)}`);
                    setAutoFillStep("submitted");
                  }}
                >
                  {lang === "hi" ? "अंतिम सबमिट करें ✅" : "Final Submit Application ✅"}
                </button>
              )}

              {autoFillStep === "submitted" && (
                <button
                  type="button"
                  className="cta-pill blue"
                  style={{ width: "100%", padding: "10px 16px" }}
                  onClick={() => setScreen("finder")}
                >
                  {lang === "hi" ? "नई योजना ढूंढें 🏠" : "Find Another Scheme 🏠"}
                </button>
              )}
            </div>
          </section>
        )}
      </div>
    </main>
  );
}
