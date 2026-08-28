# ==============================================================================
# Stage 1: Build Next.js Static Frontend
# ==============================================================================
FROM node:20-alpine AS frontend-builder
WORKDIR /app/frontend

COPY frontend/package*.json ./
RUN npm ci --prefer-offline --no-audit

COPY frontend/ ./
RUN npm run build

# ==============================================================================
# Stage 2: Build Go Binary with Embedded Frontend
# ==============================================================================
FROM golang:alpine AS backend-builder
WORKDIR /app

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

# Copy backend source code
COPY . .

# Copy compiled frontend assets from Stage 1 into the embedded path
COPY --from=frontend-builder /app/frontend/out ./frontend/out

# Compile pure Go binary with embedded assets (CGO disabled)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/email-dispatcher .

# ==============================================================================
# Stage 3: Ultra-Minimal Production Runtime Image
# ==============================================================================
FROM alpine:3.20 AS runner
WORKDIR /app

RUN apk --no-cache add ca-certificates tzdata

# Create data directory for persistent SQLite database
RUN mkdir -p /data

# Copy binary from builder
COPY --from=backend-builder /app/email-dispatcher /app/email-dispatcher

# Copy default configuration templates
COPY --from=backend-builder /app/email.tmpl /app/email.tmpl
COPY --from=backend-builder /app/emails.csv /app/emails.csv

# Default environment configuration
ENV PORT=8080 \
    DB_PATH=/data/dispatcher.db \
    SMTP_HOST=localhost \
    SMTP_PORT=1025 \
    SENDER_EMAIL=abhinavnarayandev@gmail.com \
    LOG_FORMAT=text \
    LOG_LEVEL=info

VOLUME ["/data"]
EXPOSE 8080

ENTRYPOINT ["/app/email-dispatcher"]
