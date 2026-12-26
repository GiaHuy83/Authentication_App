package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"

	adminadapter "dex-auth/internal/adapter/admin"
	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/local"
	"dex-auth/internal/adapter/connector/oidc"
	"dex-auth/internal/adapter/console"
	"dex-auth/internal/adapter/grpcserver"
	httpadapter "dex-auth/internal/adapter/http"
	"dex-auth/internal/adapter/mcp"
	memrevocation "dex-auth/internal/adapter/revocation/memory"
	redisrevocation "dex-auth/internal/adapter/revocation/redis"
	"dex-auth/internal/adapter/revocation/upstash"
	"dex-auth/internal/adapter/storage/hybrid"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/adapter/storage/sqlstore"
	"dex-auth/internal/adapter/webhook"
	"dex-auth/internal/config"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/observability"
	"dex-auth/internal/service"
)

func fatal(logger *slog.Logger, msg string, err error) {
	logger.Error(msg, slog.Any("error", err))
	os.Exit(1)
}

func main() {
	configPath := flag.String("config", "", "Path to JSON config file (optional; defaults to built-in dev config)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(*configPath)
	if err != nil {
		bootLogger := observability.NewLogger(observability.LogConfig{Level: "info", Format: "json"}, os.Stderr)
		fatal(bootLogger, "failed to load config", err)
	}

	logger := observability.NewLogger(cfg.Logging, os.Stdout)
	slog.SetDefault(logger)

	// 1. Revocation store (in-memory by default, or Redis/Upstash for JWT blacklist & ephemeral sessions).
	revStore, cleanupRev, err := initRevocation(ctx, logger, cfg.Revocation)
	if err != nil {
		fatal(logger, "failed to init revocation store", err)
	}
	defer cleanupRev()

	// 1b. Storage adapter (Supabase PostgreSQL / SQLite / Memory).
	// When Upstash Redis is active, skip ephemeral tables in SQL and store them in Upstash Redis via hybrid.Store.
	upstashStore, useHybrid := revStore.(*upstash.Store)
	baseStore, cleanupDB, err := initStorage(ctx, cfg.Storage, useHybrid)
	if err != nil {
		fatal(logger, "failed to init storage", err)
	}
	defer cleanupDB()

	store := baseStore
	if useHybrid {
		refreshLifeHint, _ := config.ParseDuration(cfg.Expiry.RefreshTokenLifetime, 720*time.Hour)
		store = hybrid.New(baseStore, upstashStore, refreshLifeHint)
		logger.Info("hybrid storage enabled: persistent tables in SQL/Supabase, ephemeral sessions & tokens in Upstash Redis")
	}

	// Seed static OAuth2 clients (ignore ErrAlreadyExists on persistent restarts).
	for _, c := range cfg.StaticClients {
		err := store.CreateClient(ctx, domain.Client{
			ID:                c.ID,
			Secret:            c.Secret,
			Name:              c.Name,
			Public:            c.Public,
			RedirectURIs:      c.RedirectURIs,
			TrustedPeers:      c.TrustedPeers,
			AllowedGrantTypes: c.AllowedGrantTypes,
			AllowedScopes:     c.AllowedScopes,
			Permissions:       c.Permissions,
		})
		if err != nil && !errors.Is(err, domain.ErrAlreadyExists) {
			fatal(logger, "failed to seed static client "+c.ID, err)
		}
	}

	// Seed built-in Public PKCE client for the Developer Console OIDC Playground.
	_ = store.CreateClient(ctx, domain.Client{
		ID:           "aegis-playground",
		Name:         "Aegis OIDC Playground",
		Public:       true,
		RedirectURIs: []string{cfg.Issuer + "/console/callback"},
	})

	// Seed static local passwords.
	for _, p := range cfg.StaticPasswords {
		hash := p.Hash
		if hash == "" && p.Password != "" {
			hash, err = crypto.HashPassword(p.Password)
			if err != nil {
				fatal(logger, "failed to hash password for "+p.Email, err)
			}
		}
		err := store.CreatePassword(ctx, domain.Password{
			Email:    p.Email,
			Hash:     hash,
			Username: p.Username,
			UserID:   p.UserID,
		})
		if err != nil && !errors.Is(err, domain.ErrAlreadyExists) {
			fatal(logger, "failed to seed static password "+p.Email, err)
		}
	}

	// 2. Connector registry & Open/Closed Connector Factory.
	reg := connector.NewRegistry()
	factory := connector.NewDefaultFactory(store, nil)

	if cfg.EnablePasswordDB {
		if err := reg.Register(local.New("local", "Email & Password", store)); err != nil {
			logger.Error("failed to register local connector", slog.Any("error", err))
		}
	}
	for _, spec := range cfg.Connectors {
		conn, err := factory.Build(ctx, spec)
		if err != nil {
			logger.Error("skipping failed connector on startup (server stays healthy)",
				slog.String("connector_id", spec.ID),
				slog.String("connector_type", spec.Type),
				slog.Any("error", err),
			)
			continue
		}
		if err := reg.Register(conn); err != nil {
			logger.Error("failed to register connector", slog.String("connector_id", spec.ID), slog.Any("error", err))
		}
	}
	for _, oc := range cfg.OIDCConnectors {
		conn, err := oidc.New(ctx, oc, nil)
		if err != nil {
			logger.Error("skipping failed oidc connector on startup (server stays healthy)",
				slog.String("connector_id", oc.ID),
				slog.Any("error", err),
			)
			continue
		}
		if err := reg.Register(conn); err != nil {
			logger.Error("failed to register oidc connector", slog.String("connector_id", oc.ID), slog.Any("error", err))
		}
	}

	// Hydrate persisted dynamic connectors (Google, GitHub, Facebook, OIDC) saved via Developer Console.
	if persistedConns, err := store.ListConnectors(ctx); err != nil {
		logger.Warn("failed to load persisted connectors", slog.Any("error", err))
	} else {
		for _, rec := range persistedConns {
			conn, err := factory.Build(ctx, connector.Spec{
				Type:   rec.Type,
				ID:     rec.ID,
				Name:   rec.Name,
				Config: json.RawMessage(rec.Config),
			})
			if err != nil {
				logger.Warn("skipping invalid persisted connector", slog.String("connector_id", rec.ID), slog.Any("error", err))
				continue
			}
			_ = reg.Upsert(conn)
		}
	}

	// 3. Parse durations and build Use-Case Services.
	signingExpiry, err := config.ParseDuration(cfg.Expiry.SigningKeys, 6*time.Hour)
	if err != nil {
		fatal(logger, "invalid signing_keys duration", err)
	}
	idTokenExpiry, err := config.ParseDuration(cfg.Expiry.IDTokens, 24*time.Hour)
	if err != nil {
		fatal(logger, "invalid id_tokens duration", err)
	}
	authReqExpiry, err := config.ParseDuration(cfg.Expiry.AuthRequests, 24*time.Hour)
	if err != nil {
		fatal(logger, "invalid auth_requests duration", err)
	}
	authCodeExpiry, err := config.ParseDuration(cfg.Expiry.AuthCodes, 5*time.Minute)
	if err != nil {
		fatal(logger, "invalid auth_codes duration", err)
	}
	deviceReqExpiry, err := config.ParseDuration(cfg.Expiry.DeviceRequests, 5*time.Minute)
	if err != nil {
		fatal(logger, "invalid device_requests duration", err)
	}
	devicePollInterval, err := config.ParseDuration(cfg.Expiry.DevicePollInterval, 5*time.Second)
	if err != nil {
		fatal(logger, "invalid device_poll_interval duration", err)
	}
	reuseWindow, err := config.ParseDuration(cfg.Expiry.RefreshTokenReuseWindow, 3*time.Second)
	if err != nil {
		fatal(logger, "invalid refresh_token_reuse_window duration", err)
	}
	refreshLife, err := config.ParseDuration(cfg.Expiry.RefreshTokenLifetime, 720*time.Hour)
	if err != nil {
		fatal(logger, "invalid refresh_token_lifetime duration", err)
	}

	webhookDispatcher := webhook.NewDispatcher(cfg.Webhooks, nil, logger)

	authSvc, err := service.NewAuthService(ctx, service.Options{
		Issuer:                   cfg.Issuer,
		SkipApprovalScreen:       cfg.SkipApproval,
		SigningKeysExpiry:        signingExpiry,
		IDTokensValidFor:         idTokenExpiry,
		AuthRequestsValidFor:     authReqExpiry,
		AuthCodesValidFor:        authCodeExpiry,
		DeviceRequestsValidFor:   deviceReqExpiry,
		DevicePollInterval:       devicePollInterval,
		RefreshTokenReuseWindow:  reuseWindow,
		RefreshTokenAbsoluteLife: refreshLife,
		PasswordConnectorID:      cfg.PasswordConnector,
		Revocation:               revStore,
		Webhooks:                 webhookDispatcher,
		Logger:                   logger,
	}, store, reg)
	if err != nil {
		fatal(logger, "failed to init auth service", err)
	}
	authSvc.StartBackgroundLoops(ctx, time.Minute)

	adminSvc := service.NewAdminService(store, authSvc, "1.0.0-clean")
	var orgSvc *service.OrgService
	if orgStore, ok := baseStore.(domain.OrgStore); ok {
		orgSvc = service.NewOrgService(orgStore)
	}

	// 4. Public OIDC/OAuth2 HTTP Server + Developer Console (/console) + Prometheus (/metrics)
	// Wrapped with Resilience (rate-limiting, load-shedding, max-body, Prometheus latency)
	// and Observability (Request-ID, structured access log, panic recovery).
	metrics := observability.NewMetrics()
	oidcHandler := httpadapter.NewServer(authSvc, cfg.FrontendName)
	consoleHandler := console.NewHandler(authSvc, adminSvc, orgSvc, cfg.FrontendName, cfg.Issuer, cfg.AdminToken)
	consoleHandler.ConfigureMonitoring(metrics, cfg.SuperAdminEmails, cfg.Storage.Type, cfg.Revocation.Type)

	rootMux := http.NewServeMux()
	rootMux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/console", http.StatusFound)
	})
	rootMux.Handle("GET /metrics", metrics.Handler())
	rootMux.Handle("/docs", consoleHandler)
	rootMux.Handle("/console", consoleHandler)
	rootMux.Handle("/console/", consoleHandler)
	rootMux.Handle("/", oidcHandler)

	// Mount Remote Streamable HTTP MCP Server at /mcp (protected by ADMIN_TOKEN).
	mcpHandler := mcp.NewServer(mcp.Config{
		BaseURL:    cfg.Issuer,
		AdminToken: cfg.AdminToken,
		GuidePath:  "AI_GUIDE.md",
	}, mcp.NewInProcessClient(rootMux))
	rootMux.Handle("/mcp", mcpHandler)

	resilientHandler := observability.ResilienceMiddleware(observability.ResilienceConfig{
		MaxInFlight:  200,
		MaxBodyBytes: 1 << 20,
		RateLimitRPS: 120,
		RateWindow:   time.Minute,
		Metrics:      metrics,
	}, rootMux)
	publicHandler := observability.HTTPMiddleware(logger, "oidc-http", resilientHandler)
	publicSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           publicHandler,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		logger.Info("public OIDC server started",
			slog.String("addr", cfg.ListenAddr),
			slog.String("issuer", cfg.Issuer),
			slog.String("storage", cfg.Storage.Type),
			slog.String("revocation", cfg.Revocation.Type),
		)
		if err := publicSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatal(logger, "public http server error", err)
		}
	}()

	// 5. Internal Admin Management API Server (optional).
	var adminSrv *http.Server
	if cfg.AdminListenAddr != "" {
		adminHandler := observability.HTTPMiddleware(logger, "admin-api", adminadapter.NewServer(adminSvc, cfg.AdminToken))
		adminSrv = &http.Server{
			Addr:              cfg.AdminListenAddr,
			Handler:           adminHandler,
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			logger.Info("admin management API started", slog.String("addr", cfg.AdminListenAddr))
			if err := adminSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				fatal(logger, "admin http server error", err)
			}
		}()
	}

	// 5b. Internal gRPC Management API Server with TLS / mTLS (optional).
	var grpcSrv *http.Server
	if cfg.GRPC.Addr != "" {
		tlsCfg, err := grpcserver.BuildTLSConfig(cfg.GRPC)
		if err != nil {
			fatal(logger, "failed to configure gRPC TLS/mTLS", err)
		}
		grpcSvc := grpcserver.NewServer(adminSvc)
		grpcSvc.SetMetrics(metrics)
		grpcHandler := observability.HTTPMiddleware(logger, "grpc-api", grpcSvc)
		grpcSrv = &http.Server{
			Addr:              cfg.GRPC.Addr,
			Handler:           grpcHandler,
			TLSConfig:         tlsCfg,
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			logger.Info("gRPC management API started",
				slog.String("addr", cfg.GRPC.Addr),
				slog.Bool("tls", tlsCfg != nil),
				slog.Bool("mtls", cfg.GRPC.TLSClientCA != ""),
			)
			var serveErr error
			if tlsCfg != nil {
				serveErr = grpcSrv.ListenAndServeTLS("", "")
			} else {
				serveErr = grpcSrv.ListenAndServe()
			}
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				fatal(logger, "grpc server error", serveErr)
			}
		}()
	}

	<-ctx.Done()
	logger.Info("shutdown signal received, draining connections...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = publicSrv.Shutdown(shutdownCtx)
	if adminSrv != nil {
		_ = adminSrv.Shutdown(shutdownCtx)
	}
	if grpcSrv != nil {
		_ = grpcSrv.Shutdown(shutdownCtx)
	}
	logger.Info("server stopped cleanly")
}

