package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message, details string) {
	errObj := map[string]string{
		"code":    code,
		"message": message,
	}
	if details != "" {
		errObj["details"] = details
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}

func handleStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Requested resource not found", "")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this resource", "")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected server error occurred", err.Error())
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
