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

type ChartHandler struct {
	Projects *repository.ProjectRepository
	Tables   *repository.TableRepository
	Assets   *repository.AssetRepository
}

type chartRequest struct {
	TableID   string `json:"table_id"`
	ChartType string `json:"chart_type"`
	XColumn   string `json:"x_column"`
	YColumn   string `json:"y_column"`
}

// Create implements POST /api/projects/{id}/charts.
func (h *ChartHandler) Create(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	var req chartRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload grafik tidak valid.", err.Error())
		return
	}
	if strings.TrimSpace(req.TableID) == "" {
		badRequest(w, "table_id wajib diisi.", "table_id")
		return
	}

	chartType := strings.ToLower(strings.TrimSpace(req.ChartType))
	if chartType == "" {
		chartType = "bar"
	}
	if chartType != "bar" && chartType != "line" && chartType != "pie" {
		badRequest(w, "chart_type harus salah satu dari bar, line, atau pie.", "chart_type")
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

	svg, err := service.GenerateChart(content, chartType, req.XColumn, req.YColumn)
	if err != nil {
		badRequest(w, "Grafik tidak dapat dibuat.", err.Error())
		return
	}

	meta := models.ChartMetadata{
		TableID:   table.ID,
		ChartType: chartType,
		XColumn:   req.XColumn,
		YColumn:   req.YColumn,
		SVG:       svg,
	}
	metadata, _ := json.Marshal(meta)
	asset := models.AIAsset{
		ID:           uuid.NewString(),
		ProjectID:    project.ID,
		AssetType:    "chart",
		Content:      "chart:" + chartType,
		MetadataJSON: string(metadata),
	}
	if err := h.Assets.Create(r.Context(), asset); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"chart_id":    asset.ID,
		"svg_content": svg,
		"chart_type":  chartType,
		"table_id":    table.ID,
	})
}
