package service

import (
	"context"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

func TestSegmentService_DynamicRules(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	contactRepo := repository.NewSQLiteContactRepo(db)
	segRepo := repository.NewSQLiteSegmentRepo(db)
	svc := NewSegmentService(db, segRepo, contactRepo)
	ctx := context.Background()

	// Seed contacts
	contacts := []models.Contact{
		{
			Email:     "alice@example.com",
			FirstName: "Alice",
			Status:    models.StatusActive,
			Attributes: map[string]interface{}{
				"role": "engineer",
			},
		},
		{
			Email:     "bob@acme.org",
			FirstName: "Bob",
			Status:    models.StatusActive,
			Attributes: map[string]interface{}{
				"role": "designer",
			},
		},
		{
			Email:     "charlie@example.com",
			FirstName: "Charlie",
			Status:    models.StatusBounced, // Should be excluded from active sends
			Attributes: map[string]interface{}{
				"role": "engineer",
			},
		},
		{
			Email:     "diana@example.com",
			FirstName: "Diana",
			Status:    models.StatusActive,
			Attributes: map[string]interface{}{
				"role": "engineer",
			},
		},
	}
	for _, c := range contacts {
		if err := contactRepo.Create(ctx, &c); err != nil {
			t.Fatalf("failed creating contact: %v", err)
		}
	}

	// 1. Dynamic Segment: Ends with example.com
	segDomain := &models.Segment{
		Name: "Example.com Domain Users",
		Type: models.SegmentTypeDynamic,
		FilterRules: []models.FilterRule{
			{
				Field:    "email",
				Operator: models.OpEndsWith,
				Value:    "example.com",
			},
		},
	}
	if err := svc.CreateSegment(ctx, segDomain); err != nil {
		t.Fatalf("failed creating dynamic segment: %v", err)
	}

	// Count should be 2 active: Alice and Diana (Charlie is bounced so excluded)
	count, err := svc.CountSegmentMembers(ctx, segDomain.ID)
	if err != nil {
		t.Fatalf("count members failed: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 active members with example.com domain, got %d", count)
	}

	// 2. Dynamic Segment: Attribute role = engineer
	segRole := &models.Segment{
		Name: "Engineers",
		Type: models.SegmentTypeDynamic,
		FilterRules: []models.FilterRule{
			{
				Field:    "attributes.role",
				Operator: models.OpEquals,
				Value:    "engineer",
			},
		},
	}
	if err := svc.CreateSegment(ctx, segRole); err != nil {
		t.Fatalf("failed creating role segment: %v", err)
	}

	engineers, totalEng, err := svc.GetSegmentMembers(ctx, segRole.ID, 10, 0)
	if err != nil {
		t.Fatalf("get engineers failed: %v", err)
	}
	if totalEng != 2 || len(engineers) != 2 {
		t.Errorf("expected 2 active engineers, got total %d, count %d", totalEng, len(engineers))
	}
}

func TestSegmentService_EnsureDefaultSegments(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	contactRepo := repository.NewSQLiteContactRepo(db)
	segRepo := repository.NewSQLiteSegmentRepo(db)
	svc := NewSegmentService(db, segRepo, contactRepo)
	ctx := context.Background()

	if err := svc.EnsureDefaultSegments(ctx); err != nil {
		t.Fatalf("failed ensuring default segment: %v", err)
	}

	// Re-run to test idempotence
	if err := svc.EnsureDefaultSegments(ctx); err != nil {
		t.Fatalf("idempotent ensure failed: %v", err)
	}

	seg, err := svc.GetSegmentByName(ctx, "All Active Contacts")
	if err != nil {
		t.Fatalf("default segment not found: %v", err)
	}
	if seg.Type != models.SegmentTypeDynamic {
		t.Errorf("expected dynamic segment, got %s", seg.Type)
	}
}
