package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type StudioHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Tables    *repository.TableRepository
	Overrides *repository.ContentRepository
	Images    *repository.ImageRepository
	Extras    *repository.ExtraRepository
	Pages     *repository.PageRepository
	Assets    *repository.AssetRepository
	Storage   *service.Storage
	PDF       *service.PreviewRenderer
	Texts     *service.TextService
}

type saveBlockRequest struct {
	Text         string `json:"text"`
	AutoPaginate bool   `json:"auto_paginate"`
}

type aiBlockRequest struct {
	Instruction string `json:"instruction"`
}

type studioBlock struct {
	BlockKey     string `json:"block_key"`
	StoryID      string `json:"story_id"`
	Index        int    `json:"index"`
	Text         string `json:"text"`
	OriginalText string `json:"original_text"`
	Edited       bool   `json:"edited"`
}

// List implements GET /api/projects/{id}/studio.
func (h *StudioHandler) List(w http.ResponseWriter, r *http.Request) {
	project, ok := requireOwnedProject(w, r, h.Projects, r.PathValue("id"), userIDFrom(r))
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
	tableCounts := make(map[string]int)
	for _, table := range tables {
		if table.SourceTemplateID != "" {
			tableCounts[table.SourceTemplateID]++
		}
	}

	babs := make([]map[string]interface{}, 0, len(templates))
	for _, tpl := range templates {
		babs = append(babs, map[string]interface{}{
			"template_id": tpl.ID,
			"file_name":   tpl.FileName,
			"file_type":   tpl.FileType,
			"sort_order":  tpl.SortOrder,
			"table_count": tableCounts[tpl.ID],
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"babs": babs})
}

// Get implements GET /api/projects/{id}/studio/{template_id}.
func (h *StudioHandler) Get(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}

	blocks, err := h.PDF.TemplateBlocks(r.Context(), tpl)
	if err != nil {
		badRequest(w, "Gagal membaca blok teks template: "+err.Error())
		return
	}
	overrides, err := h.Overrides.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	imageOverrides, err := h.Images.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	extras, err := h.Extras.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	deletions, err := h.Pages.ListDeletions(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	duplicates, err := h.Pages.ListDuplicates(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	overrideByKey := make(map[string]models.ContentOverride, len(overrides))
	for _, item := range overrides {
		overrideByKey[item.BlockKey] = item
	}

	blockResponses := make([]studioBlock, 0, len(blocks))
	for _, block := range blocks {
		item := studioBlock{
			BlockKey:     block.Key,
			StoryID:      block.StoryID,
			Index:        block.Index,
			Text:         block.Text,
			OriginalText: block.Text,
		}
		if override, exists := overrideByKey[block.Key]; exists {
			item.Text = override.EditedText
			item.Edited = true
		}
		blockResponses = append(blockResponses, item)
	}

	tables, err := h.tablesForTemplate(r, project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	tableSummaries := make([]map[string]interface{}, 0, len(tables))
	for _, table := range tables {
		content, _ := models.Decode(table.ContentJSON)
		tableSummaries = append(tableSummaries, map[string]interface{}{
			"table_id":  table.ID,
			"title":     table.Title,
			"row_count": len(content.Rows),
			"columns":   content.Headers,
		})
	}

	slots, err := h.PDF.TemplateImageSlots(r.Context(), tpl)
	if err != nil {
		slots = []service.ImageSlot{}
	}
	imageByKey := make(map[string]models.ImageOverride, len(imageOverrides))
	for _, item := range imageOverrides {
		imageByKey[item.ImageKey] = item
	}
	imageResponses := make([]map[string]interface{}, 0, len(slots))
	for _, slot := range slots {
		item := map[string]interface{}{
			"image_key":   slot.Key,
			"name":        slot.Name,
			"kind":        slot.Kind,
			"page":        slot.Page,
			"width":       slot.Width,
			"height":      slot.Height,
			"overridden":  false,
			"preview_url": slot.PreviewURL,
		}
		if override, ok := imageByKey[slot.Key]; ok {
			item["overridden"] = true
			item["source"] = override.Source
			item["has_source"] = override.SourcePath != ""
			if override.SourcePath != "" {
				item["source_url"] = h.Storage.URL(h.PDF.BaseURL, override.SourcePath)
			}
			item["scale"] = override.Scale
			item["offset_x"] = override.OffsetX
			item["offset_y"] = override.OffsetY
		}
		imageResponses = append(imageResponses, item)
	}

	preview := map[string]interface{}{}
	layout := map[string]interface{}{"pages": []interface{}{}, "lines": []interface{}{}}
	if result, err := h.PDF.RenderLayout(r.Context(), project.ID, tpl, tables, overrides, imageOverrides, extras, deletions, duplicates, false); err == nil {
		preview = map[string]interface{}{
			"pdf_url":     result.PDF.URL,
			"total_pages": result.PDF.Pages,
			"warnings":    result.PDF.Warnings,
		}
		layout = map[string]interface{}{
			"pages": result.Layout.Pages,
			"lines": result.Layout.Lines,
		}
		for _, item := range imageResponses {
			if item["preview_url"] != "" {
				continue
			}
			page, ok := item["page"].(int)
			if ok && page >= 0 && page < len(result.Layout.Pages) {
				item["preview_url"] = result.Layout.Pages[page].ImageURL
			}
		}
	} else {
		preview = map[string]interface{}{
			"warnings": []string{err.Error()},
		}
	}

	pageCount, _ := h.PDF.TemplatePageCount(r.Context(), tpl)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"template": map[string]interface{}{
			"template_id": tpl.ID,
			"file_name":   tpl.FileName,
			"file_type":   tpl.FileType,
			"sort_order":  tpl.SortOrder,
		},
		"blocks":      blockResponses,
		"tables":      tableSummaries,
		"images":      imageResponses,
		"extra_pages": extras,
		"preview":     preview,
		"layout":      layout,
		"page_manager": map[string]interface{}{
			"page_count":    pageCount,
			"deleted_pages": deletedIndices(deletions),
			"duplicates":    duplicates,
		},
	})
}

// Layout implements GET /api/projects/{id}/studio/{template_id}/layout.
func (h *StudioHandler) Layout(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	tables, err := h.tablesForTemplate(r, project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	overrides, err := h.Overrides.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	imageOverrides, err := h.Images.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	extras, err := h.Extras.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	deletions, err := h.Pages.ListDeletions(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	duplicates, err := h.Pages.ListDuplicates(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	force := r.URL.Query().Get("refresh") == "1"
	result, err := h.PDF.RenderLayout(r.Context(), project.ID, tpl, tables, overrides, imageOverrides, extras, deletions, duplicates, force)
	if err != nil {
		badRequest(w, "Pratinjau bab belum dapat dirender: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"preview": map[string]interface{}{
			"pdf_url":     result.PDF.URL,
			"total_pages": result.PDF.Pages,
			"warnings":    result.PDF.Warnings,
		},
		"layout": map[string]interface{}{
			"pages": result.Layout.Pages,
			"lines": result.Layout.Lines,
		},
	})
}

// SaveBlock implements PUT /api/projects/{id}/studio/{template_id}/blocks/{block_key}.
func (h *StudioHandler) SaveBlock(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	blockKey := blockKeyFromRequest(r)
	if blockKey == "" {
		badRequest(w, "block_key wajib diisi.", "block_key")
		return
	}

	var req saveBlockRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload edit blok tidak valid.", err.Error())
		return
	}
	req.Text = service.SanitizeXMLText(req.Text)
	if utf8.RuneCountInString(req.Text) > 20000 {
		badRequest(w, "Teks blok maksimal 20.000 karakter.", "text")
		return
	}

	blocks, err := h.PDF.TemplateBlocks(r.Context(), tpl)
	if err != nil {
		badRequest(w, "Gagal membaca blok teks template: "+err.Error())
		return
	}
	var original, storyID string
	found := false
	for _, block := range blocks {
		if block.Key == blockKey {
			original = block.Text
			storyID = block.StoryID
			found = true
			break
		}
	}
	if !found {
		notFound(w)
		return
	}

	existingText := ""
	if existing, err := h.Overrides.Get(r.Context(), project.ID, tpl.ID, blockKey); err == nil {
		existingText = existing.EditedText
	}

	textToSave := req.Text
	paginated := 0
	if req.AutoPaginate && strings.TrimSpace(req.Text) != "" {
		if chunks, frame, ok := h.paginateBlock(r.Context(), tpl, storyID, req.Text); ok && len(chunks) > 1 {
			textToSave = chunks[0]
			paginated = len(chunks) - 1
			if err := h.savePaginatedExtra(r.Context(), project.ID, tpl, blockKey, frame, strings.Join(chunks[1:], "\n\n"), req.Text); err != nil {
				internalError(w)
				return
			}
		} else if existingText == "" || existingText != req.Text {
			_ = h.Extras.DeleteBySourceBlock(r.Context(), project.ID, tpl.ID, blockKey)
		}
	}

	if strings.TrimSpace(textToSave) == "" || textToSave == original {
		if err := h.Overrides.Delete(r.Context(), project.ID, tpl.ID, blockKey); err != nil {
			internalError(w)
			return
		}
		_ = h.Extras.DeleteBySourceBlock(r.Context(), project.ID, tpl.ID, blockKey)
		writeJSON(w, http.StatusOK, map[string]interface{}{"status": "reset", "edited": false, "text": original})
		return
	}

	if err := h.Overrides.Upsert(r.Context(), models.ContentOverride{
		ID:           uuid.NewString(),
		ProjectID:    project.ID,
		TemplateID:   tpl.ID,
		BlockKey:     blockKey,
		OriginalText: original,
		EditedText:   textToSave,
	}); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":      "saved",
		"edited":      true,
		"text":        textToSave,
		"paginated":   paginated > 0,
		"extra_pages": paginated,
	})
}

