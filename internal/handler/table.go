package handler

import (
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
	"publikasi-ai/internal/service"
)

type TableHandler struct {
	Projects  *repository.ProjectRepository
	Templates *repository.TemplateRepository
	Tables    *repository.TableRepository
	Storage   *service.Storage
}

type cellRequest struct {
	RowIndex  int    `json:"row_index"`
	ColumnKey string `json:"column_key"`
	Value     string `json:"value"`
}

// Import implements POST /api/projects/{id}/tables/import.
func (h *TableHandler) Import(w http.ResponseWriter, r *http.Request) {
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
		badRequest(w, "File Excel wajib diunggah pada field 'file'.", "file")
		return
	}
	defer file.Close()

	if strings.ToLower(filepath.Ext(header.Filename)) != ".xlsx" {
		badRequest(w, "Format file harus .xlsx.", "file")
		return
	}
	if header.Size > maxTemplateBytes {
		badRequest(w, "Ukuran file maksimal 200 MB.", "file")
		return
	}

	parsed, err := service.ParseXLSX(file, strings.TrimSpace(r.FormValue("sheet_name")))
	if err != nil {
		badRequest(w, "Gagal memproses file Excel.", err.Error())
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = parsed.SheetName
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename))
	}
	if len([]rune(title)) > 150 {
		title = string([]rune(title)[:150])
	}

	contentJSON, err := parsed.Content.Encode()
	if err != nil {
		internalError(w)
		return
	}

	table := models.Table{
		ID:          uuid.NewString(),
		ProjectID:   project.ID,
		Title:       title,
		ContentJSON: contentJSON,
	}
	if err := h.Tables.Create(r.Context(), table); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"table_id":   table.ID,
		"title":      table.Title,
		"sheet_name": parsed.SheetName,
		"row_count":  len(parsed.Content.Rows),
		"columns":    parsed.Content.Headers,
	})
}

// Get implements GET /api/projects/{id}/tables/{table_id}.
func (h *TableHandler) Get(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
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
	if content.Headers == nil {
		content.Headers = []string{}
	}
	if content.Rows == nil {
		content.Rows = [][]string{}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"table_id":    table.ID,
		"title":       table.Title,
		"headers":     content.Headers,
		"rows":        content.Rows,
		"columns":     content.Headers,
		"column_defs": content.Columns,
		"row_count":   len(content.Rows),
	})
}

// UpdateCell implements PUT /api/projects/{id}/tables/{table_id}/cell.
func (h *TableHandler) UpdateCell(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && table.ProjectID != project.ID) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}

	var req cellRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload edit sel tidak valid.", err.Error())
		return
	}
	if strings.TrimSpace(req.ColumnKey) == "" {
		badRequest(w, "column_key wajib diisi.", "column_key")
		return
	}
	req.Value = service.SanitizeXMLText(req.Value)

	content, err := models.Decode(table.ContentJSON)
	if err != nil {
		internalError(w)
		return
	}

	col := service.ResolveColumn(content, req.ColumnKey)
	if col < 0 {
		badRequest(w, "Kolom tidak ditemukan pada tabel.", "column_key")
		return
	}
	if req.RowIndex < 0 || req.RowIndex >= len(content.Rows) {
		badRequest(w, "row_index di luar jangkauan data tabel.", "row_index")
		return
	}

	row := content.Rows[req.RowIndex]
	if len(row) < len(content.Headers) {
		padded := make([]string, len(content.Headers))
		copy(padded, row)
		row = padded
	}
	row[col] = req.Value

	// Validate that numeric columns keep numeric values before committing.
	if _, isNumeric := service.NumericColumn(content, col); isNumeric {
		if strings.TrimSpace(req.Value) != "" {
			if _, ok := service.ParseNumber(req.Value); !ok {
				badRequest(w, "Nilai sel harus berupa angka untuk kolom ini.", "value")
				return
			}
		}
	}
	content.Rows[req.RowIndex] = row

	encoded, err := content.Encode()
	if err != nil {
		internalError(w)
		return
	}
	if err := h.Tables.UpdateContent(r.Context(), table.ID, encoded); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":     "updated",
		"row_index":  req.RowIndex,
		"column_key": req.ColumnKey,
		"value":      req.Value,
	})
}

// AddRow implements POST /api/projects/{id}/tables/{table_id}/rows.
func (h *TableHandler) AddRow(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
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

	content.Rows = append(content.Rows, make([]string, len(content.Headers)))
	encoded, err := content.Encode()
	if err != nil {
		internalError(w)
		return
	}
	if err := h.Tables.UpdateContent(r.Context(), table.ID, encoded); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"status":    "created",
		"row_index": len(content.Rows) - 1,
		"row_count": len(content.Rows),
	})
}

