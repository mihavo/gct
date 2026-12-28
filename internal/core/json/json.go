package json

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

func Write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Warn("writing response failed", "err", err)
	}
}

func WriteError(w http.ResponseWriter, err string, status int) {
	Write(w, status, ErrorResponse{Error: err})
}
