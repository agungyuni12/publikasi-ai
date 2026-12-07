package handler

import (
	"net/http"
	"strings"

	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type CoverHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Tables    *repository.TableRepository
	Overrides *repository.ContentRepository
	Images    *repository.ImageRepository
	PDF       *service.PreviewRenderer
}

// Serve implements GET /api/projects/{id}/cover.
func (h *CoverHandler) Serve(w http.ResponseWriter, r *http.Request) {
	project, ok := requireOwnedProject(w, r, h.Projects, r.PathValue("id"), userIDFrom(r))
	if !ok {
		return
	}
	templates, err := h.Templates.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	if len(templates) == 0 {
		notFound(w)
		return
	}
	cover := templates[0]
	for _, tpl := range templates {
		name := strings.ToLower(tpl.FileName)
		if strings.Contains(name, "cover") && !strings.Contains(name, "belakang") && !strings.Contains(name, "back") {
			cover = tpl
			break
		}
	}
	tables, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	overrides, err := h.Overrides.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	images, err := h.Images.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	pngPath, err := h.PDF.CoverPNG(r.Context(), project.ID, cover, tables, overrides, images, nil, nil, nil)
	if err != nil {
		notFound(w)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, pngPath)
}