func initStorage(ctx context.Context, sc config.StorageConfig, skipEphemeral bool) (domain.Storage, func(), error) {
	switch sc.Type {
	case "", "memory":
		return memory.New(), func() {}, nil
	case "sqlite", "postgres", "mysql":
		driver := sc.Driver
		if driver == "" {
			driver = sc.Type
		}
		db, err := sql.Open(driver, sc.DSN)
		if err != nil {
			return nil, func() {}, err
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(5 * time.Minute)
		st := sqlstore.New(db, sqlstore.Dialect(sc.Type))
		st.SetSkipEphemeral(skipEphemeral)
		if err := st.Migrate(ctx); err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return st, func() { _ = db.Close() }, nil
	default:
		return nil, func() {}, errors.New("unsupported storage type: " + sc.Type)
	}
}

func initRevocation(ctx context.Context, logger *slog.Logger, rc config.RevocationConfig) (domain.RevocationStore, func(), error) {
	switch rc.Type {
	case "", "memory":
		return memrevocation.New(nil), func() {}, nil
	case "redis":
		st, err := redisrevocation.New(ctx, rc.Redis)
		if err != nil {
			return nil, func() {}, err
		}
		logger.Info("connected to Redis revocation store",
			slog.String("addr", rc.Redis.Addr),
			slog.String("key_prefix", rc.Redis.KeyPrefix),
		)
		return st, func() { _ = st.Close() }, nil
	case "upstash":
		st, err := upstash.New(ctx, rc.Upstash, nil)
		if err != nil {
			return nil, func() {}, err
		}
		logger.Info("connected to Upstash Redis REST revocation store",
			slog.String("key_prefix", rc.Upstash.KeyPrefix),
		)
		return st, func() {}, nil
	default:
		return nil, func() {}, errors.New("unsupported revocation store type: " + rc.Type)
	}
}
