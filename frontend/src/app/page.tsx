"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import type {
  Application,
  CitizenDocument,
  CitizenSummary,
  CSCDashboardResponse,
  DemoRole,
  HealthResponse,
  Scheme,
  SchemeChunk,
  ValidationWarning,
  VoiceTurnResponse,
} from "@/types/api";

type TabKey = "voice" | "vault" | "form" | "csc" | "rag";

interface ChatMessage {
  role: "user" | "assistant";
  hi: string;
  en?: string;
  speechText?: string;
  intent?: string;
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

  const [citizens, setCitizens] = useState<CitizenSummary[]>([]);
  const [selectedCitizenId, setSelectedCitizenId] = useState<string>("");
  const [schemes, setSchemes] = useState<Scheme[]>([]);

  // Vault state
  const [documents, setDocuments] = useState<CitizenDocument[]>([]);
  const [vaultWarnings, setVaultWarnings] = useState<ValidationWarning[]>([]);
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [docTypeHint, setDocTypeHint] = useState<string>("auto");
  const [autoVerifyUpload, setAutoVerifyUpload] = useState<boolean>(false);
  const [busy, setBusy] = useState<boolean>(false);

  // New citizen quick creator
  const [newCitizenName, setNewCitizenName] = useState("");
  const [newCitizenState, setNewCitizenState] = useState("MP");
  const [newCitizenDistrict, setNewCitizenDistrict] = useState("Sehore");

  // Voice copilot state
  const [lang, setLang] = useState<"hi-IN" | "en-IN">("hi-IN");
  const [transcriptInput, setTranscriptInput] = useState("");
  const [conversationId, setConversationId] = useState<string | undefined>(undefined);
  const [chatHistory, setChatHistory] = useState<ChatMessage[]>([]);
  const [lastVoiceResp, setLastVoiceResp] = useState<VoiceTurnResponse | null>(null);
  const [listening, setListening] = useState(false);
  const [recordingAudio, setRecordingAudio] = useState(false);
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const audioChunksRef = useRef<Blob[]>([]);

  // Applications & Autofill preview state
  const [applications, setApplications] = useState<Application[]>([]);
  const [activeApp, setActiveApp] = useState<Application | null>(null);
  const [editedFields, setEditedFields] = useState<Record<string, string>>({});
  const [selectedSchemeSlug, setSelectedSchemeSlug] = useState<string>("pm-kisan");
  const [ackMediumRisk, setAckMediumRisk] = useState<boolean>(false);

  // CSC Dashboard & Batch upload state
  const [cscData, setCscData] = useState<CSCDashboardResponse | null>(null);
  const [batchFiles, setBatchFiles] = useState<File[]>([]);
  const [batchMessage, setBatchMessage] = useState<string>("");

  // RAG explorer state
  const [ragQuery, setRagQuery] = useState<string>("किसान सम्मान निधि पात्रता");
  const [ragChunks, setRagChunks] = useState<SchemeChunk[]>([]);

  const selectedCitizen = citizens.find((c) => c.id === selectedCitizenId) || null;

  const notifyError = (err: unknown) => {
    setErrorBanner(err instanceof Error ? err.message : String(err));
  };

