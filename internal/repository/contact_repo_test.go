package repository

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		t.Fatalf("failed to migrate db: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
	})
	return db
}

func TestContactRepo_CreateAndGet(t *testing.T) {
	db := setupTestDB(t)
	repo := NewSQLiteContactRepo(db)
	ctx := context.Background()

	contact := &models.Contact{
		Email:     "john.doe@example.com",
		FirstName: "John",
		LastName:  "Doe",
		Attributes: map[string]interface{}{
			"company": "Acme Corp",
		},
		Status: models.StatusActive,
	}

	err := repo.Create(ctx, contact)
	if err != nil {
		t.Fatalf("failed to create contact: %v", err)
	}

	if contact.ID == "" {
		t.Errorf("expected ID to be generated, got empty")
	}

	// Retrieve by ID
	fetched, err := repo.GetByID(ctx, contact.ID)
	if err != nil {
		t.Fatalf("failed to get contact by ID: %v", err)
	}
	if fetched.Email != "john.doe@example.com" {
		t.Errorf("expected email john.doe@example.com, got %s", fetched.Email)
	}
	if fetched.FullName() != "John Doe" {
		t.Errorf("expected full name 'John Doe', got %s", fetched.FullName())
	}
	if fetched.Attributes["company"] != "Acme Corp" {
		t.Errorf("expected attribute company 'Acme Corp', got %v", fetched.Attributes["company"])
	}

	// Retrieve by Email
	fetchedByEmail, err := repo.GetByEmail(ctx, "JOHN.DOE@example.com")
	if err != nil {
		t.Fatalf("failed to get contact by email (case-insensitive): %v", err)
	}
	if fetchedByEmail.ID != contact.ID {
		t.Errorf("expected ID %s, got %s", contact.ID, fetchedByEmail.ID)
	}
}

func TestContactRepo_BatchUpsertAndList(t *testing.T) {
	db := setupTestDB(t)
	repo := NewSQLiteContactRepo(db)
	ctx := context.Background()

	contacts := []models.Contact{
		{Email: "alice@example.com", FirstName: "Alice", LastName: "Smith"},
		{Email: "bob@example.com", FirstName: "Bob", LastName: "Jones"},
		{Email: "charlie@example.com", FirstName: "Charlie", LastName: "Brown"},
	}

	inserted, updated, err := repo.BatchUpsert(ctx, contacts)
	if err != nil {
		t.Fatalf("failed batch upsert: %v", err)
	}
	if inserted != 3 || updated != 0 {
		t.Errorf("expected 3 inserted, 0 updated, got %d ins, %d upd", inserted, updated)
	}

	// Re-upsert with one new contact and one updated contact
	updates := []models.Contact{
		{Email: "alice@example.com", FirstName: "Alice Updated", LastName: "Smith"},
		{Email: "diana@example.com", FirstName: "Diana", LastName: "Prince"},
	}
	inserted2, updated2, err := repo.BatchUpsert(ctx, updates)
	if err != nil {
		t.Fatalf("failed second batch upsert: %v", err)
	}
	if inserted2 != 1 || updated2 != 1 {
		t.Errorf("expected 1 inserted, 1 updated, got %d ins, %d upd", inserted2, updated2)
	}

	// List contacts with search filter
	list, total, err := repo.List(ctx, models.ContactFilter{
		Search: "Alice",
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("failed to list contacts: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("expected 1 result, got %d (total: %d)", len(list), total)
	}
	if list[0].FirstName != "Alice Updated" {
		t.Errorf("expected updated first name, got %s", list[0].FirstName)
	}
}

func TestContactRepo_UpdateStatus(t *testing.T) {
	db := setupTestDB(t)
	repo := NewSQLiteContactRepo(db)
	ctx := context.Background()

	contact := &models.Contact{
		Email:     "user@example.com",
		FirstName: "User",
	}
	if err := repo.Create(ctx, contact); err != nil {
		t.Fatalf("create failed: %v", err)
	}

	if err := repo.UpdateStatus(ctx, contact.ID, models.StatusBounced); err != nil {
		t.Fatalf("update status failed: %v", err)
	}

	fetched, err := repo.GetByID(ctx, contact.ID)
	if err != nil {
		t.Fatalf("get by id failed: %v", err)
	}
	if fetched.Status != models.StatusBounced {
		t.Errorf("expected status 'bounced', got %s", fetched.Status)
	}
}
