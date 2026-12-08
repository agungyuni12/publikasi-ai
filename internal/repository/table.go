package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type TableRepository struct {
	DB *sql.DB
}

func NewTableRepository(db *sql.DB) *TableRepository {
	return &TableRepository{DB: db}
}

func (r *TableRepository) Create(ctx context.Context, t models.Table) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO `+"`tables`"+` (id, project_id, title, content_json, source_template_id, source_label)
		 VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''))`,
		t.ID, t.ProjectID, t.Title, t.ContentJSON, t.SourceTemplateID, t.SourceLabel,
	)
	return err
}

func (r *TableRepository) Get(ctx context.Context, id string) (models.Table, error) {
	var t models.Table
	var sourceID, sourceLabel sql.NullString
	var created, updated time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, title, content_json, source_template_id, source_label, created_at, updated_at
		 FROM `+"`tables`"+` WHERE id = ?`, id,
	).Scan(&t.ID, &t.ProjectID, &t.Title, &t.ContentJSON, &sourceID, &sourceLabel, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	t.SourceTemplateID = sourceID.String
	t.SourceLabel = sourceLabel.String
	t.CreatedAt = created.UTC().Format(time.RFC3339)
	t.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return t, nil
}

func (r *TableRepository) ListByProject(ctx context.Context, projectID string) ([]models.Table, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, title, content_json, source_template_id, source_label, created_at, updated_at
		 FROM `+"`tables`"+` WHERE project_id = ? ORDER BY created_at ASC`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.Table, 0)
	for rows.Next() {
		var t models.Table
		var sourceID, sourceLabel sql.NullString
		var created, updated time.Time
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.ContentJSON, &sourceID, &sourceLabel, &created, &updated); err != nil {
			return nil, err
		}
		t.SourceTemplateID = sourceID.String
		t.SourceLabel = sourceLabel.String
		t.CreatedAt = created.UTC().Format(time.RFC3339)
		t.UpdatedAt = updated.UTC().Format(time.RFC3339)
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	SortTablesNaturally(list)
	return list, nil
}

func (r *TableRepository) UpdateContent(ctx context.Context, id, contentJSON string) error {
	_, err := r.DB.ExecContext(ctx,
		`UPDATE `+"`tables`"+` SET content_json = ?, updated_at = CURRENT_TIMESTAMP(6) WHERE id = ?`,
		contentJSON, id,
	)
	return err
}

func (r *TableRepository) Delete(ctx context.Context, id string) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM `+"`tables`"+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
