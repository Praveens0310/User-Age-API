# Build stage — Go 1.22 (was 1.21, EOL-adjacent) on a current Alpine.
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the application
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/server/main.go

# Run stage — Alpine 3.22 (was 3.18) and a non-root user (was root).
FROM alpine:3.22

WORKDIR /app

# Create an unprivileged user and drop root before running the server.
RUN addgroup -S app && adduser -S app -G app

# Copy the binary from the build stage
COPY --from=builder /app/server .

USER app

# Expose port
EXPOSE 3000

# Command to run
CMD ["/app/server"]