// paginateBlock finds the text frame for a story and splits its text into
// page-sized chunks. The first chunk stays in the block, the rest moves to an
// extra page so the template page does not overflow.
func (h *StudioHandler) paginateBlock(ctx context.Context, tpl models.Template, storyID, text string) ([]string, service.TextFrameInfo, bool) {
	if strings.TrimSpace(storyID) == "" {
		return nil, service.TextFrameInfo{}, false
	}
	frames, err := h.PDF.TemplateTextFrames(ctx, tpl)
	if err != nil {
		return nil, service.TextFrameInfo{}, false
	}
	best := -1
	bestArea := 0.0
	for index, frame := range frames {
		if frame.Story != storyID {
			continue
		}
		area := frame.W * frame.H
		if best < 0 || area > bestArea {
			best = index
			bestArea = area
		}
	}
	if best < 0 {
		return nil, service.TextFrameInfo{}, false
	}
	frame := frames[best]
	chunks := service.PaginateText(text, frame.W-28, frame.H-28)
	return chunks, frame, true
}

func (h *StudioHandler) savePaginatedExtra(ctx context.Context, projectID string, tpl models.Template, blockKey string, frame service.TextFrameInfo, rest, fullText string) error {
	side := "right"
	if frame.X+frame.W/2 < 419.5276/2 {
		side = "left"
	}
	extras, err := h.Extras.ListByTemplate(ctx, projectID, tpl.ID)
	if err != nil {
		return err
	}
	var candidate *models.ExtraPage
	for index := range extras {
		if extras[index].SourceBlock == blockKey {
			candidate = &extras[index]
			break
		}
	}
	redundant := make([]string, 0)
	if candidate == nil {
		for index := range extras {
			extra := extras[index]
			if extra.SourceBlock != "" || strings.TrimSpace(extra.Content) == "" {
				continue
			}
			if strings.Contains(fullText, extra.Content) || strings.Contains(rest, extra.Content) {
				candidate = &extras[index]
				break
			}
		}
	}
	if candidate != nil {
		for index := range extras {
			extra := extras[index]
			if extra.ID == candidate.ID {
				continue
			}
			if extra.SourceBlock == blockKey {
				redundant = append(redundant, extra.ID)
				continue
			}
			if extra.SourceBlock == "" && strings.TrimSpace(extra.Content) != "" && (strings.Contains(fullText, extra.Content) || strings.Contains(rest, extra.Content)) {
				redundant = append(redundant, extra.ID)
			}
		}
	}
	order, err := h.Extras.NextSortOrder(ctx, projectID, tpl.ID)
	if err != nil {
		return err
	}
	if candidate != nil {
		for _, id := range redundant {
			_ = h.Extras.Delete(ctx, projectID, id)
		}
		title := candidate.Title
		if strings.TrimSpace(title) == "" {
			title = "Lanjutan"
		}
		candidate.Title = title
		candidate.Side = side
		candidate.Content = rest
		candidate.SourceBlock = blockKey
		candidate.AfterPage = frame.Page
		if order <= candidate.SortOrder {
			order = candidate.SortOrder + 1
		}
		candidate.SortOrder = order
		return h.Extras.Update(ctx, *candidate)
	}
	for _, id := range redundant {
		_ = h.Extras.Delete(ctx, projectID, id)
	}
	if err := h.Extras.DeleteBySourceBlock(ctx, projectID, tpl.ID, blockKey); err != nil {
		return err
	}
	return h.Extras.Create(ctx, models.ExtraPage{
		ID:          uuid.NewString(),
		ProjectID:   projectID,
		TemplateID:  tpl.ID,
		Title:       "Lanjutan",
		Side:        side,
		Content:     rest,
		SourceBlock: blockKey,
		AfterPage:   frame.Page,
		SortOrder:   order,
	})
}

