# Build stage
FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git

WORKDIR /src

# Copy backend source
COPY backend/ /src/backend/

WORKDIR /src/backend

ENV GOPROXY=https://goproxy.cn,direct

# Download dependencies
RUN go mod download

# Build binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server .

# Runtime stage
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/server /app/server

# Data directories
RUN mkdir -p /app/data/sessions /app/data/workspace

ENV PORT=8080
ENV SESSION_DIR=/app/data/sessions
ENV WORKSPACE_DIR=/app/data/workspace

EXPOSE 8080

ENTRYPOINT ["/app/server"]
