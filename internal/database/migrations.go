package database

import (
	"database/sql"
	"fmt"
)

type Migration struct {
	Version int
	Name    string
	SQL     string
}

// migrations contains ordered SQL migrations
var migrations = []Migration{
	{
		Version: 1,
		Name:    "create_contacts_table",
		SQL: `
			CREATE TABLE IF NOT EXISTS contacts (
				id TEXT PRIMARY KEY,
				email TEXT NOT NULL UNIQUE,
				first_name TEXT NOT NULL DEFAULT '',
				last_name TEXT NOT NULL DEFAULT '',
				attributes JSON NOT NULL DEFAULT '{}',
				status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'unsubscribed', 'bounced')),
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);

			CREATE INDEX IF NOT EXISTS idx_contacts_email ON contacts(email);
			CREATE INDEX IF NOT EXISTS idx_contacts_status ON contacts(status);
		`,
	},
	{
		Version: 2,
		Name:    "create_segments_and_membership_tables",
		SQL: `
			CREATE TABLE IF NOT EXISTS segments (
				id TEXT PRIMARY KEY,
				name TEXT NOT NULL UNIQUE,
				description TEXT NOT NULL DEFAULT '',
				type TEXT NOT NULL DEFAULT 'static' CHECK (type IN ('static', 'dynamic')),
				filter_rules JSON NOT NULL DEFAULT '[]',
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);

			CREATE INDEX IF NOT EXISTS idx_segments_type ON segments(type);

			CREATE TABLE IF NOT EXISTS contact_segments (
				contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
				segment_id TEXT NOT NULL REFERENCES segments(id) ON DELETE CASCADE,
				added_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY (contact_id, segment_id)
			);

			CREATE INDEX IF NOT EXISTS idx_contact_segments_segment ON contact_segments(segment_id);
		`,
	},
	{
		Version: 3,
		Name:    "create_templates_table",
		SQL: `
			CREATE TABLE IF NOT EXISTS templates (
				id TEXT PRIMARY KEY,
				name TEXT NOT NULL UNIQUE,
				subject_template TEXT NOT NULL,
				body_html TEXT NOT NULL,
				body_text TEXT NOT NULL,
				variables JSON NOT NULL DEFAULT '[]',
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);

			CREATE INDEX IF NOT EXISTS idx_templates_name ON templates(name);
		`,
	},
	{
		Version: 4,
		Name:    "create_dispatch_logs_table",
		SQL: `
			CREATE TABLE IF NOT EXISTS dispatch_logs (
				id TEXT PRIMARY KEY,
				campaign_id TEXT NOT NULL DEFAULT '',
				contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
				status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'retrying')),
				attempts INTEGER NOT NULL DEFAULT 0,
				last_error TEXT NOT NULL DEFAULT '',
				next_retry_at DATETIME,
				sent_at DATETIME,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);

			CREATE INDEX IF NOT EXISTS idx_dispatch_logs_status ON dispatch_logs(status);
			CREATE INDEX IF NOT EXISTS idx_dispatch_logs_retry ON dispatch_logs(status, next_retry_at);
			CREATE INDEX IF NOT EXISTS idx_dispatch_logs_contact ON dispatch_logs(contact_id);
		`,
	},
	{
		Version: 5,
		Name:    "create_campaigns_table",
		SQL: `
			CREATE TABLE IF NOT EXISTS campaigns (
				id TEXT PRIMARY KEY,
				title TEXT NOT NULL,
				template_id TEXT NOT NULL REFERENCES templates(id),
				segment_id TEXT NOT NULL REFERENCES segments(id),
				status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'scheduled', 'running', 'paused', 'completed', 'failed')),
				scheduled_at DATETIME,
				started_at DATETIME,
				completed_at DATETIME,
				total_recipients INTEGER NOT NULL DEFAULT 0,
				sent_count INTEGER NOT NULL DEFAULT 0,
				failed_count INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);

			CREATE INDEX IF NOT EXISTS idx_campaigns_status ON campaigns(status);
			CREATE INDEX IF NOT EXISTS idx_campaigns_scheduled ON campaigns(scheduled_at);
		`,
	},
	{
		Version: 6,
		Name:    "add_campaign_scheduling_index",
		SQL: `
			CREATE INDEX IF NOT EXISTS idx_campaigns_due ON campaigns(status, scheduled_at);
		`,
	},
}

// Migrate executes all pending migrations in order
func Migrate(db *sql.DB) error {
	// Create migration tracking table
	initTable := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`
	if _, err := db.Exec(initTable); err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	for _, m := range migrations {
		var exists bool
		err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)", m.Version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("failed to check migration %d: %w", m.Version, err)
		}

		if exists {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("failed to begin transaction for migration %d: %w", m.Version, err)
		}

		if _, err := tx.Exec(m.SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("failed executing migration %d (%s): %w", m.Version, m.Name, err)
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations (version, name) VALUES (?, ?)", m.Version, m.Name); err != nil {
			tx.Rollback()
			return fmt.Errorf("failed recording migration %d: %w", m.Version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration %d: %w", m.Version, err)
		}
	}

	return nil
}