// ResetBlock implements DELETE /api/projects/{id}/studio/{template_id}/blocks/{block_key}.
func (h *StudioHandler) ResetBlock(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	blockKey := blockKeyFromRequest(r)
	if blockKey == "" {
		badRequest(w, "block_key wajib diisi.", "block_key")
		return
	}
	if err := h.Overrides.Delete(r.Context(), project.ID, tpl.ID, blockKey); err != nil {
		internalError(w)
		return
	}
	_ = h.Extras.DeleteBySourceBlock(r.Context(), project.ID, tpl.ID, blockKey)
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "reset"})
}

// GenerateBlock implements POST /api/projects/{id}/studio/{template_id}/blocks/{block_key}/ai.
func (h *StudioHandler) GenerateBlock(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	blockKey := blockKeyFromRequest(r)
	if blockKey == "" {
		badRequest(w, "block_key wajib diisi.", "block_key")
		return
	}

	var req aiBlockRequest
	_ = decodeJSON(r, &req)

	blocks, err := h.PDF.TemplateBlocks(r.Context(), tpl)
	if err != nil {
		badRequest(w, "Gagal membaca blok teks template: "+err.Error())
		return
	}
	original := ""
	for _, block := range blocks {
		if block.Key == blockKey {
			original = block.Text
			break
		}
	}
	if original == "" {
		notFound(w)
		return
	}

	current := original
	if override, err := h.Overrides.Get(r.Context(), project.ID, tpl.ID, blockKey); err == nil {
		current = override.EditedText
	}

	tables, err := h.tablesForTemplate(r, project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	var tableContent *models.TableContent
	if len(tables) > 0 {
		if content, err := models.Decode(tables[0].ContentJSON); err == nil {
			tableContent = &content
		}
	}

	text, source, err := h.Texts.Rewrite(r.Context(), current, strings.TrimSpace(req.Instruction), tableContent)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"text":   text,
		"source": source,
	})
}

