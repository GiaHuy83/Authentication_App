package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"dex-auth/internal/adapter/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := mcp.NewServer(mcp.Config{
		BaseURL:    os.Getenv("AUTH_BASE_URL"),
		AdminToken: os.Getenv("AUTH_ADMIN_TOKEN"),
		GuidePath:  os.Getenv("AUTH_GUIDE_PATH"),
	}, nil)

	// MCP stdio servers MUST write logs to stderr only; stdout is reserved strictly for JSON-RPC frames.
	log.SetOutput(os.Stderr)
	if err := srv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil && err != context.Canceled {
		log.Fatalf("mcp stdio server error: %v", err)
	}
}
