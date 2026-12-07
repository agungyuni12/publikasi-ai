package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type AIHandler struct {
	Projects *repository.ProjectRepository
	Tables   *repository.TableRepository
	Assets   *repository.AssetRepository
	Images   *service.ImageService
	Texts    *service.TextService
	Storage  *service.Storage
	BaseURL  string
}

type imageRequest struct {
	Prompt      string `json:"prompt"`
	Type        string `json:"type"`
	AspectRatio string `json:"aspect_ratio"`
}

type summaryRequest struct {
	TableID      string `json:"table_id"`
	Instructions string `json:"instructions"`
}

// GenerateImage implements POST /api/projects/{id}/ai/generate-image.
func (h *AIHandler) GenerateImage(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	var req imageRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload generate image tidak valid.", err.Error())
		return
	}

	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		badRequest(w, "Prompt visual wajib diisi.", "prompt")
		return
	}
	if len([]rune(prompt)) > 500 {
		badRequest(w, "Prompt maksimal 500 karakter.", "prompt")
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Type))
	if kind == "" {
		kind = "cover"
	}
	if kind != "cover" && kind != "divider" {
		badRequest(w, "Tipe aset harus 'cover' atau 'divider'.", "type")
		return
	}

	aspect := strings.TrimSpace(req.AspectRatio)
	if aspect == "" {
		aspect = "4:5"
	}

	result, err := h.Images.Generate(r.Context(), prompt, kind, aspect)
	if err != nil {
		internalError(w)
		return
	}

	metadata, _ := json.Marshal(map[string]interface{}{
		"prompt":       prompt,
		"type":         kind,
		"aspect_ratio": aspect,
		"format":       result.Format,
		"source":       result.Source,
	})
	asset := models.AIAsset{
		ID:           uuid.NewString(),
		ProjectID:    project.ID,
		AssetType:    kind,
		Content:      result.RelPath,
		MetadataJSON: string(metadata),
	}
	if err := h.Assets.Create(r.Context(), asset); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"asset_id":     asset.ID,
		"image_url":    h.Storage.URL(h.BaseURL, result.RelPath),
		"asset_type":   kind,
		"format":       result.Format,
		"aspect_ratio": aspect,
		"source":       result.Source,
	})
}

// GenerateSummary implements POST /api/projects/{id}/ai/generate-summary.
func (h *AIHandler) GenerateSummary(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	var req summaryRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload generate summary tidak valid.", err.Error())
		return
	}
	if strings.TrimSpace(req.TableID) == "" {
		badRequest(w, "table_id wajib diisi.", "table_id")
		return
	}

	table, err := h.Tables.Get(r.Context(), req.TableID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && table.ProjectID != project.ID) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}

	content, err := models.Decode(table.ContentJSON)
	if err != nil {
		internalError(w)
		return
	}

	text, err := h.Texts.Summarize(r.Context(), table.Title, strings.TrimSpace(req.Instructions), content)
	if err != nil {
		internalError(w)
		return
	}

	metadata, _ := json.Marshal(map[string]interface{}{
		"table_id":     table.ID,
		"instructions": req.Instructions,
	})
	asset := models.AIAsset{
		ID:           uuid.NewString(),
		ProjectID:    project.ID,
		AssetType:    "summary",
		Content:      text,
		MetadataJSON: string(metadata),
	}
	if err := h.Assets.Create(r.Context(), asset); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"summary_text": text,
		"asset_id":     asset.ID,
		"table_id":     table.ID,
	})
}

// ListAssets implements GET /api/projects/{id}/assets.
func (h *AIHandler) ListAssets(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	assets, err := h.Assets.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	result := make([]map[string]interface{}, 0, len(assets))
	for _, a := range assets {
		item := map[string]interface{}{
			"asset_id":   a.ID,
			"asset_type": a.AssetType,
			"created_at": a.CreatedAt,
		}
		switch a.AssetType {
		case "cover", "divider":
			item["image_url"] = h.Storage.URL(h.BaseURL, a.Content)
		case "summary":
			item["summary_text"] = a.Content
		case "chart":
			var meta models.ChartMetadata
			_ = json.Unmarshal([]byte(a.MetadataJSON), &meta)
			item["svg_content"] = meta.SVG
			item["chart_type"] = meta.ChartType
			item["table_id"] = meta.TableID
		}
		item["metadata"] = json.RawMessage(a.MetadataJSON)
		result = append(result, item)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"assets": result})
}