// Preview implements GET /api/projects/{id}/studio/{template_id}/preview.
func (h *StudioHandler) Preview(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	tables, err := h.tablesForTemplate(r, project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	overrides, err := h.Overrides.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	imageOverrides, err := h.Images.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	extras, err := h.Extras.ListByTemplate(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	deletions, err := h.Pages.ListDeletions(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	duplicates, err := h.Pages.ListDuplicates(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	force := r.URL.Query().Get("refresh") == "1"
	result, err := h.PDF.RenderChapter(r.Context(), project.ID, tpl, tables, overrides, imageOverrides, extras, deletions, duplicates, force)
	if err != nil {
		badRequest(w, "Pratinjau bab belum dapat dirender: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"pdf_url":     result.URL,
		"total_pages": result.Pages,
		"warnings":    result.Warnings,
	})
}

// SaveImage replaces a linked image in a template with an uploaded file or an AI asset.
func (h *StudioHandler) SaveImage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	imageKey := r.PathValue("image_key")
	if imageKey == "" {
		badRequest(w, "image_key wajib diisi.", "image_key")
		return
	}
	slots, err := h.PDF.TemplateImageSlots(r.Context(), tpl)
	if err != nil {
		badRequest(w, "Gagal membaca gambar template: "+err.Error())
		return
	}
	var slot service.ImageSlot
	found := false
	for _, item := range slots {
		if item.Key == imageKey {
			slot = item
			found = true
			break
		}
	}
	if !found {
		notFound(w)
		return
	}

	var sourcePath, source string
	scale := 1.0
	offsetX := 0.0
	offsetY := 0.0
	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(25 << 20); err != nil {
			badRequest(w, "Gagal membaca file gambar. Maksimal 20 MB.")
			return
		}
		scale = parseFloat(r.FormValue("scale"), 1)
		offsetX = parseFloat(r.FormValue("offset_x"), 0)
		offsetY = parseFloat(r.FormValue("offset_y"), 0)
		file, header, err := r.FormFile("file")
		if err != nil {
			badRequest(w, "File gambar wajib diunggah pada field 'file'.", "file")
			return
		}
		defer file.Close()
		ext := strings.ToLower(filepath.Ext(header.Filename))
		allowed := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".svg": true}
		if !allowed[ext] {
			badRequest(w, "Format gambar harus PNG, JPG, WEBP, GIF, atau SVG.", "file")
			return
		}
		if header.Size > 20<<20 {
			badRequest(w, "Ukuran gambar maksimal 20 MB.", "file")
			return
		}
		rel, _, _, err := h.Storage.SaveMultipart("images", header, 20<<20)
		if err != nil {
			internalError(w)
			return
		}
		sourcePath = rel
		source = "upload"
	} else {
		var req struct {
			AssetID string  `json:"asset_id"`
			Scale   float64 `json:"scale"`
			OffsetX float64 `json:"offset_x"`
			OffsetY float64 `json:"offset_y"`
		}
		if err := decodeJSON(r, &req); err != nil {
			badRequest(w, "Payload gambar tidak valid.", err.Error())
			return
		}
		if strings.TrimSpace(req.AssetID) == "" {
			badRequest(w, "asset_id wajib diisi.", "asset_id")
			return
		}
		scale = req.Scale
		if scale <= 0 {
			scale = 1
		}
		offsetX = req.OffsetX
		offsetY = req.OffsetY
		asset, err := h.Assets.Get(r.Context(), req.AssetID)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && asset.ProjectID != project.ID) {
			notFound(w)
			return
		}
		if err != nil {
			internalError(w)
			return
		}
		if asset.AssetType == "chart" {
			var meta models.ChartMetadata
			if err := json.Unmarshal([]byte(asset.MetadataJSON), &meta); err != nil || strings.TrimSpace(meta.SVG) == "" {
				badRequest(w, "Grafik tidak memiliki SVG yang bisa dipasang.", "asset_id")
				return
			}
			rel, err := h.Storage.SaveBytes("images", ".svg", []byte(meta.SVG))
			if err != nil {
				internalError(w)
				return
			}
			sourcePath = rel
			source = "chart"
		} else {
			sourcePath = asset.Content
			source = "ai"
		}
	}

	normalized, err := h.Storage.NormalizeImage(sourcePath, slot.Kind, slot.Width, slot.Height, scale, offsetX, offsetY)
	if err != nil {
		badRequest(w, "Gambar tidak dapat disiapkan: "+err.Error())
		return
	}

	if err := h.Images.Upsert(r.Context(), models.ImageOverride{
		ID:         uuid.NewString(),
		ProjectID:  project.ID,
		TemplateID: tpl.ID,
		ImageKey:   imageKey,
		FilePath:   normalized,
		SourcePath: sourcePath,
		Source:     source,
		Scale:      scale,
		OffsetX:    offsetX,
		OffsetY:    offsetY,
	}); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":     "saved",
		"image_key":  imageKey,
		"source":     source,
		"source_url": h.Storage.URL(h.PDF.BaseURL, sourcePath),
		"scale":      scale,
		"offset_x":   offsetX,
		"offset_y":   offsetY,
	})
}

