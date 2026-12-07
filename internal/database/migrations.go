package database

import (
	"database/sql"
	"fmt"
)

var migrations = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		email VARCHAR(255) NOT NULL,
		password_hash VARCHAR(255) NOT NULL,
		name VARCHAR(150) NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE KEY uq_users_email (email)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS projects (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		user_id VARCHAR(36) NOT NULL,
		title VARCHAR(150) NOT NULL,
		description TEXT NULL,
		category VARCHAR(50) NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		KEY idx_projects_user (user_id),
		CONSTRAINT fk_projects_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS templates (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		file_name VARCHAR(255) NOT NULL,
		file_path VARCHAR(500) NOT NULL,
		file_type VARCHAR(20) NOT NULL,
		file_size BIGINT NOT NULL DEFAULT 0,
		sort_order INT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		KEY idx_templates_project (project_id),
		CONSTRAINT fk_templates_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	"CREATE TABLE IF NOT EXISTS `tables` (" +
		"id VARCHAR(36) NOT NULL PRIMARY KEY," +
		"project_id VARCHAR(36) NOT NULL," +
		"title VARCHAR(150) NOT NULL," +
		"content_json LONGTEXT NOT NULL," +
		"source_template_id VARCHAR(36) NULL," +
		"source_label VARCHAR(255) NULL," +
		"created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP," +
		"updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP," +
		"KEY idx_tables_project (project_id)," +
		"CONSTRAINT fk_tables_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",

	`CREATE TABLE IF NOT EXISTS ai_assets (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		asset_type VARCHAR(36) NOT NULL,
		content_url_or_text TEXT NOT NULL,
		metadata_json LONGTEXT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		KEY idx_ai_assets_project (project_id),
		CONSTRAINT fk_ai_assets_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS exports (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		export_format VARCHAR(10) NOT NULL,
		quality VARCHAR(10) NOT NULL,
		file_path VARCHAR(500) NOT NULL,
		status VARCHAR(20) NOT NULL DEFAULT 'completed',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		KEY idx_exports_project (project_id),
		CONSTRAINT fk_exports_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS sessions (
		token CHAR(43) NOT NULL PRIMARY KEY,
		data BLOB NOT NULL,
		expiry TIMESTAMP(6) NOT NULL,
		KEY sessions_expiry_idx (expiry)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS content_overrides (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		template_id VARCHAR(36) NOT NULL,
		block_key VARCHAR(255) NOT NULL,
		original_text LONGTEXT NULL,
		edited_text LONGTEXT NULL,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		UNIQUE KEY uq_content_override (project_id, template_id, block_key),
		KEY idx_content_overrides_project (project_id),
		KEY idx_content_overrides_template (template_id),
		CONSTRAINT fk_content_overrides_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
		CONSTRAINT fk_content_overrides_template FOREIGN KEY (template_id) REFERENCES templates (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS image_overrides (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		template_id VARCHAR(36) NOT NULL,
		image_key VARCHAR(120) NOT NULL,
		file_path VARCHAR(500) NOT NULL,
		source_path VARCHAR(500) NULL,
		source VARCHAR(20) NOT NULL DEFAULT 'upload',
		scale DOUBLE NOT NULL DEFAULT 1,
		offset_x DOUBLE NOT NULL DEFAULT 0,
		offset_y DOUBLE NOT NULL DEFAULT 0,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		UNIQUE KEY uq_image_override (project_id, template_id, image_key),
		KEY idx_image_overrides_project (project_id),
		KEY idx_image_overrides_template (template_id),
		CONSTRAINT fk_image_overrides_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
		CONSTRAINT fk_image_overrides_template FOREIGN KEY (template_id) REFERENCES templates (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS extra_pages (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		template_id VARCHAR(36) NOT NULL,
		title VARCHAR(200) NULL,
		side VARCHAR(10) NOT NULL DEFAULT 'right',
		content LONGTEXT NULL,
		source_block VARCHAR(255) NULL,
		after_page INT NOT NULL DEFAULT -1,
		sort_order INT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		KEY idx_extra_pages_template (project_id, template_id),
		CONSTRAINT fk_extra_pages_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
		CONSTRAINT fk_extra_pages_template FOREIGN KEY (template_id) REFERENCES templates (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS page_deletions (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		template_id VARCHAR(36) NOT NULL,
		page_index INT NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE KEY uq_page_deletion (project_id, template_id, page_index),
		CONSTRAINT fk_page_deletions_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
		CONSTRAINT fk_page_deletions_template FOREIGN KEY (template_id) REFERENCES templates (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS page_duplicates (
		id VARCHAR(36) NOT NULL PRIMARY KEY,
		project_id VARCHAR(36) NOT NULL,
		template_id VARCHAR(36) NOT NULL,
		source_page INT NOT NULL,
		after_page INT NOT NULL,
		sort_order INT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		KEY idx_page_duplicates_template (project_id, template_id),
		CONSTRAINT fk_page_duplicates_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
		CONSTRAINT fk_page_duplicates_template FOREIGN KEY (template_id) REFERENCES templates (id) ON DELETE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
}

// Migrate applies the base schema. It is safe to run repeatedly.
func Migrate(db *sql.DB) error {
	for i, stmt := range migrations {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migration %d failed: %w", i+1, err)
		}
	}

	// Columns added after the initial release. ensureColumn keeps these
	// migrations idempotent on databases created with the older schema.
	for _, col := range []struct{ name, ddl string }{
		{"source_template_id", "VARCHAR(36) NULL"},
		{"source_label", "VARCHAR(255) NULL"},
	} {
		if err := ensureColumn(db, "tables", col.name, col.ddl); err != nil {
			return fmt.Errorf("add tables.%s: %w", col.name, err)
		}
	}
	for _, col := range []struct{ name, ddl string }{
		{"source_path", "VARCHAR(500) NULL"},
		{"scale", "DOUBLE NOT NULL DEFAULT 1"},
		{"offset_x", "DOUBLE NOT NULL DEFAULT 0"},
		{"offset_y", "DOUBLE NOT NULL DEFAULT 0"},
	} {
		if err := ensureColumn(db, "image_overrides", col.name, col.ddl); err != nil {
			return fmt.Errorf("add image_overrides.%s: %w", col.name, err)
		}
	}
	if err := ensureColumn(db, "extra_pages", "after_page", "INT NOT NULL DEFAULT -1"); err != nil {
		return fmt.Errorf("add extra_pages.after_page: %w", err)
	}
	if err := ensureColumn(db, "extra_pages", "source_block", "VARCHAR(255) NULL"); err != nil {
		return fmt.Errorf("add extra_pages.source_block: %w", err)
	}
	return nil
}

func ensureColumn(db *sql.DB, table, column, ddl string) error {
	var count int
	err := db.QueryRow(
		`SELECT COUNT(*) FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err = db.Exec("ALTER TABLE `" + table + "` ADD COLUMN `" + column + "` " + ddl)
	return err
}
