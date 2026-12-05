package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/inboxes"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailavatars"
	"roostmail/backend/internal/mailfiles"
	"roostmail/backend/internal/providers"
	"time"

	"roostmail/backend/internal/platform/config"
	"roostmail/backend/internal/platform/connections"
	"roostmail/backend/internal/platform/health"
)

func RunAPI(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	clients, err := connections.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer clients.Close()
	var files mail.FileStore
	if cfg.AttachmentDir != "" {
		store, err := mailfiles.Open(cfg.AttachmentDir, cfg.AttachmentQuota, cfg.AttachmentReserve)
		if err != nil {
			return err
		}
		defer store.Close()
		files = store
	}

	checker := health.Checker{Timeout: 2 * time.Second, Checks: map[string]health.Check{
		"postgresql": clients.Database.Ping,
		"redis":      func(ctx context.Context) error { return clients.Redis.Ping(ctx).Err() },
		"worker": func(ctx context.Context) error {
			var active bool
			err := clients.Database.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM runtime_heartbeats WHERE service = 'worker'
				AND last_seen_at > CURRENT_TIMESTAMP - INTERVAL '30 seconds'
			)`).Scan(&active)
			if err != nil || !active {
				return errors.New("worker heartbeat unavailable")
			}
			return nil
		},
	}}
	authentication, err := auth.New(ctx, clients.Database, clients.Redis, auth.Options{Origin: cfg.AppOrigin, Secure: cfg.CookieSecure, TrustedProxies: cfg.TrustedProxies, TOTPKey: cfg.TOTPKey}, logger)
	if err != nil {
		return err
	}
	changes := mail.NewChanges()
	streamCtx, stopStreams := context.WithCancel(ctx)
	streamDone := make(chan struct{})
	go func() { defer close(streamDone); changes.Run(streamCtx, clients.Database) }()
	defer func() { stopStreams(); <-streamDone }()
	server := &http.Server{
		Addr: cfg.Address, Handler: Router(checker, authentication, inboxes.New(inboxes.NewService(clients.Database), authentication, logger), providers.New(providers.NewService(clients.Database, clients.Redis, cfg.ProviderKey), authentication, logger), mail.New(mail.NewService(clients.Database, cfg.ProviderKey).WithFiles(files), authentication, logger, changes).WithAvatars(mailavatars.New(clients.Redis))),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	logger.Info("API listening", "address", cfg.Address)
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

type RouteRegistrar interface{ Register(*http.ServeMux) }

func Router(checker health.Checker, features ...RouteRegistrar) http.Handler {
	mux := http.NewServeMux()
	for _, handler := range features {
		handler.Register(mux)
	}
	mux.HandleFunc("GET /api/v1/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.Handle("GET /api/v1/health/ready", checker)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "not_found", "message": "This endpoint does not exist."})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
