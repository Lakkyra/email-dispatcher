package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/google/uuid"
)

var (
	ErrContactNotFound = errors.New("contact not found")
)

type ContactRepository interface {
	Create(ctx context.Context, c *models.Contact) error
	GetByID(ctx context.Context, id string) (*models.Contact, error)
	GetByEmail(ctx context.Context, email string) (*models.Contact, error)
	List(ctx context.Context, filter models.ContactFilter) ([]models.Contact, int, error)
	UpdateStatus(ctx context.Context, id string, status models.ContactStatus) error
	BatchUpsert(ctx context.Context, contacts []models.Contact) (inserted int, updated int, err error)
	Count(ctx context.Context) (int, error)
	Delete(ctx context.Context, id string) error
}

type SQLiteContactRepo struct {
	db *sql.DB
}

func NewSQLiteContactRepo(db *sql.DB) *SQLiteContactRepo {
	return &SQLiteContactRepo{db: db}
}

func (r *SQLiteContactRepo) Create(ctx context.Context, c *models.Contact) error {
	if c.ID == "" {
		c.ID = uuid.New().String()
	}
	if c.Status == "" {
		c.Status = models.StatusActive
	}
	now := time.Now().UTC()
	c.CreatedAt = now
	c.UpdatedAt = now

	attrJSON, err := c.AttributesJSON()
	if err != nil {
		return fmt.Errorf("failed to marshal attributes: %w", err)
	}

	query := `
		INSERT INTO contacts (id, email, first_name, last_name, attributes, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = r.db.ExecContext(ctx, query,
		c.ID,
		strings.ToLower(strings.TrimSpace(c.Email)),
		c.FirstName,
		c.LastName,
		attrJSON,
		string(c.Status),
		c.CreatedAt,
		c.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create contact: %w", err)
	}
	return nil
}

func (r *SQLiteContactRepo) GetByID(ctx context.Context, id string) (*models.Contact, error) {
	query := `
		SELECT id, email, first_name, last_name, attributes, status, created_at, updated_at
		FROM contacts
		WHERE id = ?
	`
	var c models.Contact
	var attrStr, statusStr string
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&c.ID, &c.Email, &c.FirstName, &c.LastName, &attrStr, &statusStr, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrContactNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get contact by id: %w", err)
	}

	c.Status = models.ContactStatus(statusStr)
	if err := json.Unmarshal([]byte(attrStr), &c.Attributes); err != nil {
		c.Attributes = make(map[string]interface{})
	}
	return &c, nil
}

func (r *SQLiteContactRepo) GetByEmail(ctx context.Context, email string) (*models.Contact, error) {
	query := `
		SELECT id, email, first_name, last_name, attributes, status, created_at, updated_at
		FROM contacts
		WHERE email = ?
	`
	var c models.Contact
	var attrStr, statusStr string
	err := r.db.QueryRowContext(ctx, query, strings.ToLower(strings.TrimSpace(email))).Scan(
		&c.ID, &c.Email, &c.FirstName, &c.LastName, &attrStr, &statusStr, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrContactNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get contact by email: %w", err)
	}

	c.Status = models.ContactStatus(statusStr)
	if err := json.Unmarshal([]byte(attrStr), &c.Attributes); err != nil {
		c.Attributes = make(map[string]interface{})
	}
	return &c, nil
}

func (r *SQLiteContactRepo) List(ctx context.Context, filter models.ContactFilter) ([]models.Contact, int, error) {
	var whereClauses []string
	var args []interface{}

	if filter.Status != "" {
		whereClauses = append(whereClauses, "status = ?")
		args = append(args, string(filter.Status))
	}
	if filter.Search != "" {
		searchPattern := "%" + strings.ToLower(filter.Search) + "%"
		whereClauses = append(whereClauses, "(LOWER(email) LIKE ? OR LOWER(first_name) LIKE ? OR LOWER(last_name) LIKE ?)")
		args = append(args, searchPattern, searchPattern, searchPattern)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Count total matching
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM contacts %s", whereSQL)
	var total int
	err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count contacts: %w", err)
	}

	// Select rows
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, email, first_name, last_name, attributes, status, created_at, updated_at
		FROM contacts
		%s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := r.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list contacts: %w", err)
	}
	defer rows.Close()

	var contacts []models.Contact
	for rows.Next() {
		var c models.Contact
		var attrStr, statusStr string
		err := rows.Scan(
			&c.ID, &c.Email, &c.FirstName, &c.LastName, &attrStr, &statusStr, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan contact: %w", err)
		}
		c.Status = models.ContactStatus(statusStr)
		if err := json.Unmarshal([]byte(attrStr), &c.Attributes); err != nil {
			c.Attributes = make(map[string]interface{})
		}
		contacts = append(contacts, c)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("row error listing contacts: %w", err)
	}

	return contacts, total, nil
}

func (r *SQLiteContactRepo) UpdateStatus(ctx context.Context, id string, status models.ContactStatus) error {
	query := `
		UPDATE contacts
		SET status = ?, updated_at = ?
		WHERE id = ?
	`
	res, err := r.db.ExecContext(ctx, query, string(status), time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("failed to update contact status: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rows == 0 {
		return ErrContactNotFound
	}
	return nil
}

func (r *SQLiteContactRepo) BatchUpsert(ctx context.Context, contacts []models.Contact) (int, int, error) {
	if len(contacts) == 0 {
		return 0, 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	inserted := 0
	updated := 0

	query := `
		INSERT INTO contacts (id, email, first_name, last_name, attributes, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(email) DO UPDATE SET
			first_name = CASE WHEN excluded.first_name != '' THEN excluded.first_name ELSE contacts.first_name END,
			last_name = CASE WHEN excluded.last_name != '' THEN excluded.last_name ELSE contacts.last_name END,
			attributes = excluded.attributes,
			updated_at = excluded.updated_at
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to prepare batch upsert statement: %w", err)
	}
	defer stmt.Close()

	checkStmt, err := tx.PrepareContext(ctx, "SELECT EXISTS(SELECT 1 FROM contacts WHERE email = ?)")
	if err != nil {
		return 0, 0, fmt.Errorf("failed to prepare exists statement: %w", err)
	}
	defer checkStmt.Close()

	now := time.Now().UTC()
	for _, c := range contacts {
		cleanEmail := strings.ToLower(strings.TrimSpace(c.Email))
		if cleanEmail == "" {
			continue
		}

		var exists bool
		if err := checkStmt.QueryRowContext(ctx, cleanEmail).Scan(&exists); err != nil {
			return inserted, updated, fmt.Errorf("failed to check existence: %w", err)
		}

		id := c.ID
		if id == "" {
			id = uuid.New().String()
		}
		status := c.Status
		if status == "" {
			status = models.StatusActive
		}

		attrJSON, err := c.AttributesJSON()
		if err != nil {
			attrJSON = "{}"
		}

		_, err = stmt.ExecContext(ctx, id, cleanEmail, c.FirstName, c.LastName, attrJSON, string(status), now, now)
		if err != nil {
			return inserted, updated, fmt.Errorf("failed upserting contact %s: %w", cleanEmail, err)
		}

		if exists {
			updated++
		} else {
			inserted++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("failed to commit batch upsert: %w", err)
	}

	return inserted, updated, nil
}

func (r *SQLiteContactRepo) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM contacts").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count contacts: %w", err)
	}
	return count, nil
}

func (r *SQLiteContactRepo) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM contacts WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed deleting contact: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrContactNotFound
	}
	return nil
}
