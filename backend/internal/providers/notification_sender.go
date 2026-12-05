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
	err := s.db.QueryRow(ctx, `SELECT n.enabled,COALESCE(n.connection_id::text,''),COALESCE(n.domain_id::text,''),n.local_part,n.version,
      COALESCE(c.name,''),COALESCE(d.name,''),COALESCE(c.status,''),COALESCE(d.lifecycle,''),COALESCE(d.snapshot,'{}'::jsonb),COALESCE(octet_length(c.credential)>0,false)
      FROM notification_sender_settings n LEFT JOIN provider_connections c ON c.id=n.connection_id LEFT JOIN resend_sender_domains d ON d.id=n.domain_id WHERE n.singleton`).Scan(&v.Enabled, &v.ConnectionID, &v.DomainID, &v.LocalPart, &v.Version, &v.ConnectionName, &v.DomainName, &status, &lifecycle, &snapshot, &credential)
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
	v.ErrorCode = "notification_domain_not_ready"
	if lifecycle == "active" && sendingReady(domain) {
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
	if in.Enabled {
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
		_, err = tx.Exec(ctx, `UPDATE notification_sender_settings SET enabled=true,connection_id=$1::uuid,domain_id=$2::uuid,local_part=$3,version=version+1,updated_by=$4::uuid,updated_at=now() WHERE singleton`, in.ConnectionID, in.DomainID, in.LocalPart, actor)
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
	var local, domainID string
	var currentVersion int64
	err = tx.QueryRow(ctx, `SELECT enabled,version,COALESCE(connection_id::text,''),COALESCE(domain_id::text,''),local_part FROM notification_sender_settings WHERE singleton FOR SHARE`).Scan(&enabled, &currentVersion, &d.ConnectionID, &domainID, &local)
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
	err = tx.QueryRow(ctx, `SELECT c.generation,c.credential,c.status,COALESCE(c.mail_lease_until>now(),false),e.name,e.lifecycle,e.snapshot
      FROM provider_connections c JOIN resend_sender_domains e ON e.connection_id=c.id AND e.id=$2::uuid WHERE c.id=$1::uuid AND c.provider='resend' FOR UPDATE OF c FOR SHARE OF e`, d.ConnectionID, domainID).Scan(&d.Generation, &encrypted, &status, &busy, &name, &lifecycle, &snapshot)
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
	var domain remote.Domain
	_ = json.Unmarshal(snapshot, &domain)
	if lifecycle != "active" || !sendingReady(domain) {
		return d, &notifications.SourceError{Code: "notification_domain_not_ready", Retry: true}
	}
	d.Key, err = unseal(s.key, d.ConnectionID, encrypted)
	if err != nil {
		return d, err
	}
	d.From = (&mail.Address{Name: "RoostMail", Address: local + "@" + name}).String()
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
