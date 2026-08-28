package service

import (
	"bytes"
	"context"
	"fmt"
	htmltemplate "html/template"
	"io"
	"os"
	"strings"
	"sync"
	texttemplate "text/template"

	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
)

type compiledTemplate struct {
	subject *texttemplate.Template
	text    *texttemplate.Template
	html    *htmltemplate.Template
}

type TemplateService struct {
	repo  repository.TemplateRepository
	cache map[string]*compiledTemplate
	mu    sync.RWMutex
}

func NewTemplateService(repo repository.TemplateRepository) *TemplateService {
	return &TemplateService{
		repo:  repo,
		cache: make(map[string]*compiledTemplate),
	}
}

// Validate checks whether the subject, HTML, and text templates compile without syntax errors.
func (s *TemplateService) Validate(subject, htmlBody, textBody string) error {
	if strings.TrimSpace(subject) == "" {
		return fmt.Errorf("subject template cannot be empty")
	}

	// Test compile subject
	_, err := texttemplate.New("subject").Parse(subject)
	if err != nil {
		return fmt.Errorf("invalid subject template syntax: %w", err)
	}

	// Test compile text body
	_, err = texttemplate.New("text").Parse(textBody)
	if err != nil {
		return fmt.Errorf("invalid text body template syntax: %w", err)
	}

	// Test compile html body if provided
	if strings.TrimSpace(htmlBody) != "" {
		_, err = htmltemplate.New("html").Parse(htmlBody)
		if err != nil {
			return fmt.Errorf("invalid html body template syntax: %w", err)
		}
	}

	return nil
}

func (s *TemplateService) compile(t *models.Template) (*compiledTemplate, error) {
	subjTmpl, err := texttemplate.New("subject_" + t.ID).Parse(t.SubjectTemplate)
	if err != nil {
		return nil, fmt.Errorf("failed compiling subject template: %w", err)
	}

	textTmpl, err := texttemplate.New("text_" + t.ID).Parse(t.BodyText)
	if err != nil {
		return nil, fmt.Errorf("failed compiling text template: %w", err)
	}

	var htmlTmpl *htmltemplate.Template
	if strings.TrimSpace(t.BodyHTML) != "" {
		htmlTmpl, err = htmltemplate.New("html_" + t.ID).Parse(t.BodyHTML)
		if err != nil {
			return nil, fmt.Errorf("failed compiling html template: %w", err)
		}
	}

	return &compiledTemplate{
		subject: subjTmpl,
		text:    textTmpl,
		html:    htmlTmpl,
	}, nil
}

// CreateTemplate validates, stores, and caches a new template.
func (s *TemplateService) CreateTemplate(ctx context.Context, t *models.Template) error {
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("template name cannot be empty")
	}
	if err := s.Validate(t.SubjectTemplate, t.BodyHTML, t.BodyText); err != nil {
		return err
	}

	if err := s.repo.Create(ctx, t); err != nil {
		return err
	}

	compiled, err := s.compile(t)
	if err == nil {
		s.mu.Lock()
		s.cache[t.ID] = compiled
		s.mu.Unlock()
	}

	return nil
}

// GetTemplate fetches template by ID.
func (s *TemplateService) GetTemplate(ctx context.Context, id string) (*models.Template, error) {
	return s.repo.GetByID(ctx, id)
}

// GetTemplateByName fetches template by name.
func (s *TemplateService) GetTemplateByName(ctx context.Context, name string) (*models.Template, error) {
	return s.repo.GetByName(ctx, name)
}

// ListTemplates retrieves all available templates.
func (s *TemplateService) ListTemplates(ctx context.Context) ([]models.Template, error) {
	return s.repo.List(ctx)
}

// UpdateTemplate validates, updates, and refreshes the cache for a template.
func (s *TemplateService) UpdateTemplate(ctx context.Context, t *models.Template) error {
	if err := s.Validate(t.SubjectTemplate, t.BodyHTML, t.BodyText); err != nil {
		return err
	}

	if err := s.repo.Update(ctx, t); err != nil {
		return err
	}

	compiled, err := s.compile(t)
	if err == nil {
		s.mu.Lock()
		s.cache[t.ID] = compiled
		s.mu.Unlock()
	}

	return nil
}

// DeleteTemplate removes a template and evicts it from the in-memory cache.
func (s *TemplateService) DeleteTemplate(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	s.mu.Lock()
	delete(s.cache, id)
	s.mu.Unlock()

	return nil
}

// getOrLoadCompiled gets compiled template from memory cache, or compiles from repository on miss.
func (s *TemplateService) getOrLoadCompiled(ctx context.Context, templateID string) (*compiledTemplate, error) {
	s.mu.RLock()
	c, found := s.cache[templateID]
	s.mu.RUnlock()
	if found {
		return c, nil
	}

	// Cache miss: load from repo
	t, err := s.repo.GetByID(ctx, templateID)
	if err != nil {
		return nil, err
	}

	compiled, err := s.compile(t)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cache[templateID] = compiled
	s.mu.Unlock()

	return compiled, nil
}

