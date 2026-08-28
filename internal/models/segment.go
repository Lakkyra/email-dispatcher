package models

import (
	"encoding/json"
	"time"
)

// SegmentType defines whether membership is explicitly defined or dynamically evaluated.
type SegmentType string

const (
	SegmentTypeStatic  SegmentType = "static"
	SegmentTypeDynamic SegmentType = "dynamic"
)

// FilterOperator defines comparison logic for dynamic rules.
type FilterOperator string

const (
	OpEquals     FilterOperator = "equals"
	OpNotEquals  FilterOperator = "not_equals"
	OpContains   FilterOperator = "contains"
	OpStartsWith FilterOperator = "starts_with"
	OpEndsWith   FilterOperator = "ends_with"
)

// FilterRule defines a single condition for dynamic segment matching.
type FilterRule struct {
	Field    string         `json:"field"`    // e.g. "email", "status", "first_name", "last_name", or "attributes.key"
	Operator FilterOperator `json:"operator"` // equals, contains, etc.
	Value    string         `json:"value"`
}

// Segment represents a targeted group of contacts.
type Segment struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Type        SegmentType   `json:"type"`
	FilterRules []FilterRule  `json:"filter_rules"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// FilterRulesJSON serializes rules to JSON string for SQLite storage.
func (s *Segment) FilterRulesJSON() (string, error) {
	if s.FilterRules == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s.FilterRules)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}
