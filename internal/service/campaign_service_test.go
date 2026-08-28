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

func TestCampaignService_CreateAndLaunch(t *testing.T) {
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

	// Seed contact
	c := &models.Contact{Email: "campaign_user@example.com", FirstName: "User"}
	_ = contactRepo.Create(ctx, c)

	// Seed default segment & template
	_ = segmentSvc.EnsureDefaultSegments(ctx)
	defSeg, _ := segmentSvc.GetSegmentByName(ctx, "All Active Contacts")

	tmpl := &models.Template{
		Name:            "Test Campaign Template",
		SubjectTemplate: "Hello {{.FirstName}}",
		BodyText:        "Test body",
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
			SMTPPort:    "9999", // Intentional offline port
			SenderEmail: "team@example.com",
			WorkerCount: 2,
		},
	)

	// 1. Create Campaign
	camp, err := campaignSvc.CreateCampaign(ctx, models.CreateCampaignInput{
		Title:      "Monthly Newsletter",
		TemplateID: tmpl.ID,
		SegmentID:  defSeg.ID,
	})
	if err != nil {
		t.Fatalf("failed creating campaign: %v", err)
	}
	if camp.Status != models.CampaignStatusDraft {
		t.Errorf("expected draft status, got %s", camp.Status)
	}

	// 2. Launch Campaign (must not panic or crash even if SMTP is offline)
	err = campaignSvc.LaunchCampaign(ctx, camp.ID)
	if err != nil {
		t.Fatalf("launch campaign returned error: %v", err)
	}

	// 3. Verify Campaign final status
	updatedCamp, err := campaignSvc.GetCampaign(ctx, camp.ID)
	if err != nil {
		t.Fatalf("failed getting updated campaign: %v", err)
	}
	if updatedCamp.Status != models.CampaignStatusCompleted {
		t.Errorf("expected completed status after draining queue, got %s", updatedCamp.Status)
	}
	if updatedCamp.TotalRecipients != 1 {
		t.Errorf("expected 1 total recipient, got %d", updatedCamp.TotalRecipients)
	}
	if updatedCamp.FailedCount != 1 {
		t.Errorf("expected 1 failed count due to offline SMTP, got %d", updatedCamp.FailedCount)
	}
}
