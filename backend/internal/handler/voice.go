package handler

import (
	"io"
	"net/http"
	"strings"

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
