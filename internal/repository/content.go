package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type ContentRepository struct {
	DB *sql.DB
}

func NewContentRepository(db *sql.DB) *ContentRepository {
	return &ContentRepository{DB: db}
}

func (r *ContentRepository) ListByProject(ctx context.Context, projectID string) ([]models.ContentOverride, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, block_key, COALESCE(original_text, ''), COALESCE(edited_text, ''), updated_at
		 FROM content_overrides WHERE project_id = ? ORDER BY template_id, block_key`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.ContentOverride, 0)
	for rows.Next() {
		item, err := scanOverride(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *ContentRepository) ListByTemplate(ctx context.Context, projectID, templateID string) ([]models.ContentOverride, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, block_key, COALESCE(original_text, ''), COALESCE(edited_text, ''), updated_at
		 FROM content_overrides WHERE project_id = ? AND template_id = ? ORDER BY block_key`, projectID, templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.ContentOverride, 0)
	for rows.Next() {
		item, err := scanOverride(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *ContentRepository) Upsert(ctx context.Context, item models.ContentOverride) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO content_overrides (id, project_id, template_id, block_key, original_text, edited_text)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE original_text = VALUES(original_text), edited_text = VALUES(edited_text), updated_at = CURRENT_TIMESTAMP`,
		item.ID, item.ProjectID, item.TemplateID, item.BlockKey, item.OriginalText, item.EditedText,
	)
	return err
}

func (r *ContentRepository) Delete(ctx context.Context, projectID, templateID, blockKey string) error {
	_, err := r.DB.ExecContext(ctx,
		`DELETE FROM content_overrides WHERE project_id = ? AND template_id = ? AND block_key = ?`,
		projectID, templateID, blockKey,
	)
	return err
}

func (r *ContentRepository) Get(ctx context.Context, projectID, templateID, blockKey string) (models.ContentOverride, error) {
	var item models.ContentOverride
	var updated time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, template_id, block_key, COALESCE(original_text, ''), COALESCE(edited_text, ''), updated_at
		 FROM content_overrides WHERE project_id = ? AND template_id = ? AND block_key = ?`,
		projectID, templateID, blockKey,
	).Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.BlockKey, &item.OriginalText, &item.EditedText, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return item, nil
}

type overrideScanner interface {
	Scan(dest ...interface{}) error
}

func scanOverride(row overrideScanner) (models.ContentOverride, error) {
	var item models.ContentOverride
	var updated time.Time
	if err := row.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.BlockKey, &item.OriginalText, &item.EditedText, &updated); err != nil {
		return item, err
	}
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return item, nil
}
