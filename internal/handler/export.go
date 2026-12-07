package handler

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type ExportHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Tables    *repository.TableRepository
	Assets    *repository.AssetRepository
	Exports   *repository.ExportRepository
	Compiler  *service.ExportCompiler
	Storage   *service.Storage
	BaseURL   string
}

type exportRequest struct {
	ExportFormat string `json:"export_format"`
	Quality      string `json:"quality"`
}

// Create implements POST /api/projects/{id}/export.
func (h *ExportHandler) Create(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	var req exportRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload ekspor tidak valid.", err.Error())
		return
	}

	format := strings.ToLower(strings.TrimSpace(req.ExportFormat))
	if format != "pdf" && format != "docx" && format != "zip" {
		badRequest(w, "export_format harus salah satu dari pdf, docx, atau zip.", "export_format")
		return
	}
	quality := strings.ToLower(strings.TrimSpace(req.Quality))
	if quality == "" {
		quality = "high"
	}
	if quality != "high" && quality != "draft" {
		badRequest(w, "quality harus 'high' atau 'draft'.", "quality")
		return
	}

	templates, err := h.Templates.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	tables, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	assets, err := h.Assets.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	exportID := uuid.NewString()
	rel, err := h.Compiler.Export(project, templates, tables, assets, format, quality, exportID)
	if err != nil {
		internalError(w)
		return
	}

	record := models.Export{
		ID:           exportID,
		ProjectID:    project.ID,
		ExportFormat: format,
		Quality:      quality,
		FilePath:     rel,
		Status:       "completed",
	}
	if err := h.Exports.Create(r.Context(), record); err != nil {
		_ = h.Storage.Delete(rel)
		internalError(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"export_id":     exportID,
		"download_url":  h.Storage.URL(h.BaseURL, rel),
		"status":        "completed",
		"export_format": format,
		"quality":       quality,
	})
}

// List implements GET /api/projects/{id}/exports.
func (h *ExportHandler) List(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	list, err := h.Exports.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	result := make([]map[string]interface{}, 0, len(list))
	for _, e := range list {
		result = append(result, map[string]interface{}{
			"export_id":     e.ID,
			"export_format": e.ExportFormat,
			"quality":       e.Quality,
			"status":        e.Status,
			"download_url":  h.Storage.URL(h.BaseURL, e.FilePath),
			"created_at":    e.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"exports": result})
}
