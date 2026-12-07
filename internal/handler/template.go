package handler

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

const (
	maxMultipartBytes = 250 << 20
	maxTemplateBytes  = 200 << 20
)

var allowedTemplateExt = map[string]bool{".docx": true, ".indd": true, ".idml": true, ".zip": true}

type TemplateHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Storage   *service.Storage
	BaseURL   string
}

// Upload implements POST /api/projects/{id}/templates.
func (h *TemplateHandler) Upload(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBytes)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		badRequest(w, "Gagal membaca multipart form. Pastikan ukuran file tidak melebihi 200 MB.")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		badRequest(w, "File template wajib diunggah pada field 'file'.", "file")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedTemplateExt[ext] {
		badRequest(w, "Format file template harus berupa .docx, .idml, .indd, atau .zip.", "file")
		return
	}
	if header.Size > maxTemplateBytes {
		badRequest(w, "Ukuran file template maksimal 200 MB.", "file")
		return
	}

	subdir := filepath.ToSlash(filepath.Join("templates", project.ID))
	rel, size, savedExt, err := h.Storage.SaveMultipart(subdir, header, maxTemplateBytes)
	if err != nil {
		if errors.Is(err, service.ErrTooLarge) {
			badRequest(w, "Ukuran file template maksimal 200 MB.", "file")
			return
		}
		internalError(w)
		return
	}

	order, err := h.Templates.NextSortOrder(r.Context(), project.ID)
	if err != nil {
		h.Storage.Delete(rel)
		internalError(w)
		return
	}

	tpl := models.Template{
		ID:        uuid.NewString(),
		ProjectID: project.ID,
		FileName:  filepath.Base(header.Filename),
		FilePath:  rel,
		FileType:  savedExt,
		FileSize:  size,
		SortOrder: order,
	}
	if err := h.Templates.Create(r.Context(), tpl); err != nil {
		h.Storage.Delete(rel)
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"template_id":  tpl.ID,
		"file_name":    tpl.FileName,
		"file_path":    tpl.FilePath,
		"file_url":     h.Storage.URL(h.BaseURL, tpl.FilePath),
		"file_type":    tpl.FileType,
		"file_size":    tpl.FileSize,
		"sort_order":   tpl.SortOrder,
		"parse_status": "ready",
	})
}

// Delete implements DELETE /api/projects/{id}/templates/{template_id}.
func (h *TemplateHandler) Delete(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	tpl, err := h.Templates.Get(r.Context(), r.PathValue("template_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && tpl.ProjectID != project.ID) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}

	if err := h.Templates.Delete(r.Context(), tpl.ID); err != nil {
		internalError(w)
		return
	}
	_ = h.Storage.Delete(tpl.FilePath)

	writeJSON(w, http.StatusOK, map[string]string{"message": "Template berhasil dihapus."})
}

// List implements GET /api/projects/{id}/templates.
func (h *TemplateHandler) List(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}
	list, err := h.Templates.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"templates": list})
}

type reorderRequest struct {
	TemplateIDs []string `json:"template_ids"`
}

// Reorder implements POST /api/projects/{id}/templates/reorder.
func (h *TemplateHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	var req reorderRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload urutan template tidak valid.", err.Error())
		return
	}
	if len(req.TemplateIDs) == 0 {
		badRequest(w, "template_ids wajib berisi minimal satu id.", "template_ids")
		return
	}

	if err := h.Templates.Reorder(r.Context(), project.ID, req.TemplateIDs); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			notFound(w)
			return
		}
		internalError(w)
		return
	}

	list, err := h.Templates.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":   "Urutan template diperbarui.",
		"templates": list,
	})
}