// Render executes the pre-compiled subject, text, and html templates for a contact.
func (s *TemplateService) Render(ctx context.Context, templateID string, contact models.Contact) (subject, textBody, htmlBody string, err error) {
	compiled, err := s.getOrLoadCompiled(ctx, templateID)
	if err != nil {
		return "", "", "", err
	}

	data := models.NewTemplateContext(contact)

	// Render Subject
	var subjBuf bytes.Buffer
	if err := compiled.subject.Execute(&subjBuf, data); err != nil {
		return "", "", "", fmt.Errorf("error executing subject template: %w", err)
	}
	subject = subjBuf.String()

	// Render Text
	var textBuf bytes.Buffer
	if err := compiled.text.Execute(&textBuf, data); err != nil {
		return "", "", "", fmt.Errorf("error executing text template: %w", err)
	}
	textBody = textBuf.String()

	// Render HTML (if template exists)
	if compiled.html != nil {
		var htmlBuf bytes.Buffer
		if err := compiled.html.Execute(&htmlBuf, data); err != nil {
			return "", "", "", fmt.Errorf("error executing html template: %w", err)
		}
		htmlBody = htmlBuf.String()
	}

	return subject, textBody, htmlBody, nil
}

// RenderMIME executes templates and formats into an RFC 2046 multipart/alternative MIME message.
func (s *TemplateService) RenderMIME(ctx context.Context, templateID string, fromEmail string, contact models.Contact) ([]byte, error) {
	subject, textBody, htmlBody, err := s.Render(ctx, templateID, contact)
	if err != nil {
		return nil, err
	}

	return dispatcher.BuildMIMEMultipart(dispatcher.EmailMessage{
		From:     fromEmail,
		To:       contact.Email,
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	})
}

// RenderPreview compiles and executes a candidate template on the fly for previewing.
func (s *TemplateService) RenderPreview(t *models.Template, contact models.Contact) (subject, textBody, htmlBody string, err error) {
	compiled, err := s.compile(t)
	if err != nil {
		return "", "", "", err
	}

	data := models.NewTemplateContext(contact)

	var subjBuf bytes.Buffer
	if err := compiled.subject.Execute(&subjBuf, data); err != nil {
		return "", "", "", fmt.Errorf("subject error: %w", err)
	}

	var textBuf bytes.Buffer
	if err := compiled.text.Execute(&textBuf, data); err != nil {
		return "", "", "", fmt.Errorf("text error: %w", err)
	}

	if compiled.html != nil {
		var htmlBuf bytes.Buffer
		if err := compiled.html.Execute(&htmlBuf, data); err != nil {
			return "", "", "", fmt.Errorf("html error: %w", err)
		}
		htmlBody = htmlBuf.String()
	}

	return subjBuf.String(), textBuf.String(), htmlBody, nil
}

// EnsureDefaultTemplate seeds the initial template based on email.tmpl if database is empty.
func (s *TemplateService) EnsureDefaultTemplate(ctx context.Context, tmplFilePath string) error {
	defaultName := "Default Welcome Template"
	_, err := s.repo.GetByName(ctx, defaultName)
	if err == nil {
		return nil // Already exists
	}

	subject := "Hello, {{.Name}}"
	bodyText := "Hi {{.Name}},\n\nThanks,\nThe Campaign team.\n"
	bodyHTML := "<h2>Hi {{.Name}},</h2><p>Welcome to our campaign!</p><p>Thanks,<br><strong>The Campaign team</strong></p>"

	// Try reading custom email.tmpl if file exists
	if f, err := os.Open(tmplFilePath); err == nil {
		defer f.Close()
		content, _ := io.ReadAll(f)
		raw := string(content)
		if strings.Contains(raw, "Subject:") {
			lines := strings.Split(raw, "\n")
			var textLines []string
			for _, line := range lines {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "Subject:") {
					subject = strings.TrimSpace(strings.TrimPrefix(trimmed, "Subject:"))
				} else if !strings.HasPrefix(trimmed, "To:") {
					textLines = append(textLines, line)
				}
			}
			bodyText = strings.TrimSpace(strings.Join(textLines, "\n"))
		}
	}

	tmpl := &models.Template{
		Name:            defaultName,
		SubjectTemplate: subject,
		BodyText:        bodyText,
		BodyHTML:        bodyHTML,
		Variables:       []string{"Name", "Email", "FirstName", "LastName"},
	}

	return s.CreateTemplate(ctx, tmpl)
}
