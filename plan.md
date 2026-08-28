# Email Dispatcher — System Architecture & Execution Master Plan

## 1. Executive Summary & Objectives

The goal of this project is to evolve the current minimalist, single-file Go script into a **production-grade, scalable Email Dispatcher & Campaign Management System**.

The current application reads a static CSV file and attempts to send plain-text emails concurrently across 5 workers directly to a local SMTP server (`Mailpit`). If any single email fails, the entire application panics and halts (`log.Fatal(err)`).

As outlined in [todo.md](file:///c:/dev/email-dispatcher/todo.md), the system will be transformed into an enterprise-ready platform supporting:
1. **Persistent Database Storage** for contact lists, metadata, and delivery logs.
2. **Contact Segmentation** (static lists and dynamic query filters).
3. **Multi-Campaign Management** with independent campaign tracking and concurrency control.
4. **Resilient Failure Handling** (classification of transient vs. permanent errors, exponential backoff, dead-letter queue, circuit breaker).
5. **Dynamic Email Templating Engine** (HTML + Plain Text multipart MIME, variable interpolation, template caching, and previewing).
6. **Campaign Scheduling Engine** (background time-based triggers, cron recurrence, atomic dispatch locking).
7. **Modern Web Frontend** (responsive dashboard, contact manager, template studio, campaign wizard, and real-time dispatch analytics).

---

## 2. Current Codebase Audit & Gap Analysis

| Component | Current State (`main.go`, `producer.go`, `consumer.go`) | Shortcomings & Gaps | Target State |
| :--- | :--- | :--- | :--- |
| **Data Storage** | Static CSV file ([emails.csv](file:///c:/dev/email-dispatcher/emails.csv)) parsed via [producer.go](file:///c:/dev/email-dispatcher/producer.go) | No persistence, no contact state (unsubscribed, bounced), no updating, no deduplication. | Relational DB (SQLite/PostgreSQL) with `contacts`, `segments`, `campaigns`, and `logs` tables. |
| **Segmentation** | None; all recipients in CSV receive identical emails. | Cannot target specific customer groups, tags, or demographics. | Flexible segmentation (static tag lists and dynamic attribute-based rules). |
| **Campaigns** | Single hardcoded run in [main.go](file:///c:/dev/email-dispatcher/main.go) executing once at startup. | Cannot run multiple campaigns, track history, or isolate campaign metrics. | Multi-campaign lifecycle (`draft`, `scheduled`, `running`, `completed`, `failed`). |
| **Error Handling** | `log.Fatal(err)` in [consumer.go:32](file:///c:/dev/email-dispatcher/consumer.go#L32) on SMTP error. | Process crashes immediately on first failure; zero retries; remaining emails are abandoned. | Granular SMTP error classification, exponential backoff retries, Dead Letter Queue (DLQ), circuit breaker. |
| **Templating** | Reads [email.tmpl](file:///c:/dev/email-dispatcher/email.tmpl) from disk on *every single recipient* in [main.go:34](file:///c:/dev/email-dispatcher/main.go#L34); plain text only. | High I/O overhead, no template caching, no HTML support, rigid personalization. | In-memory cached `html/template` + `text/template` multipart MIME builder with custom variables. |
| **Scheduling** | Immediate one-shot execution at process launch. | Cannot defer campaign sends to a future date or schedule recurring deliveries. | Reliable background cron/scheduler engine with atomic state transition and safe recovery. |
| **Interface** | Terminal CLI / console output (`fmt.Printf`). | No user interface for non-engineers; difficult to monitor campaign status. | Modern, responsive Web UI with live dispatch metrics, template editor, and campaign wizard. |

---

## 3. High-Level Architecture Diagram

```mermaid
flowchart TD
    subgraph Frontend["Web UI (Modern Dashboard)"]
        UI_Dash["Analytics Dashboard"]
        UI_Contacts["Contact & Segment Manager"]
        UI_Templates["Template Studio & Live Preview"]
        UI_Campaigns["Campaign Wizard & Monitor"]
    end

    subgraph API_Layer["Go HTTP Server (REST API / net/http & chi)"]
        Router["HTTP Router & Middleware (CORS, Auth, Logger)"]
        ContactCtrl["Contact & Segment Controller"]
        TemplateCtrl["Template Controller"]
        CampaignCtrl["Campaign Controller"]
        StatsCtrl["Analytics & DLQ Controller"]
    end

    subgraph Service_Layer["Domain Service Layer"]
        ContactSvc["Contact Service & CSV Importer"]
        SegmentEngine["Segmentation Engine"]
        TemplateSvc["Template Engine (MIME Builder & Cache)"]
        CampaignSvc["Campaign Orchestrator"]
        SchedulerSvc["Cron / Time-based Scheduler"]
    end

    subgraph Dispatch_Layer["Dispatcher & Worker Pool"]
        Dispatcher["Dispatcher Coordinator"]
        RateLimiter["Token Bucket Rate Limiter"]
        WorkerPool["Bounded Worker Pool (N Goroutines)"]
        RetryEngine["Exponential Backoff & DLQ Processor"]
    end

    subgraph External_Systems["External / Storage"]
        DB[(Relational DB: SQLite / Postgres)]
        SMTP_Server["SMTP Gateway / Mailpit (:1025)"]
    end

    Frontend -->|REST API / SSE| Router
    Router --> ContactCtrl & TemplateCtrl & CampaignCtrl & StatsCtrl
    ContactCtrl --> ContactSvc
    TemplateCtrl --> TemplateSvc
    CampaignCtrl --> CampaignSvc
    StatsCtrl --> CampaignSvc

    ContactSvc --> DB
    SegmentEngine --> DB
    TemplateSvc --> DB
    CampaignSvc --> DB

    SchedulerSvc -->|Polls scheduled campaigns| CampaignSvc
    CampaignSvc -->|Dispatches job batch| Dispatcher

    Dispatcher --> RateLimiter
    RateLimiter --> WorkerPool
    WorkerPool -->|Sends Email| SMTP_Server
    WorkerPool -->|Transient Error| RetryEngine
    RetryEngine -->|Retry after backoff| Dispatcher
    RetryEngine -->|Exhausted / Hard Bounce| DB
    WorkerPool -->|Log status| DB
```

---

## 4. Tech Stack Selection & Justification

| Layer | Technology | Justification |
| :--- | :--- | :--- |
| **Core Language** | Go (1.22+) | High-concurrency native goroutines, low memory footprint, single binary deployment. |
| **HTTP Router** | Standard `net/http` (Go 1.22+ routing) or `go-chi/chi/v5` | Lightweight, zero external footprint, idiomatic middleware chaining. |
| **Database & ORM** | SQLite (`modernc.org/sqlite` pure Go) + SQL Migrations | Zero external daemon needed for local development; seamless compatibility with Dockerized PostgreSQL for scale. |
| **Email Delivery** | Standard `net/smtp` + Custom MIME builder / Mailpit | Compatible with current development setup; standard RFC 5322 MIME support for HTML + Text. |
| **Scheduler** | Built-in Go Ticker (`time.Ticker`) / `robfig/cron/v3` | In-process scheduling with persistent database state ensures restart survivability without external brokers. |
| **Frontend** | Modern Single Page App (React + Vite or lightweight Vanilla/Alpine + CSS) | Snappy responsive UI, real-time progress bars, rich template preview, and simple API integration. |
| **Dev Environment** | Docker (Mailpit SMTP server on `:1025`, Web UI on `:8025`) | Already specified in [info.md](file:///c:/dev/email-dispatcher/info.md), perfect for isolated email verification. |

---

## 5. Database Schema & Data Models

### 5.1 Entity Relationship Diagram

```mermaid
erDiagram
    CONTACTS ||--o{ CONTACT_SEGMENTS : contains
    SEGMENTS ||--o{ CONTACT_SEGMENTS : defines
    SEGMENTS ||--o{ CAMPAIGNS : targets
    TEMPLATES ||--o{ CAMPAIGNS : formats
    CAMPAIGNS ||--o{ DISPATCH_LOGS : generates
    CONTACTS ||--o{ DISPATCH_LOGS : receives

    CONTACTS {
        uuid id PK
        string email UK
        string first_name
        string last_name
        json attributes
        string status
        timestamp created_at
        timestamp updated_at
    }

    SEGMENTS {
        uuid id PK
        string name UK
        string description
        string type
        json filter_rules
        timestamp created_at
    }

    CONTACT_SEGMENTS {
        uuid contact_id FK
        uuid segment_id FK
        timestamp added_at
    }

    TEMPLATES {
        uuid id PK
        string name UK
        string subject_template
        text body_html
        text body_text
        json variables
        timestamp created_at
        timestamp updated_at
    }

    CAMPAIGNS {
        uuid id PK
        string title
        uuid template_id FK
        uuid segment_id FK
        string status
        timestamp scheduled_at
        timestamp started_at
        timestamp completed_at
        int total_recipients
        int sent_count
        int failed_count
        created_at timestamp
    }

    DISPATCH_LOGS {
        uuid id PK
        uuid campaign_id FK
        uuid contact_id FK
        string status
        int attempts
        string last_error
        timestamp next_retry_at
        timestamp sent_at
        timestamp created_at
    }
```

### 5.2 SQL DDL (SQLite & Postgres Compatible)

```sql
-- 1. Contacts Table
CREATE TABLE IF NOT EXISTS contacts (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    first_name TEXT DEFAULT '',
    last_name TEXT DEFAULT '',
    attributes JSON DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'unsubscribed', 'bounced')),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_contacts_email ON contacts(email);
CREATE INDEX IF NOT EXISTS idx_contacts_status ON contacts(status);

-- 2. Segments Table
CREATE TABLE IF NOT EXISTS segments (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    description TEXT DEFAULT '',
    type TEXT NOT NULL DEFAULT 'static' CHECK (type IN ('static', 'dynamic')),
    filter_rules JSON DEFAULT '{}',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. Contact Segments (Join table for static segments)
CREATE TABLE IF NOT EXISTS contact_segments (
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    segment_id TEXT NOT NULL REFERENCES segments(id) ON DELETE CASCADE,
    added_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (contact_id, segment_id)
);

-- 4. Templates Table
CREATE TABLE IF NOT EXISTS templates (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    subject_template TEXT NOT NULL,
    body_html TEXT NOT NULL,
    body_text TEXT NOT NULL,
    variables JSON DEFAULT '[]',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. Campaigns Table
CREATE TABLE IF NOT EXISTS campaigns (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    template_id TEXT NOT NULL REFERENCES templates(id),
    segment_id TEXT NOT NULL REFERENCES segments(id),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'scheduled', 'running', 'paused', 'completed', 'failed')),
    scheduled_at DATETIME,
    started_at DATETIME,
    completed_at DATETIME,
    total_recipients INTEGER NOT NULL DEFAULT 0,
    sent_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_campaigns_status ON campaigns(status);
CREATE INDEX IF NOT EXISTS idx_campaigns_scheduled ON campaigns(scheduled_at);

-- 6. Dispatch Logs / DLQ Table
CREATE TABLE IF NOT EXISTS dispatch_logs (
    id TEXT PRIMARY KEY,
    campaign_id TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'retrying')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT DEFAULT '',
    next_retry_at DATETIME,
    sent_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_dispatch_campaign_status ON dispatch_logs(campaign_id, status);
CREATE INDEX IF NOT EXISTS idx_dispatch_retry ON dispatch_logs(status, next_retry_at);
```

---

## 6. Core Subsystem Detailed Designs

### 6.1 Database & Repository Layer
- **CSV Ingestion & Validation**:
  - Replaces `loadRecipient` from [producer.go](file:///c:/dev/email-dispatcher/producer.go).
  - Validates email formats using standard RFC 5322 regex.
  - Implements batch upserts (`INSERT INTO contacts ... ON CONFLICT(email) DO UPDATE`) for high performance.
  - Returns structured feedback: total processed, imported count, updated count, and invalid rows.
- **Repository Abstraction**:
  - Interface-based repositories (`ContactRepository`, `SegmentRepository`, `TemplateRepository`, `CampaignRepository`, `DispatchLogRepository`) to allow mock testing and easy backend database swaps.

### 6.2 Segmentation Engine
- **Static Segments**: Direct mapping via `contact_segments` join table. Contacts can be added or removed manually or via CSV tag assignment.
- **Dynamic Segments**: Evaluated dynamically at campaign execution time.
  - Filter rules stored in JSON: e.g. `{"field": "status", "operator": "equals", "value": "active"}`, or attribute filters like `{"field": "attributes.company", "operator": "contains", "value": "Tech"}`.
  - Supports dynamic preview: returns estimated matching count before launching a campaign.

### 6.3 Dynamic Templating & MIME Email Builder
- **MIME Multipart/Alternative Packaging**:
  - Emails must contain both `text/html` and `text/plain` alternatives within a `multipart/alternative` boundary.
  - Proper headers: `MIME-Version: 1.0`, `Content-Type: multipart/alternative; boundary=...`, `Subject: ...`, `To: ...`, `From: ...`.
- **In-Memory Template Cache**:
  - Compiles templates once using `html/template` and `text/template`.
  - Stored in a concurrency-safe cache (`sync.RWMutex`), invalidating cache entries when updated via API.
- **Variable Interpolation**:
  - Supports standard Go template expressions: `{{.FirstName}}`, `{{.LastName}}`, `{{.Email}}`, `{{.Attributes.Company}}`.
  - Built-in fallback helper functions (e.g. `{{default .FirstName "valued customer"}}`).
  - Pre-save validation: compiles sample data during template creation to block invalid syntax before deployment.

### 6.4 Concurrency Worker Pool & Rate Limiting
- **Worker Pool Redesign**:
  - Upgrade [consumer.go](file:///c:/dev/email-dispatcher/consumer.go) from fixed raw goroutines to a controlled worker pool with lifecycle management (`context.Context`).
  - Configurable worker count (default: 10 concurrent senders).
- **Token Bucket Rate Limiter**:
  - Prevents tripping SMTP rate limits or getting blacklisted.
  - Configurable send rate: e.g., 20 emails/second.
  - Workers acquire a token before issuing `smtp.SendMail`.

### 6.5 Failure Handling, Retry Strategy & Dead Letter Queue (DLQ)
- **Problem in Current Code**: [consumer.go:32](file:///c:/dev/email-dispatcher/consumer.go#L32) crashes with `log.Fatal(err)`.
- **Error Classification**:
  - **Permanent Errors (Hard Bounces / Do Not Retry)**:
    - SMTP response codes `550`, `551`, `553`, `554` (Invalid address, mailbox does not exist).
    - Contact is automatically marked `status = 'bounced'` in `contacts` table to prevent future dispatches.
    - Dispatch log updated to `status = 'failed'`.
  - **Transient Errors (Soft Bounces / Retryable)**:
    - SMTP response codes `421`, `450`, `451`, `452` (Service unavailable, rate limited, mailbox busy, network timeout).
    - Dispatch log updated to `status = 'retrying'`.
    - `next_retry_at` computed via Exponential Backoff with Jitter:
      $$\text{delay} = \text{base\_delay} \times 2^{\text{attempt}} + \text{jitter}$$
      (e.g., Attempt 1: 15s, Attempt 2: 1m, Attempt 3: 5m). Max attempts: 3.
- **Circuit Breaker**:
  - If 5 consecutive emails fail due to SMTP network connection refused / timeout, the campaign enters `status = 'paused'`, and alerts are logged to prevent burning retry cycles while the mail server is down.
- **Dead Letter Queue (DLQ)**:
  - Any email exhausting 3 attempts is logged as `failed` with the complete stack trace and error message for administrator inspection.

### 6.6 Campaign Scheduling & Background Job Orchestration
- **Scheduler Engine**:
  - Runs a background goroutine ticking every 30 seconds.
  - Queries for campaigns with `status = 'scheduled' AND scheduled_at <= CURRENT_TIMESTAMP`.
- **Atomic Concurrency Lock**:
  - Uses an atomic SQL update to prevent race conditions across server restarts or clustered nodes:
    ```sql
    UPDATE campaigns SET status = 'running', started_at = CURRENT_TIMESTAMP 
    WHERE id = ? AND status = 'scheduled';
    ```
- **Graceful Shutdown**:
  - Handles `SIGINT` and `SIGTERM`.
  - Workers finish the current in-flight email; in-progress campaign status is cleanly checkpointed to the database without data corruption.

### 6.7 REST API Specification

| Method | Route | Description |
| :--- | :--- | :--- |
| **GET** | `/api/v1/contacts` | List contacts with pagination, search, and status filter |
| **POST** | `/api/v1/contacts` | Create a single contact |
| **POST** | `/api/v1/contacts/import` | Upload CSV and import contacts into database |
| **DELETE** | `/api/v1/contacts/{id}` | Remove or deactivate contact |
| **GET** | `/api/v1/segments` | List all segments |
| **POST** | `/api/v1/segments` | Create segment (static or dynamic filter rules) |
| **GET** | `/api/v1/segments/{id}/preview` | Preview matched contacts & count for a segment |
| **GET** | `/api/v1/templates` | List all email templates |
| **POST** | `/api/v1/templates` | Create template (with validation) |
| **POST** | `/api/v1/templates/{id}/preview`| Render preview with sample contact data |
| **GET** | `/api/v1/campaigns` | List campaigns with execution statistics |
| **POST** | `/api/v1/campaigns` | Create campaign (draft or scheduled) |
| **POST** | `/api/v1/campaigns/{id}/dispatch`| Manually trigger campaign launch |
| **POST** | `/api/v1/campaigns/{id}/pause` | Pause active campaign |
| **GET** | `/api/v1/campaigns/{id}/logs` | Real-time delivery logs and failure analysis |
| **POST** | `/api/v1/campaigns/{id}/retry-failed` | Retry all failed emails in DLQ |

---

## 7. Frontend User Experience & Views

The frontend will be built as a clean, responsive single-page dashboard:

1. **Dashboard Home**:
   - System KPIs: Total Contacts, Active Campaigns, Delivery Success Rate, Bounce Rate.
   - Recent Campaign Progress Cards with animated progress bars (sent / failed / pending).
2. **Contact & Segment Hub**:
   - Filterable data table with search by name/email/tag.
   - Drag-and-drop CSV import modal with real-time import summary.
   - Segment builder with live preview counter.
3. **Template Studio**:
   - Split-screen visual editor: code/HTML input on the left, live rendered preview on the right.
   - Available variable insertion pills (`{{.FirstName}}`, `{{.Email}}`, etc.).
   - Send test email modal to verify directly in Mailpit.
4. **Campaign Wizard & Monitor**:
   - 3-step creation wizard: 
     1. Details & Schedule (Name, Subject, Schedule Date/Now).
     2. Audience Selection (Choose Segment).
     3. Template Selection & Final Preview.
   - Live Campaign Execution Screen with real-time polling / SSE for live sent/failed counts.
5. **Failed Queue / DLQ Inspector**:
   - Dedicated view for failed emails showing exact SMTP error message.
   - One-click "Retry Failed Recipients" button.

---

## 8. Directory & Project Structure Plan

```text
email-dispatcher/
├── cmd/
│   └── server/
│       └── main.go                 # Application entrypoint & HTTP server
├── internal/
│   ├── config/                     # Environment configuration & defaults
│   │   └── config.go
│   ├── database/                   # DB connection, schema migrations, and DDL
│   │   ├── db.go
│   │   └── migrations.go
│   ├── models/                     # Core domain structs (Contact, Campaign, etc.)
│   │   └── models.go
│   ├── repository/                 # Data access layer
│   │   ├── contact_repo.go
│   │   ├── segment_repo.go
│   │   ├── template_repo.go
│   │   ├── campaign_repo.go
│   │   └── log_repo.go
│   ├── service/                    # Business logic
│   │   ├── contact_service.go
│   │   ├── segment_service.go
│   │   ├── template_service.go
│   │   ├── campaign_service.go
│   │   └── scheduler_service.go
│   ├── dispatcher/                 # Concurrency, workers, rate limiting & retry
│   │   ├── pool.go
│   │   ├── worker.go
│   │   ├── ratelimiter.go
│   │   ├── retry.go
│   │   └── mime_builder.go
│   └── api/                        # HTTP handlers and routing
│       ├── router.go
│       ├── contact_handler.go
│       ├── segment_handler.go
│       ├── template_handler.go
│       ├── campaign_handler.go
│       └── middleware.go
├── web/                            # Modern Frontend Application
│   ├── index.html
│   ├── css/
│   │   └── app.css
│   └── js/
│       ├── app.js
│       ├── api.js
│       ├── components/
│       │   ├── dashboard.js
│       │   ├── contacts.js
│       │   ├── templates.js
│       │   └── campaigns.js
│       └── store.js
├── scripts/
│   └── seed.go                     # Database seed utility for sample data
├── emails.csv                      # Preserved for backward compatibility / seeding
├── email.tmpl                      # Preserved / converted to initial template
├── todo.md                         # Product requirements checklist
├── plan.md                         # This master architectural blueprint
└── phases.md                       # Detailed execution phases roadmap
```
