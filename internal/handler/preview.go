package handler

import (
	"net/http"

	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type PreviewHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Tables    *repository.TableRepository
	Assets    *repository.AssetRepository
	Overrides *repository.ContentRepository
	Images    *repository.ImageRepository
	Extras    *repository.ExtraRepository
	Pages     *repository.PageRepository
	Layout    *service.LayoutEngine
	PDF       *service.PreviewRenderer
}

// Render implements GET /api/projects/{id}/preview.
func (h *PreviewHandler) Render(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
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
	overrides, err := h.Overrides.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	imageOverrides, err := h.Images.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	extras, err := h.Extras.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	deletions, err := h.Pages.ListDeletionsByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	duplicates, err := h.Pages.ListDuplicatesByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	projectInfo := map[string]interface{}{
		"id":    project.ID,
		"title": project.Title,
	}

	if h.PDF != nil && len(templates) > 0 {
		force := r.URL.Query().Get("refresh") == "1"
		if result, err := h.PDF.Render(r.Context(), project.ID, templates, tables, overrides, imageOverrides, extras, deletions, duplicates, force); err == nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"mode":        "pdf",
				"pdf_url":     result.URL,
				"total_pages": result.Pages,
				"warnings":    result.Warnings,
				"project":     projectInfo,
			})
			return
		} else {
			result := h.Layout.Render(project, templates, tables, assets)
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"mode":         "html",
				"html_content": result.HTML,
				"total_pages":  result.TotalPages,
				"warnings":     []string{"Pratinjau template belum dapat dirender: " + err.Error()},
				"project":      projectInfo,
			})
			return
		}
	}

	result := h.Layout.Render(project, templates, tables, assets)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"mode":         "html",
		"html_content": result.HTML,
		"total_pages":  result.TotalPages,
		"project":      projectInfo,
	})
}
