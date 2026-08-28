package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

type Handlers struct {
	contactRepo    repository.ContactRepository
	contactSvc     *service.ContactService
	segmentRepo    repository.SegmentRepository
	segmentSvc     *service.SegmentService
	templateRepo   repository.TemplateRepository
	templateSvc    *service.TemplateService
	campaignRepo   repository.CampaignRepository
	campaignSvc    *service.CampaignService
	logRepo        repository.DispatchLogRepository
	circuitBreaker *dispatcher.CircuitBreaker
	scheduler      *service.SchedulerService
}

func NewHandlers(
	contactRepo repository.ContactRepository,
	contactSvc *service.ContactService,
	segmentRepo repository.SegmentRepository,
	segmentSvc *service.SegmentService,
	templateRepo repository.TemplateRepository,
	templateSvc *service.TemplateService,
	campaignRepo repository.CampaignRepository,
	campaignSvc *service.CampaignService,
	logRepo repository.DispatchLogRepository,
	circuitBreaker *dispatcher.CircuitBreaker,
	scheduler *service.SchedulerService,
) *Handlers {
	return &Handlers{
		contactRepo:    contactRepo,
		contactSvc:     contactSvc,
		segmentRepo:    segmentRepo,
		segmentSvc:     segmentSvc,
		templateRepo:   templateRepo,
		templateSvc:    templateSvc,
		campaignRepo:   campaignRepo,
		campaignSvc:    campaignSvc,
		logRepo:        logRepo,
		circuitBreaker: circuitBreaker,
		scheduler:      scheduler,
	}
}

func (h *Handlers) RegisterRoutes(r *Router) {
	r.HandleFunc("/api/stats", h.handleStats)

	// Contacts
	r.HandleFunc("/api/contacts", h.handleContacts)
	r.HandleFunc("/api/contacts/import-csv", h.handleContactsImportCSV)

	// Segments
	r.HandleFunc("/api/segments", h.handleSegments)
	r.HandleFunc("/api/segments/members", h.handleSegmentMembers)

	// Templates
	r.HandleFunc("/api/templates", h.handleTemplates)
	r.HandleFunc("/api/templates/preview", h.handleTemplatePreview)

	// Campaigns
	r.HandleFunc("/api/campaigns", h.handleCampaigns)
	r.HandleFunc("/api/campaigns/launch", h.handleCampaignLaunch)
	r.HandleFunc("/api/campaigns/pause", h.handleCampaignPause)

	// Logs
	r.HandleFunc("/api/logs", h.handleLogs)
}

// 1. STATS
func (h *Handlers) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()

	totalContacts, _ := h.contactRepo.Count(ctx)
	_, activeContacts, _ := h.contactRepo.List(ctx, models.ContactFilter{Status: models.StatusActive, Limit: 1})
	segments, _ := h.segmentRepo.List(ctx)
	templates, _ := h.templateRepo.List(ctx)

	campaigns, totalCampaigns, _ := h.campaignRepo.List(ctx, "", 1000, 0)
	totalSent := 0
	totalFailed := 0
	runningCampaigns := 0
	for _, c := range campaigns {
		totalSent += c.SentCount
		totalFailed += c.FailedCount
		if c.Status == models.CampaignStatusRunning {
			runningCampaigns++
		}
	}

	dueRetries, _ := h.logRepo.GetDueRetries(ctx, 1000)

	cbState := "closed"
	if h.circuitBreaker != nil {
		if !h.circuitBreaker.Allow() {
			cbState = "open"
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_contacts":    totalContacts,
		"active_contacts":   activeContacts,
		"total_segments":    len(segments),
		"total_templates":   len(templates),
		"total_campaigns":   totalCampaigns,
		"running_campaigns": runningCampaigns,
		"total_sent":        totalSent,
		"total_failed":      totalFailed,
		"pending_retries":   len(dueRetries),
		"circuit_breaker":   cbState,
	})
}

// 2. CONTACTS
func (h *Handlers) handleContacts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		status := models.ContactStatus(r.URL.Query().Get("status"))
		search := r.URL.Query().Get("search")
		if limit <= 0 {
			limit = 50
		}

		contacts, total, err := h.contactRepo.List(ctx, models.ContactFilter{
			Status: status,
			Search: search,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"contacts": contacts,
			"total":    total,
		})

	case http.MethodPost:
		var c models.Contact
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := h.contactSvc.ValidateEmail(c.Email); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := h.contactRepo.Create(ctx, &c); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, c)

	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "id parameter required")
			return
		}
		if err := h.contactRepo.Delete(ctx, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handlers) handleContactsImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	err := r.ParseMultipartForm(10 << 20) // 10MB max
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to parse multipart form")
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field required")
		return
	}
	defer file.Close()

	res, err := h.contactSvc.ImportCSV(r.Context(), file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// 3. SEGMENTS
func (h *Handlers) handleSegments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		segments, err := h.segmentRepo.List(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"segments": segments,
			"total":    len(segments),
		})

	case http.MethodPost:
		var s models.Segment
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if s.Name == "" {
			writeError(w, http.StatusBadRequest, "segment name cannot be empty")
			return
		}
		if s.Type == "" {
			s.Type = models.SegmentTypeDynamic
		}
		if err := h.segmentRepo.Create(ctx, &s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, s)

	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "id parameter required")
			return
		}
		if err := h.segmentRepo.Delete(ctx, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handlers) handleSegmentMembers(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id parameter required")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 {
		limit = 50
	}

	members, total, err := h.segmentSvc.GetSegmentMembers(r.Context(), id, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"members": members,
		"total":   total,
	})
}

