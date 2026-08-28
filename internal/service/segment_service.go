package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

type SegmentService struct {
	segmentRepo repository.SegmentRepository
	contactRepo repository.ContactRepository
	db          *sql.DB
}

func NewSegmentService(db *sql.DB, segmentRepo repository.SegmentRepository, contactRepo repository.ContactRepository) *SegmentService {
	return &SegmentService{
		db:          db,
		segmentRepo: segmentRepo,
		contactRepo: contactRepo,
	}
}

// CreateSegment creates a new segment after validating its rules.
func (s *SegmentService) CreateSegment(ctx context.Context, seg *models.Segment) error {
	if strings.TrimSpace(seg.Name) == "" {
		return fmt.Errorf("segment name cannot be empty")
	}
	if seg.Type == "" {
		seg.Type = models.SegmentTypeStatic
	}
	return s.segmentRepo.Create(ctx, seg)
}

// GetSegment fetches a segment by its ID.
func (s *SegmentService) GetSegment(ctx context.Context, id string) (*models.Segment, error) {
	return s.segmentRepo.GetByID(ctx, id)
}

// GetSegmentByName fetches a segment by its unique name.
func (s *SegmentService) GetSegmentByName(ctx context.Context, name string) (*models.Segment, error) {
	return s.segmentRepo.GetByName(ctx, name)
}

// ListSegments returns all configured segments.
func (s *SegmentService) ListSegments(ctx context.Context) ([]models.Segment, error) {
	return s.segmentRepo.List(ctx)
}

// DeleteSegment removes a segment by ID.
func (s *SegmentService) DeleteSegment(ctx context.Context, id string) error {
	return s.segmentRepo.Delete(ctx, id)
}

// AddContactsToSegment adds contact IDs to a static segment.
func (s *SegmentService) AddContactsToSegment(ctx context.Context, segmentID string, contactIDs []string) error {
	seg, err := s.segmentRepo.GetByID(ctx, segmentID)
	if err != nil {
		return err
	}
	if seg.Type != models.SegmentTypeStatic {
		return fmt.Errorf("cannot manually add contacts to a dynamic segment")
	}
	return s.segmentRepo.AddContacts(ctx, segmentID, contactIDs)
}

// RemoveContactsFromSegment removes contact IDs from a static segment.
func (s *SegmentService) RemoveContactsFromSegment(ctx context.Context, segmentID string, contactIDs []string) error {
	return s.segmentRepo.RemoveContacts(ctx, segmentID, contactIDs)
}

// buildDynamicWhereClause constructs safe parameterized WHERE clauses for dynamic segments.
func (s *SegmentService) buildDynamicWhereClause(rules []models.FilterRule) (string, []interface{}, error) {
	// Always require active status by default
	whereParts := []string{"status = 'active'"}
	var args []interface{}

	for _, r := range rules {
		field := strings.TrimSpace(r.Field)
		val := strings.TrimSpace(r.Value)
		if field == "" {
			continue
		}

		var sqlField string
		isJSON := false

		switch strings.ToLower(field) {
		case "email":
			sqlField = "LOWER(email)"
		case "first_name":
			sqlField = "LOWER(first_name)"
		case "last_name":
			sqlField = "LOWER(last_name)"
		case "status":
			sqlField = "status"
		default:
			if strings.HasPrefix(field, "attributes.") {
				attrKey := strings.TrimPrefix(field, "attributes.")
				sqlField = fmt.Sprintf("LOWER(json_extract(attributes, '$.%s'))", attrKey)
				isJSON = true
			} else {
				return "", nil, fmt.Errorf("unsupported filter field: %s", field)
			}
		}

		lowerVal := strings.ToLower(val)
		switch r.Operator {
		case models.OpEquals:
			if isJSON {
				whereParts = append(whereParts, fmt.Sprintf("%s = ?", sqlField))
				args = append(args, lowerVal)
			} else {
				whereParts = append(whereParts, fmt.Sprintf("%s = ?", sqlField))
				args = append(args, lowerVal)
			}
		case models.OpNotEquals:
			whereParts = append(whereParts, fmt.Sprintf("(%s IS NULL OR %s != ?)", sqlField, sqlField))
			args = append(args, lowerVal)
		case models.OpContains:
			whereParts = append(whereParts, fmt.Sprintf("%s LIKE ?", sqlField))
			args = append(args, "%"+lowerVal+"%")
		case models.OpStartsWith:
			whereParts = append(whereParts, fmt.Sprintf("%s LIKE ?", sqlField))
			args = append(args, lowerVal+"%")
		case models.OpEndsWith:
			whereParts = append(whereParts, fmt.Sprintf("%s LIKE ?", sqlField))
			args = append(args, "%"+lowerVal)
		default:
			return "", nil, fmt.Errorf("unsupported filter operator: %s", r.Operator)
		}
	}

	return "WHERE " + strings.Join(whereParts, " AND "), args, nil
}

// GetSegmentMembers returns matching active contacts for both static and dynamic segments.
func (s *SegmentService) GetSegmentMembers(ctx context.Context, segmentID string, limit, offset int) ([]models.Contact, int, error) {
	seg, err := s.segmentRepo.GetByID(ctx, segmentID)
	if err != nil {
		return nil, 0, err
	}

	if seg.Type == models.SegmentTypeStatic {
		return s.segmentRepo.GetStaticContacts(ctx, segmentID, limit, offset)
	}

	// Dynamic segment
	whereSQL, args, err := s.buildDynamicWhereClause(seg.FilterRules)
	if err != nil {
		return nil, 0, err
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM contacts %s", whereSQL)
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed counting dynamic segment members: %w", err)
	}

	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, email, first_name, last_name, attributes, status, created_at, updated_at
		FROM contacts
		%s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed querying dynamic segment members: %w", err)
	}
	defer rows.Close()

	var contacts []models.Contact
	for rows.Next() {
		var c models.Contact
		var attrStr, statusStr string
		err := rows.Scan(
			&c.ID, &c.Email, &c.FirstName, &c.LastName, &attrStr, &statusStr, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed scanning dynamic member: %w", err)
		}
		c.Status = models.ContactStatus(statusStr)
		if err := json.Unmarshal([]byte(attrStr), &c.Attributes); err != nil {
			c.Attributes = make(map[string]interface{})
		}
		contacts = append(contacts, c)
	}

	return contacts, total, nil
}

// CountSegmentMembers calculates the total number of members in a segment for preview.
func (s *SegmentService) CountSegmentMembers(ctx context.Context, segmentID string) (int, error) {
	_, total, err := s.GetSegmentMembers(ctx, segmentID, 1, 0)
	return total, err
}

// EnsureDefaultSegments seeds standard default segments if they do not exist.
func (s *SegmentService) EnsureDefaultSegments(ctx context.Context) error {
	defaultName := "All Active Contacts"
	_, err := s.segmentRepo.GetByName(ctx, defaultName)
	if err == nil {
		return nil // Already exists
	}

	defaultSegment := &models.Segment{
		Name:        defaultName,
		Description: "All contacts with active subscription status",
		Type:        models.SegmentTypeDynamic,
		FilterRules: []models.FilterRule{
			{
				Field:    "status",
				Operator: models.OpEquals,
				Value:    "active",
			},
		},
	}

	return s.segmentRepo.Create(ctx, defaultSegment)
}
