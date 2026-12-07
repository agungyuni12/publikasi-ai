package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type ExtraRepository struct {
	DB *sql.DB
}

func NewExtraRepository(db *sql.DB) *ExtraRepository {
	return &ExtraRepository{DB: db}
}

func (r *ExtraRepository) ListByProject(ctx context.Context, projectID string) ([]models.ExtraPage, error) {
	return r.list(ctx, `WHERE project_id = ? ORDER BY template_id, sort_order, created_at`, projectID)
}

func (r *ExtraRepository) ListByTemplate(ctx context.Context, projectID, templateID string) ([]models.ExtraPage, error) {
	return r.list(ctx, `WHERE project_id = ? AND template_id = ? ORDER BY sort_order, created_at`, projectID, templateID)
}

func (r *ExtraRepository) list(ctx context.Context, where string, args ...interface{}) ([]models.ExtraPage, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, COALESCE(title, ''), side, COALESCE(content, ''), COALESCE(source_block, ''), after_page, sort_order, created_at, updated_at
		 FROM extra_pages `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.ExtraPage, 0)
	for rows.Next() {
		var item models.ExtraPage
		var created, updated time.Time
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.Title, &item.Side, &item.Content, &item.SourceBlock, &item.AfterPage, &item.SortOrder, &created, &updated); err != nil {
			return nil, err
		}
		item.CreatedAt = created.UTC().Format(time.RFC3339)
		item.UpdatedAt = updated.UTC().Format(time.RFC3339)
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *ExtraRepository) Get(ctx context.Context, id string) (models.ExtraPage, error) {
	var item models.ExtraPage
	var created, updated time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, project_id, template_id, COALESCE(title, ''), side, COALESCE(content, ''), COALESCE(source_block, ''), after_page, sort_order, created_at, updated_at
		 FROM extra_pages WHERE id = ?`, id,
	).Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.Title, &item.Side, &item.Content, &item.SourceBlock, &item.AfterPage, &item.SortOrder, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	item.CreatedAt = created.UTC().Format(time.RFC3339)
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return item, nil
}

func (r *ExtraRepository) NextSortOrder(ctx context.Context, projectID, templateID string) (int, error) {
	var order int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM extra_pages WHERE project_id = ? AND template_id = ?`,
		projectID, templateID,
	).Scan(&order)
	return order, err
}

func (r *ExtraRepository) Create(ctx context.Context, item models.ExtraPage) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO extra_pages (id, project_id, template_id, title, side, content, source_block, after_page, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		item.ID, item.ProjectID, item.TemplateID, item.Title, item.Side, item.Content, item.SourceBlock, item.AfterPage, item.SortOrder,
	)
	return err
}

func (r *ExtraRepository) Update(ctx context.Context, item models.ExtraPage) error {
	res, err := r.DB.ExecContext(ctx,
		`UPDATE extra_pages SET title = ?, side = ?, content = ?, source_block = NULLIF(?, ''), after_page = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND project_id = ?`,
		item.Title, item.Side, item.Content, item.SourceBlock, item.AfterPage, item.ID, item.ProjectID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ExtraRepository) Delete(ctx context.Context, projectID, id string) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM extra_pages WHERE id = ? AND project_id = ?`, id, projectID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ExtraRepository) DeleteBySourceBlock(ctx context.Context, projectID, templateID, sourceBlock string) error {
	_, err := r.DB.ExecContext(ctx,
		`DELETE FROM extra_pages WHERE project_id = ? AND template_id = ? AND source_block = ?`,
		projectID, templateID, sourceBlock,
	)
	return err
}
