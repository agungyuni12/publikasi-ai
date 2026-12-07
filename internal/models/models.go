package models

import "encoding/json"

type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	CreatedAt    string `json:"created_at"`
}

type Project struct {
	ID            string `json:"id"`
	UserID        string `json:"user_id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Category      string `json:"category"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	TemplateCount int    `json:"template_count"`
	TableCount    int    `json:"table_count"`
	AssetCount    int    `json:"asset_count"`
}

type Template struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	FileName  string `json:"file_name"`
	FilePath  string `json:"file_path"`
	FileType  string `json:"file_type"`
	FileSize  int64  `json:"file_size"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at"`
}

type Table struct {
	ID               string `json:"id"`
	ProjectID        string `json:"project_id"`
	Title            string `json:"title"`
	ContentJSON      string `json:"-"`
	SourceTemplateID string `json:"source_template_id,omitempty"`
	SourceLabel      string `json:"source_label,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type AIAsset struct {
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	AssetType    string `json:"asset_type"`
	Content      string `json:"content_url_or_text"`
	MetadataJSON string `json:"metadata_json,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// Column is a derived, human friendly view of a table header.
type Column struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// TableContent is the canonical JSON document stored in tables.content_json.
type TableContent struct {
	Headers []string   `json:"headers"`
	Columns []Column   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Decode parses a stored content_json document.
func Decode(raw string) (TableContent, error) {
	var content TableContent
	if raw == "" {
		return content, nil
	}
	err := json.Unmarshal([]byte(raw), &content)
	return content, err
}

// Encode serialises a TableContent document.
func (t TableContent) Encode() (string, error) {
	b, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

type ChartMetadata struct {
	TableID   string `json:"table_id"`
	ChartType string `json:"chart_type"`
	XColumn   string `json:"x_column"`
	YColumn   string `json:"y_column"`
	SVG       string `json:"svg"`
}

type Export struct {
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	ExportFormat string `json:"export_format"`
	Quality      string `json:"quality"`
	FilePath     string `json:"file_path"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
}

// ExtraPage is a manually added continuation page for a template.
type ExtraPage struct {
	ID          string `json:"extra_id"`
	ProjectID   string `json:"project_id"`
	TemplateID  string `json:"template_id"`
	Title       string `json:"title"`
	Side        string `json:"side"`
	Content     string `json:"content"`
	SourceBlock string `json:"source_block,omitempty"`
	AfterPage   int    `json:"after_page"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type PageDeletion struct {
	ID         string `json:"id"`
	ProjectID  string `json:"project_id"`
	TemplateID string `json:"template_id"`
	PageIndex  int    `json:"page_index"`
}

type PageDuplicate struct {
	ID         string `json:"duplicate_id"`
	ProjectID  string `json:"project_id"`
	TemplateID string `json:"template_id"`
	SourcePage int    `json:"source_page"`
	AfterPage  int    `json:"after_page"`
	SortOrder  int    `json:"sort_order"`
}

// ImageOverride replaces a linked image in a template.
type ImageOverride struct {
	ID         string  `json:"id"`
	ProjectID  string  `json:"project_id"`
	TemplateID string  `json:"template_id"`
	ImageKey   string  `json:"image_key"`
	FilePath   string  `json:"file_path"`
	SourcePath string  `json:"source_path"`
	Source     string  `json:"source"`
	Scale      float64 `json:"scale"`
	OffsetX    float64 `json:"offset_x"`
	OffsetY    float64 `json:"offset_y"`
	UpdatedAt  string  `json:"updated_at"`
}

// ContentOverride stores an edited paragraph for a template story block.
type ContentOverride struct {
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	TemplateID   string `json:"template_id"`
	BlockKey     string `json:"block_key"`
	OriginalText string `json:"original_text"`
	EditedText   string `json:"edited_text"`
	UpdatedAt    string `json:"updated_at"`
}
