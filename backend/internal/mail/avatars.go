package mail

import (
	"context"
	"net/http"

	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/mailavatars"
)

func avatarURL(m Message) *string {
	if m.From == nil || mailavatars.Domain(*m.From) == "" {
		return nil
	}
	return ptr("/api/v1/inboxes/" + m.InboxID + "/messages/" + m.ID + "/sender-avatar")
}

// Resolve only the sender of a currently authorized, locally stored message.
func (s *Service) senderDomain(ctx context.Context, actor, inbox, message string) (string, error) {
	if !validID(message) {
		return "", errNotFound
	}
	tx, _, err := s.begin(ctx, actor, inbox, false)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var from *string
	err = tx.QueryRow(ctx, `SELECT metadata->>'from' FROM mail_messages WHERE inbox_id=$1::uuid AND id=$2::uuid`, inbox, message).Scan(&from)
	if err != nil {
		return "", rowError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	if from == nil {
		return "", nil
	}
	return mailavatars.Domain(*from), nil
}

type avatarCache interface {
	Get(context.Context, string) ([]byte, bool, error)
}

func (h *Handler) WithAvatars(cache avatarCache) *Handler {
	h.avatars = cache
	return h
}

func (h *Handler) senderAvatar(w http.ResponseWriter, r *http.Request, user auth.User) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.URL.RawQuery != "" {
		h.failure(w, errInvalid)
		return
	}
	domain, err := h.service.senderDomain(r.Context(), user.ID, r.PathValue("id"), r.PathValue("message_id"))
	if err != nil {
		h.failure(w, err)
		return
	}
	if domain == "" || h.avatars == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	data, pending, err := h.avatars.Get(r.Context(), domain)
	if err != nil {
		h.failure(w, err)
		return
	}
	if pending {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if len(data) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
