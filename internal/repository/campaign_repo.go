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
	ErrCampaignNotFound = errors.New("campaign not found")
)

type CampaignRepository interface {
	Create(ctx context.Context, c *models.Campaign) error
	GetByID(ctx context.Context, id string) (*models.Campaign, error)
	List(ctx context.Context, status models.CampaignStatus, limit, offset int) ([]models.Campaign, int, error)
	Update(ctx context.Context, c *models.Campaign) error
	SetStatus(ctx context.Context, id string, expected models.CampaignStatus, target models.CampaignStatus) (bool, error)
	IncrementSent(ctx context.Context, id string) error
	IncrementFailed(ctx context.Context, id string) error
	UpdateCounts(ctx context.Context, id string, total, sent, failed int) error
	Delete(ctx context.Context, id string) error
	GetDueScheduledCampaigns(ctx context.Context, dueBefore time.Time, limit int) ([]models.Campaign, error)
	ClaimScheduledCampaign(ctx context.Context, id string) (bool, error)
	GetOrphanedCampaigns(ctx context.Context) ([]models.Campaign, error)
}

type SQLiteCampaignRepo struct {
	db *sql.DB
}

func NewSQLiteCampaignRepo(db *sql.DB) *SQLiteCampaignRepo {
	return &SQLiteCampaignRepo{db: db}
}

