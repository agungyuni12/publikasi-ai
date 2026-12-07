package repository

import (
	"context"
	"database/sql"
	"time"

	"publikasi-ai/internal/models"
)

type ExportRepository struct {
	DB *sql.DB
}

func NewExportRepository(db *sql.DB) *ExportRepository {
	return &ExportRepository{DB: db}
}

func (r *ExportRepository) Create(ctx context.Context, e models.Export) error {
	_, err := r.DB.ExecContext(ctx,
		`INSERT INTO exports (id, project_id, export_format, quality, file_path, status)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		e.ID, e.ProjectID, e.ExportFormat, e.Quality, e.FilePath, e.Status,
	)
	return err
}

func (r *ExportRepository) ListByProject(ctx context.Context, projectID string) ([]models.Export, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, project_id, export_format, quality, file_path, status, created_at
		 FROM exports WHERE project_id = ? ORDER BY created_at DESC`, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.Export, 0)
	for rows.Next() {
		var e models.Export
		var created time.Time
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.ExportFormat, &e.Quality, &e.FilePath, &e.Status, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = created.UTC().Format(time.RFC3339)
		list = append(list, e)
	}
	return list, rows.Err()
}