// TransformImage updates zoom and pan for an existing image/chart override.
func (h *StudioHandler) TransformImage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	imageKey := r.PathValue("image_key")
	existing, err := h.Images.Get(r.Context(), project.ID, tpl.ID, imageKey)
	if errors.Is(err, repository.ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	if existing.SourcePath == "" {
		badRequest(w, "Gambar lama belum punya sumber; ganti ulang gambar terlebih dahulu.", "image_key")
		return
	}
	var req struct {
		Scale   float64 `json:"scale"`
		OffsetX float64 `json:"offset_x"`
		OffsetY float64 `json:"offset_y"`
	}
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload posisi gambar tidak valid.", err.Error())
		return
	}
	scale := req.Scale
	if scale <= 0 {
		scale = 1
	}
	slots, err := h.PDF.TemplateImageSlots(r.Context(), tpl)
	if err != nil {
		badRequest(w, "Gagal membaca gambar template: "+err.Error())
		return
	}
	var slot service.ImageSlot
	found := false
	for _, item := range slots {
		if item.Key == imageKey {
			slot = item
			found = true
			break
		}
	}
	if !found {
		notFound(w)
		return
	}
	normalized, err := h.Storage.NormalizeImage(existing.SourcePath, slot.Kind, slot.Width, slot.Height, scale, req.OffsetX, req.OffsetY)
	if err != nil {
		badRequest(w, "Gambar tidak dapat disiapkan: "+err.Error())
		return
	}
	existing.FilePath = normalized
	existing.Scale = scale
	existing.OffsetX = req.OffsetX
	existing.OffsetY = req.OffsetY
	if err := h.Images.Upsert(r.Context(), existing); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "updated", "scale": scale, "offset_x": req.OffsetX, "offset_y": req.OffsetY})
}

