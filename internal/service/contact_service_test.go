package service

import (
	"context"
	"strings"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

func TestContactService_ValidateEmail(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}
	defer db.Close()
	repo := repository.NewSQLiteContactRepo(db)
	svc := NewContactService(repo)

	validEmails := []string{
		"test@example.com",
		"user.name+tag@sub.domain.co.uk",
		"alice123@gmail.com",
	}
	for _, email := range validEmails {
		if err := svc.ValidateEmail(email); err != nil {
			t.Errorf("expected email %q to be valid, got: %v", email, err)
		}
	}

	invalidEmails := []string{
		"",
		"plainaddress",
		"@missingusername.com",
		"username@.com",
		"username@domain",
	}
	for _, email := range invalidEmails {
		if err := svc.ValidateEmail(email); err == nil {
			t.Errorf("expected email %q to be invalid, got nil error", email)
		}
	}
}

func TestContactService_ImportCSV(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	repo := repository.NewSQLiteContactRepo(db)
	svc := NewContactService(repo)
	ctx := context.Background()

	csvContent := `Name,Email
Alice Johnson,alice.johnson@example.com
Bob Smith,bob.smith@example.com
Invalid Row,not-an-email
Charlie Brown,charlie.brown@example.com
`
	res, err := svc.ImportCSV(ctx, strings.NewReader(csvContent))
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}

	if res.TotalRows != 4 {
		t.Errorf("expected 4 total rows, got %d", res.TotalRows)
	}
	if res.Inserted != 3 {
		t.Errorf("expected 3 inserted, got %d", res.Inserted)
	}
	if res.Skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", res.Skipped)
	}
	if len(res.Errors) != 1 {
		t.Errorf("expected 1 error recorded, got %d", len(res.Errors))
	}

	// Verify contacts in database
	c, err := svc.GetContactByEmail(ctx, "alice.johnson@example.com")
	if err != nil {
		t.Fatalf("contact not found: %v", err)
	}
	if c.FirstName != "Alice" || c.LastName != "Johnson" {
		t.Errorf("expected 'Alice' 'Johnson', got %q %q", c.FirstName, c.LastName)
	}
}
