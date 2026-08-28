package service

import (
	"context"
	"testing"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

func TestTemplateService_Validate(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	repo := repository.NewSQLiteTemplateRepo(db)
	svc := NewTemplateService(repo)

	// Valid template syntax
	err = svc.Validate("Hello {{.FirstName}}", "<h1>Hi {{.FirstName}}</h1>", "Hi {{.FirstName}}")
	if err != nil {
		t.Errorf("expected valid syntax, got error: %v", err)
	}

	// Invalid template syntax (unclosed tag)
	err = svc.Validate("Hello {{.FirstName", "<h1>Hi</h1>", "Hi")
	if err == nil {
		t.Errorf("expected error for unclosed subject template, got nil")
	}

	// Invalid HTML syntax
	err = svc.Validate("Hello", "<h1>Hi {{end}}</h1>", "Hi")
	if err == nil {
		t.Errorf("expected error for unmatched template tag in HTML, got nil")
	}
}

func TestTemplateService_RenderAndCache(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	repo := repository.NewSQLiteTemplateRepo(db)
	svc := NewTemplateService(repo)
	ctx := context.Background()

	tmpl := &models.Template{
		Name:            "Welcome Email",
		SubjectTemplate: "Welcome {{.FirstName}} to {{.Attributes.app_name}}!",
		BodyText:        "Hello {{.FullName}}, your email is {{.Email}}.",
		BodyHTML:        "<h2>Hello {{.FullName}}</h2><p>Your email is <strong>{{.Email}}</strong>.</p>",
	}

	if err := svc.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatalf("failed creating template: %v", err)
	}

	contact := models.Contact{
		Email:     "alice@example.com",
		FirstName: "Alice",
		LastName:  "Smith",
		Attributes: map[string]interface{}{
			"app_name": "EmailPro",
		},
	}

	// First render (from cache populated on create)
	subj, text, html, err := svc.Render(ctx, tmpl.ID, contact)
	if err != nil {
		t.Fatalf("failed rendering template: %v", err)
	}

	if subj != "Welcome Alice to EmailPro!" {
		t.Errorf("unexpected subject: %q", subj)
	}
	if text != "Hello Alice Smith, your email is alice@example.com." {
		t.Errorf("unexpected text body: %q", text)
	}
	if html != "<h2>Hello Alice Smith</h2><p>Your email is <strong>alice@example.com</strong>.</p>" {
		t.Errorf("unexpected html body: %q", html)
	}

	// Render MIME
	rawMIME, err := svc.RenderMIME(ctx, tmpl.ID, "no-reply@example.com", contact)
	if err != nil {
		t.Fatalf("failed rendering MIME: %v", err)
	}
	if len(rawMIME) == 0 {
		t.Errorf("expected non-empty MIME output")
	}
}

func TestTemplateService_EnsureDefaultTemplate(t *testing.T) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	repo := repository.NewSQLiteTemplateRepo(db)
	svc := NewTemplateService(repo)
	ctx := context.Background()

	// Seed from existing email.tmpl
	if err := svc.EnsureDefaultTemplate(ctx, "./email.tmpl"); err != nil {
		t.Fatalf("failed ensuring default template: %v", err)
	}

	fetched, err := svc.GetTemplateByName(ctx, "Default Welcome Template")
	if err != nil {
		t.Fatalf("default template not found: %v", err)
	}
	if fetched.SubjectTemplate == "" || fetched.BodyText == "" {
		t.Errorf("expected non-empty subject and body in default template: %+v", fetched)
	}
}
