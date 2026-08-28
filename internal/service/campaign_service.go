package service

import (
	"context"
	"fmt"
	"log"
	"net/smtp"
	"sync"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

type CampaignConfig struct {
	SMTPHost    string
	SMTPPort    string
	SenderEmail string
	WorkerCount int
}

type CampaignService struct {
	campaignRepo   repository.CampaignRepository
	segmentSvc     *SegmentService
	templateSvc    *TemplateService
	contactRepo    repository.ContactRepository
	logRepo        repository.DispatchLogRepository
	rateLimiter    *dispatcher.RateLimiter
	circuitBreaker *dispatcher.CircuitBreaker
	config         CampaignConfig
	activeCancels  map[string]context.CancelFunc
	mu             sync.Mutex
}

func NewCampaignService(
	campaignRepo repository.CampaignRepository,
	segmentSvc *SegmentService,
	templateSvc *TemplateService,
	contactRepo repository.ContactRepository,
	logRepo repository.DispatchLogRepository,
	rateLimiter *dispatcher.RateLimiter,
	circuitBreaker *dispatcher.CircuitBreaker,
	cfg CampaignConfig,
) *CampaignService {
	if cfg.SMTPHost == "" {
		cfg.SMTPHost = "localhost"
	}
	if cfg.SMTPPort == "" {
		cfg.SMTPPort = "1025"
	}
	if cfg.SenderEmail == "" {
		cfg.SenderEmail = "abhinavnarayandev@gmail.com"
	}
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = 5
	}
	return &CampaignService{
		campaignRepo:   campaignRepo,
		segmentSvc:     segmentSvc,
		templateSvc:    templateSvc,
		contactRepo:    contactRepo,
		logRepo:        logRepo,
		rateLimiter:    rateLimiter,
		circuitBreaker: circuitBreaker,
		config:         cfg,
		activeCancels:  make(map[string]context.CancelFunc),
	}
}

// CreateCampaign validates relations and creates a new campaign.
func (s *CampaignService) CreateCampaign(ctx context.Context, input models.CreateCampaignInput) (*models.Campaign, error) {
	if input.Title == "" {
		return nil, fmt.Errorf("campaign title cannot be empty")
	}
	if _, err := s.templateSvc.GetTemplate(ctx, input.TemplateID); err != nil {
		return nil, fmt.Errorf("invalid template ID: %w", err)
	}
	if _, err := s.segmentSvc.GetSegment(ctx, input.SegmentID); err != nil {
		return nil, fmt.Errorf("invalid segment ID: %w", err)
	}

	initialStatus := models.CampaignStatusDraft
	if input.ScheduledAt != nil {
		initialStatus = models.CampaignStatusScheduled
	}

	c := &models.Campaign{
		Title:       input.Title,
		TemplateID:  input.TemplateID,
		SegmentID:   input.SegmentID,
		Status:      initialStatus,
		ScheduledAt: input.ScheduledAt,
	}

	if err := s.campaignRepo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// GetCampaign fetches campaign by ID.
func (s *CampaignService) GetCampaign(ctx context.Context, id string) (*models.Campaign, error) {
	return s.campaignRepo.GetByID(ctx, id)
}

// ListCampaigns retrieves campaigns with status filtering and pagination.
func (s *CampaignService) ListCampaigns(ctx context.Context, status models.CampaignStatus, limit, offset int) ([]models.Campaign, int, error) {
	return s.campaignRepo.List(ctx, status, limit, offset)
}

// LaunchCampaign initiates concurrent dispatch of the campaign across the worker pool.
func (s *CampaignService) LaunchCampaign(ctx context.Context, campaignID string) error {
	c, err := s.campaignRepo.GetByID(ctx, campaignID)
	if err != nil {
		return err
	}

	if c.Status != models.CampaignStatusDraft && c.Status != models.CampaignStatusScheduled && c.Status != models.CampaignStatusPaused && c.Status != models.CampaignStatusRunning {
		return fmt.Errorf("cannot launch campaign with status %s", c.Status)
	}

	// Atomically transition status to running if not already in running state
	if c.Status != models.CampaignStatusRunning {
		ok, err := s.campaignRepo.SetStatus(ctx, campaignID, c.Status, models.CampaignStatusRunning)
		if err != nil || !ok {
			return fmt.Errorf("failed to transition campaign status to running: %w", err)
		}
	}

	now := time.Now().UTC()
	if c.StartedAt == nil {
		c.StartedAt = &now
	}
	c.Status = models.CampaignStatusRunning
	_ = s.campaignRepo.Update(ctx, c)

	// Fetch segment members
	members, total, err := s.segmentSvc.GetSegmentMembers(ctx, c.SegmentID, 10000, 0)
	if err != nil {
		s.campaignRepo.SetStatus(ctx, campaignID, models.CampaignStatusRunning, models.CampaignStatusFailed)
		return fmt.Errorf("failed resolving segment members: %w", err)
	}

	_ = s.campaignRepo.UpdateCounts(ctx, campaignID, total, c.SentCount, c.FailedCount)

	// Manage context cancellation for pausing
	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.activeCancels[campaignID] = cancel
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.activeCancels, campaignID)
		s.mu.Unlock()
	}()

	pool := dispatcher.NewPool(s.config.WorkerCount, len(members)+1)
	defer pool.Stop()

	var wg sync.WaitGroup

	for _, m := range members {
		member := m
		wg.Add(1)
		pool.Submit(func(wCtx context.Context) {
			defer wg.Done()
			select {
			case <-runCtx.Done():
				return
			default:
			}

			s.dispatchOne(runCtx, campaignID, c.TemplateID, member)
		})
	}

	wg.Wait()

	// Update campaign completion state
	final, _ := s.campaignRepo.GetByID(ctx, campaignID)
	if final != nil && final.Status == models.CampaignStatusRunning {
		completedTime := time.Now().UTC()
		final.CompletedAt = &completedTime
		final.Status = models.CampaignStatusCompleted
		_ = s.campaignRepo.Update(ctx, final)
	}

	return nil
}

