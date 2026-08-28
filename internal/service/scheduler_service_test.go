package service

import (
	"context"
	"testing"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

func TestScheduler_EvaluateDueAndFuture(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	ctx := context.Background()

	contactRepo := repository.NewSQLiteContactRepo(db)
	segmentRepo := repository.NewSQLiteSegmentRepo(db)
	templateRepo := repository.NewSQLiteTemplateRepo(db)
	campaignRepo := repository.NewSQLiteCampaignRepo(db)
	logRepo := repository.NewSQLiteDispatchLogRepo(db)

	segmentSvc := NewSegmentService(db, segmentRepo, contactRepo)
	templateSvc := NewTemplateService(templateRepo)

	_ = segmentSvc.EnsureDefaultSegments(ctx)
	defSeg, _ := segmentSvc.GetSegmentByName(ctx, "All Active Contacts")

	tmpl := &models.Template{
		Name:            "Scheduled Promo",
		SubjectTemplate: "Special Deal",
		BodyText:        "Deal details",
	}
	_ = templateSvc.CreateTemplate(ctx, tmpl)

	rl := dispatcher.NewRateLimiter(50)
	defer rl.Stop()
	cb := dispatcher.NewCircuitBreaker(5, 5*time.Second)

	campaignSvc := NewCampaignService(
		campaignRepo,
		segmentSvc,
		templateSvc,
		contactRepo,
		logRepo,
		rl,
		cb,
		CampaignConfig{
			SMTPHost:    "127.0.0.1",
			SMTPPort:    "9999",
			SenderEmail: "scheduler@example.com",
			WorkerCount: 1,
		},
	)

	scheduler := NewSchedulerService(campaignRepo, campaignSvc, 100*time.Millisecond)

	// 1. Future Campaign: should NOT be triggered
	futureTime := time.Now().UTC().Add(1 * time.Hour)
	futureCamp, err := campaignSvc.CreateCampaign(ctx, models.CreateCampaignInput{
		Title:       "Future Newsletter",
		TemplateID:  tmpl.ID,
		SegmentID:   defSeg.ID,
		ScheduledAt: &futureTime,
	})
	if err != nil {
		t.Fatalf("failed creating future campaign: %v", err)
	}
	if futureCamp.Status != models.CampaignStatusScheduled {
		t.Errorf("expected status 'scheduled', got %s", futureCamp.Status)
	}

	launched, err := scheduler.Evaluate(ctx)
	if err != nil {
		t.Fatalf("scheduler evaluate failed: %v", err)
	}
	if launched != 0 {
		t.Errorf("expected 0 launched for future campaign, got %d", launched)
	}

	// 2. Due Campaign: should be triggered
	pastTime := time.Now().UTC().Add(-1 * time.Minute)
	_, err = campaignSvc.CreateCampaign(ctx, models.CreateCampaignInput{
		Title:       "Due Newsletter",
		TemplateID:  tmpl.ID,
		SegmentID:   defSeg.ID,
		ScheduledAt: &pastTime,
	})
	if err != nil {
		t.Fatalf("failed creating due campaign: %v", err)
	}

	launchedDue, err := scheduler.Evaluate(ctx)
	if err != nil {
		t.Fatalf("scheduler evaluate due failed: %v", err)
	}
	if launchedDue != 1 {
		t.Errorf("expected 1 launched for due campaign, got %d", launchedDue)
	}

	// Re-evaluating immediately should not re-launch because it's now running/completed
	launchedAgain, err := scheduler.Evaluate(ctx)
	if err != nil {
		t.Fatalf("second evaluate failed: %v", err)
	}
	if launchedAgain != 0 {
		t.Errorf("expected 0 on second evaluate, got %d", launchedAgain)
	}

	// Give async worker goroutine time to complete before closing in-memory DB
	time.Sleep(100 * time.Millisecond)
}

func TestScheduler_RecoverOrphaned(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	ctx := context.Background()

	contactRepo := repository.NewSQLiteContactRepo(db)
	segmentRepo := repository.NewSQLiteSegmentRepo(db)
	templateRepo := repository.NewSQLiteTemplateRepo(db)
	campaignRepo := repository.NewSQLiteCampaignRepo(db)
	logRepo := repository.NewSQLiteDispatchLogRepo(db)

	segmentSvc := NewSegmentService(db, segmentRepo, contactRepo)
	templateSvc := NewTemplateService(templateRepo)

	_ = segmentSvc.EnsureDefaultSegments(ctx)
	defSeg, _ := segmentSvc.GetSegmentByName(ctx, "All Active Contacts")

	tmpl := &models.Template{
		Name:            "Orphaned Template",
		SubjectTemplate: "Interrupted send",
		BodyText:        "Details",
	}
	_ = templateSvc.CreateTemplate(ctx, tmpl)

	rl := dispatcher.NewRateLimiter(50)
	defer rl.Stop()
	cb := dispatcher.NewCircuitBreaker(5, 5*time.Second)

	campaignSvc := NewCampaignService(
		campaignRepo,
		segmentSvc,
		templateSvc,
		contactRepo,
		logRepo,
		rl,
		cb,
		CampaignConfig{
			SMTPHost:    "127.0.0.1",
			SMTPPort:    "9999",
			SenderEmail: "scheduler@example.com",
			WorkerCount: 1,
		},
	)

	scheduler := NewSchedulerService(campaignRepo, campaignSvc, 100*time.Millisecond)

	// Create an orphaned campaign already marked 'running'
	orphanedCamp := &models.Campaign{
		Title:      "Interrupted Campaign",
		TemplateID: tmpl.ID,
		SegmentID:  defSeg.ID,
		Status:     models.CampaignStatusRunning,
	}
	_ = campaignRepo.Create(ctx, orphanedCamp)

	recovered, err := scheduler.RecoverOrphaned(ctx)
	if err != nil {
		t.Fatalf("failed recovering orphaned: %v", err)
	}
	if recovered != 1 {
		t.Errorf("expected 1 recovered campaign, got %d", recovered)
	}

	// Give async worker goroutine time to complete before closing in-memory DB
	time.Sleep(100 * time.Millisecond)
}
