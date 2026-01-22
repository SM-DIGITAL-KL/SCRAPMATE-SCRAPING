# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Install dependencies for building
RUN apk add --no-cache git

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=1 GOOS=linux go build -o google-maps-scraper .

# Runtime stage
FROM alpine:latest

WORKDIR /app

# Install runtime dependencies
RUN apk add --no-cache \
    chromium \
    chromium-chromedriver \
    nss \
    freetype \
    freetype-dev \
    harfbuzz \
    ca-certificates \
    ttf-freefont \
    && rm -rf /var/cache/apk/*

# Copy binary from builder
COPY --from=builder /app/google-maps-scraper .

# Create data directory
RUN mkdir -p /app/data

# Expose port
EXPOSE 8080

# Set environment variables
ENV PLAYWRIGHT_BROWSERS_PATH=/usr/bin/chromium
ENV DATA_FOLDER=/app/data

# Run the application
CMD ["./google-maps-scraper", "-web", "-addr", ":8080", "-data-folder", "/app/data"]