func (s *CampaignService) dispatchOne(ctx context.Context, campaignID string, templateID string, contact models.Contact) {
	// Circuit breaker check
	if s.circuitBreaker != nil && !s.circuitBreaker.Allow() {
		log.Printf("Campaign %s: Circuit breaker open, deferring %s\n", campaignID, contact.Email)
		s.campaignRepo.IncrementFailed(context.Background(), campaignID)
		return
	}

	// Rate limiter
	if s.rateLimiter != nil {
		_ = s.rateLimiter.Wait(ctx)
	}

	// Render MIME
	mimeMsg, err := s.templateSvc.RenderMIME(ctx, templateID, s.config.SenderEmail, contact)
	if err != nil {
		log.Printf("Campaign %s: Template render error for %s: %v\n", campaignID, contact.Email, err)
		s.campaignRepo.IncrementFailed(context.Background(), campaignID)
		_ = s.logRepo.Create(context.Background(), &models.DispatchLog{
			CampaignID: campaignID,
			ContactID:  contact.ID,
			Status:     models.DispatchStatusFailed,
			Attempts:   1,
			LastError:  fmt.Sprintf("render error: %v", err),
		})
		return
	}

	// SMTP Send
	addr := s.config.SMTPHost + ":" + s.config.SMTPPort
	err = smtp.SendMail(addr, nil, s.config.SenderEmail, []string{contact.Email}, mimeMsg)

	now := time.Now().UTC()
	if err != nil {
		if s.circuitBreaker != nil {
			s.circuitBreaker.RecordFailure()
		}
		s.campaignRepo.IncrementFailed(context.Background(), campaignID)

		classification := dispatcher.ClassifySMTPError(err)
		if classification == dispatcher.ErrorPermanent {
			_ = s.contactRepo.UpdateStatus(context.Background(), contact.ID, models.StatusBounced)
			_ = s.logRepo.Create(context.Background(), &models.DispatchLog{
				CampaignID: campaignID,
				ContactID:  contact.ID,
				Status:     models.DispatchStatusFailed,
				Attempts:   1,
				LastError:  err.Error(),
			})
		} else {
			retryTime := now.Add(dispatcher.ComputeBackoff(1))
			_ = s.logRepo.Create(context.Background(), &models.DispatchLog{
				CampaignID:  campaignID,
				ContactID:   contact.ID,
				Status:      models.DispatchStatusRetrying,
				Attempts:    1,
				LastError:   err.Error(),
				NextRetryAt: &retryTime,
			})
		}
		return
	}

	// Success
	if s.circuitBreaker != nil {
		s.circuitBreaker.RecordSuccess()
	}
	s.campaignRepo.IncrementSent(context.Background(), campaignID)
	_ = s.logRepo.Create(context.Background(), &models.DispatchLog{
		CampaignID: campaignID,
		ContactID:  contact.ID,
		Status:     models.DispatchStatusSent,
		Attempts:   1,
		SentAt:     &now,
	})
}

// PauseCampaign pauses a currently running campaign.
func (s *CampaignService) PauseCampaign(ctx context.Context, campaignID string) error {
	s.mu.Lock()
	cancel, exists := s.activeCancels[campaignID]
	if exists {
		cancel()
		delete(s.activeCancels, campaignID)
	}
	s.mu.Unlock()

	ok, err := s.campaignRepo.SetStatus(ctx, campaignID, models.CampaignStatusRunning, models.CampaignStatusPaused)
	if err != nil || !ok {
		return fmt.Errorf("failed setting campaign to paused: %w", err)
	}
	return nil
}
