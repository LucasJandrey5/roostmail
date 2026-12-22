package providers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/platform/secretbox"
)

func callbackPurpose(sid string) string {
	return "roostmail/hostinger/webhook/v1/" + strings.ToLower(sid)
}
func publicCallbackOrigin(origin string) string {
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" {
		return ""
	}
	h := u.Hostname()
	if net.ParseIP(h) != nil || !strings.Contains(h, ".") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".internal") {
		return ""
	}
	return u.String()
}
func (s *Service) hostingerWebhook(ctx context.Context, j hostingerJob, token, origin string) (delay time.Duration, result error) {
	delay = 5 * time.Minute
	defer func() {
		if result != nil {
			_, _ = s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET receiving_mode='polling',callback_error=$3,webhook_verified_at=NULL FROM mail_sources m,provider_connections c WHERE h.source_id=$1::uuid AND m.id=h.source_id AND m.generation=$2 AND c.id=m.connection_id AND c.generation=$4`, j.SID, j.SourceGeneration, safeCode(result), j.Generation)
		}
	}()
	origin = publicCallbackOrigin(origin)
	if origin == "" {
		return delay, errCode("hostinger_https_required")
	}
	var owner, remoteID, storedURL string
	var encrypted []byte
	e := s.db.QueryRow(ctx, `SELECT ownership_id::text,webhook_id,webhook_url,webhook_secret FROM hostinger_mailboxes WHERE source_id=$1::uuid`, j.SID).Scan(&owner, &remoteID, &storedURL, &encrypted)
	if e != nil {
		return delay, e
	}
	endpoint := origin + "/api/v1/webhooks/hostinger/" + j.SID + "/" + owner
	name := "RoostMail " + owner
	var owned *host.Webhook
	matches := []host.Webhook{}
	for page := 1; page <= 100; page++ {
		p, err := s.hostinger.Webhooks(ctx, token, j.Remote, page)
		if err != nil {
			return delay, err
		}
		for _, w := range p.Data {
			if w.Name == name && w.AccountID == j.Remote && (w.URL == endpoint || (storedURL != "" && w.URL == storedURL && w.ID == remoteID)) {
				matches = append(matches, w)
			}
		}

		if p.Pagination.TotalPages <= page {
			break
		}
		if page == 100 {
			return delay, errCode("provider_discovery_limit")
		}
	}
	if len(matches) > 0 {
		sort.Slice(matches, func(i, k int) bool {
			if matches[i].ID == remoteID {
				return true
			}
			if matches[k].ID == remoteID {
				return false
			}
			return matches[i].ID < matches[k].ID
		})
		owned = &matches[0]
		// Remove only duplicates carrying this exact precommitted ownership identity.
		for _, extra := range matches[1:] {
			if extra.ID == owned.ID {
				continue
			}
			if e = s.hostinger.DeleteWebhook(ctx, token, j.Remote, extra.ID); e != nil {
				return delay, e
			}
		}
		if owned.URL != endpoint {
			if e = s.hostinger.SetWebhookURL(ctx, token, j.Remote, owned.ID, endpoint); e != nil {
				return delay, e
			}
			owned.URL = endpoint
		}
	}
	if owned == nil {
		w, err := s.hostinger.CreateWebhook(ctx, token, j.Remote, name, endpoint)
		if err != nil {
			return delay, err
		}
		owned = &w
		// A lost response/crash leaves an owned disabled subscription. Next run finds
		// it by the precommitted identity and regenerates its one-time secret.
		encrypted = nil
	}
	if owned.AccountID != j.Remote || owned.URL != endpoint || owned.Name != name || owned.ID == "" {
		return delay, errCode("provider_response")
	}
	secret := ""
	if remoteID == owned.ID && storedURL == endpoint && len(encrypted) > 0 {
		secret, e = secretbox.Open(s.key, callbackPurpose(j.SID), encrypted)
		if e != nil {
			secret = ""
		}
	}
	if secret == "" {
		secret = owned.Secret
		if secret == "" {
			w, err := s.hostinger.RegenerateSecret(ctx, token, j.Remote, owned.ID)
			if err != nil {
				return delay, err
			}
			secret = w.Secret
		}
		if secret == "" {
			return delay, errCode("provider_response")
		}
		encrypted, e = secretbox.Seal(s.key, callbackPurpose(j.SID), secret)
		if e != nil {
			return delay, e
		}
		tag, err := s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET webhook_id=$3,webhook_url=$4,webhook_secret=$5,webhook_verified_at=NULL,receiving_mode='polling' FROM mail_sources m,provider_connections c WHERE h.source_id=$1::uuid AND m.id=h.source_id AND m.generation=$2 AND c.id=m.connection_id AND c.generation=$6 AND c.status='connected'`, j.SID, j.SourceGeneration, owned.ID, endpoint, encrypted, j.Generation)
		if err != nil {
			return delay, err
		}
		if tag.RowsAffected() != 1 {
			return delay, errCode("provider_connection_changed")
		}
	}
	if e = s.hostinger.EnableWebhook(ctx, token, j.Remote, owned.ID); e != nil {
		return delay, e
	}
	if e = s.hostinger.TestWebhook(ctx, token, j.Remote, owned.ID); e != nil {
		return delay, e
	}
	_, e = s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET receiving_mode='webhook',callback_error='',webhook_verified_at=now() FROM mail_sources m,provider_connections c WHERE h.source_id=$1::uuid AND m.id=h.source_id AND m.generation=$2 AND c.id=m.connection_id AND c.generation=$3`, j.SID, j.SourceGeneration, j.Generation)
	return delay, e
}

// hostingerCallback intentionally treats the undocumented JSON payload as an
// opaque wake-up hint. It consumes no event IDs, UIDs, URLs or message content.
// Authentication and the pre-bound URL determine the sole mailbox to reconcile.
func (h *Handler) hostingerCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sid, owner := r.PathValue("sid"), r.PathValue("owner")
	if !uuidPattern.MatchString(sid) || !uuidPattern.MatchString(owner) {
		w.WriteHeader(404)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var encrypted []byte
	var valid bool
	e := h.service.db.QueryRow(ctx, `SELECT h.webhook_secret,h.available AND c.status='connected' AND c.credential IS NOT NULL FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id JOIN provider_connections c ON c.id=s.connection_id WHERE h.source_id=$1::uuid AND h.ownership_id=$2::uuid`, sid, owner).Scan(&encrypted, &valid)
	if e != nil || !valid || len(encrypted) == 0 {
		w.WriteHeader(401)
		return
	}
	secret, e := secretbox.Open(h.service.key, callbackPurpose(sid), encrypted)
	if e != nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1 {
		w.WriteHeader(401)
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if e != nil {
		w.WriteHeader(413)
		return
	}
	if !json.Valid(body) {
		w.WriteHeader(400)
		return
	}
	// Durable coalescing persists work before returning success. A duplicate never
	// creates another message and a callback during a lease cannot be lost.
	tx, e := h.service.db.Begin(ctx)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `UPDATE hostinger_mailboxes SET last_callback_at=now() WHERE source_id=$1::uuid`, sid)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	tag, e := tx.Exec(ctx, `UPDATE hostinger_jobs j SET requested=requested+1,due_at=LEAST(due_at,now()) FROM mail_sources s,provider_connections c WHERE j.source_id=$1::uuid AND j.kind='receiving' AND s.id=j.source_id AND s.generation=j.source_generation AND c.id=j.connection_id AND c.generation=j.generation AND c.status='connected'`, sid)
	if e != nil || tag.RowsAffected() != 1 {
		w.WriteHeader(503)
		return
	}
	_, e = tx.Exec(ctx, `SELECT pg_notify('roostmail_hostinger_wake','')`)
	if e != nil || tx.Commit(ctx) != nil {
		w.WriteHeader(503)
		return
	}
	w.WriteHeader(204)
}
