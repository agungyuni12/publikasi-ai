package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type AssetRepository struct {
	DB *sql.DB
}

func NewAssetRepository(db *sql.DB) *AssetRepository {
	return &AssetRepository{DB: db}
}

func (r *AssetRepository) Create(ctx context.Context, a models.AIAsset) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO ai_assets (id, project_id, asset_type, content_url_or_text, metadata_json)
		 VALUES (?, ?, ?, ?, ?)`,
		a.ID, a.ProjectID, a.AssetType, a.Content, nullIfEmpty(a.MetadataJSON),
	)
	return err
}

func (r *AssetRepository) Get(ctx context.Context, id string) (models.AIAsset, error) {
	var a models.AIAsset
	var metadata sql.NullString
	var created time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, asset_type, content_url_or_text, metadata_json, created_at
		 FROM ai_assets WHERE id = ?`, id,
	).Scan(&a.ID, &a.ProjectID, &a.AssetType, &a.Content, &metadata, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	if err != nil {
		return a, err
	}
	a.MetadataJSON = metadata.String
	a.CreatedAt = created.UTC().Format(time.RFC3339)
	return a, nil
}

func (r *AssetRepository) ListByProject(ctx context.Context, projectID string) ([]models.AIAsset, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, asset_type, content_url_or_text, COALESCE(metadata_json, ''), created_at
		 FROM ai_assets WHERE project_id = ? ORDER BY created_at ASC`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.AIAsset, 0)
	for rows.Next() {
		var a models.AIAsset
		var created time.Time
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.AssetType, &a.Content, &a.MetadataJSON, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = created.UTC().Format(time.RFC3339)
		list = append(list, a)
	}
	return list, rows.Err()
}

func nullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
