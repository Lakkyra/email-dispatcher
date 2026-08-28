package main

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

func TestEmailWorker_FailureRecoveryAndLogging(t *testing.T) {
	testDBPath := "test_consumer.db"
	defer os.Remove(testDBPath)

	db, err := database.Open(database.Config{Path: testDBPath})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	ctx := context.Background()
	contactRepo := repository.NewSQLiteContactRepo(db)
	templateRepo := repository.NewSQLiteTemplateRepo(db)
	templateSvc := service.NewTemplateService(templateRepo)
	logRepo := repository.NewSQLiteDispatchLogRepo(db)

	if err := templateSvc.EnsureDefaultTemplate(ctx, "./email.tmpl"); err != nil {
		t.Fatalf("failed ensuring default template: %v", err)
	}
	defTmpl, _ := templateSvc.GetTemplateByName(ctx, "Default Welcome Template")
	defaultTemplateID = defTmpl.ID
	globalTemplateSvc = templateSvc

	contact := &models.Contact{
		Email:     "failing_user@example.com",
		FirstName: "Failing",
	}
	_ = contactRepo.Create(ctx, contact)

	// Configure resilience with invalid SMTP port so send fails
	cb := dispatcher.NewCircuitBreaker(5, 5*time.Second)
	rl := dispatcher.NewRateLimiter(50)
	defer rl.Stop()

	globalWorkerDeps = &WorkerDependencies{
		RateLimiter:    rl,
		CircuitBreaker: cb,
		LogRepo:        logRepo,
		ContactRepo:    contactRepo,
		SMTPHost:       "127.0.0.1",
		SMTPPort:       "9999", // closed port
		SenderEmail:    "test@example.com",
	}

	ch := make(chan Recipient, 2)
	ch <- Recipient{Name: "Failing User", Email: "failing_user@example.com"}
	close(ch)

	var wg sync.WaitGroup
	wg.Add(1)

	// Run worker — MUST NOT PANIC OR CRASH (previously crashed via log.Fatal)
	done := make(chan struct{})
	go func() {
		emailWorker(1, ch, &wg)
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Worker exited cleanly without crashing!
	case <-time.After(5 * time.Second):
		t.Fatalf("worker timed out")
	}

	// Verify that a dispatch log was recorded
	logs, total, err := logRepo.ListLogs(ctx, "", "", 10, 0)
	if err != nil {
		t.Fatalf("failed listing logs: %v", err)
	}
	if total != 1 || len(logs) != 1 {
		t.Fatalf("expected 1 dispatch log recorded for failed send, got %d", total)
	}

	if logs[0].Status != models.DispatchStatusRetrying {
		t.Errorf("expected status 'retrying' for transient connection failure, got %s", logs[0].Status)
	}
	if logs[0].LastError == "" {
		t.Errorf("expected last_error to be populated")
	}
	if logs[0].NextRetryAt == nil {
		t.Errorf("expected next_retry_at to be scheduled")
	}
}