// ResetImage removes an image override.
func (h *StudioHandler) ResetImage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	imageKey := r.PathValue("image_key")
	if imageKey == "" {
		badRequest(w, "image_key wajib diisi.", "image_key")
		return
	}
	if err := h.Images.Delete(r.Context(), project.ID, tpl.ID, imageKey); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

type extraPageRequest struct {
	Title     string `json:"title"`
	Side      string `json:"side"`
	Content   string `json:"content"`
	AfterPage int    `json:"after_page"`
}

func normalizeExtraSide(side string) string {
	if strings.EqualFold(strings.TrimSpace(side), "left") {
		return "left"
	}
	return "right"
}

// CreateExtraPage implements POST /api/projects/{id}/studio/{template_id}/extra-pages.
func (h *StudioHandler) CreateExtraPage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	var req extraPageRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload halaman tambahan tidak valid.", err.Error())
		return
	}
	if utf8.RuneCountInString(req.Content) > 200000 {
		badRequest(w, "Isi halaman terlalu panjang.", "content")
		return
	}
	order, err := h.Extras.NextSortOrder(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	item := models.ExtraPage{
		ID:         uuid.NewString(),
		ProjectID:  project.ID,
		TemplateID: tpl.ID,
		Title:      strings.TrimSpace(req.Title),
		Side:       normalizeExtraSide(req.Side),
		Content:    req.Content,
		AfterPage:  req.AfterPage,
		SortOrder:  order,
	}
	if err := h.Extras.Create(r.Context(), item); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

// UpdateExtraPage implements PUT /api/projects/{id}/studio/{template_id}/extra-pages/{extra_id}.
func (h *StudioHandler) UpdateExtraPage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	item, err := h.Extras.Get(r.Context(), r.PathValue("extra_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && (item.ProjectID != project.ID || item.TemplateID != tpl.ID)) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	var req extraPageRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload halaman tambahan tidak valid.", err.Error())
		return
	}
	if utf8.RuneCountInString(req.Content) > 200000 {
		badRequest(w, "Isi halaman terlalu panjang.", "content")
		return
	}
	item.Title = strings.TrimSpace(req.Title)
	item.Side = normalizeExtraSide(req.Side)
	item.Content = req.Content
	item.AfterPage = req.AfterPage
	if err := h.Extras.Update(r.Context(), item); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// DeleteExtraPage implements DELETE /api/projects/{id}/studio/{template_id}/extra-pages/{extra_id}.
func (h *StudioHandler) DeleteExtraPage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	item, err := h.Extras.Get(r.Context(), r.PathValue("extra_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && (item.ProjectID != project.ID || item.TemplateID != tpl.ID)) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	if err := h.Extras.Delete(r.Context(), project.ID, item.ID); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func deletedIndices(list []models.PageDeletion) []int {
	result := make([]int, 0, len(list))
	for _, item := range list {
		result = append(result, item.PageIndex)
	}
	return result
}

func pageIndexFromRequest(r *http.Request) (int, bool) {
	value, err := strconv.Atoi(r.PathValue("page_index"))
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

// DeletePage hides one original template page.
func (h *StudioHandler) DeletePage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	index, ok := pageIndexFromRequest(r)
	if !ok {
		badRequest(w, "page_index tidak valid.", "page_index")
		return
	}
	count, err := h.PDF.TemplatePageCount(r.Context(), tpl)
	if err != nil || index >= count {
		badRequest(w, "Halaman tidak ditemukan.", "page_index")
		return
	}
	if err := h.Pages.AddDeletion(r.Context(), models.PageDeletion{
		ID: uuid.NewString(), ProjectID: project.ID, TemplateID: tpl.ID, PageIndex: index,
	}); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "deleted", "page_index": index})
}

