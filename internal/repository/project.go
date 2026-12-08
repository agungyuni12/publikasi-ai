package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"publikasi-ai/internal/models"
)

type ProjectRepository struct {
	DB *sql.DB
}

func NewProjectRepository(db *sql.DB) *ProjectRepository {
	return &ProjectRepository{DB: db}
}

func (r *ProjectRepository) Create(ctx context.Context, p models.Project) (models.Project, error) {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO projects (id, user_id, title, description, category) VALUES (?, ?, ?, ?, ?)`,
		p.ID, p.UserID, p.Title, p.Description, p.Category,
	)
	if err != nil {
		return p, err
	}
	return r.Get(ctx, p.ID)
}

func (r *ProjectRepository) Get(ctx context.Context, id string) (models.Project, error) {
	var p models.Project
	var description sql.NullString
	var created, updated time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, user_id, title, COALESCE(description, ''), category, created_at, updated_at FROM projects WHERE id = ?`,
		id,
	).Scan(&p.ID, &p.UserID, &p.Title, &description, &p.Category, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Description = description.String
	p.CreatedAt = created.UTC().Format(time.RFC3339)
	p.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return p, nil
}

func (r *ProjectRepository) ListAll(ctx context.Context) ([]models.Project, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT p.id, p.user_id, p.title, COALESCE(p.description, ''), p.category, p.created_at, p.updated_at,
			(SELECT COUNT(*) FROM templates t WHERE t.project_id = p.id),
			(SELECT COUNT(*) FROM `+"`tables`"+` tb WHERE tb.project_id = p.id),
			(SELECT COUNT(*) FROM ai_assets a WHERE a.project_id = p.id)
		FROM projects p
		ORDER BY p.created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := make([]models.Project, 0)
	for rows.Next() {
		var p models.Project
		var description sql.NullString
		var created, updated time.Time
		if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &description, &p.Category, &created, &updated,
			&p.TemplateCount, &p.TableCount, &p.AssetCount); err != nil {
			return nil, err
		}
		p.Description = description.String
		p.CreatedAt = created.UTC().Format(time.RFC3339)
		p.UpdatedAt = updated.UTC().Format(time.RFC3339)
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// Delete removes a project and all of its child rows.
func (r *ProjectRepository) Delete(ctx context.Context, id string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statements := []string{
		"DELETE FROM content_overrides WHERE project_id = ?",
		"DELETE FROM image_overrides WHERE project_id = ?",
		"DELETE FROM extra_pages WHERE project_id = ?",
		"DELETE FROM page_deletions WHERE project_id = ?",
		"DELETE FROM page_duplicates WHERE project_id = ?",
		"DELETE FROM exports WHERE project_id = ?",
		"DELETE FROM ai_assets WHERE project_id = ?",
		"DELETE FROM `tables` WHERE project_id = ?",
		"DELETE FROM templates WHERE project_id = ?",
		"DELETE FROM projects WHERE id = ?",
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
