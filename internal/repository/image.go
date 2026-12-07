package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type ImageRepository struct {
	DB *sql.DB
}

func NewImageRepository(db *sql.DB) *ImageRepository {
	return &ImageRepository{DB: db}
}

func (r *ImageRepository) ListByProject(ctx context.Context, projectID string) ([]models.ImageOverride, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, image_key, file_path, COALESCE(source_path, ''), source, scale, offset_x, offset_y, updated_at
		 FROM image_overrides WHERE project_id = ? ORDER BY template_id, image_key`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.ImageOverride, 0)
	for rows.Next() {
		item, err := scanImageOverride(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *ImageRepository) ListByTemplate(ctx context.Context, projectID, templateID string) ([]models.ImageOverride, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, image_key, file_path, COALESCE(source_path, ''), source, scale, offset_x, offset_y, updated_at
		 FROM image_overrides WHERE project_id = ? AND template_id = ? ORDER BY image_key`, projectID, templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.ImageOverride, 0)
	for rows.Next() {
		item, err := scanImageOverride(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *ImageRepository) Get(ctx context.Context, projectID, templateID, imageKey string) (models.ImageOverride, error) {
	var item models.ImageOverride
	var updated time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, template_id, image_key, file_path, COALESCE(source_path, ''), source, scale, offset_x, offset_y, updated_at
		 FROM image_overrides WHERE project_id = ? AND template_id = ? AND image_key = ?`,
		projectID, templateID, imageKey,
	).Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.ImageKey, &item.FilePath, &item.SourcePath, &item.Source, &item.Scale, &item.OffsetX, &item.OffsetY, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return item, nil
}

func (r *ImageRepository) Upsert(ctx context.Context, item models.ImageOverride) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO image_overrides (id, project_id, template_id, image_key, file_path, source_path, source, scale, offset_x, offset_y)
		 VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE file_path = VALUES(file_path), source_path = VALUES(source_path), source = VALUES(source),
		   scale = VALUES(scale), offset_x = VALUES(offset_x), offset_y = VALUES(offset_y), updated_at = CURRENT_TIMESTAMP`,
		item.ID, item.ProjectID, item.TemplateID, item.ImageKey, item.FilePath, item.SourcePath, item.Source, item.Scale, item.OffsetX, item.OffsetY,
	)
	return err
}

func (r *ImageRepository) Delete(ctx context.Context, projectID, templateID, imageKey string) error {
	_, err := r.DB.ExecContext(ctx,
		`DELETE FROM image_overrides WHERE project_id = ? AND template_id = ? AND image_key = ?`,
		projectID, templateID, imageKey,
	)
	return err
}

type imageOverrideScanner interface {
	Scan(dest ...interface{}) error
}

func scanImageOverride(row imageOverrideScanner) (models.ImageOverride, error) {
	var item models.ImageOverride
	var updated time.Time
	if err := row.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.ImageKey, &item.FilePath, &item.SourcePath, &item.Source, &item.Scale, &item.OffsetX, &item.OffsetY, &updated); err != nil {
		return item, err
	}
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return item, nil
}