// DeleteRow implements DELETE /api/projects/{id}/tables/{table_id}/rows/{row_index}.
func (h *TableHandler) DeleteRow(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && table.ProjectID != project.ID) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}

	rowIndex, err := strconv.Atoi(r.PathValue("row_index"))
	if err != nil {
		badRequest(w, "row_index tidak valid.", "row_index")
		return
	}

	content, err := models.Decode(table.ContentJSON)
	if err != nil {
		internalError(w)
		return
	}
	if rowIndex < 0 || rowIndex >= len(content.Rows) {
		badRequest(w, "row_index di luar jangkauan data tabel.", "row_index")
		return
	}

	content.Rows = append(content.Rows[:rowIndex], content.Rows[rowIndex+1:]...)
	encoded, err := content.Encode()
	if err != nil {
		internalError(w)
		return
	}
	if err := h.Tables.UpdateContent(r.Context(), table.ID, encoded); err != nil {
		internalError(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "deleted",
		"row_index": rowIndex,
		"row_count": len(content.Rows),
	})
}

// List implements GET /api/projects/{id}/tables.
func (h *TableHandler) List(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}

	tables, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	result := make([]map[string]interface{}, 0, len(tables))
	for _, t := range tables {
		content, _ := models.Decode(t.ContentJSON)
		result = append(result, map[string]interface{}{
			"table_id":           t.ID,
			"title":              t.Title,
			"row_count":          len(content.Rows),
			"columns":            content.Headers,
			"source_template_id": t.SourceTemplateID,
			"source_label":       t.SourceLabel,
			"created_at":         t.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"tables": result})
}

// ExtractFromTemplates implements POST /api/projects/{id}/tables/extract-templates.
// It reads tables embedded in the project's templates and stores them as
// editable datasets. Existing extracted tables are kept so manual edits are
// preserved; tables whose template was removed are cleaned up.
func (h *TableHandler) ExtractFromTemplates(w http.ResponseWriter, r *http.Request) {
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
	existing, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}

	existingByKey := make(map[string]models.Table)
	for _, table := range existing {
		if table.SourceTemplateID != "" {
			existingByKey[tableSourceKey(table.SourceTemplateID, table.SourceLabel)] = table
		}
	}

	parsedKeys := make(map[string]bool)
	failedTemplates := make(map[string]bool)
	created := 0
	parseFailures := 0
	readErrors := 0
	otherErrors := make(map[string]int)

	for _, tpl := range templates {
		data, err := h.Storage.Read(tpl.FilePath)
		if err != nil {
			failedTemplates[tpl.ID] = true
			readErrors++
			continue
		}
		extracted, err := service.ParseTemplateTables(tpl.FileName, data)
		if err != nil {
			failedTemplates[tpl.ID] = true
			parseFailures++
			otherErrors[err.Error()]++
			continue
		}

		for _, et := range extracted {
			key := tableSourceKey(tpl.ID, et.Name)
			parsedKeys[key] = true
			if _, exists := existingByKey[key]; exists {
				continue
			}
			contentJSON, err := et.Content.Encode()
			if err != nil {
				otherErrors["Gagal menyandikan tabel "+et.Name]++
				continue
			}
			table := models.Table{
				ID:               uuid.NewString(),
				ProjectID:        project.ID,
				Title:            et.Name,
				ContentJSON:      contentJSON,
				SourceTemplateID: tpl.ID,
				SourceLabel:      et.Name,
			}
			if err := h.Tables.Create(r.Context(), table); err != nil {
				otherErrors["Gagal menyimpan tabel "+et.Name]++
				continue
			}
			created++
		}
	}

	removed := 0
	for key, table := range existingByKey {
		if parsedKeys[key] || failedTemplates[table.SourceTemplateID] {
			continue
		}
		if err := h.Tables.Delete(r.Context(), table.ID); err == nil {
			removed++
		}
	}

	messages := make([]string, 0, len(otherErrors)+2)
	if readErrors > 0 {
		messages = append(messages, fmt.Sprintf("%d template tidak dapat dibaca dari penyimpanan", readErrors))
	}
	for message, count := range otherErrors {
		if count > 1 {
			message = fmt.Sprintf("%s (%d template)", message, count)
		}
		messages = append(messages, message)
	}
	sort.Strings(messages)

	tables, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	result := make([]map[string]interface{}, 0, len(tables))
	for _, t := range tables {
		content, _ := models.Decode(t.ContentJSON)
		result = append(result, map[string]interface{}{
			"table_id":           t.ID,
			"title":              t.Title,
			"row_count":          len(content.Rows),
			"columns":            content.Headers,
			"source_template_id": t.SourceTemplateID,
			"source_label":       t.SourceLabel,
			"created_at":         t.CreatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"created":  created,
		"removed":  removed,
		"skipped":  readErrors + parseFailures,
		"messages": messages,
		"tables":   result,
	})
}

