package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

func setupTestAPI(t *testing.T) (*Router, *database.Config) {
	db, err := database.Open(database.Config{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatalf("failed migrations: %v", err)
	}

	contactRepo := repository.NewSQLiteContactRepo(db)
	contactSvc := service.NewContactService(contactRepo)
	segmentRepo := repository.NewSQLiteSegmentRepo(db)
	segmentSvc := service.NewSegmentService(db, segmentRepo, contactRepo)
	templateRepo := repository.NewSQLiteTemplateRepo(db)
	templateSvc := service.NewTemplateService(templateRepo)
	logRepo := repository.NewSQLiteDispatchLogRepo(db)
	campaignRepo := repository.NewSQLiteCampaignRepo(db)

	rl := dispatcher.NewRateLimiter(50)
	cb := dispatcher.NewCircuitBreaker(5, 5*time.Second)

	campaignSvc := service.NewCampaignService(
		campaignRepo,
		segmentSvc,
		templateSvc,
		contactRepo,
		logRepo,
		rl,
		cb,
		service.CampaignConfig{
			SMTPHost:    "127.0.0.1",
			SMTPPort:    "9999",
			SenderEmail: "test@example.com",
			WorkerCount: 1,
		},
	)

	scheduler := service.NewSchedulerService(campaignRepo, campaignSvc, 1*time.Second)

	handlers := NewHandlers(
		contactRepo,
		contactSvc,
		segmentRepo,
		segmentSvc,
		templateRepo,
		templateSvc,
		campaignRepo,
		campaignSvc,
		logRepo,
		cb,
		scheduler,
	)

	router := NewRouter()
	handlers.RegisterRoutes(router)
	return router, nil
}

func TestAPI_Stats(t *testing.T) {
	router, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var stats map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("failed parsing stats JSON: %v", err)
	}

	if _, ok := stats["total_contacts"]; !ok {
		t.Errorf("expected total_contacts field in stats response")
	}
	if _, ok := stats["circuit_breaker"]; !ok {
		t.Errorf("expected circuit_breaker field in stats response")
	}
}

func TestAPI_Contacts_CRUD(t *testing.T) {
	router, _ := setupTestAPI(t)

	// 1. Create Contact
	newContact := models.Contact{
		Email:     "api.user@example.com",
		FirstName: "API",
		LastName:  "Tester",
	}
	body, _ := json.Marshal(newContact)
	req := httptest.NewRequest(http.MethodPost, "/api/contacts", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (body: %s)", rec.Code, rec.Body.String())
	}

	var created models.Contact
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ID == "" {
		t.Errorf("expected generated contact ID")
	}

	// 2. List Contacts
	listReq := httptest.NewRequest(http.MethodGet, "/api/contacts", nil)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", listRec.Code)
	}

	// 3. Delete Contact
	delReq := httptest.NewRequest(http.MethodDelete, "/api/contacts?id="+created.ID, nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)

	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on delete, got %d", delRec.Code)
	}
}

func TestAPI_Template_Preview(t *testing.T) {
	router, _ := setupTestAPI(t)

	prevReq := PreviewRequest{
		SubjectTemplate: "Welcome {{.FirstName}}!",
		BodyHTML:        "<h1>Hello {{.FirstName}} {{.LastName}}</h1>",
		BodyText:        "Hello {{.FirstName}}",
		FirstName:       "Jordan",
		LastName:        "Lee",
		Email:           "jordan@example.com",
	}
	body, _ := json.Marshal(prevReq)
	req := httptest.NewRequest(http.MethodPost, "/api/templates/preview", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body: %s)", rec.Code, rec.Body.String())
	}

	var res map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &res)

	if res["subject"] != "Welcome Jordan!" {
		t.Errorf("expected rendered subject 'Welcome Jordan!', got %s", res["subject"])
	}
	if res["body_html"] != "<h1>Hello Jordan Lee</h1>" {
		t.Errorf("expected rendered html '<h1>Hello Jordan Lee</h1>', got %s", res["body_html"])
	}
}
