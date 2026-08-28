package main

import (
	"context"
	"os"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

func TestSeedingAndLoadingFromDB(t *testing.T) {
	ctx := context.Background()
	testDBPath := "test_dispatcher.db"
	defer os.Remove(testDBPath)

	db, err := database.Open(database.Config{Path: testDBPath})
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	repo := repository.NewSQLiteContactRepo(db)
	svc := service.NewContactService(repo)

	// Seed from emails.csv
	if err := seedContactsFromCSV(ctx, svc, "./emails.csv"); err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	// Verify count
	count, err := svc.TotalContacts(ctx)
	if err != nil {
		t.Fatalf("count failed: %v", err)
	}
	if count != 8 {
		t.Fatalf("expected 8 contacts from emails.csv, got %d", count)
	}

	// Test streaming into channel
	ch := make(chan Recipient, 10)
	err = loadRecipientsFromDB(ctx, repo, ch)
	if err != nil {
		t.Fatalf("loadRecipientsFromDB failed: %v", err)
	}

	var loaded []Recipient
	for r := range ch {
		loaded = append(loaded, r)
	}

	if len(loaded) != 8 {
		t.Fatalf("expected 8 recipients streamed from DB, got %d", len(loaded))
	}

	if loaded[0].Email == "" || loaded[0].Name == "" {
		t.Errorf("recipient missing name or email: %+v", loaded[0])
	}

	// Test segment loading
	segRepo := repository.NewSQLiteSegmentRepo(db)
	segSvc := service.NewSegmentService(db, segRepo, repo)
	if err := segSvc.EnsureDefaultSegments(ctx); err != nil {
		t.Fatalf("failed ensuring default segment: %v", err)
	}

	defSeg, err := segSvc.GetSegmentByName(ctx, "All Active Contacts")
	if err != nil {
		t.Fatalf("failed getting default segment: %v", err)
	}

	segCh := make(chan Recipient, 10)
	err = loadRecipientsFromSegment(ctx, segSvc, defSeg.ID, segCh)
	if err != nil {
		t.Fatalf("loadRecipientsFromSegment failed: %v", err)
	}

	var segLoaded []Recipient
	for r := range segCh {
		segLoaded = append(segLoaded, r)
	}
	if len(segLoaded) != 8 {
		t.Fatalf("expected 8 recipients from default segment, got %d", len(segLoaded))
	}
}
