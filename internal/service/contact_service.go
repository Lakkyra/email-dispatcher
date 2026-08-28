package service

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"

	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

var (
	ErrInvalidEmail = errors.New("invalid email address format")
	ErrEmptyEmail   = errors.New("email address cannot be empty")
)

type ImportResult struct {
	TotalRows int      `json:"total_rows"`
	Inserted  int      `json:"inserted"`
	Updated   int      `json:"updated"`
	Skipped   int      `json:"skipped"`
	Errors    []string `json:"errors,omitempty"`
}

type ContactService struct {
	repo repository.ContactRepository
}

func NewContactService(repo repository.ContactRepository) *ContactService {
	return &ContactService{repo: repo}
}

// ValidateEmail checks whether the email conforms to RFC 5322.
func (s *ContactService) ValidateEmail(email string) error {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return ErrEmptyEmail
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return ErrInvalidEmail
	}
	// Additional sanity checks
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || !strings.Contains(parts[1], ".") {
		return ErrInvalidEmail
	}
	return nil
}

// CreateContact validates and persists a new contact.
func (s *ContactService) CreateContact(ctx context.Context, contact *models.Contact) error {
	if err := s.ValidateEmail(contact.Email); err != nil {
		return fmt.Errorf("%w: %s", err, contact.Email)
	}
	return s.repo.Create(ctx, contact)
}

// ImportCSV parses a CSV stream and batch upserts contacts into the database.
func (s *ContactService) ImportCSV(ctx context.Context, r io.Reader) (ImportResult, error) {
	var result ImportResult
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true

	headers, err := reader.Read()
	if err != nil {
		return result, fmt.Errorf("failed to read CSV headers: %w", err)
	}

	nameCol := -1
	firstNameCol := -1
	lastNameCol := -1
	emailCol := -1

	for i, h := range headers {
		lower := strings.ToLower(strings.TrimSpace(h))
		switch lower {
		case "name", "full name", "fullname":
			nameCol = i
		case "first name", "firstname", "first":
			firstNameCol = i
		case "last name", "lastname", "last":
			lastNameCol = i
		case "email", "email address", "mail":
			emailCol = i
		}
	}

	// Fallback to default positional columns if not detected
	if emailCol == -1 {
		if len(headers) >= 2 {
			nameCol = 0
			emailCol = 1
		} else if len(headers) == 1 {
			emailCol = 0
		} else {
			return result, fmt.Errorf("csv must contain at least an email column")
		}
	}

	const batchSize = 250
	var batch []models.Contact

	flushBatch := func() error {
		if len(batch) == 0 {
			return nil
		}
		ins, upd, err := s.repo.BatchUpsert(ctx, batch)
		if err != nil {
			return fmt.Errorf("batch upsert failed: %w", err)
		}
		result.Inserted += ins
		result.Updated += upd
		batch = batch[:0]
		return nil
	}

	rowNum := 1
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNum++
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("row %d: CSV read error: %v", rowNum, err))
			result.Skipped++
			continue
		}

		result.TotalRows++

		if emailCol >= len(row) {
			result.Errors = append(result.Errors, fmt.Sprintf("row %d: missing email column", rowNum))
			result.Skipped++
			continue
		}

		email := strings.ToLower(strings.TrimSpace(row[emailCol]))
		if err := s.ValidateEmail(email); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("row %d: invalid email %q", rowNum, email))
			result.Skipped++
			continue
		}

		var firstName, lastName string
		if firstNameCol != -1 && firstNameCol < len(row) {
			firstName = strings.TrimSpace(row[firstNameCol])
		}
		if lastNameCol != -1 && lastNameCol < len(row) {
			lastName = strings.TrimSpace(row[lastNameCol])
		}

		if firstName == "" && lastName == "" && nameCol != -1 && nameCol < len(row) {
			fullName := strings.TrimSpace(row[nameCol])
			parts := strings.SplitN(fullName, " ", 2)
			firstName = parts[0]
			if len(parts) > 1 {
				lastName = parts[1]
			}
		}

		batch = append(batch, models.Contact{
			Email:      email,
			FirstName:  firstName,
			LastName:   lastName,
			Status:     models.StatusActive,
			Attributes: make(map[string]interface{}),
		})

		if len(batch) >= batchSize {
			if err := flushBatch(); err != nil {
				return result, err
			}
		}
	}

	if err := flushBatch(); err != nil {
		return result, err
	}

	return result, nil
}

// ListContacts retrieves filtered contacts with total count.
func (s *ContactService) ListContacts(ctx context.Context, filter models.ContactFilter) ([]models.Contact, int, error) {
	return s.repo.List(ctx, filter)
}

// GetContactByEmail fetches contact by email.
func (s *ContactService) GetContactByEmail(ctx context.Context, email string) (*models.Contact, error) {
	return s.repo.GetByEmail(ctx, email)
}

// TotalContacts returns total count of contacts.
func (s *ContactService) TotalContacts(ctx context.Context) (int, error) {
	return s.repo.Count(ctx)
}
