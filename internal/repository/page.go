package repository

import (
	"context"
	"database/sql"
	"errors"

	"publikasi-ai/internal/models"
)

type PageRepository struct {
	DB *sql.DB
}

func NewPageRepository(db *sql.DB) *PageRepository {
	return &PageRepository{DB: db}
}

func (r *PageRepository) ListDeletions(ctx context.Context, projectID, templateID string) ([]models.PageDeletion, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, page_index FROM page_deletions
		 WHERE project_id = ? AND template_id = ? ORDER BY page_index`, projectID, templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.PageDeletion, 0)
	for rows.Next() {
		var item models.PageDeletion
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.PageIndex); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *PageRepository) ListDuplicates(ctx context.Context, projectID, templateID string) ([]models.PageDuplicate, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, source_page, after_page, sort_order FROM page_duplicates
		 WHERE project_id = ? AND template_id = ? ORDER BY after_page, sort_order`, projectID, templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.PageDuplicate, 0)
	for rows.Next() {
		var item models.PageDuplicate
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.SourcePage, &item.AfterPage, &item.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *PageRepository) AddDeletion(ctx context.Context, item models.PageDeletion) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT IGNORE INTO page_deletions (id, project_id, template_id, page_index) VALUES (?, ?, ?, ?)`,
		item.ID, item.ProjectID, item.TemplateID, item.PageIndex,
	)
	return err
}

func (r *PageRepository) RemoveDeletion(ctx context.Context, projectID, templateID string, pageIndex int) error {
	_, err := r.DB.ExecContext(ctx,
		`DELETE FROM page_deletions WHERE project_id = ? AND template_id = ? AND page_index = ?`,
		projectID, templateID, pageIndex,
	)
	return err
}

func (r *PageRepository) AddDuplicate(ctx context.Context, item models.PageDuplicate) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO page_duplicates (id, project_id, template_id, source_page, after_page, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		item.ID, item.ProjectID, item.TemplateID, item.SourcePage, item.AfterPage, item.SortOrder,
	)
	return err
}

func (r *PageRepository) RemoveLastDuplicate(ctx context.Context, projectID, templateID string, sourcePage int) error {
	res, err := r.DB.ExecContext(ctx,
		`DELETE FROM page_duplicates WHERE project_id = ? AND template_id = ? AND source_page = ?
		 ORDER BY sort_order DESC LIMIT 1`, projectID, templateID, sourcePage,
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

var _ = errors.Is

func (r *PageRepository) ListDeletionsByProject(ctx context.Context, projectID string) ([]models.PageDeletion, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, page_index FROM page_deletions WHERE project_id = ? ORDER BY template_id, page_index`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.PageDeletion, 0)
	for rows.Next() {
		var item models.PageDeletion
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.PageIndex); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *PageRepository) ListDuplicatesByProject(ctx context.Context, projectID string) ([]models.PageDuplicate, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, template_id, source_page, after_page, sort_order FROM page_duplicates
		 WHERE project_id = ? ORDER BY template_id, after_page, sort_order`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.PageDuplicate, 0)
	for rows.Next() {
		var item models.PageDuplicate
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.SourcePage, &item.AfterPage, &item.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}
