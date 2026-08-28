# Email Dispatcher — Step-by-Step Implementation Phases

This document provides an actionable, phase-by-phase execution roadmap for implementing all items defined in [todo.md](file:///c:/dev/email-dispatcher/todo.md) according to the architecture laid out in [plan.md](file:///c:/dev/email-dispatcher/plan.md).

Each phase is designed to be self-contained, incrementally testable, and backwards-compatible with the existing Go code and Mailpit setup.

---

## Roadmap Overview & Dependency Matrix

```mermaid
graph TD
    P1["Phase 1: Database & Contacts<br>(todo.md #1)"] --> P2["Phase 2: Contact Segments<br>(todo.md #2)"]
    P1 --> P3["Phase 3: Templating Engine<br>(todo.md #5)"]
    P1 --> P4["Phase 4: Resilient Dispatch & Retry<br>(todo.md #4)"]
    P2 & P3 & P4 --> P5["Phase 5: Multi-Campaign Engine<br>(todo.md #3)"]
    P5 --> P6["Phase 6: Campaign Scheduler<br>(todo.md #6)"]
    P5 & P6 --> P7["Phase 7: REST API & Frontend UI<br>(todo.md #7)"]
    P7 --> P8["Phase 8: End-to-End Hardening & Deployment"]
```

---

## Phase 1: Database Foundation & Contact Management

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `1. store the contact list into database`

### 1.1 Goal
Replace the static CSV reading in [producer.go](file:///c:/dev/email-dispatcher/producer.go) with a persistent database storage layer (SQLite), supporting contact creation, deduplication, CSV importing, status tracking, and repository queries.

### 1.2 Tasks & Implementation Steps
1. **Initialize Database Module**:
   - Add SQLite driver dependency (`modernc.org/sqlite` for pure Go without CGO requirements).
   - Create database connection manager in `internal/database/db.go` with connection pooling (`SetMaxOpenConns(1)` for SQLite write safety).
   - Implement automatic schema migration runner in `internal/database/migrations.go`.
2. **Implement Contact Domain Models**:
   - Create `internal/models/contact.go` defining `Contact`, `ContactStatus` (`active`, `unsubscribed`, `bounced`), and custom attributes (JSON map).
3. **Build Contact Repository**:
   - Create `internal/repository/contact_repo.go` with methods:
     - `Create(contact *Contact) error`
     - `GetByID(id string) (*Contact, error)`
     - `GetByEmail(email string) (*Contact, error)`
     - `List(filter ContactFilter) ([]Contact, int, error)` (with pagination)
     - `UpdateStatus(id string, status ContactStatus) error`
     - `BatchUpsert(contacts []Contact) (inserted int, updated int, err error)`
4. **Implement CSV Ingestion Service**:
   - Create `internal/service/contact_service.go` containing `ImportCSV(reader io.Reader) (ImportResult, error)`.
   - Validate RFC 5322 email syntax and sanitize names.
   - Batch insert records into database.
5. **Seed Existing Data**:
   - Create a CLI command or migration step that seeds existing [emails.csv](file:///c:/dev/email-dispatcher/emails.csv) into the `contacts` table on first run.

### 1.3 Files Created / Modified
- `internal/database/db.go` *(NEW)*
- `internal/database/migrations.go` *(NEW)*
- `internal/models/contact.go` *(NEW)*
- `internal/repository/contact_repo.go` *(NEW)*
- `internal/service/contact_service.go` *(NEW)*
- `producer.go` *(Refactored to read from DB repository instead of raw CSV)*

### 1.4 Verification & Acceptance Criteria
- [ ] Database file `dispatcher.db` is created automatically on launch.
- [ ] Running the import against [emails.csv](file:///c:/dev/email-dispatcher/emails.csv) inserts 8 contacts without duplicates.
- [ ] Re-running import handles existing emails gracefully via upsert without primary key errors.
- [ ] Invalid email entries in CSV are flagged in the import error report.

---

## Phase 2: Contact Segmentation & Filtering

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `2. add segments`

### 2.1 Goal
Allow grouping contacts into targeted segments so campaigns can dispatch to specific audiences rather than the entire contact database.

### 2.2 Tasks & Implementation Steps
1. **Define Segment Models**:
   - Create `internal/models/segment.go` supporting:
     - `SegmentType`: `static` (manual member list) or `dynamic` (rule-based filter).
     - `FilterRule`: field, operator (`equals`, `contains`, `in`, `starts_with`), value.
2. **Build Segment Repository**:
   - Create `internal/repository/segment_repo.go`:
     - CRUD for segments (`Create`, `GetByID`, `List`, `Delete`).
     - Static segment membership: `AddContactsToSegment`, `RemoveContactsFromSegment`, `GetSegmentContacts(segmentID string)`.
3. **Build Dynamic Filter Evaluation Engine**:
   - Create `internal/service/segment_service.go`:
     - Translates segment filter rules into parameterized SQL queries against `contacts` table (e.g., `WHERE status = 'active' AND attributes->>'tag' = 'vip'`).
     - Implements `CountMembers(segmentID string) (int, error)` to give instant audience size estimates.
     - Implements `GetMembers(segmentID string, limit, offset int) ([]Contact, error)`.
4. **Seed Default Segments**:
   - Auto-create default segment: `"All Active Contacts"` (`type = 'dynamic'`, rule: `status = 'active'`).

### 2.3 Files Created / Modified
- `internal/models/segment.go` *(NEW)*
- `internal/repository/segment_repo.go` *(NEW)*
- `internal/service/segment_service.go` *(NEW)*

### 2.4 Verification & Acceptance Criteria
- [ ] Can create a static segment and assign a subset of contacts to it.
- [ ] Can create a dynamic segment (e.g., contacts with specific domain `@example.com`).
- [ ] `GetMembers()` returns only the matched contacts for each segment type.
- [ ] Audience count preview matches the actual number of evaluated contacts.

---

## Phase 3: Dynamic Email Templating & MIME Engine

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `5. Customise Email template`

### 3.1 Goal
Upgrade the template engine from repetitive disk reads of a plain text file ([email.tmpl](file:///c:/dev/email-dispatcher/email.tmpl)) into a high-performance in-memory cached template engine producing standard multipart MIME emails (HTML + Plain Text).

### 3.2 Tasks & Implementation Steps
1. **Define Template Models**:
   - Create `internal/models/template.go`:
     - Fields: `ID`, `Name`, `SubjectTemplate`, `BodyHTML`, `BodyText`, `Variables` (JSON list).
2. **Build Template Repository**:
   - Create `internal/repository/template_repo.go`:
     - CRUD operations for templates with unique name constraints.
3. **Implement MIME Builder**:
   - Create `internal/dispatcher/mime_builder.go`:
     - Formats compliant RFC 2046 `multipart/alternative` email messages.
     - Sets necessary headers: `From`, `To`, `Subject`, `MIME-Version`, `Content-Type`.
     - Encodes UTF-8 characters safely.
4. **Implement Template Cache & Rendering Engine**:
   - Create `internal/service/template_service.go`:
     - Thread-safe in-memory cache using `sync.RWMutex`.
     - Parses both `html/template` and `text/template` on save, preventing invalid syntax from ever reaching the database.
     - Implements `Render(templateID string, contact Contact) (subject, htmlBody, textBody string, err error)`.
     - Supports fallback defaults (e.g. `{{if .FirstName}}{{.FirstName}}{{else}}there{{end}}`).
5. **Migrate Existing Template**:
   - Migrate [email.tmpl](file:///c:/dev/email-dispatcher/email.tmpl) into the database as the `"Default Welcome Template"`.

### 3.3 Files Created / Modified
- `internal/models/template.go` *(NEW)*
- `internal/repository/template_repo.go` *(NEW)*
- `internal/service/template_service.go` *(NEW)*
- `internal/dispatcher/mime_builder.go` *(NEW)*
- `main.go` *(Refactor `executeTemplate` to use the cached template service)*

### 3.4 Verification & Acceptance Criteria
- [ ] Email output contains valid `multipart/alternative` boundaries viewable in Mailpit (`http://localhost:8025`).
- [ ] Both HTML formatting and text fallback display properly in the email preview.
- [ ] Variable tags like `{{.FirstName}}` correctly interpolate contact values.
- [ ] Template validation rejects syntax errors upon creation with an informative error message.

---

## Phase 4: Resilient Dispatch Engine & Failure Recovery

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `4. Handle email fail`

### 4.1 Goal
Eliminate the crash-inducing `log.Fatal(err)` in [consumer.go:32](file:///c:/dev/email-dispatcher/consumer.go#L32), classify SMTP errors (transient vs. permanent), implement exponential backoff retries, and introduce a Dead Letter Queue (DLQ) with a circuit breaker.

### 4.2 Tasks & Implementation Steps
1. **Define Dispatch Log & DLQ Models**:
   - Create `internal/models/dispatch_log.go`:
     - `Status`: `queued`, `sending`, `sent`, `failed`, `retrying`.
     - `Attempts`, `LastError`, `NextRetryAt`, `SentAt`.
2. **Build Dispatch Log Repository**:
   - Create `internal/repository/log_repo.go`:
     - `RecordAttempt(log *DispatchLog) error`
     - `GetRetryableLogs(dueBefore time.Time) ([]DispatchLog, error)`
     - `GetFailedByCampaign(campaignID string) ([]DispatchLog, error)`
3. **Implement SMTP Error Classifier**:
   - Create `internal/dispatcher/error_classifier.go`:
     - Parses SMTP return codes and error messages.
     - **Permanent (Hard Bounce)**: 550, 551, 553, 554, syntax error -> mark as `failed`, mark contact as `bounced`.
     - **Transient (Soft Bounce)**: 421, 450, 451, 452, dial timeout, connection reset -> mark as `retrying`.
4. **Implement Exponential Backoff & Retry Worker**:
   - Create `internal/dispatcher/retry.go`:
     - Computes retry delay: $t = 15\text{s} \times 2^{\text{attempt}} + \text{jitter}$ (Max 3 attempts).
     - Background retry evaluator polls due retries and re-enqueues them to the worker pool.
5. **Implement Circuit Breaker & Rate Limiter**:
   - Create `internal/dispatcher/ratelimiter.go`:
     - Token bucket rate limiter limiting throughput to configurable emails per second (e.g. 20/sec).
   - Create `internal/dispatcher/circuit_breaker.go`:
     - Pauses dispatch if 5 consecutive TCP dial failures occur (protecting against Mailpit/SMTP server downtime).

### 4.3 Files Created / Modified
- `internal/models/dispatch_log.go` *(NEW)*
- `internal/repository/log_repo.go` *(NEW)*
- `internal/dispatcher/error_classifier.go` *(NEW)*
- `internal/dispatcher/retry.go` *(NEW)*
- `internal/dispatcher/ratelimiter.go` *(NEW)*
- `internal/dispatcher/circuit_breaker.go` *(NEW)*
- `consumer.go` *(Refactor `emailWorker` to use error classification, rate limiting, and log recording)*

### 4.4 Verification & Acceptance Criteria
- [ ] Injecting an invalid email (e.g., `invalid@@domain`) logs a permanent failure without crashing the program.
- [ ] Simulating SMTP downtime triggers the circuit breaker, setting campaign to `paused` without dropping data.
- [ ] Soft bounces are rescheduled and retried up to 3 times before entering the Dead Letter Queue.
- [ ] Success and failure counts are recorded in the database in real-time.

---

## Phase 5: Multi-Campaign Management Core

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `3. multiple campaign`

### 5.1 Goal
Enable creating, managing, tracking, and executing multiple independent email campaigns concurrently or sequentially, complete with lifecycle state machines and live statistics.

### 5.2 Tasks & Implementation Steps
1. **Define Campaign Models & State Machine**:
   - Create `internal/models/campaign.go`:
     - Status enum: `draft`, `scheduled`, `running`, `paused`, `completed`, `failed`.
     - Fields: `Title`, `TemplateID`, `SegmentID`, `TotalRecipients`, `SentCount`, `FailedCount`, timestamps.
2. **Build Campaign Repository**:
   - Create `internal/repository/campaign_repo.go`:
     - CRUD operations.
     - Atomic status transitions (e.g. `SetStatus(id, fromStatus, toStatus)`).
     - Atomic counter increments (`IncrementSent(id)`, `IncrementFailed(id)`).
3. **Build Campaign Orchestration Service**:
   - Create `internal/service/campaign_service.go`:
     - `CreateCampaign(input CreateCampaignDTO) (*Campaign, error)`
     - `LaunchCampaign(ctx context.Context, campaignID string) error`:
       1. Atomically sets status to `running`.
       2. Resolves target contacts from associated segment.
       3. Populates `dispatch_logs` with `status = 'queued'`.
       4. Streams contacts into the worker pool.
       5. Tracks progress and updates status to `completed` upon finish.
     - `PauseCampaign(campaignID string) error`
     - `RetryFailedRecipients(campaignID string) error`
4. **Build Controlled Worker Pool Coordinator**:
   - Create `internal/dispatcher/pool.go` managing buffered dispatch channels and worker goroutines with `context.Context` cancellation.

### 5.3 Files Created / Modified
- `internal/models/campaign.go` *(NEW)*
- `internal/repository/campaign_repo.go` *(NEW)*
- `internal/service/campaign_service.go` *(NEW)*
- `internal/dispatcher/pool.go` *(NEW)*
- `main.go` *(Refactored to run the campaign service)*

### 5.4 Verification & Acceptance Criteria
- [ ] Can create Campaign A (targeting Segment 1 with Template 1) and Campaign B (targeting Segment 2 with Template 2).
- [ ] Launching Campaign A runs to completion without affecting Campaign B.
- [ ] Campaign progress counters (`sent_count`, `failed_count`) increment accurately in real-time.
- [ ] Pausing an active campaign stops further dispatches gracefully.

---

## Phase 6: Campaign Scheduling & Background Worker

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `6. Schedule campaign`

### 6.1 Goal
Provide an automated background scheduler that triggers campaigns scheduled for future timestamps, supports cron recurrence, and recovers cleanly across application restarts.

### 6.2 Tasks & Implementation Steps
1. **Add Scheduling Fields & Indexes**:
   - Ensure `campaigns` table has `scheduled_at DATETIME` with an index on `(status, scheduled_at)`.
2. **Implement Background Scheduler Service**:
   - Create `internal/service/scheduler_service.go`:
     - Runs a background ticker (evaluates every 15–30 seconds).
     - Finds due campaigns: `status = 'scheduled' AND scheduled_at <= CURRENT_TIMESTAMP`.
3. **Implement Atomic Concurrency Locking**:
   - Ensure only one worker/process picks up a scheduled campaign using an atomic database update:
     ```sql
     UPDATE campaigns SET status = 'running', started_at = CURRENT_TIMESTAMP 
     WHERE id = ? AND status = 'scheduled'
     ```
   - If row count affected == 0, another node claimed it, preventing duplicate sends.
4. **Implement Restart & Crash Recovery**:
   - On scheduler startup, detect orphaned campaigns with `status = 'running'`:
     - Check `dispatch_logs` to find pending emails and resume dispatch safely without re-sending to already delivered contacts.
5. **Support Cron / Recurring Campaigns (Optional Extension)**:
   - Allow optional `cron_expression` on campaigns for recurring newsletters.

### 6.3 Files Created / Modified
- `internal/service/scheduler_service.go` *(NEW)*
- `cmd/server/main.go` *(Integrate scheduler service with graceful shutdown context)*

### 6.4 Verification & Acceptance Criteria
- [ ] Creating a campaign with `scheduled_at` set 1 minute in the future launches automatically when the time arrives.
- [ ] Stopping and restarting the server while a campaign is running resumes cleanly from the last checkpoint.
- [ ] No recipient receives duplicate emails during crash recovery.

---

## Phase 7: REST API & Modern Frontend UI

> **Maps to [todo.md](file:///c:/dev/email-dispatcher/todo.md):** `7. Build a frontend`

### 7.1 Goal
Construct a robust REST API in Go and an intuitive, visually stunning web dashboard to manage the entire email dispatch system from the browser.

### 7.2 Tasks & Implementation Steps
1. **Develop REST API Handlers**:
   - Create `internal/api/` handlers using standard Go `net/http` or `chi`:
     - `contact_handler.go`: List, create, search, CSV upload, delete.
     - `segment_handler.go`: CRUD, preview matching contacts.
     - `template_handler.go`: CRUD, syntax validation, live preview endpoint, test email send.
     - `campaign_handler.go`: CRUD, dispatch trigger, pause, execution stats, retry failed.
     - `stats_handler.go`: High-level dashboard metrics (total sent, bounce rate, active jobs).
2. **Setup Static File Server & SPA Routing**:
   - Embed or serve frontend static assets from `web/` directory using `http.FileServer` or `embed.FS`.
3. **Design & Build the Frontend Web Application**:
   - Clean, modern layout (dark/light theme with Tailwind or custom CSS, modern typography).
   - **Views**:
     - **Dashboard**: Summary KPI cards, delivery rate donut chart, recent campaign list with progress bars.
     - **Contacts**: Searchable table, tag filters, modal for CSV file upload with progress bar.
     - **Segments**: List of segments, rule-builder form with live audience count counter.
     - **Templates**: Split code editor (HTML/text) and live preview container with dummy data.
     - **Campaigns**: Wizard to create and schedule campaigns, real-time live dispatch monitor.
     - **Delivery Logs & DLQ**: Detailed log viewer showing status, timestamps, and error messages with one-click "Retry Failed" button.
4. **Add Real-Time Progress Updates**:
   - Implement polling or Server-Sent Events (SSE) `/api/v1/campaigns/{id}/stream` for live progress bar updates during active dispatches.

### 7.3 Files Created / Modified
- `internal/api/router.go` *(NEW)*
- `internal/api/contact_handler.go` *(NEW)*
- `internal/api/segment_handler.go` *(NEW)*
- `internal/api/template_handler.go` *(NEW)*
- `internal/api/campaign_handler.go` *(NEW)*
- `internal/api/stats_handler.go` *(NEW)*
- `web/index.html` *(NEW)*
- `web/css/app.css` *(NEW)*
- `web/js/app.js` *(NEW)*
- `web/js/api.js` *(NEW)*
- `web/js/components/*.js` *(NEW)*

### 7.4 Verification & Acceptance Criteria
- [ ] Accessing `http://localhost:8080` loads the web dashboard.
- [ ] Users can upload a CSV, create a segment, design a template, and dispatch a campaign entirely from the UI.
- [ ] Live progress bar animates in real time as workers process emails.
- [ ] Emails arrive in Mailpit (`http://localhost:8025`) matching the template design.

---

## Phase 8: End-to-End Hardening & Deployment

### 8.1 Goal
Consolidate the application, write automated tests, package with Docker, and prepare for production operation.

### 8.2 Tasks & Implementation Steps
1. **Environment Configuration**:
   - Create `internal/config/config.go` with `.env` and environment variable overrides (`PORT`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `DB_PATH`, `WORKER_COUNT`, `RATE_LIMIT`).
2. **Automated Unit & Integration Tests**:
   - Test CSV parser, template rendering, and error classification.
   - Mock SMTP server tests to verify retry policies and DLQ behavior.
3. **Structured Logging & Observability**:
   - Replace standard `log.Print` with Go's `log/slog` for structured JSON logs.
4. **Single Binary Deployment & Dockerfile**:
   - Embed frontend assets into the Go binary using `//go:embed`.
   - Provide a multi-stage `Dockerfile` and `docker-compose.yml` including both the `email-dispatcher` and `mailpit` services.

---

## Execution Progress Checklist

| Phase | Description | Status | Target Deliverables |
| :--- | :--- | :---: | :--- |
| **Phase 1** | Store Contact List in Database | ✅ Completed | SQLite migrations, `ContactRepository`, CSV batch importer |
| **Phase 2** | Add Segments | ✅ Completed | Static lists, dynamic rule engine, audience preview |
| **Phase 3** | Customise Email Templates | ✅ Completed | In-memory cached template engine, MIME builder, variable interpolation |
| **Phase 4** | Handle Email Failures & Retries | ✅ Completed | Error classifier, exponential backoff, DLQ, circuit breaker |
| **Phase 5** | Multiple Campaigns | ✅ Completed | Campaign state machine, concurrent campaign orchestration, progress tracking |
| **Phase 6** | Schedule Campaigns | ✅ Completed | Background ticker scheduler, atomic claim locks, restart recovery |
| **Phase 7** | Build Frontend & REST API | ✅ Completed | REST API endpoints, modern web UI dashboard, real-time dispatch progress |
| **Phase 8** | Hardening & Packaging | ✅ Completed | `slog` structured logging, Dockerfile, `docker-compose.yml` with Mailpit |
