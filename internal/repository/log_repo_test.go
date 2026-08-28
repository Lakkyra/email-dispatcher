package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/models"
)

func TestDispatchLogRepo_CRUDAndRetries(t *testing.T) {
	db := setupTestDB(t)
	logRepo := NewSQLiteDispatchLogRepo(db)
	contactRepo := NewSQLiteContactRepo(db)
	ctx := context.Background()

	// Create contact
	c := &models.Contact{Email: "recipient@example.com", FirstName: "Recip"}
	if err := contactRepo.Create(ctx, c); err != nil {
		t.Fatalf("failed creating contact: %v", err)
	}

	// Create dispatch log
	retryTime := time.Now().UTC().Add(-1 * time.Minute) // Due now
	log := &models.DispatchLog{
		ContactID:   c.ID,
		Status:      models.DispatchStatusRetrying,
		Attempts:    1,
		LastError:   "connection timed out",
		NextRetryAt: &retryTime,
	}

	if err := logRepo.Create(ctx, log); err != nil {
		t.Fatalf("failed creating dispatch log: %v", err)
	}

	fetched, err := logRepo.GetByID(ctx, log.ID)
	if err != nil {
		t.Fatalf("failed getting log by id: %v", err)
	}
	if fetched.Status != models.DispatchStatusRetrying {
		t.Errorf("expected status 'retrying', got %s", fetched.Status)
	}

	// Test GetDueRetries
	due, err := logRepo.GetDueRetries(ctx, 10)
	if err != nil {
		t.Fatalf("failed getting due retries: %v", err)
	}
	if len(due) != 1 {
		t.Fatalf("expected 1 due retry, got %d", len(due))
	}
	if due[0].ID != log.ID {
		t.Errorf("expected due log ID %s, got %s", log.ID, due[0].ID)
	}

	// Update status to sent
	now := time.Now().UTC()
	log.Status = models.DispatchStatusSent
	log.SentAt = &now
	log.NextRetryAt = nil
	if err := logRepo.Update(ctx, log); err != nil {
		t.Fatalf("failed updating log: %v", err)
	}

	// List logs
	list, total, err := logRepo.ListLogs(ctx, "", models.DispatchStatusSent, 10, 0)
	if err != nil {
		t.Fatalf("failed listing sent logs: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Errorf("expected 1 sent log, got total %d, count %d", total, len(list))
	}
}
