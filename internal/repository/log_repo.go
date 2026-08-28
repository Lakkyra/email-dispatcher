package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/google/uuid"
)

var (
	ErrLogNotFound = errors.New("dispatch log not found")
)

type DispatchLogRepository interface {
	Create(ctx context.Context, log *models.DispatchLog) error
	Update(ctx context.Context, log *models.DispatchLog) error
	GetByID(ctx context.Context, id string) (*models.DispatchLog, error)
	GetDueRetries(ctx context.Context, limit int) ([]models.DispatchLog, error)
	ListLogs(ctx context.Context, campaignID string, status models.DispatchStatus, limit, offset int) ([]models.DispatchLog, int, error)
}

type SQLiteDispatchLogRepo struct {
	db *sql.DB
}

func NewSQLiteDispatchLogRepo(db *sql.DB) *SQLiteDispatchLogRepo {
	return &SQLiteDispatchLogRepo{db: db}
}

func (r *SQLiteDispatchLogRepo) Create(ctx context.Context, log *models.DispatchLog) error {
	if log.ID == "" {
		log.ID = uuid.New().String()
	}
	if log.Status == "" {
		log.Status = models.DispatchStatusQueued
	}
	now := time.Now().UTC()
	log.CreatedAt = now
	log.UpdatedAt = now

	query := `
		INSERT INTO dispatch_logs (id, campaign_id, contact_id, status, attempts, last_error, next_retry_at, sent_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		log.ID,
		log.CampaignID,
		log.ContactID,
		string(log.Status),
		log.Attempts,
		log.LastError,
		log.NextRetryAt,
		log.SentAt,
		log.CreatedAt,
		log.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create dispatch log: %w", err)
	}
	return nil
}

func (r *SQLiteDispatchLogRepo) Update(ctx context.Context, log *models.DispatchLog) error {
	log.UpdatedAt = time.Now().UTC()
	query := `
		UPDATE dispatch_logs
		SET status = ?, attempts = ?, last_error = ?, next_retry_at = ?, sent_at = ?, updated_at = ?
		WHERE id = ?
	`
	res, err := r.db.ExecContext(ctx, query,
		string(log.Status),
		log.Attempts,
		log.LastError,
		log.NextRetryAt,
		log.SentAt,
		log.UpdatedAt,
		log.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update dispatch log: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrLogNotFound
	}
	return nil
}

func (r *SQLiteDispatchLogRepo) GetByID(ctx context.Context, id string) (*models.DispatchLog, error) {
	query := `
		SELECT id, campaign_id, contact_id, status, attempts, last_error, next_retry_at, sent_at, created_at, updated_at
		FROM dispatch_logs
		WHERE id = ?
	`
	var log models.DispatchLog
	var statusStr string
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&log.ID, &log.CampaignID, &log.ContactID, &statusStr, &log.Attempts, &log.LastError,
		&log.NextRetryAt, &log.SentAt, &log.CreatedAt, &log.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLogNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed getting dispatch log: %w", err)
	}
	log.Status = models.DispatchStatus(statusStr)
	return &log, nil
}

func (r *SQLiteDispatchLogRepo) GetDueRetries(ctx context.Context, limit int) ([]models.DispatchLog, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, campaign_id, contact_id, status, attempts, last_error, next_retry_at, sent_at, created_at, updated_at
		FROM dispatch_logs
		WHERE status = 'retrying' AND next_retry_at <= CURRENT_TIMESTAMP
		ORDER BY next_retry_at ASC
		LIMIT ?
	`
	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed querying due retries: %w", err)
	}
	defer rows.Close()

	var logs []models.DispatchLog
	for rows.Next() {
		var log models.DispatchLog
		var statusStr string
		err := rows.Scan(
			&log.ID, &log.CampaignID, &log.ContactID, &statusStr, &log.Attempts, &log.LastError,
			&log.NextRetryAt, &log.SentAt, &log.CreatedAt, &log.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed scanning retry log: %w", err)
		}
		log.Status = models.DispatchStatus(statusStr)
		logs = append(logs, log)
	}
	return logs, nil
}

func (r *SQLiteDispatchLogRepo) ListLogs(ctx context.Context, campaignID string, status models.DispatchStatus, limit, offset int) ([]models.DispatchLog, int, error) {
	var whereClauses []string
	var args []interface{}

	if campaignID != "" {
		whereClauses = append(whereClauses, "campaign_id = ?")
		args = append(args, campaignID)
	}
	if status != "" {
		whereClauses = append(whereClauses, "status = ?")
		args = append(args, string(status))
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM dispatch_logs %s", whereSQL)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed counting dispatch logs: %w", err)
	}

	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, campaign_id, contact_id, status, attempts, last_error, next_retry_at, sent_at, created_at, updated_at
		FROM dispatch_logs
		%s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := r.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed querying dispatch logs: %w", err)
	}
	defer rows.Close()

	var logs []models.DispatchLog
	for rows.Next() {
		var log models.DispatchLog
		var statusStr string
		err := rows.Scan(
			&log.ID, &log.CampaignID, &log.ContactID, &statusStr, &log.Attempts, &log.LastError,
			&log.NextRetryAt, &log.SentAt, &log.CreatedAt, &log.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed scanning dispatch log: %w", err)
		}
		log.Status = models.DispatchStatus(statusStr)
		logs = append(logs, log)
	}

	return logs, total, nil
}
