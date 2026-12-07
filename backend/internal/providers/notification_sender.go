package providers

import (
	"context"
	"encoding/json"
	"net/mail"
	"strings"

	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/notifications"
)

type NotificationSettings struct {
	Enabled        bool   `json:"enabled"`
	SourceID       string `json:"source_id,omitempty"`
	ConnectionID   string `json:"connection_id,omitempty"`
	DomainID       string `json:"domain_id,omitempty"`
	LocalPart      string `json:"local_part"`
	FromAddress    string `json:"from_address"`
	ConnectionName string `json:"connection_name"`
	DomainName     string `json:"domain_name"`
	Version        int64  `json:"version"`
	Ready          bool   `json:"ready"`
	ErrorCode      string `json:"error_code"`
}
type NotificationSettingsInput struct {
	Enabled      bool   `json:"enabled"`
	ConnectionID string `json:"connection_id"`
	SourceID     string `json:"source_id"`
	DomainID     string `json:"domain_id"`
	LocalPart    string `json:"local_part"`
	Version      int64  `json:"version"`
	Password     string `json:"password"`
}

func (s *Service) NotificationSettings(ctx context.Context) (NotificationSettings, error) {
	var v NotificationSettings
	var snapshot []byte
	var lifecycle, status string
	var credential bool
	var mailboxReady bool
	err := s.db.QueryRow(ctx, `SELECT n.enabled,COALESCE(n.connection_id::text,''),COALESCE(n.domain_id::text,''),n.local_part,n.version,
      COALESCE(c.name,''),COALESCE(d.name,''),COALESCE(c.status,''),COALESCE(d.lifecycle,''),COALESCE(d.snapshot,'{}'::jsonb),COALESCE(octet_length(c.credential)>0,false),COALESCE(n.source_id::text,''),n.mailbox_address,
      COALESCE(m.generation=n.mailbox_generation AND a.address=n.mailbox_address AND i.active AND h.available AND m.sending_status IN ('pending','ready'),false)
      FROM notification_sender_settings n LEFT JOIN provider_connections c ON c.id=n.connection_id LEFT JOIN resend_sender_domains d ON d.id=n.domain_id LEFT JOIN mail_sources m ON m.id=n.source_id LEFT JOIN inboxes i ON i.id=m.inbox_id LEFT JOIN inbox_addresses a ON a.inbox_id=i.id LEFT JOIN hostinger_mailboxes h ON h.source_id=m.id WHERE n.singleton`).Scan(&v.Enabled, &v.ConnectionID, &v.DomainID, &v.LocalPart, &v.Version, &v.ConnectionName, &v.DomainName, &status, &lifecycle, &snapshot, &credential, &v.SourceID, &v.FromAddress, &mailboxReady)
	if err != nil {
		return v, err
	}
	if v.DomainName != "" && v.LocalPart != "" {
		v.FromAddress = v.LocalPart + "@" + v.DomainName
	}
	v.ErrorCode = "notification_disabled"
	if !v.Enabled {
		return v, nil
	}
	var domain remote.Domain
	_ = json.Unmarshal(snapshot, &domain)
	v.ErrorCode = "notification_sender_unavailable"
	if (v.SourceID == "" && lifecycle == "active" && sendingReady(domain)) || (v.SourceID != "" && mailboxReady) {
		v.Ready = true
		v.ErrorCode = ""
	}
	if !credential || status != "connected" {
		v.Ready = false
		v.ErrorCode = "provider_disconnected"
	}
	if len(s.key) != 32 {
		v.Ready = false
		v.ErrorCode = "provider_key_missing"
	}
	return v, nil
}

