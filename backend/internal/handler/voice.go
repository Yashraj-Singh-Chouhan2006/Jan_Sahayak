package handler

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// VoiceHandler serves text-transcript and audio-fallback conversational voice turns.
type VoiceHandler struct {
	Orchestrator *agent.Orchestrator
	AI           gemini.AIClient
}

// Turn handles POST /api/v1/voice/turn.
func (h *VoiceHandler) Turn(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}

	var req models.VoiceTurnRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	if strings.TrimSpace(req.CitizenID) == "" || strings.TrimSpace(req.Transcript) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "citizen_id and transcript are required", "")
		return
	}

	resp, err := h.Orchestrator.HandleVoiceTurn(r.Context(), claims, req)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// TurnAudio handles POST /api/v1/voice/turn-audio for MediaRecorder audio fallback.
func (h *VoiceHandler) TurnAudio(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxDocumentSizeBytes+4096)
	if err := r.ParseMultipartForm(maxDocumentSizeBytes); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_MULTIPART", "Audio upload too large or malformed", err.Error())
		return
	}

	citizenID := strings.TrimSpace(r.FormValue("citizen_id"))
	if citizenID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "citizen_id is required", "")
		return
	}
	lang := strings.TrimSpace(r.FormValue("language"))
	if lang == "" {
		lang = "hi-IN"
	}

	file, header, err := r.FormFile("audio")
	if err != nil {
		writeError(w, http.StatusBadRequest, "AUDIO_REQUIRED", "Multipart field 'audio' is required", err.Error())
		return
	}
	defer file.Close()

	audioBytes, err := io.ReadAll(io.LimitReader(file, maxDocumentSizeBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "READ_FAILED", "Could not read audio stream", err.Error())
		return
	}

	mimeType := resolveMimeType(header.Header.Get("Content-Type"), header.Filename, audioBytes)
	transcript, err := h.AI.TranscribeAudio(r.Context(), mimeType, audioBytes, lang)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STT_FAILED", "Audio transcription failed", err.Error())
		return
	}

	resp, err := h.Orchestrator.HandleVoiceTurn(r.Context(), claims, models.VoiceTurnRequest{
		CitizenID:      citizenID,
		ConversationID: strings.TrimSpace(r.FormValue("conversation_id")),
		Transcript:     transcript,
		Language:       lang,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	resp.TranscribedText = transcript
	writeJSON(w, http.StatusOK, resp)
}

// TTS handles GET /api/v1/voice/tts?lang=hi-IN&text=... and streams natural MP3 audio
// in the citizen's selected Indian language.
func (h *VoiceHandler) TTS(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "text query param is required", "")
		return
	}
	if len([]rune(text)) > 600 {
		runes := []rune(text)
		text = string(runes[:600])
	}

	lang := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	tl := strings.Split(lang, "-")[0]
	if tl == "" {
		tl = "hi"
	}
	if tl == "or" {
		tl = "hi"
	}

	chunks := splitTTSSentences(text, 170)
	client := &http.Client{Timeout: 12 * time.Second}
	var audioBuf bytes.Buffer

	for _, chunk := range chunks {
		ttsURL := "https://translate.google.com/translate_tts?ie=UTF-8&client=tw-ob&tl=" +
			url.QueryEscape(tl) + "&q=" + url.QueryEscape(chunk)
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ttsURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode == http.StatusOK {
			_, _ = io.Copy(&audioBuf, io.LimitReader(resp.Body, 2<<20))
		}
		resp.Body.Close()
	}

	if audioBuf.Len() == 0 {
		writeError(w, http.StatusBadGateway, "TTS_UNAVAILABLE", "Could not synthesize speech audio", "")
		return
	}

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(audioBuf.Bytes())
}

func splitTTSSentences(text string, maxRunes int) []string {
	var out []string
	var cur strings.Builder
	curLen := 0
	for _, r := range text {
		cur.WriteRune(r)
		curLen++
		if curLen >= maxRunes || (curLen >= 60 && (r == '.' || r == '।' || r == '?' || r == '!' || r == '\n')) {
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
			curLen = 0
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}
