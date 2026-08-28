package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"sync"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

type WorkerDependencies struct {
	RateLimiter    *dispatcher.RateLimiter
	CircuitBreaker *dispatcher.CircuitBreaker
	LogRepo        repository.DispatchLogRepository
	ContactRepo    repository.ContactRepository
	SMTPHost       string
	SMTPPort       string
	SenderEmail    string
}

var globalWorkerDeps *WorkerDependencies

func emailWorker(id int, ch chan Recipient, wg *sync.WaitGroup) {
	defer wg.Done()
	ctx := context.Background()

	for recipient := range ch {
		smtpHost := "localhost"
		smtpPort := "1025"
		senderEmail := "abhinavnarayandev@gmail.com"

		var rl *dispatcher.RateLimiter
		var cb *dispatcher.CircuitBreaker
		var logRepo repository.DispatchLogRepository
		var contactRepo repository.ContactRepository

		if globalWorkerDeps != nil {
			if globalWorkerDeps.SMTPHost != "" {
				smtpHost = globalWorkerDeps.SMTPHost
			}
			if globalWorkerDeps.SMTPPort != "" {
				smtpPort = globalWorkerDeps.SMTPPort
			}
			if globalWorkerDeps.SenderEmail != "" {
				senderEmail = globalWorkerDeps.SenderEmail
			}
			rl = globalWorkerDeps.RateLimiter
			cb = globalWorkerDeps.CircuitBreaker
			logRepo = globalWorkerDeps.LogRepo
			contactRepo = globalWorkerDeps.ContactRepo
		}

		contactID := recipient.ID
		if contactID == "" && contactRepo != nil {
			if c, errFind := contactRepo.GetByEmail(ctx, recipient.Email); errFind == nil {
				contactID = c.ID
			} else {
				newC := &models.Contact{Email: recipient.Email, FirstName: recipient.Name}
				if errCreate := contactRepo.Create(ctx, newC); errCreate == nil {
					contactID = newC.ID
				}
			}
		}

		// 1. Circuit Breaker Check
		if cb != nil && !cb.Allow() {
			slog.Warn("Circuit breaker is OPEN. Deferring dispatch",
				slog.Int("worker_id", id),
				slog.String("recipient", recipient.Email),
			)
			if logRepo != nil && contactID != "" {
				retryTime := time.Now().UTC().Add(dispatcher.ComputeBackoff(1))
				_ = logRepo.Create(ctx, &models.DispatchLog{
					ContactID:   contactID,
					Status:      models.DispatchStatusRetrying,
					Attempts:    1,
					LastError:   "circuit breaker open: mail server unreachable",
					NextRetryAt: &retryTime,
				})
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}

		// 2. Rate Limiting
		if rl != nil {
			_ = rl.Wait(ctx)
		}

		// 3. Render Message
		msg, err := executeTemplate(recipient)
		if err != nil {
			slog.Error("Error parsing template for recipient",
				slog.Int("worker_id", id),
				slog.String("recipient", recipient.Email),
				slog.Any("error", err),
			)
			if logRepo != nil && contactID != "" {
				_ = logRepo.Create(ctx, &models.DispatchLog{
					ContactID: contactID,
					Status:    models.DispatchStatusFailed,
					Attempts:  1,
					LastError: fmt.Sprintf("template render error: %v", err),
				})
			}
			continue
		}

		slog.Info("Dispatching email",
			slog.Int("worker_id", id),
			slog.String("recipient", recipient.Email),
		)

		// 4. Send Email via SMTP
		err = smtp.SendMail(smtpHost+":"+smtpPort, nil, senderEmail, []string{recipient.Email}, []byte(msg))

		now := time.Now().UTC()

		if err != nil {
			// Record failure on circuit breaker
			if cb != nil {
				cb.RecordFailure()
			}

			classification := dispatcher.ClassifySMTPError(err)
			slog.Warn("Failed sending email",
				slog.Int("worker_id", id),
				slog.String("recipient", recipient.Email),
				slog.String("classification", string(classification)),
				slog.Any("error", err),
			)

			if classification == dispatcher.ErrorPermanent {
				// Permanent bounce: update contact status and record failure
				if contactRepo != nil && contactID != "" {
					_ = contactRepo.UpdateStatus(ctx, contactID, models.StatusBounced)
				}
				if logRepo != nil && contactID != "" {
					_ = logRepo.Create(ctx, &models.DispatchLog{
						ContactID: contactID,
						Status:    models.DispatchStatusFailed,
						Attempts:  1,
						LastError: fmt.Sprintf("permanent bounce: %v", err),
					})
				}
			} else {
				// Transient error: schedule retry with backoff
				if logRepo != nil && contactID != "" {
					retryTime := now.Add(dispatcher.ComputeBackoff(1))
					_ = logRepo.Create(ctx, &models.DispatchLog{
						ContactID:   contactID,
						Status:      models.DispatchStatusRetrying,
						Attempts:    1,
						LastError:   err.Error(),
						NextRetryAt: &retryTime,
					})
				}
			}
			continue
		}

		// Success!
		if cb != nil {
			cb.RecordSuccess()
		}
		if logRepo != nil && contactID != "" {
			_ = logRepo.Create(ctx, &models.DispatchLog{
				ContactID: contactID,
				Status:    models.DispatchStatusSent,
				Attempts:  1,
				SentAt:    &now,
			})
		}
		slog.Info("Email delivered successfully",
			slog.Int("worker_id", id),
			slog.String("recipient", recipient.Email),
		)
	}
}