  const loadBaseData = useCallback(async (activeRole: DemoRole) => {
    try {
      setErrorBanner("");
      const [h, sc, ct] = await Promise.all([
        api.getHealth(),
        api.listSchemes(activeRole),
        api.listCitizens(activeRole),
      ]);
      setHealth(h);
      setSchemes(sc.schemes || []);
      setCitizens(ct.citizens || []);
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
        const [docsRes, appsRes] = await Promise.all([
          api.listDocuments(activeRole, citizenId),
          api.listApplications(activeRole, citizenId),
        ]);
        setDocuments(docsRes.documents || []);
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
    if (selectedCitizenId) {
      setConversationId(undefined);
      setChatHistory([]);
      setLastVoiceResp(null);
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

  const speakText = (text: string) => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    window.speechSynthesis.cancel();
    const utter = new SpeechSynthesisUtterance(text);
    utter.lang = lang;
    window.speechSynthesis.speak(utter);
  };

  const handleSendVoiceTurn = async (textOverride?: string) => {
    const text = (textOverride ?? transcriptInput).trim();
    if (!text || !selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      setChatHistory((prev) => [...prev, { role: "user", hi: text }]);
      setTranscriptInput("");
      const resp = await api.voiceTurn(role, {
        citizen_id: selectedCitizenId,
        conversation_id: conversationId,
        transcript: text,
        language: lang,
      });
      setConversationId(resp.conversation_id);
      setLastVoiceResp(resp);
      setChatHistory((prev) => [
        ...prev,
        {
          role: "assistant",
          hi: resp.reply_hi,
          en: resp.reply_en,
          speechText: resp.speech_text,
          intent: resp.intent,
        },
      ]);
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

  const startWebSpeech = () => {
    const win = window as unknown as {
      SpeechRecognition?: new () => SpeechRecognitionInstance;
      webkitSpeechRecognition?: new () => SpeechRecognitionInstance;
    };
    const SR = win.SpeechRecognition || win.webkitSpeechRecognition;
    if (!SR) {
      setErrorBanner(
        "Web Speech API not supported in this browser; use the Record Audio Fallback button or type below."
      );
      return;
    }
    const rec = new SR();
    rec.lang = lang;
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
          setChatHistory((prev) => [
            ...prev,
            { role: "user", hi: resp.transcribed_text || "[Audio Clip]" },
            {
              role: "assistant",
              hi: resp.reply_hi,
              en: resp.reply_en,
              speechText: resp.speech_text,
              intent: resp.intent,
            },
          ]);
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

  const handleUploadDoc = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!uploadFile || !selectedCitizenId) return;
    setBusy(true);
    setErrorBanner("");
    try {
      await api.uploadDocument(
        role,
        selectedCitizenId,
        uploadFile,
        docTypeHint,
        autoVerifyUpload
      );
      setUploadFile(null);
      setStatusBanner("Document uploaded, OCR extracted, and saved to Vault.");
      await loadCitizenDetails(role, selectedCitizenId);
      await loadBaseData(role);
    } catch (err) {
      notifyError(err);
    } finally {
      setBusy(false);
    }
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
        else if (v !== "" && !Number.isNaN(Number(v)) && (k.includes("income") || k.includes("amount") || k.includes("area") || k.includes("count")))
          coerced[k] = Number(v);
        else coerced[k] = v;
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
      setStatusBanner(
        `Submitted! Tracking Reference: ${res.application.tracking_ref}`
      );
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
            Pre-Uploaded Document Vault • Vernacular RAG Copilot • Zero-Typing Autofill & CSC Batch Mode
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
            <select
              value={role}
              onChange={(e) => setRole(e.target.value as DemoRole)}
            >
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
          1. Voice Copilot & RAG
        </button>
        <button className={`tab ${tab === "vault" ? "active" : ""}`} onClick={() => setTab("vault")}>
          2. Document Vault ({documents.length})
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

      {/* TAB 1: VOICE COPILOT */}
      {tab === "voice" && (
        <div className="grid-2">
          <div className="card">
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <h2>Conversational Voice Assistant</h2>
              <select
                style={{ width: "auto" }}
                value={lang}
                onChange={(e) => setLang(e.target.value as "hi-IN" | "en-IN")}
              >
                <option value="hi-IN">Hindi (hi-IN)</option>
                <option value="en-IN">English (en-IN)</option>
              </select>
            </div>

            {selectedCitizen && (
              <p style={{ fontSize: "0.86rem", color: "var(--muted)" }}>
                Vault pre-loaded for <strong>{selectedCitizen.full_name}</strong>:{" "}
                {selectedCitizen.uploaded_doc_types.length > 0
                  ? selectedCitizen.uploaded_doc_types.join(", ")
                  : "No docs yet"}
              </p>
            )}

            <div className="chip-row">
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("PM-KISAN ke liye apply kar do")}
              >
                &ldquo;PM-KISAN ke liye apply kar do&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Nahi, koi sarkari naukri ya tax payer nahi hai")}
              >
                &ldquo;Nahi, koi sarkari naukri nahi hai&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Mere liye kaunsi sarkari yojana hai?")}
              >
                &ldquo;Mere liye kaunsi yojana hai?&rdquo;
              </button>
              <button
                className="chip"
                onClick={() => handleSendVoiceTurn("Haan submit kar do")}
              >
                &ldquo;Haan submit kar do&rdquo;
              </button>
            </div>

            <div className="chat-box">
              {chatHistory.length === 0 && (
                <div style={{ color: "var(--muted)", fontSize: "0.88rem" }}>
                  Speak or click a quick Hindi command above. JanSahayak checks your pre-uploaded Document Vault first so it never asks for uploaded docs again!
                </div>
              )}
              {chatHistory.map((m, idx) => (
                <div key={idx} className={`msg ${m.role === "user" ? "msg-user" : "msg-bot"}`}>
                  <div>
                    <strong>{m.role === "user" ? "Citizen" : "JanSahayak"}:</strong> {m.hi}
                  </div>
                  {m.en && (
                    <div style={{ fontSize: "0.82rem", color: "var(--muted)", marginTop: 4 }}>
                      {m.en}
                    </div>
                  )}
                  {m.speechText && (
                    <button
                      className="btn"
                      style={{ marginTop: 6, padding: "4px 9px", fontSize: "0.76rem" }}
                      onClick={() => speakText(m.speechText!)}
                    >
                      Play Voice (TTS)
                    </button>
                  )}
                </div>
              ))}
            </div>

            <div style={{ display: "flex", gap: 8, marginBottom: 10 }}>
              <button className="btn btn-primary" onClick={startWebSpeech} disabled={busy || listening}>
                {listening ? "Listening..." : "Speak (Web Speech)"}
              </button>
              <button
                className={`btn ${recordingAudio ? "btn-danger" : ""}`}
                onClick={toggleAudioRecording}
                disabled={busy}
              >
                {recordingAudio ? "Stop & Send Audio" : "Record Audio Fallback"}
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                void handleSendVoiceTurn();
              }}
              style={{ display: "flex", gap: 8 }}
            >
              <input
                type="text"
                placeholder="Speak or type in Hindi / Hinglish / English..."
                value={transcriptInput}
                onChange={(e) => setTranscriptInput(e.target.value)}
              />
              <button className="btn btn-accent" type="submit" disabled={busy || !transcriptInput.trim()}>
                Send
              </button>
            </form>
          </div>

          <div className="card">
            <h2>RAG Eligibility & Vault Match</h2>
            {!lastVoiceResp && (
              <p style={{ color: "var(--muted)", fontSize: "0.9rem" }}>
                Send a voice command to inspect matched schemes, satisfied vault documents, citations from official guidelines, and auto-filled drafts.
              </p>
            )}

            {lastVoiceResp?.follow_up_questions && lastVoiceResp.follow_up_questions.length > 0 && (
              <div className="alert alert-med">
                <strong>Clarifying Follow-Up (only non-vault questions):</strong>
                <ul style={{ margin: "6px 0 0 18px", padding: 0 }}>
                  {lastVoiceResp.follow_up_questions.map((q) => (
                    <li key={q.field_key}>
                      {q.question_hi} <span style={{ color: "var(--muted)" }}>({q.question_en})</span>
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
                <strong>Form Auto-Filled Automatically!</strong> Status:{" "}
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

      {/* TAB 2: DOCUMENT VAULT */}
      {tab === "vault" && (
        <div className="grid-2">
          <div className="card">
            <h2>Upload Document to Citizen Vault</h2>
            <p style={{ fontSize: "0.85rem", color: "var(--muted)" }}>
              Upload Aadhaar, Bank Passbook, Land Record, or Income Certificate once. OCR extracts structured fields, masks Aadhaar numbers, and detects mismatches/expiry.
            </p>
            <form onSubmit={handleUploadDoc}>
              <div style={{ marginBottom: 10 }}>
                <label>Document File (Image, PDF, or text test doc)</label>
                <input
                  type="file"
                  onChange={(e) => setUploadFile(e.target.files?.[0] || null)}
                />
              </div>
              <div style={{ marginBottom: 10 }}>
                <label>Document Type Hint</label>
                <select value={docTypeHint} onChange={(e) => setDocTypeHint(e.target.value)}>
                  <option value="auto">Auto-detect via OCR</option>
                  <option value="aadhaar">Aadhaar Card</option>
                  <option value="bank_passbook">Bank Passbook</option>
                  <option value="land_record">Land Record (Khatauni / 7-12)</option>
                  <option value="income_certificate">Income Certificate</option>
                  <option value="caste_certificate">Caste Certificate</option>
                  <option value="ration_card">Ration Card</option>
                  <option value="pan">PAN Card</option>
                </select>
              </div>
              <label style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
                <input
                  type="checkbox"
                  checked={autoVerifyUpload}
                  onChange={(e) => setAutoVerifyUpload(e.target.checked)}
                />
                Auto-verify & merge into Citizen Profile immediately
              </label>
              <button className="btn btn-primary" type="submit" disabled={busy || !uploadFile}>
                Upload & Extract OCR
              </button>
            </form>

            <hr style={{ margin: "20px 0", borderColor: "var(--border)" }} />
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
            <h2>Saved Vault Documents ({documents.length})</h2>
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
      )}

      {/* TAB 3: AUTO-FILLED FORM PREVIEW & PDF */}
      {tab === "form" && (
        <div className="grid-2">
          <div className="card">
            <h2>One-Click Vault Autofill</h2>
            <div style={{ marginBottom: 10 }}>
              <label>Target Welfare Scheme</label>
              <select
                value={selectedSchemeSlug}
                onChange={(e) => setSelectedSchemeSlug(e.target.value)}
              >
                {schemes.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.name_en} ({s.name_hi})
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
                <form onSubmit={handleBatchUpload} style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}>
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
                {batchMessage && <div className="alert alert-ok" style={{ marginTop: 10 }}>{batchMessage}</div>}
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
                            <div key={idx} style={{ fontSize: "0.76rem", color: "var(--danger-text)", marginTop: 4 }}>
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
              placeholder="Search official schemes in Hindi, Hinglish, or English..."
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
