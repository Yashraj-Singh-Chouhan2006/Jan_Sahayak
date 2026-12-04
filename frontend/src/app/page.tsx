"use client";

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, getAuthToken, setAuthToken, setUnauthorizedHandler } from "@/lib/api";
import { type FirebaseConfirmationResult, sendFirebasePhoneOTP } from "@/lib/firebasePhoneAuth";
import {
  type CitizenProfile,
  type MySchemeRecord,
  type UploadedDoc,
  VAULT_DOCS,
  citizenSummaryToProfile,
  docLabelForType,
  docsArrayToUploadedMap,
  humanizeFieldKey,
  humanizeProvenance,
  isBooleanFieldKey,
  profileToBackendPatch,
  rankSchemes,
  toCanonicalDocType,
} from "@/lib/schemeMatcher";
import { type TTSState, inspectVoiceSupport, pickBestVoice, splitSpeechChunks } from "@/lib/speechPlayer";
import type {
  AIStatusResponse,
  Application,
  AuthConfigResponse,
  AuthUser,
  CitizenDocument,
  CitizenSummary,
  CSCDashboardResponse,
  DemoRole,
  LanguageSpec,
  MatchedSchemeResult,
  MissingDocumentPrompt,
  PortalRegistryEntry,
  PortalSessionPlan,
  SchemeChunk,
  ValidationWarning,
} from "@/types/api";

type Tab = "assistant" | "vault" | "schemes" | "kiosk";
type Lang = "hi" | "en";

interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  text: string;
  englishGloss?: string;
  speechText?: string;
  langCode?: string;
  intent?: string;
  matchedSchemes?: MatchedSchemeResult[];
  missingDocs?: MissingDocumentPrompt[];
  followUpQuestions?: Array<{ field_key: string; question_hi: string; question_en: string; question_localized?: string; answer_type?: string }>;
}

const DEFAULT_PROFILE: CitizenProfile = {
  phone: "",
  name: "नागरिक",
  age: "28",
  dob: "1998-05-14",
  gender: "male",
  state: "Madhya Pradesh",
  income: "120000",
  category: "OBC",
  marks10: "78",
  marks12: "82",
  village: "Sehore",
  bankAccount: "",
};

const PMKISAN_STAGE2_SIM_URL =
  process.env.NEXT_PUBLIC_PMKISAN_SIM_URL || "http://127.0.0.1:4173/pmkisan-stage2-sim.html";

const QUICK_LANGUAGES = [
  { code: "hi-IN", label: "हिन्दी" },
  { code: "en-IN", label: "English" },
  { code: "mr-IN", label: "मराठी" },
  { code: "ta-IN", label: "தமிழ்" },
  { code: "te-IN", label: "తెలుగు" },
  { code: "bn-IN", label: "বাংলা" },
  { code: "gu-IN", label: "ગુજરાતી" },
  { code: "kn-IN", label: "ಕನ್ನಡ" },
  { code: "ml-IN", label: "മലയാളം" },
  { code: "pa-IN", label: "ਪੰਜਾਬੀ" },
  { code: "or-IN", label: "ଓଡ଼ିଆ" },
];

const SCHEME_CATEGORIES = [
  { id: "all", hi: "सभी योजनाएं", en: "All", kw: "" },
  { id: "farmer", hi: "किसान", en: "Farmers", kw: "farmer kisan agriculture crop" },
  { id: "student", hi: "छात्रवृत्ति", en: "Students", kw: "scholarship student education" },
  { id: "women", hi: "महिला", en: "Women", kw: "women girl maternity ladli" },
  { id: "health", hi: "स्वास्थ्य", en: "Health", kw: "health medical insurance ayushman" },
  { id: "loan", hi: "लोन / व्यवसाय", en: "Business", kw: "loan mudra msme entrepreneur" },
];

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

