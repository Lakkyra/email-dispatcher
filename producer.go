package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

// seedContactsFromCSV imports contacts from a CSV file if database is empty.
func seedContactsFromCSV(ctx context.Context, contactSvc *service.ContactService, filePath string) error {
	total, err := contactSvc.TotalContacts(ctx)
	if err != nil {
		return fmt.Errorf("failed to count existing contacts: %w", err)
	}

	if total > 0 {
		fmt.Printf("Database already contains %d contacts; skipping initial CSV seed.\n", total)
		return nil
	}

	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open CSV file %s: %w", filePath, err)
	}
	defer f.Close()

	fmt.Printf("Database is empty. Importing initial contacts from %s...\n", filePath)
	res, err := contactSvc.ImportCSV(ctx, f)
	if err != nil {
		return fmt.Errorf("failed to import CSV contacts: %w", err)
	}

	fmt.Printf("Initial seed complete: %d inserted, %d updated, %d skipped.\n", res.Inserted, res.Updated, res.Skipped)
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			log.Printf("Import warning: %s\n", e)
		}
	}
	return nil
}

// loadRecipientsFromDB reads active contacts from database and streams them into the recipient channel.
func loadRecipientsFromDB(ctx context.Context, repo repository.ContactRepository, ch chan<- Recipient) error {
	defer close(ch)

	offset := 0
	limit := 100

	for {
		contacts, total, err := repo.List(ctx, models.ContactFilter{
			Status: models.StatusActive,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			return fmt.Errorf("failed to fetch contacts from DB: %w", err)
		}

		if len(contacts) == 0 {
			break
		}

		for _, c := range contacts {
			ch <- Recipient{
				ID:    c.ID,
				Name:  c.FullName(),
				Email: c.Email,
			}
		}

		offset += len(contacts)
		if offset >= total {
			break
		}
	}

	return nil
}

// loadRecipientsFromSegment reads active contacts matching a segment and streams them into the channel.
func loadRecipientsFromSegment(ctx context.Context, segmentSvc *service.SegmentService, segmentID string, ch chan<- Recipient) error {
	defer close(ch)

	offset := 0
	limit := 100

	for {
		members, total, err := segmentSvc.GetSegmentMembers(ctx, segmentID, limit, offset)
		if err != nil {
			return fmt.Errorf("failed fetching segment members: %w", err)
		}

		if len(members) == 0 {
			break
		}

		for _, c := range members {
			ch <- Recipient{
				ID:    c.ID,
				Name:  c.FullName(),
				Email: c.Email,
			}
		}

		offset += len(members)
		if offset >= total {
			break
		}
	}

	return nil
}
