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

const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE_URL?.replace(/\/$/, "") || "http://localhost:8080";

async function request<T>(
  path: string,
  role: DemoRole,
  init: RequestInit = {}
): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("X-Demo-Role", role);
  if (!(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers,
    cache: "no-store",
  });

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
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

export const api = {
  getHealth: () =>
    fetch(`${API_BASE}/healthz`, { cache: "no-store" }).then((r) =>
      r.json()
    ) as Promise<HealthResponse>,

  listSchemes: (role: DemoRole) =>
    request<{ schemes: Scheme[] }>("/api/v1/schemes", role),

  listLanguages: (role: DemoRole) =>
    request<{ languages: LanguageSpec[] }>("/api/v1/languages", role),

  getCitizenLineup: (role: DemoRole, citizenId: string) =>
    request<{
      lineup: DocumentLineupItem[];
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/citizens/${citizenId}/lineup`, role),

  searchRAG: (role: DemoRole, q: string, citizenId?: string) =>
    request<{ query: string; chunks: SchemeChunk[] }>(
      `/api/v1/rag/search?q=${encodeURIComponent(q)}${
        citizenId ? `&citizen_id=${encodeURIComponent(citizenId)}` : ""
      }&limit=5`,
      role
    ),

  listCitizens: (role: DemoRole) =>
    request<{ citizens: CitizenSummary[] }>("/api/v1/citizens", role),

  createCitizen: (
    role: DemoRole,
    payload: {
      full_name: string;
      phone?: string;
      state_code: string;
      district: string;
      consent_given: boolean;
    }
  ) =>
    request<{ citizen: CitizenSummary }>("/api/v1/citizens", role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  listDocuments: (role: DemoRole, citizenId: string) =>
    request<{
      documents: CitizenDocument[];
      vault_warnings: ValidationWarning[];
    }>(`/api/v1/citizens/${citizenId}/documents`, role),

  uploadDocument: (
    role: DemoRole,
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
    role: DemoRole,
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

  deleteDocument: (role: DemoRole, docId: string) =>
    request<{ deleted: boolean }>(`/api/v1/documents/${docId}`, role, {
      method: "DELETE",
    }),

  voiceTurn: (
    role: DemoRole,
    payload: {
      citizen_id: string;
      conversation_id?: string;
      transcript: string;
      language: string;
    }
  ) =>
    request<VoiceTurnResponse>("/api/v1/voice/turn", role, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  voiceTurnAudio: (
    role: DemoRole,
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
    role: DemoRole,
    citizenId: string,
    schemeSlug: string,
    conversationId?: string
  ) =>
    request<{ application: Application }>("/api/v1/applications/autofill", role, {
      method: "POST",
      body: JSON.stringify({
        citizen_id: citizenId,
        scheme_slug: schemeSlug,
        conversation_id: conversationId,
      }),
    }),

  listApplications: (role: DemoRole, citizenId?: string) =>
    request<{ applications: Application[] }>(
      `/api/v1/applications${citizenId ? `?citizen_id=${citizenId}` : ""}`,
      role
    ),

  updateApplication: (
    role: DemoRole,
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
    role: DemoRole,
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

  downloadApplicationPDF: async (role: DemoRole, appId: string) => {
    const res = await fetch(`${API_BASE}/api/v1/applications/${appId}/pdf`, {
      headers: { "X-Demo-Role": role },
    });
    if (!res.ok) {
      throw new Error(`Failed to download PDF (${res.status})`);
    }
    return res.blob();
  },

  getCSCDashboard: (role: DemoRole) =>
    request<CSCDashboardResponse>("/api/v1/csc/dashboard", role),

  cscBatchUpload: (
    role: DemoRole,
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
