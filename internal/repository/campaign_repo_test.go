package repository

import (
	"context"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/models"
)

func TestCampaignRepo_CRUDAndTransitions(t *testing.T) {
	db := setupTestDB(t)
	campaignRepo := NewSQLiteCampaignRepo(db)
	templateRepo := NewSQLiteTemplateRepo(db)
	segmentRepo := NewSQLiteSegmentRepo(db)
	ctx := context.Background()

	// Seed prerequisite template and segment
	tmpl := &models.Template{
		Name:            "Promo Template",
		SubjectTemplate: "Special Offer",
		BodyText:        "Offer body",
	}
	_ = templateRepo.Create(ctx, tmpl)

	seg := &models.Segment{
		Name: "All Users",
		Type: models.SegmentTypeDynamic,
	}
	_ = segmentRepo.Create(ctx, seg)

	// Create campaign
	c := &models.Campaign{
		Title:      "Black Friday Sale",
		TemplateID: tmpl.ID,
		SegmentID:  seg.ID,
		Status:     models.CampaignStatusDraft,
	}

	if err := campaignRepo.Create(ctx, c); err != nil {
		t.Fatalf("failed creating campaign: %v", err)
	}
	if c.ID == "" {
		t.Errorf("expected generated campaign ID")
	}

	fetched, err := campaignRepo.GetByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("failed getting campaign: %v", err)
	}
	if fetched.Title != "Black Friday Sale" {
		t.Errorf("expected title 'Black Friday Sale', got %s", fetched.Title)
	}

	// Atomic status transition
	ok, err := campaignRepo.SetStatus(ctx, c.ID, models.CampaignStatusDraft, models.CampaignStatusRunning)
	if err != nil || !ok {
		t.Fatalf("failed transitioning from draft to running: %v, ok=%v", err, ok)
	}

	// Counter increments
	if err := campaignRepo.IncrementSent(ctx, c.ID); err != nil {
		t.Fatalf("failed incrementing sent count: %v", err)
	}
	if err := campaignRepo.IncrementFailed(ctx, c.ID); err != nil {
		t.Fatalf("failed incrementing failed count: %v", err)
	}

	afterInc, err := campaignRepo.GetByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("failed fetching campaign after inc: %v", err)
	}
	if afterInc.SentCount != 1 || afterInc.FailedCount != 1 {
		t.Errorf("expected sent=1, failed=1, got sent=%d, failed=%d", afterInc.SentCount, afterInc.FailedCount)
	}

	// List
	list, total, err := campaignRepo.List(ctx, models.CampaignStatusRunning, 10, 0)
	if err != nil {
		t.Fatalf("failed listing campaigns: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Errorf("expected 1 running campaign, got total %d, count %d", total, len(list))
	}
}
