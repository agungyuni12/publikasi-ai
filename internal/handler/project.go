package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type ProjectHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Assets    *repository.AssetRepository
	Images    *repository.ImageRepository
	Storage   *service.Storage
}

type projectRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

// Create implements POST /api/projects.
func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req projectRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload proyek tidak valid.", err.Error())
		return
	}

	title := strings.TrimSpace(req.Title)
	description := strings.TrimSpace(req.Description)
	category := strings.TrimSpace(req.Category)

	if title == "" {
		badRequest(w, "Nama proyek wajib diisi.", "title")
		return
	}
	if utf8.RuneCountInString(title) > 150 {
		badRequest(w, "Nama proyek maksimal 150 karakter.", "title")
		return
	}
	if category == "" {
		category = "Lainnya"
	}
	if utf8.RuneCountInString(category) > 50 {
		badRequest(w, "Kategori maksimal 50 karakter.", "category")
		return
	}
	if utf8.RuneCountInString(description) > 5000 {
		badRequest(w, "Deskripsi maksimal 5000 karakter.", "description")
		return
	}

	project := models.Project{
		ID:          uuid.NewString(),
		UserID:      userIDFrom(r),
		Title:       title,
		Description: description,
		Category:    category,
	}

	created, err := h.Projects.Create(r.Context(), project)
	if err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":             created.ID,
		"title":          created.Title,
		"description":    created.Description,
		"category":       created.Category,
		"created_at":     created.CreatedAt,
		"updated_at":     created.UpdatedAt,
		"template_count": 0,
		"table_count":    0,
	})
}

// List implements GET /api/projects.
func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	projects, err := h.Projects.ListAll(r.Context())
	if err != nil {
		internalError(w)
		return
	}
	if projects == nil {
		projects = []models.Project{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"projects": projects})
}

// Get implements GET /api/projects/{id}.
func (h *ProjectHandler) Get(w http.ResponseWriter, r *http.Request) {
	project, ok := requireOwnedProject(w, r, h.Projects, r.PathValue("id"), userIDFrom(r))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, project)
}

// Delete implements DELETE /api/projects/{id}.
func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
	project, ok := requireOwnedProject(w, r, h.Projects, r.PathValue("id"), userIDFrom(r))
	if !ok {
		return
	}
	templates, _ := h.Templates.ListByProject(r.Context(), project.ID)
	imageOverrides, _ := h.Images.ListByProject(r.Context(), project.ID)
	assets, _ := h.Assets.ListByProject(r.Context(), project.ID)

	if err := h.Projects.Delete(r.Context(), project.ID); err != nil {
		internalError(w)
		return
	}

	for _, tpl := range templates {
		_ = h.Storage.Delete(tpl.FilePath)
		_ = os.RemoveAll(filepath.Join(h.Storage.Root, "previews", "slots", tpl.ID))
	}
	for _, item := range imageOverrides {
		_ = h.Storage.Delete(item.FilePath)
		_ = h.Storage.Delete(item.SourcePath)
	}
	for _, asset := range assets {
		content := strings.TrimSpace(asset.Content)
		if strings.HasPrefix(content, "ai/") || strings.HasPrefix(content, "images/") {
			_ = h.Storage.Delete(content)
		}
	}
	_ = os.RemoveAll(filepath.Join(h.Storage.Root, "templates", project.ID))
	_ = os.RemoveAll(filepath.Join(h.Storage.Root, "exports", project.ID))
	if matches, err := filepath.Glob(filepath.Join(h.Storage.Root, "previews", project.ID+"-*")); err == nil {
		for _, match := range matches {
			_ = os.RemoveAll(match)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "deleted", "project_id": project.ID})
}
