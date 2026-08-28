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
	ErrTemplateNotFound = errors.New("template not found")
)

type TemplateRepository interface {
	Create(ctx context.Context, t *models.Template) error
	GetByID(ctx context.Context, id string) (*models.Template, error)
	GetByName(ctx context.Context, name string) (*models.Template, error)
	List(ctx context.Context) ([]models.Template, error)
	Update(ctx context.Context, t *models.Template) error
	Delete(ctx context.Context, id string) error
}

type SQLiteTemplateRepo struct {
	db *sql.DB
}

func NewSQLiteTemplateRepo(db *sql.DB) *SQLiteTemplateRepo {
	return &SQLiteTemplateRepo{db: db}
}

func (r *SQLiteTemplateRepo) Create(ctx context.Context, t *models.Template) error {
	if t.ID == "" {
		t.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	t.CreatedAt = now
	t.UpdatedAt = now

	varsJSON, err := t.VariablesJSON()
	if err != nil {
		return fmt.Errorf("failed to marshal variables: %w", err)
	}

	query := `
		INSERT INTO templates (id, name, subject_template, body_html, body_text, variables, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = r.db.ExecContext(ctx, query,
		t.ID,
		strings.TrimSpace(t.Name),
		t.SubjectTemplate,
		t.BodyHTML,
		t.BodyText,
		varsJSON,
		t.CreatedAt,
		t.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create template: %w", err)
	}
	return nil
}

func (r *SQLiteTemplateRepo) GetByID(ctx context.Context, id string) (*models.Template, error) {
	query := `
		SELECT id, name, subject_template, body_html, body_text, variables, created_at, updated_at
		FROM templates
		WHERE id = ?
	`
	var t models.Template
	var varsStr string
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&t.ID, &t.Name, &t.SubjectTemplate, &t.BodyHTML, &t.BodyText, &varsStr, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTemplateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get template by id: %w", err)
	}

	if err := json.Unmarshal([]byte(varsStr), &t.Variables); err != nil {
		t.Variables = []string{}
	}
	return &t, nil
}

func (r *SQLiteTemplateRepo) GetByName(ctx context.Context, name string) (*models.Template, error) {
	query := `
		SELECT id, name, subject_template, body_html, body_text, variables, created_at, updated_at
		FROM templates
		WHERE LOWER(name) = LOWER(?)
	`
	var t models.Template
	var varsStr string
	err := r.db.QueryRowContext(ctx, query, strings.TrimSpace(name)).Scan(
		&t.ID, &t.Name, &t.SubjectTemplate, &t.BodyHTML, &t.BodyText, &varsStr, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTemplateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get template by name: %w", err)
	}

	if err := json.Unmarshal([]byte(varsStr), &t.Variables); err != nil {
		t.Variables = []string{}
	}
	return &t, nil
}

func (r *SQLiteTemplateRepo) List(ctx context.Context) ([]models.Template, error) {
	query := `
		SELECT id, name, subject_template, body_html, body_text, variables, created_at, updated_at
		FROM templates
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list templates: %w", err)
	}
	defer rows.Close()

	var templates []models.Template
	for rows.Next() {
		var t models.Template
		var varsStr string
		err := rows.Scan(
			&t.ID, &t.Name, &t.SubjectTemplate, &t.BodyHTML, &t.BodyText, &varsStr, &t.CreatedAt, &t.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan template: %w", err)
		}
		if err := json.Unmarshal([]byte(varsStr), &t.Variables); err != nil {
			t.Variables = []string{}
		}
		templates = append(templates, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading templates: %w", err)
	}
	return templates, nil
}

func (r *SQLiteTemplateRepo) Update(ctx context.Context, t *models.Template) error {
	t.UpdatedAt = time.Now().UTC()
	varsJSON, err := t.VariablesJSON()
	if err != nil {
		return fmt.Errorf("failed to marshal variables: %w", err)
	}

	query := `
		UPDATE templates
		SET name = ?, subject_template = ?, body_html = ?, body_text = ?, variables = ?, updated_at = ?
		WHERE id = ?
	`
	res, err := r.db.ExecContext(ctx, query,
		strings.TrimSpace(t.Name),
		t.SubjectTemplate,
		t.BodyHTML,
		t.BodyText,
		varsJSON,
		t.UpdatedAt,
		t.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update template: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrTemplateNotFound
	}
	return nil
}

func (r *SQLiteTemplateRepo) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM templates WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete template: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrTemplateNotFound
	}
	return nil
}
