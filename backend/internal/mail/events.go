package mail

import (
	"context"
	"io"
	"net/http"
	"time"

	"roostmail/backend/internal/auth"
)

func (h *Handler) streamAuthority(r *http.Request, inbox string) error {
	u, err := h.auth.StreamUser(r)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	tx, _, err := h.service.begin(ctx, u.ID, inbox, false)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (h *Handler) events(w http.ResponseWriter, r *http.Request, u auth.User) {
	inbox := r.PathValue("id")
	if err := h.streamAuthority(r, inbox); err != nil {
		h.failure(w, errNotFound)
		return
	}
	if h.changes == nil {
		h.failure(w, context.Canceled)
		return
	}
	sub, release := h.changes.subscribe(u.ID, inbox)
	if sub == nil {
		h.failure(w, context.Canceled)
		return
	}
	defer release()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	control := http.NewResponseController(w)
	write := func(frame string) bool {
		if err := control.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return false
		}
		if _, err := io.WriteString(w, frame); err != nil {
			return false
		}
		return control.Flush() == nil
	}
	// Reconnects intentionally request a refresh: notifications are hints, not a
	// replay log. No event contains an ID, content, count or provider credential.
	if !write("retry: 3000\nevent: dirty\ndata: {}\n\n") {
		return
	}
	defer control.SetWriteDeadline(time.Time{})
	coalesce := time.NewTicker(500 * time.Millisecond)
	defer coalesce.Stop()
	heartbeat := time.NewTicker(5 * time.Second)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(45 * time.Second)
	defer lifetime.Stop()
	dirty := false
	for {
		select {
		case <-r.Context().Done():
			return
		case <-lifetime.C:
			return
		case <-sub.wake:
			dirty = true
		case <-coalesce.C:
			if !dirty {
				continue
			}
			if h.streamAuthority(r, inbox) != nil {
				write("event: unavailable\ndata: {}\n\n")
				return
			}
			dirty = false
			if !write("event: dirty\ndata: {}\n\n") {
				return
			}
		case <-heartbeat.C:
			if h.streamAuthority(r, inbox) != nil {
				write("event: unavailable\ndata: {}\n\n")
				return
			}
			if !write(": heartbeat\n\n") {
				return
			}
		}
	}
}