func tableSourceKey(templateID, label string) string {
	return templateID + "\x00" + label
}

// DownloadTemplate implements GET /api/projects/{id}/tables/{table_id}/template.
func (h *TableHandler) DownloadTemplate(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}
	table, content, ok := h.loadTable(w, r, project.ID)
	if !ok {
		return
	}
	data, err := service.BuildTableWorkbook([]service.WorkbookTable{{
		TableID: table.ID,
		Title:   table.Title,
		Content: content,
	}})
	if err != nil {
		internalError(w)
		return
	}
	writeWorkbook(w, data, project.Title+" - "+service.TableSheetLabel(table.Title)+".xlsx")
}

// DownloadTemplates implements GET /api/projects/{id}/tables/template?ids=...
func (h *TableHandler) DownloadTemplates(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}
	all, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	byID := make(map[string]models.Table, len(all))
	for _, table := range all {
		byID[table.ID] = table
	}
	selected := make([]models.Table, 0, len(all))
	ids := strings.TrimSpace(r.URL.Query().Get("ids"))
	if ids == "" {
		selected = all
	} else {
		seen := make(map[string]bool)
		for _, id := range strings.Split(ids, ",") {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if table, ok := byID[id]; ok {
				selected = append(selected, table)
				seen[id] = true
			}
		}
	}
	if len(selected) == 0 {
		badRequest(w, "Tidak ada tabel yang dipilih.", "ids")
		return
	}
	workbook := make([]service.WorkbookTable, 0, len(selected))
	for _, table := range selected {
		content, err := models.Decode(table.ContentJSON)
		if err != nil {
			continue
		}
		workbook = append(workbook, service.WorkbookTable{TableID: table.ID, Title: table.Title, Content: content})
	}
	if len(workbook) == 0 {
		badRequest(w, "Tabel terpilih tidak memiliki data yang dapat diunduh.")
		return
	}
	data, err := service.BuildTableWorkbook(workbook)
	if err != nil {
		internalError(w)
		return
	}
	name := project.Title + " - Template Tabel.xlsx"
	if len(workbook) == 1 {
		name = project.Title + " - " + service.TableSheetLabel(workbook[0].Title) + ".xlsx"
	}
	writeWorkbook(w, data, name)
}

// ImportInto implements POST /api/projects/{id}/tables/{table_id}/import.
// It replaces one table's content from the first (or requested) sheet.
func (h *TableHandler) ImportInto(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}
	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && table.ProjectID != project.ID) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	file, _, ok := parseXLSXUpload(w, r)
	if !ok {
		return
	}
	defer file.Close()
	parsed, err := service.ParseXLSX(file, strings.TrimSpace(r.FormValue("sheet_name")))
	if err != nil {
		badRequest(w, "Gagal memproses file Excel.", err.Error())
		return
	}
	encoded, err := parsed.Content.Encode()
	if err != nil {
		internalError(w)
		return
	}
	if err := h.Tables.UpdateContent(r.Context(), table.ID, encoded); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"table_id":   table.ID,
		"title":      table.Title,
		"sheet_name": parsed.SheetName,
		"row_count":  len(parsed.Content.Rows),
		"columns":    parsed.Content.Headers,
		"updated":    1,
	})
}

