package service

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

type SchedulerService struct {
	campaignRepo repository.CampaignRepository
	campaignSvc  *CampaignService
	interval     time.Duration
	stopChan     chan struct{}
	stopOnce     sync.Once
	wg           sync.WaitGroup
	mu           sync.Mutex
	running      bool
}

func NewSchedulerService(campaignRepo repository.CampaignRepository, campaignSvc *CampaignService, interval time.Duration) *SchedulerService {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &SchedulerService{
		campaignRepo: campaignRepo,
		campaignSvc:  campaignSvc,
		interval:     interval,
		stopChan:     make(chan struct{}),
	}
}

// Start runs the periodic background evaluation loop.
func (s *SchedulerService) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("scheduler already running")
	}
	s.running = true
	s.mu.Unlock()

	// Initial crash recovery check
	recovered, err := s.RecoverOrphaned(ctx)
	if err != nil {
		log.Printf("Scheduler: error recovering orphaned campaigns: %v\n", err)
	} else if recovered > 0 {
		log.Printf("Scheduler: recovered and resumed %d interrupted campaigns\n", recovered)
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		for {
			select {
			case <-s.stopChan:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				evalCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				launched, err := s.Evaluate(evalCtx)
				cancel()
				if err != nil {
					log.Printf("Scheduler: evaluation error: %v\n", err)
				} else if launched > 0 {
					log.Printf("Scheduler: triggered %d scheduled campaigns\n", launched)
				}
			}
		}
	}()

	return nil
}

// Stop cleanly terminates the scheduler evaluation loop.
func (s *SchedulerService) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopChan)
		s.wg.Wait()
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	})
}

// Evaluate queries due scheduled campaigns, atomically claims them, and initiates dispatch.
func (s *SchedulerService) Evaluate(ctx context.Context) (int, error) {
	due, err := s.campaignRepo.GetDueScheduledCampaigns(ctx, time.Now().UTC(), 20)
	if err != nil {
		return 0, fmt.Errorf("failed fetching due campaigns: %w", err)
	}

	launched := 0
	for _, camp := range due {
		claimed, err := s.campaignRepo.ClaimScheduledCampaign(ctx, camp.ID)
		if err != nil {
			log.Printf("Scheduler: error claiming campaign %s (%s): %v\n", camp.ID, camp.Title, err)
			continue
		}
		if !claimed {
			continue // Another node or process claimed it
		}

		launched++
		log.Printf("Scheduler: atomically claimed and launching campaign %s (%s)\n", camp.ID, camp.Title)

		go func(cid string) {
			if err := s.campaignSvc.LaunchCampaign(context.Background(), cid); err != nil {
				log.Printf("Scheduler: campaign %s execution finished with error: %v\n", cid, err)
			}
		}(camp.ID)
	}

	return launched, nil
}

// RecoverOrphaned finds campaigns left in 'running' state from previous process crashes and resumes them.
func (s *SchedulerService) RecoverOrphaned(ctx context.Context) (int, error) {
	orphaned, err := s.campaignRepo.GetOrphanedCampaigns(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed querying orphaned campaigns: %w", err)
	}

	recovered := 0
	for _, c := range orphaned {
		log.Printf("Scheduler: resuming orphaned campaign %s (%s)\n", c.ID, c.Title)
		recovered++
		go func(cid string) {
			_ = s.campaignSvc.LaunchCampaign(context.Background(), cid)
		}(c.ID)
	}

	return recovered, nil
}
