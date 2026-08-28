package repository

import (
	"context"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/models"
)

func TestTemplateRepo_CRUD(t *testing.T) {
	db := setupTestDB(t)
	repo := NewSQLiteTemplateRepo(db)
	ctx := context.Background()

	tmpl := &models.Template{
		Name:            "Product Launch",
		SubjectTemplate: "Introducing {{.FirstName}} to v2",
		BodyHTML:        "<h1>Hello {{.FirstName}}</h1>",
		BodyText:        "Hello {{.FirstName}}",
		Variables:       []string{"FirstName"},
	}

	if err := repo.Create(ctx, tmpl); err != nil {
		t.Fatalf("failed creating template: %v", err)
	}
	if tmpl.ID == "" {
		t.Errorf("expected ID to be assigned")
	}

	fetched, err := repo.GetByID(ctx, tmpl.ID)
	if err != nil {
		t.Fatalf("failed getting template by ID: %v", err)
	}
	if fetched.Name != "Product Launch" {
		t.Errorf("expected name 'Product Launch', got %s", fetched.Name)
	}
	if len(fetched.Variables) != 1 || fetched.Variables[0] != "FirstName" {
		t.Errorf("expected variables ['FirstName'], got %v", fetched.Variables)
	}

	byName, err := repo.GetByName(ctx, "product launch")
	if err != nil {
		t.Fatalf("failed getting template by case-insensitive name: %v", err)
	}
	if byName.ID != tmpl.ID {
		t.Errorf("expected ID %s, got %s", tmpl.ID, byName.ID)
	}

	// Update template
	tmpl.SubjectTemplate = "Updated Subject {{.FirstName}}"
	if err := repo.Update(ctx, tmpl); err != nil {
		t.Fatalf("failed updating template: %v", err)
	}

	updated, err := repo.GetByID(ctx, tmpl.ID)
	if err != nil {
		t.Fatalf("failed getting updated template: %v", err)
	}
	if updated.SubjectTemplate != "Updated Subject {{.FirstName}}" {
		t.Errorf("expected updated subject, got %s", updated.SubjectTemplate)
	}

	// List
	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("failed listing templates: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("expected 1 template, got %d", len(list))
	}

	// Delete
	if err := repo.Delete(ctx, tmpl.ID); err != nil {
		t.Fatalf("failed deleting template: %v", err)
	}
}
