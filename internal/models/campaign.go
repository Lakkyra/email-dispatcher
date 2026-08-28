package models

import "time"

// CampaignStatus defines the lifecycle state of a campaign.
type CampaignStatus string

const (
	CampaignStatusDraft     CampaignStatus = "draft"
	CampaignStatusScheduled CampaignStatus = "scheduled"
	CampaignStatusRunning   CampaignStatus = "running"
	CampaignStatusPaused    CampaignStatus = "paused"
	CampaignStatusCompleted CampaignStatus = "completed"
	CampaignStatusFailed    CampaignStatus = "failed"
)

// Campaign represents an email marketing or notification campaign.
type Campaign struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	TemplateID      string         `json:"template_id"`
	SegmentID       string         `json:"segment_id"`
	Status          CampaignStatus `json:"status"`
	ScheduledAt     *time.Time     `json:"scheduled_at,omitempty"`
	StartedAt       *time.Time     `json:"started_at,omitempty"`
	CompletedAt     *time.Time     `json:"completed_at,omitempty"`
	TotalRecipients int            `json:"total_recipients"`
	SentCount       int            `json:"sent_count"`
	FailedCount     int            `json:"failed_count"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// CreateCampaignInput holds the input parameters for creating a new campaign.
type CreateCampaignInput struct {
	Title       string     `json:"title"`
	TemplateID  string     `json:"template_id"`
	SegmentID   string     `json:"segment_id"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
}
