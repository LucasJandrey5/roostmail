package providers

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	remote "roostmail/backend/internal/integrations/resend"
)

// Domain belongs to the installation's Resend notice sender, never a mail source.
type Domain struct {
	ID           string        `json:"id"`
	ConnectionID string        `json:"connection_id"`
	ProviderID   string        `json:"provider_id"`
	Name         string        `json:"name"`
	Region       string        `json:"region"`
	Snapshot     remote.Domain `json:"snapshot"`
	Lifecycle    string        `json:"lifecycle"`
	ErrorCode    string        `json:"error_code"`
}

const domainColumns = `id::text,connection_id::text,provider_id,name,region,snapshot,lifecycle,error_code`

func scanDomain(row pgx.Row) (Domain, error) {
	var d Domain
	err := row.Scan(&d.ID, &d.ConnectionID, &d.ProviderID, &d.Name, &d.Region, &d.Snapshot, &d.Lifecycle, &d.ErrorCode)
	return d, dbError(err)
}
func sendingReady(d remote.Domain) bool {
	if d.Capabilities.Sending != "enabled" {
		return false
	}
	if d.Status == "verified" {
		return true
	}
	dkim, spf := false, false
	for _, r := range d.Records {
		if r.Status == "verified" {
			switch strings.ToUpper(r.Record) {
			case "DKIM":
				dkim = true
			case "SPF":
				spf = true
			}
		}
	}
	return dkim && spf
}

// SenderDomains refreshes a bounded, read-only catalog explicitly on demand.
// No background domain synchronization, remote provisioning, or DNS edits remain.
func (s *Service) SenderDomains(ctx context.Context, actor, cid string) (Page[Domain], error) {
	out := Page[Domain]{Items: []Domain{}}
	if err := s.requireAdmin(ctx, actor); err != nil {
		return out, err
	}
	var provider Provider
	if err := s.db.QueryRow(ctx, `SELECT provider FROM provider_connections WHERE id=$1::uuid`, cid).Scan(&provider); err != nil {
		return out, dbError(err)
	}
	if provider != Resend {
		return out, errCode("provider_invalid_input")
	}
	key, generation, err := s.credential(ctx, cid)
	if err != nil {
		return out, err
	}
	domains := []remote.Domain{}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; ; page++ {
		if page >= 100 {
			return out, errCode("provider_discovery_limit")
		}
		result, e := s.resendSender.Domains(ctx, key, cursor)
		if e != nil {
			return out, e
		}
		for _, d := range result.Data {
			if !uuidPattern.MatchString(d.ID) || d.Name == "" || seen[d.ID] {
				return out, errCode("provider_response")
			}
			seen[d.ID] = true
			domains = append(domains, d)
		}
		if !result.HasMore {
			break
		}
		if len(result.Data) == 0 {
			return out, errCode("provider_response")
		}
		cursor = result.Data[len(result.Data)-1].ID
	}
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = s.lockConnection(ctx, tx, cid, generation); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE resend_sender_domains SET lifecycle='suspended' WHERE connection_id=$1::uuid`, cid); err != nil {
		return out, err
	}
	for _, d := range domains {
		snapshot, e := json.Marshal(d)
		if e != nil {
			return out, e
		}
		saved, e := scanDomain(tx.QueryRow(ctx, `INSERT INTO resend_sender_domains(connection_id,provider_id,name,region,snapshot) VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT(connection_id,provider_id) DO UPDATE SET name=EXCLUDED.name,region=EXCLUDED.region,snapshot=EXCLUDED.snapshot,lifecycle='active',synced_at=now(),error_code='' RETURNING `+domainColumns, cid, d.ID, d.Name, d.Region, snapshot))
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, saved)
	}
	return out, tx.Commit(ctx)
}