// RestorePage unhides a previously deleted template page.
func (h *StudioHandler) RestorePage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	index, ok := pageIndexFromRequest(r)
	if !ok {
		badRequest(w, "page_index tidak valid.", "page_index")
		return
	}
	if err := h.Pages.RemoveDeletion(r.Context(), project.ID, tpl.ID, index); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "restored", "page_index": index})
}

// DuplicatePage inserts a copy of a template page after itself.
func (h *StudioHandler) DuplicatePage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	index, ok := pageIndexFromRequest(r)
	if !ok {
		badRequest(w, "page_index tidak valid.", "page_index")
		return
	}
	count, err := h.PDF.TemplatePageCount(r.Context(), tpl)
	if err != nil || index >= count {
		badRequest(w, "Halaman tidak ditemukan.", "page_index")
		return
	}
	duplicates, err := h.Pages.ListDuplicates(r.Context(), project.ID, tpl.ID)
	if err != nil {
		internalError(w)
		return
	}
	order := 0
	for _, item := range duplicates {
		if item.SourcePage == index {
			order++
		}
	}
	if err := h.Pages.AddDuplicate(r.Context(), models.PageDuplicate{
		ID: uuid.NewString(), ProjectID: project.ID, TemplateID: tpl.ID,
		SourcePage: index, AfterPage: index, SortOrder: order,
	}); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "duplicated", "page_index": index})
}

// UndoDuplicatePage removes the last duplicate of a template page.
func (h *StudioHandler) UndoDuplicatePage(w http.ResponseWriter, r *http.Request) {
	project, tpl, ok := h.requireTemplate(w, r)
	if !ok {
		return
	}
	index, ok := pageIndexFromRequest(r)
	if !ok {
		badRequest(w, "page_index tidak valid.", "page_index")
		return
	}
	if err := h.Pages.RemoveLastDuplicate(r.Context(), project.ID, tpl.ID, index); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			notFound(w)
			return
		}
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "removed", "page_index": index})
}

func (h *StudioHandler) requireTemplate(w http.ResponseWriter, r *http.Request) (models.Project, models.Template, bool) {
	project, ok := requireOwnedProject(w, r, h.Projects, r.PathValue("id"), userIDFrom(r))
	if !ok {
		return project, models.Template{}, false
	}
	tpl, err := h.Templates.Get(r.Context(), r.PathValue("template_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && tpl.ProjectID != project.ID) {
		notFound(w)
		return project, models.Template{}, false
	}
	if err != nil {
		internalError(w)
		return project, models.Template{}, false
	}
	return project, tpl, true
}

func (h *StudioHandler) tablesForTemplate(r *http.Request, projectID, templateID string) ([]models.Table, error) {
	tables, err := h.Tables.ListByProject(r.Context(), projectID)
	if err != nil {
		return nil, err
	}
	result := make([]models.Table, 0)
	for _, table := range tables {
		if table.SourceTemplateID == templateID {
			result = append(result, table)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].SourceLabel < result[j].SourceLabel })
	return result, nil
}

func blockKeyFromRequest(r *http.Request) string {
	value := r.PathValue("block_key")
	if decoded, err := url.PathUnescape(value); err == nil {
		value = decoded
	}
	return value
}

func parseFloat(value string, fallback float64) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
