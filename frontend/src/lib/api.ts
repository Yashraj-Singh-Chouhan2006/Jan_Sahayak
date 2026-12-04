import type {
  AIStatusResponse,
  Application,
  AuthConfigResponse,
  AuthMeResponse,
  AuthSessionResponse,
  CitizenDocument,
  CitizenSummary,
  CSCDashboardResponse,
  DemoRole,
  DocumentLineupItem,
  HealthResponse,
  LanguageSpec,
  PortalRegistryEntry,
  PortalSessionPlan,
  Scheme,
  SchemeChunk,
  SendOTPResponse,
  ValidationWarning,
  VoiceTurnResponse,
} from "@/types/api";

export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE_URL?.replace(/\/$/, "") || "http://localhost:8080";

const TOKEN_STORAGE_KEY = "js_auth_token";

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(fn: (() => void) | null) {
  unauthorizedHandler = fn;
}

export function getAuthToken(): string {
  if (typeof window === "undefined") return "";
  try {
    return localStorage.getItem(TOKEN_STORAGE_KEY) || "";
  } catch {
    return "";
  }
}

export function setAuthToken(token: string) {
  if (typeof window === "undefined") return;
  try {
    if (token) {
      localStorage.setItem(TOKEN_STORAGE_KEY, token);
    } else {
      localStorage.removeItem(TOKEN_STORAGE_KEY);
    }
  } catch {
    // ignore storage errors
  }
}

function buildAuthHeaders(role?: DemoRole, existing?: HeadersInit): Headers {
  const headers = new Headers(existing);
  const token = getAuthToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  } else if (role) {
    headers.set("X-Demo-Role", role);
  }
  return headers;
}

async function request<T>(
  path: string,
  role?: DemoRole,
  init: RequestInit = {},
  options: { skipAuth?: boolean; timeoutMs?: number } = {}
): Promise<T> {
  const headers = options.skipAuth
    ? new Headers(init.headers)
    : buildAuthHeaders(role, init.headers);

  if (!(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const timeoutMs = options.timeoutMs ?? (init.body instanceof FormData ? 45000 : 25000);
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);

  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, {
      ...init,
      headers,
      cache: "no-store",
      signal: init.signal || controller.signal,
    });
  } catch (err) {
    if (err instanceof Error && err.name === "AbortError") {
      throw new Error("Request timed out — please check your network or local backend and try again.");
    }
    throw err;
  } finally {
    clearTimeout(timer);
  }

  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const errBody = await res.json();
      if (errBody?.error?.message) {
        msg = `${errBody.error.code}: ${errBody.error.message}${
          errBody.error.details ? ` (${errBody.error.details})` : ""
        }`;
      }
    } catch {
      // keep status text
    }
    if (res.status === 401 && !options.skipAuth && unauthorizedHandler) {
      unauthorizedHandler();
    }
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