function CuteMicIcon({ size = 26 }: { size?: number }) {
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
  const [tab, setTab] = useState<Tab>("assistant");
  const [voiceLang, setVoiceLang] = useState<string>("hi-IN");
  const lang: Lang = voiceLang.startsWith("en") ? "en" : "hi";
  const isHi = lang === "hi";

  // Platform status & AI mode
  const [aiStatus, setAiStatus] = useState<AIStatusResponse | null>(null);
  const [authConfig, setAuthConfig] = useState<AuthConfigResponse | null>(null);
  const [languages, setLanguages] = useState<LanguageSpec[]>([]);
  const [authUser, setAuthUser] = useState<AuthUser | null>(null);
  const [sessionBooting, setSessionBooting] = useState(true);

  // AI settings modal state (to paste Gemini API Key live in demo mode)
  const [showAIModal, setShowAIModal] = useState(false);
  const [geminiKeyInput, setGeminiKeyInput] = useState("");
  const [aiSaving, setAiSaving] = useState(false);
  const [aiModalError, setAiModalError] = useState("");

  // OTP Login state
  const [loginRole, setLoginRole] = useState<DemoRole>("citizen");
  const [phoneInput, setPhoneInput] = useState("9826012345");
  const [nameInput, setNameInput] = useState("");
  const [otpSent, setOtpSent] = useState(false);
  const [challengeId, setChallengeId] = useState("");
  const [devOtpHint, setDevOtpHint] = useState("");
  const [otpInput, setOtpInput] = useState("");
  const [fbConfirm, setFbConfirm] = useState<FirebaseConfirmationResult | null>(null);
  const [authBusy, setAuthBusy] = useState(false);
  const [authError, setAuthError] = useState("");

  // Citizen Workspace, Vault & Profile state
  const [citizens, setCitizens] = useState<CitizenSummary[]>([]);
  const [activeCitizen, setActiveCitizen] = useState<CitizenSummary | null>(null);
  const [vaultDocsList, setVaultDocsList] = useState<CitizenDocument[]>([]);
  const [uploadedDocs, setUploadedDocs] = useState<Record<string, UploadedDoc>>({});
  const [vaultWarnings, setVaultWarnings] = useState<ValidationWarning[]>([]);
  const [profile, setProfile] = useState<CitizenProfile>(DEFAULT_PROFILE);
  const [editingProfile, setEditingProfile] = useState(false);
  const [profileSaving, setProfileSaving] = useState(false);
  const [docUploadingType, setDocUploadingType] = useState<string | null>(null);
  const [vaultNotice, setVaultNotice] = useState("");

  // Multi-turn Conversational Voice Assistant
  const [messages, setMessages] = useState<ChatTurn[]>([]);
  const [inputMessage, setInputMessage] = useState("");
  const [conversationId, setConversationId] = useState("");
  const [voiceLoading, setVoiceLoading] = useState(false);
  const [listening, setListening] = useState(false);
  const [recordingAudio, setRecordingAudio] = useState(false);
  const [globalError, setGlobalError] = useState("");

  // Auto-Speak & Play/Pause/Resume/Stop TTS Engine
  const [autoSpeak, setAutoSpeak] = useState(true);
  const [ttsState, setTtsState] = useState<TTSState>("idle");
  const [ttsMsgId, setTtsMsgId] = useState("");
  const [voiceNotice, setVoiceNotice] = useState("");
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>([]);
  const speechSessionRef = useRef(0);
  const speechPauseTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const audioChunksRef = useRef<Blob[]>([]);
  const chatBottomRef = useRef<HTMLDivElement | null>(null);

  // Schemes & Applications state
  const [allSchemes, setAllSchemes] = useState<MySchemeRecord[]>([]);
  const [datasetLoading, setDatasetLoading] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [activeCategory, setActiveCategory] = useState("all");
  const [ragChunks, setRagChunks] = useState<SchemeChunk[]>([]);
  const [applicationsHistory, setApplicationsHistory] = useState<Application[]>([]);

  // CSC Kiosk Operator state
  const [cscDashboard, setCscDashboard] = useState<CSCDashboardResponse | null>(null);
  const [showAddCitizen, setShowAddCitizen] = useState(false);
  const [newCitizenName, setNewCitizenName] = useState("");
  const [newCitizenPhone, setNewCitizenPhone] = useState("");
  const [newCitizenDistrict, setNewCitizenDistrict] = useState("Sehore");

  // Modal Autofill & Submit Sheet state
  const [modalOpen, setModalOpen] = useState(false);
  const [selectedSchemeInfo, setSelectedSchemeInfo] = useState<{
    name: string;
    slug: string;
    authority: string;
    url: string;
  } | null>(null);
  const [activeApp, setActiveApp] = useState<Application | null>(null);
  const [editableFormData, setEditableFormData] = useState<Record<string, string>>({});
  const [autofillBusy, setAutofillBusy] = useState(false);
  const [submitAckMediumRisk, setSubmitAckMediumRisk] = useState(false);
  const [consentChecked, setConsentChecked] = useState(true);
  const [submittingApp, setSubmittingApp] = useState(false);

  // Official Portal Assistance state (user-controlled workflow; zero auto-submit)
  const [portalEntry, setPortalEntry] = useState<PortalRegistryEntry | null>(null);
  const [portalSessionPlan, setPortalSessionPlan] = useState<PortalSessionPlan | null>(null);
  const [portalConsent, setPortalConsent] = useState(false);
  const [portalBusy, setPortalBusy] = useState(false);
  const [finalReviewApproved, setFinalReviewApproved] = useState(false);
  const [externalAckRef, setExternalAckRef] = useState("");
  const [externalAckText, setExternalAckText] = useState("");
  const [ackVerificationSource, setAckVerificationSource] = useState<
    "user_reported_portal_acknowledgement" | "portal_verified_status_lookup"
  >("user_reported_portal_acknowledgement");
  const [extensionConnected, setExtensionConnected] = useState(false);
  const [portalNotice, setPortalNotice] = useState("");

  useEffect(() => {
    if (typeof window === "undefined") return;
    const onExtMsg = (ev: MessageEvent) => {
      if (ev.source !== window || ev.origin !== window.location.origin) return;
      if (ev.data?.type === "JANSAHAYAK_EXTENSION_READY") {
        setExtensionConnected(true);
      } else if (ev.data?.type === "JANSAHAYAK_HANDOFF_ACK" && ev.data?.ok) {
        setExtensionConnected(true);
      }
    };
    window.addEventListener("message", onExtMsg);
    window.postMessage({ type: "JANSAHAYAK_PROBE_EXTENSION" }, window.location.origin);
    return () => window.removeEventListener("message", onExtMsg);
  }, []);

  const activeUploadTarget = useRef<{ docType: string; continueChat?: boolean; refreshModal?: boolean } | null>(null);
  const hiddenFileInput = useRef<HTMLInputElement | null>(null);

  // ---------- TTS Player ----------
  useEffect(() => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    const loadVoices = () => setVoices(window.speechSynthesis.getVoices());
    loadVoices();
    window.speechSynthesis.onvoiceschanged = loadVoices;
    return () => window.speechSynthesis.cancel();
  }, []);

  const stopSpeech = useCallback(() => {
    speechSessionRef.current += 1;
    if (speechPauseTimerRef.current) {
      clearTimeout(speechPauseTimerRef.current);
      speechPauseTimerRef.current = null;
    }
    if (typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.cancel();
    }
    setTtsState("idle");
    setTtsMsgId("");
  }, []);

  const playSpeech = useCallback(
    (msgId: string, rawText: string, targetLang = voiceLang) => {
      if (typeof window === "undefined" || !("speechSynthesis" in window)) {
        setVoiceNotice("Speech playback is not supported in this browser; text answer shown below.");
        return;
      }
      const chunks = splitSpeechChunks(rawText);
      if (chunks.length === 0) return;

      const availVoices = voices.length > 0 ? voices : window.speechSynthesis.getVoices();
      const voiceCheck = inspectVoiceSupport(availVoices, targetLang);
      if (!voiceCheck.supported && !targetLang.startsWith("en")) {
        setVoiceNotice(voiceCheck.reason || `Browser voice unavailable for ${targetLang}.`);
      } else {
        setVoiceNotice("");
      }

      const session = speechSessionRef.current + 1;
      speechSessionRef.current = session;
      if (speechPauseTimerRef.current) {
        clearTimeout(speechPauseTimerRef.current);
        speechPauseTimerRef.current = null;
      }
      window.speechSynthesis.cancel();

      setTtsState("playing");
      setTtsMsgId(msgId);

      const speakAt = (idx: number) => {
        if (speechSessionRef.current !== session) return;
        if (idx >= chunks.length) {
          setTtsState("idle");
          setTtsMsgId("");
          return;
        }
        const sentence = chunks[idx];
        const utt = new SpeechSynthesisUtterance(sentence);
        const matched = pickBestVoice(availVoices, targetLang, sentence);
        if (matched) {
          utt.voice = matched;
          utt.lang = matched.lang;
        } else {
          utt.lang = /[\u0900-\u0DFF]/.test(sentence) ? targetLang : "en-IN";
        }
        utt.rate = 0.96;
        utt.pitch = 1.0;
        utt.onend = () => {
          if (speechSessionRef.current === session) {
            speechPauseTimerRef.current = setTimeout(() => speakAt(idx + 1), 160);
          }
        };
        utt.onerror = () => {
          if (speechSessionRef.current === session) {
            setTtsState("idle");
            setTtsMsgId("");
          }
        };
        window.speechSynthesis.speak(utt);
      };
      speakAt(0);
    },
    [voices, voiceLang]
  );

  const togglePlayPauseMsg = useCallback(
    (msgId: string, text: string, msgLang?: string) => {
      if (ttsMsgId === msgId) {
        if (ttsState === "playing") {
          window.speechSynthesis.pause();
          setTtsState("paused");
          return;
        }
        if (ttsState === "paused") {
          window.speechSynthesis.resume();
          setTtsState("playing");
          return;
        }
      }
      playSpeech(msgId, text, msgLang || voiceLang);
    },
    [ttsMsgId, ttsState, playSpeech, voiceLang]
  );

  useEffect(() => {
    chatBottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, voiceLoading]);

  // ---------- Seed Initial Conversation Greeting Once Citizen Loads ----------
  const seedGreeting = useCallback(
    (cit: CitizenSummary, langCode: string) => {
      const hi = langCode.startsWith("hi");
      const docCount = cit.document_count;
      const greetHi =
        docCount > 0
          ? `नमस्ते ${cit.full_name} जी! आपके दस्तावेज़ वॉल्ट में ${docCount} दस्तावेज़ तैयार हैं। बताइए आज आप किस सरकारी योजना की जानकारी या आवेदन चाहते हैं? आप बोलकर या लिखकर किसी भी तरह का सवाल पूछ सकते हैं।`
          : `नमस्ते ${cit.full_name} जी! मैं जनसहायक हूँ। आप अपनी ज़रूरत बोलकर या लिखकर बताएं — मैं 2,066+ सरकारी योजनाओं में से आपके लिए सही योजना खोजूँगा और फॉर्म ऑटो-फ़िल करूँगा।`;
      const greetEn =
        docCount > 0
          ? `Namaste ${cit.full_name}! You have ${docCount} document(s) ready in your Vault. Ask me about any government scheme, eligibility doubt, or say what support you need — tap the mic anytime to speak.`
          : `Namaste ${cit.full_name}! Tell me your situation by voice or text, and I will match eligible schemes from 2,066+ official programs and help auto-fill your application.`;
      setMessages([
        {
          id: "welcome",
          role: "assistant",
          text: hi ? greetHi : greetEn,
          speechText: hi ? greetHi : greetEn,
          langCode,
        },
      ]);
    },
    []
  );

  // ---------- Workspace Hydration ----------
  const hydrateCitizenWorkspace = useCallback(
    async (citizen: CitizenSummary, roleOverride?: DemoRole) => {
      const role = roleOverride || (authUser?.role === "csc_operator" ? "csc_operator" : "citizen");
      setActiveCitizen(citizen);
      const [docsRes, appsRes] = await Promise.all([
        api.listDocuments(role, citizen.id),
        api.listApplications(role, citizen.id),
      ]);
      setVaultDocsList(docsRes.documents);
      setUploadedDocs(docsArrayToUploadedMap(docsRes.documents));
      setVaultWarnings(docsRes.vault_warnings || []);
      setProfile(citizenSummaryToProfile(citizen, docsRes.documents));
      setApplicationsHistory(appsRes.applications || []);
      setConversationId("");
      const nextLang =
        citizen.preferred_lang && QUICK_LANGUAGES.some((l) => l.code === citizen.preferred_lang)
          ? citizen.preferred_lang
          : voiceLang;
      setVoiceLang(nextLang);
      seedGreeting(citizen, nextLang);
    },
    [authUser?.role, seedGreeting, voiceLang]
  );
  const hydrateWorkspaceRef = useRef(hydrateCitizenWorkspace);
  hydrateWorkspaceRef.current = hydrateCitizenWorkspace;
  const bootStartedRef = useRef(false);

  const refreshActiveCitizen = useCallback(async () => {
    if (!activeCitizen) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    const [citRes, docsRes, appsRes] = await Promise.all([
      api.getCitizen(role, activeCitizen.id),
      api.listDocuments(role, activeCitizen.id),
      api.listApplications(role, activeCitizen.id),
    ]);
    setActiveCitizen(citRes.citizen);
    setVaultDocsList(docsRes.documents);
    setUploadedDocs(docsArrayToUploadedMap(docsRes.documents));
    setVaultWarnings(docsRes.vault_warnings || []);
    setProfile(citizenSummaryToProfile(citRes.citizen, docsRes.documents));
    setApplicationsHistory(appsRes.applications || []);
    if (role === "csc_operator") {
      api.getCSCDashboard("csc_operator").then(setCscDashboard).catch(() => {});
    }
  }, [activeCitizen, authUser?.role]);

  // ---------- Boot Check (Strictly Once On Mount; never re-run on language switches) ----------
  useEffect(() => {
    if (bootStartedRef.current) return;
    bootStartedRef.current = true;

    setUnauthorizedHandler(() => {
      setAuthToken("");
      setAuthUser(null);
      setActiveCitizen(null);
      setAuthError("Your session expired. Please verify OTP again.");
    });

    const boot = async () => {
      await Promise.allSettled([
        api.getAIStatus().then(setAiStatus),
        api.getAuthConfig().then(setAuthConfig),
        api.listLanguages().then((r) => setLanguages(r.languages || [])),
      ]);
      const token = getAuthToken();
      if (token) {
        try {
          const me = await api.getMe();
          setAuthUser(me.user);
          const role: DemoRole = me.user.role === "csc_operator" ? "csc_operator" : "citizen";
          setLoginRole(role);
          setCitizens(me.citizens || []);
          if (role === "csc_operator") {
            const dash = await api.getCSCDashboard("csc_operator");
            setCscDashboard(dash);
          }
          if (me.citizen) {
            await hydrateWorkspaceRef.current(me.citizen, role);
          }
          setTab(role === "csc_operator" ? "kiosk" : "assistant");
        } catch {
          setAuthToken("");
        }
      }
      setSessionBooting(false);
    };
    void boot();
  }, []);

  // Load 2,066 MyScheme catalog lazily on Schemes tab or when resolving a matched scheme
  useEffect(() => {
    if (tab === "schemes" && allSchemes.length === 0 && !datasetLoading) {
      setDatasetLoading(true);
      fetch("/data/myschemes.json")
        .then((r) => r.json())
        .then((data: MySchemeRecord[]) => setAllSchemes(data))
        .catch(() => {})
        .finally(() => setDatasetLoading(false));
    }
  }, [tab, allSchemes.length, datasetLoading]);

  // ---------- Login / Logout Handlers ----------
  const handleSendOTP = async () => {
    setAuthError("");
    const digits = phoneInput.replace(/\D/g, "");
    if (digits.length < 10) {
      setAuthError(isHi ? "कृपया 10 अंकों का मोबाइल नंबर दर्ज करें।" : "Enter a valid 10-digit mobile number.");
      return;
    }
    setAuthBusy(true);
    try {
      if (authConfig?.firebase?.enabled) {
        const conf = await sendFirebasePhoneOTP(
          authConfig.firebase,
          `+91${digits.slice(-10)}`,
          "firebase-recaptcha-container"
        );
        setFbConfirm(conf);
        setDevOtpHint("");
        setOtpSent(true);
      } else {
        const res = await api.sendOTP(digits.slice(-10), loginRole);
        setChallengeId(res.challenge_id);
        setDevOtpHint(res.dev_otp || "");
        setOtpSent(true);
      }
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : "Could not send OTP");
    } finally {
      setAuthBusy(false);
    }
  };

  const handleVerifyOTP = async () => {
    setAuthError("");
    if (otpInput.trim().length < 4) {
      setAuthError(isHi ? "कृपया OTP दर्ज करें।" : "Enter the verification OTP.");
      return;
    }
    setAuthBusy(true);
    try {
      let sessionRes;
      if (fbConfirm && authConfig?.firebase?.enabled) {
        const cred = await fbConfirm.confirm(otpInput.trim());
        const idToken = await cred.user?.getIdToken();
        if (!idToken) throw new Error("Firebase did not return an ID token");
        sessionRes = await api.verifyFirebaseToken({
          id_token: idToken,
          role: loginRole,
          full_name: nameInput.trim() || undefined,
        });
      } else {
        sessionRes = await api.verifyOTP({
          challenge_id: challengeId,
          phone: phoneInput.replace(/\D/g, "").slice(-10),
          otp: otpInput.trim(),
          role: loginRole,
          full_name: nameInput.trim() || undefined,
        });
      }

      setAuthToken(sessionRes.access_token);
      setAuthUser(sessionRes.user);
      setCitizens(sessionRes.citizens || []);
      const role: DemoRole = sessionRes.user.role === "csc_operator" ? "csc_operator" : "citizen";
      if (role === "csc_operator") {
        const dash = await api.getCSCDashboard("csc_operator");
        setCscDashboard(dash);
      }
      if (sessionRes.citizen) {
        await hydrateCitizenWorkspace(sessionRes.citizen, role);
      }
      setTab(role === "csc_operator" ? "kiosk" : "assistant");
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : "Invalid OTP");
    } finally {
      setAuthBusy(false);
    }
  };

  const handleLogout = async () => {
    stopSpeech();
    if (typeof window !== "undefined") {
      window.postMessage({ type: "JANSAHAYAK_CLEAR_PLAN" }, window.location.origin);
    }
    await api.logout();
    setAuthUser(null);
    setActiveCitizen(null);
    setOtpSent(false);
    setOtpInput("");
    setChallengeId("");
    setDevOtpHint("");
    setConversationId("");
    setMessages([]);
    setModalOpen(false);
    setActiveApp(null);
  };

  // ---------- Voice + Text Conversational Send ----------
  const sendConversationalMessage = async (rawText: string) => {
    const trimmed = rawText.trim();
    if (!trimmed || !activeCitizen || voiceLoading) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";

    const userMsg: ChatTurn = {
      id: `u-${Date.now()}`,
      role: "user",
      text: trimmed,
    };
    setMessages((prev) => [...prev, userMsg]);
    setInputMessage("");
    setVoiceLoading(true);
    setGlobalError("");

    try {
      const res = await api.voiceTurn(role, {
        citizen_id: activeCitizen.id,
        conversation_id: conversationId || undefined,
        transcript: trimmed,
        language: voiceLang,
      });
      setConversationId(res.conversation_id);

      const replyText = res.reply_localized || res.reply_en || res.reply_hi;
      const aiMsgId = `a-${Date.now()}`;
      const aiMsg: ChatTurn = {
        id: aiMsgId,
        role: "assistant",
        text: replyText,
        englishGloss:
          res.reply_en && res.reply_en !== replyText && !voiceLang.startsWith("en")
            ? res.reply_en
            : undefined,
        speechText: res.speech_text || replyText,
        langCode: res.language || voiceLang,
        intent: res.intent,
        matchedSchemes: res.matched_schemes || [],
        missingDocs: res.missing_document_prompts || [],
        followUpQuestions: res.follow_up_questions || [],
      };
      setMessages((prev) => [...prev, aiMsg]);

      if (autoSpeak) {
        playSpeech(aiMsgId, aiMsg.speechText || aiMsg.text, aiMsg.langCode);
      }

      if (res.application_draft) {
        await refreshActiveCitizen();
      }
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Could not reach assistant");
    } finally {
      setVoiceLoading(false);
    }
  };

  const toggleVoiceCapture = async () => {
    if (recordingAudio && mediaRecorderRef.current) {
      mediaRecorderRef.current.stop();
      setRecordingAudio(false);
      return;
    }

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

    if (SR) {
      try {
        stopSpeech();
        setListening(true);
        const rec = new SR();
        rec.lang = voiceLang;
        rec.interimResults = false;
        rec.onresult = (ev) => {
          const text = ev.results?.[0]?.[0]?.transcript || "";
          if (text) {
            void sendConversationalMessage(text);
          }
        };
        rec.onerror = () => setListening(false);
        rec.onend = () => setListening(false);
        rec.start();
        return;
      } catch {
        setListening(false);
      }
    }

    // Fallback: record audio and send directly to /api/v1/voice/turn-audio
    if (typeof navigator !== "undefined" && navigator.mediaDevices?.getUserMedia && activeCitizen) {
      try {
        stopSpeech();
        const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
        const mr = new MediaRecorder(stream);
        audioChunksRef.current = [];
        mr.ondataavailable = (ev) => {
          if (ev.data.size > 0) audioChunksRef.current.push(ev.data);
        };
        mr.onstop = async () => {
          stream.getTracks().forEach((t) => t.stop());
          const blob = new Blob(audioChunksRef.current, { type: "audio/webm" });
          const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
          setVoiceLoading(true);
          try {
            const res = await api.voiceTurnAudio(role, activeCitizen.id, blob, voiceLang, conversationId);
            setConversationId(res.conversation_id);
            if (res.transcribed_text) {
              setMessages((prev) => [
                ...prev,
                { id: `u-${Date.now()}`, role: "user", text: res.transcribed_text! },
              ]);
            }
            const replyText = res.reply_localized || res.reply_en || res.reply_hi;
            const aiMsgId = `a-${Date.now()}`;
            setMessages((prev) => [
              ...prev,
              {
                id: aiMsgId,
                role: "assistant",
                text: replyText,
                speechText: res.speech_text || replyText,
                langCode: res.language || voiceLang,
                matchedSchemes: res.matched_schemes || [],
                missingDocs: res.missing_document_prompts || [],
              },
            ]);
            if (autoSpeak) playSpeech(aiMsgId, res.speech_text || replyText, res.language || voiceLang);
          } catch (err) {
            setGlobalError(err instanceof Error ? err.message : "Voice upload failed");
          } finally {
            setVoiceLoading(false);
          }
        };
        mediaRecorderRef.current = mr;
        mr.start();
        setRecordingAudio(true);
      } catch {
        setGlobalError(isHi ? "माइक उपलब्ध नहीं है — कृपया लिखकर पूछें।" : "Microphone permission unavailable — please type below.");
      }
    }
  };

  // ---------- Document Upload / Verify / Delete ----------
  const triggerDocUpload = (
    docType: string,
    source: "camera" | "gallery" | "pdf",
    opts: { continueChat?: boolean; refreshModal?: boolean } = {}
  ) => {
    activeUploadTarget.current = {
      docType: toCanonicalDocType(docType),
      continueChat: opts.continueChat,
      refreshModal: opts.refreshModal,
    };
    if (!hiddenFileInput.current) return;
    if (source === "camera") {
      hiddenFileInput.current.accept = "image/*";
      hiddenFileInput.current.setAttribute("capture", "environment");
    } else if (source === "gallery") {
      hiddenFileInput.current.accept = "image/*";
      hiddenFileInput.current.removeAttribute("capture");
    } else {
      hiddenFileInput.current.accept = ".pdf,application/pdf,.txt,image/*";
      hiddenFileInput.current.removeAttribute("capture");
    }
    hiddenFileInput.current.value = "";
    hiddenFileInput.current.click();
  };

  const handleFileChosen = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    const target = activeUploadTarget.current;
    if (!file || !target || !activeCitizen) return;

    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setDocUploadingType(target.docType);
    setGlobalError("");
    setVaultNotice("");

    try {
      const res = await api.uploadDocument(role, activeCitizen.id, file, target.docType, false);
      await refreshActiveCitizen();
      setVaultNotice(
        isHi
          ? `✓ ${docLabelForType(res.document.doc_type, true)} अपलोड और स्कैन हो गया!`
          : `✓ ${docLabelForType(res.document.doc_type, false)} scanned & saved to Vault.`
      );
      if (target.continueChat) {
        await sendConversationalMessage(
          isHi
            ? `मैंने ${docLabelForType(res.document.doc_type, true)} अपलोड कर दिया है, अब आगे जांचें`
            : `I uploaded ${docLabelForType(res.document.doc_type, false)}, please continue checking eligibility`
        );
      }
      if (target.refreshModal && selectedSchemeInfo) {
        await openAutofillSheet(selectedSchemeInfo);
      }
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Upload failed");
    } finally {
      setDocUploadingType(null);
    }
  };

  const handleVerifyDocument = async (docId: string) => {
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    try {
      await api.verifyDocument(role, docId, true);
      await refreshActiveCitizen();
      setVaultNotice(isHi ? "✓ दस्तावेज़ सत्यापित हो गया" : "✓ Document verified");
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Verification failed");
    }
  };

  const handleDeleteDocument = async (docId: string) => {
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    try {
      await api.deleteDocument(role, docId);
      await refreshActiveCitizen();
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Delete failed");
    }
  };

  const fillDemoDocsOnBackend = async () => {
    if (!activeCitizen) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setDocUploadingType("demo_batch");
    setGlobalError("");
    try {
      const holderName = profile.name.trim() || activeCitizen.full_name || "Ramesh Patel";
      const samples = [
        {
          docType: "aadhaar",
          name: "demo_aadhaar.txt",
          content: `UIDAI Aadhaar\nName: ${holderName}\nDOB: ${profile.dob || "1998-05-14"}\nGender: ${profile.gender === "female" ? "Female" : "Male"}\nAadhaar: 4281 9910 4821\nDistrict: ${profile.village || "Sehore"} Madhya Pradesh`,
        },
        {
          docType: "bank_passbook",
          name: "demo_passbook.txt",
          content: `State Bank of India Passbook\nName: ${holderName}\nAccount Number: 30981234567\nIFSC: SBIN0004321`,
        },
        {
          docType: "income_certificate",
          name: "demo_income.txt",
          content: `Income Certificate\nName: ${holderName}\nAnnual Income: ${profile.income || "72000"}`,
        },
        {
          docType: "caste_certificate",
          name: "demo_caste.txt",
          content: `Caste Certificate\nName: ${holderName}\nCategory: ${profile.category || "OBC"}`,
        },
        {
          docType: "land_record",
          name: "demo_land.txt",
          content: `Khatauni 7/12 Land Record\nName: ${holderName}\nKhasra No: 142/2\nDistrict: ${profile.village || "Sehore"}`,
        },
      ];
      await Promise.all(
        samples.map((s) =>
          api.uploadDocument(role, activeCitizen.id, new File([s.content], s.name, { type: "text/plain" }), s.docType, true)
        )
      );
      await refreshActiveCitizen();
      setVaultNotice(isHi ? "✨ 5 सत्यापित दस्तावेज़ वॉल्ट में जुड़ गए!" : "✨ 5 verified documents added to your Vault!");
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Demo load failed");
    } finally {
      setDocUploadingType(null);
    }
  };

  const handleSaveProfile = async () => {
    if (!activeCitizen) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setProfileSaving(true);
    setGlobalError("");
    try {
      const res = await api.updateCitizen(role, activeCitizen.id, profileToBackendPatch(profile, voiceLang));
      setActiveCitizen(res.citizen);
      setEditingProfile(false);
      setVaultNotice(isHi ? "✓ प्रोफ़ाइल सहेजी गई" : "✓ Profile saved");
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Could not save profile");
    } finally {
      setProfileSaving(false);
    }
  };

  // ---------- Schemes Search + Category Filtering ----------
  useEffect(() => {
    if (tab !== "schemes" || !activeCitizen) return;
    const q = searchQuery.trim() || SCHEME_CATEGORIES.find((c) => c.id === activeCategory)?.kw || "";
    if (!q) {
      setRagChunks([]);
      return;
    }
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    const t = setTimeout(() => {
      api.searchRAG(role, q, activeCitizen.id, 10)
        .then((r) => setRagChunks(r.chunks || []))
        .catch(() => {});
    }, 280);
    return () => clearTimeout(t);
  }, [tab, searchQuery, activeCategory, activeCitizen, authUser?.role]);

  const filteredSchemes = useMemo(() => {
    if (allSchemes.length === 0) return [];
    const bySlug = new Map(allSchemes.map((s) => [s.slug, s]));
    const catKw = SCHEME_CATEGORIES.find((c) => c.id === activeCategory)?.kw || "";
    const effectiveQ = `${searchQuery} ${catKw}`.trim().toLowerCase();

    if (!effectiveQ) {
      return rankSchemes(allSchemes, "farmer women education health loan", [], profile, 16);
    }

    const out: MySchemeRecord[] = [];
    const seen = new Set<string>();
    for (const ch of ragChunks) {
      const rec = bySlug.get(ch.scheme_slug);
      if (rec && !seen.has(rec.slug)) {
        seen.add(rec.slug);
        out.push(rec);
      }
    }
    const tokens = effectiveQ.split(/\s+/).filter((t) => t.length > 1);
    for (const s of allSchemes) {
      if (seen.has(s.slug)) continue;
      const hay = `${s.name} ${s.tags} ${s.authority} ${s.benefits}`.toLowerCase();
      if (tokens.some((tok) => hay.includes(tok))) {
        seen.add(s.slug);
        out.push(s);
        if (out.length >= 20) break;
      }
    }
    return out;
  }, [allSchemes, searchQuery, activeCategory, ragChunks, profile]);

  // ---------- Application Autofill Modal ----------
  const syncAppIntoEditable = (app: Application) => {
    const formStrings: Record<string, string> = {};
    for (const [k, v] of Object.entries(app.form_data || {})) {
      formStrings[k] = v === null || v === undefined ? "" : String(v);
    }
    for (const mk of app.missing_required_fields || []) {
      if (!(mk in formStrings)) {
        formStrings[mk] = isBooleanFieldKey(mk) ? "false" : "";
      }
    }
    setEditableFormData(formStrings);
  };

  const openAutofillSheet = async (info: { name: string; slug: string; authority: string; url: string }) => {
    if (!activeCitizen) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setSelectedSchemeInfo(info);
    setModalOpen(true);
    setAutofillBusy(true);
    setSubmitAckMediumRisk(false);
    setPortalSessionPlan(null);
    setPortalConsent(false);
    setFinalReviewApproved(false);
    setExternalAckRef("");
    setExternalAckText("");
    setPortalNotice("");
    setGlobalError("");

    try {
      const [res, reg] = await Promise.all([
        api.autofillApplication(role, activeCitizen.id, info.slug, conversationId || undefined),
        api.getPortalRegistry(info.slug).catch(() => null),
      ]);
      setActiveApp(res.application);
      syncAppIntoEditable(res.application);
      setPortalEntry(reg?.entry || null);
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Could not auto-fill application");
    } finally {
      setAutofillBusy(false);
    }
  };

  const openExistingApplication = async (app: Application) => {
    setSelectedSchemeInfo({
      name: isHi ? app.scheme_name_hi || app.scheme_name_en || app.scheme_slug : app.scheme_name_en || app.scheme_slug,
      slug: app.scheme_slug,
      authority: "Government of India / State Portal",
      url: `https://www.myscheme.gov.in/schemes/${app.scheme_slug}`,
    });
    setActiveApp(app);
    syncAppIntoEditable(app);
    setPortalSessionPlan(null);
    setPortalConsent(false);
    setFinalReviewApproved(false);
    setExternalAckRef(app.external_ref || "");
    setExternalAckText("");
    setPortalNotice("");
    setModalOpen(true);
    const reg = await api.getPortalRegistry(app.scheme_slug).catch(() => null);
    setPortalEntry(reg?.entry || null);
  };

  const buildFormDataPayload = () => {
    const payload: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(editableFormData)) {
      if (isBooleanFieldKey(k)) {
        payload[k] = v === "true";
      } else if (k.includes("income") || k.includes("hectares") || k.includes("count") || k === "age") {
        const num = Number(v);
        payload[k] = v.trim() !== "" && Number.isFinite(num) ? num : v;
      } else {
        payload[k] = v;
      }
    }
    return payload;
  };

  const handleSaveAppEdits = async () => {
    if (!activeApp) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setAutofillBusy(true);
    setGlobalError("");
    try {
      const res = await api.updateApplication(role, activeApp.id, buildFormDataPayload());
      setActiveApp(res.application);
      syncAppIntoEditable(res.application);
      return res.application;
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Save failed");
      throw err;
    } finally {
      setAutofillBusy(false);
    }
  };

  const handleSubmitApp = async () => {
    if (!activeApp) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setSubmittingApp(true);
    setGlobalError("");
    try {
      const saved = await handleSaveAppEdits();
      const targetId = saved?.id || activeApp.id;
      const res = await api.submitApplication(role, targetId, submitAckMediumRisk);
      setActiveApp(res.application);
      await refreshActiveCitizen();
      if (autoSpeak && res.application.tracking_ref) {
        const msg = isHi
          ? `आपका स्थानीय आवेदन पैकेट तैयार है। संदर्भ संख्या ${res.application.tracking_ref} है। इसे आधिकारिक सरकारी पोर्टल पर जमा करना अभी शेष है।`
          : `Local application packet prepared! Packet reference is ${res.application.tracking_ref}. Please proceed to the Official Portal Assistant to file on the government website.`;
        playSpeech("submit-confirm", msg, voiceLang);
      }
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Submit failed");
    } finally {
      setSubmittingApp(false);
    }
  };

  const handlePreparePortalAssist = async (overrideUrl?: string) => {
    if (!activeApp) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setPortalBusy(true);
    setGlobalError("");
    setPortalNotice("");
    try {
      if (activeApp.status !== "submitted") {
        await handleSaveAppEdits();
      }
      const res = await api.preparePortalSession(role, activeApp.id, {
        portal_consent: portalConsent,
        rural_urban: "Rural",
        acknowledge_medium_risks: submitAckMediumRisk || activeApp.risk_level !== "MEDIUM",
      });
      setActiveApp(res.application);
      setPortalSessionPlan(res.session_plan);
      setPortalEntry(res.registry_entry);
      const isSimLaunch = Boolean(overrideUrl);
      const targetPortalUrl =
        overrideUrl ||
        res.registry_entry?.application_url ||
        res.registry_entry?.official_portal_url ||
        selectedSchemeInfo?.url ||
        "https://pmkisan.gov.in/RegistrationFormupdated.aspx";

      if (typeof window !== "undefined") {
        // Race-free handoff: wait briefly for JANSAHAYAK_HANDOFF_ACK before opening portal tab
        await new Promise<void>((resolve) => {
          let settled = false;
          const finish = () => {
            if (settled) return;
            settled = true;
            window.removeEventListener("message", onAck);
            resolve();
          };
          const onAck = (ev: MessageEvent) => {
            if (ev.source === window && ev.origin === window.location.origin && ev.data?.type === "JANSAHAYAK_HANDOFF_ACK") {
              finish();
            }
          };
          window.addEventListener("message", onAck);
          window.postMessage(
            { type: "JANSAHAYAK_HANDOFF_PLAN", plan: res.session_plan },
            window.location.origin
          );
          setTimeout(finish, 350);
        });
        window.open(targetPortalUrl, "_blank", "noopener,noreferrer");
      }

      setPortalNotice(
        isSimLaunch
          ? isHi
            ? "लोकल PM-KISAN Stage 2 सिमुलेशन टैब खुल गया है — Co-Pilot विजेट में 'Authorize & Fill' दबाकर लाइव फॉर्म भरना देखें।"
            : "Local PM-KISAN Stage 2 Simulation tab opened & Extension notified! Click 'Authorize & Fill' in the Co-Pilot widget to watch guided autofill."
          : extensionConnected
            ? isHi
              ? "आधिकारिक पोर्टल खुल गया है और JanSahayak Co-Pilot एक्सटेंशन तैयार है — बिना JSON कॉपी किए फॉर्म भरें।"
              : "Official PM-KISAN page opened & Extension notified! Authorize field population directly in the Co-Pilot widget on the portal tab."
            : isHi
              ? "आधिकारिक पोर्टल खुल गया है। क्रोम एक्सटेंशन लोड होने पर यह स्वतः डेटा ले लेगा, या नीचे Advanced विकल्प से JSON उपयोग करें।"
              : "Official portal opened. Load the JanSahayak Chrome Extension to auto-populate safely without copying JSON (manual JSON fallback available under Advanced)."
      );
      await refreshActiveCitizen();
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Could not prepare portal session");
    } finally {
      setPortalBusy(false);
    }
  };

  const handleUpdatePortalStage = async (targetState: string, errorMessage?: string) => {
    if (!activeApp) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setPortalBusy(true);
    setGlobalError("");
    try {
      const res = await api.updatePortalSessionState(role, activeApp.id, targetState, errorMessage);
      setActiveApp(res.application);
      await refreshActiveCitizen();
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Portal state update failed");
    } finally {
      setPortalBusy(false);
    }
  };

  const handleConfirmOfficialSubmission = async () => {
    if (!activeApp) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setPortalBusy(true);
    setGlobalError("");
    try {
      const res = await api.confirmPortalSubmission(role, activeApp.id, {
        final_review_approved: finalReviewApproved,
        external_ref: externalAckRef.trim(),
        portal_name: portalEntry?.scheme_name_en || selectedSchemeInfo?.name || activeApp.scheme_slug,
        portal_url: portalEntry?.application_url || portalEntry?.official_portal_url || selectedSchemeInfo?.url,
        acknowledgement_text: externalAckText.trim() || `Confirmed on official portal (${externalAckRef.trim()})`,
        status_verification_source: ackVerificationSource,
      });
      setActiveApp(res.application);
      if (typeof window !== "undefined") {
        window.postMessage({ type: "JANSAHAYAK_CLEAR_PLAN" }, window.location.origin);
      }
      setPortalNotice(
        isHi
          ? `आधिकारिक सरकारी पावती संख्या ${res.application.external_ref} सफलतापूर्वक दर्ज हो गई!`
          : `Official government acknowledgement ${res.application.external_ref} verified & saved!`
      );
      await refreshActiveCitizen();
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Could not verify official acknowledgement");
    } finally {
      setPortalBusy(false);
    }
  };

  const handleDeleteCitizenData = async () => {
    if (!activeCitizen) return;
    const promptMsg = isHi
      ? `क्या आप वाकई ${activeCitizen.full_name} का सारा डेटा, दस्तावेज़ और आवेदन हमेशा के लिए हटाना चाहते हैं?`
      : `Permanently delete ${activeCitizen.full_name}'s profile, encrypted documents, conversations, and drafts?`;
    if (typeof window !== "undefined" && !window.confirm(promptMsg)) return;
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    setGlobalError("");
    try {
      await api.deleteCitizen(role, activeCitizen.id);
      if (typeof window !== "undefined") {
        window.postMessage({ type: "JANSAHAYAK_CLEAR_PLAN" }, window.location.origin);
      }
      setModalOpen(false);
      setActiveApp(null);
      setApplicationsHistory([]);
      if (role === "csc_operator") {
        const res = await api.listCitizens(role);
        setCitizens(res.citizens || []);
        if ((res.citizens || []).length > 0) {
          await hydrateCitizenWorkspace(res.citizens[0], role);
        } else {
          setActiveCitizen(null);
        }
      } else {
        await handleLogout();
      }
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Failed to delete citizen data");
    }
  };

  const handleDownloadPDF = async (appId: string, slug: string) => {
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    try {
      const blob = await api.downloadApplicationPDF(role, appId);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `jansahayak-${slug}.pdf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "PDF download failed");
    }
  };

  const handleConfigureGeminiKey = async () => {
    setAiModalError("");
    setAiSaving(true);
    const role: DemoRole = authUser?.role === "csc_operator" ? "csc_operator" : "citizen";
    try {
      const res = await api.configureAI(role, { gemini_api_key: geminiKeyInput.trim() });
      setAiStatus(res);
      setShowAIModal(false);
      setGeminiKeyInput("");
    } catch (err) {
      setAiModalError(err instanceof Error ? err.message : "Could not validate Gemini key");
    } finally {
      setAiSaving(false);
    }
  };

  const handleCreateCSCWalkIn = async () => {
    if (!newCitizenName.trim()) return;
    setGlobalError("");
    try {
      const res = await api.createCitizen("csc_operator", {
        full_name: newCitizenName.trim(),
        phone: newCitizenPhone.trim() ? `+91${newCitizenPhone.replace(/\D/g, "").slice(-10)}` : undefined,
        state_code: "MP",
        district: newCitizenDistrict.trim() || "Sehore",
        preferred_lang: voiceLang,
        consent_given: true,
      });
      setNewCitizenName("");
      setNewCitizenPhone("");
      setShowAddCitizen(false);
      await hydrateCitizenWorkspace(res.citizen, "csc_operator");
      const dash = await api.getCSCDashboard("csc_operator");
      setCscDashboard(dash);
      setTab("assistant");
    } catch (err) {
      setGlobalError(err instanceof Error ? err.message : "Failed to register citizen");
    }
  };

  const uploadedCount = Object.keys(uploadedDocs).length;
  const isOperator = authUser?.role === "csc_operator";

  // ===================== RENDER: AUTHENTICATED OTP LOGIN =====================
  if (!authUser) {
    return (
      <main className="mobile-stage">
        <div className="phone-shell">
          <div id="firebase-recaptcha-container" style={{ display: "none" }} />
          <section className="app-screen" style={{ justifyContent: "space-between" }}>
            <header className="top-header">
              <div className="brand-pill">
                <span className="leaf-badge"><LeafLogo size={22} /></span>
                <div>
                  <div style={{ fontSize: "1.35rem", fontWeight: 800, color: "#4A2C12", lineHeight: 1.1 }}>JanSahayak</div>
                  <div style={{ fontSize: "0.74rem", fontWeight: 700, color: "#2C6B43" }}>
                    {isHi ? "सरकारी योजनाओं का वॉयस सहायक" : "Voice Copilot for Welfare Schemes"}
                  </div>
                </div>
              </div>
              <div className="lang-toggle" style={{ margin: 0 }}>
                <button type="button" className={lang === "hi" ? "active" : ""} onClick={() => setVoiceLang("hi-IN")}>हिन्दी</button>
                <button type="button" className={lang === "en" ? "active" : ""} onClick={() => setVoiceLang("en-IN")}>EN</button>
              </div>
            </header>

            <div className="mic-hero-wrap" style={{ margin: "8px 0" }}>
              <div className="mic-orb" style={{ width: 84, height: 84, cursor: "default" }}>
                <CuteMicIcon size={46} />
              </div>
              <h1 style={{ margin: "10px 0 4px", fontSize: "1.55rem", fontWeight: 800, color: "#4A2C12" }}>
                {isHi ? "मोबाइल OTP से लॉगिन करें" : "Sign in with Mobile OTP"}
              </h1>
              <p style={{ margin: 0, fontSize: "0.86rem", color: "#755336", fontWeight: 600 }}>
                {isHi
                  ? "अपने दस्तावेज़ सहेजें, बोलकर योजनाएं पूछें और 1 क्लिक में आवेदन भरें"
                  : "Speak naturally in your language, verify eligibility & auto-fill official forms"}
              </p>
            </div>

            {sessionBooting ? (
              <div style={{ textAlign: "center", padding: 30, fontWeight: 700, color: "#755336" }}>
                {isHi ? "सत्र की जांच हो रही है..." : "Restoring session..."}
              </div>
            ) : (
              <div className="autofill-box" style={{ display: "flex", flexDirection: "column", gap: 11 }}>
                <div className="role-pill-bar">
                  <button
                    type="button"
                    className={loginRole === "citizen" ? "active" : ""}
                    onClick={() => {
                      setLoginRole("citizen");
                      setOtpSent(false);
                      setAuthError("");
                    }}
                  >
                    👤 {isHi ? "नागरिक (Citizen)" : "Citizen"}
                  </button>
                  <button
                    type="button"
                    className={loginRole === "csc_operator" ? "active" : ""}
                    onClick={() => {
                      setLoginRole("csc_operator");
                      setPhoneInput("9999999999");
                      setOtpSent(false);
                      setAuthError("");
                    }}
                  >
                    🏢 {isHi ? "CSC कियोस्क" : "CSC Kiosk"}
                  </button>
                </div>

                <div>
                  <label className="warm-label" htmlFor="login-phone">
                    {isHi ? "मोबाइल नंबर (+91)" : "Mobile Number (+91)"}
                  </label>
                  <input
                    id="login-phone"
                    className="warm-input"
                    type="tel"
                    maxLength={10}
                    value={phoneInput}
                    onChange={(e) => {
                      setPhoneInput(e.target.value.replace(/\D/g, ""));
                      setOtpSent(false);
                      setOtpInput("");
                      setDevOtpHint("");
                    }}
                    placeholder="9826012345"
                  />
                </div>

                {loginRole === "citizen" && (
                  <div>
                    <label className="warm-label" htmlFor="login-name">
                      {isHi ? "आपका नाम (नए उपयोगकर्ता के लिए)" : "Full Name (optional for new user)"}
                    </label>
                    <input
                      id="login-name"
                      className="warm-input"
                      type="text"
                      value={nameInput}
                      onChange={(e) => setNameInput(e.target.value)}
                      placeholder={isHi ? "जैसे: आशा शर्मा" : "e.g. Asha Sharma"}
                    />
                  </div>
                )}

                {otpSent && (
                  <>
                    {devOtpHint && (
                      <div className="otp-dev-banner">
                        <span>🔐 OTP: <strong>{devOtpHint}</strong></span>
                        <button type="button" className="tts-mini-btn active" onClick={() => setOtpInput(devOtpHint)}>
                          {isHi ? "भरें" : "Use OTP"}
                        </button>
                      </div>
                    )}
                    <div>
                      <label className="warm-label" htmlFor="login-otp">
                        {isHi ? "6-अंकों का OTP दर्ज करें" : "Enter 6-Digit OTP"}
                      </label>
                      <input
                        id="login-otp"
                        className="warm-input"
                        type="text"
                        maxLength={6}
                        value={otpInput}
                        onChange={(e) => setOtpInput(e.target.value.replace(/\D/g, ""))}
                        placeholder="XXXXXX"
                      />
                    </div>
                  </>
                )}

                {authError && <div className="error-banner">{authError}</div>}

                {!otpSent ? (
                  <button
                    type="button"
                    className="cta-pill coral"
                    disabled={authBusy}
                    style={{ width: "100%", padding: "12px 18px" }}
                    onClick={handleSendOTP}
                  >
                    {authBusy ? (isHi ? "OTP भेजा जा रहा है..." : "Sending OTP...") : (isHi ? "OTP भेजें →" : "Send OTP →")}
                  </button>
                ) : (
                  <div style={{ display: "flex", gap: 8 }}>
                    <button
                      type="button"
                      className="doc-action-chip"
                      style={{ flex: "0 0 auto", padding: "10px 14px" }}
                      onClick={() => {
                        setOtpSent(false);
                        setOtpInput("");
                      }}
                    >
                      ↺ {isHi ? "बदलें" : "Back"}
                    </button>
                    <button
                      type="button"
                      className="cta-pill green"
                      disabled={authBusy}
                      style={{ flex: 1, padding: "12px 16px" }}
                      onClick={handleVerifyOTP}
                    >
                      {authBusy ? (isHi ? "सत्यापित हो रहा है..." : "Verifying...") : (isHi ? "लॉगिन करें ✓" : "Verify & Continue ✓")}
                    </button>
                  </div>
                )}

                <div style={{ display: "flex", gap: 6, justifyContent: "center", paddingTop: 4 }}>
                  <button
                    type="button"
                    className="tag-chip"
                    style={{ cursor: "pointer", border: "none" }}
                    onClick={() => {
                      setLoginRole("citizen");
                      setPhoneInput("9826012345");
                      setOtpSent(false);
                    }}
                  >
                    {isHi ? "डेमो किसान: 9826012345" : "Demo Citizen: 9826012345"}
                  </button>
                  <button
                    type="button"
                    className="tag-chip"
                    style={{ cursor: "pointer", border: "none" }}
                    onClick={() => {
                      setLoginRole("csc_operator");
                      setPhoneInput("9999999999");
                      setOtpSent(false);
                    }}
                  >
                    {isHi ? "डेमो CSC: 9999999999" : "Demo CSC: 9999999999"}
                  </button>
                </div>
              </div>
            )}

            <footer style={{ textAlign: "center", fontSize: "0.75rem", fontWeight: 700, color: "#755336" }}>
              🛡️ {isHi ? "2,066+ MyScheme योजनाएं • सुरक्षित वॉल्ट" : "2,066+ MyScheme Programs • Encrypted Vault"}
            </footer>
          </section>
        </div>
      </main>
    );
  }

  // ===================== RENDER: MAIN COHESIVE WORKSPACE =====================
  return (
    <main className="mobile-stage">
      <div className="phone-shell">
        <input ref={hiddenFileInput} type="file" onChange={handleFileChosen} style={{ display: "none" }} />

        {/* Persistent Workspace Header */}
        <header className="workspace-header">
          <div className="brand-pill" style={{ minWidth: 0 }}>
            <span className="leaf-badge" style={{ width: 34, height: 34, flexShrink: 0 }}><LeafLogo size={18} /></span>
            <div style={{ minWidth: 0 }}>
              <div style={{ fontSize: "0.95rem", fontWeight: 800, color: "#4A2C12", whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>
                {activeCitizen ? activeCitizen.full_name : "JanSahayak"}
              </div>
              <div style={{ display: "flex", gap: 4, alignItems: "center" }}>
                <button
                  type="button"
                  className={`ai-pill ${aiStatus?.is_generative ? "live" : ""}`}
                  onClick={() => aiStatus?.can_configure_in_ui && setShowAIModal(true)}
                  title="AI Engine Status"
                >
                  {aiStatus?.is_generative ? "✨ Gemini Live" : "⚡ Local RAG • Connect Gemini"}
                </button>
              </div>
            </div>
          </div>

          <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
            <select
              className="warm-select"
              style={{ width: "auto", padding: "5px 8px", fontSize: "0.75rem", borderRadius: 999 }}
              value={voiceLang}
              onChange={(e) => setVoiceLang(e.target.value)}
              aria-label="Language"
            >
              {(languages.length > 0 ? languages.map((l) => ({ code: l.code, label: l.native_name })) : QUICK_LANGUAGES).map((l) => (
                <option key={l.code} value={l.code}>{l.label}</option>
              ))}
            </select>
            <button
              type="button"
              className={`tts-mini-btn ${autoSpeak ? "active" : ""}`}
              onClick={() => {
                const next = !autoSpeak;
                setAutoSpeak(next);
                if (!next) stopSpeech();
              }}
              title="Toggle Auto-Speak"
            >
              {autoSpeak ? "🔊" : "🔇"}
            </button>
            {activeCitizen && (
              <button
                type="button"
                className="tts-mini-btn"
                onClick={() => void handleDeleteCitizenData()}
                title={isHi ? "मेरा डेटा हटाएं" : "Delete My Data (Privacy)"}
              >
                🗑
              </button>
            )}
            <button type="button" className="tts-mini-btn" onClick={handleLogout} title="Logout">
              🚪
            </button>
          </div>
        </header>

        {/* Active TTS Banner whenever voice is speaking or paused */}
        {ttsState !== "idle" && (
          <div className="tts-bar" style={{ borderRadius: 0, borderLeft: "none", borderRight: "none" }}>
            <span>🎙️ {ttsState === "playing" ? (isHi ? "बोल रहा हूँ..." : "Speaking...") : (isHi ? "रुका हुआ है" : "Voice Paused")}</span>
            <div style={{ display: "flex", gap: 6 }}>
              {ttsState === "playing" ? (
                <button type="button" className="tts-mini-btn" onClick={() => { window.speechSynthesis.pause(); setTtsState("paused"); }}>
                  ⏸ Pause
                </button>
              ) : (
                <button type="button" className="tts-mini-btn active" onClick={() => { window.speechSynthesis.resume(); setTtsState("playing"); }}>
                  ▶ Resume
                </button>
              )}
              <button type="button" className="tts-mini-btn" onClick={stopSpeech}>⏹ Stop</button>
            </div>
          </div>
        )}

        {voiceNotice && (
          <div style={{ background: "#FFFBEB", borderBottom: "1px solid #FDE68A", padding: "5px 14px", fontSize: "0.72rem", fontWeight: 600, color: "#92400E", display: "flex", justifyContent: "space-between", alignItems: "center" }}>
            <span>🔊 {voiceNotice}</span>
            <button type="button" className="tts-mini-btn" onClick={() => setVoiceNotice("")}>✕</button>
          </div>
        )}

        {globalError && (
          <div className="error-banner" style={{ margin: "8px 14px 0", display: "flex", justifyContent: "space-between", alignItems: "center" }}>
            <span>{globalError}</span>
            <button type="button" className="tts-mini-btn" onClick={() => setGlobalError("")}>✕</button>
          </div>
        )}

        {/* ==================== TAB 1: VOICE ASSISTANT (DEFAULT HOME) ==================== */}
        {tab === "assistant" && (
          <>
            <div className="workspace-body">
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <span className="tag-chip ok">
                  📁 {uploadedCount} {isHi ? "दस्तावेज़ तैयार" : "Docs Ready"}
                </span>
                {messages.length > 1 && (
                  <button
                    type="button"
                    className="tts-mini-btn"
                    onClick={() => {
                      stopSpeech();
                      setConversationId("");
                      if (activeCitizen) seedGreeting(activeCitizen, voiceLang);
                    }}
                  >
                    ↺ {isHi ? "नई बातचीत" : "New Chat"}
                  </button>
                )}
              </div>

              <div className="chat-feed">
                {messages.map((m) => (
                  <div key={m.id} className={`msg-row ${m.role}`}>
                    <div className={`msg-bubble ${m.role}`}>
                      <div>{m.text}</div>
                      {m.englishGloss && (
                        <div style={{ fontSize: "0.78rem", color: "#755336", marginTop: 6, borderTop: "1px dashed #E7D5BE", paddingTop: 5 }}>
                          {m.englishGloss}
                        </div>
                      )}
                      {m.role === "assistant" && (
                        <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 6 }}>
                          <button
                            type="button"
                            className={`tts-mini-btn ${ttsMsgId === m.id && ttsState === "playing" ? "active" : ""}`}
                            onClick={() => togglePlayPauseMsg(m.id, m.speechText || m.text, m.langCode)}
                          >
                            {ttsMsgId === m.id && ttsState === "playing"
                              ? "⏸ Pause"
                              : ttsMsgId === m.id && ttsState === "paused"
                                ? "▶ Resume"
                                : "🔊 Listen"}
                          </button>
                        </div>
                      )}
                    </div>

                    {/* Inline Missing Document Upload Prompt inside Chat */}
                    {(m.missingDocs || []).map((mp) => (
                      <div key={`${mp.scheme_slug}-${mp.doc_type}`} className="warn-banner high" style={{ width: "100%", marginTop: 6 }}>
                        <div style={{ marginBottom: 6 }}>
                          📄 <strong>{mp.label_localized || mp.label_en}</strong> — {mp.reason_localized || mp.reason_en}
                        </div>
                        <div style={{ display: "flex", gap: 6 }}>
                          <button
                            type="button"
                            className="doc-action-chip"
                            onClick={() => triggerDocUpload(mp.doc_type, "camera", { continueChat: true })}
                          >
                            📷 {isHi ? "फोटो लें" : "Take Photo"}
                          </button>
                          <button
                            type="button"
                            className="doc-action-chip"
                            onClick={() => triggerDocUpload(mp.doc_type, "pdf", { continueChat: true })}
                          >
                            📤 {isHi ? "फ़ाइल अपलोड" : "Upload File"}
                          </button>
                        </div>
                      </div>
                    ))}

                    {/* Clean Scheme Match Cards right inside Conversation */}
                    {(m.matchedSchemes || []).map((ms, idx) => {
                      const tone = idx % 2 === 0 ? "sage" : "peach";
                      const satDocs = ms.satisfied_docs_from_vault || [];
                      const missDocs = ms.missing_docs || [];
                      const cites = ms.citations || [];
                      const totalReqs = satDocs.length + missDocs.length;
                      const verdictLabel =
                        ms.verdict === "ELIGIBLE"
                          ? isHi ? "✓ प्रारंभिक पात्रता मेल" : "✓ Preliminary Match"
                          : ms.verdict === "INELIGIBLE"
                            ? isHi ? "✕ अपात्र (नियम जांच)" : "✕ Ineligible (Rule Check)"
                            : ms.verdict === "NEEDS_INFO"
                              ? isHi ? "❓ जानकारी आवश्यक" : "❓ Profile Info Needed"
                              : isHi ? "⚠ दस्तावेज़ बाकी" : "⚠ Docs Needed";
                      return (
                        <div
                          key={`${m.id}-${ms.slug}`}
                          className={`scheme-quick-card ${tone}`}
                          style={{ width: "100%", marginTop: 6, flexDirection: "column", alignItems: "stretch", gap: 6, cursor: "default" }}
                        >
                          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 6, flexWrap: "wrap" }}>
                            <strong style={{ fontSize: "0.95rem", color: "#4A2C12" }}>
                              {isHi ? ms.name_hi || ms.name_en : ms.name_en}
                            </strong>
                            <div style={{ display: "flex", gap: 4, flexWrap: "wrap" }}>
                              <span className={`tag-chip ${ms.verdict === "INELIGIBLE" ? "miss" : "ok"}`}>
                                {verdictLabel}
                              </span>
                              <span className={`tag-chip ${missDocs.length === 0 ? "ok" : "miss"}`}>
                                {satDocs.length}/{Math.max(1, totalReqs)} {isHi ? "दस्तावेज़" : "Docs"}
                              </span>
                            </div>
                          </div>
                          <div style={{ fontSize: "0.8rem", fontWeight: 600, color: "#4A2C12" }}>
                            {isHi ? ms.benefit_summary_hi || ms.benefit_summary_en : ms.benefit_summary_en}
                          </div>
                          {cites.length > 0 && (
                            <details style={{ fontSize: "0.73rem", color: "#5D422B", background: "rgba(255,255,255,0.6)", borderRadius: 8, padding: "4px 8px" }}>
                              <summary style={{ cursor: "pointer", fontWeight: 700 }}>
                                📚 {isHi ? `आधिकारिक स्रोत (${cites.length})` : `Official Citations (${cites.length})`}
                              </summary>
                              <div style={{ display: "flex", flexDirection: "column", gap: 4, marginTop: 4 }}>
                                {cites.map((c, ci) => (
                                  <div key={`${c.chunk_id || ci}`} style={{ borderTop: "1px dashed #E7D5BE", paddingTop: 3 }}>
                                    <strong>{c.section || "MyScheme"}</strong> ({Math.round((c.similarity || 0) * 100)}%): {c.snippet}
                                  </div>
                                ))}
                              </div>
                            </details>
                          )}
                          <div style={{ fontSize: "0.69rem", color: "#755336", fontStyle: "italic" }}>
                            {isHi
                              ? "प्रारंभिक मार्गदर्शन — अंतिम पात्रता आधिकारिक पोर्टल द्वारा निर्धारित होती है।"
                              : "Preliminary guidance only — official government portal verifies final eligibility."}
                          </div>
                          <button
                            type="button"
                            className="cta-pill coral"
                            style={{ width: "100%", padding: "8px 14px", fontSize: "0.85rem" }}
                            onClick={() =>
                              void openAutofillSheet({
                                name: isHi ? ms.name_hi || ms.name_en : ms.name_en,
                                slug: ms.slug,
                                authority: "Official Scheme",
                                url: `https://www.myscheme.gov.in/schemes/${ms.slug}`,
                              })
                            }
                          >
                            ✨ {isHi ? "फ़ॉर्म ऑटो-फ़िल करें" : "Auto-Fill Application →"}
                          </button>
                        </div>
                      );
                    })}

                    {/* Quick Follow-Up Clarification Choices */}
                    {m.role === "assistant" && (m.followUpQuestions || []).length > 0 && (
                      <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginTop: 6 }}>
                        {(m.followUpQuestions || []).slice(0, 2).map((fq) => (
                          <button
                            key={fq.field_key}
                            type="button"
                            className="doc-action-chip"
                            style={{ fontSize: "0.74rem", textAlign: "left" }}
                            onClick={() => setInputMessage(fq.question_localized || (isHi ? fq.question_hi : fq.question_en))}
                          >
                            💬 {fq.question_localized || (isHi ? fq.question_hi : fq.question_en)}
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                ))}

                {/* Helpful starter suggestions only before first user message */}
                {messages.length <= 1 && (
                  <div style={{ display: "flex", flexDirection: "column", gap: 6, marginTop: 4 }}>
                    <div style={{ fontSize: "0.75rem", fontWeight: 800, color: "#755336" }}>
                      {isHi ? "बोलें या नीचे से चुनें:" : "Tap to ask or speak freely below:"}
                    </div>
                    {[
                      ...(languages.find((l) => l.code === voiceLang && !l.code.startsWith("hi") && !l.code.startsWith("en"))?.sample_prompt
                        ? [
                            {
                              hi: `🌐 ${languages.find((l) => l.code === voiceLang)?.native_name}: ${languages.find((l) => l.code === voiceLang)?.sample_prompt}`,
                              en: `🌐 ${languages.find((l) => l.code === voiceLang)?.native_name}: ${languages.find((l) => l.code === voiceLang)?.sample_prompt}`,
                              q: languages.find((l) => l.code === voiceLang)!.sample_prompt,
                            },
                          ]
                        : []),
                      {
                        hi: "🌾 मैं किसान हूँ, मेरे लिए कौन सी योजनाएं हैं?",
                        en: "🌾 Which farmer schemes am I eligible for?",
                        q: isHi ? "मैं किसान हूँ, मेरे लिए कौन सी योजनाएं हैं?" : "Which farmer schemes am I eligible for?",
                      },
                      {
                        hi: "⚖️ पीएम-किसान और आयुष्मान भारत की तुलना करें",
                        en: "⚖️ Compare PM-KISAN and Ayushman Bharat",
                        q: isHi ? "पीएम-किसान और आयुष्मान भारत की तुलना करें" : "Compare PM-KISAN and Ayushman Bharat",
                      },
                      {
                        hi: "🌾 पीएम-किसान का आवेदन भर दें",
                        en: "🌾 Apply for PM-KISAN using my Vault",
                        q: isHi ? "पीएम-किसान के लिए आवेदन कर दो" : "Apply for PM-KISAN",
                      },
                    ].map((s) => (
                      <button
                        key={s.en}
                        type="button"
                        className="doc-action-chip"
                        style={{ justifyContent: "flex-start", padding: "9px 12px", textAlign: "left" }}
                        onClick={() => void sendConversationalMessage(s.q)}
                      >
                        {isHi ? s.hi : s.en}
                      </button>
                    ))}
                  </div>
                )}

                {voiceLoading && (
                  <div className="msg-bubble assistant" style={{ alignSelf: "flex-start", opacity: 0.85 }}>
                    <span className="spinner-dot" /> {isHi ? "सोच रहा हूँ..." : "Thinking..."}
                  </div>
                )}
                <div ref={chatBottomRef} />
              </div>
            </div>

            {/* Always-Live Voice + Text Dock on EVERY turn (including Follow-ups!) */}
            <div className="voice-dock">
              <button
                type="button"
                className={`mic-fab ${listening || recordingAudio ? "active" : ""}`}
                onClick={toggleVoiceCapture}
                title={isHi ? "बोलने के लिए दबाएं" : "Tap to Speak"}
                aria-label="Speak"
              >
                <CuteMicIcon size={24} />
              </button>
              <input
                className="warm-input"
                style={{ padding: "10px 12px", fontSize: "0.9rem" }}
                value={inputMessage}
                onChange={(e) => setInputMessage(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && inputMessage.trim()) {
                    void sendConversationalMessage(inputMessage);
                  }
                }}
                placeholder={
                  listening || recordingAudio
                    ? isHi ? "सुन रहा हूँ... बोलिए" : "Listening... Speak now"
                    : isHi ? "बोलें या अपना जवाब लिखें..." : "Speak or type your answer..."
                }
              />
              <button
                type="button"
                className="cta-pill coral"
                style={{ padding: "10px 14px", fontSize: "0.85rem", flexShrink: 0 }}
                disabled={voiceLoading || !inputMessage.trim()}
                onClick={() => void sendConversationalMessage(inputMessage)}
              >
                {isHi ? "भेजें" : "Send"}
              </button>
            </div>
          </>
        )}

        {/* ==================== TAB 2: MY VAULT & PROFILE ==================== */}
        {tab === "vault" && (
          <div className="workspace-body">
            {/* Compact Profile Card with Expandable Editor */}
            <div className="doc-vault-item" style={{ background: "#FFF9EE" }}>
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <div>
                  <strong style={{ fontSize: "0.98rem" }}>{profile.name}</strong>
                  <div style={{ fontSize: "0.75rem", color: "#755336", fontWeight: 600 }}>
                    {profile.village || profile.state} • {profile.category} • ₹{Number(profile.income || 0).toLocaleString("en-IN")}/yr
                  </div>
                </div>
                <button
                  type="button"
                  className="tts-mini-btn"
                  onClick={() => setEditingProfile((v) => !v)}
                >
                  {editingProfile ? (isHi ? "बंद करें" : "Close") : `✏️ ${isHi ? "बदलें" : "Edit"}`}
                </button>
              </div>

              {editingProfile && (
                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8, paddingTop: 6 }}>
                  <div style={{ gridColumn: "1 / -1" }}>
                    <label className="warm-label">{isHi ? "पूरा नाम" : "Full Name"}</label>
                    <input className="warm-input" value={profile.name} onChange={(e) => setProfile({ ...profile, name: e.target.value })} />
                  </div>
                  <div>
                    <label className="warm-label">{isHi ? "वर्ग" : "Category"}</label>
                    <select className="warm-select" value={profile.category} onChange={(e) => setProfile({ ...profile, category: e.target.value as CitizenProfile["category"] })}>
                      <option value="General">General</option>
                      <option value="OBC">OBC</option>
                      <option value="SC">SC</option>
                      <option value="ST">ST</option>
                    </select>
                  </div>
                  <div>
                    <label className="warm-label">{isHi ? "सालाना आय (₹)" : "Annual Income (₹)"}</label>
                    <input className="warm-input" type="number" value={profile.income} onChange={(e) => setProfile({ ...profile, income: e.target.value })} />
                  </div>
                  <div>
                    <label className="warm-label">{isHi ? "राज्य" : "State"}</label>
                    <input className="warm-input" value={profile.state} onChange={(e) => setProfile({ ...profile, state: e.target.value })} />
                  </div>
                  <div>
                    <label className="warm-label">{isHi ? "जिला" : "District"}</label>
                    <input className="warm-input" value={profile.village} onChange={(e) => setProfile({ ...profile, village: e.target.value })} />
                  </div>
                  <div style={{ gridColumn: "1 / -1" }}>
                    <label className="warm-label">{isHi ? "बैंक खाता / IFSC" : "Bank A/C & IFSC"}</label>
                    <input className="warm-input" value={profile.bankAccount} onChange={(e) => setProfile({ ...profile, bankAccount: e.target.value })} />
                  </div>
                  <button
                    type="button"
                    className="cta-pill green"
                    style={{ gridColumn: "1 / -1", padding: "9px 14px", fontSize: "0.85rem" }}
                    disabled={profileSaving}
                    onClick={handleSaveProfile}
                  >
                    {profileSaving ? "Saving..." : (isHi ? "प्रोफ़ाइल सहेजें ✓" : "Save Profile ✓")}
                  </button>
                </div>
              )}
            </div>

            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <strong style={{ fontSize: "0.9rem" }}>
                {isHi ? "दस्तावेज़ वॉल्ट (एक बार अपलोड करें)" : "Document Vault (Upload Once)"}
              </strong>
              <button
                type="button"
                className="tts-mini-btn active"
                disabled={docUploadingType === "demo_batch"}
                onClick={fillDemoDocsOnBackend}
              >
                {docUploadingType === "demo_batch" ? "⏳ Scanning..." : (isHi ? "✨ डेमो दस्तावेज़ डालें" : "✨ Sample Docs")}
              </button>
            </div>

            {vaultNotice && (
              <div className="otp-dev-banner" style={{ background: "#EBF9F3", borderColor: "#22A06B", color: "#116241" }}>
                {vaultNotice}
              </div>
            )}

            {vaultWarnings.map((w, idx) => (
              <div key={`${w.code}-${idx}`} className={`warn-banner ${w.severity === "HIGH" ? "high" : ""}`}>
                ⚠ {isHi ? w.message_hi : w.message_en}
              </div>
            ))}

            {VAULT_DOCS.map((doc) => {
              const uploaded = uploadedDocs[doc.id];
              const backendDoc = vaultDocsList.find((d) => toCanonicalDocType(d.doc_type) === doc.id);
              const extractedPairs = Object.entries(uploaded?.extractedData || {}).filter(
                ([k, v]) => k !== "ocr_raw_text_preview" && v !== null && String(v).trim() !== ""
              );
              return (
                <div key={doc.id} className={`doc-vault-item ${uploaded ? "done" : ""}`}>
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                    <div>
                      <div style={{ fontWeight: 800, fontSize: "0.9rem" }}>
                        {isHi ? doc.hi : doc.en}{" "}
                        {!doc.optional && <span className="tag-chip" style={{ fontSize: "0.62rem" }}>{isHi ? "मुख्य" : "Core"}</span>}
                      </div>
                      <div style={{ fontSize: "0.72rem", color: "#755336", fontWeight: 600 }}>
                        {docUploadingType === doc.id
                          ? "⏳ Running OCR..."
                          : uploaded
                            ? `✓ ${uploaded.fileName}`
                            : doc.requiredFor}
                      </div>
                    </div>
                    {uploaded && (
                      <span className={`tag-chip ${uploaded.verified ? "ok" : ""}`}>
                        {uploaded.verified ? (isHi ? "सत्यापित ✓" : "Verified ✓") : (isHi ? "जांचें" : "Verify")}
                      </span>
                    )}
                  </div>

                  {extractedPairs.length > 0 && (
                    <div style={{ display: "flex", gap: 4, flexWrap: "wrap" }}>
                      {extractedPairs.slice(0, 4).map(([k, v]) => (
                        <span key={k} className="tag-chip ok">
                          {humanizeFieldKey(k, isHi)}: {String(v)}
                        </span>
                      ))}
                    </div>
                  )}

                  <div style={{ display: "flex", gap: 6 }}>
                    <button type="button" className="doc-action-chip" onClick={() => triggerDocUpload(doc.id, "camera")}>
                      📷 {isHi ? "कैमरा" : "Camera"}
                    </button>
                    <button type="button" className="doc-action-chip" onClick={() => triggerDocUpload(doc.id, "pdf")}>
                      📄 {isHi ? "फ़ाइल / PDF" : "File / PDF"}
                    </button>
                    {backendDoc && !backendDoc.is_verified_by_user && (
                      <button
                        type="button"
                        className="doc-action-chip"
                        style={{ background: "#D7E7C8", color: "#1F512D" }}
                        onClick={() => handleVerifyDocument(backendDoc.id)}
                      >
                        ✓ Verify
                      </button>
                    )}
                    {backendDoc && (
                      <button
                        type="button"
                        className="doc-action-chip"
                        style={{ flex: "0 0 auto" }}
                        onClick={() => handleDeleteDocument(backendDoc.id)}
                      >
                        🗑
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {/* ==================== TAB 3: SCHEMES EXPLORER & APPLICATIONS ==================== */}
        {tab === "schemes" && (
          <div className="workspace-body">
            {applicationsHistory.length > 0 && (
              <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                <strong style={{ fontSize: "0.86rem" }}>
                  📋 {isHi ? "मेरे आवेदन (रसीद व ड्राफ्ट)" : "My Applications & Receipts"}
                </strong>
                {applicationsHistory.map((app) => (
                  <div key={app.id} className="doc-vault-item" style={{ background: app.status === "submitted" ? "#EBF9F3" : "#FFFDF8" }}>
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                      <div>
                        <strong style={{ fontSize: "0.88rem" }}>
                          {isHi ? app.scheme_name_hi || app.scheme_name_en || app.scheme_slug : app.scheme_name_en || app.scheme_slug}
                        </strong>
                        <div style={{ fontSize: "0.72rem", color: "#755336", fontWeight: 700, display: "flex", flexWrap: "wrap", gap: 6, marginTop: 2 }}>
                          <span>{app.tracking_ref ? `Packet: ${app.tracking_ref}` : `Draft: ${app.status}`}</span>
                          <span>• Portal: {app.portal_state || "DRAFT"}</span>
                          {app.external_ref && (
                            <span style={{ color: "#116241" }}>• Govt Ack: {app.external_ref}</span>
                          )}
                        </div>
                      </div>
                      <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                        {app.status === "submitted" && (
                          <button
                            type="button"
                            className="tts-mini-btn active"
                            onClick={() => void handleDownloadPDF(app.id, app.scheme_slug)}
                          >
                            📄 PDF
                          </button>
                        )}
                        <button
                          type="button"
                          className="tts-mini-btn"
                          onClick={() => void openExistingApplication(app)}
                        >
                          {app.portal_state === "SUBMITTED"
                            ? (isHi ? "विवरण" : "Details")
                            : (isHi ? "पोर्टल / समीक्षा →" : "Portal / Review →")}
                        </button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}

            <input
              className="warm-input"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder={isHi ? "🔍 2,066+ सरकारी योजनाओं में खोजें..." : "🔍 Search 2,066+ govt schemes..."}
            />

            <div className="filter-pills">
              {SCHEME_CATEGORIES.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  className={`filter-chip ${activeCategory === c.id ? "active" : ""}`}
                  onClick={() => setActiveCategory(c.id)}
                >
                  {isHi ? c.hi : c.en}
                </button>
              ))}
            </div>

            {datasetLoading ? (
              <div style={{ textAlign: "center", padding: 30, fontWeight: 700, color: "#755336" }}>
                {isHi ? "योजनाएं लोड हो रही हैं..." : "Loading 2,066 schemes..."}
              </div>
            ) : (
              filteredSchemes.map((s, idx) => {
                const tone = (["peach", "sage", "sky", "butter"] as const)[idx % 4];
                return (
                  <div
                    key={s.slug}
                    className={`scheme-quick-card ${tone}`}
                    style={{ flexDirection: "column", alignItems: "stretch", gap: 6, cursor: "default" }}
                  >
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 8 }}>
                      <strong style={{ fontSize: "0.94rem", color: "#4A2C12" }}>{s.name}</strong>
                      <span className="tag-chip ok">{s.level || "Govt"}</span>
                    </div>
                    <div style={{ fontSize: "0.72rem", fontWeight: 700, color: "#6F4E2E" }}>{s.authority}</div>
                    <div style={{ fontSize: "0.8rem", fontWeight: 600, color: "#4A2C12" }}>
                      {(s.benefits || s.desc).slice(0, 175)}
                    </div>
                    <button
                      type="button"
                      className="cta-pill coral"
                      style={{ width: "100%", padding: "8px 14px", fontSize: "0.84rem" }}
                      onClick={() =>
                        void openAutofillSheet({
                          name: s.name,
                          slug: s.slug,
                          authority: s.authority,
                          url: s.url || s.myschemeUrl || `https://www.myscheme.gov.in/schemes/${s.slug}`,
                        })
                      }
                    >
                      ✨ {isHi ? "ऑटो-फ़िल और आवेदन करें" : "Auto-Fill & Apply →"}
                    </button>
                  </div>
                );
              })
            )}
          </div>
        )}

        {/* ==================== TAB 4: CSC KIOSK OPERATOR QUEUE ==================== */}
        {tab === "kiosk" && isOperator && (
          <div className="workspace-body">
            {cscDashboard && (
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                <div className="doc-vault-item" style={{ gap: 2 }}>
                  <span style={{ fontSize: "0.7rem", fontWeight: 800, color: "#755336" }}>Citizens / Docs</span>
                  <strong style={{ fontSize: "1.05rem" }}>
                    {cscDashboard.kpis.total_citizens} / {cscDashboard.kpis.total_documents}
                  </strong>
                </div>
                <div className="doc-vault-item" style={{ gap: 2 }}>
                  <span style={{ fontSize: "0.7rem", fontWeight: 800, color: "#9B1C2E" }}>Alerts Caught</span>
                  <strong style={{ fontSize: "1.05rem", color: "#9B1C2E" }}>
                    {cscDashboard.kpis.high_risk_alerts_caught}
                  </strong>
                </div>
              </div>
            )}

            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <strong style={{ fontSize: "0.9rem" }}>{isHi ? "नागरिक कतार" : "Citizen Queue"}</strong>
              <button type="button" className="tts-mini-btn active" onClick={() => setShowAddCitizen((v) => !v)}>
                + {isHi ? "नया नागरिक" : "New Citizen"}
              </button>
            </div>

            {showAddCitizen && (
              <div className="doc-vault-item" style={{ gap: 8 }}>
                <input
                  className="warm-input"
                  placeholder={isHi ? "पूरा नाम" : "Full Name"}
                  value={newCitizenName}
                  onChange={(e) => setNewCitizenName(e.target.value)}
                />
                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                  <input
                    className="warm-input"
                    placeholder="Mobile (10 digits)"
                    maxLength={10}
                    value={newCitizenPhone}
                    onChange={(e) => setNewCitizenPhone(e.target.value.replace(/\D/g, ""))}
                  />
                  <input
                    className="warm-input"
                    placeholder="District"
                    value={newCitizenDistrict}
                    onChange={(e) => setNewCitizenDistrict(e.target.value)}
                  />
                </div>
                <button type="button" className="cta-pill green" style={{ padding: "8px 14px" }} onClick={handleCreateCSCWalkIn}>
                  {isHi ? "पंजीकृत करें ✓" : "Register & Open ✓"}
                </button>
              </div>
            )}

            {(cscDashboard?.citizen_queue || []).map((row) => (
              <div key={row.citizen_id} className="doc-vault-item" style={{ gap: 6 }}>
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <div>
                    <strong style={{ fontSize: "0.92rem" }}>{row.full_name}</strong>
                    <div style={{ fontSize: "0.72rem", color: "#755336", fontWeight: 600 }}>
                      {row.district || row.state_code} • {row.document_count} Docs ({row.verified_doc_count} verified)
                    </div>
                  </div>
                  <span className={`tag-chip ${row.risk_level === "HIGH" ? "miss" : "ok"}`}>{row.risk_level} RISK</span>
                </div>
                {(row.warnings || [])[0] && (
                  <div style={{ fontSize: "0.73rem", color: "#9B1C2E", fontWeight: 700 }}>
                    ⚠ {isHi ? row.warnings[0].message_hi : row.warnings[0].message_en}
                  </div>
                )}
                <button
                  type="button"
                  className="cta-pill coral"
                  style={{ width: "100%", padding: "8px 12px", fontSize: "0.82rem" }}
                  onClick={async () => {
                    const found = citizens.find((c) => c.id === row.citizen_id);
                    if (found) {
                      await hydrateCitizenWorkspace(found, "csc_operator");
                    } else {
                      const res = await api.getCitizen("csc_operator", row.citizen_id);
                      await hydrateCitizenWorkspace(res.citizen, "csc_operator");
                    }
                    setTab("assistant");
                  }}
                >
                  {isHi ? "सहायक और वॉल्ट खोलें →" : "Open Citizen Assistant →"}
                </button>
              </div>
            ))}
          </div>
        )}

        {/* ==================== BOTTOM NAVIGATION TABS ==================== */}
        <nav className="bottom-nav">
          <button type="button" className={`bottom-nav-btn ${tab === "assistant" ? "active" : ""}`} onClick={() => setTab("assistant")}>
            <span style={{ fontSize: "1.1rem" }}>🎙️</span>
            <span>{isHi ? "सहायक" : "Assistant"}</span>
          </button>
          <button type="button" className={`bottom-nav-btn ${tab === "vault" ? "active" : ""}`} onClick={() => setTab("vault")}>
            <span style={{ fontSize: "1.1rem" }}>📁</span>
            <span>{isHi ? `वॉल्ट (${uploadedCount})` : `Vault (${uploadedCount})`}</span>
          </button>
          <button type="button" className={`bottom-nav-btn ${tab === "schemes" ? "active" : ""}`} onClick={() => setTab("schemes")}>
            <span style={{ fontSize: "1.1rem" }}>🔍</span>
            <span>{isHi ? "योजनाएं" : "Schemes"}</span>
          </button>
          {isOperator && (
            <button type="button" className={`bottom-nav-btn ${tab === "kiosk" ? "active" : ""}`} onClick={() => setTab("kiosk")}>
              <span style={{ fontSize: "1.1rem" }}>🏢</span>
              <span>{isHi ? "कियोस्क" : "Kiosk"}</span>
            </button>
          )}
        </nav>

        {/* ==================== MODAL 1: AUTO-FILL REVIEW & SUBMIT SHEET ==================== */}
        {modalOpen && selectedSchemeInfo && (
          <div className="modal-backdrop">
            <div className="modal-sheet">
              <div className="workspace-header">
                <div style={{ minWidth: 0 }}>
                  <strong style={{ fontSize: "0.96rem", display: "block", whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>
                    {selectedSchemeInfo.name}
                  </strong>
                  <a
                    href={selectedSchemeInfo.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    style={{ fontSize: "0.72rem", color: "#2C6B43", fontWeight: 700 }}
                  >
                    {selectedSchemeInfo.authority} ↗
                  </a>
                </div>
                <button type="button" className="tts-mini-btn" onClick={() => setModalOpen(false)}>✕ Close</button>
              </div>

              <div className="workspace-body">
                {autofillBusy && !activeApp ? (
                  <div style={{ textAlign: "center", padding: 36, fontWeight: 800, color: "#DF5F37" }}>
                    ⏳ {isHi ? "आपके वॉल्ट से फॉर्म ऑटो-फ़िल हो रहा है..." : "Auto-filling from your Vault..."}
                  </div>
                ) : activeApp ? (
                  <>
                    <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 4 }}>
                      <span className="tag-chip ok" style={{ background: "#F4EFE6", color: "#5D422B" }}>
                        📄 Local Packet: {activeApp.tracking_ref || activeApp.status.toUpperCase()}
                      </span>
                      <span
                        className={`tag-chip ${activeApp.portal_state === "SUBMITTED" ? "ok" : "miss"}`}
                        style={{
                          background: activeApp.portal_state === "SUBMITTED" ? "#EBF9F3" : "#FFF7E6",
                          color: activeApp.portal_state === "SUBMITTED" ? "#116241" : "#8A4B08",
                        }}
                      >
                        🌐 Official Portal: {activeApp.portal_state || "DRAFT"}
                        {activeApp.external_ref ? ` • Ack ${activeApp.external_ref}` : ""}
                      </span>
                    </div>

                    {(activeApp.rejection_risks || []).map((risk, idx) => (
                      <div key={`${risk.code}-${idx}`} className={`warn-banner ${risk.severity === "HIGH" ? "high" : ""}`}>
                        <div>⚠ {isHi ? risk.message_hi : risk.message_en}</div>
                        {risk.code === "MISSING_REQUIRED_DOCUMENT" && risk.field && (
                          <button
                            type="button"
                            className="doc-action-chip"
                            style={{ marginTop: 6 }}
                            onClick={() => triggerDocUpload(risk.field!, "pdf", { refreshModal: true })}
                          >
                            📤 {isHi ? `${docLabelForType(risk.field, true)} अपलोड करें` : `Upload ${docLabelForType(risk.field, false)}`}
                          </button>
                        )}
                      </div>
                    ))}

                    {Object.keys(editableFormData).map((key) => {
                      const val = editableFormData[key] ?? "";
                      const prov = activeApp.field_provenance?.[key];
                      const isMissing = activeApp.missing_required_fields?.includes(key);
                      const isBool = isBooleanFieldKey(key);
                      return (
                        <div key={key}>
                          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6, marginBottom: 4 }}>
                            <label className="warm-label" style={{ margin: 0 }}>{humanizeFieldKey(key, isHi)}</label>
                            {prov ? (
                              <span className="tag-chip ok">{humanizeProvenance(prov.source, isHi)} ✓</span>
                            ) : isMissing ? (
                              <span className="tag-chip miss">{isHi ? "आवश्यक" : "Required"}</span>
                            ) : null}
                          </div>

                          {isBool ? (
                            <div className="bool-toggle">
                              <button
                                type="button"
                                className={val === "false" ? "active" : ""}
                                disabled={activeApp.status === "submitted"}
                                onClick={() => setEditableFormData((p) => ({ ...p, [key]: "false" }))}
                              >
                                {isHi ? "नहीं (No)" : "No"}
                              </button>
                              <button
                                type="button"
                                className={val === "true" ? "active" : ""}
                                disabled={activeApp.status === "submitted"}
                                onClick={() => setEditableFormData((p) => ({ ...p, [key]: "true" }))}
                              >
                                {isHi ? "हाँ (Yes)" : "Yes"}
                              </button>
                            </div>
                          ) : (
                            <input
                              className={`warm-input ${val.trim() ? "portal-field-filled" : ""}`}
                              style={{ padding: "8px 11px", fontSize: "0.86rem" }}
                              readOnly={activeApp.status === "submitted"}
                              value={val}
                              onChange={(e) => setEditableFormData((p) => ({ ...p, [key]: e.target.value }))}
                            />
                          )}
                        </div>
                      );
                    })}

                    {activeApp.status !== "submitted" && (
                      <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                        {activeApp.risk_level === "MEDIUM" && (
                          <label style={{ fontSize: "0.78rem", fontWeight: 700, display: "flex", alignItems: "center", gap: 6, color: "#7D4E00" }}>
                            <input type="checkbox" checked={submitAckMediumRisk} onChange={(e) => setSubmitAckMediumRisk(e.target.checked)} />
                            {isHi ? "मैंने चेतावनी देख ली है और आगे बढ़ना चाहता/चाहती हूँ" : "I acknowledge the warning above"}
                          </label>
                        )}
                        <label style={{ fontSize: "0.78rem", fontWeight: 700, display: "flex", alignItems: "center", gap: 6, color: "#2C6B43" }}>
                          <input type="checkbox" checked={consentChecked} onChange={(e) => setConsentChecked(e.target.checked)} />
                          {isHi ? "मैं पुष्टि करता/करती हूँ कि उपरोक्त सभी जानकारी सही है" : "I verify all details are accurate to submit"}
                        </label>
                      </div>
                    )}

                    {activeApp.status === "submitted" && (
                      <div style={{ background: "#EBF9F3", border: "1.5px solid #22A06B", borderRadius: 14, padding: 12, textAlign: "center", fontWeight: 800, color: "#116241" }}>
                        📄 {isHi ? "आवेदन पैकेट स्थानीय रूप से तैयार है!" : "Application Packet Prepared Locally!"}
                        <div style={{ marginTop: 4 }}>Packet Ref: {activeApp.tracking_ref}</div>
                        <div style={{ marginTop: 6, fontSize: "0.75rem", fontWeight: 600, color: "#1B5E3F" }}>
                          {activeApp.disclaimer ||
                            (isHi
                              ? "⚠️ यह केवल स्थानीय रूप से तैयार पैकेट है — किसी आधिकारिक सरकारी पोर्टल पर स्वतः सबमिट नहीं हुआ है। PDF डाउनलोड करके आधिकारिक पोर्टल पर जमा करें।"
                              : "⚠️ Locally prepared packet ONLY — NOT submitted to an official govt portal. Download the PDF and file on the official portal.")}
                        </div>
                      </div>
                    )}

                    {/* OFFICIAL GOVERNMENT PORTAL ASSISTANCE WORKFLOW */}
                    <div
                      style={{
                        marginTop: 10,
                        background: "#F8FAFC",
                        border: "1.5px solid #CBD5E1",
                        borderRadius: 14,
                        padding: 12,
                        display: "flex",
                        flexDirection: "column",
                        gap: 8,
                      }}
                    >
                      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                        <strong style={{ fontSize: "0.84rem", color: "#0F172A" }}>
                          🌐 {isHi ? "आधिकारिक सरकारी पोर्टल सहायता" : "Official Portal Submission Assist"}
                        </strong>
                        <span style={{ fontSize: "0.7rem", fontWeight: 700, padding: "2px 8px", borderRadius: 99, background: "#E2E8F0", color: "#334155" }}>
                          {portalEntry?.integration_method === "browser_assisted"
                            ? portalEntry.live_dom_verified
                              ? "Browser Assisted • Stage 1 Verified DOM"
                              : "Browser Assisted • Accessible Labels"
                            : portalEntry?.integration_method === "official_api"
                              ? "Official API"
                              : "Guided Handoff"}
                        </span>
                      </div>

                      <div style={{ fontSize: "0.72rem", fontWeight: 700, color: extensionConnected ? "#15803D" : "#475569" }}>
                        {extensionConnected
                          ? "✅ Chrome Extension Detected — Safe fields transfer directly to official tab"
                          : "ℹ️ Chrome Extension: Load browser-extension/ in Chrome for zero-paste popup assist"}
                      </div>

                      <div style={{ fontSize: "0.74rem", color: "#475569", lineHeight: 1.45 }}>
                        {isHi
                          ? "Aadhaar नंबर, CAPTCHA, OTP और स्व-घोषणा (Consent) पूरी तरह आपके नियंत्रण में रहते हैं। JanSahayak कभी भी बिना आपकी अनुमति सबमिट नहीं करता।"
                          : "Aadhaar, CAPTCHA, OTP & Self-Declaration Consent remain strictly under citizen control. JanSahayak never bypasses gates or auto-submits."}
                      </div>

                      {portalNotice && (
                        <div style={{ background: "#EBF9F3", border: "1px solid #22A06B", borderRadius: 8, padding: 8, fontSize: "0.74rem", fontWeight: 700, color: "#116241" }}>
                          {portalNotice}
                        </div>
                      )}

                      {activeApp.portal_state === "SUBMITTED" ? (
                        <div style={{ background: "#EBF9F3", border: "1.5px solid #059669", borderRadius: 10, padding: 10, fontSize: "0.78rem", color: "#065F46" }}>
                          <div><strong>✅ Official Portal Status: SUBMITTED</strong></div>
                          <div>External Govt Ack Ref: <strong>{activeApp.external_ref}</strong></div>
                          {activeApp.portal_name && <div>Portal: {activeApp.portal_name}</div>}
                          {activeApp.status_verification_source && (
                            <div>
                              Verification:{" "}
                              <strong>
                                {activeApp.status_verification_source === "user_reported_portal_acknowledgement"
                                  ? "User-Reported Official Acknowledgement (not yet independently looked up on FarmerStatus.aspx)"
                                  : activeApp.status_verification_source === "portal_verified_status_lookup"
                                    ? "Portal-Verified Status Lookup"
                                    : activeApp.status_verification_source}
                              </strong>
                            </div>
                          )}
                        </div>
                      ) : (
                        <>
                          {activeApp.portal_state === "FAILED" && (
                            <div style={{ background: "#FEF2F2", border: "1px solid #DC2626", borderRadius: 8, padding: 8, fontSize: "0.74rem", color: "#991B1B" }}>
                              ❌ Last Portal Issue: {activeApp.portal_last_error || "Session interrupted"}
                              <button
                                type="button"
                                className="doc-action-chip"
                                style={{ marginLeft: 8 }}
                                disabled={portalBusy}
                                onClick={() => void handleUpdatePortalStage("PORTAL_OPENED")}
                              >
                                Retry Session
                              </button>
                            </div>
                          )}

                          {(activeApp.portal_state === "DRAFT" ||
                            activeApp.portal_state === "READY_TO_APPLY" ||
                            !activeApp.portal_state) && (() => {
                            const hasUnresolvedRequired = (activeApp.missing_required_fields || []).some(
                              (k) => !(editableFormData[k] ?? "").trim()
                            );
                            const portalLaunchDisabled = portalBusy || !portalConsent || hasUnresolvedRequired;
                            return (
                            <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                              <label style={{ fontSize: "0.74rem", fontWeight: 700, display: "flex", alignItems: "flex-start", gap: 6, color: "#1E293B" }}>
                                <input
                                  type="checkbox"
                                  checked={portalConsent}
                                  onChange={(e) => setPortalConsent(e.target.checked)}
                                />
                                {isHi
                                  ? "मैं आधिकारिक सरकारी पोर्टल पर सहायक रूप से गैर-संवेदनशील डेटा भरने की अनुमति देता/देती हूँ (Aadhaar/OTP स्वयं डालूँगा)।"
                                  : "I consent to preparing a non-sensitive portal assist payload (I will enter Aadhaar/CAPTCHA/OTP myself)."}
                              </label>
                              {hasUnresolvedRequired && (
                                <div style={{ fontSize: "0.72rem", color: "#B45309", fontWeight: 600 }}>
                                  {isHi
                                    ? "कृपया ऊपर आवश्यक खाली फ़ील्ड भरें।"
                                    : "Please fill the missing required fields above first."}
                                </div>
                              )}
                              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                                <button
                                  type="button"
                                  className="doc-action-chip"
                                  style={{ alignSelf: "flex-start", fontWeight: 700 }}
                                  disabled={portalLaunchDisabled}
                                  onClick={() => void handlePreparePortalAssist()}
                                >
                                  {isHi
                                    ? "🌐 आधिकारिक पोर्टल सहायता शुरू करें"
                                    : "🌐 Apply on Official Portal"}
                                </button>
                                {activeApp.scheme_slug === "pm-kisan" && (
                                  <button
                                    type="button"
                                    className="doc-action-chip"
                                    style={{ alignSelf: "flex-start", fontWeight: 700, borderColor: "#D97706", color: "#92400E", background: "#FFFBEB" }}
                                    disabled={portalLaunchDisabled}
                                    onClick={() => void handlePreparePortalAssist(`${PMKISAN_STAGE2_SIM_URL}?demo=1`)}
                                  >
                                    {isHi
                                      ? "🧪 डेमो सिमुलेशन: वेबसाइट खोलें व फॉर्म भरें ↗"
                                      : "🧪 Simulate Portal Opening & Stage 2 Fill (Demo) ↗"}
                                  </button>
                                )}
                              </div>
                            </div>
                            );
                          })()}

                          {(activeApp.portal_state === "PORTAL_OPENED" ||
                            activeApp.portal_state === "AWAITING_USER_ACTION" ||
                            activeApp.portal_state === "READY_FOR_FINAL_REVIEW") && (
                            <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                                <a
                                  href={portalEntry?.application_url || portalEntry?.official_portal_url || selectedSchemeInfo.url}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  className="doc-action-chip"
                                  style={{ textDecoration: "none", fontWeight: 700 }}
                                >
                                  🔗 Open Official Portal ↗
                                </a>
                                {activeApp.scheme_slug === "pm-kisan" && (
                                  <button
                                    type="button"
                                    className="doc-action-chip"
                                    style={{ fontWeight: 700, borderColor: "#D97706", color: "#92400E", background: "#FFFBEB" }}
                                    onClick={() => {
                                      if (typeof window !== "undefined") {
                                        if (portalSessionPlan) {
                                          window.postMessage(
                                            { type: "JANSAHAYAK_HANDOFF_PLAN", plan: portalSessionPlan },
                                            window.location.origin
                                          );
                                        }
                                        window.open(`${PMKISAN_STAGE2_SIM_URL}?demo=1`, "_blank", "noopener,noreferrer");
                                      }
                                      setPortalNotice(
                                        isHi
                                          ? "लोकल Stage 2 सिमुलेशन टैब खुल गया — Co-Pilot विजेट में 'Authorize & Fill' दबाएं।"
                                          : "Stage 2 Simulation opened & synced! Click 'Authorize & Fill' inside the Co-Pilot widget."
                                      );
                                    }}
                                  >
                                    🧪 Open Stage 2 Simulator (Demo) ↗
                                  </button>
                                )}
                                {portalSessionPlan && (
                                  <button
                                    type="button"
                                    className="doc-action-chip"
                                    onClick={() => {
                                      if (typeof window !== "undefined") {
                                        window.postMessage(
                                          { type: "JANSAHAYAK_HANDOFF_PLAN", plan: portalSessionPlan },
                                          window.location.origin
                                        );
                                      }
                                      setPortalNotice("Re-sent masked session data to JanSahayak Chrome Extension.");
                                    }}
                                  >
                                    🔄 Sync Extension
                                  </button>
                                )}
                                {activeApp.portal_state !== "READY_FOR_FINAL_REVIEW" && (
                                  <button
                                    type="button"
                                    className="doc-action-chip"
                                    disabled={portalBusy}
                                    onClick={() => void handleUpdatePortalStage("READY_FOR_FINAL_REVIEW")}
                                  >
                                    ✓ {isHi ? "समीक्षा के लिए तैयार (Final Review)" : "Ready for Final Review"}
                                  </button>
                                )}
                              </div>

                              {portalSessionPlan && (
                                <details style={{ fontSize: "0.72rem", color: "#475569" }}>
                                  <summary style={{ cursor: "pointer", fontWeight: 700 }}>
                                    Advanced Fallback: Copy Co-Pilot Session JSON
                                  </summary>
                                  <button
                                    type="button"
                                    className="doc-action-chip"
                                    style={{ marginTop: 6 }}
                                    onClick={() => {
                                      void navigator.clipboard?.writeText(JSON.stringify(portalSessionPlan, null, 2));
                                      setPortalNotice("Copied masked Co-Pilot JSON fallback.");
                                    }}
                                  >
                                    📋 Copy Session JSON
                                  </button>
                                </details>
                              )}

                              {activeApp.portal_state === "READY_FOR_FINAL_REVIEW" && (
                                <div style={{ background: "#FFFFFF", border: "1px solid #CBD5E1", borderRadius: 10, padding: 10, display: "flex", flexDirection: "column", gap: 6 }}>
                                  <strong style={{ fontSize: "0.76rem", color: "#0F172A" }}>
                                    Record Official Portal Acknowledgement
                                  </strong>
                                  <select
                                    className="warm-input"
                                    style={{ padding: "6px 10px", fontSize: "0.76rem" }}
                                    value={ackVerificationSource}
                                    onChange={(e) =>
                                      setAckVerificationSource(
                                        e.target.value as "user_reported_portal_acknowledgement" | "portal_verified_status_lookup"
                                      )
                                    }
                                  >
                                    <option value="user_reported_portal_acknowledgement">
                                      User-Reported Official Acknowledgement (from portal receipt screen)
                                    </option>
                                    <option value="portal_verified_status_lookup">
                                      Independently Checked via Official Status Page (FarmerStatus.aspx)
                                    </option>
                                  </select>
                                  <label style={{ fontSize: "0.73rem", display: "flex", gap: 6, alignItems: "flex-start" }}>
                                    <input
                                      type="checkbox"
                                      checked={finalReviewApproved}
                                      onChange={(e) => setFinalReviewApproved(e.target.checked)}
                                    />
                                    I reviewed every field on the official portal and submitted it myself.
                                  </label>
                                  <input
                                    className="warm-input"
                                    style={{ padding: "7px 10px", fontSize: "0.8rem" }}
                                    placeholder="Official Govt Ack / Registration No. (never JS-...)"
                                    value={externalAckRef}
                                    onChange={(e) => setExternalAckRef(e.target.value)}
                                  />
                                  <input
                                    className="warm-input"
                                    style={{ padding: "7px 10px", fontSize: "0.78rem" }}
                                    placeholder="Acknowledgement confirmation text (optional)"
                                    value={externalAckText}
                                    onChange={(e) => setExternalAckText(e.target.value)}
                                  />
                                  <div style={{ display: "flex", gap: 6 }}>
                                    <button
                                      type="button"
                                      className="cta-pill green"
                                      style={{ flex: 1, padding: "8px 12px", fontSize: "0.82rem" }}
                                      disabled={portalBusy || !finalReviewApproved || !externalAckRef.trim()}
                                      onClick={() => void handleConfirmOfficialSubmission()}
                                    >
                                      {portalBusy ? "⏳ Saving..." : "Confirm Official Ack Ref ✅"}
                                    </button>
                                    <button
                                      type="button"
                                      className="doc-action-chip"
                                      disabled={portalBusy}
                                      onClick={() => void handleUpdatePortalStage("FAILED", "Portal submission incomplete or timed out")}
                                    >
                                      Report Issue
                                    </button>
                                  </div>
                                </div>
                              )}
                            </div>
                          )}
                        </>
                      )}
                    </div>
                  </>
                ) : null}
              </div>

              {activeApp && (
                <div className="voice-dock" style={{ justifyContent: "space-between" }}>
                  {activeApp.status !== "submitted" ? (
                    <>
                      <button type="button" className="doc-action-chip" style={{ flex: "0 0 auto", padding: "10px 14px" }} disabled={autofillBusy} onClick={handleSaveAppEdits}>
                        💾 {isHi ? "सेव" : "Save"}
                      </button>
                      <button type="button" className="cta-pill green" style={{ flex: 1, padding: "10px 14px", fontSize: "0.9rem" }} disabled={submittingApp || !consentChecked} onClick={handleSubmitApp}>
                        {submittingApp ? "⏳ Preparing Packet..." : (isHi ? "आवेदन पैकेट तैयार करें ✅" : "Prepare Application Packet ✅")}
                      </button>
                    </>
                  ) : (
                    <>
                      <button type="button" className="cta-pill coral" style={{ flex: 1, padding: "10px 14px" }} onClick={() => void handleDownloadPDF(activeApp.id, activeApp.scheme_slug)}>
                        📄 {isHi ? "PDF पैकेट डाउनलोड करें" : "Download Application PDF"}
                      </button>
                      <button type="button" className="doc-action-chip" style={{ flex: "0 0 auto", padding: "10px 14px" }} onClick={() => setModalOpen(false)}>
                        Done
                      </button>
                    </>
                  )}
                </div>
              )}
            </div>
          </div>
        )}

        {/* ==================== MODAL 2: CONNECT LIVE GEMINI GENERATIVE AI ==================== */}
        {showAIModal && (
          <div className="modal-backdrop">
            <div className="modal-sheet">
              <div className="workspace-header">
                <strong style={{ fontSize: "0.96rem" }}>🤖 Generative AI Engine</strong>
                <button type="button" className="tts-mini-btn" onClick={() => setShowAIModal(false)}>✕ Close</button>
              </div>
              <div className="workspace-body">
                <div style={{ fontSize: "0.84rem", fontWeight: 600, color: "#4A2C12" }}>
                  Current mode: <strong>{aiStatus?.provider_name || "local-hybrid-rag"}</strong>
                </div>
                <p style={{ margin: 0, fontSize: "0.8rem", color: "#755336" }}>
                  Paste a Google Gemini API key (from aistudio.google.com) to upgrade live chat, follow-ups, voice transcription, and image OCR from Local Fallback to Live Gemini Flash immediately (auto-detecting the best supported Flash model for your key) — or set GEMINI_API_KEY in backend <code>.env</code>.
                </p>
                <input
                  className="warm-input"
                  type="password"
                  value={geminiKeyInput}
                  onChange={(e) => setGeminiKeyInput(e.target.value)}
                  placeholder="AIzaSy... (or leave empty to reset to local fallback)"
                />
                {aiModalError && <div className="error-banner">{aiModalError}</div>}
                <button type="button" className="cta-pill coral" disabled={aiSaving} onClick={handleConfigureGeminiKey}>
                  {aiSaving ? "Verifying Gemini Key..." : "Activate Gemini Live AI ✨"}
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </main>
  );
}