func (s *Service) SaveNotificationSettings(ctx context.Context, actor string, in NotificationSettingsInput) (NotificationSettings, error) {
	// Validate authority before a read-only provider check, then recheck under
	// lock after that check. Never trust the browser's domain/account pairing.
	var admin bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1::uuid AND active AND role='admin')`, actor).Scan(&admin); err != nil {
		return NotificationSettings{}, err
	}
	if !admin {
		return NotificationSettings{}, errCode("forbidden")
	}
	in.LocalPart = strings.ToLower(strings.TrimSpace(in.LocalPart))
	if in.Version < 1 {
		return NotificationSettings{}, errCode("notification_settings_changed")
	}
	var generation int64
	var remoteID, domainName string
	var verifiedSnapshot []byte
	var mailbox notificationMailbox
	if in.Enabled && in.SourceID != "" {
		if !uuidPattern.MatchString(in.ConnectionID) || !uuidPattern.MatchString(in.SourceID) || in.DomainID != "" || in.LocalPart != "" {
			return NotificationSettings{}, errCode("notification_sender_invalid")
		}
		var err error
		mailbox, err = s.notificationMailbox(ctx, s.db, in.ConnectionID, in.SourceID, false)
		if err != nil {
			return NotificationSettings{}, err
		}
		key, gen, err := s.credential(ctx, in.ConnectionID)
		if err != nil {
			return NotificationSettings{}, err
		}
		generation = gen
		account, err := s.hostinger.Account(ctx, key)
		if err != nil {
			return NotificationSettings{}, err
		}
		found := false
		for _, b := range account.Mailboxes {
			if b.ResourceID == mailbox.RemoteID && strings.EqualFold(b.Address, mailbox.Address) {
				found = true
				break
			}
		}
		if !found {
			return NotificationSettings{}, errCode("notification_sender_unavailable")
		}
	} else if in.Enabled {
		if !uuidPattern.MatchString(in.ConnectionID) || !uuidPattern.MatchString(in.DomainID) || len(in.LocalPart) < 1 || len(in.LocalPart) > 64 || !localPattern.MatchString(in.LocalPart) || strings.HasPrefix(in.LocalPart, ".") || strings.HasSuffix(in.LocalPart, ".") || strings.Contains(in.LocalPart, "..") {
			return NotificationSettings{}, errCode("notification_sender_invalid")
		}
		var key string
		var err error
		key, generation, err = s.credential(ctx, in.ConnectionID)
		if err != nil {
			return NotificationSettings{}, err
		}
		err = s.db.QueryRow(ctx, `SELECT provider_id,name FROM resend_sender_domains WHERE id=$1::uuid AND connection_id=$2::uuid AND lifecycle='active' AND EXISTS(SELECT 1 FROM provider_connections WHERE id=$2::uuid AND provider='resend')`, in.DomainID, in.ConnectionID).Scan(&remoteID, &domainName)
		if err != nil {
			return NotificationSettings{}, dbError(err)
		}
		if len(in.LocalPart)+len(domainName)+1 > 254 {
			return NotificationSettings{}, errCode("notification_sender_invalid")
		}
		domain, err := s.resendSender.Domain(ctx, key, remoteID)
		if err != nil {
			return NotificationSettings{}, err
		}
		if domain.ID != remoteID || domain.Name != domainName || !sendingReady(domain) {
			return NotificationSettings{}, errCode("notification_domain_not_ready")
		}
		verifiedSnapshot, err = json.Marshal(domain)
		if err != nil {
			return NotificationSettings{}, err
		}
	}
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return NotificationSettings{}, err
	}
	defer tx.Rollback(ctx)
	var currentVersion int64
	var oldConnection string
	if err = tx.QueryRow(ctx, `SELECT version,COALESCE(connection_id::text,'') FROM notification_sender_settings WHERE singleton FOR UPDATE`).Scan(&currentVersion, &oldConnection); err != nil {
		return NotificationSettings{}, err
	}
	if currentVersion != in.Version {
		return NotificationSettings{}, errCode("notification_settings_changed")
	}
	if oldConnection != "" {
		if err = s.lockConnection(ctx, tx, oldConnection, 0); err != nil {
			return NotificationSettings{}, err
		}
	}
	if in.Enabled {
		if err = s.lockConnection(ctx, tx, in.ConnectionID, generation); err != nil {
			return NotificationSettings{}, err
		}
		if in.SourceID != "" {
			current, e := s.notificationMailbox(ctx, tx, in.ConnectionID, in.SourceID, true)
			if e != nil {
				return NotificationSettings{}, e
			}
			if current != mailbox {
				return NotificationSettings{}, errCode("provider_connection_changed")
			}
			_, err = tx.Exec(ctx, `UPDATE notification_sender_settings SET enabled=true,connection_id=$1::uuid,source_id=$2::uuid,mailbox_generation=$3,mailbox_address=$4,domain_id=NULL,local_part='',version=version+1,updated_by=$5::uuid,updated_at=now() WHERE singleton`, in.ConnectionID, in.SourceID, mailbox.Generation, mailbox.Address, actor)
		} else {
			var currentID, currentName string
			if err = tx.QueryRow(ctx, `SELECT provider_id,name FROM resend_sender_domains WHERE id=$1::uuid AND connection_id=$2::uuid AND lifecycle='active' AND EXISTS(SELECT 1 FROM provider_connections WHERE id=$2::uuid AND provider='resend') FOR SHARE`, in.DomainID, in.ConnectionID).Scan(&currentID, &currentName); err != nil {
				return NotificationSettings{}, dbError(err)
			}
			if currentID != remoteID || currentName != domainName {
				return NotificationSettings{}, errCode("provider_connection_changed")
			}
			if _, err = tx.Exec(ctx, `UPDATE resend_sender_domains SET snapshot=$2::jsonb,synced_at=now(),error_code='' WHERE id=$1::uuid`, in.DomainID, verifiedSnapshot); err != nil {
				return NotificationSettings{}, err
			}
			_, err = tx.Exec(ctx, `UPDATE notification_sender_settings SET enabled=true,source_id=NULL,mailbox_generation=NULL,mailbox_address='',connection_id=$1::uuid,domain_id=$2::uuid,local_part=$3,version=version+1,updated_by=$4::uuid,updated_at=now() WHERE singleton`, in.ConnectionID, in.DomainID, in.LocalPart, actor)
		}
	} else {
		_, err = tx.Exec(ctx, `UPDATE notification_sender_settings SET enabled=false,version=version+1,updated_by=$1::uuid,updated_at=now() WHERE singleton`, actor)
	}
	if err != nil {
		return NotificationSettings{}, err
	}
	auditConnection := oldConnection
	if in.Enabled {
		auditConnection = in.ConnectionID
	}
	if auditConnection != "" {
		if err = audit(ctx, tx, actor, auditConnection, "notification_sender_updated", "succeeded"); err != nil {
			return NotificationSettings{}, err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE login_notifications SET state='cancelled',error_code='notification_sender_changed',lease_token=NULL,lease_until=NULL WHERE state IN ('queued','running') AND sender_version<>$1`, currentVersion+1); err != nil {
		return NotificationSettings{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return NotificationSettings{}, err
	}
	return s.NotificationSettings(ctx)
}

