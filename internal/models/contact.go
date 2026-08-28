package models

import (
	"encoding/json"
	"time"
)

// ContactStatus defines valid states for a contact.
type ContactStatus string

const (
	StatusActive       ContactStatus = "active"
	StatusUnsubscribed ContactStatus = "unsubscribed"
	StatusBounced      ContactStatus = "bounced"
)

// Contact represents an email recipient entity.
type Contact struct {
	ID         string                 `json:"id"`
	Email      string                 `json:"email"`
	FirstName  string                 `json:"first_name"`
	LastName   string                 `json:"last_name"`
	Attributes map[string]interface{} `json:"attributes"`
	Status     ContactStatus          `json:"status"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

// FullName returns the combined first and last name, or just first name if last is empty.
func (c *Contact) FullName() string {
	if c.LastName == "" {
		return c.FirstName
	}
	if c.FirstName == "" {
		return c.LastName
	}
	return c.FirstName + " " + c.LastName
}

// AttributesJSON returns serialized JSON for database storage.
func (c *Contact) AttributesJSON() (string, error) {
	if c.Attributes == nil {
		return "{}", nil
	}
	b, err := json.Marshal(c.Attributes)
	if err != nil {
		return "{}", err
	}
	return string(b), nil
}

// ContactFilter specifies query filtering options for contacts.
type ContactFilter struct {
	Status ContactStatus `json:"status,omitempty"`
	Search string        `json:"search,omitempty"`
	Limit  int           `json:"limit,omitempty"`
	Offset int           `json:"offset,omitempty"`
}