func (r *SQLiteCampaignRepo) Create(ctx context.Context, c *models.Campaign) error {
	if c.ID == "" {
		c.ID = uuid.New().String()
	}
	if c.Status == "" {
		c.Status = models.CampaignStatusDraft
	}
	now := time.Now().UTC()
	c.CreatedAt = now
	c.UpdatedAt = now

	query := `
		INSERT INTO campaigns (id, title, template_id, segment_id, status, scheduled_at, started_at, completed_at, total_recipients, sent_count, failed_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		c.ID,
		strings.TrimSpace(c.Title),
		c.TemplateID,
		c.SegmentID,
		string(c.Status),
		c.ScheduledAt,
		c.StartedAt,
		c.CompletedAt,
		c.TotalRecipients,
		c.SentCount,
		c.FailedCount,
		c.CreatedAt,
		c.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed creating campaign: %w", err)
	}
	return nil
}

func (r *SQLiteCampaignRepo) GetByID(ctx context.Context, id string) (*models.Campaign, error) {
	query := `
		SELECT id, title, template_id, segment_id, status, scheduled_at, started_at, completed_at, total_recipients, sent_count, failed_count, created_at, updated_at
		FROM campaigns
		WHERE id = ?
	`
	var c models.Campaign
	var statusStr string
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&c.ID, &c.Title, &c.TemplateID, &c.SegmentID, &statusStr,
		&c.ScheduledAt, &c.StartedAt, &c.CompletedAt,
		&c.TotalRecipients, &c.SentCount, &c.FailedCount,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCampaignNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed getting campaign: %w", err)
	}
	c.Status = models.CampaignStatus(statusStr)
	return &c, nil
}

func (r *SQLiteCampaignRepo) List(ctx context.Context, status models.CampaignStatus, limit, offset int) ([]models.Campaign, int, error) {
	var whereClauses []string
	var args []interface{}

	if status != "" {
		whereClauses = append(whereClauses, "status = ?")
		args = append(args, string(status))
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM campaigns %s", whereSQL)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed counting campaigns: %w", err)
	}

	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, title, template_id, segment_id, status, scheduled_at, started_at, completed_at, total_recipients, sent_count, failed_count, created_at, updated_at
		FROM campaigns
		%s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := r.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed querying campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []models.Campaign
	for rows.Next() {
		var c models.Campaign
		var statusStr string
		err := rows.Scan(
			&c.ID, &c.Title, &c.TemplateID, &c.SegmentID, &statusStr,
			&c.ScheduledAt, &c.StartedAt, &c.CompletedAt,
			&c.TotalRecipients, &c.SentCount, &c.FailedCount,
			&c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed scanning campaign: %w", err)
		}
		c.Status = models.CampaignStatus(statusStr)
		campaigns = append(campaigns, c)
	}

	return campaigns, total, nil
}

func (r *SQLiteCampaignRepo) Update(ctx context.Context, c *models.Campaign) error {
	c.UpdatedAt = time.Now().UTC()
	query := `
		UPDATE campaigns
		SET title = ?, template_id = ?, segment_id = ?, status = ?, scheduled_at = ?, started_at = ?, completed_at = ?, total_recipients = ?, sent_count = ?, failed_count = ?, updated_at = ?
		WHERE id = ?
	`
	res, err := r.db.ExecContext(ctx, query,
		strings.TrimSpace(c.Title),
		c.TemplateID,
		c.SegmentID,
		string(c.Status),
		c.ScheduledAt,
		c.StartedAt,
		c.CompletedAt,
		c.TotalRecipients,
		c.SentCount,
		c.FailedCount,
		c.UpdatedAt,
		c.ID,
	)
	if err != nil {
		return fmt.Errorf("failed updating campaign: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrCampaignNotFound
	}
	return nil
}

func (r *SQLiteCampaignRepo) SetStatus(ctx context.Context, id string, expected models.CampaignStatus, target models.CampaignStatus) (bool, error) {
	now := time.Now().UTC()
	var query string
	var args []interface{}

	if expected == "" {
		query = "UPDATE campaigns SET status = ?, updated_at = ? WHERE id = ?"
		args = []interface{}{string(target), now, id}
	} else {
		query = "UPDATE campaigns SET status = ?, updated_at = ? WHERE id = ? AND status = ?"
		args = []interface{}{string(target), now, id, string(expected)}
	}

	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("failed setting campaign status: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed checking rows affected: %w", err)
	}
	return rows > 0, nil
}

func (r *SQLiteCampaignRepo) IncrementSent(ctx context.Context, id string) error {
	query := `
		UPDATE campaigns
		SET sent_count = sent_count + 1, updated_at = ?
		WHERE id = ?
	`
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	return err
}

func (r *SQLiteCampaignRepo) IncrementFailed(ctx context.Context, id string) error {
	query := `
		UPDATE campaigns
		SET failed_count = failed_count + 1, updated_at = ?
		WHERE id = ?
	`
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	return err
}

func (r *SQLiteCampaignRepo) UpdateCounts(ctx context.Context, id string, total, sent, failed int) error {
	query := `
		UPDATE campaigns
		SET total_recipients = ?, sent_count = ?, failed_count = ?, updated_at = ?
		WHERE id = ?
	`
	_, err := r.db.ExecContext(ctx, query, total, sent, failed, time.Now().UTC(), id)
	return err
}

func (r *SQLiteCampaignRepo) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM campaigns WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed deleting campaign: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed checking rows affected: %w", err)
	}
	if rows == 0 {
		return ErrCampaignNotFound
	}
	return nil
}

func (r *SQLiteCampaignRepo) GetDueScheduledCampaigns(ctx context.Context, dueBefore time.Time, limit int) ([]models.Campaign, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, title, template_id, segment_id, status, scheduled_at, started_at, completed_at, total_recipients, sent_count, failed_count, created_at, updated_at
		FROM campaigns
		WHERE status = 'scheduled' AND scheduled_at <= ?
		ORDER BY scheduled_at ASC
		LIMIT ?
	`
	rows, err := r.db.QueryContext(ctx, query, dueBefore.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("failed querying due campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []models.Campaign
	for rows.Next() {
		var c models.Campaign
		var statusStr string
		err := rows.Scan(
			&c.ID, &c.Title, &c.TemplateID, &c.SegmentID, &statusStr,
			&c.ScheduledAt, &c.StartedAt, &c.CompletedAt,
			&c.TotalRecipients, &c.SentCount, &c.FailedCount,
			&c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed scanning due campaign: %w", err)
		}
		c.Status = models.CampaignStatus(statusStr)
		campaigns = append(campaigns, c)
	}
	return campaigns, nil
}

func (r *SQLiteCampaignRepo) ClaimScheduledCampaign(ctx context.Context, id string) (bool, error) {
	now := time.Now().UTC()
	query := `
		UPDATE campaigns
		SET status = 'running', started_at = ?, updated_at = ?
		WHERE id = ? AND status = 'scheduled'
	`
	res, err := r.db.ExecContext(ctx, query, now, now, id)
	if err != nil {
		return false, fmt.Errorf("failed claiming scheduled campaign: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed checking claim rows affected: %w", err)
	}
	return rows > 0, nil
}

func (r *SQLiteCampaignRepo) GetOrphanedCampaigns(ctx context.Context) ([]models.Campaign, error) {
	query := `
		SELECT id, title, template_id, segment_id, status, scheduled_at, started_at, completed_at, total_recipients, sent_count, failed_count, created_at, updated_at
		FROM campaigns
		WHERE status = 'running'
		ORDER BY started_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed querying orphaned campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []models.Campaign
	for rows.Next() {
		var c models.Campaign
		var statusStr string
		err := rows.Scan(
			&c.ID, &c.Title, &c.TemplateID, &c.SegmentID, &statusStr,
			&c.ScheduledAt, &c.StartedAt, &c.CompletedAt,
			&c.TotalRecipients, &c.SentCount, &c.FailedCount,
			&c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed scanning orphaned campaign: %w", err)
		}
		c.Status = models.CampaignStatus(statusStr)
		campaigns = append(campaigns, c)
	}
	return campaigns, nil
}

