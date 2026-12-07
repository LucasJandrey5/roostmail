package inboxes

import (
	"context"
	"roostmail/backend/db"
	"strings"
	"testing"
)

func seedConnection(t *testing.T, s *Service, provider string) string {
	t.Helper()
	var id string
	if err := s.db.QueryRow(context.Background(), `INSERT INTO provider_connections(provider,name,credential,fingerprint) VALUES($1,'Test connection','fixture',gen_random_uuid()::text) RETURNING id::text`, provider).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPostgresInboxRequiresConnection(t *testing.T) {
	s, _ := integration(t)
	ctx := context.Background()
	admin := seedUser(t, s, "admin")
	input := Input{Name: ptr("Support"), Address: ptr("support@example.test")}
	for _, id := range []*string{nil, ptr("invalid"), ptr("11111111-1111-4111-8111-111111111111")} {
		input.ConnectionID = id
		_, err := s.Create(ctx, admin, input)
		checkError(t, err, ErrConnection)
	}
	for _, provider := range []string{"hostinger", "resend"} {
		cid := seedConnection(t, s, provider)
		input.ConnectionID = &cid
		input.Address = ptr(provider + "@example.test")
		for _, status := range []string{"unavailable", "restricted", "disconnected"} {
			if _, err := s.db.Exec(ctx, `UPDATE provider_connections SET status=$2 WHERE id=$1::uuid`, cid, status); err != nil {
				t.Fatal(err)
			}
			_, err := s.Create(ctx, admin, input)
			checkError(t, err, ErrConnection)
		}
		if _, err := s.db.Exec(ctx, `UPDATE provider_connections SET status='connected' WHERE id=$1::uuid`, cid); err != nil {
			t.Fatal(err)
		}
		box, err := s.Create(ctx, admin, input)
		if err != nil || box.ConnectionID != cid {
			t.Fatalf("create: %#v %v", box, err)
		}
		got, err := s.Authorize(ctx, admin, box.ID, Read)
		if err != nil || got.ConnectionID != cid {
			t.Fatalf("owner: %#v %v", got, err)
		}
		_, err = s.Update(ctx, admin, box.ID, Input{ConnectionID: ptr(seedConnection(t, s, provider)), Name: ptr("Changed")})
		checkError(t, err, ErrConnection)
		var sources int
		if err = s.db.QueryRow(ctx, `SELECT count(*) FROM mail_sources WHERE inbox_id=$1::uuid`, box.ID).Scan(&sources); err != nil || sources != 0 {
			t.Fatal("manual creation invented discovery", err)
		}
	}
	var count int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM inboxes`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("invalid creates persisted: %d %v", count, err)
	}
}

func TestPostgresInboxConnectionMigrationBackfillsSources(t *testing.T) {
	s, _ := integration(t)
	ctx := context.Background()
	cid := seedConnection(t, s, "hostinger")
	migration, err := db.Migrations.ReadFile("migrations/00026_inbox_connections.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	if _, err = s.db.Exec(ctx, parts[1]); err != nil {
		t.Fatal(err)
	}
	var linked, legacy string
	for _, target := range []*string{&linked, &legacy} {
		if err = s.db.QueryRow(ctx, `INSERT INTO inboxes(name) VALUES('Existing') RETURNING id::text`).Scan(target); err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.Exec(ctx, `INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,$1::text||'@example.test')`, *target); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.db.Exec(ctx, `INSERT INTO mail_sources(inbox_id,connection_id,provider,remote_inbox_id) VALUES($1::uuid,$2::uuid,'hostinger','existing')`, linked, cid); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err = s.db.QueryRow(ctx, `SELECT connection_id::text FROM inboxes WHERE id=$1::uuid`, linked).Scan(&owner); err != nil || owner != cid {
		t.Fatal("source owner not backfilled", err)
	}
	var unbound bool
	if err = s.db.QueryRow(ctx, `SELECT connection_id IS NULL FROM inboxes WHERE id=$1::uuid`, legacy).Scan(&unbound); err != nil || !unbound {
		t.Fatal("legacy inbox changed", err)
	}
	if _, err = s.db.Exec(ctx, `INSERT INTO mail_sources(inbox_id,connection_id,provider,remote_inbox_id) VALUES($1::uuid,$2::uuid,'hostinger','legacy')`, legacy, cid); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow(ctx, `SELECT connection_id::text FROM inboxes WHERE id=$1::uuid`, legacy).Scan(&owner); err != nil || owner != cid {
		t.Fatal("legacy discovery not adopted", err)
	}
}