// 4. TEMPLATES
func (h *Handlers) handleTemplates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		id := r.URL.Query().Get("id")
		if id != "" {
			tmpl, err := h.templateRepo.GetByID(ctx, id)
			if err != nil {
				writeError(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, tmpl)
			return
		}

		templates, err := h.templateRepo.List(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"templates": templates,
			"total":     len(templates),
		})

	case http.MethodPost:
		var tmpl models.Template
		if err := json.NewDecoder(r.Body).Decode(&tmpl); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := h.templateSvc.CreateTemplate(ctx, &tmpl); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, tmpl)

	case http.MethodPut:
		var tmpl models.Template
		if err := json.NewDecoder(r.Body).Decode(&tmpl); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if tmpl.ID == "" {
			tmpl.ID = r.URL.Query().Get("id")
		}
		if tmpl.ID == "" {
			writeError(w, http.StatusBadRequest, "template id required")
			return
		}
		if err := h.templateSvc.UpdateTemplate(ctx, &tmpl); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, tmpl)

	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "id parameter required")
			return
		}
		if err := h.templateSvc.DeleteTemplate(ctx, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

type PreviewRequest struct {
	SubjectTemplate string                 `json:"subject_template"`
	BodyHTML        string                 `json:"body_html"`
	BodyText        string                 `json:"body_text"`
	FirstName       string                 `json:"first_name"`
	LastName        string                 `json:"last_name"`
	Email           string                 `json:"email"`
	Attributes      map[string]interface{} `json:"attributes"`
}

func (h *Handlers) handleTemplatePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req PreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Email == "" {
		req.Email = "preview.user@example.com"
	}
	if req.FirstName == "" {
		req.FirstName = "Alex"
	}
	if req.LastName == "" {
		req.LastName = "Taylor"
	}

	// Validate syntax
	temp := &models.Template{
		SubjectTemplate: req.SubjectTemplate,
		BodyHTML:        req.BodyHTML,
		BodyText:        req.BodyText,
	}
	if err := h.templateSvc.Validate(temp.SubjectTemplate, temp.BodyHTML, temp.BodyText); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Template syntax error: %v", err))
		return
	}

	contact := models.Contact{
		FirstName:  req.FirstName,
		LastName:   req.LastName,
		Email:      req.Email,
		Attributes: req.Attributes,
	}

	// Render preview
	subject, bodyText, bodyHTML, err := h.templateSvc.RenderPreview(temp, contact)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Render error: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"subject":   subject,
		"body_html": bodyHTML,
		"body_text": bodyText,
	})
}

// 5. CAMPAIGNS
func (h *Handlers) handleCampaigns(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		id := r.URL.Query().Get("id")
		if id != "" {
			camp, err := h.campaignRepo.GetByID(ctx, id)
			if err != nil {
				writeError(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, camp)
			return
		}

		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		status := models.CampaignStatus(r.URL.Query().Get("status"))
		if limit <= 0 {
			limit = 50
		}

		campaigns, total, err := h.campaignRepo.List(ctx, status, limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"campaigns": campaigns,
			"total":     total,
		})

	case http.MethodPost:
		var input struct {
			Title       string `json:"title"`
			TemplateID  string `json:"template_id"`
			SegmentID   string `json:"segment_id"`
			ScheduledAt string `json:"scheduled_at,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		var schedTime *time.Time
		if strings.TrimSpace(input.ScheduledAt) != "" {
			t, err := time.Parse(time.RFC3339, input.ScheduledAt)
			if err == nil {
				schedTime = &t
			}
		}

		camp, err := h.campaignSvc.CreateCampaign(ctx, models.CreateCampaignInput{
			Title:       input.Title,
			TemplateID:  input.TemplateID,
			SegmentID:   input.SegmentID,
			ScheduledAt: schedTime,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, camp)

	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "id parameter required")
			return
		}
		if err := h.campaignRepo.Delete(ctx, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handlers) handleCampaignLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		id = req.ID
	}
	if id == "" {
		writeError(w, http.StatusBadRequest, "id parameter required")
		return
	}

	go func(cid string) {
		_ = h.campaignSvc.LaunchCampaign(context.Background(), cid)
	}(id)

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "launching",
		"message": fmt.Sprintf("Campaign %s launch started", id),
	})
}

func (h *Handlers) handleCampaignPause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		id = req.ID
	}
	if id == "" {
		writeError(w, http.StatusBadRequest, "id parameter required")
		return
	}

	if err := h.campaignSvc.PauseCampaign(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "paused",
		"message": fmt.Sprintf("Campaign %s paused", id),
	})
}

// 6. LOGS
func (h *Handlers) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	campaignID := r.URL.Query().Get("campaign_id")
	status := models.DispatchStatus(r.URL.Query().Get("status"))
	if limit <= 0 {
		limit = 50
	}

	logs, total, err := h.logRepo.ListLogs(r.Context(), campaignID, status, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"logs":  logs,
		"total": total,
	})
}

func (h *Handlers) handleStatic(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "OK")
}