export const api = {
  getHealth: () =>
    fetch(`${API_BASE}/healthz`, { cache: "no-store" }).then((r) => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      return r.json() as Promise<HealthResponse>;
    }),

  getAIStatus: () =>
    request<AIStatusResponse>("/api/v1/system/ai", undefined, {}, { skipAuth: true }),

  configureAI: (role: DemoRole | undefined, payload: { gemini_api_key: string; model?: string }) =>
    request<AIStatusResponse>("/api/v1/system/ai", role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  // --- Auth & OTP ---
  getAuthConfig: () =>
    request<AuthConfigResponse>("/api/v1/auth/config", undefined, {}, { skipAuth: true }),

  sendOTP: (phone: string, role: DemoRole) =>
    request<SendOTPResponse>(
      "/api/v1/auth/otp/send",
      undefined,
      {
        method: "POST",
        body: JSON.stringify({ phone, role }),
      },
      { skipAuth: true }
    ),

  verifyOTP: (payload: {
    challenge_id: string;
    phone: string;
    otp: string;
    role: DemoRole;
    full_name?: string;
  }) =>
    request<AuthSessionResponse>(
      "/api/v1/auth/otp/verify",
      undefined,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
      { skipAuth: true }
    ),

  verifyFirebaseToken: (payload: {
    id_token: string;
    role: DemoRole;
    full_name?: string;
  }) =>
    request<AuthSessionResponse>(
      "/api/v1/auth/firebase",
      undefined,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
      { skipAuth: true }
    ),

  getMe: () => request<AuthMeResponse>("/api/v1/auth/me"),

  logout: () =>
    request<{ logged_out: boolean }>(
      "/api/v1/auth/logout",
      undefined,
      { method: "POST" },
      { skipAuth: true }
    ).finally(() => setAuthToken("")),

  // --- Public Discovery ---
  listSchemes: (role?: DemoRole, params?: { q?: string; state?: string; category?: string }) => {
    const qs = new URLSearchParams();
    if (params?.q) qs.set("q", params.q);
    if (params?.state) qs.set("state", params.state);
    if (params?.category) qs.set("category", params.category);
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return request<{ schemes: Scheme[] }>(`/api/v1/schemes${suffix}`, role, {}, { skipAuth: true });
  },

  getSchemeBySlug: (slug: string) =>
    request<{ scheme: Scheme }>(
      `/api/v1/schemes/${encodeURIComponent(slug)}`,
      undefined,
      {},
      { skipAuth: true }
    ),

  listLanguages: (role?: DemoRole) =>
    request<{ languages: LanguageSpec[] }>("/api/v1/languages", role, {}, { skipAuth: true }),

  // --- Protected Citizen, Vault, RAG, Voice & Autofill APIs ---
  getCitizenLineup: (role: DemoRole | undefined, citizenId: string) =>
    request<{
      lineup: DocumentLineupItem[];
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/citizens/${citizenId}/lineup`, role),

  searchRAG: (role: DemoRole | undefined, q: string, citizenId?: string, limit = 8) =>
    request<{ query: string; chunks: SchemeChunk[] }>(
      `/api/v1/rag/search?q=${encodeURIComponent(q)}${
        citizenId ? `&citizen_id=${encodeURIComponent(citizenId)}` : ""
      }&limit=${limit}`,
      role
    ),

  listCitizens: (role?: DemoRole) =>
    request<{ citizens: CitizenSummary[] }>("/api/v1/citizens", role),

  getCitizen: (role: DemoRole | undefined, citizenId: string) =>
    request<{ citizen: CitizenSummary }>(`/api/v1/citizens/${citizenId}`, role),

  createCitizen: (
    role: DemoRole | undefined,
    payload: {
      full_name: string;
      phone?: string;
      state_code: string;
      district: string;
      preferred_lang?: string;
      consent_given: boolean;
      profile_data?: Record<string, unknown>;
    }
  ) =>
    request<{ citizen: CitizenSummary }>("/api/v1/citizens", role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  updateCitizen: (
    role: DemoRole | undefined,
    citizenId: string,
    payload: {
      full_name?: string;
      phone?: string;
      state_code?: string;
      district?: string;
      preferred_lang?: string;
      profile_data?: Record<string, unknown>;
    }
  ) =>
    request<{ citizen: CitizenSummary }>(`/api/v1/citizens/${citizenId}`, role, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),

  deleteCitizen: (role: DemoRole | undefined, citizenId: string) =>
    request<{ deleted: boolean; citizen_id: string; docs_purged: number }>(
      `/api/v1/citizens/${citizenId}`,
      role,
      { method: "DELETE" }
    ),

  listDocuments: (role: DemoRole | undefined, citizenId: string) =>
    request<{
      documents: CitizenDocument[];
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/citizens/${citizenId}/documents`, role),

  uploadDocument: (
    role: DemoRole | undefined,
    citizenId: string,
    file: File,
    docTypeHint: string,
    autoVerify: boolean
  ) => {
    const fd = new FormData();
    fd.append("file", file);
    if (docTypeHint) fd.append("doc_type_hint", docTypeHint);
    fd.append("auto_verify", String(autoVerify));
    return request<{
      document: CitizenDocument;
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/citizens/${citizenId}/documents`, role, {
      method: "POST",
      body: fd,
    });
  },

  verifyDocument: (
    role: DemoRole | undefined,
    docId: string,
    verified: boolean,
    overrides?: Record<string, unknown>
  ) =>
    request<{
      document: CitizenDocument;
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/documents/${docId}/verify`, role, {
      method: "PATCH",
      body: JSON.stringify({ is_verified_by_user: verified, overrides }),
    }),

  deleteDocument: (role: DemoRole | undefined, docId: string) =>
    request<{ deleted: boolean }>(`/api/v1/documents/${docId}`, role, {
      method: "DELETE",
    }),

  voiceTurn: (
    role: DemoRole | undefined,
    payload: {
      citizen_id: string;
      conversation_id?: string;
      transcript: string;
      language: string;
      answers?: Record<string, unknown>;
    }
  ) =>
    request<VoiceTurnResponse>("/api/v1/voice/turn", role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  voiceTurnAudio: (
    role: DemoRole | undefined,
    citizenId: string,
    audioBlob: Blob,
    language: string,
    conversationId?: string
  ) => {
    const fd = new FormData();
    fd.append("citizen_id", citizenId);
    fd.append("language", language);
    if (conversationId) fd.append("conversation_id", conversationId);
    fd.append("audio", audioBlob, "voice.webm");
    return request<VoiceTurnResponse>("/api/v1/voice/turn-audio", role, {
      method: "POST",
      body: fd,
    });
  },

  autofillApplication: (
    role: DemoRole | undefined,
    citizenId: string,
    schemeSlug: string,
    conversationId?: string,
    extraAnswers?: Record<string, unknown>
  ) =>
    request<{ application: Application }>("/api/v1/applications/autofill", role, {
      method: "POST",
      body: JSON.stringify({
        citizen_id: citizenId,
        scheme_slug: schemeSlug,
        conversation_id: conversationId,
        extra_answers: extraAnswers,
      }),
    }),

  listApplications: (role: DemoRole | undefined, citizenId?: string) =>
    request<{ applications: Application[] }>(
      `/api/v1/applications${citizenId ? `?citizen_id=${encodeURIComponent(citizenId)}` : ""}`,
      role
    ),

  updateApplication: (
    role: DemoRole | undefined,
    appId: string,
    formData: Record<string, unknown>
  ) =>
    request<{ application: Application }>(
      `/api/v1/applications/${appId}`,
      role,
      {
        method: "PATCH",
        body: JSON.stringify({ form_data: formData }),
      }
    ),

  submitApplication: (
    role: DemoRole | undefined,
    appId: string,
    acknowledgeMediumRisk = false
  ) =>
    request<{ application: Application }>(
      `/api/v1/applications/${appId}/submit`,
      role,
      {
        method: "POST",
        body: JSON.stringify({
          acknowledge_medium_risk: acknowledgeMediumRisk,
        }),
      }
    ),

  downloadApplicationPDF: async (role: DemoRole | undefined, appId: string) => {
    const res = await fetch(`${API_BASE}/api/v1/applications/${appId}/pdf`, {
      headers: buildAuthHeaders(role),
    });
    if (!res.ok) {
      throw new Error(`Failed to download PDF (${res.status})`);
    }
    return res.blob();
  },

  getPortalRegistry: (slug: string) =>
    request<{ entry: PortalRegistryEntry }>(`/api/v1/portal-registry/${encodeURIComponent(slug)}`),

  preparePortalSession: (
    role: DemoRole | undefined,
    appId: string,
    payload: {
      portal_consent: boolean;
      rural_urban?: string;
      acknowledge_medium_risks?: boolean;
    }
  ) =>
    request<{
      application: Application;
      session_plan: PortalSessionPlan;
      registry_entry: PortalRegistryEntry;
    }>(`/api/v1/applications/${appId}/portal-session/prepare`, role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  updatePortalSessionState: (
    role: DemoRole | undefined,
    appId: string,
    targetState: string,
    errorMessage?: string
  ) =>
    request<{ application: Application }>(
      `/api/v1/applications/${appId}/portal-session/state`,
      role,
      {
        method: "POST",
        body: JSON.stringify({
          target_state: targetState,
          error_message: errorMessage,
        }),
      }
    ),

  confirmPortalSubmission: (
    role: DemoRole | undefined,
    appId: string,
    payload: {
      final_review_approved: boolean;
      external_ref: string;
      portal_name?: string;
      portal_url?: string;
      acknowledgement_text?: string;
      status_verification_source?: string;
    }
  ) =>
    request<{ application: Application }>(
      `/api/v1/applications/${appId}/portal-session/confirm`,
      role,
      {
        method: "POST",
        body: JSON.stringify(payload),
      }
    ),

  getCSCDashboard: (role?: DemoRole) =>
    request<CSCDashboardResponse>("/api/v1/csc/dashboard", role),

  cscBatchUpload: (
    role: DemoRole | undefined,
    citizenId: string,
    files: File[],
    autoVerify: boolean
  ) => {
    const fd = new FormData();
    fd.append("citizen_id", citizenId);
    fd.append("auto_verify", String(autoVerify));
    files.forEach((f) => fd.append("files", f));
    return request<{
      results: Array<{
        filename: string;
        success: boolean;
        document?: CitizenDocument;
        error?: string;
      }>;
      citizen: CitizenSummary;
    }>("/api/v1/csc/batch-upload", role, {
      method: "POST",
      body: fd,
    });
  },
};
