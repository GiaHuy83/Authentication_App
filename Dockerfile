# Stage 1: Build static Go binary (resolves github.com/lib/pq automatically)
FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dex-auth ./cmd/server

# Stage 2: Minimal runtime image with CA certs for HTTPS calls (Google/GitHub/Facebook/Redis TLS)
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/dex-auth /app/dex-auth
COPY config.example.json /app/config.json

EXPOSE 10000
ENTRYPOINT ["/app/dex-auth", "-config", "/app/config.json"]