// ImportTemplates implements POST /api/projects/{id}/tables/import-bulk.
// Every sheet is matched to an existing table (by hidden metadata or title);
// unmatched sheets can optionally create new tables.
func (h *TableHandler) ImportTemplates(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	project, ok := requireOwnedProject(w, r, h.Projects, projectID, userIDFrom(r))
	if !ok {
		return
	}
	file, _, ok := parseXLSXUpload(w, r)
	if !ok {
		return
	}
	defer file.Close()

	createMissing := strings.EqualFold(strings.TrimSpace(r.FormValue("create_missing")), "true") || r.FormValue("create_missing") == "1"
	sheets, err := service.ParseXLSXSheets(file)
	if err != nil {
		badRequest(w, "Gagal memproses file Excel.", err.Error())
		return
	}
	existing, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	byID := make(map[string]models.Table, len(existing))
	byName := make(map[string][]models.Table, len(existing)*2)
	for _, table := range existing {
		byID[table.ID] = table
		for _, label := range []string{table.Title, table.SourceLabel} {
			key := normalizeTableName(label)
			if key == "" {
				continue
			}
			byName[key] = append(byName[key], table)
		}
	}

	updated, created, skipped := 0, 0, 0
	used := make(map[string]bool)
	messages := make([]string, 0)
	for _, sheet := range sheets {
		var target *models.Table
		if sheet.TableID != "" {
			if table, ok := byID[sheet.TableID]; ok {
				target = &table
			}
		}
		if target == nil {
			for _, candidate := range []string{sheet.SheetName, sheet.Title} {
				key := normalizeTableName(candidate)
				if key == "" {
					continue
				}
				for index := range byName[key] {
					candidateTable := byName[key][index]
					if !used[candidateTable.ID] {
						target = &candidateTable
						break
					}
				}
				if target != nil {
					break
				}
			}
		}
		if target != nil {
			encoded, err := sheet.Content.Encode()
			if err != nil {
				skipped++
				messages = append(messages, "Gagal menyandikan sheet "+sheet.SheetName)
				continue
			}
			if err := h.Tables.UpdateContent(r.Context(), target.ID, encoded); err != nil {
				skipped++
				messages = append(messages, "Gagal memperbarui tabel "+target.Title)
				continue
			}
			used[target.ID] = true
			updated++
			continue
		}
		if createMissing {
			title := strings.TrimSpace(sheet.Title)
			if title == "" {
				title = strings.TrimSpace(sheet.SheetName)
			}
			if title == "" {
				title = "Tabel impor"
			}
			encoded, err := sheet.Content.Encode()
			if err != nil {
				skipped++
				messages = append(messages, "Gagal menyandikan sheet "+sheet.SheetName)
				continue
			}
			table := models.Table{
				ID:          uuid.NewString(),
				ProjectID:   project.ID,
				Title:       title,
				ContentJSON: encoded,
			}
			if err := h.Tables.Create(r.Context(), table); err != nil {
				skipped++
				messages = append(messages, "Gagal membuat tabel "+title)
				continue
			}
			created++
			continue
		}
		skipped++
		messages = append(messages, "Sheet "+sheet.SheetName+" tidak cocok dengan tabel mana pun")
	}

	tables, err := h.Tables.ListByProject(r.Context(), project.ID)
	if err != nil {
		internalError(w)
		return
	}
	result := make([]map[string]interface{}, 0, len(tables))
	for _, t := range tables {
		content, _ := models.Decode(t.ContentJSON)
		result = append(result, map[string]interface{}{
			"table_id":           t.ID,
			"title":              t.Title,
			"row_count":          len(content.Rows),
			"columns":            content.Headers,
			"source_template_id": t.SourceTemplateID,
			"source_label":       t.SourceLabel,
			"created_at":         t.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"updated":  updated,
		"created":  created,
		"skipped":  skipped,
		"messages": messages,
		"tables":   result,
	})
}

func (h *TableHandler) loadTable(w http.ResponseWriter, r *http.Request, projectID string) (models.Table, models.TableContent, bool) {
	table, err := h.Tables.Get(r.Context(), r.PathValue("table_id"))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && table.ProjectID != projectID) {
		notFound(w)
		return models.Table{}, models.TableContent{}, false
	}
	if err != nil {
		internalError(w)
		return models.Table{}, models.TableContent{}, false
	}
	content, err := models.Decode(table.ContentJSON)
	if err != nil {
		internalError(w)
		return models.Table{}, models.TableContent{}, false
	}
	return table, content, true
}

func parseXLSXUpload(w http.ResponseWriter, r *http.Request) (multipart.File, *multipart.FileHeader, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBytes)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		badRequest(w, "Gagal membaca multipart form. Pastikan ukuran file tidak melebihi 200 MB.")
		return nil, nil, false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		badRequest(w, "File Excel wajib diunggah pada field 'file'.", "file")
		return nil, nil, false
	}
	if strings.ToLower(filepath.Ext(header.Filename)) != ".xlsx" {
		file.Close()
		badRequest(w, "Format file harus .xlsx.", "file")
		return nil, nil, false
	}
	if header.Size > maxTemplateBytes {
		file.Close()
		badRequest(w, "Ukuran file maksimal 200 MB.", "file")
		return nil, nil, false
	}
	return file, header, true
}

func writeWorkbook(w http.ResponseWriter, data []byte, filename string) {
	fallback := asciiFilename(filename)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", fallback, url.PathEscape(filename)))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func asciiFilename(name string) string {
	var builder strings.Builder
	for _, r := range name {
		invalid := r < 32 || r >= 128 || strings.ContainsRune(`"\\/:*?<>|`, r)
		if invalid {
			builder.WriteRune('_')
		} else {
			builder.WriteRune(r)
		}
	}
	value := strings.TrimSpace(builder.String())
	if value == "" {
		return "template.xlsx"
	}
	return value
}

func normalizeTableName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", " ")
	return strings.Join(strings.Fields(value), " ")
}
