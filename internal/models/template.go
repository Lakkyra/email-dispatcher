package models

import (
	"encoding/json"
	"time"
)

// Template represents an email template supporting both HTML and plain-text alternatives.
type Template struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	SubjectTemplate string    `json:"subject_template"`
	BodyHTML        string    `json:"body_html"`
	BodyText        string    `json:"body_text"`
	Variables       []string  `json:"variables"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// VariablesJSON serializes the variables slice to JSON string.
func (t *Template) VariablesJSON() (string, error) {
	if t.Variables == nil {
		return "[]", nil
	}
	b, err := json.Marshal(t.Variables)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

// TemplateContext provides variables available to the template during execution.
type TemplateContext struct {
	Email      string                 `json:"email"`
	FirstName  string                 `json:"first_name"`
	LastName   string                 `json:"last_name"`
	FullName   string                 `json:"full_name"`
	Name       string                 `json:"name"` // Alias for FullName for backward compatibility with email.tmpl
	Attributes map[string]interface{} `json:"attributes"`
}

// NewTemplateContext constructs a TemplateContext from a Contact.
func NewTemplateContext(c Contact) TemplateContext {
	fullName := c.FullName()
	return TemplateContext{
		Email:      c.Email,
		FirstName:  c.FirstName,
		LastName:   c.LastName,
		FullName:   fullName,
		Name:       fullName,
		Attributes: c.Attributes,
	}
}