func (s *Service) AcquireNotification(ctx context.Context, version, generation int64) (notifications.Delivery, error) {
	var d notifications.Delivery
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return d, err
	}
	defer tx.Rollback(ctx)
	var enabled bool
	var local, domainID, sourceID, mailboxAddress string
	var mailboxGeneration int64
	var currentVersion int64
	err = tx.QueryRow(ctx, `SELECT enabled,version,COALESCE(connection_id::text,''),COALESCE(domain_id::text,''),local_part,COALESCE(source_id::text,''),COALESCE(mailbox_generation,0),mailbox_address FROM notification_sender_settings WHERE singleton FOR SHARE`).Scan(&enabled, &currentVersion, &d.ConnectionID, &domainID, &local, &sourceID, &mailboxGeneration, &mailboxAddress)
	if err != nil {
		return d, err
	}
	if !enabled || version != currentVersion {
		return d, &notifications.SourceError{Code: "notification_sender_changed"}
	}
	if len(s.key) != 32 {
		return d, &notifications.SourceError{Code: "provider_key_missing", Retry: true}
	}
	var encrypted, snapshot []byte
	var status, name, lifecycle string
	var busy bool
	err = tx.QueryRow(ctx, `SELECT generation,credential,status,COALESCE(mail_lease_until>now(),false),provider FROM provider_connections WHERE id=$1::uuid FOR UPDATE`, d.ConnectionID).Scan(&d.Generation, &encrypted, &status, &busy, &d.Provider)
	if err != nil {
		return d, err
	}
	if generation != 0 && generation != d.Generation {
		return d, &notifications.SourceError{Code: "provider_connection_changed"}
	}
	if busy {
		return d, &notifications.SourceError{Code: "provider_busy", Retry: true}
	}
	if status != "connected" || len(encrypted) == 0 {
		return d, &notifications.SourceError{Code: "provider_disconnected", Retry: true}
	}
	if sourceID != "" {
		mailbox, e := s.notificationMailbox(ctx, tx, d.ConnectionID, sourceID, true)
		if e != nil || mailbox.Generation != mailboxGeneration || mailbox.Address != mailboxAddress {
			return d, &notifications.SourceError{Code: "notification_sender_unavailable", Retry: true}
		}
		d.MailboxID = mailbox.RemoteID
		d.From = (&mail.Address{Name: "RoostMail", Address: mailbox.Address}).String()
		d.NonIdempotent = true
	} else {
		if d.Provider != string(Resend) {
			return d, &notifications.SourceError{Code: "notification_sender_unavailable"}
		}
		err = tx.QueryRow(ctx, `SELECT name,lifecycle,snapshot FROM resend_sender_domains WHERE id=$1::uuid AND connection_id=$2::uuid FOR SHARE`, domainID, d.ConnectionID).Scan(&name, &lifecycle, &snapshot)
		if err != nil {
			return d, err
		}
		var domain remote.Domain
		_ = json.Unmarshal(snapshot, &domain)
		if lifecycle != "active" || !sendingReady(domain) {
			return d, &notifications.SourceError{Code: "notification_domain_not_ready", Retry: true}
		}
		d.From = (&mail.Address{Name: "RoostMail", Address: local + "@" + name}).String()
	}
	d.Key, err = unseal(s.key, d.ConnectionID, encrypted)
	if err != nil {
		return d, err
	}
	d.LeaseToken = id()
	_, err = tx.Exec(ctx, `UPDATE provider_connections SET mail_lease_token=$2::uuid,mail_lease_until=now()+INTERVAL '90 seconds' WHERE id=$1::uuid`, d.ConnectionID, d.LeaseToken)
	if err != nil {
		return d, err
	}
	return d, tx.Commit(ctx)
}
func (s *Service) ReleaseNotification(ctx context.Context, d notifications.Delivery) error {
	_, err := s.db.Exec(ctx, `UPDATE provider_connections SET mail_lease_token=NULL,mail_lease_until=NULL WHERE id=$1::uuid AND mail_lease_token=$2::uuid`, d.ConnectionID, d.LeaseToken)
	return err
}
