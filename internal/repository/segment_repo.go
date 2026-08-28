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
	ErrSegmentNotFound = errors.New("segment not found")
)

type SegmentRepository interface {
	Create(ctx context.Context, s *models.Segment) error
	GetByID(ctx context.Context, id string) (*models.Segment, error)
	GetByName(ctx context.Context, name string) (*models.Segment, error)
	List(ctx context.Context) ([]models.Segment, error)
	Delete(ctx context.Context, id string) error

	// Static membership
	AddContacts(ctx context.Context, segmentID string, contactIDs []string) error
	RemoveContacts(ctx context.Context, segmentID string, contactIDs []string) error
	GetContactIDs(ctx context.Context, segmentID string) ([]string, error)
	GetStaticContacts(ctx context.Context, segmentID string, limit, offset int) ([]models.Contact, int, error)
}

type SQLiteSegmentRepo struct {
	db *sql.DB
}

func NewSQLiteSegmentRepo(db *sql.DB) *SQLiteSegmentRepo {
	return &SQLiteSegmentRepo{db: db}
}

func (r *SQLiteSegmentRepo) Create(ctx context.Context, s *models.Segment) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	if s.Type == "" {
		s.Type = models.SegmentTypeStatic
	}
	now := time.Now().UTC()
	s.CreatedAt = now
	s.UpdatedAt = now

	rulesJSON, err := s.FilterRulesJSON()
	if err != nil {
		return fmt.Errorf("failed to marshal filter rules: %w", err)
	}

	query := `
		INSERT INTO segments (id, name, description, type, filter_rules, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	_, err = r.db.ExecContext(ctx, query,
		s.ID,
		strings.TrimSpace(s.Name),
		s.Description,
		string(s.Type),
		rulesJSON,
		s.CreatedAt,
		s.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create segment: %w", err)
	}
	return nil
}

func (r *SQLiteSegmentRepo) GetByID(ctx context.Context, id string) (*models.Segment, error) {
	query := `
		SELECT id, name, description, type, filter_rules, created_at, updated_at
		FROM segments
		WHERE id = ?
	`
	var s models.Segment
	var typeStr, rulesStr string
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&s.ID, &s.Name, &s.Description, &typeStr, &rulesStr, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSegmentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get segment by id: %w", err)
	}

	s.Type = models.SegmentType(typeStr)
	if err := json.Unmarshal([]byte(rulesStr), &s.FilterRules); err != nil {
		s.FilterRules = []models.FilterRule{}
	}
	return &s, nil
}

func (r *SQLiteSegmentRepo) GetByName(ctx context.Context, name string) (*models.Segment, error) {
	query := `
		SELECT id, name, description, type, filter_rules, created_at, updated_at
		FROM segments
		WHERE LOWER(name) = LOWER(?)
	`
	var s models.Segment
	var typeStr, rulesStr string
	err := r.db.QueryRowContext(ctx, query, strings.TrimSpace(name)).Scan(
		&s.ID, &s.Name, &s.Description, &typeStr, &rulesStr, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSegmentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get segment by name: %w", err)
	}

	s.Type = models.SegmentType(typeStr)
	if err := json.Unmarshal([]byte(rulesStr), &s.FilterRules); err != nil {
		s.FilterRules = []models.FilterRule{}
	}
	return &s, nil
}

func (r *SQLiteSegmentRepo) List(ctx context.Context) ([]models.Segment, error) {
	query := `
		SELECT id, name, description, type, filter_rules, created_at, updated_at
		FROM segments
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list segments: %w", err)
	}
	defer rows.Close()

	var segments []models.Segment
	for rows.Next() {
		var s models.Segment
		var typeStr, rulesStr string
		err := rows.Scan(
			&s.ID, &s.Name, &s.Description, &typeStr, &rulesStr, &s.CreatedAt, &s.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan segment: %w", err)
		}
		s.Type = models.SegmentType(typeStr)
		if err := json.Unmarshal([]byte(rulesStr), &s.FilterRules); err != nil {
			s.FilterRules = []models.FilterRule{}
		}
		segments = append(segments, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading segments: %w", err)
	}

	return segments, nil
}

func (r *SQLiteSegmentRepo) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM segments WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete segment: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrSegmentNotFound
	}
	return nil
}

func (r *SQLiteSegmentRepo) AddContacts(ctx context.Context, segmentID string, contactIDs []string) error {
	if len(contactIDs) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO contact_segments (contact_id, segment_id, added_at)
		VALUES (?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare insert: %w", err)
	}
	defer stmt.Close()

	now := time.Now().UTC()
	for _, cid := range contactIDs {
		if strings.TrimSpace(cid) == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, cid, segmentID, now); err != nil {
			return fmt.Errorf("failed adding contact %s to segment: %w", cid, err)
		}
	}

	return tx.Commit()
}

func (r *SQLiteSegmentRepo) RemoveContacts(ctx context.Context, segmentID string, contactIDs []string) error {
	if len(contactIDs) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		DELETE FROM contact_segments WHERE segment_id = ? AND contact_id = ?
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare delete: %w", err)
	}
	defer stmt.Close()

	for _, cid := range contactIDs {
		if _, err := stmt.ExecContext(ctx, segmentID, cid); err != nil {
			return fmt.Errorf("failed removing contact %s from segment: %w", cid, err)
		}
	}

	return tx.Commit()
}

func (r *SQLiteSegmentRepo) GetContactIDs(ctx context.Context, segmentID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT contact_id FROM contact_segments WHERE segment_id = ?", segmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get contact ids: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (r *SQLiteSegmentRepo) GetStaticContacts(ctx context.Context, segmentID string, limit, offset int) ([]models.Contact, int, error) {
	countQuery := `
		SELECT COUNT(*)
		FROM contacts c
		INNER JOIN contact_segments cs ON c.id = cs.contact_id
		WHERE cs.segment_id = ? AND c.status = 'active'
	`
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, segmentID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count static segment contacts: %w", err)
	}

	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	selectQuery := `
		SELECT c.id, c.email, c.first_name, c.last_name, c.attributes, c.status, c.created_at, c.updated_at
		FROM contacts c
		INNER JOIN contact_segments cs ON c.id = cs.contact_id
		WHERE cs.segment_id = ? AND c.status = 'active'
		ORDER BY cs.added_at DESC
		LIMIT ? OFFSET ?
	`
	rows, err := r.db.QueryContext(ctx, selectQuery, segmentID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed querying static segment contacts: %w", err)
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
			return nil, 0, fmt.Errorf("failed scanning contact: %w", err)
		}
		c.Status = models.ContactStatus(statusStr)
		if err := json.Unmarshal([]byte(attrStr), &c.Attributes); err != nil {
			c.Attributes = make(map[string]interface{})
		}
		contacts = append(contacts, c)
	}

	return contacts, total, nil
}
