package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Lakkyra/email-dispatcher/internal/api"
	"github.com/Lakkyra/email-dispatcher/internal/database"
	"github.com/Lakkyra/email-dispatcher/internal/dispatcher"
	"github.com/Lakkyra/email-dispatcher/internal/models"
	"github.com/Lakkyra/email-dispatcher/internal/repository"
	"github.com/Lakkyra/email-dispatcher/internal/service"
)

//go:embed all:frontend/out
var frontendEmbedFS embed.FS

type Recipient struct {
	ID    string
	Name  string
	Email string
}

func initLogger() {
	level := slog.LevelInfo
	if lvl := os.Getenv("LOG_LEVEL"); lvl != "" {
		switch strings.ToLower(lvl) {
		case "debug":
			level = slog.LevelDebug
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		}
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}

	var handler slog.Handler
	if strings.ToLower(os.Getenv("LOG_FORMAT")) == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	slog.SetDefault(slog.New(handler))
}

func main() {
	initLogger()
	ctx := context.Background()

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "dispatcher.db"
	}
	smtpHost := os.Getenv("SMTP_HOST")
	if smtpHost == "" {
		smtpHost = "localhost"
	}
	smtpPort := os.Getenv("SMTP_PORT")
	if smtpPort == "" {
		smtpPort = "1025"
	}
	senderEmail := os.Getenv("SENDER_EMAIL")
	if senderEmail == "" {
		senderEmail = "abhinavnarayandev@gmail.com"
	}

	// 1. Initialize SQLite database
	db, err := database.Open(database.Config{
		Path: dbPath,
	})
	if err != nil {
		slog.Error("Failed to initialize database", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	// 2. Run schema migrations
	if err := database.Migrate(db); err != nil {
		slog.Error("Database migration failed", slog.Any("error", err))
		os.Exit(1)
	}

	contactRepo := repository.NewSQLiteContactRepo(db)
	contactSvc := service.NewContactService(contactRepo)

	segmentRepo := repository.NewSQLiteSegmentRepo(db)
	segmentSvc := service.NewSegmentService(db, segmentRepo, contactRepo)

	templateRepo := repository.NewSQLiteTemplateRepo(db)
	templateSvc := service.NewTemplateService(templateRepo)

	logRepo := repository.NewSQLiteDispatchLogRepo(db)
	campaignRepo := repository.NewSQLiteCampaignRepo(db)

	// 3. Configure worker resilience dependencies
	rateLimiter := dispatcher.NewRateLimiter(20)
	defer rateLimiter.Stop()
	circuitBreaker := dispatcher.NewCircuitBreaker(5, 10*time.Second)

	campaignSvc := service.NewCampaignService(
		campaignRepo,
		segmentSvc,
		templateSvc,
		contactRepo,
		logRepo,
		rateLimiter,
		circuitBreaker,
		service.CampaignConfig{
			SMTPHost:    smtpHost,
			SMTPPort:    smtpPort,
			SenderEmail: senderEmail,
			WorkerCount: 5,
		},
	)

	// 4. Background campaign scheduler
	scheduler := service.NewSchedulerService(campaignRepo, campaignSvc, 15*time.Second)
	if err := scheduler.Start(ctx); err != nil {
		slog.Warn("Failed starting background scheduler", slog.Any("error", err))
	}
	defer scheduler.Stop()

	globalWorkerDeps = &WorkerDependencies{
		RateLimiter:    rateLimiter,
		CircuitBreaker: circuitBreaker,
		LogRepo:        logRepo,
		ContactRepo:    contactRepo,
		SMTPHost:       smtpHost,
		SMTPPort:       smtpPort,
		SenderEmail:    senderEmail,
	}

	// 4. Ensure default segments and templates exist
	if err := segmentSvc.EnsureDefaultSegments(ctx); err != nil {
		slog.Error("Failed ensuring default segments", slog.Any("error", err))
		os.Exit(1)
	}

	if err := templateSvc.EnsureDefaultTemplate(ctx, "./email.tmpl"); err != nil {
		slog.Error("Failed ensuring default template", slog.Any("error", err))
		os.Exit(1)
	}

	defTmpl, err := templateSvc.GetTemplateByName(ctx, "Default Welcome Template")
	if err == nil {
		defaultTemplateID = defTmpl.ID
		globalTemplateSvc = templateSvc
	}

	// 5. Auto-seed contacts from emails.csv if database is currently empty
	if err := seedContactsFromCSV(ctx, contactSvc, "./emails.csv"); err != nil {
		slog.Error("Failed to seed contacts from CSV", slog.Any("error", err))
		os.Exit(1)
	}

	// 6. Initialize & Start HTTP REST API Server
	apiRouter := api.NewRouter()
	apiHandlers := api.NewHandlers(
		contactRepo,
		contactSvc,
		segmentRepo,
		segmentSvc,
		templateRepo,
		templateSvc,
		campaignRepo,
		campaignSvc,
		logRepo,
		circuitBreaker,
		scheduler,
	)
	apiHandlers.RegisterRoutes(apiRouter)

	// Mount embedded Next.js static export
	if staticFS, err := fs.Sub(frontendEmbedFS, "frontend/out"); err == nil {
		apiRouter.MountStaticFS(staticFS)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	apiServer := api.NewServer(":"+port, apiRouter)
	go func() {
		slog.Info("Email Dispatcher HTTP server listening",
			slog.String("port", port),
			slog.String("url", "http://localhost:"+port),
			slog.String("dev_url", "http://localhost:3000"),
		)
		if err := apiServer.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server failed", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	// 7. Stream active recipients from DB into worker channel
	recipientChannel := make(chan Recipient, 50)

	go func() {
		if err := loadRecipientsFromDB(ctx, contactRepo, recipientChannel); err != nil {
			slog.Warn("Error loading recipients from database", slog.Any("error", err))
		}
	}()

	// 6. Worker pool for sending emails
	var wg sync.WaitGroup
	workerCount := 5
	for i := 1; i <= workerCount; i++ {
		wg.Add(1)
		go emailWorker(i, recipientChannel, &wg)
	}

	wg.Wait()
	slog.Info("Initial recipient queue drained. HTTP Server and background scheduler active.")

	// Keep server running until shutdown signal
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	slog.Info("Shutting down gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = apiServer.Shutdown(shutdownCtx)
}

var (
	globalTemplateSvc *service.TemplateService
	defaultTemplateID string
)

func executeTemplate(r Recipient) (string, error) {
	if globalTemplateSvc != nil && defaultTemplateID != "" {
		contact := models.Contact{
			Email:     r.Email,
			FirstName: r.Name,
		}
		rawMIME, err := globalTemplateSvc.RenderMIME(context.Background(), defaultTemplateID, "abhinavnarayandev@gmail.com", contact)
		if err == nil {
			return string(rawMIME), nil
		}
	}

	// Fallback to legacy file parse if service not yet initialized
	t, err := template.ParseFiles("email.tmpl")
	if err != nil {
		return "", err
	}

	var tpl bytes.Buffer
	err = t.Execute(&tpl, r)
	if err != nil {
		return "", err
	}
	return tpl.String(), nil
}
