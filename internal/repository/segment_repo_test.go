package repository

import (
	"context"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/models"
)

func TestSegmentRepo_CRUD(t *testing.T) {
	db := setupTestDB(t)
	repo := NewSQLiteSegmentRepo(db)
	ctx := context.Background()

	seg := &models.Segment{
		Name:        "VIP Customers",
		Description: "High-value users",
		Type:        models.SegmentTypeStatic,
	}

	if err := repo.Create(ctx, seg); err != nil {
		t.Fatalf("failed creating segment: %v", err)
	}
	if seg.ID == "" {
		t.Errorf("expected ID to be generated")
	}

	fetched, err := repo.GetByID(ctx, seg.ID)
	if err != nil {
		t.Fatalf("failed getting segment: %v", err)
	}
	if fetched.Name != "VIP Customers" {
		t.Errorf("expected name 'VIP Customers', got %s", fetched.Name)
	}

	byName, err := repo.GetByName(ctx, "vip customers")
	if err != nil {
		t.Fatalf("failed getting by case-insensitive name: %v", err)
	}
	if byName.ID != seg.ID {
		t.Errorf("expected ID %s, got %s", seg.ID, byName.ID)
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("failed listing segments: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("expected 1 segment, got %d", len(list))
	}

	if err := repo.Delete(ctx, seg.ID); err != nil {
		t.Fatalf("failed deleting segment: %v", err)
	}
}

func TestSegmentRepo_StaticMembership(t *testing.T) {
	db := setupTestDB(t)
	segRepo := NewSQLiteSegmentRepo(db)
	contactRepo := NewSQLiteContactRepo(db)
	ctx := context.Background()

	// Create 2 contacts
	c1 := &models.Contact{Email: "user1@example.com", FirstName: "User1"}
	c2 := &models.Contact{Email: "user2@example.com", FirstName: "User2"}
	_ = contactRepo.Create(ctx, c1)
	_ = contactRepo.Create(ctx, c2)

	// Create static segment
	seg := &models.Segment{
		Name: "Beta Testers",
		Type: models.SegmentTypeStatic,
	}
	_ = segRepo.Create(ctx, seg)

	// Add contacts
	if err := segRepo.AddContacts(ctx, seg.ID, []string{c1.ID, c2.ID}); err != nil {
		t.Fatalf("failed adding contacts: %v", err)
	}

	members, total, err := segRepo.GetStaticContacts(ctx, seg.ID, 10, 0)
	if err != nil {
		t.Fatalf("failed getting static contacts: %v", err)
	}
	if total != 2 || len(members) != 2 {
		t.Errorf("expected 2 members, got total %d, count %d", total, len(members))
	}

	// Remove 1 contact
	if err := segRepo.RemoveContacts(ctx, seg.ID, []string{c1.ID}); err != nil {
		t.Fatalf("failed removing contact: %v", err)
	}

	membersAfter, totalAfter, err := segRepo.GetStaticContacts(ctx, seg.ID, 10, 0)
	if err != nil {
		t.Fatalf("failed getting static contacts after remove: %v", err)
	}
	if totalAfter != 1 || len(membersAfter) != 1 {
		t.Errorf("expected 1 member after remove, got total %d, count %d", totalAfter, len(membersAfter))
	}
	if membersAfter[0].Email != "user2@example.com" {
		t.Errorf("expected user2@example.com remaining, got %s", membersAfter[0].Email)
	}
}
