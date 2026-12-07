package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type TemplateRepository struct {
	DB *sql.DB
}

func NewTemplateRepository(db *sql.DB) *TemplateRepository {
	return &TemplateRepository{DB: db}
}

func (r *TemplateRepository) NextSortOrder(ctx context.Context, projectID string) (int, error) {
	var order int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM templates WHERE project_id = ?`, projectID,
	).Scan(&order)
	return order, err
}

func (r *TemplateRepository) Create(ctx context.Context, t models.Template) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO templates (id, project_id, file_name, file_path, file_type, file_size, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.FileName, t.FilePath, t.FileType, t.FileSize, t.SortOrder,
	)
	return err
}

func (r *TemplateRepository) Get(ctx context.Context, id string) (models.Template, error) {
	var t models.Template
	var created time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, file_name, file_path, file_type, file_size, sort_order, created_at
		 FROM templates WHERE id = ?`, id,
	).Scan(&t.ID, &t.ProjectID, &t.FileName, &t.FilePath, &t.FileType, &t.FileSize, &t.SortOrder, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	t.CreatedAt = created.UTC().Format(time.RFC3339)
	return t, nil
}

func (r *TemplateRepository) ListByProject(ctx context.Context, projectID string) ([]models.Template, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, file_name, file_path, file_type, file_size, sort_order, created_at
		 FROM templates WHERE project_id = ? ORDER BY sort_order ASC, created_at ASC`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.Template, 0)
	for rows.Next() {
		var t models.Template
		var created time.Time
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.FileName, &t.FilePath, &t.FileType, &t.FileSize, &t.SortOrder, &created); err != nil {
			return nil, err
		}
		t.CreatedAt = created.UTC().Format(time.RFC3339)
		list = append(list, t)
	}
	return list, rows.Err()
}

func (r *TemplateRepository) Delete(ctx context.Context, id string) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM templates WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Reorder persists the given template order for a project.
func (r *TemplateRepository) Reorder(ctx context.Context, projectID string, ids []string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT id FROM templates WHERE project_id = ?`, projectID)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, id := range ids {
		if !existing[id] {
			return ErrNotFound
		}
	}

	stmt, err := tx.PrepareContext(ctx, `UPDATE templates SET sort_order = ? WHERE id = ? AND project_id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for i, id := range ids {
		if _, err := stmt.ExecContext(ctx, i, id, projectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
