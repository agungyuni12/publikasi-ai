package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"publikasi-ai/internal/middleware"
	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
)

const maxJSONBody = 2 << 20

type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []string `json:"details"`
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string, details ...string) {
	if details == nil {
		details = []string{}
	}
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: message, Details: details}})
}

func badRequest(w http.ResponseWriter, message string, details ...string) {
	writeError(w, http.StatusBadRequest, "INVALID_INPUT", message, details...)
}

func notFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan.")
}

func forbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki hak akses ke proyek ini.")
}

func internalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal pada server.")
}

// decodeJSON reads a JSON body with a sane size cap.
func decodeJSON(r *http.Request, dst interface{}) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("body request kosong")
		}
		return err
	}
	return nil
}

// requireOwnedProject loads a project and enforces ownership. It writes the
// appropriate error response and returns ok=false when access is denied.
func requireOwnedProject(w http.ResponseWriter, r *http.Request, repo *repository.ProjectRepository, projectID, userID string) (models.Project, bool) {
	project, err := repo.Get(r.Context(), projectID)
	if errors.Is(err, repository.ErrNotFound) {
		notFound(w)
		return project, false
	}
	if err != nil {
		internalError(w)
		return project, false
	}
	if project.UserID != userID {
		forbidden(w)
		return project, false
	}
	return project, true
}

func userIDFrom(r *http.Request) string {
	return middleware.UserID(r.Context())
}

func trim(s string) string { return strings.TrimSpace(s) }
