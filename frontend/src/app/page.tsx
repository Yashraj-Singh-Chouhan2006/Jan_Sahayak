"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import type {
  Application,
  CitizenDocument,
  CitizenSummary,
  CSCDashboardResponse,
  DemoRole,
  DocumentLineupItem,
  HealthResponse,
  LanguageSpec,
  Scheme,
  SchemeChunk,
  ValidationWarning,
  VoiceTurnResponse,
} from "@/types/api";

type TabKey = "voice" | "vault" | "form" | "csc" | "rag";

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  primary: string;
  en?: string;
  speechText?: string;
  langCode?: string;
  langLabel?: string;
}

interface SpeechRecognitionInstance {
  lang: string;
  interimResults: boolean;
  maxAlternatives: number;
  onresult: ((ev: { results: ArrayLike<ArrayLike<{ transcript: string }>> }) => void) | null;
  onerror: ((ev: { error: string }) => void) | null;
  onend: (() => void) | null;
  start: () => void;
  stop: () => void;
}

export default function JanSahayakWorkbench() {
  const [tab, setTab] = useState<TabKey>("voice");
  const [role, setRole] = useState<DemoRole>("csc_operator");
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [errorBanner, setErrorBanner] = useState<string>("");
  const [statusBanner, setStatusBanner] = useState<string>("");

  const [languages, setLanguages] = useState<LanguageSpec[]>([]);
  const [citizens, setCitizens] = useState<CitizenSummary[]>([]);
  const [selectedCitizenId, setSelectedCitizenId] = useState<string>("");
  const [schemes, setSchemes] = useState<Scheme[]>([]);

  // Vault & Document Lineup state
  const [documents, setDocuments] = useState<CitizenDocument[]>([]);
  const [lineup, setLineup] = useState<DocumentLineupItem[]>([]);
  const [vaultWarnings, setVaultWarnings] = useState<ValidationWarning[]>([]);
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [docTypeHint, setDocTypeHint] = useState<string>("auto");
  const [autoVerifyUpload, setAutoVerifyUpload] = useState<boolean>(true);
  const [busy, setBusy] = useState<boolean>(false);

  // In-chat missing document upload files keyed by doc_type
  const [inChatFiles, setInChatFiles] = useState<Record<string, File | null>>({});

  // New citizen quick creator
  const [newCitizenName, setNewCitizenName] = useState("");
  const [newCitizenState, setNewCitizenState] = useState("MP");
  const [newCitizenDistrict, setNewCitizenDistrict] = useState("Sehore");

  // Multilingual Voice copilot state
  const [lang, setLang] = useState<string>("hi-IN");
  const [transcriptInput, setTranscriptInput] = useState("");
  const [conversationId, setConversationId] = useState<string | undefined>(undefined);
  const [chatHistory, setChatHistory] = useState<ChatMessage[]>([]);
  const [lastVoiceResp, setLastVoiceResp] = useState<VoiceTurnResponse | null>(null);
  const [listening, setListening] = useState(false);
  const [recordingAudio, setRecordingAudio] = useState(false);
  const [autoSpeak, setAutoSpeak] = useState<boolean>(true);
  const [ttsState, setTtsState] = useState<"idle" | "playing" | "paused">("idle");
  const [ttsMsgId, setTtsMsgId] = useState<string | null>(null);
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>([]);
  const [activeVoiceName, setActiveVoiceName] = useState<string>("");
  const speechSessionRef = useRef<number>(0);
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const audioChunksRef = useRef<Blob[]>([]);

  // Applications & Autofill preview state
  const [applications, setApplications] = useState<Application[]>([]);
  const [activeApp, setActiveApp] = useState<Application | null>(null);
  const [editedFields, setEditedFields] = useState<Record<string, string>>({});
  const [selectedSchemeSlug, setSelectedSchemeSlug] = useState<string>("pm-kisan");
  const [schemeFilter, setSchemeFilter] = useState<string>("");
  const [ackMediumRisk, setAckMediumRisk] = useState<boolean>(false);

  // CSC Dashboard & Batch upload state
  const [cscData, setCscData] = useState<CSCDashboardResponse | null>(null);
  const [batchFiles, setBatchFiles] = useState<File[]>([]);
  const [batchMessage, setBatchMessage] = useState<string>("");

  // RAG explorer state
  const [ragQuery, setRagQuery] = useState<string>("किसान सम्मान निधि पात्रता");
  const [ragChunks, setRagChunks] = useState<SchemeChunk[]>([]);

  const selectedCitizen = citizens.find((c) => c.id === selectedCitizenId) || null;
  const activeLanguage = languages.find((l) => l.code === lang);

  const notifyError = (err: unknown) => {
    setErrorBanner(err instanceof Error ? err.message : String(err));
  };

  const loadBaseData = useCallback(async (activeRole: DemoRole) => {
    try {
      setErrorBanner("");
      const [h, sc, ct, lg] = await Promise.all([
        api.getHealth(),
        api.listSchemes(activeRole),
        api.listCitizens(activeRole),
        api.listLanguages(activeRole),
      ]);
      setHealth(h);
      setSchemes(sc.schemes || []);
      setCitizens(ct.citizens || []);
      setLanguages(lg.languages || []);
      if (ct.citizens?.length > 0) {
        setSelectedCitizenId((prev) =>
          ct.citizens.some((c) => c.id === prev) ? prev : ct.citizens[0].id
        );
      } else {
        setSelectedCitizenId("");
      }
    } catch (err) {
      notifyError(err);
    }
  }, []);

  const loadCitizenDetails = useCallback(
    async (activeRole: DemoRole, citizenId: string) => {
      if (!citizenId) return;
      try {
        const [docsRes, lineupRes, appsRes] = await Promise.all([
          api.listDocuments(activeRole, citizenId),
          api.getCitizenLineup(activeRole, citizenId),
          api.listApplications(activeRole, citizenId),
        ]);
        setDocuments(docsRes.documents || []);
        setLineup(lineupRes.lineup || []);
        setVaultWarnings(docsRes.vault_warnings || []);
        setApplications(appsRes.applications || []);
        if (appsRes.applications?.length > 0) {
          setActiveApp(appsRes.applications[0]);
        } else {
          setActiveApp(null);
        }
      } catch (err) {
        notifyError(err);
      }
    },
    []
  );

  useEffect(() => {
    void loadBaseData(role);
  }, [role, loadBaseData]);

  useEffect(() => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    const syncVoices = () => {
      const loaded = window.speechSynthesis.getVoices();
      if (loaded.length > 0) setVoices(loaded);
    };
    syncVoices();
    window.speechSynthesis.onvoiceschanged = syncVoices;
    return () => {
      window.speechSynthesis.cancel();
      window.speechSynthesis.onvoiceschanged = null;
    };
  }, []);

  useEffect(() => {
    if (selectedCitizenId) {
      setConversationId(undefined);
      setChatHistory([]);
      setLastVoiceResp(null);
      setInChatFiles({});
      void loadCitizenDetails(role, selectedCitizenId);
    }
  }, [role, selectedCitizenId, loadCitizenDetails]);

  useEffect(() => {
    if (activeApp) {
      const next: Record<string, string> = {};
      for (const [k, v] of Object.entries(activeApp.form_data || {})) {
        next[k] = String(v ?? "");
      }
      setEditedFields(next);
      setAckMediumRisk(false);
    }
  }, [activeApp]);

  const loadCSC = useCallback(async () => {
    if (role !== "csc_operator") return;
    try {
      const res = await api.getCSCDashboard(role);
      setCscData(res);
    } catch (err) {
      notifyError(err);
    }
  }, [role]);

  useEffect(() => {
    if (tab === "csc") {
      void loadCSC();
    }
  }, [tab, loadCSC]);

  const pickBestVoice = useCallback(
    (targetLang: string, sentence: string): SpeechSynthesisVoice | null => {
      if (voices.length === 0) return null;
      const hasIndicScript = /[\u0900-\u0DFF]/.test(sentence);
      const hasDevanagari = /[\u0900-\u097F]/.test(sentence);

      const scoreVoice = (v: SpeechSynthesisVoice, desiredPrefixes: string[]) => {
        const vl = v.lang.toLowerCase();
        const vn = v.name.toLowerCase();
        let score = 0;
        for (let i = 0; i < desiredPrefixes.length; i++) {
          const pfx = desiredPrefixes[i].toLowerCase();
          if (vl === pfx) {
            score += 100 - i * 15;
            break;
          } else if (vl.startsWith(pfx.split("-")[0])) {
            score += 60 - i * 10;
            break;
          }
        }
        if (score === 0) return 0;
        if (vn.includes("natural") || vn.includes("google") || vn.includes("online")) score += 20;
        if (vn.includes("microsoft")) score += 10;
        return score;
      };

      const desired = !hasIndicScript
        ? [targetLang.startsWith("en") ? targetLang : "en-IN", "en-IN", "en-GB", "en-US"]
        : hasDevanagari
        ? [targetLang, "hi-IN"]
        : [targetLang, "hi-IN", "en-IN"];

      let best: SpeechSynthesisVoice | null = null;
      let bestScore = 0;
      for (const v of voices) {
        const sc = scoreVoice(v, desired);
        if (sc > bestScore) {
          bestScore = sc;
          best = v;
        }
      }
      return best;
    },
    [voices]
  );

  const stopSpeech = useCallback(() => {
    speechSessionRef.current += 1;
    if (typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.cancel();
    }
    setTtsState("idle");
    setTtsMsgId(null);
  }, []);

  const pauseSpeech = useCallback(() => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    window.speechSynthesis.pause();
    setTtsState("paused");
  }, []);

  const resumeSpeech = useCallback(() => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    window.speechSynthesis.resume();
    setTtsState("playing");
  }, []);

  const playSpeech = useCallback(
    (rawText: string, msgId: string, targetLang: string) => {
      if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
      const text = rawText.trim();
      if (!text) return;

      speechSessionRef.current += 1;
      const sessionId = speechSessionRef.current;
      window.speechSynthesis.cancel();

      // Chunk by sentence delimiters so Pause/Resume works smoothly and Chrome doesn't time out.
      const sentences = text
        .split(/(?<=[.।!?])\s+|\n+/)
        .map((s) => s.trim())
        .filter((s) => s.length > 0);
      if (sentences.length === 0) return;

      setTtsState("playing");
      setTtsMsgId(msgId);

      let idx = 0;
      const speakNext = () => {
        if (speechSessionRef.current !== sessionId) return;
        if (idx >= sentences.length) {
          setTtsState("idle");
          setTtsMsgId(null);
          return;
        }
        const chunk = sentences[idx++];
        const utter = new SpeechSynthesisUtterance(chunk);
        const voice = pickBestVoice(targetLang, chunk);
        if (voice) {
          utter.voice = voice;
          utter.lang = voice.lang;
          setActiveVoiceName(`${voice.name} (${voice.lang})`);
        } else {
          utter.lang = /[\u0900-\u0DFF]/.test(chunk) ? targetLang : "en-IN";
          setActiveVoiceName(`Default (${utter.lang})`);
        }
        utter.rate = 0.96;
        utter.pitch = 1.0;
        utter.onend = () => {
          if (speechSessionRef.current === sessionId) {
            speakNext();
          }
        };
        utter.onerror = () => {
          if (speechSessionRef.current === sessionId) {
            setTtsState("idle");
            setTtsMsgId(null);
          }
        };
        window.speechSynthesis.speak(utter);
      };

      speakNext();
    },
    [pickBestVoice]
  );

  const togglePlayPauseMsg = (msgId: string, text: string, msgLang: string) => {
    if (ttsMsgId === msgId && ttsState === "playing") {
      pauseSpeech();
    } else if (ttsMsgId === msgId && ttsState === "paused") {
      resumeSpeech();
    } else {
      playSpeech(text, msgId, msgLang);
    }
  };

  const handleSendVoiceTurn = async (textOverride?: string) => {
    const text = (textOverride ?? transcriptInput).trim();
    if (!text || !selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      const userMsgId = `u-${Date.now()}`;
      setChatHistory((prev) => [...prev, { id: userMsgId, role: "user", primary: text }]);
      setTranscriptInput("");
      const resp = await api.voiceTurn(role, {
        citizen_id: selectedCitizenId,
        conversation_id: conversationId,
        transcript: text,
        language: lang,
      });
      setConversationId(resp.conversation_id);
      setLastVoiceResp(resp);
      const spokenPayload = resp.speech_text || resp.reply_localized || resp.reply_hi;
      const respLang = resp.language || lang;
      const assistantId = `a-${Date.now()}`;
      setChatHistory((prev) => [
        ...prev,
        {
          id: assistantId,
          role: "assistant",
          primary: resp.reply_localized || resp.reply_hi,
          en: resp.reply_en,
          speechText: spokenPayload,
          langCode: respLang,
          langLabel: resp.language_label || respLang,
        },
      ]);
      if (autoSpeak && spokenPayload) {
        playSpeech(spokenPayload, assistantId, respLang);
      }
      if (resp.application_draft) {
        setActiveApp(resp.application_draft);
        await loadCitizenDetails(role, selectedCitizenId);
      }
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleUploadMissingDocInChat = async (docType: string) => {
    const file = inChatFiles[docType];
    if (!file || !selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      await api.uploadDocument(role, selectedCitizenId, file, docType, true);
      setInChatFiles((prev) => ({ ...prev, [docType]: null }));
      await loadCitizenDetails(role, selectedCitizenId);
      await loadBaseData(role);
      setStatusBanner(`Uploaded & OCR-extracted ${docType}. Re-checking eligibility now...`);
      await handleSendVoiceTurn(`I uploaded my ${docType}, please check and auto-fill now`);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const startWebSpeech = () => {
    const win = window as unknown as {
      SpeechRecognition?: new () => SpeechRecognitionInstance;
      webkitSpeechRecognition?: new () => SpeechRecognitionInstance;
    };
    const SR = win.SpeechRecognition || win.webkitSpeechRecognition;
    if (!SR) {
      setErrorBanner(
        "Web Speech API not supported in this browser; use Record Audio Fallback or type below."
      );
      return;
    }
    const rec = new SR();
    rec.lang = activeLanguage?.speech_locale || lang;
    rec.interimResults = false;
    rec.maxAlternatives = 1;
    setListening(true);
    rec.onresult = (ev) => {
      const spoken = ev.results?.[0]?.[0]?.transcript || "";
      setTranscriptInput(spoken);
      if (spoken) void handleSendVoiceTurn(spoken);
    };
    rec.onerror = (ev) => {
      setListening(false);
      setErrorBanner(`Speech recognition error: ${ev.error}`);
    };
    rec.onend = () => setListening(false);
    rec.start();
  };

  const toggleAudioRecording = async () => {
    if (recordingAudio && mediaRecorderRef.current) {
      mediaRecorderRef.current.stop();
      setRecordingAudio(false);
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const mr = new MediaRecorder(stream);
      audioChunksRef.current = [];
      mr.ondataavailable = (e) => {
        if (e.data.size > 0) audioChunksRef.current.push(e.data);
      };
      mr.onstop = async () => {
        stream.getTracks().forEach((t) => t.stop());
        if (!selectedCitizenId) return;
        setBusy(true);
        try {
          const blob = new Blob(audioChunksRef.current, { type: "audio/webm" });
          const resp = await api.voiceTurnAudio(
            role,
            selectedCitizenId,
            blob,
            lang,
            conversationId
          );
          setConversationId(resp.conversation_id);
          setLastVoiceResp(resp);
          const spokenPayload = resp.speech_text || resp.reply_localized || resp.reply_hi;
          const respLang = resp.language || lang;
          const assistantId = `a-${Date.now()}`;
          setChatHistory((prev) => [
            ...prev,
            { id: `u-${Date.now()}`, role: "user", primary: resp.transcribed_text || "[Audio Clip]" },
            {
              id: assistantId,
              role: "assistant",
              primary: resp.reply_localized || resp.reply_hi,
              en: resp.reply_en,
              speechText: spokenPayload,
              langCode: respLang,
              langLabel: resp.language_label || respLang,
            },
          ]);
          if (autoSpeak && spokenPayload) {
            playSpeech(spokenPayload, assistantId, respLang);
          }
          if (resp.application_draft) {
            setActiveApp(resp.application_draft);
            await loadCitizenDetails(role, selectedCitizenId);
          }
        } catch (err) {
          notifyError(err);
        } finally {
          setBusy(false);
        }
      };
      mediaRecorderRef.current = mr;
      mr.start();
      setRecordingAudio(true);
    } catch (err) {
      notifyError(err);
    }
  };

  const uploadSingleDoc = async (file: File, hint: string, verifyNow: boolean) => {
    if (!selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      const res = await api.uploadDocument(role, selectedCitizenId, file, hint, verifyNow);
      setStatusBanner(
        `Extracted '${res.document.doc_type}' via OCR (${Object.keys(res.document.extracted_data || {}).length} fields).`
      );
      await loadCitizenDetails(role, selectedCitizenId);
      await loadBaseData(role);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleUploadDoc = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!uploadFile) return;
    await uploadSingleDoc(uploadFile, docTypeHint, autoVerifyUpload);
    setUploadFile(null);
  };

  const handleCreateCitizen = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newCitizenName.trim()) return;
    setBusy(true);
    try {
      const res = await api.createCitizen(role, {
        full_name: newCitizenName.trim(),
        state_code: newCitizenState,
        district: newCitizenDistrict,
        consent_given: true,
      });
      setNewCitizenName("");
      await loadBaseData(role);
      setSelectedCitizenId(res.citizen.id);
      setStatusBanner(`Created citizen profile: ${res.citizen.full_name}`);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleVerifyDoc = async (docId: string, verified: boolean) => {
    setBusy(true);
    try {
      await api.verifyDocument(role, docId, verified);
      await loadCitizenDetails(role, selectedCitizenId);
      await loadBaseData(role);
      setStatusBanner("Document verification updated and merged into Citizen Profile.");
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteDoc = async (docId: string) => {
    setBusy(true);
    try {
      await api.deleteDocument(role, docId);
      await loadCitizenDetails(role, selectedCitizenId);
      await loadBaseData(role);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleAutofill = async () => {
    if (!selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      const res = await api.autofillApplication(
        role,
        selectedCitizenId,
        selectedSchemeSlug,
        conversationId
      );
      setActiveApp(res.application);
      await loadCitizenDetails(role, selectedCitizenId);
      setTab("form");
      setStatusBanner(`Auto-filled ${res.application.scheme_slug} from Document Vault.`);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleSaveAppEdits = async () => {
    if (!activeApp) return;
    setBusy(true);
    try {
      const coerced: Record<string, unknown> = {};
      for (const [k, v] of Object.entries(editedFields)) {
        if (v === "true") coerced[k] = true;
        else if (v === "false") coerced[k] = false;
        else if (
          v !== "" &&
          !Number.isNaN(Number(v)) &&
          (k.includes("income") || k.includes("amount") || k.includes("area") || k.includes("count"))
        ) {
          coerced[k] = Number(v);
        } else {
          coerced[k] = v;
        }
      }
      const res = await api.updateApplication(role, activeApp.id, coerced);
      setActiveApp(res.application);
      await loadCitizenDetails(role, selectedCitizenId);
      setStatusBanner("Saved edits and recomputed rejection risks.");
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleSubmitApp = async () => {
    if (!activeApp) return;
    setBusy(true);
    setErrorBanner("");
    try {
      const res = await api.submitApplication(role, activeApp.id, ackMediumRisk);
      setActiveApp(res.application);
      await loadCitizenDetails(role, selectedCitizenId);
      setStatusBanner(`Submitted! Tracking Reference: ${res.application.tracking_ref}`);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleDownloadPDF = async () => {
    if (!activeApp) return;
    try {
      const blob = await api.downloadApplicationPDF(role, activeApp.id);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `jansahayak-${activeApp.scheme_slug}.pdf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      notifyError(err);
    }
  };

  const handleBatchUpload = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedCitizenId || batchFiles.length === 0) return;
    setBusy(true);
    setBatchMessage("");
    try {
      const res = await api.cscBatchUpload(role, selectedCitizenId, batchFiles, true);
      const okCount = res.results.filter((r) => r.success).length;
      setBatchMessage(
        `Processed ${okCount}/${res.results.length} documents concurrently via Go errgroup.`
      );
      setBatchFiles([]);
      await loadCitizenDetails(role, selectedCitizenId);
      await loadCSC();
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleRAGSearch = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await api.searchRAG(role, ragQuery, selectedCitizenId || undefined);
      setRagChunks(res.chunks || []);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
  };

  const riskPillClass = (sev: string) =>
    sev === "HIGH" ? "pill pill-high" : sev === "MEDIUM" ? "pill pill-med" : "pill pill-ok";

  return (
    <div className="container">
      {/* Top Bar */}
      <header className="topbar">
        <div className="brand">
          <h1>JanSahayak • जनसहायक</h1>
          <p>
            11-Language Vernacular Voice Copilot • Optional Document Line-Up + OCR • Missing-Doc In-Chat Prompts
          </p>
        </div>

        <div className="controls">
          <div>
            <label>Backend Health</label>
            <span className={health?.status === "ok" ? "pill pill-ok" : "pill pill-high"}>
              {health ? `${health.status.toUpperCase()} (${health.store_mode})` : "Connecting..."}
            </span>
          </div>

          <div>
            <label>Active Role</label>
            <select value={role} onChange={(e) => setRole(e.target.value as DemoRole)}>
              <option value="csc_operator">CSC / Jan Seva Operator</option>
              <option value="citizen">Citizen Self-Service (Ramesh)</option>
            </select>
          </div>

          <div>
            <label>Active Citizen</label>
            <select
              value={selectedCitizenId}
              onChange={(e) => setSelectedCitizenId(e.target.value)}
            >
              {citizens.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.full_name} ({c.state_code}) — {c.document_count} docs [{c.highest_risk_severity}]
                </option>
              ))}
            </select>
          </div>
        </div>
      </header>

      {errorBanner && (
        <div className="alert alert-high">
          <strong>Error:</strong> {errorBanner}
        </div>
      )}
      {statusBanner && (
        <div className="alert alert-ok">
          <strong>Done:</strong> {statusBanner}
        </div>
      )}

      {/* Navigation Tabs */}
      <nav className="tabs">
        <button className={`tab ${tab === "voice" ? "active" : ""}`} onClick={() => setTab("voice")}>
          1. Multilingual Voice Copilot
        </button>
        <button className={`tab ${tab === "vault" ? "active" : ""}`} onClick={() => setTab("vault")}>
          2. Document Line-Up & OCR Vault ({documents.length})
        </button>
        <button className={`tab ${tab === "form" ? "active" : ""}`} onClick={() => setTab("form")}>
          3. Form Preview & PDF ({applications.length})
        </button>
        <button className={`tab ${tab === "csc" ? "active" : ""}`} onClick={() => setTab("csc")}>
          4. CSC Batch Dashboard
        </button>
        <button className={`tab ${tab === "rag" ? "active" : ""}`} onClick={() => setTab("rag")}>
          5. RAG Vector Explorer
        </button>
      </nav>

      {/* TAB 1: MULTILINGUAL VOICE COPILOT */}
      {tab === "voice" && (
        <div className="grid-2">
          <div className="card">
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 10 }}>
              <h2 style={{ margin: 0 }}>Multilingual Voice Copilot</h2>
              <select
                style={{ width: "auto", minWidth: 190 }}
                value={lang}
                onChange={(e) => setLang(e.target.value)}
              >
                {languages.length > 0 ? (
                  languages.map((l) => (
                    <option key={l.code} value={l.code}>
                      {l.native_name} ({l.name_en})
                    </option>
                  ))
                ) : (
                  <>
                    <option value="hi-IN">हिन्दी (Hindi)</option>
                    <option value="en-IN">English</option>
                  </>
                )}
              </select>
            </div>

            {selectedCitizen && (
              <p style={{ fontSize: "0.86rem", color: "var(--muted)", marginTop: 8 }}>
                Pre-loaded Vault for <strong>{selectedCitizen.full_name}</strong>:{" "}
                {selectedCitizen.uploaded_doc_types.length > 0
                  ? selectedCitizen.uploaded_doc_types.join(", ")
                  : "No docs yet"}
              </p>
            )}

            <div className="chip-row">
              {activeLanguage && (
                <button
                  className="chip"
                  onClick={() => handleSendVoiceTurn(activeLanguage.sample_prompt)}
                >
                  [{activeLanguage.native_name}] &ldquo;{activeLanguage.sample_prompt}&rdquo;
                </button>
              )}
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Who is excluded from PM-KISAN?")}
              >
                RAG Q&amp;A: &ldquo;Who is excluded from PM-KISAN?&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Tell me about post matric scholarship for SC students")}
              >
                MyScheme (2,066+): &ldquo;SC Scholarship&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("What is the weather in Bhopal today?")}
              >
                Test Out-of-Bounds Query
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Ayushman Bharat ke liye apply kar do")}
              >
                Test Missing Doc: &ldquo;Ayushman Bharat apply&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Ladli Behna ke liye apply kar do")}
              >
                Test Samagra Missing: &ldquo;Ladli Behna apply&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Nahi, koi sarkari naukri ya tax payer nahi hai")}
              >
                &ldquo;Nahi, koi sarkari naukri nahi hai&rdquo;
              </button>
            </div>

            <div className="chat-box">
              {chatHistory.length === 0 && (
                <div style={{ color: "var(--muted)", fontSize: "0.88rem" }}>
                  Choose any of the 11 Indian languages above and speak or type. JanSahayak uses your pre-uploaded Document Vault first and explicitly prompts you to upload only if a required document is missing.
                </div>
              )}
              {chatHistory.map((m, idx) => (
                <div key={idx} className={`msg ${m.role === "user" ? "msg-user" : "msg-bot"}`}>
                  <div style={{ whiteSpace: "pre-line" }}>
                    <strong>
                      {m.role === "user" ? "Citizen" : `JanSahayak${m.langLabel ? ` (${m.langLabel})` : ""}`}:
                    </strong>{" "}
                    {m.primary}
                  </div>
                  {m.en && m.en !== m.primary && (
                    <div style={{ fontSize: "0.82rem", color: "var(--muted)", marginTop: 4, whiteSpace: "pre-line" }}>
                      {m.en}
                    </div>
                  )}
                  {m.speechText && (
                    <div style={{ display: "flex", gap: 6, marginTop: 6 }}>
                      <button
                        className="btn"
                        style={{ padding: "4px 10px", fontSize: "0.76rem" }}
                        onClick={() => togglePlayPauseMsg(m.id, m.speechText!, m.langCode || lang)}
                      >
                        {ttsMsgId === m.id && ttsState === "playing"
                          ? "Pause"
                          : ttsMsgId === m.id && ttsState === "paused"
                          ? "Resume"
                          : `Play (${m.langCode || lang})`}
                      </button>
                      {ttsMsgId === m.id && ttsState !== "idle" && (
                        <button
                          className="btn btn-danger"
                          style={{ padding: "4px 10px", fontSize: "0.76rem" }}
                          onClick={stopSpeech}
                        >
                          Stop
                        </button>
                      )}
                    </div>
                  )}
                </div>
              ))}
            </div>

            <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginBottom: 10, alignItems: "center" }}>
              <button className="btn btn-primary" onClick={startWebSpeech} disabled={busy || listening}>
                {listening ? "Listening..." : `Speak (${activeLanguage?.native_name || lang})`}
              </button>
              <button
                className={`btn ${recordingAudio ? "btn-danger" : ""}`}
                onClick={toggleAudioRecording}
                disabled={busy}
              >
                {recordingAudio ? "Stop & Send Audio" : "Record Audio Fallback"}
              </button>
              <button
                className={`btn ${autoSpeak ? "btn-accent" : ""}`}
                onClick={() => setAutoSpeak((v) => !v)}
                type="button"
              >
                Auto-Speak: {autoSpeak ? "ON" : "OFF"}
              </button>
              {ttsState === "playing" && (
                <button className="btn" onClick={pauseSpeech} type="button">
                  Pause Voice
                </button>
              )}
              {ttsState === "paused" && (
                <button className="btn btn-primary" onClick={resumeSpeech} type="button">
                  Resume Voice
                </button>
              )}
              {ttsState !== "idle" && (
                <button className="btn btn-danger" onClick={stopSpeech} type="button">
                  Stop
                </button>
              )}
            </div>
            {activeVoiceName && (
              <div style={{ fontSize: "0.76rem", color: "var(--muted)", marginBottom: 8 }}>
                Active Voice Engine: {activeVoiceName}
              </div>
            )}

            <form
              onSubmit={(e) => {
                e.preventDefault();
                void handleSendVoiceTurn();
              }}
              style={{ display: "flex", gap: 8 }}
            >
              <input
                type="text"
                placeholder={`Speak or type in ${activeLanguage?.name_en || "Hindi / Regional"}...`}
                value={transcriptInput}
                onChange={(e) => setTranscriptInput(e.target.value)}
              />
              <button className="btn btn-accent" type="submit" disabled={busy || !transcriptInput.trim()}>
                Send
              </button>
            </form>
          </div>

          <div className="card">
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <h2 style={{ margin: 0 }}>RAG Eligibility, Missing Docs & Autofill</h2>
              {lastVoiceResp?.intent && (
                <span className={lastVoiceResp.intent === "OUT_OF_SCOPE" ? "pill pill-med" : "pill pill-ok"}>
                  Intent: {lastVoiceResp.intent}
                </span>
              )}
            </div>
            {!lastVoiceResp && (
              <p style={{ color: "var(--muted)", fontSize: "0.9rem" }}>
                Send a voice turn to inspect matched schemes across 2,066+ MyScheme records, satisfied vault documents, missing-document upload prompts, and citations.
              </p>
            )}
            {lastVoiceResp?.intent === "OUT_OF_SCOPE" && (
              <div className="alert alert-med" style={{ marginTop: 10 }}>
                <strong>Out-of-Bounds Guard Triggered:</strong> No welfare scheme matched your query, so JanSahayak cleared any previous scheme context rather than repeating a stale answer.
              </div>
            )}

            {/* Direct In-Chat Missing Document Upload Cards */}
            {lastVoiceResp?.missing_document_prompts && lastVoiceResp.missing_document_prompts.length > 0 && (
              <div className="alert alert-high" style={{ marginBottom: 14 }}>
                <strong>Missing Required Document(s) — Upload Right Here:</strong>
                {lastVoiceResp.missing_document_prompts.map((mp) => (
                  <div
                    key={mp.doc_type}
                    style={{
                      background: "#fff",
                      border: "1px solid var(--danger-border)",
                      borderRadius: 10,
                      padding: 10,
                      marginTop: 8,
                    }}
                  >
                    <div style={{ fontWeight: 700, color: "var(--text)" }}>
                      {mp.label_localized} ({mp.label_en})
                    </div>
                    <div style={{ fontSize: "0.82rem", color: "var(--muted)", marginBottom: 8 }}>
                      {mp.reason_localized || mp.reason_en}
                    </div>
                    <div style={{ display: "flex", flexWrap: "wrap", gap: 8, alignItems: "center" }}>
                      <input
                        type="file"
                        onChange={(e) =>
                          setInChatFiles((prev) => ({
                            ...prev,
                            [mp.doc_type]: e.target.files?.[0] || null,
                          }))
                        }
                      />
                      <button
                        className="btn btn-primary"
                        disabled={busy || !inChatFiles[mp.doc_type]}
                        onClick={() => void handleUploadMissingDocInChat(mp.doc_type)}
                      >
                        Upload {mp.label_en} (OCR) & Re-Check
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}

            {lastVoiceResp?.follow_up_questions && lastVoiceResp.follow_up_questions.length > 0 && (
              <div className="alert alert-med">
                <strong>Clarifying Follow-Up (only non-vault questions):</strong>
                <ul style={{ margin: "6px 0 0 18px", padding: 0 }}>
                  {lastVoiceResp.follow_up_questions.map((q) => (
                    <li key={q.field_key}>
                      {q.question_localized || q.question_hi}{" "}
                      <span style={{ color: "var(--muted)" }}>({q.question_en})</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}

            {lastVoiceResp?.matched_schemes?.map((ms) => (
              <div key={ms.slug} className="card" style={{ background: "var(--surface-alt)", marginBottom: 12 }}>
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <strong>
                    {ms.name_en} ({ms.name_hi})
                  </strong>
                  <span className={ms.verdict === "ELIGIBLE" ? "pill pill-ok" : "pill pill-med"}>
                    {ms.verdict}
                  </span>
                </div>
                <p style={{ margin: "6px 0", fontSize: "0.86rem" }}>
                  {ms.benefit_summary_hi || ms.benefit_summary_en}
                </p>
                <div style={{ fontSize: "0.82rem", marginBottom: 6 }}>
                  <strong>Already in Vault:</strong>{" "}
                  {ms.satisfied_docs_from_vault?.length > 0 ? (
                    ms.satisfied_docs_from_vault.map((d) => (
                      <span key={d} className="pill pill-ok" style={{ marginRight: 5 }}>
                        {d}
                      </span>
                    ))
                  ) : (
                    <span>None</span>
                  )}
                </div>
                {ms.missing_docs?.length > 0 && (
                  <div style={{ fontSize: "0.82rem", marginBottom: 6 }}>
                    <strong>Missing Docs:</strong>{" "}
                    {ms.missing_docs.map((d) => (
                      <span key={d} className="pill pill-high" style={{ marginRight: 5 }}>
                        {d}
                      </span>
                    ))}
                  </div>
                )}
                {ms.citations?.length > 0 && (
                  <div style={{ fontSize: "0.78rem", color: "var(--muted)", marginTop: 6 }}>
                    <strong>RAG Citations:</strong>
                    {ms.citations.map((c, i) => (
                      <div key={i}>
                        • [{c.scheme_slug} / {c.section}] (sim={c.similarity})
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ))}

            {lastVoiceResp?.application_draft && (
              <div className="alert alert-ok">
                <strong>Form Auto-Filled!</strong> Status:{" "}
                <span className="pill pill-ok">{lastVoiceResp.application_draft.status}</span>
                <div style={{ marginTop: 8 }}>
                  <button className="btn btn-primary" onClick={() => setTab("form")}>
                    Open Auto-Filled Form Preview →
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/* TAB 2: DOCUMENT LINE-UP & OCR VAULT */}
      {tab === "vault" && (
        <div>
          <div className="alert alert-ok">
            <strong>Document Line-Up (Upload Only What You Have):</strong> Core IDs + optional certificates (Caste Certificate if applicable, Ration Card, Samagra ID, Land Record, PAN). It is <strong>not necessary to upload everything</strong> upfront—when you speak to JanSahayak, it will automatically prompt you only if a chosen scheme needs a missing document.
          </div>

          <div className="grid-2">
            <div className="card">
              <h2>Document Line-Up Checklist</h2>
              {lineup.map((item) => (
                <div
                  key={item.doc_type}
                  className="card"
                  style={{ background: "var(--surface-alt)", marginBottom: 10, padding: 12 }}
                >
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                    <div>
                      <strong>
                        {item.label_en} ({item.label_hi})
                      </strong>
                      <span className="pill" style={{ marginLeft: 8 }}>
                        {item.is_optional_by_default ? "Optional / If Applicable" : "Core"}
                      </span>
                    </div>
                    <span
                      className={
                        item.status === "verified"
                          ? "pill pill-ok"
                          : item.status === "pending_verify"
                          ? "pill pill-med"
                          : "pill"
                      }
                    >
                      {item.status === "verified"
                        ? "Uploaded & Verified"
                        : item.status === "pending_verify"
                        ? "Needs Confirm"
                        : "Not Uploaded"}
                    </span>
                  </div>
                  <div style={{ fontSize: "0.8rem", color: "var(--muted)", margin: "4px 0 8px" }}>
                    {item.requirement_note_en}
                    {item.applicable_schemes?.length > 0 && (
                      <span> • Schemes: {item.applicable_schemes.join(", ")}</span>
                    )}
                  </div>
                  <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
                    <input
                      type="file"
                      accept="image/*,.pdf,.txt,.json"
                      disabled={busy}
                      onChange={(e) => {
                        const f = e.target.files?.[0];
                        if (f) void uploadSingleDoc(f, item.doc_type, true);
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>

            <div>
              <div className="card">
                <h2>Quick Auto-Detect OCR Upload</h2>
                <p style={{ fontSize: "0.84rem", color: "var(--muted)" }}>
                  Supports images (<code>.png</code>, <code>.jpg</code> via Gemini Vision or Windows OCR), PDFs, and text documents. Aadhaar numbers are masked automatically.
                </p>
                <form onSubmit={handleUploadDoc}>
                  <div style={{ marginBottom: 10 }}>
                    <label>Select Document File</label>
                    <input
                      type="file"
                      accept="image/*,.pdf,.txt,.json"
                      onChange={(e) => setUploadFile(e.target.files?.[0] || null)}
                    />
                  </div>
                  <div style={{ marginBottom: 10 }}>
                    <label>Document Type</label>
                    <select value={docTypeHint} onChange={(e) => setDocTypeHint(e.target.value)}>
                      <option value="auto">Auto-detect via OCR</option>
                      {lineup.map((l) => (
                        <option key={l.doc_type} value={l.doc_type}>
                          {l.label_en} ({l.doc_type})
                        </option>
                      ))}
                    </select>
                  </div>
                  <label style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
                    <input
                      type="checkbox"
                      checked={autoVerifyUpload}
                      onChange={(e) => setAutoVerifyUpload(e.target.checked)}
                    />
                    Auto-verify & merge OCR fields into Citizen Profile
                  </label>
                  <button className="btn btn-primary" type="submit" disabled={busy || !uploadFile}>
                    Upload & Extract via OCR
                  </button>
                </form>

                <hr style={{ margin: "18px 0", borderColor: "var(--border)" }} />
                <h3>Create New Citizen Profile</h3>
                <form onSubmit={handleCreateCitizen}>
                  <div style={{ marginBottom: 8 }}>
                    <label>Full Name</label>
                    <input
                      type="text"
                      placeholder="e.g., Kavita Sharma"
                      value={newCitizenName}
                      onChange={(e) => setNewCitizenName(e.target.value)}
                    />
                  </div>
                  <div style={{ display: "flex", gap: 8, marginBottom: 10 }}>
                    <div style={{ flex: 1 }}>
                      <label>State Code</label>
                      <input
                        type="text"
                        value={newCitizenState}
                        onChange={(e) => setNewCitizenState(e.target.value)}
                      />
                    </div>
                    <div style={{ flex: 1 }}>
                      <label>District</label>
                      <input
                        type="text"
                        value={newCitizenDistrict}
                        onChange={(e) => setNewCitizenDistrict(e.target.value)}
                      />
                    </div>
                  </div>
                  <button className="btn" type="submit" disabled={busy || !newCitizenName.trim()}>
                    + Create Citizen
                  </button>
                </form>
              </div>

              <div className="card">
                <h2>Extracted Vault Documents ({documents.length})</h2>
                {vaultWarnings.map((w, i) => (
                  <div key={i} className={`alert ${w.severity === "HIGH" ? "alert-high" : "alert-med"}`}>
                    <strong>[{w.severity}] {w.code}:</strong> {w.message_en}
                    <div style={{ fontSize: "0.82rem", marginTop: 2 }}>{w.message_hi}</div>
                  </div>
                ))}

                {documents.map((doc) => (
                  <div key={doc.id} className="card" style={{ background: "var(--surface-alt)", marginBottom: 12 }}>
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                      <strong>
                        {doc.doc_type.toUpperCase()} — {doc.original_filename}
                      </strong>
                      <span className={doc.is_verified_by_user ? "pill pill-ok" : "pill pill-med"}>
                        {doc.is_verified_by_user ? "Verified" : "Pending Confirm"}
                      </span>
                    </div>
                    <div style={{ fontSize: "0.8rem", color: "var(--muted)", marginTop: 4 }}>
                      Quality: {doc.image_quality} {doc.expires_at ? `• Expires: ${doc.expires_at}` : ""}
                    </div>
                    <pre className="json">{JSON.stringify(doc.extracted_data, null, 2)}</pre>
                    <div style={{ display: "flex", gap: 8, marginTop: 10 }}>
                      {!doc.is_verified_by_user && (
                        <button
                          className="btn btn-accent"
                          onClick={() => handleVerifyDoc(doc.id, true)}
                          disabled={busy}
                        >
                          Confirm & Merge to Profile
                        </button>
                      )}
                      <button
                        className="btn btn-danger"
                        onClick={() => handleDeleteDoc(doc.id)}
                        disabled={busy}
                      >
                        Delete
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 3: AUTO-FILLED FORM PREVIEW & PDF */}
      {tab === "form" && (
        <div className="grid-2">
          <div className="card">
            <h2>One-Click Vault Autofill ({schemes.length} Schemes)</h2>
            <div style={{ marginBottom: 8 }}>
              <label>Filter Any of {schemes.length} MyScheme Programs</label>
              <input
                type="text"
                placeholder="Search e.g. kisan, scholarship, matsya, mudra, widow..."
                value={schemeFilter}
                onChange={(e) => setSchemeFilter(e.target.value)}
              />
            </div>
            <div style={{ marginBottom: 10 }}>
              <label>Target Welfare Scheme</label>
              <select
                value={selectedSchemeSlug}
                onChange={(e) => setSelectedSchemeSlug(e.target.value)}
              >
                {schemes
                  .filter((s) => {
                    const q = schemeFilter.trim().toLowerCase();
                    if (!q) return true;
                    return (
                      s.slug.toLowerCase().includes(q) ||
                      s.name_en.toLowerCase().includes(q) ||
                      (s.category || "").toLowerCase().includes(q)
                    );
                  })
                  .slice(0, 120)
                  .map((s) => (
                    <option key={s.slug} value={s.slug}>
                      {s.name_en} ({s.state_code})
                    </option>
                  ))}
              </select>
            </div>
            <button className="btn btn-primary" onClick={handleAutofill} disabled={busy || !selectedCitizenId}>
              Auto-Fill Form from Document Vault
            </button>

            <hr style={{ margin: "18px 0", borderColor: "var(--border)" }} />
            <h3>Citizen Applications ({applications.length})</h3>
            {applications.map((a) => (
              <div
                key={a.id}
                onClick={() => setActiveApp(a)}
                style={{
                  padding: 10,
                  border: activeApp?.id === a.id ? "2px solid var(--primary)" : "1px solid var(--border)",
                  borderRadius: 10,
                  marginBottom: 8,
                  cursor: "pointer",
                }}
              >
                <div style={{ display: "flex", justifyContent: "space-between" }}>
                  <strong>{a.scheme_name_en || a.scheme_slug}</strong>
                  <span className={riskPillClass(a.risk_level)}>
                    {a.status.toUpperCase()} • {a.risk_level}
                  </span>
                </div>
                {a.tracking_ref && (
                  <div style={{ fontSize: "0.8rem", color: "var(--ok-text)" }}>
                    Tracking Ref: {a.tracking_ref}
                  </div>
                )}
              </div>
            ))}
          </div>

          <div className="card">
            <h2>Application Preview & Provenance</h2>
            {!activeApp ? (
              <p style={{ color: "var(--muted)" }}>
                Select an existing application or trigger Auto-Fill from the left or Voice Copilot.
              </p>
            ) : (
              <>
                <div style={{ display: "flex", justifyContent: "space-between", marginBottom: 10 }}>
                  <div>
                    <strong>{activeApp.scheme_name_en || activeApp.scheme_slug}</strong>
                    {activeApp.tracking_ref && (
                      <div style={{ fontSize: "0.84rem", color: "var(--ok-text)" }}>
                        Tracking ID: <strong>{activeApp.tracking_ref}</strong>
                      </div>
                    )}
                  </div>
                  <span className={riskPillClass(activeApp.risk_level)}>
                    {activeApp.status.toUpperCase()} • Risk: {activeApp.risk_level}
                  </span>
                </div>

                {activeApp.rejection_risks?.map((r, i) => (
                  <div
                    key={i}
                    className={`alert ${r.severity === "HIGH" ? "alert-high" : "alert-med"}`}
                  >
                    <strong>[{r.severity}] {r.code}:</strong> {r.message_en}
                  </div>
                ))}

                {Object.keys(editedFields).map((key) => {
                  const prov = activeApp.field_provenance?.[key];
                  return (
                    <div key={key} style={{ marginBottom: 10 }}>
                      <div style={{ display: "flex", justifyContent: "space-between" }}>
                        <label>{key}</label>
                        {prov && (
                          <span className="pill">
                            {prov.source} ({Math.round((prov.confidence || 1) * 100)}%)
                          </span>
                        )}
                      </div>
                      <input
                        type="text"
                        disabled={activeApp.status === "submitted"}
                        value={editedFields[key] ?? ""}
                        onChange={(e) =>
                          setEditedFields((prev) => ({ ...prev, [key]: e.target.value }))
                        }
                      />
                    </div>
                  );
                })}

                {activeApp.risk_level === "MEDIUM" && activeApp.status !== "submitted" && (
                  <label style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 10 }}>
                    <input
                      type="checkbox"
                      checked={ackMediumRisk}
                      onChange={(e) => setAckMediumRisk(e.target.checked)}
                    />
                    Acknowledge medium warning before submitting
                  </label>
                )}

                <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginTop: 12 }}>
                  {activeApp.status !== "submitted" && (
                    <>
                      <button className="btn" onClick={handleSaveAppEdits} disabled={busy}>
                        Save Edits
                      </button>
                      <button className="btn btn-accent" onClick={handleSubmitApp} disabled={busy}>
                        Submit Application
                      </button>
                    </>
                  )}
                  <button className="btn btn-primary" onClick={handleDownloadPDF}>
                    Download PDF Packet
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}

      {/* TAB 4: CSC BATCH DASHBOARD */}
      {tab === "csc" && (
        <div>
          {role !== "csc_operator" ? (
            <div className="alert alert-med">
              Switch <strong>Active Role</strong> in the top bar to{" "}
              <strong>CSC / Jan Seva Operator</strong> to access batch operator controls.
            </div>
          ) : (
            <>
              {cscData && (
                <div className="grid-kpis">
                  <div className="kpi">
                    <div className="num">{cscData.kpis.total_citizens}</div>
                    <div className="lbl">Citizens in Queue</div>
                  </div>
                  <div className="kpi">
                    <div className="num">{cscData.kpis.total_documents}</div>
                    <div className="lbl">Vault Docs Indexed</div>
                  </div>
                  <div className="kpi">
                    <div className="num">{cscData.kpis.ready_applications}</div>
                    <div className="lbl">Ready Applications</div>
                  </div>
                  <div className="kpi">
                    <div className="num">{cscData.kpis.submitted_applications}</div>
                    <div className="lbl">Submitted</div>
                  </div>
                  <div className="kpi">
                    <div className="num">{cscData.kpis.high_risk_alerts_caught}</div>
                    <div className="lbl">Rejection Risks Caught</div>
                  </div>
                </div>
              )}

              <div className="card">
                <h2>Concurrent CSC Batch Document Upload (Go errgroup)</h2>
                <form
                  onSubmit={handleBatchUpload}
                  style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}
                >
                  <input
                    type="file"
                    multiple
                    onChange={(e) => setBatchFiles(Array.from(e.target.files || []))}
                  />
                  <button
                    className="btn btn-primary"
                    type="submit"
                    disabled={busy || !selectedCitizenId || batchFiles.length === 0}
                  >
                    Upload {batchFiles.length} Files in Parallel ({selectedCitizen?.full_name})
                  </button>
                </form>
                {batchMessage && (
                  <div className="alert alert-ok" style={{ marginTop: 10 }}>
                    {batchMessage}
                  </div>
                )}
              </div>

              <div className="card">
                <h2>Applicant Queue & Pre-Submission Rejection Check</h2>
                <table>
                  <thead>
                    <tr>
                      <th>Citizen</th>
                      <th>Vault Docs</th>
                      <th>Eligible Schemes</th>
                      <th>Rejection Risk</th>
                      <th>Action</th>
                    </tr>
                  </thead>
                  <tbody>
                    {cscData?.citizen_queue.map((row) => (
                      <tr key={row.citizen_id}>
                        <td>
                          <strong>{row.full_name}</strong>
                          <div style={{ fontSize: "0.78rem", color: "var(--muted)" }}>
                            {row.district}, {row.state_code}
                          </div>
                        </td>
                        <td>
                          {row.uploaded_doc_types.map((dt) => (
                            <span key={dt} className="pill" style={{ marginRight: 4, marginBottom: 4 }}>
                              {dt}
                            </span>
                          ))}
                        </td>
                        <td>{row.eligible_schemes?.join(", ") || "—"}</td>
                        <td>
                          <span className={riskPillClass(row.risk_level)}>{row.risk_level}</span>
                          {row.warnings?.map((w, idx) => (
                            <div
                              key={idx}
                              style={{ fontSize: "0.76rem", color: "var(--danger-text)", marginTop: 4 }}
                            >
                              • {w.code}: {w.message_en}
                            </div>
                          ))}
                        </td>
                        <td>
                          <button
                            className="btn"
                            onClick={() => {
                              setSelectedCitizenId(row.citizen_id);
                              setTab("voice");
                            }}
                          >
                            Open Copilot
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </div>
      )}

      {/* TAB 5: RAG EXPLORER */}
      {tab === "rag" && (
        <div className="card">
          <h2>RAG Vector Similarity Explorer (GET /api/v1/rag/search)</h2>
          <form onSubmit={handleRAGSearch} style={{ display: "flex", gap: 8, marginBottom: 14 }}>
            <input
              type="text"
              value={ragQuery}
              onChange={(e) => setRagQuery(e.target.value)}
              placeholder="Search official schemes in Hindi, Marathi, Tamil, Telugu, Bengali, or English..."
            />
            <button className="btn btn-primary" type="submit" disabled={busy}>
              Search Vector Chunks
            </button>
          </form>

          {ragChunks.map((ch) => (
            <div key={ch.id} className="card" style={{ background: "var(--surface-alt)", marginBottom: 10 }}>
              <div style={{ display: "flex", justifyContent: "space-between" }}>
                <strong>
                  {ch.scheme_name_en} ({ch.scheme_slug}) — {ch.section_title}
                </strong>
                <span className="pill pill-ok">
                  cos sim: {((ch.similarity ?? 0) * 100).toFixed(1)}%
                </span>
              </div>
              <pre style={{ whiteSpace: "pre-wrap", fontSize: "0.84rem", margin: "8px 0 0" }}>
                {ch.content}
              </pre>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
