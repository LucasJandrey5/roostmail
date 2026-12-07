package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailavatars"
	"roostmail/backend/internal/mailfiles"
	"roostmail/backend/internal/notifications"
	"roostmail/backend/internal/platform/config"
	"roostmail/backend/internal/platform/connections"
	"roostmail/backend/internal/platform/signals"
	"roostmail/backend/internal/providers"
)

func RunWorker(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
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

	service := providers.NewService(clients.Database, clients.Redis, cfg.ProviderKey).WithFiles(files)
	mailService := mail.NewService(clients.Database, cfg.ProviderKey).WithFiles(files)
	notices := notifications.New(clients.Database, remote.New(providers.MailGate(clients.Redis)), service, cfg.AppOrigin, logger)
	workCtx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	done := make(chan struct{})
	defer func() { stopWork(); <-done }()
	var workers sync.WaitGroup
	defer func() { stopWork(); workers.Wait() }()
	workers.Add(1)
	go func() {
		defer workers.Done()
		for workCtx.Err() == nil {
			cleanup, cancel := context.WithTimeout(workCtx, 2*time.Minute)
			if err := mailService.CleanupFiles(cleanup); err != nil && workCtx.Err() == nil {
				logger.Warn("Attachment cleanup unavailable")
			}
			cancel()
			select {
			case <-workCtx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	}()
	workers.Add(1)
	go func() {
		defer workers.Done()
		mailavatars.New(clients.Redis).Run(workCtx)
	}()
	wakes := map[string]chan struct{}{}
	for _, lane := range []string{"discovery", "webhook", "receiving", "history", "content", "sending", "attachment-previews"} {
		wakes[lane] = make(chan struct{}, 2)
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		signals.Listen(workCtx, clients.Database, signals.Hostinger, func(string) {
			for _, wake := range wakes {
				for i := 0; i < cap(wake); i++ {
					select {
					case wake <- struct{}{}:
					default:
					}
				}
			}
		})
	}()
	for _, lane := range []string{"discovery", "webhook", "receiving", "receiving", "history", "content", "sending", "attachment-previews"} {
		lane := lane
		workers.Add(1)
		go func() {
			defer workers.Done()
			for workCtx.Err() == nil {
				var worked bool
				var err error
				if lane == "attachment-previews" {
					worked, err = service.ProcessAttachmentPreview(workCtx)
				} else if lane == "sending" {
					worked, err = service.ProcessHostingerOutgoing(workCtx)
				} else {
					worked, err = service.ProcessHostingerOne(workCtx, lane, cfg.HostingerCallbackOrigin)
				}
				if err != nil && workCtx.Err() == nil {
					logger.Warn("Hostinger processing unavailable", "lane", lane)
				}
				if !worked || err != nil {
					select {
					case <-workCtx.Done():
						return
					case <-wakes[lane]:
					case <-time.After(time.Second):
					}
				}
			}
		}()
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		for workCtx.Err() == nil {
			worked, err := mailService.ProcessSearchOne(workCtx)
			if err != nil && workCtx.Err() == nil {
				logger.Warn("Mail search indexing unavailable")
			}
			if !worked || err != nil {
				select {
				case <-workCtx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		}
	}()
	go func() {
		defer close(done)
		poll := time.NewTicker(time.Second)
		defer poll.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-poll.C:
			}
			if _, err := notices.ProcessOne(workCtx); err != nil && workCtx.Err() == nil {
				logger.Warn("Sign-in notification processing unavailable")
			}
		}
	}()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	logger.Info("Worker started", "mode", "mail-search-notifications-hostinger-and-avatars")
	for {
		pulseCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := clients.Database.Exec(pulseCtx, `INSERT INTO runtime_heartbeats (service, last_seen_at)
			VALUES ('worker', CURRENT_TIMESTAMP)
			ON CONFLICT (service) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at`)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("Worker heartbeat could not be persisted")
		}
		select {
		case <-ctx.Done():
			logger.Info("Worker stopped")
			return nil
		case <-ticker.C:
		}
	}
}
