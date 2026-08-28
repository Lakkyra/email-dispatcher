package models

import "time"

// DispatchStatus represents the state of a single email dispatch job.
type DispatchStatus string

const (
	DispatchStatusQueued   DispatchStatus = "queued"
	DispatchStatusSending  DispatchStatus = "sending"
	DispatchStatusSent     DispatchStatus = "sent"
	DispatchStatusRetrying DispatchStatus = "retrying"
	DispatchStatusFailed   DispatchStatus = "failed"
)

// DispatchLog tracks execution attempts and audit history for each recipient.
type DispatchLog struct {
	ID          string         `json:"id"`
	CampaignID  string         `json:"campaign_id"`
	ContactID   string         `json:"contact_id"`
	Status      DispatchStatus `json:"status"`
	Attempts    int            `json:"attempts"`
	LastError   string         `json:"last_error"`
	NextRetryAt *time.Time     `json:"next_retry_at,omitempty"`
	SentAt      *time.Time     `json:"sent_at,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}
