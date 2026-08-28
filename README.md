# 🚀 DispatchFlow — Enterprise Email Dispatcher

> A high-throughput, fault-tolerant email dispatch engine and campaign orchestration platform written in **Go 1.22** and **Next.js 14**, featuring pure-Go SQLite storage, dynamic audience segmentation, RFC 2046 MIME templating, circuit breaker resilience, and automated cron scheduling.

---

## 📋 Features Overview

- **🗄️ Embedded SQLite Database Engine**:
  - Pure-Go zero-CGO SQLite implementation (`modernc.org/sqlite`).
  - High-concurrency **WAL journal mode** with automatic transactional migrations.
  - Automatic CSV ingestion and conflict-free batch upserting.
- **🎯 Dynamic Audience Segmentation**:
  - Filter rule engine evaluating standard contact attributes and dynamic JSON properties via `json_extract`.
  - Instant audience count calculation and member preview.
- **✉️ Dynamic RFC 2046 MIME Composition**:
  - `multipart/alternative` formatting (`text/html` + `text/plain`).
  - Thread-safe, cached in-memory template compilation (`sync.RWMutex`).
  - Pre-save syntax validation preventing broken template deployments.
- **🛡️ Fault Tolerance & Failure Recovery**:
  - SMTP error classifier distinguishing permanent 5xx bounces from transient 4xx errors.
  - Exponential backoff with random jitter up to 3 retry attempts.
  - Token-bucket rate limiter (20 dispatches/sec) and circuit breaker protecting SMTP relays.
  - Elimination of fatal panics; full audit trail stored in `dispatch_logs`.
- **📊 Multi-Campaign State Machine**:
  - Campaign lifecycle management (`draft` ➔ `scheduled` ➔ `running` ➔ `paused` ➔ `completed` / `failed`).
  - Bounded worker routine pool with real-time atomic progress counters (`sent`, `failed`, `total`).
- **⏰ Autonomous Background Scheduling**:
  - Background ticker loop claiming due campaigns atomically via SQLite transactions.
  - Automatic restart recovery resuming interrupted campaigns across system reboots.
- **💻 Embedded Next.js 14 Web Console**:
  - Obsidian Dark Glassmorphism interface with Lucide React icons.
  - Executive Dashboard, Campaign Orchestrator, Contact Directory with CSV drag-and-drop, Dynamic Segment Builder, Split-Screen Template Studio, and Delivery Audit Logs.
  - Exported into static assets and embedded directly into the Go executable via `//go:embed`.

---

## 🏛️ System Architecture

```mermaid
graph TD
    UI[Next.js 14 Glassmorphism UI] <-->|REST API / Embedded FS| API[Go HTTP API Router]
    
    subgraph "Core Backend Services"
        API <--> CS[Campaign Service]
        API <--> ContS[Contact Service]
        API <--> SS[Segment Service]
        API <--> TS[Template Service]
        
        SCHED[Background Scheduler (15s Ticker)] -->|Claim Due| CS
        
        CS --> POOL[Bounded Worker Pool]
        
        POOL --> RL[Token Bucket Rate Limiter (20/s)]
        POOL --> CB[Circuit Breaker (5 failures/10s)]
        POOL --> MIME[RFC 2046 MIME Builder]
        POOL --> ERR[SMTP Error Classifier & Jitter Backoff]
    end

    subgraph "Storage & Network Layer"
        POOL -->|Deliver (Port 1025)| SMTP[SMTP Relay / Mailpit]
        CS <-->|WAL Mode| DB[(SQLite Database: dispatcher.db)]
        ContS <--> DB
        SS <--> DB
        TS <--> DB
        ERR -->|Audit Trail| DB
    end
```

---

## ⚡ Quick Start

### Option 1: Docker Compose (Recommended for Testing)

Runs DispatchFlow paired with a local [Mailpit](https://github.com/axllent/mailpit) mock SMTP server. No external dependencies required.

```bash
# Clone the repository
git clone https://github.com/Lakkyra/email-dispatcher.git
cd email-dispatcher

# Launch containers
docker compose up --build
```

- **Dispatcher Console**: [http://localhost:8080](http://localhost:8080)
- **Mailpit Web Mailbox**: [http://localhost:8025](http://localhost:8025)

---

### Option 2: Local Bare-Metal Execution

#### Prerequisites
- Go 1.22+
- Node.js 20+ (for compiling frontend assets)

#### Step 1: Build the Next.js Frontend
```powershell
cd frontend
npm install
npm run build
cd ..
```

#### Step 2: Build & Run the Go Binary
```powershell
# Build single standalone binary with embedded frontend
go build -o email-dispatcher.exe .

# Launch application
.\email-dispatcher.exe
```

Access the application at [http://localhost:8080](http://localhost:8080).

---

## ⚙️ Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | Port for the HTTP API and embedded frontend |
| `DB_PATH` | `dispatcher.db` | Filepath for the SQLite database |
| `SMTP_HOST` | `localhost` | Outgoing SMTP server address |
| `SMTP_PORT` | `1025` | Outgoing SMTP server port |
| `SENDER_EMAIL` | `abhinavnarayandev@gmail.com` | From header email address |
| `LOG_FORMAT` | `text` | Logger format (`text` or `json`) |
| `LOG_LEVEL` | `info` | Minimum log level (`debug`, `info`, `warn`, `error`) |

---

## 📡 REST API Reference

All API routes return and accept standard JSON payloads.

### Stats & Health
- `GET /api/stats`: Retrieve executive counts, delivery success rate %, and circuit breaker status.

### Contacts & Ingestion
- `GET /api/contacts?limit=50&offset=0&search=...&status=...`: List audience members.
- `POST /api/contacts`: Create a new contact.
- `DELETE /api/contacts?id=...`: Remove a contact.
- `POST /api/contacts/import-csv`: Upload multipart form file (`file`) for bulk batch ingestion.

### Segments
- `GET /api/segments`: List dynamic and static segments.
- `POST /api/segments`: Create a new segment with JSON filter rules.
- `GET /api/segments/members?id=...`: Preview matching audience members and calculated size.
- `DELETE /api/segments?id=...`: Delete a segment.

### Templates
- `GET /api/templates`: List saved email templates.
- `POST /api/templates`: Create template with pre-validated Go template syntax.
- `PUT /api/templates?id=...`: Update template content.
- `DELETE /api/templates?id=...`: Remove template.
- `POST /api/templates/preview`: Render a live template with sample contact variables.

### Campaigns
- `GET /api/campaigns?status=...`: List campaigns with live progress counters.
- `POST /api/campaigns`: Create campaign with optional future scheduled timestamp.
- `POST /api/campaigns/launch?id=...`: Trigger immediate execution.
- `POST /api/campaigns/pause?id=...`: Pause active worker dispatch.
- `DELETE /api/campaigns?id=...`: Delete a campaign.

### Delivery Audit Logs
- `GET /api/logs?campaign_id=...&status=...&limit=100&offset=0`: Query dispatch audit receipts and SMTP diagnostics.

---

## 🧪 Testing

Run all 27 automated unit, integration, and failure-recovery test suites:

```powershell
$env:GOCACHE="c:\dev\email-dispatcher\.gocache"; go test -v ./...
```

To run individual package tests:
```powershell
go test -v ./internal/dispatcher # Circuit breaker, Rate limiter, Retry backoff
go test -v ./internal/repository # SQLite transactions, migrations, indices
go test -v ./internal/service    # Dynamic segments, MIME caching, scheduler
go test -v ./internal/api        # REST API endpoints & CORS
```

---

## 📄 License
MIT License. Created by [Lakkyra](https://github.com/Lakkyra).
